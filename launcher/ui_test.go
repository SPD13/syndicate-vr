package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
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

	cfg := Config{Root: root, Language: "eng", Look: "classic", LastUpdateCheck: 1 << 40}
	u := NewUI(a, cfg)
	u.win.Resize(fyne.NewSize(860, 620))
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
	save("play")
	u.tabs.SelectIndex(1)
	u.snapList.Select(0)
	save("snapshots")
	u.tabs.SelectIndex(2)
	save("files")
	u.tabs.SelectIndex(3)
	save("about")
	if len(u.snaps) != 2 {
		t.Fatalf("%d snapshots listed", len(u.snaps))
	}
}
