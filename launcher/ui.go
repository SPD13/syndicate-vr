package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// UI is the launcher's window.
type UI struct {
	app    fyne.App
	win    fyne.Window
	cfg    Config
	layout Layout

	tabs    *container.AppTabs
	running *Run

	// Play
	vrBtn, flatBtn *widget.Button
	playStatus     *widget.Label
	lookRadio      *widget.RadioGroup

	// Snapshots
	snaps      []Snapshot
	snapList   *widget.List
	snapSel    int
	snapImage  *canvas.Image
	snapInfo   *widget.Label
	snapBtns   []*widget.Button
	snapStatus *widget.Label

	// Game files, About
	filesInfo   *widget.Label
	filesHD     *widget.Button
	aboutInfo   *widget.Label
	updateBox   *fyne.Container
	updateState *widget.Label

	localBuild string // --local-build: a build folder installed as version "local"
}

func NewUI(a fyne.App, cfg Config) *UI {
	u := &UI{app: a, cfg: cfg, layout: Layout{Root: cfg.Root}, snapSel: -1}
	u.win = a.NewWindow("Syndicate Wars VR")
	u.win.Resize(fyne.NewSize(860, 620))
	return u
}

func (u *UI) Run() {
	if u.needsSetup() {
		u.showSetup()
	} else {
		u.showMain()
	}
	u.win.ShowAndRun()
}

func (u *UI) needsSetup() bool {
	return !u.layout.GameDataReady() || u.layout.CurrentVersion() == ""
}

func (u *UI) saveConfig() {
	if err := u.cfg.Save(); err != nil {
		u.showError(fmt.Errorf("cannot save the settings: %w", err))
	}
}

func (u *UI) showError(err error) {
	fyne.Do(func() { dialog.ShowError(err, u.win) })
}

func (u *UI) openURL(s string) {
	p, err := url.Parse(s)
	if err == nil {
		_ = u.app.OpenURL(p)
	}
}

/******************************************************************************/
// Setup: the original game, the language, the install folder.

