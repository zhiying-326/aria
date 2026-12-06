package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func benchApp(withLyrics bool) *app {
	a := library(6)
	a.expanded = true
	a.progress = 42
	if withLyrics {
		lines := make([]lyricLine, 120)
		for i := range lines {
			lines[i] = lyricLine{at: time.Duration(i*2) * time.Second, text: "这是第 " + itoa(i) + " 行歌词，稍微长一点以便换行测试"}
		}
		a.lyrics.byPath[a.tracks[a.current].Path] = &lyrics{lines: lines, source: "test"}
	}
	return a
}

func BenchmarkNowPlayingNoLyrics(b *testing.B) {
	a := benchApp(false)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	b.ResetTimer()
	for range b.N {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
}

func BenchmarkNowPlayingWithLyrics(b *testing.B) {
	a := benchApp(true)
	tt := ui.NewTester(a.view, 1440, 900)
	tt.Frame()
	b.ResetTimer()
	for range b.N {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
}
