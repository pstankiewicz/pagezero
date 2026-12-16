package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"pagezero/internal/debugger"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/vice/binmon"
)

// Debugging from the editor: the items of the context menus, the value of a
// symbol under the pointer while the program is stopped, and the registers
// at the end of the stop line.

const maxWatchText = 200

// ---- the items of the menus ----

// debugMenuItems are the debug items of the context menu of the editor, for
// a file of the project.
func (s *state) debugMenuItems(c *menuCtx) []menuItem {
	if s.relPath(c.od) == "" {
		return nil
	}
	line, _ := c.od.doc.Buf.LineOf(c.off)
	line++
	return s.debugItems(c.od, line, s.watchTextAt(c), s.addrAt(c.od, c.ed, c.off))
}

// gutterMenu is the context menu of the breakpoint column for a 0-based line.
func (s *state) gutterMenu(od *openDoc, line int) []menuItem {
	if s.relPath(od) == "" {
		return s.bookmarkMenu(od, line)
	}
	return join(
		[]menuItem{{label: s.tr.T("dbg_ctx_toggle_bp"), act: func() { s.toggleBreakpoint(od, line+1) }}},
		s.bookmarkMenu(od, line),
		s.debugItems(od, line+1, "", hoverTarget{})[:gutterDebugItems])
}

// gutterDebugItems is how many of the first items of debugItems the gutter
// menu has: the ones about the line.
const gutterDebugItems = 5

// debugItems are Run to Here, Debug to Here, Edit Condition, Ignore Count,
// Log Message, Add to Watch and Break When Changed for a 1-based line, an
// expression and an address. The first gutterDebugItems are about the line.
func (s *state) debugItems(od *openDoc, line int, expr string, at hoverTarget) []menuItem {
	stopped := s.dbgStatus.Stopped() && s.ctl.Debug() != nil
	return []menuItem{
		{label: s.tr.T("dbg_ctx_run_to"), disabled: !stopped, act: func() { s.runToLine(od, line) }},
		{label: s.tr.T("dbg_ctx_debug_to"), disabled: !s.canDebugToHere(), act: func() { s.debugToHere(od, line) }},
		{label: s.tr.T("dbg_ctx_condition"), act: func() { s.editCondition(od, line) }},
		{label: s.tr.T("dbg_ctx_ignore"), act: func() { s.editIgnore(od, line) }},
		{label: s.tr.T("dbg_ctx_log"), act: func() { s.editLog(od, line) }},
		{label: s.tr.T("dbg_ctx_watch"), disabled: expr == "", act: func() { s.addToWatch(expr) }},
		{label: s.tr.T("dbg_ctx_break_changed"), disabled: !at.ok || s.ctl.Debug() == nil,
			act: func() { s.breakWhenChanged(at.addr) }},
	}
}

// watchTextAt is the expression for Add to Watch: the selection when it lies
// on one line, else the identifier or number at the caret.
func (s *state) watchTextAt(c *menuCtx) string {
	if lo, hi := c.ed.Selection(); hi > lo && hi-lo <= maxWatchText {
		t := strings.TrimSpace(string(c.od.doc.Buf.Slice(lo, hi, nil)))
		if !strings.ContainsAny(t, "\r\n") {
			return t
		}
		return ""
	}
	for _, r := range c.refs {
		if r.Text != "" && len(r.Text) <= maxWatchText {
			return r.Text
		}
	}
	if a, b, ok := c.ed.WordAt(c.off); ok && b > a {
		return string(c.od.doc.Buf.Slice(a, b, nil))
	}
	return ""
}

// runToLine runs the stopped program to a 1-based line of a document.
func (s *state) runToLine(od *openDoc, line int) {
	d, rel := s.ctl.Debug(), s.relPath(od)
	if d == nil || rel == "" {
		return
	}
	d.RunToLine(rel, line)
}

// maxIgnoreCount is the largest ignore count the debugger takes.
const maxIgnoreCount = 0xFFFF

