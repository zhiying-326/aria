package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// Dragging the progress bar scrubs: the bar follows the pointer at once,
// no decoder is primed while the pointer holds it, and letting go asks
// for exactly one jump, which lands on the place the pointer left.
func TestScrubbingTheBarFollowsThePointerAndJumpsOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tone.wav")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := audio.NewSound(48000, 1, make([]float32, 48000*3)).WriteWAV(f); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	a := newApp()
	a.tracks = []Track{{Path: path, Title: "tone", Duration: 3 * time.Second}}
	a.current, a.selected = 0, 0
	rf, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ap, err := audio.OpenStream(rf)
	if err != nil {
		t.Fatal(err)
	}
	a.player = &player{ap: ap, f: rf}
	a.progress = 0.5

	tt := ui.NewTester(a.view, 1180, 740)
	tt.Frame()
	r, ok := tt.Find("播放进度")
	if !ok {
		t.Fatal("the bar's progress slider is not in the view")
	}
	y := r.Y + r.H/2

	tt.Press(r.X+r.W*0.5, y)
	tt.Frame()
	if !a.seeking {
		t.Fatal("the press did not start a scrub")
	}
	gen := a.seekGen.Load()

	tt.Move(r.X+r.W*0.8, y)
	tt.Frame()
	if a.seekGen.Load() != gen {
		t.Error("a decoder was primed while the pointer held the bar")
	}
	if want := 0.8 * 3; math.Abs(a.progress-want) > 0.2 {
		t.Errorf("progress = %v, want the pointer's ~%v", a.progress, want)
	}

	tt.Move(r.X+r.W*0.3, y)
	tt.Frame()
	if want := 0.3 * 3; math.Abs(a.progress-want) > 0.2 {
		t.Errorf("progress = %v, want the pointer's ~%v", a.progress, want)
	}

	tt.Release(r.X+r.W*0.3, y)
	tt.Frame()
	if a.seekGen.Load() != gen+1 {
		t.Errorf("the release asked for %d jumps, want 1", a.seekGen.Load()-gen)
	}
	// Prime and swap synchronously, as the worker would off the UI thread.
	select {
	case target := <-a.seekCh:
		a.seekPrime(target, a.seekGen.Load())
	default:
		t.Fatal("the release left no ask for the worker")
	}
	if got := a.player.position().Seconds(); math.Abs(got-0.9) > 0.2 {
		t.Errorf("after the release the player is at %v, want ~0.9", got)
	}
	if math.Abs(a.progress-0.9) > 0.2 {
		t.Errorf("after the release the bar is at %v, want ~0.9", a.progress)
	}
}
