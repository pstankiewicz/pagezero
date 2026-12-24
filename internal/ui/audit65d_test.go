package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/c64/basicvars"
	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

// dockPaint returns a painter for the dock of the rig, w by h pixels.
func dockPaint(r *debugRig, w, h int) (*dockPainter, image.Rectangle) {
	s := r.s
	d := s.dbg
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now(),
		Constraints: layout.Exact(image.Pt(w, h))}
	d.metric = unit.Metric{}
	d.measure(gtx, s.th, unit.Sp(12))
	return &dockPainter{gtx: gtx, th: s.th, d: d, size: unit.Sp(12)}, image.Rect(0, 0, w, h)
}

// spyTexts runs draw and returns the texts the painter was given.
func spyTexts(draw func()) []string {
	var seen []string
	textSpy = func(s string) { seen = append(seen, s) }
	defer func() { textSpy = nil }()
	draw()
	return seen
}

// R65D-P1: a long C variable name or BASIC array label goes through a cell
// that ends it with an ellipsis, not through a hard cut to 14 characters or
// an overflow into the next column.
func TestVariableNamesAreCellsWithAnEllipsis(t *testing.T) {
	r := newDockRig(t, image.Pt(800, 600))
	pp, rect := dockPaint(r, 800, 300)
	r.s.dbg.rowN = 10
	long := "buffer_index_total"
	seen := spyTexts(func() {
		r.s.layoutLocals(pp, rect, &ide.Snapshot{Locals: []ide.CVarRow{{Name: long, Addr: 0x0400, Data: []byte{1}}}})
	})
	if !slices.Contains(seen, long) {
		t.Errorf("Locals: the name is cut before it is drawn: %q", seen)
	}
	arr := basicvars.Var{Name: "AB%", Kind: basicvars.Int, Dims: []int{1001, 101}, Count: 101101}
	label := arr.Label()
	if len([]rune(label)) <= 12 {
		t.Fatalf("label %q is not long", label)
	}
	seen = spyTexts(func() { r.s.drawBasicVarRow(pp, 0, &arr) })
	if !slices.Contains(seen, label) {
		t.Errorf("BASIC: the label is not drawn in a cell: %q", seen)
	}
}

// R65D-P2: the Undo message in the I/O area is one template, not two
// translated pieces joined.
func TestMemUndoMessageInTheIOAreaIsOneTemplate(t *testing.T) {
	r := memRig(t)
	e := &r.s.dbg.me
	e.undo = []memStep{{addr: 0xD020, old: []byte{0x00}, new: []byte{0x01}}}
	r.s.memUndo(false)
	want := r.s.tr.TF("dbg_mem_undone_io", map[string]any{"Addr": "$D020", "Val": "$00"})
	if e.msg != want || !strings.Contains(want, "I/O") {
		t.Fatalf("undo message %q, want %q", e.msg, want)
	}
	r.s.memUndo(true)
	want = r.s.tr.TF("dbg_mem_redone_io", map[string]any{"Addr": "$D020", "Val": "$01"})
	if e.msg != want {
		t.Fatalf("redo message %q, want %q", e.msg, want)
	}
	e.undo = []memStep{{addr: 0x0802, old: []byte{0x00}, new: []byte{0x01}}}
	r.s.memUndo(false)
	if strings.Contains(e.msg, "I/O") {
		t.Fatalf("RAM undo mentions I/O: %q", e.msg)
	}
}

// R65D-R1: the I/O note follows the machine's I/O chips, not the C64 map.
func TestMemUndoIONoteFollowsTheMachine(t *testing.T) {
	r := memRig(t)
	for _, c := range []struct {
		machine string
		addr    uint16
		io      bool
	}{
		{"vic20", 0x9000, true}, {"vic20", 0xD000, false},
		{"plus4", 0xFF19, true}, {"plus4", 0xD020, false},
		{"c64", 0xD020, true}, {"c64", 0x0802, false},
	} {
		r.s.ws.Project.Machine = c.machine
		if got := r.s.memTouchesIO(c.addr, 1); got != c.io {
			t.Errorf("%s $%04X: I/O %v, want %v", c.machine, c.addr, got, c.io)
		}
	}
	r.s.ws.Project.Machine = "c64"
}

// R65D-R3: the picture list says it is still looking until the scan ends;
// an empty result ends it too.
func TestImportScanStaysScanningUntilTheWalkEnds(t *testing.T) {
	r := newDockRig(t, image.Pt(800, 600))
	d := &importDlg{scanning: true}
	r.s.pollImport(d)
	if !d.scanning {
		t.Fatal("the scan was taken for finished before it ended")
	}
	d.mu.Lock()
	d.scanDone = true
	d.mu.Unlock()
	r.s.pollImport(d)
	if d.scanning || len(d.files) != 0 {
		t.Fatalf("scanning %v files %v after an empty scan", d.scanning, d.files)
	}
	d.scanning = true
	d.mu.Lock()
	d.scanned, d.scanDone = []string{"a.png"}, true
	d.mu.Unlock()
	r.s.pollImport(d)
	if d.scanning || len(d.files) != 1 {
		t.Fatalf("scanning %v files %v", d.scanning, d.files)
	}
}

// R65D-R4: the symbols around PC scroll with the selection, and a new stop
// shows the symbol PC is in even in a short dock.
func TestSymbolsAroundPCScrollAndShowTheCurrentOne(t *testing.T) {
	r := newDockRig(t, image.Pt(800, 600))
	d := r.s.dbg
	pp, rect := dockPaint(r, 800, 300)
	d.nrows = 4
	var syms []ide.SymRow
	for i := 0; i < 12; i++ {
		syms = append(syms, ide.SymRow{Name: fmt.Sprintf("sym%02d", i), Addr: uint16(0x900 + i*16)})
	}
	syms[9].Current = true
	snap := &ide.Snapshot{Syms: syms, Stop: &debugger.Stop{Seq: 99}}
	d.tab = tabVars
	draw := func() []string {
		return spyTexts(func() { r.s.layoutVars(pp, rect, snap) })
	}
	if got := draw(); !slices.Contains(got, "sym09") {
		t.Fatalf("a stop on sym09 does not show it: %q", got)
	}
	// Down moves the selection past the drawn rows: the list scrolls to it.
	d.sel[tabVars] = 12
	d.top[tabVars] = 8
	if got := draw(); len(got) == 0 || !slices.Contains(got, "sym11") {
		t.Fatalf("the last symbol is not reachable: %q", got)
	}
}

// R65D-R5: a Restart inside the debug session drops the memory Undo and Redo
// steps: they hold the bytes of the old run.
func TestRestartDropsTheMemoryUndoHistory(t *testing.T) {
	r := memRig(t)
	r.s.memPut(0x0802, []byte{0xea})
	if !r.s.memCanStep(false) {
		t.Fatal("Undo must be on after an edit")
	}
	if err := r.s.ctl.Restart(); err != nil {
		t.Fatal(err)
	}
	r.waitFor("restarted", func() bool { r.frame(); return r.s.dbgStatus.Restarts == 1 })
	r.frame()
	e := &r.s.dbg.me
	if len(e.undo) != 0 || len(e.redo) != 0 || len(e.pend) != 0 || r.s.memCanStep(false) {
		t.Fatalf("after the restart: undo %d redo %d pend %d", len(e.undo), len(e.redo), len(e.pend))
	}
}
