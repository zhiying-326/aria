package main

import (
	"strings"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// detail is an album or an artist opened from its section: its cover and
// name over the tracks it holds.
type detail struct {
	kind   string // "album" or "artist"
	name   string
	sub    string
	tracks []int
	// coverPath is the file whose picture stands for the album or artist.
	coverPath string
}

// content is the library beside the sidebar: a floating header over rows
// that scroll under it, so the list never ends at a hard edge.
func (a *app) content(c *ui.Context) {
	ui.Box(c).Grow(1).MinWidth(0).Clip().Children(func() {
		a.body(c)
		a.header(c)
	})
}

// headerTitle is the name of what the content shows.
func (a *app) headerTitle() string {
	if a.detail != nil {
		return a.detail.name
	}
	switch a.section {
	case sectionAlbums:
		return "专辑"
	case sectionArtists:
		return "艺人"
	case sectionRecent:
		return "最近添加"
	default:
		return "歌曲"
	}
}

// header is the strip over the content: its title, and the actions that
// change the library. It frosts the rows that scroll beneath it.
func (a *app) header(c *ui.Context) {
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(headerHeight + 18).PassThrough().
		Material(glass.Blur{Radius: 16, Mask: &ui.LinearGradient{
			From: ui.RGB(0, 0, 0), To: ui.Transparent, Angle: 180, Start: 0.5, End: 1,
		}})

	// The window controls sit over the top-right corner of the window, where
	// this row ends: the actions keep clear of the room they take.
	bar := c.TitleBar()
	w, _ := c.Size()
	// A narrow window keeps the actions as icons alone, so that the title
	// keeps its room, and leaves the title out where they leave it none.
	room := w - sidebarWidth
	icons := room < 560

	ui.Row(c).Absolute().Top(0).Left(0).Right(0).Height(headerHeight).Shrink(0).
		AlignItems(ui.Center).Gap(8).Padding(0, max(20, bar.Right+12), 0, 24).DragWindow().Children(func() {
		if a.detail != nil {
			iconButton(c, "detail-back", iconChevronLeft, "返回", 32, false, true, func() {
				a.detail = nil
			})
		}
		if room >= 420 {
			// The title takes the room the actions leave it, and is cut
			// short rather than pushing them out of the row. It gives way
			// to the next name rather than replacing it outright.
			title := ui.Text(c, a.headerTitle()).FontSize(22).Bold().TextColor(textPrimary).
				SingleLine().Grow(1).MinWidth(0).
				ContentTransition(ui.ContentTransition{Animation: &fade})
			if title.Truncated() {
				title.Tooltip(a.headerTitle())
			}
		} else {
			ui.Spacer(c)
		}
		if icons {
			iconButton(c, "add-files", iconPlus, "添加音乐", 32, false, true, func() { a.pickFiles(false) })
			iconButton(c, "add-folder", iconFolder, "添加文件夹", 32, false, true, func() { a.pickFiles(true) })
		} else {
			barButton(c, "add-files", iconPlus, "添加音乐", func() { a.pickFiles(false) })
			barButton(c, "add-folder", iconFolder, "添加文件夹", func() { a.pickFiles(true) })
		}
		iconButton(c, "clear-list", iconTrash, "清空播放列表", 32, false, len(a.tracks) > 0, func() {
			a.clear()
		})
	})
}

// body is what the header floats over. One view gives way to the next as
// the sidebar or a card chooses another, so that the content never cuts.
func (a *app) body(c *ui.Context) {
	ui.Box(c.Key(a.bodyKey())).Fill().Transition(viewMotion).Children(func() {
		switch {
		case a.detail != nil:
			a.detailView(c)
		case a.section == sectionAlbums:
			a.albumsView(c)
		case a.section == sectionArtists:
			a.artistsView(c)
		default:
			a.trackList(c, a.sectionRows(), nil)
		}
	})
}

// bodyKey tells the views of the library apart, so that each keeps the
// state of its own as it comes and goes.
func (a *app) bodyKey() string {
	if a.detail != nil {
		return a.detail.kind + ":" + a.detail.name
	}
	return a.section
}

// matches reports whether a track is shown under the search field's query.
func (a *app) matches(tr Track) bool {
	q := strings.TrimSpace(strings.ToLower(a.query))
	if q == "" {
		return true
	}
	return strings.Contains(strings.ToLower(tr.Title), q) ||
		strings.Contains(strings.ToLower(tr.Artist), q) ||
		strings.Contains(strings.ToLower(tr.Album), q)
}

// sectionRows is the playlist, in the order and to the extent the current
// section lists it.
func (a *app) sectionRows() []int {
	var rows []int
	if a.section == sectionRecent {
		// The playlist grows at its end, so the newest tracks are the last
		// ones; show them first, and no more than a screenful or two.
		const recentLimit = 60
		for i := len(a.tracks) - 1; i >= 0 && len(rows) < recentLimit; i-- {
			if a.matches(a.tracks[i]) {
				rows = append(rows, i)
			}
		}
		return rows
	}
	for i, tr := range a.tracks {
		if a.matches(tr) {
			rows = append(rows, i)
		}
	}
	return rows
}

// syncListScope starts the list afresh when it shows another set of rows,
// so that it forgets the row chosen and the place it was scrolled to.
func (a *app) syncListScope(scope string) {
	if scope != a.listScope {
		a.list = ui.ListState{}
		a.listScope = scope
	}
}

// trackList lists the tracks at rows. A header, when given, is the list's
// first row, so that it scrolls away with the tracks under the floating
// header above.
func (a *app) trackList(c *ui.Context, rows []int, head func(*ui.Context)) {
	scope := a.section
	if a.detail != nil {
		scope = a.detail.kind + ":" + a.detail.name
	}
	a.syncListScope(scope)

	lead := 0
	if head != nil {
		lead = 1
	}
	a.list.Key = func(i int) any {
		if i < lead {
			return "detail-header"
		}
		return a.tracks[rows[i-lead]].Path
	}
	a.list.Label = func(i int) string {
		if i < lead {
			return a.headerTitle()
		}
		return a.tracks[rows[i-lead]].Title
	}

	width, _ := c.Size()
	wide := width-sidebarWidth >= 780

	list := ui.List(c, &a.list, len(rows)+lead).Fill().
		Padding(headerHeight+6, 12, contentBottom, 12).Gap(2).
		ScrollbarInsets(headerHeight, 0, contentBottom, 0)
	list.Rows(func(row ui.ListRow) {
		if row.Index < lead {
			head(row.Context)
			return
		}
		a.trackRow(row, rows[row.Index-lead], wide)
	})
	list.Children(func() {
		if len(rows) == 0 {
			a.emptyState(c, len(a.tracks) == 0)
		}
	})
}

// trackRow is one song: its cover, its title over its artist and album, and
// its length. The row that is playing is tinted and marked; the rows around
// it stay quiet, so that the eye finds the playing song at once.
func (a *app) trackRow(row ui.ListRow, idx int, wide bool) {
	c := row.Context
	tr := a.tracks[idx]
	// The track that is loaded stays marked while it is paused or stopped,
	// as it does in Apple Music.
	playing := idx == a.current

	box := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).
		Padding(7, 10).Radius(9)
	box.Background(box.AnimateColor("bg", stateFill(playing, row.Pressed(), row.Hovered()), quick))
	box.Children(func() {
		coverView(c, a.art.thumb(tr.Path), tr.albumKey(), rowArtSize, artRadius)

		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			title := ui.Text(c, tr.Title).FontSize(14).TextColor(textPrimary).SingleLine()
			if playing {
				title.TextColor(ui.Hex(amAccent)).Bold()
			}
			ui.Text(c, tr.subtitle()).FontSize(12).TextColor(textSecondary).SingleLine()
		})

		if wide {
			// The columns of a wide window, as Apple Music's songs table
			// lays them out.
			ui.Text(c, tr.artistName()).FontSize(13).TextColor(textSecondary).
				Width(150).SingleLine()
			ui.Text(c, tr.Album).FontSize(13).TextColor(textSecondary).
				Width(170).SingleLine()
		}

		if playing {
			playingBars(c, 14, a.playing())
		}
		ui.Text(c, formatDuration(tr.Duration)).FontSize(12).TextColor(textTertiary).
			Width(46).TextAlign(ui.End).FontFeatures("tnum")
	})

	if box.RowClicked() {
		a.play(idx)
	}

	// Right-clicking a song offers what can be done with it, as in Apple
	// Music. A choice that takes the row out of the playlist is applied once
	// the list has finished building.
	box.ContextMenu(func(m *ui.Menu) {
		if m.Item("播放").Chosen() {
			a.play(idx)
		}
		m.Separator()
		if m.Item("从播放列表移除").Chosen() {
			a.remove(idx)
		}
	})
}

