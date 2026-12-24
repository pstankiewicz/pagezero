package emu

import "pagezero/internal/c64emu"

// Typed keys. A character typed on the host is a chord of matrix keys (see
// c64emu.SymbolicKeys) that is held for tapHold frames, so the KERNAL's scan
// (once a frame) sees it, and then released for tapGap frames, so two equal
// characters in a row are two presses. The chords wait in a queue that is
// worked off on the session's goroutine, one step per machine frame: fast
// typing loses nothing and doubles nothing.
const (
	tapHold  = 2  // frames a chord is down
	tapGap   = 1  // frames between two chords
	tapQueue = 64 // chords waiting; typing beyond that is dropped
)

// KeyCode is a key of the matrix as row*8+column.
func KeyCode(row, col int) int { return row<<3 | col }

type tapper struct {
	queue [][]int
	cur   []int
	wait  int
}

// push queues a chord; it reports false when the queue is full.
func (t *tapper) push(chord []int) bool {
	if len(chord) == 0 {
		return true
	}
	if len(t.queue) >= tapQueue {
		return false
	}
	t.queue = append(t.queue, chord)
	return true
}

// step is called once before each machine frame.
func (t *tapper) step(set func(row, col int, down bool)) {
	if t.wait > 0 {
		t.wait--
		if t.wait > 0 {
			return
		}
		if t.cur != nil {
			for _, k := range t.cur {
				set(k>>3, k&7, false)
			}
			t.cur = nil
			t.wait = tapGap
			return
		}
	}
	if len(t.queue) == 0 {
		return
	}
	t.cur = t.queue[0]
	t.queue[0] = nil
	t.queue = t.queue[1:]
	for _, k := range t.cur {
		set(k>>3, k&7, true)
	}
	t.wait = tapHold
}

// reset drops the queue and forgets the chord that is down (the caller
// releases the keys).
func (t *tapper) reset() { *t = tapper{} }

// Tap queues a chord of matrix keys (KeyCode) to be pressed together, held
// for a few frames and released.
func (s *Session) Tap(chord []int) {
	c := append([]int(nil), chord...)
	s.Do(func(*c64emu.Machine) { s.taps.push(c) })
}

func (s *Session) stepTaps() {
	s.taps.step(s.m.SetKey)
}
