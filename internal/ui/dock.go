package ui

import (
	"image"
	"image/color"
	"pagezero/internal/ui/kit"
	"strings"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/vicline"
)

// The debug dock is the area under the editor that exists only while a debug
// session does. It is created when the session starts and dropped when it
// ends; while it is hidden nothing is drawn, nothing is read from VICE and
// no goroutine runs.

type dockTab int

const (
	tabStack dockTab = iota
	tabDisasm
	tabMemory
	tabIO
	tabScreen
	tabVars
	tabPoints
	tabHistory
	tabProfile
	tabTimeline
	tabSID
	tabSnapshots
	tabWatch
	tabLocals
	tabHeat
	tabGfx
	tabCoverage
	tabVIC
	tabRewind
	numTabs
)

// dockRows is the number of text rows of the dock's content.
const dockRows = 11

// zone is a clickable rectangle of the last frame.
type zone struct {
	r   image.Rectangle
	act func()
}

// debugUI is the state of the debug dock.
type debugUI struct {
	hidden bool // the user hid the dock
	hjkl   bool // h, j, k and l move (the Vim mode's gfxhjkl)
	// retained: the debug session has ended and the dock only keeps the
	// profiler tabs with the last results.
	retained bool
	tab      dockTab

	gen   uint64 // Gen of the status last seen
	state int    // debugger state last seen
	snap  ide.Snapshot
	have  bool
	// A fetch runs in a goroutine and leaves its result here.
	slotMu sync.Mutex
	slot   *ide.Snapshot
	busy   bool // a fetch is running
	again  bool // another is wanted when it ends

	zones []zone
	// btnRects are the buttons drawn in the last frame (dock coordinates).
	btnRects []image.Rectangle
	tag      struct{}

	top     [numTabs]int // first row shown per tab
	histSeq uint64       // the stop the history tab was scrolled for
	memAddr uint16
	// disAt: the disassembly shows from disAddr, not from PC.
	disAt   bool
	disAddr uint16
	// memMoved: the memory view scrolled or was given a new address, so it
	// must be read again.
	memMoved bool
	ioOpen   map[uint16]bool // expanded I/O registers

	prompt prompt
	// The live preview: reads per second (0: off), when the last read was
	// asked for, and whether the last snapshot is a live one.
	liveHz   int
	liveAt   time.Time
	liveSnap bool
	note     string // the last problem with what the user typed
	rowH, cw int
	metric   unit.Metric

	// The profiler tabs: the sort of the hottest list, the frame the timeline
	// shows (profiler.Merged for all), the pointer and what it is over.
	profSort    profSort
	profDesc    bool
	tlFrame     int
	tlView      *timelineView
	tlHoverLine int
	// The VIC lines tab: only the lines with writes, the line under the
	// pointer, and the rows of the table for the capture and filter shown.
	vicOnly     bool
	vicHover    int
	vicC        *vicline.Capture
	vicRowsOnly bool
	vicRowList  []vicRow
	mouse       image.Point

	hg heatGfxUI

	// tabScroll is how far the tab strip is scrolled (pixels) when the tabs do
	// not fit; tabShown is the tab it was last brought into view for.
	tabScroll int
	tabShown  dockTab
	screenImg *image.NRGBA
	screenOp  paint.ImageOp
}

// prompt is the one-line editor at the bottom of the dock: registers, memory
// bytes and addresses, conditions and so on are all typed there.
type prompt struct {
	active bool
	label  string
	ed     widget.Editor
	commit func(text string)
	focus  bool
}

func newDebugUI() *debugUI {
	d := &debugUI{ioOpen: map[uint16]bool{}, memAddr: 0x0800, profDesc: true, tlFrame: -1, tlHoverLine: -1, vicHover: -1}
	d.prompt.ed.SingleLine = true
	d.prompt.ed.Submit = true
	return d
}

// ask opens the prompt.
func (d *debugUI) ask(label, initial string, commit func(string)) {
	d.prompt.active, d.prompt.label, d.prompt.commit, d.prompt.focus = true, label, commit, true
	d.prompt.ed.SetText(initial)
	d.prompt.ed.SetCaret(len(initial), 0)
}

// deliver stores a finished fetch; it is called from the goroutine.
func (d *debugUI) deliver(s ide.Snapshot) {
	d.slotMu.Lock()
	d.slot = &s
	d.slotMu.Unlock()
}

func (d *debugUI) take() *ide.Snapshot {
	d.slotMu.Lock()
	defer d.slotMu.Unlock()
	s := d.slot
	d.slot = nil
	return s
}

// dockPainter draws text on the dock's grid.
type dockPainter struct {
	gtx  layout.Context
	th   *material.Theme
	d    *debugUI
	size unit.Sp
	org  image.Point // the origin of the area being drawn, in dock coordinates
}

