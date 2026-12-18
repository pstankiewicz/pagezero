package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"pagezero/internal/varalloc"
)

// The Variables Map is a bottom panel: the 256 zero page cells as a 16 by 16
// grid coloured by owner (a group of the project's variables, the KERNAL,
// BASIC, free), and the list of the variables with their addresses. Hovering
// a cell says what lives there; a double click on a variable (or Enter) opens its
// declaration in vars.toml. While the panel is hidden nothing is drawn.

const (
	varsPanelDp = 300
	varsNarrow  = 560 // dp: below this the list goes under the grid
	varsTextSp  = unit.Sp(12)
)

// varsGeo is where things were in the last frame (panel coordinates).
type varsGeo struct {
	size       image.Point
	grid       image.Rectangle
	cell       int
	list       image.Rectangle
	rowH       int
	visibleRow int
	hoverAt    image.Point
	hoverOn    bool
	// lines are the texts drawn in the last frame, for the tests.
	tip []string
}

func (g *varsGeo) cellAt(p image.Point) int {
	if g.cell <= 0 || !p.In(g.grid) {
		return -1
	}
	cx, cy := (p.X-g.grid.Min.X)/g.cell, (p.Y-g.grid.Min.Y)/g.cell
	if cx > 15 || cy > 15 {
		return -1
	}
	return cy*16 + cx
}

func (g *varsGeo) rowAt(p image.Point, top int) int {
	if g.rowH <= 0 || !p.In(g.list) {
		return -1
	}
	return (p.Y-g.list.Min.Y)/g.rowH + top
}

// varsGroupColour is the colour of the variables of a group.
func varsGroupColour(i int) color.NRGBA {
	h := tok().Hue
	pal := []color.NRGBA{h.Blue, h.Green, h.Purple, h.Cyan, h.Orange, h.Yellow}
	return pal[i%len(pal)]
}

// varsCellColour is the fill of a zero page cell.
func (s *state) varsCellColour(l *varalloc.Layout, a int) color.NRGBA {
	c := l.ZP[a]
	switch {
	case len(c.Users) > 0:
		return varsGroupColour(l.GroupIndex(l.Vars[c.Users[0]].Group))
	case c.Sys == varalloc.OwnerCPU:
		return tok().Border
	case c.Sys == varalloc.OwnerKernal && c.Reserved:
		return theme.Mix(tok().Base, tok().Hue.Red, 0.55)
	case c.Sys == varalloc.OwnerBasic && c.Reserved:
		return theme.Mix(tok().Base, tok().Hue.Grey, 0.7)
	}
	return tok().Raised
}

// varsLegendEntry is one swatch of the legend.
type varsLegendEntry struct {
	txt string
	col color.NRGBA
}

// varsLegendEntries are the swatches of the legend: the fixed kinds of cells
// and one for each group of variables in use, in the colour the grid gives
// that group (both come from varsGroupColour of the group's index).
func (s *state) varsLegendEntries(l *varalloc.Layout) []varsLegendEntry {
	t := tok()
	out := []varsLegendEntry{
		{s.tr.T("vars_legend_free"), t.Raised},
		{s.tr.T("vars_legend_cpu"), t.Border},
		{s.tr.T("vars_legend_kernal"), theme.Mix(t.Base, t.Hue.Red, 0.55)},
		{s.tr.T("vars_legend_basic"), theme.Mix(t.Base, t.Hue.Grey, 0.7)},
	}
	var seen []int
	if l != nil {
		for _, v := range l.Vars {
			gi := l.GroupIndex(v.Group)
			if slices.Contains(seen, gi) {
				continue
			}
			seen = append(seen, gi)
			name := s.tr.T("vars_legend_vars")
			if g := l.Groups[min(gi, len(l.Groups)-1)]; g != "" {
				name = g
			}
			out = append(out, varsLegendEntry{name, varsGroupColour(gi)})
		}
	}
	if len(seen) == 0 {
		out = append(out, varsLegendEntry{s.tr.T("vars_legend_vars"), varsGroupColour(0)})
	}
	return out
}

