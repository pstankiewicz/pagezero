package ui

import (
	"fmt"
	"image"
	"strings"
	"unicode"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/c64/petscii"
	"pagezero/internal/ide"
)

// memEdit is the in-place editing of the memory panel: a cursor on one byte,
// in the hex column or in the PETSCII column, that takes typed digits or
// characters and writes them to the emulator.
type memEdit struct {
	on    bool   // the editing cursor is shown and takes keys
	addr  uint16 // the byte the cursor is on
	ascii bool   // the cursor is in the PETSCII column
	half  bool   // the first hex digit of the byte is typed
	hi    byte   // that digit
	focus bool   // ask for the keyboard focus in the next frame
	had   bool   // the cursor has had the focus since it was placed
	tag   struct{}
}

// memEditBlock returns why the memory cannot be edited now, or "" when it
// can: only a stopped CPU of the machine takes writes.
func (s *state) memEditBlock() string {
	d := s.dbg
	switch {
	case d.have && d.snap.DriveUnit != 0:
		return s.tr.T("dbg_mem_ro_drive")
	case !s.dbgStatus.Stopped():
		return s.tr.T("dbg_mem_ro_running")
	}
	return ""
}

// memClick puts the editing cursor on addr, in the hex column or in the
// PETSCII one; a memory that is read only says why instead.
func (s *state) memClick(addr uint16, ascii bool) {
	d := s.dbg
	if why := s.memEditBlock(); why != "" {
		d.note = why
		return
	}
	d.note = ""
	e := &d.me
	e.on, e.addr, e.ascii, e.half, e.focus, e.had = true, addr, ascii, false, true, false
	s.focus = false // the editor does not take the keyboard back
}

// memLeave ends the editing; a half typed byte is dropped.
func (s *state) memLeave() {
	e := &s.dbg.me
	if !e.on {
		return
	}
	e.on, e.half = false, false
	s.focus = true
}

// memWrite sends one byte to the emulator and moves the cursor on. The
// panel keeps showing the value it read until the write is done and the
// memory is read again, so a write that failed leaves the old value, and the
// debugger's status says what went wrong.
func (s *state) memWrite(addr uint16, v byte) {
	e := &s.dbg.me
	if dbg := s.ctl.Debug(); dbg != nil {
		dbg.WriteMemory(addr, []byte{v})
	}
	e.half = false
	s.memMove(int(addr) + 1)
}

// memMove puts the cursor on addr (kept inside the 64 KB) and scrolls the
// view when the byte is not in it.
func (s *state) memMove(addr int) {
	d := s.dbg
	addr = max(0, min(addr, 0xFFFF))
	d.me.addr, d.me.half = uint16(addr), false
	rows := d.memRows()
	first := int(d.memAddr)
	switch {
	case addr < first:
		d.memAddr = uint16(addr &^ 15)
		d.memMoved = true
	case addr >= first+rows*16:
		d.memAddr = uint16(max(addr&^15-(rows-1)*16, 0))
		d.memMoved = true
	}
}

// memType takes one typed character. In the hex column a hex digit makes a
// nibble (the second one writes the byte); in the PETSCII column the
// character is written as its PETSCII code. Anything else does nothing.
func (s *state) memType(r rune) {
	e := &s.dbg.me
	if !e.on || s.memEditBlock() != "" {
		return
	}
	if e.ascii {
		if b, ok := petsciiFor(r); ok {
			s.memWrite(e.addr, b)
		}
		return
	}
	n, ok := hexDigit(r)
	if !ok {
		return
	}
	if !e.half {
		e.hi, e.half = n, true
		return
	}
	s.memWrite(e.addr, e.hi<<4|n)
}

