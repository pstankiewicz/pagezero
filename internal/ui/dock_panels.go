package ui

import (
	"context"
	"fmt"
	"image"
	"strconv"
	"strings"

	"pagezero/internal/c64/petscii"
	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide"
)

// dockTabNames returns the translated titles of the tabs, in tab order.
func (s *state) dockTabNames() []string {
	return []string{
		s.tr.T("dbg_tab_stack"), s.tr.T("dbg_tab_disasm"), s.tr.T("dbg_tab_memory"), s.tr.T("dbg_tab_io"),
		s.tr.T("dbg_tab_screen"), s.tr.T("dbg_tab_vars"), s.tr.T("dbg_tab_points"), s.tr.T("dbg_tab_history"),
		s.tr.T("dbg_tab_profile"), s.tr.T("dbg_tab_timeline"), s.tr.T("dbg_tab_sid"), s.tr.T("dbg_tab_snapshots"),
		s.tr.T("dbg_tab_watch"), s.tr.T("dbg_tab_locals"), s.tr.T("dbg_tab_heat"), s.tr.T("dbg_tab_gfx"), s.tr.T("dbg_tab_coverage"), s.tr.T("dbg_tab_vic"), s.tr.T("dbg_tab_rewind"),
	}
}

func (s *state) selectTab(t dockTab) {
	if !s.tabAvailable(t) {
		t = tabStack
	}
	s.dbg.tab = t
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
	}
	return true
}

// dbgMessage is the text at the bottom of the dock when no prompt is open.
func (s *state) dbgMessage() string {
	if s.dbg.retained {
		return s.tr.T("dbg_retained")
	}
	if s.dbg.note != "" {
		return s.dbg.note
	}
	if s.dbgStatus.Err != "" {
		return s.dbgStatus.Err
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
		r.DisasmRows = dockRows
		r.DisasmAt, r.DisasmFrom = d.disAt, d.disAddr
	case tabMemory:
		r.Want |= ide.WantMemory
		r.MemAddr, r.MemLen = d.memAddr, dockRows*16
	case tabIO:
		r.Want |= ide.WantIO
	case tabScreen:
		r.Want |= ide.WantScreen
	case tabVars:
		r.Want |= ide.WantVars
	case tabLocals:
		r.Want |= ide.WantLocals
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
	case tabRewind:
		s.layoutRewind(pp, r)
		return
	}
	if !s.dbgStatus.Stopped() && !(d.have && d.liveSnap && s.liveTab()) {
		pp.text(0, 0, r.Dx(), s.tr.T("dbg_running"), tok().TextSecondary)
		return
	}
	if !d.have {
		return
	}
	snap := &d.snap
	if msg, bad := tabError(snap, d.tab); bad {
		pp.text(0, 0, r.Dx(), s.tr.TF("dbg_read_error", map[string]any{"Err": msg}), tok().Error)
		return
	}
	switch d.tab {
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
	case tabHeat:
		s.layoutHeat(pp, r, snap)
	case tabGfx:
		s.layoutGfx(pp, r, snap)
	}
}

func tabError(snap *ide.Snapshot, t dockTab) (string, bool) {
	w := map[dockTab]ide.Want{
		tabStack: ide.WantStack, tabDisasm: ide.WantDisasm, tabMemory: ide.WantMemory,
		tabIO: ide.WantIO, tabScreen: ide.WantScreen, tabVars: ide.WantVars, tabSID: ide.WantSID,
		tabGfx: ide.WantMemGfx, tabLocals: ide.WantLocals,
	}[t]
	if w == 0 {
		return "", false
	}
	m, ok := snap.Errs[w]
	return m, ok
}

// ---- registers ----

var flagBits = [8]struct {
	ch   byte
	mask uint8
}{{'N', 0x80}, {'V', 0x40}, {'-', 0x20}, {'B', 0x10}, {'D', 0x08}, {'I', 0x04}, {'Z', 0x02}, {'C', 0x01}}