// detailView shows an album or an artist: its cover and name at the top,
// then its tracks.
func (a *app) detailView(c *ui.Context) {
	d := a.detail
	a.trackList(c, d.tracks, func(c *ui.Context) {
		cv := a.art.thumb(d.coverPath)
		ui.Row(c).FillWidth().AlignItems(ui.End).Gap(22).Padding(18, 14, 22, 14).Children(func() {
			ui.Box(c).Size(168, 168).Shrink(0).Radius(artRadiusLarge).
				Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.5)).Children(func() {
				coverView(c, cv, d.name, 168, artRadiusLarge)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, kindLabel(d.kind)).FontSize(12).Bold().
					TextColor(textTertiary).LetterSpacing(1)
				ui.Text(c, d.name).FontSize(30).Bold().TextColor(textPrimary).
					MaxLines(2).Balance()
				ui.Text(c, d.sub).FontSize(14).TextColor(textSecondary).SingleLine()
				ui.Box(c).Height(6)
				ui.Row(c).Gap(10).Children(func() {
					pillButton(c, "detail-play", iconPlay, "播放", 40, func() {
						if len(d.tracks) > 0 {
							a.play(d.tracks[0])
						}
					})
					barButton(c, "detail-shuffle", iconShuffle, "随机播放", func() {
						if len(d.tracks) == 0 {
							return
						}
						a.shuffle = true
						a.play(d.tracks[0])
						a.advance(true)
					})
				})
			})
		})
	})
}

