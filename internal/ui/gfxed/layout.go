package gfxed

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// layoutInfo is where things were drawn in the last frame (relative to the
// editor), for hit tests and for tests.
type layoutInfo struct {
	canvas    image.Rectangle // the viewport of the canvas
	origin    image.Point     // top left corner of the canvas picture
	sheet     image.Rectangle
	list      image.Rectangle
	fitZoom   int
	rowH      int
	stateKey  stateKey
	sideW     int
	sheetZoom int
}

// stateKey is what, besides the model, changes what is drawn.
type stateKey struct {
	char, sprite, ink, paper, chr, font, ecm, pal, mode int
	sel                                                 bool
	fview, fflick, tchar, mux                           int
}

// SaveRequested reports, and clears, a request to save (Ctrl+S).
func (e *Editor) SaveRequested() bool {
	r := e.saveReq
	e.saveReq = false
	return r
}

// Focus asks for keyboard focus.
func (e *Editor) Focus(gtx layout.Context) { gtx.Execute(key.FocusCmd{Tag: e}) }

// OwnsKey says the editor handles the key itself while it has the focus (the
// window must not run the command the keymap has on it): F8 and Shift+F8
// step through the marked cells.
func (e *Editor) OwnsKey(name key.Name, mods key.Modifiers) bool {
	return name == key.NameF8 && len(e.marks) > 0 && mods&^key.ModShift == 0
}

// KeyFilters returns the input filters the editor reads while it is laid
// out, for the window's check that a focused widget owns the keys it reads
// (see OwnsKey).
func (e *Editor) KeyFilters() []event.Filter { return e.filters() }

func (e *Editor) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: e},
		key.Filter{Focus: e, Name: key.NameDeleteBackward},
		key.Filter{Focus: e, Name: key.NameDeleteForward},
		key.Filter{Focus: e, Name: key.NameEscape},
		key.Filter{Focus: e, Name: key.NameSpace, Optional: key.ModShift},
	}
	fs = append(fs, e.editKeyFilters()...)
	// Tab and Shift+Tab are ours between the first and the last stop of the
	// ring; at the ends they are left out, and the window moves the focus to
	// the next or the previous pane.
	if e.ringHasNext() {
		fs = append(fs, key.Filter{Focus: e, Name: key.NameTab})
	}
	if e.ring >= 0 {
		fs = append(fs, key.Filter{Focus: e, Name: key.NameTab, Required: key.ModShift})
	}
	if e.ring >= 0 && e.ring < len(e.ringList) {
		for _, n := range []key.Name{key.NameReturn, key.NameEnter} {
			fs = append(fs, key.Filter{Focus: e, Name: n, Optional: key.ModShift})
		}
	}
	// The arrows move the pixel cursor (Shift: a cell), or, in the map of a
	// tile project, the map cursor (Shift: a screen).
	for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
		key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: e, Name: n, Optional: key.ModShift})
	}
	var opt key.Modifiers
	if e.Kind == KindTiles {
		opt = key.ModShift
		for _, n := range []key.Name{"[", "]", ",", "."} {
			fs = append(fs, key.Filter{Focus: e, Name: n})
		}
	}
	if e.HJKL {
		for _, n := range []key.Name{"H", "J", "K", "L"} {
			fs = append(fs, key.Filter{Focus: e, Name: n, Optional: opt})
		}
	}
	if len(e.marks) > 0 {
		// F8 steps through the cells a conversion could not keep.
		fs = append(fs, key.Filter{Focus: e, Name: key.NameF8, Optional: key.ModShift})
	}
	return e.plainFilters(fs)
}

// moveHJKL is h, j, k or l of the Vim mode: the character of the sheet, the
// sprite, or (a bitmap) the view by a character cell.
func (e *Editor) moveHJKL(n key.Name) {
	dx, dy := 0, 0
	switch n {
	case "H":
		dx = -1
	case "L":
		dx = 1
	case "K":
		dy = -1
	case "J":
		dy = 1
	}
	switch e.Kind {
	case KindCharset, KindScreen:
		cur := e.curChar
		if e.Kind == KindScreen {
			cur = e.chr
		}
		last := 255
		if e.Kind == KindScreen && e.ts.Mode() == gfx.TextECM {
			last = 63
		}
		e.SetChar(min(max(cur+dx+16*dy, 0), last))
	case KindSprites:
		e.SetSprite(e.curSprite + dx + dy)
	default:
		step := 8 * e.Zoom()
		// The layout clamps the pan to the image.
		e.panX = max(e.panX+dx*step, 0)
		e.panY = max(e.panY+dy*step, 0)
	}
}

