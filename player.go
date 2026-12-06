package main

import (
	"fmt"
	"io"
	"io/fs"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	// ffaudio first: its registration runs before the pure-Go decoders',
	// so FFmpeg takes what it can open and they take the rest.
	"aria/ffaudio"

	"github.com/dhowden/tag"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/audio/aac"
	"github.com/egoist/mygo/audio/flac"
	"github.com/egoist/mygo/audio/mp3"
	"github.com/egoist/mygo/audio/mp4"
	"github.com/egoist/mygo/audio/vorbis"
	"github.com/egoist/mygo/ui"
)

func init() {
	// What FFmpeg refuses, or a build without its libraries, falls back
	// to the pure-Go decoders, tried in the order of likelihood.
	ffaudio.Fallback = func(r io.ReadSeeker) (audio.Decoder, error) {
		for _, open := range []func(io.ReadSeeker) (audio.Decoder, error){
			flac.NewDecoder, mp3.NewDecoder, vorbis.NewDecoder, mp4.NewDecoder, aac.NewADTSDecoder,
		} {
			if d, err := open(r); err == nil {
				return d, nil
			}
		}
		return nil, audio.ErrFormat
	}
}

// Track is one item in the playlist. Paths are stored so the playlist can
// be restored between runs without copying music into the app's data dir.
type Track struct {
	Path     string        `json:"path"`
	Title    string        `json:"title"`
	Artist   string        `json:"artist"`
	Album    string        `json:"album"`
	Duration time.Duration `json:"duration"`
}

// subtitle is the line under a title: artist and album, or the file's name
// when the tags carry neither.
func (t Track) subtitle() string {
	sub := t.Artist
	if t.Album != "" {
		if sub != "" {
			sub += " · "
		}
		sub += t.Album
	}
	if sub == "" {
		return filepath.Base(t.Path)
	}
	return sub
}

// credit is the line under a title on the now playing page: the artist and
// the album, as "Artist — Album", or the artist alone for a track whose
// tags name no album.
func (t Track) credit() string {
	if t.Album == "" {
		return t.artistName()
	}
	return t.artistName() + " — " + t.Album
}

// albumKey names the record a track belongs to, so that the tracks of one
// album group together even when its tracks spell the artist differently.
func (t Track) albumKey() string {
	if t.Album == "" {
		return ""
	}
	return strings.ToLower(t.Album) + "\x00" + strings.ToLower(t.Artist)
}

// artistName is the performer as the library shows them, with a stand-in for
// a track whose tags name none.
func (t Track) artistName() string {
	if t.Artist == "" {
		return "未知艺人"
	}
	return t.Artist
}

type savedState struct {
	Tracks []Track `json:"tracks"`
	// Volume is a pointer so that a saved silence (0) is told apart from
	// a file that names no volume at all.
	Volume  *float64 `json:"volume"`
	Last    int      `json:"last"`
	Shuffle bool     `json:"shuffle"`
	Repeat  int      `json:"repeat"`
	Liked   []string `json:"liked"`
}

// repeatMode says what happens when a track ends.
type repeatMode int

const (
	repeatOff repeatMode = iota // stop at the end of the playlist
	repeatAll                   // start over at the first track
	repeatOne                   // play the same track again
)

// player couples a decoded stream with its file so closing it releases both.
type player struct {
	ap *audio.Player
	f  *os.File
}

func (p *player) raw() *audio.Player      { return p.ap }
func (p *player) duration() time.Duration { return p.ap.Duration() }
func (p *player) position() time.Duration { return p.ap.Position() }
func (p *player) playing() bool           { return p.ap.Playing() }
func (p *player) play()                   { p.ap.Play() }
func (p *player) pause()                  { p.ap.Pause() }
func (p *player) stop()                   { p.ap.Stop() }
func (p *player) seek(t time.Duration)    { p.ap.Seek(t) }
func (p *player) setVolume(v float64)     { p.ap.SetVolume(v) }
func (p *player) onEnd(fn func())         { p.ap.OnEnd(fn) }
func (p *player) close()                  { p.ap.Close(); _ = p.f.Close() }

var audioExt = map[string]bool{
	".mp3": true, ".wav": true, ".ogg": true,
	".flac": true, ".m4a": true, ".aac": true, ".mp4": true,
}

func isAudio(path string) bool {
	return audioExt[strings.ToLower(filepath.Ext(path))]
}

