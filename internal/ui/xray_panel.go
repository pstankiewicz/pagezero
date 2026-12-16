package ui

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"pagezero/internal/ide"
	"pagezero/internal/m6502"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"pagezero/internal/vicii"
)

// The Frame X-ray panel: the grid (one row per raster line, one column per
// cycle; pan with the mouse or the wheel, zoom with Cmd/Ctrl and the wheel or
// + and -, fit with 0), the legend with the numbers of the frame and the
// details of the selected cycle in a side list, so the keyboard and a screen
// reader reach everything the colours say. Nothing is drawn while the panel
// is hidden.

const (
	xrayPanelDp   = 400
	xrayWideDp    = 700
	xrayMinCell   = 1.5
	xrayMaxCell   = 24.0
	xrayAspect    = 0.7 // height of a cell relative to its width
	xrayTextSp    = unit.Sp(12)
	xrayDoubleGap = 400 * time.Millisecond
)

// xrayGeo is where things were in the last frame (panel coordinates).
type xrayGeo struct {
	size    image.Point
	canvas  image.Rectangle // grid with its rulers
	grid    image.Rectangle // the cells' window
	side    image.Rectangle
	cw, ch  float32 // pixels of a cell
	rows    []xrayRow
	rowH    int
	texts   []string
	clickAt time.Time
	clickL  int
	clickX  int
	tipRows int // lines of the tooltip drawn, for the tests
	marks   int // overlay marks drawn, for the tests
}

func (x *xrayState) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: &x.tag},
		pointer.Filter{Target: &x.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave,
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NameHome, key.NameEnd,
		key.NamePageUp, key.NamePageDown, key.NameReturn, key.NameEnter, key.NameEscape, "+", "-", "=", "0", "F", "T", "1", "2", "3", "4", "5"} {
		fs = append(fs, key.Filter{Focus: &x.tag, Name: n, Optional: key.ModShift})
	}
	return fs
}

// xrayCellAt is the cell under a panel point (line from 0, cycle from 1), or
// false when it is not over a cell.
func (s *state) xrayCellAt(p image.Point) (line, cyc int, ok bool) {
	x := &s.xray
	g := &x.geo
	if x.fr == nil || !p.In(g.grid) || g.cw <= 0 || g.ch <= 0 {
		return 0, 0, false
	}
	cx := int((float32(p.X-g.grid.Min.X) - x.panX) / g.cw)
	cy := int((float32(p.Y-g.grid.Min.Y) - x.panY) / g.ch)
	if float32(p.X-g.grid.Min.X) < x.panX || float32(p.Y-g.grid.Min.Y) < x.panY {
		return 0, 0, false
	}
	if cx < 0 || cy < 0 || cx >= x.fr.Timing.Cycles || cy >= x.fr.Timing.Lines {
		return 0, 0, false
	}
	return cy, cx + 1, true
}

func (s *state) xrayZoomBy(factor float32, around image.Point) {
	x := &s.xray
	nz := min(max(x.cell*factor, xrayMinCell), xrayMaxCell)
	if nz == x.cell {
		return
	}
	g := &x.geo
	k := nz / x.cell
	px, py := float32(around.X-g.grid.Min.X), float32(around.Y-g.grid.Min.Y)
	x.panX = px - (px-x.panX)*k
	x.panY = py - (py-x.panY)*k
	x.cell = nz
}

// xraySelect makes a cell the selected one, clamped to the frame.
func (s *state) xraySelect(line, cyc int, reveal bool) {
	x := &s.xray
	if x.fr == nil {
		return
	}
	t := x.fr.Timing
	x.selOK = true
	x.selLine = min(max(line, 0), t.Lines-1)
	x.selX = min(max(cyc, 1), t.Cycles)
	x.sideTop = 0
	if reveal {
		x.revealReq = true
	}
	s.status = s.xrayCellStatus(x.selLine, x.selX)
}

// xrayCellStatus is the one line the status bar says about a cell.
func (s *state) xrayCellStatus(line, cyc int) string {
	x := &s.xray
	return s.tr.TF("xray_status", map[string]any{"Line": line, "X": cyc, "Owner": s.xrayOwnerName(x.fr.OwnerAt(line, cyc))})
}

// xrayStep shows the previous or the next frame.
func (s *state) xrayStep(d int) {
	x := &s.xray
	n := min(max(x.frame+d, 0), maxXrayFrame)
	if n == x.frame {
		return
	}
	x.frame = n
	s.xrayReload()
}

func (s *state) xrayToggleTiming() {
	s.xray.ntsc = !s.xray.ntsc
	s.xray.selOK = false
	s.xrayReload()
}

func (s *state) xrayToggleLayer(i int) {
	if i < 0 || i >= xrayNumLayers {
		return
	}
	s.xray.layers ^= 1 << i
	s.status = s.tr.TF("xray_layer_status", map[string]any{"Name": s.xrayLayerName(i), "On": s.onOff(s.xray.layers&(1<<i) != 0)})
}

func (s *state) onOff(on bool) string {
	if on {
		return s.tr.T("xray_on")
	}
	return s.tr.T("xray_off")
}

// xrayJump opens the source of the instruction in the selected cycle.
func (s *state) xrayJump() {
	x := &s.xray
	if x.fr == nil || !x.selOK {
		return
	}
	in := x.fr.Instr(x.selLine, x.selX)
	if in == nil {
		s.status = s.tr.T("xray_nosrc_cycle")
		return
	}
	file, line, ok := x.loc.at(in.PC)
	if !ok {
		s.status = s.tr.TF("xray_nosrc", map[string]any{"PC": xhex(in.PC)})
		return
	}
	s.openFileLine(file, line, 0)
}

