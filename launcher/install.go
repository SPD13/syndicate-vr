package main

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Progress reports a step and how far it is (0..1, or -1 when unknown).
type Progress func(step string, frac float64)

// The fan packages the game needs over the original files (as
// util/install and util/syndwarsfx-setup.nsi download them).
type fanPackage struct {
	Project, Name, Version, MD5 string
}

var fanPackages = []fanPackage{
	{"swfans/syndwarsfx-levels", "syndwarsfx-levels-1_0_1_38", "1.0.1.38", "d6448c212093e1ddb653d09d55bcdf64"},
	{"swfans/syndwarsfx-gfx", "syndwarsfx-gfx-1_0_4_312", "1.0.4.312", "c4ff17e5ecd577b0148627765d8aa63e"},
	{"swfans/syndwarsfx-sfx", "syndwarsfx-sfx-1_0_1_30", "1.0.1.30", "802295bb0bea825a3772d1d120229d93"},
}

func (p fanPackage) URL() string {
	return fmt.Sprintf("https://github.com/%s/releases/download/%s/%s.zip", p.Project, p.Version, p.Name)
}

// InstallOptions: what InstallGameData does.
type InstallOptions struct {
	Source   *Source
	Language string
	Layout   Layout
	Music    bool
	Progress Progress
	// the folder with swars-music (the current version's), "" for none
	ToolsDir string
}

// InstallGameData installs the game's data from the original game: into
// gamedata.tmp, which replaces gamedata once complete (a failed or
// cancelled install changes nothing).
func InstallGameData(ctx context.Context, o InstallOptions) (notes []string, err error) {
	if o.Progress == nil {
		o.Progress = func(string, float64) {}
	}
	l := o.Layout
	tmp := l.GameData() + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(tmp)
		}
	}()

	// 1. the fan packages (first: no copying for nothing when offline)
	var zips []string
	for i, p := range fanPackages {
		dest := filepath.Join(l.Downloads(), p.Name+".zip")
		if fileHash(dest, "md5") != p.MD5 {
			step := fmt.Sprintf("Downloading %s (%d of %d)", p.Name, i+1, len(fanPackages))
			if err := downloadFile(ctx, p.URL(), dest, p.MD5, "md5", func(f float64) { o.Progress(step, f) }); err != nil {
				return nil, fmt.Errorf("downloading %s: %w", p.Name, err)
			}
		}
		zips = append(zips, dest)
	}

	// 2. the original files
	if err := copyOriginal(ctx, o, tmp); err != nil {
		return nil, err
	}

	// 3. the fan packages over them
	for _, z := range zips {
		o.Progress("Unpacking "+filepath.Base(z), -1)
		if err := extractFanPackage(z, tmp); err != nil {
			return nil, fmt.Errorf("unpacking %s: %w", filepath.Base(z), err)
		}
	}

	// 4. the music (the CD's audio tracks, as OGG)
	if o.Music {
		n, err := installMusic(ctx, o, tmp)
		if err != nil {
			notes = append(notes, "Music not installed: "+err.Error())
		} else if n != "" {
			notes = append(notes, n)
		}
	}

	// 5. the game's settings
	cfg := fmt.Sprintf("CD=\"D:\\GAME\\\"\r\nInstallDrive=\"C:\\\"\r\nLanguage=\"%s\"\r\nIntro=\"Max\"\r\nAnims=\"Max\"\r\n"+
		"Sound=\"Max\"\r\nLevels=\"Max\"\r\nData=\"Max\"\r\nMaps=\"Max\"\r\nDOS=\"Max\"\r\nMouseCapture=\"FullScreen\"\r\n",
		LanguageName(o.Language))
	if err := os.WriteFile(filepath.Join(tmp, "config.ini"), []byte(cfg), 0o644); err != nil {
		return nil, err
	}

	// 6. the current version's conf/ and language/
	if v := l.CurrentVersion(); v != "" {
		if err := applyVersionData(l.VersionDir(v), tmp); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 7. in place of the old one; the snapshots and saved games stay
	old := l.GameData() + ".old"
	_ = os.RemoveAll(old)
	if _, err := os.Stat(l.GameData()); err == nil {
		// the player's saved games come along
		if sg := filepath.Join(l.GameData(), "qdata", "savegame"); isDir(sg) {
			_ = copyTree(ctx, sg, filepath.Join(tmp, "qdata", "savegame"), false, nil)
		}
		if err := os.Rename(l.GameData(), old); err != nil {
			return nil, fmt.Errorf("the game data folder is in use (is the game running?): %w", err)
		}
	}
	if err := os.Rename(tmp, l.GameData()); err != nil {
		_ = os.Rename(old, l.GameData())
		return nil, err
	}
	_ = os.RemoveAll(old)
	o.Progress("Done", 1)
	return notes, nil
}