// at returns a painter for a sub-area of the dock whose top left is org.
func (p *dockPainter) at(org image.Point) *dockPainter {
	q := *p
	q.org = p.org.Add(org)
	return &q
}

// text draws s in the cell at (x, y) of width w pixels, clipped.
func (p *dockPainter) text(x, y, w int, s string, c color.NRGBA) {
	if w <= 0 || s == "" {
		return
	}
	if textSpy != nil {
		textSpy(s)
	}
	lb := material.Label(p.th, p.size, s)
	lb.Color, lb.MaxLines = c, 1
	lb.Font = view.MonoFont
	g := p.gtx
	g.Constraints = layout.Exact(image.Pt(w, p.d.rowH))
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x+p.org.X), float32(y+p.org.Y)))).Push(p.gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(w, p.d.rowH)}.Push(p.gtx.Ops).Pop()
	lb.Layout(g)
}

// cols draws s at character column col of row y.
func (p *dockPainter) cols(x0, row, col int, s string, c color.NRGBA) {
	p.text(x0+col*p.d.cw, row*p.d.rowH, (len([]rune(s))+2)*p.d.cw, s, c)
}

// check draws a check box in the three character columns from col of a
// row; it lights up under the pointer.
func (p *dockPainter) check(row, col int, on bool) {
	d := p.d
	cell := image.Rect(col*d.cw, row*d.rowH, (col+3)*d.cw, (row+1)*d.rowH).Add(p.org)
	side := min(d.rowH-max(p.gtx.Dp(4), 2), p.gtx.Dp(kit.CheckSize))
	x := cell.Min.X + (cell.Dx()-side)/2
	y := cell.Min.Y + (cell.Dy()-side)/2
	kit.PaintCheck(p.gtx.Ops, p.gtx, image.Rect(x, y, x+side, y+side), kit.CheckLook{Checked: on, Hover: d.mouse.In(cell)})
}

// zone makes the rectangle clickable.
func (p *dockPainter) zone(r image.Rectangle, act func()) {
	p.d.zones = append(p.d.zones, zone{r.Add(p.org), act})
}

// zoneS is zone with a semantic description for the same rectangle.
func (p *dockPainter) zoneS(r image.Rectangle, act func(), d sem) {
	p.zone(r, act)
	semOnly(p.gtx, r.Add(p.org), d)
}

func (p *dockPainter) fill(r image.Rectangle, c color.NRGBA) {
	paint.FillShape(p.gtx.Ops, c, clip.Rect(r.Add(p.org)).Op())
}

// measure finds the character width and the row height for the scale.
func (d *debugUI) measure(gtx layout.Context, th *material.Theme, size unit.Sp) {
	if d.cw != 0 && d.metric == gtx.Metric {
		return
	}
	d.metric = gtx.Metric
	d.rowH = gtx.Dp(18)
	lb := material.Label(th, size, strings.Repeat("M", 100))
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	dims := lb.Layout(g)
	m.Stop()
	d.cw = max((dims.Size.X+50)/100, 1) // 100 glyphs: the width of one is known to a hundredth of a pixel
}

