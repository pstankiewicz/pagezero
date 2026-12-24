package ui

import (
	"image"
	"image/color"
	"sort"
	"strconv"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"pagezero/internal/flow"
	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// The Flow panel draws the graph (pan with the mouse or the wheel, zoom with
// Ctrl/Cmd and the wheel or + and -, fit with 0), the interrupt chain on a
// strip of the video frame, and a side list with the selected routine's
// facts and every edge of it, so the keyboard and a screen reader reach all
// of them. Nothing is drawn while the panel is hidden.

const (
	flowPanelDp = 400
	flowWideDp  = 820 // dp: below this the lane and the list go under the graph
	flowNodeW   = 168.0
	flowNodeH   = 52.0
	flowGapX    = 64.0
	flowGapY    = 16.0
	flowMinZoom = 0.15
	flowMaxZoom = 2.5
	// flowReadableSp is the smallest text size at which a graph opens fitted.
	// 9 sp is still easy to read on a laptop screen (the text of a node is
	// flowNodeSp at zoom 1.0, so the smallest zoom is 9/11); below it a node's
	// lines are hard to tell apart, and the graph opens at 1.0 instead.
	flowReadableSp = 9.0
	// flowFitMinZoom is the smallest zoom the automatic fit at open chooses.
	// A graph that does not fit at that zoom starts at zoom 1.0 at its entry
	// points and is panned; the hint then offers Fit, which shows it all.
	flowFitMinZoom = flowReadableSp / flowNodeSp
	flowTextSp     = unit.Sp(12)
	// flowRowMaxLines caps the lines of one wrapped row of the side strip.
	flowRowMaxLines = 6
	flowNodeSp      = 11.0
	flowRowGapDp    = 2
)

// flowGeo is where things were in the last frame (panel coordinates).
type flowGeo struct {
	size     image.Point
	canvas   image.Rectangle
	lane     image.Rectangle
	side     image.Rectangle
	nodes    map[int]image.Rectangle
	more     image.Rectangle
	hint     image.Rectangle // the "outside the view" button
	laneHits []flowLaneHit
	rows     []flowRow
	rowH     int
	reveal   bool
	edgesOn  int // edges drawn, for the tests
	texts    []string
}

type flowLaneHit struct {
	r    image.Rectangle
	node int
}

func (f *flowState) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: &f.tag},
		pointer.Filter{Target: &f.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NameReturn, key.NameEnter,
		key.NameEscape, "+", "-", "=", "0", "F"} {
		fs = append(fs, key.Filter{Focus: &f.tag, Name: n, Optional: key.ModShift})
	}
	for _, n := range []key.Name{key.NameEscape, key.NameReturn, key.NameEnter, key.NameDownArrow, key.NameUpArrow} {
		fs = append(fs, key.Filter{Focus: &f.filter, Name: n})
	}
	// The "outside the view" hint is a button: it takes the focus and Enter or
	// Space runs Fit.
	fs = append(fs, key.FocusFilter{Target: &f.hintBtn.tag})
	for _, n := range []key.Name{key.NameReturn, key.NameEnter, key.NameSpace, key.NameEscape} {
		fs = append(fs, key.Filter{Focus: &f.hintBtn.tag, Name: n})
	}
	return fs
}

func (s *state) flowZoomBy(factor float32, around image.Point) {
	f := &s.flow
	f.touched, f.fitAll = true, false
	nz := min(max(f.zoom*factor, flowMinZoom), flowMaxZoom)
	if nz == f.zoom {
		return
	}
	p := f32.Pt(float32(around.X-f.geo.canvas.Min.X), float32(around.Y-f.geo.canvas.Min.Y))
	k := nz / f.zoom
	f.panX = p.X - (p.X-f.panX)*k
	f.panY = p.Y - (p.Y-f.panY)*k
	f.zoom = nz
}

