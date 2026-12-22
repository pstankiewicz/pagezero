package ui

import (
	"image"
	"image/color"
	"io"
	"pagezero/internal/ui/icons"
	"strconv"
	"strings"

	"gioui.org/io/clipboard"

	"pagezero/internal/ide"
	"pagezero/internal/vicline"
)

// The VIC lines tab of the debug dock: what the VIC-II is told on every
// raster line of one frame, and which code told it. The capture is package
// vicline's and runs in package ide; this file draws the result. Nothing
// runs until the user asks, and drawing reads nothing from VICE.

func (s *state) registerVICCommands() {
	s.disp.On(ide.CmdCaptureVICFrame, s.vicCapture)
	s.disp.On(ide.CmdVICClear, s.vicClear)
	s.disp.On(ide.CmdVICCopy, s.vicCopy)
}

// vicCapture records a frame and shows the tab; it refuses without a debug
// session and on a machine whose video chip is not a VIC-II.
func (s *state) vicCapture() {
	dbg := s.ctl.Debug()
	if dbg == nil {
		s.status = s.tutKeys(s.tr.T("status_vic_no_session"))
		return
	}
	m := s.machineProfile()
	if !ide.HasVICII(m) {
		s.status = s.tr.TF("status_vic_unsupported", map[string]any{"Machine": m.ShortName})
		return
	}
	if err := dbg.CaptureVICFrame(); err != nil {
		s.status = s.tr.T("status_vic_unsupported")
		return
	}
	if s.dbg != nil && !s.dbg.hidden && !s.dbg.retained {
		s.selectTab(tabVIC)
	}
}

func (s *state) vicClear() {
	if d := s.ctl.Debug(); d != nil {
		d.ClearVIC()
	}
}

// vicCopy puts the table on the clipboard as text, as the tab shows it: all
// lines, or only the lines with a write.
func (s *state) vicCopy() {
	c := s.dbgStatus.VIC.Capture
	if c == nil {
		s.status = s.tr.T("status_vic_none")
		return
	}
	if s.gtx.Ops == nil {
		return
	}
	only := s.dbg != nil && s.dbg.vicOnly
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(c.Text(only)))})
	s.status = s.tr.T("status_vic_copied")
}

// vicRow is one row of the table: a raster line and the write it shows (the
// first of the line, or each one when only the lines with writes are listed).
type vicRow struct {
	line int
	w    *vicline.Write
}

// vicRows lists the rows of the table.
func vicRows(c *vicline.Capture, writesOnly bool) []vicRow {
	var out []vicRow
	for line := range c.Rows {
		ws := c.Rows[line].Writes
		switch {
		case len(ws) == 0 && !writesOnly:
			out = append(out, vicRow{line: line})
		case writesOnly:
			for i := range ws {
				out = append(out, vicRow{line, &ws[i]})
			}
		default:
			out = append(out, vicRow{line, &ws[0]})
		}
	}
	return out
}

// vicRowsFor caches the rows for the capture and the filter shown.
func (d *debugUI) vicRowsFor(c *vicline.Capture) []vicRow {
	if d.vicC != c || d.vicRowsOnly != d.vicOnly || d.vicRowList == nil {
		d.vicC, d.vicRowsOnly = c, d.vicOnly
		d.vicRowList = vicRows(c, d.vicOnly)
		if d.vicRowList == nil {
			d.vicRowList = []vicRow{}
		}
	}
	return d.vicRowList
}

// vicWriteText is "c24 $D020=$02 label file:line".
func vicWriteText(w *vicline.Write) string {
	t := "c" + strconv.Itoa(w.Cycle) + " $" + hex4(0xD000+uint16(w.Reg)) + "=$" + hex2(w.Value)
	if w.Label != "" {
		t += " " + w.Label
	}
	if w.HasSrc {
		t += " " + w.File + ":" + strconv.Itoa(w.SrcLine)
	} else {
		t += " $" + hex4(w.PC)
	}
	return t
}

func hex2(v uint8) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[v>>4], digits[v&15]})
}

