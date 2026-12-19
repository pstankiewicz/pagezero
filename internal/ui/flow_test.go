package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/flow"
	"pagezero/internal/ide"
	"pagezero/internal/machine"
	"pagezero/internal/profiler"
)

const flowSrc = `*=$0801
!byte $0b,$08,$0a,$00,$9e
!text "2061"
!byte 0,0,0
start:
 jsr init
 jmp mainloop
init:
 sei
 lda #<irq1
 sta $0314
 lda #>irq1
 sta $0315
 lda #50
 sta $d012
 cli
 rts
mainloop:
 jmp mainloop
irq1:
 lda #<irq2
 sta $0314
 lda #>irq2
 sta $0315
 lda #200
 sta $d012
 jmp $ea81
irq2:
 lda #<irq1
 sta $0314
 lda #>irq1
 sta $0315
 lda #50
 sta $d012
 jmp $ea31
`

func flowHarness(t *testing.T, lang string) *harness {
	t.Helper()
	return memProject(t, lang, map[string]string{"main.asm": flowSrc}, "main.asm")
}

func flowOpen(t *testing.T, h *harness) {
	t.Helper()
	h.s.runCommand(ide.CmdViewFlow)
	if !h.s.flow.visible {
		t.Fatalf("not shown: %q", h.s.status)
	}
	h.waitFor("the graph", func() bool { return h.s.flow.g != nil && !h.s.flow.busy })
	h.frame()
	h.frame()
}

func flowNode(t *testing.T, h *harness, name string) int {
	t.Helper()
	for _, n := range h.s.flow.g.Nodes {
		if n.Name == name {
			return n.ID
		}
	}
	t.Fatalf("no routine %q", name)
	return -1
}

func TestFlowCommandsAndReasons(t *testing.T) {
	h := newHarness(t, "", nil)
	for _, c := range ide.FlowCommands {
		if on, _ := h.s.cmdState(c); on {
			t.Errorf("%s enabled without a project", c)
		}
		if why := h.s.specificReason(c); why != "Open a project first." {
			t.Errorf("%s: reason %q", c, why)
		}
	}
	h = flowHarness(t, "en")
	if on, _ := h.s.cmdState(ide.CmdViewFlow); !on {
		t.Error("the view is disabled in an assembly project")
	}
	if on, _ := h.s.cmdState(ide.CmdFlowRefresh); on {
		t.Error("refresh enabled while the view is hidden")
	}
	if why := h.s.specificReason(ide.CmdFlowRefresh); !strings.Contains(why, "Open the Flow view") {
		t.Errorf("reason %q", why)
	}
	// A BASIC project has nothing to show.
	b := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	if on, _ := b.s.cmdState(ide.CmdViewFlow); on {
		t.Error("enabled for a BASIC project")
	}
	if why := b.s.specificReason(ide.CmdViewFlow); !strings.Contains(why, "assembly program") {
		t.Errorf("reason %q", why)
	}
	if h.s.cmdTitle(ide.CmdViewFlow) != "Flow" || h.s.cmdTitle(ide.CmdFlowRefresh) != "Refresh Flow" {
		t.Error("titles")
	}
}

func TestFlowBuildsInTheBackgroundAndShowsTheGraph(t *testing.T) {
	h := flowHarness(t, "en")
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	h.s.runCommand(ide.CmdViewFlow)
	f := &h.s.flow
	if !f.busy || f.g != nil {
		t.Fatal("the graph must be built on a goroutine, not in the command")
	}
	h.waitFor("the graph", func() bool { return f.g != nil && !f.busy })
	h.frame()
	h.frame()
	g := f.g
	if g.Source != flow.SourceBuiltin || g.Entry < 0 || g.Nodes[g.Entry].Name != "start" {
		t.Fatalf("graph %v entry %d", g.Source, g.Entry)
	}
	all := strings.Join(drawn, "\n")
	for _, w := range []string{"Source: built-in assembler, main.asm", "irq1", "init", "IRQ chain", "1. irq1, line 50", "2. irq2, line 200"} {
		if !strings.Contains(all, w) {
			t.Errorf("missing %q in\n%s", w, all)
		}
	}
	if f.geo.edgesOn == 0 || len(f.geo.nodes) != len(g.Nodes) {
		t.Errorf("edges %d nodes %d", f.geo.edgesOn, len(f.geo.nodes))
	}
	// Idle: nothing is rebuilt without a reason.
	h.frame()
	if f.busy {
		t.Error("busy while idle")
	}
	// A hidden view does nothing.
	h.s.runCommand(ide.CmdViewFlow)
	h.s.flow.g = nil
	h.frame()
	if h.s.flow.busy {
		t.Error("work while hidden")
	}
}

