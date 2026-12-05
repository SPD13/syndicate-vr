package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/SPD13/syndicate-vr/launcher/hdlock"
)

// Repo is where the releases are published.
const Repo = "SPD13/syndicate-vr"

// APIBase is GitHub's API; --update-url replaces it (tests).
var APIBase = "https://api.github.com"

type Release struct {
	TagName    string  `json:"tag_name"`
	Name       string  `json:"name"`
	Body       string  `json:"body"`
	HTMLURL    string  `json:"html_url"`
	Prerelease bool    `json:"prerelease"`
	Draft      bool    `json:"draft"`
	Published  string  `json:"published_at"`
	Assets     []Asset `json:"assets"`
}

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

func (r *Release) asset(name string) *Asset {
	for i := range r.Assets {
		if r.Assets[i].Name == name {
			return &r.Assets[i]
		}
	}
	return nil
}

// Manifest is manifest.json of a release (tools/release/manifest.py).
type Manifest struct {
	Version     string             `json:"version"`
	MinLauncher string             `json:"min_launcher"`
	Game        map[string]FileRef `json:"game"`     // per platform
	Launcher    map[string]FileRef `json:"launcher"` // per platform
	HD          *HDRef             `json:"hd,omitempty"`
}

type FileRef struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type HDRef struct {
	Version string `json:"version"`
	FileRef
}

// Platform names this system as the releases do.
func Platform() string {
	switch runtime.GOOS {
	case "windows":
		return "windows-x64"
	case "darwin":
		return "macos"
	default:
		if runtime.GOARCH == "arm64" {
			return "linux-arm64"
		}
		return "linux-x64"
	}
}

// LauncherTooOld: the release needs a newer launcher than this one (its
// manifest's min_launcher, e.g. after a change of the manifest or of the
// install folder). A "dev" launcher is never too old.
func (m *Manifest) LauncherTooOld() bool {
	return m.MinLauncher != "" && Version != "dev" && CompareVersions(Version, m.MinLauncher) < 0
}

// LauncherTooOldError: what the launcher says when it can't install a
// release that needs a newer launcher.
type LauncherTooOldError struct{ Release, Need string }

func (e LauncherTooOldError) Error() string {
	return fmt.Sprintf("version %s needs launcher %s or newer (this one is %s): download the new launcher "+
		"from https://github.com/SPD13/syndicate-vr/releases", e.Release, e.Need, Version)
}

func (m *Manifest) tooOld() error {
	if m.LauncherTooOld() {
		return LauncherTooOldError{m.Version, m.MinLauncher}
	}
	return nil
}

// ContinueUpdate is set by --continue-update: SelfUpdate just put this
// launcher in place for a release that needed it, and it carries on with
// that release. It doesn't replace itself again for the same reason.
var ContinueUpdate bool

// UpdateLauncherFirst replaces the launcher with the release's when the
// release needs a newer one (LauncherTooOld), then restarts it with
// --continue-update; the new launcher installs the rest.
func UpdateLauncherFirst(ctx context.Context, l Layout, rel *Release, m *Manifest, progress Progress) error {
	if _, ok := m.Launcher[Platform()]; !ok || ContinueUpdate {
		return m.tooOld()
	}
	logf("version %s needs launcher %s: replacing launcher %s first", m.Version, m.MinLauncher, Version)
	return SelfUpdate(ctx, l, rel, m, progress, "--continue-update")
}

