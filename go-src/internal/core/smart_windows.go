//go:build windows

package core

import (
	"encoding/binary"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

var (
	procCreateFileW     = syscall.NewLazyDLL("kernel32.dll").NewProc("CreateFileW")
	procDeviceIoControl = syscall.NewLazyDLL("kernel32.dll").NewProc("DeviceIoControl")
	procCloseHandle     = syscall.NewLazyDLL("kernel32.dll").NewProc("CloseHandle")
	procQueryDosDeviceW = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryDosDeviceW")
	procGetTickCount64  = syscall.NewLazyDLL("kernel32.dll").NewProc("GetTickCount64")
)

const (
	ioctlSmartGetVersion      = 0x00074080
	ioctlSmartRcvDriveData    = 0x0007C088
	ioctlStorageQueryProperty = 0x002D1400
	genericRead               = 0x80000000
	genericWrite              = 0x40000000
	openExisting              = 3
)

func openPD(n int) uintptr {
	path, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`\\.\PhysicalDrive%d`, n))
	h, _, _ := procCreateFileW.Call(
		uintptr(unsafe.Pointer(path)),
		uintptr(genericRead|genericWrite), 3 /* read|write share */, 0,
		openExisting, 0, 0)
	return h
}

func ioctl(h uintptr, code uint32, in, out []byte) (int, bool) {
	var ret uint32
	ok, _, _ := procDeviceIoControl.Call(h, uintptr(code),
		uintptr(unsafe.Pointer(&in[0])), uintptr(len(in)),
		uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)),
		uintptr(unsafe.Pointer(&ret)), 0)
	if ok == 0 {
		return 0, false
	}
	return int(ret), true
}

func driveLettersForPD(pdn int) string {
	var out []string
	for c := byte('A'); c <= 'Z'; c++ {
		letter := string(c) + ":"
		buf := make([]uint16, 1024)
		lp, _ := syscall.UTF16PtrFromString(letter)
		r, _, _ := procQueryDosDeviceW.Call(
			uintptr(unsafe.Pointer(lp)),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if r == 0 {
			continue
		}
		s := syscall.UTF16ToString(buf)
		// "\Device\HarddiskVolume3" -> Festplatte zwischen "Harddisk" und "Volume"
		i := strings.Index(s, "Harddisk")
		if i < 0 {
			continue
		}
		rest := s[i+len("Harddisk"):]
		num := 0
		j := 0
		for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
			num = num*10 + int(rest[j]-'0')
			j++
		}
		if num == pdn {
			out = append(out, letter)
		}
	}
	return strings.Join(out, ", ")
}

func pdModel(h uintptr) string {
	in := make([]byte, 8) // STORAGE_PROPERTY_QUERY { PropertyId=0, QueryType=0 }
	out := make([]byte, 1024)
	if _, ok := ioctl(h, ioctlStorageQueryProperty, in, out); !ok {
		return ""
	}
	vendor, product := 0, 0
	if len(out) >= 24 {
		vendor = int(binary.LittleEndian.Uint32(out[12:]))
		product = int(binary.LittleEndian.Uint32(out[16:]))
	}
	get := func(off int) string {
		if off <= 0 || off >= len(out) {
			return ""
		}
		end := off
		for end < len(out) && out[end] != 0 {
			end++
		}
		return strings.TrimSpace(string(out[off:end]))
	}
	return strings.TrimSpace(get(vendor) + " " + get(product))
}

func pdSMART(h uintptr, pdn int) (SMARTDrive, bool) {
	// SENDCMDINPARAMS: cBufferSize@0, IDE-Regs@4, DriveNumber@16
	in := make([]byte, 40)
	binary.LittleEndian.PutUint32(in[0:], 512)
	in[4] = 0xD0 // READ ATTRIBUTES
	in[5] = 1
	in[6] = 1
	in[7] = 0x4F
	in[8] = 0xC2
	in[9] = 0xA0
	in[10] = 0xB0 // SMART
	in[16] = byte(pdn)

	out := make([]byte, 560) // SENDCMDOUTPARAMS (16) + 512 Attribut-Sektor
	if _, ok := ioctl(h, ioctlSmartRcvDriveData, in, out); !ok {
		return SMARTDrive{}, false
	}
	sd := SMARTDrive{Letters: driveLettersForPD(pdn), Model: pdModel(h)}
	base := 16 + 2 // Attribut-Sektor beginnt bei out[16], Header 2 Byte
	for i := 0; i < 30; i++ {
		e := base + i*12
		if e+12 > len(out) {
			break
		}
		id := out[e]
		if id == 0 {
			continue
		}
		raw := out[e+5 : e+11]
		val := int(out[e+3])
		switch id {
		case 0x05:
			sd.Realloc = maxI(int(binary.LittleEndian.Uint32(raw)), val)
		case 0xC5:
			sd.Pending = int(binary.LittleEndian.Uint32(raw))
		case 0xC6:
			sd.Uncorr = int(binary.LittleEndian.Uint32(raw))
		case 0xC2:
			t := int(binary.LittleEndian.Uint16(raw))
			if t == 0 || t > 150 {
				t = val
			}
			if t > 0 && t < 150 {
				sd.TempC = t
			}
		case 0x09:
			sd.PowerOnH = int(binary.LittleEndian.Uint32(raw))
		}
	}
	return sd, true
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// SMARTDrives liest alle erreichbaren ATA-SMART-Daten (Admin).
func SMARTDrives() []SMARTDrive {
	if !IsElevated() {
		return nil
	}
	var out []SMARTDrive
	misses := 0
	for n := 0; n < 32; n++ {
		h := openPD(n)
		if h == uintptr(syscall.InvalidHandle) {
			misses++
			if misses > 3 {
				break
			}
			continue
		}
		misses = 0
		if sd, ok := pdSMART(h, n); ok {
			out = append(out, sd)
		}
		procCloseHandle.Call(h)
	}
	return out
}

// ThermalC liest die max. ACPI-Thermalzonen-Temperatur (Admin, via WMI).
func ThermalC() int {
	if !IsElevated() {
		return 0
	}
	out, err := exec.Command("powershell", "-NoProfile", "-Command",
		"Get-CimInstance -Namespace root/wmi -ClassName MSAcpi_ThermalZoneTemperature | ForEach-Object { $_.CurrentTemperature } | Sort-Object -Descending | Select-Object -First 1").Output()
	if err != nil {
		return 0
	}
	line := strings.TrimSpace(string(out))
	var t float64
	if _, err := fmt.Sscanf(line, "%f", &t); err != nil {
		return 0
	}
	c := int(t/10 - 273.15)
	if c <= 0 || c > 150 {
		return 0
	}
	return c
}

// SleepBlockers listet, was den Ruhezustand gerade blockiert (Admin).
func SleepBlockers() string {
	if !IsElevated() {
		return ""
	}
	out, err := exec.Command("powercfg", "/requests").Output()
	if err != nil {
		return ""
	}
	var sys []string
	inSys := false
	for _, ln := range strings.Split(string(out), "\n") {
		ln = strings.TrimRight(ln, " \r\t")
		if strings.Contains(ln, "SYSTEM:") {
			inSys = true
			continue
		}
		if strings.TrimSpace(ln) == "" {
			inSys = false
			continue
		}
		if inSys && !strings.Contains(ln, "NONE") && strings.TrimSpace(ln) != "" {
			sys = append(sys, strings.TrimSpace(ln))
		}
	}
	return strings.Join(sys, "; ")
}