func xhex(v uint16) string { return "$" + hex4(v) }

func (s *state) xrayEvents(gtx layout.Context) {
	x := &s.xray
	for {
		ev, ok := gtx.Event(x.filters()...)
		if !ok {
			break
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			s.xrayKey(ev)
		case pointer.Event:
			if s.xrayPointer(ev, gtx.Now) {
				gtx.Execute(key.FocusCmd{Tag: &x.tag})
			}
		}
	}
}

// xrayPointer handles a pointer event (the position in panel coordinates)
// and says whether the panel should take the keyboard focus.
func (s *state) xrayPointer(ev pointer.Event, now time.Time) (focus bool) {
	x := &s.xray
	g := &x.geo
	pos := ev.Position.Round()
	switch ev.Kind {
	case pointer.Leave, pointer.Cancel:
		x.hoverOK = false
		x.drag = false
	case pointer.Enter, pointer.Move:
		s.xrayHover(pos)
	case pointer.Release:
		if x.drag && !x.dragMoved {
			if l, c, ok := s.xrayCellAt(pos); ok {
				double := l == g.clickL && c == g.clickX && now.Sub(g.clickAt) < xrayDoubleGap
				g.clickL, g.clickX, g.clickAt = l, c, now
				s.xraySelect(l, c, false)
				if double {
					x.jumpReq = true
				}
			}
		}
		x.drag = false
	case pointer.Press:
		focus = true
		if ev.Buttons == pointer.ButtonPrimary && pos.In(g.grid) {
			x.drag, x.dragMoved = true, false
			x.dragLast = [2]float32{float32(pos.X), float32(pos.Y)}
		}
	case pointer.Drag:
		s.xrayHover(pos)
		if x.drag {
			dx, dy := float32(pos.X)-x.dragLast[0], float32(pos.Y)-x.dragLast[1]
			if x.dragMoved || dx*dx+dy*dy > 16 {
				x.panX += dx
				x.panY += dy
				x.dragLast = [2]float32{float32(pos.X), float32(pos.Y)}
				x.dragMoved = true
			}
		}
	case pointer.Scroll:
		switch {
		case pos.In(g.side):
			if ev.Scroll.Y > 0 {
				x.sideTop += 3
			} else if ev.Scroll.Y < 0 {
				x.sideTop -= 3
			}
		case pos.In(g.canvas):
			if ev.Modifiers.Contain(key.ModShortcut) {
				if ev.Scroll.Y > 0 {
					s.xrayZoomBy(0.87, pos)
				} else if ev.Scroll.Y < 0 {
					s.xrayZoomBy(1.15, pos)
				}
			} else {
				x.panX -= ev.Scroll.X
				x.panY -= ev.Scroll.Y
			}
		}
	}
	return focus
}

func (s *state) xrayHover(pos image.Point) {
	x := &s.xray
	if l, c, ok := s.xrayCellAt(pos); ok {
		x.hoverOK, x.hoverLine, x.hoverX, x.hoverAt = true, l, c, [2]int{pos.X, pos.Y}
		return
	}
	x.hoverOK = false
}

func (s *state) xrayKey(ev key.Event) {
	x := &s.xray
	g := &x.geo
	mid := g.grid.Min.Add(g.grid.Size().Div(2))
	step := 1
	if ev.Modifiers.Contain(key.ModShift) {
		step = 10
	}
	cur := func() (int, int) {
		if !x.selOK {
			return 0, 1
		}
		return x.selLine, x.selX
	}
	switch ev.Name {
	case key.NameEscape:
		if x.busy {
			s.xrayCancel()
		} else {
			x.closeReq = true
		}
	case key.NameUpArrow, key.NameDownArrow:
		l, c := cur()
		d := step
		if ev.Name == key.NameUpArrow {
			d = -step
		}
		s.xraySelect(l+d, c, true)
	case key.NameLeftArrow, key.NameRightArrow:
		l, c := cur()
		if x.fr == nil {
			return
		}
		d := step
		if ev.Name == key.NameLeftArrow {
			d = -step
		}
		c += d
		n := x.fr.Timing.Cycles
		for c < 1 && l > 0 {
			c, l = c+n, l-1
		}
		for c > n && l < x.fr.Timing.Lines-1 {
			c, l = c-n, l+1
		}
		s.xraySelect(l, c, true)
	case key.NameHome:
		l, _ := cur()
		s.xraySelect(l, 1, true)
	case key.NameEnd:
		l, _ := cur()
		s.xraySelect(l, 1<<20, true)
	case key.NamePageUp:
		s.xrayStep(-1)
	case key.NamePageDown:
		s.xrayStep(1)
	case key.NameReturn, key.NameEnter:
		x.jumpReq = true
	case "+", "=":
		s.xrayZoomBy(1.25, mid)
	case "-":
		s.xrayZoomBy(0.8, mid)
	case "0", "F":
		x.fitReq = true
	case "T":
		s.xrayToggleTiming()
	case "1", "2", "3", "4", "5":
		s.xrayToggleLayer(int(ev.Name[0] - '1'))
	}
}

// xrayCancel stops the run that is going.
func (s *state) xrayCancel() {
	if s.xray.cancel != nil {
		s.xray.cancel()
	}
}

