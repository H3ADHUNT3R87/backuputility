//go:build windows

package main

import (
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// writeUninstallKey legt den "Apps & Features"-Eintrag an bzw.
// aktualisiert ihn nach einem Update (DisplayVersion bleibt aktuell,
// UninstallString zeigt auf BackUpUtilityUninstall.exe).
func writeUninstallKey(dir, ver string) {
	if k, _, err := registry.CreateKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Uninstall\BackUpUtility`, registry.SET_VALUE); err == nil {
		defer k.Close()
		k.SetStringValue("DisplayName", "BackUp Utility")
		k.SetStringValue("DisplayVersion", ver)
		k.SetStringValue("Publisher", "BackUp Utility")
		k.SetStringValue("InstallLocation", dir)
		k.SetStringValue("DisplayIcon", filepath.Join(dir, "BackUpUtility.exe")+",0")
		k.SetStringValue("UninstallString", "\""+filepath.Join(dir, "BackUpUtilityUninstall.exe")+"\"")
		k.SetDWordValue("NoModify", 1)
		k.SetDWordValue("NoRepair", 1)
		k.SetDWordValue("EstimatedSize", 28000)
	}
}