func (s *state) layoutRegisters(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	pad := 8
	s.layoutRegsTitle(pp, pad)
	if !s.dbgStatus.Stopped() || !d.have {
		return
	}
	if d.snap.DriveUnit != 0 {
		s.layoutDriveRegisters(pp, pad)
		return
	}
	regs, ch := d.snap.Regs, d.snap.Change
	type reg struct {
		name    string
		val     string
		changed bool
		max     int
	}
	rows := []reg{
		{"PC", fmt.Sprintf("$%04X", regs.PC), ch.PC, 0xFFFF},
		{"A", fmt.Sprintf("$%02X  %3d", regs.A, regs.A), ch.A, 0xFF},
		{"X", fmt.Sprintf("$%02X  %3d", regs.X, regs.X), ch.X, 0xFF},
		{"Y", fmt.Sprintf("$%02X  %3d", regs.Y, regs.Y), ch.Y, 0xFF},
		{"SP", fmt.Sprintf("$%02X  %3d", regs.SP, regs.SP), ch.SP, 0xFF},
	}
	if regs.Has45GS02 {
		// The 45GS02: Z, the base page B and the 16-bit stack pointer.
		sp := uint16(regs.SPH)<<8 | uint16(regs.SP)
		rows[4] = reg{"SP", fmt.Sprintf("$%04X", sp), ch.SP, 0xFFFF}
		rows = append(rows,
			reg{"Z", fmt.Sprintf("$%02X  %3d", regs.Z, regs.Z), ch.Z, 0xFF},
			reg{"B", fmt.Sprintf("$%02X", regs.B), ch.B, 0xFF})
	}
	for i, rg := range rows {
		row := i + 1
		c := tok().Text
		if rg.changed {
			c = tok().Changed
		}
		pp.cols(pad, row, 0, rg.name, tok().TextSecondary)
		pp.cols(pad, row, 3, rg.val, c)
		rr := image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH)
		name, mx := rg.name, rg.max
		cur := rg.val
		pp.zone(rr, func() { s.editRegister(name, mx, cur) })
	}
	// Flags NV-BDIZC: a click flips the flag.
	row := len(rows) + 1
	pp.cols(pad, row, 0, "P", tok().TextSecondary)
	for i, f := range flagBits {
		if regs.Has45GS02 && f.ch == '-' {
			f.ch = 'E' // the 45GS02's 8-bit stack flag
		}
		c := tok().TextSecondary
		set := regs.P&f.mask != 0
		if set {
			c = tok().Text
		}
		if ch.Flags&f.mask != 0 {
			c = tok().Changed
		}
		ch1 := string(f.ch)
		if !set && f.ch != '-' {
			ch1 = strings.ToLower(ch1)
		}
		pp.cols(pad, row, 3+i*2, ch1, c)
		if f.ch != '-' {
			x0 := pad + (3+i*2)*d.cw
			mask, p := f.mask, regs.P
			pp.zone(image.Rect(x0, row*d.rowH, x0+2*d.cw, (row+1)*d.rowH), func() {
				if dbg := s.ctl.Debug(); dbg != nil {
					dbg.SetRegister("P", uint16(p^mask))
				}
			})
		}
	}
	pp.cols(pad, row, 20, fmt.Sprintf("$%02X", regs.P), tok().TextSecondary)
	row++
	if !regs.Has45GS02 {
		pp.cols(pad, row, 0, "01", tok().TextSecondary)
		pp.cols(pad, row, 3, fmt.Sprintf("$%02X", regs.Port1), tok().Text)
	}
	if regs.HasRaster {
		pp.cols(pad, row, 10, s.tr.TF("dbg_raster", map[string]any{"Line": regs.Raster, "Cycle": regs.Cycle}), tok().TextSecondary)
	}
	if st := d.snapStop(); st != nil {
		row++
		pp.cols(pad, row, 0, s.stopText(st), tok().TextSecondary)
		s.layoutStopwatch(pp, r, pad, row+1, st)
	}
}