func (u *UI) showSetup() {
	title := widget.NewLabelWithStyle("Set up Syndicate Wars", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	intro := widget.NewLabel("The game needs the files of the original Syndicate Wars (GOG, or the DOS CD).\n" +
		"They are copied into the launcher's folder; the original install is not changed.")
	intro.Wrapping = fyne.TextWrapWord

	var sources []*Source
	srcRadio := widget.NewRadioGroup(nil, nil)
	srcInfo := widget.NewLabel("Looking for Syndicate Wars on this computer...")
	srcInfo.Wrapping = fyne.TextWrapWord
	langSel := widget.NewSelect(nil, nil)
	music := widget.NewCheck("Music (converted from the CD's audio tracks)", nil)
	music.SetChecked(true)
	hd := widget.NewCheck("Download the HD models (the upgraded look; can be added later)", nil)
	rootLabel := widget.NewLabel(u.cfg.Root)
	rootLabel.Wrapping = fyne.TextWrapBreak
	progress := widget.NewProgressBar()
	progress.Hide()
	busy := widget.NewProgressBarInfinite()
	busy.Hide()
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord

	langCodes := func(s *Source) []string {
		if s != nil && s.Kind == SourceCD && len(s.Langs) > 0 {
			return s.Langs
		}
		var c []string
		for _, l := range Languages {
			c = append(c, l.Code)
		}
		return c
	}
	setLangs := func(s *Source) {
		var names []string
		for _, c := range langCodes(s) {
			names = append(names, LanguageName(c))
		}
		langSel.Options = names
		cur := LanguageName(u.cfg.Language)
		ok := false
		for _, n := range names {
			if n == cur {
				ok = true
			}
		}
		if !ok && len(names) > 0 {
			cur = names[0]
		}
		langSel.SetSelected(cur)
		langSel.Refresh()
	}
	selected := func() *Source {
		for _, s := range sources {
			if s.String() == srcRadio.Selected {
				return s
			}
		}
		return nil
	}
	describe := func(s *Source) {
		if s == nil {
			return
		}
		txt := fmt.Sprintf("%s version in %s.", s.Kind, s.Dir)
		if s.Kind == SourceGOG && s.GameGOG == "" {
			txt += " (no game.gog: no music)"
		}
		if s.Kind == SourceCD {
			txt += " Music can't be read from a CD folder."
		}
		srcInfo.SetText(txt)
		music.Enable()
		if s.Kind == SourceGOG && s.GameGOG == "" || s.Kind == SourceCD {
			music.SetChecked(false)
			music.Disable()
		}
		setLangs(s)
	}
	srcRadio.OnChanged = func(string) { describe(selected()) }
	addSource := func(s *Source) {
		for _, x := range sources {
			if x.Dir == s.Dir {
				srcRadio.SetSelected(x.String())
				return
			}
		}
		sources = append(sources, s)
		srcRadio.Options = append(srcRadio.Options, s.String())
		srcRadio.Refresh()
		srcRadio.SetSelected(s.String())
	}
	go func() {
		found := Detect()
		fyne.Do(func() {
			if u.cfg.Source != "" {
				if s, err := ProbeSource(u.cfg.Source); err == nil {
					found = append([]*Source{s}, found...)
				}
			}
			for _, s := range found {
				addSource(s)
			}
			if len(found) == 0 {
				srcInfo.SetText("Syndicate Wars was not found. Choose the folder of your GOG install " +
					"(the one with SWARS inside), or of the CD (or a copy of it).")
				setLangs(nil)
			}
		})
	}()
	choose := widget.NewButton("Choose folder...", func() {
		d := dialog.NewFolderOpen(func(lu fyne.ListableURI, err error) {
			if err != nil || lu == nil {
				return
			}
			s, perr := ProbeSource(lu.Path())
			if perr != nil {
				dialog.ShowInformation("Not found", "No Syndicate Wars files in "+lu.Path()+
					".\nChoose the game's folder (GOG: the one with SWARS inside; CD: its root, with GAME inside).", u.win)
				return
			}
			addSource(s)
		}, u.win)
		d.Show()
	})
	changeRoot := widget.NewButton("Change...", func() {
		dialog.NewFolderOpen(func(lu fyne.ListableURI, err error) {
			if err != nil || lu == nil {
				return
			}
			u.cfg.Root = filepath.Join(lu.Path(), "SyndicateVR")
			u.layout = Layout{Root: u.cfg.Root}
			rootLabel.SetText(u.cfg.Root)
		}, u.win).Show()
	})

	var cancel context.CancelFunc
	var install, cancelBtn *widget.Button
	cancelBtn = widget.NewButton("Cancel", func() {
		if cancel != nil {
			cancel()
		}
	})
	cancelBtn.Hide()
	install = widget.NewButton("Install", func() {
		src := selected()
		if src == nil {
			dialog.ShowInformation("Original game", "Choose where the original game is first.", u.win)
			return
		}
		lang := "eng"
		for _, l := range Languages {
			if l.Name == langSel.Selected {
				lang = l.Code
			}
		}
		u.cfg.Source = src.Picked
		u.cfg.Language = lang
		u.saveConfig()
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		install.Disable()
		cancelBtn.Show()
		progress.Show()
		report := func(step string, f float64) {
			fyne.Do(func() {
				status.SetText(step)
				if f < 0 {
					progress.Hide()
					busy.Show()
					busy.Start()
				} else {
					busy.Stop()
					busy.Hide()
					progress.Show()
					progress.SetValue(f)
				}
			})
		}
		withHD := hd.Checked
		withMusic := music.Checked
		go func() {
			notes, err := u.installAll(ctx, src, lang, withMusic, withHD, report)
			fyne.Do(func() {
				busy.Stop()
				busy.Hide()
				cancelBtn.Hide()
				install.Enable()
				if err != nil {
					progress.Hide()
					if ctx.Err() != nil {
						status.SetText("Cancelled.")
						return
					}
					status.SetText("")
					dialog.ShowError(err, u.win)
					return
				}
				if len(notes) > 0 {
					dialog.ShowInformation("Installed", strings.Join(notes, "\n\n"), u.win)
				}
				u.showMain()
			})
		}()
	})
	install.Importance = widget.HighImportance

	form := container.NewVBox(
		title, intro, widget.NewSeparator(),
		widget.NewLabelWithStyle("Original game", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		srcRadio, container.NewHBox(choose), srcInfo,
		widget.NewSeparator(),
		container.NewGridWithColumns(2, widget.NewLabel("Language"), langSel),
		music, hd,
		container.NewBorder(nil, nil, widget.NewLabel("Install folder"), changeRoot, rootLabel),
		widget.NewSeparator(),
		container.NewHBox(install, cancelBtn), progress, busy, status,
	)
	u.win.SetContent(container.NewVScroll(container.NewPadded(form)))
}

// installAll installs the game's programs (the latest release, or
// --local-build), the original game's data, and the HD models if asked.
func (u *UI) installAll(ctx context.Context, src *Source, lang string, music, hd bool, p Progress) ([]string, error) {
	l := u.layout
	var rel *Release
	var man *Manifest
	if l.CurrentVersion() == "" {
		if u.localBuild != "" {
			p("Copying the local build", -1)
			if err := InstallLocalBuild(l, u.localBuild); err != nil {
				return nil, err
			}
		} else {
			p("Looking for the latest version", -1)
			var err error
			rel, man, err = LatestRelease(ctx)
			if err != nil {
				return nil, fmt.Errorf("cannot get the game from GitHub: %w", err)
			}
			if err := InstallGameVersion(ctx, l, rel, man, p); err != nil {
				return nil, err
			}
		}
	}
	notes, err := InstallGameData(ctx, InstallOptions{
		Source: src, Language: lang, Layout: l, Music: music, Progress: p,
		ToolsDir: l.VersionDir(l.CurrentVersion()),
	})
	if err != nil {
		return nil, err
	}
	if hd {
		if man == nil {
			rel, man, err = LatestRelease(ctx)
		}
		if err == nil {
			err = InstallHD(ctx, l, rel, man, p)
		}
		if err != nil {
			notes = append(notes, "HD models not installed: "+err.Error()+" (Game files > Install HD models)")
		}
	}
	return notes, nil
}

// InstallLocalBuild installs a build folder (build/vr-viewer) as version
// "local", for testing a build before it is released.
func InstallLocalBuild(l Layout, dir string) error {
	dst := l.VersionDir("local")
	_ = os.RemoveAll(dst)
	if err := copyTree(context.Background(), dir, dst, false, nil); err != nil {
		return err
	}
	if l.GameDataReady() {
		if err := applyVersionData(dst, l.GameData()); err != nil {
			return err
		}
	}
	return l.SetCurrentVersion("local")
}

/******************************************************************************/
// The main window: Play, Snapshots, Game files, About.

func (u *UI) showMain() {
	u.tabs = container.NewAppTabs(
		container.NewTabItem("Play", u.playTab()),
		container.NewTabItem("Snapshots", u.snapshotsTab()),
		container.NewTabItem("Game files", u.filesTab()),
		container.NewTabItem("About", u.aboutTab()),
	)
	u.tabs.OnSelected = func(t *container.TabItem) {
		switch t.Text {
		case "Snapshots":
			u.refreshSnapshots()
		case "Game files":
			u.refreshFiles()
		}
	}
	u.win.SetContent(u.tabs)
	u.maybeCheckUpdates()
}

func (u *UI) playTab() fyne.CanvasObject {
	title := widget.NewLabelWithStyle("SYNDICATE WARS", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	u.vrBtn = widget.NewButton("Play in VR", func() { u.play(ModeVR) })
	u.flatBtn = widget.NewButton("Play Flat", func() { u.play(ModeFlat) })
	u.vrBtn.Importance = widget.HighImportance
	u.flatBtn.Importance = widget.HighImportance
	vrNote := widget.NewLabel("")
	vrNote.Wrapping = fyne.TextWrapWord
	if ok, why := VRAvailable(); !ok {
		u.vrBtn.Disable()
		vrNote.SetText(why)
	} else {
		vrNote.SetText("OpenXR runtime: " + runtimeName(why))
	}
	u.lookRadio = widget.NewRadioGroup([]string{"Classic look", "Upgraded look (HD models)"}, func(s string) {
		if strings.HasPrefix(s, "Upgraded") {
			u.cfg.Look = "upgraded"
		} else {
			u.cfg.Look = "classic"
		}
		u.saveConfig()
	})
	u.lookRadio.Horizontal = true
	u.refreshLook()
	extra := widget.NewEntry()
	extra.SetPlaceHolder("Extra options, e.g. --mission 0,1 (see docs/vr-viewer-options.md)")
	extra.SetText(u.cfg.ExtraArgs)
	extra.OnChanged = func(s string) { u.cfg.ExtraArgs = s; u.saveConfig() }
	u.playStatus = widget.NewLabel("")
	help := widget.NewLabel("In the game: F7 switches between the classic and the upgraded look. " +
		"Print Screen saves a snapshot for a bug report (in VR: hold the centring button for a second); " +
		"see them in Snapshots.")
	help.Wrapping = fyne.TextWrapWord
	big := func(b *widget.Button) fyne.CanvasObject {
		return container.NewGridWrap(fyne.NewSize(240, 90), b)
	}
	return container.NewPadded(container.NewVBox(
		title,
		container.NewCenter(container.NewHBox(big(u.vrBtn), big(u.flatBtn))),
		container.NewCenter(vrNote),
		widget.NewSeparator(),
		container.NewCenter(u.lookRadio),
		extra,
		u.playStatus,
		layout.NewSpacer(),
		help,
	))
}

func (u *UI) refreshLook() {
	if u.lookRadio == nil {
		return
	}
	if u.layout.HDVersion() == "" {
		u.lookRadio.SetSelected("Classic look")
		u.lookRadio.Disable()
		return
	}
	u.lookRadio.Enable()
	if u.cfg.Look == "upgraded" {
		u.lookRadio.SetSelected("Upgraded look (HD models)")
	} else {
		u.lookRadio.SetSelected("Classic look")
	}
}

func (u *UI) play(mode Mode) {
	if u.running != nil {
		return
	}
	r, err := LaunchGame(u.layout, u.cfg, mode)
	if err != nil {
		u.showError(err)
		return
	}
	u.running = r
	u.vrBtn.Disable()
	u.flatBtn.Disable()
	u.playStatus.SetText(fmt.Sprintf("Playing (%s)...", mode))
	go func() {
		code := r.Wait()
		fyne.Do(func() {
			u.running = nil
			u.flatBtn.Enable()
			if ok, _ := VRAvailable(); ok {
				u.vrBtn.Enable()
			}
			u.playStatus.SetText("")
			if time.Since(r.Started) < 2*time.Second && code == 0 {
				return
			}
			if code != 0 {
				dialog.ShowConfirm("The game stopped with an error",
					fmt.Sprintf("The game ended with error code %d.\nMake a bug report from its logs?", code),
					func(yes bool) {
						if !yes {
							return
						}
						if _, err := CrashSnapshot(u.layout, r, code); err != nil {
							u.showError(err)
							return
						}
						u.tabs.SelectIndex(1)
						u.refreshSnapshots()
					}, u.win)
			}
		})
	}()
}

/******************************************************************************/

func (u *UI) snapshotsTab() fyne.CanvasObject {
	u.snapList = widget.NewList(
		func() int { return len(u.snaps) },
		func() fyne.CanvasObject {
			when := widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			what := widget.NewLabel("")
			what.Truncation = fyne.TextTruncateEllipsis
			return container.NewVBox(when, what)
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i >= len(u.snaps) {
				return
			}
			s := u.snaps[i]
			box := o.(*fyne.Container)
			box.Objects[0].(*widget.Label).SetText(s.Time.Format("Mon 2 Jan 2006, 15:04:05"))
			box.Objects[1].(*widget.Label).SetText(s.Summary())
		})
	u.snapImage = canvas.NewImageFromResource(nil)
	u.snapImage.FillMode = canvas.ImageFillContain
	u.snapImage.SetMinSize(fyne.NewSize(360, 270))
	u.snapInfo = widget.NewLabel("")
	u.snapStatus = widget.NewLabel("")
	u.snapStatus.Wrapping = fyne.TextWrapWord
	cur := func() *Snapshot {
		if u.snapSel < 0 || u.snapSel >= len(u.snaps) {
			return nil
		}
		return &u.snaps[u.snapSel]
	}
	del := widget.NewButton("Delete", func() {
		s := cur()
		if s == nil {
			return
		}
		dialog.ShowConfirm("Delete snapshot", "Delete the snapshot of "+s.Time.Format("2 Jan 15:04:05")+"?",
			func(yes bool) {
				if yes {
					if err := DeleteSnapshot(*s); err != nil {
						u.showError(err)
					}
					u.snapSel = -1
					u.snapList.UnselectAll()
					u.refreshSnapshots()
				}
			}, u.win)
	})
	save := widget.NewButton("Save zip...", func() {
		s := cur()
		if s == nil {
			return
		}
		snap := *s
		d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
			if err != nil || w == nil {
				return
			}
			path := w.URI().Path()
			w.Close()
			if err := ZipSnapshot(snap, path); err != nil {
				u.showError(err)
				return
			}
			u.snapStatus.SetText("Saved " + path)
		}, u.win)
		d.SetFileName(snap.ZipName())
		d.Show()
	})
	report := widget.NewButton("Report on GitHub", func() {
		s := cur()
		if s == nil {
			return
		}
		zipPath := filepath.Join(DownloadsDir(), s.ZipName())
		if err := ZipSnapshot(*s, zipPath); err != nil {
			u.showError(err)
			return
		}
		u.openURL(IssueURL(*s))
		_ = revealFile(zipPath)
		u.snapStatus.SetText("A new issue opened in your browser, filled in. Drag " + s.ZipName() +
			" (selected in your Downloads folder) into the issue's text box to attach it, describe what happened, " +
			"then submit. You need a GitHub account.")
	})
	report.Importance = widget.HighImportance
	open := widget.NewButton("Open folder", func() {
		if s := cur(); s != nil {
			_ = revealFile(filepath.Join(s.Dir, "state.json"))
		}
	})
	refresh := widget.NewButton("Refresh", func() { u.refreshSnapshots() })
	u.snapBtns = []*widget.Button{del, save, report, open}
	u.snapList.OnSelected = func(i widget.ListItemID) {
		u.snapSel = i
		u.showSnapshot()
	}
	u.refreshSnapshots()
	// the buttons on top, the picture, then the details (scrolled)
	right := container.NewBorder(container.NewHBox(report, save, open, del), u.snapStatus, nil, nil,
		container.NewVSplit(u.snapImage, container.NewVScroll(u.snapInfo)))
	empty := widget.NewLabel("Snapshots appear here: press Print Screen in the game " +
		"(in VR: hold the centring button for a second).")
	empty.Wrapping = fyne.TextWrapWord
	left := container.NewBorder(nil, container.NewVBox(refresh, empty), nil, nil, u.snapList)
	split := container.NewHSplit(left, container.NewPadded(right))
	split.Offset = 0.42
	return split
}

func (u *UI) refreshSnapshots() {
	if u.snapList == nil {
		return
	}
	u.snaps = ListSnapshots(u.layout.Snapshots())
	if u.snapSel >= len(u.snaps) {
		u.snapSel = -1
	}
	u.snapList.Refresh()
	u.showSnapshot()
}

func (u *UI) showSnapshot() {
	var s *Snapshot
	if u.snapSel >= 0 && u.snapSel < len(u.snaps) {
		s = &u.snaps[u.snapSel]
	}
	for _, b := range u.snapBtns {
		if s == nil {
			b.Disable()
		} else {
			b.Enable()
		}
	}
	if s == nil {
		u.snapImage.File = ""
		u.snapImage.Resource = nil
		u.snapImage.Refresh()
		u.snapInfo.SetText("")
		return
	}
	u.snapImage.File = s.Thumbnail()
	u.snapImage.Refresh()
	var lines []string
	add := func(k, key string) {
		if v := s.str(key); v != "" {
			lines = append(lines, k+": "+v)
		}
	}
	add("Program", "program")
	add("Version", "version")
	add("Taken with", "trigger")
	add("Mission", "objective")
	add("Turn", "game_turn")
	add("GPU", "gpu")
	add("Headset", "xr_system")
	if c := s.str("exit_code"); c != "" {
		lines = append(lines, "Exit code: "+c)
	}
	files, _ := os.ReadDir(s.Dir)
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
	}
	lines = append(lines, "Files: "+strings.Join(names, ", "))
	u.snapInfo.SetText(strings.Join(lines, "\n"))
}