func TestFlowKeyboardSelectionAndJump(t *testing.T) {
	h := flowHarness(t, "en")
	flowOpen(t, h)
	f := &h.s.flow
	h.press(key.NameDownArrow, 0)
	if f.sel < 0 {
		t.Fatal("no selection after Down")
	}
	start := flowNode(t, h, "start")
	f.sel = start
	h.press(key.NameRightArrow, 0)
	if got := f.g.Nodes[f.sel].Name; got != "init" && got != "mainloop" {
		t.Errorf("Right from start went to %s", got)
	}
	h.press(key.NameLeftArrow, 0)
	if f.g.Nodes[f.sel].Name != "start" {
		t.Errorf("Left went to %s", f.g.Nodes[f.sel].Name)
	}
	// Every routine is reached by Down in reading order.
	seen := map[int]bool{}
	f.sel = -1
	for i := 0; i < len(f.g.Nodes)+1; i++ {
		h.press(key.NameDownArrow, 0)
		seen[f.sel] = true
	}
	if len(seen) != len(f.g.Nodes) {
		t.Errorf("Down reached %d of %d routines", len(seen), len(f.g.Nodes))
	}
	// Enter opens the source at the label.
	f.sel = flowNode(t, h, "irq1")
	h.press(key.NameReturn, 0)
	cur := h.s.fgroup().cur()
	if cur == nil || !strings.HasSuffix(cur.od.doc.Path, "main.asm") {
		t.Fatalf("shown %v", cur)
	}
	want := f.g.Nodes[f.sel].Line - 1
	if line, _ := cur.ed.Caret(); line != want {
		t.Errorf("cursor on line %d, want %d", line+1, want+1)
	}
	// The side list names the edges of the selection.
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	f.sel = flowNode(t, h, "irq1")
	h.frame()
	all := strings.Join(drawn, "\n")
	for _, w := range []string{"IRQ handler", "init: sets the IRQ vector, raster line 50", "irq2: sets the IRQ vector, raster line 200", "Reached from", "Goes to"} {
		if !strings.Contains(all, w) {
			t.Errorf("side list lacks %q in\n%s", w, all)
		}
	}
	// Escape closes.
	f.sel = -1
	h.s.flow.closeReq = false
	h.s.focus = false
	h.s.runCommand(ide.CmdViewFlow)
	if f.visible {
		t.Error("command did not close")
	}
}

func TestFlowFilterZoomAndFit(t *testing.T) {
	h := flowHarness(t, "en")
	flowOpen(t, h)
	f := &h.s.flow
	f.filter.SetText("IRQ2")
	h.frame()
	h.frame()
	if len(f.matches) != 1 || f.g.Nodes[f.sel].Name != "irq2" {
		t.Fatalf("matches %v sel %d", f.matches, f.sel)
	}
	z := f.zoom
	h.s.flowZoomBy(1.25, image.Pt(f.geo.canvas.Min.X+10, f.geo.canvas.Min.Y+10))
	if f.zoom <= z {
		t.Error("zoom in")
	}
	for i := 0; i < 40; i++ {
		h.s.flowZoomBy(0.5, f.geo.canvas.Min)
	}
	if f.zoom < flowMinZoom {
		t.Errorf("zoom %v under the limit", f.zoom)
	}
	f.fitReq = true
	h.frame()
	r := f.geo.nodes[flowNode(t, h, "start")]
	if !r.In(f.geo.canvas) {
		t.Errorf("fit left the first routine outside: %v in %v", r, f.geo.canvas)
	}
}

func TestFlowOverlayFromTimeline(t *testing.T) {
	h := flowHarness(t, "en")
	flowOpen(t, h)
	f := &h.s.flow
	irq2 := f.g.Nodes[flowNode(t, h, "irq2")]
	tl := profiler.NewTimeline(machine.Default().PAL)
	tl.Routines = append(tl.Routines, profiler.Routine{Name: "irq2", Addr: uint16(irq2.Addr), Project: true})
	fr := profiler.Frame{Complete: true, Covered: 1, Lines: make([][]profiler.Share, tl.Timing.Lines)}
	for l := 198; l <= 204; l++ {
		fr.Lines[l] = []profiler.Share{{Routine: 0, Cycles: 30}}
	}
	tl.Frames = append(tl.Frames, fr)
	h.s.keep.tl = tl
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	h.frame()
	h.frame()
	n := f.g.Nodes[irq2.ID]
	if n.Meas == nil || n.Meas.First != 198 || n.Meas.Last != 204 || f.measured != 1 {
		t.Fatalf("overlay %+v measured %d", n.Meas, f.measured)
	}
	if all := strings.Join(drawn, "\n"); !strings.Contains(all, "(measured 198-204)") {
		t.Errorf("lane lacks the measured lines:\n%s", all)
	}
	h.s.keep.tlStale = true
	h.frame()
	if f.g.Nodes[irq2.ID].Meas != nil || !f.measStale {
		t.Error("a stale timeline must not be shown")
	}
}

