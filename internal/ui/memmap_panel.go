package ui

import (
	"fmt"
	"image"
	"image/color"
	"pagezero/internal/theme"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/memmap"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// memmapMinSpan is the narrowest part of the address space the bar zooms to.
const memmapMinSpan = 64

func colMMCode() color.NRGBA     { return tok().Hue.Blue }
func colMMData() color.NRGBA     { return tok().Hue.Yellow }
func colMMGraphics() color.NRGBA { return tok().Hue.Purple }
func colMMMusic() color.NRGBA    { return tok().Hue.Cyan }
func colMMScreen() color.NRGBA   { return tok().Hue.Green }
func colMMCharset() color.NRGBA  { return tok().Hue.Orange }
func colMMCollide() color.NRGBA  { return tok().Hue.Red }
func colMMRom() color.NRGBA      { return tok().Hue.Grey }
func colMMReserved() color.NRGBA { return theme.Mix(tok().Base, tok().Border, 0.6) }
func colMMVIC() color.NRGBA      { return tok().AccentFill }
func colMMVICChar() color.NRGBA  { return theme.Mix(tok().Base, tok().AccentFill, 0.55) }

func kindColour(k memmap.Kind) color.NRGBA {
	switch k {
	case memmap.KindCode:
		return colMMCode()
	case memmap.KindGraphics:
		return colMMGraphics()
	case memmap.KindMusic:
		return colMMMusic()
	case memmap.KindScreen:
		return colMMScreen()
	case memmap.KindCharset:
		return colMMCharset()
	}
	return colMMData()
}

// kindName is the translated name of a kind. Each ID is written out so the
// locale check can see it is used.
func (s *state) kindName(k memmap.Kind) string {
	switch k {
	case memmap.KindCode:
		return s.tr.T("memmap_kind_code")
	case memmap.KindGraphics:
		return s.tr.T("memmap_kind_graphics")
	case memmap.KindMusic:
		return s.tr.T("memmap_kind_music")
	case memmap.KindScreen:
		return s.tr.T("memmap_kind_screen")
	case memmap.KindCharset:
		return s.tr.T("memmap_kind_charset")
	}
	return s.tr.T("memmap_kind_data")
}

// romName is the translated name of a ROM area by its ID in the machine
// profile; an ID the UI does not know is shown as it is.
func (s *state) romName(id string) string {
	switch id {
	case "basic":
		return s.tr.T("memmap_rom_basic")
	case "kernal":
		return s.tr.T("memmap_rom_kernal")
	case "char":
		return s.tr.T("memmap_rom_char")
	case "io":
		return s.tr.T("memmap_rom_io")
	case "color":
		return s.tr.T("memmap_rom_color")
	case "expio":
		return s.tr.T("memmap_rom_expio")
	case "nomem":
		return s.tr.T("memmap_rom_nomem")
	case "rombank":
		return s.tr.T("memmap_rom_rombank")
	}
	return id
}

func (s *state) regionName(id string) string {
	switch id {
	case "zeropage":
		return s.tr.T("memmap_region_zeropage")
	case "stack":
		return s.tr.T("memmap_region_stack")
	case "system":
		return s.tr.T("memmap_region_system")
	case "screen":
		return s.tr.T("memmap_region_screen")
	case "rambank":
		return s.tr.T("memmap_region_rambank")
	}
	return id
}

// ---- geometry ----

func (mm *memmapUI) span() int64 { return max(int64(mm.hi)-int64(mm.lo), 1) }

// xOf is the x of an address in the bar r (clamped to its ends).
func (mm *memmapUI) xOf(addr uint32, r image.Rectangle) int {
	d := min(max(int64(addr)-int64(mm.lo), 0), mm.span())
	return r.Min.X + int(d*int64(r.Dx())/mm.span())
}

// addrAt is the address under x in the bar r.
func (mm *memmapUI) addrAt(x int, r image.Rectangle) uint32 {
	if r.Dx() <= 0 {
		return mm.lo
	}
	d := min(max(int64(x-r.Min.X), 0), int64(r.Dx()))
	return mm.lo + uint32(d*mm.span()/int64(r.Dx()))
}

// zoom narrows (f < 1) or widens (f > 1) the view around anchor.
func (mm *memmapUI) zoom(f float64, anchor uint32) {
	size := int64(mm.mach.Memory.Size)
	span := mm.span()
	n := int64(float64(span) * f)
	n = min(max(n, memmapMinSpan), size)
	if n == span && f != 1 {
		n = min(max(span+int64(f*10-10), memmapMinSpan), size)
	}
	frac := float64(int64(anchor)-int64(mm.lo)) / float64(span)
	lo := int64(anchor) - int64(frac*float64(n))
	lo = min(max(lo, 0), size-n)
	mm.lo, mm.hi = uint32(lo), uint32(lo+n)
}

// centre moves the view so that addr is in the middle.
func (mm *memmapUI) centre(addr uint32) {
	size := int64(mm.mach.Memory.Size)
	n := mm.span()
	lo := min(max(int64(addr)-n/2, 0), size-n)
	mm.lo, mm.hi = uint32(lo), uint32(lo+n)
}

// ---- drawing helpers ----

func mmFill(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	if r.Empty() {
		return
	}
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

func mmFrame(gtx layout.Context, r image.Rectangle, w int, c color.NRGBA) {
	mmFill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w), c)
	mmFill(gtx, image.Rect(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y), c)
	mmFill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Min.X+w, r.Max.Y), c)
	mmFill(gtx, image.Rect(r.Max.X-w, r.Min.Y, r.Max.X, r.Max.Y), c)
}

