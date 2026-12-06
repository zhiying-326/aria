package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseLyricsReadsStamps(t *testing.T) {
	l := parseLyrics("[ti:After Hours]\n[00:21.17]Thought I almost died\n[00:24.700]Fightin' for my life\n[00:50.36]\n")
	if l == nil || !l.timed() {
		t.Fatalf("parseLyrics = %+v, want timed lines", l)
	}
	if len(l.lines) != 3 {
		t.Fatalf("got %d lines, want 3", len(l.lines))
	}
	if l.lines[0].at != 21170*time.Millisecond {
		t.Errorf("first line at %v, want 21.17s", l.lines[0].at)
	}
	if l.lines[1].at != 24700*time.Millisecond {
		t.Errorf("second line at %v, want 24.7s", l.lines[1].at)
	}
	if l.lines[2].text != "" {
		t.Errorf("third line = %q, want the rest between words", l.lines[2].text)
	}
}

func TestParseLyricsRepeatsAndOffsets(t *testing.T) {
	// A line sung twice carries both stamps, and the offset shifts them all.
	l := parseLyrics("[offset:+1000]\n[00:10.00][00:20.00]again\n")
	if l == nil || len(l.lines) != 2 {
		t.Fatalf("parseLyrics = %+v, want two lines", l)
	}
	if l.lines[0].at != 9*time.Second || l.lines[1].at != 19*time.Second {
		t.Errorf("lines at %v and %v, want 9s and 19s", l.lines[0].at, l.lines[1].at)
	}
}

func TestParseLyricsKeepsPlainWords(t *testing.T) {
	l := parseLyrics("消失的光阴散在风里\n仿佛想不起再面对\n")
	if l == nil {
		t.Fatal("parseLyrics = nil, want the plain words")
	}
	if l.timed() {
		t.Error("plain words should not be timed")
	}
	if l.plain == "" {
		t.Error("plain words are empty")
	}
	if parseLyrics("[ti:only a tag]\n\n") != nil {
		t.Error("a text with nothing but tags should parse to nil")
	}
}

func TestLyricsIndexAt(t *testing.T) {
	l := parseLyrics("[00:10.00]first\n[00:20.00]second\n")
	cases := []struct {
		pos  time.Duration
		want int
	}{
		{0, -1},
		{9 * time.Second, -1},
		{10 * time.Second, 0},
		{19 * time.Second, 0},
		{20 * time.Second, 1},
		{time.Hour, 1},
	}
	for _, tc := range cases {
		if got := l.indexAt(tc.pos); got != tc.want {
			t.Errorf("indexAt(%v) = %d, want %d", tc.pos, got, tc.want)
		}
	}
	if (*lyrics)(nil).indexAt(time.Second) != -1 {
		t.Error("no lyrics should have no line")
	}
}

func TestNormNameIgnoresEditionNotes(t *testing.T) {
	if normName("After Hours (Remastered 2020)") != normName("after hours") {
		t.Errorf("normName kept the note: %q", normName("After Hours (Remastered 2020)"))
	}
	if normName("友情岁月（电影《古惑仔》主题曲）") != normName("友情岁月") {
		t.Errorf("normName kept the note: %q", normName("友情岁月（电影《古惑仔》主题曲）"))
	}
}

func TestMatchScore(t *testing.T) {
	tr := Track{Title: "After Hours", Artist: "The Weeknd", Duration: 361 * time.Second}
	if s := matchScore(tr, "After Hours", "The Weeknd", 361*time.Second); s < 1.3 {
		t.Errorf("the same song scored %v, want the top score", s)
	}
	// The title alone is enough, which is what matching by song name means.
	if s := matchScore(tr, "After Hours", "Someone Else", 361*time.Second); s <= 0 {
		t.Errorf("the same title scored %v, want a match", s)
	}
	if s := matchScore(tr, "Blinding Lights", "The Weeknd", 200*time.Second); s != 0 {
		t.Errorf("another song scored %v, want 0", s)
	}
	// A live cut of the same song is not this track's words.
	if s := matchScore(tr, "After Hours", "The Weeknd", 500*time.Second); s != 0 {
		t.Errorf("another cut scored %v, want 0", s)
	}
}

func TestLocalLyricsReadsTheFileBesideTheTrack(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "song.mp3")
	if err := os.WriteFile(path, []byte("not audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "song.lrc"), []byte("[00:01.00]hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := localLyrics(path)
	if f == nil || f.source != "本地歌词文件" {
		t.Fatalf("localLyrics = %+v, want the .lrc file", f)
	}
	if l := parseLyrics(f.text); l == nil || len(l.lines) != 1 {
		t.Errorf("the file's words = %+v, want one line", l)
	}
	if localLyrics(filepath.Join(dir, "missing.mp3")) != nil {
		t.Error("a track with no words should have none")
	}
}

func TestLyricStoreWithoutAWindowSearchesNothing(t *testing.T) {
	s := newLyricStore()
	l, state := s.get(Track{Path: "/nonexistent/song.mp3", Title: "Song"})
	if l != nil || state != lyricNone {
		t.Errorf("get = %v, %v, want no words and no search", l, state)
	}
}
