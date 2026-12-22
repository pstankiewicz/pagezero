package ui

import (
	"image"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/c64/io"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
)

// keysRig is a stopped dock rig with a tab shown that holds the keyboard.
func keysRig(t *testing.T, tab dockTab) *debugRig {
	t.Helper()
	size := image.Pt(1200, 800)
	if tab == tabRegs {
		size = image.Pt(500, 800) // the Registers tab is for a narrow dock
	}
	r := newDockRig(t, size)
	r.frame()
	r.s.selectTab(tab)
	r.s.dbg.focusReq = true
	for range 4 {
		r.frame()
	}
	// The stop and the tab start snapshot fetches on goroutines. A fetch
	// that ends after a test wrote rows into dbg.snap would replace them, so
	// wait until the fetches are done (the UI clears busy when it takes one).
	d := r.s.dbg
	r.waitFor("the snapshot fetches to end", func() bool { return !d.busy && !d.again })
	if !r.dockHasKeys() {
		t.Fatalf("tab %d did not take the keyboard", tab)
	}
	return r
}

// rowZones are the list rows drawn in the last frame.
func (r *debugRig) rowZones() []zone {
	var out []zone
	for _, z := range r.s.dbg.zones {
		if z.kind == zRow {
			out = append(out, z)
		}
	}
	return out
}

func (r *debugRig) selected() int { return r.s.dbg.sel[r.s.dbg.tab] - 1 }

func TestPointsKeyboard(t *testing.T) {
	r := keysRig(t, tabPoints)
	for _, b := range r.s.ctl.Breakpoints.List() { // the one the session stopped on
		r.s.ctl.ToggleBreakpoint(b.File, b.Line)
	}
	r.s.ctl.ToggleBreakpoint("a.bas", 3)
	r.s.ctl.ToggleBreakpoint("a.bas", 5)
	r.s.ctl.ToggleBreakpoint("a.bas", 7)
	r.frame()
	r.frame()
	if n := len(r.rowZones()); n != 3 {
		t.Fatalf("%d rows; bps %v empty %v", n, r.bpLines(), r.s.pointsEmpty())
	}
	r.press(key.NameDownArrow, 0)
	r.press(key.NameDownArrow, 0)
	if r.selected() != 1 {
		t.Fatalf("selected %d", r.selected())
	}
	r.press(key.NameEnd, 0)
	if r.selected() != 2 {
		t.Fatalf("End: selected %d", r.selected())
	}
	r.press(key.NameHome, 0)
	if r.selected() != 0 {
		t.Fatalf("Home: selected %d", r.selected())
	}
	r.press(key.NamePageDown, 0)
	if r.selected() != 2 {
		t.Fatalf("PageDown: selected %d", r.selected())
	}
	r.press(key.NamePageUp, 0)
	if r.selected() != 0 {
		t.Fatalf("PageUp: selected %d", r.selected())
	}
	r.press(key.NameDownArrow, 0) // row 1: line 5
	r.press(key.NameReturn, 0)
	if !r.s.ctl.Breakpoints.List()[1].Disabled {
		t.Fatal("Enter did not disable the breakpoint")
	}
	r.press(key.NameSpace, 0)
	if r.s.ctl.Breakpoints.List()[1].Disabled {
		t.Fatal("Space did not enable it again")
	}
	r.press(key.NameDeleteForward, 0)
	if got := r.bpLines(); !sameInts(got, []int{3, 7}) {
		t.Fatalf("after Delete: %v", got)
	}
	if r.selected() != 1 {
		t.Fatalf("selection after Delete: %d", r.selected())
	}
}

