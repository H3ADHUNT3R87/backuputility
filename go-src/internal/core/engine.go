package core

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type srcFile struct{ src, rel string }

// jobState verfolgt den laufenden Backup-Vorgang (fuer API + Fortschritt).
type jobState struct {
	mu      sync.Mutex
	running bool
	cancel  bool
	done    int
	total   int
	current string
}

var job jobState

func BackupRunning() bool {
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.running
}

func cancelRequested() bool {
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.cancel
}

func RequestCancel() bool {
	job.mu.Lock()
	defer job.mu.Unlock()
	if !job.running {
		return false
	}
	job.cancel = true
	return true
}

func setProgress(done, total int, current string) {
	job.mu.Lock()
	job.done, job.total, job.current = done, total, current
	job.mu.Unlock()
}

func SnapshotProgress() (int, int, string) {
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.done, job.total, job.current
}

func copyFile(src, dest string, size int64, modTime time.Time) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	// Modify-Time uebernehmen – wichtig fuer inkrementelle Vergleiche!
	return os.Chtimes(dest, modTime, modTime)
}

// RunBackup fuehrt eine komplette Sicherung aus (inkrementell).
func RunBackup(cfg *Config, target, trigger string) (RunResult, error) {
	job.mu.Lock()
	if job.running {
		job.mu.Unlock()
		return RunResult{}, errors.New("Es laeuft bereits eine Sicherung")
	}
	job.running = true
	job.cancel = false
	job.mu.Unlock()
	defer func() {
		job.mu.Lock()
		job.running = false
		job.mu.Unlock()
	}()

	start := time.Now()
	res := RunResult{Trigger: trigger, Date: time.Now().Format("2006-01-02 15:04:05")}

	if len(cfg.Sources) == 0 {
		LogLine("Backup abgebrochen: Keine Quellordner festgelegt.")
		return res, errors.New("Keine Quellordner festgelegt - erst in der Oberflaeche welche hinzufuegen")
	}

	// 1) Alle Dateien einsammeln
	var files []srcFile
	// Ausgeschlossene Ordnernamen (unabhaengig vom Pfad): Cache-, Temp-
	// und Systemordner samt Inhalt ueberspringen.
	excl := make(map[string]bool, len(cfg.Excludes))
	for _, e := range cfg.Excludes {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			excl[e] = true
		}
	}
	isExcluded := func(name string) bool { return excl[strings.ToLower(name)] }
	for _, s := range cfg.Sources {
		s = filepath.Clean(strings_trimSpace(s))
		if s == "" {
			continue
		}
		info, err := os.Stat(s)
		if err != nil {
			LogLine("Warnung: Quelle nicht gefunden: %s", s)
			continue
		}
		// Quelle selbst ist eine Windows-Verknuepfung (Junction/Symlink)?
		// Nicht verfolgen — z. B. "Eigene Bilder" in Documents zeigt nur
		// auf den echten Ordner Pictures.
		if linfo, lerr := os.Lstat(s); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
			LogLine("Hinweis: Quelle ist eine Windows-Verknuepfung und wird uebersprungen: %s", s)
			continue
		}
		if !info.IsDir() {
			files = append(files, srcFile{s, info.Name()})
			continue
		}
		filepath.WalkDir(s, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				LogLine("Warnung: %s: %v", p, err)
				return nil
			}
			if d.IsDir() {
				// Ausgeschlossene Ordnernamen samt Inhalt ueberspringen —
				// aber nur unterhalb der Quelle: eine explizit hinzuge-
				// fuegte Quelle selbst bleibt immer drin.
				if p != s && isExcluded(d.Name()) {
					return fs.SkipDir
				}
				return nil
			}
			// Windows-Junctions/-Verknuepfungen (z. B. "Eigene Bilder",
			// "Eigene Musik", "Eigene Videos" in Documents) nicht mit-
			// nehmen: sie sind System-Internlinks auf die echten Ordner
			// und lassen sich nicht oeffnen (Zugriff verweigert).
			if d.Type()&fs.ModeSymlink != 0 {
				return nil
			}
			rel, rerr := filepath.Rel(s, p)
			if rerr != nil {
				return nil
			}
			files = append(files, srcFile{p, rel})
			return nil
		})
	}
	total := len(files)
	if total == 0 {
		LogLine("Backup abgebrochen: In den Quellen wurden keine Dateien gefunden.")
		return res, errors.New("Keine Dateien zum Sichern gefunden")
	}

	// 2) Zielordner mit Zeitstempel (eindeutig, auch bei mehrmaligem Start pro Sekunde)
	// Bezugspunkt = letzter vorhandener Wiederherstellungspunkt (fuer Hardlinks)
	base := filepath.Join(target, "BackUpUtility")
	stamp := time.Now().Format("2006-01-02_15-04-05")
	prevPoint := latestPoint(base)
	destRoot := filepath.Join(base, stamp)
	suffix := 1
	for {
		if _, err := os.Stat(destRoot); os.IsNotExist(err) {
			break
		}
		destRoot = filepath.Join(base, fmt.Sprintf("%s_%d", stamp, suffix))
		suffix++
	}
	if err := os.MkdirAll(destRoot, 0755); err != nil {
		return res, fmt.Errorf("Zielordner konnte nicht erstellt werden: %v", err)
	}

	LogLine("Backup gestartet -> %s (%d Dateien, Ausloeser: %s)", destRoot, total, trigger)

	// 3) Inkrementell kopieren
	setProgress(0, total, "")
	var copiedBytes int64
	for i, f := range files {
		if cancelRequested() {
			res.Result = "Abgebrochen"
			res.DurationSec = time.Since(start).Seconds()
			AppendRun(res)
			LogLine("Sicherung vom Benutzer abgebrochen (%d/%d erledigt).", i, total)
			return res, nil
		}
		setProgress(i, total, f.rel)
		// Doppelabsicherung: Falls doch eine Verknuepfung in der Liste
		// landet (z. B. aus alter Konfiguration), sauber ueberspringen.
		if linfo, lerr := os.Lstat(f.src); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
			LogLine("Hinweis: Verknuepfung uebersprungen: %s", f.rel)
			continue
		}
		info, err := os.Stat(f.src)
		if err != nil {
			res.Errors++
			LogLine("Fehler: %s: %v", f.src, err)
			continue
		}
		dest := filepath.Join(destRoot, f.rel)
		// Inkrementell: unveraenderte Dateien als Hardlink aus dem letzten
		// Punkt uebernehmen (spart Zeit und Speicherplatz, der Ordner im
		// Wiederherstellungspunkt sieht trotzdem komplett aus).
		if prevPoint != "" {
			prev := filepath.Join(prevPoint, f.rel)
			if pInfo, err := os.Stat(prev); err == nil &&
				info.Size() == pInfo.Size() &&
				!info.ModTime().Truncate(time.Second).After(pInfo.ModTime().Truncate(time.Second)) {
				if os.MkdirAll(filepath.Dir(dest), 0755) == nil {
					if os.Link(prev, dest) == nil {
						res.Skipped++ // unveraendert uebernommen
						continue
					}
				}
			}
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			res.Errors++
			LogLine("Fehler: Ordner %s: %v", filepath.Dir(dest), err)
			continue
		}
		if err := copyFile(f.src, dest, info.Size(), info.ModTime()); err != nil {
			res.Errors++
			LogLine("Fehler: %s: %v", f.rel, err)
			continue
		}
		res.Copied++
		copiedBytes += info.Size()
	}
	setProgress(total, total, "")

	res.SizeBytes = copiedBytes
	res.DurationSec = time.Since(start).Seconds()
	if res.Errors == 0 {
		res.Result = "Erfolgreich"
	} else {
		res.Result = "Mit Fehlern"
	}
	AppendRun(res)

	if res.Errors == 0 {
		LogLine("Backup fertig: %d kopiert, %d unveraendert (Hardlink), 0 Fehler, %.1f s (%s)",
			res.Copied, res.Skipped, res.DurationSec, HumanBytes(copiedBytes))
	} else {
		LogLine("Backup fertig MIT FEHLERN: %d kopiert, %d unveraendert (Hardlink), %d Fehler, %.1f s",
			res.Copied, res.Skipped, res.Errors, res.DurationSec)
	}

	// 4) Aufbewahrung: alte Wiederherstellungspunkte loeschen
	cleanupOld(target, GetConfig().KeepHistory)
	return res, nil
}

