package emu

import (
	"slices"
	"testing"
	"time"

	"pagezero/internal/c64emu"
)

// tapRun runs the tapper for n frames and records what each frame saw: the
// set of keys down while the machine ran it.
func tapRun(t *tapper, n int) [][]int {
	down := map[int]bool{}
	var frames [][]int
	for i := 0; i < n; i++ {
		t.step(func(row, col int, d bool) { down[KeyCode(row, col)] = d })
		var f []int
		for k, d := range down {
			if d {
				f = append(f, k)
			}
		}
		slices.Sort(f)
		frames = append(frames, f)
	}
	return frames
}

func TestTapperTypesTextInOrderWithoutLoss(t *testing.T) {
	text := "10 PRINT\"HELLO\":GOTO 10"
	var tp tapper
	var want [][]int
	for _, r := range text {
		chord, ok := c64emu.SymbolicKeys(r)
		if !ok {
			t.Fatalf("%q has no key", r)
		}
		if !tp.push(chord) {
			t.Fatalf("%q dropped", r)
		}
		w := slices.Clone(chord)
		slices.Sort(w)
		want = append(want, w)
	}
	frames := tapRun(&tp, (tapHold+tapGap)*len(text)+4)
	// Each run of equal non-empty frames is one press; chords come in order,
	// two equal characters in a row (LL, 10 ... 10) are two presses.
	var got [][]int
	for i, f := range frames {
		if len(f) > 0 && (i == 0 || !slices.Equal(f, frames[i-1])) {
			got = append(got, f)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("%d presses, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Errorf("press %d (%q): %v, want %v", i, text[i], got[i], want[i])
		}
	}
	// Every press lasts tapHold frames and is followed by a release.
	run := 0
	for _, f := range frames {
		if len(f) > 0 {
			run++
			continue
		}
		if run != 0 && run != tapHold {
			t.Fatalf("a press lasted %d frames", run)
		}
		run = 0
	}
	if len(tp.queue) != 0 || tp.cur != nil {
		t.Fatalf("left over: %v %v", tp.queue, tp.cur)
	}
	if last := frames[len(frames)-1]; len(last) != 0 {
		t.Fatalf("a key is left down: %v", last)
	}
}

func TestTapperShiftComesWithItsKeyAndLetsGo(t *testing.T) {
	var tp tapper
	tp.push([]int{KeyCode(1, 7), KeyCode(7, 3)}) // "
	tp.push([]int{KeyCode(7, 3)})                // 2
	frames := tapRun(&tp, 12)
	if !slices.Equal(frames[0], []int{KeyCode(1, 7), KeyCode(7, 3)}) {
		t.Fatalf("first frame %v", frames[0])
	}
	two := []int{KeyCode(7, 3)}
	for i := tapHold; i < tapHold+tapGap; i++ {
		if len(frames[i]) != 0 {
			t.Fatalf("frame %d: %v, want none", i, frames[i])
		}
	}
	for i := tapHold + tapGap; i < 2*tapHold+tapGap; i++ {
		if !slices.Equal(frames[i], two) {
			t.Fatalf("frame %d: %v, want only 2 (SHIFT stuck?)", i, frames[i])
		}
	}
}

func TestTapperQueueIsBoundedAndResets(t *testing.T) {
	var tp tapper
	n := 0
	for tp.push([]int{KeyCode(1, 2)}) {
		n++
	}
	if n != tapQueue {
		t.Fatalf("queued %d", n)
	}
	tapRun(&tp, 1)
	tp.reset()
	if len(tp.queue) != 0 || tp.cur != nil || tp.wait != 0 {
		t.Fatalf("%+v", tp)
	}
	if !tp.push(nil) {
		t.Fatal("an empty chord is refused")
	}
}

func TestSessionTapRunsAndEnds(t *testing.T) {
	s, err := NewSession(Config{ROMs: synthROMs(t)}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, r := range "A\"B" {
		c, _ := c64emu.SymbolicKeys(r)
		s.Tap(c)
	}
	idle := func() (b bool) {
		done := make(chan bool, 1)
		s.Do(func(*c64emu.Machine) { done <- len(s.taps.queue) == 0 && s.taps.cur == nil })
		select {
		case b = <-done:
		case <-s.done:
		}
		return b
	}
	waitFor(t, "the typed keys", 3*time.Second, idle)
	s.Tap([]int{KeyCode(1, 2)})
	s.ReleaseKeys()
	waitFor(t, "the reset", 3*time.Second, idle)
}
