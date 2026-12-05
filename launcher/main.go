// Syndicate Wars launcher: installs the game from the original one,
// plays it (VR or flat), keeps it up to date from GitHub's releases, and
// turns the in-game snapshots into bug reports.
//
// Options: --root DIR (install folder), --update-url URL (in place of
// https://api.github.com, for tests), --local-build DIR (install a build
// folder, e.g. build/vr-viewer, as version "local").
// Without the window (scripts, tests): --install-from DIR [--lang eng]
// [--no-music] installs from the original game there; --play flat|vr plays
// and waits for the game's end.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2/app"
)

func main() {
	root := flag.String("root", "", "install folder")
	updateURL := flag.String("update-url", "", "GitHub API base URL (tests)")
	localBuild := flag.String("local-build", "", "install this build folder as version \"local\"")
	installFrom := flag.String("install-from", "", "install from the original game in DIR, without the window")
	lang := flag.String("lang", "eng", "with --install-from: the language (eng, fre, ger, ita, pol, spa, swe)")
	noMusic := flag.Bool("no-music", false, "with --install-from: no music")
	play := flag.String("play", "", "play (flat or vr) without the window, and wait for the game's end")
	update := flag.Bool("update", false, "install the latest release (game, HD models, launcher) without the window")
	gameArgs := flag.String("game-args", "", "with --play: options for the game (e.g. --mission 0,1)")
	flag.BoolVar(&ContinueUpdate, "continue-update", false,
		"set by the launcher's self-update: carry on with the release that needed a newer launcher")
	flag.Parse()

	CleanupOldLauncher()
	if *root != "" {
		ConfigOverride = filepath.Join(*root, "launcher.json")
	}
	if *updateURL != "" {
		APIBase = strings.TrimRight(*updateURL, "/")
	}
	cfg := LoadConfig()
	if *root != "" {
		cfg.Root = *root
	}
	if *gameArgs != "" {
		cfg.ExtraArgs = *gameArgs
	}
	if *installFrom != "" || *play != "" || *update {
		SetLogRoot(cfg.Root)
		logStart()
		os.Exit(headless(cfg, *installFrom, *lang, !*noMusic, *localBuild, *play, *update))
	}
	a := app.NewWithID("io.github.spd13.syndicate-vr")
	u := NewUI(a, cfg)
	if *localBuild != "" {
		u.localBuild = *localBuild
		if u.layout.GameDataReady() {
			if err := InstallLocalBuild(u.layout, *localBuild); err != nil {
				u.showError(err)
			}
		}
	}
	u.Run()
}

// headless installs and plays without the window; the exit code says how
// it went.
func headless(cfg Config, from, lang string, music bool, localBuild, play string, update bool) int {
	l := Layout{Root: cfg.Root}
	ctx := context.Background()
	last := ""
	report := func(step string, f float64) {
		if step != last {
			fmt.Println(step)
			last = step
		}
	}
	if localBuild != "" {
		if err := InstallLocalBuild(l, localBuild); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
	}
	if from != "" {
		src, err := ProbeSource(from)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("original game:", src)
		if l.CurrentVersion() == "" {
			rel, man, err := LatestRelease(ctx)
			if err == nil && man.LauncherTooOld() {
				err = UpdateLauncherFirst(ctx, l, rel, man, report) // restarts on success
			}
			if err == nil {
				err = InstallGameVersion(ctx, l, rel, man, report)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "error: the game's programs:", err)
				return 1
			}
		}
		notes, err := InstallGameData(ctx, InstallOptions{Source: src, Language: lang, Layout: l, Music: music,
			Progress: report, ToolsDir: l.VersionDir(l.CurrentVersion())})
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		for _, n := range notes {
			fmt.Println(n)
		}
		cfg.Source, cfg.Language = src.Picked, lang
		_ = cfg.Save()
		fmt.Println("installed in", l.Root)
	}
	if update {
		fmt.Println("launcher", Version, "game", orNone(l.CurrentVersion()), "HD", orNone(l.HDVersion()))
		rel, man, err := LatestRelease(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("latest release:", man.Version)
		if man.LauncherTooOld() {
			// restarts the new launcher with the same options: it carries on
			if err := UpdateLauncherFirst(ctx, l, rel, man, report); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
		}
		if CompareVersions(man.Version, l.CurrentVersion()) > 0 || l.CurrentVersion() == "local" {
			if err := InstallGameVersion(ctx, l, rel, man, report); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
		}
		if man.HD != nil && l.HDVersion() != man.HD.Version && (l.HDVersion() != "" || cfg.Look == "upgraded") {
			if err := InstallHD(ctx, l, rel, man, report); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
		}
		if Version != "dev" && CompareVersions(man.Version, Version) > 0 {
			if _, ok := man.Launcher[Platform()]; ok {
				// restarts the new launcher with the same options: it
				// finds everything up to date
				if err := SelfUpdate(ctx, l, rel, man, report); err != nil {
					fmt.Fprintln(os.Stderr, "error:", err)
					return 1
				}
			}
		}
		fmt.Println("up to date: game", l.CurrentVersion(), "HD", orNone(l.HDVersion()), "launcher", Version)
	}
	if play != "" {
		r, err := LaunchGame(l, cfg, Mode(play))
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		fmt.Println("playing:", strings.Join(r.Args, " "))
		code := r.Wait()
		fmt.Println("the game ended with code", code)
		return code
	}
	return 0
}
