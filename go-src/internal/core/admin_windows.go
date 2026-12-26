//go:build windows

package core

import "golang.org/x/sys/windows"

// IsElevated meldet, ob der Prozess mit Admin-Rechten laeuft.
// Nur dann: SMART-Daten, Temperaturen, Ruhezustands-Blocker.
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}