func (e *Editor) handleKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(e.filters()...)
		if !ok {
			return
		}
		if fe, ok := ev.(key.FocusEvent); ok {
			e.focusChanged(fe.Focus)
			continue
		}
		ke, ok := ev.(key.Event)
		if !ok {
			continue
		}
		if ke.State == key.Release {
			if ke.Name == key.NameSpace {
				e.kbdRelease()
				e.mapSpaceUp()
				gtx.Execute(op.InvalidateCmd{})
			}
			continue
		}
		if ke.State != key.Press {
			continue
		}
		if e.ringKey(gtx, ke) {
			continue
		}
		if e.canvasKey(gtx, ke) {
			continue
		}
		if e.plainKey(ke) {
			gtx.Execute(op.InvalidateCmd{})
			continue
		}
		if e.editKey(ke) {
			continue
		}
		switch ke.Name {
		case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd:
			if e.mapActive() {
				e.mapArrow(ke)
				gtx.Execute(op.InvalidateCmd{})
			}
		case key.NameSpace:
			if e.mapActive() {
				e.mapSpaceDown()
				gtx.Execute(op.InvalidateCmd{})
			}
		case "[", "]", ",", ".":
			if e.Kind == KindTiles {
				e.mapKey(ke)
				gtx.Execute(op.InvalidateCmd{})
			}
		case "H", "J", "K", "L":
			if e.Kind == KindTiles {
				e.tileHJKL(ke)
			} else {
				e.moveHJKL(ke.Name)
			}
			gtx.Execute(op.InvalidateCmd{})
		case key.NameDeleteBackward, key.NameDeleteForward:
			if e.mapActive() {
				e.mapDelete()
				gtx.Execute(op.InvalidateCmd{})
			} else if e.sel != nil {
				e.Clear()
			}
		case key.NameF8:
			if ke.Modifiers.Contain(key.ModShift) {
				e.StepMark(-1)
			} else {
				e.StepMark(1)
			}
			gtx.Execute(op.InvalidateCmd{})
		case key.NameEscape:
			if e.strokeOn() {
				e.cancelStroke() // the first Escape ends the stroke only
				gtx.Execute(op.InvalidateCmd{})
				continue
			}
			e.kbdCancel()
			e.sel = nil
		}
	}
}

// palettes are the palettes the editor can show.
var palettes = []struct {
	name string
	p    *screen.Palette
}{{"Pepto", &screen.Pepto}, {"Colodore", &screen.Colodore}, {"VICE", &screen.VICE}}

