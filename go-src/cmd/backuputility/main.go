package main

import (
	"flag"
	"fmt"
	"os"

	"backuputility/internal/core"
)

var version = "1.7.10"

func main() {
	showVersion := flag.Bool("version", false, "Version anzeigen und beenden")
	backupNow := flag.Bool("backupnow", false, "Sofort ein Backup starten und beenden")
	autostartFlag := flag.String("autostart", "", "on|off|status - Autostart mit Windows (unsichtbar im Hintergrund)")
	hidden := flag.Bool("hidden", false, "Fuer Autostart: startet unsichtbar (nur Tray-Symbol)")
	flag.Parse()

	if *showVersion {
		fmt.Printf("BackUp Utility v%s\n", version)
		return
	}

	if *autostartFlag != "" {
		switch *autostartFlag {
		case "on":
			if err := core.AutostartSet(); err != nil {
				fmt.Println("Fehler:", err)
				os.Exit(1)
			}
			fmt.Println("OK - BackUp Utility startet kuenftig automatisch mit Windows (unsichtbar, nur Tray-Symbol).")
		case "off":
			if err := core.AutostartRemove(); err != nil {
				fmt.Println("(Hinweis:", err, ")")
			}
			fmt.Println("OK - Autostart deaktiviert.")
		case "status":
			on, _ := core.AutostartStatus()
			if on {
				fmt.Println("Autostart: AN")
			} else {
				fmt.Println("Autostart: AUS")
			}
		default:
			fmt.Println("Unbekannter Wert. Erlaubt: on, off, status")
			os.Exit(1)
		}
		return
	}

	if *backupNow {
		cfg := core.LoadConfig()
		target := core.FindTargetDrive(cfg)
		if target == "" {
			fmt.Println("Zielplatte nicht gefunden - ist sie angeschlossen?")
			os.Exit(1)
		}
		fmt.Printf("Backup nach %s wird gestartet ...\n", target)
		res, err := core.RunBackup(cfg, target, "manuell")
		if err != nil {
			fmt.Println("Fehler:", err)
			os.Exit(1)
		}
		fmt.Printf("-> %s: %d kopiert, %d unveraendert, %d Fehler (%.1f s)\n",
			res.Result, res.Copied, res.Skipped, res.Errors, res.DurationSec)
		if res.Errors > 0 {
			os.Exit(2)
		}
		return
	}

	if !acquireSingleInstance() {
		return
	}

	runGUI(*hidden)
}