func readTrack(path string) Track {
	tr := Track{Path: path, Title: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}
	if f, err := os.Open(path); err == nil {
		if m, err := tag.ReadFrom(f); err == nil {
			if s := m.Title(); s != "" {
				tr.Title = s
			}
			tr.Artist = m.Artist()
			tr.Album = m.Album()
		}
		_ = f.Close()
	}
	// Probing the decoder gives an exact duration for the timeline. Errors
	// here are not fatal: playback will report them with a clearer message.
	if f, err := os.Open(path); err == nil {
		if ap, err := audio.OpenStream(f); err == nil {
			tr.Duration = ap.Duration()
			ap.Close()
		} else {
			_ = f.Close()
		}
	}
	return tr
}

func loadTracks(inputs []string) []Track {
	var files []string
	for _, input := range inputs {
		info, err := os.Stat(input)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if isAudio(input) {
				files = append(files, input)
			}
			continue
		}
		_ = filepath.WalkDir(input, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !d.IsDir() && isAudio(path) {
				files = append(files, path)
			}
			return nil
		})
	}
	sort.Strings(files)

	seen := make(map[string]bool, len(files))
	tracks := make([]Track, 0, len(files))
	for _, path := range files {
		if seen[path] {
			continue
		}
		seen[path] = true
		tracks = append(tracks, readTrack(path))
	}
	return tracks
}

// group is a set of tracks shown as one card or section: an album, or the
// songs of one artist.
type group struct {
	name   string
	detail string
	tracks []int // indices into the playlist, in playlist order
	// coverPath is the file whose picture stands for the group.
	coverPath string
}

// groupAlbums collects the playlist into albums, in the order their first
// track appears. Tracks without an album tag are left out.
func groupAlbums(tracks []Track) []group {
	var out []group
	index := map[string]int{}
	for i, tr := range tracks {
		key := tr.albumKey()
		if key == "" {
			continue
		}
		if at, ok := index[key]; ok {
			out[at].tracks = append(out[at].tracks, i)
			continue
		}
		index[key] = len(out)
		out = append(out, group{
			name:      tr.Album,
			detail:    tr.artistName(),
			tracks:    []int{i},
			coverPath: tr.Path,
		})
	}
	return out
}

// groupArtists collects the playlist into artists, each with the tracks
// they play on, in the order their first track appears.
func groupArtists(tracks []Track) []group {
	var out []group
	index := map[string]int{}
	for i, tr := range tracks {
		key := strings.ToLower(tr.artistName())
		if at, ok := index[key]; ok {
			out[at].tracks = append(out[at].tracks, i)
			continue
		}
		index[key] = len(out)
		out = append(out, group{
			name:      tr.artistName(),
			tracks:    []int{i},
			coverPath: tr.Path,
		})
	}
	for i := range out {
		out[i].detail = fmt.Sprintf("%d 首歌曲", len(out[i].tracks))
	}
	return out
}

func (a *app) pickFiles(directory bool) {
	win := a.win
	if win == nil {
		return
	}
	go func() {
		opts := mygo.OpenDialogOptions{Parent: win, Title: "选择音乐文件", Multiple: !directory, Directory: directory}
		if !directory {
			opts.Filters = []mygo.FileFilter{{
				Name:       "音频文件",
				Extensions: []string{"mp3", "wav", "ogg", "flac", "m4a", "aac", "mp4"},
			}}
		}
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			log.Printf("file dialog: %v", err)
			return
		}
		if len(paths) == 0 {
			return
		}
		win.Update(func() {
			a.busy = true
			a.status = ""
		})
		tracks := loadTracks(paths)
		win.Update(func() {
			a.addTracks(tracks)
			a.busy = false
		})
	}()
}

func (a *app) addTracks(rows []Track) {
	seen := make(map[string]bool, len(a.tracks)+len(rows))
	for _, tr := range a.tracks {
		seen[tr.Path] = true
	}
	added := 0
	for _, tr := range rows {
		if seen[tr.Path] {
			continue
		}
		seen[tr.Path] = true
		a.tracks = append(a.tracks, tr)
		added++
	}
	switch {
	case added > 0:
		a.status = fmt.Sprintf("已添加 %d 首音乐", added)
	case len(rows) > 0:
		a.status = "这些音乐已经在播放列表中"
	}
	a.save()
}

func (a *app) clear() {
	a.stop()
	a.art.reset()
	a.lyrics.reset()
	a.tracks = nil
	a.current = -1
	a.selected = -1
	a.list = ui.ListState{}
	a.status = "播放列表已清空"
	a.save()
}

