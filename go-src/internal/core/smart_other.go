//go:build !windows

package core

// Auf Nicht-Windows keine SMART-/Temperatur-/Ruhezustands-Daten.
func SMARTDrives() []SMARTDrive { return nil }
func ThermalC() int             { return 0 }
func SleepBlockers() string     { return "" }
