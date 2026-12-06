package main

import (
	"context"
	"fmt"
	"image/color"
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

// UI is the launcher's window: one page, as the Privateer 2 VR launcher's:
// the banner, then Play, the game's files and updates, bug reports.
type UI struct {
	app    fyne.App
	win    fyne.Window
	cfg    Config
	layout Layout

	scroll  *container.Scroll
	running *Run

	continued bool // the update after a launcher-first self-update is under way

	// Play
	vrTile, flatTile *tile
	playStatus       *widget.Label
	lookRadio        *widget.RadioGroup
	lookNote         *widget.Label
	showingLook      bool // the radio is being set from the settings: not a choice

	// The game: versions, updates, HD models
	gameBox   *fyne.Container
	latestRel *Release
	latestMan *Manifest
	latestErr error
	checking  bool
	jobBar    *widget.ProgressBar
	jobLabel  *widget.Label
	jobBusy   bool

	// Bug reports
	reportCard fyne.CanvasObject
	reportsBox *fyne.Container
	reportSig  string
	snaps      []Snapshot
	picked     string // the chosen snapshot's folder
	pickedInfo *widget.Label
	reportMsg  *fyne.Container
	reportBtn  *widget.Button
	saveBtn    *widget.Button
	filesBtn   *widget.Button
	clearBtn   *widget.Button

	localBuild string // --local-build: a build folder installed as version "local"
}

func NewUI(a fyne.App, cfg Config) *UI {
	u := &UI{app: a, cfg: cfg, layout: Layout{Root: cfg.Root}}
	a.Settings().SetTheme(launcherTheme{})
	a.SetIcon(resIcon)
	u.win = a.NewWindow("Syndicate Wars")
	u.win.SetIcon(resIcon)
	u.win.Resize(fyne.NewSize(900, 820))
	SetLogRoot(cfg.Root)
	a.Lifecycle().SetOnEnteredForeground(func() {
		// back from the game or the browser: new snapshots, a changed install
		if u.reportsBox != nil {
			u.refreshReports(false)
		}
	})
	return u
}

func (u *UI) Run() {
	logStart()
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
	logf("error: %v", err)
	fyne.Do(func() { dialog.ShowError(err, u.win) })
}

func (u *UI) openURL(s string) {
	p, err := url.Parse(s)
	if err == nil {
		_ = u.app.OpenURL(p)
	}
}

// openFile opens a file with its program (the launcher's log: a text editor).
func (u *UI) openFile(path string) {
	_ = u.app.OpenURL(&url.URL{Scheme: "file", Path: filepath.ToSlash(path)})
}

// page shows the banner, the cards and the footer in the window.
func (u *UI) page(cards ...fyne.CanvasObject) {
	hero := canvas.NewImageFromImage(heroImage())
	hero.FillMode = canvas.ImageFillCover
	hero.SetMinSize(fyne.NewSize(600, 260))
	fade := canvas.NewVerticalGradient(color.NRGBA{0x0b, 0x10, 0x18, 0}, colBG)
	fade.SetMinSize(fyne.NewSize(0, 40))
	head := container.NewStack(hero, container.NewBorder(nil, fade, nil, nil))
	col := container.NewVBox(cards...)
	col.Add(u.footer())
	body := container.New(layout.NewCustomPaddedLayout(6, 24, 22, 22), col)
	u.scroll = container.NewVScroll(container.NewVBox(head, body))
	u.win.SetContent(u.scroll)
}

func (u *UI) footer() fyne.CanvasObject {
	link := func(text string, f func()) *widget.Button {
		b := widget.NewButton(text, f)
		b.Importance = widget.LowImportance
		return b
	}
	readme := link("See the guide", func() { u.openURL("https://github.com/" + Repo + "/blob/main/docs/launcher.md") })
	report := link("Report a bug", func() {
		if u.reportCard != nil {
			u.scroll.ScrollToOffset(fyne.NewPos(0, u.reportCard.Position().Y+260))
		} else {
			u.openURL(blankIssueURL())
		}
	})
	logBtn := link("Launcher log", func() {
		if p := LauncherLogPath(); p != "" {
			u.openFile(p)
		}
	})
	repo := widget.NewHyperlink("github.com/"+Repo, &url.URL{Scheme: "https", Host: "github.com", Path: "/" + Repo})
	center := func(o ...fyne.CanvasObject) fyne.CanvasObject { return container.NewCenter(container.NewHBox(o...)) }
	ver := widget.NewLabel("Syndicate Wars launcher " + Version)
	ver.Importance = widget.LowImportance
	legal := widget.NewLabel("Fan-made. Syndicate Wars is a trademark of Electronic Arts; you need your own copy of the game (GOG or CD).")
	legal.Importance = widget.LowImportance
	legal.Wrapping = fyne.TextWrapWord
	legal.Alignment = fyne.TextAlignCenter
	return container.NewVBox(
		center(widget.NewLabel("Need help?"), readme, widget.NewLabel("·"), report),
		center(ver, widget.NewLabel("·"), logBtn),
		center(repo),
		legal,
	)
}

/******************************************************************************/
// Setup: the original game, the language, the install folder.

func (u *UI) showSetup() {
	intro := widget.NewLabel("The game needs the files of the original Syndicate Wars (GOG, or the DOS CD). " +
		"They are copied into the launcher's folder; the original install is not changed.")
	intro.Wrapping = fyne.TextWrapWord
	intro.Importance = widget.LowImportance

	var sources []*Source
	srcRadio := widget.NewRadioGroup(nil, nil)
	srcInfo := widget.NewLabel("Looking for Syndicate Wars on this computer...")
	srcInfo.Wrapping = fyne.TextWrapWord
	srcInfo.Importance = widget.LowImportance
	langSel := widget.NewSelect(nil, nil)
	music := widget.NewCheck("Music (converted from the CD's audio tracks)", nil)
	music.SetChecked(true)
	hd := widget.NewCheck("Download the HD models (the upgraded look, about 200 MB; can be added later)", nil)
	hd.SetChecked(true) // the upgraded look is the default
	rootLabel := widget.NewLabel(u.cfg.Root)
	rootLabel.Truncation = fyne.TextTruncateEllipsis
	progress := widget.NewProgressBar()
	progress.Hide()
	busy := widget.NewProgressBarInfinite()
	busy.Hide()
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	step1 := container.NewStack(heading("Original game", "1", false))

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
		step1.Objects = []fyne.CanvasObject{heading("Original game", "1", true)}
		step1.Refresh()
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
				logf("original game found: %s", s)
				addSource(s)
			}
			if len(found) == 0 {
				logf("original game not found")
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
			SetLogRoot(u.cfg.Root)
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
		logf("install from %s (%s), language %s, music %v, HD %v", src.Dir, src.Kind, lang, withMusic, withHD)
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
						logf("install cancelled")
						status.SetText("Cancelled.")
						return
					}
					status.SetText("")
					u.showError(err)
					return
				}
				logf("installed: game %s, HD %s", u.layout.CurrentVersion(), orNone(u.layout.HDVersion()))
				if len(notes) > 0 {
					dialog.ShowInformation("Installed", strings.Join(notes, "\n\n"), u.win)
				}
				u.showMain()
			})
		}()
	})
	install.Importance = widget.HighImportance

	findCard := card(container.NewVBox(
		step1, intro, srcRadio, container.NewHBox(choose), srcInfo,
	), colCard, colCardEdge)
	installCard := card(container.NewVBox(
		heading("Install", "2", false),
		container.New(layout.NewFormLayout(), widget.NewLabel("Language"), langSel,
			widget.NewLabel("Install folder"), container.NewBorder(nil, nil, nil, changeRoot, rootLabel)),
		music, hd,
		container.NewHBox(install, cancelBtn), progress, busy, status,
	), colCard, colCardEdge)
	u.reportCard = nil
	u.page(findCard, installCard)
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
			if man.LauncherTooOld() {
				// the new launcher restarts on the install page
				return nil, UpdateLauncherFirst(ctx, l, rel, man, p)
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
			notes = append(notes, "HD models not installed: "+err.Error()+" (add them later under Game)")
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
// The main page.

func (u *UI) showMain() {
	play := u.playCard()
	game := u.gameCard()
	u.reportCard = u.reportsCard()
	u.page(play, game, u.reportCard)
	u.refreshReports(true)
	u.checkUpdates(false)
}

// tile is a big play button: a title and a line under it.
type tile struct {
	btn        *widget.Button
	title, sub *canvas.Text
	on         color.Color
	obj        fyne.CanvasObject
}

func newTile(title, sub string, imp widget.Importance, on color.Color, tap func()) *tile {
	t := &tile{on: on}
	t.btn = widget.NewButton("", tap)
	t.btn.Importance = imp
	t.title = canvas.NewText(title, on)
	t.title.TextSize = 20
	t.title.TextStyle = fyne.TextStyle{Bold: true}
	t.title.Alignment = fyne.TextAlignCenter
	t.sub = canvas.NewText(sub, on)
	t.sub.TextSize = 12.5
	t.sub.Alignment = fyne.TextAlignCenter
	text := container.NewVBox(layout.NewSpacer(), t.title, t.sub, layout.NewSpacer())
	t.obj = container.NewStack(t.btn, text)
	return t
}

func (t *tile) set(enabled bool, sub string) {
	if enabled {
		t.btn.Enable()
		t.title.Color, t.sub.Color = t.on, t.on
	} else {
		t.btn.Disable()
		t.title.Color, t.sub.Color = colMuted, colMuted
	}
	t.sub.Text = sub
	t.title.Refresh()
	t.sub.Refresh()
}

func (u *UI) vrNote() (bool, string) {
	ok, why := VRAvailable()
	if !ok {
		return false, why
	}
	return true, "with " + runtimeName(why)
}

func (u *UI) playCard() fyne.CanvasObject {
	u.vrTile = newTile("Play in VR", "", widget.SuccessImportance, colOnCyan, func() { u.play(ModeVR) })
	u.flatTile = newTile("Play on the PC", "flat, in a window: the classic or the HD look",
		widget.HighImportance, colOnAccent, func() { u.play(ModeFlat) })
	u.refreshPlay()
	u.lookRadio = widget.NewRadioGroup([]string{"Upgraded look (HD models)", "Classic look"}, func(s string) {
		if u.showingLook || s == "" {
			return
		}
		if strings.HasPrefix(s, "Upgraded") {
			u.cfg.Look = "upgraded"
		} else {
			u.cfg.Look = "classic"
		}
		u.saveConfig()
	})
	u.lookRadio.Horizontal = true
	u.lookRadio.Required = true
	u.lookNote = widget.NewLabel("")
	u.lookNote.Importance = widget.WarningImportance
	u.lookNote.Wrapping = fyne.TextWrapWord
	u.refreshLook()
	extra := widget.NewEntry()
	extra.SetPlaceHolder("e.g. --mission 0,1 (see docs/vr-viewer-options.md)")
	extra.SetText(u.cfg.ExtraArgs)
	extra.OnChanged = func(s string) { u.cfg.ExtraArgs = s; u.saveConfig() }
	adv := widget.NewAccordion(widget.NewAccordionItem("Extra options for the game", extra))
	u.playStatus = widget.NewLabel("")
	u.playStatus.Wrapping = fyne.TextWrapWord
	u.playStatus.Hide()
	tips := widget.NewLabel("F7 switches between the classic and the upgraded look.  " +
		"Print Screen saves a snapshot for a bug report (in VR: hold the left grip for a second; Touch: the left menu button).")
	tips.Wrapping = fyne.TextWrapWord
	tips.Importance = widget.LowImportance
	tiles := container.New(&tileRow{h: 86}, u.vrTile.obj, u.flatTile.obj)
	return card(container.NewVBox(
		heading("Play", "", false),
		tiles,
		u.playStatus,
		container.NewHBox(widget.NewLabel("Starting look"), u.lookRadio),
		u.lookNote,
		adv,
		tips,
	), colPlayCard, colPlayEdge)
}

// tileRow lays two tiles side by side, h high.
type tileRow struct{ h float32 }

func (r *tileRow) MinSize(objs []fyne.CanvasObject) fyne.Size {
	w := float32(0)
	for _, o := range objs {
		w += o.MinSize().Width
	}
	return fyne.NewSize(w+12, r.h)
}

func (r *tileRow) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	n := float32(len(objs))
	w := (size.Width - 12*(n-1)) / n
	for i, o := range objs {
		o.Move(fyne.NewPos(float32(i)*(w+12), 0))
		o.Resize(fyne.NewSize(w, size.Height))
	}
}

