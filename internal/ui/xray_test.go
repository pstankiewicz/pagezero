package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/gutter"
	"pagezero/internal/ide"
	"pagezero/internal/vicii"
)

const xraySrc = `*=$0801
!byte $0b,$08,$0a,$00,$9e
!text "2061"
!byte 0,0,0
start:
 sei
 lda #$7f
 sta $dc0d
 lda #<irq
 sta $0314
 lda #>irq
 sta $0315
 lda #100
 sta $d012
 lda #$1b
 sta $d011
 lda #1
 sta $d01a
 cli
main:
 inc $d020
 jmp main
irq:
 lda #$ff
 sta $d019
 jmp $ea81
`

func xrayHarness(t *testing.T, lang string) *harness {
	t.Helper()
	return memProject(t, lang, map[string]string{"main.asm": xraySrc}, "main.asm")
}

func xrayOpen(t *testing.T, h *harness) {
	t.Helper()
	h.s.runCommand(ide.CmdDebugFrameXray)
	if !h.s.xray.visible {
		t.Fatalf("not shown: %q", h.s.status)
	}
	h.waitFor("the frame", func() bool { return h.s.xray.fr != nil && !h.s.xray.busy })
	h.frame()
	h.frame()
}

func TestXrayCommandsAndReasons(t *testing.T) {
	h := newHarness(t, "", nil)
	for _, c := range ide.XrayCommands {
		if on, _ := h.s.cmdState(c); on {
			t.Errorf("%s enabled without a project", c)
		}
		if why := h.s.specificReason(c); why != "Open a project first." {
			t.Errorf("%s: reason %q", c, why)
		}
	}
	h = xrayHarness(t, "en")
	if on, _ := h.s.cmdState(ide.CmdDebugFrameXray); !on {
		t.Error("the view is disabled in an assembly project")
	}
	if on, _ := h.s.cmdState(ide.CmdXrayRefresh); on {
		t.Error("refresh enabled while the view is hidden")
	}
	if why := h.s.specificReason(ide.CmdXrayRefresh); !strings.Contains(why, "Open the Frame X-ray") {
		t.Errorf("reason %q", why)
	}
	b := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	if on, _ := b.s.cmdState(ide.CmdDebugFrameXray); on {
		t.Error("enabled for a BASIC project")
	}
	if why := b.s.specificReason(ide.CmdDebugFrameXray); !strings.Contains(why, "assembly program") {
		t.Errorf("reason %q", why)
	}
	if h.s.cmdTitle(ide.CmdDebugFrameXray) != "Frame X-ray" || h.s.cmdTitle(ide.CmdXrayRefresh) != "Refresh Frame X-ray" {
		t.Error("titles")
	}
	pl := xrayHarness(t, "pl")
	if pl.s.cmdTitle(ide.CmdDebugFrameXray) != "Prześwietlenie klatki" {
		t.Errorf("Polish title %q", pl.s.cmdTitle(ide.CmdDebugFrameXray))
	}
}

func TestXrayRunsInTheBackgroundAndShowsTheFrame(t *testing.T) {
	h := xrayHarness(t, "en")
	var drawn []string
	textSpy = func(x string) { drawn = append(drawn, x) }
	defer func() { textSpy = nil }()
	h.s.runCommand(ide.CmdDebugFrameXray)
	x := &h.s.xray
	if !x.busy || x.fr != nil {
		t.Fatal("the program must run on a goroutine, not in the command")
	}
	h.waitFor("the frame", func() bool { return x.fr != nil && !x.busy })
	h.frame()
	h.frame()
	st := x.stats
	if st.Cycles != 63*312 || st.Badlines != 25 || st.IRQs != 1 || st.Writes < 100 {
		t.Errorf("stats %+v", st)
	}
	// 43 cycles a bad line; the writes of "inc" and of the interrupt that fall
	// in them are the CPU's (a write is not held).
	if b := st.ByOwner[vicii.OwnerBadline]; b > 25*43 || b < 25*43-30 {
		t.Errorf("bad line cycles %d", b)
	}
	// The side list holds the numbers of the frame (the end of it scrolls).
	for _, r := range x.geo.rows {
		drawn = append(drawn, r.text)
	}
	all := strings.Join(drawn, "\n")
	for _, w := range []string{"Model, not VICE", "Program of main.asm on PAL 6569", "CPU held: bad line", "25 bad lines", "1 raster interrupt", "Frame 2"} {
		if !strings.Contains(all, w) {
			t.Errorf("missing %q in\n%s", w, all)
		}
	}
	// Idle: nothing runs without a reason.
	h.frame()
	if x.busy {
		t.Error("busy while idle")
	}
	// A hidden view does nothing.
	h.s.runCommand(ide.CmdDebugFrameXray)
	x.fr, x.rec = nil, nil
	h.frame()
	if x.busy {
		t.Error("work while hidden")
	}
}