func (s *state) flowEvents(gtx layout.Context) {
	f := &s.flow
	g := &f.geo
	for {
		ev, ok := gtx.Event(f.filters()...)
		if !ok {
			break
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			if gtx.Focused(&f.hintBtn.tag) {
				switch ev.Name {
				case key.NameReturn, key.NameEnter, key.NameSpace:
					f.fitReq, f.fitAll = true, true
				case key.NameEscape:
					gtx.Execute(key.FocusCmd{Tag: &f.tag})
				}
				continue
			}
			if gtx.Focused(&f.filter) {
				switch ev.Name {
				case key.NameEscape:
					f.filter.SetText("")
					s.flowFilterChanged(false)
					gtx.Execute(key.FocusCmd{Tag: &f.tag})
				case key.NameReturn, key.NameEnter, key.NameDownArrow, key.NameUpArrow:
					if n := len(f.matches); n > 0 {
						d := 1
						if ev.Name == key.NameUpArrow || ev.Modifiers.Contain(key.ModShift) {
							d = n - 1
						}
						f.matchAt = (f.matchAt + d) % n
						s.flowSelect(f.matches[f.matchAt], true)
					}
					gtx.Execute(key.FocusCmd{Tag: &f.tag})
				}
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				s.flowMove(0, -1)
			case key.NameDownArrow:
				s.flowMove(0, 1)
			case key.NameLeftArrow:
				s.flowMove(-1, 0)
			case key.NameRightArrow:
				s.flowMove(1, 0)
			case key.NameReturn, key.NameEnter:
				if f.sel >= 0 {
					f.jump = f.sel
				} else if g.more != (image.Rectangle{}) {
					s.flowMore()
				}
			case key.NameEscape:
				f.closeReq = true
			case "+", "=":
				s.flowZoomBy(1.25, g.canvas.Min.Add(g.canvas.Size().Div(2)))
			case "-":
				s.flowZoomBy(0.8, g.canvas.Min.Add(g.canvas.Size().Div(2)))
			case "0", "F":
				f.fitReq, f.fitAll = true, true
			}
		case pointer.Event:
			pos := ev.Position.Round()
			switch ev.Kind {
			case pointer.Release, pointer.Cancel:
				f.drag = false
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: &f.tag})
				if ev.Buttons != pointer.ButtonPrimary {
					continue
				}
				s.flowPress(gtx, pos)
			case pointer.Drag:
				if f.drag {
					f.touched, f.fitAll = true, false
					f.panX += float32(pos.X) - f.dragLast[0]
					f.panY += float32(pos.Y) - f.dragLast[1]
					f.dragLast = [2]float32{float32(pos.X), float32(pos.Y)}
					f.dragMoved = true
				}
			case pointer.Scroll:
				switch {
				case pos.In(g.side):
					if ev.Scroll.Y > 0 {
						f.sideTop += 3
					} else if ev.Scroll.Y < 0 {
						f.sideTop -= 3
					}
				case pos.In(g.canvas):
					if ev.Modifiers.Contain(key.ModShortcut) {
						if ev.Scroll.Y > 0 {
							s.flowZoomBy(0.87, pos)
						} else if ev.Scroll.Y < 0 {
							s.flowZoomBy(1.15, pos)
						}
					} else {
						f.touched, f.fitAll = true, false
						f.panX -= ev.Scroll.X
						f.panY -= ev.Scroll.Y
					}
				}
			}
		}
	}
}

// flowPress handles a primary press at pos.
func (s *state) flowPress(gtx layout.Context, pos image.Point) {
	f := &s.flow
	g := &f.geo
	for _, h := range g.laneHits {
		if pos.In(h.r) {
			s.flowSelect(h.node, true)
			return
		}
	}
	if !pos.In(g.canvas) {
		return
	}
	if g.more != (image.Rectangle{}) && pos.In(g.more) {
		s.flowMore()
		return
	}
	hit := -1
	for _, id := range f.lay.Nodes {
		if r, ok := g.nodes[id]; ok && pos.In(r) {
			hit = id
		}
	}
	if hit >= 0 {
		double := hit == f.clickNode && gtx.Now.Sub(f.clickAt) < flowDoubleTime
		f.clickNode, f.clickAt = hit, gtx.Now
		s.flowSelect(hit, false)
		if double {
			f.jump = hit
		}
		return
	}
	f.drag, f.dragMoved = true, false
	f.dragLast = [2]float32{float32(pos.X), float32(pos.Y)}
}

// flowMore shows the next routines.
func (s *state) flowMore() {
	f := &s.flow
	if f.g == nil {
		return
	}
	f.limit += flowStep
	f.lay = f.g.Layout(f.limit)
	s.status = s.tr.TF("flow_more_shown", map[string]any{"N": f.lay.Hidden})
}

// flowFrame runs what the panel asked for: closing and opening a source.
func (s *state) flowFrame() {
	f := &s.flow
	if !f.visible {
		return
	}
	if f.closeReq {
		f.closeReq = false
		f.visible = false
		s.focus = true
		return
	}
	j := f.jump
	f.jump = -1
	if j >= 0 {
		s.flowOpen(j)
	}
}

// flowRoutinesText and flowEdgesText say "3 routines" and "4 connections" in
// the plural form of the language; each key is written out as a literal.
func (s *state) flowRoutinesText(n int) string {
	data := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("flow_routines_one", data)
	case 1:
		return s.tr.TF("flow_routines_few", data)
	}
	return s.tr.TF("flow_routines_many", data)
}

func (s *state) flowEdgesText(n int) string {
	data := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("flow_edges_one", data)
	case 1:
		return s.tr.TF("flow_edges_few", data)
	}
	return s.tr.TF("flow_edges_many", data)
}

