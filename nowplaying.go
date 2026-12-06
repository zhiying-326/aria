package main

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// The measures of the now playing page. The cover is its subject: it takes
// what the window can spare, and the words beside it take what is left.
const (
	npPadTop    = 14 // over the window's own title bar
	npPadBottom = 28
	npBarH      = 40 // the row of controls at the top
	npBarGap    = 8
	npSideWide  = 56 // the page's side padding with two columns
	npSideTight = 24 // and with one
	npGap       = 56 // between the cover and the words
	npArtMax    = 520
	npArtMin    = 150
	npLyricsMin = 300
	npLyricsMax = 560
	npColumnMax = 460 // the widest a single column gets
	// npInfoH is what the credit, the progress, the transport and the volume
	// take under the cover, the title's own lines aside, and the gap the
	// cover keeps from them.
	npInfoH      = 196
	npTitleSize  = 24
	npCreditSize = 14
	npTitleLine  = 30 // one line of the title
	// The words: the size of a line that is not being sung, beside the
	// cover and in its place, and how much larger the one sung is.
	npLyricSize     = 19
	npLyricSizeWide = 22
	npLyricSung     = 1.25
	npLyricGap      = 6
	npLyricEdge     = 40 // the height of the blur at the panel's edges
)

// The cover settles into its place after a change of track: it comes in a
// touch smaller and eases to its size.
const npCoverFrom = 0.955

// npLayout is how the now playing page divides its window: the side of the
// cover, the width of the words beside it, and the padding around them.
type npLayout struct {
	bodyH   float32 // the height the body has
	side    float32 // its side padding
	art     float32 // the side of the cover
	infoW   float32 // the width of the title and the controls
	lyricsW float32 // the width of the words
	lyricsH float32 // their height
	// beside says that the words stand beside the cover; where they do
	// not, they take its place, in a box of its size.
	beside bool
}

// newNPLayout divides a window of w by h between the cover and the words,
// for a title of titleH DIPs under the cover. It does not take whether the
// words are shown: the cover's size, the width of its controls and where
// they stand on the page depend on the window alone, so that showing the
// words moves the cover aside rather than resizing it or shifting what
// stands under it. The words stand beside the cover where the window has
// room for both, and take its place where it has not.
func newNPLayout(w, h, titleH float32) npLayout {
	bodyH := max(h-npPadTop-npBarH-npBarGap-npPadBottom, 160)
	// The cover takes the height the info under it leaves, stays square,
	// and never grows past the widest a single column gets.
	art := min(max(min(bodyH-titleH-npInfoH, npArtMax), npArtMin), npColumnMax)

	wide := w - 2*npSideWide
	if room := wide - npGap - art; room >= npLyricsMin {
		return npLayout{
			bodyH: bodyH, side: npSideWide, art: art, infoW: art,
			lyricsW: min(npLyricsMax, room), lyricsH: bodyH, beside: true,
		}
	}
	// No room for both: the words take the cover's place, in a box of its
	// size, so that nothing under it moves.
	art = min(art, min(w-2*npSideTight, npColumnMax))
	return npLayout{
		bodyH: bodyH, side: npSideTight, art: art, infoW: art,
		lyricsW: art, lyricsH: art,
	}
}

