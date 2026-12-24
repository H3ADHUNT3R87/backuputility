//go:build !windows

package main

import (
	"fmt"

	"backuputility/internal/core"
)

// runGUI: Fallback ohne Windows (nur fuer Entwicklung/Tests) -
// startet die Ueberwachung ohne Fenster und blockiert.
func runGUI(hidden bool) {
	core.LoadConfig()
	fmt.Println("BackUp Utility — Testmodus ohne Windows-GUI (Ueberwachung aktiv, Strg+C beendet), hidden =", hidden)
	core.StartWatcher()
	select {}
}

// acquireSingleInstance: auf Nicht-Windows gibt es nur eine Instanz.
func acquireSingleInstance() bool { return true }
