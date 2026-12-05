package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Snapshot is a folder the game's snapshot key (or a crash) made.
type Snapshot struct {
	Name  string // the folder's name: its date
	Dir   string
	Time  time.Time
	State map[string]any
	Size  int64
	Files int
	// Session: the folder of the game it was taken in ("" if none)
	Session string
}

func (s Snapshot) str(key string) string {
	if v, ok := s.State[key]; ok {
		switch x := v.(type) {
		case string:
			return x
		case float64:
			return fmt.Sprintf("%g", x)
		case bool:
			if x {
				return "yes"
			}
			return "no"
		}
	}
	return ""
}

// Summary is a line about it for the list.
func (s Snapshot) Summary() string {
	parts := []string{}
	if t := s.str("trigger"); t == "crash" {
		parts = append(parts, "crash")
	}
	if s.str("in_mission") == "yes" {
		parts = append(parts, fmt.Sprintf("mission, map %s, turn %s", s.str("map"), s.str("game_turn")))
	} else if s.str("trigger") != "crash" {
		parts = append(parts, "menus")
	}
	if p := s.str("program"); p != "" {
		parts = append(parts, p)
	}
	if v := s.str("version"); v != "" {
		parts = append(parts, v)
	}
	parts = append(parts, fmt.Sprintf("%.1f MB", float64(s.Size)/(1<<20)))
	return strings.Join(parts, " · ")
}

// Thumbnail: the desktop picture, else an eye's, else the game's frame.
func (s Snapshot) Thumbnail() string {
	for _, n := range []string{"desktop.png", "vr_left.png", "game.png"} {
		p := filepath.Join(s.Dir, n)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// ListSnapshots lists the finished snapshots, newest first. The launcher
// gives each game it starts a session folder (snapshots/<start>-<mode>/),
// so they are one level down; a game started without it puts them at the
// top.
func ListSnapshots(dir string) []Snapshot {
	var out []Snapshot
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() || strings.HasSuffix(e.Name(), ".tmp") {
			continue
		}
		d := filepath.Join(dir, e.Name())
		if isSnapshotDir(d) {
			out = append(out, readSnapshot(d, "", e))
			continue
		}
		sub, _ := os.ReadDir(d)
		for _, f := range sub {
			if f.IsDir() && !strings.HasSuffix(f.Name(), ".tmp") && isSnapshotDir(filepath.Join(d, f.Name())) {
				out = append(out, readSnapshot(filepath.Join(d, f.Name()), e.Name(), f))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.After(out[j].Time)
		}
		return out[i].Name > out[j].Name
	})
	return out
}

// isSnapshotDir: a snapshot has its state.json (a session folder has none).
func isSnapshotDir(d string) bool {
	_, err := os.Stat(filepath.Join(d, "state.json"))
	return err == nil
}

func readSnapshot(d, session string, e os.DirEntry) Snapshot {
	s := Snapshot{Name: e.Name(), Dir: d, Session: session}
	const stamp = "2006-01-02_15-04-05" // the name, maybe with _2 after
	if t, err := time.ParseInLocation(stamp, e.Name()[:min(len(stamp), len(e.Name()))], time.Local); err == nil {
		s.Time = t
	} else if info, err := e.Info(); err == nil {
		s.Time = info.ModTime()
	}
	if b, err := os.ReadFile(filepath.Join(d, "state.json")); err == nil {
		_ = json.Unmarshal(b, &s.State)
	}
	_ = filepath.Walk(d, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			s.Size += info.Size()
			s.Files++
		}
		return nil
	})
	return s
}

// Session is the snapshots of one game.
type Session struct {
	Name  string // its folder ("" for the snapshots outside any)
	Snaps []Snapshot
}

// Label names a session for the list: "Game of Thu 4 Dec, 16:30 (VR)".
func (g Session) Label() string {
	const stamp = "2006-01-02_15-04-05"
	if len(g.Name) >= len(stamp) {
		if t, err := time.ParseInLocation(stamp, g.Name[:len(stamp)], time.Local); err == nil {
			mode := strings.TrimPrefix(g.Name[len(stamp):], "-")
			switch mode {
			case "vr":
				mode = " (VR)"
			case "flat":
				mode = " (flat)"
			default:
				mode = ""
			}
			return "Game of " + t.Format("Mon 2 Jan, 15:04") + mode
		}
	}
	if g.Name == "" {
		return "Other snapshots"
	}
	return g.Name
}

// GroupSessions groups snapshots (newest first) by session, newest first.
func GroupSessions(snaps []Snapshot) []Session {
	var out []Session
	idx := map[string]int{}
	for _, s := range snaps {
		i, ok := idx[s.Session]
		if !ok {
			i = len(out)
			idx[s.Session] = i
			out = append(out, Session{Name: s.Session})
		}
		out[i].Snaps = append(out[i].Snaps, s)
	}
	return out
}

// DeleteSnapshot removes a snapshot, and its session's folder once empty.
func DeleteSnapshot(s Snapshot) error {
	if err := os.RemoveAll(s.Dir); err != nil {
		return err
	}
	if s.Session != "" {
		_ = os.Remove(filepath.Dir(s.Dir)) // only if empty
	}
	return nil
}

