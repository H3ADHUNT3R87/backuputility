// VeeamClone/BackUpUtility-Update — spielt Updates fuer den Backup-Agenten ein.
//
// EINFACHSTER WEG (ab v1.4.0):
//
//	Neue Update-ZIP (z. B. BackUpUtility_v1.4.0_Windows.zip) einfach in den
//	Programmordner legen — oder direkt auf BackUpUtilityUpdate.exe ziehen —
//	dann diese EXE doppelklicken. Fertig.
//
// Weitere Moeglichkeiten:
//   - Ordner "update" mit entpackten Dateien + update_info.json (alter Weg)
//   - BackUpUtilityUpdate.exe -url https://server/updates/  (online)
//
// Ablauf: Versionspruefung -> laufendes Programm stoppen -> alte EXEs als
// .bak sichern -> neue Dateien einsetzen -> ZIP nach update_erledigt/ verschieben
// -> Programm neu starten (falls es lief).
package main

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

var updaterVersion = "1.14.0"

type UpdateInfo struct {
	Version string   `json:"version"`
	Notes   string   `json:"notes"`
	Files   []string `json:"files"`
}

var noPause = false

func pause() {
	if runtime.GOOS != "windows" || noPause {
		return
	}
	fmt.Print("\n[Enter zum Schließen]")
	bufio.NewReader(os.Stdin).ReadString('\n')
}

func fail(format string, args ...interface{}) {
	fmt.Printf("\n❌ "+format+"\n", args...)
	pause()
	os.Exit(1)
}

func finish(format string, args ...interface{}) {
	fmt.Printf("\n"+format+"\n", args...)
	pause()
	os.Exit(0)
}

func parseSemver(s string) [3]int {
	re := regexp.MustCompile(`v?(\d+)\.(\d+)\.(\d+)`)
	m := re.FindStringSubmatch(strings.TrimSpace(s))
	var out [3]int
	if m == nil {
		return out
	}
	for i := 0; i < 3; i++ {
		fmt.Sscanf(m[i+1], "%d", &out[i])
	}
	return out
}

func compareSemver(a, b string) int {
	pa, pb := parseSemver(a), parseSemver(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func versionFromFilename(name string) string {
	m := regexp.MustCompile(`v(\d+\.\d+\.\d+)`).FindStringSubmatch(filepath.Base(name))
	if m == nil {
		return ""
	}
	return m[1]
}

// currentVersion fragt die installierte Version ab: BackUpUtility.exe -version
func currentVersion(appExe string) string {
	out, err := exec.Command(appExe, "-version").Output()
	if err != nil {
		return "0.0.0"
	}
	if m := regexp.MustCompile(`v(\d+\.\d+\.\d+)`).FindStringSubmatch(string(out)); m != nil {
		return m[1]
	}
	return "0.0.0"
}

func processRunning(imageName string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	out, err := exec.Command("tasklist", "/FI", "IMAGENAME eq "+imageName, "/NH").Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(imageName))
}

func download(url, dst string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}

// ------------------------- ZIP-Handling -------------------------

// readZipInfo liest die Version aus einer ZIP: bevorzugt aus einer enthaltenen
// update_info.json, sonst aus dem Dateinamen (..._v1.4.0_...).
func readZipInfo(zipPath string) (UpdateInfo, bool) {
	var info UpdateInfo
	if r, err := zip.OpenReader(zipPath); err == nil {
		defer r.Close()
		for _, f := range r.File {
			if filepath.Base(f.Name) != "update_info.json" || strings.Contains(f.Name, "__MACOSX") {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				continue
			}
			err = json.NewDecoder(rc).Decode(&info)
			rc.Close()
			if err == nil && info.Version != "" {
				return info, true
			}
		}
	}
	if v := versionFromFilename(zipPath); v != "" {
		return UpdateInfo{Version: v}, true
	}
	return info, false
}

// extractZip entpackt eine ZIP nach destDir (mit Pfad-Schutz gegen "../").
func extractZip(zipPath, destDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		name := filepath.Clean(f.Name)
		if strings.Contains(name, "..") || filepath.IsAbs(name) {
			continue
		}
		target := filepath.Join(destDir, name)
		if f.FileInfo().IsDir() {
			os.MkdirAll(target, 0755)
			continue
		}
		os.MkdirAll(filepath.Dir(target), 0755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
		// Dateirechte aus der ZIP uebernehmen (ausfuehrbar etc.)
		if err := os.Chmod(target, f.Mode().Perm()); err != nil {
			os.Chmod(target, 0644)
		}
	}
	return nil
}

// findPackageDir sucht im entpackten Baum den Ordner, der BackUpUtility.exe enthält.
func findPackageDir(root string) string {
	var found string
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || found != "" || info.IsDir() {
			return nil
		}
		if strings.EqualFold(info.Name(), "BackUpUtility.exe") {
			found = filepath.Dir(p)
		}
		return nil
	})
	if found == "" {
		found = root
	}
	return found
}