// editCondition asks for the condition of the breakpoint on a 1-based line,
// which a missing breakpoint is created for. The condition is checked before
// it is set.
func (s *state) editCondition(od *openDoc, line int) {
	s.askBreakpointField(od, line, bpField{
		label: s.tr.T("dbg_prompt_cond"), hint: s.tr.T("dbg_hint_cond"),
		cur:   func(b ide.Breakpoint) string { return b.Condition },
		check: binmon.ValidateCondition,
		set:   func(b *ide.Breakpoint, t string) { b.Condition = t },
	})
}

// editIgnore asks for the number of hits to skip before the breakpoint on a
// 1-based line stops.
func (s *state) editIgnore(od *openDoc, line int) {
	s.askBreakpointField(od, line, bpField{
		label: s.tr.T("dbg_prompt_ignore"), hint: s.tr.T("dbg_hint_ignore"),
		cur: func(b ide.Breakpoint) string { return strconv.Itoa(b.Ignore) },
		check: func(t string) (string, error) {
			t = strings.TrimSpace(t)
			if t == "" {
				return "0", nil
			}
			n, err := strconv.Atoi(t)
			if err != nil || n < 0 || n > maxIgnoreCount {
				return "", errors.New(s.tr.T("err_bp_ignore"))
			}
			return strconv.Itoa(n), nil
		},
		set: func(b *ide.Breakpoint, t string) { b.Ignore, _ = strconv.Atoi(t) },
	})
}

// editLog asks for the log message of the breakpoint on a 1-based line: with
// one the breakpoint is a logpoint, which prints and does not stop.
func (s *state) editLog(od *openDoc, line int) {
	s.askBreakpointField(od, line, bpField{
		label: s.tr.T("dbg_prompt_log"), hint: s.tr.T("dbg_hint_log"),
		cur: func(b ide.Breakpoint) string { return b.Log },
		check: func(t string) (string, error) {
			t = strings.TrimSpace(t)
			return t, debugger.ValidateLogTemplate(t)
		},
		set: func(b *ide.Breakpoint, t string) { b.Log = t },
	})
}

// checkText is the text of a failed check of a condition, a log message or
// an ignore count, in the UI's language. The checkers of the condition and of
// the log template speak English; the common forms are mapped to a translated
// reason here (checkReason), and any other is shown as the checker wrote it.
// The ignore count's message is translated already.
func (s *state) checkText(err error) string {
	t := strings.TrimPrefix(err.Error(), binmon.ErrCondition.Error()+": ")
	t = strings.TrimPrefix(t, "debugger: ")
	if r, ok := s.checkReason(t); ok {
		return r
	}
	return t
}

