package gfxed

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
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

func (e *Editor) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: e},
		key.Filter{Focus: e, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift},
		key.Filter{Focus: e, Name: "Y", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "S", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "C", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: "V", Required: key.ModShortcut},
		key.Filter{Focus: e, Name: key.NameDeleteBackward},
		key.Filter{Focus: e, Name: key.NameDeleteForward},
		key.Filter{Focus: e, Name: key.NameEscape},
	}
	// Shift moves a screen at a time in the map of a tile project.
	var opt key.Modifiers
	if e.Kind == KindTiles {
		opt = key.ModShift
		for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd} {
			fs = append(fs, key.Filter{Focus: e, Name: n, Optional: key.ModShift})
		}
		for _, n := range []key.Name{"[", "]", ",", "."} {
			fs = append(fs, key.Filter{Focus: e, Name: n})
		}
	}
	if e.HJKL {
		for _, n := range []key.Name{"H", "J", "K", "L"} {
			fs = append(fs, key.Filter{Focus: e, Name: n, Optional: opt})
		}
	}
	return fs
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
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd:
			if e.Kind == KindTiles && e.tiles.mapFocus {
				e.mapKey(ke)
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
		case "Z":
			if ke.Modifiers.Contain(key.ModShift) {
				e.Redo()
			} else {
				e.Undo()
			}
		case "Y":
			e.Redo()
		case "S":
			e.saveReq = true
		case "C":
			e.Copy()
		case "V":
			e.Paste()
		case key.NameDeleteBackward, key.NameDeleteForward:
			if e.sel != nil {
				e.Clear()
			}
		case key.NameEscape:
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

	fill(gtx, image.Rectangle{Max: size}, colPanel)
	func() {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, e)
	}()

	y := 2
	e.row(gtx, th, 4, y, rowH-2, e.toolItems())
	y += rowH
	e.row(gtx, th, 4, y, rowH-2, e.actionItems())
	y += rowH
	x := e.row(gtx, th, 4, y, rowH-2, e.paletteItems())
	e.row(gtx, th, x+gtx.Dp(8), y, rowH-2, e.targetItems(th))
	y += rowH
	e.row(gtx, th, 4, y, rowH-2, e.optionItems())
	y += rowH
	e.row(gtx, th, 4, y, rowH-2, e.kindItems())
	y += rowH
	if rows := e.extraRows(); len(rows) > 0 {
		for _, r := range rows {
			e.row(gtx, th, 4, y, rowH-2, r)
			y += rowH
		}
		if e.Kind == KindTiles {
			e.layoutTileMeta(gtx, th, y, rowH-2)
			y += rowH
			e.layoutLive(gtx, th, y, rowH-2)
			y += rowH
		}
	} else if e.canLive() {
		e.layoutLive(gtx, th, y, rowH-2)
		y += rowH
	}

	bottom := 0
	if e.Kind == KindSprites {
		bottom = 4*rowH + 4
		if e.mux.open {
			bottom = max(bottom, (size.Y-y)*45/100)
		}
	}
	body := image.Rect(0, y, size.X, size.Y-bottom)
	side := 0
	if !e.bitmapLike() && e.Kind != KindTiles {
		side = min(gtx.Dp(300), body.Dx()/2)
	}
	e.layout.sideW = side
	if e.Kind == KindTiles {
		e.layoutTiles(gtx, th, body)
		return layout.Dimensions{Size: size}
	}
	canvas := image.Rect(body.Min.X, body.Min.Y, body.Max.X-side, body.Max.Y)
	e.layoutCanvas(gtx, th, canvas)
	switch e.Kind {
	case KindCharset, KindScreen:
		e.layoutSheet(gtx, th, image.Rect(canvas.Max.X, body.Min.Y, body.Max.X, body.Max.Y))
	case KindSprites:
		e.layoutSpriteSide(gtx, th, image.Rect(canvas.Max.X, body.Min.Y, body.Max.X, body.Max.Y))
		if e.mux.open {
			e.layoutMux(gtx, th, image.Rect(0, body.Max.Y, size.X, size.Y))
		} else {
			e.layoutTimeline(gtx, th, image.Rect(0, body.Max.Y, size.X, size.Y))
		}
	}
	return layout.Dimensions{Size: size}
}

// ---- rows ----

func (e *Editor) toolItems() []item {
	var out []item
	for t := Tool(0); t < numTools; t++ {
		t := t
		out = append(out, item{id: "tool" + itoa(int(t)), label: toolName(e.tr, t), on: e.tool == t, act: func() { e.tool = t }})
	}
	out = append(out,
		item{id: "undo", label: e.tr.T("gfx_undo"), act: func() { e.Undo() }},
		item{id: "redo", label: e.tr.T("gfx_redo"), act: func() { e.Redo() }})
	return out
}

