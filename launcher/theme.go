package main

import (
	_ "embed"
	"image"
	"image/color"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
)

// The artwork (launcher/art/README.md says how it was made): the banner,
// the rebuilt agents over the game's city with the original logo; the
// icon, an agent close up with the game's "S".
var (
	//go:embed assets/hero.jpg
	heroJPG []byte
	//go:embed assets/icon.png
	iconPNG []byte
	//go:embed assets/emblem.png
	emblemPNG []byte

	resIcon   = fyne.NewStaticResource("icon.png", iconPNG)
	resEmblem = fyne.NewStaticResource("emblem.png", emblemPNG)
)

var heroOnce struct {
	sync.Once
	im image.Image
}

// heroImage is the banner, decoded once.
func heroImage() image.Image {
	heroOnce.Do(func() { heroOnce.im = decodeImage(heroJPG) })
	return heroOnce.im
}

// The colours, as the Privateer 2 VR launcher's: night blue cards, orange
// for actions, cyan for VR.
var (
	colBG       = color.NRGBA{0x0b, 0x10, 0x18, 0xff}
	colCard     = color.NRGBA{0x13, 0x1b, 0x27, 0xff}
	colCardEdge = color.NRGBA{0x26, 0x35, 0x4a, 0xff}
	colPlayCard = color.NRGBA{0x14, 0x28, 0x3a, 0xff}
	colPlayEdge = color.NRGBA{0x2f, 0x56, 0x70, 0xff}
	colText     = color.NRGBA{0xe8, 0xf1, 0xfa, 0xff}
	colMuted    = color.NRGBA{0x8f, 0xa3, 0xb8, 0xff}
	colAccent   = color.NRGBA{0xff, 0x8a, 0x1e, 0xff}
	colOnAccent = color.NRGBA{0x1f, 0x0d, 0x00, 0xff}
	colCyan     = color.NRGBA{0x4f, 0xd0, 0xe8, 0xff}
	colOnCyan   = color.NRGBA{0x02, 0x20, 0x28, 0xff}
	colOK       = color.NRGBA{0x3d, 0xdc, 0x84, 0xff}
	colFail     = color.NRGBA{0xff, 0x5a, 0x4e, 0xff}
	colWait     = color.NRGBA{0xff, 0xb3, 0x47, 0xff}
	colInput    = color.NRGBA{0x08, 0x0c, 0x12, 0xff}
	colHelp     = color.NRGBA{0x1a, 0x24, 0x33, 0xff}
)

type launcherTheme struct{}

func (launcherTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return colBG
	case theme.ColorNameForeground:
		return colText
	case theme.ColorNamePlaceHolder, theme.ColorNameDisabled:
		return colMuted
	case theme.ColorNamePrimary, theme.ColorNameFocus:
		return colAccent
	case theme.ColorNameForegroundOnPrimary:
		return colOnAccent
	case theme.ColorNameSuccess:
		return colCyan
	case theme.ColorNameForegroundOnSuccess:
		return colOnCyan
	case theme.ColorNameError:
		return colFail
	case theme.ColorNameWarning:
		return colWait
	case theme.ColorNameButton:
		return colHelp
	case theme.ColorNameDisabledButton:
		return color.NRGBA{0x18, 0x21, 0x2e, 0xff}
	case theme.ColorNameInputBackground:
		return colInput
	case theme.ColorNameInputBorder, theme.ColorNameSeparator:
		return colCardEdge
	case theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return colCard
	case theme.ColorNameHeaderBackground:
		return colHelp
	case theme.ColorNameHover:
		return color.NRGBA{0xff, 0xff, 0xff, 0x14}
	case theme.ColorNamePressed:
		return color.NRGBA{0xff, 0xff, 0xff, 0x26}
	case theme.ColorNameSelection:
		return color.NRGBA{0x4f, 0xd0, 0xe8, 0x40}
	case theme.ColorNameHyperlink:
		return colCyan
	case theme.ColorNameScrollBar:
		return color.NRGBA{0x8f, 0xa3, 0xb8, 0x60}
	case theme.ColorNameShadow:
		return color.NRGBA{0, 0, 0, 0x80}
	}
	return theme.DefaultTheme().Color(n, theme.VariantDark)
}

