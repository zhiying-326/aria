package main

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// currentTrack is the track the player holds, and whether there is one.
func (a *app) currentTrack() (Track, bool) {
	if a.current < 0 || a.current >= len(a.tracks) {
		return Track{}, false
	}
	return a.tracks[a.current], true
}

// currentCover is the full-size cover of the playing track, which may not
// have arrived yet.
func (a *app) currentCover() *cover {
	tr, ok := a.currentTrack()
	if !ok {
		return nil
	}
	return a.art.large(tr.Path)
}

// ambient is the color the window is washed with: the playing record's, or
// a neutral one while nothing plays.
func (a *app) ambient() ui.Color {
	if cv := a.currentCover(); cv != nil && cv.ambient != ui.Transparent {
		return cv.ambient
	}
	return ui.Hex("#3a3a40")
}

// playerBar is the floating bar of glass at the bottom of the window: what
// is playing on the left, the transport and the progress in the middle, and
// the volume, the playlist and the way into the now playing page on the
// right. A narrow window keeps the cover, the title, the transport and the
// way in, and lets the rest go.
func (a *app) playerBar(c *ui.Context) {
	tr, has := a.currentTrack()
	w, _ := c.Size()
	roomy := w >= 880  // room for the volume
	compact := w < 700 // room for little more than the transport

	bar := ui.Row(c).Absolute().
		Left(playerBarInset).Right(playerBarInset).Bottom(playerBarInset).
		Height(playerBarH).Shrink(0).AlignItems(ui.Center).Gap(16).
		Padding(0, 14).Radius(24).Material(glass.Glass{}).Transition(barMotion)

	bar.Children(func() {
		// The three columns share the bar evenly, so the transport stays in
		// the middle of the window however wide it is and however long a
		// title is.
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).AlignItems(ui.Center).Gap(12).Children(func() {
			cover := ui.Box(c).Size(48, 48).Shrink(0).Radius(artRadius+1).
				Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.45)).
				Focusable().Role(ui.RoleButton).Label("打开正在播放页面")
			cover.Children(func() {
				if has {
					coverArt(c, "bar", a.currentCover(), tr.albumKey(), 48, artRadius+1)
				} else {
					coverArt(c, "bar", nil, appTitle, 48, artRadius+1)
				}
			})
			if cover.Clicked() {
				a.expanded = true
			}

			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				if has {
					title := ui.Text(c, tr.Title).FontSize(13).Bold().
						TextColor(textPrimary).SingleLine().
						ContentTransition(ui.ContentTransition{Animation: &fade})
					if title.Truncated() {
						title.Tooltip(tr.Title)
					}
					ui.Text(c, tr.subtitle()).FontSize(12).TextColor(textSecondary).
						SingleLine().ContentTransition(ui.ContentTransition{Animation: &fade})
				} else {
					ui.Text(c, "没有正在播放的音乐").FontSize(13).Bold().
						TextColor(textPrimary).SingleLine()
					ui.Text(c, "添加本地音乐，开始聆听").FontSize(12).
						TextColor(textSecondary).SingleLine()
				}
			})

			if has && !compact {
				iconButton(c, "bar-like", a.likeIcon(tr.Path), "喜欢", 30,
					a.liked[tr.Path], true, func() { a.toggleLike(tr.Path) })
			}
		})

		// The transport over the progress bar. It takes a little more of the
		// bar than the columns beside it, which stay equal to each other so
		// that the transport holds the middle.
		ui.Column(c).Grow(1.35).Basis(0).MinWidth(0).Gap(1).AlignItems(ui.Stretch).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
				a.transport(c, "bar", 30, !compact)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(0, 4).Children(func() {
				ui.Text(c, clock(a.progress)).FontSize(11).TextColor(textTertiary).
					Width(38).TextAlign(ui.End).FontFeatures("tnum")
				a.progressSlider(c, "bar-seek")
				ui.Text(c, a.totalClock()).FontSize(11).TextColor(textTertiary).
					Width(38).FontFeatures("tnum")
			})
		})

		// The volume, the playlist and the way into the now playing page. A
		// narrow window gives this column no more room than its buttons take.
		right := ui.Row(c).AlignItems(ui.Center).Justify(ui.End).Gap(6)
		if compact {
			right.Shrink(0)
		} else {
			right.Grow(1).Basis(0).MinWidth(0)
		}
		right.Children(func() {
			if roomy {
				iconButton(c, "bar-mute", a.volumeIcon(), a.volumeLabel(), 30, a.muted, true, a.toggleMute)
				a.volumeSlider(c, "bar-volume").Width(96)
			}
			if has && !compact {
				iconButton(c, "bar-queue", iconQueue, "打开播放列表", 32, false, true, func() {
					a.expanded = true
					a.playlistOpen = true
				})
			}
			iconButton(c, "bar-expand", iconExpand, "打开正在播放页面", 32, false, has, func() {
				a.expanded = true
			})
		})
	})
}

