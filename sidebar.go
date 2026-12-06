package main

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// The sections of the library the sidebar chooses among.
const (
	sectionSongs   = "songs"
	sectionAlbums  = "albums"
	sectionArtists = "artists"
	sectionRecent  = "recent"
)

// sidebar is the source list: the search field over the library's sections.
// It is a pane of glass, so the playing record's color shows through it,
// and the window controls sit over its top.
func (a *app) sidebar(c *ui.Context) {
	bar := c.TitleBar()
	pane := ui.Column(c).Width(sidebarWidth).Shrink(0).
		Padding(bar.Bottom+6, 10, contentBottom, 10).
		Gap(8).
		Material(glass.Glass{Clarity: 0.3})

	pane.Children(func() {
		ui.Row(c).Height(34).Shrink(0).AlignItems(ui.Center).Padding(0, 10).
			DragWindow().Children(func() {
			ui.Text(c, appTitle).FontSize(21).Bold().TextColor(textPrimary)
			ui.Spacer(c)
			ui.Text(c, "音乐").FontSize(12).TextColor(textTertiary)
		})

		// The field filters the view as the user types; the views read
		// a.query as they build.
		ui.SearchField(c.Key("search"), &a.query).
			Placeholder("搜索").Label("搜索音乐")

		nav := ui.Sidebar(c, &a.section, func() {
			ui.SidebarSection(c, "资料库", nil, func() {
				ui.SidebarItem(c, sectionSongs, iconMusic, "歌曲")
				ui.SidebarItem(c, sectionAlbums, iconDisc, "专辑")
				ui.SidebarItem(c, sectionArtists, iconMic, "艺人")
				ui.SidebarItem(c, sectionRecent, iconClock, "最近添加")
			})
		}).Grow(1).Label("资料库")
		// The list draws no background of its own, so that the pane of glass
		// under it reads as one surface from the window controls down to the
		// status line.
		nav.Background(ui.Transparent)
		nav.OnChange(func() { a.openSection(a.section) })

		// The status line takes the room under the list, where a source list
		// keeps its footer. Its line gives way to the next rather than
		// replacing it outright.
		ui.Box(c).Shrink(0).Padding(6, 10).Children(func() {
			switch {
			case a.busy:
				ui.Text(c, "正在读取音乐…").FontSize(11).TextColor(textSecondary).SingleLine().
					ContentTransition(ui.ContentTransition{Animation: &fade})
			case a.status != "":
				ui.Text(c, a.status).FontSize(11).TextColor(textTertiary).SingleLine().
					ContentTransition(ui.ContentTransition{Animation: &fade})
			default:
				ui.Textf(c, "%d 首歌曲", len(a.tracks)).FontSize(11).TextColor(textTertiary).SingleLine().
					ContentTransition(ui.ContentTransition{Animation: &fade})
			}
		})
	})
}

// openSection shows a section of the library from its top, forgetting the
// album or artist that was open and where the list was scrolled to.
func (a *app) openSection(section string) {
	a.section = section
	a.detail = nil
	a.resetList()
}

// resetList starts the list afresh, so that it forgets the row chosen and
// the place it was scrolled to when it shows another set of rows.
func (a *app) resetList() {
	a.list = ui.ListState{}
	a.listScope = ""
}