// Layout draws the editor in the whole constraint area and handles its
// input.
func (e *Editor) Layout(gtx layout.Context, th *material.Theme) layout.Dimensions {
	size := gtx.Constraints.Max
	rowH := gtx.Dp(26)
	e.layout.rowH = rowH
	e.ringList = append(e.ringList[:0], e.ringBuild...)
	e.ringBuild = e.ringBuild[:0]
	e.fixRing()
	e.grp, e.scrollTo = 0, nil
	e.handleKeys(gtx)
	e.handleAddrEditors(gtx)

	if e.seen != e.shared.n {
		e.seen = e.shared.n
		e.rev++
	}
	k := stateKey{char: e.curChar, sprite: e.curSprite, ink: e.ink, paper: e.paper, chr: e.chr, font: e.fontIdx,
		ecm: e.ecmBg, pal: e.palIdx, sel: e.sel != nil}
	if e.Kind == KindScreen {
		k.mode = int(e.ts.Mode())
	}
	if e.Kind == KindTiles {
		k.tchar = e.tiles.char
	}
	if e.Kind == KindFLI {
		e.updateFlicker(gtx)
		k.fview, k.fflick = int(e.fli.view), e.fli.flick
		if e.fli.editorView {
			k.fview += 16
		}
	}
	if k != e.layout.stateKey {
		e.layout.stateKey = k
		e.rev++
	}
	e.ensureCache()

	fill(gtx, image.Rectangle{Max: size}, colPanel())
	func() {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, e)
	}()
	clear(e.rects)
	e.tipSet = false
	e.visR = image.Rectangle{Max: size}
	pad := gtx.Dp(6)
	h := ctlH(gtx)

	// The bar on top: history, clipboard, grids, zoom and palette.
	e.cBar = e.topBar(e.cBar[:0])
	e.grp = grpTop
	y := e.flow(gtx, th, image.Rect(pad, pad, size.X-pad, size.Y), h, e.cBar) + pad
	fill(gtx, image.Rect(0, y, size.X, y+1), colBorder())
	y++
	if e.Kind == KindTiles {
		y = e.layoutTileBars(gtx, th, image.Rect(pad, y+pad, size.X-pad, size.Y), h, size.Y) + pad
		fill(gtx, image.Rect(0, y, size.X, y+1), colBorder())
		y++
	}

	// The animation bar or the multiplexer of a sprite set at the bottom.
	bottom := size.Y
	if e.Kind == KindSprites {
		e.cAnim = e.animCtls(e.cAnim[:0])
		bh := pad + e.flowH(gtx, th, size.X-2*pad, h, e.cAnim) + pad + gtx.Dp(54)
		if e.mux.open {
			bh = max(bh, (size.Y-y)*45/100)
		}
		bottom = max(size.Y-bh, y+gtx.Dp(60))
	}
	body := image.Rect(0, y, size.X, bottom)

	// The tools at the left.
	e.cTools = e.toolPalette(e.cTools[:0])
	cols, cell := 2, gtx.Dp(32)
	for cols < 4 && e.gridAt(gtx, th, image.Rect(0, 0, cols*cell, 1<<20), cols, e.cTools, false)+2*pad > body.Dy() {
		cols++
	}
	pr := image.Rect(body.Min.X, body.Min.Y, body.Min.X+cols*cell+2*pad, body.Max.Y)
	fill(gtx, image.Rect(pr.Max.X, pr.Min.Y, pr.Max.X+1, pr.Max.Y), colBorder())
	func() {
		defer clip.Rect(pr).Push(gtx.Ops).Pop()
		e.sideNow = true
		e.grp, e.scrollTo, e.scrollVis = grpTools, &e.toolScroll, pr
		in := pr.Inset(pad)
		bottom := e.toolGrid(gtx, th, in.Sub(image.Pt(0, e.toolScroll)), cols, e.cTools)
		// The palette scrolls to the control the keyboard is on.
		e.toolScroll = min(max(e.toolScroll, 0), max(bottom+e.toolScroll-in.Max.Y, 0))
		e.scrollTo = nil
		e.sideNow = false
	}()
	body.Min.X = pr.Max.X + 1
	e.layout.sideW = 0
	if e.Kind == KindTiles {
		e.layoutTiles(gtx, th, body)
		e.drawTip(gtx, th, size)
		return layout.Dimensions{Size: size}
	}

	// The canvas, and the properties at the right.
	side := min(max(body.Dx()*34/100, gtx.Dp(210)), gtx.Dp(290), body.Dx()/2)
	if pw, _ := e.canvasPixels(); body.Dx()-side < pw {
		// The picture does not fit at 1x beside the full panel: the panel
		// gives up width (down to a narrow minimum) so that Fit fits it.
		side = min(side, max(body.Dx()-pw, gtx.Dp(150)))
	}
	e.layout.sideW = side
	canvas := image.Rect(body.Min.X, body.Min.Y, body.Max.X-side, body.Max.Y)
	e.layoutCanvas(gtx, th, canvas)
	e.layoutProps(gtx, th, image.Rect(canvas.Max.X, body.Min.Y, body.Max.X, body.Max.Y))
	if e.Kind == KindSprites {
		br := image.Rect(0, body.Max.Y, size.X, size.Y)
		fill(gtx, image.Rect(0, br.Min.Y, size.X, br.Min.Y+1), colBorder())
		if e.mux.open {
			e.layoutMux(gtx, th, br)
		} else {
			e.layoutTimeline(gtx, th, br)
		}
	}
	e.drawTip(gtx, th, size)
	return layout.Dimensions{Size: size}
}