// handle processes the pointer input of the last frame, and h, j, k and l
// of the Vim mode.
func (d *debugUI) handle(gtx layout.Context) {
	fs := []event.Filter{
		pointer.Filter{Target: &d.tag, Kinds: pointer.Press | pointer.Scroll | pointer.Move | pointer.Leave, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	if d.hjkl {
		fs = append(fs, key.FocusFilter{Target: &d.tag})
		for _, n := range []key.Name{"H", "J", "K", "L"} {
			fs = append(fs, key.Filter{Focus: &d.tag, Name: n})
		}
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		if ke, ok := ev.(key.Event); ok {
			if ke.State == key.Press {
				d.moveHJKL(ke.Name)
				gtx.Execute(op.InvalidateCmd{})
			}
			continue
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if pe.Kind == pointer.Press && d.hjkl {
			gtx.Execute(key.FocusCmd{Tag: &d.tag})
		}
		pos := pe.Position.Round()
		switch pe.Kind {
		case pointer.Move:
			d.mouse = pos
			continue
		case pointer.Leave:
			d.mouse = image.Pt(-1, -1)
			continue
		case pointer.Press:
			if pe.Buttons != pointer.ButtonPrimary {
				continue
			}
			for i := len(d.zones) - 1; i >= 0; i-- {
				if pos.In(d.zones[i].r) {
					d.zones[i].act()
					break
				}
			}
		case pointer.Scroll:
			d.scroll(pe.Scroll.Y)
		}
	}
}

// moveHJKL is h, j, k or l of the Vim mode in the dock: in the memory view
// a byte (h, l) or a row (j, k), elsewhere a row of the list.
func (d *debugUI) moveHJKL(n key.Name) {
	step := 0
	switch n {
	case "H":
		step = -1
	case "L":
		step = 1
	case "K":
		step = -16
	case "J":
		step = 16
	}
	if d.tab == tabMemory {
		d.memAddr = uint16(int(d.memAddr) + step)
		d.memMoved = true
		return
	}
	if n == "J" || n == "K" {
		d.top[d.tab] = max(d.top[d.tab]+step/16, 0)
	}
}

// scroll handles the wheel over the dock.
func (d *debugUI) scroll(dy float32) {
	n := 0
	switch {
	case dy > 0:
		n = 3
	case dy < 0:
		n = -3
	}
	if d.tab == tabMemory {
		d.memAddr = uint16(int(d.memAddr) + n*16)
		d.memMoved = true
		return
	}
	if d.tab == tabGfx {
		d.scrollGfx(n / 3)
		return
	}
	if d.tab == tabDisasm {
		d.scrollDisasm(n / 3)
		return
	}
	d.top[d.tab] = max(d.top[d.tab]+n, 0)
}

// dockHeight is the height of the dock for the current scale.
func (d *debugUI) dockHeight() int {
	return d.rowH * (dockRows + 2)
}

// layoutDock draws the dock. It must only be called while there is a session
// and the dock is not hidden.
func (s *state) layoutDock(gtx layout.Context) layout.Dimensions {
	d := s.dbg
	th := s.th
	size := unit.Sp(12)
	d.measure(gtx, th, size)
	d.hjkl = s.vimHJKL()
	d.handle(gtx)
	d.zones = d.zones[:0]
	d.btnRects = d.btnRects[:0]

	h := d.dockHeight()
	dims := image.Pt(gtx.Constraints.Max.X, h)
	defer clip.Rect{Max: dims}.Push(gtx.Ops).Pop()
	pp := &dockPainter{gtx: gtx, th: th, d: d, size: size}
	pp.fill(image.Rectangle{Max: dims}, tok().Base)
	sem{label: s.tr.T("a11y_dock"), desc: s.tr.T("a11y_panel")}.add(gtx.Ops)
	event.Op(gtx.Ops, &d.tag)

	// The tab strip on top.
	stripH := d.rowH + gtx.Dp(2)
	pp.fill(image.Rect(0, 0, dims.X, stripH), tok().Chrome)
	s.layoutDockTabs(pp, gtx, dims.X, stripH)

	// The registers at the left, the active tab at the right.
	regW := 30 * d.cw
	// The profiler tabs are wide and have no use for the registers.
	if d.retained || d.tab == tabProfile || d.tab == tabTimeline || d.tab == tabSnapshots || d.tab == tabCoverage || d.tab == tabVIC || d.tab == tabRewind {
		regW = -gtx.Dp(6)
	}
	// The picture tabs need the width: in a narrow window the registers give
	// way (they are on the other tabs, and back when the window is wide).
	if (d.tab == tabGfx || d.tab == tabHeat) && dims.X < 90*d.cw {
		regW = -gtx.Dp(6)
	}
	top := stripH
	bodyH := dims.Y - stripH - d.rowH // the prompt row is at the bottom
	if bodyH < d.rowH {
		bodyH = d.rowH
	}
	if regW > 0 {
		pp.fill(image.Rect(regW, top, regW+1, top+bodyH), tok().Chrome)
		func() {
			left := image.Rect(0, top, regW, top+bodyH)
			defer clip.Rect(left).Push(gtx.Ops).Pop()
			s.layoutRegisters(pp.at(left.Min), image.Rectangle{Max: left.Size()})
		}()
	}
	right := image.Rect(max(regW+gtx.Dp(6), gtx.Dp(8)), top, dims.X, top+bodyH)
	func() {
		defer clip.Rect(right).Push(gtx.Ops).Pop()
		s.layoutTab(pp.at(right.Min), image.Rectangle{Max: right.Size()})
	}()

	// The prompt row.
	py := dims.Y - d.rowH
	pp.fill(image.Rect(0, py, dims.X, dims.Y), tok().Chrome)
	s.layoutPrompt(pp, gtx, py, dims.X)
	if s.liveOn() {
		// The next live read: no frames are asked for otherwise.
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second / time.Duration(d.liveHz))})
	}
	return layout.Dimensions{Size: dims}
}