// text draws s in the cell at (x, y) of width w, clipped.
func (mm *memmapUI) text(gtx layout.Context, th *material.Theme, x, y, w int, s string, c color.NRGBA) {
	if w <= 0 || s == "" {
		return
	}
	lb := material.Label(th, unit.Sp(12), s)
	lb.Color, lb.MaxLines = c, 1
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, mm.rowH))
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(w, mm.rowH)}.Push(gtx.Ops).Pop()
	lb.Layout(g)
}

func (mm *memmapUI) measure(gtx layout.Context, th *material.Theme) {
	mm.rowH = gtx.Dp(18)
	lb := material.Label(th, unit.Sp(12), "MMMMMMMMMM")
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	dims := lb.Layout(g)
	m.Stop()
	mm.cw = max(dims.Size.X/10, 1)
}

// tickStep picks a round step for the axis labels so that they are at least
// minPx apart.
func tickStep(span int64, width, minPx int) int64 {
	if width <= 0 {
		return span
	}
	step := int64(16)
	for step < 1<<16 && step*int64(width)/span < int64(minPx) {
		step *= 2
	}
	return step
}

// ---- the panel ----

// layoutMemmap draws the panel. It is called only while the panel is visible.
func (s *state) layoutMemmap(gtx layout.Context) layout.Dimensions {
	mm := &s.mm
	s.refreshMemmap()
	mm.measure(gtx, s.th)
	rh := mm.rowH
	pad := gtx.Dp(8)
	W := gtx.Constraints.Max.X
	overH, barH, romH, vicH := gtx.Dp(10), gtx.Dp(36), gtx.Dp(10), gtx.Dp(8)
	gap := gtx.Dp(3)

	hh := max(rh, kit.Height(gtx, kit.Small)) + gtx.Dp(2) // header height: it holds the close button
	ty := (hh - rh) / 2                                   // top of a text cell in the header
	y := hh                                               // below the header
	overY := y
	y += overH + gap
	barY := y
	y += barH
	romY := y
	y += romH
	vicY := y
	y += vicH + gap
	axisY := y
	y += rh
	infoY := y
	y += rh + gtx.Dp(2)
	size := image.Pt(W, y)

	mm.over = image.Rect(pad, overY, W-pad, overY+overH)
	mm.bar = image.Rect(pad, barY, W-pad, barY+barH)
	s.memmapEvents(gtx)

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	mmFill(gtx, image.Rectangle{Max: size}, tok().Base)
	panelSem(s.tr.T("a11y_panel_memmap"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &mm.tag)

	// The header: the title, the banking chips and the legend.
	mmFill(gtx, image.Rect(0, 0, W, hh), tok().Chrome)
	title := s.tr.T("memmap_title")
	mm.text(gtx, s.th, pad, ty, W/4, title, tok().Text)
	mm.chips = mm.chips[:0]
	x := pad + (len([]rune(title))+2)*mm.cw
	chip := func(label string, act func()) {
		w := (len([]rune(label)) + 2) * mm.cw
		r := image.Rect(x, ty, x+w, ty+rh)
		mmFill(gtx, r, tok().Selection)
		mm.text(gtx, s.th, x+mm.cw, ty, w, label, tok().OnSelection(tok().Accent))
		mm.chips = append(mm.chips, zone{r: r, act: act})
		x += w + mm.cw/2
	}
	// The close button, as in the Flow and Frame X-ray headers.
	bh := kit.Height(gtx, kit.Small)
	closeX := W - pad - bh
	if s.btn(gtx, &mm.closeBtn, image.Rect(closeX, (hh-bh)/2, closeX+bh, (hh-bh)/2+bh), btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("memmap_close")}) {
		s.toggleMemmap()
		return layout.Dimensions{Size: size}
	}
	m := mm.m
	if m != nil {
		if mm.mach.Memory.PortMask != 0 { // a machine with ROM banking
			chip(s.tr.TF("memmap_port", map[string]any{"Port": fmt.Sprintf("%02X", m.Port)}), s.memmapStepPort)
		}
		if mm.mach.Memory.VICBanks > 1 {
			chip(s.tr.TF("memmap_vic", map[string]any{"Bank": m.VIC.Bank}), s.memmapStepBank)
		}
		if mm.res != nil && mm.res.Cart != nil {
			chip(s.tr.TF("memmap_cart_bank", map[string]any{"Bank": mm.cartBank}), s.memmapStepCartBank)
		}
		lx := closeX - pad
		kinds := memmap.Kinds()
		for i := len(kinds) - 1; i >= 0; i-- {
			k := kinds[i]
			name := s.kindName(k)
			w := (len([]rune(name)) + 1) * mm.cw
			lx -= w
			if lx < x+mm.cw {
				break
			}
			mm.text(gtx, s.th, lx, ty, w, name, tok().TextSecondary)
			sq := gtx.Dp(8)
			mmFill(gtx, image.Rect(lx-sq-gtx.Dp(2), ty+(rh-sq)/2, lx-gtx.Dp(2), ty+(rh-sq)/2+sq), kindColour(k))
			lx -= sq + gtx.Dp(10)
		}
	}

	if m == nil {
		msg := s.tr.T("memmap_no_build")
		if s.ctl.Status().Kind == ide.KindBuildFailed {
			msg = s.tr.T("memmap_build_failed")
		}
		// The message wraps over the two rows of the empty bar.
		for i, line := range wrapWords(msg, max((W-2*pad)/max(mm.cw, 1), 8), 2) {
			mm.text(gtx, s.th, pad, barY+i*rh, W-2*pad, line, tok().TextSecondary)
		}
		mm.text(gtx, s.th, pad, infoY, W-2*pad, mm.note, tok().TextSecondary)
		return layout.Dimensions{Size: size}
	}

	s.drawOverview(gtx, mm.over)
	s.drawBar(gtx, mm.bar)

	// ROM overlay and the VIC bank under the bar.
	rom := image.Rect(mm.bar.Min.X, romY, mm.bar.Max.X, romY+romH)
	vic := image.Rect(mm.bar.Min.X, vicY, mm.bar.Max.X, vicY+vicH)
	mmFill(gtx, rom, colMMReserved())
	mmFill(gtx, vic, colMMReserved())
	for _, r := range m.ROMs {
		if !r.Visible || r.End <= mm.lo || r.Start >= mm.hi {
			continue
		}
		rr := image.Rect(mm.xOf(r.Start, rom), rom.Min.Y, max(mm.xOf(r.End, rom), mm.xOf(r.Start, rom)+1), rom.Max.Y)
		mmFill(gtx, rr, colMMRom())
		mm.text(gtx, s.th, rr.Min.X+2, rom.Min.Y-(rh-romH)/2, rr.Dx()-2, s.romName(r.ID), tok().Base)
	}
	if m.VIC.End > mm.lo && m.VIC.Start < mm.hi {
		vr := image.Rect(mm.xOf(m.VIC.Start, vic), vic.Min.Y, max(mm.xOf(m.VIC.End, vic), mm.xOf(m.VIC.Start, vic)+1), vic.Max.Y)
		mmFill(gtx, vr, colMMVIC())
		if m.VIC.CharROM {
			cr := image.Rect(mm.xOf(m.VIC.CharStart, vic), vic.Min.Y, mm.xOf(m.VIC.CharEnd, vic), vic.Max.Y)
			mmFill(gtx, cr, colMMVICChar())
		}
	}

	// The axis.
	step := tickStep(mm.span(), mm.bar.Dx(), 8*mm.cw)
	first := (int64(mm.lo) + step - 1) / step * step
	for a := first; a < int64(mm.hi); a += step {
		tx := mm.xOf(uint32(a), mm.bar)
		mmFill(gtx, image.Rect(tx, axisY-gap, tx+1, axisY), tok().TextSecondary)
		lbl := "$" + fmt.Sprintf("%04X", a)
		mm.text(gtx, s.th, min(tx, W-pad-6*mm.cw), axisY, 7*mm.cw, lbl, tok().TextSecondary)
	}

	// The info line: the hint, or the last message.
	switch {
	case mm.note != "":
		mm.text(gtx, s.th, pad, infoY, W-2*pad, mm.note, tok().Text)
	case m.Truncated:
		mm.text(gtx, s.th, pad, infoY, W-2*pad, s.tr.T("memmap_truncated"), tok().Error)
	default:
		mm.text(gtx, s.th, pad, infoY, W-2*pad, s.tr.T("memmap_hint"), tok().TextSecondary)
	}

	s.drawTooltip(gtx, size)
	return layout.Dimensions{Size: size}
}

