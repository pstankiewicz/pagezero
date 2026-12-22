package gfxed

import (
	"image"
	"image/color"
	"pagezero/internal/theme"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"

	"pagezero/internal/gfx"
)

// The multiplexer panel of the sprite editor: sprites are placed at Y
// positions (any number, each is a virtual sprite) and the analysis of
// package gfx counts the sprites of every raster line, marks the lines with
// more than the 8 the VIC-II has and says how many CPU cycles the sprite DMA
// leaves on each line. A click on a line selects the sprites shown on it.

// MaxMuxPlacements caps the placements the panel takes.
const MaxMuxPlacements = 256

// MuxPlacement puts sprite Sprite of the set at the VIC-II position X, Y.
type MuxPlacement struct{ Sprite, X, Y int }

type muxState struct {
	open     bool
	system   gfx.MuxSystem
	yscroll  int
	noBad    bool
	places   []MuxPlacement
	sel      int // the selected placement, -1 for none
	line     int // the clicked raster line, -1 for none
	first    int // the first raster line drawn
	listTop  int // the first placement listed
	selShown int // the selection the list was last scrolled to
	gen      int // changes with the placements and the options

	res    *gfx.MuxResult
	resKey muxKey
	hl     []int // placements shown on the clicked line
	hlKey  muxKey
	hlLine int

	graph image.Rectangle // where the graph was drawn
	lineW int
}

type muxKey struct {
	rev, gen int
	ok       bool
}

// MuxOpen reports whether the multiplexer panel is shown.
func (e *Editor) MuxOpen() bool { return e.mux.open }

// SetMuxOpen shows or hides the multiplexer panel of a sprite editor.
func (e *Editor) SetMuxOpen(on bool) {
	if e.ss == nil {
		return
	}
	e.mux.open = on
	e.rev++
}

// MuxPlacements returns a copy of the placements.
func (e *Editor) MuxPlacements() []MuxPlacement {
	return append([]MuxPlacement(nil), e.mux.places...)
}

// MuxAdd places a sprite at Y (X is spread out for the displayer) and
// selects the placement.
func (e *Editor) MuxAdd(sprite, y int) bool {
	if e.ss == nil || sprite < 0 || sprite >= e.ss.Len() || len(e.mux.places) >= MaxMuxPlacements {
		return false
	}
	y = min(max(y, 0), gfx.MaxSpriteY)
	n := len(e.mux.places)
	e.mux.places = append(e.mux.places, MuxPlacement{Sprite: sprite, X: 24 + n%8*36, Y: y})
	e.mux.sel = n
	e.mux.gen++
	e.rev++
	return true
}

// MuxRemove removes the selected placement.
func (e *Editor) MuxRemove() {
	i := e.mux.sel
	if i < 0 || i >= len(e.mux.places) {
		return
	}
	e.mux.places = append(e.mux.places[:i:i], e.mux.places[i+1:]...)
	e.mux.sel = min(i, len(e.mux.places)-1)
	e.mux.gen++
	e.rev++
}

// MuxMove changes the Y of the selected placement by d, within 0-255.
func (e *Editor) MuxMove(d int) {
	i := e.mux.sel
	if i < 0 || i >= len(e.mux.places) {
		return
	}
	p := &e.mux.places[i]
	p.Y = min(max(p.Y+d, 0), gfx.MaxSpriteY)
	e.mux.gen++
	e.rev++
}

// MuxSelect selects placement i.
func (e *Editor) MuxSelect(i int) {
	if i >= -1 && i < len(e.mux.places) {
		e.mux.sel = i
	}
}

// MuxSetSystem selects the video standard (PAL or NTSC).
func (e *Editor) MuxSetSystem(s gfx.MuxSystem) {
	e.mux.system = s
	e.mux.line = min(e.mux.line, s.Lines()-1)
	e.mux.gen++
	e.rev++
}

// MuxSetYScroll sets the vertical scroll that decides which lines are bad
// lines (0-7).
func (e *Editor) MuxSetYScroll(v int) {
	e.mux.yscroll = min(max(v, 0), 7)
	e.mux.gen++
	e.rev++
}