// xrayFrame runs what the panel asked for: closing and opening a source.
func (s *state) xrayFrame() {
	x := &s.xray
	if !x.visible {
		return
	}
	if x.closeReq {
		x.closeReq = false
		x.visible = false
		s.xrayCancel()
		s.focus = true
		return
	}
	if x.jumpReq {
		x.jumpReq = false
		s.xrayJump()
	}
}

func (s *state) xrayOwnerName(o vicii.Owner) string {
	switch o {
	case vicii.OwnerCPU:
		return s.tr.T("xray_own_cpu_read")
	case vicii.OwnerCPUWrite:
		return s.tr.T("xray_own_cpu_write")
	case vicii.OwnerBadline:
		return s.tr.T("xray_own_badline")
	case vicii.OwnerSprite:
		return s.tr.T("xray_own_sprite")
	}
	return s.tr.T("xray_own_none")
}

func (s *state) xrayLayerName(i int) string {
	switch i {
	case 0:
		return s.tr.T("xray_layer_badlines")
	case 1:
		return s.tr.T("xray_layer_sprites")
	case 2:
		return s.tr.T("xray_layer_border")
	case 3:
		return s.tr.T("xray_layer_irq")
	}
	return s.tr.T("xray_layer_writes")
}

// xrayColour is the colour of an owner: tokens of the active theme, kept at
// 3:1 on the grid's background (theme.XrayOwners).
func xrayColour(o vicii.Owner) color.NRGBA {
	c := theme.XrayOwners(tok())
	if int(o) < len(c) {
		return c[o]
	}
	return c[len(c)-1]
}

// xrayPattern draws the second cue of an owner, besides its hue: a small
// shape in the lower right of the cell (a dot for a read, a bar for a write,
// an upright bar for a bad line, a cross for sprite data, nothing for
// nobody). It is drawn when the cell is big enough to hold it.
func xrayPattern(gtx layout.Context, r image.Rectangle, o vicii.Owner, ink color.NRGBA) {
	for _, pr := range xrayPatternRects(r, o) {
		fill(gtx, pr, ink)
	}
}

// xrayPatternRects is the shape of an owner's pattern in a cell.
func xrayPatternRects(r image.Rectangle, o vicii.Owner) []image.Rectangle {
	if r.Dx() < 6 || r.Dy() < 6 {
		return nil
	}
	u := max(r.Dx()/6, 1)
	vu := max(r.Dy()/6, 1)
	cx, cy := r.Max.X-3*u, r.Max.Y-3*vu
	dot := image.Rect(cx-u, cy-vu, cx+u, cy+vu)
	hbar := image.Rect(cx-2*u, cy-vu/2, cx+2*u, cy+vu/2+1)
	vbar := image.Rect(cx-u/2, cy-2*vu, cx+u/2+1, cy+2*vu)
	switch o {
	case vicii.OwnerCPU:
		return []image.Rectangle{dot}
	case vicii.OwnerCPUWrite:
		return []image.Rectangle{hbar}
	case vicii.OwnerBadline:
		return []image.Rectangle{vbar}
	case vicii.OwnerSprite:
		return []image.Rectangle{hbar, vbar}
	}
	return nil
}

func (s *state) xrayAccess(a vicii.Access) string {
	n := map[string]any{"N": a.Sprite}
	switch a.Kind {
	case vicii.AccIdle:
		return s.tr.T("xray_acc_idle")
	case vicii.AccRefresh:
		return s.tr.T("xray_acc_refresh")
	case vicii.AccG:
		return s.tr.T("xray_acc_g")
	case vicii.AccC:
		return s.tr.T("xray_acc_c")
	case vicii.AccP:
		return s.tr.TF("xray_acc_p", n)
	case vicii.AccS:
		return s.tr.TF("xray_acc_s", n)
	case vicii.AccHold:
		return s.tr.T("xray_acc_hold")
	}
	return s.tr.T("xray_acc_none")
}

func (s *state) lowHigh(low bool) string {
	if low {
		return s.tr.T("xray_low")
	}
	return s.tr.T("xray_high")
}