// layoutFlow draws the panel.
func (s *state) layoutFlow(gtx layout.Context) layout.Dimensions {
	f := &s.flow
	g := &f.geo
	W := gtx.Constraints.Max.X
	H := min(gtx.Dp(flowPanelDp), gtx.Constraints.Max.Y*65/100)
	size := image.Pt(W, H)
	g.size = size
	if f.focusReq {
		f.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &f.tag})
	}
	s.flowFrame()
	if !f.visible {
		return layout.Dimensions{}
	}
	s.flowEvents(gtx)
	for {
		if _, ok := f.filter.Update(gtx); !ok {
			break
		}
	}
	if f.filter.Text() != f.filterQ {
		s.flowFilterChanged(true)
	}
	g.texts = g.texts[:0]
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	t := tok()
	fill(gtx, image.Rectangle{Max: size}, t.Base)
	fill(gtx, image.Rect(0, 0, W, 1), t.Border)
	panelSem(s.tr.T("a11y_flow"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &f.tag)

	pad := gtx.Dp(8)
	bh := kit.Height(gtx, kit.Small)
	gap := gtx.Dp(6)
	y := gtx.Dp(4)
	ic := kit.IconSize(gtx, kit.Small)
	icons.Draw(gtx.Ops, icons.GitBranch, image.Rect(pad, y+(bh-ic)/2, pad+ic, y+(bh-ic)/2+ic), t.Accent)
	x := W - pad
	for _, b := range []struct {
		st   *btnState
		icon icons.Icon
		lbl  string
		cmd  ide.Command
		act  func()
		off  bool
	}{
		{&f.closeBtn, icons.X, s.tr.T("flow_close"), "", func() { f.closeReq = true }, false},
		{&f.zoomInBtn, icons.ZoomIn, s.tr.T("flow_zoom_in"), "", func() { s.flowZoomBy(1.25, g.canvas.Min.Add(g.canvas.Size().Div(2))) }, false},
		{&f.zoomOutBtn, icons.ZoomOut, s.tr.T("flow_zoom_out"), "", func() { s.flowZoomBy(0.8, g.canvas.Min.Add(g.canvas.Size().Div(2))) }, false},
		{&f.fitBtn, icons.Maximize, s.tr.T("flow_fit"), "", func() { f.fitReq, f.fitAll = true, true }, false},
		{&f.refreshBtn, icons.RefreshCw, s.tr.T("flow_refresh"), ide.CmdFlowRefresh, func() { s.runCommand(ide.CmdFlowRefresh) }, f.busy},
	} {
		r := image.Rect(x-bh, y, x, y+bh)
		if r.Min.X < pad+ic+gtx.Dp(80) {
			break // too narrow: the keys and the palette have it
		}
		if s.btn(gtx, b.st, r, btnSpec{icon: b.icon, variant: kit.Ghost, size: kit.Small, tip: b.lbl, cmd: b.cmd, off: b.off}) {
			b.act()
		}
		x = r.Min.X - gap
	}
	title := s.tr.T("flow_title")
	s.drawText(gtx, image.Pt(pad+ic+gtx.Dp(6), y+s.vcenter(gtx, shellTextSp, bh)), title, shellTextSp, t.Text, max(x-pad-ic-gtx.Dp(6), 0))
	y += bh + gap
	// The second row: the filter and what the graph is made from.
	fw := min(gtx.Dp(220), (W-2*pad)/2)
	s.barInput(gtx, &f.filter, image.Rect(pad, y, pad+fw, y+bh), s.tr.T("flow_filter"), f.filterQ != "" && len(f.matches) == 0)
	info := s.flowInfoText()
	s.drawText(gtx, image.Pt(pad+fw+gap, y+s.vcenter(gtx, flowTextSp, bh)), info, flowTextSp, t.TextSecondary, max(W-2*pad-fw-gap, 0))
	g.texts = append(g.texts, info)
	y += bh + gap
	// A graph that does not fit at a readable zoom says so, and that Fit
	// shows it all (the count is the one of the last frame).
	if f.outside > 0 {
		hint := s.plural("flow_outside", f.outside)
		lines := s.wrapW(gtx, hint, flowTextSp, W-2*pad, 2)
		lh := s.textH(gtx, flowTextSp)
		for i, ln := range lines {
			s.drawText(gtx, image.Pt(pad, y+i*lh), ln, flowTextSp, t.Accent, W-2*pad)
		}
		g.texts = append(g.texts, hint)
		// The hint is a button: a click or Enter runs Fit.
		hr := image.Rect(pad, y, W-pad, y+len(lines)*lh)
		g.hint = hr
		if f.focusHint {
			f.focusHint = false
			gtx.Execute(key.FocusCmd{Tag: &f.hintBtn.tag})
		}
		d := sem{role: roleButton, label: hint, desc: s.tr.T("flow_fit")}
		if s.pressArea(gtx, &f.hintBtn, hr, false, d) {
			gtx.Execute(key.FocusCmd{Tag: &f.hintBtn.tag})
			f.fitReq, f.fitAll = true, true
		}
		if gtx.Focused(&f.hintBtn.tag) {
			outline(gtx, hr.Inset(-gtx.Dp(2)), t.Accent)
		} else if f.hintBtn.hover {
			fill(gtx, image.Rect(hr.Min.X, hr.Max.Y-gtx.Dp(1), hr.Max.X, hr.Max.Y), t.Accent)
		}
		y += len(lines)*lh + gap
	}

	body := image.Rect(0, y, W, H)
	wide := W >= gtx.Dp(flowWideDp)
	laneW, sideW := gtx.Dp(170), gtx.Dp(270)
	if wide {
		g.canvas = image.Rect(0, body.Min.Y, W-laneW-sideW, body.Max.Y)
		g.lane = image.Rect(g.canvas.Max.X, body.Min.Y, g.canvas.Max.X+laneW, body.Max.Y)
		g.side = image.Rect(g.lane.Max.X, body.Min.Y, W, body.Max.Y)
	} else {
		split := body.Min.Y + body.Dy()*55/100
		g.canvas = image.Rect(0, body.Min.Y, W, split)
		g.lane = image.Rect(0, split, W*2/5, body.Max.Y)
		g.side = image.Rect(g.lane.Max.X, split, W, body.Max.Y)
	}
	s.flowCanvas(gtx)
	s.flowLane(gtx)
	s.flowSide(gtx)
	return layout.Dimensions{Size: size}
}

