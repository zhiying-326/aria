package main

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/audio/flac"
)

const probeFLAC = "/home/wzy/Music/陈绮贞/华丽的冒险 (2005)/01 - 旅行的意义.flac"

// FFmpeg seeks through the file's seek table and decodes at C speed: the
// first read after a jump costs milliseconds, not the pure-Go decoder's
// hundreds.
func TestFFmpegSeekIsInstant(t *testing.T) {
	f, err := os.Open(probeFLAC)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	d, name, err := audio.NewDecoder(f)
	if err != nil {
		t.Fatal(err)
	}
	if name != "ffmpeg" {
		t.Skipf("decoder is %s, FFmpeg libraries not loaded here", name)
	}
	rate := int64(d.SampleRate())
	buf := make([]float32, 4096)
	for _, sec := range []int64{120, 30, 200} {
		t0 := time.Now()
		if err := d.SetPosition(sec * rate); err != nil {
			t.Fatal(err)
		}
		n, err := d.Read(buf)
		cost := time.Since(t0)
		if err != nil && n == 0 {
			t.Fatal(err)
		}
		t.Logf("seek %ds: %v (n=%d)", sec, cost, n)
		if cost > 50*time.Millisecond {
			t.Errorf("seek to %ds cost %v, want under 50ms", sec, cost)
		}
	}
}

// The FFmpeg path decodes the same sound as the pure-Go one: same samples
// at the same place, within float rounding.
func TestFFmpegDecodesTheSameSound(t *testing.T) {
	f, err := os.Open(probeFLAC)
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	d, name, err := audio.NewDecoder(f)
	if err != nil {
		t.Fatal(err)
	}
	if name != "ffmpeg" {
		t.Skipf("decoder is %s", name)
	}
	g, err := os.Open(probeFLAC)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	ref, err := flac.NewDecoder(g)
	if err != nil {
		t.Fatal(err)
	}
	at := 100 * int64(d.SampleRate())
	if err := d.SetPosition(at); err != nil {
		t.Fatal(err)
	}
	if err := ref.SetPosition(at); err != nil {
		t.Fatal(err)
	}
	a := make([]float32, 65536)
	b := make([]float32, 65536)
	na := fill(d, a)
	nb := fill(ref, b)
	if na != nb {
		t.Fatalf("read %d vs %d samples", na, nb)
	}
	worst := float32(0)
	for i := range na {
		if diff := float32(math.Abs(float64(a[i] - b[i]))); diff > worst {
			worst = diff
		}
	}
	t.Logf("worst sample difference: %v", worst)
	if worst > 1e-3 {
		t.Errorf("samples differ by %v, want the same sound", worst)
	}
}

func fill(d audio.Decoder, buf []float32) int {
	n := 0
	for n < len(buf) {
		m, err := d.Read(buf[n:])
		n += m
		if err != nil {
			break
		}
	}
	return n
}
