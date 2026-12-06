package main

import (
	"bytes"
	"hash/fnv"
	"image"
	_ "image/gif" // registers GIF, which some tags carry
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"sync/atomic"

	"github.com/dhowden/tag"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

// cover is a track's artwork at one size, with the color the rest of the
// window takes from it.
type cover struct {
	bitmap  *ui.Bitmap
	ambient ui.Color
}

// artStore keeps the artwork the views show. Everything in it is read and
// written on the main thread, as the views are: decoding happens on
// goroutines and arrives through Window.Update, which is where the bitmaps
// are made, as drawing does.
type artStore struct {
	win *mygo.Window
	// closed is set as the app quits; the goroutines reading covers check it
	// before they reach for the window.
	closed atomic.Bool

	// thumbs holds the small covers of the rows and the album grid, by
	// track path, with the order they were asked in, to drop the oldest.
	thumbs     map[string]*cover
	thumbOrder []string
	// thumbBusy names the covers being read, so that the frames built
	// while one is on its way do not ask for it again.
	thumbBusy map[string]bool
	// failed remembers the paths with no readable picture, so a row that
	// scrolls back into view does not read the file again.
	failed map[string]bool

	// big is the cover of the playing track at full size, and bigNext the
	// track whose cover is wanted once the one being read is there.
	big       *cover
	bigPath   string
	bigNext   string
	largeBusy bool
}

// maxThumbs bounds what the row covers hold. A list builds only the rows in
// view, so this is a few screens' worth; beyond it the oldest go, and a row
// that scrolls back asks for its cover again.
const maxThumbs = 160

// thumbSide is the longest side of a row or grid cover, in pixels: enough
// for a cover shown at twice the size of the largest thumbnail on a
// high-density screen.
const thumbSide = 320

// largeSide is the longest side of the cover of the playing track.
const largeSide = 900

func newArtStore() *artStore {
	return &artStore{
		thumbs:    map[string]*cover{},
		thumbBusy: map[string]bool{},
		failed:    map[string]bool{},
	}
}

// thumb returns the small cover of the track at path, asking for it to be
// read when it is not there yet. It returns nil until the cover arrives, and
// for a track that has none.
func (s *artStore) thumb(path string) *cover {
	if c, ok := s.thumbs[path]; ok {
		return c
	}
	if s.failed[path] || s.win == nil || s.closed.Load() || s.thumbBusy[path] {
		return nil
	}
	s.thumbBusy[path] = true
	s.load(path, thumbSide, func(c *cover) {
		delete(s.thumbBusy, path)
		if c == nil {
			s.failed[path] = true
			return
		}
		s.thumbs[path] = c
		s.thumbOrder = append(s.thumbOrder, path)
		for len(s.thumbOrder) > maxThumbs {
			oldest := s.thumbOrder[0]
			s.thumbOrder = s.thumbOrder[1:]
			delete(s.thumbs, oldest)
		}
	})
	return nil
}

// large returns the full-size cover of the track at path, reading it when
// the playing track changed. Until the new picture arrives it returns the
// one before it, so that the cover of a new record fades in over the old
// one rather than over a placeholder.
func (s *artStore) large(path string) *cover {
	if path == s.bigPath {
		return s.big
	}
	if s.failed[path] {
		return nil
	}
	if s.win == nil || s.closed.Load() {
		return s.big
	}
	if s.largeBusy {
		// One picture is read at a time; the last one asked for is read
		// when it is there.
		s.bigNext = path
		return s.big
	}
	s.largeBusy = true
	s.load(path, largeSide, func(c *cover) {
		s.largeBusy = false
		s.bigPath = path
		s.big = c
		if c == nil {
			s.failed[path] = true
		}
		if next := s.bigNext; next != "" && next != s.bigPath {
			s.bigNext = ""
			s.large(next)
		}
	})
	return s.big
}

// load reads the cover of path on another goroutine and hands the decoded
// picture to done on the main thread, where the bitmap is made. A track
// without a readable picture calls done with nil.
func (s *artStore) load(path string, maxSide int, done func(*cover)) {
	go func() {
		img := decodeCover(path, maxSide)
		win := s.win
		if win == nil || s.closed.Load() {
			return
		}
		win.Update(func() {
			if s.closed.Load() {
				return
			}
			if img == nil {
				done(nil)
				return
			}
			// A *image.RGBA is taken without a copy, so its pixels stay as
			// they are until the next Update.
			done(&cover{bitmap: ui.NewBitmap(img), ambient: dominantColor(img)})
		})
	}()
}

// close stops the store from reaching for the window, as the app quits.
func (s *artStore) close() { s.closed.Store(true) }

// forget drops what is known about a path, as when its track leaves the
// playlist. A cover still being read is left to arrive: it is cached then,
// and asking again before it lands would only read the file twice.
func (s *artStore) forget(path string) {
	delete(s.thumbs, path)
	delete(s.failed, path)
	if s.bigPath == path {
		s.big, s.bigPath = nil, ""
	}
	if s.bigNext == path {
		s.bigNext = ""
	}
}

// reset forgets everything, as when the playlist is cleared.
func (s *artStore) reset() {
	s.thumbs = map[string]*cover{}
	s.thumbOrder = nil
	s.failed = map[string]bool{}
	s.big, s.bigPath, s.bigNext = nil, "", ""
}

// decodeCover reads the picture embedded in the file at path and scales it
// to maxSide. It returns nil when the file has no picture or one that cannot
// be decoded.
func decodeCover(path string, maxSide int) *image.RGBA {
	data := embeddedPicture(path)
	if len(data) == 0 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	if longest := max(w, h); longest > maxSide {
		k := float64(maxSide) / float64(longest)
		w, h = max(1, int(math.Round(float64(w)*k))), max(1, int(math.Round(float64(h)*k)))
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

// embeddedPicture returns the bytes of the picture the file's tags carry, or
// nil when it has none.
func embeddedPicture(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	m, err := tag.ReadFrom(f)
	if err != nil {
		return nil
	}
	if p := m.Picture(); p != nil && len(p.Data) > 0 {
		return p.Data
	}
	return nil
}

// dominantColor finds the color that best stands for a cover: the most
// common one among those that are colorful enough to tint the window with,
// rather than the average, which a photograph's many dark pixels would drag
// toward black.
func dominantColor(img image.Image) ui.Color {
	b := img.Bounds()
	const bins = 5
	var sum [bins * bins * bins][3]float64
	var cnt [bins * bins * bins]float64

	step := max(1, max(b.Dx(), b.Dy())/56)
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			r, g, bl, _ := img.At(x, y).RGBA()
			cr, cg, cb := float64(r>>8), float64(g>>8), float64(bl>>8)
			idx := (int(cr)*bins/256)*bins*bins + (int(cg)*bins/256)*bins + int(cb)*bins/256
			sum[idx][0] += cr
			sum[idx][1] += cg
			sum[idx][2] += cb
			cnt[idx]++
		}
	}

	var total float64
	for _, n := range cnt {
		total += n
	}
	if total == 0 {
		return ui.Transparent
	}

	best, bestScore := -1, 0.0
	for i, n := range cnt {
		if n == 0 {
			continue
		}
		cr, cg, cb := sum[i][0]/n, sum[i][1]/n, sum[i][2]/n
		lum := (0.2126*cr + 0.7152*cg + 0.0722*cb) / 255
		// Near-black and near-white say nothing about the record, and would
		// leave the window untinted.
		if lum < 0.1 || lum > 0.9 {
			continue
		}
		score := (n / total) * (0.3 + saturation(cr, cg, cb))
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	if best < 0 {
		return ui.Transparent
	}
	n := cnt[best]
	return ambientTone(sum[best][0]/n, sum[best][1]/n, sum[best][2]/n)
}

// saturation is how far a color is from its own gray, from 0 to 1.
func saturation(r, g, b float64) float64 {
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	if hi == 0 {
		return 0
	}
	return (hi - lo) / hi
}

// ambientTone turns a cover's color into one the window can be washed with:
// saturated enough to read as that color, and never brighter than a mid
// tone, so white text on the glass over it stays legible.
func ambientTone(r, g, b float64) ui.Color {
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	// Pull the color away from gray, so a muted cover still tints.
	if hi > 0 {
		k := 0.55 + 0.45*(hi-lo)/hi
		mid := (hi + lo) / 2
		r, g, b = mid+(r-mid)*k*1.15, mid+(g-mid)*k*1.15, mid+(b-mid)*k*1.15
	}
	// Cap the brightness.
	if hi = math.Max(r, math.Max(g, b)); hi > 200 {
		k := 200 / hi
		r, g, b = r*k, g*k, b*k
	}
	return ui.RGB(clampByte(r), clampByte(g), clampByte(b))
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// placeholderTone is the color of the cover drawn for a track that has no
// picture: the same hue for the same album, so a record without art still
// reads as one record.
func placeholderTone(key string) ui.Color {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	sum := h.Sum32()
	hue := float64(sum%360) / 360
	r, g, b := hsv(hue, 0.42, 0.52)
	return ui.RGB(clampByte(r*255), clampByte(g*255), clampByte(b*255))
}

// hsv converts a hue, saturation and value to sRGB components from 0 to 1.
func hsv(h, s, v float64) (r, g, b float64) {
	i := math.Floor(h * 6)
	f := h*6 - i
	p, q, t := v*(1-s), v*(1-f*s), v*(1-(1-f)*s)
	switch int(i) % 6 {
	case 0:
		return v, t, p
	case 1:
		return q, v, p
	case 2:
		return p, v, t
	case 3:
		return p, q, v
	case 4:
		return t, p, v
	default:
		return v, p, q
	}
}
