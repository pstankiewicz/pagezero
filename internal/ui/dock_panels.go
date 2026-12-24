package ui

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
)

// dockTabNames returns the translated titles of the tabs, in tab order.
func (s *state) dockTabNames() []string {
	out := make([]string, numTabs)
	for t := range numTabs {
		out[t] = s.panelName(t)
	}
	return out
}

func (s *state) selectTab(t dockTab) {
	if !s.tabAvailable(t) {
		t = tabStack
	}
	if isVarTab(t) {
		s.varScope = t
	}
	s.dbg.tab = t
	s.dbg.moreOpen = false
	s.refreshDebug()
}

// tabAvailable reports whether the project's machine has what a tab shows:
// the C64 screen, the SID and the VIC-II graphics modes are the C64's.
func (s *state) tabAvailable(t dockTab) bool {
	switch t {
	case tabScreen, tabSID, tabGfx:
		return s.machineProfile().IsC64()
	case tabVIC:
		return ide.HasVICII(s.machineProfile())
	case tabRegs:
		return s.regsNarrow() // else the registers are a column of the other panels
	}
	return true
}

// dbgMessage is the text at the bottom of the dock when no prompt is open.
func (s *state) dbgMessage() string {
	if s.dbg.idle {
		return s.tutKeys(s.tr.T("dbg_idle"))
	}
	if s.dbg.retained {
		return s.tr.T("dbg_retained")
	}
	if s.dbg.note != "" {
		return s.dbg.note
	}
	if s.dbgStatus.Err != "" {
		return s.dbgErrSentence(s.dbgStatus)
	}
	if e := &s.dbg.me; e.msg != "" && time.Since(e.msgAt) < memMsgFor {
		return s.dbg.me.msg
	}
	return s.measureText(s.dbgStatus, true)
}

// request says what the visible panels need at a stop.
func (s *state) request() ide.Request {
	d := s.dbg
	if !s.tabAvailable(d.tab) {
		d.tab = tabStack // the tab of a C64 session, now on another machine
	}
	r := ide.Request{Want: ide.WantRegs | ide.WantPoints}
	if s.ctl.Watches.Len() > 0 || d.tab == tabWatch {
		r.Want |= ide.WantWatch
	}
	s.requestHeatGfx(&r)
	switch d.tab {
	case tabStack:
		r.Want |= ide.WantStack
	case tabDisasm:
		r.Want |= ide.WantDisasm
		r.DisasmRows = d.rows()
		r.DisasmAt, r.DisasmFrom = d.disAt, d.disAddr
	case tabMemory:
		r.Want |= ide.WantMemory
		r.MemAddr, r.MemLen = d.memAddr, d.memPageBytes()
	case tabIO:
		r.Want |= ide.WantIO
	case tabScreen:
		r.Want |= ide.WantScreen
	case tabVars:
		r.Want |= ide.WantVars
	case tabLocals:
		r.Want |= ide.WantLocals
	case tabVariables:
		r.Want |= ide.WantLocals | ide.WantVars
	case tabSID:
		r.Want |= ide.WantSID
		r.SIDChips = s.musicChips()
	case tabHistory:
		// Read once per stop, and only while this tab is shown.
		r.Want |= ide.WantHistory
		if dbg := s.ctl.Debug(); dbg != nil {
			r.HistoryLen = dbg.HistoryLength()
		}
	}
	s.inlinePlan(&r)
	return r
}

// refreshDebug reads what the visible panels show, once, in the background.
// It does nothing while the program runs or the dock is hidden.
func (s *state) refreshDebug() {
	d := s.dbg
	dbg := s.ctl.Debug()
	if d == nil || dbg == nil || d.hidden || !dbg.Status().Stopped() {
		return
	}
	if d.busy {
		d.again = true
		return
	}
	d.busy, d.again = true, false
	req := s.request()
	wake := s.wake
	go func() {
		var snap ide.Snapshot
		defer func() {
			if r := recover(); r != nil {
				snap = ide.Snapshot{}
			}
			d.deliver(snap)
			wake()
		}()
		snap = dbg.Fetch(context.Background(), req)
	}()
}

