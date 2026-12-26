//go:build windows

package core

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

var procGetSystemFirmwareTable = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemFirmwareTable")

// RAMDimms liest die Speicherriegel aus der SMBIOS-Firmware-Tabelle
// (keine Adminrechte nötig). ConfiguredMTs 0 = Board liefert den Wert
// nicht (sehr alte SMBIOS-Versionen < 2.8, vor ~2011).
func RAMDimms() []DIMM {
	// Provider-ID 'RSMB' = 0x52534D42
	ret, _, _ := procGetSystemFirmwareTable.Call(0x52534D42, 0, 0, 0)
	if ret == 0 || ret > 1<<20 {
		return nil
	}
	buf := make([]byte, ret)
	ret2, _, _ := procGetSystemFirmwareTable.Call(0x52534D42, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if ret2 == 0 || int(ret2) < 8 {
		return nil
	}
	// RawSMBIOSData: 4 Byte Header + DWORD Length + Tabelle
	data := buf[8:int(ret2)]
	var out []DIMM
	o := 0
	for o+4 <= len(data) {
		typ := int(data[o])
		l := int(data[o+1])
		if l < 4 || o+l > len(data) {
			break
		}
		if typ == 127 { // Ende der Tabelle
			break
		}
		if typ == 17 && l >= 0x22 {
			size := binary.LittleEndian.Uint16(data[o+0x0C:])
			rated := binary.LittleEndian.Uint16(data[o+0x15:])
			cfg := binary.LittleEndian.Uint16(data[o+0x20:])
			if size > 0 && cfg > 0 { // size 0 = nicht bestückter Slot
				out = append(out, DIMM{
					Locator:       smbString(data, o+l, int(data[o+0x10])),
					RatedMTs:      int(rated),
					ConfiguredMTs: int(cfg),
				})
			}
		}
		// Struktur + anschließende Strings (Doppel-NUL-Ende) überspringen
		o += l
		for o < len(data)-1 && !(data[o] == 0 && data[o+1] == 0) {
			o++
		}
		o += 2
	}
	return out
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
			break // Ende der String-Tabelle
		}
	}
	return ""
}