// gatherZips sammelt ZIP-Kandidaten: uebergebene Pfade (Drag&Drop),
// Programmordner und update/-Ordner.
func gatherZips(args []string, dir string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return
		}
		if !strings.EqualFold(filepath.Ext(p), ".zip") {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, a := range args {
		add(a)
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			add(filepath.Join(dir, e.Name()))
		}
	}
	upd := filepath.Join(dir, "update")
	if entries, err := os.ReadDir(upd); err == nil {
		for _, e := range entries {
			add(filepath.Join(upd, e.Name()))
		}
	}
	return out
}

func main() {
	urlFlag := flag.String("url", "", "Basis-URL eines Update-Servers (z. B. https://example.org/updates/)")
	checkOnly := flag.Bool("check", false, "Nur pruefen, nichts ersetzen")
	noPauseFlag := flag.Bool("nopause", false, "Am Ende nicht auf Enter warten")
	auto := flag.Bool("auto", false, "Automatik: GitHub-Release pruefen, bei neuem Stand ZIP laden und einspielen (kopflos)")
	hiddenFlag := flag.Bool("hidden", false, "Neustart unsichtbar im Tray (nur relevant bei -auto)")
	flag.Parse()
	// -auto laeuft kopflos (unsichtbar gestartet): nie auf Enter warten.
	noPause = *noPauseFlag || *auto

	exe, err := os.Executable()
	if err != nil {
		fail("Pfad konnte nicht ermittelt werden: %v", err)
	}
	dir := filepath.Dir(exe)
	appExe := filepath.Join(dir, "BackUpUtility.exe")

	fmt.Println("==============================================")
	fmt.Println("   BackUp Utility Update  (Updater v" + updaterVersion + ")")
	fmt.Println("==============================================")

	// Alte .bak-Sicherungen aufraeumen. Fehlt die Original-Datei (z. B.
	// weil ein frueheres Update mitten drin abgebrochen ist), wird die
	// .bak-Fassung zuerst zurueckgeholt (Selbstheilung).
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			n := e.Name()
			if !strings.HasSuffix(n, ".bak") {
				continue
			}
			orig := strings.TrimSuffix(n, ".bak")
			if _, err := os.Stat(filepath.Join(dir, orig)); os.IsNotExist(err) {
				if os.Rename(filepath.Join(dir, n), filepath.Join(dir, orig)) == nil {
					fmt.Println("Wiederhergestellt aus Sicherung:", orig)
				}
			} else {
				os.Remove(filepath.Join(dir, n))
			}
		}
	}

	current := currentVersion(appExe)
	fmt.Printf("Installiert:  v%s\n", current)

	// ---------- 0) Auto-Modus (unsichtbar beim Programmstart) ----------
	// Fragt die GitHub-API ab, ob es eine neuere Release gibt. Bei Ja:
	// Release-ZIP in den Programmordner laden und in den normalen
	// ZIP-Modus durchfallen lassen (der kennt Entpacken, Einspielen,
	// Apps-Eintrag und Neustart bereits). Bei Nein/Fehler: still enden.
	if *auto {
		autoFetchLatestZip(dir, current)
	}

	// ---------- 1) Online-Modus ----------
	if *urlFlag != "" {
		base := strings.TrimRight(*urlFlag, "/")
		fmt.Println("Pruefe online:", base+"/update_info.json")
		resp, err := http.Get(base + "/update_info.json")
		if err != nil {
			fail("Keine Verbindung zum Update-Server: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			fail("Server antwortete mit HTTP %d", resp.StatusCode)
		}
		var info UpdateInfo
		if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
			fail("Ungueltige update_info.json: %v", err)
		}
		fmt.Printf("Verfuegbar:   v%s  (%s)\n", info.Version, info.Notes)
		if compareSemver(info.Version, current) <= 0 {
			finish("✅ Du bist bereits auf der neuesten Version (v%s).", current)
		}
		if *checkOnly {
			finish("(Nur-Pruef-Modus: Es wurde nichts veraendert.)")
		}
		if len(info.Files) == 0 {
			fail("update_info.json enthaelt keine Dateien.")
		}
		var srcs []string
		for _, name := range info.Files {
			dst := filepath.Join(dir, ".update_tmp_"+name)
			fmt.Printf("Lade herunter: %s ... ", name)
			if err := download(base+"/"+name, dst); err != nil {
				fail("Download fehlgeschlagen: %v", err)
			}
			fmt.Println("ok")
			srcs = append(srcs, dst)
		}
		wasRunning := closeAppForUpdate()
		applyUpdate(dir, info.Files, srcs, "")
		writeUninstallKey(dir, info.Version)
		restartIfRunning(wasRunning, appExe, dir, *hiddenFlag)
		finish("🎉 Update auf v%s abgeschlossen!\nDie Sicherungsdateien (.bak) wurden entfernt.", info.Version)
	}

	// ---------- 2) ZIP-Modus (einfachster Weg) ----------
	type zipCandidate struct {
		path string
		info UpdateInfo
	}
	var zips []zipCandidate
	for _, p := range gatherZips(flag.Args(), dir) {
		if info, ok := readZipInfo(p); ok && info.Version != "" {
			zips = append(zips, zipCandidate{p, info})
		}
	}

	if len(zips) > 0 {
		// Neueste passende ZIP waehlen (Version > installiert)
		sort.Slice(zips, func(i, j int) bool {
			return compareSemver(zips[i].info.Version, zips[j].info.Version) > 0
		})
		best := zips[0]
		if compareSemver(best.info.Version, current) <= 0 {
			finish("✅ Bereits aktuell: Die gefundene ZIP ist v%s, installiert ist v%s.\n   (Die ZIP kann geloescht werden.)",
				best.info.Version, current)
		}
		fmt.Printf("Update gefunden: v%s  (%s)\n   Quelle: %s\n",
			best.info.Version, best.info.Notes, filepath.Base(best.path))
		if *checkOnly {
			finish("(Nur-Pruef-Modus: Es wurde nichts veraendert.)")
		}

		// Entpacken
		tmp, err := os.MkdirTemp("", "bpu_update_*")
		if err != nil {
			fail("Temp-Ordner fehlgeschlagen: %v", err)
		}
		defer os.RemoveAll(tmp)
		fmt.Println("Entpacke ZIP ...")
		if err := extractZip(best.path, tmp); err != nil {
			fail("Entpacken fehlgeschlagen: %v", err)
		}
		pkgDir := findPackageDir(tmp)

		// Dateiliste bestimmen
		var names []string
		if len(best.info.Files) > 0 {
			names = best.info.Files
		} else {
			entries, err := os.ReadDir(pkgDir)
			if err != nil {
				fail("Entpacktes Paket unlesbar: %v", err)
			}
			skip := map[string]bool{"config.json": true, "backup_log.txt": true}
			for _, e := range entries {
				if !e.IsDir() && !skip[e.Name()] {
					names = append(names, e.Name())
				}
			}
		}

		// Alle Dateien vorhanden?
		var srcs []string
		for _, n := range names {
			p := filepath.Join(pkgDir, n)
			if _, err := os.Stat(p); err != nil {
				fail("Datei fehlt im Paket: %s", n)
			}
			srcs = append(srcs, p)
		}

		wasRunning := closeAppForUpdate()
		applyUpdate(dir, names, srcs, best.path)
		writeUninstallKey(dir, best.info.Version)

		// Programm neu starten, falls es lief
		restartIfRunning(wasRunning, appExe, dir, *hiddenFlag)
		finish("🎉 Update auf v%s abgeschlossen!\nSicherungen (.bak) entfernt, die ZIP liegt in update_erledigt/.",
			best.info.Version)
	}

	// ---------- 3) Klassischer Modus: update/-Ordner mit losen Dateien ----------
	local := filepath.Join(dir, "update")
	data, err := os.ReadFile(filepath.Join(local, "update_info.json"))
	if err != nil {
		fail("Kein Update gefunden.\n\nSo spielst du ein Update ein (ganz einfach):\n  1. Neue BackUpUtility-...-ZIP in diesen Ordner legen\n     (oder direkt auf diese EXE ziehen)\n  2. Diese EXE starten\n\nAlternativ: Ordner 'update' mit entpackten Dateien + update_info.json.\nGesucht wurde u. a.: %s",
			filepath.Join(local, "update_info.json"))
	}
	var info UpdateInfo
	if err := json.Unmarshal(data, &info); err != nil {
		fail("Ungueltige update_info.json: %v", err)
	}
	fmt.Printf("Verfuegbar:   v%s  (%s)\n", info.Version, info.Notes)
	if compareSemver(info.Version, current) <= 0 {
		finish("✅ Du bist bereits auf der neuesten Version (v%s).", current)
	}
	if *checkOnly {
		finish("(Nur-Pruef-Modus: Es wurde nichts veraendert.)")
	}
	if len(info.Files) == 0 {
		fail("update_info.json enthaelt keine Dateien.")
	}
	var names []string
	var srcs []string
	for _, name := range info.Files {
		p := filepath.Join(local, name)
		if _, err := os.Stat(p); err != nil {
			fail("Datei fehlt im Update-Ordner:\n  %s\nBitte alle Dateien aus update_info.json hineinlegen.", p)
		}
		names = append(names, name)
		srcs = append(srcs, p)
	}
	wasRunning := closeAppForUpdate()
	applyUpdate(dir, names, srcs, "")
	writeUninstallKey(dir, info.Version)
	restartIfRunning(wasRunning, appExe, dir, *hiddenFlag)
	finish("🎉 Update auf v%s abgeschlossen!\nDie alte Version liegt noch als .bak im Ordner.", info.Version)
}

