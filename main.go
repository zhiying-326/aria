// Aria is a small local music player built with MyGo's native UI.
package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const appTitle = "Aria"

// app is the state the window shows. Its view builds the interface on the
// main thread whenever the window needs a frame: after input, after
// Window.Update, and while something animates. Playback state changes are
// posted to that same thread through win.Update, so the view needs no locks.
type app struct {
	tracks   []Track
	current  int // index of the loaded track, -1 for none
	selected int // playlist selection, -1 for none
	volume   float64
	// volumeBeforeMute is where the volume returns when mute is undone.
	volumeBeforeMute float64
	muted            bool
	progress         float64 // seconds
	status           string
	busy             bool

	shuffle bool
	repeat  repeatMode
	liked   map[string]bool

	// seeking says that the pointer is dragging the progress bar, while
	// which the position is the pointer's rather than the player's.
	seeking bool

	// section is the part of the library the sidebar has chosen, and detail
	// the album or artist opened within it, nil for the section itself.
	section string
	detail  *detail
	// query is what the search field holds; the views filter as they build.
	query string
	// expanded says that the now playing page covers the window, and
	// playlistOpen that the playlist stands over that page.
	expanded     bool
	playlistOpen bool
	// plist is the place of the playlist's list among its rows.
	plist ui.ListState

	// lyrics holds the words of the tracks, and lyricsOn that the now
	// playing page shows them. lyricScroll is where the words are scrolled
	// to, lyricPath the track they belong to, lyricShown the line the panel
	// last followed, lyricAsk that it should be brought to the middle,
	// lyricTries how many frames it has waited for its lines to be laid
	// out, lyricAt the place it was last asked to go to, lyricH the
	// height it was laid out at, and lyricFresh that the panel has only
	// just come and should take its place at once.
	lyrics      *lyricStore
	lyricsOn    bool
	lyricScroll ui.ScrollState
	lyricPath   string
	lyricShown  int
	lyricAsk    bool
	lyricTries  int
	lyricAt     float32
	lyricH      float32
	lyricFresh  bool
	// lastSeek is when the player last jumped: the audio output goes quiet
	// while the decoder finds the new place, and the GPU idles down with it.
	lastSeek time.Time
	// seekCh carries the places seeks ask for to the worker that primes
	// them; seekGen counts the asks, so a stale prime is dropped.
	seekCh  chan time.Duration
	seekGen atomic.Int64
	// askedProgress is the place the last seek asked for, so that the
	// slider's own notice of our write is not taken for a new ask.
	askedProgress float64
	// scrubResume says the sound was playing when a scrub of the bar
	// began, so it goes on when the scrub's one jump lands.
	scrubResume bool

	player     *player
	controlOff func()
	win        *mygo.Window
	list       ui.ListState
	listScope  string
	art        *artStore
}

// newApp makes the app with nothing loaded: no track, the songs section
// showing, and the covers not read yet.
func newApp() *app {
	return &app{
		current:    -1,
		selected:   -1,
		volume:     80,
		section:    sectionSongs,
		liked:      map[string]bool{},
		art:        newArtStore(),
		lyrics:     newLyricStore(),
		lyricsOn:   true,
		lyricShown: -2,
		seekCh:     make(chan time.Duration, 1),
	}
}

