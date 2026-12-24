package main

// Installations-Logik: neueste Release-ZIP von GitHub ermitteln,
// herunterladen und in den Zielordner entpacken. Plattformunabhaengig,
// damit die Pipeline auch unter Linux getestet werden kann.

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var setupVersion = "1.7.11"

var versionRe = regexp.MustCompile(`v(\d+\.\d+\.\d+)`)

// apiBase ist ueber GITHUB_API ueberschreibbar (fuer Tests).
func apiBase() string {
	if v := os.Getenv("GITHUB_API"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "https://api.github.com"
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Assets  []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// FetchLatestRelease liefert Download-URL der neuesten Release-ZIP
// und die Versionsnummer.
func FetchLatestRelease(repo string) (zipURL, version string, err error) {
	repo = strings.TrimSpace(repo)
	if !strings.Contains(repo, "/") || strings.ContainsAny(repo, " \t") {
		return "", "", fmt.Errorf("Repository-Name muss die Form 'benutzer/repository' haben")
	}
	url := apiBase() + "/repos/" + repo + "/releases/latest"
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "BackUpUtility-Setup")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("Keine Verbindung zu GitHub: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return "", "", fmt.Errorf("Repository/Release nicht gefunden (oeffentliches Repo + angelegte Release noetig)")
	}
	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("GitHub antwortete mit HTTP %d", resp.StatusCode)
	}
	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", "", fmt.Errorf("Antwort konnte nicht gelesen werden: %v", err)
	}
	pick := ""
	for _, a := range rel.Assets {
		if strings.HasPrefix(a.Name, "BackUpUtility_") && strings.HasSuffix(a.Name, ".zip") {
			pick = a.BrowserDownloadURL
			break
		}
	}
	if pick == "" {
		for _, a := range rel.Assets {
			if strings.HasSuffix(a.Name, ".zip") {
				pick = a.BrowserDownloadURL
				break
			}
		}
	}
	if pick == "" {
		return "", "", fmt.Errorf("Die neueste Release enthaelt keine ZIP-Datei")
	}
	v := rel.TagName
	if m := versionRe.FindStringSubmatch(rel.TagName); m != nil {
		v = m[1]
	}
	return pick, v, nil
}

// DownloadFile laedt eine Datei mit Fortschritts-Callback (0..1) herunter.
func DownloadFile(url, dst string, progress func(pct float64, got, total int64)) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "BackUpUtility-Setup")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Download fehlgeschlagen (HTTP %d)", resp.StatusCode)
	}
	total := resp.ContentLength
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	var got int64
	buf := make([]byte, 256*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			got += int64(n)
			if progress != nil && total > 0 {
				progress(float64(got)/float64(total), got, total)
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}

// InstalledVersion liest die Versionsnummer einer bereits vorhandenen
// Installation im Zielordner (aus update_info.json). Leer = keine
// Installation gefunden.
func InstalledVersion(destDir string) string {
	data, err := os.ReadFile(filepath.Join(destDir, "update_info.json"))
	if err != nil {
		return ""
	}
	var info struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &info) != nil || info.Version == "" {
		return ""
	}
	return info.Version
}

// InstallZip entpackt die Programm-ZIP nach destDir: Der Paketordner
// (der mit BackUpUtility.exe) wird gefunden, config.json und
// backup_log.txt werden niemals ueberschrieben, Pfad-Traversierung
// wird abgewiesen.
// LockedExe prueft, ob eine der Programm-EXEs im Zielordner gerade
// laeuft: Windows sperrt laufende EXEs gegen Schreibzugriff. Rueckgabe
// ist der Dateiname der ersten gesperrten Datei (sonst "").
func LockedExe(destDir string) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	for _, n := range []string{"BackUpUtility.exe", "BackUpUtilityKonsole.exe", "BackUpUtilityUpdate.exe"} {
		p := filepath.Join(destDir, n)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		f, err := os.OpenFile(p, os.O_WRONLY, 0)
		if err != nil {
			return n
		}
		f.Close()
	}
	return ""
}

func InstallZip(zipPath, destDir string, progress func(pct float64, done, total int)) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	prefix := ""
	for _, f := range r.File {
		if strings.HasSuffix(f.Name, "/BackUpUtility.exe") || f.Name == "BackUpUtility.exe" {
			prefix = strings.TrimSuffix(f.Name, "BackUpUtility.exe")
			break
		}
	}
	if prefix == "" {
		return fmt.Errorf("Kein Programm-Paket (BackUpUtility.exe) in der ZIP gefunden")
	}

	var files []*zip.File
	for _, f := range r.File {
		name := strings.TrimPrefix(f.Name, prefix)
		if name == "" || strings.HasSuffix(name, "/") {
			continue
		}
		base := filepath.Base(name)
		if base == "config.json" || base == "backup_log.txt" {
			continue
		}
		files = append(files, f)
	}
	for i, f := range files {
		name := strings.TrimPrefix(f.Name, prefix)
		clean := filepath.Clean(name)
		if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			continue
		}
		dst := filepath.Join(destDir, clean)
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		if err := copyZipEntry(f, dst); err != nil {
			return fmt.Errorf("%s: %v", name, err)
		}
		if progress != nil && len(files) > 0 {
			progress(float64(i+1)/float64(len(files)), i+1, len(files))
		}
	}
	return nil
}

func copyZipEntry(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode().Perm())
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, rc)
	return err
}