func (u *UI) refreshPlay() {
	if u.vrTile == nil {
		return
	}
	busy := u.running != nil || u.jobBusy
	ok, note := u.vrNote()
	u.vrTile.set(ok && !busy, note)
	u.flatTile.set(!busy, "flat, in a window: the classic or the HD look")
}

func (u *UI) refreshLook() {
	if u.lookRadio == nil {
		return
	}
	// the choice shown is the setting's (upgraded unless classic was
	// chosen), with or without the HD models
	u.showingLook = true
	if u.cfg.Look == "classic" {
		u.lookRadio.SetSelected("Classic look")
	} else {
		u.lookRadio.SetSelected("Upgraded look (HD models)")
	}
	u.showingLook = false
	noHD := u.layout.HDVersion() == ""
	if noHD && u.cfg.Look != "classic" {
		u.lookNote.SetText("The upgraded look needs the HD models: install them under Game. " +
			"Until then the game starts in the classic look.")
		u.lookNote.Show()
	} else {
		u.lookNote.Hide()
	}
}

func (u *UI) setPlayStatus(s string) {
	if u.playStatus == nil {
		return
	}
	u.playStatus.SetText(s)
	u.playStatus.Hidden = s == ""
	u.playStatus.Refresh()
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
	u.refreshPlay()
	if mode == ModeVR {
		u.setPlayStatus("Playing in VR... Put on your headset.")
	} else {
		u.setPlayStatus("Playing on the PC...")
	}
	go func() {
		code := r.Wait()
		fyne.Do(func() {
			u.running = nil
			u.refreshPlay()
			u.setPlayStatus("")
			u.refreshReports(true)
			n := 0
			for _, s := range u.snaps {
				if s.Session != "" && filepath.Join(u.layout.Snapshots(), s.Session) == r.SnapDir {
					n++
				}
			}
			if n > 0 {
				u.setPlayStatus(fmt.Sprintf("%d snapshot(s) saved in that game: see Report a bug below.", n))
			}
			if code == 0 {
				return
			}
			dialog.ShowConfirm("The game stopped with an error",
				fmt.Sprintf("The game ended with error code %d.\nMake a bug report from its logs?", code),
				func(yes bool) {
					if !yes {
						return
					}
					dir, err := CrashSnapshot(u.layout, r, code)
					if err != nil {
						u.showError(err)
						return
					}
					u.picked = dir
					u.refreshReports(true)
					u.scroll.ScrollToOffset(fyne.NewPos(0, u.reportCard.Position().Y+260))
				}, u.win)
		})
	}()
}