// copyFile kopiert eine Datei Inhalt-fuer-Inhalt. Notwendig, weil
// os.Rename ueber Laufwerksgrenzen hinweg (z. B. Temp-Ordner auf C: ->
// Programmordner auf D:) unter Windows fehlschlaegt.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	os.Chtimes(dst, info.ModTime(), info.ModTime())
	return nil
}

// applyUpdate sichert alte Dateien als .bak, setzt die neuen ein und
// entfernt nach Erfolg die .bak-Sicherungen wieder.
// doneZip (optional) wird nach update_erledigt/ verschoben.
func applyUpdate(dir string, names, srcs []string, doneZip string) {
	for i, n := range names {
		dst := filepath.Join(dir, n)
		if _, err := os.Stat(dst); err == nil {
			if err := os.Rename(dst, dst+".bak"); err != nil {
				fail("Konnte %s nicht sichern (laeuft das Programm noch?): %v", n, err)
			}
		}
		if err := copyFile(srcs[i], dst); err != nil {
			if _, err2 := os.Stat(dst + ".bak"); err2 == nil {
				os.Rename(dst+".bak", dst)
			}
			fail("Konnte %s nicht einsetzen: %v", n, err)
		}
		fmt.Printf("✅ Ersetzt: %s\n", n)
	}
	if doneZip != "" {
		doneDir := filepath.Join(dir, "update_erledigt")
		os.MkdirAll(doneDir, 0755)
		target := filepath.Join(doneDir, filepath.Base(doneZip))
		if _, err := os.Stat(target); err == nil {
			target = filepath.Join(doneDir, time.Now().Format("2006-01-02_15-04-05")+"_"+filepath.Base(doneZip))
		}
		if err := moveFile(doneZip, target); err != nil {
			fmt.Println("(Hinweis: ZIP konnte nicht verschoben werden - bitte von Hand loeschen.)")
		} else {
			fmt.Println("ZIP verschoben nach: update_erledigt/")
		}
	}

	// Update erfolgreich: .bak-Sicherungen wieder loeschen (best effort).
	// Schlägt das Loeschen einmal fehl (z. B. wenn der laufende Updater
	// selbst gesichert wurde), raeumt der naechste Update-Lauf den Rest weg.
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".bak") {
				os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
}

