//go:build !windows

package main

// Linux-CLI-Fassung: nur zum Testen der Installations-Pipeline
// (Windows hat unten dieselbe Logik in einer GUI).

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func main() {
	repo := flag.String("repo", "", "GitHub-Repository (benutzer/repository)")
	dest := flag.String("dest", "./installiert", "Zielordner")
	flag.Parse()
	fmt.Println("BackUp Utility Setup (Test-CLI) v" + setupVersion)

	zipURL, ver, err := FetchLatestRelease(*repo)
	if err != nil {
		fmt.Println("❌", err)
		os.Exit(1)
	}
	fmt.Println("Neueste Version:", ver)
	fmt.Println("Download:", zipURL)

	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("bpu_setup_%d.zip", time.Now().UnixNano()))
	if err := DownloadFile(zipURL, tmp, func(pct float64, got, total int64) {
		fmt.Printf("\r%.1f MB / %.1f MB (%3d%%)", float64(got)/1e6, float64(total)/1e6, int(pct*100))
	}); err != nil {
		fmt.Println("\n❌ Download:", err)
		os.Exit(1)
	}
	fmt.Println("\nEntpacke nach", *dest, "...")
	if err := InstallZip(tmp, *dest, func(pct float64, done, total int) {
		fmt.Printf("\rDatei %d/%d (%3d%%)      ", done, total, int(pct*100))
	}); err != nil {
		fmt.Println("\n❌ Installieren:", err)
		os.Exit(1)
	}
	os.Remove(tmp)
	fmt.Println("\n✅ Installiert in", *dest)
}