// memKey takes a key of the editing cursor.
func (s *state) memKey(name key.Name, shift bool) {
	e := &s.dbg.me
	if !e.on {
		return
	}
	switch name {
	case key.NameEscape:
		if e.half {
			e.half = false // the byte as it was
			return
		}
		s.memLeave()
	case key.NameReturn, key.NameEnter:
		if e.half && s.memEditBlock() == "" {
			s.memWrite(e.addr, e.hi) // "5" and Enter is $05
		}
		s.memLeave()
	case key.NameTab:
		e.ascii, e.half = !e.ascii, false
	case key.NamePageUp:
		s.memMove(int(e.addr) - s.dbg.memPageBytes())
	case key.NamePageDown:
		s.memMove(int(e.addr) + s.dbg.memPageBytes())
	case key.NameHome:
		s.memMove(int(e.addr) &^ 15)
	case key.NameEnd:
		s.memMove(int(e.addr)&^15 + 15)
	case key.NameLeftArrow:
		s.memMove(int(e.addr) - 1)
	case key.NameRightArrow:
		s.memMove(int(e.addr) + 1)
	case key.NameUpArrow:
		s.memMove(int(e.addr) - 16)
	case key.NameDownArrow:
		s.memMove(int(e.addr) + 16)
	case key.NameDeleteBackward:
		if e.half {
			e.half = false
		} else {
			s.memMove(int(e.addr) - 1)
		}
	}
}

// memEditEvents reads the keys and the typed text sent to the editing
// cursor in this frame.
func (s *state) memEditEvents(pp *dockPainter, area image.Rectangle) {
	e := &s.dbg.me
	if !e.on {
		return
	}
	gtx := pp.gtx
	if why := s.memEditBlock(); why != "" {
		s.dbg.note = why
		s.memLeave()
		return
	}
	// The tag is part of the frame's input area, or it cannot have the focus.
	func() {
		defer clip.Rect(area.Add(pp.org)).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &e.tag)
	}()
	if e.focus {
		// Asked for again until it has the focus: a tag can only be given
		// the focus once it has been seen with a filter in a frame.
		if gtx.Focused(&e.tag) {
			e.focus = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &e.tag})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	fs := []event.Filter{key.FocusFilter{Target: &e.tag}}
	for _, n := range []key.Name{key.NameEscape, key.NameReturn, key.NameEnter, key.NameTab,
		key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameDeleteBackward,
		key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd} {
		fs = append(fs, key.Filter{Focus: &e.tag, Name: n, Optional: key.ModShift})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.FocusEvent:
			if ev.Focus {
				e.had = true
			} else if e.had {
				// Blur (a click in the editor or another panel): leave the
				// edit mode; the focus is not taken back.
				e.on, e.half, e.had = false, false, false
			}
		case key.EditEvent:
			for _, r := range ev.Text {
				s.memType(r)
			}
		case key.Event:
			if ev.State == key.Press {
				s.memKey(ev.Name, ev.Modifiers.Contain(key.ModShift))
			}
		}
		if !e.on {
			return
		}
	}
}

// hexDigit is the value of a hex digit.
func hexDigit(r rune) (byte, bool) {
	switch {
	case r >= '0' && r <= '9':
		return byte(r - '0'), true
	case r >= 'a' && r <= 'f':
		return byte(r-'a') + 10, true
	case r >= 'A' && r <= 'F':
		return byte(r-'A') + 10, true
	}
	return 0, false
}

// petsciiFor is the PETSCII code the PETSCII column shows as r: the first
// code that draws it, so what is typed is what is displayed. Letters of the
// other case are tried too, since the column draws capitals.
func petsciiFor(r rune) (byte, bool) {
	for _, c := range [2]rune{r, unicode.ToUpper(r)} {
		if c < 0x20 || c >= 0x7f {
			continue
		}
		for b := 0x20; b <= 0xFF; b++ {
			if plain(petscii.Rune(byte(b), false)) == c {
				return byte(b), true
			}
		}
	}
	return 0, false
}

// halfText is the text of the hex cell while its byte is half typed: the
// first digit and a mark for the second.
func (e *memEdit) halfText() string { return fmt.Sprintf("%X_", e.hi) }