// nowPlaying is the page that takes the whole window when the user opens
// the playing track: the cover large enough to be the subject, the title
// and the controls under it, and the words of the song beside it when they
// are shown. The window is washed with the record's own color, so the page
// reads as that record.
func (a *app) nowPlaying(c *ui.Context, ambient ui.Color) {
	tr, has := a.currentTrack()
	w, h := c.Size()
	bar := c.TitleBar()

	showLyrics := a.lyricsOn && has
	// The title's height decides how much room the cover has, and the
	// cover's width decides how the title wraps: one measure each way.
	l := newNPLayout(w, h, npTitleLine)
	l = newNPLayout(w, h, a.titleHeight(c, tr, has, l.infoW))

	// While nothing plays the GPU sits at its lowest clock; a transition
	// that draws the page or the panel into a layer again on every frame
	// would spend its first half second at that clock. Stand still instead
	// and take the one slow frame.
	motion := pageMotion
	if !a.playing() {
		motion = stillMotion
	}
	page := ui.Box(c.Key("np-page")).Absolute().Fill().ZIndex(20).
		LinearGradient(ui.LinearGradient{
			Angle: 155,
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: darken(ambient, 0.6), At: 0},
				{Color: darken(ambient, 0.28), At: 0.45},
				{Color: ui.Hex(amCanvas), At: 1},
			},
		}).Transition(motion)

	page.Children(func() {
		ui.Column(c).Fill().Padding(npPadTop, l.side, npPadBottom, l.side).Gap(npBarGap).Children(func() {
			a.nowPlayingBar(c, bar)

			// The body scrolls where the window is too short for all of
			// it, so that the controls stay reachable at any size.
			ui.Scroll(c).Grow(1).MinHeight(0).Scrollbars(false).Children(func() {
				ui.Row(c).FillWidth().MinHeight(l.bodyH).AlignItems(ui.Center).
					Justify(ui.Center).Gap(npGap).Children(func() {
					// The cover and what stands under it. The column keeps
					// its size and its place on the page whichever way the
					// words are shown, and only glides aside for them.
					ui.Column(c.Key("np-col")).Width(l.infoW).Shrink(0).Gap(18).
						Transition(a.sideMotion()).Children(func() {
						// The cover, or the words where the window has no
						// room for both: one takes the other's place in a
						// box of the same size, the one leaving to one side
						// as the other comes from the other.
						stage := "np-stage-cover"
						if !l.beside && showLyrics {
							stage = "np-stage-words"
						}
						ui.Box(c.Key(stage)).Size(l.art, l.art).Shrink(0).
							Transition(a.sideMotion()).Children(func() {
							if stage == "np-stage-cover" {
								a.nowPlayingCover(c, tr, has, l.art, ambient)
							} else {
								a.lyricsPanel(c, tr, l.lyricsW, l.lyricsH, stillMotion)
							}
						})
						a.nowPlayingInfo(c, tr, has, l.infoW)
					})
					if l.beside && showLyrics {
						a.lyricsPanel(c, tr, l.lyricsW, l.lyricsH, a.sideMotion())
					}
				})
			})
		})

		if a.playlistOpen {
			a.playlistPanel(c)
		}
	})
}

// titleHeight is the height the title takes under the cover in a column of
// width DIPs, which the page measures to know how much room the cover has.
func (a *app) titleHeight(c *ui.Context, tr Track, has bool, width float32) float32 {
	if !has {
		return npTitleLine
	}
	// The title shares its row with the favorite, the playlist and the
	// words buttons: three of 36 DIPs, and a gap of 6 beside each.
	_, h := c.MeasureText(max(width-3*36-3*6, 80), ui.Span{
		Text: tr.Title, Size: npTitleSize, Weight: 700,
	})
	if h <= 0 {
		return npTitleLine
	}
	return min(h, 2*npTitleLine)
}

// nowPlayingBar is the row over the page: the way back. It keeps clear of
// the window controls, which sit over its corners, and holds the height
// the page's layout counts on.
func (a *app) nowPlayingBar(c *ui.Context, bar ui.TitleBar) {
	ui.Row(c).Height(npBarH).Shrink(0).AlignItems(ui.Center).
		Padding(0, bar.Right+8, 0, bar.Left+8).Children(func() {
		iconButton(c, "np-collapse", iconChevronDown, "收起正在播放页面", 36, false, true, func() {
			a.expanded = false
			a.playlistOpen = false
		})
	})
}

