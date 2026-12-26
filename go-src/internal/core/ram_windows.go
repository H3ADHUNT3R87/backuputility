//go:build windows

package core

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

var procGetSystemFirmwareTable = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemFirmwareTable")

// smbTable holt die komplette SMBIOS-Tabelle.
func smbTable() []byte {
	ret, _, _ := procGetSystemFirmwareTable.Call(0x52534D42, 0, 0, 0) // 'RSMB'
	if ret == 0 || ret > 1<<20 {
		return nil
	}
	buf := make([]byte, ret)
	ret2, _, _ := procGetSystemFirmwareTable.Call(0x52534D42, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if ret2 == 0 || int(ret2) < 8 {
		return nil
	}
	return buf[8:int(ret2)] // RawSMBIOSData: 4 Byte Header + DWORD Length
}

// smbString holt die idx-te (1-basiert) NUL-terminierte Zeichenkette ab off.
func smbString(data []byte, off, idx int) string {
	if idx == 0 {
		return ""
	}
	n := 0
	for off < len(data) {
		start := off
		for off < len(data) && data[off] != 0 {
			off++
		}
		if off > start {
			n++
			if n == idx {
				return string(data[start:off])
			}
		}
		off++
		if off < len(data) && data[off] == 0 {
			break
		}
	}
	return ""
}

// SMBIOSInfo liest die relevante Struktur-Tabelle in einem Durchlauf.
func SMBIOSInfo() SMBIOS {
	data := smbTable()
	var si SMBIOS
	o := 0
	for o+4 <= len(data) {
		typ := int(data[o])
		l := int(data[o+1])
		if l < 4 || o+l > len(data) {
			break
		}
		if typ == 127 {
			break
		}
		strOff := o + l
		switch typ {
		case 0: // BIOS
			if l >= 0x12 {
				si.BIOSVendor = smbString(data, strOff, int(data[o+0x04]))
				si.BIOSVersion = smbString(data, strOff, int(data[o+0x05]))
				si.BIOSDate = smbString(data, strOff, int(data[o+0x08]))
			}
		case 2: // Mainboard
			if l >= 0x08 {
				si.BoardVendor = smbString(data, strOff, int(data[o+0x04]))
				si.BoardProduct = smbString(data, strOff, int(data[o+0x05]))
			}
		case 3: // Gehaeuse
			if l >= 0x0E {
				si.Chassis = chassisName(int(data[o+0x0E] & 0x7F))
			}
		case 17: // Speicherriegel
			if l >= 0x16 {
				size := binary.LittleEndian.Uint16(data[o+0x0C:])
				rated := binary.LittleEndian.Uint16(data[o+0x15:])
				cfg := binary.LittleEndian.Uint16(data[o+0x20:])
				extended := binary.LittleEndian.Uint32(data[o+0x1C:])
				if size > 0 && cfg > 0 {
					mb := int(size)
					if size == 0x8000 && extended > 0 {
						mb = int(extended)
					}
					si.TotalRAMMB += mb
					si.Dimms = append(si.Dimms, DIMM{
						Locator:       smbString(data, strOff, int(data[o+0x10])),
						RatedMTs:      int(rated),
						ConfiguredMTs: int(cfg),
					})
				}
			}
		}
		// Struktur + String-Tabelle (Doppel-NUL-Ende) ueberspringen
		o += l
		for o < len(data)-1 && !(data[o] == 0 && data[o+1] == 0) {
			o++
		}
		o += 2
	}
	return si
}

func chassisName(t int) string {
	switch t {
	case 3, 4, 5, 6, 7, 15, 16, 17:
		return "Desktop"
	case 8, 9, 10, 11, 12, 14, 30, 31, 32:
		return "Laptop/All-in-One"
	case 23:
		return "Rack-Server"
	default:
		if t > 0 {
			return "unbekannt"
		}
		return ""
	}
}

// RAMDimms (kompatibel zur alten API, genutzt von Wächter + Konsole).
func RAMDimms() []DIMM { return SMBIOSInfo().Dimms }