// varsLegend draws (or, with draw false, only measures) what the colours of
// the grid mean: free, the processor port, KERNAL, BASIC and the user's
// variables, as swatches with names that wrap by measured width. It returns
// the height.
func (s *state) varsLegend(gtx layout.Context, p image.Point, w int, draw bool, l *varalloc.Layout) int {
	t := tok()
	lh := s.textH(gtx, varsTextSp)
	sq := lh - gtx.Dp(4)
	gap, sep := gtx.Dp(4), gtx.Dp(12)
	x, y := 0, 0
	for _, e := range s.varsLegendEntries(l) {
		txt := e.txt
		ew := sq + gap + s.textW(gtx, txt, varsTextSp)
		if x > 0 && x+ew > w {
			x, y = 0, y+lh+gtx.Dp(2)
		}
		if draw {
			sw := image.Rect(p.X+x, p.Y+y+gtx.Dp(2), p.X+x+sq, p.Y+y+gtx.Dp(2)+sq)
			fill(gtx, sw, e.col)
			outline(gtx, sw, t.Border)
			s.drawText(gtx, image.Pt(p.X+x+sq+gap, p.Y+y), txt, varsTextSp, t.TextSecondary, max(w-x-sq-gap, 0))
		}
		x += ew + sep
	}
	return y + lh
}

func (s *state) varsOwnerName(o varalloc.Owner) string {
	switch o {
	case varalloc.OwnerCPU:
		return s.tr.T("vars_owner_cpu")
	case varalloc.OwnerKernal:
		return s.tr.T("vars_owner_kernal")
	case varalloc.OwnerBasic:
		return s.tr.T("vars_owner_basic")
	}
	return s.tr.T("vars_owner_free")
}

// varsCellLines is the text for a zero page cell: what the hover shows.
func (s *state) varsCellLines(l *varalloc.Layout, a int) []string {
	c := l.ZP[a]
	name, text := varalloc.CellInfo(l.Machine, a, s.memLangTag())
	head := fmt.Sprintf("$%02X", a)
	if name != "" {
		head += " " + name
	}
	lines := []string{head}
	for _, u := range c.Users {
		v := l.Vars[u]
		lines = append(lines, s.tr.TF("vars_cell_var", map[string]any{"Name": v.Name, "Bytes": s.bytesText(v.Size), "Group": v.Group}))
	}
	switch {
	case c.Sys == varalloc.OwnerFree:
		lines = append(lines, s.tr.T("vars_owner_free"))
	case c.Reserved:
		lines = append(lines, s.varsOwnerName(c.Sys))
	default:
		lines = append(lines, s.tr.TF("vars_owner_notkept", map[string]any{"Owner": s.varsOwnerName(c.Sys)}))
	}
	if text != "" {
		lines = append(lines, text)
	}
	return lines
}

// varsRowText is a line of the list.
func (s *state) varsRowText(v varalloc.Var) string {
	addr := "-"
	if v.Placed {
		addr = fmt.Sprintf("$%04X", v.Addr)
		if v.Kind == varalloc.ZP {
			addr = fmt.Sprintf("$%02X", v.Addr)
		}
	}
	name := v.Name
	if name == "" {
		name = "?"
	}
	g := v.Group
	if g == "" {
		g = "-"
	}
	return fmt.Sprintf("%-16s %-5s %-3s %-6s %3d  %s", name, addr, v.Kind, v.Type, v.Size, g)
}

func (v *varsState) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: &v.tag},
		pointer.Filter{Target: &v.tag, Kinds: pointer.Press | pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd, key.NameReturn, key.NameEnter, key.NameEscape} {
		fs = append(fs, key.Filter{Focus: &v.tag, Name: n})
	}
	return fs
}

func (s *state) varsEvents(gtx layout.Context) {
	v := &s.vars
	n := s.varsRowCount()
	move := func(d int) {
		if n > 0 {
			v.sel = min(max(v.sel+d, 0), n-1)
			s.varsReveal()
		}
	}
	for {
		ev, ok := gtx.Event(v.filters()...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				move(-1)
			case key.NameDownArrow:
				move(1)
			case key.NameHome:
				v.sel = min(0, n-1)
				s.varsReveal()
			case key.NameEnd:
				v.sel = n - 1
				s.varsReveal()
			case key.NameReturn, key.NameEnter:
				v.jump = v.sel
			case key.NameEscape:
				v.closeReq = true
			}
		case pointer.Event:
			pos := ev.Position.Round()
			switch ev.Kind {
			case pointer.Leave, pointer.Cancel:
				v.geo.hoverOn, v.hover, v.hoverRow = false, -1, -1
				continue
			}
			v.geo.hoverOn, v.geo.hoverAt = true, pos
			v.hover = v.geo.cellAt(pos)
			v.hoverRow = v.geo.rowAt(pos, v.top)
			if v.hoverRow >= n {
				v.hoverRow = -1
			}
			switch ev.Kind {
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: &v.tag})
				if ev.Buttons == pointer.ButtonPrimary {
					s.varsClick(gtx.Now)
				}
			case pointer.Scroll:
				switch {
				case ev.Scroll.Y > 0:
					v.top += 3
				case ev.Scroll.Y < 0:
					v.top -= 3
				}
			}
		}
	}
}