/******************************************************************************/
// The game: its version, updates, the HD models, the original files.

func (u *UI) gameCard() fyne.CanvasObject {
	u.gameBox = container.NewVBox()
	u.jobBar = widget.NewProgressBar()
	u.jobBar.Hide()
	u.jobLabel = widget.NewLabel("")
	u.jobLabel.Wrapping = fyne.TextWrapWord
	u.jobLabel.Hide()
	u.refreshGame()
	return card(container.NewVBox(heading("Game", "", false), u.gameBox, u.jobBar, u.jobLabel), colCard, colCardEdge)
}

func (u *UI) refreshGame() {
	if u.gameBox == nil {
		return
	}
	l := u.layout
	cur := l.CurrentVersion()
	newer := u.latestMan != nil && (CompareVersions(u.latestMan.Version, cur) > 0 || cur == "local" ||
		(Version != "dev" && CompareVersions(u.latestMan.Version, Version) > 0))

	label := func(s string) *widget.Label {
		w := widget.NewLabel(s)
		w.Importance = widget.LowImportance
		return w
	}
	row := func(objs ...fyne.CanvasObject) fyne.CanvasObject { return container.NewHBox(objs...) }

	installed := []fyne.CanvasObject{widget.NewLabelWithStyle("version "+orNone(cur), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})}
	switch {
	case cur == "":
		installed = []fyne.CanvasObject{container.NewCenter(badge("Not installed", "none"))}
	case newer:
		installed = append(installed, container.NewCenter(badge("Update available", "update")))
	case u.latestMan != nil && cur != "local":
		installed = append(installed, container.NewCenter(badge("Up to date", "ok")))
	case cur == "local":
		installed = append(installed, container.NewCenter(badge("Local build", "warn")))
	}
	var latest fyne.CanvasObject
	switch {
	case u.checking:
		latest = row(label("checking GitHub..."))
	case u.latestErr != nil:
		retry := widget.NewButton("Retry", func() { u.checkUpdates(true) })
		retry.Importance = widget.LowImportance
		e := widget.NewLabel(shortErr(u.latestErr))
		e.Importance = widget.DangerImportance
		e.Truncation = fyne.TextTruncateEllipsis
		latest = container.NewBorder(nil, nil, nil, retry, e)
	case u.latestMan != nil:
		date := ""
		if u.latestRel != nil && len(u.latestRel.Published) >= 10 {
			date = u.latestRel.Published[:10]
		}
		latest = row(widget.NewLabelWithStyle(u.latestMan.Version, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), label(date))
	default:
		latest = label("not checked")
	}
	hdv := l.HDVersion()
	var hd fyne.CanvasObject = row(container.NewCenter(badge("Not installed", "none")))
	if hdv != "" {
		hd = row(widget.NewLabel("version "+hdv), container.NewCenter(badge("Installed", "ok")))
	}
	src := "none"
	if u.cfg.Source != "" {
		src = u.cfg.Source + " (" + LanguageName(u.cfg.Language) + ")"
	}
	srcL := widget.NewLabel(src)
	srcL.Truncation = fyne.TextTruncateEllipsis
	grid := container.New(layout.NewFormLayout(),
		label("Installed"), row(installed...),
		label("Latest release"), latest,
		label("HD models"), hd,
		label("Original game"), srcL,
	)

	var actions []fyne.CanvasObject
	if newer {
		b := widget.NewButton("Update to "+u.latestMan.Version, func() { u.update(u.latestRel, u.latestMan) })
		b.Importance = widget.HighImportance
		actions = append(actions, b)
	} else {
		actions = append(actions, widget.NewButton("Check for updates", func() { u.checkUpdates(true) }))
	}
	hdBtn := widget.NewButton("Install HD models", u.installHD)
	if hdv != "" {
		hdBtn.SetText("Remove HD models")
	}
	actions = append(actions, hdBtn,
		widget.NewButton("Reinstall game files...", func() {
			dialog.ShowConfirm("Reinstall", "Copy the original game's files again (your saved games are kept)?",
				func(yes bool) {
					if yes {
						u.showSetup()
					}
				}, u.win)
		}),
		widget.NewButton("Open install folder", func() { _ = revealFile(filepath.Join(l.Root, "current.txt")) }),
	)
	for _, b := range actions {
		if bb, ok := b.(*widget.Button); ok && (u.jobBusy || u.running != nil) {
			bb.Disable()
		}
	}
	objs := []fyne.CanvasObject{grid, container.NewHBox(actions...)}

	if newer && u.latestRel != nil && strings.TrimSpace(u.latestRel.Body) != "" {
		notes := widget.NewRichTextFromMarkdown(u.latestRel.Body)
		notes.Wrapping = fyne.TextWrapWord
		objs = append(objs, widget.NewAccordion(widget.NewAccordionItem("What's new in "+u.latestMan.Version, notes)))
	}
	var back []fyne.CanvasObject
	for _, v := range InstalledVersions(l) {
		if v == cur {
			continue
		}
		v := v
		b := widget.NewButton("Go back to version "+v, func() {
			if err := u.layout.SetCurrentVersion(v); err != nil {
				u.showError(err)
				return
			}
			_ = applyVersionData(u.layout.VersionDir(v), u.layout.GameData())
			logf("went back to version %s", v)
			u.refreshGame()
		})
		b.Importance = widget.LowImportance
		back = append(back, b)
	}
	if len(back) > 0 {
		objs = append(objs, container.NewHBox(append([]fyne.CanvasObject{label("Kept:")}, back...)...))
	}
	u.gameBox.Objects = objs
	u.gameBox.Refresh()
	u.relayout()
}