func TestWatchKeyboard(t *testing.T) {
	r := keysRig(t, tabWatch)
	for _, e := range []string{"$d020", "$d021", "$d012"} {
		if err := r.s.ctl.Watches.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	r.frame()
	r.frame()
	r.press(key.NameDownArrow, 0)
	r.press(key.NameDownArrow, 0)
	if r.selected() != 1 {
		t.Fatalf("selected %d", r.selected())
	}
	r.press(key.NameReturn, 0)
	if p := r.s.dbg.prompt; !p.active || p.ed.Text() != r.s.ctl.Watches.List()[1] {
		t.Fatalf("Enter: prompt %v %q", p.active, p.ed.Text())
	}
	r.s.dbg.prompt.active = false
	r.s.focus = false
	r.s.dbg.focusReq = true
	r.frame()
	r.frame()
	r.press(key.NameDeleteForward, 0)
	if l := r.s.ctl.Watches.List(); len(l) != 2 || l[1] != "$d012" {
		t.Fatalf("after Delete: %v", l)
	}
}

func TestIOKeyboard(t *testing.T) {
	r := keysRig(t, tabIO)
	r.s.dbg.snap.IO = []ide.IOChip{{Chip: io.VIC, Data: make([]byte, len(io.VIC.Regs))}, {Chip: io.CIA1, Data: make([]byte, len(io.CIA1.Regs))}}
	r.frame()
	r.frame()
	r.press(key.NameDownArrow, 0) // row 0: the chip heading
	r.press(key.NameDownArrow, 0) // row 1: the first register
	if r.selected() != 1 {
		t.Fatalf("selected %d", r.selected())
	}
	addr := io.VIC.Regs[0].Addr
	r.press(key.NameReturn, 0)
	if !r.s.dbg.ioOpen[addr] {
		t.Fatal("Enter did not open the register")
	}
	r.press(key.NameSpace, 0)
	if r.s.dbg.ioOpen[addr] {
		t.Fatal("Space did not close it")
	}
	r.press(key.NameEnd, 0)
	if want := len(io.VIC.Regs) + len(io.CIA1.Regs) + 1; r.selected() != want {
		t.Fatalf("End: selected %d, want %d", r.selected(), want)
	}
}

func TestDisasmKeyboard(t *testing.T) {
	r := keysRig(t, tabDisasm)
	var rows []ide.DisasmRow
	for i := range 40 {
		rows = append(rows, ide.DisasmRow{Instr: m6502.Instr{Addr: uint16(0x0800 + 2*i), Size: 2, Text: "nop"}})
	}
	rows[3].Current = true
	r.s.dbg.snap.Disasm = rows
	r.frame()
	r.frame()
	n := len(r.rowZones())
	if n < 6 {
		t.Fatalf("%d rows", n)
	}
	r.press(key.NameDownArrow, 0)
	r.press(key.NameDownArrow, 0)
	if r.selected() != 1 {
		t.Fatalf("selected %d", r.selected())
	}
	r.press(key.NameEnd, 0)
	if r.selected() != n-1 {
		t.Fatalf("End: selected %d of %d", r.selected(), n)
	}
	r.press(key.NameHome, 0)
	if r.s.dbg.disAt {
		t.Fatal("Home did not follow PC")
	}
	r.s.dbg.sel[tabDisasm] = 3 // row 2
	r.press("M", 0)
	if p := r.s.dbg.prompt; !p.active {
		t.Fatal("M did not ask the mark")
	}
	r.s.dbg.prompt.active = false
	// Down on the last row scrolls the listing.
	r.s.dbg.sel[tabDisasm] = n
	r.s.focus = false
	r.s.dbg.focusReq = true
	r.frame()
	r.frame()
	r.press(key.NameDownArrow, 0)
	if !r.s.dbg.disAt {
		t.Fatal("Down at the end did not scroll the listing")
	}
}

func TestVariableTabsKeyboard(t *testing.T) {
	cv := []ide.CVarRow{{Name: "a", Addr: 0x10, Data: []byte{1}}, {Name: "b", Addr: 0x11, Data: []byte{2}}, {Name: "c", Addr: 0x12, Data: []byte{3}}}
	for _, tab := range []dockTab{tabVars, tabLocals, tabVariables} {
		r := keysRig(t, tab)
		r.s.dbg.snap.Vars = nil
		r.s.dbg.snap.CVars = cv
		r.s.dbg.snap.Locals = cv
		r.frame()
		r.frame()
		r.press(key.NameDownArrow, 0)
		r.press(key.NameDownArrow, 0)
		if r.selected() != 1 {
			t.Errorf("tab %d: selected %d", tab, r.selected())
		}
		r.press(key.NameEnd, 0)
		if r.selected() < 2 {
			t.Errorf("tab %d: End selected %d", tab, r.selected())
		}
		r.press(key.NameReturn, 0) // nothing to act on: no panic, no scroll
		if r.s.dbg.top[tab] != 0 {
			t.Errorf("tab %d: Enter scrolled to %d", tab, r.s.dbg.top[tab])
		}
	}
	// Machine code symbols: Enter shows the address in Memory.
	r := keysRig(t, tabVars)
	r.s.dbg.snap.Vars, r.s.dbg.snap.CVars = nil, nil
	r.s.dbg.snap.Syms = []ide.SymRow{{Name: "start", Addr: 0x0810}, {Name: "loop", Addr: 0x0820}}
	r.frame()
	r.frame()
	r.press(key.NameDownArrow, 0)
	r.press(key.NameDownArrow, 0)
	r.press(key.NameReturn, 0)
	if r.s.dbg.tab != tabMemory || r.s.dbg.memAddr != 0x0820 {
		t.Fatalf("Enter: tab %d addr %04X", r.s.dbg.tab, r.s.dbg.memAddr)
	}
}

func TestRegsKeyboard(t *testing.T) {
	r := keysRig(t, tabRegs)
	d := r.s.dbg
	r.press(key.NameDownArrow, 0)
	if r.selected() != 0 {
		t.Fatalf("selected %d", r.selected())
	}
	r.press(key.NameDownArrow, 0)
	r.press(key.NameDownArrow, 0) // A
	if r.selected() != 2 {
		t.Fatalf("selected %d", r.selected())
	}
	r.press(key.NameReturn, 0)
	if p := d.prompt; !p.active {
		t.Fatal("Enter did not ask a value for the register")
	}
	d.prompt.active = false
	r.s.focus = false
	d.focusReq = true
	r.frame()
	r.frame()
	r.press(key.NameEnd, 0)
	if want := d.regs.n + len(d.regs.flags) - 1; r.selected() != want {
		t.Fatalf("End: selected %d, want %d", r.selected(), want)
	}
	r.press(key.NameHome, 0)
	if r.selected() != 0 {
		t.Fatalf("Home: selected %d", r.selected())
	}
}

func TestVICTabKeyboard(t *testing.T) {
	r := keysRig(t, tabVIC)
	r.fake.VIC = vicSynthetic(0x0802)
	r.s.disp.Do(ide.CmdCaptureVICFrame)
	r.waitFor("a capture", func() bool { return r.s.dbgStatus.VIC.Capture != nil && !r.s.dbgStatus.VIC.Busy })
	r.frame()
	r.frame()
	n := len(r.rowZones())
	if n == 0 {
		t.Fatal("the VIC table has no rows")
	}
	r.press(key.NameDownArrow, 0)
	r.press(key.NameDownArrow, 0)
	if r.selected() != 1 {
		t.Fatalf("selected %d", r.selected())
	}
	r.press(key.NameEnd, 0)
	if r.selected() < 1 {
		t.Fatalf("End: selected %d", r.selected())
	}
	r.press(key.NameHome, 0)
	if r.selected() != 0 {
		t.Fatalf("Home: selected %d", r.selected())
	}
	r.press(key.NameReturn, 0) // jumps to the write's source or the disassembly
	if r.s.dbg.tab == tabVIC && r.s.status == "" {
		t.Fatal("Enter did nothing")
	}
}

func TestScrollTabsKeys(t *testing.T) {
	d := newDebugUI()
	d.nrows = 11
	d.tab = tabSID
	d.top[tabSID] = 5
	for _, c := range []struct {
		k    key.Name
		want int
	}{{key.NameDownArrow, 6}, {key.NameUpArrow, 5}, {key.NamePageDown, 15}, {key.NamePageUp, 5}, {key.NameHome, 0}} {
		d.scrollKey(c.k)
		if d.top[tabSID] != c.want {
			t.Fatalf("%s: top %d, want %d", c.k, d.top[tabSID], c.want)
		}
	}
	d.scrollKey(key.NameUpArrow)
	if d.top[tabSID] != 0 {
		t.Fatalf("Up at the top: %d", d.top[tabSID])
	}
	d.scrollKey(key.NameEnd)
	if d.top[tabSID] < 1000 {
		t.Fatal("End did not go to the end")
	}
	d.tab = tabGfx
	before := d.hg.gfx.Addr
	d.scrollKey(key.NameDownArrow)
	if d.hg.gfx.Addr == before {
		t.Fatal("Down did not scroll the Gfx view")
	}
	if !d.scrollKey(key.NameHome) || d.hg.gfx.Addr != 0 {
		t.Fatalf("Gfx Home: address $%04X, want $0000", d.hg.gfx.Addr)
	}
	d.memMoved = false
	if !d.scrollKey(key.NameEnd) || !d.memMoved {
		t.Fatal("Gfx End did not move the view")
	}
	g := &d.hg
	rb := g.gfxRowBytes()
	if a := int(g.gfx.Addr); a+max(g.gfx.Opts.Rows, 1)*rb > 0x10000 || a+max(g.gfx.Opts.Rows, 1)*rb+rb <= 0x10000 {
		t.Fatalf("Gfx End: address $%04X is not the last page", a)
	}
}
