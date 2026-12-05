package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SPD13/syndicate-vr/launcher/hdlock"
)

func touch(t *testing.T, p string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// a GOG install as GOG lays it out: upper case names in SWARS/
func fakeGOG(t *testing.T) string {
	root := filepath.Join(t.TempDir(), "Syndicate Wars")
	s := filepath.Join(root, "SWARS")
	touch(t, filepath.Join(s, "DATA", "PAL.PAL"), "pal")
	touch(t, filepath.Join(s, "DATA", "EQUIP", "NET01.FLI"), "fli")
	touch(t, filepath.Join(s, "QDATA", "INTRO.SMK"), "intro")
	touch(t, filepath.Join(s, "QDATA", "SOUND", "OLD.DAT"), "old")
	touch(t, filepath.Join(s, "QDATA", "POSDEFS.WAD"), "wad")
	touch(t, filepath.Join(s, "SOUND", "MUSIC.DAT"), "music")
	touch(t, filepath.Join(s, "SOUND", "README.TXT"), "x")
	touch(t, filepath.Join(s, "LEVELS", "C000L001.DAT"), "lvl")
	touch(t, filepath.Join(s, "MAPS", "MAP001.SCN"), "map")
	touch(t, filepath.Join(s, "GAME.GOG"), "image")
	touch(t, filepath.Join(root, "DOSBOX", "dosbox.exe"), "")
	return root
}

func fakeCD(t *testing.T) string {
	root := filepath.Join(t.TempDir(), "cd")
	g := filepath.Join(root, "GAME")
	touch(t, filepath.Join(g, "DATA", "PAL.PAL"), "pal")
	touch(t, filepath.Join(g, "QDATA", "PAL.PAL"), "pal")
	touch(t, filepath.Join(g, "LEVELS", "C000L001.DAT"), "lvl")
	touch(t, filepath.Join(g, "MAPS", "MAP001.SCN"), "map")
	touch(t, filepath.Join(g, "SOUND", "MUSIC.DAT"), "music")
	for _, l := range []string{"ENG", "FRE"} {
		touch(t, filepath.Join(g, "LANGUAGE", l, "INTRO.SMK"), "intro-"+l)
		touch(t, filepath.Join(g, "LANGUAGE", l, "TEXT.DAT"), "text-"+l)
		touch(t, filepath.Join(g, "LANGUAGE", l, "ALLTEXT.WAD"), "wad-"+l)
	}
	return root
}

func TestProbeGOG(t *testing.T) {
	root := fakeGOG(t)
	s, err := ProbeSource(root)
	if err != nil {
		t.Fatal(err)
	}
	if s.Kind != SourceGOG || !strings.HasSuffix(s.Dir, "SWARS") || s.GameGOG == "" {
		t.Fatalf("got %+v", s)
	}
}

func TestProbeCD(t *testing.T) {
	s, err := ProbeSource(fakeCD(t))
	if err != nil {
		t.Fatal(err)
	}
	if s.Kind != SourceCD || len(s.Langs) != 2 || s.Langs[0] != "eng" || s.Langs[1] != "fre" {
		t.Fatalf("got %+v", s)
	}
}

func TestProbeNothing(t *testing.T) {
	d := t.TempDir()
	touch(t, filepath.Join(d, "a", "b.txt"), "")
	if _, err := ProbeSource(d); err == nil {
		t.Fatal("found a game in an empty folder")
	}
}

func TestCopyOriginalGOG(t *testing.T) {
	src, _ := ProbeSource(fakeGOG(t))
	dst := t.TempDir()
	err := copyOriginal(context.Background(), InstallOptions{Source: src, Language: "eng", Progress: func(string, float64) {}}, dst)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"data/pal.pal", "data/equip/net01.fli", "qdata/posdefs.wad", "intro/intro.smk",
		"sound/music.dat", "levels/c000l001.dat", "maps/map001.scn"} {
		if _, err := os.Stat(filepath.Join(dst, p)); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	for _, p := range []string{"qdata/intro.smk", "qdata/sound/old.dat", "sound/readme.txt"} {
		if _, err := os.Stat(filepath.Join(dst, p)); err == nil {
			t.Errorf("should not be there: %s", p)
		}
	}
}

func TestCopyOriginalCD(t *testing.T) {
	src, _ := ProbeSource(fakeCD(t))
	dst := t.TempDir()
	err := copyOriginal(context.Background(), InstallOptions{Source: src, Language: "fre", Progress: func(string, float64) {}}, dst)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dst, "intro", "intro.smk"))
	if err != nil || string(b) != "intro-FRE" {
		t.Fatalf("intro: %q %v", b, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "data", "text.dat")); string(b) != "text-FRE" {
		t.Fatalf("text.dat: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "qdata", "alltext.wad")); string(b) != "wad-FRE" {
		t.Fatalf("alltext.wad: %q", b)
	}
}

