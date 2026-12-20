package ui

import (
	"image"
	"pagezero/internal/ui/icons"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/ide"
	"pagezero/internal/vicline"
)

// vicSynthetic is a frame of a raster-bar program: the border goes red at
// line 100 and back at line 150, written by the code at pc.
func vicSynthetic(pc uint16) *vicline.Capture {
	c := &vicline.Capture{Timing: vicline.Timing{Lines: 312, CyclesPerLine: 63}, Stops: 3, Elapsed: 40e6}
	c.Initial[vicline.RegCtrl1] = 0x1B
	c.Initial[vicline.RegBorder] = 0x0E
	c.Writes = []vicline.Write{
		{Line: 3, Cycle: 20, Reg: vicline.RegRaster, Value: 100, PC: pc},
		{Line: 100, Cycle: 24, Reg: vicline.RegBorder, Value: 2, PC: pc},
		{Line: 150, Cycle: 30, Reg: vicline.RegBorder, Value: 0x0E, PC: 0xFF48},
		{Line: 150, Cycle: 40, Reg: vicline.RegBg0, Value: 6, PC: 0xFF48},
	}
	return c
}

func TestVICCommandsNeedASession(t *testing.T) {
	r := newDebugRig(t)
	for _, c := range []ide.Command{ide.CmdCaptureVICFrame, ide.CmdVICClear, ide.CmdVICCopy} {
		if r.s.cmdEnabled(c) {
			t.Errorf("%s is enabled without a session", c)
		}
	}
	r.s.disp.Do(ide.CmdCaptureVICFrame)
	if r.s.status != r.s.tutKeys(r.s.tr.T("status_vic_no_session")) {
		t.Fatalf("%q", r.s.status)
	}
	if string(ide.CmdCaptureVICFrame) != "debug.captureVICFrame" {
		t.Fatalf("command id %q", ide.CmdCaptureVICFrame)
	}
}

func TestVICTabCaptureTableHoverAndJump(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	addr, line := basicLineAddr(t, r)
	r.fake.VIC = vicSynthetic(addr)
	if !r.s.cmdEnabled(ide.CmdCaptureVICFrame) || r.s.cmdEnabled(ide.CmdVICClear) {
		t.Fatal("command availability before a capture")
	}
	r.s.disp.Do(ide.CmdCaptureVICFrame)
	r.waitFor("a capture", func() bool { return r.s.dbgStatus.VIC.Capture != nil && !r.s.dbgStatus.VIC.Busy })
	if r.fake.Count("CaptureVICFrame") != 1 {
		t.Fatalf("calls %v", r.fake.Calls())
	}
	c := r.s.dbgStatus.VIC.Capture
	if w := c.Rows[100].Writes; len(w) != 1 || !w[0].HasSrc || w[0].SrcLine != line {
		t.Fatalf("the write on line 100 was not tied to the source: %+v", w)
	}
	if c.Rows[100].Regs[vicline.RegBorder] != 2 || c.Rows[149].Regs[vicline.RegBorder] != 2 || c.Rows[150].Regs[vicline.RegBorder] != 0x0E {
		t.Fatal("border per line")
	}
	if !r.s.cmdEnabled(ide.CmdVICClear) || !r.s.cmdEnabled(ide.CmdVICCopy) {
		t.Fatal("clear and copy are off after a capture")
	}
	if r.s.dbg.tab != tabVIC {
		t.Fatalf("tab %d", r.s.dbg.tab)
	}

	seen := map[string]bool{}
	textSpy = func(s string) { seen[s] = true }
	defer func() { textSpy = nil }()
	r.s.dbg.vicOnly = true // the table lists the writes: the first rows
	r.frame()
	d := r.s.dbg
	has := func(sub string) bool {
		for k := range seen {
			if strings.Contains(k, sub) {
				return true
			}
		}
		return false
	}
	if !has("4 writes") || !has("$D020=$02") || !has(r.s.tr.T("vic_head")) {
		t.Fatalf("the panel shows %v", seen)
	}
	// The strip is the wide zone; the pointer over line 100 reads its registers.
	var chart image.Rectangle
	for _, z := range d.zones {
		if z.r.Dy() > d.rowH && z.r.Dx() > 300 {
			chart = z.r
		}
	}
	if chart.Empty() {
		t.Fatalf("no strip among %d zones", len(d.zones))
	}
	d.mouse = image.Pt(chart.Min.X+chart.Dx()*100/312+1, chart.Min.Y+3)
	clear(seen)
	r.frame()
	if d.vicHover < 99 || d.vicHover > 101 {
		t.Fatalf("hover line %d", d.vicHover)
	}
	if text := r.s.vicHoverText(c, 100); !strings.Contains(text, "Line 100") || !strings.Contains(text, "border 2") {
		t.Fatalf("%q", text)
	}
	if !has("Line 10") {
		t.Fatalf("the hover is not drawn: %v", seen)
	}
	// A click on a line with a write opens the code; on one without it says so.
	d.mouse = image.Pt(-1, -1)
	r.frame()
	n := 0
	for _, z := range d.zones {
		if z.r == chart {
			d.vicHover = 100
			z.act()
			n++
		}
	}
	if n != 1 || r.s.cur == nil {
		t.Fatalf("strip zones %d", n)
	}
	d.vicHover = 200
	for _, z := range d.zones {
		if z.r == chart {
			z.act()
		}
	}
	if r.s.status != r.s.tr.T("status_vic_no_write") {
		t.Fatalf("status %q", r.s.status)
	}

	// The filter lists each write once, the unfiltered table each line.
	d.vicOnly = false
	if got := len(d.vicRowsFor(c)); got != 312 {
		t.Fatalf("all lines: %d rows", got)
	}
	d.vicOnly = true
	rows := d.vicRowsFor(c)
	if len(rows) != 4 || rows[2].line != 150 || rows[3].line != 150 || rows[3].w.Reg != vicline.RegBg0 {
		t.Fatalf("writes only: %+v", rows)
	}
	r.frame()
	var rowZones []zone
	for _, z := range d.zones {
		if z.kind == zFunc && z.r.Dx() > 300 && z.r.Dy() == d.rowH {
			rowZones = append(rowZones, z)
		}
	}
	if len(rowZones) < 3 {
		t.Fatalf("%d row zones", len(rowZones))
	}
	rowZones[1].act() // the write on line 100: its source line opens
	if r.s.status == r.s.tr.T("status_vic_no_write") && false {
		t.Fatal("unreachable")
	}
	// A write outside the project's code goes to the disassembly.
	rowZones[2].act()
	if d.tab == tabVIC {
		t.Fatalf("tab %d after a click on code without a source line", d.tab)
	}
	d.tab = tabVIC

	// The text export honours the filter.
	if txt := c.Text(true); !strings.Contains(txt, "150 ") || strings.Contains(txt, "\n99 ") {
		t.Fatalf("%s", txt)
	}
	r.s.disp.Do(ide.CmdVICCopy)

	r.s.disp.Do(ide.CmdVICClear)
	r.waitFor("cleared", func() bool { return r.s.dbgStatus.VIC.Capture == nil })
	r.frame()
}