func TestXrayKeyboardSelectionStepAndJump(t *testing.T) {
	h := xrayHarness(t, "en")
	xrayOpen(t, h)
	x := &h.s.xray
	if !x.selOK || x.selLine != 0 || x.selX != 1 {
		t.Fatalf("selection %v %d:%d", x.selOK, x.selLine, x.selX)
	}
	h.press(key.NameRightArrow, 0)
	h.press(key.NameDownArrow, 0)
	if x.selLine != 1 || x.selX != 2 {
		t.Errorf("after Right, Down: %d:%d", x.selLine, x.selX)
	}
	h.press(key.NameEnd, 0)
	if x.selX != 63 {
		t.Errorf("End: cycle %d", x.selX)
	}
	h.press(key.NameRightArrow, 0)
	if x.selLine != 2 || x.selX != 1 {
		t.Errorf("Right at the end of a line: %d:%d", x.selLine, x.selX)
	}
	h.press(key.NameUpArrow, key.ModShift)
	if x.selLine != 0 {
		t.Errorf("Shift+Up clamps at line 0, got %d", x.selLine)
	}
	// Frames.
	h.press(key.NamePageDown, 0)
	if x.frame != 3 {
		t.Errorf("frame %d after Page Down", x.frame)
	}
	h.waitFor("the next frame", func() bool { return !x.busy && x.fr != nil })
	h.press(key.NamePageUp, 0)
	h.press(key.NamePageUp, 0)
	h.press(key.NamePageUp, 0)
	if x.frame != 0 {
		t.Errorf("frame %d, want 0 (clamped)", x.frame)
	}
	h.waitFor("frame 0", func() bool { return !x.busy && x.fr != nil })
	// Enter on a cycle of "inc $d020" opens its source.
	var found bool
	fr := x.fr
	for l := 0; l < fr.Timing.Lines && !found; l++ {
		for c := 1; c <= fr.Timing.Cycles; c++ {
			in := fr.Instr(l, c)
			if in != nil && !in.Interrupt && fr.OwnerAt(l, c) == vicii.OwnerCPU {
				if f, ln, ok := x.loc.at(in.PC); ok && strings.HasSuffix(f, "main.asm") && ln == 21 {
					x.selOK, x.selLine, x.selX = true, l, c
					found = true
					break
				}
			}
		}
	}
	if !found {
		t.Fatal("no cycle of inc $d020 (line 21) in the frame")
	}
	h.press(key.NameReturn, 0)
	cur := h.s.fgroup().cur()
	if cur == nil || !strings.HasSuffix(cur.od.doc.Path, "main.asm") {
		t.Fatalf("shown %v", cur)
	}
	if line, _ := cur.ed.Caret(); line != 20 {
		t.Errorf("cursor on line %d, want 21", line+1)
	}
	// The side list names the cycle.
	var drawn []string
	textSpy = func(s string) { drawn = append(drawn, s) }
	defer func() { textSpy = nil }()
	h.s.xray.focusReq = true
	h.frame()
	all := strings.Join(drawn, "\n")
	for _, w := range []string{"Selected cycle", "Instruction: INC at $", "main.asm:21", "BA "} {
		if !strings.Contains(all, w) {
			t.Errorf("side list lacks %q in\n%s", w, all)
		}
	}
	// Escape closes.
	x.focusReq = true
	h.frame()
	h.press(key.NameEscape, 0)
	if x.visible {
		t.Error("Escape did not close the panel")
	}
}

