package core

import (
	"os"
	"runtime"
	"strings"
)

// Drive beschreibt ein Laufwerk fuer Weboberflaeche und Zielsuche.
type Drive struct {
	Path      string `json:"path"`
	Label     string `json:"label"`
	FS        string `json:"fs"` // z. B. NTFS, exFAT, FAT32
	Removable bool   `json:"removable"`
	Kind      string `json:"kind"` // intern / extern / Netzlaufwerk
	Free      uint64 `json:"free"`
	Total     uint64 `json:"total"`
}

func normalizeTargetPath(p string) string {
	p = strings.TrimSpace(p)
	if runtime.GOOS == "windows" && len(p) == 2 && p[1] == ':' {
		p += "\\"
	}
	return p
}

// FindTargetDrive sucht die konfigurierte Zielplatte:
// 1. ueber Laufwerkspfad (z. B. E:\)
// 2. ueber Volume-Label (falls Windows den Buchstaben wechselt)
func FindTargetDrive(cfg *Config) string {
	tp := normalizeTargetPath(cfg.TargetPath)
	if tp == "" {
		return ""
	}
	drives := ListDrives()
	for _, d := range drives {
		if strings.EqualFold(d.Path, tp) {
			return d.Path
		}
	}
	label := strings.ToLower(strings.TrimSpace(cfg.TargetLabel))
	if label != "" && label != "(kein label)" && label != "ohne name" {
		for _, d := range drives {
			if strings.ToLower(strings.TrimSpace(d.Label)) == label {
				return d.Path
			}
		}
	}
	// Linux-Testmodus: konfigurierter Ordner direkt verwenden
	if runtime.GOOS != "windows" {
		if st, err := os.Stat(tp); err == nil && st.IsDir() {
			return tp
		}
	}
	return ""
}