// vicJump goes to the code of a write: its source line, else its address in
// the disassembly.
func (s *state) vicJump(w *vicline.Write) {
	switch {
	case w == nil:
		s.status = s.tr.T("status_vic_no_write")
	case w.HasSrc:
		s.showSource(w.File, w.SrcLine)
	default:
		s.gotoDisasm(w.PC)
	}
}

// vicFlags names what is special about a line.
func (s *state) vicFlags(c *vicline.Capture, line int) string {
	r := &c.Rows[line]
	var f []string
	if r.Bad {
		f = append(f, s.tr.T("vic_flag_bad"))
	}
	if r.IRQ {
		f = append(f, s.tr.T("vic_flag_irq"))
	}
	n := 0
	for _, sp := range r.Sprites(line) {
		if sp.OnLine {
			n++
		}
	}
	if n > 0 {
		f = append(f, s.tr.T("vic_flag_spr")+strconv.Itoa(n))
	}
	return strings.Join(f, " ")
}

// vicHoverText describes one raster line.
func (s *state) vicHoverText(c *vicline.Capture, line int) string {
	r := &c.Rows[line]
	flags := s.vicFlags(c, line)
	if flags != "" {
		flags = "  " + flags
	}
	return s.tr.TF("vic_hover", map[string]any{
		"Line": line, "D011": hex2(r.Regs[vicline.RegCtrl1]), "D016": hex2(r.Regs[vicline.RegCtrl2]), "D018": hex2(r.Regs[vicline.RegMem]),
		"Border": r.Regs[vicline.RegBorder] & 15, "Bg": r.Regs[vicline.RegBg0] & 15, "Flags": flags, "Writes": len(r.Writes),
	})
}

