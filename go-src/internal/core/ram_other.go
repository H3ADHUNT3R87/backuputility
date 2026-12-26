//go:build !windows

package core

// RAMDimms: auf Nicht-Windows gibt es keine SMBIOS-Firmware-Tabelle.
func RAMDimms() []DIMM { return nil }

// SMBIOSInfo: auf Nicht-Windows gibt es keine SMBIOS-Firmware-Tabelle.
func SMBIOSInfo() SMBIOS { return SMBIOS{} }