// flowInfoText says which source the graph is from and how big it is.
func (s *state) flowInfoText() string {
	f := &s.flow
	switch {
	case f.busy && f.g == nil:
		return s.tr.T("flow_working")
	case f.g == nil:
		return ""
	}
	src := s.tr.TF("flow_source_builtin", map[string]any{"File": f.doc})
	if f.g.Source == flow.SourceBuild {
		src = s.tr.TF("flow_source_build", map[string]any{"Tool": f.tool})
	}
	return s.tr.TF("flow_summary", map[string]any{
		"Source": src, "Routines": s.flowRoutinesText(len(f.g.Nodes)), "Edges": s.flowEdgesText(len(f.g.Edges)),
	})
}

func (s *state) flowMessage(gtx layout.Context, r image.Rectangle, msg string) {
	pad := gtx.Dp(12)
	s.varsWrap(gtx, image.Pt(r.Min.X+pad, r.Min.Y+gtx.Dp(4)), r.Dx()-2*pad, msg, tok().TextSecondary)
	s.flow.geo.texts = append(s.flow.geo.texts, msg)
}

// flowWorld is the top left of a node in dp, before zoom.
func flowWorld(l *flow.Layout, id int) (x, y float64) {
	return float64(l.Layer[id]) * (flowNodeW + flowGapX), float64(l.Row[id]) * (flowNodeH + flowGapY)
}

