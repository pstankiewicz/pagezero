package ui

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"pagezero/internal/settings"
	"pagezero/internal/ui/kit"
	"pagezero/internal/ui/motion"
)

// The tests do not follow the Reduce motion of the machine they run on:
// the system "asks" for reduced motion, so a window with the default
// setting draws no transitions and the tests that step frames with the
// wall clock see what they saw before. The tests of the transitions turn
// them on with fullMotion.
func init() { systemReducedMotion = func() bool { return true } }

// fullMotion turns the transitions on for one test.
func fullMotion(t *testing.T, s *state) {
	t.Helper()
	s.applyMotion(settings.MotionFull, false)
	t.Cleanup(func() { s.applyMotion(settings.MotionSystem, false) })
}

// due reports whether the router has a frame due and takes the request.
func (r *btnRig) due() bool {
	_, ok := r.router.WakeupTime()
	return ok
}

// A button's hover fades in over motion.Duration: frames are asked for
// while it runs and none once it ended; the same for the fade out.
func TestButtonHoverFadesAndStops(t *testing.T) {
	var st btnState
	box := image.Rect(10, 10, 110, 38)
	rig := newBtnRig(t, nil)
	fullMotion(t, rig.s)
	rig.draw = func(gtx layout.Context) {
		rig.s.btn(gtx, &st, box, btnSpec{label: "Build", noTip: true})
	}
	rig.frame()
	rig.due()
	rig.pointer(pointer.Move, image.Pt(50, 20))
	rig.frame()
	if !st.hover || !rig.due() {
		t.Fatal("the hover does not fade in")
	}
	mid, _ := st.hv.At(rig.now.Add(motion.Duration/2), true)
	if mid <= 0 || mid >= 1 {
		t.Fatalf("half way %v", mid)
	}
	rig.now = rig.now.Add(motion.Duration)
	rig.frame()
	if rig.due() {
		t.Fatal("frames are due after the fade ended")
	}
	rig.frame()
	if rig.due() {
		t.Fatal("an idle hovered button asks for frames")
	}
	rig.pointer(pointer.Move, image.Pt(300, 150))
	rig.frame()
	if st.hover || !rig.due() {
		t.Fatal("the hover does not fade out")
	}
	rig.now = rig.now.Add(motion.Duration)
	rig.frame()
	if rig.due() {
		t.Fatal("frames are due after the fade out")
	}
	// The fill in between lies between the two ends.
	l := kit.Look{Eased: true, HoverT: 0.5}
	rest, hov := kit.EasedFill(kit.Look{Eased: true}), kit.EasedFill(kit.Look{Eased: true, HoverT: 1})
	if mid := kit.EasedFill(l); mid == rest || mid == hov {
		t.Fatalf("no fill in between: %v %v %v", rest, mid, hov)
	}
}

// Reduce motion: the hover shows at once and asks for no frames.
func TestReduceMotionSkipsTransitions(t *testing.T) {
	var st btnState
	box := image.Rect(10, 10, 110, 38)
	rig := newBtnRig(t, nil)
	rig.s.applyMotion(settings.MotionReduce, false)
	defer rig.s.applyMotion(settings.MotionSystem, false)
	if !motion.Reduced() {
		t.Fatal("the setting did not turn the transitions off")
	}
	rig.draw = func(gtx layout.Context) {
		rig.s.btn(gtx, &st, box, btnSpec{label: "Build", noTip: true})
	}
	rig.frame()
	rig.due()
	rig.pointer(pointer.Move, image.Pt(50, 20))
	rig.frame()
	if v, _ := st.hv.At(rig.now, true); !st.hover || v != 1 || rig.due() {
		t.Fatalf("hover %v at %v, a frame due", st.hover, v)
	}
	// "system" follows the system's answer.
	old := systemReducedMotion
	defer func() { systemReducedMotion = old }()
	systemReducedMotion = func() bool { return true }
	rig.s.applyMotion(settings.MotionSystem, false)
	if !motion.Reduced() {
		t.Fatal("system: on")
	}
	systemReducedMotion = func() bool { return false }
	rig.s.motionSync()
	if motion.Reduced() {
		t.Fatal("system: off again")
	}
}

