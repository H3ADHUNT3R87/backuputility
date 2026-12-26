package main

import (
	"flag"
	"fmt"
	"os"

	"backuputility/internal/core"
)

var version = "1.13.2"

func main() {
	showVersion := flag.Bool("version", false, "Version anzeigen")
	backupNow := flag.Bool("backupnow", false, "Sofort ein Backup starten und beenden")
	autostartFlag := flag.String("autostart", "", "on|off|status - Autostart mit Windows")
	watch := flag.Bool("watch", false, "Ueberwachung starten (Strg+C beendet)")
	ram := flag.Bool("ram", false, "RAM-Takte anzeigen (SMBIOS)")
	audit := flag.Bool("audit", false, "System-Check: personalisierte Empfehlungen anzeigen")
	steam := flag.Bool("steam", false, "Steam-Speicherstände auflisten (userdata/remote)")
	flag.Parse()

	if *steam {
		games := core.SteamSaveGames()
		installed := core.SteamInstalledGames()
		if len(installed) == 0 && len(games) == 0 {
			fmt.Println("Kein Steam gefunden — Steam mindestens einmal starten.")
			return
		}
		saveMap := map[string]core.SteamGame{}
		for _, g := range games {
			saveMap[g.AppID] = g
		}
		extSaves := core.SteamExternalSaves()
		instMap := map[string]bool{}
		var total int64
		withSaves := 0
		fmt.Printf("Steam (%d installierte Spiele):\n", len(installed))
		for _, g := range installed {
			instMap[g.AppID] = true
			if sg, ok := saveMap[g.AppID]; ok {
				fmt.Printf("  ✓ %-44s [%7s]  %9.1f MB\n", g.Name, g.AppID, float64(sg.SizeBytes)/1e6)
				total += sg.SizeBytes
				withSaves++
			} else {
				fmt.Printf("  · %-44s [%7s]  keine userdata-Saves\n", g.Name, g.AppID)
				for _, d := range extSaves[g.AppID] {
					fmt.Printf("        → Saves: %s\n", d)
				}
			}
		}
		for _, g := range games {
			if !instMap[g.AppID] {
				fmt.Printf("  · AppID %-38s [%7s]  %9.1f MB (nicht installiert)\n", "", g.AppID, float64(g.SizeBytes)/1e6)
			}
		}
		fmt.Printf("  Zusammen lokale Saves: %.2f GB (%d Spiele)\n", float64(total)/1e9, withSaves)
		fmt.Println("  Ordner:", core.SteamDir()+"\\userdata")
		return
	}

	if *audit {
		fmt.Println("========== System-Check ==========")
		warn := 0
		for _, f := range core.RunAudit() {
			switch f.Sev {
			case "warn":
				fmt.Print("⚠ ")
				warn++
			case "ok":
				fmt.Print("✓ ")
			default:
				fmt.Print("ℹ ")
			}
			fmt.Println(f.Title)
			if f.Detail != "" {
				fmt.Println("   " + f.Detail)
			}
			if f.Action != "" {
				fmt.Println("   → " + f.Action)
			}
			fmt.Println()
		}
		if warn > 0 {
			fmt.Printf("==== Ende: %d Verbesserung(en) gefunden ====\n", warn)
		} else {
			fmt.Println("==== Ende: keine dringenden Probleme ====")
		}
		return
	}

	if *ram {
		dimms := core.RAMDimms()
		if len(dimms) == 0 {
			fmt.Println("Keine Speicherdaten verfügbar (nur Windows mit SMBIOS >= 2.8).")
			return
		}
		fmt.Println("RAM-Riegel (SMBIOS Typ 17):")
		for _, d := range dimms {
			suffix := ""
			if d.RatedMTs > 0 && d.ConfiguredMTs > 0 && d.ConfiguredMTs < d.RatedMTs-50 {
				suffix = "  ⚠ Fallback! (XMP/EXPO im BIOS aktivieren?)"
			}
			fmt.Printf("  %-18s maximal %4d MT/s — läuft mit %4d MT/s%s\n", d.Locator, d.RatedMTs, d.ConfiguredMTs, suffix)
		}
		return
	}

	if *showVersion {
		fmt.Printf("BackUp Utility Konsole v%s\n", version)
		return
	}

	if *autostartFlag != "" {
		switch *autostartFlag {
		case "on":
			if err := core.AutostartSet(); err != nil {
				fmt.Println("Fehler:", err)
				os.Exit(1)
			}
			fmt.Println("OK - Autostart aktiviert (unsichtbar im Hintergrund).")
		case "off":
			if err := core.AutostartRemove(); err != nil {
				fmt.Println("(Hinweis:", err, ")")
			}
			fmt.Println("OK - Autostart deaktiviert.")
		case "status":
			on, _ := core.AutostartStatus()
			fmt.Println("Autostart:", map[bool]string{true: "AN", false: "AUS"}[on])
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

	if *watch {
		core.LoadConfig()
		fmt.Println("Ueberwachung aktiv - Platte anstecken startet das Backup automatisch (Strg+C beendet).")
		core.StartWatcher()
		select {}
	}

	fmt.Println("BackUp Utility Konsole v" + version)
	fmt.Println("Befehle:")
	fmt.Println("  -backupnow          sofort sichern")
	fmt.Println("  -watch              Ueberwachung starten")
	fmt.Println("  -autostart on|off|status")
	fmt.Println("  -version")
}