// nowPlayingCover is the cover at full size, over a glow of its own color,
// which is what makes it sit in front of the page rather than on it. A new
// record's cover comes in a touch smaller and eases to its size.
func (a *app) nowPlayingCover(c *ui.Context, tr Track, has bool, size float32, ambient ui.Color) {
	radius := min(max(size*0.028, 6), 16)
	cv := a.currentCover()

	box := ui.Box(c.Key("np-cover-box")).Size(size, size).Shrink(0)
	box.Children(func() {
		// The glow is placed, and so is the artwork over it: what is placed
		// paints over what is in the flow, so an artwork left in the flow
		// would sit under the glow and take its color. It is a gradient
		// rather than a blur, so that the frames which move the cover cost
		// no blur pass.
		ui.Box(c).Absolute().
			Top(size * 0.1).Left(size * 0.05).Right(size * 0.05).Bottom(-size * 0.14).
			Radius(size * 0.2).RadialGradient(ui.RadialGradient{
			Oklab: true,
			Stops: []ui.GradientStop{
				{Color: ambient.Alpha(0.5), At: 0},
				{Color: ambient.Alpha(0.34), At: 0.35},
				// The glow must reach nothing before the box's own edges:
				// the radius runs to the farthest corner, so a stop at 1
				// would leave the rounded edge faintly visible as an arc
				// under the cover.
				{Color: ambient.Alpha(0), At: 0.6},
			},
		})

		// The settle moves the artwork alone, not the glow around it: the
		// glow is a soft halo that reads the same at any size, and leaving
		// it still keeps the frames of the settle cheap. It is a value the
		// window animates rather than one timed by hand, so that a track
		// which changes while the cover is still coming forward carries on
		// from where it is, and it shows at once where the desktop asks for
		// less motion. It starts when the picture itself changes, which is
		// when the new record's cover has been read, rather than when the
		// track does, before it has anything new to show.
		art := ui.Box(c.Key("np-cover")).Absolute().Top(0).Left(0).Size(size, size).
			Radius(radius).Clip().Shadow(0, 26, 64, 0, ui.RGBA(0, 0, 0, 0.62))
		if has {
			seen := ui.Local(art, "settled", func() *cover { return nil })
			if *seen != cv {
				*seen = cv
				art.Jump("k", npCoverFrom)
			}
		}
		k := art.AnimateTo("k", 1, settle)
		art.Scale(k, k)
		art.Children(func() {
			if has {
				coverArt(c, "np", cv, tr.albumKey(), size, radius)
			} else {
				coverArt(c, "np", nil, appTitle, size, radius)
			}
		})
	})
}

// nowPlayingInfo is what stands under the cover: the title and the artist,
// how far the track has played, the controls and the volume. The hierarchy
// runs from the title down to the time, so the eye lands on the song first.
// The controls are as large as a column of width DIPs takes them.
func (a *app) nowPlayingInfo(c *ui.Context, tr Track, has bool, width float32) {
	size := transportSize(width)
	ui.Column(c).FillWidth().Children(func() {
		// The title over the artist, with the favorite, the playlist and
		// the words beside them.
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				if has {
					title := ui.Text(c, tr.Title).FontSize(npTitleSize).Bold().
						TextColor(textPrimary).MaxLines(2).Balance().
						ContentTransition(ui.ContentTransition{Animation: &fade})
					if title.Truncated() {
						title.Tooltip(tr.Title)
					}
					ui.Text(c, tr.credit()).FontSize(npCreditSize).
						TextColor(textSecondary).SingleLine().
						ContentTransition(ui.ContentTransition{Animation: &fade})
				} else {
					ui.Text(c, "没有正在播放的音乐").FontSize(npTitleSize).Bold().
						TextColor(textPrimary)
					ui.Text(c, "添加本地音乐，开始聆听").FontSize(npCreditSize).
						TextColor(textSecondary)
				}
			})
			if has {
				iconButton(c, "np-like", a.likeIcon(tr.Path), "喜欢", 36,
					a.liked[tr.Path], true, func() { a.toggleLike(tr.Path) })
				iconButton(c, "np-queue", iconQueue, "播放列表", 36, a.playlistOpen, true, func() {
					a.playlistOpen = !a.playlistOpen
				})
				iconButton(c, "np-lyrics", iconLyrics, "显示或隐藏歌词", 36, a.lyricsOn, true, func() {
					a.lyricsOn = !a.lyricsOn
				})
			}
		})

		ui.Box(c).Height(16)

		// How far the track has played, and how long it has to go.
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, clock(a.progress)).FontSize(12).TextColor(textTertiary).
				Width(42).TextAlign(ui.End).FontFeatures("tnum")
			a.progressSlider(c, "np-seek")
			ui.Text(c, a.remainingClock()).FontSize(12).TextColor(textTertiary).
				Width(42).FontFeatures("tnum")
		})

		ui.Box(c).Height(18)

		ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Gap(size * 0.45).Children(func() {
			a.transport(c, "np", size, true)
		})

		ui.Box(c).Height(22)

		// The volume, with a speaker at each end to say what the bar is.
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			iconButton(c, "np-mute", a.volumeIcon(), a.volumeLabel(), 32, a.muted, true, a.toggleMute)
			a.volumeSlider(c, "np-volume").Grow(1)
			ui.Icon(c, iconVolume).FontSize(18).TextColor(textTertiary)
		})
	})
}

