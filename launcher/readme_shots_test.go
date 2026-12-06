package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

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
}