// varsClick is a primary click on the row or the grid cell under the pointer.
// A click selects the row (or the first user of the cell); a double click
// opens the declaration, as Enter does.
func (s *state) varsClick(now time.Time) {
	v := &s.vars
	pick := func(row int) {
		v.sel = row
		if v.clicks.click(row, now) {
			v.jump = row
		}
	}
	if v.hoverRow >= 0 {
		pick(v.hoverRow)
	}
	if v.hover >= 0 && v.res != nil && v.res.Layout != nil {
		if us := v.res.Layout.ZP[v.hover].Users; len(us) > 0 {
			pick(us[0])
		}
	}
}

func (s *state) varsReveal() {
	v := &s.vars
	rows := max(v.geo.visibleRow, 1)
	if v.sel < v.top {
		v.top = v.sel
	}
	if v.sel >= v.top+rows {
		v.top = v.sel - rows + 1
	}
}

// varsFrame runs what the panel asked for: the jump to a declaration and
// closing.
func (s *state) varsFrame() {
	v := &s.vars
	if !v.visible {
		return
	}
	if v.closeReq {
		v.closeReq = false
		v.visible = false
		s.focus = true
		return
	}
	j := v.jump
	v.jump = -1
	if j >= 0 && s.vars.res != nil && s.vars.res.Layout != nil && j < len(s.vars.res.Layout.Vars) {
		s.openFileLine(varalloc.FileName, s.vars.res.Layout.Vars[j].Line, 0)
	}
}

// layoutVarsMap draws the panel.
func (s *state) layoutVarsMap(gtx layout.Context) layout.Dimensions {
	v := &s.vars
	g := &v.geo
	W := gtx.Constraints.Max.X
	H := min(gtx.Dp(varsPanelDp), gtx.Constraints.Max.Y*6/10)
	size := image.Pt(W, H)
	g.size = size
	if v.focusReq {
		v.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &v.tag})
	}
	s.varsFrame()
	if !v.visible {
		return layout.Dimensions{}
	}
	s.varsEvents(gtx)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	t := tok()
	fill(gtx, image.Rectangle{Max: size}, t.Base)
	fill(gtx, image.Rect(0, 0, W, 1), t.Border)
	panelSem(s.tr.T("a11y_vars_map"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &v.tag)

	pad := gtx.Dp(8)
	bh := kit.Height(gtx, kit.Small)
	gap := gtx.Dp(6)
	y := gtx.Dp(4)
	ic := kit.IconSize(gtx, kit.Small)
	icons.Draw(gtx.Ops, icons.Grid3x3, image.Rect(pad, y+(bh-ic)/2, pad+ic, y+(bh-ic)/2+ic), t.Accent)
	// Buttons from the right: close, allocate, create.
	cl := image.Rect(W-pad-bh, y, W-pad, y+bh)
	if s.btn(gtx, &v.closeBtn, cl, btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("vars_close")}) {
		v.closeReq = true
	}
	x := cl.Min.X - gap
	for _, b := range []struct {
		st   *btnState
		c    ide.Command
		icon icons.Icon
		lbl  string
		act  func()
	}{
		{&v.allocBtn, ide.CmdProjectAllocateVars, icons.Play, s.tr.T("vars_allocate"), s.allocateVars},
		{&v.newBtn, ide.CmdProjectNewVarsFile, icons.FilePlus, s.tr.T("vars_create"), s.newVarsFile},
	} {
		spec := btnSpec{label: b.lbl, icon: b.icon, cmd: b.c, variant: kit.Secondary, size: kit.Small, off: s.varsReason(b.c) != "", tip: b.lbl}
		w := s.btnW(gtx, spec)
		r := image.Rect(x-w, y, x, y+bh)
		if r.Min.X < pad+ic+gtx.Dp(80) {
			continue // too narrow: the palette and the menu have the command
		}
		if s.btn(gtx, b.st, r, spec) {
			b.act()
		}
		x = r.Min.X - gap
	}
	s.drawText(gtx, image.Pt(pad+ic+gtx.Dp(6), y+s.vcenter(gtx, shellTextSp, bh)), s.tr.T("vars_title"), shellTextSp, t.Text, max(x-pad-ic-gtx.Dp(6), 0))
	y += bh + gap

	res := v.res
	body := image.Rect(0, y, W, H)
	switch {
	case !s.varsProject() || res == nil:
		s.varsMessageBox(gtx, body, s.tr.T("vars_empty"))
	case res.Layout == nil:
		s.varsMessageBox(gtx, body, s.tr.T("vars_errors"))
	default:
		s.varsBody(gtx, body, res.Layout)
	}
	return layout.Dimensions{Size: size}
}

