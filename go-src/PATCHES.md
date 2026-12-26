# Bibliotheks-Patches (lxn/walk)

Der Quellcode nutzt eine lokale `vendor/`-Kopie (entsteht mit `go mod vendor`)
mit **zwei** Patches. Ohne beide laesst sich das Fenster auf Bildschirmen mit
Windows-Anzeigeskalierung (125/150 %) weder verkleinern noch korrekt
maximieren: walk erzwingt einmal die Mindestgroesse mit Skalierung und
zweimal das komplette Layout-Minimum (~1000 d.p.) als Fenstergroeoe.

## Patch 1: `vendor/github.com/lxn/walk/form.go` — WM_GETMINMAXINFO

Im `case win.WM_GETMINMAXINFO:`-Zweig den Layout-Minimum-Block ersetzen:

```go
mmi := (*win.MINMAXINFO)(unsafe.Pointer(lParam))

// BackUp Utility Patch: Nur minSize96dpi als Mindestgroesse,
// bewusst OHNE DPI-Skalierung (kein SizeFrom96DPI): Bei
// Windows-Skalierung von 125/150/200 % waechst die sonst
// mitgerechnete Mindesthoehe ueber die Bildschirmhoehe hinaus
// (z. B. 520*1,5 = 780 px auf einem 768er-Screen) und Windows
// verweigert dann jede Verkleinerung. Das Layout-Minimum wird
// nicht verwendet, weil ueberschuessiger Inhalt im inneren
// Container scrollt. Werte sind damit physische Pixel.
minSize := fb.minSize96dpi
mmi.PtMinTrackSize = Point{minSize.Width, minSize.Height}.toPOINT()
return 0
```

(Statt des Blocks, der `min` aus `CreateLayoutItemsForContainer` berechnet,
per `maxi(...)` mit `SizeFrom96DPI(fb.minSize96dpi, fb.DPI())` verschneidet.)

## Patch 2: `vendor/github.com/lxn/walk/form.go` — startLayout()

In `func (fb *FormBase) startLayout()` den Zurueckwachs-Block entfernen
(das war der eigentliche Täter: bei jedem Resize-Zug wurde das Fenster per
`SetSizePixels` wieder auf das Layout-Minimum hochgezogen — deshalb liess
sich die Hoehe nicht verkleinern und die Titelzeile verschwand beim
Maximieren):

```go
cs := fb.clientSizeFromSizePixels(fb.proposedSize)

// BackUp Utility Patch: Das Zurueckwachsen des Fensters aufs
// Layout-Minimum ist entfernt. Walk hat hier bei JEDEM Resize-Zug
// (WM_WINDOWPOSCHANGED/Sizing-Loop, auch beim Maximieren) das
// Fenster per SetSizePixels wieder auf das Layout-Minimum
// (~1000 d.p., mit Anzeigeskalierung groesser als der Bildschirm)
// hochgezogen: Deshalb liess sich die Hoehe nicht verkleinern und
// die Titelzeile verschwand beim Maximieren. Ueberschuessiger
// Inhalt scrollt im inneren Container.
```

(Statt `cs := ...` + `min := CreateLayoutItemsForContainer(...)...` +
`if cs.Width < min.Width || cs.Height < min.Height { ... SetSizePixels ... }`.
Die folgenden Zeilen `cbp := ...`, `fb.clientComposite.SetBoundsPixels(...)`
und `fb.performLayout <- cli` bleiben unveraendert — Kinder werden in der
tatsaechlichen Fenstergroesse layoutet.)


## Patch 3 — scrollview.go: ScrollView streckt horizontal (v1.13.1)

**Symptom:** Ab ~1100px Fensterbreite blieb rechts neben der Scrollleiste
(ein Streifen Seitenhintergrund; das ScrollView saß mit seiner Idealbreite
~mittig in der Seite statt sich zu strecken. Auch der System-Check-Reiter
betroffen.

**Ursache:** `ScrollView.CreateLayoutItem` setzte die Layout-Flags
`ShrinkableHorz|GrowableHorz|GreedyHorz` nur bei `Scrollbars(horizontal=true)`.
Mit `SetScrollbars(false, true)` (unser Standard) hatte das ScrollView-Item
KEINE horizontalen Flags — die Box-Strecke (VBL der Seite) vergibt
Zusatzbreite aber nur an `GreedyHorz`-Kinder (boxlayout.go: greedy-Gruppen).

**Fix:** Die drei Horz-Flags werden jetzt immer gesetzt; nur die
Ideal-Höhen-Anpassung (Reserve für einen H-Balken) bleibt an `h` gebunden.

**Risiko:** Keins ersichtlich — mit `h=true` unverändert; H-Scroll-Range
bleibt unbenutzt (WS_HSCROLL aus, syncScrollViewContent setzt X=0).
