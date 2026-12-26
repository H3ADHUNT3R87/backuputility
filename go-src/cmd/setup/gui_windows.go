//go:build windows

package main

// BackUp Utility Setup — grafischer Installer:
// neueste Release-ZIP von GitHub holen, entpacken, fertig.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"backuputility/internal/core"

	"github.com/lxn/walk"
	"golang.org/x/sys/windows/registry"
)

// Hier kann ein fester Repository-Name hinterlegt werden
// ("benutzer/repository"). Leer = Nutzer tippt ihn im Fenster ein.
const defaultRepo = "H3ADHUNT3R87/backuputility"

var (
	colBG     = walk.RGB(0x0b, 0x12, 0x20)
	colCard   = walk.RGB(0x13, 0x1c, 0x33)
	colField  = walk.RGB(0x1b, 0x25, 0x40)
	colText   = walk.RGB(0xe4, 0xea, 0xf5)
	colMuted  = walk.RGB(0x93, 0xa4, 0xbd)
	colAccent = walk.RGB(0xa7, 0x8b, 0xff)
	colGreen  = walk.RGB(0x4a, 0xde, 0x80)
	colRed    = walk.RGB(0xf8, 0x71, 0x71)
	colTrough = walk.RGB(0x08, 0x10, 0x20)
)

var setWindowThemeProc = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")

// darkTheme schaltet Windows-Steuerelemente in den Dunkelmodus.
func darkTheme(w walk.Widget) {
	if w != nil {
		name, _ := syscall.UTF16PtrFromString("DarkMode_Explorer")
		setWindowThemeProc.Call(uintptr(w.Handle()), uintptr(unsafe.Pointer(name)), 0)
	}
}