func (s *state) drawOverview(gtx layout.Context, r image.Rectangle) {
	mm := &s.mm
	m := mm.m
	mmFill(gtx, r, colMMReserved())
	for _, sg := range m.Segments {
		x0, x1 := fullX(sg.Start, mm, r), fullX(sg.End, mm, r)
		mmFill(gtx, image.Rect(x0, r.Min.Y, max(x1, x0+1), r.Max.Y), kindColour(sg.Kind))
	}
	for _, c := range m.Collisions {
		x0, x1 := fullX(c.Start, mm, r), fullX(c.End, mm, r)
		mmFill(gtx, image.Rect(x0, r.Min.Y, max(x1, x0+1), r.Max.Y), colMMCollide())
	}
	vx0, vx1 := fullX(mm.lo, mm, r), fullX(mm.hi, mm, r)
	mmFrame(gtx, image.Rect(vx0, r.Min.Y, max(vx1, vx0+3), r.Max.Y), 1, tok().Text)
}

// fullX is the x of an address when the whole address space is drawn in r.
func fullX(addr uint32, mm *memmapUI, r image.Rectangle) int {
	size := int64(mm.mach.Memory.Size)
	return r.Min.X + int(min(int64(addr), size)*int64(r.Dx())/size)
}

func (s *state) drawBar(gtx layout.Context, r image.Rectangle) {
	mm := &s.mm
	m := mm.m
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	mmFill(gtx, r, colMMReserved())
	for _, rg := range m.Reserved {
		if rg.End > mm.lo && rg.Start < mm.hi {
			mmFill(gtx, image.Rect(mm.xOf(rg.Start, r), r.Min.Y, max(mm.xOf(rg.End, r), mm.xOf(rg.Start, r)+1), r.Max.Y), tok().Border)
		}
	}
	for i, sg := range m.Segments {
		if sg.End <= mm.lo || sg.Start >= mm.hi {
			continue
		}
		x0 := mm.xOf(sg.Start, r)
		x1 := max(mm.xOf(sg.End, r), x0+1)
		sr := image.Rect(x0, r.Min.Y, x1, r.Max.Y)
		c := kindColour(sg.Kind)
		if mm.press.active && mm.press.dragging && mm.press.seg == i {
			c.A = 0x50
		}
		mmFill(gtx, sr, c)
		if len(sg.UnderROM) > 0 {
			mmFill(gtx, image.Rect(x0, r.Max.Y-gtx.Dp(4), x1, r.Max.Y), colMMRom())
		}
		if sg.OutsideVIC {
			mmFill(gtx, image.Rect(x0, r.Min.Y, x1, r.Min.Y+gtx.Dp(3)), colMMVIC())
		}
		if i == mm.hover {
			mmFrame(gtx, sr, 1, tok().Text)
		}
		if x1-x0 > 6*mm.cw {
			mm.text(gtx, s.th, x0+2, r.Min.Y+(r.Dy()-mm.rowH)/2, x1-x0-2, sg.Name, tok().Base)
		}
	}
	// Collisions on top, in red.
	for _, c := range m.Collisions {
		if c.End <= mm.lo || c.Start >= mm.hi {
			continue
		}
		x0 := mm.xOf(c.Start, r)
		cr := image.Rect(x0, r.Min.Y, max(mm.xOf(c.End, r), x0+2), r.Max.Y)
		mmFill(gtx, cr, color.NRGBA{R: colMMCollide().R, G: colMMCollide().G, B: colMMCollide().B, A: 0xd0})
		mmFrame(gtx, cr, 1, colMMCollide())
	}
	// The segment being dragged, where it would land.
	if p := mm.press; p.active && p.dragging && p.seg < len(m.Segments) {
		sg := m.Segments[p.seg]
		x0 := mm.xOf(p.to, r)
		x1 := max(mm.xOf(p.to+sg.Size(), r), x0+1)
		gr := image.Rect(x0, r.Min.Y, x1, r.Max.Y)
		c := kindColour(sg.Kind)
		c.A = 0xa0
		mmFill(gtx, gr, c)
		mmFrame(gtx, gr, 2, tok().Text)
	}
}