func makeZip(t *testing.T, path string, files map[string]string) {
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, c := range files {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(c))
	}
	zw.Close()
	f.Close()
}

func TestExtractFanPackage(t *testing.T) {
	z := filepath.Join(t.TempDir(), "p.zip")
	makeZip(t, z, map[string]string{
		"syndwarsfx/LEVELS/C001L002.DAT": "l",
		"syndwarsfx/data/equip/x.fli":    "e",
		"syndwarsfx/language/eng/a.wad":  "w",
		"syndwarsfx/../evil.txt":         "no",
	})
	dst := t.TempDir()
	if err := extractFanPackage(z, dst); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"levels/c001l002.dat", "data/equip/x.fli", "language/eng/a.wad"} {
		if _, err := os.Stat(filepath.Join(dst, p)); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dst), "evil.txt")); err == nil {
		t.Error("wrote outside the folder")
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0}, {"v1.2.4", "1.2.3", 1}, {"1.10.0", "1.9.9", 1}, {"0.1.0-rc1", "0.1.0", -1},
		{"0.1.0-rc2", "0.1.0-rc1", 1}, {"0.1.0", "dev", 1}, {"0.1.0", "local", 1}, {"1.0", "1.0.0", 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestSplitArgs(t *testing.T) {
	got := splitArgs(`--mission 0,1  --data "C:\My Games\x" --x`)
	want := []string{"--mission", "0,1", "--data", `C:\My Games\x`, "--x"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
}

func fakeSnapshot(t *testing.T, dir, name string) Snapshot {
	d := filepath.Join(dir, name)
	touch(t, filepath.Join(d, "state.json"), `{"format":1,"program":"syndwars-hd","version":"0.1.0","trigger":"key",
"in_mission":true,"map":30,"game_turn":163,"objective":"ELIMINATE THE UNGUIDED","gpu":"GPU | x","os":"Windows"}`)
	touch(t, filepath.Join(d, "desktop.png"), "png")
	touch(t, filepath.Join(d, "viewer.log"), strings.Repeat("log line\n", 100))
	list := dir
	if strings.HasSuffix(dir, "-vr") || strings.HasSuffix(dir, "-flat") {
		list = filepath.Dir(dir) // a game session's folder: listed from above
	}
	for _, s := range ListSnapshots(list) {
		if s.Dir == d {
			return s
		}
	}
	t.Fatal("snapshot not listed")
	return Snapshot{}
}

func TestSnapshots(t *testing.T) {
	dir := t.TempDir()
	fakeSnapshot(t, dir, "2026-11-29_10-00-00")
	s := fakeSnapshot(t, dir, "2026-11-29_11-00-00")
	touch(t, filepath.Join(dir, "2026-11-29_12-00-00.tmp", "state.json"), "{}")
	list := ListSnapshots(dir)
	if len(list) != 2 || list[0].Name != "2026-11-29_11-00-00" {
		t.Fatalf("list: %+v", list)
	}
	if s.Time.Hour() != 11 || !strings.Contains(s.Summary(), "turn 163") {
		t.Fatalf("time %v summary %q", s.Time, s.Summary())
	}
	if s.Thumbnail() == "" {
		t.Fatal("no thumbnail")
	}
	z := filepath.Join(t.TempDir(), s.ZipName())
	if err := ZipSnapshot(s, z); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(z)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	zr.Close()
	if !names["2026-11-29_11-00-00/state.json"] || !names["2026-11-29_11-00-00/desktop.png"] {
		t.Fatalf("zip has %v", names)
	}
	if err := DeleteSnapshot(s); err != nil {
		t.Fatal(err)
	}
	if len(ListSnapshots(dir)) != 1 {
		t.Fatal("not deleted")
	}
}

// A bug report: the snapshot of a game session, with system.txt and the
// launcher's log; deleting the session's last snapshot removes its folder.
func TestReportZip(t *testing.T) {
	root := t.TempDir()
	l := Layout{Root: root}
	SetLogRoot(root)
	defer SetLogRoot("")
	logf("a line of the launcher's log")
	sess := filepath.Join(l.Snapshots(), "2026-12-04_10-00-00-flat")
	s := fakeSnapshot(t, sess, "2026-12-04_10-01-00")
	if s.Session != "2026-12-04_10-00-00-flat" {
		t.Fatalf("session %q", s.Session)
	}
	z := filepath.Join(t.TempDir(), s.ZipName())
	size, err := ReportZip(s, z, SystemReport(l, Config{Language: "eng", Look: "classic"}))
	if err != nil || size == 0 {
		t.Fatal(size, err)
	}
	zr, err := zip.OpenReader(z)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = string(b)
	}
	zr.Close()
	if !strings.Contains(got["system.txt"], "launcher: "+Version) ||
		!strings.Contains(got["launcher.log"], "a line of the launcher's log") ||
		got[s.Name+"/state.json"] == "" {
		t.Fatalf("zip: %v", got)
	}
	if err := DeleteSnapshot(s); err != nil {
		t.Fatal(err)
	}
	if isDir(sess) {
		t.Fatal("the empty session folder is left")
	}
	fakeSnapshot(t, l.Snapshots(), "2026-12-04_11-00-00")
	if err := DeleteAllSnapshots(l.Snapshots()); err != nil || len(ListSnapshots(l.Snapshots())) != 0 {
		t.Fatal("not all deleted", err)
	}
}

func TestIssueURL(t *testing.T) {
	s := fakeSnapshot(t, t.TempDir(), "2026-11-29_11-00-00")
	u := IssueURL(s)
	if len(u) > 8000 {
		t.Fatalf("URL too long: %d", len(u))
	}
	p, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	if p.Host != "github.com" || p.Path != "/"+Repo+"/issues/new" {
		t.Fatalf("url %s", u)
	}
	body := p.Query().Get("body")
	for _, want := range []string{s.ZipName(), "ELIMINATE THE UNGUIDED", "0.1.0", "GPU / x"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if !strings.Contains(p.Query().Get("title"), "map 30") {
		t.Errorf("title %q", p.Query().Get("title"))
	}
}

// a fake GitHub: releases/latest, the manifest, the game's zip
func TestUpdateFlow(t *testing.T) {
	gameZip := filepath.Join(t.TempDir(), "game.zip")
	makeZip(t, gameZip, map[string]string{
		exeName("syndwars-hd"):     "prog",
		"conf/rules.ini":           "rules",
		"language/eng/guitext.dat": "gui",
	})
	zipBytes, _ := os.ReadFile(gameZip)
	sum := fileHash(gameZip, "sha256")
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + Repo + "/releases/latest":
			_ = json.NewEncoder(w).Encode(Release{TagName: "v0.2.0", Body: "notes", Assets: []Asset{
				{Name: "manifest.json", URL: srv.URL + "/dl/manifest.json"},
				{Name: "game-" + Platform() + ".zip", URL: srv.URL + "/dl/game.zip"},
			}})
		case "/dl/manifest.json":
			_ = json.NewEncoder(w).Encode(Manifest{Version: "0.2.0", Game: map[string]FileRef{
				Platform(): {File: "game-" + Platform() + ".zip", SHA256: sum, Size: int64(len(zipBytes))},
			}})
		case "/dl/game.zip":
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	APIBase = srv.URL
	defer func() { APIBase = "https://api.github.com" }()

	l := Layout{Root: t.TempDir()}
	touch(t, filepath.Join(l.GameData(), "config.ini"), "x")
	rel, man, err := LatestRelease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if man.Version != "0.2.0" {
		t.Fatalf("manifest %+v", man)
	}
	if err := InstallGameVersion(context.Background(), l, rel, man, func(string, float64) {}); err != nil {
		t.Fatal(err)
	}
	if l.CurrentVersion() != "0.2.0" {
		t.Fatalf("current %q", l.CurrentVersion())
	}
	if b, _ := os.ReadFile(filepath.Join(l.GameData(), "conf", "rules.ini")); string(b) != "rules" {
		t.Fatal("conf not applied to the game data")
	}
	if _, err := GameProgram(l, ModeFlat); err != nil {
		t.Fatal(err)
	}
	// a damaged download is refused
	man.Game[Platform()] = FileRef{File: "game-" + Platform() + ".zip", SHA256: strings.Repeat("0", 64)}
	man.Version = "0.3.0"
	if err := InstallGameVersion(context.Background(), l, rel, man, func(string, float64) {}); err == nil {
		t.Fatal("a wrong checksum was accepted")
	}
	if l.CurrentVersion() != "0.2.0" {
		t.Fatal("a failed update changed the current version")
	}
}

func TestRedactHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	got := redactHome("log " + filepath.Join(home, "x") + " and " + filepath.ToSlash(home) + "/y")
	if strings.Contains(got, home) || strings.Contains(got, filepath.ToSlash(home)) {
		t.Fatalf("%q", got)
	}
}

// The HD pack, locked to the original files: it installs from a release
// when the game data has them, and says what's wrong when it doesn't.
func TestInstallHDLocked(t *testing.T) {
	ConfigOverride = filepath.Join(t.TempDir(), "launcher.json") // no source: the game data only
	defer func() { ConfigOverride = "" }()
	original := t.TempDir()
	for _, f := range hdlock.KeyFiles {
		touch(t, filepath.Join(original, filepath.FromSlash(f)), "original "+f)
	}
	plain := filepath.Join(t.TempDir(), "hd.zip")
	makeZip(t, plain, map[string]string{"models/agent/agent.glb": "model", "effects/effects.json": "{}"})
	sealed := filepath.Join(t.TempDir(), "syndicate-vr-hd-models.zip")
	if err := hdlock.Seal(plain, sealed, map[string][]string{"GOG": {original}}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(sealed)
	rel := &Release{Assets: []Asset{{Name: "syndicate-vr-hd-models.zip"}}}
	man := &Manifest{HD: &HDRef{Version: "2", FileRef: FileRef{File: "syndicate-vr-hd-models.zip", SHA256: fileHash(sealed, "sha256")}}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(b) }))
	defer srv.Close()
	rel.Assets[0].URL = srv.URL + "/hd.zip"

	// game data without the original files: refused, nothing installed
	l := Layout{Root: t.TempDir()}
	touch(t, filepath.Join(l.GameData(), "config.ini"), "x")
	err := InstallHD(context.Background(), l, rel, man, func(string, float64) {})
	if err == nil || !strings.Contains(err.Error(), "open only with the original Syndicate Wars files") {
		t.Fatalf("without the files: %v", err)
	}
	if l.HDVersion() != "" {
		t.Fatal("installed anyway")
	}
	// with them (as the launcher copies them: lower case)
	for _, f := range hdlock.KeyFiles {
		touch(t, filepath.Join(l.GameData(), filepath.FromSlash(f)), "original "+f)
	}
	if err := InstallHD(context.Background(), l, rel, man, func(string, float64) {}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(l.HD(), "models", "agent", "agent.glb")); string(got) != "model" || l.HDVersion() != "2" {
		t.Fatalf("installed %q, version %q", got, l.HDVersion())
	}
}