func main() {
	core.LoadConfig()

	mw, err := walk.NewMainWindow()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fenster konnte nicht erstellt werden:", err)
		os.Exit(1)
	}
	defer mw.Dispose()

	bg, _ := walk.NewSolidColorBrush(colBG)
	defer bg.Dispose()
	cardBr, _ := walk.NewSolidColorBrush(colCard)
	defer cardBr.Dispose()
	fieldBr, _ := walk.NewSolidColorBrush(colField)
	defer fieldBr.Dispose()
	troughBr, _ := walk.NewSolidColorBrush(colTrough)
	defer troughBr.Dispose()
	accBr, _ := walk.NewSolidColorBrush(colAccent)
	defer accBr.Dispose()

	mw.SetBackground(bg)
	mw.SetTitle("BackUp Utility — Installation")
	darkTitlebar(uintptr(mw.Handle()))
	f, _ := walk.NewFont("Segoe UI", 9, 0)
	mw.SetFont(f)
	titleF, _ := walk.NewFont("Segoe UI", 16, walk.FontBold)
	boldF, _ := walk.NewFont("Segoe UI", 10, walk.FontBold)

	vl := walk.NewVBoxLayout()
	vl.SetMargins(walk.Margins{HNear: 14, VNear: 10, HFar: 14, VFar: 12})
	vl.SetSpacing(8)
	mw.SetLayout(vl)
	mw.SetClientSize(walk.Size{Width: 640, Height: 560})
	mw.SetMinMaxSize(walk.Size{Width: 560, Height: 480}, walk.Size{Width: 0, Height: 0})

	card := func(title string) *walk.Composite {
		c, _ := walk.NewComposite(mw)
		c.SetBackground(cardBr)
		v := walk.NewVBoxLayout()
		v.SetMargins(walk.Margins{HNear: 14, VNear: 8, HFar: 14, VFar: 10})
		v.SetSpacing(6)
		c.SetLayout(v)
		t, _ := walk.NewLabel(c)
		t.SetText(title)
		t.SetTextColor(colAccent)
		t.SetFont(boldF)
		return c
	}
	row := func(parent walk.Container) *walk.Composite {
		c, _ := walk.NewComposite(parent)
		c.SetBackground(cardBr)
		c.SetLayout(walk.NewHBoxLayout())
		return c
	}
	label := func(parent walk.Container, text string, color walk.Color) *walk.Label {
		l, _ := walk.NewLabel(parent)
		l.SetText(text)
		l.SetTextColor(color)
		return l
	}
	push := func(parent walk.Container, text string) *walk.PushButton {
		b, _ := walk.NewPushButton(parent)
		b.SetText(text)
		darkTheme(b)
		return b
	}

	// ---- Kopf ----
	head, _ := walk.NewComposite(mw)
	head.SetBackground(bg)
	head.SetLayout(walk.NewHBoxLayout())
	titleL, _ := walk.NewLabel(head)
	titleL.SetText("🛡 BackUp Utility")
	titleL.SetTextColor(colAccent)
	titleL.SetFont(titleF)
	walk.NewHSpacer(head)
	label(head, "Installer v"+setupVersion, colMuted)

	// ---- 1: Quelle ----
	c1 := card("1 · Bezugsquelle (GitHub)")
	r1 := row(c1)
	label(r1, "Repository:", colText)
	repoLE, _ := walk.NewLineEdit(r1)
	repoLE.SetTextColor(colText)
	darkTheme(repoLE)
	repoLE.SetBackground(fieldBr)
	repoLE.SetText(defaultRepo)
	label(c1, "Format: benutzer/repository — von dort wird die neueste Release geladen.", colMuted)

	// ---- 2: Ziel ----
	c2 := card("2 · Installationsordner")
	r2 := row(c2)
	destLE, _ := walk.NewLineEdit(r2)
	destLE.SetTextColor(colText)
	darkTheme(destLE)
	destLE.SetBackground(fieldBr)
	// Vorhandene Installation automatisch vorschlagen (Registry-
	// Eintrag aus früheren Installationen/Updates, dann übliche
	// Ordner auf festen Laufwerken). Der grüne "✓ Bereits
	// installiert"-Hinweis erscheint dadurch automatisch.
	if found := findExistingInstall(); found != "" {
		destLE.SetText(found)
	} else if la := os.Getenv("LOCALAPPDATA"); la != "" {
		destLE.SetText(filepath.Join(la, "BackUpUtility"))
	}
	btnBrowse := push(r2, "Ändern…")
	label(c2, "Dorthin werden BackUpUtility.exe und die Einstellungen installiert.", colMuted)
	existingLbl := label(c2, "", colMuted)
	updateExisting := func() {
		if v := InstalledVersion(trimSpace(destLE.Text())); v != "" {
			existingLbl.SetText("✓ Bereits installiert: v" + v + " — Installation wird aktualisiert (Einstellungen bleiben erhalten).")
			existingLbl.SetTextColor(colGreen)
		} else {
			existingLbl.SetText("Neuinstallation (kein Programm im Zielordner gefunden).")
			existingLbl.SetTextColor(colMuted)
		}
	}
	updateExisting()
	destLE.TextChanged().Attach(updateExisting)

	// ---- 3: Optionen ----
	c3 := card("3 · Optionen")
	rChk := row(c3)
	chkStart, _ := walk.NewCheckBox(rChk)
	darkTheme(chkStart)
	chkStart.SetBackground(cardBr)
	label(rChk, "🚀 Mit Windows starten — unsichtbar im Hintergrund (Tray)", colText)

	// ---- Fortschritt ----
	pct := 0.0
	paint := func(canvas *walk.Canvas, bounds walk.Rectangle) error {
		canvas.FillRectanglePixels(troughBr, bounds)
		if pct > 0 && bounds.Width > 0 {
			fill := bounds
			fill.Width = int(float64(bounds.Width) * pct)
			if fill.Width > bounds.Width {
				fill.Width = bounds.Width
			}
			canvas.FillRectanglePixels(accBr, fill)
		}
		return nil
	}
	bar, _ := walk.NewCustomWidgetPixels(mw, 0, paint)
	bar.SetPaintMode(walk.PaintBuffered)
	bar.SetMinMaxSize(walk.Size{Width: 0, Height: 14}, walk.Size{Width: 0, Height: 14})
	bar.SetInvalidatesOnResize(true)
	status := label(mw, "Bereit.", colMuted)

	// ---- Aktionen ----
	rAct, _ := walk.NewComposite(mw)
	rAct.SetBackground(bg)
	rAct.SetLayout(walk.NewHBoxLayout())
	installBtn := push(rAct, "⬇  Herunterladen & installieren")
	installBtn.SetFont(boldF)
	startBtn := push(rAct, "▶  Programm starten")
	startBtn.SetEnabled(false)

	setStatus := func(text string, c walk.Color) {
		mw.Synchronize(func() {
			status.SetText(text)
			status.SetTextColor(c)
		})
	}
	setPct := func(p float64) {
		mw.Synchronize(func() {
			pct = p
			bar.Invalidate()
		})
	}

	installBtn.Clicked().Attach(func() {
		repo := trimSpace(repoLE.Text())
		dest := trimSpace(destLE.Text())
		if repo == "" || !containsSlash(repo) {
			walk.MsgBox(mw, "Hinweis", "Bitte zuerst ein Repository im Format 'benutzer/repository' eingeben.", walk.MsgBoxIconWarning)
			return
		}
		if dest == "" {
			walk.MsgBox(mw, "Hinweis", "Bitte einen Installationsordner angeben.", walk.MsgBoxIconWarning)
			return
		}
		installBtn.SetEnabled(false)
		startBtn.SetEnabled(false)

		go func() {
			if name := LockedExe(dest); name != "" {
				// Programm läuft → automatisch beenden und erneut prüfen.
				setStatus("Beende laufendes BackUp Utility …", colMuted)
				if runtime.GOOS == "windows" {
					exec.Command("taskkill", "/F", "/IM", "BackUpUtility.exe").Run()
					exec.Command("taskkill", "/F", "/IM", "BackUpUtilityKonsole.exe").Run()
					time.Sleep(1200 * time.Millisecond)
				}
				if name2 := LockedExe(dest); name2 != "" {
					setStatus("❌ "+name2+" läuft weiterhin — bitte zuerst beenden (Tray-Symbol unten rechts, Rechtsklick → Beenden), dann erneut klicken.", colRed)
					mw.Synchronize(func() { installBtn.SetEnabled(true) })
					return
				}
			}
			setStatus("Suche neueste Version auf GitHub …", colMuted)
			setPct(0)
			zipURL, ver, err := FetchLatestRelease(repo)
			if err != nil {
				setStatus("❌ "+err.Error(), colRed)
				mw.Synchronize(func() { installBtn.SetEnabled(true) })
				return
			}
			setStatus("v"+ver+" gefunden — lade herunter …", colMuted)
			tmp := filepath.Join(os.TempDir(), fmt.Sprintf("bpu_setup_%d.zip", time.Now().UnixNano()))
			if err := DownloadFile(zipURL, tmp, func(p float64, got, total int64) {
				setPct(p * 0.7)
				setStatus(fmt.Sprintf("Download: %.1f MB / %.1f MB", float64(got)/1e6, float64(total)/1e6), colMuted)
			}); err != nil {
				setStatus("❌ Download fehlgeschlagen: "+err.Error(), colRed)
				mw.Synchronize(func() { installBtn.SetEnabled(true) })
				return
			}
			setStatus("Installiere …", colMuted)
			if err := InstallZip(tmp, dest, func(p float64, done, total int) {
				setPct(0.7 + p*0.3)
				setStatus(fmt.Sprintf("Installiere: Datei %d/%d", done, total), colMuted)
			}); err != nil {
				setStatus("❌ Installieren fehlgeschlagen: "+err.Error()+". Läuft das Programm gerade? Bitte schließen und erneut versuchen.", colRed)
				mw.Synchronize(func() { installBtn.SetEnabled(true) })
				return
			}
			os.Remove(tmp)

			if chkStart.Checked() {
				if k, _, err := registry.CreateKey(registry.CURRENT_USER,
					`Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE); err == nil {
					defer k.Close()
					k.SetStringValue("BackUpUtility", filepath.Join(dest, "BackUpUtility.exe")+" -hidden")
				}
			}

			// Eintrag unter Windows-Einstellungen -> Apps -> Installierte Apps
			// (damit es dort eine "Deinstallieren"-Aktion gibt, die auf
			// BackUpUtilityUninstall.exe im Programmordner zeigt).
			if k, _, err := registry.CreateKey(registry.CURRENT_USER,
				`Software\Microsoft\Windows\CurrentVersion\Uninstall\BackUpUtility`, registry.SET_VALUE); err == nil {
				k.SetStringValue("DisplayName", "BackUp Utility")
				k.SetStringValue("DisplayVersion", ver)
				k.SetStringValue("Publisher", "BackUp Utility")
				k.SetStringValue("InstallLocation", dest)
				k.SetStringValue("DisplayIcon", filepath.Join(dest, "BackUpUtility.exe")+",0")
				k.SetStringValue("UninstallString", "\""+filepath.Join(dest, "BackUpUtilityUninstall.exe")+"\"")
				k.SetDWordValue("NoModify", 1)
				k.SetDWordValue("NoRepair", 1)
				k.SetDWordValue("EstimatedSize", 28000)
				k.Close()
			}
			setPct(1)
			exe := filepath.Join(dest, "BackUpUtility.exe")
			was := InstalledVersion(dest)
			if was != "" {
				setStatus("✅ Aktualisiert: v"+was+" → v"+ver+" in "+dest+" (Einstellungen erhalten)", colGreen)
			} else {
				setStatus("✅ v"+ver+" installiert in "+dest, colGreen)
			}
			mw.Synchronize(func() {
				startBtn.SetEnabled(true)
				startBtn.Clicked().Attach(func() {
					if exec.Command(exe).Start() == nil {
						mw.Close()
					}
				})
			})
		}()
	})

	btnBrowse.Clicked().Attach(func() {
		dlg := walk.FileDialog{Title: "Installationsordner wählen"}
		accepted, _ := dlg.ShowBrowseFolder(mw)
		if accepted && dlg.FilePath != "" {
			destLE.SetText(dlg.FilePath)
		}
	})

	mw.Show()
	mw.Run()
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r' || s[end-1] == '\n') {
		end--
	}
	return s[start:end]
}

func containsSlash(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			return true
		}
	}
	return false
}

var dwmSetWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

func darkTitlebar(h uintptr) {
	one := uint32(1)
	if r, _, _ := dwmSetWindowAttribute.Call(h, 20, uintptr(unsafe.Pointer(&one)), 4); r != 0 {
		dwmSetWindowAttribute.Call(h, 19, uintptr(unsafe.Pointer(&one)), 4)
	}
}

var procGetDriveTypeW = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW")

// findExistingInstall sucht eine vorhandene Installation: zuerst den
// "Apps & Features"-Eintrag (InstallLocation, wird von Setup und
// Updater gepflegt), dann X:\BackUpUtility auf allen FESTEN Laufwerken
// (GetDriveTypeW ohne I/O auf dem Inhalt — schnell und ohne Netz-
// hänger), zuletzt die bekannten Programmordner. Gültig ist ein
// Ordner nur mit update_info.json oder BackUpUtility.exe darin.
func findExistingInstall() string {
	valid := func(dir string) bool {
		if dir == "" {
			return false
		}
		if fi, err := os.Stat(filepath.Join(dir, "update_info.json")); err == nil && !fi.IsDir() {
			return true
		}
		if fi, err := os.Stat(filepath.Join(dir, "BackUpUtility.exe")); err == nil && !fi.IsDir() {
			return true
		}
		return false
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Uninstall\BackUpUtility`, registry.QUERY_VALUE); err == nil {
		loc, _, _ := k.GetStringValue("InstallLocation")
		k.Close()
		if valid(loc) {
			return filepath.Clean(loc)
		}
	}
	for i := 0; i < 26; i++ {
		letter := string(rune('A'+i)) + ":"
		// GetDriveTypeW direkt aus kernel32 (fehlt in der gelieferten
		// win-Version): prueft nur den Laufwerkstyp, ohne I/O auf dem
		// Inhalt — schnell, auch bei Netzlaufwerken kein Haenger.
		if dt, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr(letter + `\`)))); dt != 3 { // 3 = DRIVE_FIXED
			continue
		}
		d := letter + `\BackUpUtility`
		if valid(d) {
			return d
		}
	}
	for _, env := range []string{"LOCALAPPDATA", "ProgramFiles", "ProgramFiles(x86)"} {
		if base := os.Getenv(env); base != "" {
			d := filepath.Join(base, "BackUpUtility")
			if valid(d) {
				return d
			}
		}
	}
	return ""
}