// relayout sizes the page again after a part of it changed.
func (u *UI) relayout() {
	if u.scroll != nil {
		u.scroll.Content.Refresh()
		u.scroll.Refresh()
	}
}

// sizeText is a size for people: "820 KB", "12.3 MB".
func sizeText(n int64) string {
	if n < 1e6 {
		return fmt.Sprintf("%d KB", (n+999)/1000)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/1e6)
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 120 {
		s = s[:120] + "..."
	}
	return s
}

// job shows a running task's progress under the Game card.
func (u *UI) job(step string, f float64) {
	fyne.Do(func() {
		u.jobLabel.SetText(step)
		u.jobLabel.Show()
		if f >= 0 {
			u.jobBar.Show()
			u.jobBar.SetValue(f)
		}
	})
}

func (u *UI) jobDone() {
	u.jobBusy = false
	u.jobBar.Hide()
	u.jobLabel.Hide()
	u.refreshPlay()
	u.refreshGame()
	u.refreshLook()
}

func (u *UI) installHD() {
	if u.layout.HDVersion() != "" {
		dialog.ShowConfirm("HD models", "Remove the HD models? (the upgraded look needs them)", func(yes bool) {
			if yes {
				_ = os.RemoveAll(u.layout.HD())
				logf("HD models removed")
				u.refreshGame()
				u.refreshLook()
			}
		}, u.win)
		return
	}
	u.jobBusy = true
	u.refreshPlay()
	u.refreshGame()
	go func() {
		ctx := context.Background()
		rel, man, err := u.latestRel, u.latestMan, error(nil)
		if man == nil {
			rel, man, err = LatestRelease(ctx)
		}
		if err == nil {
			err = InstallHD(ctx, u.layout, rel, man, u.job)
		}
		fyne.Do(func() {
			u.jobDone()
			if err != nil {
				u.showError(err)
			} else {
				logf("HD models %s installed", u.layout.HDVersion())
			}
		})
	}()
}