// volumeSlider is the volume bar. Dragging it sets the player's volume at
// once, and turning it up from silence takes the mute off.
func (a *app) volumeSlider(c *ui.Context, key string) ui.Element {
	s := thinSlider(c.Key(key), &a.volume, 0, 100, "音量", sliderLook{
		track:     ui.RGBA(255, 255, 255, 0.18),
		fill:      ui.RGBA(255, 255, 255, 0.82),
		thickness: 4,
	})
	if s.Changed() {
		if a.muted && a.volume > 0 {
			a.muted = false
			a.volumeBeforeMute = a.volume
		}
		a.setVolume(a.volume)
	}
	return s
}

// transportSize is the size of the transport's buttons that fits a column
// of width DIPs: four buttons and the play one a third larger, with gaps
// of half a button between them.
func transportSize(width float32) float32 {
	return min(max(width/7.1, 22), 40)
}

// transport is the row of playback controls: shuffle, back, play or pause,
// forward and repeat. The keys are prefixed so that the bar's transport and
// the now playing page's are told apart. A narrow bar leaves the shuffle
// and the repeat out, which the now playing page still has.
func (a *app) transport(c *ui.Context, prefix string, size float32, full bool) {
	hasTracks := len(a.tracks) > 0

	if full {
		iconButton(c, prefix+"-shuffle", iconShuffle, "随机播放", size, a.shuffle, hasTracks, func() {
			a.shuffle = !a.shuffle
			a.save()
		})
	}
	iconButton(c, prefix+"-prev", iconPrevious, "上一首", size, false, hasTracks, a.prev)

	// Play or pause is the one control that is always reachable: with
	// nothing loaded it starts the playlist.
	play := ui.ButtonBase(c.Key(prefix+"-play")).Size(size*1.3, size*1.3).
		Radius(size * 0.65).Label("播放或暂停").Shrink(0)
	play.Background(play.AnimateColor("bg", stateFill(false, play.Pressed(), play.Hovered()), quick))
	play.Center().Children(func() {
		playingGlyph(c, a.playing(), size*0.62)
	})
	if play.Clicked() {
		a.toggle()
	}

	iconButton(c, prefix+"-next", iconNext, "下一首", size, false, hasTracks, a.next)
	if full {
		iconButton(c, prefix+"-repeat", iconRepeat, a.repeatLabel(), size,
			a.repeat != repeatOff, hasTracks, a.cycleRepeat)
	}
}

// progressSlider is the bar showing how far the track has played. Dragging
// it seeks, and the position follows the pointer at once.
func (a *app) progressSlider(c *ui.Context, key string) ui.Element {
	total := 0.0
	if a.player != nil {
		total = a.player.duration().Seconds()
	}
	seek := thinSlider(c.Key(key), &a.progress, 0, math.Max(total, 0.001), "播放进度", sliderLook{
		track:     ui.RGBA(255, 255, 255, 0.18),
		fill:      ui.RGBA(255, 255, 255, 0.88),
		thickness: 4,
	})
	seek.Grow(1).MinWidth(0)
	if a.player == nil {
		seek.Disabled(true)
	}
	// While the pointer holds the bar, the position is the pointer's: the
	// player's own is not read over it, and the sound stands still — a
	// scrub. Decoding every place the pointer passes would pay the
	// decoder's finding cost again and again; the jump happens once, when
	// the pointer lets go.
	was := a.seeking
	a.seeking = seek.Pressed()
	if a.player != nil {
		if a.seeking && !was {
			a.scrubResume = a.playing()
			if a.scrubResume {
				a.player.pause()
				a.setNowPlaying(mygo.PlaybackPaused)
				mygo.NowPlaying.Sync()
			}
			a.lastSeek = time.Now()
		}
		if !a.seeking && was {
			a.seekTo(secondsToDuration(a.progress))
		}
	}
	// A notice of our own write-back is not a new ask; a key on the bar is.
	if seek.Changed() && a.player != nil && !a.seeking && a.progress != a.askedProgress {
		a.seekTo(secondsToDuration(a.progress))
	}
	return seek
}

// totalClock is the length of the playing track, as the bar shows it.
func (a *app) totalClock() string {
	if a.player == nil {
		return "0:00"
	}
	return clock(a.player.duration().Seconds())
}

// remainingClock is how long the playing track has to go, as the now
// playing page shows it: a minus, then the time.
func (a *app) remainingClock() string {
	if a.player == nil {
		return "-0:00"
	}
	return "-" + clock(a.player.duration().Seconds()-a.progress)
}

// likeIcon is the heart of the favorite control, filled while the track is
// a favorite.
func (a *app) likeIcon(path string) *ui.SVG {
	if a.liked[path] {
		return iconHeartFilled
	}
	return iconHeart
}

// volumeIcon is the speaker of the volume control: muted, or showing sound.
func (a *app) volumeIcon() *ui.SVG {
	if a.muted || a.volume <= 0 {
		return iconVolumeMute
	}
	return iconVolume
}

func (a *app) volumeLabel() string {
	if a.muted || a.volume <= 0 {
		return "取消静音"
	}
	return "静音"
}

func (a *app) repeatLabel() string {
	switch a.repeat {
	case repeatAll:
		return "重复播放全部"
	case repeatOne:
		return "重复播放一首"
	default:
		return "不重复"
	}
}