// xrayDescribe says in words what a cycle holds: the bus, the VIC's accesses,
// the instruction and its source, and the flags and writes of the cycle.
func (s *state) xrayDescribe(line, cyc int) []string {
	x := &s.xray
	if x.fr == nil {
		return nil
	}
	c := x.fr.At(line, cyc)
	if c == nil {
		return nil
	}
	var out []string
	out = append(out, s.tr.TF("xray_cell_pos", map[string]any{"Line": line, "Hex": fmt.Sprintf("%02X", line&0xFF), "X": cyc}))
	o := x.fr.OwnerAt(line, cyc)
	switch o {
	case vicii.OwnerCPU:
		out = append(out, s.tr.TF("xray_cell_cpu_read", map[string]any{"Addr": xhex(c.Addr)}))
	case vicii.OwnerCPUWrite:
		out = append(out, s.tr.TF("xray_cell_cpu_write", map[string]any{"Addr": xhex(c.Addr)}))
	default:
		out = append(out, s.xrayOwnerName(o))
	}
	v := &c.VIC
	out = append(out, s.tr.TF("xray_cell_vic", map[string]any{"P1": s.xrayAccess(v.Ph1), "P2": s.xrayAccess(v.Ph2)}))
	out = append(out, s.tr.TF("xray_cell_ba", map[string]any{"BA": s.lowHigh(v.BALow), "AEC": s.lowHigh(v.AECLow)}))
	if in := x.fr.Instr(line, cyc); in != nil {
		if in.Interrupt {
			out = append(out, s.tr.TF("xray_cell_irqentry", map[string]any{"PC": xhex(in.PC)}))
		} else {
			out = append(out, s.tr.TF("xray_cell_instr", map[string]any{"Mn": m6502.Lookup(in.Opcode).Mnemonic, "PC": xhex(in.PC)}))
		}
		if file, ln, ok := x.loc.at(in.PC); ok {
			out = append(out, file+":"+strconv.Itoa(ln))
		} else {
			out = append(out, s.tr.T("xray_cell_nosrc"))
		}
	}
	if v.Has(vicii.FlagBadline) {
		out = append(out, s.tr.T("xray_cell_f_badline"))
	}
	if v.Has(vicii.FlagRasterIRQ) {
		out = append(out, s.tr.T("xray_cell_f_raster"))
	}
	switch {
	case v.Has(vicii.FlagVBorder):
		out = append(out, s.tr.T("xray_cell_f_vborder"))
	case v.Has(vicii.FlagMainBorder):
		out = append(out, s.tr.T("xray_cell_f_border"))
	}
	for _, w := range x.fr.WritesAt(line, cyc) {
		out = append(out, s.tr.TF("xray_cell_write", map[string]any{"Reg": fmt.Sprintf("$D0%02X", w.Reg), "Val": fmt.Sprintf("$%02X", w.Value)}))
	}
	return out
}

// layoutXray draws the panel.
func (s *state) layoutXray(gtx layout.Context) layout.Dimensions {
	x := &s.xray
	g := &x.geo
	W := gtx.Constraints.Max.X
	H := min(gtx.Dp(xrayPanelDp), gtx.Constraints.Max.Y*65/100)
	size := image.Pt(W, H)
	g.size = size
	if x.focusReq {
		x.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &x.tag})
	}
	s.xrayFrame()
	if !x.visible {
		return layout.Dimensions{}
	}
	s.xrayEvents(gtx)
	g.texts = g.texts[:0]
	g.marks, g.tipRows = 0, 0
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	t := tok()
	fill(gtx, image.Rectangle{Max: size}, t.Base)
	fill(gtx, image.Rect(0, 0, W, 1), t.Border)
	panelSem(s.tr.T("a11y_xray"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &x.tag)

	pad := gtx.Dp(8)
	bh := kit.Height(gtx, kit.Small)
	gap := gtx.Dp(6)
	y := gtx.Dp(4)
	ic := kit.IconSize(gtx, kit.Small)
	icons.Draw(gtx.Ops, icons.ScanLine, image.Rect(pad, y+(bh-ic)/2, pad+ic, y+(bh-ic)/2+ic), t.Accent)
	cx := W - pad
	refresh := btnSpec{icon: icons.RefreshCw, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("xray_refresh"), cmd: ide.CmdXrayRefresh}
	cancel := func() {}
	if x.busy {
		refresh.icon, refresh.tip, refresh.cmd = icons.X, s.tr.T("xray_cancel"), ""
		cancel = s.xrayCancel
	}
	for _, b := range []struct {
		st  *btnState
		sp  btnSpec
		act func()
	}{
		{&x.closeBtn, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("xray_close")}, func() { x.closeReq = true }},
		{&x.zoomInBtn, btnSpec{icon: icons.ZoomIn, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("xray_zoom_in")}, func() { s.xrayZoomBy(1.25, g.grid.Min.Add(g.grid.Size().Div(2))) }},
		{&x.zoomOutBtn, btnSpec{icon: icons.ZoomOut, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("xray_zoom_out")}, func() { s.xrayZoomBy(0.8, g.grid.Min.Add(g.grid.Size().Div(2))) }},
		{&x.fitBtn, btnSpec{icon: icons.Maximize, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("xray_fit")}, func() { x.fitReq = true }},
		{&x.refreshBtn, refresh, func() {
			if x.busy {
				cancel()
			} else {
				s.runCommand(ide.CmdXrayRefresh)
			}
		}},
	} {
		r := image.Rect(cx-bh, y, cx, y+bh)
		if r.Min.X < pad+ic+gtx.Dp(80) {
			break // too narrow: the keys and the palette have it
		}
		if s.btn(gtx, b.st, r, b.sp) {
			b.act()
		}
		cx = r.Min.X - gap
	}
	title := s.tr.T("xray_title")
	s.drawText(gtx, image.Pt(pad+ic+gtx.Dp(6), y+s.vcenter(gtx, shellTextSp, bh)), title, shellTextSp, t.Text, max(cx-pad-ic-gtx.Dp(6), 0))
	y += bh + gap

	// The controls wrap onto more rows when the panel is narrow.
	type ctl struct {
		st  *btnState
		sp  btnSpec
		act func()
	}
	var ctls []ctl
	ctls = append(ctls, ctl{&x.prevBtn, btnSpec{icon: icons.ChevronLeft, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("xray_prev"), off: x.frame == 0}, func() { s.xrayStep(-1) }})
	frameTxt := s.tr.TF("xray_frame", map[string]any{"N": x.frame})
	frameW := s.textW(gtx, frameTxt, xrayTextSp) + gap
	ctls = append(ctls, ctl{nil, btnSpec{label: frameTxt}, nil})
	ctls = append(ctls, ctl{&x.nextBtn, btnSpec{icon: icons.ChevronRight, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("xray_next"), off: x.frame >= maxXrayFrame}, func() { s.xrayStep(1) }})
	timing := "PAL"
	if x.ntsc {
		timing = "NTSC"
	}
	ctls = append(ctls, ctl{&x.timingBtn, btnSpec{label: timing, variant: kit.Secondary, size: kit.Small, tip: s.tr.T("xray_timing_tip")}, s.xrayToggleTiming})
	for i := 0; i < xrayNumLayers; i++ {
		i := i
		name := s.xrayLayerName(i)
		ctls = append(ctls, ctl{&x.layerBtns[i], btnSpec{label: name, variant: kit.Toggle, size: kit.Small, on: x.layers&(1<<i) != 0,
			tip: s.tr.TF("xray_layer_tip", map[string]any{"Name": name, "Key": i + 1})}, func() { s.xrayToggleLayer(i) }})
	}
	px := pad
	for _, c := range ctls {
		w := frameW
		if c.st != nil {
			w = s.btnW(gtx, c.sp)
		}
		if px+w > W-pad && px > pad {
			px = pad
			y += bh + gap/2
		}
		if c.st == nil {
			s.drawText(gtx, image.Pt(px, y+s.vcenter(gtx, xrayTextSp, bh)), frameTxt, xrayTextSp, t.Text, w)
			g.texts = append(g.texts, frameTxt)
		} else if s.btn(gtx, c.st, image.Rect(px, y, px+w, y+bh), c.sp) {
			c.act()
		}
		px += w + gap/2
	}
	y += bh + gap
	info := s.xrayInfoText()
	infoLines := s.wrapW(gtx, info, xrayTextSp, W-2*pad, 2)
	ilh := s.textH(gtx, xrayTextSp)
	for i, ln := range infoLines {
		s.drawText(gtx, image.Pt(pad, y+s.vcenter(gtx, xrayTextSp, bh)+i*ilh), ln, xrayTextSp, t.TextSecondary, W-2*pad)
	}
	g.texts = append(g.texts, info)
	y += bh + gap/2 + max(len(infoLines)-1, 0)*ilh

	body := image.Rect(0, y, W, H)
	sideW := gtx.Dp(290)
	if W >= gtx.Dp(xrayWideDp) {
		g.canvas = image.Rect(0, body.Min.Y, W-sideW, body.Max.Y)
		g.side = image.Rect(g.canvas.Max.X, body.Min.Y, W, body.Max.Y)
	} else {
		split := body.Min.Y + body.Dy()*60/100
		g.canvas = image.Rect(0, body.Min.Y, W, split)
		g.side = image.Rect(0, split, W, body.Max.Y)
	}
	s.xrayCanvas(gtx)
	s.xraySide(gtx)
	s.xrayTooltip(gtx)
	if x.busy {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(80 * time.Millisecond)})
	}
	return layout.Dimensions{Size: size}
}

