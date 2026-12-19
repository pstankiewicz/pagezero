package ui

import (
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/op"

	"pagezero/internal/ide"
)

// The lists of the debug dock (call stack, history, profile, coverage) work
// like the other lists: a click selects a row, a double click or Enter acts
// on it (a source line or the disassembly), Up and Down move.

// listTab says the tab shown is one of those lists.
func (d *debugUI) listTab() bool {
	switch d.tab {
	case tabStack, tabHistory, tabProfile, tabCoverage, tabRewind:
		return true
	}
	return false
}

// listRow marks a row of a list of n rows: it fills the row when it is the
// selected one and makes it a zone whose act is the double click. Call it
// before the text of the row is drawn.
func (p *dockPainter) listRow(idx, n int, r image.Rectangle, act func()) {
	d := p.d
	d.rowN = n
	if d.sel[d.tab] == idx+1 {
		p.fill(r, tok().Selection)
		p.lit = r
	}
	if d.enterPend && d.sel[d.tab] == idx+1 {
		d.enterPend, d.pendAct = false, act
		p.gtx.Execute(op.InvalidateCmd{})
	}
	p.d.zones = append(p.d.zones, zone{r: r.Add(p.org), act: act, kind: zRow, arg: idx})
}

// freshStop resets the selection and the scroll of a list tab when the
// snapshot is of a new stop (B35-R2).
func (d *debugUI) freshStop(tab dockTab, snap *ide.Snapshot) {
	if snap.Stop != nil && snap.Stop.Seq != d.selSeq[tab] {
		d.selSeq[tab] = snap.Stop.Seq
		d.top[tab], d.sel[tab] = 0, 0
	}
}

// dockRowClick is a click on a row: it selects it, and the second click of a
// double click acts on it.
func (s *state) dockRowClick(z zone) {
	d := s.dbg
	d.sel[d.tab] = z.arg + 1
	at := d.clickAt
	if at.IsZero() {
		at = time.Now()
	}
	if d.clicks.click(int(d.tab)<<20|z.arg, at) && z.act != nil {
		z.act()
	}
}

// listKey is a key of a list tab: Enter acts on the selected row, Up and Down
// move it and keep it in view. It says whether it took the key.
func (d *debugUI) listKey(n key.Name) bool {
	sel := d.sel[d.tab] - 1
	switch n {
	case key.NameReturn, key.NameEnter:
		for _, z := range d.zones {
			if z.kind == zRow && z.arg == sel && z.act != nil {
				z.act()
				return true
			}
		}
		if sel >= 0 && sel < d.rowN {
			// The row is scrolled out of view: show it, and act on the next frame.
			d.top[d.tab] = sel
			d.enterPend = true
		}
		return true
	case key.NameUpArrow, key.NameDownArrow:
		lo, hi := d.top[d.tab], d.top[d.tab]
		for _, z := range d.zones {
			if z.kind == zRow {
				hi = max(hi, z.arg)
			}
		}
		switch {
		case sel < 0 || sel < lo || sel > hi:
			sel = lo
		case n == key.NameUpArrow:
			sel = max(sel-1, 0)
		default:
			sel = min(sel+1, max(d.rowN-1, 0))
		}
		d.sel[d.tab] = sel + 1
		if sel < d.top[d.tab] {
			d.top[d.tab] = sel
		} else if sel > hi {
			d.top[d.tab] += sel - hi
		}
		return true
	}
	return false
}