// checkUpdates asks GitHub for the latest release. The update is offered
// in a window at most once a day unless asked (or skipped).
func (u *UI) checkUpdates(asked bool) {
	if u.checking {
		return
	}
	u.checking = true
	u.refreshGame()
	go func() {
		rel, man, err := LatestRelease(context.Background())
		fyne.Do(func() {
			u.checking = false
			u.latestRel, u.latestMan, u.latestErr = rel, man, err
			if err != nil {
				u.latestRel, u.latestMan = nil, nil
				logf("update check: %v", err)
			}
			u.refreshGame()
			if err != nil {
				return
			}
			cur := u.layout.CurrentVersion()
			newer := CompareVersions(man.Version, cur) > 0 ||
				(Version != "dev" && CompareVersions(man.Version, Version) > 0)
			if ContinueUpdate && !u.continued && newer {
				// the update the player accepted, after replacing the
				// launcher: once, without asking again
				u.continued = true
				u.update(rel, man)
				return
			}
			daily := time.Since(time.Unix(u.cfg.LastUpdateCheck, 0)) >= 24*time.Hour
			if !newer || !asked && (!daily || man.Version == u.cfg.SkippedVersion) {
				return
			}
			u.cfg.LastUpdateCheck = time.Now().Unix()
			u.saveConfig()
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
		} else {
			u.cfg.SkippedVersion = man.Version
			u.saveConfig()
		}
	}, u.win)
	d.Show()
}