// xrayInfoText says what the picture is: the model note, the source.
func (s *state) xrayInfoText() string {
	x := &s.xray
	switch {
	case x.rec == nil:
		return s.tr.T("xray_note")
	case x.tool != "":
		return s.tr.TF("xray_summary_build", map[string]any{"Tool": x.tool, "Chip": x.fr.Timing.Variant.String()})
	}
	return s.tr.TF("xray_summary", map[string]any{"File": x.doc, "Chip": x.fr.Timing.Variant.String()})
}

func (s *state) xrayMessage(gtx layout.Context, r image.Rectangle, msgs ...string) {
	pad := gtx.Dp(12)
	y := r.Min.Y + gtx.Dp(6)
	for _, m := range msgs {
		y += s.varsWrap(gtx, image.Pt(r.Min.X+pad, y), r.Dx()-2*pad, m, tok().TextSecondary) + gtx.Dp(6)
		s.xray.geo.texts = append(s.xray.geo.texts, m)
	}
}

func (s *state) xrayCanvas(gtx layout.Context) {
	x := &s.xray
	g := &x.geo
	t := tok()
	cv := g.canvas
	st := clip.Rect(cv).Push(gtx.Ops)
	defer st.Pop()
	fill(gtx, cv, t.Base)
	outline(gtx, cv, t.Border)
	g.grid = image.Rectangle{}
	switch {
	case x.busy:
		p := int(x.prog.Load())
		msg := s.tr.TF("xray_working", map[string]any{"Pct": p / 10})
		s.xrayMessage(gtx, cv, msg)
		bar := image.Rect(cv.Min.X+gtx.Dp(12), cv.Min.Y+gtx.Dp(40), cv.Max.X-gtx.Dp(12), cv.Min.Y+gtx.Dp(46))
		fill(gtx, bar, t.Raised)
		fill(gtx, image.Rect(bar.Min.X, bar.Min.Y, bar.Min.X+bar.Dx()*p/1000, bar.Max.Y), t.Accent)
		if x.fr == nil {
			return
		}
	case x.fr == nil && x.cancelled:
		s.xrayMessage(gtx, cv, s.tr.T("xray_cancelled"), s.tr.T("xray_empty"))
		return
	case x.fr == nil && x.whyNone == "xray_err_asm":
		s.xrayMessage(gtx, cv, s.tr.T("xray_err_asm"))
		return
	case x.fr == nil && x.whyNone == "xray_err_run":
		s.xrayMessage(gtx, cv, s.tr.T("xray_err_run"))
		return
	case x.fr == nil:
		s.xrayMessage(gtx, cv, s.tr.T("xray_empty"), s.tr.T("xray_note"))
		return
	}
	if x.fr == nil {
		return
	}
	fr := x.fr
	tm := fr.Timing
	lh := s.textH(gtx, unit.Sp(10))
	gutter := s.textW(gtx, "888", unit.Sp(10)) + gtx.Dp(10)
	head := lh + gtx.Dp(2)
	g.grid = image.Rect(cv.Min.X+gutter, cv.Min.Y+head, cv.Max.X-1, cv.Max.Y-1)
	if g.grid.Dx() < 10 || g.grid.Dy() < 10 {
		return
	}
	dp := float32(gtx.Dp(1))
	if x.fitReq {
		x.fitReq = false
		x.cell = min(max(float32(g.grid.Dx())/(dp*float32(tm.Cycles)), xrayMinCell), xrayMaxCell)
		x.panX, x.panY = 0, 0
		x.revealReq = x.selOK
	}
	g.cw, g.ch = x.cell*dp, x.cell*dp*xrayAspect
	totW, totH := g.cw*float32(tm.Cycles), g.ch*float32(tm.Lines)
	if x.revealReq && x.selOK {
		x.revealReq = false
		m := g.ch * 2
		top := float32(x.selLine) * g.ch
		if top+x.panY < m {
			x.panY = m - top
		} else if top+g.ch+x.panY > float32(g.grid.Dy())-m {
			x.panY = float32(g.grid.Dy()) - m - top - g.ch
		}
		left := float32(x.selX-1) * g.cw
		if left+x.panX < m {
			x.panX = m - left
		} else if left+g.cw+x.panX > float32(g.grid.Dx())-m {
			x.panX = float32(g.grid.Dx()) - m - left - g.cw
		}
	}
	// The grid may not leave its window: at least a quarter stays in.
	x.panX = min(max(x.panX, float32(g.grid.Dx())/4-totW), float32(g.grid.Dx())*3/4)
	x.panY = min(max(x.panY, float32(g.grid.Dy())/4-totH), float32(g.grid.Dy())*3/4)

	// Rulers.
	cwi := max(int(g.cw), 1)
	tw := s.textW(gtx, "88", unit.Sp(10)) + gtx.Dp(4)
	stepX := 1
	for stepX*cwi < tw {
		stepX *= 5
		if stepX == 5 {
			stepX = 5
		}
	}
	rulerClip := clip.Rect(image.Rect(g.grid.Min.X, cv.Min.Y, g.grid.Max.X, g.grid.Min.Y)).Push(gtx.Ops)
	for c := 1; c <= tm.Cycles; c++ {
		if c != 1 && c%stepX != 0 {
			continue
		}
		px := g.grid.Min.X + int(x.panX+float32(c-1)*g.cw)
		s.drawText(gtx, image.Pt(px, cv.Min.Y), strconv.Itoa(c), unit.Sp(10), t.TextSecondary, tw*2)
	}
	rulerClip.Pop()
	chi := max(int(g.ch), 1)
	stepY := 1
	for _, v := range []int{1, 2, 5, 10, 25, 50} {
		stepY = v
		if v*chi >= lh {
			break
		}
	}
	gutterClip := clip.Rect(image.Rect(cv.Min.X, g.grid.Min.Y, g.grid.Min.X, g.grid.Max.Y)).Push(gtx.Ops)
	l0 := max(int(-x.panY/g.ch), 0)
	l1 := min(int((float32(g.grid.Dy())-x.panY)/g.ch)+1, tm.Lines)
	for l := l0; l < l1; l++ {
		py := g.grid.Min.Y + int(x.panY+float32(l)*g.ch)
		if l%stepY == 0 {
			s.drawText(gtx, image.Pt(cv.Min.X+gtx.Dp(2), py), strconv.Itoa(l), unit.Sp(10), t.TextSecondary, gutter)
		}
		if x.layers&xrayBadlines != 0 && fr.At(l, 14).VIC.Has(vicii.FlagBadline) {
			fill(gtx, image.Rect(g.grid.Min.X-gtx.Dp(3), py, g.grid.Min.X-1, py+max(chi-1, 1)), t.Hue.Orange)
			g.marks++
		}
	}
	gutterClip.Pop()

	// The cells.
	gridClip := clip.Rect(g.grid).Push(gtx.Ops)
	defer gridClip.Pop()
	gapPx := 0
	if g.cw >= 5*dp && g.ch >= 4*dp {
		gapPx = 1
	}
	detail := g.cw >= 5*dp && g.ch >= 4*dp
	c0 := max(int(-x.panX/g.cw), 0)
	c1 := min(int((float32(g.grid.Dx())-x.panX)/g.cw)+1, tm.Cycles)
	for l := l0; l < l1; l++ {
		py := g.grid.Min.Y + int(x.panY+float32(l)*g.ch)
		py2 := g.grid.Min.Y + int(x.panY+float32(l+1)*g.ch)
		for c := c0; c < c1; {
			o := fr.OwnerAt(l, c+1)
			e := c + 1
			for e < c1 && fr.OwnerAt(l, e+1) == o {
				e++
			}
			px := g.grid.Min.X + int(x.panX+float32(c)*g.cw)
			px2 := g.grid.Min.X + int(x.panX+float32(e)*g.cw)
			fill(gtx, image.Rect(px, py, px2-gapPx, py2-gapPx), xrayColour(o))
			c = e
		}
		if detail {
			s.xrayMarks(gtx, l, c0, c1)
		}
	}
	// Selection and hover.
	cellRect := func(l, c int) image.Rectangle {
		px := g.grid.Min.X + int(x.panX+float32(c-1)*g.cw)
		py := g.grid.Min.Y + int(x.panY+float32(l)*g.ch)
		return image.Rect(px, py, px+max(int(g.cw), 2), py+max(int(g.ch), 2))
	}
	if x.hoverOK {
		outline(gtx, cellRect(x.hoverLine, x.hoverX), t.Text)
	}
	if x.selOK {
		// A two-tone ring: an ink that reads on the cell, the accent inside.
		r := cellRect(x.selLine, x.selX)
		ink := theme.XrayInk(t, xrayColour(fr.OwnerAt(x.selLine, x.selX)))
		outline(gtx, r, ink)
		outline(gtx, r.Inset(1), t.Accent)
		if r.Dx() > 6 && r.Dy() > 6 {
			outline(gtx, r.Inset(2), ink)
		}
		semOnly(gtx, g.grid, sem{label: s.xrayCellStatus(x.selLine, x.selX)})
	}
	g.texts = append(g.texts, s.xrayCellStatus(min(max(x.selLine, 0), tm.Lines-1), min(max(x.selX, 1), tm.Cycles)))
}

