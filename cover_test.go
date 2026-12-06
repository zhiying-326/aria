package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestCoverKeepsItsColors checks that the cover shows the picture as it is:
// the wash of the record's color belongs to the page behind it, not to the
// artwork.
func TestCoverKeepsItsColors(t *testing.T) {
	a := library(6)
	img := image.NewRGBA(image.Rect(0, 0, 400, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 400; x++ {
			c := color.RGBA{255, 0, 0, 255}
			switch {
			case x >= 200 && y < 200:
				c = color.RGBA{0, 255, 0, 255}
			case x < 200 && y >= 200:
				c = color.RGBA{0, 0, 255, 255}
			case x >= 200 && y >= 200:
				c = color.RGBA{255, 255, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	tr := a.tracks[a.current]
	a.art.bigPath = tr.Path
	a.art.big = &cover{bitmap: ui.NewBitmap(img), ambient: ui.RGB(200, 30, 60)}
	a.expanded = true

	tt := ui.NewTester(a.view, 1120, 720)
	tt.SetTitleBar(ui.TitleBar{Height: 52, Right: 138, Bottom: 52})
	tt.Frame()
	for range 6 {
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	im := tt.Image()

	// The cover's box: where the page's layout puts it.
	l := newNPLayout(1120, 720, npTitleLine)
	x0 := int(l.side)
	y0 := npPadTop + npBarH + npBarGap
	size := int(l.art)
	want := map[string]color.RGBA{
		"top left":     {255, 0, 0, 255},
		"top right":    {0, 255, 0, 255},
		"bottom left":  {0, 0, 255, 255},
		"bottom right": {255, 255, 0, 255},
	}
	at := map[string][2]int{
		"top left":     {x0 + size/4, y0 + size/4},
		"top right":    {x0 + size*3/4, y0 + size/4},
		"bottom left":  {x0 + size/4, y0 + size*3/4},
		"bottom right": {x0 + size*3/4, y0 + size*3/4},
	}
	for name, w := range want {
		p := at[name]
		got := im.RGBAAt(p[0], p[1])
		t.Logf("%-13s at %v: got %v, want %v", name, p, got, w)
		if absDiff(got, w) > 12 {
			t.Errorf("%s of the cover is %v, want %v: the artwork is tinted", name, got, w)
		}
	}

	path := filepath.Join(os.TempDir(), "aria-cover-colors.png")
	f, _ := os.Create(path)
	defer f.Close()
	_ = png.Encode(f, im)
	t.Log(path)
}

func absDiff(a, b color.RGBA) int {
	d := func(x, y uint8) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return max(d(a.R, b.R), max(d(a.G, b.G), d(a.B, b.B)))
}