func (e *Editor) actionItems() []item {
	return []item{
		{id: "fliph", label: e.tr.T("gfx_flip_h"), act: e.FlipH},
		{id: "flipv", label: e.tr.T("gfx_flip_v"), act: e.FlipV},
		{id: "rot", label: e.tr.T("gfx_rotate"), act: e.Rotate},
		{id: "shl", label: "←", w: 26, act: func() { e.Shift(-1, 0) }},
		{id: "shr", label: "→", w: 26, act: func() { e.Shift(1, 0) }},
		{id: "shu", label: "↑", w: 26, act: func() { e.Shift(0, -1) }},
		{id: "shd", label: "↓", w: 26, act: func() { e.Shift(0, 1) }},
		{id: "swap", label: e.tr.T("gfx_swap"), act: e.Swap},
		{id: "clear", label: e.tr.T("gfx_clear"), act: e.Clear},
		{id: "copy", label: e.tr.T("gfx_copy"), act: e.Copy},
		{id: "paste", label: e.tr.T("gfx_paste"), act: e.Paste},
	}
}

// target is something the palette strip assigns a colour to.
type target struct {
	label string
	pen   int // the pen a drawing target selects, -1 for none
	get   func() int
	set   func(int) error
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

func (e *Editor) targets() []target {
	tr := e.tr
	switch e.Kind {
	case KindCharset:
		cs := e.cs
		pen := func(i int, name string) target {
			slot := func() (a [4]uint8) { bg, fg, m1, m2 := cs.Colours(); return [4]uint8{bg, fg, m1, m2} }
			idx := [4]int{0, 1, 2, 3}[i]
			return target{label: penName(tr, name), pen: i,
				get: func() int { return int(slot()[idx]) },
				set: func(c int) error {
					s := slot()
					s[idx] = uint8(c)
					return cs.SetColours(s[0], s[1], s[2], s[3])
				}}
		}
		if cs.Multi() {
			// Pen order on screen: 0 $D021, 1 $D022, 2 $D023, 3 colour RAM.
			return []target{pen2(pen(0, "gfx_pen_bg"), 0), pen2(pen(2, "gfx_pen_mc1"), 1), pen2(pen(3, "gfx_pen_mc2"), 2), pen2(pen(1, "gfx_pen_fg"), 3)}
		}
		return []target{pen2(pen(0, "gfx_pen_bg"), 0), pen2(pen(1, "gfx_pen_fg"), 1)}
	case KindSprites:
		sp := e.ss.Sprite(e.curSprite)
		bgT := target{label: tr.T("gfx_pen_bg_preview"), pen: -1,
			get: func() int { b, _, _ := e.ss.Colours(); return int(b) },
			set: func(c int) error { _, a, b := e.ss.Colours(); return e.ss.SetColours(uint8(c), a, b) }}
		colT := target{label: tr.T("gfx_pen_sprite"), pen: 1,
			get: func() int { return int(sp.Colour()) },
			set: func(c int) error { return sp.SetColour(uint8(c)) }}
		if sp.Multi() {
			colT.pen = 2
			mc1 := target{label: tr.T("gfx_pen_mc1"), pen: 1,
				get: func() int { _, a, _ := e.ss.Colours(); return int(a) },
				set: func(c int) error { b, _, m := e.ss.Colours(); return e.ss.SetColours(b, uint8(c), m) }}
			mc2 := target{label: tr.T("gfx_pen_mc2"), pen: 3,
				get: func() int { _, _, m := e.ss.Colours(); return int(m) },
				set: func(c int) error { b, a, _ := e.ss.Colours(); return e.ss.SetColours(b, a, uint8(c)) }}
			return []target{mc1, colT, mc2, bgT}
		}
		return []target{colT, bgT}
	case KindTiles:
		return e.tileTargets()
	case KindFLI, KindNUFLI:
		out := []target{
			{label: tr.T("gfx_ink"), pen: -1, get: func() int { return e.ink }, set: func(c int) error { e.ink = c; return nil }},
			{label: tr.T("gfx_paper"), pen: -1, get: func() int { return e.paper }, set: func(c int) error { e.paper = c; return nil }},
		}
		if e.Kind == KindFLI {
			out = append(out, target{label: tr.T("gfx_border"), pen: -1, get: func() int { return int(e.fl.Border()) }, set: func(c int) error { return e.fl.SetBorder(uint8(c)) }})
			if e.fl.Mode().Multi() {
				out = append(out, target{label: tr.T("gfx_background"), pen: -1, get: func() int { return int(e.fl.Background()) },
					set: func(c int) error { return e.fl.SetBackground(uint8(c)) }})
			}
		}
		return out
	case KindBitmap:
		out := []target{
			{label: tr.T("gfx_ink"), pen: -1, get: func() int { return e.ink }, set: func(c int) error { e.ink = c; return nil }},
			{label: tr.T("gfx_paper"), pen: -1, get: func() int { return e.paper }, set: func(c int) error { e.paper = c; return nil }},
			{label: tr.T("gfx_border"), pen: -1, get: func() int { return int(e.bm.Border()) }, set: func(c int) error { return e.bm.SetBorder(uint8(c)) }},
		}
		if e.bm.Multi() {
			out = append(out, target{label: tr.T("gfx_background"), pen: -1, get: func() int { return int(e.bm.Background()) },
				set: func(c int) error { return e.bm.SetBackground(uint8(c)) }})
		}
		return out
	}
	out := []target{
		{label: tr.T("gfx_ink"), pen: -1, get: func() int { return e.ink }, set: func(c int) error { e.ink = c; return nil }},
		{label: tr.T("gfx_border"), pen: -1, get: func() int { return int(e.ts.Border()) }, set: func(c int) error { return e.ts.SetBorder(uint8(c)) }},
	}
	n := 1
	switch e.ts.Mode() {
	case gfx.TextMulticolour:
		n = 3
	case gfx.TextECM:
		n = 4
	}
	for i := 0; i < n; i++ {
		i := i
		out = append(out, target{label: tr.T("gfx_background") + " " + itoa(i), pen: -1,
			get: func() int { return int(e.ts.Background(i)) },
			set: func(c int) error {
				if e.ts.Mode() == gfx.TextECM {
					e.ecmBg = i
				}
				return e.ts.SetBackground(i, uint8(c))
			}})
	}
	return out
}

// pen2 sets the pen value a target selects (the pen of the target list is
// the value drawn; the colour slot is a different thing).
func pen2(t target, pen int) target { t.pen = pen; return t }

func (e *Editor) currentTarget() target {
	ts := e.targets()
	e.target = min(max(e.target, 0), len(ts)-1)
	return ts[e.target]
}

func (e *Editor) paletteItems() []item {
	cur := e.currentTarget().get()
	var out []item
	for c := 0; c < 16; c++ {
		c := c
		ring := 0
		if c == cur {
			ring = 1
		} else if e.bitmapLike() && c == e.paper {
			ring = 2
		}
		out = append(out, item{id: "pal" + itoa(c), swatch: c + 1, w: 20, ring: ring,
			act: func() {
				t := e.currentTarget()
				if t.set == nil {
					return
				}
				e.assign(func() error { return t.set(c) })
			},
			right: func() {
				if e.bitmapLike() {
					e.paper = c
				}
			}})
	}
	return out
}

func (e *Editor) targetItems(th *material.Theme) []item {
	var out []item
	for i, t := range e.targets() {
		i, t := i, t
		out = append(out, item{id: "tgt" + itoa(i), label: t.label + " " + itoa(t.get()), on: e.target == i,
			act: func() {
				e.target = i
				if t.pen >= 0 {
					e.ink = t.pen
				}
			}})
	}
	return out
}

func (e *Editor) optionItems() []item {
	zoom := "Z " + itoa(e.Zoom())
	if e.zoom == 0 {
		zoom = e.tr.T("gfx_fit") + " " + itoa(e.Zoom())
	}
	return []item{
		{id: "gchar", label: e.tr.T("gfx_grid_char"), on: e.gridChar, act: func() { e.gridChar = !e.gridChar }},
		{id: "gpix", label: e.tr.T("gfx_grid_pixel"), on: e.gridPixel, act: func() { e.gridPixel = !e.gridPixel }},
		{id: "graster", label: e.tr.T("gfx_grid_raster"), on: e.gridRaster, act: func() { e.gridRaster = !e.gridRaster }},
		{id: "zout", label: "−", w: 26, act: func() { e.SetZoom(max(e.Zoom()-1, 1)) }},
		{id: "zlabel", label: zoom, w: 72},
		{id: "zin", label: "+", w: 26, act: func() { e.SetZoom(e.Zoom() + 1) }},
		{id: "zfit", label: e.tr.T("gfx_fit"), act: func() { e.SetZoom(0) }},
		{id: "pal", label: palettes[e.palIdx].name, w: 76, act: func() {
			e.palIdx = (e.palIdx + 1) % len(palettes)
			e.pal = palettes[e.palIdx].p
		}},
	}
}

func (e *Editor) kindItems() []item {
	tr := e.tr
	switch e.Kind {
	case KindCharset:
		return []item{
			{id: "cmc", label: tr.T("gfx_multicolour"), on: e.cs.Multi(), act: func() {
				e.assign(func() error { e.cs.SetMulti(!e.cs.Multi()); e.ink = min(e.ink, e.maxPen()); return nil })
			}},
			{id: "clabel", label: tr.T("gfx_char") + " " + hex2(e.curChar), w: 90},
		}
	case KindScreen:
		mode := e.ts.Mode()
		items := []item{
			{id: "mstd", label: tr.T("gfx_text_std"), on: mode == gfx.TextStandard, act: func() { e.setMode(gfx.TextStandard) }},
			{id: "mmc", label: tr.T("gfx_text_mc"), on: mode == gfx.TextMulticolour, act: func() { e.setMode(gfx.TextMulticolour) }},
			{id: "mecm", label: tr.T("gfx_text_ecm"), on: mode == gfx.TextECM, act: func() { e.setMode(gfx.TextECM) }},
		}
		name := tr.T("gfx_font_none")
		if e.fontIdx < len(e.fonts) {
			name = e.fonts[e.fontIdx].Name
		}
		return append(items,
			item{id: "font", label: tr.T("gfx_font") + ": " + name, w: max(120, 14+7*len([]rune(name))+7*len([]rune(tr.T("gfx_font")+": "))), act: e.nextFont},
			item{id: "tlabel", label: tr.T("gfx_char") + " " + hex2(e.chr), w: 90})
	case KindSprites:
		sp := e.ss.Sprite(e.curSprite)
		return []item{
			{id: "smc", label: tr.T("gfx_multicolour"), on: sp.Multi(), act: func() {
				e.assign(func() error { err := sp.SetMulti(!sp.Multi()); e.ink = min(e.ink, e.maxPen()); return err })
			}},
			{id: "sx", label: tr.T("gfx_expand_x"), on: sp.ExpandX(), act: func() { e.assign(func() error { sp.SetExpand(!sp.ExpandX(), sp.ExpandY()); return nil }) }},
			{id: "sy", label: tr.T("gfx_expand_y"), on: sp.ExpandY(), act: func() { e.assign(func() error { sp.SetExpand(sp.ExpandX(), !sp.ExpandY()); return nil }) }},
			{id: "sov", label: tr.T("gfx_overlay"), on: sp.IsOverlay(), act: func() { e.assign(func() error { return sp.SetOverlay(!sp.IsOverlay()) }) }},
			{id: "sadd", label: tr.T("gfx_sprite_add"), act: func() {
				i := e.curSprite + 1
				e.assign(func() error { return e.ss.Add(i) })
				e.curSprite = min(i, e.ss.Len()-1)
			}},
			{id: "sdel", label: tr.T("gfx_sprite_remove"), act: func() {
				i := e.curSprite
				e.assign(func() error { return e.ss.Remove(i) })
				e.curSprite = min(i, e.ss.Len()-1)
				e.anim.clamp(e.ss)
			}},
			{id: "smux", label: tr.T("gfx_mux"), on: e.mux.open, act: func() { e.SetMuxOpen(!e.mux.open) }},
			{id: "slabel", label: tr.T("gfx_sprite") + " " + itoa(e.curSprite) + "/" + itoa(e.ss.Len()), w: 90},
		}
	}
	switch e.Kind {
	case KindTiles:
		return e.tileItems()[0]
	case KindFLI, KindNUFLI:
		return e.fliItems()
	}
	kind := tr.T("gfx_bitmap_hires")
	if e.bm.Multi() {
		kind = tr.T("gfx_bitmap_mc")
	}
	return []item{{id: "bkind", label: kind, w: 140}}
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

func (e *Editor) layoutLive(gtx layout.Context, th *material.Theme, y, h int) {
	if !e.addrFed {
		if e.LiveAddr >= 0 {
			e.addrEd.SetText(formatAddr(e.LiveAddr))
		}
		e.scrEd.SetText(formatAddr(e.ScreenAddr))
		e.addrFed = true
	}
	label := e.tr.T("gfx_live")
	on := e.Live
	x := e.row(gtx, th, 4, y, h, []item{{id: "live", label: label, on: on, act: func() { e.SetLive(!e.Live) }}})
	x += gtx.Dp(4)
	text(gtx, th, e.tr.T("gfx_live_addr"), image.Pt(x, y+3), colDim, 12)
	x += gtx.Dp(unit.Dp(len([]rune(e.tr.T("gfx_live_addr")))*7 + 8))
	box := image.Rect(x, y, x+gtx.Dp(120), y+h)
	e.editorBox(gtx, th, box, &e.addrEd, e.tr.T("gfx_live_addr_hint"))
	x = box.Max.X + gtx.Dp(8)
	if e.Kind == KindTiles {
		// The characters go to the address; the colours only when asked.
		x = e.row(gtx, th, x, y, h, []item{{id: "livecol", label: e.tr.T("gfx_live_colours"), on: e.tiles.liveColours,
			act: func() { e.SetLiveColours(!e.tiles.liveColours) }}}) + gtx.Dp(8)
		text(gtx, th, e.tr.T("gfx_live_colour_addr"), image.Pt(x, y+3), colDim, 12)
		x += gtx.Dp(unit.Dp(len([]rune(e.tr.T("gfx_live_colour_addr")))*7 + 8))
		box2 := image.Rect(x, y, x+gtx.Dp(100), y+h)
		e.editorBox(gtx, th, box2, &e.scrEd, "")
		x = box2.Max.X + gtx.Dp(8)
	}
	if e.Kind == KindBitmap {
		text(gtx, th, e.tr.T("gfx_live_screen"), image.Pt(x, y+3), colDim, 12)
		x += gtx.Dp(unit.Dp(len([]rune(e.tr.T("gfx_live_screen")))*7 + 8))
		box2 := image.Rect(x, y, x+gtx.Dp(100), y+h)
		e.editorBox(gtx, th, box2, &e.scrEd, "")
		x = box2.Max.X + gtx.Dp(8)
	}
	state := e.tr.T("gfx_live_off")
	if e.Live {
		state = e.tr.T("gfx_live_active")
	}
	text(gtx, th, state, image.Pt(x, y+3), colDim, 12)
	if e.Kind == KindTiles {
		text(gtx, th, e.tr.T("gfx_live_tiles_hint"), image.Pt(x+gtx.Dp(unit.Dp(len([]rune(state))*7+16)), y+3), colDim, 12)
	}
}

func (e *Editor) editorBox(gtx layout.Context, th *material.Theme, r image.Rectangle, ed *widget.Editor, hint string) {
	fill(gtx, r, color.NRGBA{R: 0x1d, G: 0x20, B: 0x27, A: 0xff})
	st := op.Offset(r.Min.Add(image.Pt(gtx.Dp(4), gtx.Dp(3)))).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(r.Size().Sub(image.Pt(gtx.Dp(8), gtx.Dp(4))))
	m := material.Editor(th, ed, hint)
	m.TextSize = unit.Sp(12)
	m.Color = colText
	m.HintColor = colDim
	m.Layout(g)
	st.Pop()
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

	defer clip.Rect(r).Push(gtx.Ops).Pop()
	fill(gtx, r, color.NRGBA{R: 0x14, G: 0x16, B: 0x1a, A: 0xff})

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
		if ev.Buttons&(pointer.ButtonPrimary|pointer.ButtonSecondary) == 0 || !inside {
			return
		}
		e.pressAt(pt, ev.Buttons.Contain(pointer.ButtonSecondary))
	case pointer.Drag:
		if e.drawing {
			e.dragTo(clamp)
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

func (e *Editor) layoutSheet(gtx layout.Context, th *material.Theme, r image.Rectangle) {
	z := max(1, min((r.Dx()-8)/128, (r.Dy()-30)/128))
	z = min(z, 3)
	e.layout.sheetZoom = z
	sr := image.Rect(r.Min.X+4, r.Min.Y+4, r.Min.X+4+128*z, r.Min.Y+4+128*z)
	e.layout.sheet = sr
	fill(gtx, r, colPanel)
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
	info := e.tr.T("gfx_char") + " " + hex2(cur)
	if e.Kind == KindScreen && e.fontData() == nil {
		info = e.tr.T("gfx_no_font")
	}
	text(gtx, th, info, image.Pt(sr.Min.X, sr.Max.Y+4), colDim, 12)
}

// ---- helpers for the window ----

// Tick is the frame time at which the animation needs its next frame; the
// zero time when nothing is playing.
func (e *Editor) wakeAt(now time.Time) time.Time { return e.anim.next(now, e) }

// extraRows are the rows that replace the live editing row of the kinds that
// cannot be edited in a running emulator and have more to show.
func (e *Editor) extraRows() [][]item {
	switch e.Kind {
	case KindTiles:
		return e.tileItems()[1:]
	}
	return nil
}
