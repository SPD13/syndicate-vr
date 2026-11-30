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

// ListSnapshots lists the finished snapshots, newest first.
func ListSnapshots(dir string) []Snapshot {
	ents, _ := os.ReadDir(dir)
	var out []Snapshot
	for _, e := range ents {
		if !e.IsDir() || strings.HasSuffix(e.Name(), ".tmp") {
			continue
		}
		s := Snapshot{Name: e.Name(), Dir: filepath.Join(dir, e.Name())}
		const stamp = "2006-01-02_15-04-05" // the name, maybe with _2 after
		if t, err := time.ParseInLocation(stamp, e.Name()[:min(len(stamp), len(e.Name()))], time.Local); err == nil {
			s.Time = t
		} else if info, err := e.Info(); err == nil {
			s.Time = info.ModTime()
		}
		if b, err := os.ReadFile(filepath.Join(s.Dir, "state.json")); err == nil {
			_ = json.Unmarshal(b, &s.State)
		}
		_ = filepath.Walk(s.Dir, func(_ string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				s.Size += info.Size()
			}
			return nil
		})
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

func DeleteSnapshot(s Snapshot) error { return os.RemoveAll(s.Dir) }

// ZipName is the report's file name.
func (s Snapshot) ZipName() string { return "syndicate-vr-report-" + s.Name + ".zip" }

// ZipSnapshot packs a snapshot into dest.
func ZipSnapshot(s Snapshot, dest string) error {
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
