package core

import (
	"fmt"
	"strings"
)

// SysInfo = Plattformdaten fuer den System-Check. Null-Felder heissen
// "nicht lesbar" und erzeugen keine Empfehlung.
type SysInfoData struct {
	CPUName   string
	OSVersion string // z. B. "Windows 11 23H2 (Build 22631)"
	PowerPlan string // Name des aktiven Energieplans
}

// Finding = eine Zeile des System-Checks.
// Sev: "ok" (optimal), "warn" (Handlungsbedarf), "info" (Hinweis).
type Finding struct {
	Sev    string
	Title  string
	Detail string
	Action string
}

// RunAudit sammelt alle lesbarbaren Systemdaten und leitet daraus
// personalisierte Empfehlungen ab. Nur was wirklich gelesen werden
// kann, erzeugt auch eine Zeile — keine generischen Platti-Tipps.
func RunAudit() []Finding {
	var out []Finding
	add := func(sev, title, detail, action string) {
		out = append(out, Finding{Sev: sev, Title: title, Detail: detail, Action: action})
	}

	si := SysInfo()
	sb := SMBIOSInfo()
	LoadConfig() // stellt sicher, dass GetConfig() gueltig ist
	cfg := GetConfig()
	drives := ListDrives()

	// ---- Dein System (Info-Block) ----
	if si.CPUName != "" {
		add("info", "CPU: "+si.CPUName, "", "")
	}
	if sb.TotalRAMMB > 0 {
		add("info", fmt.Sprintf("RAM: %.0f GB (%d Riegel, %s)", float64(sb.TotalRAMMB)/1024, len(sb.Dimms), chassisGerman(sb.Chassis)), "", "")
	} else if si.CPUName != "" {
		add("info", "RAM: Speicherdaten nicht lesbar (SMBIOS zu alt)", "", "")
	}
	if si.OSVersion != "" {
		add("info", "Betriebssystem: "+si.OSVersion, "", "")
	}
	if sb.BoardProduct != "" {
		add("info", "Mainboard: "+strings.TrimSpace(sb.BoardVendor+" "+sb.BoardProduct), "", "")
	}
	if sb.BIOSVersion != "" {
		add("info", fmt.Sprintf("BIOS: %s v%s (%s)", sb.BIOSVendor, sb.BIOSVersion, sb.BIOSDate),
			"Bei wiederholten RAM-Rueckfaellen lohnt ein Blick auf die Board-Website: BIOS-Updates verbessern das Speicher-Training deutlich.",
			"")
	}

	// ---- RAM-Takt (XMP/EXPO) ----
	rated, cur := 0, 0
	for _, d := range sb.Dimms {
		if d.RatedMTs > rated {
			rated = d.RatedMTs
		}
		if d.ConfiguredMTs > cur {
			cur = d.ConfiguredMTs
		}
	}
	switch {
	case rated <= 0 || cur <= 0:
		// nichts lesbar — keine Zeile
	case cur < rated-50:
		pct := 100 * (rated - cur) / rated
		add("warn",
			fmt.Sprintf("RAM läuft mit %d MT/s statt möglichen %d MT/s", cur, rated),
			fmt.Sprintf("Dein Speicher-Kit ist für %d MT/s freigegeben (XMP/EXPO-Profil), das Board hat aber auf den JEDEC-Standard (%d MT/s) zurückgesetzt — typisch nach BIOS-Reset oder misslungenem Speicher-Training. Potenziell %d%% mehr Speicherleistung liegen brach.",
				rated, cur, pct),
			"Im BIOS/UEFI das XMP-/EXPO-Profil aktivieren. Fällt der Takt später erneut: BIOS-Update prüfen und Stabilitätstest laufen lassen.")
	case cur >= rated:
		add("ok", fmt.Sprintf("RAM läuft mit Volttakt (%d MT/s)", cur), "XMP/EXPO ist aktiv — optimal.", "")
	}

	// ---- Energieplan ----
	if strings.Contains(strings.ToLower(si.PowerPlan), "spar") || strings.Contains(strings.ToLower(si.PowerPlan), "power saver") {
		add("info",
			"Energieplan „"+si.PowerPlan+"“ ist aktiv",
			"Im Stromsparmodus drosselt Windows CPU und Datenträger — Backups dauern länger.",
			"In den Energieoptionen „Ausbalanciert“ oder eine Leistungsfreundliche Variante wählen.")
	}

	// ---- Platten ----
	var internal, external int
	for _, d := range drives {
		switch d.Kind {
		case "intern":
			internal++
		case "extern":
			external++
		}
	}
	for _, d := range drives {
		fs := strings.ToUpper(strings.TrimSpace(d.FS))
		if d.Kind == "extern" && (strings.Contains(fs, "EXFAT") || strings.Contains(fs, "FAT32")) {
			add("warn",
				fmt.Sprintf("Platte %s ist %s formatiert", d.Path, fs),
				"Dieses Programm unterstützt für Sicherungen nur NTFS (Härtung, Hardlinks, Wiederherstellungspunkte). Eine %s-Platte wird als Ziel abgelehnt.",
				"In der Datenträgerverwaltung in NTFS formatieren (ACHTUNG: alle Daten auf der Platte vorher sichern!)")
		}
		if d.Free > 0 && d.Total > 0 && float64(d.Free)/float64(d.Total) < 0.08 {
			add("warn",
				fmt.Sprintf("Platte %s fast voll (%s von %s frei)", d.Path, HumanBytes(int64(d.Free)), HumanBytes(int64(d.Total))),
				"Unter 8 % freiem Platz wird es für Sicherungspunkte und System-Caches eng.",
				"Alte Wiederherstellungspunkte löschen oder größere Zielplatte anschließen.")
		}
	}
	if external == 0 {
		add("info",
			"Keine externe Platte angeschlossen",
			"Die Kernfunktion (automatisches Backup beim Anstecken) braucht eine externe NTFS-Platte.",
			"Platte anschließen — das Programm erkennt sie automatisch.")
	} else if cfg.TargetPath == "" {
		add("warn",
			"Keine Zielplatte festgelegt",
			"Eine externe Platte ist angeschlossen, aber noch kein Ziel gewählt — automatische Sicherungen laufen ins Leere.",
			"Im Reiter „Backup“ unter Punkt 2 die Platte anklicken.")
	}

	// ---- Autostart ----
	if on, _ := AutostartStatus(); !on {
		add("warn",
			"Autostart ist deaktiviert",
			"Nach einem Neustart läuft das Programm nicht im Hintergrund — Platten-Ansteckungen werden dann nicht bemerkt.",
			"Im Reiter „Backup“ „Mit Windows starten“ anhaken (oder Konsole: BackUpUtilityKonsole.exe -autostart on).")
	} else {
		add("ok", "Autostart aktiv — überlebt Neustarts", "", "")
	}

	// ---- Backup-Einstellungen ----
	if cfg.TargetPath != "" {
		if len(cfg.Excludes) == 0 {
			add("info",
				"Keine Ausschlüsse gesetzt",
				"Der erste Lauf kopiert auch Temp-/Cache-Ordner (z. B. %TEMP%, Browser-Caches) — das kostet Zeit und Platz.",
				"Standard-Ausschlüsse setzen: Quelle auswählen → „Standardordner“-Button.")
		}
		if cfg.KeepHistory < 3 {
			add("info",
				fmt.Sprintf("Nur %d Wiederherstellungspunkte werden aufbewahrt", cfg.KeepHistory),
				"Pro Sicherung entsteht ein Punkt; wenige Punkte bedeuten wenig Zurück-Möglichkeit.",
				"Empfehlung: 5–7 Punkte (Einstellungen unter Punkt 3).")
		}
		if cfg.AutoOnConnect && cfg.AutoMinHours == 0 && len(cfg.TargetPath) > 0 {
			// Ziel intern? Dann ist das der bekannte Hinweis
			for _, d := range drives {
				if d.Path != "" && strings.EqualFold(d.Path[:1], cfg.TargetPath[:1]) && d.Kind == "intern" {
					add("info",
						"Auto-Backup bei JEDem Anstecken — bei interner Platte unrelevant",
						"Interne Platten sind immer „angesteckt“; das Intervall entscheidet.",
						"„Auto-Backup höchstens alle (Stunden)“ auf z. B. 24 setzen, wenn das Ziel intern liegt.")
					break
				}
			}
		}
	}

	// ---- Ziel-Frage ganz unten ----
	if cfg.TargetPath != "" {
		add("ok", fmt.Sprintf("Ziel festgelegt: %s — System bereit", cfg.TargetPath), "", "")
	}

	return out
}