// checkReason maps the English text of a condition or log template check to
// a translated reason; ok is false for a form it does not know. Each message
// ID is written out so the locale check can see it is used.
func (s *state) checkReason(t string) (string, bool) {
	field := func() string { // the text of the first {...} in the message
		if i := strings.IndexByte(t, '{'); i >= 0 {
			if j := strings.IndexByte(t[i:], '}'); j > 0 {
				return t[i : i+j+1]
			}
		}
		return ""
	}
	num := func() string { // the first run of digits
		i := strings.IndexAny(t, "0123456789")
		if i < 0 {
			return ""
		}
		j := i
		for j < len(t) && t[j] >= '0' && t[j] <= '9' {
			j++
		}
		return t[i:j]
	}
	switch {
	case strings.HasPrefix(t, "at most ") && strings.HasSuffix(t, " characters"):
		return s.tr.TF("bpchk_too_long", map[string]any{"N": num()}), true
	case strings.HasPrefix(t, "character ") && strings.HasSuffix(t, " is not allowed"):
		c := strings.TrimSuffix(strings.TrimPrefix(t, "character "), " is not allowed")
		return s.tr.TF("bpchk_char", map[string]any{"C": c}), true
	case t == "unbalanced parentheses":
		return s.tr.T("bpchk_parens"), true
	case strings.HasPrefix(t, "a condition compares"):
		return s.tr.T("bpchk_compare"), true
	case strings.HasPrefix(t, "a logpoint template has at most ") && strings.HasSuffix(t, " characters"):
		return s.tr.TF("bpchk_log_long", map[string]any{"N": num()}), true
	case strings.HasPrefix(t, "a logpoint template has at most ") && strings.HasSuffix(t, " fields"):
		return s.tr.TF("bpchk_fields", map[string]any{"N": num()}), true
	case strings.Contains(t, "has a } without {"):
		return s.tr.T("bpchk_close_open"), true
	case strings.Contains(t, "has a { without }"):
		return s.tr.T("bpchk_open_close"), true
	case strings.HasPrefix(t, "control character"):
		return s.tr.T("bpchk_control"), true
	case strings.HasPrefix(t, "unknown format in "):
		return s.tr.TF("bpchk_format", map[string]any{"F": field()}), true
	case strings.HasPrefix(t, "bad address in "):
		return s.tr.TF("bpchk_addr", map[string]any{"F": field()}), true
	case strings.HasPrefix(t, "format c is for P only"):
		return s.tr.T("bpchk_c_p"), true
	case strings.HasPrefix(t, "word at $ffff in "):
		return s.tr.TF("bpchk_word", map[string]any{"F": field()}), true
	case strings.HasPrefix(t, "unknown name "):
		return s.tr.TF("bpchk_name", map[string]any{"F": field()}), true
	}
	return "", false
}

// bpField describes one text field of a breakpoint for the prompt.
type bpField struct {
	label, hint string // the question and its syntax line
	cur         func(ide.Breakpoint) string
	check       func(text string) (string, error) // the value to set, or why not
	set         func(*ide.Breakpoint, string)
}

// askBreakpointField opens the prompt for a field of the breakpoint on a
// 1-based line (a missing breakpoint is created when the value is set). An
// invalid value is reported and the prompt opens again with the text.
func (s *state) askBreakpointField(od *openDoc, line int, f bpField) {
	rel := s.relPath(od)
	if rel == "" {
		s.status = s.tr.T("status_bp_no_file")
		return
	}
	cur := ""
	if bp, ok := s.ctl.Breakpoints.Get(rel, line); ok {
		cur = f.cur(bp)
	}
	var open func(initial string)
	open = func(initial string) {
		s.ask(f.label, initial, nil, func(text string) {
			v, err := f.check(text)
			if err != nil {
				s.status = s.tr.TF("status_bp_invalid", map[string]any{"Err": s.checkText(err)})
				open(text)
				return
			}
			if _, ok := s.ctl.Breakpoints.Get(rel, line); !ok {
				if strings.TrimSpace(text) == "" {
					// Nothing to clear on a line without a breakpoint.
					return
				}
				s.ctl.ToggleBreakpoint(rel, line)
			}
			s.updateBreakpoint(ide.Breakpoint{File: rel, Line: line}, func(b *ide.Breakpoint) { f.set(b, v) })
		})
		s.gfx.ask.hint, s.gfx.ask.allowEmpty = f.hint, true
	}
	open(cur)
}

// addToWatch adds a watch expression of the project.
func (s *state) addToWatch(expr string) {
	if err := s.ctl.Watches.Add(expr); err != nil {
		s.status = s.errText(err)
		return
	}
	s.touch()
	s.refreshDebug()
	s.status = s.tr.TF("status_watch_added", map[string]any{"Expr": expr})
	s.showPanel(tabWatch)
}

// breakWhenChanged sets a write watchpoint on an address.
func (s *state) breakWhenChanged(addr uint16) {
	d := s.ctl.Debug()
	if d == nil {
		return
	}
	if err := d.AddWatch(fmt.Sprintf("w $%04x", addr)); err != nil {
		s.status = s.errText(err)
		return
	}
	// While the program runs the monitor halts it for the moment the point
	// is installed and lets it go on; the status says so.
	args := map[string]any{"Addr": fmt.Sprintf("%04X", addr)}
	if s.dbgStatus.State == debugger.Running {
		s.status = s.tr.TF("status_break_changed_running", args)
	} else {
		s.status = s.tr.TF("status_break_changed", args)
	}
	s.showPanel(tabPoints)
}