// A toast slides in and fades out after it closed, then nothing more is
// drawn or due; under Reduce motion it comes and goes at once.
func TestToastSlidesInAndOut(t *testing.T) {
	h := quietHarness(t)
	fullMotion(t, h.s)
	t0 := time.Now()
	ts := h.s.notify(notice{kind: toastError, text: "Build failed"})
	h.frameAt(t0)
	if !ts.in.Running(t0) {
		t.Fatal("the toast does not slide in")
	}
	if _, ok := h.router.WakeupTime(); !ok {
		t.Fatal("no frame for the slide")
	}
	h.frameAt(t0.Add(motion.Duration))
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("frames are due after the toast is in")
	}
	h.s.closeToast(ts, true)
	if len(h.s.toasts.leaving) != 1 {
		t.Fatal("the closed toast does not fade out")
	}
	t1 := t0.Add(time.Second)
	h.frameAt(t1)
	if _, ok := h.router.WakeupTime(); !ok {
		t.Fatal("no frame for the fade out")
	}
	h.frameAt(t1.Add(motion.Duration))
	h.frameAt(t1.Add(motion.Duration + time.Millisecond))
	if len(h.s.toasts.leaving) != 0 {
		t.Fatal("the faded toast is kept")
	}
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("frames are due after the fade out")
	}

	h.s.applyMotion(settings.MotionReduce, false)
	ts = h.s.notify(notice{kind: toastError, text: "Build failed"})
	h.frameAt(t1)
	if _, ok := h.router.WakeupTime(); ok || ts.in.Running(t1) {
		t.Fatal("a toast slides under Reduce motion")
	}
	h.s.closeToast(ts, true)
	if len(h.s.toasts.leaving) != 0 {
		t.Fatal("a toast fades out under Reduce motion")
	}
}

// A menu fades in when it opens and stops asking for frames.
func TestMenuFadesIn(t *testing.T) {
	h := newMenuHarness(t)
	fullMotion(t, h.s)
	t0 := time.Now()
	h.s.openTopMenu(0, false)
	h.frameAt(t0)
	p := h.s.menu.pop
	if p == nil || !p.fade.Running(t0) {
		t.Fatal("the menu does not fade in")
	}
	h.router.WakeupTime()
	h.frameAt(t0.Add(motion.Duration))
	if v, run := p.fade.At(t0.Add(motion.Duration), true); run || v != 1 {
		t.Fatalf("the fade did not end: %v", v)
	}
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("frames are due after the menu is in")
	}
	h.s.closeMenus()
}

// The mark of the shown tab slides to the next tab and stops there.
func TestTabMarkSlides(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "rts\n", "b.asm": "rts\n"})
	h := newHarness(t, "", nil)
	fullMotion(t, h.s)
	h.s.openPath(filepath.Join(root, "a.asm"))
	h.s.openPath(filepath.Join(root, "b.asm"))
	t0 := time.Now()
	h.frameAt(t0)
	h.frameAt(t0.Add(motion.Duration))
	h.router.WakeupTime()
	g := h.s.fgroup()
	if len(g.tabs) < 2 {
		t.Fatalf("%d tabs", len(g.tabs))
	}
	g.ind.Reset()
	h.frameAt(t0.Add(time.Second))
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("frames due before the switch")
	}
	h.s.activate(g, 0)
	t1 := t0.Add(2 * time.Second)
	h.frameAt(t1)
	if _, ok := h.router.WakeupTime(); !ok {
		t.Fatal("the mark does not slide")
	}
	h.frameAt(t1.Add(motion.Duration))
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("frames are due after the slide")
	}
	x0, x1 := g.ind.At(h.gtxAt(t1.Add(motion.Duration)), g.active, g.rects[0].Min.X, g.rects[0].Max.X)
	if x0 != g.rects[0].Min.X || x1 != g.rects[0].Max.X {
		t.Fatalf("mark at %d-%d, tab at %v", x0, x1, g.rects[0])
	}
}

