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
	acfNameRe    = regexp.MustCompile(`"name"\s+"([^"]*)"`)
	acfInstallRe = regexp.MustCompile(`"installdir"\s+"([^"]*)"`)
	libPathRe    = regexp.MustCompile(`"path"\s+"([^"]*)"`)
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

// steamAppInfo: Name + Installordner aus dem appmanifest.
type steamAppInfo struct {
	name       string
	installdir string
	lib        string
}

// steamManifestInfo liest alle appmanifest_<AppID>.acf aller
// Bibliotheken ein.
func steamManifestInfo() map[string]steamAppInfo {
	sd := SteamDir()
	if sd == "" {
		return nil
	}
	out := map[string]steamAppInfo{}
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
			data, err := os.ReadFile(filepath.Join(lib, "steamapps", n))
			if err != nil {
				continue
			}
			info := steamAppInfo{lib: lib}
			if m := acfNameRe.FindStringSubmatch(string(data)); m != nil {
				info.name = m[1]
			}
			if m := acfInstallRe.FindStringSubmatch(string(data)); m != nil {
				info.installdir = m[1]
			}
			if info.name != "" && out[appid].name == "" {
				out[appid] = info
			}
		}
	}
	return out
}

func steamManifests() map[string]string {
	info := steamManifestInfo()
	names := make(map[string]string, len(info))
	for id, a := range info {
		names[id] = a.name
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
// appmanifests) — auch solche ohne userdata-Speicherstaende.
func SteamInstalledGames() []SteamGame {
	info := steamManifestInfo()
	var out []SteamGame
	for id, a := range info {
		if isSteamSystemApp(a.name) {
			continue
		}
		out = append(out, SteamGame{AppID: id, Name: a.name, Installed: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// expandWin ersetzt %VAR%-Umgebungsverweise (Registry-Pfade).
func expandWin(s string) string {
	for _, v := range []string{"USERPROFILE", "LOCALAPPDATA", "APPDATA", "SystemDrive", "SystemRoot", "HOMEDRIVE", "HOMEPATH"} {
		if val := os.Getenv(v); val != "" {
			s = strings.ReplaceAll(strings.ReplaceAll(s, "%"+v+"%", val), "%"+strings.ToLower(v)+"%", val)
		}
	}
	return s
}

// documentsDir: der echte Dokumente-Ordner (Registry "User Shell
// Folders" -> Personal, sonst %USERPROFILE%\Documents).
func documentsDir() string {
	if k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Explorer\User Shell Folders`,
		registry.QUERY_VALUE); err == nil {
		p, _, _ := k.GetStringValue("Personal")
		k.Close()
		if p != "" {
			return filepath.Clean(expandWin(p))
		}
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, "Documents")
	}
	return ""
}

// normGameName: Kleinbuchstaben, nur Buchstaben+Ziffern — damit
// "The Witcher 3: Wild Hunt" auch "The Witcher 3" erkennt.
func normGameName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func gameNameMatches(gameNorm, candidate string) bool {
	c := normGameName(candidate)
	if len(c) < 4 || gameNorm == "" {
		return false
	}
	return c == gameNorm || strings.Contains(c, gameNorm) || strings.Contains(gameNorm, c)
}

// saveSubfolderNames: Unterordner im SPIELORDNER selbst, in denen
// manche Spiele ihre Saves ablegen.
var saveSubfolderNames = map[string]bool{
	"save": true, "saves": true, "savedata": true, "savegames": true,
	"save_data": true, "savegame": true, "profiles": true, "profile": true,
	"slots": true, "gamesaves": true,
}

// SteamExternalSaves sucht fuer jedes installierte Spiel die
// typischen Save-Orter AUSSERHALB Steam: Dokumente\My Games,
// Dokumente, Saved Games, AppData (Local/Roaming/LocalLow — dort
// oft <Entwickler>/<Spiel>, z. B. Unity) sowie Save-Unterordner im
// Spielordner selbst. Rueckgabe: AppID -> gefundene Ordner.
func SteamExternalSaves() map[string][]string {
	info := steamManifestInfo()
	if len(info) == 0 {
		return nil
	}

	type root struct {
		dir   string
		depth int
	}
	home, _ := os.UserHomeDir()
	var roots []root
	if doc := documentsDir(); doc != "" {
		roots = append(roots, root{filepath.Join(doc, "My Games"), 2}, root{doc, 1})
	}
	if home != "" {
		roots = append(roots,
			root{filepath.Join(home, "Saved Games"), 2},
			root{filepath.Join(home, "AppData", "LocalLow"), 2},
		)
	}
	// APPDATA = AppData\Roaming, LOCALAPPDATA = AppData\Local:
	if ro := os.Getenv("APPDATA"); ro != "" {
		roots = append(roots, root{ro, 2})
	}
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		roots = append(roots, root{la, 2})
	}

	// Kandidaten-Ordner je Root einsammeln (nur ReadDir, kein Walk)
	var candidates []string
	for _, r := range roots {
		if r.dir == "" {
			continue
		}
		dirs := []string{r.dir}
		for d := 1; d <= r.depth; d++ {
			var next []string
			for _, dd := range dirs {
				entries, err := os.ReadDir(dd)
				if err != nil {
					continue
				}
				for _, e := range entries {
					if e.IsDir() {
						p := filepath.Join(dd, e.Name())
						candidates = append(candidates, p)
						next = append(next, p)
					}
				}
			}
			dirs = next
		}
	}

	out := map[string][]string{}
	for id, a := range info {
		if isSteamSystemApp(a.name) {
			continue
		}
		gn := normGameName(a.name)
		var found []string
		seen := map[string]bool{}
		add := func(p string) {
			if !seen[p] {
				seen[p] = true
				found = append(found, p)
			}
		}
		for _, c := range candidates {
			if gameNameMatches(gn, filepath.Base(c)) {
				add(c)
			}
		}
		// Save-Unterordner im Spielordner selbst
		if a.installdir != "" {
			gd := filepath.Join(a.lib, "steamapps", "common", a.installdir)
			if entries, err := os.ReadDir(gd); err == nil {
				for _, e := range entries {
					if e.IsDir() && saveSubfolderNames[strings.ToLower(e.Name())] {
						add(filepath.Join(gd, e.Name()))
					}
				}
			}
		}
		if len(found) > 0 {
			sort.Strings(found)
			out[id] = found
		}
	}
	return out
}

// SteamSaveGames listet die lokalen Steam-Cloud-Speicherstaende:
// userdata\<Konto-ID>\<AppID>\remote bzw. remotecache.vdf direkt im
// AppID-Ordner (Auto-Cloud). Steam-eigene Eintraege (AppID 7, 760)
// werden ausgenommen.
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
	seen := map[string]int{}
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