/******************************************************************************/

func (u *UI) filesTab() fyne.CanvasObject {
	u.filesInfo = widget.NewLabel("")
	u.filesInfo.Wrapping = fyne.TextWrapWord
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	bar := widget.NewProgressBar()
	bar.Hide()
	reinstall := widget.NewButton("Reinstall from the original game...", func() {
		dialog.ShowConfirm("Reinstall", "Copy the original game's files again (your saved games are kept)?",
			func(yes bool) {
				if yes {
					u.showSetup()
				}
			}, u.win)
	})
	var hdBtn *widget.Button
	hdBtn = widget.NewButton("Install HD models", func() {
		if u.layout.HDVersion() != "" {
			dialog.ShowConfirm("HD models", "Remove the HD models? (the upgraded look needs them)", func(yes bool) {
				if yes {
					_ = os.RemoveAll(u.layout.HD())
					if u.cfg.Look == "upgraded" {
						u.cfg.Look = "classic"
						u.saveConfig()
					}
					u.refreshFiles()
					u.refreshLook()
				}
			}, u.win)
			return
		}
		hdBtn.Disable()
		bar.Show()
		go func() {
			ctx := context.Background()
			rel, man, err := LatestRelease(ctx)
			if err == nil {
				err = InstallHD(ctx, u.layout, rel, man, func(step string, f float64) {
					fyne.Do(func() {
						status.SetText(step)
						if f >= 0 {
							bar.SetValue(f)
						}
					})
				})
			}
			fyne.Do(func() {
				hdBtn.Enable()
				bar.Hide()
				if err != nil {
					status.SetText("")
					dialog.ShowError(err, u.win)
				}
				u.refreshFiles()
				u.refreshLook()
			})
		}()
	})
	openRoot := widget.NewButton("Open install folder", func() {
		_ = revealFile(filepath.Join(u.layout.Root, "current.txt"))
	})
	u.filesHD = hdBtn
	u.refreshFiles()
	return container.NewPadded(container.NewVBox(u.filesInfo, widget.NewSeparator(),
		container.NewHBox(reinstall, hdBtn, openRoot), bar, status))
}