// gtxAt is a context with the harness's router at now, for calls outside
// a frame.
func (h *harness) gtxAt(now time.Time) layout.Context {
	gtx := h.gtxNow()
	gtx.Now = now
	return gtx
}

// Reduce motion is a row of the settings dialog that cycles system, on and
// off and is saved.
func TestReduceMotionSetting(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	defer s.applyMotion(settings.MotionSystem, false)
	s.openSettings()
	row := -1
	for i, r := range s.setd.rows {
		if r.kind == setMotion {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("no Reduce motion row")
	}
	if s.motionMode != settings.MotionSystem || s.settingsValue(s.setd.rows[row]) != "like the system (on)" {
		t.Fatalf("default %q, shown %q", s.motionMode, s.settingsValue(s.setd.rows[row]))
	}
	for _, want := range []string{settings.MotionReduce, settings.MotionFull, settings.MotionSystem} {
		s.settingsToggle(row)
		if got := s.userSettings().UI.Motion(); got != want || s.motionMode != want {
			t.Fatalf("saved %q, mode %q, want %q", got, s.motionMode, want)
		}
		if motion.Reduced() != (want != settings.MotionFull) { // the tests' system reduces
			t.Fatalf("%q: reduced %v", want, motion.Reduced())
		}
	}
	s.settingsToggle(row)
	s.settingsToggle(row)
	if s.settingsValue(s.setd.rows[row]) != "off" {
		t.Fatalf("shown %q", s.settingsValue(s.setd.rows[row]))
	}
	h.frame()
	s.closeSettings()
	s.settleBg() // the toggles' writes end before the edit by hand
	// The window reads it back when the file changed (an edit by hand).
	if err := settings.SetUIReduceMotion(s.cfg.SettingsPath(), settings.MotionReduce); err != nil {
		t.Fatal(err)
	}
	s.langSig = fileSig{}
	s.languageRecheck()
	s.pumpBg(func() bool { return s.motionMode == settings.MotionReduce })
	if s.motionMode != settings.MotionReduce || !motion.Reduced() {
		t.Fatalf("read back %q", s.motionMode)
	}
}

// With the transitions on, an idle window still asks for no frames: after
// the pointer moved over the toolbar, a menu opened and closed and a
// toast came and went, every transition ends and nothing more is due.
func TestNoIdleFramesWithMotion(t *testing.T) {
	h := quietHarness(t)
	fullMotion(t, h.s)
	t0 := time.Now()
	settle := func(at time.Time) {
		t.Helper()
		// The router keeps a request until it is taken, so each frame's
		// is taken; only the last frame's counts.
		for _, d := range []time.Duration{0, motion.Duration, motion.Duration + time.Millisecond} {
			h.frameAt(at.Add(d))
			if d < motion.Duration+time.Millisecond {
				h.router.WakeupTime()
			}
		}
		if wake, ok := h.router.WakeupTime(); ok && !wake.After(at.Add(motion.Duration)) {

			t.Fatalf("a frame is due at %v after the transitions ended (%v)", wake, at.Add(motion.Duration))
		}
	}
	settle(t0)
	h.queueMove(image.Pt(20, 40)) // over the toolbar
	settle(t0.Add(time.Second))
	h.queueMove(image.Pt(950, 300)) // clear of the start screen's buttons
	settle(t0.Add(2 * time.Second))
	h.s.openTopMenu(0, false)
	settle(t0.Add(3 * time.Second))
	h.s.closeMenus()
	settle(t0.Add(4 * time.Second))
	ts := h.s.notify(notice{kind: toastError, text: "Build failed"})
	settle(t0.Add(5 * time.Second))
	h.s.closeToast(ts, true)
	settle(t0.Add(6 * time.Second))
	h.frameAt(t0.Add(7 * time.Second))
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("an idle window asks for frames")
	}
}
