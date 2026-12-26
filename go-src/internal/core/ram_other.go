//go:build !windows

package core

// RAMDimms: auf Nicht-Windows gibt es keine SMBIOS-Firmware-Tabelle.
func RAMDimms() []DIMM { return nil }