// remove drops one track from the playlist, keeping the playing track
// playing when another track takes its place.
func (a *app) remove(index int) {
	if index < 0 || index >= len(a.tracks) {
		return
	}
	path := a.tracks[index].Path
	a.art.forget(path)
	a.lyrics.forget(path)
	delete(a.liked, path)

	playing := a.player != nil && a.playing()
	a.tracks = append(a.tracks[:index], a.tracks[index+1:]...)
	switch {
	case len(a.tracks) == 0:
		a.stop()
		if a.player != nil {
			a.player.close()
			a.player = nil
		}
		a.current, a.selected = -1, -1
	case index < a.current:
		a.current--
	case index == a.current:
		// The track playing is gone: go on with the one that took its place.
		a.current = min(index, len(a.tracks)-1)
		if playing {
			a.play(a.current)
		} else {
			// A paused player still holds the track that left: let it go,
			// so that play starts the one that took its place.
			a.stop()
			if a.player != nil {
				a.player.close()
				a.player = nil
			}
		}
	}
	if a.selected >= len(a.tracks) {
		a.selected = len(a.tracks) - 1
	}
	a.save()
}

// moveTracks moves the tracks at rows so that they come before the track
// at to, at the end of the playlist for to at or past its length, keeping
// the order they are given in. The playing track and the chosen one follow
// their tracks.
func (a *app) moveTracks(rows []int, to int) {
	if len(rows) == 0 || len(rows) >= len(a.tracks) {
		return
	}
	for _, r := range rows {
		if r < 0 || r >= len(a.tracks) {
			return
		}
	}

	var moved, kept []Track
	var keptAt []int // where the tracks that stay were
	for i, tr := range a.tracks {
		if slices.Contains(rows, i) {
			moved = append(moved, tr)
		} else {
			kept = append(kept, tr)
			keptAt = append(keptAt, i)
		}
	}
	// to counts every row, the moved ones included: among the tracks that
	// stay, it is the number of those that came before it.
	at := 0
	for _, i := range keptAt {
		if i < to {
			at++
		}
	}
	a.current = movedIndex(a.current, rows, at)
	a.selected = movedIndex(a.selected, rows, at)

	out := make([]Track, 0, len(a.tracks))
	out = append(out, kept[:at]...)
	out = append(out, moved...)
	out = append(out, kept[at:]...)
	a.tracks = out
	a.save()
}

// movedIndex is where the track that was at i is once the tracks at rows
// moved to at: a moved track keeps its place among them, and the others
// keep theirs around the block they make.
func movedIndex(i int, rows []int, at int) int {
	if i < 0 {
		return i
	}
	for k, r := range rows {
		if r == i {
			return at + k
		}
	}
	n := 0
	for k := 0; k < i; k++ {
		if !slices.Contains(rows, k) {
			n++
		}
	}
	if n >= at {
		n += len(rows)
	}
	return n
}

// playNext moves the track at index so that it plays next, right after the
// one playing, or to the top of the playlist when nothing plays.
func (a *app) playNext(index int) {
	if index < 0 || index >= len(a.tracks) || index == a.current {
		return
	}
	to := 0
	if a.current >= 0 {
		to = a.current + 1
	}
	a.moveTracks([]int{index}, to)
}

func (a *app) play(index int) {
	if index < 0 || index >= len(a.tracks) {
		return
	}
	if a.player != nil {
		a.player.close()
		a.player = nil
	}
	f, err := os.Open(a.tracks[index].Path)
	if err != nil {
		a.status = "无法打开文件：" + err.Error()
		return
	}
	ap, err := audio.OpenStream(f)
	if err != nil {
		_ = f.Close()
		a.status = "无法解码该音乐：" + err.Error()
		return
	}
	p := &player{ap: ap, f: f}
	p.setVolume(a.volume / 100)
	a.player = p
	a.current = index
	a.selected = index
	a.progress = 0
	a.status = ""
	// The words are looked for as the track starts, so that they are there
	// when the now playing page opens.
	a.lyrics.get(a.tracks[index])
	p.onEnd(func() {
		if a.win != nil {
			a.win.Update(a.onEnded)
		}
	})
	if a.controlOff != nil {
		a.controlOff()
	}
	a.controlOff = mygo.NowPlaying.Control(ap)
	a.setNowPlaying(mygo.PlaybackPlaying)
	p.play()
	mygo.NowPlaying.Sync()
	a.list.ScrollIntoView(index)
}

func (a *app) onEnded() {
	a.advance(false)
}