// latestPoint liefert den neuesten vorhandenen Wiederherstellungspunkt
// (nach Ordnernamen sortiert) als vollstaendigen Pfad - oder "".
func latestPoint(base string) string {
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	return filepath.Join(base, names[len(names)-1])
}

func cleanupOld(target string, keep int) {
	base := filepath.Join(target, "BackUpUtility")
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(base, e.Name()))
		}
	}
	sort.Strings(dirs)
	if len(dirs) <= keep {
		return
	}
	for _, old := range dirs[:len(dirs)-keep] {
		if err := os.RemoveAll(old); err != nil {
			LogLine("Warnung: Konnte alten Punkt nicht loeschen: %s (%v)", old, err)
		} else {
			LogLine("Alter Wiederherstellungspunkt geloescht: %s", filepath.Base(old))
		}
	}
}

// lastRunTime liefert den Zeitpunkt der letzten (beliebigen) Sicherung
// aus dem Verlauf; ohne gueltigen Eintrag liefert es die Nullzeit.
func lastRunTime() time.Time {
	var newest time.Time
	for _, r := range GetConfig().LastRuns {
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", r.Date, time.Local); err == nil && t.After(newest) {
			newest = t
		}
	}
	return newest
}

// StartWatcher ueberwacht alle paar Sekunden, ob die Zielplatte angeschlossen
// wurde - die Kernfunktion: Anstecken -> automatisches Backup.
func StartWatcher() {
	go func() {
		cfg := GetConfig()
		prevConnected := FindTargetDrive(cfg) != ""
		if prevConnected && cfg.AutoOnConnect {
			LogLine("Zielplatte ist bereits angeschlossen - Auto-Sicherung startet, sobald du sie ab- und wieder ansteckst (oder klicke auf 'Jetzt sichern').")
		}
		for {
			cfg := GetConfig()
			if cfg.AutoOnConnect {
				target := FindTargetDrive(cfg)
				connected := target != ""
				interval := time.Duration(cfg.AutoMinHours) * time.Hour
				if connected && !prevConnected {
					LogLine("Externe Festplatte erkannt: %s", target)
					if BackupRunning() {
						LogLine("Sicherung laeuft bereits - kein zweiter Start.")
					} else if last := lastRunTime(); interval > 0 && !last.IsZero() && time.Since(last) < interval {
						LogLine("Auto-Sicherung uebersprungen (letzte Sicherung: %s - Mindestabstand von %d h noch nicht erreicht). 'Jetzt sichern' sichert trotzdem sofort.",
							last.Format("02.01.2006 15:04"), cfg.AutoMinHours)
					} else {
						LogLine("AUTO-Sicherung startet (Beim-Anschliessen-Modus) ...")
						go func(t string) {
							if _, err := RunBackup(GetConfig(), t, "auto"); err != nil {
								LogLine("Fehler: %v", err)
							}
						}(target)
					}
				} else if connected && prevConnected && interval > 0 && !BackupRunning() {
					// Platte bleibt angeschlossen: nach Ablauf des Mindest-
					// abstands nachschieben (z. B. 1x pro Woche bei dauerhaft
					// angesteckter Platte).
					if last := lastRunTime(); last.IsZero() || time.Since(last) >= interval {
						LogLine("AUTO-Sicherung startet (Intervall: alle %d h) ...", cfg.AutoMinHours)
						go func(t string) {
							if _, err := RunBackup(GetConfig(), t, "auto"); err != nil {
								LogLine("Fehler: %v", err)
							}
						}(target)
					}
				} else if !connected && prevConnected {
					LogLine("Zielplatte wurde entfernt.")
				}
				prevConnected = connected
			} else {
				prevConnected = false
			}
			time.Sleep(time.Duration(cfg.PollSeconds) * time.Second)
		}
	}()
}

func HumanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// strings_trimSpace kleiner Helper (vermeidet zusaetzlichen Import an dieser Stelle).
func strings_trimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\n' || s[start] == '\r') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\n' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}