// min_launcher: a release that needs a newer launcher isn't installed by
// an older one, which replaces itself first.
func TestMinLauncher(t *testing.T) {
	old := Version
	defer func() { Version = old }()
	cases := []struct {
		version, min string
		tooOld       bool
	}{
		{"0.3.0", "", false},
		{"0.3.0", "0.3.0", false},
		{"0.3.1", "0.3.0", false},
		{"0.3.0", "0.4.0", true},
		{"0.4.0-rc1", "0.4.0", true},
		{"dev", "9.9.9", false},
	}
	for _, c := range cases {
		Version = c.version
		m := &Manifest{Version: "0.4.0", MinLauncher: c.min}
		if got := m.LauncherTooOld(); got != c.tooOld {
			t.Errorf("launcher %s, min %q: too old %v", c.version, c.min, got)
		}
	}
	Version = "0.3.0"
	l := Layout{Root: t.TempDir()}
	man := &Manifest{Version: "0.4.0", MinLauncher: "0.4.0"}
	err := InstallGameVersion(context.Background(), l, &Release{}, man, func(string, float64) {})
	if _, ok := err.(LauncherTooOldError); !ok {
		t.Fatalf("game install: %v", err)
	}
	if err := InstallHD(context.Background(), l, &Release{}, man, func(string, float64) {}); err == nil {
		t.Fatal("HD install by a launcher too old")
	}
	// no launcher for this platform in the release: says so, no self-update
	if err := UpdateLauncherFirst(context.Background(), l, &Release{}, man, func(string, float64) {}); err == nil {
		t.Fatal("no error without a launcher to update to")
	}
	// after a self-update, never a second one for the same release
	ContinueUpdate = true
	defer func() { ContinueUpdate = false }()
	man.Launcher = map[string]FileRef{Platform(): {File: "launcher.zip"}}
	if _, ok := UpdateLauncherFirst(context.Background(), l, &Release{}, man, func(string, float64) {}).(LauncherTooOldError); !ok {
		t.Fatal("a continued update replaced the launcher again")
	}
}

func TestRestartArgs(t *testing.T) {
	got := strings.Join(restartArgs([]string{"--root", "x", "--continue-update", "--update"}, []string{"--continue-update"}), " ")
	if got != "--root x --update --continue-update" {
		t.Fatalf("%q", got)
	}
}