func (s *state) flowCanvas(gtx layout.Context) {
	f := &s.flow
	g := &f.geo
	t := tok()
	cv := g.canvas
	g.nodes = map[int]image.Rectangle{}
	g.more = image.Rectangle{}
	g.edgesOn = 0
	st := clip.Rect(cv).Push(gtx.Ops)
	defer st.Pop()
	fill(gtx, cv, t.Base)
	outline(gtx, cv, t.Border)
	switch {
	case f.g == nil && f.busy:
		s.flowMessage(gtx, cv, s.tr.T("flow_working"))
		return
	case f.g == nil && f.whyNone != "":
		s.flowMessage(gtx, cv, s.tr.T("flow_err_asm"))
		return
	case f.g == nil:
		s.flowMessage(gtx, cv, s.tr.T("flow_empty"))
		return
	case len(f.g.Nodes) == 0:
		s.flowMessage(gtx, cv, s.tr.T("flow_nocode"))
		return
	}
	l := f.lay
	dp := float32(gtx.Dp(1))
	rowsTotal := l.Rows
	if l.Hidden > 0 {
		rowsTotal++
	}
	ww := float64(l.Layers)*(flowNodeW+flowGapX) - flowGapX
	wh := float64(rowsTotal)*(flowNodeH+flowGapY) - flowGapY
	// A graph nobody moved yet is fitted again when the view's size changes
	// (the window opens, is resized, the dock grows), so it never opens cut.
	if !f.touched && f.fitSize != cv.Size() {
		f.fitReq = true
	}
	if f.fitReq && cv.Dx() > 0 && cv.Dy() > 0 {
		f.fitReq, f.fitSize, f.touched = false, cv.Size(), false
		z := min(float64(cv.Dx()-2*gtx.Dp(12))/(ww*float64(dp)), float64(cv.Dy()-2*gtx.Dp(12))/(wh*float64(dp)))
		switch {
		case f.fitAll:
			z = max(z, flowMinZoom) // asked for: show all of the graph
		case z < flowFitMinZoom:
			z = 1.0 // too small to read: open at full size from the entry points
		}
		f.zoom = float32(min(z, 1.2))
		f.panX = max((float32(cv.Dx())-float32(ww)*dp*f.zoom)/2, float32(gtx.Dp(12)))
		f.panY = max((float32(cv.Dy())-float32(wh)*dp*f.zoom)/2, float32(gtx.Dp(12)))
	}
	u := dp * f.zoom
	at := func(x, y float64) image.Point {
		return image.Pt(cv.Min.X+int(f.panX+float32(x)*u), cv.Min.Y+int(f.panY+float32(y)*u))
	}
	nw, nh := int(flowNodeW*float64(u)), int(flowNodeH*float64(u))
	for _, id := range l.Nodes {
		x, y := flowWorld(l, id)
		p := at(x, y)
		g.nodes[id] = image.Rectangle{Min: p, Max: p.Add(image.Pt(nw, nh))}
	}
	if g.reveal {
		g.reveal = false
		if r, ok := g.nodes[f.sel]; ok && f.sel >= 0 {
			m := gtx.Dp(8)
			if r.Min.X < cv.Min.X+m {
				f.panX += float32(cv.Min.X + m - r.Min.X)
			} else if r.Max.X > cv.Max.X-m {
				f.panX -= float32(r.Max.X - cv.Max.X + m)
			}
			if r.Min.Y < cv.Min.Y+m {
				f.panY += float32(cv.Min.Y + m - r.Min.Y)
			} else if r.Max.Y > cv.Max.Y-m {
				f.panY -= float32(r.Max.Y - cv.Max.Y + m)
			}
			for _, id := range l.Nodes {
				x, y := flowWorld(l, id)
				p := at(x, y)
				g.nodes[id] = image.Rectangle{Min: p, Max: p.Add(image.Pt(nw, nh))}
			}
		}
	}
	// Edges first, under the nodes.
	selEdge := func(e *flow.Edge) bool { return f.sel >= 0 && (e.From == f.sel || e.To == f.sel) }
	base := theme.FlowEdge(t)
	var labels []flowLabel
	for _, ei := range l.Edges {
		e := &f.g.Edges[ei]
		if e.From == e.To {
			continue
		}
		a, b := g.nodes[e.From], g.nodes[e.To]
		p0 := image.Pt(a.Max.X, a.Min.Y+a.Dy()/2)
		p1 := image.Pt(b.Min.X, b.Min.Y+b.Dy()/2)
		if span := (image.Rectangle{Min: image.Pt(min(p0.X, p1.X), min(p0.Y, p1.Y)), Max: image.Pt(max(p0.X, p1.X)+1, max(p0.Y, p1.Y)+1)}); !span.Overlaps(cv) {
			continue
		}
		col, w, dashed := base, float32(gtx.Dp(1)), e.Kind == flow.EdgeJump
		if e.Kind == flow.EdgeVector {
			col, w = t.Hue.Orange, float32(gtx.Dp(2))
		}
		if selEdge(e) {
			col, w = t.Accent, float32(gtx.Dp(2))
		}
		flowLine(gtx, p0, p1, w, col, dashed, float32(gtx.Dp(6)))
		g.edgesOn++
		if e.Kind == flow.EdgeVector && f.zoom >= 0.6 {
			lbl := e.Vector
			if e.HasRaster {
				lbl += " " + strconv.Itoa(e.Raster)
			}
			// The label is drawn after the nodes, centred over the edge on a
			// backing, so it is never cut: the vector it names is the one place
			// that says what the edge is.
			labels = append(labels, flowLabel{lbl, image.Pt((p0.X+p1.X)/2, (p0.Y+p1.Y)/2)})
		}
	}
	// Nodes.
	for _, id := range l.Nodes {
		r := g.nodes[id]
		if !r.Overlaps(cv) {
			continue
		}
		s.flowNode(gtx, id, r)
	}
	lsp := unit.Sp(10)
	for _, lb := range labels {
		w, h := s.textW(gtx, lb.text, lsp), s.textH(gtx, lsp)
		bx := image.Rect(lb.at.X-w/2-gtx.Dp(3), lb.at.Y-gtx.Dp(14), lb.at.X+w/2+gtx.Dp(3), lb.at.Y-gtx.Dp(14)+h+gtx.Dp(2))
		fill(gtx, bx, t.Base)
		s.drawText(gtx, image.Pt(bx.Min.X+gtx.Dp(3), bx.Min.Y+gtx.Dp(1)), lb.text, lsp, t.Text, w+gtx.Dp(2))
	}
	out := 0
	for _, r := range g.nodes {
		if !r.Overlaps(cv) {
			out++
		}
	}
	if out != f.outside {
		f.outside = out
		gtx.Execute(op.InvalidateCmd{}) // the header shows the new count
	}
	if l.Hidden > 0 {
		x, y := 0.0, float64(l.Rows)*(flowNodeH+flowGapY)
		p := at(x, y)
		r := image.Rectangle{Min: p, Max: p.Add(image.Pt(nw, nh))}
		g.more = r
		fill(gtx, r, t.Raised)
		outline(gtx, r, t.Border)
		txt := s.tr.TF("flow_more", map[string]any{"N": l.Hidden})
		s.drawText(gtx, r.Min.Add(image.Pt(gtx.Dp(4), gtx.Dp(4))), txt, flowTextSp, t.Text, r.Dx()-gtx.Dp(8))
		g.texts = append(g.texts, txt)
	}
}

// flowLabel is the text of an edge and the middle of the edge.
type flowLabel struct {
	text string
	at   image.Point
}

