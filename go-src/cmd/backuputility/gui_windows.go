//go:build windows

package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"backuputility/internal/core"
)

// acquireSingleInstance verhindert Doppelstarts. Klassische Falle nach
// einem Update: Die alte Instanz haengt noch unsichtbar im Tray, der
// Nutzer startet die neue Datei daneben und testet aus Versehen das
// alte Fenster. Laeuft bereits eine Instanz, weist eine Meldung darauf
// hin und diese zweite Instanz beendet sich sofort.
func acquireSingleInstance() bool {
	createMutexW := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
	messageBoxW := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	name, _ := syscall.UTF16PtrFromString("Local\\BackUpUtility-SingleInstance")
	handle, _, callErr := createMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if callErr == syscall.ERROR_ALREADY_EXISTS {
		title, _ := syscall.UTF16PtrFromString("BackUp Utility")
		text, _ := syscall.UTF16PtrFromString("BackUp Utility läuft bereits — unsichtbar im Hintergrund (Tray-Symbol unten rechts).\n\nBitte zuerst beenden: Rechtsklick auf das Tray-Symbol → Beenden. Danach neu starten.")
		messageBoxW.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x40)
		runtime.KeepAlive(text)
		runtime.KeepAlive(title)
		return false
	}
	runtime.KeepAlive(handle) // Mutex fuer die Lebensdauer des Prozesses halten
	return true
}

//go:embed assets/logo.png
var logoPNG []byte

// Farbwelt (Dunkelmodus, passend zum Logo)
var (
	colBG     = walk.RGB(0x0b, 0x12, 0x20)
	colText   = walk.RGB(0xe4, 0xea, 0xf5)
	colMuted  = walk.RGB(0x93, 0xa4, 0xbd)
	colAccent = walk.RGB(0xa7, 0x8b, 0xff)
	colGreen  = walk.RGB(0x4a, 0xde, 0x80)
	colAmber  = walk.RGB(0xfb, 0xbf, 0x24)
	colRed    = walk.RGB(0xf8, 0x71, 0x71)

	// Felder: abgedunkelt statt weiß, helle Schrift statt schwarzer
	colField    = walk.RGB(0x1b, 0x25, 0x40)
	colFieldTxt = walk.RGB(0xe4, 0xea, 0xf5)
	colSelBG    = walk.RGB(0x36, 0x22, 0x66)
	colSelTxt   = walk.RGB(0xd9, 0xd0, 0xff)
	colLogBG    = walk.RGB(0x0a, 0x11, 0x22)
	colLogTxt   = walk.RGB(0x9f, 0xb4, 0xd8)

	// Sektion-Karten + Fortschritts-Rinne (selbst umgesetzt/gezeichnet)
	colCard   = walk.RGB(0x13, 0x1c, 0x33)
	colTrough = walk.RGB(0x08, 0x10, 0x20)
)

var setWindowThemeProc = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")

var dwmSetWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

// darkTitlebar dunkelt die Windows-Titelzeile ab (DWM, Win10 1809+
// Attribut 20, aeltere Builds Attribut 19) — sonst sticht die helle
// Systemleiste unschoen aus dem Dark-Programm heraus.
func darkTitlebar(h uintptr) {
	one := uint32(1)
	if r, _, _ := dwmSetWindowAttribute.Call(h, 20, uintptr(unsafe.Pointer(&one)), 4); r != 0 {
		dwmSetWindowAttribute.Call(h, 19, uintptr(unsafe.Pointer(&one)), 4)
	}
}

// Scrollbar-Helfer (fehlen im win-Paket): dunkle Standard-Scrollleiste
// kommt via DarkMode-Theme, der Rest ist klassisches Win32-Scrolling.
var ()

const (
	sizeMinimized = 1
)

// Inneres Scrollen: Der gesamte Inhalt liegt in einem Container
// (Composite) mit eigener, DAUERHAFT sichtbarer Scrollleiste. Ein
// Kindfenster kann Titelzeile, Rahmen oder Maximieren des Hauptfensters
// niemals beeinflussen — genau das hatte das Geblinke verursacht, als
// die Leiste und ein WndProc-Eingriff am Hauptfenster hing.

// syncScrollViewContent bringt das innere Composite des ScrollView auf
// die benoetigte Inhaltsgroesse (unterster Kind-Boden + unterer Rand).
// walk's ScrollView rechnet daraus selbst Leistenbereich, Verschiebung,
// Rad-Schritte und Daumen-Position ab — keine eigene Buchfuehrung
// mehr, die klemmen kann. Die Kinder liegen in Composite-Koordinaten
// und sind von der Scroll-Position UNABHAENGIG (walk verschiebt nur
// das Composite als Ganzes), die Messung ist damit stabil.
var syncingScroll bool

func syncScrollViewContent(sv *walk.ScrollView) {
	if syncingScroll {
		return
	}
	syncingScroll = true
	defer func() { syncingScroll = false }()

	w := sv.ClientBoundsPixels().Width
	if w < 1 {
		return
	}
	cb := sv.AsContainerBase()
	h := 0
	wl := cb.Children()
	for i := 0; i < wl.Len(); i++ {
		if wgt, ok := wl.At(i).(walk.Window); ok {
			b := wgt.BoundsPixels()
			if bottom := b.Y + b.Height; bottom > h {
				h = bottom
			}
		}
	}
	if h < 1 {
		h = 1
	}
	// Nur anfassen, wenn sich die Groesse wirklich geaendert hat — und
	// dabei den aktuellen Y-Versatz BEWAHREN: Er IST die Scroll-Position
	// (walk verschiebt den Inhaltsblock nach oben). Ein SetBounds mit
	// Y=0 haette bei jedem periodischen UI-Refresh den Scroll auf den
	// Anfang zurueckgesetzt ("Springt nach einer Sekunde nach oben").
	cur := cb.BoundsPixels()
	wantH := h + 12
	if cur.X != 0 || cur.Width != w || cur.Height != wantH {
		// X immer 0: horizontal wird nie gescrollt; ein von walk ggf.
		// gesetzter X-Versatz (alter H-Scroll-Stand) wuerde den Inhalt
		// seitlich verruecken. Nur Y bewahren — es IST die Scroll-Position.
		cb.SetBoundsPixels(walk.Rectangle{X: 0, Y: cur.Y, Width: w, Height: wantH})
	}
}

