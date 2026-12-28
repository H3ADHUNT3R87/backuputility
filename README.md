# 🛡️ BackUp Utility — Backup-Programm für Windows (v1.14.0)

Ein eigenes Backup-Programm nach dem Vorbild von Veeam: **Sobald die vorher ausgewählte externe Festplatte angesteckt wird, startet automatisch ein Backup der vorher festgelegten Ordner/Dateien.**

**v1.3.0: Echtes Windows-Programmfenster** (Dunkelmodus, eigenes Logo) — kein CMD, kein Browser. Läuft optional unsichtbar im Hintergrund (Tray-Symbol) und nach jedem Neustart.

![Logo](logo_banner.png)

## ⬇️ Download (immer die neueste Version)

### [⬇️ **BackUpUtilitySetup.exe herunterladen & starten**](https://github.com/H3ADHUNT3R87/backuputility/releases/latest/download/BackUpUtilitySetup.exe)

*(die ZIP mit allen Dateien und die Update-EXE gibt es auf der [Releases-Seite](https://github.com/H3ADHUNT3R87/backuputility/releases/latest))*

## 🌍 Installation über GitHub (ab v1.7.0)

1. **[BackUpUtilitySetup.exe herunterladen](https://github.com/H3ADHUNT3R87/backuputility/releases/latest/download/BackUpUtilitySetup.exe)** und starten — direkt, ohne Releases-Seite
2. GitHub-Repository eintragen (Format `benutzer/repository`) — ist im Installer dauerhaft vorgegeben, wenn du mir den Namen sagst
3. Installationsordner wählen (Vorschlag: `%LOCALAPPDATA%\BackUpUtility`), ggf. Autostart-Häkchen
4. „Herunterladen & installieren" — der Installer holt sich **immer die neueste Release** direkt von GitHub

Spätere Updates laufen wie gehabt über die `BackUpUtilityUpdate.exe` (ZIP in den Programmordner legen) — die ZIP gibt es dann ebenfalls auf der [GitHub-Releases-Seite](https://github.com/H3ADHUNT3R87/backuputility/releases/latest). *Hinweis: Das Repo muss öffentlich sein, sonst kann der Installer die Release nicht finden.*

## 📦 Was ist im Ordner?

| Datei/Ordner | Zweck |
|---|---|
| **[BackUpUtilitySetup.exe](https://github.com/H3ADHUNT3R87/backuputility/releases/latest/download/BackUpUtilitySetup.exe)** (Installer) · **[BackUpUtility_v1.14.0_Windows.zip](https://github.com/H3ADHUNT3R87/backuputility/releases/latest)** (Paket, nur über Releases) | ⭐ **Das fertige Paket für Windows** — entpacken, EXE starten, fertig |
| `BackUpUtility/BackUpUtility.exe` | Das Programm (Fenster + Hintergrund-Agent in einer EXE) |
| `BackUpUtility/BackUpUtilityKonsole.exe` | Konsole-Befehle für Profis (`-backupnow`, `-watch`, `-autostart`) |
| `BackUpUtility/BackUpUtilityUpdate.exe` | Der Updater — spielt neue Versionen per Doppelklick ein |
| `BackUpUtility/LIESMICH.txt` | Kurz-Anleitung (liegt auch im ZIP) |
| `logo.png` / `logo_banner.png` | Programm-Logo (512 px / Banner) |
| `index.html` | Design-Vorschau im Browser (nur Optik, Simulation) |
| `backup_agent.py` | Alte Python-Variante (historisch, nicht mehr nötig) |
| `go-src/` | Kompletter Quellcode (Go, natives Win32-GUI-Framework `walk`) |

## 🧭 Erstinstallation (einmalig, ca. 5 Minuten)

**1. Geeigneten Ordner wählen — wichtig!**
Das ZIP entpacken, z. B. nach `C:\BackUpUtility` oder `%LOCALAPPDATA%\BackUpUtility`.
⚠️ **Nicht** nach `C:\Programme\`: Das Programm legt `config.json`, `backup_log.txt` und den `update`-Ordner **neben die EXE** und braucht dort Schreibrechte.

**2. Starten**
`BackUpUtility.exe` doppelklicken → das **Programmfenster** öffnet sich.
SmartScreen-Warnung: „Weitere Info“ → „Trotzdem ausführen“ (läuft komplett offline).

**3. Einrichten (alles im Programmfenster):**
- **Punkt 1** — „Standardordner“ klicken (Desktop, Dokumente, Bilder …) oder eigene Ordner/Dateien hinzufügen
- **Punkt 2** — externe Festplatte anschließen → „↻ Aktualisieren“ → Platte auswählen (muss NTFS sein; exFAT/FAT32 werden nicht unterstützt)
- **Punkt 3** — „🔌 Beim Anschließen automatisch sichern“ ist ab Werk AN; empfohlen: „🚀 Mit Windows starten“ ankreuzen → läuft künftig unsichtbar im Hintergrund

**4. Testlauf — einmal verifizieren!**
a) „▶ Jetzt sichern“ → Lauf muss fehlerfrei durchlaufen.
b) Platte **abstecken und wieder anstecken** → jetzt muss das Backup **von selbst** starten (Verlauf/Protokoll prüfen).
c) Wiederherstellungspunkt „Im Explorer öffnen“ und eine Datei zurückkopieren — nur wenn das klappt, ist das Backup wirklich wertvoll.

**5. Fertig**
Fortsan gilt: Platte anstecken → Backup läuft automatisch. Danach Platte abstecken & getrennt lagern.

> **💡 Mehrere PCs?** Dieselbe externe Platte kann an mehreren Rechnern genutzt werden — jede Sicherung bekommt einen eigenen Zeitstempel-Ordner (`BackUpUtility\<Datum_Uhrzeit>`). Die Erstinstallation einfach auf jedem PC einmal durchlaufen.

## ⚙️ Wie die Automatik funktioniert

- Der Agent prüft **alle 3 Sekunden** (einstellbar), ob die festgelegte Platte angeschlossen wird (Erkennung über **Laufwerksbuchstabe UND Datenträgername** — findet sie auch, wenn Windows den Buchstaben wechselt)
- Erkennt er sie **neu** → startet sofort die Sicherung
- **Inkrementell per Hardlink:** Unveränderte Dateien werden aus dem letzten Wiederherstellungspunkt verknüpft — jede Sicherung dauert nur Sekunden, jeder Punkt-Ordner ist trotzdem **komplett** (Wiederherstellen = Ordner öffnen, Dateien zurückkopieren)
- Auf der Platte landet alles unter `BackUpUtility\<Datum_Uhrzeit>\`
- **Aufbewahrung:** nur die letzten N Punkte bleiben erhalten (Standard 7, im Programm einstellbar)

## 🖥️ Fenster vs. Hintergrund

| Aktion | Verhalten |
|---|---|
| EXE doppelklicken | Programmfenster öffnet sich (Einstellungen, Verlauf, Protokoll) |
| Fenster-**✕** | Programm geht in den **Tray** (Hintergrund) und überwacht weiter |
| Tray **Linksklick** | Fenster wieder anzeigen |
| Tray **Rechtsklick** | Fenster anzeigen / Jetzt sichern / **Beenden** |
| Häkchen „Mit Windows starten“ | Startet nach jedem Neustart **unsichtbar** (nur Tray) |

## 🔄 Updates einspielen (die Update-EXE)

**Ganz einfach ab v1.4.0 — nur die ZIP:**

1. Neue Update-ZIP (z. B. `BackUpUtility_v1.6.0_Windows.zip`) **in den Programmordner legen** — oder die ZIP **direkt auf `BackUpUtilityUpdate.exe` ziehen**
2. **`BackUpUtilityUpdate.exe` doppelklicken**

Der Updater findet die ZIP selbst, prüft die Version (aus `update_info.json` in der ZIP oder aus dem Dateinamen), entpackt sie, sichert die alten Dateien kurz als `.bak`, ersetzt sie (deine `config.json` bleibt erhalten!), entfernt die `.bak`-Sicherungen nach erfolgreichem Update automatisch und startet das Programm neu, falls es lief. Die ZIP wandert danach in `update_erledigt/` und kann gelöscht werden.

Alternativ weiterhin: Ordner `update` mit entpackten Dateien + `update_info.json` (Formatvorlage im Paket) oder Online-Modus per `-url https://…/`. Mit `-check` prüft der Updater nur.

## 🧠 System-Wächter: RAM-Fallback erkennen (neu ab v1.8.0)

Windows zeichnet BIOS-Rückfälle des RAM-Takts (XMP/EXPO → JEDEC-Standard, z. B. 6000 → 4800 MT/s nach Bios-Reset) **nicht** im Event-Log auf. Der System-Wächter beobachtet deshalb den aktuell konfigurierten Takt (SMBIOS, ohne Adminrechte) und meldet einen Rückschritt sofort: **Warnzeile im Fenster + Tray-Hinweis + Eintrag im Protokoll**. Läuft der Takt wieder auf Profil, gibt es eine „aktiv“-Anzeige. Kurzcheck per Konsole: `BackUpUtilityKonsole.exe -ram`

## 🩺 System-Check-Reiter (neu ab v1.9.0)

Neuer Reiter neben „Backup": das Programm erzeugt aus den Daten **dieses PCs** personalisierte Verbesserungsempfehlungen — nur was es wirklich ohne Adminrechte auslesen kann (SMBIOS: RAM-Takte/BIOS/Board, Platten: Format/Art/Freiraum, Backup-Einstellungen, Autostart, Energieplan). Jede Warnung (⚠) kommt mit konkreter Aktion, Optimales wird mit ✓ bestätigt. Immer auch per Konsole: `BackUpUtilityKonsole.exe -audit`

## 🛡️ Erweiterter System-Check (ab v1.10.0)

**Ohne Admin:** WHEA-Hardwarefehler und unsaubere Abschaltungen der letzten 30 Tage (korrelierbar mit RAM-Fallbacks!), Systemlaufzeit, ausstehender Neustart. **Als Administrator gestartet zusätzlich:** SMART-Gesundheit jeder Platte (reallokierte/wartende/unkorrigierbare Sektoren — erkennbar, BEVOR die Platte ausfällt), Temperatur, Ruhezustands-Blocker. Der Bericht zeigt automatisch, welcher Modus aktiv ist.

## 🔎 Setup erkennt vorhandene Installation (ab v1.13.4)

Das Setup prüft beim Start selbst, ob das Programm schon installiert ist — zuerst über den Windows-Eintrag („Apps & Features"), dann über übliche Ordner wie `D:\BackUpUtility` auf allen festen Laufwerken — und **schlägt diesen Ordner direkt vor** (grüner Hinweis „✓ Bereits installiert: vX — Installation wird aktualisiert"). Kein manuelles Umstellen des Pfads mehr nötig.

## 🗑 Deinstallation (ab v1.11.0)

Im Programmordner liegt **BackUpUtilityUninstall.exe** — Doppelklick genügt. Es beendet laufende Programmteile, entfernt Autostart und den Eintrag unter „Apps & Features" und räumt den Programmordner auf. **Standardmäßig bleiben deine Einstellungen (config.json) und die Wiederherstellungspunkte auf der Zielplatte erhalten** (Haken im Dialog). Alternativ: *Windows-Einstellungen → Apps → Installierte Apps → „BackUp Utility" → Deinstallieren*.

## 🎮 Steam-Speicherstände sichern (ab v1.12.0)

Die Karte **„Steam-Speicherstände"** erkennt die Steam-Installation (Registry), listet **pro Spiel** die lokalen Cloud-Speicherstände (`Steam\userdata\<Konto-ID>\<AppID>\remote`) inkl. Größe und fügt sie auf einen Klick als Quelle hinzu — es werden **nur Saves gesichert, keine kompletten Spiele** (die sind über Steam jederzeit neu ladbar). Screenshots (AppID 760) werden ausgenommen. Ältere Spiele ohne Steam-Cloud sichern zusätzlich über `Dokumente\My Games` bzw. `%USERPROFILE%\Saved Games`. Seit v1.12.1 listet die Karte **alle installierten Spiele** (✓ = lokale Saves im Cloud-Ordner, · = Saves nur in Steam-Cloud bzw. in anderen Ordnern wie `Dokumente\My Games` — Reste nicht mehr installierter Spiele sind gekennzeichnet), und die Liste wächst mit statt innener zu scrollen. Seit v1.13.0 findet das Programm auch **Save-Ordner außerhalb Steam automatisch** (für jedes Spiel werden `Dokumente\My Games`, `Dokumente`, `%USERPROFILE%\Saved Games`, AppData Local/Roaming/LocalLow sowie Save-Unterordner im Spielordner durchsucht) — der gefundene Pfad steht direkt hinter dem Spiel, und der Button **„externe Save-Ordner hinzufügen“** nimmt alle Treffer auf einen Klick als Quellen auf. Live-Liste: `BackUpUtilityKonsole.exe -steam`

## 🔄 Automatische Updates (ab v1.14.0)

Beim Start mit Windows prüft das Programm **im Hintergrund bei GitHub**, ob eine neue Version vorliegt. Falls ja: Programm beenden → Update einspielen → Programm unsichtbar neu starten — **ganz ohne Zutun**. Fehlgeschlagene Checks (kein Netz etc.) werden still übergangen und beim nächsten Start erneut versucht. Manuell bleibt alles wie gehabt (ZIP in den Ordner legen → `BackUpUtilityUpdate.exe`). Der Automatik-Check läuft nur beim unsichtbaren Autostart — manuelle Starts prüfen nicht von selbst.

## 🛠 Nützliche Befehle (BackUpUtilityKonsole.exe)

```
BackUpUtilityKonsole.exe -backupnow     sofort sichern (ohne Fenster)
BackUpUtilityKonsole.exe -watch         Überwachung in der Konsole
BackUpUtilityKonsole.exe -autostart on  Autostart an (off / status)
BackUpUtility.exe -hidden               Programm unsichtbar starten
BackUpUtility.exe -version              Version anzeigen
```

## ⚠️ Wichtige Hinweise

- **Dateisystem:** Die externe Platte muss **NTFS** sein (exFAT/FAT32 werden nicht unterstützt). Prüfen: Rechtsklick auf Laufwerk → Eigenschaften → Dateisystem.
- **BitLocker:** Verschlüsselte Platte muss beim Backup entsperrt sein. Wiederherstellungsschlüssel: account.microsoft.com/devices/recoverykey
- **Nur Dateien/Ordner:** Dieses Tool sichert Dateien & Ordner zuverlässig. Für ein komplettes **Windows-System-Image** (Boot-Notfall) weiterhin Veeam Agent FREE oder Rescuezilla nutzen.
- **Umzug von „VeeamClone“:** Sicherungen der allerersten Version liegen ggf. im Ordner `VeeamClone\` auf der Platte — einfach in `BackUpUtility\` umbenennen, dann findet das Programm sie als Wiederherstellungspunkte wieder.

## ⚙️ Auto-Backup-Häufigkeit & Ausschlüsse (neu ab v1.6.0)

- **Häufigkeit:** Standardmäßig wird bei jedem Anschließen der Zielplatte gesichert. Wer will, stellt unter Punkt 3 einen Mindestabstand ein: `24` = 1× pro Tag, `168` = 1× pro Woche, `0` = bei jedem Anschließen. Bleibt die Platte dauerhaft angesteckt, sichert das Programm nach Ablauf des Intervalls von selbst nach. Das manuelle „Jetzt sichern“ ist davon unabhängig immer möglich.
- **Ausschlüsse:** scrollbare Liste mit Eingabefeld und Hinzufügen/Entfernen-Buttons — die eingetragenen Ordnernamen werden an *jedem* Ort der Quellen übersprungen — vorausgefüllt mit `Cache`, `Temp`, `BrowserCache`, `CrashDumps`, `WER`, `WinSAT` u. a. So kann z. B. `AppData\Local` als Quelle drinbleiben, ohne dass Caches mitgesichert werden. Eine explizit hinzugefügte Quelle selbst wird nie ausgeschlossen.

## ❓ Warum sehe ich „Zugriff verweigert“-Meldungen?

- **Windows-Verknüpfungen** wie „Eigene Bilder/Musik/Videos“ in „Dokumente“ sind nur System-Internlinks auf die echten Ordner (Bilder/Musik/Videos). Seit v1.5.1 werden sie automatisch übersprungen und erzeugen keine Fehler mehr.
- **Geschützte Cache-/Systemordner** (z. B. `AppData\Local\Epic Games\...\BrowserCache`, `Temp\WinSAT`) verweigern anderen Programmen gezielt den Zugriff. Das Programm überspringt sie mit einer „Warnung“ und läuft normal weiter — solche wegwirfbaren Cache-Inhalte gehören nicht in eine Sicherung (seit v1.6.0 standardmäßig sogar automatisch ausgeschlossen).

## 🎨 Optik (v1.5.1)

Kompletter Dunkelmodus auch in den Eingabefeldern: abgedunkelte Listen/Felder mit heller Schrift, dunkle Scrollbalken, dunkle Buttons und GroupBox-Titel (Windows 10 1809+/11). Fortschrittsbalken dunkel, Auswahl in Violett passend zum Logo.

## 🧪 Neu bauen / eigene Updates erzeugen

Der Quellcode liegt in `go-src/` (Go 1.22+; GUI-Framework: `lxn/walk`, natives Win32):

```bash
cd go-src
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o BackUpUtility.exe ./cmd/backuputility
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o BackUpUtilityKonsole.exe ./cmd/konsole
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o BackUpUtilityUpdate.exe ./cmd/updater
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o BackUpUtilitySetup.exe ./cmd/setup
```

**Wichtig:** Vor dem Build `go mod vendor` ausführen und den Walk-Patch aus `go-src/PATCHES.md` anwenden (Mindestfenstergröße) — sonst lässt sich das Fenster auf kleinen Bildschirmen nicht verkleinern.

Version steckt jeweils in `main.go` (`var version = "…"`) bzw. im Installer in `cmd/setup/logic.go` (`var setupVersion`). Einfach in diesem Chat sagen „gib mir ein Update auf v1.4" — ich baue die neue EXE inkl. passender `update_info.json`.

### 📤 Upload nach GitHub (Workflow mit dem Agenten)

**Stehende Regel an den Agenten:** Wenn hier ein neues ZIP/Update gebaut wird, das auf GitHub soll, **frag den Nutzer zuerst nach einem frischen Token** — Tokens werden aus Sicherheitsgründen nach Gebrauch gelöscht bzw. laufen ab.

Der Ablauf (von hier aus):
1. **Token vom Nutzer abfragen:** GitHub → Settings → Developer settings → *Fine-grained tokens* → Generate: Repository access = `H3ADHUNT3R87/backuputility` (oder *All repositories*), Permissions = **Contents: Read and write** (+ **Administration: Read and write**, falls das Repo noch nicht existiert). Token wird nur im Befehls-Header benutzt, nie in Dateien gespeichert.
2. **Repo-Dateien hochladen** (je Datei ein `PUT`):
   `PUT https://api.github.com/repos/H3ADHUNT3R87/backuputility/contents/<pfad>` mit JSON `{"message":"…","content":"<base64>"}` — bei Updates vorher den `sha` der Datei holen und mitschicken.
3. **Release anlegen:**
   `POST https://api.github.com/repos/…/releases` mit `{"tag_name":"v1.7.2","name":"BackUp Utility v1.7.2","body":"Changelog"}`.
4. **Assets anhängen:**
   `POST https://uploads.github.com/repos/…/releases/<id>/assets?name=BackUpUtilitySetup.exe` (Content-Type `application/octet-stream`, Binärdaten im Body) — für Setup-EXE und ZIP.
5. **Prüfen (ohne Token):** `GET https://api.github.com/repos/…/releases/latest` + Download-Test von `releases/latest/download/…`. Der Installer sucht automatisch die *neueste* Release.
6. **Nutzer anweisen, den Token danach zu löschen.**

Der Installer hat den Repo-Namen fest eingebaut (`defaultRepo` in `cmd/setup/gui_windows.go`) — bei Repo-Umzug dort anpassen und neu bauen. GitHub-API mag via Python-`urllib` gelegentlich 404/403 liefern; mit `curl` funktioniert der gleiche Aufruf zuverlässig.

---

*Eigenes Privatprojekt zum Lernen & für den Hausgebrauch — unabhängig von der Veeam Software AG.*