// layoutProps draws the properties panel at the right of the canvas: the
// colour slots and the palette strip, the options of the kind, live editing,
// and the character sheet or the sprite preview and list. It scrolls with
// the wheel when it is taller than the window.
func (e *Editor) layoutProps(gtx layout.Context, th *material.Theme, r image.Rectangle) {
	tr := e.tr
	fill(gtx, r, colPanel())
	fill(gtx, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), colBorder())
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	e.visR = r
	defer func() { e.visR = image.Rectangle{Max: gtx.Constraints.Max} }()
	f := pointer.Filter{Target: &e.propHit, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}}
	for {
		ev, ok := gtx.Event(f)
		if !ok {
			break
		}
		if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Scroll {
			e.propScroll += int(pe.Scroll.Y)
		}
	}
	event.Op(gtx.Ops, &e.propHit)
	pad := gtx.Dp(10)
	h := ctlH(gtx)
	x0, x1 := r.Min.X+pad, r.Max.X-pad
	top := r.Min.Y + pad
	y := top - e.propScroll

	// The colours: click a slot, then a colour.
	y = e.heading(gtx, th, x0, y, x1-x0, tr.T("gfx_sec_colours"))
	e.cSlots = e.slotCtls(e.cSlots[:0])
	e.grp, e.scrollTo, e.scrollVis = grpSlots, &e.propScroll, r
	sh := gtx.Dp(32)
	for i := range e.cSlots {
		e.drawCtl(gtx, th, image.Rect(x0-gtx.Dp(4), y, x1, y+sh), &e.cSlots[i])
		y += sh + gtx.Dp(2)
	}
	y += gtx.Dp(4)
	n := len(e.cSlots)
	e.cSlots = e.swatchCtls(e.cSlots, true)
	e.grp = grpSwatches
	g := gtx.Dp(4)
	sw := max((x1-x0-7*g)/8, gtx.Dp(14))
	swH := min(sw, gtx.Dp(22))
	k := 0
	for i := n; i < len(e.cSlots); i++ {
		if e.cSlots[i].kind != cSwatch {
			continue
		}
		cx, cy := x0+(k%8)*(sw+g), y+(k/8)*(swH+g)
		e.drawCtl(gtx, th, image.Rect(cx, cy, cx+sw, cy+swH), &e.cSlots[i])
		k++
	}
	y += 2*(swH+g) + pad

	// The kind's own options.
	var head string
	e.cKind, head = e.kindCtls(e.cKind[:0])
	e.grp = grpKind
	if head != "" {
		y = e.heading(gtx, th, x0, y, x1-x0, head)
		y = e.flow(gtx, th, image.Rect(x0, y, x1, y+1<<20), h, e.cKind) + pad
	}

	switch e.Kind {
	case KindCharset, KindScreen:
		y = e.heading(gtx, th, x0, y, x1-x0, tr.T("gfx_sec_chars"))
		y = e.layoutSheet(gtx, th, image.Rect(x0, y, x1, y+1<<20)) + pad
	case KindSprites:
		// The list as high as its sprites need, three rows at most (the
		// wheel scrolls it), then the preview.
		y = e.heading(gtx, th, x0, y, x1-x0, tr.T("gfx_kind_sprites"))
		cols := max(1, (x1-x0)/(24*2+6))
		rows := min(max((e.ss.Len()+cols-1)/cols, 1), 3)
		lh := rows * (21*2 + 6)
		e.layoutSpriteList(gtx, th, image.Rect(x0, y, x1, y+lh))
		y += lh + pad
		y = e.heading(gtx, th, x0, y, x1-x0, tr.T("gfx_preview"))
		y = e.layoutSpritePreview(gtx, th, image.Rect(x0, y, x1, y+1<<20)) + pad
	}

	// Live editing in a running VICE.
	e.grp = grpLive
	if e.canLive() {
		y = e.heading(gtx, th, x0, y, x1-x0, tr.T("gfx_live"))
		y = e.layoutLive(gtx, th, image.Rect(x0, y, x1, y+1<<20), h) + pad
	}
	content := y + e.propScroll - top
	e.propScroll = min(max(e.propScroll, 0), max(content-(r.Dy()-pad), 0))
	e.scrollTo = nil
}

func (e *Editor) assign(f func() error) {
	before := e.h.UndoDepth()
	if err := f(); err != nil {
		e.refuse(err)
		return
	}
	e.msg = ""
	if e.h.UndoDepth() != before {
		e.commit()
	} else {
		e.rev++
	}
}

func hex2(v int) string {
	const hex = "0123456789ABCDEF"
	return "$" + string([]byte{hex[v>>4&15], hex[v&15]})
}

func (e *Editor) setMode(m gfx.TextMode) {
	e.assign(func() error { return e.ts.SetMode(m) })
	if m == gfx.TextECM {
		e.chr &= 63
	}
}

func (e *Editor) nextFont() {
	if e.FontsFn != nil {
		e.SetFonts(e.FontsFn())
	}
	if len(e.fonts) > 0 {
		e.fontIdx = (e.fontIdx + 1) % len(e.fonts)
	}
	e.rev++
}

// ---- live editing row ----

func (e *Editor) handleAddrEditors(gtx layout.Context) {
	for {
		ev, ok := e.addrEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			_ = e.SetLiveAddr(strings.TrimSpace(e.addrEd.Text()))
		}
	}
	for {
		ev, ok := e.scrEd.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok && e.ResolveAddr != nil {
			if a, err := e.ResolveAddr(strings.TrimSpace(e.scrEd.Text())); err == nil {
				e.ScreenAddr = a
				e.tiles.liveCol = nil
			} else {
				e.msg = e.tr.TF("gfx_addr_error", map[string]any{"Err": err})
			}
		}
	}
}