// ---- values on hover ----

// hoverTarget is what the pointer is on: an address, with the text it came
// from.
type hoverTarget struct {
	start, end int
	addr       uint16
	name       string
	ok         bool
}

// addrAt finds the address of the symbol, label or number at an offset: a
// reference of the memory scan, else a label of the last build.
func (s *state) addrAt(od *openDoc, ed *view.Editor, off int) hoverTarget {
	for _, r := range s.memRefs(od, off) {
		if r.Known && r.Addr >= 0 && r.Addr <= 0xFFFF {
			return hoverTarget{start: r.Start, end: r.End, addr: uint16(r.Addr), name: r.Name, ok: true}
		}
	}
	a, b, ok := ed.WordAt(off)
	if !ok || b <= a {
		return hoverTarget{}
	}
	name := string(od.doc.Buf.Slice(a, b, nil))
	if in := s.ctl.DebugInfo(); in != nil {
		if sym, found := in.Lookup(name); found {
			return hoverTarget{start: a, end: b, addr: sym.Addr, name: name, ok: true}
		}
	}
	return hoverTarget{}
}

// stopValues caches the bytes read for the hover of one stop: a stop (its
// generation) has one set, so the pointer resting on a name costs one read.
type stopValues struct {
	mu      sync.Mutex
	gen     uint64
	vals    map[uint16][]byte
	pending map[uint16]bool
	reads   int // monitor reads started (tests)
}

const maxStopValues = 256

// reset drops the values of an older stop.
func (c *stopValues) reset(gen uint64) {
	if c.gen != gen || c.vals == nil || len(c.vals) >= maxStopValues {
		c.gen, c.vals, c.pending = gen, map[uint16][]byte{}, map[uint16]bool{}
	}
}

// get returns the bytes of an address of a stop. When there are none it says
// whether the caller must start the read (and marks it started).
func (c *stopValues) get(gen uint64, addr uint16) (data []byte, start bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reset(gen)
	if v, ok := c.vals[addr]; ok {
		return v, false
	}
	if c.pending[addr] {
		return nil, false
	}
	c.pending[addr] = true
	c.reads++
	return nil, true
}

// put stores a read; a read of an older stop is dropped. A failed read
// (nil) is stored as empty, so it is not repeated.
func (c *stopValues) put(gen uint64, addr uint16, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen || c.vals == nil {
		return
	}
	delete(c.pending, addr)
	c.vals[addr] = append([]byte{}, data...)
}

// hoverRequest is a hover waiting for a read. For a local variable of a C
// function (local set) it waits for the locals of the stop, and when the name
// is not one of them the hover goes on as the one of a symbol (od, off).
type hoverRequest struct {
	ed    *view.Editor
	at    hoverTarget
	gen   uint64
	local string
	od    *openDoc
	off   int
}

// stopLocals caches the locals read for the hover of one stop: one read of
// the locals per stop, however many names the pointer rests on.
type stopLocals struct {
	mu      sync.Mutex
	gen     uint64
	rows    []ide.CVarRow
	done    bool
	pending bool
	reads   int // reads started (tests)
}

// get returns the locals of a stop when they are read; else it says whether
// the caller must start the read (and marks it started).
func (c *stopLocals) get(gen uint64) (rows []ide.CVarRow, done, start bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen {
		c.gen, c.rows, c.done, c.pending = gen, nil, false, false
	}
	if c.done {
		return c.rows, true, false
	}
	if c.pending {
		return nil, false, false
	}
	c.pending = true
	c.reads++
	return nil, false, true
}

