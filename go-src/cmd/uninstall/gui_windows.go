//go:build windows

package main

// BackUp Utility — Deinstallation (BackUpUtilityUninstall.exe):
// liegt im Programmordner und entfernt alles, was das Programm/
// Setup hinterlegt hat:
//   - laufende Programmteile (werden beendet)
//   - Autostart-Eintrag (HKCU ...\Run "BackUpUtility")
//   - "Apps & Features"-Eintrag (HKCU ...\Uninstall\BackUpUtility)
//   - Programmdateien im eigenen Ordner (via Temp-Helper, damit das
//     nicht mehr laufende Original-EXE sich selbst mit loeschen kann)
// Standard: Einstellungen (config.json, backup_log.txt, ram_watch.json)
// und die Wiederherstellungspunkte auf der Zielplatte BLEIBEN erhalten —
// beides optional per Haken.
// Kein Admin noetig: alles liegt unter HKCU und im Benutzerordner.

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"golang.org/x/sys/windows/registry"
)

var (
	colBG     = walk.RGB(0x0b, 0x12, 0x20)
	colCard   = walk.RGB(0x13, 0x1c, 0x33)
	colField  = walk.RGB(0x1b, 0x25, 0x40)
	colText   = walk.RGB(0xe4, 0xea, 0xf5)
	colMuted  = walk.RGB(0x93, 0xa4, 0xbd)
	colAccent = walk.RGB(0xa7, 0x8b, 0xff)
	colGreen  = walk.RGB(0x4a, 0xde, 0x80)
	colRed    = walk.RGB(0xf8, 0x71, 0x71)
	colAmber  = walk.RGB(0xfb, 0xbf, 0x24)
)

var setWindowThemeProc = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")

func darkTheme(w walk.Widget) {
	name, _ := syscall.UTF16PtrFromString("DarkMode_Explorer")
	setWindowThemeProc.Call(uintptr(w.Handle()), uintptr(unsafe.Pointer(name)), 0)
}

// Benutzer-Datendateien, die standardmaessig erhalten bleiben
var userDataFiles = map[string]bool{
	"config.json":    true,
	"backup_log.txt": true,
	"ram_watch.json": true,
}

func main() {
	// Panik-Netz: sollte beim Start etwas schiefgehen, zeigen wir die
	// Fehlermeldung in einem nativen Fenster und schreiben eine Logdatei
	// — statt unsichtbar zu sterben (klassisches GUI-EXE-Problem).
	defer func() {
		if r := recover(); r != nil {
			msg := "BackUp Utility Deinstallation — Startfehler:\n" + fmt.Sprint(r) +
				"\n\nDetails stehen in:\n" + filepath.Join(os.TempDir(), "BackUpUtility_uninstall_error.txt")
			if f, err := os.Create(filepath.Join(os.TempDir(), "BackUpUtility_uninstall_error.txt")); err == nil {
				fmt.Fprintf(f, "%v\n", r)
				f.Close()
			}
			MessageBoxUser32(0, msg, "BackUp Utility — Fehler")
			os.Exit(1)
		}
	}()
	run()
}

