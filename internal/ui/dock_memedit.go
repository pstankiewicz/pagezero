package ui

import (
	"fmt"
	"image"
	"strings"
	"time"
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
	// undo and redo are the memory edits of this session, newest last.
	undo, redo []memStep
	// pend are the writes sent since the panel last read the memory.
	pend []memStep
	// reading is true while a write waits for a background read of its old
	// bytes; writes made meanwhile wait in queue and are sent in order.
	reading bool
	queue   []func()
	msg     string // what the last Undo or Redo did; a new edit, click or stop, or a few seconds, clear it
	msgAt   time.Time
	timer   *time.Timer // wakes the window once, when the message expires
}

// memMsgFor is how long the message of an Undo or Redo is shown.
var memMsgFor = 6 * time.Second

// stale drops the steps and the message: the machine has moved on (the
// program ran, stepped or was restarted), so the old bytes may no longer be
// the ones the program left.
func (e *memEdit) stale() {
	e.undo, e.redo, e.pend, e.queue, e.msg = nil, nil, nil, nil, ""
	if e.timer != nil {
		e.timer.Stop()
	}
}

// addPend notes a write the panel has not read back yet. The list is bounded:
// a panel that never reads (hidden tab) must not grow it without end.
func (e *memEdit) addPend(addr uint16, data []byte) {
	if len(e.pend) >= memUndoMax {
		e.pend = nil
	}
	e.pend = append(e.pend, memStep{addr: addr, new: data})
}

// memSay shows a message of the memory editor for memMsgFor and asks for one
// redraw when it expires (one timer, no polling), so it disappears without
// input.
func (s *state) memSay(msg string) {
	e := &s.dbg.me
	e.msg, e.msgAt = msg, time.Now()
	if e.timer != nil {
		e.timer.Stop()
	}
	if wake := s.wake; wake != nil {
		e.timer = time.AfterFunc(memMsgFor+50*time.Millisecond, wake)
	}
}

// memStep is one memory write: the bytes before and after it.
type memStep struct {
	addr     uint16
	old, new []byte
}

// memUndoMax bounds the undo stack of the memory edits; memStepMax bounds
// the bytes one step keeps (and the bytes read back from the machine to make
// a write undoable).
const (
	memUndoMax = 64
	memStepMax = ide.MaxReadMemory
)

// memBytes returns the n bytes the memory panel shows from addr, and false
// when it does not show all of them. Writes made since the panel last read
// the memory (e.pend) are laid over the snapshot, so two quick writes to one
// address record the right old byte.
func (d *debugUI) memBytes(addr uint16, n int) ([]byte, bool) {
	m := d.snap.Mem
	i := int(addr) - int(m.Addr)
	if !d.have || i < 0 || n <= 0 || i+n > len(m.Data) {
		return nil, false
	}
	out := append([]byte(nil), m.Data[i:i+n]...)
	for _, p := range d.me.pend {
		for k, b := range p.new {
			if j := int(p.addr) + k - int(addr); j >= 0 && j < n {
				out[j] = b
			}
		}
	}
	return out, true
}

// memPut writes bytes to the emulator and keeps a step for Undo. A new write
// drops the redo steps.
func (s *state) memPut(addr uint16, data []byte) { s.memPutThen(addr, data, nil) }