// MuxSelectLine selects a raster line; the placements shown on it are
// highlighted. -1 clears it.
func (e *Editor) MuxSelectLine(line int) {
	if line < -1 || line >= e.mux.system.Lines() {
		return
	}
	e.mux.line = line
	e.rev++
}

// MuxLine returns the selected raster line, -1 for none.
func (e *Editor) MuxLine() int { return e.mux.line }

// MuxResult returns the analysis of the placements, nil when there is
// nothing to analyse.
func (e *Editor) MuxResult() *gfx.MuxResult {
	e.muxAnalyse()
	return e.mux.res
}

// MuxHighlighted returns the placements shown on the selected line.
func (e *Editor) MuxHighlighted() []int {
	e.muxHighlight()
	return append([]int(nil), e.mux.hl...)
}

func (e *Editor) muxSprites() ([]gfx.MuxSprite, error) {
	pl := make([]gfx.SpritePlacement, len(e.mux.places))
	for i, p := range e.mux.places {
		pl[i] = gfx.SpritePlacement{Sprite: p.Sprite, X: p.X, Y: p.Y}
	}
	return e.ss.MuxSprites(pl)
}

func (e *Editor) muxOptions() gfx.MuxOptions {
	return gfx.MuxOptions{System: e.mux.system, YScroll: e.mux.yscroll, NoBadLines: e.mux.noBad}
}

func (e *Editor) muxAnalyse() {
	k := muxKey{rev: e.rev, gen: e.mux.gen, ok: true}
	if e.mux.resKey == k {
		return
	}
	e.mux.resKey = k
	e.mux.res = nil
	// A placement of a sprite that no longer exists is dropped.
	for i := len(e.mux.places) - 1; i >= 0; i-- {
		if e.mux.places[i].Sprite >= e.ss.Len() {
			e.mux.places = append(e.mux.places[:i:i], e.mux.places[i+1:]...)
		}
	}
	e.mux.sel = min(e.mux.sel, len(e.mux.places)-1)
	if len(e.mux.places) == 0 {
		return
	}
	sp, err := e.muxSprites()
	if err != nil {
		return
	}
	res, err := gfx.MultiplexAnalyse(sp, e.muxOptions())
	if err == nil {
		e.mux.res = res
	}
}

// muxHighlight finds the placements shown on the selected line: each is
// analysed alone, so the rules of the analysis (wrap at 256, the 21 or 42
// lines) are not repeated here.
func (e *Editor) muxHighlight() {
	k := muxKey{rev: e.rev, gen: e.mux.gen, ok: true}
	if e.mux.hlKey == k && e.mux.hlLine == e.mux.line {
		return
	}
	e.mux.hlKey, e.mux.hlLine = k, e.mux.line
	e.mux.hl = e.mux.hl[:0]
	if e.mux.line < 0 {
		return
	}
	sp, err := e.muxSprites()
	if err != nil {
		return
	}
	for i := range sp {
		res, err := gfx.MultiplexAnalyse(sp[i:i+1], e.muxOptions())
		if err == nil && e.mux.line < len(res.Lines) && res.Lines[e.mux.line].Sprites > 0 {
			e.mux.hl = append(e.mux.hl, i)
		}
	}
}

// ---- the panel ----

var colMuxBad = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x50}

// muxLowCycles is the number of cycles left under which a line is drawn in
// the warning colour.
const muxLowCycles = 20

// muxNextY is the Y a new placement gets: 8 lines below the last one.
func (e *Editor) muxNextY() int {
	if n := len(e.mux.places); n > 0 {
		return (e.mux.places[n-1].Y + 8) & 255
	}
	return 60
}