// layoutTab draws the active tab in r (the painter's origin is r's top left).
func (s *state) layoutTab(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	if d.me.on && (d.tab != tabMemory || !s.dbgStatus.Stopped()) {
		// The memory is not shown, or the program runs again: no editing.
		if d.tab == tabMemory {
			d.note = s.memEditBlock()
		}
		s.memLeave()
	}
	if d.retained && panelGroup[d.tab] != grpProfiling {
		s.emptyNoSession(pp, r)
		return
	}
	// The profiler tabs work while the program runs.
	switch d.tab {
	case tabProfile:
		s.layoutProfile(pp, r)
		return
	case tabTimeline:
		s.layoutTimeline(pp, r)
		return
	case tabSnapshots:
		s.layoutSnapshots(pp, r)
		return
	case tabCoverage:
		s.layoutCoverage(pp, r)
		return
	case tabVIC:
		s.layoutVIC(pp, r)
		return
	case tabRewind:
		s.layoutRewind(pp, r)
		return
	}
	if d.tab == tabPoints && s.pointsEmpty() {
		s.emptyPoints(pp, r) // the same while the program runs
		return
	}
	if !s.dbgStatus.Stopped() && !(d.have && d.liveSnap && s.liveTab()) {
		s.emptyRunning(pp, r)
		return
	}
	if !d.have {
		return
	}
	snap := &d.snap
	if msg, bad := tabError(snap, d.tab); bad {
		key := tabErrKey(snap, d.tab)
		line := s.tr.TF("dbg_read_error", map[string]any{"Err": s.toolErrSentence(key, msg)})
		pp.text(0, 0, r.Dx(), line, tok().Error)
		s.errTip(pp, image.Rect(0, 0, r.Dx(), d.rowH), line, s.toolErrTip(key, msg))
		return
	}
	switch d.tab {
	case tabRegs:
		s.layoutRegisters(pp, r, false)
	case tabStack:
		s.layoutStack(pp, r, snap)
	case tabDisasm:
		s.layoutDisasm(pp, r, snap)
	case tabMemory:
		s.layoutMemory(pp, r, snap)
	case tabIO:
		s.layoutIO(pp, r, snap)
	case tabScreen:
		s.layoutScreen(pp, r, snap)
	case tabVars:
		s.layoutVars(pp, r, snap)
	case tabPoints:
		s.layoutPoints(pp, r, snap)
	case tabHistory:
		s.layoutHistory(pp, r, snap)
	case tabSID:
		s.layoutSIDTab(pp, r, snap)
	case tabWatch:
		s.layoutWatch(pp, r, snap)
	case tabLocals:
		s.layoutLocals(pp, r, snap)
	case tabVariables:
		s.layoutVariables(pp, r, snap)
	case tabHeat:
		s.layoutHeat(pp, r, snap)
	case tabGfx:
		s.layoutGfx(pp, r, snap)
	}
}

func tabError(snap *ide.Snapshot, t dockTab) (string, bool) {
	w := tabWant(t)
	if w == 0 {
		return "", false
	}
	m, ok := snap.Errs[w]
	return m, ok
}

// tabErrKey is the key of the sentence of a tab's read error (ide.ErrKey).
func tabErrKey(snap *ide.Snapshot, t dockTab) string {
	if w := tabWant(t); w != 0 {
		return snap.ErrKeys[w]
	}
	return ""
}

// tabWant is what a tab reads that can fail, or 0.
func tabWant(t dockTab) ide.Want {
	return map[dockTab]ide.Want{
		tabStack: ide.WantStack, tabDisasm: ide.WantDisasm, tabMemory: ide.WantMemory,
		tabIO: ide.WantIO, tabScreen: ide.WantScreen, tabVars: ide.WantVars, tabSID: ide.WantSID,
		tabGfx: ide.WantMemGfx, tabLocals: ide.WantLocals,
	}[t]
}

// ---- registers ----

var flagBits = [8]struct {
	ch   byte
	mask uint8
}{{'N', 0x80}, {'V', 0x40}, {'-', 0x20}, {'B', 0x10}, {'D', 0x08}, {'I', 0x04}, {'Z', 0x02}, {'C', 0x01}}

func (d *debugUI) snapStop() *debugger.Stop { return d.snap.Stop }

