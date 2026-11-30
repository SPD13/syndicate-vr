package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// SourceKind is what kind of original game a folder holds.
type SourceKind int

const (
	SourceGOG  SourceKind = iota // GOG: SWARS/ with game.gog (the CD image)
	SourceCD                     // the DOS CD (or its copy): GAME/ with language/<lang>/
	SourceData                   // an installed Syndicate Wars Fan Expansion data folder
)

func (k SourceKind) String() string {
	switch k {
	case SourceGOG:
		return "GOG"
	case SourceCD:
		return "CD"
	default:
		return "installed game data"
	}
}

// Source is an original game found on this computer.
type Source struct {
	Kind    SourceKind
	Picked  string   // the folder found or chosen
	Dir     string   // the folder holding data/, levels/, maps/...
	GameGOG string   // GOG: the CD image (music), else ""
	Langs   []string // CD: the languages it has
}

func (s *Source) String() string {
	return fmt.Sprintf("%s — %s", s.Kind, s.Picked)
}

// Languages the game is installed in, as the original installers name them.
var Languages = []struct{ Code, Name string }{
	{"eng", "English"}, {"fre", "French"}, {"ger", "German"}, {"ita", "Italian"},
	{"pol", "Polish"}, {"spa", "Spanish"}, {"swe", "Swedish"},
}

func LanguageName(code string) string {
	for _, l := range Languages {
		if l.Code == code {
			return l.Name
		}
	}
	return "English"
}

// findCI finds name in dir ignoring case (CDs and GOG have upper case
// names; Linux and macOS folders tell the cases apart). "" if absent.
func findCI(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if strings.EqualFold(e.Name(), name) {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// hasGameDirs: data/, levels/ and maps/ are there.
func hasGameDirs(dir string) bool {
	for _, n := range []string{"data", "levels", "maps"} {
		if p := findCI(dir, n); p == "" || !isDir(p) {
			return false
		}
	}
	return true
}

var errNoGame = errors.New("no Syndicate Wars files found there")

// ProbeSource tells what original game a folder holds: the folder itself,
// or SWARS/ or GAME/ in it, up to a few levels down (GOG's macOS app keeps
// its files deep inside).
func ProbeSource(picked string) (*Source, error) {
	if abs, err := filepath.Abs(picked); err == nil {
		picked = abs
	}
	if !isDir(picked) {
		return nil, errNoGame
	}
	var found *Source
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if found != nil || depth > 4 {
			return
		}
		if s := probeDir(picked, dir); s != nil {
			found = s
			return
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		// the likely names first
		sort.SliceStable(ents, func(i, j int) bool { return score(ents[i].Name()) > score(ents[j].Name()) })
		for _, e := range ents {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				walk(filepath.Join(dir, e.Name()), depth+1)
			}
		}
	}
	walk(picked, 0)
	if found == nil {
		return nil, errNoGame
	}
	return found, nil
}

func score(name string) int {
	n := strings.ToLower(name)
	switch {
	case n == "swars" || n == "game":
		return 3
	case strings.Contains(n, "syndicate") || n == "contents" || n == "resources":
		return 2
	default:
		return 0
	}
}

func probeDir(picked, dir string) *Source {
	if !hasGameDirs(dir) {
		return nil
	}
	s := &Source{Picked: picked, Dir: dir}
	// GOG: the CD image next to the files, in SWARS/
	if g := findCI(dir, "game.gog"); g != "" {
		s.Kind = SourceGOG
		s.GameGOG = g
		return s
	}
	// an installed fan expansion: its config and per-language folders
	if findCI(dir, "config.ini") != "" && findCI(dir, "qdata") != "" {
		s.Kind = SourceData
		return s
	}
	// the CD: language/<lang>/ with the intro of each language
	if l := findCI(dir, "language"); l != "" {
		for _, lang := range Languages {
			ld := findCI(l, lang.Code)
			if ld != "" && findCI(ld, "intro.smk") != "" {
				s.Langs = append(s.Langs, lang.Code)
			}
		}
		if len(s.Langs) > 0 {
			s.Kind = SourceCD
			return s
		}
	}
	// a GOG copy without its CD image (no music), or a bare data copy
	if findCI(dir, "qdata") != "" && findCI(dir, "sound") != "" {
		s.Kind = SourceGOG
		return s
	}
	return nil
}

// Detect looks where the game is usually installed; each one found once.
func Detect() []*Source {
	var out []*Source
	seen := map[string]bool{}
	for _, c := range candidateDirs() {
		if c == "" {
			continue
		}
		abs, err := filepath.Abs(c)
		if err != nil || seen[strings.ToLower(abs)] {
			continue
		}
		seen[strings.ToLower(abs)] = true
		if s, err := ProbeSource(abs); err == nil {
			key := strings.ToLower(s.Dir)
			if seen["dir:"+key] {
				continue
			}
			seen["dir:"+key] = true
			out = append(out, s)
		}
	}
	return out
}

// commonCandidates: the places on every system.
func commonCandidates() []string {
	home, _ := os.UserHomeDir()
	c := []string{
		filepath.Join(home, "GOG Games", "Syndicate Wars"),
		filepath.Join(home, "Games", "Syndicate Wars"),
		filepath.Join(home, "Games", "Heroic", "Syndicate Wars"),
		filepath.Join(home, "Games", "gog", "syndicate-wars"),
	}
	if runtime.GOOS == "darwin" {
		c = append(c, "/Applications/Syndicate Wars.app", filepath.Join(home, "Applications", "Syndicate Wars.app"))
	}
	if runtime.GOOS != "windows" {
		// Wine prefixes
		for _, prefix := range []string{filepath.Join(home, ".wine"), filepath.Join(home, "Games", "wine")} {
			c = append(c,
				filepath.Join(prefix, "drive_c", "GOG Games", "Syndicate Wars"),
				filepath.Join(prefix, "drive_c", "Program Files (x86)", "GOG Galaxy", "Games", "Syndicate Wars"))
		}
		c = append(c, heroicInstalls(home)...)
	}
	return c
}

// heroicInstalls reads the Heroic launcher's list of GOG games.
func heroicInstalls(home string) []string {
	var out []string
	for _, p := range []string{
		filepath.Join(home, ".config", "heroic", "gog_store", "installed.json"),
		filepath.Join(home, ".var", "app", "com.heroicgameslauncher.hgl", "config", "heroic", "gog_store", "installed.json"),
		filepath.Join(home, "Library", "Application Support", "heroic", "gog_store", "installed.json"),
	} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		// {"installed": [{"appName": "1207659193", "install_path": "..."}]}
		s := string(b)
		for {
			i := strings.Index(s, `"install_path"`)
			if i < 0 {
				break
			}
			s = s[i+len(`"install_path"`):]
			q1 := strings.Index(s, `"`)
			if q1 < 0 {
				break
			}
			q2 := strings.Index(s[q1+1:], `"`)
			if q2 < 0 {
				break
			}
			path := strings.ReplaceAll(s[q1+1:q1+1+q2], `\\`, `\`)
			if strings.Contains(strings.ToLower(path), "syndicate") {
				out = append(out, path)
			}
			s = s[q1+1+q2:]
		}
	}
	return out
}