func kindLabel(kind string) string {
	if kind == "artist" {
		return "艺人"
	}
	return "专辑"
}

// albumsView is the library's albums as a grid of covers.
func (a *app) albumsView(c *ui.Context) {
	albums := groupAlbums(a.tracks)
	ui.Scroll(c).Fill().
		Padding(headerHeight+10, 20, contentBottom, 20).
		ScrollbarInsets(headerHeight, 0, contentBottom, 0).Children(func() {
		var shown int
		ui.Row(c).Wrap().GapX(18).GapY(20).Children(func() {
			for _, g := range albums {
				if !a.matchesGroup(g) {
					continue
				}
				shown++
				a.albumCard(c, g)
			}
		})
		if shown == 0 {
			a.emptyState(c, len(a.tracks) == 0)
		}
	})
}

// matchesGroup reports whether an album or an artist is shown under the
// search field's query.
func (a *app) matchesGroup(g group) bool {
	q := strings.TrimSpace(strings.ToLower(a.query))
	if q == "" {
		return true
	}
	return strings.Contains(strings.ToLower(g.name), q) ||
		strings.Contains(strings.ToLower(g.detail), q)
}

// albumCard is one album: its cover, its name and its artist. A click opens
// it.
func (a *app) albumCard(c *ui.Context, g group) {
	const cardArt = 156
	// The card is told apart by its own album, so that the fill under the
	// pointer stays with the card it belongs to as the search narrows the
	// grid and the cards take other places.
	card := ui.Column(c.Key(g.name)).Width(cardArt + 20).Shrink(0).Gap(8).Padding(10).Radius(14).
		Focusable().Role(ui.RoleButton).Label(g.name)
	card.Background(card.AnimateColor("bg", stateFill(false, card.Pressed(), card.Hovered()), quick))
	card.Children(func() {
		ui.Box(c).Size(cardArt, cardArt).Radius(artRadiusLarge).
			Shadow(0, 10, 26, 0, ui.RGBA(0, 0, 0, 0.5)).Children(func() {
			coverView(c, a.art.thumb(g.coverPath), g.name, cardArt, artRadiusLarge)
		})
		ui.Column(c).Gap(1).Children(func() {
			ui.Text(c, g.name).FontSize(13).Bold().TextColor(textPrimary).SingleLine()
			ui.Text(c, g.detail).FontSize(12).TextColor(textSecondary).SingleLine()
		})
	})
	if card.Clicked() {
		a.openDetail(detail{
			kind: "album", name: g.name, sub: g.detail,
			tracks: g.tracks, coverPath: g.coverPath,
		})
	}
}