// put stores the locals of a stop; the locals of an older stop are dropped.
func (c *stopLocals) put(gen uint64, rows []ide.CVarRow) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen {
		return
	}
	c.rows, c.done, c.pending = rows, true, false
}

// peek is get without starting a read.
func (c *stopLocals) peek(gen uint64) ([]ide.CVarRow, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rows, c.gen == gen && c.done
}

// localLine is the hover text of a local variable of the function the program
// stopped in: its place and value. It is "" when the name is no local, or the
// debug information does not say where its value is at this stop (a variable
// in a register at a place the debug file does not cover, optimised out).
func (s *state) localLine(rows []ide.CVarRow, name string) string {
	for i := range rows {
		v := &rows[i]
		if !v.Local || v.Name != name {
			continue
		}
		if v.Unavailable || len(v.Data) == 0 {
			return ""
		}
		where := fmt.Sprintf("$%04X", v.Addr)
		if v.Reg != "" {
			where = v.Reg
		}
		return s.tr.TF("dbg_hover_local", map[string]any{
			"Name": name, "Where": where,
			"Value": debugger.FormatValueWords(v.Data, s.tr.T("dbg_value_signed"), s.tr.T("dbg_value_long")),
		})
	}
	return ""
}

// localHoverOK says a hover in this document may show a local variable: the
// program of a C (or other high-level) source is stopped and has debug info.
func (s *state) localHoverOK(od *openDoc) bool {
	return isHighLevel(od) && !s.dbgStatus.Basic && s.ctl.DebugInfo() != nil && !s.driveCodeDoc(od)
}

// debugHover adds the value of the symbol under the pointer to the hover
// while the program is stopped. The read runs on a worker once per stop and
// address; the hover is completed when it is done (pollHover).
func (s *state) debugHover(od *openDoc, ed *view.Editor, off int) {
	ds := s.dbgStatus
	d := s.ctl.Debug()
	if d == nil || !ds.Stopped() || ds.Measure.Running {
		return
	}
	if s.localHoverOK(od) {
		if a, b, ok := ed.WordAt(off); ok && b > a {
			name := string(od.doc.Buf.Slice(a, b, nil))
			rows, done, start := s.hoverLocals.get(ds.Gen)
			switch {
			case done:
				if line := s.localLine(rows, name); line != "" {
					ed.PrependHover(view.HoverInfo{Start: a, End: b, Lines: []view.HoverLine{{Text: line, Bold: true}}})
					return
				}
			case start:
				s.hoverReq = &hoverRequest{ed: ed, gen: ds.Gen, local: name, od: od, off: off, at: hoverTarget{start: a, end: b}}
				wake, gen := s.wake, ds.Gen
				go func() {
					var got []ide.CVarRow
					defer func() {
						if r := recover(); r != nil {
							got = nil
						}
						s.hoverLocals.put(gen, got)
						wake()
					}()
					snap := d.Fetch(context.Background(), ide.Request{Want: ide.WantRegs | ide.WantLocals})
					got = snap.Locals
				}()
				return
			default:
				s.hoverReq = &hoverRequest{ed: ed, gen: ds.Gen, local: name, od: od, off: off, at: hoverTarget{start: a, end: b}}
				return
			}
		}
	}
	s.debugHoverAddr(od, ed, off)
}