// layoutMemRow draws the cells of one memory row and makes them clickable.
func (s *state) layoutMemRow(pp *dockPainter, snap *ide.Snapshot, row int, ro bool) {
	d := s.dbg
	m := snap.Mem
	y := (row + memHeaderRows) * d.rowH
	cell := func(r image.Rectangle, cur bool) {
		switch {
		case cur:
			pp.fill(r, tok().Selection)
		case !ro && d.mouse.In(r.Add(pp.org)):
			pp.fill(r, tok().Hover)
		}
	}
	for k := 0; k < 16 && row*16+k < len(m.Data); k++ {
		i := row*16 + k
		addr := m.Addr + uint16(i)
		cur := d.me.on && d.me.addr == addr
		c := tok().Text
		if i < len(m.Changed) && m.Changed[i] {
			c = tok().Changed
		}
		x := 7*d.cw + k*3*d.cw + (k/8)*d.cw
		r := image.Rect(x, y, x+3*d.cw, y+d.rowH)
		cell(r, cur && !d.me.ascii)
		txt := fmt.Sprintf("%02X", m.Data[i])
		if cur && d.me.half && !d.me.ascii {
			txt = d.me.halfText()
		}
		if cur && !d.me.ascii {
			c = tok().OnSelection(c) // the cell under the cursor is filled with Selection
		}
		pp.text(x, y, 3*d.cw, txt, c)
		pp.zoneMenu(r, func() { s.memClick(addr, false) }, func() []menuItem { return s.memByteMenu(addr) })
	}
	// PETSCII and screen codes as plain characters; the PETSCII ones are
	// edited in place.
	x := 7*d.cw + 16*3*d.cw + d.cw + d.cw
	var pe, sc strings.Builder
	for k := 0; k < 16 && row*16+k < len(m.Data); k++ {
		b := m.Data[row*16+k]
		pe.WriteRune(plain(petscii.Rune(b, false)))
		r2, _ := petscii.ScreenCode(b, false)
		sc.WriteRune(plain(r2))
		addr := m.Addr + uint16(row*16+k)
		r := image.Rect(x+k*d.cw, y, x+(k+1)*d.cw, y+d.rowH)
		cell(r, d.me.on && d.me.addr == addr && d.me.ascii)
		pp.zoneMenu(r, func() { s.memClick(addr, true) }, func() []menuItem { return s.memByteMenu(addr) })
	}
	pr := []rune(pe.String())
	cur := -1 // the PETSCII cell under the cursor is filled with Selection
	if d.me.on && d.me.ascii && d.me.addr >= m.Addr && int(d.me.addr-m.Addr)/16 == row {
		cur = int(d.me.addr-m.Addr) % 16
	}
	if cur < 0 || cur >= len(pr) {
		pp.text(x, y, 17*d.cw, string(pr), tok().TextSecondary)
	} else {
		pp.text(x, y, petPieceW(d.cw, cur), string(pr[:cur]), tok().TextSecondary)
		pp.text(x+cur*d.cw, y, petPieceW(d.cw, 1), string(pr[cur]), tok().OnSelection(tok().TextSecondary))
		pp.text(x+(cur+1)*d.cw, y, petPieceW(d.cw, len(pr)-cur-1), string(pr[cur+1:]), tok().TextSecondary)
	}
	pp.text(x+17*d.cw, y, 17*d.cw, sc.String(), tok().TextSecondary)
}

// petPieceW is the width given to a piece of n PETSCII glyphs. d.cw is the
// advance rounded to a pixel and can be less than the true advance (7 for
// 7.21 at scale 1.0, 14 for 14.4 at 2.0), so n*cw would truncate the piece to
// an ellipsis; one cell of slack never does (the pieces hold no ink beyond
// their glyphs).
func petPieceW(cw, n int) int { return (n + 1) * cw }

// memByteMenu is the context menu of a byte of the Memory tab: watch it, or
// stop when the program writes it.
func (s *state) memByteMenu(addr uint16) []menuItem {
	return []menuItem{
		{label: s.tr.T("dbg_ctx_watch"), act: func() { s.addToWatch(watchByteExpr(addr)) }},
		{label: s.tr.T("dbg_ctx_break_changed"), disabled: s.ctl.Debug() == nil, act: func() { s.breakWhenChanged(addr) }},
	}
}

// watchByteExpr is the watch expression of the byte at an address.
func watchByteExpr(addr uint16) string { return fmt.Sprintf("b($%04X)", addr) }