func chassisGerman(s string) string {
	if s == "" {
		return "Gehäusetyp unbekannt"
	}
	return s
}

// RenderFinding macht aus einem Finding die Listenzeilen (Icon, Titel,
// umgebrochene Detail-Zeilen, Aktions-Zeile, Leerzeile).
func RenderFinding(f Finding, wrap int) []string {
	var rows []string
	switch f.Sev {
	case "ok":
		rows = append(rows, "✓ "+f.Title)
	case "warn":
		rows = append(rows, "⚠ "+f.Title)
	default:
		rows = append(rows, "ℹ "+f.Title)
	}
	if f.Detail != "" {
		rows = append(rows, wrapText(f.Detail, wrap)...)
	}
	if f.Action != "" {
		for i, l := range wrapText("→ "+f.Action, wrap) {
			if i == 0 {
				rows = append(rows, "   "+l)
			} else {
				rows = append(rows, "     "+l)
			}
		}
	}
	rows = append(rows, "")
	return rows
}

func wrapText(s string, width int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	line := ""
	for _, w := range words {
		if line == "" {
			line = w
		} else if len(line)+1+len(w) <= width {
			line += " " + w
		} else {
			lines = append(lines, line)
			line = w
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// AuditSummary fasst die Zeilen eines Berichts für die Kopfzeile zusammen.
func AuditSummary(rows []string) string {
	warn, ok, info := 0, 0, 0
	for _, r := range rows {
		switch {
		case strings.HasPrefix(r, "⚠"):
			warn++
		case strings.HasPrefix(r, "✓"):
			ok++
		case strings.HasPrefix(r, "ℹ"):
			info++
		}
	}
	if warn == 0 {
		return fmt.Sprintf("Keine dringenden Probleme — %d Punkt(e) optimal, %d Hinweis(e).", ok, info)
	}
	return fmt.Sprintf("%d Verbesserung(en) gefunden, %d Punkt(e) optimal, %d Hinweis(e) — siehe ⚠-Zeilen.", warn, ok, info)
}