// update installs a release: the game (and the HD models if they
// changed), then the launcher itself (which restarts).
func (u *UI) update(rel *Release, man *Manifest) {
	if rel == nil || man == nil || u.running != nil {
		return
	}
	u.jobBusy = true
	u.refreshPlay()
	u.refreshGame()
	logf("updating to %s", man.Version)
	go func() {
		ctx := context.Background()
		l := u.layout
		var err error
		if man.LauncherTooOld() {
			// the new launcher restarts and carries on (--continue-update)
			err = UpdateLauncherFirst(ctx, l, rel, man, u.job)
		}
		if err == nil && (CompareVersions(man.Version, l.CurrentVersion()) > 0 || l.CurrentVersion() == "local") {
			err = InstallGameVersion(ctx, l, rel, man, u.job)
		}
		if err == nil && man.HD != nil && l.HDVersion() != "" && l.HDVersion() != man.HD.Version {
			err = InstallHD(ctx, l, rel, man, u.job)
		}
		if err == nil && CompareVersions(man.Version, Version) > 0 && Version != "dev" {
			if _, ok := man.Launcher[Platform()]; ok {
				logf("replacing the launcher with %s", man.Version)
				err = SelfUpdate(ctx, l, rel, man, u.job) // restarts on success
			}
		}
		fyne.Do(func() {
			u.jobDone()
			if err != nil {
				u.showError(err)
			} else {
				logf("updated to %s", man.Version)
			}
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

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

/******************************************************************************/
// Bug reports: the snapshots, by game; a zip and a GitHub issue.

func (u *UI) reportsCard() fyne.CanvasObject {
	help := widget.NewLabel("When something goes wrong in the game, press Print Screen while it is on screen " +
		"(in VR: hold the left grip for a second; Touch: the left menu button). The game saves a snapshot: the pictures of the " +
		"screen and both eyes, the game's state and its log. Pick it below, then Report on GitHub: the zip is " +
		"saved in your Downloads folder and a new issue opens, already filled in; drag the zip into it and " +
		"describe what happened.")
	help.Wrapping = fyne.TextWrapWord
	help.Importance = widget.LowImportance
	u.reportsBox = container.NewVBox()
	u.pickedInfo = widget.NewLabel("")
	u.pickedInfo.Wrapping = fyne.TextWrapWord
	u.reportMsg = container.NewVBox()
	u.reportBtn = widget.NewButton("Report on GitHub", u.reportOnGitHub)
	u.reportBtn.Importance = widget.HighImportance
	u.saveBtn = widget.NewButton("Save bug report (.zip)", func() { u.saveReport(false) })
	u.filesBtn = widget.NewButton("Show files", func() {
		if s := u.pickedSnap(); s != nil {
			_ = revealFile(filepath.Join(s.Dir, "state.json"))
		}
	})
	refresh := widget.NewButton("Refresh", func() { u.refreshReports(true) })
	refresh.Importance = widget.LowImportance
	u.clearBtn = widget.NewButton("Delete all snapshots...", func() {
		dialog.ShowConfirm("Delete all snapshots",
			"This deletes every saved snapshot. Bug report zips already saved in Downloads are kept.",
			func(yes bool) {
				if !yes {
					return
				}
				if err := DeleteAllSnapshots(u.layout.Snapshots()); err != nil {
					u.showError(err)
				}
				logf("all snapshots deleted")
				u.picked = ""
				u.reportMsg.RemoveAll()
				u.refreshReports(true)
			}, u.win)
	})
	u.clearBtn.Importance = widget.LowImportance
	return card(container.NewVBox(
		heading("Report a bug", "", false),
		help,
		u.reportsBox,
		u.pickedInfo,
		container.NewHBox(u.reportBtn, u.saveBtn, u.filesBtn, layout.NewSpacer(), refresh, u.clearBtn),
		u.reportMsg,
	), colCard, colCardEdge)
}

func (u *UI) pickedSnap() *Snapshot {
	for i := range u.snaps {
		if u.snaps[i].Dir == u.picked {
			return &u.snaps[i]
		}
	}
	return nil
}

// refreshReports lists the snapshots again; the grid is rebuilt only when
// they changed (or when forced).
func (u *UI) refreshReports(force bool) {
	if u.reportsBox == nil {
		return
	}
	snaps := ListSnapshots(u.layout.Snapshots())
	var sig strings.Builder
	for _, s := range snaps {
		fmt.Fprintf(&sig, "%s|%d|%d;", s.Dir, s.Size, s.Files)
	}
	if !force && sig.String() == u.reportSig {
		return
	}
	u.reportSig = sig.String()
	u.snaps = snaps
	if u.pickedSnap() == nil {
		u.picked = ""
		if len(snaps) > 0 {
			u.picked = snaps[0].Dir // the newest, as the likeliest
		}
	}
	u.reportsBox.RemoveAll()
	if len(snaps) == 0 {
		u.reportsBox.Add(message(widget.NewLabel("No snapshots yet. In the game, press Print Screen when the "+
			"problem is on screen (in VR: hold the left grip), then come back here."), "warn"))
	}
	for _, g := range GroupSessions(snaps) {
		h := canvas.NewText(g.Label(), colMuted)
		h.TextStyle = fyne.TextStyle{Bold: true}
		h.TextSize = 13.5
		var cards []fyne.CanvasObject
		for _, s := range g.Snaps {
			cards = append(cards, u.snapCard(s))
		}
		u.reportsBox.Add(h)
		u.reportsBox.Add(container.NewGridWrap(fyne.NewSize(196, 236), cards...))
	}
	u.showPicked()
	u.relayout()
}

func (u *UI) snapCard(s Snapshot) fyne.CanvasObject {
	sel := s.Dir == u.picked
	edge := color.Color(colCardEdge)
	if sel {
		edge = colAccent
	}
	bg := canvas.NewRectangle(colInput)
	bg.CornerRadius = 10
	bg.StrokeColor = edge
	bg.StrokeWidth = 2
	var img fyne.CanvasObject
	if pic := thumbnail(s.Thumbnail(), 360); pic != nil {
		im := canvas.NewImageFromImage(pic)
		im.FillMode = canvas.ImageFillCover
		im.ScaleMode = canvas.ImageScaleFastest
		im.SetMinSize(fyne.NewSize(180, 118))
		img = im
	} else {
		r := canvas.NewRectangle(color.Black)
		r.SetMinSize(fyne.NewSize(180, 118))
		img = r
	}
	title := canvas.NewText(s.Time.Format("15:04:05"), colText)
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.TextSize = 13
	what := "menus"
	switch {
	case s.str("trigger") == "crash":
		what = "crash, code " + s.str("exit_code")
	case s.str("in_mission") == "yes":
		what = "map " + s.str("map") + ", turn " + s.str("game_turn")
	}
	if p := s.str("program"); strings.Contains(p, "vr") {
		what += " · VR"
	}
	l1 := mutedText(what, 11.5)
	l2 := mutedText(fmt.Sprintf("%d files, %s", s.Files, sizeText(s.Size)), 11.5)
	pick := widget.NewButton("", func() {
		u.picked = s.Dir
		u.refreshReports(true)
	})
	pick.Importance = widget.LowImportance
	body := container.New(layout.NewCustomPaddedLayout(6, 6, 6, 6), container.NewVBox(img, title, l1, l2))
	del := widget.NewButton("Delete", func() {
		dialog.ShowConfirm("Delete snapshot", "Delete the snapshot of "+s.Time.Format("Mon 2 Jan, 15:04:05")+"?",
			func(yes bool) {
				if !yes {
					return
				}
				if err := DeleteSnapshot(s); err != nil {
					u.showError(err)
				}
				logf("snapshot deleted: %s", s.Name)
				u.refreshReports(true)
			}, u.win)
	})
	del.Importance = widget.LowImportance
	return container.NewBorder(nil, container.NewHBox(del), nil, nil, container.NewStack(bg, body, pick))
}

func (u *UI) showPicked() {
	s := u.pickedSnap()
	for _, b := range []*widget.Button{u.saveBtn, u.filesBtn} {
		if s == nil {
			b.Disable()
		} else {
			b.Enable()
		}
	}
	if len(u.snaps) == 0 {
		u.clearBtn.Disable()
	} else {
		u.clearBtn.Enable()
	}
	if s == nil {
		u.pickedInfo.SetText("")
		u.pickedInfo.Hide()
		u.reportBtn.SetText("Open a GitHub issue")
		return
	}
	u.reportBtn.SetText("Report on GitHub")
	parts := []string{"Picked: " + s.Time.Format("Mon 2 Jan, 15:04:05")}
	for _, kv := range [][2]string{{"program", ""}, {"version", "version "}, {"objective", ""}, {"gpu", ""}, {"xr_system", ""}} {
		if v := s.str(kv[0]); v != "" {
			parts = append(parts, kv[1]+v)
		}
	}
	u.pickedInfo.SetText(strings.Join(parts, " · "))
	u.pickedInfo.Show()
}

// saveReport saves the picked snapshot as a zip in Downloads; with issue,
// a GitHub issue filled from it opens too.
func (u *UI) saveReport(issue bool) {
	s := u.pickedSnap()
	if s == nil {
		return
	}
	dest := filepath.Join(DownloadsDir(), s.ZipName())
	size, err := ReportZip(*s, dest, SystemReport(u.layout, u.cfg))
	if err != nil {
		u.showError(err)
		return
	}
	logf("bug report zip: %s (%d bytes)", dest, size)
	reveal := widget.NewButton("Show in folder", func() { _ = revealFile(dest) })
	reveal.Importance = widget.LowImportance
	text := fmt.Sprintf("Saved %s (%s).", dest, sizeText(size))
	if issue {
		text += " A new issue opened in your browser, filled in: drag this zip into its text box, " +
			"describe what happened, then submit (you need a GitHub account)."
	} else {
		text += " Now open a GitHub issue, describe what happened, and drag this zip into it."
	}
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	objs := []fyne.CanvasObject{l, container.NewHBox(reveal)}
	kind := "info"
	if size > GitHubAttachLimit {
		w := widget.NewLabel("It is larger than GitHub's 25 MB limit: share it through a file sharing " +
			"service and paste the link in the issue instead.")
		w.Wrapping = fyne.TextWrapWord
		w.Importance = widget.WarningImportance
		objs = append(objs, w)
		kind = "warn"
	}
	u.reportMsg.RemoveAll()
	u.reportMsg.Add(message(container.NewVBox(objs...), kind))
	u.relayout()
	if issue {
		u.openURL(IssueURL(*s))
		_ = revealFile(dest)
	}
}

func (u *UI) reportOnGitHub() {
	if u.pickedSnap() == nil {
		u.openURL(blankIssueURL())
		return
	}
	u.saveReport(true)
}

// blankIssueURL is a new issue from the bug report template.
func blankIssueURL() string {
	return "https://github.com/" + Repo + "/issues/new?template=bug_report.md"
}