// flowNode draws one routine.
func (s *state) flowNode(gtx layout.Context, id int, r image.Rectangle) {
	f := &s.flow
	g := &f.geo
	n := &f.g.Nodes[id]
	t := tok()
	bg := t.Raised
	if id == f.sel {
		bg = t.Selection
	}
	fill(gtx, r, bg)
	edge := t.Border
	for _, m := range f.matches {
		if m == id {
			edge = t.Focus
		}
	}
	if id == f.sel {
		edge = t.Accent
	}
	outline(gtx, r, edge)
	stripe := t.Hue.Grey
	switch {
	case n.Roles&flow.RoleEntry != 0:
		stripe = t.Hue.Green
	case n.Roles&(flow.RoleIRQ|flow.RoleNMI|flow.RoleBRK) != 0:
		stripe = t.Hue.Orange
	case n.Roles&flow.RoleExternal != 0:
		stripe = t.Hue.Grey
	default:
		stripe = t.Hue.Blue
	}
	sw := max(gtx.Dp(4)*int(f.zoom*10)/10, 2)
	fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Min.X+sw, r.Max.Y), stripe)
	if f.zoom < 0.25 {
		return
	}
	sp := unit.Sp(flowNodeSp * f.zoom)
	lh := s.textH(gtx, sp)
	x := r.Min.X + sw + gtx.Dp(4)
	w := r.Max.X - x - gtx.Dp(2)
	yy := r.Min.Y + gtx.Dp(2)
	s.drawText(gtx, image.Pt(x, yy), n.Name, sp, t.Text, w)
	if f.zoom < 0.45 {
		return
	}
	yy += lh
	loc := ""
	if n.File != "" {
		loc = n.File + ":" + strconv.Itoa(n.Line)
	}
	dim := t.TextSecondary
	if id == f.sel {
		dim = t.OnSelection(dim) // the selected routine is filled with Selection
	}
	s.drawText(gtx, image.Pt(x, yy), loc, sp, dim, w)
	yy += lh
	info := ""
	switch {
	case n.Roles&flow.RoleExternal != 0:
		info = s.tr.T("flow_role_external")
	case n.Insns > 0:
		info = s.tr.TF("flow_node_size", map[string]any{"Bytes": n.Bytes, "Cycles": n.Cycles})
	}
	if n.HasRaster {
		ln := s.tr.TF("flow_node_line", map[string]any{"Line": n.Raster})
		if info != "" {
			ln += ", "
		}
		info = ln + info
	}
	s.drawText(gtx, image.Pt(x, yy), info, sp, dim, w)
	_ = g
}

// flowLine strokes a line, dashed when asked, with a small arrow head.
func flowLine(gtx layout.Context, a, b image.Point, w float32, col color.NRGBA, dashed bool, dash float32) {
	pa, pb := f32.Pt(float32(a.X), float32(a.Y)), f32.Pt(float32(b.X), float32(b.Y))
	dx, dy := pb.X-pa.X, pb.Y-pa.Y
	ln := float32(0)
	if dx != 0 || dy != 0 {
		ln = sqrt32(dx*dx + dy*dy)
	}
	if ln < 1 {
		return
	}
	ux, uy := dx/ln, dy/ln
	var p clip.Path
	p.Begin(gtx.Ops)
	if !dashed {
		p.MoveTo(pa)
		p.LineTo(pb)
	} else {
		for d := float32(0); d < ln; d += 2 * dash {
			e := min(d+dash, ln)
			p.MoveTo(f32.Pt(pa.X+ux*d, pa.Y+uy*d))
			p.LineTo(f32.Pt(pa.X+ux*e, pa.Y+uy*e))
		}
	}
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: p.End(), Width: w}.Op())
	// The arrow head.
	h := max(w*3, 6)
	var q clip.Path
	q.Begin(gtx.Ops)
	q.MoveTo(pb)
	q.LineTo(f32.Pt(pb.X-ux*h-uy*h/2, pb.Y-uy*h+ux*h/2))
	q.LineTo(f32.Pt(pb.X-ux*h+uy*h/2, pb.Y-uy*h-ux*h/2))
	q.Close()
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: q.End()}.Op())
}

func sqrt32(v float32) float32 {
	x := v
	for i := 0; i < 20; i++ { // Newton; the lengths are small and positive
		x = (x + v/x) / 2
	}
	return x
}