// layoutStopwatch draws the cycles since the previous stop in raster lines
// and frames, and the button that resets the stopwatch.
func (s *state) layoutStopwatch(pp *dockPainter, r image.Rectangle, pad, row int, st *debugger.Stop) {
	d := s.dbg
	if !st.HasCycles {
		pp.cols(pad, row, 0, s.tr.T("dbg_stopwatch_none"), tok().TextSecondary)
		return
	}
	if c, ok := s.dbgStatus.StopCost(); ok {
		pp.cols(pad, row, 0, s.tr.TF("dbg_stopwatch_cycles", costData(c)), tok().Text)
		pp.cols(pad, row+1, 0, s.tr.TF("dbg_stopwatch_lines", costData(c)), tok().TextSecondary)
	} else {
		pp.cols(pad, row, 0, s.tr.TF("dbg_stopwatch_total", map[string]any{"Cycles": st.Cycles}), tok().TextSecondary)
	}
	reset := s.tr.T("dbg_btn_reset")
	x := r.Dx() - pad - (len([]rune(reset)))*d.cw
	pp.cols(0, row+1, (x)/d.cw, reset, tok().Accent)
	pp.zone(image.Rect(x, (row+1)*d.rowH, x+len([]rune(reset))*d.cw, (row+2)*d.rowH), func() {
		if dbg := s.ctl.Debug(); dbg != nil {
			dbg.ResetStopwatch()
		}
	})
}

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
		pp.cols(0, 0, 0, s.tr.T("dbg_stack_empty"), tok().TextSecondary)
		return
	}
	top := min(d.top[tabStack], max(len(snap.Stack)-dockRows, 0))
	d.top[tabStack] = top
	for i := 0; i < dockRows && top+i < len(snap.Stack); i++ {
		row := snap.Stack[top+i]
		f := row.Frame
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
		mw := (len([]rune(measure)) + 1) * d.cw
		if f.HasLine {
			file, line := f.File, f.Line
			pp.zone(image.Rect(0, i*d.rowH, r.Dx(), (i+1)*d.rowH), func() { s.showSource(file, line) })
		} else {
			pc := f.PC
			pp.zone(image.Rect(0, i*d.rowH, r.Dx(), (i+1)*d.rowH), func() { s.gotoDisasm(pc) })
		}
		// One click measures the routine of the frame (a later zone wins).
		addr := f.PC
		if f.HasEntry {
			addr = f.Entry
		}
		pp.cols(0, i, (r.Dx()-mw)/d.cw, measure, tok().Accent)
		pp.zone(image.Rect(r.Dx()-mw, i*d.rowH, r.Dx(), (i+1)*d.rowH), func() { s.measureFrame(addr, f.HasEntry) })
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
	for i, in := range snap.Disasm {
		if i >= dockRows {
			break
		}
		y := i * d.rowH
		if in.Current {
			pp.fill(image.Rect(0, y, r.Dx(), y+d.rowH), tok().Selection)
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
	// The buttons at the top right.
	pc, gotoLbl := s.tr.T("dbg_btn_pc"), s.tr.T("dbg_btn_goto")
	x := r.Dx() - (len([]rune(pc))+len([]rune(gotoLbl))+4)*d.cw
	pp.fill(image.Rect(x-d.cw, 0, r.Dx(), d.rowH), tok().Base)
	pp.cols(0, 0, x/d.cw, gotoLbl, tok().Accent)
	pp.zone(image.Rect(x, 0, x+len([]rune(gotoLbl))*d.cw, d.rowH), func() { s.askDisasmAddr() })
	x += (len([]rune(gotoLbl)) + 2) * d.cw
	pp.cols(0, 0, x/d.cw, pc, tok().Accent)
	pp.zone(image.Rect(x, 0, x+len([]rune(pc))*d.cw, d.rowH), func() { d.disAt = false; s.refreshDebug() })
}

// ---- memory ----

func (s *state) layoutMemory(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	m := snap.Mem
	if len(m.Data) == 0 {
		return
	}
	for row := 0; row < dockRows && row*16 < len(m.Data); row++ {
		base := m.Addr + uint16(row*16)
		y := row * d.rowH
		hdr := fmt.Sprintf("$%04X", base)
		pp.cols(0, row, 0, hdr, tok().Symbol)
		if row == 0 {
			// The address column opens the address prompt.
			pp.zone(image.Rect(0, y, 6*d.cw, y+d.rowH), func() { s.askMemAddr() })
		}
		for k := 0; k < 16 && row*16+k < len(m.Data); k++ {
			i := row*16 + k
			c := tok().Text
			if i < len(m.Changed) && m.Changed[i] {
				c = tok().Changed
			}
			x := 7*d.cw + k*3*d.cw + (k/8)*d.cw
			pp.text(x, y, 3*d.cw, fmt.Sprintf("%02X", m.Data[i]), c)
			addr := m.Addr + uint16(i)
			pp.zone(image.Rect(x, y, x+3*d.cw, y+d.rowH), func() { s.askMemByte(addr, snap.Mem) })
		}
		// PETSCII and screen codes as plain characters.
		x := 7*d.cw + 16*3*d.cw + d.cw + d.cw
		var pe, sc strings.Builder
		for k := 0; k < 16 && row*16+k < len(m.Data); k++ {
			b := m.Data[row*16+k]
			pe.WriteRune(plain(petscii.Rune(b, false)))
			r2, _ := petscii.ScreenCode(b, false)
			sc.WriteRune(plain(r2))
		}
		pp.text(x, y, 17*d.cw, pe.String(), tok().TextSecondary)
		pp.text(x+17*d.cw, y, 17*d.cw, sc.String(), tok().TextSecondary)
	}
}

// plain keeps what the mono font draws: printable ASCII; the rest is a dot.
func plain(r rune) rune {
	if r >= 0x20 && r < 0x7f {
		return r
	}
	return '.'
}

func (s *state) askMemAddr() {
	s.dbg.ask(s.tr.T("dbg_prompt_addr"), fmt.Sprintf("$%04X", s.dbg.memAddr), func(text string) {
		v, err := ide.ParseAddr(s.debugInfo(), text)
		if err != nil {
			s.dbg.note = s.tr.TF("dbg_err_value", map[string]any{"Text": strings.TrimSpace(text)})
			return
		}
		s.dbg.note = ""
		s.dbg.memAddr, s.dbg.memMoved = v, true
	})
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
		dbg.WriteMemory(addr, data)
	})
}

// debugInfo is the debug information of the running session, or nil.
func (s *state) debugInfo() *debuginfo.Info {
	if d := s.ctl.Debug(); d != nil {
		return d.Info()
	}
	return nil
}
