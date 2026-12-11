// Package motion holds the short transitions of the window: a hover or a
// press that fades a button's fill, the selection mark of a tab row that
// slides to the new tab, a menu that fades in, a notification that slides
// in and fades out. Every transition lasts Duration with an ease-out curve
// and asks for frames only while it runs: when it ends, nothing more is
// due, so an idle window draws nothing.
//
// Reduce motion (Settings) turns every transition off: values jump to
// their end at once and no frame is asked for.
//
// A value lives in the state of its control and is driven from the frame
// with the frame's clock (gtx.Now), so tests can step it with their own
// clock.
package motion

import (
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

// Duration is the length of every transition.
const Duration = 120 * time.Millisecond

var reduced atomic.Bool

// SetReduced turns the transitions off (on) or on again.
func SetReduced(on bool) { reduced.Store(on) }

// Reduced reports whether the transitions are off.
func Reduced() bool { return reduced.Load() }

// Ease is the ease-out curve (cubic) for t from 0 to 1.
func Ease(t float32) float32 {
	switch {
	case t <= 0:
		return 0
	case t >= 1:
		return 1
	}
	u := 1 - t
	return 1 - u*u*u
}

// Value eases between 0 and 1. The zero Value rests at 0.
type Value struct {
	from, to float32
	start    time.Time
}

// At sets the target (on: 1, off: 0) at now and returns the value at now
// and whether the transition still runs.
func (v *Value) At(now time.Time, on bool) (float32, bool) {
	target := float32(0)
	if on {
		target = 1
	}
	if target != v.to {
		cur, _ := v.value(now)
		v.from, v.to, v.start = cur, target, now
	}
	if reduced.Load() {
		v.from = v.to
	}
	return v.value(now)
}

// Animate is At with the frame's clock; while the transition runs it asks
// for the next frame.
func (v *Value) Animate(gtx layout.Context, on bool) float32 {
	x, run := v.At(gtx.Now, on)
	if run {
		gtx.Execute(op.InvalidateCmd{})
	}
	return x
}

// Snap puts the value at its end (on: 1, off: 0) without a transition.
func (v *Value) Snap(on bool) {
	v.to = 0
	if on {
		v.to = 1
	}
	v.from = v.to
}

// Running reports whether a transition runs at now.
func (v *Value) Running(now time.Time) bool {
	_, run := v.value(now)
	return run
}

func (v *Value) value(now time.Time) (float32, bool) {
	if v.from == v.to {
		return v.to, false
	}
	el := now.Sub(v.start)
	if el >= Duration {
		v.from = v.to
		return v.to, false
	}
	return v.from + (v.to-v.from)*Ease(float32(max(el, 0))/float32(Duration)), true
}

// Span is a mark (the selection of a tab row) that slides from the item
// it marked to the next one. It slides only when the marked item changes:
// a window that is resized or a row that scrolls moves it at once.
type Span struct {
	key      int
	from, to [2]int
	p        Value
	set      bool
}

// At returns the mark's ends (a, b: the left and right edge of the item
// key, this frame) and asks for frames while it slides.
func (s *Span) At(gtx layout.Context, key, a, b int) (int, int) {
	target := [2]int{a, b}
	switch {
	case !s.set || reduced.Load():
		s.set, s.key, s.from, s.to = true, key, target, target
		s.p.Snap(true)
	case key != s.key:
		x0, x1 := s.cur(gtx.Now)
		s.key, s.from, s.to = key, [2]int{x0, x1}, target
		s.p.Snap(false)
		s.p.At(gtx.Now, true)
	default:
		s.to = target
	}
	x0, x1 := s.cur(gtx.Now)
	if s.p.Running(gtx.Now) {
		gtx.Execute(op.InvalidateCmd{})
	}
	return x0, x1
}

// Reset forgets the mark: the next At puts it in place without sliding.
func (s *Span) Reset() { s.set = false }

func (s *Span) cur(now time.Time) (int, int) {
	v, _ := s.p.At(now, true)
	if v >= 1 {
		return s.to[0], s.to[1]
	}
	lerp := func(a, b int) int {
		d := float32(b-a) * v
		if d < 0 {
			return a + int(d-0.5)
		}
		return a + int(d+0.5)
	}
	return lerp(s.from[0], s.to[0]), lerp(s.from[1], s.to[1])
}
