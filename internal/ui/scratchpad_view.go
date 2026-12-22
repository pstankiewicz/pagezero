package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/asmtest"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/scratchpad"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// padPanelDp is the height of the scratchpad panel; it takes at most 60% of
// the column it sits in.
const padPanelDp = 300

// padInputLines is how many lines of text the input shows.
const padInputLines = 3

// scratchKeys reads the keys the input does not handle itself: Escape closes
// the panel, Mod+Enter runs, and Up and Down walk the history when the caret
// is on the first or last line of the input.
func (s *state) scratchKeys(gtx layout.Context) {
	p := &s.pad
	runes := []rune(p.ed.Text())
	caret, _ := p.ed.Selection()
	caret = min(max(caret, 0), len(runes))
	first := !strings.ContainsRune(string(runes[:caret]), '\n')
	last := !strings.ContainsRune(string(runes[caret:]), '\n')
	fs := []event.Filter{
		key.Filter{Focus: &p.ed, Name: key.NameEscape},
		key.Filter{Focus: &p.ed, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &p.ed, Name: key.NameEnter, Required: key.ModShortcut},
	}
	if first {
		fs = append(fs, key.Filter{Focus: &p.ed, Name: key.NameUpArrow})
	}
	if last {
		fs = append(fs, key.Filter{Focus: &p.ed, Name: key.NameDownArrow})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameEscape:
			p.closeReq = true
		case key.NameReturn, key.NameEnter:
			s.scratchRun()
		case key.NameUpArrow:
			p.walk(1)
		case key.NameDownArrow:
			p.walk(-1)
		}
	}
	for {
		ev, ok := p.ed.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			s.scratchRun()
		case widget.ChangeEvent:
			if p.ed.Text() != p.histSet {
				p.histPos = -1 // typing ends the walk through the history
			}
		}
	}
}