// editRegister opens the prompt for a register.
func (s *state) editRegister(name string, max int, cur string) {
	initial := cur
	if i := strings.IndexByte(initial, ' '); i > 0 {
		initial = initial[:i]
	}
	s.dbg.ask(s.tr.TF("dbg_prompt_reg", map[string]any{"Name": name}), initial, func(text string) {
		dbg := s.ctl.Debug()
		if dbg == nil {
			return
		}
		v, err := ide.ParseAddr(dbg.Info(), text)
		if err != nil || int(v) > max {
			s.dbg.note = s.tr.TF("dbg_err_value", map[string]any{"Text": strings.TrimSpace(text)})
			return
		}
		s.dbg.note = ""
		dbg.SetRegister(name, v)
	})
}

// ---- call stack ----

func (s *state) layoutStack(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	if len(snap.Stack) == 0 {
		s.layoutEmpty(pp, r, icons.Layers, s.tr.T("dbg_stack_empty"), emptyBtn{})
		return
	}
	d.freshStop(tabStack, snap)
	top := min(d.top[tabStack], max(len(snap.Stack)-d.rows(), 0))
	d.top[tabStack] = top
	for i := 0; i < d.rows() && top+i < len(snap.Stack); i++ {
		row := snap.Stack[top+i]
		f := row.Frame
		var act func()
		if f.HasLine {
			file, line := f.File, f.Line
			act = func() { s.showSource(file, line) }
		} else {
			pc := f.PC
			act = func() { s.gotoDisasm(pc) }
		}
		pp.listRow(top+i, len(snap.Stack), image.Rect(0, i*d.rowH, r.Dx(), (i+1)*d.rowH), act)
		txt := fmt.Sprintf("#%-2d $%04X", top+i, f.PC)
		pp.cols(0, i, 0, txt, tok().Text)
		name := row.Label
		pp.cols(0, i, 12, name, tok().Symbol)
		loc := ""
		if f.HasLine {
			loc = f.File + ":" + strconv.Itoa(f.Line)
		}
		pp.cols(0, i, 12+len(name)+2, loc, tok().TextSecondary)
		measure := s.tr.T("dbg_btn_measure")
		mw := s.dockBtnW(pp, measure) + d.cw/2
		// One click measures the routine of the frame (a later zone wins).
		addr := f.PC
		if f.HasEntry {
			addr = f.Entry
		}
		hasEntry := f.HasEntry
		s.drawDockBtn(pp, image.Pt(r.Dx()-mw, i*d.rowH), dockBtn{label: measure, enabled: true, act: func() { s.measureFrame(addr, hasEntry) }})
	}
}

// measureFrame measures the routine of a call-stack row. A frame whose entry
// is known is measured from there; otherwise the routine that holds its
// address.
func (s *state) measureFrame(addr uint16, hasEntry bool) {
	d := s.ctl.Debug()
	if d == nil {
		return
	}
	t, ok := ide.TargetAt(d.Info(), addr)
	if hasEntry && (!ok || t.Entry != addr) {
		// A routine the symbols do not know: measure from its entry, size unknown.
		t, ok = ide.MeasureTarget{Name: "$" + hex4(addr), Entry: addr}, true
	}
	if !ok {
		s.status = s.tr.T("status_measure_no_target")
		return
	}
	s.startMeasure(t)
}

// gotoDisasm shows the disassembly tab. It follows PC; an address of another
// place is shown in the memory tab.
func (s *state) gotoDisasm(addr uint16) {
	s.dbg.memAddr = addr
	s.dbg.tab = tabMemory
	s.refreshDebug()
}

// ---- disassembly ----

