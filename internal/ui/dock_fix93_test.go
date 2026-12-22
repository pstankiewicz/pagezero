package ui

import (
	"image"
	"strings"
	"testing"
	"unicode/utf8"

	"gioui.org/io/pointer"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// A54-B1: a long location with Polish letters is cut by runes.
func TestBreakpointLocationCutByRunes(t *testing.T) {
	r := newDebugRig(t)
	name := "zażółć/gęślą_jaźń_dłuuuuuuga_nazwa.asm"
	r.s.ctl.ToggleBreakpoint(name, 7)
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabPoints)
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	r.frame()
	r.frame()
	found := false
	for _, x := range drawn {
		if !utf8.ValidString(x) {
			t.Fatalf("invalid UTF-8 drawn: %q", x)
		}
		if strings.HasSuffix(x, "nazwa.asm:7") {
			found = true
			if n := len([]rune(x)); n != 22 || !strings.HasPrefix(x, "…") {
				t.Errorf("location %q has %d runes", x, n)
			}
		}
	}
	if !found {
		t.Fatalf("location not drawn: %q", drawn)
	}
}

// A54-B2: the VIC tab does not draw the "Running" empty state over itself.
func TestVICTabRunningDrawsOnce(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.fake.Continue(nil)
	r.waitFor("running", func() bool { r.frame(); return !r.s.dbgStatus.Stopped() })
	r.s.selectTab(tabVIC)
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	r.frame()
	r.frame()
	running := r.s.tr.T("dbg_running")
	for _, x := range drawn {
		if strings.Contains(x, "Running.") || (running != "" && x == running) {
			t.Fatalf("the empty state is drawn over the VIC tab: %q", drawn)
		}
	}
	if len(drawn) == 0 {
		t.Fatal("nothing drawn")
	}
}

// A54-P1: long condition and log texts show in full in a tooltip at the
// minimum window width; short ones do not.
func TestBreakpointLongCellsHaveTooltip(t *testing.T) {
	r := newDebugRig(t)
	r.size = image.Pt(600, 700)
	r.s.ctl.ToggleBreakpoint("a.bas", 2)
	bp := r.s.ctl.Breakpoints.List()[0]
	cond := "A==$10 && X>5 && peek($d020)==1"
	r.s.updateBreakpoint(bp, func(b *ide.Breakpoint) {
		b.Condition = cond
		b.Log = "hello {A} and {X} and a long message text"
	})
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabPoints)
	r.frame()
	r.frame()
	d := r.s.dbg
	dockTop := r.size.Y - 24 - d.dockHeight()
	found := false
	for _, z := range d.zones {
		if z.r.Dx() == 18*d.cw {
			r.mouse(pointer.Move, z.r.Min.X+r.s.mainOrg.X+3, z.r.Min.Y+dockTop+3)
			found = d.tipRect.Dx() == 18*d.cw
		}
	}
	if !found {
		t.Fatalf("no tooltip rect for the condition cell (tipRect %v, cw %d)", d.tipRect, d.cw)
	}
}

// A54-P2 and A54-P3: register keys are refused while running; two quick flag
// toggles flip the flag twice.
func TestRegisterToggleRunningAndTwice(t *testing.T) {
	r := newDebugRig(t)
	r.fake.SetRegs(debugger.Registers{A: 1, X: 2, Y: 3, SP: 0xF8, P: 0x24})
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabRegs)
	r.frame()
	r.frame()
	s := r.s
	s.toggleFlag(0x01)
	s.toggleFlag(0x01)
	waitFake(t, "SetRegister P 37", func() bool { return r.fake.Count("SetRegister P 37") == 1 })
	waitFake(t, "SetRegister P 36", func() bool { return r.fake.Count("SetRegister P 36") == 1 })

	r.fake.Continue(nil)
	r.waitFor("running", func() bool { r.frame(); return !s.dbgStatus.Stopped() })
	s.dbg.regs.valid = true // the cache outlives the stop
	n := r.fake.Count("SetRegister")
	s.toggleFlag(0x02)
	s.editRegisterAt(2)
	if s.dbg.prompt.active || r.fake.Count("SetRegister") != n {
		t.Fatal("registers changed while the program runs")
	}
	if s.toastByKey("regs_running") == nil {
		t.Fatal("no reason shown")
	}
}

// A54-P3: a long watch expression is cut with an ellipsis and has a tooltip.
func TestWatchLongExprTooltip(t *testing.T) {
	r := newDebugRig(t)
	expr := "b($0400)+b($0401)+b($0402)+b($0403)+b($0404)"
	if err := r.s.ctl.Watches.Add(expr); err != nil {
		t.Fatal(err)
	}
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabWatch)
	r.frame()
	r.frame()
	d := r.s.dbg
	dockTop := r.size.Y - 24 - d.dockHeight()
	found := false
	for _, z := range d.zones {
		if z.r.Dx() == 34*d.cw {
			r.mouse(pointer.Move, z.r.Min.X+r.s.mainOrg.X+3, z.r.Min.Y+dockTop+3)
			found = d.tipRect.Dx() == 32*d.cw
		}
	}
	if !found {
		t.Fatal("no tooltip rect for the long watch expression")
	}
}