func (s *state) layoutVIC(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	dbg := s.ctl.Debug()
	vs := s.dbgStatus.VIC
	c := vs.Capture
	live := dbg != nil
	filter := s.tr.T("vic_btn_writes")
	if d.vicOnly {
		filter = s.tr.T("vic_btn_all")
	}
	capReason := s.captureOffReason(live, vs.Busy || s.dbgStatus.Timeline.Busy)
	nodata := s.tr.T("vic_off_nodata")
	other := ""
	if s.dbgStatus.Timeline.Busy {
		other = s.tr.T("off_other_running_tl")
	}
	filterBtn := offBtn(filter, c != nil, nodata, func() { d.vicOnly = !d.vicOnly; d.top[tabVIC] = 0 })
	filterBtn.on = d.vicOnly
	btns := []dockBtn{
		s.kitBtn(icons.Camera, s.tr.T("tl_btn_capture"), ide.CmdCaptureVICFrame, capReason == "", capReason, s.captureFrame),
		s.kitBtn(icons.Square, s.tr.T("tl_btn_cancel"), "", live && vs.Busy, s.cancelOffReason(live, other), func() { dbg.CancelVIC() }),
		s.kitBtn(icons.Eraser, s.tr.T("prof_btn_clear"), ide.CmdVICClear, c != nil, nodata, s.vicClear),
		filterBtn,
		s.kitBtn(icons.Copy, s.tr.T("vic_btn_copy"), ide.CmdVICCopy, c != nil, nodata, s.vicCopy),
	}
	vicNarrowButtons(btns, r.Dx() < 90*d.cw)
	info, ic, tip := "", tok().TextSecondary, ""
	switch {
	case vs.Err != "":
		info, ic = s.tr.TF("vic_error", map[string]any{"Err": s.toolErrSentence(vs.ErrKey, vs.Err)}), tok().Error
		tip = s.toolErrTip(vs.ErrKey, vs.Err)
	case vs.Busy:
		info, ic = s.tr.T("vic_busy"), tok().Changed
	case c != nil:
		info = s.tr.TF("vic_info", map[string]any{"Writes": len(c.Writes), "Ms": c.Elapsed.Milliseconds(), "Stops": c.Stops})
		if c.Truncated {
			info += "  " + s.tr.T("vic_truncated")
		}
	case capReason != "":
		info = capReason // say why Capture is off, visibly and without hover
	}
	// In a narrow dock the buttons take more than one row: the rest of the
	// tab moves down and the table shows fewer rows.
	extra := s.buttonRowTip(pp, r.Dx(), btns, info, ic, tip) - 1
	if c == nil {
		// The hint wraps on rows of its own, so it is whole in a narrow dock.
		s.hint(pp, 1+extra, r.Dx(), s.tr.T("vic_none"), tok().TextSecondary)
		return
	}
	pp = pp.at(image.Pt(0, extra*d.rowH))

	// The frame strip: one column of pixels per raster line. The top band is
	// the border colour, the middle one the background colour, the bottom one
	// marks the lines with writes (white) and the raster interrupt lines (red).
	pal := s.palette()
	lines := len(c.Rows)
	x0 := d.cw
	w := max(r.Dx()-2*d.cw, lines)
	chart := image.Rect(x0, d.rowH+2, x0+w, 4*d.rowH-2)
	pp.fill(chart, tok().Chrome)
	px := func(line int) int { return x0 + line*w/lines }
	third := chart.Dy() / 3
	for line := 0; line < lines; line++ {
		row := &c.Rows[line]
		xa, xb := px(line), max(px(line+1), px(line)+1)
		pp.fill(image.Rect(xa, chart.Min.Y, xb, chart.Min.Y+third), pal[row.Regs[vicline.RegBorder]&15])
		pp.fill(image.Rect(xa, chart.Min.Y+third, xb, chart.Min.Y+2*third), pal[row.Regs[vicline.RegBg0]&15])
		mark := color.NRGBA{}
		switch {
		case row.IRQ:
			mark = tok().Error
		case len(row.Writes) > 0:
			mark = tok().Text
		}
		if mark.A != 0 {
			pp.fill(image.Rect(xa, chart.Min.Y+2*third, xb, chart.Max.Y), mark)
		}
	}
	for l := 0; l < lines; l += 50 {
		pp.fill(image.Rect(px(l), chart.Max.Y, px(l)+1, chart.Max.Y+d.rowH/4), tok().TextSecondary)
		pp.cols(0, 4, px(l)/d.cw, strconv.Itoa(l), tok().TextSecondary)
	}

	// The line under the pointer: on the strip or on a row of the table.
	d.vicHover = -1
	abs := chart.Add(pp.org)
	if d.mouse.In(abs) {
		d.vicHover = min((d.mouse.X-abs.Min.X)*lines/w, lines-1)
		pp.fill(image.Rect(px(d.vicHover), chart.Min.Y, px(d.vicHover)+1, chart.Max.Y), tok().Text)
	}
	pp.zone(chart, func() {
		if l := d.vicHover; l >= 0 {
			if ws := c.Rows[l].Writes; len(ws) > 0 {
				s.vicJump(&ws[0])
			} else {
				s.status = s.tr.T("status_vic_no_write")
			}
		}
	})

	// The hover line wraps over two rows in a narrow dock (the table moves
	// down by one row there; the choice depends on the width only, so the
	// table does not jump when the pointer moves).
	cols := max(r.Dx()/d.cw-1, 10)
	off := 0
	if cols < vicHoverCols {
		off = 1
	}

	// The table.
	head := s.tr.T("vic_head")
	pp.cols(0, 6+off, 0, head, tok().Accent)
	rows := d.vicRowsFor(c)
	visible := max(d.rows()-7-off-extra, 1)
	top := min(d.top[tabVIC], max(len(rows)-visible, 0))
	d.top[tabVIC] = top
	d.clampSel(tabVIC, len(rows))
	if len(rows) == 0 {
		pp.cols(0, 7+off, 0, s.tr.T("vic_no_writes"), tok().TextSecondary)
	}
	for i := 0; i < visible && top+i < len(rows); i++ {
		vr := rows[top+i]
		row := 7 + off + i
		rr := image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH)
		pp.listRow(top+i, len(rows), rr, func() { s.vicJump(vr.w) })
		if d.sel[tabVIC] == top+i+1 && d.vicHover < 0 {
			d.vicHover = vr.line // the line of the selected row, when the pointer is elsewhere
		}
		if d.mouse.In(rr.Add(pp.org)) {
			d.vicHover = vr.line
		}
		if d.vicHover == vr.line && d.sel[tabVIC] != top+i+1 {
			pp.fill(rr, tok().Chrome)
		}
		cr := &c.Rows[vr.line]
		tc := tok().Text
		if vr.w == nil {
			tc = tok().TextSecondary
		}
		pp.cols(0, row, 0, strconv.Itoa(vr.line), tc)
		pp.fill(image.Rect(5*d.cw, row*d.rowH+3, 7*d.cw-2, (row+1)*d.rowH-3), pal[cr.Regs[vicline.RegBorder]&15])
		pp.fill(image.Rect(8*d.cw, row*d.rowH+3, 10*d.cw-2, (row+1)*d.rowH-3), pal[cr.Regs[vicline.RegBg0]&15])
		pp.cols(0, row, 11, hex2(cr.Regs[vicline.RegCtrl1]), tc)
		pp.cols(0, row, 16, hex2(cr.Regs[vicline.RegCtrl2]), tc)
		pp.cols(0, row, 21, hex2(cr.Regs[vicline.RegMem]), tc)
		pp.cols(0, row, 26, hex2(cr.Regs[vicline.RegSprEn]), tc)
		pp.cols(0, row, 31, s.vicFlags(c, vr.line), tok().Changed)
		if vr.w != nil {
			pp.cols(0, row, 41, vicWriteText(vr.w), tc)
		}
		w := vr.w
		pp.zone(rr, func() { s.vicJump(w) })
	}
	// The hover line.
	hover := s.tr.T("vic_hover_idle")
	hc := tok().TextSecondary
	if d.vicHover >= 0 {
		hover, hc = s.vicHoverText(c, d.vicHover), tok().Text
	}
	if off == 0 {
		pp.text(x0, 5*d.rowH, r.Dx()-x0, hover, hc)
		return
	}
	for i, l := range wrapCols(hover, max(cols-1, 10)) {
		if i == 2 {
			break
		}
		pp.text(x0, (5+i)*d.rowH, r.Dx()-x0, l, hc)
	}
}

