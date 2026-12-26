package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// DIMM = ein erkannter Speicherriegel (SMBIOS Typ 17).
type DIMM struct {
	Locator       string // Slot-Beschreibung des Boards
	RatedMTs      int    // maximaler Modultakt (bei 6000er-Kits: das XMP/EXPO-Profil)
	ConfiguredMTs int    // Takt, mit dem der Riegel GERADE läuft
}

// RAMWatchState = letzter bekannter RAM-Takt (liegt als ram_watch.json
// im Programmordner und überlebt Updates).
type RAMWatchState struct {
	MaxConfigured int    `json:"max_configured_mts"`
	MaxRated      int    `json:"max_rated_mts"`
	When          string `json:"when"`
}

// RAMEvent beschreibt eine Takt-Änderung gegenüber dem letzten Stand.
type RAMEvent struct {
	Kind  string // "first", "none", "fallback", "raise"
	Prev  int
	Cur   int
	Rated int
}

// SMBIOS = aus der Firmware-Tabelle gelesene Systemdaten (keine
// Adminrechte noetig). Alle Felder leer/0, wenn nicht lesbar.
type SMBIOS struct {
	BIOSVendor   string
	BIOSVersion  string
	BIOSDate     string // mm/dd/yyyy, wie vom Hersteller angegeben
	BoardVendor  string
	BoardProduct string
	Chassis      string // "Desktop", "Laptop", ... (SMBIOS Typ 3)
	Dimms        []DIMM
	TotalRAMMB   int
}

func ramWatchPath() string { return filepath.Join(ExeDir(), "ram_watch.json") }

func readRAMWatch() RAMWatchState {
	var s RAMWatchState
	if b, err := os.ReadFile(ramWatchPath()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

// RAMWatchCheck vergleicht den aktuell konfigurierten RAM-Takt mit dem
// letzten Stand und meldet Fallbacks (z. B. Rückfall von XMP/EXPO auf
// den JEDEC-Standard nach BIOS-Reset/Speicher-Training). Windows
// zeichnet solche Fallbacks NICHT im Event-Log auf — der Wächter
// erkennt sie daher durch Beobachtung. 50 MT/s Toleranz gegen
// Rundungsdifferenzen.
func RAMWatchCheck() RAMEvent {
	cur, rated := 0, 0
	for _, d := range RAMDimms() {
		if d.ConfiguredMTs > cur {
			cur = d.ConfiguredMTs
		}
		if d.RatedMTs > rated {
			rated = d.RatedMTs
		}
	}
	if cur <= 0 {
		return RAMEvent{Kind: "none"}
	}
	st := readRAMWatch()
	ev := RAMEvent{Kind: "none", Prev: st.MaxConfigured, Cur: cur, Rated: rated}
	switch {
	case st.MaxConfigured <= 0:
		ev.Kind = "first"
	case cur < st.MaxConfigured-50:
		ev.Kind = "fallback"
	case cur > st.MaxConfigured+50:
		ev.Kind = "raise"
	}
	if st.MaxConfigured != cur || st.MaxRated != rated {
		st.MaxConfigured = cur
		st.MaxRated = rated
		st.When = time.Now().Format("2006-01-02 15:04:05")
		if b, err := json.MarshalIndent(st, "", "  "); err == nil {
			_ = os.WriteFile(ramWatchPath(), b, 0644)
		}
	}
	return ev
}