// layoutScratchpad draws the panel and handles its input.
func (s *state) layoutScratchpad(gtx layout.Context) layout.Dimensions {
	p := &s.pad
	p.init()
	W := gtx.Constraints.Max.X
	H := min(gtx.Dp(padPanelDp), gtx.Constraints.Max.Y*6/10)
	size := image.Pt(W, H)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	t := tok()
	fill(gtx, image.Rectangle{Max: size}, t.Base)
	fill(gtx, image.Rect(0, 0, W, 1), t.Border)
	panelSem(s.tr.T("scratch_title"), s.tr.T("a11y_panel")).add(gtx.Ops)
	if p.focusReq {
		p.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &p.ed})
	}
	s.scratchKeys(gtx)
	if p.closeReq {
		p.closeReq = false
		p.visible = false
		s.focus = true
		return layout.Dimensions{Size: size}
	}

	pad := gtx.Dp(8)
	bh := kit.Height(gtx, kit.Small)
	gap := gtx.Dp(6)

	// The title and the close button.
	y := gtx.Dp(4)
	ic := kit.IconSize(gtx, kit.Small)
	icons.Draw(gtx.Ops, icons.Cpu, image.Rect(pad, y+(bh-ic)/2, pad+ic, y+(bh-ic)/2+ic), t.Accent)
	s.drawText(gtx, image.Pt(pad+ic+gtx.Dp(6), y+s.vcenter(gtx, shellTextSp, bh)), s.tr.T("scratch_title"), shellTextSp, t.Text, W-2*pad-bh-ic)
	cl := image.Rect(W-pad-bh, y, W-pad, y+bh)
	if s.btn(gtx, &p.btnClose, cl, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("scratch_close")}) {
		p.closeReq = true
	}
	y += bh + gap

	// A short panel drops the buttons (the commands stay in the menus and the
	// palette), so that the input and a line of output always show: that is
	// when the buttons, wrapped to the width, would push them out.
	lineH := gtx.Sp(findTextSp) + gtx.Sp(findTextSp)/3
	inH := padInputLines*lineH + gtx.Dp(8)
	btnsW := s.btnW(gtx, btnSpec{label: s.tr.T("scratch_run"), icon: icons.Play, variant: kit.Primary, size: kit.Small}) +
		s.btnW(gtx, btnSpec{label: s.tr.T("scratch_reset"), icon: icons.RotateCcw, variant: kit.Secondary, size: kit.Small}) +
		s.btnW(gtx, btnSpec{label: s.tr.T("scratch_copy"), icon: icons.Copy, variant: kit.Secondary, size: kit.Small}) +
		gtx.Dp(kit.CheckSize) + gtx.Dp(theme.Space2) + s.textW(gtx, s.tr.T("scratch_symbols"), shellTextSp) + 4*gap
	btnRows := 2 + btnsW/max(W-2*pad, 1) // one more than the least, for the wrapping
	p.rects.run, p.rects.reset, p.rects.copy, p.rects.sym = image.Rectangle{}, image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	if H >= y+btnRows*(bh+gap)+inH+gap+lineH {
		// The buttons, wrapped to the width.
		x, rowTop := pad, y
		place := func(w int) image.Rectangle {
			if x > pad && x+w > W-pad {
				x, rowTop = pad, rowTop+bh+gap
			}
			r := image.Rect(x, rowTop, x+w, rowTop+bh)
			x += w + gap
			return r
		}
		enabled := func(c ide.Command) bool { on, _ := s.scratchCmdState(c); return on }
		spec := func(label string, ic icons.Icon, c ide.Command, v kit.Variant) btnSpec {
			return btnSpec{label: label, icon: ic, cmd: c, variant: v, size: kit.Small, off: !enabled(c), tip: label}
		}
		runB := spec(s.tr.T("scratch_run"), icons.Play, ide.CmdScratchpadRun, kit.Primary)
		resetB := spec(s.tr.T("scratch_reset"), icons.RotateCcw, ide.CmdScratchpadReset, kit.Secondary)
		copyB := spec(s.tr.T("scratch_copy"), icons.Copy, ide.CmdScratchpadCopy, kit.Secondary)
		p.rects.run = place(s.btnW(gtx, runB))
		if s.btn(gtx, &p.btnRun, p.rects.run, runB) {
			s.scratchRun()
		}
		p.rects.reset = place(s.btnW(gtx, resetB))
		if s.btn(gtx, &p.btnReset, p.rects.reset, resetB) {
			s.scratchReset()
		}
		p.rects.copy = place(s.btnW(gtx, copyB))
		if s.btn(gtx, &p.btnCopy, p.rects.copy, copyB) {
			s.scratchCopy()
		}
		symLabel := s.tr.T("scratch_symbols")
		symOff := !enabled(ide.CmdScratchpadSymbols)
		sym := place(gtx.Dp(kit.CheckSize) + gtx.Dp(theme.Space2) + s.textW(gtx, symLabel, shellTextSp))
		p.rects.sym = sym
		if clicked, _ := s.checkbox(gtx, &p.btnSym, sym.Min, bh, symLabel, p.symbols, symOff); clicked {
			s.disp.Do(ide.CmdScratchpadSymbols)
		}
		y = rowTop + bh + gap
	}

	// The input.
	in := image.Rect(pad, y, W-pad, y+inH)
	p.rects.input = in
	s.padInput(gtx, in)
	y += inH + gap

	// The output.
	out := image.Rect(0, y, W, H)
	p.rects.out = out
	s.padOutput(gtx, out)
	return layout.Dimensions{Size: size}
}

// padInput draws the multi-line editor in r.
func (s *state) padInput(gtx layout.Context, r image.Rectangle) {
	p := &s.pad
	t := tok()
	fill(gtx, r, t.Raised)
	if gtx.Focused(&p.ed) {
		outline(gtx, r, t.Focus)
	} else {
		outline(gtx, r, t.Border)
	}
	defer op.Offset(r.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(6)))).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(r.Size().Sub(image.Pt(gtx.Dp(12), gtx.Dp(12))))
	defer clip.Rect{Max: g.Constraints.Max}.Push(gtx.Ops).Pop()
	p.ed.SemanticLabel = s.tr.T("scratch_input")
	m := material.Editor(s.th, &p.ed, s.tr.T("scratch_hint"))
	m.TextSize, m.Color, m.HintColor = findTextSp, t.Text, t.TextSecondary
	m.Font = view.MonoFont
	m.Layout(g)
}

// padFlow places boxes left to right and starts a new row when one does not
// fit, so a narrow panel wraps its cells.
type padFlow struct {
	x0, x, y, w, h, gap int
}

func (f *padFlow) next(w int) image.Rectangle {
	if f.x > f.x0 && f.x+w > f.x0+f.w {
		f.x, f.y = f.x0, f.y+f.h+f.gap
	}
	r := image.Rect(f.x, f.y, f.x+w, f.y+f.h)
	f.x += w + f.gap
	return r
}

// bottom is the y below the last row.
func (f *padFlow) bottom() int { return f.y + f.h }