func (launcherTheme) Font(s fyne.TextStyle) fyne.Resource     { return theme.DefaultTheme().Font(s) }
func (launcherTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(n) }
func (launcherTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameInputRadius, theme.SizeNameSelectionRadius:
		return 8
	case theme.SizeNameText:
		return 14
	}
	return theme.DefaultTheme().Size(n)
}

/******************************************************************************/
// Small pieces of the page.

// card is a rounded panel around content.
func card(content fyne.CanvasObject, fill, edge color.Color) fyne.CanvasObject {
	r := canvas.NewRectangle(fill)
	r.CornerRadius = 14
	r.StrokeColor = edge
	r.StrokeWidth = 1
	return container.NewStack(r, container.New(layout.NewCustomPaddedLayout(14, 16, 18, 18), content))
}

// heading is a card's title, with a round step number when num != "".
func heading(text, num string, done bool) *fyne.Container {
	t := canvas.NewText(text, colText)
	t.TextSize = 17
	t.TextStyle = fyne.TextStyle{Bold: true}
	if num == "" {
		return container.NewHBox(t)
	}
	return container.NewHBox(stepBadge(num, done), t)
}

func stepBadge(num string, done bool) fyne.CanvasObject {
	bg, fg := color.Color(colAccent), color.Color(colOnAccent)
	if done {
		bg, fg, num = colOK, color.NRGBA{0x06, 0x2b, 0x16, 0xff}, "✓"
	}
	c := canvas.NewCircle(bg)
	t := canvas.NewText(num, fg)
	t.TextStyle = fyne.TextStyle{Bold: true}
	t.Alignment = fyne.TextAlignCenter
	return container.NewGridWrap(fyne.NewSize(26, 26), container.NewStack(c, container.NewCenter(t)))
}

// badge is a small rounded label: ok (green), none (grey), update (orange), warn.
func badge(text, kind string) fyne.CanvasObject {
	var bg, fg color.Color
	switch kind {
	case "ok":
		bg, fg = color.NRGBA{0x3d, 0xdc, 0x84, 0x26}, colOK
	case "update":
		bg, fg = colAccent, colOnAccent
	case "warn":
		bg, fg = color.NRGBA{0xff, 0xb3, 0x47, 0x2e}, colWait
	case "fail":
		bg, fg = color.NRGBA{0xff, 0x5a, 0x4e, 0x2e}, colFail
	default:
		bg, fg = color.NRGBA{0x8f, 0xa3, 0xb8, 0x26}, colMuted
	}
	r := canvas.NewRectangle(bg)
	r.CornerRadius = 10
	t := canvas.NewText(text, fg)
	t.TextSize = 12
	t.TextStyle = fyne.TextStyle{Bold: true}
	return container.NewStack(r, container.New(layout.NewCustomPaddedLayout(2, 2, 10, 10), t))
}

// muted is grey text that wraps.
func mutedText(s string, size float32) *canvas.Text {
	t := canvas.NewText(s, colMuted)
	t.TextSize = size
	return t
}

// message is a note with a coloured bar on its left (info, warn, fail).
func message(content fyne.CanvasObject, kind string) fyne.CanvasObject {
	bar := color.Color(colCyan)
	switch kind {
	case "warn":
		bar = colWait
	case "fail":
		bar = colFail
	}
	bg := canvas.NewRectangle(colHelp)
	bg.CornerRadius = 8
	line := canvas.NewRectangle(bar)
	line.SetMinSize(fyne.NewSize(3, 0))
	return container.NewStack(bg, container.NewBorder(nil, nil, line, nil,
		container.New(layout.NewCustomPaddedLayout(6, 6, 10, 10), content)))
}