// layoutLive draws the live editing section in r: the switch and its state,
// the address of the data and, for a bitmap, of its screen RAM. It returns
// the bottom.
func (e *Editor) layoutLive(gtx layout.Context, th *material.Theme, r image.Rectangle, h int) int {
	if !e.addrFed {
		if e.LiveAddr >= 0 {
			e.addrEd.SetText(formatAddr(e.LiveAddr))
		}
		e.scrEd.SetText(formatAddr(e.ScreenAddr))
		e.addrFed = true
	}
	tr := e.tr
	// The chip: what live editing does now and, when it is off, whether it
	// could be on.
	state := label(tr.T("gfx_live_off"))
	switch {
	case e.Live:
		state.label = tr.T("gfx_live_active")
		if e.LiveAddr >= 0 {
			state.label = tr.TF("gfx_live_active_at", map[string]any{"Addr": formatAddr(e.LiveAddr)})
		}
	case e.Session != nil && e.Session():
		state.label = tr.T("gfx_live_off_running")
	}
	e.cLive = append(e.cLive[:0], tip(tog(b("live", cButton, icons.Monitor, tr.T("gfx_live_switch"), actLive, 0), e.Live), tr.T("gfx_live_tip"), "", 0), state)
	y := e.flow(gtx, th, r, h, e.cLive) + gtx.Dp(6)
	y = e.field(gtx, th, r.Min.X, r.Max.X, y, h, tr.T("gfx_live_addr"), &e.addrEd, tr.T("gfx_live_addr_hint"))
	if e.Kind == KindBitmap {
		y = e.field(gtx, th, r.Min.X, r.Max.X, y+gtx.Dp(4), h, tr.T("gfx_live_screen"), &e.scrEd, "")
	}
	return y
}

// field draws a label and a text field after it from x0 to x1 at y; when the
// label leaves too little room the field goes on the next line. It returns
// the bottom.
func (e *Editor) field(gtx layout.Context, th *material.Theme, x0, x1, y, h int, name string, ed *widget.Editor, hint string) int {
	lw := e.textW(gtx, th, name, ctlSp) + gtx.Dp(8)
	text(gtx, th, name, image.Pt(x0, y+(h-gtx.Sp(14))/2), colDim(), ctlSp)
	x := x0 + lw
	if x1-x < gtx.Dp(48) {
		x, y = x0, y+h
	}
	ed.SemanticLabel = name
	e.editorBox(gtx, th, image.Rect(x, y, x1, y+h), ed, hint)
	return y + h
}

// fieldTip draws a field like field and gives its name a tooltip (the pointer
// over the name shows it; the editor keeps its own pointer handling).
func (e *Editor) fieldTip(gtx layout.Context, th *material.Theme, x0, x1, y, h int, name string, ed *widget.Editor, hint, id, tipText string) int {
	lw := e.textW(gtx, th, name, ctlSp) + gtx.Dp(8)
	r := image.Rect(x0, y, x0+lw, y+h)
	c := &ctl{id: id, tip: tipText, num: noNum, num2: noNum}
	e.sem = semInfo{role: semantic.Button, label: tipText}
	e.hitArea(gtx, id, r, e.sem)
	e.tipFor(id, r, c)
	return e.field(gtx, th, x0, x1, y, h, name, ed, hint)
}

func (e *Editor) editorBox(gtx layout.Context, th *material.Theme, r image.Rectangle, ed *widget.Editor, hint string) {
	fill(gtx, r, colBase())
	m := material.Editor(th, ed, hint)
	m.TextSize = unit.Sp(12)
	m.Color = colText()
	m.HintColor = colDim()
	kit.LineEditor(gtx, th, m, r, gtx.Dp(4))
}

// ---- canvas ----