func (u *UI) refreshFiles() {
	if u.filesInfo == nil {
		return
	}
	l := u.layout
	hd := l.HDVersion()
	if hd == "" {
		hd = "not installed"
	}
	u.filesInfo.SetText(fmt.Sprintf(
		"Original game: %s\nLanguage: %s\nGame data: %s\nGame version: %s\nHD models: %s\nSnapshots: %s",
		orNone(u.cfg.Source), LanguageName(u.cfg.Language), l.GameData(), orNone(l.CurrentVersion()), hd,
		l.Snapshots()))
	if u.filesHD != nil {
		if l.HDVersion() != "" {
			u.filesHD.SetText("Remove HD models")
		} else {
			u.filesHD.SetText("Install HD models")
		}
	}
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

/******************************************************************************/
// About and updates.

func (u *UI) aboutTab() fyne.CanvasObject {
	u.aboutInfo = widget.NewLabel("")
	u.updateState = widget.NewLabel("")
	u.updateState.Wrapping = fyne.TextWrapWord
	u.updateBox = container.NewVBox()
	check := widget.NewButton("Check for updates", func() { u.checkUpdates(true) })
	site := widget.NewButton("Project page", func() { u.openURL("https://github.com/" + Repo) })
	u.refreshAbout()
	return container.NewPadded(container.NewVBox(u.aboutInfo, container.NewHBox(check, site), u.updateState,
		u.updateBox))
}

func (u *UI) refreshAbout() {
	if u.aboutInfo == nil {
		return
	}
	others := []string{}
	for _, v := range InstalledVersions(u.layout) {
		if v != u.layout.CurrentVersion() {
			others = append(others, v)
		}
	}
	u.aboutInfo.SetText(fmt.Sprintf("Syndicate Wars VR launcher %s (%s)\nGame %s\nOther versions kept: %s",
		Version, Platform(), orNone(u.layout.CurrentVersion()), orNone(strings.Join(others, ", "))))
	u.updateBox.RemoveAll()
	for _, v := range others {
		v := v
		u.updateBox.Add(widget.NewButton("Go back to version "+v, func() {
			if err := u.layout.SetCurrentVersion(v); err != nil {
				u.showError(err)
				return
			}
			_ = applyVersionData(u.layout.VersionDir(v), u.layout.GameData())
			u.refreshAbout()
		}))
	}
}

// maybeCheckUpdates: once a day at start.
func (u *UI) maybeCheckUpdates() {
	if time.Since(time.Unix(u.cfg.LastUpdateCheck, 0)) < 24*time.Hour {
		return
	}
	u.checkUpdates(false)
}

func (u *UI) checkUpdates(asked bool) {
	if u.updateState != nil {
		u.updateState.SetText("Checking...")
	}
	go func() {
		rel, man, err := LatestRelease(context.Background())
		fyne.Do(func() {
			u.cfg.LastUpdateCheck = time.Now().Unix()
			u.saveConfig()
			if err != nil {
				u.updateState.SetText("Cannot check for updates: " + err.Error())
				return
			}
			cur := u.layout.CurrentVersion()
			// a newer game, or a newer launcher (a released one: not dev)
			newer := CompareVersions(man.Version, cur) > 0 ||
				(Version != "dev" && CompareVersions(man.Version, Version) > 0)
			if !newer {
				u.updateState.SetText("Up to date (latest: " + man.Version + ").")
				return
			}
			u.updateState.SetText("Version " + man.Version + " is available.")
			if !asked && man.Version == u.cfg.SkippedVersion {
				return
			}
			u.offerUpdate(rel, man)
		})
	}()
}

func (u *UI) offerUpdate(rel *Release, man *Manifest) {
	notes := widget.NewRichTextFromMarkdown(rel.Body)
	notes.Wrapping = fyne.TextWrapWord
	scroll := container.NewVScroll(notes)
	scroll.SetMinSize(fyne.NewSize(520, 260))
	content := container.NewBorder(widget.NewLabel("Version "+man.Version+" is available. What's new:"), nil, nil, nil,
		scroll)
	d := dialog.NewCustomConfirm("Update available", "Update now", "Later", content, func(yes bool) {
		if yes {
			u.update(rel, man)
		}
	}, u.win)
	d.Show()
}

// update installs a release: the game (and the HD models if they
// changed), then the launcher itself (which restarts).
func (u *UI) update(rel *Release, man *Manifest) {
	bar := widget.NewProgressBar()
	label := widget.NewLabel("")
	prog := dialog.NewCustomWithoutButtons("Updating", container.NewVBox(label, bar), u.win)
	prog.Show()
	report := func(step string, f float64) {
		fyne.Do(func() {
			label.SetText(step)
			if f >= 0 {
				bar.SetValue(f)
			}
		})
	}
	go func() {
		ctx := context.Background()
		l := u.layout
		var err error
		if CompareVersions(man.Version, l.CurrentVersion()) > 0 || l.CurrentVersion() == "local" {
			err = InstallGameVersion(ctx, l, rel, man, report)
		}
		if err == nil && man.HD != nil && l.HDVersion() != "" && l.HDVersion() != man.HD.Version {
			err = InstallHD(ctx, l, rel, man, report)
		}
		if err == nil && CompareVersions(man.Version, Version) > 0 && Version != "dev" {
			if _, ok := man.Launcher[Platform()]; ok {
				err = SelfUpdate(ctx, l, rel, man, report) // restarts on success
			}
		}
		fyne.Do(func() {
			prog.Hide()
			if err != nil {
				dialog.ShowError(err, u.win)
			} else {
				u.updateState.SetText("Updated to " + man.Version + ".")
			}
			u.refreshAbout()
			u.refreshFiles()
		})
	}()
}

// runtimeName names an OpenXR runtime from its manifest's path.
func runtimeName(manifest string) string {
	m := strings.ToLower(manifest)
	switch {
	case strings.Contains(m, "steamxr"):
		return "SteamVR"
	case strings.Contains(m, "oculus") || strings.Contains(m, "meta"):
		return "Meta Quest Link"
	case strings.Contains(m, "mixedreality"):
		return "Windows Mixed Reality"
	case strings.Contains(m, "virtualdesktop"):
		return "Virtual Desktop"
	case strings.Contains(m, "pico"):
		return "PICO Connect"
	default:
		return filepath.Base(manifest)
	}
}