// layoutMux draws the multiplexer panel in r.
func (e *Editor) layoutMux(gtx layout.Context, th *material.Theme, r image.Rectangle) {
	m := &e.mux
	fill(gtx, r, colPanel())
	rowH := e.layout.rowH
	e.muxAnalyse()
	pad := gtx.Dp(6)
	e.cMux = e.muxCtls(e.cMux[:0])
	e.grp = grpMux
	y := e.flow(gtx, th, image.Rect(r.Min.X+pad, r.Min.Y+pad, r.Max.X-pad, r.Max.Y), ctlH(gtx), e.cMux) + pad

	// The summary.
	sum := e.tr.T("gfx_mux_empty")
	if res := m.res; res != nil {
		sum = e.tr.TF("gfx_mux_summary", map[string]any{"Max": res.Max, "Over": len(res.Over),
			"Left": res.MinLeft, "At": res.MinLeftLine, "System": res.System.String()})
	}
	text(gtx, th, sum, image.Pt(r.Min.X+6, y), colText(), 12)
	y += rowH - 6

	// The list of placements on the left.
	listW := min(gtx.Dp(210), r.Dx()/4)
	lr := image.Rect(r.Min.X+4, y, r.Min.X+4+listW, r.Max.Y-2)
	e.muxList(gtx, th, lr)

	// The graph on the right.
	gr := image.Rect(lr.Max.X+8, y, r.Max.X-4, r.Max.Y-2)
	e.muxGraph(gtx, th, gr)
}

