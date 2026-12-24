//go:build !windows

package core

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// ListDrives: Fallback fuer Tests unter Linux/macOS - scannt uebliche
// Mount-Verzeichnisse. Unter Windows wird die WinAPI verwendet.
func ListDrives() []Drive {
	var out []Drive
	seen := map[string]bool{}
	add := func(p, label string) {
		if seen[p] {
			return
		}
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			return
		}
		seen[p] = true
		d := Drive{Path: p, Label: label, Removable: true, Kind: "extern"}
		var s syscall.Statfs_t
		if err := syscall.Statfs(p, &s); err == nil {
			d.Free = uint64(s.Bavail) * uint64(s.Bsize)
			d.Total = uint64(s.Blocks) * uint64(s.Bsize)
		}
		out = append(out, d)
	}
	for _, base := range []string{"/media", "/mnt", "/run/media"} {
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			p := filepath.Join(base, e.Name())
			if !e.IsDir() {
				continue
			}
			add(p, e.Name())
			if sub, err := os.ReadDir(p); err == nil {
				for _, s2 := range sub {
					if s2.IsDir() {
						add(filepath.Join(p, s2.Name()), s2.Name())
					}
				}
			}
		}
	}
	return out
}

func AutostartSet() error { return errors.New("Autostart gibt es nur unter Windows") }
func AutostartRemove() error {
	return errors.New("Autostart gibt es nur unter Windows")
}
func AutostartStatus() (bool, error) { return false, nil }
func OpenPath(p string) error {
	return exec.Command("xdg-open", p).Start()
}
func OpenBrowser(url string) error {
	return exec.Command("xdg-open", url).Start()
}
