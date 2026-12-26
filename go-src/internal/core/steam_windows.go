//go:build windows

package core

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

var (
	acfNameRe = regexp.MustCompile(`"name"\s+"([^"]*)"`)
	libPathRe = regexp.MustCompile(`"path"\s+"([^"]*)"`)
)

// SteamDir liefert den Steam-Installationsordner (Registry
// HKCU\Software\Valve\Steam -> SteamPath, sonst Standardpfade).
func SteamDir() string {
	if k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Valve\Steam`, registry.QUERY_VALUE); err == nil {
		p, _, _ := k.GetStringValue("SteamPath")
		k.Close()
		if p != "" {
			return filepath.Clean(strings.ReplaceAll(p, "/", "\\"))
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if pf := os.Getenv(env); pf != "" {
			d := filepath.Join(pf, "Steam")
			if fi, err := os.Stat(d); err == nil && fi.IsDir() {
				return d
			}
		}
	}
	return ""
}

// steamLibraries: Steam-Installationsordner + alle Zusatzbibliotheken
// (libraryfolders.vdf).
func steamLibraries(sd string) []string {
	libs := []string{sd}
	if data, err := os.ReadFile(filepath.Join(sd, "steamapps", "libraryfolders.vdf")); err == nil {
		for _, m := range libPathRe.FindAllStringSubmatch(string(data), -1) {
			p := strings.ReplaceAll(m[1], `\\`, `\`)
			if p != "" {
				libs = append(libs, p)
			}
		}
	}
	return libs
}

// isSteamSystemApp: Steam-eigene Laufzeitkomponenten (keine Spiele).
func isSteamSystemApp(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "steamworks") ||
		strings.Contains(n, "steam runtime") ||
		strings.Contains(n, "steam linux") ||
		strings.Contains(n, "proton")
}

// steamManifests: AppID -> Name aller installierten Apps (alle
// appmanifest_<AppID>.acf aller Bibliotheken).
func steamManifests() map[string]string {
	sd := SteamDir()
	if sd == "" {
		return nil
	}
	names := map[string]string{}
	for _, lib := range steamLibraries(sd) {
		entries, err := os.ReadDir(filepath.Join(lib, "steamapps"))
		if err != nil {
			continue
		}
		for _, e := range entries {
			n := e.Name()
			if !strings.HasPrefix(n, "appmanifest_") || !strings.HasSuffix(n, ".acf") {
				continue
			}
			appid := strings.TrimSuffix(strings.TrimPrefix(n, "appmanifest_"), ".acf")
			if data, err := os.ReadFile(filepath.Join(lib, "steamapps", n)); err == nil {
				if m := acfNameRe.FindStringSubmatch(string(data)); m != nil && names[appid] == "" {
					names[appid] = m[1]
				}
			}
		}
	}
	return names
}

func dirSizeFiles(dir string) (int64, int) {
	var size int64
	files := 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		if d.Type().IsRegular() {
			if fi, e2 := d.Info(); e2 == nil {
				size += fi.Size()
				files++
			}
		}
		return nil
	})
	return size, files
}

// SteamInstalledGames listet ALLE installierten Spiele (aus den
// appmanifests) — auch solche ohne userdata-Speicherstaende, damit
// die Karte zeigt, welche Spiele ihre Saves woanders ablegen.
func SteamInstalledGames() []SteamGame {
	names := steamManifests()
	var out []SteamGame
	for id, name := range names {
		if isSteamSystemApp(name) {
			continue
		}
		out = append(out, SteamGame{AppID: id, Name: name, Installed: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SteamSaveGames listet die lokalen Steam-Cloud-Speicherstaende:
// userdata\<Konto-ID>\<AppID>\remote bzw. remotecache.vdf direkt im
// AppID-Ordner (Auto-Cloud). AppID 7 (Steam Client Bootstrapper) und
// 760 (Screenshots) werden ausgenommen. Spiele, die nicht (mehr)
// installiert sind, kommen mit Installed=false durch (Ueberreste).
func SteamSaveGames() []SteamGame {
	sd := SteamDir()
	if sd == "" {
		return nil
	}
	names := steamManifests()
	accounts, err := os.ReadDir(filepath.Join(sd, "userdata"))
	if err != nil {
		return nil
	}
	seen := map[string]int{} // AppID -> Index in out (mehrere Konten addieren)
	var out []SteamGame
	for _, acc := range accounts {
		if !acc.IsDir() {
			continue
		}
		appDirs, err := os.ReadDir(filepath.Join(sd, "userdata", acc.Name()))
		if err != nil {
			continue
		}
		for _, ad := range appDirs {
			if !ad.IsDir() || ad.Name() == "760" || ad.Name() == "7" {
				continue
			}
			appDir := filepath.Join(sd, "userdata", acc.Name(), ad.Name())
			remote := filepath.Join(appDir, "remote")
			size, files := dirSizeFiles(remote)
			if fi, err := os.Stat(filepath.Join(appDir, "remotecache.vdf")); err == nil && !fi.IsDir() {
				size += fi.Size()
				files++
			}
			if files == 0 {
				continue
			}
			if idx, ok := seen[ad.Name()]; ok {
				out[idx].SizeBytes += size
				continue
			}
			name := names[ad.Name()]
			out = append(out, SteamGame{
				AppID:     ad.Name(),
				Name:      name,
				Dir:       remote,
				SizeBytes: size,
				Installed: name != "",
			})
			seen[ad.Name()] = len(out) - 1
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