// floorDiv is integer division rounding towards minus infinity.
func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func (e *Editor) layoutCanvas(gtx layout.Context, th *material.Theme, r image.Rectangle) {
	pw, ph := e.canvasPixels()
	uw, uh := e.unit()
	fit := max(1, min(r.Dx()/max(pw, 1), r.Dy()/max(ph, 1)))
	e.layout.fitZoom = min(fit, 32)
	z := e.Zoom()
	iw, ih := pw*z, ph*z
	e.panX = min(max(e.panX, 0), max(iw-r.Dx(), 0))
	e.panY = min(max(e.panY, 0), max(ih-r.Dy(), 0))
	ox, oy := r.Min.X-e.panX, r.Min.Y-e.panY
	if iw < r.Dx() {
		ox = r.Min.X + (r.Dx()-iw)/2
	}
	if ih < r.Dy() {
		oy = r.Min.Y + (r.Dy()-ih)/2
	}
	e.layout.canvas = r
	e.layout.origin = image.Pt(ox, oy)
	if e.pcReveal {
		e.revealCursor(r, z, uw, uh)
		e.panX = min(max(e.panX, 0), max(iw-r.Dx(), 0))
		e.panY = min(max(e.panY, 0), max(ih-r.Dy(), 0))
		ox, oy = r.Min.X-e.panX, r.Min.Y-e.panY
		if iw < r.Dx() {
			ox = r.Min.X + (r.Dx()-iw)/2
		}
		if ih < r.Dy() {
			oy = r.Min.Y + (r.Dy()-ih)/2
		}
		e.layout.origin = image.Pt(ox, oy)
	}

	defer clip.Rect(r).Push(gtx.Ops).Pop()
	fill(gtx, r, colSunken())

	// Input first: positions are relative to the viewport.
	st := op.Offset(r.Min).Push(gtx.Ops)
	evs := e.area(gtx, "canvas", r.Size(), true)
	st.Pop()
	for _, ev := range evs {
		e.canvasEvent(gtx, ev, r, z, uw, uh)
	}

	drawImage(gtx, e.cache.canvas, image.Pt(ox, oy), float32(z), float32(z))
	cu, cv := uw*z, uh*z // size of a logical pixel on screen
	px := func(lx int) int { return ox + lx*cu }
	py := func(ly int) int { return oy + ly*cv }
	cw, ch := e.canvas().Size()

	if e.gridPixel && cu >= 4 {
		g := gfx.CellGrid(e.canvas())
		e.drawLines(gtx, r, g, px, py, ox, oy, iw, ih, colGrid)
	}
	if e.gridChar {
		g := gfx.CharGrid(e.canvas())
		e.drawLines(gtx, r, g, px, py, ox, oy, iw, ih, colCell)
	}
	if e.gridRaster && (e.bitmapLike() || e.Kind == KindScreen) {
		for _, rl := range gfx.RasterLines(e.canvas()) {
			if e.bitmapLike() && rl.Y%8 != 0 {
				continue
			}
			yy := py(rl.Y)
			fill(gtx, image.Rect(ox, yy, ox+iw, yy+1), colRaster)
			if (e.bitmapLike() && (rl.Y/8)%2 == 0) || e.Kind == KindScreen {
				text(gtx, th, itoa(rl.Line), image.Pt(ox+2, yy+1), colRaster, 9)
			}
		}
	}
	e.drawBug(gtx, px, py, ch)
	for i, m := range e.marks {
		if i >= 4000 {
			break
		}
		r := e.markRect(m)
		fill(gtx, image.Rect(px(r.Min.X), py(r.Min.Y), px(r.Max.X), py(r.Max.Y)), colConfl)
	}
	if m, ok := e.currentMark(); ok {
		r := e.markRect(m)
		outline(gtx, image.Rect(px(r.Min.X), py(r.Min.Y), px(r.Max.X), py(r.Max.Y)), colConflLn, 2)
	}
	if c := e.conflict; c != nil && e.bitmapLike() {
		cr := e.conflictRect(c)
		cell := image.Rect(px(cr.Min.X), py(cr.Min.Y), px(cr.Max.X), py(cr.Max.Y))
		fill(gtx, cell, colConfl)
		outline(gtx, cell, colConflLn, 2)
	}
	if e.sel != nil {
		s := *e.sel
		outline(gtx, image.Rect(px(s.X), py(s.Y), px(s.X+s.W), py(s.Y+s.H)), colSelect, 1)
	}
	if e.drawing {
		e.drawPreview(gtx, px, py, cu, cv, cw, ch)
	}
	if h := e.hover; h != nil {
		fill(gtx, image.Rect(px(h.X), py(h.Y), px(h.X+1), py(h.Y+1)), colPreview)
	}
	e.drawCursor(gtx, r, px, py)
}

// focusChanged is the editor gaining or losing the keyboard: it comes in on
// the canvas and leaves from it, and a stroke made with Space ends when it
// goes.
func (e *Editor) focusChanged(on bool) {
	e.setRing(-1)
	if !on {
		e.kbdCancel()
	}
}

// hoverAt shows what the pencil would do at a pixel of a picture whose model
// paints (FLI, NUFLI): the pixel is lit when the change exists, and the
// reason is said when it does not. Nothing is changed.
func (e *Editor) hoverAt(pt image.Point, inside bool) {
	if e.hoverRefused {
		e.conflict, e.msg, e.hoverRefused = nil, "", false
	}
	e.hover = nil
	if !inside || e.drawing || e.tool != ToolPencil || e.previewOnly() {
		return
	}
	p, ok := e.canvas().(gfx.Painter)
	if !ok {
		return
	}
	if _, err := p.PaintPreview(pt.X, pt.Y, e.inkValue()); err != nil {
		e.refuse(err)
		e.hoverRefused = true
		return
	}
	e.hover = &pt
}

func (e *Editor) drawLines(gtx layout.Context, r image.Rectangle, g gfx.Overlay, px, py func(int) int, ox, oy, iw, ih int, c color.NRGBA) {
	for _, x := range g.X {
		xx := px(x)
		if xx >= r.Min.X && xx <= r.Max.X {
			fill(gtx, image.Rect(xx, oy, xx+1, oy+ih), c)
		}
	}
	for _, y := range g.Y {
		yy := py(y)
		if yy >= r.Min.Y && yy <= r.Max.Y {
			fill(gtx, image.Rect(ox, yy, ox+iw, yy+1), c)
		}
	}
}