// moveFile verschiebt eine Datei, notfalls (ueber Laufwerksgrenzen hinweg)
// per Kopieren + Loeschen.
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}

// closeAppForUpdate beendet laufende Programmteile VOR dem Einspielen
// des Updates (deren EXEs waeren sonst gegen Umbenennen/Kopieren
// gesperrt) und meldet, ob nach dem Update neu gestartet werden soll.
func closeAppForUpdate() bool {
	was := processRunning("BackUpUtility.exe") || processRunning("BackUpUtilityKonsole.exe")
	if !was {
		return false
	}
	fmt.Println("Beende BackUp Utility für das Update ...")
	if runtime.GOOS == "windows" {
		exec.Command("taskkill", "/F", "/IM", "BackUpUtility.exe").Run()
		exec.Command("taskkill", "/F", "/IM", "BackUpUtilityKonsole.exe").Run()
		time.Sleep(800 * time.Millisecond)
	}
	return was
}

func restartIfRunning(wasRunning bool, appExe, dir string, startHidden bool) {
	if !wasRunning {
		return
	}
	fmt.Println("Starte BackUp Utility neu ...")
	if runtime.GOOS == "windows" {
		exec.Command("taskkill", "/IM", "BackUpUtility.exe", "/F").Run()
		exec.Command("taskkill", "/IM", "BackUpUtilityKonsole.exe", "/F").Run()
		time.Sleep(500 * time.Millisecond)
		args := []string{appExe}
		if startHidden {
			args = append(args, "-hidden")
		}
		if err := exec.Command(args[0], args[1:]...).Start(); err != nil {
			fmt.Println("Hinweis: Neustart fehlgeschlagen:", err)
		}
	}
}

