package main

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// coverView shows a track's artwork at size, or the placeholder Aria draws
// for a track whose file carries no picture: a tinted tile in the album's
// own color, so that a record without art still reads as one record.
func coverView(c *ui.Context, cv *cover, key string, size, radius float32) {
	if cv != nil && cv.bitmap != nil {
		ui.Image(c, cv.bitmap).Size(size, size).Fit(ui.Cover).Radius(radius)
		return
	}
	tone := placeholderTone(key)
	ui.Box(c).Size(size, size).Radius(radius).
		Gradient(darken(tone, 0.95), darken(tone, 0.5), 135).
		Center().Children(func() {
		ui.Icon(c, iconMusic).FontSize(size * 0.36).TextColor(ui.RGBA(255, 255, 255, 0.5))
	})
}

// coverArt shows a track's artwork at size with the transitions a cover
// that changes has: the placeholder a record without a picture draws fades
// out as its picture arrives, and one picture fades into the next as the
// track changes. key tells its two layers apart from those of the covers
// around it, which must be unique among the children of one parent.
func coverArt(c *ui.Context, key string, cv *cover, tone string, size, radius float32) {
	shown := float32(0)
	if cv != nil && cv.bitmap != nil {
		shown = 1
	}

	// The two layers lie on top of each other, so both are placed, the
	// picture over the placeholder.
	ph := ui.Box(c.Key(key+"-ph")).Absolute().Top(0).Left(0).
		Size(size, size).Radius(radius).
		Gradient(darken(placeholderTone(tone), 0.95), darken(placeholderTone(tone), 0.5), 135)
	ph.Opacity(ph.AnimateTo("o", 1-shown, fade))
	ph.Center().Children(func() {
		ui.Icon(c, iconMusic).FontSize(size * 0.36).TextColor(ui.RGBA(255, 255, 255, 0.5))
	})

	if shown > 0 {
		img := ui.Image(c.Key(key+"-img"), cv.bitmap).Absolute().Top(0).Left(0).
			Size(size, size).Fit(ui.Cover).Radius(radius)
		img.ContentTransition(ui.ContentTransition{Animation: &fade})
		img.Transition(coverMotion)
	}
}

// sliderLook styles a thinSlider.
type sliderLook struct {
	track ui.Color
	fill  ui.Color
	// thickness is the bar's height at rest. It grows while the pointer is
	// over the bar or dragging it, as Apple Music's progress bar does, in
	// place of a knob.
	thickness float32
}

// thinSlider is a progress or volume bar without a knob: a thin track that
// thickens under the pointer, as Apple Music draws them. It keeps the
// slider's keyboard and assistive-technology behavior.
func thinSlider(c *ui.Context, value *float64, lo, hi float64, label string, look sliderLook) ui.Element {
	const inset = 2
	s := ui.SliderBase(c, value, lo, hi).Height(18).PaddingX(inset).Label(label)

	at := float32(0)
	if hi > lo {
		at = float32((*value - lo) / (hi - lo))
	}
	at = max(0, min(1, at))

	// The bar grows and shrinks under the pointer rather than stepping
	// between two heights.
	thick := look.thickness
	if s.Hovered() || s.Pressed() {
		thick += 2
	}
	thick = s.AnimateTo("thick", thick, quick)
	s.Draw(func(p *ui.Painter, r ui.Rect) {
		x, w := r.X+inset, r.W-inset*2
		if w <= 0 {
			return
		}
		y, h := r.Y+(r.H-thick)/2, thick
		// A zero width would still draw a cap, so the played part is left
		// out entirely at the very start.
		p.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, look.track, h/2)
		if at > 0 {
			p.Fill(ui.Rect{X: x, Y: y, W: w * at, H: h}, look.fill, h/2)
		}
	})
	return s
}

// iconButton is a round button showing one glyph, which takes the focus and
// answers to Enter and Space. It fills with a quiet highlight under the
// pointer, and tints its glyph with the accent while on. It keeps its size
// in a row that is too narrow for it.
func iconButton(c *ui.Context, key string, icon *ui.SVG, label string, size float32, on, enabled bool, fn func()) {
	b := ui.ButtonBase(c.Key(key)).Size(size, size).Radius(size / 2).Label(label).Shrink(0)
	b.Disabled(!enabled)
	b.Background(b.AnimateColor("bg", stateFill(false, b.Pressed(), b.Hovered()), quick))
	b.Center().Children(func() {
		glyph := ui.Icon(c, icon).FontSize(size * 0.48).
			ContentTransition(ui.ContentTransition{Animation: &fade})
		if on {
			glyph.TextColor(ui.Hex(amAccent))
		}
	})
	if b.Clicked() {
		fn()
	}
}