// vicHoverCols is the width in characters from which the hover line of the
// VIC lines tab fits on one row.
const vicHoverCols = 110

// wrapCols breaks a text into lines of at most n characters at spaces (a word
// longer than n is cut); the dock draws monospaced text, so characters are
// columns.
func wrapCols(text string, n int) []string {
	var out []string
	line := []rune{}
	flush := func() {
		if len(line) > 0 {
			out = append(out, string(line))
			line = line[:0]
		}
	}
	for _, w := range strings.Fields(text) {
		wr := []rune(w)
		for len(wr) > n {
			flush()
			out = append(out, string(wr[:n]))
			wr = wr[n:]
		}
		if len(line) > 0 && len(line)+1+len(wr) > n {
			flush()
		}
		if len(line) > 0 {
			line = append(line, ' ')
		}
		line = append(line, wr...)
	}
	flush()
	return out
}

// vicNarrowButtons turns the five buttons of the VIC lines tab (Capture,
// Cancel, Clear, the filter, Copy) into icon buttons in a narrow dock, where
// the labels would take two rows; the label becomes the tooltip.
func vicNarrowButtons(btns []dockBtn, narrow bool) {
	if !narrow {
		return
	}
	for i, ic := range [...]icons.Icon{icons.Camera, icons.X, icons.Eraser, icons.List, icons.Copy} {
		if i < len(btns) {
			btns[i].icon, btns[i].iconOnly = ic, true
			label := btns[i].label
			// A button that is off keeps the reason, after its name.
			if !btns[i].enabled && btns[i].tip != "" {
				btns[i].tip = label + ": " + btns[i].tip
			} else {
				btns[i].tip = label
			}
		}
	}
}