// padOutput draws what the last run left: the empty state, the errors, or
// the registers, flags, cycles and changed bytes. It scrolls.
func (s *state) padOutput(gtx layout.Context, r image.Rectangle) {
	p := &s.pad
	t := tok()
	p.viewH = r.Dy()
	for _, pe := range areaScroll(gtx, &p.outTag, r, pointer.Scroll, pointer.CursorDefault, false) {
		if pe.Kind == pointer.Scroll {
			p.scroll += int(pe.Scroll.Y)
		}
	}
	p.scroll = min(max(p.scroll, 0), max(p.contentH-p.viewH, 0))
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	pad := gtx.Dp(8)
	w := r.Dx() - 2*pad
	rowH := s.textH(gtx, shellTextSp) + gtx.Dp(2)
	p.rows = p.rows[:0]
	y := r.Min.Y - p.scroll
	// text draws a wrapped paragraph; mono draws one monospaced row that
	// ends with an ellipsis when it is too long.
	text := func(txt string, c color.NRGBA, maxLines int) {
		for _, l := range s.wrapW(gtx, txt, shellTextSp, w, maxLines) {
			l = s.ellipsizeW(gtx, l, shellTextSp, w)
			s.drawText(gtx, image.Pt(r.Min.X+pad, y), l, shellTextSp, c, w)
			p.rows = append(p.rows, l)
			y += rowH
		}
	}
	mono := func(txt string, c color.NRGBA) {
		txt = s.ellipsizeMono(gtx, txt, shellTextSp, w)
		s.drawTextFont(gtx, image.Pt(r.Min.X+pad, y), txt, shellTextSp, c, w, true)
		p.rows = append(p.rows, txt)
		y += rowH
	}
	y += gtx.Dp(2)
	res := p.res
	switch {
	case res == nil:
		text(s.tr.T("scratch_empty_1"), t.TextSecondary, 6)
		y += gtx.Dp(4)
		text(s.tr.T("scratch_empty_2"), t.TextSecondary, 4)
		mono("lda #$01", t.Text)
		mono("sta $d020", t.Text)
		y += gtx.Dp(4)
		text(s.tr.T("scratch_empty_3"), t.TextSecondary, 4)
	case res.fail:
		text(s.tr.T("scratch_internal"), t.Error, 4)
	case !res.ok:
		for i, d := range res.diags {
			if i == 8 {
				text(s.tr.TF("scratch_more", map[string]any{"N": len(res.diags) - 8}), t.TextSecondary, 1)
				break
			}
			text(s.scratchDiag(d), t.Error, 4)
		}
	default:
		y = s.padResult(gtx, r, y, res.out, text, mono)
	}
	p.contentH = y + p.scroll - r.Min.Y + pad
}

// padResult draws the machine after a run and returns the y below it.
func (s *state) padResult(gtx layout.Context, r image.Rectangle, y int, o asmtest.Outcome,
	text func(string, color.NRGBA, int), mono func(string, color.NRGBA)) int {
	t := tok()
	pad := gtx.Dp(8)
	ch := kit.Height(gtx, kit.Small)
	f := padFlow{x0: r.Min.X + pad, x: r.Min.X + pad, y: y, w: r.Dx() - 2*pad, h: ch, gap: gtx.Dp(4)}
	cell := func(name, val string, on, flag bool) {
		var wd int
		if flag {
			wd = max(s.textW(gtx, name, shellTextSp)+2*gtx.Dp(8), ch)
		} else {
			wd = s.textW(gtx, name, shellTextSp) + gtx.Dp(6) + s.monoW(gtx, val, shellTextSp) + 2*gtx.Dp(8)
		}
		cr := f.next(wd)
		bg, fg := t.Raised, t.TextSecondary
		if flag && on {
			bg, fg = t.AccentFill, t.OnAccent
		}
		kit.FillRRect(gtx.Ops, cr, kit.Radius(gtx, kit.Small), bg)
		ty := cr.Min.Y + s.vcenter(gtx, shellTextSp, ch)
		if flag {
			s.drawText(gtx, image.Pt(cr.Min.X+(cr.Dx()-s.textW(gtx, name, shellTextSp))/2, ty), name, shellTextSp, fg, 0)
		} else {
			s.drawText(gtx, image.Pt(cr.Min.X+gtx.Dp(8), ty), name, shellTextSp, t.TextSecondary, 0)
			s.drawTextFont(gtx, image.Pt(cr.Min.X+gtx.Dp(8)+s.textW(gtx, name, shellTextSp)+gtx.Dp(6), ty), val, shellTextSp, t.Text, 0, true)
		}
		s.pad.rows = append(s.pad.rows, strings.TrimSpace(name+" "+val))
	}
	h2 := func(v byte) string { return "$" + hex2(v) }
	cell("A", h2(o.A), false, false)
	cell("X", h2(o.X), false, false)
	cell("Y", h2(o.Y), false, false)
	cell("SP", h2(o.SP), false, false)
	cell("PC", "$"+hex4(o.PC), false, false)
	for _, fl := range [...]struct {
		n string
		f m6502.Flags
	}{{"N", m6502.FlagN}, {"V", m6502.FlagV}, {"B", m6502.FlagB}, {"D", m6502.FlagD}, {"I", m6502.FlagI}, {"Z", m6502.FlagZ}, {"C", m6502.FlagC}} {
		cell(fl.n, "", o.P&fl.f != 0, true)
	}
	y = f.bottom() + gtx.Dp(6)
	// text and mono draw at the caller's y, so hand them over through it.
	return s.padRest(gtx, r, y, o, text, mono)
}