// barButton is a pill in a toolbar: a glyph with its label, as Apple Music's
// "Add" and "More" controls.
func barButton(c *ui.Context, key string, icon *ui.SVG, label string, fn func()) {
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(0, 12).Gap(6).Radius(15).
		Label(label).Shrink(0)
	b.Background(b.AnimateColor("bg", stateFill(false, b.Pressed(), b.Hovered()), quick))
	b.AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon).FontSize(15).TextColor(textSecondary)
		ui.Text(c, label).FontSize(13).TextColor(textPrimary).SingleLine()
	})
	if b.Clicked() {
		fn()
	}
}

// pillButton is the prominent action of a page: a pill filled with the
// accent, as Apple Music's Play button.
func pillButton(c *ui.Context, key string, icon *ui.SVG, label string, size float32, fn func()) {
	b := ui.ButtonBase(c.Key(key)).Height(size).Padding(0, size*0.55).Gap(8).
		Radius(size / 2).Label(label)
	b.Background(b.AnimateColor("bg", accentState(b.Pressed(), b.Hovered()), quick))
	b.AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon).FontSize(size * 0.42).TextColor(textOnAccent)
		ui.Text(c, label).FontSize(14).Bold().TextColor(textOnAccent).SingleLine()
	})
	if b.Clicked() {
		fn()
	}
}

// The mark on the row of the track that is playing: four bars that move
// while it plays and stand still while it is paused, as Apple Music's
// now-playing indicator does.
//
// The bars are drawn rather than laid out, so that moving them costs no
// layout, and once they are moving they ask to be painted again at their
// own rate rather than at the display's, so that the window is not built
// again for every step. Their swing runs on the painter's clock, so they
// keep one speed however often they are painted.
const (
	barsCount    = 4
	barsRate     = 30 // frames a second the bars are drawn at
	barsPeriod   = 160 * time.Millisecond
	barsStill    = 0.3  // the height of a bar at rest, of the mark's size
	barsStillAlt = 0.12 // how much taller every other one stands at rest
	barsSwing    = 0.3  // how far a bar moves either side of its rest
	barsWidth    = 0.16 // a bar's width, of the mark's size
	barsGap      = 0.14 // the gap between bars, of the mark's size
)

func playingBars(c *ui.Context, size float32, playing bool) {
	box := ui.Box(c).Size(size, size).Shrink(0)
	// How far into moving the bars are is a value the window animates, so
	// that pausing lets them settle rather than snapping, and a change of
	// state while they are still settling goes on from where they are. It
	// asks for frames built anew while it moves.
	level := float32(0)
	if playing {
		level = 1
	}
	level = box.AnimateTo("level", level, settle)

	box.Draw(func(p *ui.Painter, r ui.Rect) {
		// Once the bars are moving, a frame that only paints is enough:
		// the phase runs on the painter's clock, so they keep one speed
		// however often they are painted, and the window is not built
		// again for every step.
		if playing {
			p.AnimationFrameRate(barsRate)
		}
		phase := float64(p.Now().UnixNano()) / float64(barsPeriod) * 2 * math.Pi
		gap, w := size*barsGap, size*barsWidth
		x := r.X + (r.W-(barsCount*w+(barsCount-1)*gap))/2
		for i := range barsCount {
			// At rest the bars stand as they always have; moving, each
			// swings around that height at its own offset.
			rest := barsStill + barsStillAlt*float32(i%2)
			h := rest + float32(barsSwing)*level*float32(math.Sin(phase+float64(i)*1.7))
			p.Fill(ui.Rect{
				X: x + float32(i)*(w+gap),
				Y: r.Y + r.H - h*size,
				W: w, H: h * size,
			}, ui.Hex(amAccent), size*barsWidth/2)
		}
	})
}

// playingGlyph is the play or pause glyph of the transport, at the size of
// the button it sits in. The one gives way to the other rather than
// replacing it outright.
func playingGlyph(c *ui.Context, playing bool, size float32) {
	icon := iconPlay
	if playing {
		icon = iconPause
	}
	ui.Icon(c, icon).FontSize(size).
		ContentTransition(ui.ContentTransition{Animation: &fade})
}

// clock is the time a position in seconds shows, as m:ss.
func clock(seconds float64) string {
	if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return "0:00"
	}
	return formatDuration(time.Duration(seconds * float64(time.Second)))
}

// formatDuration shows a length as m:ss, or h:mm:ss past an hour, and "--:--"
// for a length that is not known.
func formatDuration(d time.Duration) string {
	if d <= 0 {
		return "--:--"
	}
	sec := int(d.Seconds())
	h, m, s := sec/3600, (sec%3600)/60, sec%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
