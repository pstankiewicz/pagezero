package ui

import (
	"image"
	"image/color"
	"pagezero/internal/ui/icons"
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
	"pagezero/internal/ui/motion"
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
	tabRegs      // the registers as a panel, for a dock too narrow for their column
	tabVariables // the Variables panel's All scope (Locals, Globals and Watch); tabLocals and tabVars are its other scopes
	numTabs
)

// dockRowsDefault is the number of text rows of the dock's content.
const dockRowsDefault = 11

// zone is a clickable rectangle of the last frame: it runs act, or, for
// the dock's chrome, what its kind says (clickZone).
type zone struct {
	r    image.Rectangle
	act  func()
	del  func()            // the Delete key on a list row
	menu func() []menuItem // the items of a right-click, when it has any
	kind zoneKind
	arg  int
}

// debugUI is the state of the debug dock.
type debugUI struct {
	hidden bool // the user hid the dock
	hjkl   bool // h, j, k and l move (the Vim mode's gfxhjkl)
	// retained: the debug session has ended and the dock only keeps the
	// profiler tabs with the last results.
	retained bool
	// restarts is the count of program restarts the dock has seen (see
	// ide.DebugStatus.Restarts).
	restarts uint64
	// idle: the user opened a panel from the Debug menu with no session; the
	// dock shows the panel's "needs a debug session" state and stays until a
	// session starts, the user hides it, or the keyboard leaves it.
	idle bool
	// hadFocus: the keyboard has been in the idle dock, so leaving it closes
	// it; closeReq: Escape in the idle dock asked for it to close.
	hadFocus, closeReq bool
	tab                dockTab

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
	// sel is the selected row of each list tab plus one (0 for none); rowN
	// is the length of the list of the tab drawn; clicks tells a double
	// click on a row; clickAt is the time of the click being handled.
	sel     [numTabs]int
	rowN    int
	clicks  rowClicks
	clickAt time.Time
	// btnRects are the buttons drawn in the last frame (dock coordinates).
	btnRects []image.Rectangle
	tag      struct{}
	// focusReq asks for the keyboard in the dock until it has it (a command
	// opened the panel); Escape gives it back to the editor.
	focusReq bool
	// focusTries counts the frames focusReq has asked, so a request that is
	// never granted ends.
	focusTries int

	top     [numTabs]int // first row shown per tab
	histSeq uint64       // the stop the history tab was scrolled for
	// selSeq is the stop each list tab last drew its rows for: a new stop
	// resets the selection (B35-R2).
	selSeq [numTabs]uint64
	// rwSelID is the Rewind point the user selected, by ID (0 for none): the
	// list grows at the newest end, so a row number would move to another
	// point. rwRows are the IDs drawn last frame (newest first) and rwSel is
	// the selection value set from them.
	rwSelID uint64
	rwRows  []uint64
	rwSel   int
	// enterPend says Enter found its row scrolled out of view: the view
	// moved to it, and pendAct acts on it when the row is drawn.
	enterPend bool
	pendAct   func()
	memAddr   uint16
	// disAt: the disassembly shows from disAddr, not from PC.
	disAt   bool
	disAddr uint16
	// memMoved: the memory view scrolled or was given a new address, so it
	// must be read again.
	memMoved bool
	me       memEdit         // the in-place editing of the memory panel
	stopSeq  uint64          // the stop the source was last shown for
	ioOpen   map[uint16]bool // expanded I/O registers

	prompt prompt
	addr   addrField // the address field of the Memory panel
	// The live preview: reads per second (0: off), when the last read was
	// asked for, and whether the last snapshot is a live one.
	liveHz   int
	winMid   int // the height of what lies between the editors and the dock bar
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
	tlRows      int // routine rows shown in the Raster timeline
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

	// The chrome: the heights of the group row and the panel row, how the
	// groups fit, and what the last frame drew (window tests look at the
	// rectangles). The slices are kept from frame to frame.
	groupH, panelH int
	groupFit       groupFit
	groupRects     [numGroups]image.Rectangle
	// groupInd and panelInd are the marks of the selected group and panel,
	// which slide to the next one; moreFade fades the "more" menu in.
	groupInd, panelInd motion.Span
	moreFade           motion.Value
	// tipRect is the dock button whose tooltip waits or shows, since
	// tipSince.
	tipRect    image.Rectangle
	tipSince   time.Time
	panelRects [numTabs]image.Rectangle
	grpSem     [numGroups]semCache
	panelSem   [numTabs]semCache
	rowTabs    []dockTab
	tabW, actW []int
	tabShow    []bool
	actShow    []bool
	acts       []dockAct
	actRects   []image.Rectangle
	moreOpen   bool
	moreRect   image.Rectangle
	menuRect   image.Rectangle
	menu       []moreItem
	regsShown  bool // the registers column was drawn
	dockW      int  // the width of the dock in the last frame
	// curH is the height of the dock in the last frame; nrows the text rows
	// of its body (0 before the first frame: dockRowsDefault).
	curH, nrows int
	loH, hiH    int // the limits of curH
	// The splitter on top of the dock: its drag, the press that may be the
	// first click of a double click, and the keyboard focus.
	bar        splitter
	barKey     hit
	barFocus   bool
	barStartDp int  // the height at the press of a drag, for Escape
	barHover   bool // the pointer is over the splitter (it shows a grip)
	barPress   time.Time
	regs       regCache
	emptyCache [numTabs]emptyText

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
	gtx   layout.Context
	th    *material.Theme
	d     *debugUI
	size  unit.Sp
	org   image.Point     // the origin of the area being drawn, in dock coordinates
	maxW  int             // the width of the area being drawn; 0 means no limit
	lit   image.Rectangle // the selected list row, in the area's coordinates
	lit2  image.Rectangle // a second row with the selection colour
	litPC image.Rectangle // the row of the program counter (PCRow fill)
}