// xrayMarks draws the overlays of the cells of one line.
func (s *state) xrayMarks(gtx layout.Context, l, c0, c1 int) {
	x := &s.xray
	g := &x.geo
	t := tok()
	fr := x.fr
	if x.layers == 0 {
		return
	}
	bar := max(gtx.Dp(2), 1)
	for c := c0; c < c1; c++ {
		cy := fr.At(l, c+1)
		if cy == nil {
			continue
		}
		v := &cy.VIC
		px := g.grid.Min.X + int(x.panX+float32(c)*g.cw)
		py := g.grid.Min.Y + int(x.panY+float32(l)*g.ch)
		r := image.Rect(px, py, px+int(g.cw)-1, py+int(g.ch)-1)
		o := fr.OwnerAt(l, c+1)
		ink := theme.XrayInk(t, xrayColour(o))
		xrayPattern(gtx, r.Inset(bar), o, ink)
		if x.layers&xraySprites != 0 && (v.Ph1.Kind == vicii.AccP || v.Ph1.Kind == vicii.AccS || v.Ph2.Kind == vicii.AccS) {
			fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+bar), ink)
			g.marks++
		}
		if x.layers&xrayBorder != 0 && (v.Has(vicii.FlagMainBorder) || v.Has(vicii.FlagVBorder)) {
			col := t.Hue.Blue
			if v.Has(vicii.FlagVBorder) {
				col = t.Hue.Yellow
			}
			fill(gtx, image.Rect(r.Min.X, r.Max.Y-bar, r.Max.X, r.Max.Y), col)
			g.marks++
		}
		if x.layers&xrayIRQ != 0 {
			if v.Has(vicii.FlagRasterIRQ) {
				// Ink outside, red inside: it reads on every owner's cell.
				outline(gtx, r, ink)
				outline(gtx, r.Inset(1), t.Hue.Red)
				g.marks++
			}
			if in := fr.Instr(l, c+1); in != nil && in.Interrupt && in.Start == fr.Rec.FirstCycle+uint64(l*fr.Timing.Cycles+c) {
				fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Min.X+bar, r.Max.Y), t.Hue.Red)
				g.marks++
			}
		}
		if x.layers&xrayWrites != 0 && cy.CPU == vicii.CPUWrite && cy.Addr >= 0xD000 && cy.Addr < 0xD030 {
			cx, cyy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
			d := bar
			fill(gtx, image.Rect(cx-d, cyy-d, cx+d, cyy+d), t.Base)
			g.marks++
		}
	}
}