// advance moves to the next track. A track that ends by itself stops at the
// end of the playlist unless repeat is on; the next button always goes on.
func (a *app) advance(manual bool) {
	if len(a.tracks) == 0 {
		return
	}
	if a.repeat == repeatOne && !manual && a.current >= 0 {
		a.play(a.current)
		return
	}
	idx := a.current + 1
	if a.shuffle && len(a.tracks) > 1 {
		// A random track other than the one playing, so a short playlist
		// does not repeat itself.
		for try := 0; try < 8; try++ {
			n := rand.Intn(len(a.tracks))
			if n != a.current {
				idx = n
				break
			}
		}
	}
	if idx >= len(a.tracks) {
		if !manual && a.repeat != repeatAll {
			a.stop()
			return
		}
		idx = 0
	}
	a.play(idx)
}

func (a *app) toggle() {
	if a.player == nil {
		idx := a.selected
		if idx < 0 || idx >= len(a.tracks) {
			idx = 0
		}
		a.play(idx)
		return
	}
	if a.playing() {
		a.player.pause()
		a.setNowPlaying(mygo.PlaybackPaused)
	} else {
		a.player.play()
		a.setNowPlaying(mygo.PlaybackPlaying)
	}
	mygo.NowPlaying.Sync()
}

func (a *app) next() { a.advance(true) }

func (a *app) prev() {
	if len(a.tracks) == 0 {
		return
	}
	// As in every player: a press early in a track starts it over, so that
	// going back a track takes two presses.
	if a.player != nil && a.progress > 3 {
		a.seekTo(0)
		return
	}
	idx := a.current - 1
	if idx < 0 {
		idx = len(a.tracks) - 1
	}
	a.play(idx)
}

func (a *app) stop() {
	if a.player != nil {
		a.player.stop()
		a.progress = 0
	}
	a.setNowPlaying(mygo.PlaybackStopped)
	mygo.NowPlaying.Sync()
}

func (a *app) setVolume(v float64) {
	if a.player != nil {
		a.player.setVolume(v / 100)
	}
}

// nudgeVolume turns the volume up or down by d, as the arrow keys do, and
// takes the mute off when it is turned up from silence.
func (a *app) nudgeVolume(d float64) {
	a.volume = max(0, min(100, a.volume+d))
	if a.muted && a.volume > 0 {
		a.muted = false
		a.volumeBeforeMute = a.volume
	}
	a.setVolume(a.volume)
}

// seekBy moves the playing track by d, as the arrow keys do.
func (a *app) seekBy(d time.Duration) {
	if a.player == nil {
		return
	}
	pos := a.player.position() + d
	if total := a.player.duration(); total > 0 {
		pos = min(pos, total)
	}
	pos = max(pos, 0)
	a.seekTo(pos)
}

// toggleMute mutes the player, or brings it back to where the volume was.
func (a *app) toggleMute() {
	if a.muted {
		a.muted = false
		a.volume = a.volumeBeforeMute
	} else {
		a.volumeBeforeMute = a.volume
		a.muted = true
		a.volume = 0
	}
	a.setVolume(a.volume)
}

// cycleRepeat steps through the repeat modes.
func (a *app) cycleRepeat() {
	a.repeat = (a.repeat + 1) % 3
	a.save()
}

// toggleLike marks the playing track as a favorite, or takes the mark off.
func (a *app) toggleLike(path string) {
	if a.liked[path] {
		delete(a.liked, path)
	} else {
		a.liked[path] = true
	}
	a.save()
}

func (a *app) setNowPlaying(state mygo.PlaybackState) {
	if a.current < 0 || a.current >= len(a.tracks) {
		return
	}
	tr := a.tracks[a.current]
	dur := tr.Duration
	if a.player != nil {
		dur = a.player.duration()
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:    tr.Title,
		Artist:   tr.Artist,
		Album:    tr.Album,
		Duration: dur,
		State:    state,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaStop |
			mygo.MediaNext | mygo.MediaPrevious | mygo.MediaSeek,
	})
}

func (a *app) bindMediaKeys(win *mygo.Window) {
	mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, pos time.Duration) {
		win.Update(func() { a.handleMediaCommand(cmd, pos) })
	})
}