func main() {
	// The name decides where the state and the caches live; without it a
	// renamed binary (a wrapper, a probe) would keep a library of its own.
	mygo.App.SetName("aria")
	a := newApp()
	a.load()

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     appTitle,
			Width:     1120,
			Height:    720,
			MinWidth:  520,
			MinHeight: 420,
			StateKey:  "main",
			// The window controls sit over the top of the view, which draws
			// the title bar itself and starts the sidebar below them.
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			TitleBarHeight:  52,
			BackgroundColor: amCanvas,
			Content:         ui.View(a.view),
		})
		a.win = win
		a.art.win = win
		a.lyrics.win = win
		a.bindMediaKeys(win)
		go a.seekWorker()

		mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
			a.save()
			a.stop()
			// Covers and lyrics still being read must not reach a window
			// that is gone.
			a.art.close()
			a.lyrics.close()
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// view builds the whole window: the sidebar and the library side by side,
// the floating player bar over them, and the now playing page over
// everything when it is open.
func (a *app) view(c *ui.Context) {
	c.SetTheme(appleMusicTheme())
	// The canvas is washed with the playing record's color. It is what the
	// glass panes of the sidebar and the player bar frost.
	wash := c.Root().AnimateColor("ambient", a.ambient(), ambient)
	c.Root().LinearGradient(ambientGradient(wash))

	c.OnShortcut(0, ui.KeyEscape, func() {
		switch {
		case a.playlistOpen:
			a.playlistOpen = false
		case a.expanded:
			a.expanded = false
		}
	})

	// The keys every player answers to, which step aside while a field
	// takes text: the search field keeps its space and its letters.
	if !c.FocusTakesText() {
		switch {
		case c.Shortcut(0, ui.KeySpace):
			a.toggle()
		case c.Shortcut(0, ui.KeyRight):
			a.seekBy(5 * time.Second)
		case c.Shortcut(0, ui.KeyLeft):
			a.seekBy(-5 * time.Second)
		case c.Shortcut(0, ui.KeyUp):
			a.nudgeVolume(5)
		case c.Shortcut(0, ui.KeyDown):
			a.nudgeVolume(-5)
		case c.Shortcut(0, ui.KeyM) && !c.ShortcutRepeated():
			a.toggleMute()
		}
	}

	ui.Box(c).Fill().Children(func() {
		a.follow(c)
		ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
			a.sidebar(c)
			a.content(c)
		})
		if !a.expanded {
			a.playerBar(c)
		}
		if a.expanded {
			a.nowPlaying(c, wash)
		}
	})
}

// follow the player: the position is read as the window is built, as often
// as the window shows a frame while the track plays, and the window asks
// for the next frame itself. Nothing is rebuilt while nothing plays.
func (a *app) follow(c *ui.Context) {
	if a.player == nil || !a.playing() || a.seeking {
		return
	}
	a.progress = a.player.position().Seconds()
	c.After(clockTick)
}

func (a *app) playing() bool {
	return a.player != nil && a.player.playing()
}

// secondsToDuration turns a position in seconds, as the sliders hold it,
// into the duration the player seeks to.
func secondsToDuration(seconds float64) time.Duration {
	return time.Duration(seconds * float64(time.Second))
}

func (a *app) syncNowPlaying() { mygo.NowPlaying.Sync() }

func stateFile() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "aria.json")
}

func (a *app) load() {
	path := stateFile()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var st savedState
	if err := json.Unmarshal(data, &st); err != nil {
		return
	}
	a.applyState(st)
}

// applyState takes what a saved file holds into the app.
func (a *app) applyState(st savedState) {
	if st.Volume != nil {
		a.volume = max(0, min(100, *st.Volume))
	}
	a.shuffle = st.Shuffle
	a.repeat = repeatMode(st.Repeat) % 3
	for _, path := range st.Liked {
		a.liked[path] = true
	}
	for _, tr := range st.Tracks {
		if _, err := os.Stat(tr.Path); err == nil {
			a.tracks = append(a.tracks, tr)
		}
	}
	if st.Last >= 0 && st.Last < len(a.tracks) {
		a.current = st.Last
		a.selected = st.Last
	}
}

func (a *app) save() {
	path := stateFile()
	if path == "" {
		return
	}
	liked := make([]string, 0, len(a.liked))
	for p := range a.liked {
		liked = append(liked, p)
	}
	data, err := json.Marshal(savedState{
		Tracks:  a.tracks,
		Volume:  &a.volume,
		Last:    a.current,
		Shuffle: a.shuffle,
		Repeat:  int(a.repeat),
		Liked:   liked,
	})
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o644)
}