// xrayRowMaxLines caps the lines of one wrapped row of the side strip.
const xrayRowMaxLines = 6

// xraySideRows lists what the side strip shows.
func (s *state) xraySideRows() []xrayRow {
	x := &s.xray
	if x.fr == nil {
		return nil
	}
	var rows, cell []xrayRow
	if x.selOK {
		cell = append(cell, xrayRow{text: s.tr.T("xray_cell_head"), head: true})
		for _, d := range s.xrayDescribe(x.selLine, x.selX) {
			cell = append(cell, xrayRow{text: d})
		}
	} else {
		cell = append(cell, xrayRow{text: s.tr.T("xray_side_hint")})
	}
	// Below the grid (a narrow window) only the top of the strip is seen, so
	// the selected cycle comes first; beside it the legend leads.
	narrow := x.geo.side.Min.X == 0 && x.geo.side.Min.Y > x.geo.canvas.Min.Y
	if narrow {
		rows = append(rows, cell...)
	}
	rows = append(rows, xrayRow{text: s.tr.T("xray_legend"), head: true})
	for o := 0; o < vicii.NumOwners; o++ {
		n := x.stats.ByOwner[o]
		rows = append(rows, xrayRow{text: s.tr.TF("xray_legend_row", map[string]any{
			"Name": s.xrayOwnerName(vicii.Owner(o)), "N": n, "Pct": s.decimal(xrayPercent(n, x.stats.Cycles), -1)}), swatch: o + 1})
	}
	if !narrow {
		rows = append(rows, cell...)
	}
	rows = append(rows, xrayRow{text: s.tr.T("xray_frame_head"), head: true})
	rows = append(rows,
		xrayRow{text: s.xrayBadlinesText(x.stats.Badlines)},
		xrayRow{text: s.xrayIRQText(x.stats.IRQs)},
		xrayRow{text: s.xrayWritesText(x.stats.Writes)})
	return rows
}