// memPutThen is memPut with a function that runs once the write is sent
// (the cursor moves on there). The write may wait for an answer: it asks
// first when it would delete later Rewind points, or when it cannot be undone.
func (s *state) memPutThen(addr uint16, data []byte, after func()) {
	if s.ctl.Debug() == nil {
		return
	}
	if n := s.rewindLater(); n > 0 {
		s.showModal(s.tr.T("dbg_mem_rw_title"), s.tr.TF("dbg_mem_rw_ask", map[string]any{"Count": n}),
			modalBtn{label: s.tr.T("dbg_mem_write"), act: func() { s.memCommit(addr, data, after) }},
			modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
		return
	}
	s.memCommit(addr, data, after)
}

// rewindLater is the number of recorded Rewind points after the position the
// machine stands at; a write there deletes them.
func (s *state) rewindLater() int {
	dbg := s.ctl.Debug()
	if dbg == nil || !dbg.CanRewind() {
		return 0
	}
	info := dbg.RewindInfo()
	if !info.HasCurrent {
		return 0
	}
	n := 0
	for _, e := range info.Entries {
		if e.K > info.CurrentK {
			n++
		}
	}
	return n
}

// memCommit sends the write. The old bytes come from the shown memory when
// it holds them, else they are read from the machine first, so the write can
// be undone; above memStepMax bytes it asks first.
func (s *state) memCommit(addr uint16, data []byte, after func()) {
	dbg := s.ctl.Debug()
	if dbg == nil {
		return
	}
	e := &s.dbg.me
	e.msg = ""
	if len(data) <= memStepMax {
		e.redo = nil // a new write: a later Redo would write over it, even while it waits
	}
	data = append([]byte(nil), data...)
	if e.reading {
		// An earlier write still waits for its old bytes: this one lands after it.
		e.queue = append(e.queue, func() { s.memCommitNow(addr, data, after) })
		return
	}
	s.memCommitNow(addr, data, after)
}

// memCommitNow is memCommit once no earlier write waits for a read.
func (s *state) memCommitNow(addr uint16, data []byte, after func()) {
	dbg := s.ctl.Debug()
	if dbg == nil {
		return
	}
	d := s.dbg
	e := &d.me
	if len(data) > memStepMax {
		s.showModal(s.tr.T("dbg_mem_noundo_title"),
			s.tr.TF("dbg_mem_noundo_ask", map[string]any{"Count": len(data), "Max": memStepMax}),
			modalBtn{label: s.tr.T("dbg_mem_write"), act: func() { s.memSend(addr, data, nil, after) }},
			modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
		return
	}
	if old, ok := d.memBytes(addr, len(data)); ok {
		s.memSend(addr, data, old, after)
		return
	}
	seq := d.stopSeq
	e.reading = true
	s.bg(func() func() {
		old, err := dbg.ReadMemory(addr, len(data))
		return func() {
			e.reading = false
			if why := s.memEditBlock(); why != "" {
				d.note = why
				e.queue = nil
				return
			}
			if err != nil || d.stopSeq != seq {
				old = nil
			}
			s.memSend(addr, data, old, after)
			// The writes that waited go out in the order they were made.
			for len(e.queue) > 0 && !e.reading {
				f := e.queue[0]
				e.queue = e.queue[1:]
				f()
			}
		}
	})
}

// memSend writes the bytes and records the step; without old bytes there is
// no step and the message says the write cannot be undone.
func (s *state) memSend(addr uint16, data, old []byte, after func()) {
	dbg := s.ctl.Debug()
	if dbg == nil {
		return
	}
	e := &s.dbg.me
	e.redo = nil // a new write: a later Redo would write over it
	if old != nil {
		e.undo = append(e.undo, memStep{addr: addr, old: old, new: data})
		if len(e.undo) > memUndoMax {
			e.undo = e.undo[len(e.undo)-memUndoMax:]
		}
	} else {
		s.memSay(s.tr.T("dbg_mem_not_undoable"))
	}
	e.addPend(addr, data)
	dbg.WriteMemory(addr, data)
	if after != nil {
		after()
	}
}

// memCanStep says whether memory Undo (or Redo) has a step to take.
func (s *state) memCanStep(redo bool) bool {
	e := &s.dbg.me
	n := len(e.undo)
	if redo {
		n = len(e.redo)
	}
	// Not while a write waits for the read of its old bytes: Undo would take
	// the older step, not the write the user just made.
	return n > 0 && !e.reading && s.memEditBlock() == "" && s.ctl.Debug() != nil
}

// memUndo writes the bytes before the last memory edit back (redo: writes
// the edit again) and says which bytes it did.
func (s *state) memUndo(redo bool) {
	d := s.dbg
	e := &d.me
	from, to := &e.undo, &e.redo
	if redo {
		from, to = to, from
	}
	if len(*from) == 0 || e.reading {
		return
	}
	if why := s.memEditBlock(); why != "" {
		d.note = why
		return
	}
	dbg := s.ctl.Debug()
	if dbg == nil {
		return
	}
	st := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, st)
	data := st.old
	if redo {
		data = st.new
	}
	dbg.WriteMemory(st.addr, data)
	e.addPend(st.addr, data)
	var hex []string
	for i, b := range data {
		if i == 8 {
			hex = append(hex, "...")
			break
		}
		hex = append(hex, fmt.Sprintf("$%02X", b))
	}
	args := map[string]any{"Addr": fmt.Sprintf("$%04X", st.addr), "Val": strings.Join(hex, " ")}
	// Registers do not always read back what they hold, so the bytes written
	// back in the I/O area may not restore the register: a template of its
	// own says so.
	io := s.memTouchesIO(st.addr, len(data))
	var msg string
	switch {
	case redo && io:
		msg = s.tr.TF("dbg_mem_redone_io", args)
	case redo:
		msg = s.tr.TF("dbg_mem_redone", args)
	case io:
		msg = s.tr.TF("dbg_mem_undone_io", args)
	default:
		msg = s.tr.TF("dbg_mem_undone", args)
	}
	s.memSay(msg)
	e.half = false
	if e.on {
		s.memMove(int(st.addr))
	}
}

// memTouchesIO reports whether the n bytes at addr reach a register of an I/O
// chip of the project's machine (the processor port excluded, it is RAM-like).
func (s *state) memTouchesIO(addr uint16, n int) bool {
	end := int(addr) + n - 1
	for _, c := range s.machineProfile().IO {
		if c.Base == 0 && c.Last == 1 {
			continue
		}
		if int(addr) <= int(c.Last) && end >= int(c.Base) {
			return true
		}
	}
	return false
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
	e.msg = ""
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
	s.memPutThen(addr, []byte{v}, func() {
		e.half = false
		s.memMove(int(addr) + 1)
	})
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
	// Undo and Redo of the memory edits (the source text is not touched).
	fs = append(fs, key.Filter{Focus: &e.tag, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift})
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
			if ev.State == key.Press && ev.Name == "Z" && ev.Modifiers.Contain(key.ModShortcut) {
				s.memUndo(ev.Modifiers.Contain(key.ModShift))
			} else if ev.State == key.Press {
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
	// Each glyph is drawn in its own cell, at the same x the click zone and
	// the cursor cell use: the shaper's advance (7.21 at scale 1.0) is not the
	// rounded cell width, and one string would drift away from its cells.
	pr, sr := []rune(pe.String()), []rune(sc.String())
	for k, g := range pr {
		c := tok().TextSecondary
		if d.me.on && d.me.ascii && d.me.addr == m.Addr+uint16(row*16+k) {
			c = tok().OnSelection(c) // the cell under the cursor is filled with Selection
		}
		pp.text(petCellX(x, d.cw, k), y, petPieceW(d.cw, 1), string(g), c)
	}
	x2 := x + 17*d.cw
	for k, g := range sr {
		pp.text(petCellX(x2, d.cw, k), y, petPieceW(d.cw, 1), string(g), tok().TextSecondary)
	}
}

// petCellX is the left edge of glyph k of a PETSCII or screen code column
// that starts at x.
func petCellX(x, cw, k int) int { return x + k*cw }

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