// copyOriginal copies the original game's files, names in lower case, as
// the original installers do for each kind of source.
func copyOriginal(ctx context.Context, o InstallOptions, dst string) error {
	s := o.Source
	var total, done int
	count := func(dir string) {
		_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				total++
			}
			return nil
		})
	}
	dirs := []string{"data", "qdata", "levels", "maps", "sound"}
	if s.Kind == SourceData {
		dirs = append(dirs, "intro", "music", "language")
	}
	for _, d := range dirs {
		if p := findCI(s.Dir, d); p != "" {
			count(p)
		}
	}
	tick := func() {
		done++
		if total > 0 {
			o.Progress("Copying the original game's files", float64(done)/float64(total))
		}
	}
	for _, d := range dirs {
		src := findCI(s.Dir, d)
		if src == "" {
			if d == "data" || d == "levels" || d == "maps" {
				return fmt.Errorf("%s has no %s folder", s.Dir, d)
			}
			continue
		}
		filter := func(rel string) bool { return true }
		if d == "sound" && s.Kind != SourceData {
			filter = func(rel string) bool { return strings.HasSuffix(strings.ToLower(rel), ".dat") }
		}
		if d == "qdata" && s.Kind != SourceData {
			// the old sound folder of qdata is unused (RemoveSound in the
			// original installer)
			filter = func(rel string) bool { return !strings.HasPrefix(strings.ToLower(filepath.ToSlash(rel)), "sound/") }
		}
		if err := copyTreeFiltered(ctx, src, filepath.Join(dst, d), true, filter, tick); err != nil {
			return err
		}
	}
	switch s.Kind {
	case SourceGOG:
		// GOG keeps the intro in qdata
		intro := filepath.Join(dst, "qdata", "intro.smk")
		if _, err := os.Stat(intro); err == nil {
			_ = os.MkdirAll(filepath.Join(dst, "intro"), 0o755)
			if err := os.Rename(intro, filepath.Join(dst, "intro", "intro.smk")); err != nil {
				return err
			}
		}
	case SourceCD:
		lang := o.Language
		ld := findCI(findCI(s.Dir, "language"), lang)
		if ld == "" {
			return fmt.Errorf("the CD has no %s language", LanguageName(lang))
		}
		for _, f := range []struct{ name, to string }{
			{"text.dat", "data"}, {"syn_ele.smk", "data"}, {"chu_ele.smk", "data"},
			{"alltext.wad", "qdata"}, {"alltext.idx", "qdata"}, {"intro.smk", "intro"}, {"sound.dat", "sound"},
		} {
			p := findCI(ld, f.name)
			if p == "" {
				continue
			}
			if err := copyFile(p, filepath.Join(dst, f.to, f.name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// extractFanPackage unpacks a fan package (syndwarsfx/<dir>/...) into the
// data folder, names in lower case.
func extractFanPackage(zipPath, dst string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		name := filepath.ToSlash(f.Name)
		i := strings.Index(name, "/")
		if i < 0 || f.FileInfo().IsDir() {
			continue
		}
		rel := strings.ToLower(name[i+1:]) // without syndwarsfx/
		// the game's folders only (not the packages' readmes and headers)
		if rel == "" || strings.Contains(rel, "..") || !strings.Contains(rel, "/") {
			continue
		}
		out := filepath.Join(dst, filepath.FromSlash(rel))
		if err := extractZipFile(f, out); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFile(f *zip.File, out string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	mode := os.FileMode(0o644)
	if f.Mode()&0o111 != 0 {
		mode = 0o755
	}
	w, err := os.OpenFile(out, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, rc); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// installMusic makes the game's three music tracks from the CD's audio:
// from GOG's CD image with swars-music, or from an installed game's music.
func installMusic(ctx context.Context, o InstallOptions, dst string) (string, error) {
	if isDir(filepath.Join(dst, "music")) {
		return "", nil // copied from an installed game
	}
	if o.Source.GameGOG == "" {
		return "No music: the original game there has no CD image to take it from. " +
			"Copy track_1.ogg, track_2.ogg and track_3.ogg into gamedata/music to have music.", nil
	}
	tool := ""
	if o.ToolsDir != "" {
		tool = filepath.Join(o.ToolsDir, exeName("swars-music"))
		if _, err := os.Stat(tool); err != nil {
			tool = ""
		}
	}
	if tool == "" {
		return "", fmt.Errorf("the music converter comes with the game's programs: use Game files > Reinstall after the first update")
	}
	o.Progress("Converting the music (a minute or two)", -1)
	cmd := exec.CommandContext(ctx, tool, "--gog", o.Source.GameGOG, "--out", filepath.Join(dst, "music"))
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return "", nil
}

// applyVersionData copies a version's conf/ and language/ into the data
// folder (the game reads them there).
func applyVersionData(versionDir, gamedata string) error {
	if runtime.GOOS == "darwin" {
		if app := findApp(versionDir); app != "" {
			versionDir = filepath.Join(app, "Contents", "Resources")
		}
	}
	for _, d := range []string{"conf", "language"} {
		src := filepath.Join(versionDir, d)
		if !isDir(src) {
			continue
		}
		if err := copyTree(context.Background(), src, filepath.Join(gamedata, d), false, nil); err != nil {
			return err
		}
	}
	return nil
}

// copyTree copies a folder's files (names in lower case if lower).
func copyTree(ctx context.Context, src, dst string, lower bool, tick func()) error {
	return copyTreeFiltered(ctx, src, dst, lower, func(string) bool { return true }, tick)
}

func copyTreeFiltered(ctx context.Context, src, dst string, lower bool, keep func(rel string) bool, tick func()) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		if !keep(rel) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if lower {
			rel = strings.ToLower(rel)
		}
		out := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		if tick != nil {
			tick()
		}
		return copyFile(p, out)
	})
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
