package core

// SMARTDrive = Gesundheitsdaten einer Platte (ATA-SMART, nur mit
// Admin-Rechten lesbar; USB/NVMe-Bridges reichen SMART oft nicht
// durch — solche Platten fehlen dann einfach in der Liste).
type SMARTDrive struct {
	Letters  string // zugeordnete Laufwerksbuchstaben, z. B. "C:"
	Model    string
	TempC    int
	Realloc  int // reallokierte Sektoren (0x05)
	Pending  int // wartende instabile Sektoren (0xC5)
	Uncorr   int // unkorrigierbare Sektoren (0xC6)
	PowerOnH int // Betriebsstunden
}

// HardwareEvents = Zähler aus dem Windows-Systemprotokoll (lesbar
// ohne Adminrechte; wevtutil-Abfrage, letzte 30 Tage).
type HardwareEvents struct {
	WHEA      int    // Hardware-Fehlermeldungen (CPU/RAM/PCIe)
	WHEALast  string // Zeitpunkt des letzten Fehlers
	Dirty     int    // unsaubere Abschaltungen (Kernel-Power 41)
	DirtyLast string
}

// SteamGame = ein Spiel mit lokalen Steam-Cloud-Speicherstaenden
// (userdata\<Konto-ID>\<AppID>\remote). Nur fuer die Anzeige bzw.
// als Quelle fuer Backups; die Spiele selbst sind ueber Steam
// neu ladbar und gehoeren nicht in Backups.
type SteamGame struct {
	AppID     string
	Name      string
	Dir       string
	SizeBytes int64
	Installed bool // Name aus appmanifest gefunden = Spiel installiert
}
