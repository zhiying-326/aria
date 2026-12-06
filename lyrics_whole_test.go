package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A long line shows whole in the narrow page, where the words take the
// cover's place and wrap to several lines: no two-line cap, no ellipsis.
func TestLongLyricLineShowsWholeInNarrowPage(t *testing.T) {
	a := library(3)
	a.expanded = true
	a.progress = 3
	long := "这是一行非常非常长的歌词，用来验证它不会被截断成两行加省略号，而是完整地换行显示出来给听众看，哪怕它需要四行"
	a.lyrics.byPath[a.tracks[a.current].Path] = &lyrics{
		lines:  []lyricLine{{at: 0, text: long}},
		source: "t",
	}
	tt := ui.NewTester(a.view, 700, 800)
	tt.Frame()
	if !tt.HasText(long) {
		t.Errorf("long line not shown whole in the narrow page; texts: %v", tt.Texts())
	}
}