// at returns a painter for a sub-area of the dock whose top left is org.
func (p *dockPainter) at(org image.Point) *dockPainter {
	q := *p
	q.org = p.org.Add(org)
	return &q
}

// within returns a painter whose text stops at the right edge of an area w
// pixels wide.
func (p *dockPainter) within(w int) *dockPainter {
	q := *p
	q.maxW = w
	return &q
}

// cellW is the width a cell at x of width w may use in an area maxW wide
// (0 for no limit): text that does not fit ends in an ellipsis instead of
// being cut off.
func cellW(x, w, maxW int) int {
	if maxW > 0 && x+w > maxW {
		return maxW - x
	}
	return w
}

// text draws s in the cell at (x, y) of width w pixels, clipped; a text wider
// than the cell, or than the area, ends in an ellipsis.
func (p *dockPainter) text(x, y, w int, s string, c color.NRGBA) {
	w = cellW(x, w, p.maxW)
	s = printable(s)
	if w <= 0 || s == "" {
		return
	}
	if textSpy != nil {
		textSpy(s)
	}
	if y >= p.lit.Min.Y && y < p.lit.Max.Y || y >= p.lit2.Min.Y && y < p.lit2.Max.Y {
		c = tok().OnSelection(c) // text on the selected row keeps its contrast
	} else if y >= p.litPC.Min.Y && y < p.litPC.Max.Y {
		c = tok().OnPCRow(c)
	}
	lb := material.Label(p.th, p.size, s)
	lb.Color, lb.MaxLines = c, 1
	lb.Font = view.MonoFont
	lb.Truncator = "…"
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

// editable marks a cell that a click edits: a thin line under its text of
// textW pixels, and a fill under the pointer. Draw it before the text.
func (p *dockPainter) editable(r image.Rectangle, textW int) {
	d := p.d
	if d.mouse.In(r.Add(p.org)) {
		p.fill(r, tok().Hover)
	}
	line := image.Rect(r.Min.X, r.Max.Y-max(p.gtx.Dp(1), 1), r.Min.X+textW, r.Max.Y)
	c := tok().TextSecondary
	c.A /= 3
	p.fill(line, c)
}

// zone makes the rectangle clickable.
func (p *dockPainter) zone(r image.Rectangle, act func()) {
	p.d.zones = append(p.d.zones, zone{r: r.Add(p.org), act: act})
}

// zoneMenu makes the rectangle clickable, with a context menu for a
// right-click.
func (p *dockPainter) zoneMenu(r image.Rectangle, act func(), menu func() []menuItem) {
	p.d.zones = append(p.d.zones, zone{r: r.Add(p.org), act: act, menu: menu})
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
	d.groupH, d.panelH = gtx.Dp(groupRowDp), gtx.Dp(panelRowDp)
	lb := material.Label(th, size, strings.Repeat("M", 100))
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	dims := lb.Layout(g)
	m.Stop()
	d.cw = max((dims.Size.X+50)/100, 1) // 100 glyphs: the width of one is known to a hundredth of a pixel
}

// winOrg is where the dock's top left is in the window (for a menu opened at
// the pointer): under the editor groups and the strips above the dock.
func (d *debugUI) winOrg(s *state) image.Point {
	return image.Pt(s.mainOrg.X, s.toasts.gridBottom+d.winMid)
}

// focusTriesMax is how many frames a request for the keyboard asks before it
// gives up.
const focusTriesMax = 8

// handle processes the pointer input of the last frame, and h, j, k and l
// of the Vim mode.
func (d *debugUI) handle(gtx layout.Context, s *state) {
	if a := d.pendAct; a != nil {
		d.pendAct = nil
		a()
	}
	fs := []event.Filter{
		pointer.Filter{Target: &d.tag, Kinds: pointer.Press | pointer.Scroll | pointer.Move | pointer.Leave, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	fs = append(fs, d.keyFilters()...)
	if d.focusReq {
		// A tag can only be given the focus once it has been seen with a
		// filter in a frame, so it is asked for until it has it, for a few
		// frames at most.
		d.focusTries++
		if gtx.Focused(&d.tag) || d.focusTries > focusTriesMax {
			d.focusReq, d.focusTries = false, 0
		} else {
			gtx.Execute(key.FocusCmd{Tag: &d.tag})
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		if ke, ok := ev.(key.Event); ok {
			if ke.State == key.Press && (ke.Name == key.NameEscape || ke.Name == key.NameTab) {
				s.focus = true
				d.closeReq = d.closeReq || d.idle && ke.Name == key.NameEscape
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if ke.State == key.Press && d.tab == tabSnapshots && s.snapshotKey(ke) {
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			if ke.State == key.Press {
				if (d.tab == tabSID || d.tab == tabGfx) && d.scrollKey(ke.Name) {
					gtx.Execute(op.InvalidateCmd{})
					continue
				}
				if isVarTab(d.tab) && (ke.Name == key.NameLeftArrow || ke.Name == key.NameRightArrow) {
					dir := 1
					if ke.Name == key.NameLeftArrow {
						dir = -1
					}
					s.cycleVarScope(dir)
					gtx.Execute(op.InvalidateCmd{})
					continue
				}
				if d.tab == tabRegs && s.regsKey(ke.Name) {
					gtx.Execute(op.InvalidateCmd{})
					continue
				}
				if d.tab == tabDisasm && s.disasmKey(ke.Name) {
					gtx.Execute(op.InvalidateCmd{})
					continue
				}
				if ke.Name == key.NameSpace && (d.tab == tabPoints || d.tab == tabIO) {
					ke.Name = key.NameReturn
				}
				if (d.listTab() || d.tab == tabSnapshots) && d.listKey(ke.Name) {
					gtx.Execute(op.InvalidateCmd{})
					continue
				}
				if d.tab == tabTimeline && s.timelineKey(ke.Name) {
					gtx.Execute(op.InvalidateCmd{})
					continue
				}
				if !(d.tab == tabMemory && d.memNav(ke.Name)) {
					d.moveHJKL(ke.Name)
				}
				gtx.Execute(op.InvalidateCmd{})
			}
			continue
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := pe.Position.Round()
		if pe.Kind == pointer.Press && (d.hjkl || d.listTab() || d.tab == tabRegs || d.tab == tabSID || d.tab == tabGfx || d.tab == tabTimeline || d.tab == tabMemory && !pos.In(d.addr.rect)) {
			gtx.Execute(key.FocusCmd{Tag: &d.tag})
		}
		switch pe.Kind {
		case pointer.Move:
			d.mouse = pos
			continue
		case pointer.Leave:
			d.mouse = image.Pt(-1, -1)
			continue
		case pointer.Press:
			if pe.Buttons == pointer.ButtonSecondary {
				for i := len(d.zones) - 1; i >= 0; i-- {
					if pos.In(d.zones[i].r) && d.zones[i].menu != nil {
						s.openContext(d.zones[i].menu(), d.winOrg(s).Add(pos))
						break
					}
				}
				continue
			}
			if pe.Buttons != pointer.ButtonPrimary {
				continue
			}
			hit := false
			for i := len(d.zones) - 1; i >= 0; i-- {
				if pos.In(d.zones[i].r) {
					d.clickAt = gtx.Now
					s.clickZone(d.zones[i])
					hit = true
					break
				}
			}
			if !hit && d.moreOpen {
				d.moreOpen = false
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

// dockHeight is the height of the dock: the one of the last frame, or the
// default for the scale.
func (d *debugUI) dockHeight() int {
	if d.curH > 0 {
		return d.curH
	}
	return d.defaultHeight()
}

// defaultHeight is the height of the dock the user has not resized.
func (d *debugUI) defaultHeight() int {
	return d.groupH + d.panelH + d.rowH*(dockRowsDefault+1)
}

// rows is the number of text rows the panels have.
func (d *debugUI) rows() int {
	if d.nrows <= 0 {
		return dockRowsDefault
	}
	return d.nrows
}

// minDockRows is the fewest rows the user can shrink the dock to.
const minDockRows = 6

// limits are the least and the greatest height of the dock in a column colH
// high.
func (d *debugUI) limits(colH int) (lo, hi int) {
	lo = d.groupH + d.panelH + d.rowH*(minDockRows+1)
	return lo, max(colH*3/5, lo)
}

// heightFor is the height the dock has when the user asked for dp (0: the
// default): never under minDockRows rows, never over 60 % of the column.
func (d *debugUI) heightFor(gtx layout.Context, dp, colH int) int {
	if dp <= 0 {
		return d.defaultHeight()
	}
	lo, hi := d.limits(colH)
	return min(max(gtx.Dp(unit.Dp(dp)), lo), hi)
}

// bodyTop is where the panels start, under the group row and the panel row.
func (d *debugUI) bodyTop() int { return d.groupH + d.panelH }

// layoutDock draws the dock. It must only be called while there is a session
// and the dock is not hidden.
func (s *state) layoutDock(gtx layout.Context) layout.Dimensions {
	d := s.dbg
	th := s.th
	size := unit.Sp(12)
	d.measure(gtx, th, size)
	d.hjkl = s.vimHJKL()
	d.handle(gtx, s)
	d.zones = d.zones[:0]
	d.btnRects = d.btnRects[:0]
	s.rememberPanel(d.tab)

	h := d.heightFor(gtx, s.dockHeightDp, gtx.Constraints.Max.Y)
	d.curH = h
	d.loH, d.hiH = d.limits(gtx.Constraints.Max.Y)
	if n := max((h-d.groupH-d.panelH)/d.rowH-1, 1); n != d.nrows {
		if d.nrows != 0 {
			d.memMoved = true // more or fewer rows to read
		}
		d.nrows = n
	}
	dims := image.Pt(gtx.Constraints.Max.X, h)
	defer clip.Rect{Max: dims}.Push(gtx.Ops).Pop()
	pp := &dockPainter{gtx: gtx, th: th, d: d, size: size}
	pp.fill(image.Rectangle{Max: dims}, tok().Base)
	sem{label: s.tr.T("a11y_dock"), desc: s.tr.T("a11y_panel")}.add(gtx.Ops)
	event.Op(gtx.Ops, &d.tag)

	d.dockW = dims.X
	// The groups and the selected group's panels on top.
	s.layoutGroupRow(pp, dims.X, d.groupH)
	s.layoutPanelRow(pp, dims.X, d.groupH, d.panelH)

	// The registers at the left, the active panel at the right.
	regW := s.regsColumnW(dims.X)
	d.regsShown = regW > 0
	strip := 0 // the strip that brings a collapsed column back
	if regW <= 0 {
		regW = -gtx.Dp(6)
		if s.regsHidden() && s.regsFit(dims.X) {
			strip = gtx.Dp(regsStripDp)
		}
	}
	top := d.bodyTop()
	bodyH := dims.Y - top - d.rowH // the prompt row is at the bottom
	if bodyH < d.rowH {
		bodyH = d.rowH
	}
	if regW > 0 {
		pp.fill(image.Rect(regW, top, regW+1, top+bodyH), tok().Border)
		func() {
			left := image.Rect(0, top, regW, top+bodyH)
			defer clip.Rect(left).Push(gtx.Ops).Pop()
			s.layoutRegisters(pp.at(left.Min).within(left.Dx()), image.Rectangle{Max: left.Size()}, true)
		}()
	}
	if strip > 0 {
		r := image.Rect(0, top, strip, top+bodyH)
		pp.fill(image.Rect(strip-1, top, strip, top+bodyH), tok().Border)
		is := gtx.Dp(kit.SmallIc)
		icons.Draw(gtx.Ops, icons.ChevronRight, image.Rect((strip-is)/2, top+d.rowH/2-is/2, (strip-is)/2+is, top+d.rowH/2+is/2), tok().TextSecondary)
		pp.zoneS(r, s.toggleRegsColumn, btnSem(s.tr.T("dbg_regs_expand")))
	}
	right := image.Rect(max(regW+gtx.Dp(6), gtx.Dp(8), strip+gtx.Dp(6)), top+gtx.Dp(2), dims.X, top+bodyH)
	func() {
		defer clip.Rect(right).Push(gtx.Ops).Pop()
		s.layoutTab(pp.at(right.Min).within(right.Dx()), image.Rectangle{Max: right.Size()})
	}()

	// The prompt row.
	py := dims.Y - d.rowH
	pp.fill(image.Rect(0, py, dims.X, dims.Y), tok().Chrome)
	s.layoutPrompt(pp, gtx, py, dims.X)
	s.layoutMoreMenu(pp, dims.X, dims.Y)
	if s.liveOn() {
		// The next live read: no frames are asked for otherwise.
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second / time.Duration(s.liveRate()))})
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
			if tip := s.dbgErrTip(msg); tip != "" {
				// The sentence is shown; the debugger's own text is one
				// hover away (and read out with the row).
				r := image.Rect(0, y, width, y+d.rowH)
				s.dockTip(pp, r.Add(pp.org), d.mouse.In(r.Add(pp.org)), tip)
				semOnly(gtx, r.Add(pp.org), sem{label: msg, desc: tip})
			}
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
	defer op.Offset(image.Pt(gtx.Dp(8)+lw, y)).Push(gtx.Ops).Pop()
	ed := material.Editor(s.th, &p.ed, "")
	ed.TextSize = 12
	ed.Font = view.MonoFont
	ed.Color = tok().Text
	kit.LineEditor(gtx, s.th, ed, image.Rect(0, 0, max(width-lw-gtx.Dp(16), 10), d.rowH), 0)
}

// keyFilters are the keys the dock reads in its current tab.
func (d *debugUI) keyFilters() []event.Filter {
	// Every tab can hold the keyboard (a panel command moves it here); Escape
	// and Tab give it back to the editor (ux-principles 6.1, 6.2).
	fs := []event.Filter{key.FocusFilter{Target: &d.tag},
		key.Filter{Focus: &d.tag, Name: key.NameEscape},
		key.Filter{Focus: &d.tag, Name: key.NameTab, Optional: key.ModShift}}
	if d.tab == tabSnapshots {
		fs = append(fs,
			key.Filter{Focus: &d.tag, Name: key.NameF2, Optional: key.ModShift},
			key.Filter{Focus: &d.tag, Name: key.NameDeleteForward},
			key.Filter{Focus: &d.tag, Name: key.NameDeleteBackward})
	}
	if d.listTab() || d.tab == tabSnapshots {
		for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter,
			key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd} {
			fs = append(fs, key.Filter{Focus: &d.tag, Name: n})
		}
	}
	// The keys of single tabs: Space acts like Enter where Enter toggles,
	// Delete removes a point or a watch, M marks a disassembly row.
	switch d.tab {
	case tabPoints, tabIO:
		fs = append(fs, key.Filter{Focus: &d.tag, Name: key.NameSpace})
	case tabSID, tabGfx:
		for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd} {
			fs = append(fs, key.Filter{Focus: &d.tag, Name: n})
		}
	case tabRegs:
		for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow,
			key.NameHome, key.NameEnd, key.NameReturn, key.NameEnter, key.NameSpace} {
			fs = append(fs, key.Filter{Focus: &d.tag, Name: n})
		}
	}
	if isVarTab(d.tab) {
		fs = append(fs, key.Filter{Focus: &d.tag, Name: key.NameLeftArrow}, key.Filter{Focus: &d.tag, Name: key.NameRightArrow})
	}
	switch d.tab {
	case tabPoints, tabWatch:
		fs = append(fs, key.Filter{Focus: &d.tag, Name: key.NameDeleteForward}, key.Filter{Focus: &d.tag, Name: key.NameDeleteBackward})
	case tabDisasm:
		fs = append(fs, key.Filter{Focus: &d.tag, Name: "M"})
	}
	if d.tab == tabTimeline {
		for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NameReturn, key.NameEnter} {
			fs = append(fs, key.Filter{Focus: &d.tag, Name: n})
		}
	}
	if d.hjkl {
		for _, n := range []key.Name{"H", "J", "K", "L"} {
			fs = append(fs, key.Filter{Focus: &d.tag, Name: n})
		}
	}
	if d.tab == tabMemory {
		for _, n := range []key.Name{key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd} {
			fs = append(fs, key.Filter{Focus: &d.tag, Name: n})
		}
	}
	return fs
}
