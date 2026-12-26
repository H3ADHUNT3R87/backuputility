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

// SteamSaveGames listet die lokalen Steam-Cloud-Speicherstaende:
// userdata\<Konto-ID>\<AppID>\remote — genau die Ordner, die Steam
// Cloud mit dem Account synchronisiert. Screenshots (AppID 760)
// und leere Ordner werden ausgenommen. Die Spielnamen stammen aus
// den appmanifest_<AppID>.acf aller Steam-Bibliotheken
// (libraryfolders.vdf). Alte Spiele ohne Cloud legen ihre Saves
// woanders ab (Dokumente\My Games, Saved Games, AppData) — dafuer
// haelt das Programm die gewoehnlichen Quellen bereit.
func SteamSaveGames() []SteamGame {
	sd := SteamDir()
	if sd == "" {
		return nil
	}

	// Alle Steam-Bibliotheken einsammeln -> Spielnamen je AppID
	libs := []string{sd}
	if data, err := os.ReadFile(filepath.Join(sd, "steamapps", "libraryfolders.vdf")); err == nil {
		for _, m := range libPathRe.FindAllStringSubmatch(string(data), -1) {
			p := strings.ReplaceAll(m[1], `\\`, `\`)
			if p != "" {
				libs = append(libs, p)
			}
		}
	}
	names := map[string]string{}
	for _, lib := range libs {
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

	// userdata\<Konto>\<AppID>\remote enumerieren
	accounts, err := os.ReadDir(filepath.Join(sd, "userdata"))
	if err != nil {
		return nil
	}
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
			if !ad.IsDir() || ad.Name() == "760" { // 760 = Steam-Screenshots
				continue
			}
			remote := filepath.Join(sd, "userdata", acc.Name(), ad.Name(), "remote")
			var size int64
			files := 0
			filepath.WalkDir(remote, func(p string, d fs.DirEntry, err error) error {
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
			if files == 0 {
				continue
			}
			name := names[ad.Name()]
			if name == "" {
				name = "Unbekanntes Spiel"
			}
			out = append(out, SteamGame{AppID: ad.Name(), Name: name, Dir: remote, SizeBytes: size})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