// padRest draws the cycles, why the run stopped and the changed bytes.
func (s *state) padRest(gtx layout.Context, r image.Rectangle, y int, o asmtest.Outcome,
	text func(string, color.NRGBA, int), mono func(string, color.NRGBA)) int {
	t := tok()
	w := r.Dx() - 2*gtx.Dp(8)
	rowH := s.textH(gtx, shellTextSp) + gtx.Dp(2)
	p := &s.pad
	draw := func(txt string, c color.NRGBA, mon bool) {
		if mon {
			txt = s.ellipsizeMono(gtx, txt, shellTextSp, w)
			s.drawTextFont(gtx, image.Pt(r.Min.X+gtx.Dp(8), y), txt, shellTextSp, c, w, true)
		} else {
			for _, l := range s.wrapW(gtx, txt, shellTextSp, w, 3) {
				l = s.ellipsizeW(gtx, l, shellTextSp, w)
				s.drawText(gtx, image.Pt(r.Min.X+gtx.Dp(8), y), l, shellTextSp, c, w)
				p.rows = append(p.rows, l)
				y += rowH
			}
			return
		}
		p.rows = append(p.rows, txt)
		y += rowH
	}
	draw(s.tr.TF("scratch_ran", map[string]any{"Cycles": s.scratchCycles(o.Cycles), "Why": s.padStop(o)}), t.Text, false)
	if o.NChanges == 0 {
		draw(s.tr.T("scratch_no_changes"), t.TextSecondary, false)
		return y
	}
	draw(s.tr.TF("scratch_changes", map[string]any{"N": o.NChanges}), t.TextSecondary, false)
	for _, c := range o.Changes {
		draw("$"+hex4(c.Addr)+"  $"+hex2(c.Old)+" \u2192 $"+hex2(c.New), t.Changed, true)
	}
	if more := o.NChanges - len(o.Changes); more > 0 {
		draw(s.tr.TF("scratch_more", map[string]any{"N": more}), t.TextSecondary, false)
	}
	return y
}

// padStop says why a run stopped.
func (s *state) padStop(o asmtest.Outcome) string {
	d := map[string]any{"PC": "$" + hex4(o.PC), "N": strconv.Itoa(scratchpadLimit)}
	switch o.Stop {
	case asmtest.StopRTS:
		return s.tr.T("scratch_stop_rts")
	case asmtest.StopBRK:
		return s.tr.TF("scratch_stop_brk", d)
	case asmtest.StopJam:
		return s.tr.TF("scratch_stop_jam", d)
	case asmtest.StopLimit:
		return s.tr.TF("scratch_stop_limit", d)
	case asmtest.StopCanceled:
		return s.tr.T("scratch_stop_canceled")
	}
	return s.tr.T("scratch_stop_end")
}

const scratchpadLimit = scratchpad.CycleLimit

// scratchDiag is an assembler error in the user's language around the
// assembler's own (quoted, capped) text.
func (s *state) scratchDiag(d scratchpad.Diag) string {
	if d.Kind == scratchpad.KindTooLong {
		return s.tr.TF("scratch_err_toolong", map[string]any{"N": scratchpad.MaxSource >> 10})
	}
	return s.tr.TF("scratch_err", map[string]any{"Line": d.Line, "Col": d.Col, "Text": capText(d.Message, 200)})
}

// ellipsizeMono cuts a monospaced row to w pixels and ends it with "…".
func (s *state) ellipsizeMono(gtx layout.Context, txt string, size unit.Sp, w int) string {
	cw := s.monoW(gtx, "0", size)
	if cw <= 0 || w <= 0 {
		return txt
	}
	max := w / cw
	r := []rune(txt)
	if len(r) <= max {
		return txt
	}
	if max < 2 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}