// varsMessageBox draws a centred explanation in r.
func (s *state) varsMessageBox(gtx layout.Context, r image.Rectangle, msg string) {
	s.varsGeoReset()
	pad := gtx.Dp(12)
	s.varsWrap(gtx, image.Pt(r.Min.X+pad, r.Min.Y+gtx.Dp(4)), r.Dx()-2*pad, msg, tok().TextSecondary)
}

func (s *state) varsGeoReset() {
	g := &s.vars.geo
	g.grid, g.list, g.cell, g.rowH, g.visibleRow = image.Rectangle{}, image.Rectangle{}, 0, 0, 0
	g.tip = g.tip[:0]
}

// varsWrap draws text wrapped to the width w (by words, measured).
func (s *state) varsWrap(gtx layout.Context, p image.Point, w int, txt string, c color.NRGBA) int {
	lh := s.textH(gtx, varsTextSp)
	line := ""
	y := p.Y
	flush := func() {
		if line != "" {
			s.drawText(gtx, image.Pt(p.X, y), line, varsTextSp, c, w)
			y += lh
			line = ""
		}
	}
	word := ""
	add := func() {
		if word == "" {
			return
		}
		try := word
		if line != "" {
			try = line + " " + word
		}
		if line != "" && s.textW(gtx, try, varsTextSp) > w {
			flush()
			try = word
		}
		line = try
		word = ""
	}
	for _, r := range txt {
		if r == ' ' || r == '\n' {
			add()
			continue
		}
		word += string(r)
	}
	add()
	flush()
	return y - p.Y
}