func TestXrayLayersTimingZoomAndHover(t *testing.T) {
	h := xrayHarness(t, "en")
	xrayOpen(t, h)
	x := &h.s.xray
	x.cell = 14
	x.panX, x.panY = 0, 0
	// Show the lines around the interrupt.
	x.selLine, x.selX = 100, 5
	x.revealReq = true
	h.frame()
	h.frame()
	if x.geo.marks == 0 {
		t.Error("no overlay marks at a large zoom")
	}
	for i := 0; i < xrayNumLayers; i++ {
		before := x.layers
		h.press(key.Name(string(rune('1'+i))), 0)
		if x.layers == before {
			t.Errorf("key %d did not toggle", i+1)
		}
	}
	for i := 0; i < xrayNumLayers; i++ {
		h.press(key.Name(string(rune('1'+i))), 0)
	}
	// Zoom stays inside its limits.
	for i := 0; i < 60; i++ {
		h.s.xrayZoomBy(0.5, x.geo.grid.Min)
	}
	if x.cell < xrayMinCell {
		t.Errorf("cell %v under the limit", x.cell)
	}
	for i := 0; i < 60; i++ {
		h.s.xrayZoomBy(2, x.geo.grid.Min)
	}
	if x.cell > xrayMaxCell {
		t.Errorf("cell %v over the limit", x.cell)
	}
	h.press("0", 0)
	h.frame()
	if x.panX != 0 || x.cell < xrayMinCell {
		t.Errorf("fit: cell %v pan %v", x.cell, x.panX)
	}
	// Hover shows the tooltip.
	x.panX, x.panY = 0, 0
	h.frame()
	g := &x.geo
	p := image.Pt(g.grid.Min.X+int(g.cw*5.5)+int(x.panX), g.grid.Min.Y+int(g.ch*2.5)+int(x.panY))
	h.s.xrayPointer(pointer.Event{Kind: pointer.Move, Position: f32.Pt(float32(p.X), float32(p.Y))}, time.Now())
	h.frame()
	if !x.hoverOK || x.hoverLine != 2 || x.hoverX != 6 {
		t.Fatalf("hover %v %d:%d", x.hoverOK, x.hoverLine, x.hoverX)
	}
	if g.tipRows < 4 {
		t.Errorf("tooltip has %d lines", g.tipRows)
	}
	// PAL to NTSC.
	h.press("T", 0)
	h.waitFor("the NTSC frame", func() bool { return !x.busy && x.fr != nil && x.fr.Timing.Variant == vicii.NTSC })
	if x.fr.Timing.Cycles != 65 || x.fr.Timing.Lines != 263 {
		t.Errorf("NTSC %+v", x.fr.Timing)
	}
}

func TestXrayClickSelectsAndDoubleClickJumps(t *testing.T) {
	h := xrayHarness(t, "en")
	xrayOpen(t, h)
	x := &h.s.xray
	g := &x.geo
	x.cell = 14
	x.panX, x.panY = 0, 0
	h.frame()
	p := image.Pt(g.grid.Min.X+int(g.cw*9.5), g.grid.Min.Y+int(g.ch*3.5))
	ptr := func(kind pointer.Kind, at f32.Point) {
		h.s.xrayPointer(pointer.Event{Kind: kind, Buttons: pointer.ButtonPrimary, Position: at}, time.Now())
		h.frame()
	}
	f := f32.Pt(float32(p.X), float32(p.Y))
	ptr(pointer.Press, f)
	ptr(pointer.Release, f)
	if x.selLine != 3 || x.selX != 10 {
		t.Errorf("click selected %d:%d", x.selLine, x.selX)
	}
	// A second click on the same cell at once opens the source of the cycle.
	ptr(pointer.Press, f)
	ptr(pointer.Release, f)
	if !x.jumpReq && h.s.fgroup().cur() == nil {
		t.Error("double click did not ask for the source")
	}
	// A drag pans and does not select.
	x.panX, x.selLine, x.selX = 0, 5, 5
	ptr(pointer.Press, f)
	ptr(pointer.Drag, f32.Pt(f.X+60, f.Y+40))
	ptr(pointer.Release, f32.Pt(f.X+60, f.Y+40))
	if x.panX <= 0 || x.selLine != 5 || x.selX != 5 {
		t.Errorf("drag: pan %v selection %d:%d", x.panX, x.selLine, x.selX)
	}
}