func TestFlowBothLocalesAndNarrow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{600, 1200} {
			h := flowHarness(t, lang)
			h.size = image.Pt(w, 700)
			var drawn []string
			textSpy = func(x string) { drawn = append(drawn, x) }
			flowOpen(t, h)
			h.s.flowSelect(flowNode(t, h, "irq1"), true)
			h.frame()
			h.frame()
			textSpy = nil
			for _, d := range drawn {
				if strings.HasPrefix(d, "flow_") || strings.HasPrefix(d, "why_flow") || strings.Contains(d, "{{") {
					t.Fatalf("%s: raw text drawn: %q", lang, d)
				}
			}
			g := h.s.flow.geo
			for name, r := range map[string]image.Rectangle{"canvas": g.canvas, "lane": g.lane, "side": g.side} {
				if r.Min.X < 0 || r.Max.X > w || r.Dx() <= 0 || r.Dy() <= 0 || r.Max.Y > g.size.Y {
					t.Errorf("%s %d: %s %v outside %v", lang, w, name, r, g.size)
				}
			}
			h.s.flow.focusReq = true
			h.frame()
			h.press(key.NameEscape, 0)
			if h.s.flow.visible {
				t.Error("Escape did not close the panel")
			}
		}
	}
}

func TestFlowSaveRebuilds(t *testing.T) {
	h := flowHarness(t, "en")
	flowOpen(t, h)
	f := &h.s.flow
	old := f.g
	cur := h.s.fgroup().cur()
	if cur == nil {
		h.s.openFileLine("main.asm", 1, 0)
		cur = h.s.fgroup().cur()
	}
	h.s.flowSaved(cur.od)
	if !f.busy {
		t.Fatal("a save must rebuild the open view")
	}
	h.waitFor("the new graph", func() bool { return !f.busy && f.g != old })
}

// The side strip wraps its prose rows by measured width: the hint holds the
// only explanation of the keys, and it must be readable whole at every width
// and in both languages (ux-principles 5.3).
func TestFlowSideTextWraps(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{600, 1280} {
			h := flowHarness(t, lang)
			h.size = image.Pt(w, 760)
			var drawn []string
			textSpy = func(x string) { drawn = append(drawn, x) }
			flowOpen(t, h)
			h.frame()
			textSpy = nil
			f := &h.s.flow
			gtx := h.gtxNow()
			side := f.geo.side.Dx() - 2 - 2*gtx.Dp(6)
			all := strings.Join(drawn, " ")
			for _, key := range []string{"flow_side_hint", "flow_chain_loops"} {
				for _, word := range strings.Fields(h.s.tr.T(key)) {
					if !strings.Contains(all, word) {
						t.Errorf("%s %d %s: word %q was cut off", lang, w, key, word)
					}
				}
			}
			for _, d := range drawn {
				if x := h.s.textW(gtx, d, flowTextSp); strings.Contains(h.s.tr.T("flow_side_hint"), d) && x > side {
					t.Errorf("%s %d: line %q is %d px, strip text is %d", lang, w, d, x, side)
				}
			}
		}
	}
}

// The graph opens fitted in a narrow window: every routine is inside the canvas.
func TestFlowOpensFitted(t *testing.T) {
	for _, w := range []int{600, 1280} {
		h := flowHarness(t, "pl")
		h.size = image.Pt(w, 760)
		flowOpen(t, h)
		f := &h.s.flow
		if len(f.geo.nodes) == 0 {
			t.Fatal("no nodes")
		}
		// The text of a fitted node is at least 11 sp (A13-S4); a graph that
		// does not fit at that size is panned from its entry points, so the
		// first routine is inside the canvas.
		if f.zoom*flowNodeSp < 11 {
			t.Errorf("%d: node text %v sp", w, f.zoom*flowNodeSp)
		}
		if r := f.geo.nodes[flowNode(t, h, "start")]; !r.In(f.geo.canvas) {
			t.Errorf("%d: the entry routine at %v is outside %v", w, r, f.geo.canvas)
		}
		inside := 0
		for _, r := range f.geo.nodes {
			if r.In(f.geo.canvas) {
				inside++
			}
		}
		if w >= 1280 && inside < 2 {
			t.Errorf("%d: only %d routines inside the canvas", w, inside)
		}
	}
}

// A graph that does not fit at a readable zoom says so in the header, and the
// Fit command (asked for) goes below that zoom and shows it all (A13-S4).
func TestFlowOutsideHintAndExplicitFit(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := flowHarness(t, lang)
		h.size = image.Pt(600, 760)
		flowOpen(t, h)
		f := &h.s.flow
		for i := 0; i < 3; i++ {
			h.frame()
		}
		if f.outside == 0 {
			t.Fatalf("%s: everything fits at 600 dp; the test needs a graph that does not", lang)
		}
		var drawn []string
		textSpy = func(x string) { drawn = append(drawn, x) }
		h.frame()
		textSpy = nil
		want := h.s.plural("flow_outside", f.outside)
		if !strings.Contains(strings.Join(drawn, " "), strings.Fields(want)[0]) || len(drawn) == 0 {
			t.Errorf("%s: no hint %q in %q", lang, want, drawn)
		}
		z := f.zoom
		f.fitReq, f.fitAll = true, true
		for i := 0; i < 3; i++ {
			h.frame()
		}
		if f.zoom >= z || f.outside != 0 {
			t.Errorf("%s: explicit fit left zoom %v (was %v), %d outside", lang, f.zoom, z, f.outside)
		}
		for id, r := range f.geo.nodes {
			if !r.In(f.geo.canvas) {
				t.Errorf("%s: routine %d at %v is outside %v after Fit", lang, id, r, f.geo.canvas)
			}
		}
	}
}
