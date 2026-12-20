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
	case tabStack, tabHistory, tabProfile, tabCoverage, tabRewind,
		tabDisasm, tabIO, tabVars, tabLocals, tabVariables, tabPoints, tabWatch, tabVIC:
		return true
	}
	return false
}

// listRow marks a row of a list of n rows: it fills the row when it is the
// selected one and makes it a zone whose act is the double click. Call it
// before the text of the row is drawn.
func (p *dockPainter) listRow(idx, n int, r image.Rectangle, act func()) {
	p.listRowDel(idx, n, r, act, nil)
}

// listRowDel is listRow for a row that Delete removes: del runs on the
// Delete key.
func (p *dockPainter) listRowDel(idx, n int, r image.Rectangle, act, del func()) {
	d := p.d
	d.rowN = n
	if d.sel[d.tab] == idx+1 {
		p.fill(r, tok().Selection)
		if p.lit.Empty() {
			p.lit = r
		} else {
			p.lit2 = r
		}
	}
	if d.enterPend && d.sel[d.tab] == idx+1 {
		d.enterPend, d.pendAct = false, act
		p.gtx.Execute(op.InvalidateCmd{})
	}
	p.d.zones = append(p.d.zones, zone{r: r.Add(p.org), act: act, del: del, kind: zRow, arg: idx})
}

// clampSel keeps the selection of a list tab inside a list of n rows (the
// list may have shrunk since the row was selected).
func (d *debugUI) clampSel(tab dockTab, n int) {
	if d.sel[tab] > n {
		d.sel[tab] = n
	}
}

// visibleRows is the number of list rows the last frame drew (at least 1).
func (d *debugUI) visibleRows() int {
	n := 0
	for _, z := range d.zones {
		if z.kind == zRow {
			n++
		}
	}
	return max(n, 1)
}

// scrollKey is a key of a tab that only scrolls (SID, Gfx): Up and Down move
// a row, Page Up and Page Down a page, Home and End the ends. It says whether
// it took the key.
func (d *debugUI) scrollKey(n key.Name) bool {
	page := max(d.rows()-1, 1)
	step := 0
	switch n {
	case key.NameUpArrow:
		step = -1
	case key.NameDownArrow:
		step = 1
	case key.NamePageUp:
		step = -page
	case key.NamePageDown:
		step = page
	case key.NameHome, key.NameEnd:
	default:
		return false
	}
	switch {
	case d.tab == tabGfx && n == key.NameHome, d.tab == tabGfx && n == key.NameEnd:
		return false // the address is the picture's own: Home and End do nothing
	case d.tab == tabGfx:
		d.scrollGfx(step)
	case n == key.NameHome:
		d.top[d.tab] = 0
	case n == key.NameEnd:
		d.top[d.tab] = 1 << 20 // the panel clamps it to the last page
	default:
		d.top[d.tab] = max(d.top[d.tab]+step, 0)
	}
	return true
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
			if z.kind == zRow && z.arg == sel {
				if z.act != nil {
					z.act()
				}
				return true
			}
		}
		if sel >= 0 && sel < d.rowN {
			// The row is scrolled out of view: show it, and act on the next frame.
			d.top[d.tab] = sel
			d.enterPend = true
		}
		return true
	case key.NameDeleteForward, key.NameDeleteBackward:
		for _, z := range d.zones {
			if z.kind == zRow && z.arg == sel && z.del != nil {
				z.del()
				// The list is one row shorter: the next row takes the place.
				d.sel[d.tab] = min(sel+1, max(d.rowN-1, 1))
				return true
			}
		}
		return d.tab == tabPoints || d.tab == tabWatch || d.tab == tabVariables
	case key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd:
		vis := d.visibleRows()
		page := max(vis-1, 1)
		switch n {
		case key.NamePageUp:
			sel = max(sel-page, 0)
		case key.NamePageDown:
			sel = min(max(sel, 0)+page, max(d.rowN-1, 0))
		case key.NameHome:
			sel = 0
		default:
			sel = max(d.rowN-1, 0)
		}
		d.sel[d.tab] = sel + 1
		if sel < d.top[d.tab] {
			d.top[d.tab] = sel
		} else if sel >= d.top[d.tab]+vis {
			d.top[d.tab] = sel - vis + 1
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