// drawTooltip describes what is under the pointer.
func (s *state) drawTooltip(gtx layout.Context, panel image.Point) {
	mm := &s.mm
	m := mm.m
	if !mm.hoverOn {
		return
	}
	var lines []string
	bad := map[int]bool{} // lines that tell about a collision
	switch {
	case mm.press.active && mm.press.dragging:
		sg := m.Segments[mm.press.seg]
		lines = []string{sg.Name, s.rangeText(mm.press.to, mm.press.to+sg.Size())}
	case mm.hover >= 0 && mm.hover < len(m.Segments):
		sg := m.Segments[mm.hover]
		lines = append(lines, sg.Name+"  ("+s.kindName(sg.Kind)+")", s.rangeText(sg.Start, sg.End))
		if sg.File != "" && sg.Line > 0 {
			lines = append(lines, sg.File+":"+strconv.Itoa(sg.Line))
		}
		if sg.Tune {
			lines = append(lines, s.tuneRoutines(sg))
		}
		for _, id := range sg.UnderROM {
			if mm.mach.Memory.Fixed {
				lines = append(lines, s.tr.TF("memmap_in_area", map[string]any{"Area": s.romName(id)}))
				continue
			}
			lines = append(lines, s.tr.TF("memmap_under", map[string]any{"ROM": s.romName(id)}))
		}
		if sg.OutsideVIC {
			lines = append(lines, s.tr.T("memmap_outside_vic"))
		}
		n := 0
		for _, c := range m.Collisions {
			other := -1
			if c.A == mm.hover {
				other = c.B
			} else if c.B == mm.hover {
				other = c.A
			}
			if other >= 0 && n < 3 {
				n++
				bad[len(lines)] = true
				lines = append(lines, s.tr.TF("memmap_collision", map[string]any{
					"Name": m.Segments[other].Name, "Start": fmt.Sprintf("%04X", c.Start), "End": fmt.Sprintf("%04X", c.End-1)}))
			}
		}
	case mm.bar.Dx() > 0 && mm.hoverAt.In(mm.bar):
		a := mm.addrAt(mm.hoverAt.X, mm.bar)
		lines = []string{memmap.Hex4(a)}
		for _, rg := range m.Reserved {
			if a >= rg.Start && a < rg.End {
				lines = append(lines, s.regionName(rg.ID))
			}
		}
		for _, r := range m.ROMs {
			if r.Visible && a >= r.Start && a < r.End {
				lines = append(lines, s.romName(r.ID))
			}
		}
	default:
		return
	}
	w := 0
	for _, l := range lines {
		w = max(w, len([]rune(l)))
	}
	pad := gtx.Dp(6)
	bw, bh := (w+1)*mm.cw+2*pad, len(lines)*mm.rowH+2*pad
	x := min(mm.hoverAt.X+gtx.Dp(12), panel.X-bw)
	y := mm.hoverAt.Y + gtx.Dp(14)
	if y+bh > panel.Y {
		y = mm.hoverAt.Y - bh - gtx.Dp(4)
	}
	x, y = max(x, 0), max(y, 0)
	r := image.Rect(x, y, x+bw, y+bh)
	mmFill(gtx, r, tok().Overlay)
	mmFrame(gtx, r, 1, tok().Border)
	for i, l := range lines {
		c := tok().Text
		if i > 0 {
			c = tok().TextSecondary
		}
		if bad[i] {
			c = tok().Error
		}
		mm.text(gtx, s.th, x+pad, y+pad+i*mm.rowH, bw-pad, l, c)
	}
}