// subclassScrollViewWheel: walk reagiert auf das Mausrad nur, wenn die
// Nachricht das ScrollView-Fenster selbst erreicht. Hat ein Eingabefeld
// den Fokus, landet das Rad bei diesem — leite die Nachricht deshalb
// vom inneren Composite an das ScrollView weiter.
func subclassScrollViewWheel(sv *walk.ScrollView) {
	outer := sv.Handle()
	inner := sv.AsContainerBase().Handle()
	var oldProc uintptr
	oldProc = win.SetWindowLongPtr(inner, win.GWLP_WNDPROC,
		syscall.NewCallback(func(hwnd win.HWND, msg uint32, wp, lp uintptr) uintptr {
			if msg == win.WM_MOUSEWHEEL {
				win.SendMessage(outer, msg, wp, lp)
				return 0
			}
			if msg == win.WM_SIZE {
				// walk ordnet hier die Kinder in der neuen Composite-
				// Groesse an — danach noch einmal messen, damit die
				// Leiste sofort (nicht erst im Perioden-Tick) stimmt.
				r := win.CallWindowProc(oldProc, hwnd, msg, wp, lp)
				syncScrollViewContent(sv)
				return r
			}
			return win.CallWindowProc(oldProc, hwnd, msg, wp, lp)
		}))
	_ = oldProc
}

// auditStyler: dunkle Liste mit Zeilenfarben je Befund-Schweregrad
// (✓ grün, ⚠ amber, ✗/rot-Prefix rot, ℹ/Rest gedeckt).
type auditStyler struct {
	lb  *walk.ListBox
	get func() []string
}

