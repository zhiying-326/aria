package main

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// The playlist's panel: how wide it is, and how far it stands from the
// window's edge.
const (
	plWidth  = 400
	plInset  = 16
	plRadius = 20
)

// playlistPanel is the playlist over the now playing page: every track in
// the order it plays, the one playing marked, a click away from playing, a
// drag away from another place, and a button away from leaving it.
func (a *app) playlistPanel(c *ui.Context) {
	w, _ := c.Size()
	bar := c.TitleBar()

	// A press anywhere else closes it.
	backdrop := ui.ButtonBase(c.Key("np-pl-backdrop")).Absolute().Fill().
		Background(ui.RGBA(0, 0, 0, 0.38)).Label("关闭播放列表").
		Transition(backdropMotion)
	if backdrop.Clicked() {
		a.playlistOpen = false
	}

	panel := ui.Column(c.Key("np-pl")).Absolute().
		Top(bar.Bottom + 8).Bottom(plInset).Right(plInset).
		Width(min(plWidth, w-2*plInset)).Radius(plRadius).Clip().
		Material(glass.Glass{}).Transition(panelMotion)
	panel.Children(func() {
		ui.Row(c).Height(52).Shrink(0).AlignItems(ui.Center).Gap(8).
			Padding(0, 8, 0, 18).Children(func() {
			ui.Text(c, "播放列表").FontSize(15).Bold().TextColor(textPrimary)
			ui.Textf(c, "%d 首", len(a.tracks)).FontSize(12).TextColor(textTertiary)
			ui.Spacer(c)
			iconButton(c, "np-pl-close", iconClose, "关闭", 32, false, true, func() {
				a.playlistOpen = false
			})
		})

		a.playlistList(c)

		ui.Row(c).Height(48).Shrink(0).AlignItems(ui.Center).Gap(6).
			Padding(0, 10, 0, 12).Children(func() {
			barButton(c, "pl-add", iconPlus, "添加音乐", func() { a.pickFiles(false) })
			ui.Spacer(c)
			barButton(c, "pl-clear", iconTrash, "清空", func() { a.clear() })
		})
	})
}

// playlistList is the playlist's rows. Rows keep their identity by their
// path, so that the list holds its place and glides its rows as one leaves
// or moves to another place.
func (a *app) playlistList(c *ui.Context) {
	a.plist.Key = func(i int) any { return a.tracks[i].Path }
	a.plist.Label = func(i int) string { return a.tracks[i].Title }
	a.plist.MoveAnimation = &glide
	a.plist.Reorder = func(rows []int, to int) { a.moveTracks(rows, to) }

	// Taking a track out changes what the list shows, so it waits until
	// the list has finished building.
	removed := -1
	list := ui.List(c, &a.plist, len(a.tracks)).Grow(1).MinHeight(0).
		Padding(2, 8, 6, 8).Gap(2)
	list.Rows(func(row ui.ListRow) {
		if i := a.playlistRow(row); i >= 0 {
			removed = i
		}
	})
	list.Children(func() {
		if len(a.tracks) == 0 {
			ui.Text(c, "播放列表是空的").FontSize(13).TextColor(textSecondary).
				FillWidth().Padding(28, 12).TextAlign(ui.Center)
		}
	})
	if removed >= 0 {
		a.remove(removed)
	}
}

// playlistRow is one track of the playlist: its cover, its title over its
// artist, and its length, with a button that takes it out while the
// pointer is over the row. A click plays it and a drag moves it; it
// returns the row's index when the button took it out, -1 otherwise.
func (a *app) playlistRow(row ui.ListRow) int {
	c := row.Context
	i := row.Index
	tr := a.tracks[i]
	// The track that is loaded stays marked while it is paused or stopped,
	// as it does in Apple Music.
	playing := i == a.current

	box := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(6, 8).Radius(10)
	box.Background(box.AnimateColor("bg", stateFill(playing, row.Pressed(), row.Hovered()), quick))
	removed := -1
	box.Children(func() {
		coverView(c, a.art.thumb(tr.Path), tr.albumKey(), 36, artRadius)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			title := ui.Text(c, tr.Title).FontSize(13).TextColor(textPrimary).SingleLine()
			if playing {
				title.TextColor(ui.Hex(amAccent)).Bold()
			}
			if title.Truncated() {
				title.Tooltip(tr.Title)
			}
			ui.Text(c, tr.subtitle()).FontSize(11).TextColor(textSecondary).SingleLine()
		})
		if playing {
			playingBars(c, 13, a.playing())
		}
		if a.playlistRemove(c, tr.Path, row.Hovered()) {
			removed = i
		}
		ui.Text(c, formatDuration(tr.Duration)).FontSize(11).TextColor(textTertiary).
			Width(40).TextAlign(ui.End).FontFeatures("tnum")
	})

	if box.RowClicked() {
		a.play(i)
	}
	box.ContextMenu(func(m *ui.Menu) {
		if m.Item("播放").Chosen() {
			a.play(i)
		}
		if m.Item("下一首播放").Chosen() {
			a.playNext(i)
		}
		m.Separator()
		if m.Item("从播放列表移除").Chosen() {
			a.remove(i)
		}
	})
	return removed
}

// playlistRemove is the button that takes a track out of the playlist. It
// shows while the pointer is over the row and takes no press while it is
// away, so that the row under it is clicked as any other. Its identity is
// the track's path, so its fade follows the track as the rows move.
func (a *app) playlistRemove(c *ui.Context, path string, hovered bool) bool {
	shown := float32(0)
	if hovered {
		shown = 1
	}
	b := ui.ButtonBase(c.Key("pl-remove-" + path)).Size(26, 26).Radius(13).
		Label("从播放列表移除")
	b.Opacity(b.AnimateTo("o", shown, quick)).IgnoreInput(!hovered)
	b.Background(b.AnimateColor("bg", stateFill(false, false, b.Hovered()), quick))
	b.Center().Children(func() {
		ui.Icon(c, iconClose).FontSize(13).TextColor(textSecondary)
	})
	return b.Clicked()
}