// sideMotion is how the cover and the words move aside for each other:
// gliding while the GPU is warm from playing, at once while it is not.
func (a *app) sideMotion() ui.ElementTransition {
	if a.playing() && time.Since(a.lastSeek) > 500*time.Millisecond {
		return shiftMotion
	}
	return stillMotion
}

// lyricSize is the size of a line of the words in a panel of width DIPs:
// the wider the panel, the larger the words.
func lyricSize(width float32) float32 {
	k := min(max((width-360)/160, 0), 1)
	return npLyricSize + (npLyricSizeWide-npLyricSize)*k
}

// lyricsPanel is the words of the playing track: beside the cover in a
// wide window, in its place in a narrow one. The line being sung is bright
// and in the middle of the panel, the lines around it quiet, and a click on
// a line goes to where it is sung. motion is how the panel comes and goes
// where it stands.
func (a *app) lyricsPanel(c *ui.Context, tr Track, width, height float32, motion ui.ElementTransition) {
	ly, state := a.lyrics.get(tr)
	fs := lyricSize(width)

	ui.Column(c.Key("np-lyrics")).Width(width).Shrink(0).Height(height).Gap(10).
		Transition(motion).Children(func() {
		// The source of the words, at the panel's edge.
		ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(0, 12).Children(func() {
			ui.Spacer(c)
			if ly != nil && ly.source != "" {
				ui.Text(c, ly.source).FontSize(11).TextColor(textTertiary).SingleLine()
			}
		})

		// What the panel holds changes as the words are looked for and
		// found, and from one track to the next: each gives way to the
		// next rather than replacing it outright.
		ui.Box(c.Key("np-words-" + tr.Path + "-" + strconv.Itoa(int(state)))).
			Grow(1).MinHeight(0).Transition(viewMotion).Children(func() {
			switch {
			case state == lyricLoading:
				a.lyricsNote(c, "正在按歌名匹配歌词…")
			case ly == nil:
				a.lyricsNote(c, "没有找到歌词")
			case ly.timed():
				// The words fade away at the panel's edges, so that a line
				// never ends at a hard one as it scrolls by. The mask is
				// cheap here because the layout under it stands still while
				// the words grow (the growth is a scale): a mask over
				// heights that change every frame would draw the panel
				// into a layer again on every one of those frames.
				edge := min(npLyricEdge/max(height, 1), 0.2)
				ui.Box(c).Grow(1).MinHeight(0).Clip().
					MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
						{Color: ui.Transparent, At: 0},
						{Color: ui.RGB(0, 0, 0), At: edge},
						{Color: ui.RGB(0, 0, 0), At: 1 - edge},
						{Color: ui.Transparent, At: 1},
					}}).Children(func() {
					a.lyricLines(c, tr, ly, width, height, fs)
				})
			default:
				a.lyricsText(c, ly)
			}
		})
	})
}

// lyricsNote is what the panel shows while it looks for words, and when
// there are none.
func (a *app) lyricsNote(c *ui.Context, text string) {
	ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(8).Children(func() {
		ui.Icon(c, iconLyrics).FontSize(26).TextColor(textTertiary)
		ui.Text(c, text).FontSize(14).TextColor(textSecondary)
		ui.Text(c, "在歌曲旁放一个同名的 .lrc 文件，也能显示歌词").FontSize(12).
			TextColor(textTertiary).TextAlign(ui.Center)
	})
}

