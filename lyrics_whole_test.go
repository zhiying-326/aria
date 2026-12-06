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

// Toggling the words while paused still glides them in: the motion is
// the point of the panel, not a cost to skip when the GPU is idle.
func TestLyricsToggleGlidesWhilePaused(t *testing.T) {
	a := library(3)
	a.expanded = true
	a.progress = 4
	lines := make([]lyricLine, 8)
	for i := range lines {
		lines[i] = lyricLine{at: time.Duration(i*2) * time.Second, text: "滑动第 " + itoa(i) + " 行"}
	}
	a.lyrics.byPath[a.tracks[a.current].Path] = &lyrics{lines: lines, source: "t"}
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	if err := tt.Click("显示或隐藏歌词"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("显示或隐藏歌词"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	r1, ok := tt.Find("滑动第 2 行")
	if !ok {
		t.Fatal("the words did not come back")
	}
	for range 8 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	r2, ok := tt.Find("滑动第 2 行")
	if !ok {
		t.Fatal("the words went away")
	}
	if r1.X == r2.X {
		t.Errorf("the words panel did not glide: x stayed %v", r1.X)
	}
}