// drawPreview shows the shape being dragged.
func (e *Editor) drawPreview(gtx layout.Context, px, py func(int) int, cu, cv, cw, ch int) {
	var pts [][2]int
	a, b := e.start, e.cur
	switch e.tool {
	case ToolLine:
		pts = gfx.LinePoints(a.X, a.Y, b.X, b.Y)
	case ToolRect, ToolRectFill:
		pts = gfx.RectPoints(a.X, a.Y, b.X, b.Y, e.tool == ToolRectFill)
	case ToolEllipse, ToolEllipseFill:
		pts = gfx.EllipsePoints(a.X, a.Y, b.X, b.Y, e.tool == ToolEllipseFill)
	case ToolSelect:
		r := gfx.NewRect(a.X, a.Y, b.X, b.Y)
		outline(gtx, image.Rect(px(r.X), py(r.Y), px(r.X+r.W), py(r.Y+r.H)), colSelect, 1)
		return
	default:
		return
	}
	for _, p := range pts {
		if p[0] < 0 || p[1] < 0 || p[0] >= cw || p[1] >= ch {
			continue
		}
		fill(gtx, image.Rect(px(p[0]), py(p[1]), px(p[0]+1), py(p[1]+1)), colPreview)
	}
}

// pixelAt maps a point of the viewport to logical pixel coordinates (they
// may be outside the canvas).
func (e *Editor) pixelAt(p image.Point, r image.Rectangle, z, uw, uh int) image.Point {
	lx := p.X + r.Min.X - e.layout.origin.X
	ly := p.Y + r.Min.Y - e.layout.origin.Y
	return image.Pt(floorDiv(lx, uw*z), floorDiv(ly, uh*z))
}

func (e *Editor) canvasEvent(gtx layout.Context, ev pointer.Event, r image.Rectangle, z, uw, uh int) {
	pt := e.pixelAt(ev.Position.Round(), r, z, uw, uh)
	cw, ch := e.canvas().Size()
	inside := pt.X >= 0 && pt.Y >= 0 && pt.X < cw && pt.Y < ch
	clamp := image.Pt(min(max(pt.X, 0), cw-1), min(max(pt.Y, 0), ch-1))
	switch ev.Kind {
	case pointer.Move:
		e.hoverAt(pt, inside)
	case pointer.Press:
		e.hover = nil
		gtx.Execute(key.FocusCmd{Tag: e})
		e.setRing(-1)
		if ev.Buttons&(pointer.ButtonPrimary|pointer.ButtonSecondary) == 0 || !inside {
			return
		}
		e.pc = pt
		e.pressAt(pt, ev.Buttons.Contain(pointer.ButtonSecondary))
	case pointer.Drag:
		if e.drawing {
			e.dragTo(clamp)
			e.pc = clamp
		}
	case pointer.Release:
		if e.drawing {
			e.release(clamp)
		}
	case pointer.Scroll:
		switch {
		case ev.Modifiers.Contain(key.ModShortcut):
			if ev.Scroll.Y < 0 {
				e.SetZoom(e.Zoom() + 1)
			} else if ev.Scroll.Y > 0 {
				e.SetZoom(max(e.Zoom()-1, 1))
			}
		case ev.Modifiers.Contain(key.ModShift):
			e.panX += int(ev.Scroll.Y) + int(ev.Scroll.X)
		default:
			e.panY += int(ev.Scroll.Y)
			e.panX += int(ev.Scroll.X)
		}
	}
}

// pressAt starts a stroke or a shape at a logical pixel.
func (e *Editor) pressAt(pt image.Point, secondary bool) {
	e.conflict, e.msg = nil, ""
	e.pressPt = pt
	if e.previewOnly() {
		e.msg = e.tr.T("gfx_fli_preview_only")
		return
	}
	e.button = 0
	if secondary {
		e.button = 1
	}
	v := e.valueFor(e.button)
	switch e.tool {
	case ToolFill:
		e.run(func(c gfx.Canvas) error { return gfx.FloodFill(c, pt.X, pt.Y, v) })
	case ToolPencil:
		e.drawing = true
		e.last = pt
		e.canvas().Begin()
		e.depth0 = e.h.UndoDepth()
		e.pencil(pt, pt)
	default:
		e.drawing = true
		e.start, e.cur = pt, pt
	}
}