// flowLane draws the raster lines of the interrupt chain on a strip of the
// video frame, with the measured lines when there are some.
func (s *state) flowLane(gtx layout.Context) {
	f := &s.flow
	g := &f.geo
	t := tok()
	r := g.lane
	g.laneHits = g.laneHits[:0]
	st := clip.Rect(r).Push(gtx.Ops)
	defer st.Pop()
	fill(gtx, r, t.Base)
	outline(gtx, r, t.Border)
	m := s.machineProfile()
	tm := m.PAL
	if f.ntsc {
		tm = m.NTSC
	}
	pad := gtx.Dp(6)
	head := s.tr.TF("flow_lane_title", map[string]any{"Timing": tm.Name, "Lines": s.plural("flow_lane_lines", tm.Lines)})
	spb := image.Rect(r.Max.X-pad-gtx.Dp(74), r.Min.Y+pad, r.Max.X-pad, r.Min.Y+pad+gtx.Dp(22))
	if spb.Min.X > r.Min.X+gtx.Dp(70) {
		if s.btn(gtx, &f.timingBtn, spb, btnSpec{label: s.tr.T("flow_timing_toggle"), variant: kit.Toggle, on: f.ntsc, size: kit.Small, tip: s.tr.T("flow_timing_tip")}) {
			f.ntsc = !f.ntsc
		}
	}
	lh := s.textH(gtx, unit.Sp(11))
	s.drawText(gtx, image.Pt(r.Min.X+pad, r.Min.Y+pad+s.vcenter(gtx, unit.Sp(11), gtx.Dp(22))), head, unit.Sp(11), t.Text, max(spb.Min.X-r.Min.X-2*pad, 0))
	g.texts = append(g.texts, head)
	top := r.Min.Y + pad + gtx.Dp(26)
	bot := r.Max.Y - pad
	if f.g == nil || bot-top < 4*lh {
		return
	}
	if len(f.g.Chains) == 0 {
		s.varsWrap(gtx, image.Pt(r.Min.X+pad, top), r.Dx()-2*pad, s.tr.T("flow_chain_none"), t.TextSecondary)
		g.texts = append(g.texts, s.tr.T("flow_chain_none"))
		return
	}
	sx0 := r.Min.X + pad + gtx.Dp(26)
	sx1 := sx0 + gtx.Dp(14)
	strip := image.Rect(sx0, top, sx1, bot)
	fill(gtx, strip, t.Raised)
	outline(gtx, strip, t.Border)
	at := func(line int) int {
		return top + int(float64(bot-top)*float64(min(max(line, 0), tm.Lines))/float64(max(tm.Lines, 1)))
	}
	for ln := 0; ln < tm.Lines; ln += 50 {
		yy := at(ln)
		fill(gtx, image.Rect(sx0-gtx.Dp(3), yy, sx0, yy+1), t.TextSecondary)
		s.drawText(gtx, image.Pt(r.Min.X+pad, yy-lh/2), strconv.Itoa(ln), unit.Sp(9), t.TextSecondary, gtx.Dp(24))
	}
	// Measured runs.
	for i := range f.g.Nodes {
		n := &f.g.Nodes[i]
		if n.Meas == nil || n.Meas.Last < n.Meas.First || n.Roles&(flow.RoleIRQ|flow.RoleNMI|flow.RoleBRK) == 0 {
			continue
		}
		fill(gtx, image.Rect(sx0+1, at(n.Meas.First), sx1-1, max(at(n.Meas.Last+1), at(n.Meas.First)+2)), t.Hue.Cyan)
	}
	type mark struct {
		line, node, n int
		text          string
	}
	var marks []mark
	for _, c := range f.g.Chains {
		for k, stp := range c.Steps {
			if !stp.HasRaster {
				continue
			}
			nd := &f.g.Nodes[stp.Node]
			txt := strconv.Itoa(k+1) + ". " + nd.Name + " " + strconv.Itoa(stp.Raster)
			if c.Vector != "IRQ" {
				txt += " " + c.Vector
			}
			if nd.Meas != nil {
				txt += " " + s.tr.TF("flow_lane_meas", map[string]any{"First": nd.Meas.First, "Last": nd.Meas.Last})
			}
			marks = append(marks, mark{stp.Raster, stp.Node, k, txt})
		}
	}
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].line < marks[j].line })
	lastY := top - lh
	for _, mk := range marks {
		yy := at(mk.line)
		fill(gtx, image.Rect(sx0-gtx.Dp(2), yy, sx1+gtx.Dp(2), yy+max(gtx.Dp(2), 1)), t.Hue.Orange)
		ly := max(yy-lh/2, lastY+lh)
		lastY = ly
		tr := image.Rect(sx1+gtx.Dp(4), ly, r.Max.X-pad, ly+lh)
		if mk.node == f.sel {
			fill(gtx, tr, t.Selection)
		}
		s.drawText(gtx, tr.Min, mk.text, unit.Sp(11), t.Text, tr.Dx())
		g.laneHits = append(g.laneHits, flowLaneHit{r: image.Rectangle{Min: image.Pt(sx0-gtx.Dp(4), tr.Min.Y), Max: tr.Max}, node: mk.node})
		g.texts = append(g.texts, mk.text)
	}
}

