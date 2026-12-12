package motion

import (
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
)

// frame runs f in a frame at now and reports whether a frame was asked
// for.
func frame(now time.Time, f func(gtx layout.Context)) bool {
	var r input.Router
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Now: now, Source: r.Source()}
	f(gtx)
	r.Frame(&ops)
	_, ok := r.WakeupTime()
	return ok
}

func TestEase(t *testing.T) {
	if Ease(0) != 0 || Ease(1) != 1 || Ease(-1) != 0 || Ease(2) != 1 {
		t.Fatal("ends")
	}
	prev := float32(0)
	for i := 1; i <= 10; i++ {
		v := Ease(float32(i) / 10)
		if v <= prev {
			t.Fatalf("not rising at %d", i)
		}
		prev = v
	}
	// Ease-out: more than half the way in the first half of the time.
	if Ease(0.5) <= 0.5 {
		t.Fatalf("Ease(0.5) = %v", Ease(0.5))
	}
}

// A transition runs for Duration, asks for frames while it runs and none
// after it ended.
func TestValueFinishesAndStopsAskingForFrames(t *testing.T) {
	SetReduced(false)
	var v Value
	t0 := time.Now()
	var x float32
	if frame(t0, func(gtx layout.Context) { x = v.Animate(gtx, false) }) || x != 0 {
		t.Fatal("a value at rest asks for frames")
	}
	if !frame(t0, func(gtx layout.Context) { x = v.Animate(gtx, true) }) || x != 0 {
		t.Fatalf("the start: %v", x)
	}
	if !frame(t0.Add(Duration/2), func(gtx layout.Context) { x = v.Animate(gtx, true) }) || x <= 0.5 || x >= 1 {
		t.Fatalf("half way: %v", x)
	}
	if frame(t0.Add(Duration), func(gtx layout.Context) { x = v.Animate(gtx, true) }) || x != 1 {
		t.Fatalf("the end asks for frames or is not 1: %v", x)
	}
	if frame(t0.Add(time.Hour), func(gtx layout.Context) { x = v.Animate(gtx, true) }) || x != 1 {
		t.Fatal("frames after the end")
	}
	// Turning back half way starts from where it is.
	t1 := t0.Add(time.Hour)
	v.At(t1, false)
	mid, _ := v.At(t1.Add(Duration/2), false)
	v2, run := v.At(t1.Add(Duration/2), true)
	if !run || v2 != mid {
		t.Fatalf("reversal jumped: %v -> %v", mid, v2)
	}
	if x, run := v.At(t1.Add(Duration/2+Duration), true); run || x != 1 {
		t.Fatalf("reversal did not end: %v %v", x, run)
	}
}

// Reduce motion: every value jumps to its end and no frame is asked for.
func TestReducedSkipsTransitions(t *testing.T) {
	SetReduced(true)
	defer SetReduced(false)
	var v Value
	var s Span
	t0 := time.Now()
	var x float32
	if frame(t0, func(gtx layout.Context) { x = v.Animate(gtx, true) }) || x != 1 {
		t.Fatalf("value %v", x)
	}
	frame(t0, func(gtx layout.Context) { s.At(gtx, 0, 0, 10) })
	var a, b int
	if frame(t0, func(gtx layout.Context) { a, b = s.At(gtx, 1, 100, 120) }) || a != 100 || b != 120 {
		t.Fatalf("span %d %d", a, b)
	}
	if !Reduced() {
		t.Fatal("Reduced")
	}
}

// A span slides only when its item changes, ends there, and moves at once
// with its item otherwise.
func TestSpanSlides(t *testing.T) {
	SetReduced(false)
	var s Span
	t0 := time.Now()
	var a, b int
	if frame(t0, func(gtx layout.Context) { a, b = s.At(gtx, 0, 0, 50) }) || a != 0 || b != 50 {
		t.Fatal("the first position slides")
	}
	if frame(t0, func(gtx layout.Context) { a, b = s.At(gtx, 0, 10, 60) }) || a != 10 {
		t.Fatal("a moved item slides")
	}
	if !frame(t0, func(gtx layout.Context) { a, b = s.At(gtx, 1, 100, 160) }) || a != 10 || b != 60 {
		t.Fatalf("a new item: %d %d", a, b)
	}
	if !frame(t0.Add(Duration/2), func(gtx layout.Context) { a, b = s.At(gtx, 1, 100, 160) }) || a <= 10 || a >= 100 {
		t.Fatalf("half way: %d %d", a, b)
	}
	if frame(t0.Add(Duration), func(gtx layout.Context) { a, b = s.At(gtx, 1, 100, 160) }) || a != 100 || b != 160 {
		t.Fatalf("the end: %d %d", a, b)
	}
	s.Reset()
	if frame(t0.Add(Duration), func(gtx layout.Context) { a, b = s.At(gtx, 2, 5, 6) }) || a != 5 {
		t.Fatal("after Reset it slides")
	}
}

func TestParseGSettingsBool(t *testing.T) {
	for _, c := range []struct {
		in      string
		val, ok bool
	}{
		{"true\n", true, true}, {" false \r\n", false, true}, {"", false, false},
		{"'true'", false, false}, {"uint32 1", false, false}, {"TRUE", false, false},
		{strings.Repeat("true ", 100), false, false},
	} {
		if v, ok := parseGSettingsBool(c.in); v != c.val || ok != c.ok {
			t.Errorf("parseGSettingsBool(%q) = %v, %v; want %v, %v", c.in, v, ok, c.val, c.ok)
		}
	}
}

func TestIniAnimations(t *testing.T) {
	for _, c := range []struct {
		in     string
		en, ok bool
	}{
		{"[Settings]\ngtk-enable-animations=false\n", false, true},
		{"[Settings]\r\ngtk-enable-animations = true\r\n", true, true},
		{"[Settings]\n# gtk-enable-animations=false\n", false, false},
		{"[Settings]\ngtk-enable-animations=0\n", false, true},
		{"[Settings]\ngtk-enable-animations=maybe\n", false, false},
		{"[Settings]\ngtk-enable-animations=false\ngtk-enable-animations=true", true, true},
		{"gtk-theme-name=Adwaita\n", false, false},
		{"", false, false},
	} {
		if en, ok := iniAnimations([]byte(c.in)); en != c.en || ok != c.ok {
			t.Errorf("iniAnimations(%q) = %v, %v; want %v, %v", c.in, en, ok, c.en, c.ok)
		}
	}
}
