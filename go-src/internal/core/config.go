package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// RunResult ist ein abgeschlossener Sicherungslauf (fuer Verlauf/Verlaufstabelle).
type RunResult struct {
	Date        string  `json:"date"`
	Copied      int     `json:"copied"`
	Skipped     int     `json:"skipped"`
	Errors      int     `json:"errors"`
	SizeBytes   int64   `json:"size_bytes"`
	DurationSec float64 `json:"duration_sec"`
	Result      string  `json:"result"`  // Erfolgreich / Mit Fehlern / Abgebrochen
	Trigger     string  `json:"trigger"` // auto / manuell
}

// Config ist der komplette Zustand, der in config.json neben der EXE liegt.
type Config struct {
	JobName       string      `json:"job_name"`
	Sources       []string    `json:"sources"`
	Excludes      []string    `json:"excludes"`
	TargetPath    string      `json:"target_path"`
	TargetLabel   string      `json:"target_label"`
	AutoOnConnect bool        `json:"auto_on_connect"`
	AutoMinHours  int         `json:"auto_min_hours"` // Mindestabstand zwischen Auto-Sicherungen (0 = bei jedem Anschliessen)
	PollSeconds   int         `json:"poll_seconds"`
	KeepHistory   int         `json:"keep_history"`
	Port          int         `json:"port"`
	LastRuns      []RunResult `json:"last_runs"`
}

var (
	cfgMu   sync.RWMutex
	cfgData *Config
)

func ExeDir() string {
	exe, err := os.Executable()
	if err != nil {
		cwd, _ := os.Getwd()
		return cwd
	}
	return filepath.Dir(exe)
}

func configPath() string { return filepath.Join(ExeDir(), "config.json") }

// defaultSources schlaegt die ueblichen Benutzerordner vor (nur existierende).
func defaultSources() []string {
	var out []string
	home, err := os.UserHomeDir()
	if err != nil {
		return out
	}
	for _, name := range []string{"Desktop", "Dokumente", "Documents", "Bilder", "Pictures",
		"Musik", "Music", "Videos", "Downloads"} {
		p := filepath.Join(home, name)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// defaultExcludes ist die Standardliste uebersprungener Ordnernamen —
// Cache-/System-Muell, der nie in eine Sicherung gehoert (unabhaengig
// vom Pfad, Gross-/Kleinschreibung egal). In der Oberflaeche aenderbar.
func defaultExcludes() []string {
	return []string{
		"Cache", "Temp", "BrowserCache", "CrashDumps", "WER", "WinSAT",
		"GPUCache", "Code Cache", "DawnCache", "DawnGraphiteCache",
		"DawnWebGPUCache", "ShaderCache", "IconCache", "GrShaderCache",
	}
}

func SuggestedSources() []string { return defaultSources() }

func defaultConfig() *Config {
	return &Config{
		JobName:       "Meine Sicherung",
		Sources:       defaultSources(),
		Excludes:      defaultExcludes(),
		AutoOnConnect: true,
		AutoMinHours:  0,
		PollSeconds:   3,
		KeepHistory:   7,
		Port:          8765,
		LastRuns:      []RunResult{},
	}
}

func fixConfig(c *Config) {
	if c.PollSeconds < 1 {
		c.PollSeconds = 3
	}
	if c.KeepHistory < 1 {
		c.KeepHistory = 7
	}
	if c.Port < 1 || c.Port > 65535 {
		c.Port = 8765
	}
	if c.AutoMinHours < 0 {
		c.AutoMinHours = 0
	}
	if c.Excludes == nil {
		c.Excludes = defaultExcludes()
	}
	// Reparatur: Eine aeltere Version zeigte die Ausschluss-Liste ohne
	// Zeilenumbrueche an und speicherte sie dadurch u. U. als EINEN
	// zusammengeklebten Namen. Solche Faelle werden auf die Standardliste zurueckgesetzt.
	if len(c.Excludes) == 1 && strings.Contains(c.Excludes[0], "BrowserCacheCrashDumps") {
		c.Excludes = defaultExcludes()
	}
	if c.Sources == nil {
		c.Sources = []string{}
	}
	if c.LastRuns == nil {
		c.LastRuns = []RunResult{}
	}
	if c.JobName == "" {
		c.JobName = "Meine Sicherung"
	}
}

func persistLocked(c *Config) {
	data, _ := json.MarshalIndent(c, "", "  ")
	os.WriteFile(configPath(), data, 0644)
}

func LoadConfig() *Config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if data, err := os.ReadFile(configPath()); err == nil {
		var c Config
		if json.Unmarshal(data, &c) == nil {
			fixConfig(&c)
			cfgData = &c
			return &c
		}
	}
	c := defaultConfig()
	cfgData = c
	persistLocked(c)
	return c
}

func GetConfig() *Config {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return cfgData
}

func SaveConfig(c *Config) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	fixConfig(c)
	cfgData = c
	persistLocked(c)
}

// AppendRun haengt einen abgeschlossenen Lauf an den Verlauf an (thread-safe).
func AppendRun(res RunResult) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if cfgData == nil {
		return
	}
	cfgData.LastRuns = append([]RunResult{res}, cfgData.LastRuns...)
	if len(cfgData.LastRuns) > 10 {
		cfgData.LastRuns = cfgData.LastRuns[:10]
	}
	persistLocked(cfgData)
}

// ------------------------- Protokoll -------------------------

var (
	logMu    sync.Mutex
	logLines []string
)

func LogLine(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	line := time.Now().Format("2006-01-02 15:04:05") + "  " + msg
	logMu.Lock()
	logLines = append(logLines, line)
	if len(logLines) > 500 {
		logLines = logLines[len(logLines)-500:]
	}
	logMu.Unlock()
	f, err := os.OpenFile(filepath.Join(ExeDir(), "backup_log.txt"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		f.WriteString(line + "\n")
		f.Close()
	}
	fmt.Println(line)
}

func TailLog(n int) []string {
	logMu.Lock()
	defer logMu.Unlock()
	if n <= 0 || n > len(logLines) {
		n = len(logLines)
	}
	out := make([]string, n)
	copy(out, logLines[len(logLines)-n:])
	return out
}