// debugHoverAddr is the hover of a symbol or address: its bytes in memory.
func (s *state) debugHoverAddr(od *openDoc, ed *view.Editor, off int) {
	ds := s.dbgStatus
	d := s.ctl.Debug()
	if d == nil {
		return
	}
	at := s.addrAt(od, ed, off)
	if !at.ok {
		return
	}
	if s.driveCodeDoc(od) && d.TargetUnit() == 0 {
		// The address is the drive's: the computer's memory there is
		// something else, so no value is read (B-N11).
		ed.PrependHover(view.HoverInfo{Start: at.start, End: at.end, Lines: []view.HoverLine{{
			Text: s.tr.TF("dbg_hover_drive_code", map[string]any{"Addr": fmt.Sprintf("%04X", at.addr)})}}})
		return
	}
	data, start := s.hoverVals.get(ds.Gen, at.addr)
	switch {
	case data != nil:
		s.showValue(ed, at, data)
	case start:
		s.hoverReq = &hoverRequest{ed: ed, at: at, gen: ds.Gen}
		wake, gen, addr := s.wake, ds.Gen, at.addr
		go func() {
			defer func() {
				if r := recover(); r != nil {
					s.hoverVals.put(gen, addr, nil)
				}
				wake()
			}()
			b, _ := d.ReadBytes(addr, 2)
			s.hoverVals.put(gen, addr, b)
		}()
	default:
		s.hoverReq = &hoverRequest{ed: ed, at: at, gen: ds.Gen}
	}
}

// pollHover shows a hover that waited for its read. It runs every frame and
// looks at a cache only while a hover is waiting.
func (s *state) pollHover() {
	r := s.hoverReq
	if r == nil {
		return
	}
	if r.gen != s.dbgStatus.Gen || !s.dbgStatus.Stopped() {
		s.hoverReq = nil
		return
	}
	if r.local != "" {
		rows, done := s.hoverLocals.peek(r.gen)
		if !done {
			return
		}
		s.hoverReq = nil
		if line := s.localLine(rows, r.local); line != "" {
			r.ed.PrependHover(view.HoverInfo{Start: r.at.start, End: r.at.end, Lines: []view.HoverLine{{Text: line, Bold: true}}})
		} else {
			s.debugHoverAddr(r.od, r.ed, r.off)
		}
		return
	}
	if data, _ := s.hoverVals.peek(r.gen, r.at.addr); data != nil {
		s.hoverReq = nil
		s.showValue(r.ed, r.at, data)
	}
}

// peek is get without starting a read.
func (c *stopValues) peek(gen uint64, addr uint16) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen != gen {
		return nil, false
	}
	v, ok := c.vals[addr]
	return v, ok
}

// valueLine is the text of the hover for the bytes read at an address; ""
// when the read failed.
func (s *state) valueLine(at hoverTarget, data []byte) string {
	if len(data) == 0 {
		return ""
	}
	where := fmt.Sprintf("$%04X", at.addr)
	if at.name != "" {
		where = at.name + " (" + where + ")"
	}
	args := map[string]any{"Where": where, "Byte": fmt.Sprintf("%02X", data[0]), "ByteDec": data[0]}
	if len(data) < 2 {
		return s.tr.TF("dbg_hover_byte", args)
	}
	w := uint16(data[0]) | uint16(data[1])<<8
	args["Word"], args["WordDec"] = fmt.Sprintf("%04X", w), w
	return s.tr.TF("dbg_hover_value", args)
}

func (s *state) showValue(ed *view.Editor, at hoverTarget, data []byte) {
	if line := s.valueLine(at, data); line != "" {
		ed.PrependHover(view.HoverInfo{Start: at.start, End: at.end, Lines: []view.HoverLine{{Text: line, Bold: true}}})
	}
}

// ---- the registers at the stop line ----

// registersNote is the short text after the stop line.
func registersNote(snap *ide.Snapshot) string {
	r := snap.Regs
	return fmt.Sprintf("A=$%02X X=$%02X Y=$%02X SP=$%02X %s", r.A, r.X, r.Y, r.SP, r.FlagString())
}

// setExecNote shows the registers of a stop after its line.
func (s *state) setExecNote(snap *ide.Snapshot) {
	if s.execDoc != nil {
		s.execDoc.ed.ExecNote = registersNote(snap)
	}
}

// driveCodeDoc says the document is drive code of the project (its labels
// are addresses in the drive's memory).
func (s *state) driveCodeDoc(od *openDoc) bool {
	rel := s.relPath(od)
	return rel != "" && s.ws.Project != nil && s.ws.Project.IsDriveCode(rel)
}