func run() {
	// Helper-Modus (aus %TEMP% gestartet: raeumt den Programmordner
	// weg, nachdem sich das GUI-EXE beendet hat, und loescht sich
	// selbst zuletzt).
	if len(os.Args) >= 3 && os.Args[1] == "--do-cleanup" {
		helperCleanup(os.Args[2], os.Args[3])
		return
	}

	dir := exeDir()

	var cfgTarget string
	if data, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		var cfg struct {
			TargetPath string `json:"target_path"`
		}
		if json.Unmarshal(data, &cfg) == nil {
			cfgTarget = cfg.TargetPath
		}
	}

	installed := false
	for _, n := range []string{"BackUpUtility.exe", "BackUpUtilityKonsole.exe",
		"BackUpUtilityUpdate.exe", "update_info.json"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			installed = true
		}
	}
	if !installed {
		walk.MsgBox(nil, "BackUp Utility",
			"Hier wurde keine Installation gefunden:\n"+dir+"\n\nDie Deinstallation liegt im Programmordner (dort, wo auch BackUpUtility.exe liegt).",
			walk.MsgBoxIconInformation)
		return
	}

	// ---- dunkles Fenster im Stil des Programms ----
	mw, err := walk.NewMainWindow()
	if err != nil {
		walk.MsgBox(nil, "Fehler", "Fenster konnte nicht geoeffnet werden: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	bgBrush, _ := walk.NewSolidColorBrush(colBG)
	defer bgBrush.Dispose()
	cardBrush, _ := walk.NewSolidColorBrush(colCard)
	defer cardBrush.Dispose()
	mw.SetBackground(bgBrush)
	mw.SetTitle("BackUp Utility — Deinstallation")
	darkTitlebar(uintptr(mw.Handle()))
	f, _ := walk.NewFont("Segoe UI", 9, 0)
	mw.SetFont(f)
	titleF, _ := walk.NewFont("Segoe UI", 15, walk.FontBold)
	boldF, _ := walk.NewFont("Segoe UI", 10, walk.FontBold)

	vl := walk.NewVBoxLayout()
	vl.SetMargins(walk.Margins{HNear: 16, VNear: 14, HFar: 16, VFar: 14})
	vl.SetSpacing(8)
	mw.SetLayout(vl)
	mw.SetClientSize(walk.Size{Width: 620, Height: 420})

	row := func(parent walk.Container) *walk.Composite {
		c, _ := walk.NewComposite(parent)
		c.SetBackground(bgBrush)
		h := walk.NewHBoxLayout()
		h.SetMargins(walk.Margins{})
		h.SetSpacing(8)
		c.SetLayout(h)
		return c
	}
	lbl := func(parent walk.Container, text string, color walk.Color) *walk.Label {
		l, _ := walk.NewLabel(parent)
		l.SetText(text)
		l.SetTextColor(color)
		return l
	}

	t, _ := walk.NewLabel(mw)
	t.SetText("BackUp Utility deinstallieren")
	t.SetTextColor(colAccent)
	t.SetFont(titleF)

	lbl(mw, "Programmordner:\n  "+dir, colText)
	lbl(mw, "Entfernt werden: Programm, Konsole, Updater, Autostart-Eintrag und der Eintrag unter\n"+
		"„Apps & Features“. Windows-Systemdateien werden nie angefasst.", colMuted)

	card, _ := walk.NewComposite(mw)
	card.SetBackground(cardBrush)
	cv := walk.NewVBoxLayout()
	cv.SetMargins(walk.Margins{HNear: 14, VNear: 10, HFar: 14, VFar: 10})
	cv.SetSpacing(6)
	card.SetLayout(cv)

	chkRow1 := row(card)
	chkSettings, _ := walk.NewCheckBox(chkRow1)
	darkTheme(chkSettings)
	chkSettings.SetBackground(cardBrush)
	lbl(chkRow1, "Einstellungen & Verlauf löschen (config.json, backup_log.txt, ram_watch.json)", colText)
	lbl(card, "Standard: aus — dann bleibt alles erhalten und du kannst jederzeit neu installieren, ohne alles neu einzurichten.", colMuted)

	chkRow2 := row(card)
	chkBackups, _ := walk.NewCheckBox(chkRow2)
	darkTheme(chkBackups)
	chkBackups.SetBackground(cardBrush)
	lbl(chkRow2, "Wiederherstellungspunkte auf der Zielplatte löschen", colText)
	lbl(card, "⚠ DAS SIND DEINE SICHERUNGEN! Ohne Haken bleiben sie unverändert auf der Zielplatte liegen.", colAmber)
	if cfgTarget != "" {
		lbl(card, "Ziel laut Einstellungen: "+filepath.Join(cfgTarget, "BackUpUtility")+
			"\n(wird nur gelöscht, wenn die Platte gerade angeschlossen ist)", colMuted)
	}

	btnRow := row(mw)
	btnGo, _ := walk.NewPushButton(btnRow)
	btnGo.SetText("Deinstallieren")
	btnGo.SetFont(boldF)
	darkTheme(btnGo)
	btnCancel, _ := walk.NewPushButton(btnRow)
	btnCancel.SetText("Abbrechen")
	darkTheme(btnCancel)

	status := lbl(mw, "", colMuted)

	btnCancel.Clicked().Attach(func() { mw.Close() })
	btnGo.Clicked().Attach(func() {
		summary := "BackUp Utility jetzt deinstallieren?\n\nProgrammordner: " + dir +
			"\nEinstellungen & Verlauf: " + map[bool]string{true: "LÖSCHEN", false: "behalten"}[chkSettings.Checked()] +
			"\nWiederherstellungspunkte auf der Zielplatte: " + map[bool]string{true: "LÖSCHEN", false: "behalten"}[chkBackups.Checked()]
		if walk.MsgBox(mw, "Deinstallation bestätigen", summary, walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
			return
		}
		btnGo.SetEnabled(false)
		btnCancel.SetEnabled(false)
		keep := !chkSettings.Checked()
		delBackups := chkBackups.Checked()

		go func() {
			mw.Synchronize(func() { status.SetText("1/4 · Beende laufende Programmteile …"); status.SetTextColor(colMuted) })
			for _, img := range []string{"BackUpUtility.exe", "BackUpUtilityKonsole.exe", "BackUpUtilityUpdate.exe"} {
				exec.Command("taskkill", "/F", "/IM", img).Run()
			}
			time.Sleep(500 * time.Millisecond)

			mw.Synchronize(func() { status.SetText("2/4 · Entferne Autostart & „Apps & Features“-Eintrag …") })
			if k, err := registry.OpenKey(registry.CURRENT_USER,
				`Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE); err == nil {
				k.DeleteValue("BackUpUtility")
				k.Close()
			}
			registry.DeleteKey(registry.CURRENT_USER,
				`Software\Microsoft\Windows\CurrentVersion\Uninstall\BackUpUtility`)

			if delBackups && cfgTarget != "" {
				mw.Synchronize(func() { status.SetText("3/4 · Lösche Wiederherstellungspunkte auf " + cfgTarget + " …") })
				rpDir := filepath.Join(cfgTarget, "BackUpUtility")
				if err := os.RemoveAll(rpDir); err == nil {
					mw.Synchronize(func() {
						status.SetText("3/4 · ✓ Wiederherstellungspunkte gelöscht.")
						status.SetTextColor(colGreen)
					})
				} else {
					mw.Synchronize(func() {
						status.SetText("3/4 · Zielplatte nicht erreichbar — Punkte bleiben liegen (" + rpDir + ").")
						status.SetTextColor(colAmber)
					})
				}
			} else {
				mw.Synchronize(func() { status.SetText("3/4 · Wiederherstellungspunkte bleiben erhalten.") })
			}

			mw.Synchronize(func() { status.SetText("4/4 · Räume Programmordner auf …") })
			helper := filepath.Join(os.TempDir(), "BackUpUtility_uninst_helper.exe")
			if self, err := os.Executable(); err == nil {
				if in, err2 := os.Open(self); err2 == nil {
					if out, err3 := os.Create(helper); err3 == nil {
						io.Copy(out, in)
						out.Close()
						in.Close()
						mode := "keep"
						if !keep {
							mode = "wipe"
						}
						cmd := exec.Command(helper, "--do-cleanup", dir, mode)
						cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008} // DETACHED_PROCESS
						cmd.Start()
					}
				}
			}
			final := "✅ Deinstallation abgeschlossen.\nDer Programmordner wird im Hintergrund entfernt."
			if keep {
				final = "✅ Deinstallation abgeschlossen.\nDer Ordner wird im Hintergrund entfernt — Einstellungen (config.json, backup_log.txt, ram_watch.json) bleiben erhalten."
			}
			mw.Synchronize(func() { status.SetText(final); status.SetTextColor(colGreen) })
			time.Sleep(1600 * time.Millisecond)
			mw.Synchronize(func() { mw.Close() })
		}()
	})

	// WICHTIG: Run() zeigt das Fenster in dieser walk-Version NICHT
	// selbst an — ohne Show() läuft der Prozess unsichtbar weiter.
	mw.Show()
	mw.Run()
}

// helperCleanup läuft als unsichtbarer Prozess aus %TEMP%: wartet,
// bis sich das GUI beendet hat, räumt den Programmordner und
// löscht sich selbst.
func helperCleanup(dir, mode string) {
	time.Sleep(1500 * time.Millisecond)
	for _, img := range []string{"BackUpUtility.exe", "BackUpUtilityKonsole.exe", "BackUpUtilityUpdate.exe"} {
		exec.Command("taskkill", "/F", "/IM", img).Run()
	}
	time.Sleep(400 * time.Millisecond)

	if mode == "wipe" {
		os.RemoveAll(dir)
	} else {
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if !userDataFiles[e.Name()] {
					os.RemoveAll(filepath.Join(dir, e.Name()))
				}
			}
		}
	}

	// sich selbst löschen: cmd startet kurz nach dem eigenen Ende
	if self, err := os.Executable(); err == nil {
		exec.Command("cmd", "/c", "ping -n 2 127.0.0.1 > nul & del /f /q \""+self+"\"").Start()
	}
	os.Exit(0)
}

func exeDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	return "."
}

var dwmSetWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

func darkTitlebar(h uintptr) {
	one := uint32(1)
	if r, _, _ := dwmSetWindowAttribute.Call(h, 20, uintptr(unsafe.Pointer(&one)), 4); r != 0 {
		dwmSetWindowAttribute.Call(h, 19, uintptr(unsafe.Pointer(&one)), 4)
	}
}

var procMessageBoxW = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")

// MessageBoxUser32 zeigt eine native Meldung unabhängig von walk —
// für den Fehlerfall, wenn walk selbst nicht mehr funktioniert.
func MessageBoxUser32(hwnd uintptr, text, title string) uintptr {
	tp, _ := syscall.UTF16PtrFromString(text)
	ti, _ := syscall.UTF16PtrFromString(title)
	r, _, _ := procMessageBoxW.Call(hwnd, uintptr(unsafe.Pointer(tp)), uintptr(unsafe.Pointer(ti)), 0)
	return r
}