func (s *state) xraySide(gtx layout.Context) {
	x := &s.xray
	g := &x.geo
	t := tok()
	r := g.side
	st := clip.Rect(r).Push(gtx.Ops)
	defer st.Pop()
	fill(gtx, r, t.Base)
	outline(gtx, r, t.Border)
	g.rows = s.xraySideRows()
	lh := s.textH(gtx, xrayTextSp)
	g.rowH = lh + gtx.Dp(2)*2
	pad := gtx.Dp(6)
	// Rows wrap by measured width (ux-principles 5.3); the scroll position
	// counts rows. A swatch row has less room for its text.
	lines := make([][]string, len(g.rows))
	heights := make([]int, len(g.rows))
	for i, row := range g.rows {
		w := r.Dx() - 2 - 2*pad
		if row.swatch > 0 {
			w -= gtx.Dp(18)
		}
		lines[i] = s.wrapW(gtx, row.text, xrayTextSp, w, xrayRowMaxLines)
		heights[i] = len(lines[i])*lh + gtx.Dp(2)*2
	}
	maxTop, used := len(g.rows)-1, pad
	for maxTop >= 0 && used+heights[maxTop] <= r.Dy() {
		used += heights[maxTop]
		maxTop--
	}
	x.sideTop = min(max(x.sideTop, 0), max(maxTop+1, 0))
	y := r.Min.Y + pad/2
	for i := x.sideTop; i < len(g.rows) && y < r.Max.Y; i++ {
		row := g.rows[i]
		rr := image.Rect(r.Min.X+1, y, r.Max.X-1, y+heights[i])
		y = rr.Max.Y
		col := t.Text
		if row.head {
			col = t.Accent
		}
		semOnly(gtx, rr, sem{label: row.text})
		tx := rr.Min.X + pad
		if row.swatch > 0 {
			sw := image.Rect(tx, rr.Min.Y+gtx.Dp(4), tx+gtx.Dp(12), rr.Min.Y+gtx.Dp(4)+lh-gtx.Dp(4))
			ow := vicii.Owner(row.swatch - 1)
			fill(gtx, sw, xrayColour(ow))
			xrayPattern(gtx, sw, ow, theme.XrayInk(t, xrayColour(ow)))
			outline(gtx, sw, t.Border)
			tx += gtx.Dp(18)
		}
		g.texts = append(g.texts, row.text)
		for li, ln := range lines[i] {
			s.drawText(gtx, image.Pt(tx, rr.Min.Y+gtx.Dp(2)+li*lh), ln, xrayTextSp, col, rr.Max.X-tx-pad)
		}
	}
}

// xrayTooltip describes the cell under the pointer.
func (s *state) xrayTooltip(gtx layout.Context) {
	x := &s.xray
	g := &x.geo
	if !x.hoverOK || x.fr == nil || x.drag && x.dragMoved {
		return
	}
	lines := s.xrayDescribe(x.hoverLine, x.hoverX)
	if len(lines) == 0 {
		return
	}
	t := tok()
	lh := s.textH(gtx, xrayTextSp)
	w := 0
	for _, l := range lines {
		w = max(w, s.textW(gtx, l, xrayTextSp))
	}
	pad := gtx.Dp(6)
	bw, bh := min(w+2*pad, g.size.X), len(lines)*lh+2*pad
	px, py := x.hoverAt[0]+gtx.Dp(14), x.hoverAt[1]+gtx.Dp(14)
	if px+bw > g.size.X {
		px = max(g.size.X-bw, 0)
	}
	if py+bh > g.size.Y {
		py = max(x.hoverAt[1]-bh-gtx.Dp(4), 0)
	}
	r := image.Rect(px, py, px+bw, py+bh)
	fill(gtx, r, t.Overlay)
	outline(gtx, r, t.Border)
	for i, l := range lines {
		c := t.Text
		if i > 0 {
			c = t.TextSecondary
		}
		s.drawText(gtx, image.Pt(px+pad, py+pad+i*lh), l, xrayTextSp, c, bw-2*pad)
	}
	g.tipRows = len(lines)
}

// The counts say "1 bad line", "2 bad lines", "5 bad lines" in the plural
// forms of the language; each key is written out as a literal.
func (s *state) xrayBadlinesText(n int) string {
	d := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("xray_stat_badlines_one", d)
	case 1:
		return s.tr.TF("xray_stat_badlines_few", d)
	}
	return s.tr.TF("xray_stat_badlines_many", d)
}

func (s *state) xrayIRQText(n int) string {
	d := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("xray_stat_irq_one", d)
	case 1:
		return s.tr.TF("xray_stat_irq_few", d)
	}
	return s.tr.TF("xray_stat_irq_many", d)
}

func (s *state) xrayWritesText(n int) string {
	d := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("xray_stat_writes_one", d)
	case 1:
		return s.tr.TF("xray_stat_writes_few", d)
	}
	return s.tr.TF("xray_stat_writes_many", d)
}