// layoutPrompt draws the prompt, or the last debugger message when there is
// no prompt.
func (s *state) layoutPrompt(pp *dockPainter, gtx layout.Context, y, width int) {
	d := s.dbg
	p := &d.prompt
	if !p.active {
		if msg := s.dbgMessage(); msg != "" {
			pp.text(gtx.Dp(8), y, width-gtx.Dp(16), msg, tok().TextSecondary)
		}
		return
	}
	for {
		ev, ok := p.ed.Update(gtx)
		if !ok {
			break
		}
		if se, ok := ev.(widget.SubmitEvent); ok {
			p.active = false
			if p.commit != nil {
				p.commit(se.Text)
			}
			s.focus = true
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.ed, Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			p.active = false
			s.focus = true
		}
	}
	if !p.active {
		return
	}
	if p.focus {
		p.focus = false
		gtx.Execute(key.FocusCmd{Tag: &p.ed})
	}
	lw := (len([]rune(p.label)) + 1) * d.cw
	pp.text(gtx.Dp(8), y, lw, p.label, tok().Accent)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(max(width-lw-gtx.Dp(16), 10), d.rowH))
	defer op.Offset(image.Pt(gtx.Dp(8)+lw, y)).Push(gtx.Ops).Pop()
	ed := material.Editor(s.th, &p.ed, "")
	ed.TextSize = 12
	ed.Font = view.MonoFont
	ed.Color = tok().Text
	ed.Layout(g)
}

// tabSlot is one tab of the strip: its place when the strip is not scrolled.
type tabSlot struct {
	tab  dockTab
	name string
	x, w int
}

// tabSlots lays the tabs out in a row from x0 and returns them with the end of
// the row.
func (s *state) tabSlots(x0 int) ([]tabSlot, int) {
	d := s.dbg
	var out []tabSlot
	x := x0
	for i, name := range s.dockTabNames() {
		tab := dockTab(i)
		if d.retained && tab != tabProfile && tab != tabTimeline && tab != tabCoverage {
			continue // without a session only the profiler tabs have anything to show
		}
		if !s.tabAvailable(tab) {
			continue // the machine has no such thing
		}
		w := (len([]rune(name)) + 2) * d.cw
		out = append(out, tabSlot{tab, name, x, w})
		x += w + d.cw/2
	}
	return out, x
}

// layoutDockTabs draws the tabs. When they do not fit in the width the strip
// scrolls: arrows at both ends move it, and the selected tab is brought into
// view when it changes.
func (s *state) layoutDockTabs(pp *dockPainter, gtx layout.Context, width, stripH int) {
	d := s.dbg
	x0 := gtx.Dp(8)
	slots, end := s.tabSlots(x0)
	area := image.Rect(0, 0, width, stripH)
	scrolls := end > width
	if scrolls {
		aw := 2 * d.cw
		area = image.Rect(aw, 0, width-aw, stripH)
		maxScroll := max(end-area.Max.X, 0)
		if d.tab != d.tabShown { // bring the selected tab into view
			for _, sl := range slots {
				if sl.tab == d.tab {
					if sl.x-d.tabScroll < area.Min.X {
						d.tabScroll = sl.x - area.Min.X
					} else if sl.x+sl.w-d.tabScroll > area.Max.X {
						d.tabScroll = sl.x + sl.w - area.Max.X
					}
				}
			}
		}
		d.tabScroll = min(max(d.tabScroll, 0), maxScroll)
		step := 8 * d.cw
		left, right := image.Rect(0, 0, aw, stripH), image.Rect(width-aw, 0, width, stripH)
		lc, rc := tok().TextSecondary, tok().TextSecondary
		if d.tabScroll > 0 {
			lc = tok().Text
		}
		if d.tabScroll < maxScroll {
			rc = tok().Text
		}
		pp.text(left.Min.X+d.cw/2, 1, aw, "<", lc)
		pp.zoneS(left, func() { d.tabScroll = max(d.tabScroll-step, 0) }, sem{role: roleButton, label: s.tr.T("a11y_tabs_prev"), disabled: d.tabScroll == 0})
		pp.text(right.Min.X+d.cw/2, 1, aw, ">", rc)
		pp.zoneS(right, func() { d.tabScroll = min(d.tabScroll+step, maxScroll) }, sem{role: roleButton, label: s.tr.T("a11y_tabs_next"), disabled: d.tabScroll >= maxScroll})
	} else {
		d.tabScroll = 0
	}
	d.tabShown = d.tab
	func() {
		defer clip.Rect(area).Push(gtx.Ops).Pop()
		for _, sl := range slots {
			tab := sl.tab
			x := sl.x - d.tabScroll
			r := image.Rect(x, 0, x+sl.w, stripH)
			c := tok().TextSecondary
			if tab == d.tab {
				pp.fill(r, tok().Selection)
				c = tok().Text
			}
			pp.text(x+d.cw, 1, sl.w, sl.name, c)
			if vis := r.Intersect(area); !vis.Empty() {
				pp.zoneS(vis, func() { s.selectTab(tab) }, sem{role: roleTab, label: sl.name, selected: tab == d.tab})
			}
		}
	}()
}
