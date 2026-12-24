# Bibliotheks-Patch (lxn/walk)

Der Quellcode nutzt eine lokale `vendor/`-Kopie (entsteht mit `go mod vendor`)
mit genau einem Patch. Der Patch ist **nötig**, damit das Fenster auf kleinen
Bildschirmen verkleinert werden kann: walk erzwingt sonst als Mindesthöhe das
komplette Layout-Minimum (~1000 px).

Nach `go mod vendor` in `vendor/github.com/lxn/walk/form.go` im
`case win.WM_GETMINMAXINFO:`-Zweig den Layout-Minimum-Block ersetzen:

```go
mmi := (*win.MINMAXINFO)(unsafe.Pointer(lParam))

// BackUp Utility Patch: Das komplette Layout-Minimum (~1000 px
// Hoehe) ist hoeher als manche Bildschirme — es verhinderte das
// Verkleinern des Fensters und verursachte beim Maximieren
// Geblinke. Das Fenster darf so klein wie minSize96dpi sein
// (BackUp Utility: 480x520); ueberschuessiger Inhalt scrollt
// im inneren Container.
minSize := SizeFrom96DPI(fb.minSize96dpi, fb.DPI())
mmi.PtMinTrackSize = Point{minSize.Width, minSize.Height}.toPOINT()
return 0
```

(Statt des ursprünglichen Blocks, der `min` aus `CreateLayoutItemsForContainer`
berechnet und per `maxi(...)` mit `minSize` verschneidet.)
