# Bibliotheks-Patch (lxn/walk)

Der Quellcode nutzt eine lokale `vendor/`-Kopie (entsteht mit `go mod vendor`)
mit genau einem Patch. Der Patch ist **nötig**, damit das Fenster auf kleinen
Bildschirmen verkleinert werden kann: walk erzwingt sonst als Mindesthöhe das
komplette Layout-Minimum (~1000 px).

Nach `go mod vendor` in `vendor/github.com/lxn/walk/form.go` im
`case win.WM_GETMINMAXINFO:`-Zweig den Layout-Minimum-Block ersetzen:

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

(Statt des ursprünglichen Blocks, der `min` aus `CreateLayoutItemsForContainer`
berechnet, per `maxi(...)` mit `SizeFrom96DPI(fb.minSize96dpi, fb.DPI())`
verschneidet und zusätzlich `PtMaxTrackSize` setzt.)
(Statt des ursprünglichen Blocks, der `min` aus `CreateLayoutItemsForContainer`
berechnet und per `maxi(...)` mit `minSize` verschneidet.)