func (e *Editor) muxList(gtx layout.Context, th *material.Theme, lr image.Rectangle) {
	m := &e.mux
	e.muxHighlight()
	rh := gtx.Dp(18)
	st := op.Offset(lr.Min).Push(gtx.Ops)
	evs := e.area(gtx, "mlist", lr.Size(), true)
	st.Pop()
	rows := max(lr.Dy()/rh, 1)
	m.listTop = min(max(m.listTop, 0), max(len(m.places)-rows, 0))
	for _, ev := range evs {
		if ev.Kind == pointer.Scroll {
			switch {
			case ev.Scroll.Y > 0:
				m.listTop++
			case ev.Scroll.Y < 0:
				m.listTop--
			}
			m.listTop = min(max(m.listTop, 0), max(len(m.places)-rows, 0))
			gtx.Execute(op.InvalidateCmd{})
		}
		if ev.Kind == pointer.Press {
			i := ev.Position.Round().Y/rh + m.listTop
			if i >= 0 && i < len(m.places) && ev.Position.Y >= 0 {
				e.MuxSelect(i)
				gtx.Execute(key.FocusCmd{Tag: e})
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	if m.selShown != m.sel {
		// The selection moved (keys, Add): the list shows it.
		m.selShown = m.sel
		if m.sel >= 0 {
			if m.sel < m.listTop {
				m.listTop = m.sel
			} else if m.sel >= m.listTop+rows {
				m.listTop = m.sel - rows + 1
			}
			m.listTop = min(max(m.listTop, 0), max(len(m.places)-rows, 0))
		}
	}
	fill(gtx, lr, colBase())
	hl := map[int]bool{}
	for _, i := range m.hl {
		hl[i] = true
	}
	for i := m.listTop; i < len(m.places); i++ {
		p := m.places[i]
		row := image.Rect(lr.Min.X, lr.Min.Y+(i-m.listTop)*rh, lr.Max.X, lr.Min.Y+(i-m.listTop+1)*rh)
		if row.Max.Y > lr.Max.Y {
			break
		}
		switch {
		case i == m.sel:
			fill(gtx, row, colOn())
		case hl[i]:
			// A stripe, not a fill: the warning colour is a mark, and the
			// text on it would not have the contrast of the text on the Base.
			fill(gtx, image.Rect(row.Min.X, row.Min.Y, row.Min.X+max(gtx.Dp(3), 2), row.Max.Y), colMuxLow())
		}
		text(gtx, th, e.tr.TF("gfx_mux_place", map[string]any{"N": i + 1, "Sprite": p.Sprite, "Y": p.Y}),
			row.Min.Add(image.Pt(4, 2)), colText(), 11)
	}
	e.grp = grpMuxList
	e.scrollTo = nil
	e.ringAdd(gtx, lr, &ctl{id: "mlist", kind: cMuxList, act: actMuxListEnter}, max(gtx.Dp(2), 1))
}

// actMuxListEnter (Enter on the list) selects the raster line the selected
// placement starts on, so the graph shows what is there.
func actMuxListEnter(e *Editor, _ int) {
	if i := e.mux.sel; i >= 0 && i < len(e.mux.places) {
		e.MuxSelectLine(min(e.mux.places[i].Y, e.mux.system.Lines()-1))
	}
}

// muxKey takes an arrow, Home or End while the ring is on the list (Up,
// Down) or on the graph (Left, Right). The other arrows do nothing there.
func (e *Editor) muxKey(gtx layout.Context, kind ctlKind, name key.Name) {
	m := &e.mux
	switch kind {
	case cMuxList:
		n := len(m.places)
		if n == 0 {
			return
		}
		to := m.sel
		switch name {
		case key.NameUpArrow:
			to = max(m.sel-1, 0)
		case key.NameDownArrow:
			to = min(m.sel+1, n-1)
		case key.NameHome:
			to = 0
		case key.NameEnd:
			to = n - 1
		}
		if m.sel < 0 && (name == key.NameUpArrow || name == key.NameDownArrow) {
			to = 0
		}
		e.MuxSelect(to)
	case cMuxGraph:
		lines := m.system.Lines()
		to := m.line
		switch name {
		case key.NameLeftArrow:
			to = max(m.line-1, 0)
		case key.NameRightArrow:
			to = min(m.line+1, lines-1)
		case key.NameHome:
			to = 0
		case key.NameEnd:
			to = lines - 1
		}
		if m.line < 0 && (name == key.NameLeftArrow || name == key.NameRightArrow) {
			to = m.first
		}
		e.MuxSelectLine(to)
		if vis := max(m.graph.Dx()/max(m.lineW, 1), 1); to >= 0 {
			if to < m.first {
				m.first = to
			} else if to >= m.first+vis {
				m.first = to - vis + 1
			}
		}
	}
	gtx.Execute(op.InvalidateCmd{})
}

func (e *Editor) muxGraph(gtx layout.Context, th *material.Theme, gr image.Rectangle) {
	m := &e.mux
	if gr.Dx() < 40 || gr.Dy() < 40 {
		return
	}
	res := m.res
	lines := m.system.Lines()
	lw := max(gr.Dx()/lines, 2)
	if lw > 4 {
		lw = 4
	}
	m.lineW = lw
	vis := min(gr.Dx()/lw, lines)
	m.first = min(max(m.first, 0), lines-vis)
	m.graph = gr

	st := op.Offset(gr.Min).Push(gtx.Ops)
	evs := e.area(gtx, "mgraph", gr.Size(), true)
	st.Pop()
	for _, ev := range evs {
		switch ev.Kind {
		case pointer.Press, pointer.Drag:
			if l := m.first + ev.Position.Round().X/lw; ev.Position.X >= 0 && l < lines && ev.Position.Round().X/lw < vis {
				e.MuxSelectLine(l)
				gtx.Execute(key.FocusCmd{Tag: e})
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Scroll:
			m.first = min(max(m.first+int(ev.Scroll.Y)*8+int(ev.Scroll.X)*8, 0), lines-vis)
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	fill(gtx, gr, colSunken())
	infoH := gtx.Dp(18)
	plot := image.Rect(gr.Min.X, gr.Min.Y, gr.Max.X, gr.Max.Y-infoH)
	half := plot.Dy() / 2
	top := image.Rect(plot.Min.X, plot.Min.Y, plot.Max.X, plot.Min.Y+half)   // sprites per line
	bot := image.Rect(plot.Min.X, plot.Min.Y+half+2, plot.Max.X, plot.Max.Y) // cycles left
	const scale = 16                                                         // the sprite bar shows up to 16
	// The line of 8 sprites.
	yEight := top.Max.Y - top.Dy()*gfx.HWSprites/scale
	fill(gtx, image.Rect(top.Min.X, yEight, top.Max.X, yEight+1), colCell)
	defer func() {
		e.grp = grpMuxGraph
		e.scrollTo = nil
		e.ringAdd(gtx, gr, &ctl{id: "mgraph", kind: cMuxGraph}, max(gtx.Dp(2), 1))
	}()
	if res != nil {
		cyc := m.system.Cycles()
		for i := 0; i < vis; i++ {
			l := m.first + i
			ml := res.Lines[l]
			x := gr.Min.X + i*lw
			w := lw - 1
			if lw == 2 {
				w = 2
			}
			if ml.Sprites > 0 {
				h := max(top.Dy()*min(ml.Sprites, scale)/scale, 1)
				c := colMuxOK()
				if ml.Sprites > gfx.HWSprites {
					c = colMuxOver()
				}
				fill(gtx, image.Rect(x, top.Max.Y-h, x+w, top.Max.Y), c)
			}
			h := max(bot.Dy()*ml.Left/cyc, 1)
			c := colMuxCycle()
			if ml.Left < muxLowCycles {
				c = colMuxLow()
			}
			fill(gtx, image.Rect(x, bot.Max.Y-h, x+w, bot.Max.Y), c)
			if ml.BadLine {
				fill(gtx, image.Rect(x, bot.Min.Y, x+w, bot.Min.Y+2), colMuxBad)
			}
		}
	}
	if l := m.line; l >= m.first && l < m.first+vis {
		x := gr.Min.X + (l-m.first)*lw
		outline(gtx, image.Rect(x-1, plot.Min.Y, x+lw, plot.Max.Y), colSelect, 1)
	}
	info := e.tr.T("gfx_mux_hint")
	if l := m.line; l >= 0 && res != nil && l < len(res.Lines) {
		ml := res.Lines[l]
		info = e.tr.TF("gfx_mux_line", map[string]any{"Line": l, "Sprites": ml.Sprites, "Left": ml.Left,
			"Cycles": m.system.Cycles(), "Bad": ml.BadLine, "System": m.system.String()})
	}
	text(gtx, th, info, image.Pt(gr.Min.X+2, plot.Max.Y+2), colDim(), 12)
}

// MuxGraphPoint returns a point inside the graph on raster line l, as drawn
// in the last frame, for tests that click on it.
func (e *Editor) MuxGraphPoint(l int) (image.Point, bool) {
	m := &e.mux
	if m.graph.Empty() || l < m.first || m.lineW == 0 {
		return image.Point{}, false
	}
	return image.Pt(m.graph.Min.X+(l-m.first)*m.lineW+m.lineW/2, m.graph.Min.Y+4), true
}

// SpritePlacements returns the placements a runnable displayer shows: the
// panel's first ones that the 8 hardware sprites can show, or when the panel
// has none, the sprites of the set spread over the screen.
func (e *Editor) SpritePlacements() []gfx.SpritePlacement {
	var want []gfx.SpritePlacement
	if len(e.mux.places) > 0 {
		for _, p := range e.mux.places {
			want = append(want, gfx.SpritePlacement{Sprite: p.Sprite, X: p.X, Y: p.Y})
		}
	} else {
		for i := 0; i < e.ss.Len(); i++ {
			want = append(want, gfx.SpritePlacement{Sprite: i, X: 40 + i%8*40, Y: 80 + i/8*30})
		}
	}
	var out []gfx.SpritePlacement
	for _, p := range want {
		if e.ss.CheckPlacements(append(out[:len(out):len(out)], p)) != nil {
			continue
		}
		out = append(out, p)
	}
	return out
}

func colMuxOK() color.NRGBA    { return theme.Active().OK }
func colMuxOver() color.NRGBA  { return theme.Active().Error }
func colMuxCycle() color.NRGBA { return theme.Active().Info }
func colMuxLow() color.NRGBA   { return theme.Active().Warning }

// MuxSelected returns the selected placement, -1 for none.
func (e *Editor) MuxSelected() int { return e.mux.sel }
