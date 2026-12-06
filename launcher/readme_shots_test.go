package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// walk calls f on every object under o, widgets' parts included.
func walk(o fyne.CanvasObject, f func(o fyne.CanvasObject, parent *fyne.Container, i int)) {
	switch c := o.(type) {
	case *fyne.Container:
		for i, ch := range c.Objects {
			f(ch, c, i)
			walk(ch, f)
		}
	case fyne.Widget:
		for _, ch := range test.WidgetRenderer(c).Objects() {
			f(ch, nil, 0)
			walk(ch, f)
		}
	}
}

// The README's pictures of the launcher (docs/images/launcher-*.png):
//
//	SWARS_README_SHOTS=DIR go test -run TestReadmeShots .
//
// The setup page shows the game this computer has; the install folder
// shown is the Windows default of a user "Player", never the real one.
func TestReadmeShots(t *testing.T) {
	shots := os.Getenv("SWARS_README_SHOTS")
	if shots == "" {
		t.Skip("SWARS_README_SHOTS not set")
	}
	a := test.NewTempApp(t)
	root := t.TempDir()
	ConfigOverride = filepath.Join(root, "launcher.json")
	oldVersion := Version
	Version = "0.3.0"
	defer func() { ConfigOverride = ""; Version = oldVersion }()

	save := func(u *UI, name string) {
		// lay the page out again (changes made here don't)
		sz := u.win.Canvas().Size()
		u.win.Content().Refresh()
		u.win.Resize(fyne.NewSize(sz.Width+1, sz.Height))
		u.win.Resize(sz)
		f, err := os.Create(filepath.Join(shots, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, u.win.Canvas().Capture()); err != nil {
			t.Fatal(err)
		}
	}

	// setup: the first start
	shown := `C:\Users\Player\AppData\Local\SyndicateVR`
	u := NewUI(a, Config{Root: shown, Language: "eng", Look: "upgraded", LastUpdateCheck: 1 << 40})
	SetLogRoot(root) // the log goes to the test's folder, not the one shown
	u.win.Resize(fyne.NewSize(900, 1200))
	u.showSetup()
	save(u, "launcher-setup")

	// the install running: the bar and the step it is at (set by hand:
	// nothing is installed)
	walk(u.win.Content(), func(o fyne.CanvasObject, parent *fyne.Container, i int) {
		if pb, ok := o.(*widget.ProgressBar); ok && parent != nil {
			pb.Show()
			pb.SetValue(0.46)
			parent.Objects[i+2].(*widget.Label).SetText("Downloading the HD models (92 of 198 MB)...")
			row := parent.Objects[i-1].(*fyne.Container)
			row.Objects[0].(*widget.Button).Disable()
			row.Objects[1].Show()
		}
	})
	save(u, "launcher-installing")

	// main: 0.3.0 installed with the HD models, up to date
	l := Layout{Root: root}
	touch(t, filepath.Join(l.GameData(), "config.ini"), "x")
	touch(t, filepath.Join(l.VersionDir("0.3.0"), exeName("syndwars-hd")), "")
	touch(t, filepath.Join(l.HD(), "hd-version.txt"), "2")
	if err := l.SetCurrentVersion("0.3.0"); err != nil {
		t.Fatal(err)
	}
	u = NewUI(a, Config{Root: root, Language: "eng", Look: "upgraded", Source: `GOG — D:\GOG\Syndicate Wars`,
		LastUpdateCheck: 1 << 40})
	u.win.Resize(fyne.NewSize(900, 1600))
	u.latestRel = &Release{TagName: "v0.3.0", Published: "2026-12-05T12:00:00Z"}
	u.latestMan = &Manifest{Version: "0.3.0"}
	u.showMain()
	u.checking = false // no request to GitHub: the release above is shown
	u.refreshGame()
	// the reports card's one-line note is wide: the window follows it
	u.win.Resize(fyne.NewSize(1160, 1600))
	save(u, "launcher-main")

	// the game's extra options, opened
	walk(u.win.Content(), func(o fyne.CanvasObject, _ *fyne.Container, _ int) {
		if a, ok := o.(*widget.Accordion); ok && len(a.Items) > 0 && a.Items[0].Title == "Extra options for the game" {
			a.Items[0].Detail.(*widget.Entry).SetText("--fog-scale 1.5 --mission 0,1")
			a.Open(0)
		}
	})
	save(u, "launcher-options")

	// an update offered
	u = NewUI(a, Config{Root: root, Language: "eng", Look: "upgraded", Source: `GOG — D:\GOG\Syndicate Wars`,
		LastUpdateCheck: 1 << 40})
	u.win.Resize(fyne.NewSize(1160, 1600))
	u.latestRel = &Release{TagName: "v0.3.0", Published: "2026-12-05T12:00:00Z"}
	u.latestMan = &Manifest{Version: "0.3.0"}
	u.showMain()
	u.checking = false
	u.refreshGame()
	u.offerUpdate(&Release{TagName: "v0.4.0", Body: "- The fog of war\n- Steam Frame controllers\n- Fixes"},
		&Manifest{Version: "0.4.0"})
	save(u, "launcher-update")
}
