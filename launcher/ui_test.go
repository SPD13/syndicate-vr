package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

// The window's screens build and draw; with SWARS_UI_SHOTS=DIR, their
// pictures are saved there to look at.
func TestUIScreens(t *testing.T) {
	a := test.NewTempApp(t)
	root := t.TempDir()
	ConfigOverride = filepath.Join(root, "launcher.json")
	defer func() { ConfigOverride = "" }()
	l := Layout{Root: root}
	touch(t, filepath.Join(l.GameData(), "config.ini"), "x")
	touch(t, filepath.Join(l.VersionDir("0.1.0"), exeName("syndwars-hd")), "")
	if err := l.SetCurrentVersion("0.1.0"); err != nil {
		t.Fatal(err)
	}
	fakeSnapshot(t, l.Snapshots(), "2026-11-29_11-00-00")
	s := fakeSnapshot(t, l.Snapshots(), "2026-11-29_12-30-00")
	// a real picture for the newest
	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for y := 0; y < 240; y++ {
		for x := 0; x < 320; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 255 / 320), uint8(y), 120, 255})
		}
	}
	pf, err := os.Create(filepath.Join(s.Dir, "desktop.png"))
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(pf, img)
	pf.Close()

	// a game session with two snapshots (one a crash)
	sess := filepath.Join(l.Snapshots(), "2026-11-29_13-00-00-vr")
	fakeSnapshot(t, sess, "2026-11-29_13-05-00")
	touch(t, filepath.Join(sess, "2026-11-29_13-10-00", "state.json"),
		`{"format":1,"program":"syndwars-vr","trigger":"crash","exit_code":3}`)

	cfg := Config{Root: root, Language: "eng", Look: "classic", LastUpdateCheck: 1 << 40}
	u := NewUI(a, cfg)
	u.win.Resize(fyne.NewSize(900, 1900))
	shots := os.Getenv("SWARS_UI_SHOTS")
	save := func(name string) {
		img := u.win.Canvas().Capture()
		if shots == "" {
			return
		}
		f, err := os.Create(filepath.Join(shots, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		_ = png.Encode(f, img)
	}
	u.showSetup()
	save("setup")
	u.showMain()
	if len(u.snaps) != 4 {
		t.Fatalf("%d snapshots listed", len(u.snaps))
	}
	if g := GroupSessions(u.snaps); len(g) != 2 || g[0].Name != "2026-11-29_13-00-00-vr" ||
		!strings.HasPrefix(g[0].Label(), "Game of ") || g[1].Label() != "Other snapshots" {
		t.Fatalf("sessions %+v", g)
	}
	if u.picked != u.snaps[0].Dir {
		t.Fatal("the newest snapshot is not picked")
	}
	u.picked = s.Dir
	u.refreshReports(true)
	save("main")

	// the upgraded look is the default: shown and kept without the HD
	// models (the game then starts classic), never saved as classic
	u2 := NewUI(a, Config{Root: root, Language: "eng", Look: "upgraded", LastUpdateCheck: 1 << 40})
	u2.showMain()
	if u2.lookRadio.Selected != "Upgraded look (HD models)" || u2.cfg.Look != "upgraded" || u2.lookNote.Hidden {
		t.Fatalf("look %q / %q, note hidden %v", u2.lookRadio.Selected, u2.cfg.Look, u2.lookNote.Hidden)
	}
	if LoadConfig().Look == "classic" {
		t.Fatal("classic saved")
	}
	if c := (Config{}); LoadConfig().Look == "" || c.Look != "" {
		t.Fatal("no default look")
	}
}