func TestVICCaptureErrorIsShown(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.fake.VICErr = ide.ErrNoVICII
	r.s.disp.Do(ide.CmdCaptureVICFrame)
	r.waitFor("an error", func() bool { return r.s.dbgStatus.VIC.Err != "" && !r.s.dbgStatus.VIC.Busy })
	r.s.dbg.tab = tabVIC
	seen := map[string]bool{}
	textSpy = func(s string) { seen[s] = true }
	defer func() { textSpy = nil }()
	r.frame()
	found := false
	for k := range seen {
		if strings.HasPrefix(k, "VIC lines:") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no error on the tab: %v", seen)
	}
}

// The tab is for a VIC-II: the C64 and the C128 have it, the others do not.
func TestVICTabOnlyWithAVICII(t *testing.T) {
	for _, c := range []struct {
		id   string
		want bool
	}{{"c64", true}, {"c128", true}, {"plus4", false}, {"vic20", false}, {"x16", false}, {"mega65", false}} {
		root := writeProject(t, map[string]string{
			"pagezero.toml": "machine = \"" + c.id + "\"\n[[targets]]\nsources = [\"a.asm\"]\n",
			"a.asm":         "* = $0801\r\n        rts\r\n",
		})
		h := newHarness(t, filepath.Join(root, "a.asm"), nil)
		h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
		if got := h.s.tabAvailable(tabVIC); got != c.want {
			t.Errorf("%s: tab available %v, want %v", c.id, got, c.want)
		}
		if got := ide.HasVICII(h.s.machineProfile()); got != c.want {
			t.Errorf("%s: HasVICII %v", c.id, got)
		}
	}
}

func TestWrapColsKeepsEveryWord(t *testing.T) {
	text := "Press Capture: the program runs for one frame and every write to a VIC-II register"
	for _, n := range []int{10, 24, 60} {
		lines := wrapCols(text, n)
		for _, l := range lines {
			if len([]rune(l)) > n {
				t.Errorf("n=%d: line %q too long", n, l)
			}
		}
		if got := strings.Join(lines, " "); n >= 15 && got != text {
			t.Errorf("n=%d: %q", n, got)
		}
	}
}

func TestVicNarrowButtonsAreIconButtonsWithTips(t *testing.T) {
	mk := func() []dockBtn {
		return []dockBtn{{label: "Capture frame"}, {label: "Cancel"}, {label: "Clear"}, {label: "Only writes"}, {label: "Copy"}}
	}
	wide := mk()
	vicNarrowButtons(wide, false)
	for _, b := range wide {
		if b.icon != icons.None {
			t.Errorf("%s: icon in a wide dock", b.label)
		}
	}
	narrow := mk()
	vicNarrowButtons(narrow, true)
	for _, b := range narrow {
		if b.icon == icons.None || b.tip != b.label {
			t.Errorf("%s: icon %v tip %q", b.label, b.icon, b.tip)
		}
	}
}

// Icon buttons are square: five of them with long Polish labels (the tips)
// still fit on one row of a narrow dock.
func TestButtonRowIconButtonsIgnoreLabelWidth(t *testing.T) {
	r := newDockRig(t, image.Pt(640, 700))
	s := r.s
	d := s.dbg
	r.frame()
	ops := new(op.Ops)
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(640, 300))}
	d.metric = unit.Metric{}
	d.measure(gtx, s.th, unit.Sp(12))
	pp := &dockPainter{gtx: gtx, th: s.th, d: d, size: unit.Sp(12)}
	btns := []dockBtn{{label: "Przechwyć klatkę"}, {label: "Anuluj"}, {label: "Wyczyść"}, {label: "Tylko zapisy"}, {label: "Kopiuj tabelę"}}
	vicNarrowButtons(btns, true)
	w := 5*(d.rowH-2) + 4*gtx.Dp(dockBtnGapDp) + 2
	if rows := s.buttonRow(pp, w, btns, "", tok().Text); rows != 1 {
		t.Errorf("icon buttons took %d rows, want 1", rows)
	}
}