// lyricLines lists the timed words, following the song: the line sung now
// is the one the panel glides to, and stays in the middle of it. The room
// above the first line and under the last lets them come to the middle too,
// as the first lines of a song do when it starts.
func (a *app) lyricLines(c *ui.Context, tr Track, ly *lyrics, width, height, fs float32) {
	if a.lyricPath != tr.Path {
		a.lyricPath = tr.Path
		a.lyricShown = -2
		a.lyricAt = -1
		a.lyricScroll = ui.ScrollState{}
		// The words are another's from the first frame, so the panel takes
		// its place at once rather than gliding there across them.
		a.lyricFresh = true
	}
	if height != a.lyricH {
		a.lyricH = height
		a.askLyrics()
	}
	cur := ly.indexAt(secondsToDuration(a.progress))
	if cur != a.lyricShown {
		a.lyricShown = cur
		a.askLyrics()
	}

	list := ui.Scroll(c).TrackScroll(&a.lyricScroll).Grow(1).MinHeight(0).
		Scrollbars(false).Padding(height/2, 12, height/2, 12)
	// A panel that was not there in the frame before has no place to read
	// yet: it asks again once it has been laid out.
	if first := ui.Local(list, "laid-out", func() bool { return false }); !*first {
		*first = true
		a.lyricFresh = true
		a.askLyrics()
	}

	var sung ui.Element
	// A window of lines is built, the rest standing as two spacers of
	// cached heights, so that a frame of the scroll lays out a screenful
	// rather than the whole song. The window follows the scroll as well
	// as the song: reading ahead by hand must show words, not spacer.
	textW := max(width-44, 40)
	off := a.lyricOffsets(c, tr, ly, fs, textW)
	at := func(y float32) int {
		return sort.Search(len(ly.lines), func(i int) bool { return off[i+1] > y })
	}
	lo := max(0, at(a.lyricScroll.Y)-lyricWindow/3)
	hi := min(len(ly.lines)-1, at(a.lyricScroll.Y+height)+lyricWindow/3)
	if cur >= 0 {
		// The sung line stays built, for the centering to read its place.
		lo = min(lo, max(0, cur-2))
		hi = max(hi, min(len(ly.lines)-1, cur+2))
	}
	list.Children(func() {
		ui.Column(c).Gap(npLyricGap).Children(func() {
			if lo > 0 {
				ui.Box(c.Key("np-lyric-skip-top")).Height(off[lo])
			}
			for i := lo; i <= hi; i++ {
				box := a.lyricLine(c, tr, ly, i, ly.lines[i], i == cur, fs, textW)
				if i == cur {
					sung = box
				}
			}
			if hi < len(ly.lines)-1 {
				ui.Box(c.Key("np-lyric-skip-bottom")).
					Height(off[len(ly.lines)] - off[hi+1])
			}
		})
	})

	// Where the line sung now sits is read from the frame before, which
	// tells how far the panel is from having it in its middle. A panel
	// that has only just been laid out has nothing to read yet, and asks
	// for another frame to read it in.
	if a.lyricAsk && cur >= 0 && sung.Valid() {
		if b, lb := sung.LayoutBounds(), list.LayoutBounds(); b.H > 0 && lb.H > 0 {
			y := b.Y - lb.Y + a.lyricScroll.Y + (b.H-lb.H)/2
			if math.Abs(float64(y-a.lyricAt)) > 0.5 {
				a.lyricAt = y
				if a.lyricFresh {
					// A panel that has only just come takes its place at
					// once: gliding there would be a second thing moving
					// while the page itself is still coming in.
					a.lyricScroll.Y = y
				} else {
					a.lyricScroll.ScrollTo(0, y, glide)
				}
			}
			a.lyricAsk = false
			a.lyricFresh = false
		} else if a.lyricTries < 4 {
			a.lyricTries++
			c.Invalidate()
		} else {
			a.lyricAsk = false
		}
	}
	// The growth is a scale over a layout that stands still, so the middle
	// the panel was brought to stays its middle: nothing to ask again.
}

