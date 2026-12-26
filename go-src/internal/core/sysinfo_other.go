//go:build !windows

package core

// SysInfo: auf Nicht-Windows gibt es keine Registry/powercfg.
func SysInfo() SysInfoData { return SysInfoData{} }
