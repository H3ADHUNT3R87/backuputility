//go:build windows

package core

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

const (
	driveRemovable = 2
	driveFixed     = 3
	driveRemote    = 4
	driveCDROM     = 5
)

// driveKind uebersetzt den Windows-Laufwerkstyp in einen Klartext
// fuer die Oberflaeche (intern / extern / Netzlaufwerk).
func driveKind(dtype uint32) string {
	switch dtype {
	case driveRemovable:
		return "extern"
	case driveFixed:
		return "intern"
	case driveRemote:
		return "Netzlaufwerk"
	}
	return ""
}

// ListDrives enumeriert alle Laufwerke ueber die Windows-API
// (Typ, Volume-Label, Dateisystem wie NTFS/exFAT, freier Speicher).
func ListDrives() []Drive {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	pGetLogicalDrives := k32.NewProc("GetLogicalDrives")
	pGetDriveTypeW := k32.NewProc("GetDriveTypeW")
	pGetVolumeInformationW := k32.NewProc("GetVolumeInformationW")
	pGetDiskFreeSpaceExW := k32.NewProc("GetDiskFreeSpaceExW")

	maskRaw, _, _ := pGetLogicalDrives.Call()
	mask := uint32(maskRaw)

	var out []Drive
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + ":\\"
		rootPtr, err := syscall.UTF16PtrFromString(root)
		if err != nil {
			continue
		}
		dt, _, _ := pGetDriveTypeW.Call(uintptr(unsafe.Pointer(rootPtr)))
		dtype := uint32(dt)
		if dtype == 0 || dtype == 1 || dtype == driveCDROM {
			continue // nicht verfuegbar oder CD/DVD-Laufwerk
		}
		label := make([]uint16, 128)
		fsName := make([]uint16, 64)
		var serial uint32
		pGetVolumeInformationW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&label[0])),
			uintptr(len(label)),
			uintptr(unsafe.Pointer(&serial)),
			0, 0,
			uintptr(unsafe.Pointer(&fsName[0])),
			uintptr(len(fsName)),
		)
		var freeToCaller, total, freeTotal uint64
		pGetDiskFreeSpaceExW.Call(
			uintptr(unsafe.Pointer(rootPtr)),
			uintptr(unsafe.Pointer(&freeToCaller)),
			uintptr(unsafe.Pointer(&total)),
			uintptr(unsafe.Pointer(&freeTotal)),
		)
		out = append(out, Drive{
			Path:      root,
			Label:     strings.TrimSpace(syscall.UTF16ToString(label)),
			FS:        strings.TrimSpace(syscall.UTF16ToString(fsName)),
			Removable: dtype == driveRemovable,
			Kind:      driveKind(dtype),
			Free:      freeTotal,
			Total:     total,
		})
	}
	return out
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func AutostartSet() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return exec.Command("reg", "add", runKey, "/v", "BackUpUtility",
		"/t", "REG_SZ", "/d", `"`+exe+`"`, "/f").Run()
}

func AutostartRemove() error {
	return exec.Command("reg", "delete", runKey, "/v", "BackUpUtility", "/f").Run()
}

func AutostartStatus() (bool, error) {
	out, err := exec.Command("reg", "query", runKey, "/v", "BackUpUtility").Output()
	if err != nil {
		return false, nil
	}
	return strings.Contains(string(out), "BackUpUtility"), nil
}

func OpenPath(p string) error {
	return exec.Command("explorer", p).Start()
}

func OpenBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