func (s *state) rangeText(start, end uint32) string {
	return s.tr.TF("memmap_range", map[string]any{
		"Start": fmt.Sprintf("%04X", start), "End": fmt.Sprintf("%04X", end-1), "Size": end - start})
}

// ---- input ----

// memmapEvents handles the pointer and keys of the last frame.
func (s *state) memmapEvents(gtx layout.Context) {
	mm := &s.mm
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &mm.tag},
			pointer.Filter{
				Target:  &mm.tag,
				Kinds:   pointer.Press | pointer.Release | pointer.Move | pointer.Drag | pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Scroll,
				ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
			},
			key.Filter{Focus: &mm.tag, Name: key.NameEscape},
			key.Filter{Focus: &mm.tag, Name: key.NameHome},
		)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			switch ev.Name {
			case key.NameEscape:
				s.toggleMemmap()
				return
			case key.NameHome:
				mm.lo, mm.hi = 0, mm.mach.Memory.Size
			}
		case pointer.Event:
			s.memmapPointer(gtx, ev)
			if !mm.visible {
				return
			}
		}
	}
}

func (s *state) memmapPointer(gtx layout.Context, ev pointer.Event) {
	mm := &s.mm
	m := mm.m
	pos := ev.Position.Round()
	switch ev.Kind {
	case pointer.Leave, pointer.Cancel:
		mm.hoverOn, mm.hover = false, -1
		mm.press = memmapPress{}
		return
	case pointer.Enter, pointer.Move, pointer.Drag, pointer.Press, pointer.Scroll, pointer.Release:
		mm.hoverOn, mm.hoverAt = true, pos
	}
	if m == nil {
		return
	}
	inBar := pos.In(mm.bar)
	if !mm.press.active {
		mm.hover = -1
		if inBar {
			mm.hover = m.At(mm.addrAt(pos.X, mm.bar))
		}
	}
	switch ev.Kind {
	case pointer.Press:
		gtx.Execute(key.FocusCmd{Tag: &mm.tag})
		if ev.Buttons != pointer.ButtonPrimary {
			return
		}
		for _, c := range mm.chips {
			if pos.In(c.r) {
				c.act()
				return
			}
		}
		switch {
		case pos.In(mm.over):
			size := int64(mm.mach.Memory.Size)
			mm.centre(uint32(int64(pos.X-mm.over.Min.X) * size / int64(max(mm.over.Dx(), 1))))
		case inBar && mm.hover >= 0:
			mm.note = ""
			mm.press = memmapPress{active: true, seg: mm.hover, startX: pos.X, grab: mm.addrAt(pos.X, mm.bar)}
		}
	case pointer.Drag:
		p := &mm.press
		if !p.active {
			if pos.In(mm.over) && ev.Buttons == pointer.ButtonPrimary {
				size := int64(mm.mach.Memory.Size)
				mm.centre(uint32(int64(pos.X-mm.over.Min.X) * size / int64(max(mm.over.Dx(), 1))))
			}
			return
		}
		if !p.dragging && abs(pos.X-p.startX) < gtx.Dp(4) {
			return
		}
		p.dragging = true
		sg := m.Segments[p.seg]
		cur := mm.addrAt(pos.X, mm.bar)
		to := int64(sg.Start) + int64(cur) - int64(p.grab)
		to = min(max(to, 0), int64(mm.mach.Memory.Size)-int64(sg.Size()))
		p.to = uint32(to)
	case pointer.Release:
		p := mm.press
		mm.press = memmapPress{}
		if !p.active || p.seg >= len(m.Segments) {
			return
		}
		if p.dragging {
			s.memmapDrag(p.seg, p.to)
		} else {
			s.memmapOpen(m.Segments[p.seg])
		}
	case pointer.Scroll:
		if !inBar && !pos.In(mm.over) {
			return
		}
		f := 0.8
		if ev.Scroll.Y > 0 {
			f = 1.25
		}
		anchor := mm.addrAt(pos.X, mm.bar)
		if !inBar {
			anchor = mm.lo + uint32(mm.span()/2)
		}
		mm.zoom(f, anchor)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// wrapWords breaks s at spaces into at most n lines of at most cols runes; the
// last line takes the rest (the caller's clip cuts it if it is still too long).
func wrapWords(s string, cols, n int) []string {
	var out []string
	for len(out) < n-1 {
		r := []rune(s)
		if len(r) <= cols {
			break
		}
		cut := cols
		for cut > 0 && r[cut] != ' ' {
			cut--
		}
		if cut == 0 {
			cut = cols
		}
		out = append(out, strings.TrimRight(string(r[:cut]), " "))
		s = strings.TrimLeft(string(r[cut:]), " ")
	}
	return append(out, s)
}