func (s *state) varsBody(gtx layout.Context, body image.Rectangle, l *varalloc.Layout) {
	v := &s.vars
	g := &v.geo
	t := tok()
	pad := gtx.Dp(8)
	labW := gtx.Dp(26)
	labH := s.textH(gtx, unit.Sp(10))
	narrow := body.Dx() < gtx.Dp(varsNarrow)
	// The grid.
	availH := body.Dy() - labH - pad
	availW := body.Dx() - labW - 2*pad
	if narrow {
		availH = availH * 45 / 100
	} else {
		availW = availW * 45 / 100
	}
	// The legend under the grid takes its height from the grid's.
	legendW := availW + labW
	legendH := s.varsLegend(gtx, image.Point{}, legendW, false, l)
	availH -= legendH + pad/2
	cell := max(min(availH, availW)/16, gtx.Dp(4))
	cell = min(cell, gtx.Dp(24))
	gx, gy := body.Min.X+pad+labW, body.Min.Y+labH
	g.cell = cell
	g.grid = image.Rect(gx, gy, gx+16*cell, gy+16*cell)
	for i := 0; i < 16; i++ {
		if cell >= gtx.Dp(10) {
			s.drawText(gtx, image.Pt(gx+i*cell+cell/4, body.Min.Y), strconv.FormatInt(int64(i), 16), unit.Sp(10), t.TextSecondary, 0)
			s.drawText(gtx, image.Pt(body.Min.X+pad, gy+i*cell), fmt.Sprintf("$%02X", i*16), unit.Sp(10), t.TextSecondary, 0)
		}
	}
	sel := map[int]bool{}
	if v.sel >= 0 && v.sel < len(l.Vars) {
		for a := l.Vars[v.sel].Addr; l.Vars[v.sel].Kind == varalloc.ZP && l.Vars[v.sel].Placed && a < l.Vars[v.sel].Addr+l.Vars[v.sel].Size && a < 256; a++ {
			sel[a] = true
		}
	}
	for a := 0; a < 256; a++ {
		r := image.Rect(gx+(a%16)*cell, gy+(a/16)*cell, gx+(a%16+1)*cell-1, gy+(a/16+1)*cell-1)
		fill(gtx, r, s.varsCellColour(l, a))
		if us := l.ZP[a].Users; len(us) > 1 { // shared: the lower half is the second variable's
			fill(gtx, image.Rect(r.Min.X, r.Min.Y+r.Dy()/2, r.Max.X, r.Max.Y), varsGroupColour(l.GroupIndex(l.Vars[us[1]].Group)))
		}
		switch {
		case sel[a]:
			outline(gtx, r, t.Text)
		case a == v.hover:
			outline(gtx, r, t.Focus)
		}
	}
	s.varsLegend(gtx, image.Pt(body.Min.X+pad, g.grid.Max.Y+pad/2), legendW, true, l)
	// The list.
	lx := g.grid.Max.X + 2*pad
	ly := body.Min.Y
	if narrow {
		lx, ly = body.Min.X+pad, g.grid.Max.Y+pad/2+legendH+pad
	}
	g.rowH = s.textH(gtx, varsTextSp) + gtx.Dp(2)
	g.list = image.Rect(lx, ly, body.Max.X-pad, body.Max.Y)
	g.visibleRow = max(g.list.Dy()/g.rowH, 1)
	v.top = min(max(v.top, 0), max(len(l.Vars)-g.visibleRow, 0))
	if len(l.Vars) == 0 {
		s.varsWrap(gtx, g.list.Min, g.list.Dx(), s.tr.T("vars_none"), t.TextSecondary)
	}
	g.tip = g.tip[:0]
	for i := 0; i < g.visibleRow && v.top+i < len(l.Vars); i++ {
		idx := v.top + i
		r := image.Rect(g.list.Min.X, g.list.Min.Y+i*g.rowH, g.list.Max.X, g.list.Min.Y+(i+1)*g.rowH)
		if idx == v.sel {
			fill(gtx, r, t.Selection)
		}
		txt := s.varsRowText(l.Vars[idx])
		g.tip = append(g.tip, txt)
		sq := g.rowH - gtx.Dp(6)
		fill(gtx, image.Rect(r.Min.X, r.Min.Y+gtx.Dp(3), r.Min.X+sq, r.Min.Y+gtx.Dp(3)+sq), varsGroupColour(l.GroupIndex(l.Vars[idx].Group)))
		s.drawText(gtx, image.Pt(r.Min.X+sq+gtx.Dp(6), r.Min.Y+s.vcenter(gtx, varsTextSp, g.rowH)), txt, varsTextSp, t.Text, r.Dx()-sq-gtx.Dp(6))
	}
	// The hover.
	if g.hoverOn && v.hover >= 0 {
		s.varsTooltip(gtx, s.varsCellLines(l, v.hover))
	}
}

// varsTooltip draws lines next to the pointer, inside the panel.
func (s *state) varsTooltip(gtx layout.Context, lines []string) {
	g := &s.vars.geo
	pad := gtx.Dp(6)
	maxW := min(gtx.Dp(360), g.size.X-2*pad)
	lh := s.textH(gtx, varsTextSp)
	bw := 0
	for _, l := range lines {
		bw = max(bw, min(s.textW(gtx, l, varsTextSp), maxW))
	}
	bw += 2 * pad
	bh := len(lines)*lh + 2*pad
	x := min(g.hoverAt.X+gtx.Dp(12), g.size.X-bw)
	y := g.hoverAt.Y + gtx.Dp(14)
	if y+bh > g.size.Y {
		y = g.hoverAt.Y - bh - gtx.Dp(4)
	}
	x, y = max(x, 0), max(y, 0)
	r := image.Rect(x, y, x+bw, y+bh)
	fill(gtx, r, tok().Overlay)
	outline(gtx, r, tok().Border)
	for i, l := range lines {
		c := tok().Text
		if i > 0 {
			c = tok().TextSecondary
		}
		s.drawText(gtx, image.Pt(x+pad, y+pad+i*lh), l, varsTextSp, c, bw-pad)
	}
}
