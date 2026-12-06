package main

import "github.com/egoist/mygo/ui"

// Small Lucide-style glyphs kept inline so the app has no asset dependencies.
// The transport glyphs are filled, as Apple Music's are; the rest are
// stroked so that they stay quiet beside the artwork.
var (
	iconPlay  = svg(`<path d="M8 5.2v13.6a.6.6 0 0 0 .92.5l10.6-6.8a.6.6 0 0 0 0-1L8.92 4.7A.6.6 0 0 0 8 5.2z" fill="currentColor" stroke="none"/>`)
	iconPause = svg(
		`<rect x="6.5" y="5" width="4" height="14" rx="1.2" fill="currentColor" stroke="none"/>` +
			`<rect x="13.5" y="5" width="4" height="14" rx="1.2" fill="currentColor" stroke="none"/>`)
	iconPrevious = svg(
		`<path d="M19 5.3v13.4a.5.5 0 0 1-.8.4L7.6 12.4a.5.5 0 0 1 0-.8l10.6-6.7a.5.5 0 0 1 .8.4z" fill="currentColor" stroke="none"/>` +
			`<rect x="4.5" y="5" width="2.6" height="14" rx="1.1" fill="currentColor" stroke="none"/>`)
	iconNext = svg(
		`<path d="M5 5.3v13.4a.5.5 0 0 0 .8.4l10.6-6.7a.5.5 0 0 0 0-.8L5.8 4.9a.5.5 0 0 0-.8.4z" fill="currentColor" stroke="none"/>` +
			`<rect x="16.9" y="5" width="2.6" height="14" rx="1.1" fill="currentColor" stroke="none"/>`)

	iconShuffle = svg(`<path d="M2 18h1.4c1.3 0 2.5-.6 3.3-1.7l6.1-8.6c.7-1.1 2-1.7 3.3-1.7H22"/><path d="m18 2 4 4-4 4"/><path d="M2 6h1.9c1.5 0 2.9.9 3.6 2.2"/><path d="M22 18h-5.9c-1.3 0-2.6-.7-3.3-1.8l-.5-.8"/><path d="m18 14 4 4-4 4"/>`)
	iconRepeat  = svg(`<path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>`)

	iconVolume     = svg(`<path d="M11 5 6 9H3v6h3l5 4z"/><path d="M15 9a4 4 0 0 1 0 6"/><path d="M18 6a8 8 0 0 1 0 12"/>`)
	iconVolumeMute = svg(`<path d="M11 5 6 9H3v6h3l5 4z"/><path d="m22 9-6 6"/><path d="m16 9 6 6"/>`)

	iconHeart       = svg(`<path d="M19 14c1.5-1.5 3-3.2 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.8 0-3 .5-4.5 2-1.5-1.5-2.7-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4 3 5.5l7 7z"/>`)
	iconHeartFilled = svg(`<path d="M19 14c1.5-1.5 3-3.2 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.8 0-3 .5-4.5 2-1.5-1.5-2.7-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4 3 5.5l7 7z" fill="currentColor"/>`)

	iconChevronDown  = svg(`<path d="m6 9 6 6 6-6"/>`)
	iconChevronRight = svg(`<path d="m9 18 6-6-6-6"/>`)
	iconChevronLeft  = svg(`<path d="m15 18-6-6 6-6"/>`)

	iconMusic = svg(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
	iconDisc  = svg(`<circle cx="12" cy="12" r="10"/><circle cx="12" cy="12" r="2.6"/><path d="M6.2 12a5.8 5.8 0 0 1 1.7-4.1"/><path d="M17.8 12a5.8 5.8 0 0 1-1.7 4.1"/>`)
	iconMic   = svg(`<path d="M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3z"/><path d="M19 10v2a7 7 0 0 1-14 0v-2"/><path d="M12 19v3"/>`)
	iconClock = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 6.5V12l3.5 2"/>`)

	iconPlus   = svg(`<path d="M5 12h14"/><path d="M12 5v14"/>`)
	iconFolder = svg(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	iconTrash  = svg(`<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/>`)

	iconExpand = svg(`<path d="M15 3h6v6"/><path d="M9 21H3v-6"/><path d="M21 3l-7 7"/><path d="M3 21l7-7"/>`)

	// The playlist, as a list with a note beside it, and the cross that
	// closes what it opens.
	iconQueue = svg(
		`<path d="M21 15V6"/><path d="M18.5 18a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5Z"/>` +
			`<path d="M12 12H3"/><path d="M16 6H3"/><path d="M12 18H3"/>`)
	iconClose = svg(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)

	// The words of a song, as Apple Music's lyrics control: a speech
	// bubble holding a pair of quotation marks.
	iconLyrics = svg(
		`<path d="M7 3.5h10a4 4 0 0 1 4 4v5a4 4 0 0 1-4 4h-5.5L7 20.5v-4a4 4 0 0 1-4-4v-5a4 4 0 0 1 4-4z"/>` +
			`<circle cx="9.3" cy="10.2" r="1.6" fill="currentColor" stroke="none"/>` +
			`<path d="M7.7 10.6h3.2l-3.2 3.3z" fill="currentColor" stroke="none"/>` +
			`<circle cx="14.7" cy="10.2" r="1.6" fill="currentColor" stroke="none"/>` +
			`<path d="M13.1 10.6h3.2l-3.2 3.3z" fill="currentColor" stroke="none"/>`)
)

func svg(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}