func (s *state) layoutDisasm(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	n := min(len(snap.Disasm), d.rows())
	d.freshStop(tabDisasm, snap)
	d.clampSel(tabDisasm, n)
	for i, in := range snap.Disasm {
		if i >= d.rows() {
			break
		}
		y := i * d.rowH
		line := image.Rect(0, y, r.Dx(), y+d.rowH)
		var act func()
		if in.HasLine {
			file, ln := in.File, in.Line
			act = func() { s.showSource(file, ln) }
		} else {
			addr := in.Addr
			act = func() { s.gotoDisasm(addr) }
		}
		pp.listRow(i, n, line, act)
		if in.Current {
			// The PC row has a fill and a bar of its own, so it never looks
			// like the keyboard row (Selection). When both are the same row
			// the selection fill stays and the bar tells it is the PC.
			if d.sel[tabDisasm] != i+1 {
				pp.fill(line, tok().PCRow)
				pp.litPC = line
			}
			pp.fill(image.Rect(0, y, max(pp.gtx.Dp(2), 2), y+d.rowH), tok().Changed)
			semOnly(pp.gtx, line.Add(pp.org), sem{label: s.tr.T("a11y_disasm_pc")})
			pp.cols(0, i, 0, ">", tok().Changed)
		}
		c := tok().Text
		if in.Data {
			c = tok().TextSecondary
		}
		pp.cols(0, i, 2, fmt.Sprintf("$%04X", in.Addr), tok().TextSecondary)
		markAddr := in.Addr
		pp.zone(image.Rect(2*d.cw, y, 8*d.cw, y+d.rowH), func() { s.askMark(markAddr) })
		var b strings.Builder
		for k := 0; k < in.Size && k < len(in.Bytes); k++ {
			fmt.Fprintf(&b, "%02X ", in.Bytes[k])
		}
		pp.cols(0, i, 9, b.String(), tok().TextSecondary)
		label := ""
		if in.Label != "" {
			label = in.Label + ":"
		}
		pp.cols(0, i, 19, label, tok().Symbol)
		col := 19 + max(len(label), 0) + 1
		pp.cols(0, i, col, in.Text, c)
		if in.HasLine {
			loc := in.File + ":" + strconv.Itoa(in.Line)
			if t := s.sourceText(in.File, in.Line); t != "" {
				loc += "  " + t
			}
			pp.cols(0, i, col+24, loc, tok().TextSecondary)
			file, line := in.File, in.Line
			pp.zone(image.Rect(9*d.cw, y, r.Dx(), y+d.rowH), func() { s.showSource(file, line) })
		}
	}
}

// ---- memory ----

func (s *state) layoutMemory(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	m := snap.Mem
	if len(m.Data) == 0 {
		return
	}
	ro := s.memEditBlock() != ""
	s.memEditEvents(pp, r)
	s.layoutMemHeader(pp, r)
	for row := 0; row < d.memRows() && row*16 < len(m.Data); row++ {
		base := m.Addr + uint16(row*16)
		pp.cols(0, row+memHeaderRows, 0, fmt.Sprintf("$%04X", base), tok().Symbol)
		if row == 0 {
			// The address column of the first row goes to the address field.
			pp.zone(image.Rect(0, memHeaderRows*d.rowH, 6*d.cw, (memHeaderRows+1)*d.rowH), func() { s.askMemAddr() })
		}
		s.layoutMemRow(pp, snap, row, ro)
	}
}

// plain keeps what the mono font draws: printable ASCII; the rest is a dot.
func plain(r rune) rune {
	if r >= 0x20 && r < 0x7f {
		return r
	}
	return '.'
}

// askMemByte opens the prompt to change the bytes from addr on.
func (s *state) askMemByte(addr uint16, m ide.MemSnap) {
	i := int(addr - m.Addr)
	initial := ""
	if i >= 0 && i < len(m.Data) {
		initial = fmt.Sprintf("%02X", m.Data[i])
	}
	s.dbg.ask(s.tr.TF("dbg_prompt_byte", map[string]any{"Addr": fmt.Sprintf("%04X", addr)}), initial, func(text string) {
		dbg := s.ctl.Debug()
		if dbg == nil {
			return
		}
		var data []byte
		for _, f := range strings.Fields(text) {
			v, err := strconv.ParseUint(strings.TrimPrefix(f, "$"), 16, 8)
			if err != nil {
				s.dbg.note = s.tr.TF("dbg_err_value", map[string]any{"Text": f})
				return
			}
			data = append(data, byte(v))
		}
		if len(data) == 0 || int(addr)+len(data) > 0x10000 {
			return
		}
		s.dbg.note = ""
		s.memPut(addr, data)
	})
}

// debugInfo is the debug information of the running session, or nil.
func (s *state) debugInfo() *debuginfo.Info {
	if d := s.ctl.Debug(); d != nil {
		return d.Info()
	}
	return nil
}
