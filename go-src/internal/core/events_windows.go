//go:build windows

package core

import (
	"os/exec"
	"strings"
	"time"
)

func wevQuery(xpath string) (int, string) {
	out, err := exec.Command("wevtutil", "qe", "System", "/q:"+xpath,
		"/c:500", "/rd:true", "/f:xml").Output()
	if err != nil {
		return 0, ""
	}
	s := string(out)
	n := strings.Count(s, "Event xmlns")
	last := ""
	if i := strings.Index(s, `SystemTime="`); i >= 0 {
		rest := s[i+len(`SystemTime="`):]
		if len(rest) >= 16 {
			if t, err2 := time.Parse("2006-01-02T15:04", rest[:16]); err2 == nil {
				last = t.Format("02.01. 15:04")
			}
		}
	}
	return n, last
}

// HardwareEvents30d liest die Ereignis-Zaehler der letzten 30 Tage.
func HardwareEvents30d() HardwareEvents {
	var ev HardwareEvents
	if _, err := exec.LookPath("wevtutil"); err != nil {
		return ev
	}
	ev.WHEA, ev.WHEALast = wevQuery("*[System[Provider[@Name='Microsoft-Windows-WHEA-Logger'] and TimeCreated[timediff(@SystemTime) <= 2592000000]]]")
	ev.Dirty, ev.DirtyLast = wevQuery("*[System[Provider[@Name='Microsoft-Windows-Kernel-Power'] and (EventID=41) and TimeCreated[timediff(@SystemTime) <= 2592000000]]]")
	return ev
}