// autoFetchLatestZip prueft die neueste GitHub-Release (anonym) und
// laedt bei einer neueren Version deren ZIP in den Programmordner
// (dort findet der normale ZIP-Modus sie und spielt alles ein).
func autoFetchLatestZip(dir, current string) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("(Auto-Update: Fehler uebergangen:", r, ")")
		}
	}()
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest("GET",
		"https://api.github.com/repos/"+autoRepo+"/releases/latest", nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "BackUpUtility-Updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("(Auto-Update: GitHub nicht erreichbar — wird beim naechsten Start erneut geprueft)")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fmt.Printf("(Auto-Update: GitHub antwortete HTTP %d — uebergangen)\n", resp.StatusCode)
		return
	}
	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil || rel.TagName == "" {
		return
	}
	if compareSemver(rel.TagName, current) <= 0 {
		return
	}
	for _, a := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), "_windows.zip") {
			dst := filepath.Join(dir, a.Name)
			fmt.Println("Neue Version gefunden:", rel.TagName, "- lade herunter:", a.Name)
			if err := download(a.BrowserDownloadURL, dst); err != nil {
				fmt.Println("(Auto-Update: Download fehlgeschlagen — uebergangen:", err, ")")
				return
			}
			fmt.Println("Download ok — das Update wird jetzt eingespielt.")
			return
		}
	}
}

// autoRepo = GitHub-Repository fuer den Automatik-Check (-auto).
const autoRepo = "H3ADHUNT3R87/backuputility"
