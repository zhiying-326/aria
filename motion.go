package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Aria's motion is drawn from one scale, so that a change of state takes
// the same time wherever it happens and the window reads as one piece. The
// scale has five steps, each for one kind of change, and nothing else
// states a duration of its own:
//
//	quick   a control answering the pointer
//	fade    a change that moves nothing: a color, an opacity, a crossfade
//	settle  something coming to rest in its place
//	page    a page or a panel coming or going
//	ambient the window's wash following the record
//
// What moves and may be interrupted on the way — a scroll, a list's rows —
// follows a spring instead, which keeps its velocity when the target
// changes again, so it never starts over from a standstill.
const (
	durQuick   = 120 * time.Millisecond
	durFade    = 180 * time.Millisecond
	durSettle  = 320 * time.Millisecond
	durPage    = 280 * time.Millisecond
	durAmbient = 640 * time.Millisecond

	// springGlide is how long a spring takes to arrive.
	springGlide = 420 * time.Millisecond
)

var (
	// quick is for a control answering the pointer: the fill of a row or
	// a button under it, a slider thickening.
	quick = ui.Animation{Duration: durQuick, NonMotion: true}
	// fade is for what changes without moving: a color, an opacity, a
	// picture or a line of text giving way to the next.
	fade = ui.Animation{Duration: durFade, NonMotion: true}
	// settle is for what moves into its place: a cover coming forward, a
	// line of the words growing as it is sung.
	settle = ui.Animation{Duration: durSettle, Ease: ui.EaseOut}
	// glide is for what moves and may be turned on the way, as a scroll
	// following the song or a list's rows closing a gap.
	glide = ui.Animation{Spring: ui.SpringOptions{Duration: springGlide}}
	// ambient is how the window's wash goes from one record's color to
	// the next's as the track changes. It is the slowest thing in the
	// window, so the color is felt to follow the record rather than to
	// be switched with it.
	ambient = ui.Animation{Duration: durAmbient, Oklab: true}
)

// The pairs that move together take the same time, so that neither is left
// behind: the now playing page and the bar that takes its place, the
// playlist's panel and the page it dims. A thing that comes in over another
// fades as it moves, so that it is never seen twice.
var (
	// pageMotion is how the now playing page comes in over the library
	// and goes back out the same way: a short fade with a little scale,
	// so that the cover seems to come forward rather than appear.
	pageMotion = ui.ElementTransition{
		Duration: durPage,
		Enter:    &ui.Motion{Scale: 0.985},
		Exit:     &ui.Motion{Scale: 0.985},
	}
	// barMotion is how the bar comes back as the page leaves, and how it
	// goes as the page opens.
	barMotion = ui.ElementTransition{
		Duration: durPage,
		Enter:    &ui.Motion{Y: 14},
		Exit:     &ui.Motion{Y: 14},
	}
	// panelMotion brings the playlist's panel in from the side it stands
	// on and takes it back out the same way.
	panelMotion = ui.ElementTransition{
		Duration: durPage,
		Enter:    &ui.Motion{Opacity: 1, XPercent: 100},
		Exit:     &ui.Motion{Opacity: 1, XPercent: 100},
	}
	// backdropMotion dims the page under the panel for as long as it is
	// there, in step with it.
	backdropMotion = ui.ElementTransition{
		Duration: durPage,
		Enter:    &ui.Motion{Opacity: 0},
		Exit:     &ui.Motion{Opacity: 0},
	}
	// viewMotion is how one view of the library gives way to the next
	// when the sidebar or a card chooses another: the old one fades out
	// as the new one fades in, so that the content never cuts.
	viewMotion = ui.ElementTransition{
		Duration: durFade,
		Enter:    &ui.Motion{Opacity: 0},
		Exit:     &ui.Motion{Opacity: 0},
	}
	// coverMotion is how a cover's picture arrives: it fades in over the
	// placeholder that was standing in for it.
	coverMotion = ui.ElementTransition{
		Duration: durSettle,
		Enter:    &ui.Motion{Opacity: 0},
	}
	// shiftMotion is for what stays on the page and only moves aside, as
	// the cover and its controls do when the words come in beside them:
	// its place glides rather than jumps.
	shiftMotion = ui.ElementTransition{Duration: durPage}
	// wordsMotion is how the words come in beside the cover and go: they
	// come from the side they stand on, so that the cover only moves aside
	// for them.
	wordsMotion = ui.ElementTransition{
		Duration: durPage,
		Enter:    &ui.Motion{X: 72},
		Exit:     &ui.Motion{X: 72},
	}
	// stageMotion is how the words take the cover's place where the window
	// has no room for both: the cover leaves to one side as they come from
	// the other, so that neither is seen to jump.
	stageMotion = ui.ElementTransition{
		Duration: durPage,
		Enter:    &ui.Motion{X: 72},
		Exit:     &ui.Motion{X: -72},
	}
	// stillMotion is for what is already in its place and has nothing to
	// animate: it shows every change at once.
	stillMotion = ui.ElementTransition{Duration: -1}
)

// stateFill is the fill of a row or a button under the pointer: nothing
// while it is away, a quiet highlight while it is over it, a brighter one
// while it is pressed. Every row and button takes its fill from here, so
// that they answer the pointer alike. active, for the row of the track
// that is playing, stands over both, as it does in Apple Music.
func stateFill(active, pressed, hovered bool) ui.Color {
	switch {
	case active:
		return activeFill
	case pressed:
		return pressedFill
	case hovered:
		return hoverFill
	default:
		return ui.Transparent
	}
}

// accentState is stateFill for a control that is filled with the accent
// rather than highlighted over the canvas, as the prominent action of a
// page: it brightens under the pointer and deepens under a press.
func accentState(pressed, hovered bool) ui.Color {
	switch {
	case pressed:
		return ui.Hex(amAccentDeep)
	case hovered:
		return ui.Hex(amAccentBright)
	default:
		return ui.Hex(amAccent)
	}
}
