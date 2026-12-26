//go:build windows

package core

import (
	"os/exec"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func SysInfo() SysInfoData {
	var si SysInfoData

	if k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE); err == nil {
		if v, _, err2 := k.GetStringValue("ProcessorNameString"); err2 == nil {
			si.CPUName = strings.TrimSpace(v)
		}
		k.Close()
	}

	if k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE); err == nil {
		name, _, _ := k.GetStringValue("ProductName")
		display, _, _ := k.GetStringValue("DisplayVersion")
		build, _, _ := k.GetStringValue("CurrentBuild")
		ver := strings.TrimSpace(name)
		if display != "" {
			ver += " " + display
		}
		if build != "" {
			ver += " (Build " + build + ")"
		}
		si.OSVersion = ver
		k.Close()
	}

	if h, _, _ := procGetTickCount64.Call(); h > 0 {
		si.UptimeMin = int64(h / 60000000000)
	}
	for _, key := range []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`,
	} {
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.QUERY_VALUE); err == nil {
			k.Close()
			si.PendingReboot = true
			break
		}
	}

	if out, err := exec.Command("powercfg", "/getactivescheme").Output(); err == nil {
		if idx := strings.Index(string(out), " ("); idx >= 0 {
			si.PowerPlan = strings.TrimSpace(string(out)[idx+2:])
			si.PowerPlan = strings.TrimRight(si.PowerPlan, ") \r\n")
		}
	}

	return si
}
