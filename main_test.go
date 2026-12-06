package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "--:--"},
		{-time.Second, "--:--"},
		{9 * time.Second, "0:09"},
		{65 * time.Second, "1:05"},
		{3661 * time.Second, "1:01:01"},
	}
	for _, tc := range cases {
		if got := formatDuration(tc.d); got != tc.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestClock(t *testing.T) {
	cases := []struct {
		seconds float64
		want    string
	}{
		{0, "0:00"},
		{-1, "0:00"},
		{9, "0:09"},
		{65, "1:05"},
		{3661, "1:01:01"},
	}
	for _, tc := range cases {
		if got := clock(tc.seconds); got != tc.want {
			t.Errorf("clock(%v) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
}

func TestIsAudio(t *testing.T) {
	for _, p := range []string{"a.mp3", "b.WAV", "c.flac", "d.m4a", "e.ogg", "f.aac"} {
		if !isAudio(p) {
			t.Errorf("%s should be recognized as audio", p)
		}
	}
	for _, p := range []string{"a.txt", "b.jpg", "c", "d.mp3.bak"} {
		if isAudio(p) {
			t.Errorf("%s should not be recognized as audio", p)
		}
	}
}

func TestReadTrackAndLoadTracks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tone.wav")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	samples := make([]float32, 48000)
	if err := audio.NewSound(48000, 1, samples).WriteWAV(f); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	tr := readTrack(path)
	if tr.Title != "tone" {
		t.Errorf("title = %q, want %q", tr.Title, "tone")
	}
	if tr.Duration < 900*time.Millisecond || tr.Duration > 1100*time.Millisecond {
		t.Errorf("duration = %v, want about 1s", tr.Duration)
	}
	if got := len(loadTracks([]string{dir, path})); got != 1 {
		t.Errorf("loadTracks returned %d tracks, want 1 after deduplication", got)
	}
}

// library is an app with tracks whose files are not there, which is enough
// to look at and click every view without decoding audio.
func library(n int) *app {
	a := newApp()
	albums := []string{"After Hours", "Midnights", "Future Nostalgia"}
	artists := []string{"The Weeknd", "Taylor Swift", "Dua Lipa"}
	for i := range n {
		a.tracks = append(a.tracks, Track{
			Path:     filepath.Join("/nonexistent", "track-"+itoa(i)+".mp3"),
			Title:    "Song " + itoa(i),
			Artist:   artists[i%len(artists)],
			Album:    albums[i%len(albums)],
			Duration: time.Duration(180+i) * time.Second,
		})
	}
	a.current, a.selected = 1, 1
	return a
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// The view runs without a window in tests, which click and type as a user
// would.
func TestViewShowsTheEmptyLibrary(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1180, 740)
	if !tt.HasText(appTitle) {
		t.Errorf("texts %q do not include the app title", tt.Texts())
	}
	if !tt.HasText("没有正在播放的音乐") {
		t.Errorf("texts %q do not include the empty player", tt.Texts())
	}
	if !tt.HasText("还没有音乐") {
		t.Errorf("texts %q do not include the empty library", tt.Texts())
	}
	if err := tt.Click("添加音乐"); err != nil {
		t.Fatalf("add-music button: %v", err)
	}
}

func TestViewListsTracksAndMarksThePlayingOne(t *testing.T) {
	a := library(6)
	tt := ui.NewTester(a.view, 1180, 740)
	if !tt.HasText("Song 0") || !tt.HasText("Song 5") {
		t.Errorf("texts %q do not include the tracks", tt.Texts())
	}
	// The playing track is the one the bar names as well.
	if !tt.HasText("Song 1") {
		t.Errorf("texts %q do not include the playing track", tt.Texts())
	}
}

func TestClickingARowPlaysIt(t *testing.T) {
	a := library(6)
	tt := ui.NewTester(a.view, 1180, 740)
	if err := tt.Click("Song 4"); err != nil {
		t.Fatalf("click a row: %v", err)
	}
	// The file is not there, so the player reports it rather than playing:
	// which is what proves the click reached the row.
	if !strings.Contains(a.status, "无法打开文件") {
		t.Errorf("status = %q, want the row to have asked for Song 4", a.status)
	}
}

func TestSidebarChoosesSections(t *testing.T) {
	a := library(6)
	tt := ui.NewTester(a.view, 1180, 740)

	if err := tt.Click("专辑"); err != nil {
		t.Fatalf("choose the albums section: %v", err)
	}
	if a.section != sectionAlbums {
		t.Fatalf("section = %q, want %q", a.section, sectionAlbums)
	}
	if !tt.HasText("After Hours") {
		t.Errorf("texts %q do not include an album", tt.Texts())
	}

	if err := tt.Click("艺人"); err != nil {
		t.Fatalf("choose the artists section: %v", err)
	}
	if a.section != sectionArtists {
		t.Fatalf("section = %q, want %q", a.section, sectionArtists)
	}
	if !tt.HasText("The Weeknd") {
		t.Errorf("texts %q do not include an artist", tt.Texts())
	}
}

func TestOpeningAnAlbumShowsItsTracks(t *testing.T) {
	a := library(6)
	tt := ui.NewTester(a.view, 1180, 740)
	if err := tt.Click("专辑"); err != nil {
		t.Fatalf("choose the albums section: %v", err)
	}
	if err := tt.Click("Midnights"); err != nil {
		t.Fatalf("open an album: %v", err)
	}
	if a.detail == nil || a.detail.name != "Midnights" {
		t.Fatalf("detail = %+v, want the album Midnights", a.detail)
	}
	if len(a.detail.tracks) != 2 {
		t.Errorf("the album holds %d tracks, want 2", len(a.detail.tracks))
	}
	if !tt.HasText("播放") {
		t.Errorf("texts %q do not include the album's play button", tt.Texts())
	}
}

func TestSearchFiltersTheList(t *testing.T) {
	a := library(9)
	a.query = "weeknd"
	tt := ui.NewTester(a.view, 1180, 740)
	if !tt.HasText("Song 0") || !tt.HasText("Song 3") {
		t.Errorf("texts %q do not include the tracks of that artist", tt.Texts())
	}
	// Song 2 is another artist's, and no part of the window names it: the
	// playing track in the bar is Song 1.
	if tt.HasText("Song 2") {
		t.Errorf("texts %q include a track of another artist", tt.Texts())
	}
}

func TestNowPlayingPageOpensAndCloses(t *testing.T) {
	a := library(6)
	tt := ui.NewTester(a.view, 1180, 740)

	if err := tt.Click("打开正在播放页面"); err != nil {
		t.Fatalf("open the now playing page: %v", err)
	}
	if !a.expanded {
		t.Fatal("the now playing page did not open")
	}
	// The page carries no title of its own: its name is the track's. The
	// way back is labeled with the words, so this looks for the title
	// itself rather than for the words within it.
	for _, s := range tt.Texts() {
		if s == "正在播放" {
			t.Errorf("texts %q still include the page's title", tt.Texts())
		}
	}

	if err := tt.Click("收起正在播放页面"); err != nil {
		t.Fatalf("close the now playing page: %v", err)
	}
	if a.expanded {
		t.Fatal("the now playing page did not close")
	}
}

func TestTransportControlsFollowThePlaylist(t *testing.T) {
	a := library(6)
	tt := ui.NewTester(a.view, 1180, 740)

	if err := tt.Click("下一首"); err != nil {
		t.Fatalf("next: %v", err)
	}
	// The next track's file is missing too, so the status names the failure
	// and the current track stays where it was.
	if !strings.Contains(a.status, "无法打开文件") {
		t.Errorf("status = %q, want the next track to have been asked for", a.status)
	}

	if err := tt.Click("随机播放"); err != nil {
		t.Fatalf("shuffle: %v", err)
	}
	if !a.shuffle {
		t.Error("shuffle did not turn on")
	}

	if err := tt.Click("不重复"); err != nil {
		t.Fatalf("repeat: %v", err)
	}
	if a.repeat != repeatAll {
		t.Errorf("repeat = %d, want %d", a.repeat, repeatAll)
	}
}

func TestGroupingTheLibrary(t *testing.T) {
	a := library(6)
	albums := groupAlbums(a.tracks)
	if len(albums) != 3 {
		t.Fatalf("got %d albums, want 3", len(albums))
	}
	if albums[0].name != "After Hours" || len(albums[0].tracks) != 2 {
		t.Errorf("first album = %+v, want After Hours with 2 tracks", albums[0])
	}
	artists := groupArtists(a.tracks)
	if len(artists) != 3 {
		t.Fatalf("got %d artists, want 3", len(artists))
	}
	if artists[0].name != "The Weeknd" {
		t.Errorf("first artist = %q, want The Weeknd", artists[0].name)
	}
}

func TestRemovingATrackKeepsTheRest(t *testing.T) {
	a := library(6)
	a.remove(0)
	if len(a.tracks) != 5 {
		t.Fatalf("the playlist holds %d tracks, want 5", len(a.tracks))
	}
	if a.current != 0 {
		t.Errorf("current = %d, want the playing track to have followed its index", a.current)
	}
	if a.tracks[0].Title != "Song 1" {
		t.Errorf("the first track is %q, want Song 1", a.tracks[0].Title)
	}
}

// The window controls of Windows sit over the top-right corner of the
// window, where the header ends: its actions keep clear of them.
func TestHeaderKeepsClearOfTheWindowControls(t *testing.T) {
	const width, controls = 1120, 138
	a := library(6)
	tt := ui.NewTester(a.view, width, 740)
	tt.SetTitleBar(ui.TitleBar{Height: 52, Right: controls, Bottom: 52})
	tt.Frame()
	for _, label := range []string{"添加音乐", "添加文件夹", "清空播放列表"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%s is not in the header", label)
		}
		if r.X+r.W > width-controls {
			t.Errorf("%s ends at %v, under the window controls", label, r.X+r.W)
		}
	}
}

func TestVolumeKeysAndMute(t *testing.T) {
	a := newApp()
	a.volume = 50
	a.nudgeVolume(10)
	if a.volume != 60 {
		t.Errorf("volume = %v, want 60", a.volume)
	}
	a.nudgeVolume(100)
	if a.volume != 100 {
		t.Errorf("volume = %v, want it to stop at 100", a.volume)
	}
	a.toggleMute()
	if !a.muted || a.volume != 0 {
		t.Errorf("muted = %v, volume = %v, want the player silenced", a.muted, a.volume)
	}
	// Turning the volume up from silence takes the mute off.
	a.nudgeVolume(5)
	if a.muted || a.volume != 5 {
		t.Errorf("muted = %v, volume = %v, want the mute off at 5", a.muted, a.volume)
	}
}

func TestNowPlayingShowsAndHidesTheLyrics(t *testing.T) {
	a := library(6)
	tt := ui.NewTester(a.view, 1180, 740)
	if err := tt.Click("打开正在播放页面"); err != nil {
		t.Fatalf("open the now playing page: %v", err)
	}
	// Without a window there is nothing to search with, so the panel says
	// that no words were found.
	if !tt.HasText("没有找到歌词") {
		t.Errorf("texts %q do not include the lyrics panel", tt.Texts())
	}
	if err := tt.Click("显示或隐藏歌词"); err != nil {
		t.Fatalf("hide the lyrics: %v", err)
	}
	if a.lyricsOn {
		t.Error("the lyrics did not turn off")
	}
	if tt.HasText("没有找到歌词") {
		t.Error("the lyrics panel is still showing")
	}
}

// The cover takes what the window can spare, and the words stand beside it
// where the window has room for both and take its place where it has not.
func TestNowPlayingLayout(t *testing.T) {
	wide := newNPLayout(1440, 900, npTitleLine)
	if !wide.beside || wide.lyricsW < npLyricsMin {
		t.Errorf("wide window: beside %v, words %v, want the words beside the cover",
			wide.beside, wide.lyricsW)
	}
	// Everything under the cover fits the window it is given.
	if room := wide.bodyH - (wide.art + npTitleLine + npInfoH); room < 0 {
		t.Errorf("the cover and its controls need %v more than the %v of the body",
			-room, wide.bodyH)
	}

	narrow := newNPLayout(520, 800, npTitleLine)
	if narrow.beside || narrow.art <= 0 {
		t.Errorf("narrow window: beside %v, cover %v, want the words in its place",
			narrow.beside, narrow.art)
	}
	// Where they take its place, they take a box of its size.
	if narrow.lyricsW != narrow.art || narrow.lyricsH != narrow.art {
		t.Errorf("narrow window: words %vx%v, want the cover's %v",
			narrow.lyricsW, narrow.lyricsH, narrow.art)
	}
}

// Showing the words must not resize the cover or move what stands under
// it: the layout is the same whichever way the words are shown, so that
// they only move the cover aside.
func TestNowPlayingLayoutIgnoresTheWords(t *testing.T) {
	for _, size := range [][2]float32{
		{1440, 900}, {1180, 740}, {900, 600}, {760, 520}, {520, 800},
	} {
		l := newNPLayout(size[0], size[1], npTitleLine)
		if l.art <= 0 {
			t.Errorf("%v: cover %v, want a cover in every window", size, l.art)
		}
		if l.infoW != l.art {
			t.Errorf("%v: cover %v, controls %v, want them the same width",
				size, l.art, l.infoW)
		}
	}
}

// The words follow the song: the line being sung comes to the middle of
// the panel, and the next one brings it there again.
func TestLyricsFollowTheSong(t *testing.T) {
	a := library(3)
	tr := a.tracks[a.current]
	lines := make([]lyricLine, 24)
	for i := range lines {
		lines[i] = lyricLine{at: time.Duration(i*4) * time.Second, text: "Line " + itoa(i)}
	}
	a.lyrics.byPath[tr.Path] = &lyrics{lines: lines, source: "test"}
	a.expanded = true
	a.progress = 42 // the eleventh line

	tt := ui.NewTester(a.view, 1180, 740)
	tt.Frame()
	for range 8 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if a.lyricScroll.Y <= 0 {
		t.Fatalf("the panel is at %v, want it scrolled to the line being sung", a.lyricScroll.Y)
	}
	first := a.lyricScroll.Y

	a.progress = 62 // the sixteenth line
	tt.Frame()
	for range 8 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if a.lyricScroll.Y <= first {
		t.Errorf("the panel is at %v, want it to have followed the song from %v",
			a.lyricScroll.Y, first)
	}
}

// The playlist stands over the now playing page, plays what is clicked in
// it, and closes again.
func TestPlaylistPanelOpensPlaysAndCloses(t *testing.T) {
	a := library(6)
	tt := ui.NewTester(a.view, 1180, 740)
	if err := tt.Click("打开正在播放页面"); err != nil {
		t.Fatalf("open the now playing page: %v", err)
	}
	if err := tt.Click("播放列表"); err != nil {
		t.Fatalf("open the playlist: %v", err)
	}
	if !a.playlistOpen {
		t.Fatal("the playlist did not open")
	}
	// The panel comes in over a moment: let it arrive before clicking in it.
	tt.Advance(time.Second)
	tt.Frame()

	// The file is not there, so the player reports it rather than playing:
	// which is what proves the click reached the row.
	if err := tt.Click("Song 4"); err != nil {
		t.Fatalf("click a row of the playlist: %v", err)
	}
	if !strings.Contains(a.status, "无法打开文件") {
		t.Errorf("status = %q, want the playlist's row to have asked for Song 4", a.status)
	}

	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("close the playlist: %v", err)
	}
	if a.playlistOpen {
		t.Error("the playlist did not close")
	}
}

// Moving tracks about keeps the one playing, and the one chosen, on the
// tracks they were on.
func TestMovingTracksKeepsThePlayingOne(t *testing.T) {
	a := library(6)
	a.selected = 3

	a.moveTracks([]int{4}, 2) // Song 4 goes right after Song 1
	if got := a.tracks[2].Title; got != "Song 4" {
		t.Errorf("the third track is %q, want Song 4", got)
	}
	if got := a.tracks[a.current].Title; got != "Song 1" {
		t.Errorf("the playing track is %q, want Song 1", got)
	}
	if got := a.tracks[a.selected].Title; got != "Song 3" {
		t.Errorf("the chosen track is %q, want Song 3", got)
	}

	a.playNext(0) // Song 0 plays next, after Song 1
	if got := a.tracks[a.current].Title; got != "Song 1" {
		t.Errorf("the playing track is %q, want Song 1", got)
	}
	if got := a.tracks[a.current+1].Title; got != "Song 0" {
		t.Errorf("the track after the playing one is %q, want Song 0", got)
	}
}

// Removing the only track without ever playing it must not reach for a
// player that was never made.
func TestRemovingTheOnlyTrackNeverPlayed(t *testing.T) {
	a := library(1)
	a.current, a.selected = -1, -1
	a.remove(0)
	if len(a.tracks) != 0 {
		t.Errorf("the playlist holds %d tracks, want 0", len(a.tracks))
	}
	if a.current != -1 || a.selected != -1 || a.player != nil {
		t.Errorf("current %d, selected %d, player %v, want nothing loaded",
			a.current, a.selected, a.player)
	}
}

// A volume of zero is a choice, not a missing value: it survives a
// restart, while a file that names no volume keeps the default.
func TestVolumeZeroSurvivesARestart(t *testing.T) {
	a := newApp()
	a.volume = 0
	data, err := json.Marshal(savedState{Volume: &a.volume})
	if err != nil {
		t.Fatal(err)
	}
	var st savedState
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatal(err)
	}
	b := newApp()
	b.applyState(st)
	if b.volume != 0 {
		t.Errorf("volume = %v, want the saved silence", b.volume)
	}
	c := newApp()
	c.applyState(savedState{})
	if c.volume != 80 {
		t.Errorf("volume = %v, want the default where none was saved", c.volume)
	}
}
