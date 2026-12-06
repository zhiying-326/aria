package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/dhowden/tag"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

// lyricLine is one line of a song's words, and the moment it is sung at.
type lyricLine struct {
	at   time.Duration
	text string
}

// lyrics is what Aria knows of a track's words: the lines with the times
// they are sung at when the source had them, the plain text when it had
// none, and where they came from, which the now playing page names.
type lyrics struct {
	lines  []lyricLine
	plain  string
	source string
}

// timed reports whether the lyrics can follow the song.
func (l *lyrics) timed() bool { return l != nil && len(l.lines) > 0 }

// indexAt returns the line sung at pos, or -1 before the first one.
func (l *lyrics) indexAt(pos time.Duration) int {
	if !l.timed() {
		return -1
	}
	i := sort.Search(len(l.lines), func(i int) bool { return l.lines[i].at > pos })
	return i - 1
}

var (
	// lrcStamp is a time stamp of the LRC format: [mm:ss], [mm:ss.xx] or
	// [mm:ss.xxx].
	lrcStamp = regexp.MustCompile(`\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	// lrcOffset shifts every stamp of a file, in milliseconds.
	lrcOffset = regexp.MustCompile(`\[offset:\s*([+-]?\d+)\s*\]`)
	// lrcMeta is a tag of the file's own, as [ti:], [ar:] and [by:].
	lrcMeta = regexp.MustCompile(`^\[[a-zA-Z]+:.*\]$`)
	// bracketNote is what editions add to a title in brackets, as
	// "Song (Live)" or "Song（电影主题曲）", which says nothing of the song.
	bracketNote = regexp.MustCompile(`[\(\[\{（【][^\)\]\}）】]*[\)\]\}）】]`)
)

// parseLyrics reads lyrics as the LRC format writes them: lines stamped
// with the time they are sung at, which may hold several stamps for a line
// sung again, and tags of the file's own. A text with no stamps at all is
// kept as plain words. It returns nil for a text with neither.
func parseLyrics(text string) *lyrics {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	out := &lyrics{}
	var offset time.Duration
	var plain []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if m := lrcOffset.FindStringSubmatch(line); m != nil {
			if ms, err := strconv.Atoi(m[1]); err == nil {
				offset = time.Duration(ms) * time.Millisecond
			}
			continue
		}
		stamps := lrcStamp.FindAllStringSubmatch(line, -1)
		if len(stamps) == 0 {
			if !lrcMeta.MatchString(line) {
				plain = append(plain, line)
			}
			continue
		}
		words := strings.TrimSpace(lrcStamp.ReplaceAllString(line, ""))
		for _, s := range stamps {
			at := stampTime(s) - offset
			out.lines = append(out.lines, lyricLine{at: max(at, 0), text: words})
		}
	}
	sort.SliceStable(out.lines, func(i, j int) bool { return out.lines[i].at < out.lines[j].at })
	if len(out.lines) > 0 {
		return out
	}
	out.plain = strings.Join(plain, "\n")
	if out.plain == "" {
		return nil
	}
	return out
}

// stampTime turns a stamp's groups into the time it names.
func stampTime(m []string) time.Duration {
	minutes, _ := strconv.Atoi(m[1])
	seconds, _ := strconv.Atoi(m[2])
	at := time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
	if m[3] != "" {
		// A hundredth or a thousandth of a second, as the digits say.
		if frac, err := strconv.ParseFloat("0."+m[3], 64); err == nil {
			at += time.Duration(frac * float64(time.Second))
		}
	}
	return at
}

// normName reduces a title or an artist's name to what is compared: its
// letters and digits in lower case, without the notes in brackets that
// editions add, so that "Song (Live)" and "Song" are one name.
func normName(s string) string {
	s = bracketNote.ReplaceAllString(strings.ToLower(s), " ")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// matchScore rates how well a song found online stands for a track: its
// title must be the track's own, and the artist and the length break ties.
// It is 0 for a song that is not the one asked for.
func matchScore(tr Track, title, artist string, length time.Duration) float64 {
	want, got := normName(tr.Title), normName(title)
	if want == "" || got == "" {
		return 0
	}
	var score float64
	switch {
	case want == got:
		score = 1
	case strings.Contains(got, want) || strings.Contains(want, got):
		score = 0.7
	default:
		return 0
	}
	if a, b := normName(tr.Artist), normName(artist); a != "" && b != "" {
		if a == b || strings.Contains(a, b) || strings.Contains(b, a) {
			score += 0.2
		}
	}
	if tr.Duration > 0 && length > 0 {
		switch diff := absDuration(tr.Duration - length); {
		case diff <= 2*time.Second:
			score += 0.2
		case diff <= 6*time.Second:
			score += 0.1
		case diff > 20*time.Second:
			// Another cut of the song, as a live or a radio edit: its
			// words would not follow this one.
			return 0
		}
	}
	return score
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// found is what a search answered with: the lyrics as the source writes
// them, and the name of the source.
type found struct{ text, source string }

const (
	// browserUA is what the music services answer to; they refuse the
	// default agent of Go's HTTP client.
	browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	// appUA names Aria to LRCLIB, which asks for one.
	appUA = "Aria/0.1 (a desktop music player)"
)

// lyricClient makes the searches, through the proxy the system sets, and
// gives up on one that takes too long.
var lyricClient = &http.Client{Timeout: 12 * time.Second, Transport: netproxy.Transport()}

func getJSON(rawURL string, headers map[string]string, out any) error {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := lyricClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("lyrics: %s answered %d", rawURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

var neteaseHeaders = map[string]string{
	"User-Agent": browserUA,
	"Referer":    "https://music.163.com",
}

// neteaseLyrics searches NetEase Cloud Music for the track by its title,
// and asks for the words of the best few songs it finds.
func neteaseLyrics(tr Track) *found {
	query := url.Values{}
	query.Set("s", strings.TrimSpace(tr.Title+" "+tr.Artist))
	query.Set("type", "1")
	query.Set("limit", "10")

	var search struct {
		Result struct {
			Songs []struct {
				ID       int64  `json:"id"`
				Name     string `json:"name"`
				Duration int64  `json:"duration"`
				Artists  []struct {
					Name string `json:"name"`
				} `json:"artists"`
			} `json:"songs"`
		} `json:"result"`
	}
	if err := getJSON("https://music.163.com/api/search/get/web?"+query.Encode(), neteaseHeaders, &search); err != nil {
		return nil
	}

	type candidate struct {
		id    int64
		score float64
	}
	var candidates []candidate
	for _, s := range search.Result.Songs {
		artist := ""
		if len(s.Artists) > 0 {
			artist = s.Artists[0].Name
		}
		if score := matchScore(tr, s.Name, artist, time.Duration(s.Duration)*time.Millisecond); score > 0 {
			candidates = append(candidates, candidate{s.ID, score})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })

	// A song that matches may still carry no words, so the next best is
	// asked as well, as far as three.
	for i, cand := range candidates {
		if i == 3 {
			break
		}
		var answer struct {
			LRC struct {
				Lyric string `json:"lyric"`
			} `json:"lrc"`
		}
		raw := fmt.Sprintf("https://music.163.com/api/song/lyric?id=%d&lv=1&kv=1&tv=-1", cand.id)
		if err := getJSON(raw, neteaseHeaders, &answer); err != nil {
			continue
		}
		if strings.TrimSpace(answer.LRC.Lyric) != "" {
			return &found{text: answer.LRC.Lyric, source: "网易云音乐"}
		}
	}
	return nil
}

var lrclibHeaders = map[string]string{"User-Agent": appUA}

// lrclibLyrics searches LRCLIB, which knows the words of songs in English
// and other languages, for the track by its title.
func lrclibLyrics(tr Track) *found {
	query := url.Values{}
	query.Set("track_name", tr.Title)
	if tr.Artist != "" {
		query.Set("artist_name", tr.Artist)
	}
	var rows []struct {
		TrackName    string  `json:"trackName"`
		ArtistName   string  `json:"artistName"`
		Duration     float64 `json:"duration"`
		SyncedLyrics string  `json:"syncedLyrics"`
		PlainLyrics  string  `json:"plainLyrics"`
	}
	if err := getJSON("https://lrclib.net/api/search?"+query.Encode(), lrclibHeaders, &rows); err != nil {
		return nil
	}
	best, bestScore := -1, 0.0
	for i, r := range rows {
		if score := matchScore(tr, r.TrackName, r.ArtistName, time.Duration(r.Duration*float64(time.Second))); score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return nil
	}
	text := rows[best].SyncedLyrics
	if strings.TrimSpace(text) == "" {
		text = rows[best].PlainLyrics
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return &found{text: text, source: "LRCLIB"}
}

// localLyrics reads the words that ship with a track: a .lrc file beside
// it, and the lyrics its tags carry.
func localLyrics(path string) *found {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for _, ext := range []string{".lrc", ".LRC"} {
		if data, err := os.ReadFile(base + ext); err == nil && len(data) > 0 {
			return &found{text: string(data), source: "本地歌词文件"}
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if m, err := tag.ReadFrom(f); err == nil {
		if text := m.Lyrics(); strings.TrimSpace(text) != "" {
			return &found{text: text, source: "文件内嵌歌词"}
		}
	}
	return nil
}

// lyricCacheFile is where the words found online are kept, so that a track
// played again needs no search, and none at all without a network.
func lyricCacheFile(path string) string {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return ""
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(path))
	return filepath.Join(dir, "lyrics", fmt.Sprintf("%08x.lrc", h.Sum32()))
}

// findLyrics looks for a track's words where they are likeliest to be:
// beside the file, in its tags, in what an earlier search kept, then online
// by the song's name.
func findLyrics(tr Track) *lyrics {
	if f := localLyrics(tr.Path); f != nil {
		if l := parseLyrics(f.text); l != nil {
			l.source = f.source
			return l
		}
	}
	cache := lyricCacheFile(tr.Path)
	if cache != "" {
		if data, err := os.ReadFile(cache); err == nil {
			if l := parseLyrics(string(data)); l != nil {
				l.source = "已缓存的歌词"
				return l
			}
		}
	}
	f := neteaseLyrics(tr)
	if f == nil {
		f = lrclibLyrics(tr)
	}
	if f == nil {
		return nil
	}
	l := parseLyrics(f.text)
	if l == nil {
		return nil
	}
	l.source = f.source
	if cache != "" {
		_ = os.MkdirAll(filepath.Dir(cache), 0o755)
		_ = os.WriteFile(cache, []byte(f.text), 0o644)
	}
	return l
}

// lyricState says what is known of a track's words so far.
type lyricState int

const (
	lyricLoading lyricState = iota // the search is under way
	lyricReady                     // the words are there, which may be none
	lyricNone                      // nothing to search with
)

// lyricStore keeps the words of the tracks. As the covers, everything in it
// is read and written on the main thread: the search runs on a goroutine
// and arrives through Window.Update.
type lyricStore struct {
	win    *mygo.Window
	closed atomic.Bool

	byPath map[string]*lyrics
	failed map[string]bool
	busy   map[string]bool
	// heights caches how tall each lyric line stands at its resting size,
	// by track, size and width, so that the lines outside the built window
	// can stand as one spacer of the right height without being laid out.
	heights map[string]map[int]float32
	// offsets caches where each line starts, from the heights, so the
	// scroll can be told which line it is looking at.
	offsets map[string][]float32
}

func newLyricStore() *lyricStore {
	return &lyricStore{
		byPath:  map[string]*lyrics{},
		failed:  map[string]bool{},
		busy:    map[string]bool{},
		heights: map[string]map[int]float32{},
		offsets: map[string][]float32{},
	}
}

// get returns what is known of a track's words, and starts the search when
// it has not begun. With no window, as in a test, there is nothing to
// search for.
func (s *lyricStore) get(tr Track) (*lyrics, lyricState) {
	if l, ok := s.byPath[tr.Path]; ok {
		return l, lyricReady
	}
	if s.failed[tr.Path] {
		return nil, lyricReady
	}
	if s.win == nil || s.closed.Load() {
		return nil, lyricNone
	}
	if !s.busy[tr.Path] {
		s.busy[tr.Path] = true
		go s.load(tr)
	}
	return nil, lyricLoading
}

func (s *lyricStore) load(tr Track) {
	l := findLyrics(tr)
	win := s.win
	if win == nil || s.closed.Load() {
		return
	}
	win.Update(func() {
		if s.closed.Load() {
			return
		}
		delete(s.busy, tr.Path)
		if l == nil {
			s.failed[tr.Path] = true
			return
		}
		s.byPath[tr.Path] = l
	})
}

// close stops the store from reaching for the window, as the app quits.
func (s *lyricStore) close() { s.closed.Store(true) }

// forget drops what is known about a path, as when its track leaves the
// playlist. A search still under way is left to land: it is cached then,
// and asking again before it lands would only search twice.
func (s *lyricStore) forget(path string) {
	delete(s.byPath, path)
	delete(s.failed, path)
}

// reset forgets everything, as when the playlist is cleared.
func (s *lyricStore) reset() {
	s.byPath = map[string]*lyrics{}
	s.failed = map[string]bool{}
	s.busy = map[string]bool{}
	s.heights = map[string]map[int]float32{}
	s.offsets = map[string][]float32{}
}