// CompareVersions compares "v1.2.3", "1.2.3-rc1"...: numbers part by part;
// a pre-release comes before its release.
func CompareVersions(a, b string) int {
	split := func(v string) ([]int, string) {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		pre := ""
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			pre = v[i+1:]
			v = v[:i]
		}
		var nums []int
		for _, p := range strings.Split(v, ".") {
			n, _ := strconv.Atoi(p)
			nums = append(nums, n)
		}
		return nums, pre
	}
	an, ap := split(a)
	bn, bp := split(b)
	for i := 0; i < len(an) || i < len(bn); i++ {
		var x, y int
		if i < len(an) {
			x = an[i]
		}
		if i < len(bn) {
			y = bn[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case ap == bp:
		return 0
	case ap == "":
		return 1
	case bp == "":
		return -1
	case ap < bp:
		return -1
	default:
		return 1
	}
}

// LatestRelease reads the newest release and its manifest.
func LatestRelease(ctx context.Context) (*Release, *Manifest, error) {
	b, err := getBytes(ctx, fmt.Sprintf("%s/repos/%s/releases/latest", APIBase, Repo))
	if err != nil {
		return nil, nil, err
	}
	var rel Release
	if err := json.Unmarshal(b, &rel); err != nil {
		return nil, nil, err
	}
	ma := rel.asset("manifest.json")
	if ma == nil {
		return &rel, nil, errors.New("the release has no manifest.json")
	}
	mb, err := getBytes(ctx, ma.URL)
	if err != nil {
		return &rel, nil, err
	}
	var m Manifest
	if err := json.Unmarshal(mb, &m); err != nil {
		return &rel, nil, err
	}
	if m.Version == "" {
		m.Version = strings.TrimPrefix(rel.TagName, "v")
	}
	return &rel, &m, nil
}

// InstallGameVersion downloads this platform's game of a release into
// versions/<v>/ and makes it the current one; the previous version stays
// (to go back), older ones are removed.
func InstallGameVersion(ctx context.Context, l Layout, rel *Release, m *Manifest, progress Progress) error {
	if err := m.tooOld(); err != nil {
		return err
	}
	ref, ok := m.Game[Platform()]
	if !ok {
		return fmt.Errorf("version %s has no build for %s", m.Version, Platform())
	}
	a := rel.asset(ref.File)
	if a == nil {
		return fmt.Errorf("the release lacks %s", ref.File)
	}
	zipPath := filepath.Join(l.Downloads(), ref.File)
	if fileHash(zipPath, "sha256") != strings.ToLower(ref.SHA256) {
		if err := downloadFile(ctx, a.URL, zipPath, ref.SHA256, "sha256", func(f float64) {
			progress("Downloading the game "+m.Version, f)
		}); err != nil {
			return err
		}
	}
	progress("Unpacking the game "+m.Version, -1)
	dir := l.VersionDir(m.Version)
	tmp := dir + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := unzipAll(zipPath, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	_ = os.RemoveAll(dir)
	if err := os.Rename(tmp, dir); err != nil {
		return err
	}
	_ = os.Remove(zipPath)
	prev := l.CurrentVersion()
	if l.GameDataReady() {
		if err := applyVersionData(dir, l.GameData()); err != nil {
			return err
		}
	}
	if err := l.SetCurrentVersion(m.Version); err != nil {
		return err
	}
	pruneVersions(l, m.Version, prev)
	progress("Game "+m.Version+" installed", 1)
	return nil
}

// InstalledVersions lists versions/, newest first.
func InstalledVersions(l Layout) []string {
	ents, _ := os.ReadDir(l.Versions())
	var vs []string
	for _, e := range ents {
		if e.IsDir() && !strings.HasSuffix(e.Name(), ".tmp") {
			vs = append(vs, e.Name())
		}
	}
	sort.Slice(vs, func(i, j int) bool { return CompareVersions(vs[i], vs[j]) > 0 })
	return vs
}

func pruneVersions(l Layout, keep ...string) {
	for _, v := range InstalledVersions(l) {
		k := false
		for _, x := range keep {
			if v == x {
				k = true
			}
		}
		if !k {
			_ = os.RemoveAll(l.VersionDir(v))
		}
	}
}

// InstallHD downloads the HD pack (the upgraded look's models) into hd/.
func InstallHD(ctx context.Context, l Layout, rel *Release, m *Manifest, progress Progress) error {
	if err := m.tooOld(); err != nil {
		return err
	}
	if m.HD == nil {
		return errors.New("this release has no HD pack")
	}
	a := rel.asset(m.HD.File)
	if a == nil {
		return fmt.Errorf("the release lacks %s", m.HD.File)
	}
	zipPath := filepath.Join(l.Downloads(), m.HD.File)
	if fileHash(zipPath, "sha256") != strings.ToLower(m.HD.SHA256) {
		if err := downloadFile(ctx, a.URL, zipPath, m.HD.SHA256, "sha256", func(f float64) {
			progress("Downloading the HD models", f)
		}); err != nil {
			return err
		}
	}
	progress("Unpacking the HD models", 0)
	tmp := l.HD() + ".tmp"
	_ = os.RemoveAll(tmp)
	// a locked pack opens with the original game's files (package hdlock)
	if err := hdlock.Extract(zipPath, tmp, OriginalDirs(l), func(f float64) {
		progress("Unpacking the HD models", f)
	}); err != nil {
		_ = os.RemoveAll(tmp)
		return hdError(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "hd-version.txt"), []byte(m.HD.Version+"\n"), 0o644); err != nil {
		return err
	}
	_ = os.RemoveAll(l.HD())
	if err := os.Rename(tmp, l.HD()); err != nil {
		return err
	}
	_ = os.Remove(zipPath)
	progress("HD models installed", 1)
	return nil
}

// OriginalDirs are where the original game's files are: the installed
// game data, then the original install it came from.
func OriginalDirs(l Layout) []string {
	dirs := []string{l.GameData()}
	if c := LoadConfig(); c.Source != "" {
		if s, err := ProbeSource(c.Source); err == nil {
			dirs = append(dirs, s.Dir)
		}
	}
	return dirs
}

// hdError explains a pack that the original files don't open.
func hdError(err error) error {
	var miss *hdlock.MissingError
	switch {
	case errors.As(err, &miss):
		return fmt.Errorf("the HD models open only with the original Syndicate Wars files, and %s is missing. "+
			"Reinstall the game files from your GOG or CD copy (Game > Reinstall game files), then try again", miss.File)
	case errors.Is(err, hdlock.ErrNotRecognised):
		return fmt.Errorf("the HD models open only with the original Syndicate Wars files, and yours were not " +
			"recognised (a version not known yet?). Reinstall the game files from your GOG or CD copy " +
			"(Game > Reinstall game files); if it still fails, please report it on GitHub with your game's version")
	}
	return err
}

// unzipAll unpacks a zip whole (keeping the programs' run permission).
func unzipAll(zipPath, dst string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	root, _ := filepath.Abs(dst)
	for _, f := range zr.File {
		out := filepath.Join(dst, filepath.FromSlash(f.Name))
		abs, _ := filepath.Abs(out)
		if !strings.HasPrefix(abs, root) {
			return fmt.Errorf("bad path in zip: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(out, 0o755); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			// macOS app bundles' framework links
			rc, err := f.Open()
			if err != nil {
				return err
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return err
			}
			_ = os.MkdirAll(filepath.Dir(out), 0o755)
			_ = os.Symlink(string(b), out)
			continue
		}
		if err := extractZipFile(f, out); err != nil {
			return err
		}
	}
	return nil
}

// SelfUpdate replaces the launcher with the release's, then restarts it
// with the same options and extra ones. The running program is renamed
// aside (Windows can't overwrite it) and removed at the next start
// (CleanupOldLauncher).
func SelfUpdate(ctx context.Context, l Layout, rel *Release, m *Manifest, progress Progress, extra ...string) error {
	ref, ok := m.Launcher[Platform()]
	if !ok {
		return fmt.Errorf("no launcher for %s in %s", Platform(), m.Version)
	}
	a := rel.asset(ref.File)
	if a == nil {
		return fmt.Errorf("the release lacks %s", ref.File)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	dl := filepath.Join(l.Downloads(), ref.File)
	if err := downloadFile(ctx, a.URL, dl, ref.SHA256, "sha256", func(f float64) {
		progress("Downloading the new launcher", f)
	}); err != nil {
		return err
	}
	tmp := dl + ".d"
	_ = os.RemoveAll(tmp)
	if err := unzipAll(dl, tmp); err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	_ = os.Remove(dl)

	target := exe
	newPath := filepath.Join(tmp, filepath.Base(exe))
	if runtime.GOOS == "darwin" {
		// the whole .app
		if app := appOf(exe); app != "" {
			target = app
			newPath = filepath.Join(tmp, filepath.Base(app))
			if _, err := os.Stat(newPath); err != nil {
				newPath = findApp(tmp) // renamed in the new version
			}
		}
	}
	if _, err := os.Stat(newPath); err != nil {
		return fmt.Errorf("the launcher package lacks %s", filepath.Base(newPath))
	}
	old := target + ".old"
	_ = os.RemoveAll(old)
	if err := os.Rename(target, old); err != nil {
		return err
	}
	if err := os.Rename(newPath, target); err != nil {
		_ = os.Rename(old, target)
		return err
	}
	progress("Restarting the launcher", 1)
	cmd := exec.Command(exe, restartArgs(os.Args[1:], extra)...)
	if err := cmd.Start(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}

// restartArgs are the options of the restarted launcher: the same, then
// extra; --continue-update only once.
func restartArgs(args, extra []string) []string {
	var out []string
	for _, a := range args {
		if a != "--continue-update" && a != "-continue-update" {
			out = append(out, a)
		}
	}
	return append(out, extra...)
}

// appOf is the .app holding a macOS program, else "".
func appOf(exe string) string {
	p := exe
	for i := 0; i < 4; i++ {
		p = filepath.Dir(p)
		if strings.HasSuffix(p, ".app") {
			return p
		}
	}
	return ""
}

// CleanupOldLauncher removes what a self-update left.
func CleanupOldLauncher() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	exe, _ = filepath.EvalSymlinks(exe)
	_ = os.RemoveAll(exe + ".old")
	if app := appOf(exe); app != "" {
		_ = os.RemoveAll(app + ".old")
	}
}