// DeleteAllSnapshots empties the snapshots folder. Zips already saved
// elsewhere stay.
func DeleteAllSnapshots(dir string) error {
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range ents {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// RemoveEmptySession removes a session folder no snapshot was saved in.
func RemoveEmptySession(dir string) {
	if ents, err := os.ReadDir(dir); err == nil && len(ents) == 0 {
		_ = os.Remove(dir)
	}
}

// ZipName is the report's file name.
func (s Snapshot) ZipName() string { return "syndicate-vr-report-" + s.Name + ".zip" }

// GitHubAttachLimit is the largest file GitHub takes in an issue.
const GitHubAttachLimit = 25 * 1000 * 1000

// SystemReport describes this computer and install for a bug report.
func SystemReport(l Layout, cfg Config) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Syndicate Wars bug report\n")
	fmt.Fprintf(&b, "created: %s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "launcher: %s (%s)\n", Version, Platform())
	fmt.Fprintf(&b, "game: %s\n", orNone(l.CurrentVersion()))
	fmt.Fprintf(&b, "HD models: %s\n", orNone(l.HDVersion()))
	fmt.Fprintf(&b, "system: %s\n", osVersion())
	if ok, why := VRAvailable(); ok {
		fmt.Fprintf(&b, "OpenXR runtime: %s\n", runtimeName(why))
	} else {
		fmt.Fprintf(&b, "OpenXR runtime: none (%s)\n", why)
	}
	src := "none"
	if cfg.Source != "" {
		if p, err := ProbeSource(cfg.Source); err == nil {
			src = p.Kind.String()
		} else {
			src = "not found any more"
		}
	}
	fmt.Fprintf(&b, "original game: %s, language %s\n", src, LanguageName(cfg.Language))
	fmt.Fprintf(&b, "starting look: %s\n", cfg.Look)
	if cfg.ExtraArgs != "" {
		fmt.Fprintf(&b, "extra options: %s\n", cfg.ExtraArgs)
	}
	return redactHome(b.String())
}

// ReportZip saves a snapshot as a bug report zip: the snapshot, the
// system's description (system.txt) and the launcher's log.
func ReportZip(s Snapshot, dest string, system string) (int64, error) {
	extra := map[string][]byte{}
	if system != "" {
		extra["system.txt"] = []byte(system)
	}
	if p := LauncherLogPath(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			if len(b) > 512<<10 {
				b = b[len(b)-512<<10:]
			}
			extra["launcher.log"] = b
		}
	}
	if err := zipSnapshot(s, dest, extra); err != nil {
		return 0, err
	}
	st, err := os.Stat(dest)
	if err != nil {
		return 0, err
	}
	return st.Size(), nil
}

// ZipSnapshot packs a snapshot into dest.
func ZipSnapshot(s Snapshot, dest string) error { return zipSnapshot(s, dest, nil) }

func zipSnapshot(s Snapshot, dest string, extra map[string][]byte) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	err = filepath.Walk(s.Dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(s.Dir, p)
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name = s.Name + "/" + filepath.ToSlash(rel)
		h.Method = zip.Deflate
		if strings.HasSuffix(p, ".png") {
			h.Method = zip.Store // already compressed
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	})
	names := make([]string, 0, len(extra))
	for n := range extra {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err != nil {
			break
		}
		var w io.Writer
		if w, err = zw.Create(n); err == nil {
			_, err = w.Write(extra[n])
		}
	}
	if cerr := zw.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(dest)
	return os.Rename(tmp, dest)
}

// DownloadsDir is the user's Downloads folder (the home folder if none).
func DownloadsDir() string {
	home, _ := os.UserHomeDir()
	d := filepath.Join(home, "Downloads")
	if isDir(d) {
		return d
	}
	return home
}

// IssueURL opens a new GitHub issue filled from a snapshot; the player
// drags the zip into it (a link can't attach a file).
func IssueURL(s Snapshot) string {
	title := "Bug: "
	if s.str("trigger") == "crash" {
		title = "Crash: "
	}
	if o := s.str("objective"); o != "" && s.str("in_mission") == "yes" {
		title += fmt.Sprintf("in mission (map %s): ", s.str("map"))
	}
	title += "<describe the problem in a few words>"
	var b strings.Builder
	b.WriteString("## What happened\n\n<what you did, what you expected, what happened instead>\n\n")
	b.WriteString("## Report\n\n")
	b.WriteString(fmt.Sprintf("**Please drag `%s` (just saved to your Downloads folder) into this box.**\n\n", s.ZipName()))
	b.WriteString("| | |\n|---|---|\n")
	row := func(k, v string) {
		if v != "" {
			b.WriteString(fmt.Sprintf("| %s | %s |\n", k, strings.ReplaceAll(v, "|", "/")))
		}
	}
	row("Snapshot", s.Name)
	row("Program", s.str("program"))
	row("Game version", s.str("version"))
	row("Launcher version", s.str("launcher_version"))
	row("Trigger", s.str("trigger"))
	row("OS", s.str("os"))
	row("GPU", s.str("gpu"))
	row("OpenGL", s.str("gl_version"))
	row("OpenXR", strings.TrimSpace(s.str("xr_runtime")+" "+s.str("xr_system")))
	row("Looks (desktop / headset)", strings.Trim(s.str("desktop_look")+" / "+s.str("headset_look"), " /"))
	if s.str("in_mission") == "yes" {
		row("Mission", fmt.Sprintf("map %s, turn %s", s.str("map"), s.str("game_turn")))
		row("Objective", s.str("objective"))
	}
	if c := s.str("exit_code"); c != "" {
		row("Exit code", c)
	}
	body := b.String()
	q := url.Values{}
	q.Set("labels", "bug")
	q.Set("title", title)
	q.Set("body", body)
	return fmt.Sprintf("https://github.com/%s/issues/new?%s", Repo, q.Encode())
}
