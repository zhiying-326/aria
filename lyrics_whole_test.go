package main

import (
	"testing"
	"time"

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

// Scrolling the words by hand shows the words scrolled to: the built
// window follows the scroll, not only the line being sung.
func TestScrollingLyricsByHandShowsTheWords(t *testing.T) {
	a := library(3)
	a.expanded = true
	a.progress = 0
	lines := make([]lyricLine, 60)
	for i := range lines {
		lines[i] = lyricLine{at: time.Duration(i*4) * time.Second, text: "手工滚动第 " + itoa(i) + " 行"}
	}
	a.lyrics.byPath[a.tracks[a.current].Path] = &lyrics{lines: lines, source: "t"}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	for range 6 {
		tt.Scroll(1000, 450, 0, 300)
		tt.Frame()
	}
	if !tt.HasText("手工滚动第 40 行") {
		t.Errorf("the words scrolled to are not shown; texts: %v", tt.Texts())
	}
}