func TestXrayCancelAndErrors(t *testing.T) {
	_, _, _, why, err := xrayCompute(context.Background(), gutter.Job{}, nil, 0, vicii.PAL, 1, nil)
	if why != "xray_err_asm" || err != nil {
		t.Errorf("no program: %q %v", why, err)
	}
	h := xrayHarness(t, "en")
	h.s.runCommand(ide.CmdDebugFrameXray)
	h.s.xrayCancel()
	h.waitFor("the end of the run", func() bool { return !h.s.xray.busy })
	// The run may have been over before the cancel: then there is a frame.
	if h.s.xray.fr == nil && !h.s.xray.cancelled {
		t.Error("neither a frame nor a cancelled run")
	}
	// Cancelled runs report the context's error.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	prg, err := vicii.Record(ctx, vicii.Job{PRG: []byte{0, 0x10, 0xea, 0x4c, 0, 0x10}, Start: 0x1000, Frame: 5}, nil)
	if prg != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled run: %v", err)
	}
}

func TestXrayBothLocalesAndNarrow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{600, 1200} {
			h := xrayHarness(t, lang)
			h.size = image.Pt(w, 700)
			var drawn []string
			textSpy = func(x string) { drawn = append(drawn, x) }
			xrayOpen(t, h)
			h.s.xray.hoverOK, h.s.xray.hoverLine, h.s.xray.hoverX = true, 2, 4
			h.s.xraySelect(100, 6, true)
			h.frame()
			h.frame()
			textSpy = nil
			for _, d := range drawn {
				if strings.HasPrefix(d, "xray_") || strings.HasPrefix(d, "why_xray") || strings.Contains(d, "{{") {
					t.Fatalf("%s: raw text drawn: %q", lang, d)
				}
			}
			g := h.s.xray.geo
			for name, r := range map[string]image.Rectangle{"canvas": g.canvas, "grid": g.grid, "side": g.side} {
				if r.Min.X < 0 || r.Max.X > w || r.Dx() <= 0 || r.Dy() <= 0 || r.Max.Y > g.size.Y {
					t.Errorf("%s %d: %s %v outside %v", lang, w, name, r, g.size)
				}
			}
			for _, r := range g.rows {
				drawn = append(drawn, r.text)
			}
			if lang == "pl" && !strings.Contains(strings.Join(drawn, "\n"), "25 badline'ów") {
				t.Errorf("Polish plural missing in\n%s", strings.Join(drawn, "\n"))
			}
		}
	}
}

func TestXraySaveRunsAgain(t *testing.T) {
	h := xrayHarness(t, "en")
	xrayOpen(t, h)
	x := &h.s.xray
	old := x.rec
	cur := h.s.fgroup().cur()
	if cur == nil {
		h.s.openFileLine("main.asm", 1, 0)
		cur = h.s.fgroup().cur()
	}
	h.s.xraySaved(cur.od)
	if !x.busy {
		t.Fatal("a save must run an open view again")
	}
	h.waitFor("the new frame", func() bool { return !x.busy && x.rec != old })
	// Closed: a save only marks the frame as old.
	h.s.runCommand(ide.CmdDebugFrameXray)
	h.s.xraySaved(cur.od)
	if x.busy || !x.dirty {
		t.Errorf("hidden: busy %v dirty %v", x.busy, x.dirty)
	}
}