// flowSideRows lists what the side strip shows.
func (s *state) flowSideRows() []flowRow {
	f := &s.flow
	if f.g == nil {
		return nil
	}
	var rows []flowRow
	if f.sel < 0 || f.sel >= len(f.g.Nodes) {
		rows = append(rows, flowRow{text: s.tr.T("flow_side_hint"), node: -1})
		for _, c := range f.g.Chains {
			rows = append(rows, flowRow{text: s.tr.TF("flow_chain_title", map[string]any{"Vector": c.Vector}), head: true, node: -1})
			for k, stp := range c.Steps {
				nd := &f.g.Nodes[stp.Node]
				data := map[string]any{"N": k + 1, "Name": nd.Name, "Line": stp.Raster}
				txt := s.tr.TF("flow_chain_step", data)
				if !stp.HasRaster {
					txt = s.tr.TF("flow_chain_step_noline", data)
				}
				rows = append(rows, flowRow{text: txt, node: stp.Node})
			}
			if c.Loops {
				rows = append(rows, flowRow{text: s.tr.T("flow_chain_loops"), node: -1})
			}
		}
		return rows
	}
	n := &f.g.Nodes[f.sel]
	rows = append(rows, flowRow{text: n.Name, head: true, node: -1})
	for _, ro := range []struct {
		bit  uint8
		text string
	}{{flow.RoleEntry, s.tr.T("flow_role_entry")}, {flow.RoleIRQ, s.tr.T("flow_role_irq")}, {flow.RoleNMI, s.tr.T("flow_role_nmi")},
		{flow.RoleBRK, s.tr.T("flow_role_brk")}, {flow.RoleExternal, s.tr.T("flow_role_external")}} {
		if n.Roles&ro.bit != 0 {
			rows = append(rows, flowRow{text: ro.text, node: -1})
		}
	}
	if n.File != "" {
		rows = append(rows, flowRow{text: n.File + ":" + strconv.Itoa(n.Line), node: -1})
	}
	if n.Insns > 0 {
		rows = append(rows, flowRow{text: s.tr.TF("flow_node_size", map[string]any{"Bytes": n.Bytes, "Cycles": n.Cycles}), node: -1})
	}
	if n.HasRaster {
		rows = append(rows, flowRow{text: s.tr.TF("flow_node_line", map[string]any{"Line": n.Raster}), node: -1})
	}
	if n.Meas != nil {
		rows = append(rows, flowRow{text: s.tr.TF("flow_meas", map[string]any{"First": n.Meas.First, "Last": n.Meas.Last, "Cycles": int(n.Meas.Cycles + 0.5)}), node: -1})
	} else if f.measStale {
		rows = append(rows, flowRow{text: s.tr.T("flow_meas_stale"), node: -1})
	}
	edgeRows := func(list []int, from bool) {
		if len(list) == 0 {
			rows = append(rows, flowRow{text: s.tr.T("flow_none"), node: -1})
		}
		for _, ei := range list {
			e := &f.g.Edges[ei]
			o := e.To
			if !from {
				o = e.From
			}
			data := map[string]any{"Name": f.g.Nodes[o].Name, "N": e.Count, "Vector": e.Vector, "Line": e.Raster}
			txt := s.tr.TF("flow_edge_call", data)
			switch {
			case e.Kind == flow.EdgeJump:
				txt = s.tr.TF("flow_edge_jump", data)
			case e.Kind == flow.EdgeVector && e.HasRaster:
				txt = s.tr.TF("flow_edge_vec_line", data)
			case e.Kind == flow.EdgeVector:
				txt = s.tr.TF("flow_edge_vec", data)
			}
			rows = append(rows, flowRow{text: txt, node: o})
		}
	}
	rows = append(rows, flowRow{text: s.tr.T("flow_in"), head: true, node: -1})
	edgeRows(f.g.In[f.sel], false)
	rows = append(rows, flowRow{text: s.tr.T("flow_out"), head: true, node: -1})
	edgeRows(f.g.Out[f.sel], true)
	return rows
}

func (s *state) flowSide(gtx layout.Context) {
	f := &s.flow
	g := &f.geo
	t := tok()
	r := g.side
	st := clip.Rect(r).Push(gtx.Ops)
	defer st.Pop()
	fill(gtx, r, t.Base)
	outline(gtx, r, t.Border)
	g.rows = s.flowSideRows()
	lh := s.textH(gtx, flowTextSp)
	gap := gtx.Dp(flowRowGapDp)
	g.rowH = lh + gap*2
	pad := gtx.Dp(6)
	textW := r.Dx() - 2 - 2*pad
	// Rows wrap by measured width (ux-principles 5.3); a row is as high as its
	// lines, so the scroll position counts rows, not pixels.
	lines := make([][]string, len(g.rows))
	heights := make([]int, len(g.rows))
	for i, row := range g.rows {
		lines[i] = s.wrapW(gtx, row.text, flowTextSp, textW, flowRowMaxLines)
		heights[i] = len(lines[i])*lh + gap*2
	}
	// The last top row that still fills the strip, so scrolling stops there.
	maxTop, used := len(g.rows)-1, pad
	for maxTop >= 0 && used+heights[maxTop] <= r.Dy() {
		used += heights[maxTop]
		maxTop--
	}
	f.sideTop = min(max(f.sideTop, 0), max(maxTop+1, 0))
	y := r.Min.Y + pad/2
	for i := 0; f.sideTop+i < len(g.rows) && y < r.Max.Y; i++ {
		row := g.rows[f.sideTop+i]
		for len(f.rowBtns) <= i {
			f.rowBtns = append(f.rowBtns, btnState{})
		}
		rr := image.Rect(r.Min.X+1, y, r.Max.X-1, y+heights[f.sideTop+i])
		y = rr.Max.Y
		col := t.Text
		if row.head {
			col = t.Accent
		} else if row.node < 0 {
			col = t.TextSecondary
		}
		g.texts = append(g.texts, row.text)
		if row.node >= 0 {
			if s.pressArea(gtx, &f.rowBtns[i], rr, false, btnSem(row.text)) {
				s.flowRowClick(gtx, row.node)
			}
			if f.rowBtns[i].hover {
				fill(gtx, rr, t.Hover)
			}
			col = t.Text
		} else {
			semOnly(gtx, rr, sem{label: row.text})
		}
		for k, ln := range lines[f.sideTop+i] {
			s.drawText(gtx, image.Pt(rr.Min.X+pad, rr.Min.Y+gap+k*lh), ln, flowTextSp, col, rr.Dx()-2*pad)
		}
	}
}

// flowRowClick selects the routine of a list row; a second click on the same
// one opens its source.
func (s *state) flowRowClick(gtx layout.Context, id int) {
	f := &s.flow
	double := id == f.clickNode && gtx.Now.Sub(f.clickAt) < flowDoubleTime
	f.clickNode, f.clickAt = id, gtx.Now
	s.flowSelect(id, true)
	if double {
		f.jump = id
	}
}
