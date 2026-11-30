// Syndicate Wars VR launcher: where things are installed, and the settings.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Version is the launcher's version, set at build time
// (-ldflags "-X main.Version=...").
var Version = "dev"

// Layout is the install folder:
//
//	gamedata/          the game's data: the original files, the fan
//	                   packages, music, and conf/ + language/ of the version
//	versions/<v>/      the game's programs, one folder per version
//	current.txt        the version played
//	hd/                the upgraded look's models (the HD pack), if installed
//	snapshots/         the in-game snapshots (bug reports)
//	logs/              one log per run
//	downloads/         downloads in progress, and the fan packages kept
type Layout struct {
	Root string
}

func DefaultRoot() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "SyndicateVR")
		}
		return filepath.Join(home, "AppData", "Local", "SyndicateVR")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "SyndicateVR")
	default:
		if d := os.Getenv("XDG_DATA_HOME"); d != "" {
			return filepath.Join(d, "syndicate-vr")
		}
		return filepath.Join(home, ".local", "share", "syndicate-vr")
	}
}

func (l Layout) GameData() string  { return filepath.Join(l.Root, "gamedata") }
func (l Layout) Versions() string  { return filepath.Join(l.Root, "versions") }
func (l Layout) HD() string        { return filepath.Join(l.Root, "hd") }
func (l Layout) Snapshots() string { return filepath.Join(l.Root, "snapshots") }
func (l Layout) Logs() string      { return filepath.Join(l.Root, "logs") }
func (l Layout) Downloads() string { return filepath.Join(l.Root, "downloads") }

// CurrentVersion is the version played ("" if none is installed).
func (l Layout) CurrentVersion() string {
	b, err := os.ReadFile(filepath.Join(l.Root, "current.txt"))
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(b))
	if v == "" {
		return ""
	}
	if _, err := os.Stat(filepath.Join(l.Versions(), v)); err != nil {
		return ""
	}
	return v
}

func (l Layout) SetCurrentVersion(v string) error {
	return writeFileAtomic(filepath.Join(l.Root, "current.txt"), []byte(v+"\n"))
}

// VersionDir is the folder of a version's programs.
func (l Layout) VersionDir(v string) string { return filepath.Join(l.Versions(), v) }

// GameDataReady: the original files are installed.
func (l Layout) GameDataReady() bool {
	_, err := os.Stat(filepath.Join(l.GameData(), "config.ini"))
	return err == nil
}

// HDVersion is the HD pack's version ("" if not installed).
func (l Layout) HDVersion() string {
	b, err := os.ReadFile(filepath.Join(l.HD(), "hd-version.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Config is the launcher's settings, kept in the user's settings folder.
type Config struct {
	Root            string `json:"root"`
	Source          string `json:"source"`   // where the original game was found
	Language        string `json:"language"` // eng, fre, ...
	Look            string `json:"look"`     // classic, upgraded
	ExtraArgs       string `json:"extra_args"`
	LastUpdateCheck int64  `json:"last_update_check"` // unix seconds
	SkippedVersion  string `json:"skipped_version"`
}

// ConfigOverride: the settings file to use (--root keeps them in the
// root, so a test install leaves the user's settings alone).
var ConfigOverride string

func configPath() string {
	if ConfigOverride != "" {
		return ConfigOverride
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = DefaultRoot()
	}
	return filepath.Join(d, "SyndicateVR", "launcher.json")
}

func LoadConfig() Config {
	c := Config{Root: DefaultRoot(), Language: "eng", Look: "classic"}
	b, err := os.ReadFile(configPath())
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Root == "" {
		c.Root = DefaultRoot()
	}
	return c
}

func (c Config) Save() error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(configPath()), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(configPath(), b)
}

// writeFileAtomic writes a file whole or not at all.
func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// exeName adds .exe on Windows.
func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}