// pencil draws the line from a to b pixel by pixel. A pixel the C64 cannot
// show is skipped and explained.
func (e *Editor) pencil(a, b image.Point) {
	c := e.canvas()
	v := e.valueFor(e.button)
	pt, painter := c.(gfx.Painter)
	for _, p := range gfx.LinePoints(a.X, a.Y, b.X, b.Y) {
		var err error
		if painter {
			// The model chooses the fewest changes that give the pixel its
			// colour and leave the others alone.
			_, err = pt.Paint(p[0], p[1], v)
		} else {
			err = c.Set(p[0], p[1], v)
		}
		if err != nil {
			e.refuse(err)
		}
	}
}

func (e *Editor) dragTo(pt image.Point) {
	if e.tool == ToolPencil {
		if pt != e.last {
			e.pencil(e.last, pt)
			e.last = pt
		}
		return
	}
	e.cur = pt
}

func (e *Editor) release(pt image.Point) {
	e.drawing = false
	if e.tool == ToolPencil {
		e.canvas().End()
		if e.h.UndoDepth() != e.depth0 {
			e.commit()
		}
		return
	}
	a, b := e.start, pt
	v := e.valueFor(e.button)
	switch e.tool {
	case ToolSelect:
		if a == b {
			e.sel = nil
			return
		}
		r := gfx.NewRect(a.X, a.Y, b.X, b.Y)
		e.sel = &r
	case ToolLine:
		e.run(func(c gfx.Canvas) error { return gfx.Line(c, a.X, a.Y, b.X, b.Y, v) })
	case ToolRect, ToolRectFill:
		f := e.tool == ToolRectFill
		e.run(func(c gfx.Canvas) error { return gfx.Rectangle(c, a.X, a.Y, b.X, b.Y, v, f) })
	case ToolEllipse, ToolEllipseFill:
		f := e.tool == ToolEllipseFill
		e.run(func(c gfx.Canvas) error { return gfx.Ellipse(c, a.X, a.Y, b.X, b.Y, v, f) })
	}
}

// ---- character sheet (charset and text screen) ----

// layoutSheet draws the sheet of 256 characters from the top left of r, as
// large as its width allows (up to 3x), and the selected character under it.
// It returns the bottom.
func (e *Editor) layoutSheet(gtx layout.Context, th *material.Theme, r image.Rectangle) int {
	z := min(max(1, r.Dx()/128), 3)
	e.layout.sheetZoom = z
	sr := image.Rect(r.Min.X, r.Min.Y, r.Min.X+128*z, r.Min.Y+128*z)
	e.layout.sheet = sr
	st := op.Offset(sr.Min).Push(gtx.Ops)
	evs := e.area(gtx, "sheet", sr.Size(), false)
	st.Pop()
	for _, ev := range evs {
		if ev.Kind != pointer.Press && ev.Kind != pointer.Drag {
			continue
		}
		p := ev.Position.Round()
		cx, cy := p.X/(8*z), p.Y/(8*z)
		if cx < 0 || cy < 0 || cx > 15 || cy > 15 {
			continue
		}
		code := cy*16 + cx
		if e.Kind == KindScreen && e.ts.Mode() == gfx.TextECM && code > 63 {
			continue
		}
		e.SetChar(code)
		gtx.Execute(key.FocusCmd{Tag: e})
		gtx.Execute(op.InvalidateCmd{})
	}
	drawImage(gtx, e.cache.sheet, sr.Min, float32(z), float32(z))
	cur := e.curChar
	if e.Kind == KindScreen {
		cur = e.chr
	}
	cell := image.Rect(sr.Min.X+(cur%16)*8*z, sr.Min.Y+(cur/16)*8*z, sr.Min.X+(cur%16+1)*8*z, sr.Min.Y+(cur/16+1)*8*z)
	outline(gtx, cell, colSelect, 1)
	y := sr.Max.Y + gtx.Dp(4)
	if e.Kind == KindScreen && e.fontData() == nil {
		// The hint is an instruction: it wraps in the panel's width.
		lines := e.wrapLabel(gtx, th, e.tr.T("gfx_no_font"), max(r.Max.X-sr.Min.X, 1))
		for _, l := range lines {
			text(gtx, th, l, image.Pt(sr.Min.X, y), colDim(), ctlSp)
			y += gtx.Dp(16)
		}
		return y + gtx.Dp(2)
	} else {
		c := label(e.tr.T("gfx_char"))
		c.num, c.hex = cur, true
		e.drawLabel(gtx, th, &c, sr.Min.X, y, gtx.Dp(18), r.Max.X, colDim())
	}
	return y + gtx.Dp(18)
}

// ---- helpers for the window ----

// Tick is the frame time at which the animation needs its next frame; the
// zero time when nothing is playing.
func (e *Editor) wakeAt(now time.Time) time.Time { return e.anim.next(now, e) }