// seekTo jumps to t without a silence: the player sounding now keeps
// sounding while another decoder finds t and decodes its first samples
// off the UI thread — the cost a seek pays in this decoder — and the two
// swap in one frame once the new one is ready. A paused player swaps the
// same way, quietly. The last ask wins: a drag of the bar primes only the
// place the pointer rests at.
func (a *app) seekTo(t time.Duration) {
	if a.player == nil {
		return
	}
	a.progress = t.Seconds()
	a.askedProgress = a.progress
	a.lastSeek = time.Now()
	a.syncNowPlaying()
	a.seekGen.Add(1)
	// Latest wins: drop what the worker has not taken yet.
	select {
	case <-a.seekCh:
	default:
	}
	select {
	case a.seekCh <- t:
	default:
	}
}

// seekWorker primes the decoders the seeks ask for, one at a time, and
// swaps each in on the main thread while it is still the one asked for.
func (a *app) seekWorker() {
	for t := range a.seekCh {
		gen := a.seekGen.Load()
		// A newer ask already waiting makes this one stale: do not pay for
		// a place nobody wants any more.
		if a.seekGen.Load() != gen {
			continue
		}
		a.seekPrime(t, gen)
	}
}

// seekPrime primes a decoder at t and swaps it in for the player the ask
// was made against, once it is ready.
func (a *app) seekPrime(t time.Duration, gen int64) {
	{
		var old *player
		var path string
		var playing bool
		snapshot := func() {
			old = a.player
			if old != nil && a.current >= 0 && a.current < len(a.tracks) {
				path = a.tracks[a.current].Path
				playing = a.playing()
			}
		}
		if a.win != nil {
			done := make(chan struct{})
			a.win.Update(func() { snapshot(); close(done) })
			<-done
		} else {
			snapshot()
		}
		if old == nil || path == "" {
			return
		}
		f, err := os.Open(path)
		if err != nil {
			return
		}
		d, _, err := audio.NewDecoder(f)
		if err != nil {
			_ = f.Close()
			return
		}
		rate := d.SampleRate()
		if err := d.SetPosition(int64(t.Seconds() * float64(rate))); err != nil {
			_ = f.Close()
			return
		}
		// Measure what finding t costs this decoder — it decodes and drops
		// what lies between its landing and t — here, off the UI thread,
		// while the old player keeps sounding.
		buf := make([]float32, 4096)
		t0 := time.Now()
		if _, err := d.Read(buf); err != nil && err != io.EOF {
			_ = f.Close()
			return
		}
		prime := time.Since(t0)
		// The player's own timeline starts where its stream starts, so put
		// its voice at t and let its stream pay the finding again in the
		// background; the swap waits out what the first paying measured,
		// so it lands on sound, not on silence.
		ap := audio.NewPlayer(d)
		ap.Seek(t)
		time.Sleep(prime + 80*time.Millisecond)
		swap := func() {
			if a.seekGen.Load() != gen || a.player != old {
				ap.Close()
				_ = f.Close()
				return
			}
			old.close()
			p := &player{ap: ap, f: f}
			p.setVolume(a.volume / 100)
			a.player = p
			if playing {
				p.play()
			}
			p.onEnd(func() {
				if a.win != nil {
					a.win.Update(a.onEnded)
				}
			})
			if a.controlOff != nil {
				a.controlOff()
			}
			a.controlOff = mygo.NowPlaying.Control(ap)
			if playing {
				a.setNowPlaying(mygo.PlaybackPlaying)
			} else {
				a.setNowPlaying(mygo.PlaybackPaused)
			}
			// A scrub in progress owns the bar: do not yank it back to
			// the place this stale prime landed at.
			if !a.seeking {
				a.progress = p.position().Seconds()
				a.askedProgress = a.progress
			}
			if a.scrubResume && !a.seeking {
				a.scrubResume = false
				p.play()
				a.setNowPlaying(mygo.PlaybackPlaying)
			}
			mygo.NowPlaying.Sync()
		}
		if a.win != nil {
			a.win.Update(swap)
		} else {
			swap()
		}
	}
}

// clockTick is how often the window is built again while a track plays, to
// follow the position: often enough that the progress bar and the line
// being sung move evenly, and rarely enough that it costs little.
const clockTick = 100 * time.Millisecond

func (a *app) handleMediaCommand(cmd mygo.MediaCommand, pos time.Duration) {
	switch cmd {
	case mygo.MediaPlay:
		if !a.playing() {
			a.toggle()
		}
	case mygo.MediaPause:
		if a.playing() {
			a.toggle()
		}
	case mygo.MediaStop:
		a.stop()
	case mygo.MediaNext:
		a.next()
	case mygo.MediaPrevious:
		a.prev()
	case mygo.MediaSeek:
		a.seekTo(pos)
	}
}
