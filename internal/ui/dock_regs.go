package ui

import (
	"image"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The registers as cards: a header naming the CPU ("Computer — 6510 CPU",
// "Drive 8 — 1541 CPU"), the registers in hex and decimal, the flags as
// cells that are on or off, the raster position, and the stop with the
// stopwatch under them. A value that changed since the last stop has the
// theme's Changed colour on a tint of it. In a wide area the cards stand
// side by side, else under each other. The texts are made when a new
// snapshot arrives, not in every frame.

// regCell is one register of the card.
type regCell struct {
	name, hex, dec string
	changed        bool
	max            int
	label          string // what a screen reader says
}

// flagCell is one flag of the card.
type flagCell struct {
	ch      string
	mask    uint8
	on      bool
	changed bool
	unused  bool // bit 5 of the 6502 (always set)
}

// regCache holds the texts of the cards for one snapshot.
type regCache struct {
	valid   bool
	tr      *i18n.Localizer
	cells   [8]regCell
	n       int
	flags   [8]flagCell
	pHex    string
	raster  string
	drive   int
	editP   uint8
	stop    string
	swKey   swKey
	swTexts [2]string
}

// swKey is what the stopwatch texts depend on.
type swKey struct {
	cost   ide.Cost
	ok     bool
	cycles uint64
	has    bool
	set    bool
}

// hexBytes and decBytes are the texts of every byte value, made once.
var hexBytes, decBytes = func() (h, d [256]string) {
	const digits = "0123456789ABCDEF"
	for i := range h {
		h[i] = string([]byte{'$', digits[i>>4], digits[i&15]})
		d[i] = countTextAny(i)
	}
	return h, d
}()

func countTextAny(i int) string {
	if i < len(countTexts) {
		return countTexts[i]
	}
	b := []byte{byte('0' + i/100), byte('0' + i/10%10), byte('0' + i%10)}
	return string(b)
}

// invalidate drops the texts; the next frame makes them from the snapshot.
func (c *regCache) invalidate() { c.valid = false }

// regCacheFor returns the texts of the snapshot shown, made when needed.
func (s *state) regCacheFor() *regCache {
	d := s.dbg
	c := &d.regs
	if c.valid && c.tr == s.tr {
		return c
	}
	c.valid, c.tr = true, s.tr
	regs, ch := d.snap.Regs, d.snap.Change
	c.drive = d.snap.DriveUnit
	c.n = 0
	add := func(name, hex, dec string, changed bool, mx int) {
		c.cells[c.n] = regCell{name: name, hex: hex, dec: dec, changed: changed, max: mx, label: name + " " + hex}
		c.n++
	}
	b := func(name string, v uint8, changed bool) { add(name, hexBytes[v], decBytes[v], changed, 0xFF) }
	add("PC", "$"+hex4(regs.PC), itoa(int(regs.PC)), ch.PC, 0xFFFF)
	if regs.Has45GS02 && c.drive == 0 {
		sp := uint16(regs.SPH)<<8 | uint16(regs.SP)
		add("SP", "$"+hex4(sp), itoa(int(sp)), ch.SP, 0xFFFF)
	} else {
		b("SP", regs.SP, ch.SP)
	}
	b("A", regs.A, ch.A)
	b("X", regs.X, ch.X)
	b("Y", regs.Y, ch.Y)
	switch {
	case c.drive != 0:
	case regs.Has45GS02:
		b("Z", regs.Z, ch.Z)
		add("B", hexBytes[regs.B], decBytes[regs.B], ch.B, 0xFF)
	default:
		add("01", hexBytes[regs.Port1], decBytes[regs.Port1], false, -1) // shown, not edited here
	}
	for i, f := range flagBits {
		fc := flagCell{ch: string(f.ch), mask: f.mask, on: regs.P&f.mask != 0, changed: ch.Flags&f.mask != 0}
		if f.ch == '-' {
			if regs.Has45GS02 && c.drive == 0 {
				fc.ch = "E" // the 45GS02's 8-bit stack flag
			} else {
				fc.unused = true
			}
		}
		c.flags[i] = fc
	}
	c.pHex, c.editP = hexBytes[regs.P], regs.P
	c.raster = ""
	if regs.HasRaster && c.drive == 0 {
		c.raster = s.tr.TF("dbg_raster", map[string]any{"Line": regs.Raster, "Cycle": regs.Cycle})
	}
	c.stop = ""
	if st := d.snapStop(); st != nil {
		c.stop = s.stopText(st)
	}
	c.swKey = swKey{}
	return c
}

// regCardW is the width of a column of cards.
func (s *state) regCardW() int { return 32 * s.dbg.cw }

// regsColumnW is the width of the registers column for a dock width; 0 when
// the panel shown has no use for it, the dock is too narrow (the Registers
// panel of the CPU group shows them then) or the user collapsed it.
func (s *state) regsColumnW(width int) int {
	if !s.regsFit(width) || s.regsHidden() {
		return 0
	}
	return s.regCardW() + 2*s.dbg.pad()
}

// regsFit says whether the column has room next to the panel shown. The
// debugger's own views (the stack, the disassembly, the history, the
// watches, the variables) always have it when the dock is wide enough; the
// wide ones do not: the memory and the pictures need the width.
func (s *state) regsFit(width int) bool {
	d := s.dbg
	switch {
	case d.retained, d.tab == tabRegs, d.tab == tabHeat:
		return false // the heat map has no registers column: the map needs the width
	case d.tab == tabProfile, d.tab == tabTimeline, d.tab == tabSnapshots, d.tab == tabCoverage, d.tab == tabVIC, d.tab == tabRewind:
		return false // wide panels
	case width < regsMinCols*d.cw:
		return false
	case d.tab == tabGfx && width < 110*d.cw:
		return false // the pictures need the width
	}
	return true
}

// toggleRegsColumn collapses the registers column or brings it back; the
// session keeps the choice.
func (s *state) toggleRegsColumn() {
	if s.dbgStatus.Basic && !s.plainBasicDock {
		s.dockRegsBasic = !s.dockRegsBasic // BASIC has its own choice, off by default
		s.touch()
		return
	}
	// The choice belongs to the panel shown: the pictures may want the
	// width the stack does not.
	if s.dockRegsTab == nil {
		s.dockRegsTab = map[dockTab]bool{}
	}
	s.dockRegsTab[s.dbg.tab] = !s.regsHidden()
	s.touch()
}

// regsHidden says the registers column is collapsed: by the user, or because
// the session runs a BASIC program, whose PC is in the ROM interpreter and
// means nothing to a BASIC user (the strip brings the column back for the
// session).
func (s *state) regsHidden() bool {
	if s.dbgStatus.Basic && !s.plainBasicDock {
		return !s.dockRegsBasic
	}
	if s.dbg != nil {
		if hide, ok := s.dockRegsTab[s.dbg.tab]; ok {
			return hide
		}
	}
	return s.dockRegsHide
}

// regsStripDp is the width of the strip that brings a collapsed registers
// column back.
const regsStripDp = 16

func (d *debugUI) pad() int { return d.cw * 3 / 4 }

// layoutRegisters draws the register cards in r (the column, or the
// Registers panel). The column has a button that collapses it.
func (s *state) layoutRegisters(pp *dockPainter, r image.Rectangle, collapsible bool) {
	d := s.dbg
	gtx := pp.gtx
	pad := d.pad()
	y := gtx.Dp(3)
	s.layoutRegsTitle(pp, pad, y, r.Dx()-2*pad, collapsible)
	y += d.rowH + gtx.Dp(3)
	if !s.dbgStatus.Stopped() || !d.have {
		return
	}
	c := s.regCacheFor()
	colW := s.regCardW()
	gap := gtx.Dp(6)
	cols := 1
	if r.Dx() >= 3*colW+2*gap+2*pad {
		cols = 3
	} else if r.Dx() >= 2*colW+gap+2*pad {
		cols = 2
	}
	w := r.Dx() - 2*pad
	if cols > 1 {
		w = colW
	}
	x := pad
	y1 := s.regsCard(pp, c, x, y, w)
	x2, y2 := x, y1+gap/2
	if cols > 1 {
		x2, y2 = x+colW+gap, y
	}
	y2 = s.flagsCard(pp, c, x2, y2, w)
	if c.raster != "" {
		y2 = s.rasterCard(pp, c, x2, y2+gap/2, w)
	}
	x3, y3 := x2, y2+gap/2
	if cols > 2 {
		x3, y3 = x2+colW+gap, y
	}
	if c.stop != "" {
		pp.text(x3+gtx.Dp(2), y3, w, c.stop, tok().TextSecondary)
		s.layoutStopwatch(pp, x3+gtx.Dp(2), y3+d.rowH, w, c)
	}
	if c.drive != 0 {
		pp.text(x3+gtx.Dp(2), y3+3*d.rowH, w, s.tr.T("dbg_target_drive_ro"), tok().TextSecondary)
	}
}

// layoutRegsTitle names the CPU the registers show: "Registers", or with
// drive debugging "Computer — 6510 CPU" or "Drive 8 — 1541 CPU" in the
// colour of that CPU's arrow in the editor. The toolbar switches it.
func (s *state) layoutRegsTitle(pp *dockPainter, x, y, w int, collapsible bool) {
	d := s.dbg
	gtx := pp.gtx
	dbg := s.ctl.Debug()
	ic, col := icons.Cpu, tok().Accent
	var title string
	switch {
	case d.have && d.snap.DriveUnit != 0:
		ic, col = icons.HardDrive, tok().Editor.DriveArrow
		title = s.tr.TF("dbg_regs_drive", map[string]any{"Unit": d.snap.DriveUnit})
	case dbg != nil && dbg.DriveDebug():
		title = s.tr.T("dbg_regs_computer")
	default:
		title = s.tr.T("dbg_regs_title")
	}
	is := gtx.Dp(kit.SmallIc)
	cy := y + d.rowH/2
	o := pp.org
	icons.Draw(gtx.Ops, ic, image.Rect(x, cy-is/2, x+is, cy-is/2+is).Add(o), col)
	tx := x + is + gtx.Dp(6)
	if collapsible {
		// The button that collapses the column, at its right end.
		bx := x + w - is
		br := image.Rect(bx-gtx.Dp(2), y, bx+is+gtx.Dp(2), y+d.rowH)
		if d.mouse.In(br.Add(o)) {
			pp.fill(br, tok().Selection)
		}
		icons.Draw(gtx.Ops, icons.ChevronLeft, image.Rect(bx, cy-is/2, bx+is, cy-is/2+is).Add(o), tok().TextSecondary)
		pp.zoneS(br, s.toggleRegsColumn, btnSem(s.tr.T("dbg_regs_collapse")))
		w -= is + gtx.Dp(4)
	}
	s.drawText(gtx, image.Pt(tx, cy-s.textH(gtx, dockChromeSp)/2).Add(o), title, dockChromeSp, col, max(w-(tx-x), 1))
}

// regsCard draws the registers, two to a row, from (x, y) w pixels wide
// and returns the bottom of the card.
func (s *state) regsCard(pp *dockPainter, c *regCache, x, y, w int) int {
	d := s.dbg
	gtx := pp.gtx
	t := theme.Active()
	cp := gtx.Dp(3)
	rows := (c.n + 1) / 2
	card := image.Rect(x, y, x+w, y+rows*d.rowH+2*cp)
	kit.Card(gtx.Ops, gtx, card.Add(pp.org))
	gap := gtx.Dp(4)
	cellW := (w - 2*cp - gap) / 2
	edit := c.drive == 0
	for i := 0; i < c.n; i++ {
		rc := &c.cells[i]
		cx := x + cp + (i%2)*(cellW+gap)
		cy := y + cp + (i/2)*d.rowH
		cell := image.Rect(cx, cy, cx+cellW, cy+d.rowH)
		val, dec := t.Text, t.TextSecondary
		if rc.changed {
			kit.FillRRect(gtx.Ops, cell.Add(pp.org), gtx.Dp(theme.RadiusSmall), theme.ChangedTint(t))
			val, dec = t.Changed, t.Changed
		} else if edit && rc.max > 0 && d.mouse.In(cell.Add(pp.org)) {
			kit.FillRRect(gtx.Ops, cell.Add(pp.org), gtx.Dp(theme.RadiusSmall), t.Hover)
		}
		s.regFocusRing(pp, cell, i)
		tx := cx + gtx.Dp(4)
		pp.text(tx, cy, 3*d.cw, rc.name, t.TextSecondary)
		tx += 3 * d.cw
		pp.text(tx, cy, cellW-(tx-cx), rc.hex, val)
		tx += (len(rc.hex) + 1) * d.cw
		pp.text(tx, cy, max(cellW-(tx-cx), 0), rc.dec, dec)
		if edit && rc.max > 0 {
			pp.zoneK(cell, zReg, i, sem{role: roleButton, label: rc.label})
		} else {
			semOnly(gtx, cell.Add(pp.org), sem{label: rc.label})
		}
	}
	return card.Max.Y
}

// flagsCard draws P and the flags N V - B D I Z C as cells and returns the
// bottom of the card. A click on a flag of the computer's CPU flips it.
func (s *state) flagsCard(pp *dockPainter, c *regCache, x, y, w int) int {
	d := s.dbg
	gtx := pp.gtx
	t := theme.Active()
	cp := gtx.Dp(3)
	card := image.Rect(x, y, x+w, y+d.rowH+2*cp)
	kit.Card(gtx.Ops, gtx, card.Add(pp.org))
	cy := y + cp
	pp.text(x+cp+gtx.Dp(4), cy, 2*d.cw, "P", t.TextSecondary)
	pp.text(x+cp+gtx.Dp(4)+2*d.cw, cy, 4*d.cw, c.pHex, t.Text)
	fx := x + cp + gtx.Dp(4) + 6*d.cw + gtx.Dp(2)
	cellW := max((x+w-cp-fx)/8, 1)
	rad := gtx.Dp(theme.RadiusSmall)
	for i := range c.flags {
		f := &c.flags[i]
		r := image.Rect(fx+i*cellW, cy+1, fx+(i+1)*cellW-gtx.Dp(2), cy+d.rowH-1)
		ro := r.Add(pp.org)
		fg := t.TextSecondary
		switch {
		case f.unused:
			fg = t.TextDisabled
		case f.on:
			kit.FillRRect(gtx.Ops, ro, rad, t.AccentFill)
			fg = t.OnAccent
		case d.mouse.In(ro) && c.drive == 0:
			kit.FillRRect(gtx.Ops, ro, rad, t.Hover)
		}
		s.regFocusRing(pp, r, c.n+i)
		if f.changed && !f.unused {
			kit.Ring(gtx.Ops, ro, rad, float32(max(gtx.Dp(1.5), 1)), t.Changed)
			if !f.on {
				fg = t.Changed
			}
		}
		pp.text(r.Min.X+(r.Dx()-d.cw)/2, cy, d.cw+2, f.ch, fg)
		desc := sem{role: roleCheck, label: f.ch, selected: f.on}
		if !f.unused && c.drive == 0 {
			pp.zoneK(r, zFlag, int(f.mask), desc)
		} else {
			semOnly(gtx, ro, desc)
		}
	}
	return card.Max.Y
}

// rasterCard draws the raster line and cycle and returns the bottom.
func (s *state) rasterCard(pp *dockPainter, c *regCache, x, y, w int) int {
	d := s.dbg
	gtx := pp.gtx
	t := theme.Active()
	cp := gtx.Dp(3)
	card := image.Rect(x, y, x+w, y+d.rowH+2*cp)
	kit.Card(gtx.Ops, gtx, card.Add(pp.org))
	label := s.tr.T("dbg_raster_label")
	lw := s.monoW(gtx, label, pp.size) + d.cw
	pp.text(x+cp+gtx.Dp(4), y+cp, lw, label, t.TextSecondary)
	pp.text(x+cp+gtx.Dp(4)+lw, y+cp, max(w-2*cp-lw, 0), c.raster, t.Text)
	return card.Max.Y
}

// layoutStopwatch draws the cycles since the previous stop in raster lines
// and frames, and the button that resets the stopwatch.
func (s *state) layoutStopwatch(pp *dockPainter, x, y, w int, c *regCache) {
	d := s.dbg
	st := d.snapStop()
	if st == nil {
		return
	}
	if !st.HasCycles {
		return // no count at this stop: nothing to say
	}
	cost, ok := s.dbgStatus.StopCost()
	k := swKey{cost: cost, ok: ok, cycles: st.Cycles, has: st.HasCycles, set: true}
	if c.swKey != k {
		c.swKey = k
		switch {
		case ok:
			c.swTexts = [2]string{s.tr.TF("dbg_stopwatch_cycles", costData(cost)), s.tr.TF("dbg_stopwatch_lines", costData(cost))}
		default:
			c.swTexts = [2]string{s.tr.TF("dbg_stopwatch_total", map[string]any{"Cycles": st.Cycles}), ""}
		}
	}
	col := tok().Text
	if !ok {
		col = tok().TextSecondary
	}
	pp.text(x, y, w, c.swTexts[0], col)
	reset := s.tr.T("dbg_btn_reset")
	bw := s.dockBtnW(pp, reset)
	if c.swTexts[1] != "" {
		pp.text(x, y+d.rowH, max(w-bw-pp.gtx.Dp(4), 0), c.swTexts[1], tok().TextSecondary)
	}
	s.drawDockBtn(pp, image.Pt(x+w-bw, y+d.rowH), dockBtn{label: reset, enabled: true, act: s.resetStopwatch})
}

func (s *state) resetStopwatch() {
	if dbg := s.ctl.Debug(); dbg != nil {
		dbg.ResetStopwatch()
	}
}

// regFocusRing marks the item of the Registers panel the keyboard is on: the
// cells in order, then the eight flags.
func (s *state) regFocusRing(pp *dockPainter, r image.Rectangle, item int) {
	d := s.dbg
	if d.tab == tabRegs && d.sel[tabRegs] == item+1 {
		kit.Ring(pp.gtx.Ops, r.Add(pp.org), pp.gtx.Dp(theme.RadiusSmall), float32(max(pp.gtx.Dp(2), 2)), theme.Active().Focus)
	}
}

// regsKey is a key of the Registers panel: Up, Left, Down and Right move over
// the register cells and then the flags, Home and End jump, Enter edits the
// register or flips the flag. It says whether it took the key.
func (s *state) regsKey(n key.Name) bool {
	d := s.dbg
	c := &d.regs
	if !c.valid {
		return false
	}
	total := c.n + len(c.flags)
	sel := d.sel[tabRegs] - 1
	switch n {
	case key.NameUpArrow, key.NameLeftArrow:
		sel = max(sel-1, 0)
	case key.NameDownArrow, key.NameRightArrow:
		sel = min(sel+1, total-1)
	case key.NameHome:
		sel = 0
	case key.NameEnd:
		sel = total - 1
	case key.NameReturn, key.NameEnter, key.NameSpace:
		switch {
		case sel < 0:
		case sel < c.n:
			s.editRegisterAt(sel)
		case !c.flags[sel-c.n].unused:
			s.toggleFlag(c.flags[sel-c.n].mask)
		}
		return true
	default:
		return false
	}
	d.sel[tabRegs] = sel + 1
	return true
}

// editRegisterAt opens the prompt for the register of a card's cell.
func (s *state) editRegisterAt(i int) {
	c := &s.dbg.regs
	if s.regsRunning() {
		return
	}
	if !c.valid || i < 0 || i >= c.n || c.drive != 0 || c.cells[i].max <= 0 {
		return
	}
	rc := c.cells[i]
	s.editRegister(rc.name, rc.max, rc.hex)
}

// toggleFlag flips a flag of the computer's CPU.
func (s *state) toggleFlag(mask uint8) {
	c := &s.dbg.regs
	if s.regsRunning() {
		return
	}
	if !c.valid || c.drive != 0 {
		return
	}
	if dbg := s.ctl.Debug(); dbg != nil {
		// The next toggle before the new snapshot arrives builds on this
		// value, so two quick toggles flip the flag twice.
		c.editP ^= mask
		dbg.SetRegister("P", uint16(c.editP))
	}
}

// regsRunning says whether the program runs, so the registers cannot be
// changed; it then tells the user why with a toast.
func (s *state) regsRunning() bool {
	if s.dbgStatus.Stopped() {
		return false
	}
	s.notify(notice{kind: toastInfo, key: "regs_running", text: s.tr.T("dbg_regs_ro_running")})
	return true
}
