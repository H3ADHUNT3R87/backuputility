//go:build !windows

package core

// HardwareEvents30d: auf Nicht-Windows gibt es kein wevtutil.
func HardwareEvents30d() HardwareEvents { return HardwareEvents{} }