// askLyrics says that the panel should bring the line being sung to its
// middle, which it does as soon as a frame has laid the lines out.
func (a *app) askLyrics() { a.lyricAsk, a.lyricTries = true, 0 }

// lyricWindow is how many lines on either side of the one being sung are
// built. A line leaving the window has long settled back to its resting
// size, so the cached heights the spacers stand on stay exact.
const lyricWindow = 12

// lyricOffsets is where each line starts in the panel's column, the gaps
// included: measured once per track, size and width, and kept, so that
// the spacers stand at the right height and the scroll can be told which
// line it is looking at.
func (a *app) lyricOffsets(c *ui.Context, tr Track, ly *lyrics, fs, textW float32) []float32 {
	key := tr.Path + "\x00" + strconv.FormatFloat(float64(fs), 'f', 2, 32)
	if off := a.lyrics.offsets[key]; off != nil {
		return off
	}
	off := make([]float32, len(ly.lines)+1)
	for i := range ly.lines {
		off[i+1] = off[i] + a.lyricSlot(c, tr, ly, fs, textW, i) + npLyricGap
	}
	a.lyrics.offsets[key] = off
	return off
}

// lyricLine is one line of the words: quiet while it is not the one being
// sung, bright and larger while it is, and a click on it goes to where it
// is sung. The growth is a scale, which paints without laying out: a font
// size that changes every frame would lay the panel out again on every
// frame of the growth, which costs more than the whole window can spare.
func (a *app) lyricLine(c *ui.Context, tr Track, ly *lyrics, i int, line lyricLine, sung bool, fs, textW float32) ui.Element {
	text := line.text
	if text == "" {
		text = "♪" // a rest in the words, as the song plays on
	}
	size, color := fs, lyricDim
	if sung {
		size, color = fs*npLyricSung, textPrimary
	}

	box := ui.Box(c.Key("np-lyric-"+strconv.Itoa(i))).FillWidth().
		Padding(6, 10).Radius(10).
		Focusable().Role(ui.RoleButton).Label(text)
	box.Background(box.AnimateColor("bg", stateFill(false, false, box.Hovered()), quick))
	// The size itself steps at once; the scale carries the eye from the
	// size the line was showing to the one it shows now, so the growth is
	// seen while the layout stands still.
	if was := ui.Local(box, "sung", func() bool { return false }); *was != sung {
		*was = sung
		if sung {
			box.Jump("k", 1/npLyricSung)
		} else {
			box.Jump("k", npLyricSung)
		}
	}
	k := box.AnimateTo("k", 1, settle)
	box.Scale(k, k)
	box.Children(func() {
		ui.Text(c, text).
			FontSize(size).
			TextColor(box.AnimateColor("color", color, fade))
	})
	if box.Clicked() && a.player != nil {
		a.seekTo(line.at)
	}
	return box
}

// lyricSlot is the height line i takes at its resting size, with the line
// box's padding: measured once per track, size and width, and kept, so
// that the lines outside the built window can stand as one spacer of the
// right height without being laid out. Lines show whole, however many
// lines of the panel they wrap to.
func (a *app) lyricSlot(c *ui.Context, tr Track, ly *lyrics, fs, textW float32, i int) float32 {
	key := tr.Path + "\x00" + strconv.FormatFloat(float64(fs), 'f', 2, 32)
	m := a.lyrics.heights[key]
	if m == nil {
		m = map[int]float32{}
		a.lyrics.heights[key] = m
	}
	if h, ok := m[i]; ok {
		return h
	}
	text := ly.lines[i].text
	if text == "" {
		text = "♪"
	}
	_, th := c.MeasureText(textW, ui.Span{Text: text, Size: fs})
	h := th + 12
	m[i] = h
	return h
}

// lyricsText shows words that carry no times, which cannot follow the song.
func (a *app) lyricsText(c *ui.Context, ly *lyrics) {
	ui.Scroll(c).Grow(1).MinHeight(0).Padding(4, 12).Scrollbars(false).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			for _, line := range strings.Split(ly.plain, "\n") {
				ui.Text(c, line).FontSize(16).TextColor(textSecondary)
			}
		})
	})
}
