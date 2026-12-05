package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Mode is how the game is played.
type Mode string

const (
	ModeFlat Mode = "flat"
	ModeVR   Mode = "vr"
)

// findApp is the .app in a folder (macOS), else "".
func findApp(dir string) string {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() && strings.HasSuffix(e.Name(), ".app") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// GameProgram is the program of a mode in the current version.
func GameProgram(l Layout, mode Mode) (string, error) {
	v := l.CurrentVersion()
	if v == "" {
		return "", errors.New("the game is not installed yet")
	}
	dir := l.VersionDir(v)
	name := "syndwars-hd"
	if mode == ModeVR {
		if runtime.GOOS != "windows" {
			return "", errors.New("VR is available on Windows only")
		}
		name = "syndwars-vr"
	}
	p := filepath.Join(dir, exeName(name))
	if runtime.GOOS == "darwin" {
		if app := findApp(dir); app != "" {
			p = filepath.Join(app, "Contents", "MacOS", name)
		}
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("%s is missing from version %s: reinstall it (About > Check for updates)", filepath.Base(p), v)
	}
	return p, nil
}

// Run is a game started by the launcher.
type Run struct {
	Mode    Mode
	Cmd     *exec.Cmd
	Started time.Time
	LogPath string // the game's log (--log)
	OutPath string // its console output
	SnapDir string // its session's snapshots (--snapshot-dir)
	Args    []string
	done    chan struct{}
	exit    int
}

// LaunchGame starts the game; its log and output go to logs/.
func LaunchGame(l Layout, cfg Config, mode Mode) (*Run, error) {
	prog, err := GameProgram(l, mode)
	if err != nil {
		return nil, err
	}
	if !l.GameDataReady() {
		return nil, errors.New("the original game's files are not installed yet (Game files)")
	}
	for _, d := range []string{l.Logs(), l.Snapshots()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	pruneLogs(l.Logs(), 20)
	stamp := time.Now().Format("2006-01-02_15-04-05")
	r := &Run{
		Mode:    mode,
		Started: time.Now(),
		LogPath: filepath.Join(l.Logs(), stamp+"-"+string(mode)+".log"),
		OutPath: filepath.Join(l.Logs(), stamp+"-"+string(mode)+".out.txt"),
		SnapDir: filepath.Join(l.Snapshots(), stamp+"-"+string(mode)),
	}
	if err := os.MkdirAll(r.SnapDir, 0o755); err != nil {
		return nil, err
	}
	look := cfg.Look
	args := []string{"--data", l.GameData(), "--snapshot-dir", r.SnapDir, "--log", r.LogPath,
		"--launcher-version", Version}
	if l.HDVersion() != "" {
		args = append(args, "--assets", l.HD())
	} else {
		look = "classic" // the upgraded look needs the HD models
	}
	if look != "upgraded" {
		look = "classic"
	}
	args = append(args, "--look", look)
	args = append(args, splitArgs(cfg.ExtraArgs)...)
	r.Args = args
	out, err := os.Create(r.OutPath)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(prog, args...)
	cmd.Dir = filepath.Dir(prog)
	cmd.Stdout = out
	cmd.Stderr = out
	hideWindow(cmd)
	logf("starting %s: %s %s", mode, filepath.Base(prog), strings.Join(args, " "))
	if err := cmd.Start(); err != nil {
		out.Close()
		RemoveEmptySession(r.SnapDir)
		logf("cannot start the game: %v", err)
		return nil, err
	}
	r.Cmd = cmd
	r.done = make(chan struct{})
	go func() {
		err := cmd.Wait()
		out.Close()
		r.exit = 0
		if err != nil {
			r.exit = -1
			if cmd.ProcessState != nil {
				r.exit = cmd.ProcessState.ExitCode()
			}
		}
		RemoveEmptySession(r.SnapDir)
		logf("the game (%s) ended after %s with code %d", mode, time.Since(r.Started).Round(time.Second), r.exit)
		close(r.done)
	}()
	return r, nil
}

// Wait waits for the game to end; its exit code (0 when it ended well).
func (r *Run) Wait() int {
	<-r.done
	return r.exit
}

// splitArgs splits options as a shell would, quotes kept together.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	has := false
	for _, c := range s {
		switch {
		case c == '"':
			inQ = !inQ
			has = true
		case (c == ' ' || c == '\t') && !inQ:
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(c)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}

// pruneLogs keeps the logs of the last runs.
func pruneLogs(dir string, keep int) {
	ents, _ := os.ReadDir(dir)
	var names []string
	for _, e := range ents {
		if !e.IsDir() && !strings.HasPrefix(e.Name(), "launcher") {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	if len(names) > keep*2 {
		for _, n := range names[keep*2:] {
			_ = os.Remove(filepath.Join(dir, n))
		}
	}
}

// CrashSnapshot makes a snapshot from a run that ended badly: no
// pictures, but the logs and what the launcher knows.
func CrashSnapshot(l Layout, r *Run, exitCode int) (string, error) {
	stamp := time.Now().Format("2006-01-02_15-04-05")
	parent := r.SnapDir
	if parent == "" {
		parent = l.Snapshots()
	}
	dir := filepath.Join(parent, stamp)
	tmp := dir + ".tmp"
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return "", err
	}
	state := fmt.Sprintf(`{
  "format": 1,
  "time": %q,
  "program": %q,
  "version": %q,
  "launcher_version": %q,
  "trigger": "crash",
  "exit_code": %d,
  "os": %q,
  "command_line": %q
}
`, time.Now().Format("2006-01-02T15:04:05"), "syndwars-"+string(r.Mode), l.CurrentVersion(), Version, exitCode,
		runtime.GOOS+"/"+runtime.GOARCH, redactHome(strings.Join(r.Args, " ")))
	if err := os.WriteFile(filepath.Join(tmp, "state.json"), []byte(state), 0o644); err != nil {
		return "", err
	}
	copyRedacted(r.LogPath, filepath.Join(tmp, "viewer.log"))
	copyRedacted(r.OutPath, filepath.Join(tmp, "output.txt"))
	copyRedacted(filepath.Join(l.GameData(), "error.log"), filepath.Join(tmp, "error.log"))
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}
	logf("crash report made: %s", dir)
	return dir, nil
}

// copyRedacted copies a text file's last MB with the home folder as "~".
func copyRedacted(src, dst string) {
	b, err := os.ReadFile(src)
	if err != nil {
		return
	}
	if len(b) > 1<<20 {
		b = b[len(b)-(1<<20):]
	}
	_ = os.WriteFile(dst, []byte(redactHome(string(b))), 0o644)
}

// redactHome writes the home folder "~" (both slash kinds).
func redactHome(s string) string {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 3 {
		return s
	}
	for _, h := range []string{home, filepath.ToSlash(home), strings.ReplaceAll(home, "/", `\`)} {
		s = strings.ReplaceAll(s, h, "~")
	}
	return s
}