func (s auditStyler) ItemHeightDependsOnWidth() bool { return false }
func (s auditStyler) DefaultItemHeight() int         { return 17 * int(s.lb.DPI()) / 96 }
func (s auditStyler) ItemHeight(int, int) int        { return s.DefaultItemHeight() }
func (s auditStyler) StyleItem(style *walk.ListItemStyle) {
	brush, fg := logBrush, colLogTxt
	if style.Index() == s.lb.CurrentIndex() {
		brush, fg = selBrush, colSelTxt
	}
	canvas := style.Canvas()
	if canvas == nil {
		return
	}
	b := style.BoundsPixels()
	canvas.FillRectanglePixels(brush, b)
	text := ""
	if s.get != nil {
		if items := s.get(); style.Index() >= 0 && style.Index() < len(items) {
			text = items[style.Index()]
		}
	}
	switch {
	case strings.HasPrefix(text, "⚠"):
		fg = colAmber
	case strings.HasPrefix(text, "✓"):
		fg = colGreen
	case strings.HasPrefix(text, "—"):
		fg = colAccent
	}
	b.X += 6 * int(s.lb.DPI()) / 96
	b.Width -= 12 * int(s.lb.DPI()) / 96
	canvas.DrawTextPixels(text, style.Font, fg, b,
		walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
}

func darkThemeScrollbarHWND(h win.HWND) {
	name, _ := syscall.UTF16PtrFromString("DarkMode_CorrectedScrollbar")
	setWindowThemeProc.Call(uintptr(h), 0, uintptr(unsafe.Pointer(name)))
}

func darkThemeHWND(h win.HWND) {
	name, _ := syscall.UTF16PtrFromString("DarkMode_Explorer")
	// 3. Parameter (SubIdList) MUSS nil sein — walk ruft SetWindowTheme
	// genauso auf; mit zweitem Namen schlaegt der Aufruf still fehl.
	setWindowThemeProc.Call(uintptr(h), uintptr(unsafe.Pointer(name)), 0)
}

func darkTheme(w walk.Widget) {
	if w != nil {
		darkThemeHWND(w.Handle())
	}
}

var (
	fieldBrush  *walk.SolidColorBrush
	selBrush    *walk.SolidColorBrush
	logBrush    *walk.SolidColorBrush
	cardBrush   *walk.SolidColorBrush
	troughBrush *walk.SolidColorBrush
	accentBrush *walk.SolidColorBrush
)

func initFieldBrushes() {
	fieldBrush, _ = walk.NewSolidColorBrush(colField)
	selBrush, _ = walk.NewSolidColorBrush(colSelBG)
	logBrush, _ = walk.NewSolidColorBrush(colLogBG)
	cardBrush, _ = walk.NewSolidColorBrush(colCard)
	troughBrush, _ = walk.NewSolidColorBrush(colTrough)
	accentBrush, _ = walk.NewSolidColorBrush(colAccent)
}

// darkListStyler zeichnet ListBox-Einträge: dunkler Hintergrund, helle Schrift.
type darkListStyler struct {
	lb  *walk.ListBox
	get func() []string
}

func (s darkListStyler) ItemHeightDependsOnWidth() bool { return false }
func (s darkListStyler) DefaultItemHeight() int         { return 20 * int(s.lb.DPI()) / 96 }
func (s darkListStyler) ItemHeight(int, int) int        { return s.DefaultItemHeight() }
func (s darkListStyler) StyleItem(style *walk.ListItemStyle) {
	sel := style.Index() == s.lb.CurrentIndex()
	brush, fg := fieldBrush, colFieldTxt
	if sel {
		brush, fg = selBrush, colSelTxt
	}
	canvas := style.Canvas()
	if canvas == nil {
		return
	}
	b := style.BoundsPixels()
	canvas.FillRectanglePixels(brush, b)
	text := ""
	if s.get != nil {
		if items := s.get(); style.Index() >= 0 && style.Index() < len(items) {
			text = items[style.Index()]
		}
	}
	b.X += 10 * int(s.lb.DPI()) / 96
	b.Width -= 12 * int(s.lb.DPI()) / 96
	canvas.DrawTextPixels(text, style.Font, fg, b,
		walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
}

// runGUI startet das native Programmfenster (walk/Win32).
// hidden=true: nur Tray-Symbol, kein Fenster (Autostart-Modus).
func runGUI(hidden bool) {
	core.LoadConfig()

	mw, err := walk.NewMainWindow()
	if err != nil {
		core.LogLine("Fenster konnte nicht erstellt werden (%v) - nur Ueberwachung aktiv.", err)
		core.StartWatcher()
		select {}
	}
	defer mw.Dispose()
	initFieldBrushes()

	// ---- Zustand ----
	var (
		driveItems   []core.Drive
		driveDisplay []string
		steamItems   []string
		exclDisplay  []string
		rpNames      []string
		srcItems     []string
		histItems    []string
		rpDisplay    []string
		refreshing   bool
		exiting      bool
		trayOK       bool
		lastHist     string
		lastRPs      string
		tray         *walk.NotifyIcon
	)

	// ---- Grund-Look ----
	bg, _ := walk.NewSolidColorBrush(colBG)
	defer bg.Dispose()
	mw.SetBackground(bg)

	f, _ := walk.NewFont("Segoe UI", 9, 0)
	mw.SetFont(f)
	titleF, _ := walk.NewFont("Segoe UI", 16, walk.FontBold)
	boldF, _ := walk.NewFont("Segoe UI", 10, walk.FontBold)

	mw.SetTitle("BackUp Utility v" + version)
	darkTitlebar(uintptr(mw.Handle()))
	vl := walk.NewVBoxLayout()
	vl.SetMargins(walk.Margins{VNear: 6})
	vl.SetSpacing(0)
	mw.SetLayout(vl)

	// Alles Wichtige liegt in diesem scrollbaren Innen-Container; das
	// Hauptfenster selbst bleibt voellig unangetastet — Titelzeile,
	// Rahmen und Maximieren verhalten sich 100 % nativ.
	// Natives walk-ScrollView: die Bibliothek rechnet Leistenbereich,
	// Verschiebung, Rad und Daumen selbst — kein handgebauter Win32-
	// Code mehr, der klemmen kann.
	// Zwei Reiter: Backup (bisherige Oberflaeche) + System-Check.
	// Das Hauptfenster selbst bleibt unangetastet — die Reiterle ist
	// ein normales Kind-Widget.
	tabs, _ := walk.NewTabWidget(mw)
	darkTheme(tabs)
	tabs.SetBackground(bg)
	pageBackup, _ := walk.NewTabPage()
	pageBackup.SetTitle("💾  Backup")
	pageBackup.SetBackground(bg)
	{
		pv := walk.NewVBoxLayout()
		pv.SetMargins(walk.Margins{})
		pv.SetSpacing(0)
		pageBackup.SetLayout(pv)
	}
	tabs.Pages().Add(pageBackup)

	scrollBody, _ := walk.NewScrollView(pageBackup)
	scrollBody.SetScrollbars(false, true) // nur vertikale Leiste
	scrollBody.SetBackground(bg)
	scrollBody.AsContainerBase().SetBackground(bg)
	// Darkmode-Grund-Theme, plus korrigiertes Scrollbar-Theme:
	// DarkMode_Explorer haengt an Fenstern angebrachten Standard-
	// Scrollleisten die Pfeiltasten weg (bekannter Windows-Bug) —
	// DarkMode_CorrectedScrollbar zeichnet sie wieder.
	darkTheme(scrollBody)
	darkThemeScrollbarHWND(scrollBody.Handle())
	svl := walk.NewVBoxLayout()
	svl.SetMargins(walk.Margins{HNear: 14, VNear: 10, HFar: 6, VFar: 12})
	svl.SetSpacing(8)
	scrollBody.SetLayout(svl)
	scrollBody.SizeChanged().Attach(func() { darkThemeScrollbarHWND(scrollBody.Handle()); syncScrollViewContent(scrollBody) })
	// Fenstergröße: geplante Größe, aber nie größer als der Arbeitsbereich
	// des Bildschirms (sonst hängt der untere Bereich unter der Taskleiste).
	winW, winH := 900, 1010
	if fullW := win.GetSystemMetrics(win.SM_CXFULLSCREEN); winW > int(fullW)-16 {
		winW = int(fullW) - 16
	}
	if fullH := win.GetSystemMetrics(win.SM_CYFULLSCREEN); winH > int(fullH)-36 {
		winH = int(fullH) - 36
	}
	if winW < 480 {
		winW = 480
	}
	if winH < 520 {
		winH = 520
	}
	mw.SetClientSize(walk.Size{Width: winW, Height: winH})
	mw.SetMinMaxSize(walk.Size{Width: 480, Height: 320}, walk.Size{Width: 0, Height: 0})

	// ---- Helfer ----
	newRow := func(parent walk.Container) *walk.Composite {
		c, _ := walk.NewComposite(parent)
		c.SetBackground(bg)
		h := walk.NewHBoxLayout()
		c.SetLayout(h)
		return c
	}
	// Karte = dunkler Abschnitt mit violettem Titel. Statt GroupBox:
	// deren Rahmen/Titel liess sich nicht zuverlaessig abdunkeln.
	// Composite = ContainerBase → leitet WM_DRAWITEM der Listen
	// korrekt an die Kinder weiter (GroupBox tat das nicht).
	newCard := func(parent walk.Container, title string) *walk.Composite {
		card, _ := walk.NewComposite(parent)
		card.SetBackground(cardBrush)
		v := walk.NewVBoxLayout()
		v.SetMargins(walk.Margins{HNear: 14, VNear: 8, HFar: 14, VFar: 10})
		v.SetSpacing(6)
		card.SetLayout(v)
		if title != "" {
			t, _ := walk.NewLabel(card)
			t.SetText(title)
			t.SetTextColor(colAccent)
			t.SetFont(boldF)
		}
		return card
	}
	newLabel := func(parent walk.Container, text string, color walk.Color) *walk.Label {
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
	darkField := func(w walk.Widget) {
		darkTheme(w)
		if s, ok := w.(interface {
			SetBackground(background walk.Brush)
		}); ok {
			s.SetBackground(fieldBrush)
		}
	}

	// ---- Kopf ----
	head := newRow(scrollBody)
	logoLbl, _ := walk.NewLabel(head)
	logoLbl.SetText("BackUp Utility")
	logoLbl.SetFont(titleF)
	logoLbl.SetTextColor(colAccent)
	walk.NewHSpacer(head)
	statusLbl := newLabel(head, "lädt …", colMuted)

	// ---- 1: Quellen ----
	// Karten sind Composites (ContainerBase) → die WM_DRAWITEM-
	// Weiterleitung an die dunklen Listen funktioniert direkt.
	g1 := newCard(scrollBody, "1 · Zu sichernde Ordner & Dateien")
	srcList, _ := walk.NewListBoxWithStyle(g1, win.LBS_OWNERDRAWFIXED)
	srcList.SetItemStyler(darkListStyler{lb: srcList, get: func() []string { return srcItems }})
	darkTheme(srcList)
	r1 := newRow(g1)
	btnAddDir := push(r1, "＋ Ordner hinzufügen")
	btnAddFile := push(r1, "＋ Datei hinzufügen")
	btnDelSrc := push(r1, "✕ Entfernen")
	walk.NewHSpacer(r1)
	btnDefSrc := push(r1, "Standardordner")

	// ---- Steam-Speicherstaende ----
	gSteam := newCard(scrollBody, "🎮 Steam-Speicherstände (nur Saves, keine kompletten Spiele)")
	steamLbl := newLabel(gSteam, "Suche Steam …", colMuted)
	steamList, _ := walk.NewListBoxWithStyle(gSteam, win.LBS_OWNERDRAWFIXED)
	steamList.SetItemStyler(darkListStyler{lb: steamList, get: func() []string { return steamItems }})
	darkTheme(steamList)
	steamList.SetMinMaxSize(walk.Size{Width: 0, Height: 120}, walk.Size{Width: 0, Height: 100000})
	rSteam := newRow(gSteam)
	btnSteam := push(rSteam, "＋ Steam-Speicherstände als Quelle hinzufügen")
	btnSteamExt := push(rSteam, "＋ externe Save-Ordner hinzufügen")
	btnSteamExt.SetEnabled(false)
	newLabel(gSteam, "Spiele selbst sind über Steam jederzeit neu ladbar — gesichert werden nur die Cloud-Speicherstände "+
		"(userdata\\<Konto-ID>\\<AppID>\\remote). Screenshots werden ausgenommen. Ältere Spiele ohne Cloud: Saves liegen in "+
		"Dokumente\\My Games bzw. Saved Games — diese Ordner einfach unter Punkt 1 hinzufügen.", colMuted)

	// ---- 2: Zielplatte ----
	// Keine ComboBox mehr: Windows liess sie auch mit DarkMode-Theme
	// nicht zuverlaessig abdunkeln (WM_CTLCOLORLISTBOX-Problem).
	// Stattdessen dieselbe dunkle Auswahlliste wie ueberall sonst.
	g2 := newCard(scrollBody, "2 · Externe Festplatte (Ziel)")
	r2 := newRow(g2)
	driveList, _ := walk.NewListBoxWithStyle(r2, win.LBS_OWNERDRAWFIXED)
	driveList.SetItemStyler(darkListStyler{lb: driveList, get: func() []string { return driveDisplay }})
	darkTheme(driveList)
	btnRefresh := push(r2, "↻ Aktualisieren")
	driveStatus := newLabel(g2, "", colMuted)
	// Hinweis, wenn eine INTERN verbaute Platte als Ziel gewaehlt wird:
	// deren "Anschliessen" gibt es nie, Auto-Sicherung braucht daher
	// einen Intervall unter Punkt 3.
	driveHint := newLabel(g2, "", colAmber)
	driveHint.SetVisible(false)
	updateInternalHint := func() {
		i := driveList.CurrentIndex()
		intern := i >= 0 && i < len(driveItems) && driveItems[i].Kind == "intern"
		driveHint.SetVisible(intern)
		if intern {
			driveHint.SetText("ℹ Interne Platte als Ziel: Für automatische Sicherungen unter Punkt 3 einen Intervall setzen " +
				"(z. B. 24 Stunden) — interne Platten werden ja nie „angesteckt“.")
		}
	}
	newLabel(g2, "Klick auf eine Platte legt sie als Ziel fest. NTFS erforderlich (exFAT/FAT32 "+
		"werden nicht unterstützt); erkannt wird die Platte auch ohne Laufwerksbuchstaben.", colMuted)

	// ---- 3: Automatik ----
	// Kein Text auf der CheckBox selbst: der wuerde vom Windows-Theme
	// SCHWARZ gezeichnet (auf dunklem Grund unlesbar). Der Text sitzt
	// stattdessen in farbigen Labels daneben.
	g3 := newCard(scrollBody, "3 · Automatik & Einstellungen")
	rChk1 := newRow(g3)
	chkAuto, _ := walk.NewCheckBox(rChk1)
	darkTheme(chkAuto)
	chkAuto.SetBackground(cardBrush)
	newLabel(rChk1, "🔌 Beim Anschließen der Festplatte automatisch sichern  (Kernfunktion)", colText)
	rChk2 := newRow(g3)
	chkStart, _ := walk.NewCheckBox(rChk2)
	darkTheme(chkStart)
	chkStart.SetBackground(cardBrush)
	newLabel(rChk2, "🚀 Mit Windows starten — unsichtbar im Hintergrund (nur Tray-Symbol unten rechts)", colText)
	r3a := newRow(g3)
	newLabel(r3a, "Prüfung alle (Sekunden):", colMuted)
	pollLE, _ := walk.NewLineEdit(r3a)
	pollLE.SetTextColor(colFieldTxt)
	darkField(pollLE)
	r3b := newRow(g3)
	newLabel(r3b, "Aufbewahrung (Anzahl Wiederherstellungspunkte):", colMuted)
	keepLE, _ := walk.NewLineEdit(r3b)
	keepLE.SetTextColor(colFieldTxt)
	darkField(keepLE)
	r3c := newRow(g3)
	newLabel(r3c, "Auto-Backup höchstens alle (Stunden, 0 = bei jedem Anschließen):", colMuted)
	autoMinLE, _ := walk.NewLineEdit(r3c)
	autoMinLE.SetTextColor(colFieldTxt)
	darkField(autoMinLE)
	newLabel(g3, "24 = 1× pro Tag · 168 = 1× pro Woche · 0 = bei jedem Anschließen. "+
		"Manuelles „Jetzt sichern“ gilt immer.", colMuted)

	// Ausschluss-Liste: Ordnernamen, die (an jedem Ort) uebersprungen
	// werden — als dunkle Liste wie die Quellen (kein Mehrzeilen-Feld:
	// dessen Enter-/Scroll-Verhalten ist unter Windows unzuverlaessig).
	newLabel(g3, "Ausgeschlossene Ordnernamen — wirksam überall:", colMuted)
	exclList, _ := walk.NewListBoxWithStyle(g3, win.LBS_OWNERDRAWFIXED)
	exclList.SetItemStyler(darkListStyler{lb: exclList, get: func() []string { return exclDisplay }})
	darkTheme(exclList)
	exclList.SetMinMaxSize(walk.Size{Width: 0, Height: 130}, walk.Size{Width: 0, Height: 130})
	rExcl := newRow(g3)
	exclLE, _ := walk.NewLineEdit(rExcl)
	exclLE.SetTextColor(colFieldTxt)
	darkField(exclLE)
	btnExclAdd := push(rExcl, "＋ Hinzufügen")
	btnExclDel := push(rExcl, "✕ Entfernen")
	syncExcludes := func() {
		exclDisplay = append(exclDisplay[:0], core.GetConfig().Excludes...)
		exclList.SetModel(exclDisplay)
	}

	// ---- Aktionen ----
	rAct := newRow(scrollBody)
	nowBtn := push(rAct, "▶  Jetzt sichern")
	nowBtn.SetFont(boldF)
	cancelBtn := push(rAct, "⏹  Abbrechen")
	cancelBtn.SetEnabled(false)

	// ---- Fortschritt: selbst gezeichnet (die Windows-Fortschrittsleiste
	//      blieb auch mit DarkMode-Theme hellgrau und fiel als weißes
	//      Band auf). Rinne + violette Fuellung + Prozenttext. ----
	progPct := 0.0
	paintProgress := func(canvas *walk.Canvas, bounds walk.Rectangle) error {
		canvas.FillRectanglePixels(troughBrush, bounds)
		if progPct > 0 && bounds.Width > 0 && bounds.Height > 0 {
			fill := bounds
			fill.Width = int(float64(bounds.Width) * progPct)
			if fill.Width < 2 {
				fill.Width = 2
			}
			if fill.Width > bounds.Width {
				fill.Width = bounds.Width
			}
			canvas.FillRectanglePixels(accentBrush, fill)
			if fill.Width > 70 {
				canvas.DrawTextPixels(fmt.Sprintf("%d %%", int(progPct*100)), f, colText, fill,
					walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
			}
		}
		return nil
	}
	pb, _ := walk.NewCustomWidgetPixels(scrollBody, 0, paintProgress)
	pb.SetPaintMode(walk.PaintBuffered)
	pb.SetMinMaxSize(walk.Size{Width: 0, Height: 14}, walk.Size{Width: 0, Height: 14})
	pb.SetInvalidatesOnResize(true)
	curLbl := newLabel(scrollBody, "", colMuted)
	lastLbl := newLabel(scrollBody, "Noch keine Sicherung durchgeführt.", colMuted)
	ramLbl := newLabel(scrollBody, "", colMuted)
	ramLbl.SetVisible(false)

	// ---- Verlauf ----
	g4 := newCard(scrollBody, "Verlauf")
	histList, _ := walk.NewListBoxWithStyle(g4, win.LBS_OWNERDRAWFIXED)
	histList.SetItemStyler(darkListStyler{lb: histList, get: func() []string { return histItems }})
	darkTheme(histList)

	// ---- Wiederherstellungspunkte ----
	g5 := newCard(scrollBody, "Wiederherstellungspunkte auf der Zielplatte")
	r5 := newRow(g5)
	rpList, _ := walk.NewListBoxWithStyle(r5, win.LBS_OWNERDRAWFIXED)
	rpList.SetItemStyler(darkListStyler{lb: rpList, get: func() []string { return rpDisplay }})
	darkTheme(rpList)
	btnOpenRp := push(r5, "📂 Im Explorer öffnen")

	// ---- Protokoll ----
	g6 := newCard(scrollBody, "Protokoll (backup_log.txt)")
	logTE, _ := walk.NewTextEdit(g6)
	logTE.SetReadOnly(true)
	logTE.SetTextColor(colLogTxt)
	darkTheme(logTE)
	logTE.SetBackground(logBrush)

	// ---- Logik ----
	syncSources := func() {
		cfg := core.GetConfig()
		srcItems = append([]string(nil), cfg.Sources...)
		srcList.SetModel(srcItems)
	}

	refreshSteam := func() {
		games := core.SteamSaveGames()
		installed := core.SteamInstalledGames()
		extSaves := core.SteamExternalSaves()
		if len(installed) == 0 && len(games) == 0 {
			steamItems = []string{}
			steamLbl.SetText("Kein Steam gefunden — Steam mindestens einmal starten; die Karte füllt sich dann automatisch.")
			steamLbl.SetTextColor(colMuted)
			btnSteam.SetEnabled(false)
			btnSteamExt.SetEnabled(false)
		} else {
			saveMap := map[string]core.SteamGame{}
			for _, g := range games {
				saveMap[g.AppID] = g
			}
			instMap := map[string]bool{}
			steamItems = nil
			var total int64
			withSaves := 0
			extFound := 0
			for _, g := range installed {
				instMap[g.AppID] = true
				if sg, ok := saveMap[g.AppID]; ok {
					steamItems = append(steamItems, fmt.Sprintf("✓ %s (%s)  ·  %.1f MB — Speicherstände im Cloud-Ordner", g.Name, g.AppID, float64(sg.SizeBytes)/1e6))
					total += sg.SizeBytes
					withSaves++
				} else {
					if extDirs := extSaves[g.AppID]; len(extDirs) > 0 {
						extra := ""
						if len(extDirs) > 1 {
							extra = fmt.Sprintf(" (+%d weitere)", len(extDirs)-1)
						}
						steamItems = append(steamItems, fmt.Sprintf("· %s (%s) — Saves außerhalb Steam: %s%s", g.Name, g.AppID, extDirs[0], extra))
						extFound++
					} else {
						steamItems = append(steamItems, fmt.Sprintf("· %s (%s) — keine lokalen Saves gefunden (nur Steam-Cloud oder unerkannter Ordner)", g.Name, g.AppID))
					}
				}
			}
			for _, g := range games {
				if !instMap[g.AppID] {
					steamItems = append(steamItems, fmt.Sprintf("· AppID %s — Überrest, Spiel nicht (mehr) installiert  ·  %.1f MB", g.AppID, float64(g.SizeBytes)/1e6))
				}
			}
			steamLbl.SetText(fmt.Sprintf("Steam: %d Spiel(e) installiert — %d mit Cloud-Saves (%.2f GB), %d mit gefundenen Save-Ordnern außerhalb Steam.", len(installed), withSaves, float64(total)/1e9, extFound))
			steamLbl.SetTextColor(colText)
			btnSteam.SetEnabled(true)
			btnSteamExt.SetEnabled(extFound > 0)
		}
		steamList.SetModel(steamItems)
	}
	btnSteam.Clicked().Attach(func() {
		sd := core.SteamDir()
		if sd == "" {
			return
		}
		ud := filepath.Join(sd, "userdata")
		clone := *core.GetConfig()
		for _, s := range clone.Sources {
			if strings.EqualFold(s, ud) {
				steamLbl.SetText("Der Steam-userdata-Ordner ist bereits als Quelle eingetragen (siehe Punkt 1).")
				steamLbl.SetTextColor(colAmber)
				return
			}
		}
		clone.Sources = append(clone.Sources, ud)
		core.SaveConfig(&clone)
		syncSources()
		steamLbl.SetText("✓ Steam-userdata als Quelle hinzugefügt — die nächsten Sicherungen enthalten alle Spielstände.")
		steamLbl.SetTextColor(colGreen)
	})
	btnSteamExt.Clicked().Attach(func() {
		extSaves := core.SteamExternalSaves()
		added := 0
		clone := *core.GetConfig()
		for _, dirs := range extSaves {
			for _, d := range dirs {
				dup := false
				for _, s2 := range clone.Sources {
					if strings.EqualFold(s2, d) {
						dup = true
						break
					}
				}
				if !dup {
					clone.Sources = append(clone.Sources, d)
					added++
				}
			}
		}
		if added == 0 {
			steamLbl.SetText("Keine neuen Save-Ordner — alle gefundenen sind bereits als Quellen eingetragen.")
			steamLbl.SetTextColor(colAmber)
			return
		}
		core.SaveConfig(&clone)
		syncSources()
		steamLbl.SetText(fmt.Sprintf("✓ %d externe Spielstand-Ordner als Quellen hinzugefügt (siehe Punkt 1).", added))
		steamLbl.SetTextColor(colGreen)
	})
	refreshSteam()

	updateDriveStatus := func() {
		t := core.FindTargetDrive(core.GetConfig())
		if t != "" {
			driveStatus.SetText("✓ Verbunden: " + t)
			driveStatus.SetTextColor(colGreen)
		} else {
			driveStatus.SetText("✗ Zielplatte nicht verbunden")
			driveStatus.SetTextColor(colAmber)
		}
	}

	refreshDrives := func() {
		refreshing = true
		defer func() { refreshing = false }()
		driveItems = core.ListDrives()
		names := make([]string, 0, len(driveItems))
		for _, d := range driveItems {
			label := d.Label
			if label == "" {
				label = "ohne Name"
			}
			extra := ""
			if d.Total > 0 {
				extra = fmt.Sprintf(" · %.0f GB frei", float64(d.Free)/1e9)
			}
			kind := ""
			if d.Kind != "" {
				kind = " · " + d.Kind
			}
			names = append(names, fmt.Sprintf("%s  —  %s (%s)%s%s", d.Path, label, d.FS, kind, extra))
		}
		driveDisplay = names
		driveList.SetModel(names)
		sel := -1
		for i, d := range driveItems {
			if strings.EqualFold(d.Path, core.GetConfig().TargetPath) {
				sel = i
			}
		}
		driveList.SetCurrentIndex(sel)
		updateDriveStatus()
		updateInternalHint()
	}

	triggerBackup := func() {
		if core.BackupRunning() {
			walk.MsgBox(mw, "Hinweis", "Es läuft bereits eine Sicherung.", walk.MsgBoxIconInformation)
			return
		}
		target := core.FindTargetDrive(core.GetConfig())
		if target == "" {
			walk.MsgBox(mw, "Zielplatte nicht gefunden",
				"Bitte die externe Festplatte anschließen und unter Punkt 2 auswählen.",
				walk.MsgBoxIconWarning)
			return
		}
		go func() {
			if _, err := core.RunBackup(core.GetConfig(), target, "manuell"); err != nil {
				core.LogLine("Fehler: %v", err)
			}
		}()
	}

	syncUI := func() {
		done, total, cur := core.SnapshotProgress()
		running := core.BackupRunning()
		if running {
			if total > 0 {
				progPct = float64(done) / float64(total)
				if progPct > 1 {
					progPct = 1
				}
			}
			curLbl.SetText("→ " + cur)
			cancelBtn.SetEnabled(true)
			nowBtn.SetEnabled(false)
			statusLbl.SetText("Sicherung läuft …")
			statusLbl.SetTextColor(colAmber)
		} else {
			progPct = 0
			cancelBtn.SetEnabled(false)
			nowBtn.SetEnabled(true)
			curLbl.SetText("")
			t := core.FindTargetDrive(core.GetConfig())
			if t != "" {
				statusLbl.SetText("✓ Überwachung aktiv — Zielplatte: " + t)
				statusLbl.SetTextColor(colGreen)
			} else {
				statusLbl.SetText("⚠ Zielplatte nicht verbunden — Überwachung läuft trotzdem weiter")
				statusLbl.SetTextColor(colAmber)
			}
		}

		pb.Invalidate()

		if lines := core.TailLog(100); len(lines) > 0 {
			logTE.SetText(strings.Join(lines, "\n"))
		}

		cfg := core.GetConfig()
		hist := make([]string, 0, len(cfg.LastRuns))
		for _, r := range cfg.LastRuns {
			trig := "manuell"
			if r.Trigger == "auto" {
				trig = "automatisch (angeschlossen)"
			}
			hist = append(hist, fmt.Sprintf("%s  ·  %s  ·  %d kopiert / %d unverändert  ·  %.0f s  ·  %s",
				r.Date, trig, r.Copied, r.Skipped, r.DurationSec, r.Result))
		}
		if len(hist) == 0 {
			hist = append(hist, "(noch keine Sicherungen)")
		}
		histItems = hist
		if key := strings.Join(hist, "|"); key != lastHist {
			lastHist = key
			histList.SetModel(hist)
		} else {
			histList.Invalidate()
		}

		rpNames = rpNames[:0]
		if t := core.FindTargetDrive(core.GetConfig()); t != "" {
			if entries, err := os.ReadDir(filepath.Join(t, "BackUpUtility")); err == nil {
				var names []string
				for _, e := range entries {
					if e.IsDir() {
						names = append(names, e.Name())
					}
				}
				sort.Sort(sort.Reverse(sort.StringSlice(names)))
				for i, n := range names {
					if i >= 20 {
						break
					}
					rpNames = append(rpNames, n)
				}
			}
		}
		rpDisplay = rpNames
		if len(rpDisplay) == 0 {
			rpDisplay = []string{"(keine — Zielplatte anschließen)"}
		}
		if key := strings.Join(rpDisplay, "|"); key != lastRPs {
			lastRPs = key
			rpList.SetModel(rpDisplay)
		} else {
			rpList.Invalidate()
		}

		if last := cfg.LastRuns; len(last) > 0 {
			r := last[0]
			lastLbl.SetText(fmt.Sprintf("Letzter Lauf: %s — %d kopiert, %d unverändert, %d Fehler — %s",
				r.Date, r.Copied, r.Skipped, r.Errors, r.Result))
		}

		// System-Wächter: RAM-Takt prüfen (XMP/EXPO-Fallback-Erkennung).
		// Windows loggt BIOS-Fallbacks nicht — der Wächter erkennt sie
		// durch Vergleich mit dem letzten Stand (ram_watch.json).
		ramEv := core.RAMWatchCheck()
		if ramEv.Cur > 0 {
			if ramEv.Rated > 0 && ramEv.Cur < ramEv.Rated-50 {
				ramLbl.SetTextColor(colAmber)
				ramLbl.SetText(fmt.Sprintf("⚠ RAM läuft mit %d MT/s statt %d MT/s — XMP/EXPO im BIOS wieder aktivieren?", ramEv.Cur, ramEv.Rated))
			} else {
				ramLbl.SetTextColor(colMuted)
				ramLbl.SetText(fmt.Sprintf("✓ RAM läuft mit %d MT/s", ramEv.Cur))
			}
			ramLbl.SetVisible(true)
		} else {
			ramLbl.SetVisible(false)
		}
		if ramEv.Kind == "fallback" {
			core.LogLine("System-Waechter: RAM-Fallback erkannt: %d -> %d MT/s (XMP/EXPO im BIOS pruefen)", ramEv.Prev, ramEv.Cur)
			if trayOK {
				tray.ShowInfo("RAM-Fallback erkannt", fmt.Sprintf("RAM-Takt gefallen: %d → %d MT/s.\nXMP/EXPO im BIOS wieder aktivieren!", ramEv.Prev, ramEv.Cur))
			}
		} else if ramEv.Kind == "raise" {
			core.LogLine("System-Waechter: RAM-Takt erhöht: %d -> %d MT/s", ramEv.Prev, ramEv.Cur)
		}
		syncScrollViewContent(scrollBody)
	}

	// ---- Ereignisse ----
	btnAddDir.Clicked().Attach(func() {
		dlg := walk.FileDialog{Title: "Ordner auswählen, der gesichert werden soll"}
		accepted, err := dlg.ShowBrowseFolder(mw)
		if err != nil || !accepted || dlg.FilePath == "" {
			return
		}
		p := dlg.FilePath
		clone := *core.GetConfig()
		for _, s := range clone.Sources {
			if strings.EqualFold(s, p) {
				walk.MsgBox(mw, "Hinweis", "Dieser Ordner ist bereits in der Liste.", walk.MsgBoxIconInformation)
				return
			}
		}
		clone.Sources = append(clone.Sources, p)
		core.SaveConfig(&clone)
		syncSources()
	})

	btnAddFile.Clicked().Attach(func() {
		dlg := walk.FileDialog{Title: "Datei auswählen, die gesichert werden soll",
			Filter: "Alle Dateien (*.*)|*.*"}
		accepted, err := dlg.ShowOpen(mw)
		if err != nil || !accepted || dlg.FilePath == "" {
			return
		}
		p := dlg.FilePath
		clone := *core.GetConfig()
		for _, s := range clone.Sources {
			if strings.EqualFold(s, p) {
				return
			}
		}
		clone.Sources = append(clone.Sources, p)
		core.SaveConfig(&clone)
		syncSources()
	})

	btnDelSrc.Clicked().Attach(func() {
		i := srcList.CurrentIndex()
		cfg := core.GetConfig()
		if i < 0 || i >= len(cfg.Sources) {
			walk.MsgBox(mw, "Hinweis", "Bitte zuerst einen Eintrag in der Liste auswählen.", walk.MsgBoxIconInformation)
			return
		}
		clone := *cfg
		clone.Sources = append(clone.Sources[:i], clone.Sources[i+1:]...)
		core.SaveConfig(&clone)
		syncSources()
	})

	btnDefSrc.Clicked().Attach(func() {
		sug := core.SuggestedSources()
		if len(sug) == 0 {
			walk.MsgBox(mw, "Hinweis", "Keine Standardordner gefunden.", walk.MsgBoxIconInformation)
			return
		}
		clone := *core.GetConfig()
		added := 0
		for _, p := range sug {
			exists := false
			for _, s := range clone.Sources {
				if strings.EqualFold(s, p) {
					exists = true
					break
				}
			}
			if !exists {
				clone.Sources = append(clone.Sources, p)
				added++
			}
		}
		core.SaveConfig(&clone)
		syncSources()
		core.LogLine("%d Standardordner hinzugefügt.", added)
	})

	btnRefresh.Clicked().Attach(refreshDrives)

	driveList.CurrentIndexChanged().Attach(func() {
		if refreshing {
			return
		}
		i := driveList.CurrentIndex()
		if i < 0 || i >= len(driveItems) {
			return
		}
		d := driveItems[i]
		clone := *core.GetConfig()
		clone.TargetPath = d.Path
		clone.TargetLabel = d.Label
		core.SaveConfig(&clone)
		core.LogLine("Zielplatte festgelegt: %s (%s)", d.Path, d.Label)
		updateDriveStatus()
		updateInternalHint()
	})

	chkAuto.CheckedChanged().Attach(func() {
		clone := *core.GetConfig()
		clone.AutoOnConnect = chkAuto.Checked()
		core.SaveConfig(&clone)
	})

	chkStart.CheckedChanged().Attach(func() {
		on := chkStart.Checked()
		go func() {
			var err error
			if on {
				err = core.AutostartSet()
			} else {
				err = core.AutostartRemove()
			}
			if err != nil {
				core.LogLine("Autostart-Fehler: %v", err)
			} else {
				core.LogLine("Autostart mit Windows: %v", on)
			}
		}()
	})

	pollLE.TextChanged().Attach(func() {
		n, err := strconv.Atoi(strings.TrimSpace(pollLE.Text()))
		if err != nil || n < 1 || n > 3600 {
			return
		}
		clone := *core.GetConfig()
		clone.PollSeconds = n
		core.SaveConfig(&clone)
	})

	keepLE.TextChanged().Attach(func() {
		n, err := strconv.Atoi(strings.TrimSpace(keepLE.Text()))
		if err != nil || n < 1 || n > 100 {
			return
		}
		clone := *core.GetConfig()
		clone.KeepHistory = n
		core.SaveConfig(&clone)
	})

	autoMinLE.TextChanged().Attach(func() {
		n, err := strconv.Atoi(strings.TrimSpace(autoMinLE.Text()))
		if err != nil || n < 0 || n > 87600 {
			return
		}
		clone := *core.GetConfig()
		clone.AutoMinHours = n
		core.SaveConfig(&clone)
	})

	addExclusion := func() {
		name := strings.TrimSpace(exclLE.Text())
		if name == "" {
			walk.MsgBox(mw, "Hinweis", "Bitte zuerst einen Ordnernamen eingeben (z. B. Cache).", walk.MsgBoxIconInformation)
			return
		}
		clone := *core.GetConfig()
		for _, e := range clone.Excludes {
			if strings.EqualFold(e, name) {
				walk.MsgBox(mw, "Hinweis", "Dieser Name ist bereits in der Liste.", walk.MsgBoxIconInformation)
				return
			}
		}
		clone.Excludes = append(clone.Excludes, name)
		core.SaveConfig(&clone)
		exclLE.SetText("")
		syncExcludes()
	}

	btnExclAdd.Clicked().Attach(addExclusion)
	exclLE.KeyDown().Attach(func(key walk.Key) {
		if key == walk.KeyReturn {
			addExclusion()
		}
	})

	btnExclDel.Clicked().Attach(func() {
		i := exclList.CurrentIndex()
		cfg := core.GetConfig()
		if i < 0 || i >= len(cfg.Excludes) {
			walk.MsgBox(mw, "Hinweis", "Bitte zuerst einen Eintrag in der Liste auswählen.", walk.MsgBoxIconInformation)
			return
		}
		clone := *cfg
		clone.Excludes = append(clone.Excludes[:i], clone.Excludes[i+1:]...)
		core.SaveConfig(&clone)
		syncExcludes()
	})

	nowBtn.Clicked().Attach(triggerBackup)
	cancelBtn.Clicked().Attach(func() { core.RequestCancel() })

	btnOpenRp.Clicked().Attach(func() {
		i := rpList.CurrentIndex()
		if i < 0 || i >= len(rpNames) {
			walk.MsgBox(mw, "Hinweis", "Bitte zuerst einen Wiederherstellungspunkt auswählen.", walk.MsgBoxIconInformation)
			return
		}
		t := core.FindTargetDrive(core.GetConfig())
		if t == "" {
			walk.MsgBox(mw, "Zielplatte nicht verbunden", "Bitte die externe Festplatte anschließen.", walk.MsgBoxIconWarning)
			return
		}
		p := filepath.Join(t, "BackUpUtility", rpNames[i])
		if err := core.OpenPath(p); err != nil {
			walk.MsgBox(mw, "Fehler", "Konnte den Ordner nicht öffnen:\n"+err.Error(), walk.MsgBoxIconError)
		}
	})

	// ---- Anfangszustand ----
	syncSources()
	refreshDrives()
	chkAuto.SetChecked(core.GetConfig().AutoOnConnect)
	if on, _ := core.AutostartStatus(); on {
		chkStart.SetChecked(true)
	}
	pollLE.SetText(strconv.Itoa(core.GetConfig().PollSeconds))
	keepLE.SetText(strconv.Itoa(core.GetConfig().KeepHistory))
	autoMinLE.SetText(strconv.Itoa(core.GetConfig().AutoMinHours))
	syncExcludes()
	syncUI()

	// ================== Reiter 2: System-Check ==================
	pageCheck, _ := walk.NewTabPage()
	pageCheck.SetTitle("🧠  System-Check")
	pageCheck.SetBackground(bg)
	tabs.Pages().Add(pageCheck)

	checkScroll, _ := walk.NewScrollView(pageCheck)
	checkScroll.SetScrollbars(false, true)
	checkScroll.SetBackground(bg)
	darkTheme(checkScroll)
	darkThemeScrollbarHWND(checkScroll.Handle())
	{
		cv := walk.NewVBoxLayout()
		cv.SetMargins(walk.Margins{HNear: 14, VNear: 10, HFar: 6, VFar: 12})
		cv.SetSpacing(8)
		checkScroll.SetLayout(cv)
	}
	checkScroll.SizeChanged().Attach(func() { darkThemeScrollbarHWND(checkScroll.Handle()); syncScrollViewContent(checkScroll) })

	checkHead := newCard(checkScroll, "🧠 System-Check — was dieser PC besser machen kann")
	checkHint := newLabel(checkHead, "Nur was lesbar ist wird geprüft — jede Warnung nennt die konkrete Aktion.", colMuted)

	checkBtnRow := newRow(checkScroll)
	checkBtn := push(checkBtnRow, "⟳  Jetzt prüfen")

	var auditRows []string
	auditList, _ := walk.NewListBoxWithStyle(checkScroll, win.LBS_OWNERDRAWFIXED)
	auditList.SetItemStyler(auditStyler{lb: auditList, get: func() []string { return auditRows }})
	darkTheme(auditList)
	auditList.SetMinMaxSize(walk.Size{Width: 0, Height: 120}, walk.Size{Width: 0, Height: 100000})
	auditList.SetModel(auditRows)

	refreshAudit := func() {
		auditRows = nil
		auditRows = append(auditRows, "—  Letzte Prüfung: "+time.Now().Format("02.01.2006 15:04:05")+" —")
		for _, f := range core.RunAudit() {
			auditRows = append(auditRows, core.RenderFinding(f, 105)...)
		}
		auditRows = append(auditRows, "—  Ende des Berichts —")
		auditList.SetModel(auditRows)
		checkHint.SetText(fmt.Sprintf("Prüfung abgeschlossen: %s", core.AuditSummary(auditRows)))
		syncScrollViewContent(checkScroll)
	}
	checkBtn.Clicked().Attach(refreshAudit)
	tabs.CurrentIndexChanged().Attach(func() {
		if tabs.CurrentIndex() == 1 && len(auditRows) <= 1 {
			refreshAudit()
		}
	})

	// ---- Symbol (Fenster + Tray) ----
	var ico *walk.Icon
	if img, err := png.Decode(bytes.NewReader(logoPNG)); err == nil {
		if i2, err2 := walk.NewIconFromImageForDPI(img, 96); err2 == nil {
			ico = i2
			mw.SetIcon(ico)
		}
	}
	if ico != nil {
		if ni, err := walk.NewNotifyIcon(mw); err == nil {
			ni.SetIcon(ico)
			ni.SetToolTip("BackUp Utility v" + version + " — Backup-Agent (Platte anstecken = automatisches Backup)")
			addMenu := func(text string, fn func()) {
				a := walk.NewAction()
				a.SetText(text)
				a.Triggered().Attach(fn)
				ni.ContextMenu().Actions().Add(a)
			}
			addMenu("Fenster anzeigen", func() { mw.Show() })
			addMenu("▶ Jetzt sichern", func() { triggerBackup() })
			ni.ContextMenu().Actions().Add(walk.NewSeparatorAction())
			addMenu("Beenden", func() {
				exiting = true
				ni.Dispose()
				mw.Close()
			})
			ni.SetVisible(true)
			ni.MouseDown().Attach(func(x, y int, btn walk.MouseButton) {
				if btn == walk.LeftButton {
					mw.Show()
				}
			})
			tray = ni
			trayOK = true
		}
	}

	// Fenster-X = in den Hintergrund (Tray), echtes Beenden über Tray-Menü
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if exiting {
			return
		}
		if trayOK {
			*canceled = true
			mw.Hide()
			tray.ShowInfo("BackUp Utility", "Läuft weiter im Hintergrund.\nPlatte anstecken → Backup startet automatisch.")
		}
	})

	// ---- Hintergrund: Ueberwachung + UI-Auffrischung ----
	core.StartWatcher()
	go func() {
		t := time.NewTicker(1200 * time.Millisecond)
		for range t.C {
			mw.Synchronize(func() { syncUI() })
		}
	}()

	if hidden && trayOK {
		mw.Hide()
		tray.ShowInfo("BackUp Utility läuft",
			"Die Überwachung läuft unsichtbar im Hintergrund.\nPlatte anstecken → Backup startet automatisch.")
		core.LogLine("Gestartet im Hintergrund-Modus (Tray).")
		// Automatik-Update: den Updater kopflos auf GitHub-Neuheit prüfen
		// lassen (erst nach kurzer Frist, damit der Tray komplett oben
		// ist; findet er eine neue Version, beendet er dieses Programm
		// selbst, spielt ein und startet es unsichtbar neu).
		go func() {
			time.Sleep(6 * time.Second)
			upd := filepath.Join(core.ExeDir(), "BackUpUtilityUpdate.exe")
			if _, err := os.Stat(upd); err != nil {
				return
			}
			cmd := exec.Command(upd, "-auto", "-hidden", "-nopause")
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
			cmd.Start()
		}()
	} else {
		mw.Show()
	}

	// Scrollbares Hauptfenster (kleine Bildschirme): Scrollleiste aktivieren
	// und Fensterprozedur ergänzen — nach dem ersten Layout starten.
	subclassScrollViewWheel(scrollBody)
	syncScrollViewContent(scrollBody)

	mw.Run()

	if tray != nil {
		tray.Dispose()
	}
}
