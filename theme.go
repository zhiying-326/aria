package main

import "github.com/egoist/mygo/ui"

// Aria's palette follows Apple Music's dark appearance: a near-black canvas,
// white text at three levels of emphasis, and one red accent that only marks
// what is playing or chosen. Panels are drawn with the glass plugin rather
// than with flat fills, so surfaces separate from the canvas by frost and a
// lit rim instead of by a lighter gray.
const (
	// amCanvas is the window's base, the darkest surface.
	amCanvas = "#000000"
	// amRaised is the face of controls that sit on the canvas.
	amRaised = "#1c1c1e"
	// amHairline separates surfaces without drawing attention.
	amHairline = "#2c2c2e"
	// amAccent is Apple Music's red: the playing track, the chosen row,
	// the progress already played.
	amAccent = "#fa233b"
	// amAccentBright is the accent while a control is hovered.
	amAccentBright = "#ff4257"
	// amAccentDeep is the accent while a control is pressed.
	amAccentDeep = "#d61a30"
)

// Text emphasis. Apple Music reads as one white at three strengths rather
// than as three grays, so the hierarchy survives on any backdrop, including
// glass over a bright album cover.
var (
	// textPrimary is titles and the names of what is playing.
	textPrimary = ui.RGBA(255, 255, 255, 1)
	// textSecondary is artists, albums and other supporting lines.
	textSecondary = ui.RGBA(255, 255, 255, 0.58)
	// textTertiary is durations, track numbers and column labels.
	textTertiary = ui.RGBA(255, 255, 255, 0.36)
	// textOnAccent is text over the accent.
	textOnAccent = ui.RGBA(255, 255, 255, 1)
)

// Fills that sit over artwork or glass, where an opaque surface would hide
// what the material is for.
var (
	// hoverFill is a row or button under the pointer.
	hoverFill = ui.RGBA(255, 255, 255, 0.07)
	// pressedFill is a row or button being pressed.
	pressedFill = ui.RGBA(255, 255, 255, 0.13)
	// activeFill marks the row of the track that is playing.
	activeFill = ui.RGBA(250, 35, 59, 0.14)
	// hairlineFill edges a floating surface.
	hairlineFill = ui.RGBA(255, 255, 255, 0.09)
	// lyricDim is a line of the lyrics that is not the one being sung.
	lyricDim = ui.RGBA(255, 255, 255, 0.4)
)

// appleMusicTheme is the window's theme. It is set once per frame, before
// any widget is built, so every built-in control follows it too.
func appleMusicTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = ui.Hex(amCanvas)
	t.Surface = ui.Hex(amRaised)
	t.SurfaceHover = ui.Hex("#2a2a2d")
	t.SurfacePressed = ui.Hex("#3a3a3d")
	t.Border = ui.Hex(amHairline)
	t.Text = textPrimary
	t.TextMuted = textSecondary
	t.Accent = ui.Hex(amAccent)
	t.AccentHover = ui.Hex(amAccentBright)
	t.AccentPressed = ui.Hex(amAccentDeep)
	t.AccentText = textOnAccent
	// The accent is the app's identity, so it stays red in a window that is
	// not the one the user is typing into, rather than fading to gray.
	t.InactiveAccent = ui.Hex(amAccent)
	t.Danger = ui.Hex("#ff453a")
	t.Warning = ui.Hex("#ffd60a")
	t.Success = ui.Hex("#30d158")
	t.Selection = ui.RGBA(250, 35, 59, 0.32)
	t.Focus = ui.RGBA(250, 35, 59, 0.55)
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Scrollbar = ui.RGBA(255, 255, 255, 0.28)
	t.ScrollbarWidth = 5
	// Tooltips and toasts stay dark: in a dark app a light tooltip reads as
	// a foreign element.
	t.Inverse = ui.Hex("#2c2c2e")
	t.InverseText = textPrimary
	t.Radius = 8
	t.Spacing = 4
	return t
}

// Sizes shared by the views, so the sidebar, the list and the player bar
// agree on their rhythm.
const (
	sidebarWidth   = 232
	playerBarH     = 76 // the floating bar's height
	playerBarInset = 12 // its distance from the window's edges
	// contentBottom leaves room for the floating bar, so the last rows of a
	// list are never hidden behind it.
	contentBottom = playerBarH + playerBarInset + 12
	headerHeight  = 56
	// artRadius is the corner radius of a cover, Apple Music's ~6pt on a
	// small thumbnail, scaled up for the large one.
	artRadius      = 6
	artRadiusLarge = 12
	rowArtSize     = 40
)

// ambientGradient is the backdrop behind the whole window: the playing
// cover's dominant color, darkened, fading into the canvas. It is what the
// glass panes frost, so the sidebar and the player bar pick up the record's
// color the way Apple Music's do.
func ambientGradient(ambient ui.Color) ui.LinearGradient {
	top := darken(ambient, 0.42)
	mid := darken(ambient, 0.2)
	return ui.LinearGradient{
		Angle: 160,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: top, At: 0},
			{Color: mid, At: 0.38},
			{Color: ui.Hex(amCanvas), At: 1},
		},
	}
}

// darken scales a color toward black, keeping its hue, and caps its alpha
// so an ambient backdrop never overpowers the content on it.
func darken(c ui.Color, k float32) ui.Color {
	if c == ui.Transparent {
		return ui.Hex(amRaised)
	}
	return ui.RGB(
		uint8(float32(c.R)*k),
		uint8(float32(c.G)*k),
		uint8(float32(c.B)*k),
	)
}