// An owner is told by more than its hue: each owner has its own pattern in a
// cell that is big enough (ux-principles 5.2).
func TestXrayOwnersHaveDistinctPatterns(t *testing.T) {
	cell := image.Rect(0, 0, 24, 18)
	seen := map[string]vicii.Owner{}
	for o := vicii.OwnerCPU; o <= vicii.OwnerSprite; o++ {
		rs := xrayPatternRects(cell, o)
		if len(rs) == 0 {
			t.Fatalf("owner %d has no pattern", o)
		}
		for _, r := range rs {
			if !r.In(cell) {
				t.Errorf("owner %d: pattern %v leaves the cell", o, r)
			}
		}
		k := fmt.Sprint(rs)
		if prev, dup := seen[k]; dup {
			t.Errorf("owners %d and %d share a pattern", prev, o)
		}
		seen[k] = o
	}
	if len(xrayPatternRects(cell, vicii.OwnerNone)) != 0 {
		t.Error("the neutral cell has a pattern")
	}
	if len(xrayPatternRects(image.Rect(0, 0, 4, 4), vicii.OwnerCPU)) != 0 {
		t.Error("a tiny cell has a pattern")
	}
}

// In a narrow window the side strip sits below the grid and only its top is
// seen: the selected cycle leads there; beside the grid the legend leads.
func TestXraySideShowsSelectedCycleFirstWhenNarrow(t *testing.T) {
	for _, w := range []int{600, 1280} {
		h := xrayHarness(t, "en")
		h.size = image.Pt(w, 760)
		xrayOpen(t, h)
		h.s.xraySelect(100, 6, true)
		h.frame()
		rows := h.s.xray.geo.rows
		if len(rows) == 0 {
			t.Fatal("no rows")
		}
		head := h.s.tr.T("xray_cell_head")
		if narrow := w == 600; (rows[0].text == head) != narrow {
			t.Errorf("%d: first row %q", w, rows[0].text)
		}
	}
}

// A run that is going is not restarted by every frame before it ends (B43-P4:
// under the race detector the first run never finished).
func TestXrayPollKeepsARunningRun(t *testing.T) {
	h := xrayHarness(t, "en")
	h.s.runCommand(ide.CmdDebugFrameXray)
	x := &h.s.xray
	if !x.busy {
		t.Skip("the run ended at once")
	}
	gen := x.gen
	for range 5 {
		h.s.xrayPoll()
	}
	if x.busy && x.gen != gen {
		t.Fatalf("run restarted %d times while it was going", x.gen-gen)
	}
}

func TestXrayPollSwitchesRootWhileBusy(t *testing.T) {
	h := xrayHarness(t, "en")
	h.s.runCommand(ide.CmdDebugFrameXray)
	x := &h.s.xray
	if !x.busy {
		t.Skip("the run ended at once")
	}
	old := h.s.ws.Project.Root
	if x.runRoot != old {
		t.Fatalf("runRoot %q, want %q", x.runRoot, old)
	}
	cancelled := false
	oldCancel := x.cancel
	x.cancel = func() { cancelled = true; oldCancel() }
	x.fr, x.rec = &vicii.Frame{}, &vicii.Recording{}
	p2 := *h.s.ws.Project
	p2.Root = filepath.Join(old, "other")
	h.s.ws.Project = &p2
	gen := x.gen
	h.s.xrayPoll()
	if !cancelled {
		t.Error("the run of the old project was not cancelled")
	}
	if x.fr != nil || x.rec != nil {
		t.Error("the old frame stays on screen")
	}
	if x.gen != gen+1 || !x.busy || x.runRoot != p2.Root {
		t.Errorf("no run for the new root: gen %d->%d busy %v runRoot %q", gen, x.gen, x.busy, x.runRoot)
	}
	h.s.xrayPoll()
	if x.gen != gen+1 {
		t.Errorf("run restarted again on the same root: gen %d", x.gen)
	}
}