// artistsView lists the library's artists, each with the cover of the first
// track they play on.
func (a *app) artistsView(c *ui.Context) {
	artists := groupArtists(a.tracks)
	a.syncListScope("artists")

	var shown []group
	for _, g := range artists {
		if a.matchesGroup(g) {
			shown = append(shown, g)
		}
	}
	a.list.Key = func(i int) any { return shown[i].name }
	a.list.Label = func(i int) string { return shown[i].name }

	list := ui.List(c, &a.list, len(shown)).Fill().
		Padding(headerHeight+6, 12, contentBottom, 12).Gap(2).
		ScrollbarInsets(headerHeight, 0, contentBottom, 0)
	list.Rows(func(row ui.ListRow) {
		g := shown[row.Index]
		c := row.Context
		box := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).
			Padding(8, 10).Radius(9)
		box.Background(box.AnimateColor("bg", stateFill(false, row.Pressed(), row.Hovered()), quick))
		box.Children(func() {
			coverView(c, a.art.thumb(g.coverPath), g.name, rowArtSize, artRadius)
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, g.name).FontSize(14).TextColor(textPrimary).SingleLine()
				ui.Text(c, g.detail).FontSize(12).TextColor(textSecondary).SingleLine()
			})
			ui.Icon(c, iconChevronRight).FontSize(14).TextColor(textTertiary)
		})
		if box.RowClicked() {
			a.openDetail(detail{
				kind: "artist", name: g.name, sub: g.detail,
				tracks: g.tracks, coverPath: g.coverPath,
			})
		}
	})
	list.Children(func() {
		if len(shown) == 0 {
			a.emptyState(c, len(a.tracks) == 0)
		}
	})
}

// openDetail shows an album or an artist.
func (a *app) openDetail(d detail) {
	a.detail = &d
	a.query = ""
}

// emptyState is what a view with nothing to list shows: a way in, when the
// library is empty, and a plain note when a search found nothing. It comes
// and goes with the rows around it rather than cutting in.
func (a *app) emptyState(c *ui.Context, libraryEmpty bool) {
	key := "empty-search"
	if libraryEmpty {
		key = "empty-library"
	}
	ui.Column(c.Key(key)).FillWidth().Padding(72, 24).Gap(10).AlignItems(ui.Center).
		Transition(viewMotion).Children(func() {
		ui.Icon(c, iconMusic).FontSize(40).TextColor(textTertiary)
		if libraryEmpty {
			ui.Text(c, "还没有音乐").FontSize(17).Bold().TextColor(textPrimary)
			ui.Text(c, "添加本地音乐文件或文件夹，开始聆听").FontSize(13).TextColor(textSecondary)
			ui.Box(c).Height(6)
			pillButton(c, "empty-add", iconPlus, "添加音乐", 38, func() { a.pickFiles(false) })
		} else {
			ui.Text(c, "没有找到匹配的音乐").FontSize(15).TextColor(textSecondary)
		}
	})
}
