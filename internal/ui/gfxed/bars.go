package gfxed

import (
	"gioui.org/io/key"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/icons"
)

// The controls of the chrome, kind by kind. Every builder appends to a slice
// the editor keeps, and every action is a function without captured state,
// so building them allocates nothing once the slices have grown.

// ---- colour slots ----

// slotKind is what a colour slot (a target of the palette strip) holds.
type slotKind uint8

const (
	sCharset      slotKind = iota // a colour of a charset: idx 0 bg, 1 fg, 2 mc1, 3 mc2
	sSpriteBg                     // the background behind the sprites (preview only)
	sSprite                       // the sprite's own colour
	sSpriteMC1                    // the shared multicolour 1
	sSpriteMC2                    // the shared multicolour 2
	sInk                          // the ink of a bitmap or text screen
	sPaper                        // the paper of a bitmap
	sBorder                       // the border of a bitmap, FLI or text screen
	sBackground                   // the background of a bitmap or FLI; of a text screen: idx
	sTileProj                     // a project colour of a tile map: idx
	sTileCharAttr                 // the colour of the current character (CTM 5+)
	sTileCell                     // the colour put with a character (versions 1-4)
	sTileTile                     // the colour of the current tile
)

// target is a colour slot: something the palette strip assigns a colour to.
type target struct {
	label string
	num   int // a number after the label (the backgrounds of a text screen), noNum for none
	pen   int // the pen a drawing slot selects, -1 for none
	what  slotKind
	idx   int
}

// targets returns the colour slots of the kind, in a slice the editor keeps.
func (e *Editor) targets() []target {
	tr := e.tr
	ts := e.tg[:0]
	add := func(label string, pen int, what slotKind, idx int) {
		ts = append(ts, target{label: label, num: noNum, pen: pen, what: what, idx: idx})
	}
	switch e.Kind {
	case KindCharset:
		if e.cs.Multi() {
			// Pen order on screen: 0 $D021, 1 $D022, 2 $D023, 3 colour RAM.
			add(tr.T("gfx_pen_bg"), 0, sCharset, 0)
			add(tr.T("gfx_pen_mc1"), 1, sCharset, 2)
			add(tr.T("gfx_pen_mc2"), 2, sCharset, 3)
			add(tr.T("gfx_pen_fg"), 3, sCharset, 1)
		} else {
			add(tr.T("gfx_pen_bg"), 0, sCharset, 0)
			add(tr.T("gfx_pen_fg"), 1, sCharset, 1)
		}
	case KindSprites:
		if e.ss.Sprite(e.curSprite).Multi() {
			add(tr.T("gfx_pen_mc1"), 1, sSpriteMC1, 0)
			add(tr.T("gfx_pen_sprite"), 2, sSprite, 0)
			add(tr.T("gfx_pen_mc2"), 3, sSpriteMC2, 0)
		} else {
			add(tr.T("gfx_pen_sprite"), 1, sSprite, 0)
		}
		add(tr.T("gfx_pen_bg_preview"), -1, sSpriteBg, 0)
	case KindTiles:
		ts = e.tileTargets(ts)
	case KindFLI, KindNUFLI:
		add(tr.T("gfx_ink"), -1, sInk, 0)
		add(tr.T("gfx_paper"), -1, sPaper, 0)
		if e.Kind == KindFLI {
			add(tr.T("gfx_border"), -1, sBorder, 0)
			if e.fl.Mode().Multi() {
				add(tr.T("gfx_background"), -1, sBackground, 0)
			}
		}
	case KindBitmap:
		add(tr.T("gfx_ink"), -1, sInk, 0)
		add(tr.T("gfx_paper"), -1, sPaper, 0)
		add(tr.T("gfx_border"), -1, sBorder, 0)
		if e.bm.Multi() {
			add(tr.T("gfx_background"), -1, sBackground, 0)
		}
	default:
		add(tr.T("gfx_ink"), -1, sInk, 0)
		add(tr.T("gfx_border"), -1, sBorder, 0)
		n := 1
		switch e.ts.Mode() {
		case gfx.TextMulticolour:
			n = 3
		case gfx.TextECM:
			n = 4
		}
		for i := 0; i < n; i++ {
			ts = append(ts, target{label: tr.T("gfx_background"), num: i, pen: -1, what: sBackground, idx: i})
		}
	}
	e.tg = ts
	return ts
}

// slotGet is the colour of a slot.
func (e *Editor) slotGet(t target) int {
	switch t.what {
	case sCharset:
		bg, fg, m1, m2 := e.cs.Colours()
		return int([4]uint8{bg, fg, m1, m2}[t.idx&3])
	case sSpriteBg:
		b, _, _ := e.ss.Colours()
		return int(b)
	case sSprite:
		return int(e.ss.Sprite(e.curSprite).Colour())
	case sSpriteMC1:
		_, a, _ := e.ss.Colours()
		return int(a)
	case sSpriteMC2:
		_, _, m := e.ss.Colours()
		return int(m)
	case sInk:
		return e.ink
	case sPaper:
		return e.paper
	case sBorder:
		switch e.Kind {
		case KindFLI:
			return int(e.fl.Border())
		case KindBitmap:
			return int(e.bm.Border())
		}
		return int(e.ts.Border())
	case sBackground:
		switch e.Kind {
		case KindFLI:
			return int(e.fl.Background())
		case KindBitmap:
			return int(e.bm.Background())
		}
		return int(e.ts.Background(t.idx))
	case sTileProj:
		return int(e.tm.Colours()[t.idx])
	case sTileCharAttr:
		return int(e.tm.CharAttr(e.tiles.char) & 15)
	case sTileCell:
		return e.tiles.cellColour
	case sTileTile:
		return e.tm.TileColour(e.tiles.tile)
	}
	return 0
}

// slotSet gives a slot a colour.
func (e *Editor) slotSet(t target, c int) error {
	switch t.what {
	case sCharset:
		bg, fg, m1, m2 := e.cs.Colours()
		s := [4]uint8{bg, fg, m1, m2}
		s[t.idx&3] = uint8(c)
		return e.cs.SetColours(s[0], s[1], s[2], s[3])
	case sSpriteBg:
		_, a, b := e.ss.Colours()
		return e.ss.SetColours(uint8(c), a, b)
	case sSprite:
		return e.ss.Sprite(e.curSprite).SetColour(uint8(c))
	case sSpriteMC1:
		b, _, m := e.ss.Colours()
		return e.ss.SetColours(b, uint8(c), m)
	case sSpriteMC2:
		b, a, _ := e.ss.Colours()
		return e.ss.SetColours(b, a, uint8(c))
	case sInk:
		e.ink = c
	case sPaper:
		e.paper = c
	case sBorder:
		switch e.Kind {
		case KindFLI:
			return e.fl.SetBorder(uint8(c))
		case KindBitmap:
			return e.bm.SetBorder(uint8(c))
		}
		return e.ts.SetBorder(uint8(c))
	case sBackground:
		switch e.Kind {
		case KindFLI:
			return e.fl.SetBackground(uint8(c))
		case KindBitmap:
			return e.bm.SetBackground(uint8(c))
		}
		if e.ts.Mode() == gfx.TextECM {
			e.ecmBg = t.idx
		}
		return e.ts.SetBackground(t.idx, uint8(c))
	case sTileProj:
		col := e.tm.Colours()
		col[t.idx] = uint8(c)
		return e.tm.SetColours(col)
	case sTileCharAttr:
		ch := e.tiles.char
		return e.tm.SetCharAttr(ch, e.tm.CharAttr(ch)&0xF0|byte(c))
	case sTileCell:
		e.tiles.cellColour = c
	case sTileTile:
		return e.tm.SetTileColour(e.tiles.tile, c)
	}
	return nil
}

func (e *Editor) currentTarget() target {
	ts := e.targets()
	e.target = min(max(e.target, 0), len(ts)-1)
	return ts[e.target]
}

// selectSlot makes slot i the one the palette strip colours; a drawing slot
// also selects its pen.
func (e *Editor) selectSlot(i int) {
	ts := e.targets()
	if i < 0 || i >= len(ts) {
		return
	}
	e.target = i
	if ts[i].pen >= 0 {
		e.ink = ts[i].pen
	}
}

// setSlotColour gives the selected slot the colour c.
func (e *Editor) setSlotColour(c int) {
	t := e.currentTarget()
	e.assign(func() error { return e.slotSet(t, c) })
}

// slotIDs and swatchIDs are the ids of the slots and swatches.
var (
	slotIDs   = [...]string{"tgt0", "tgt1", "tgt2", "tgt3", "tgt4", "tgt5", "tgt6", "tgt7"}
	swatchIDs = [...]string{"pal0", "pal1", "pal2", "pal3", "pal4", "pal5", "pal6", "pal7",
		"pal8", "pal9", "pal10", "pal11", "pal12", "pal13", "pal14", "pal15"}
)

var slotKeys = [...]key.Name{"1", "2", "3", "4", "5", "6", "7", "8"}

// slotCtls appends the colour slots; compact slots are one line high.
func (e *Editor) slotCtls(cs []ctl) []ctl {
	for i, t := range e.targets() {
		if i >= len(slotIDs) {
			break
		}
		cs = append(cs, ctl{id: slotIDs[i], kind: cSlot, label: t.label, num: t.num, num2: noNum, on: e.target == i,
			colour: e.slotGet(t), act: actSlot, arg: i, keyN: slotKeys[i]})
	}
	return cs
}

// swatchCtls appends the 16 colours; a cBreak after the eighth when split.
func (e *Editor) swatchCtls(cs []ctl, split bool) []ctl {
	cur := e.slotGet(e.currentTarget())
	for c := 0; c < 16; c++ {
		if split && c == 8 {
			cs = append(cs, ctl{kind: cBreak})
		}
		s := ctl{id: swatchIDs[c], kind: cSwatch, colour: c, num: noNum, num2: noNum, on: c == cur, act: actSwatch, arg: c}
		if e.bitmapLike() {
			s.right = actPaper
			if c == e.paper && c != cur {
				s.ring = 2
			}
		}
		cs = append(cs, s)
	}
	return cs
}

func actSlot(e *Editor, i int)   { e.selectSlot(i) }
func actSwatch(e *Editor, c int) { e.setSlotColour(c) }
func actPaper(e *Editor, c int) {
	if e.bitmapLike() {
		e.paper = c
	}
}

// ---- the bar on top ----

// b is a shorthand for a control without numbers.
func b(id string, kind ctlKind, ic icons.Icon, label string, act actFn, arg int) ctl {
	return ctl{id: id, kind: kind, icon: ic, label: label, num: noNum, num2: noNum, act: act, arg: arg}
}

// tog is a toggle.
// onIcon is the check mark of a switch that is on, so its state shows
// without comparing colours.
func onIcon(on bool) icons.Icon {
	if on {
		return icons.Check
	}
	return icons.None
}

func tog(c ctl, on bool) ctl { c.tog, c.on = true, on; return c }

// tip gives a control its tooltip and key.
func tip(c ctl, name string, n key.Name, m key.Modifiers) ctl {
	c.tip, c.keyN, c.keyM = name, n, m
	return c
}

func gap() ctl { return ctl{kind: cGap, num: noNum, num2: noNum} }

// softGap spaces the controls like gap but does not end the keyboard group:
// the controls on both sides are one group of the ring.
func softGap() ctl { return ctl{kind: cGap, num: noNum, num2: noNum, join: true} }

// label is a dim text.
func label(s string) ctl { return ctl{kind: cText, label: s, num: noNum, num2: noNum} }

// topBar appends the bar over the canvas: history and clipboard, the grids,
// the zoom and the palette.
func (e *Editor) topBar(cs []ctl) []ctl {
	tr := e.tr
	cs = append(cs,
		e.tipCmd(b("undo", cIcon, icons.Undo2, "", actUndo, 0), tr.T("gfx_undo"), cmdUndo),
		e.tipCmd(b("redo", cIcon, icons.Redo2, "", actRedo, 0), tr.T("gfx_redo"), cmdRedo),
		gap(),
		e.tipCmd(b("copy", cIcon, icons.Copy, "", actCopy, 0), tr.T("gfx_copy"), cmdCopy),
		e.tipCmd(b("paste", cIcon, icons.ClipboardPaste, "", actPaste, 0), tr.T("gfx_paste"), cmdPaste),
		tip(b("clear", cIcon, icons.Eraser, "", actClear, 0), tr.T("gfx_clear"), "", 0),
		tip(b("swap", cIcon, icons.ArrowLeftRight, "", actSwap, 0), tr.T("gfx_swap"), "X", 0),
		gap(),
		tip(tog(b("gchar", cIcon, icons.Grid2x2, "", actGrid, 0), e.gridChar), tr.T("gfx_grid_char"), "G", 0),
		tip(tog(b("gpix", cIcon, icons.Grid3x3, "", actGrid, 1), e.gridPixel), tr.T("gfx_grid_pixel"), "G", key.ModShift),
	)
	if e.bitmapLike() || e.Kind == KindScreen {
		cs = append(cs, tip(tog(b("graster", cIcon, icons.ScanLine, "", actGrid, 2), e.gridRaster), tr.T("gfx_grid_raster"), "", 0))
	}
	fit := tog(b("zfit", cButton, icons.Maximize, tr.T("gfx_zoom"), actFit, 0), e.zoom == 0)
	fit.num = e.Zoom()
	fit.tail, fit.glue = "x", true // a constant: no allocation per build
	fit.tip = tr.T("gfx_fit_tip")
	fit.keyN = "0"
	cs = append(cs, gap(),
		tip(b("zout", cIcon, icons.ZoomOut, "", actZoom, -1), tr.T("gfx_zoom_out"), "-", 0),
		fit,
		tip(b("zin", cIcon, icons.ZoomIn, "", actZoom, 1), tr.T("gfx_zoom_in"), "+", 0),
		gap(),
		tip(b("pal", cButton, icons.Palette, e.paletteLabel(), actPalette, 0), tr.T("gfx_palette_tip"), "", 0),
	)
	return cs
}

func actUndo(e *Editor, _ int)  { e.Undo() }
func actRedo(e *Editor, _ int)  { e.Redo() }
func actCopy(e *Editor, _ int)  { e.Copy() }
func actPaste(e *Editor, _ int) { e.Paste() }
func actClear(e *Editor, _ int) { e.Clear() }
func actSwap(e *Editor, _ int)  { e.Swap() }
func actGrid(e *Editor, g int) {
	switch g {
	case 0:
		e.gridChar = !e.gridChar
	case 1:
		e.gridPixel = !e.gridPixel
	default:
		e.gridRaster = !e.gridRaster
	}
}
func actZoom(e *Editor, d int) { e.SetZoom(max(e.Zoom()+d, 1)) }
func actFit(e *Editor, _ int)  { e.SetZoom(0) }
func actPalette(e *Editor, _ int) {
	e.palIdx = (e.palIdx + 1) % len(palettes)
	e.pal = palettes[e.palIdx].p
}

// ---- the tool palette ----

// toolIcons are the icons of the drawing tools; the filled shapes draw the
// icon filled.
var toolIcons = [numTools]struct {
	ic   icons.Icon
	fill bool
}{
	ToolPencil: {icons.Pencil, false}, ToolLine: {icons.Slash, false},
	ToolRect: {icons.Square, false}, ToolRectFill: {icons.Square, true},
	ToolEllipse: {icons.Circle, false}, ToolEllipseFill: {icons.Circle, true},
	ToolFill: {icons.PaintBucket, false}, ToolSelect: {icons.SquareDashed, false},
}

var toolIDs = [numTools]string{"tool0", "tool1", "tool2", "tool3", "tool4", "tool5", "tool6", "tool7"}

// toolPalette appends the tools and the transforms of the palette at the
// left of the canvas.
func (e *Editor) toolPalette(cs []ctl) []ctl {
	tr := e.tr
	for t := Tool(0); t < numTools; t++ {
		c := tog(b(toolIDs[t], cIcon, toolIcons[t].ic, "", actTool, int(t)), e.tool == t)
		c.fill = toolIcons[t].fill
		c.tip = toolName(e.tr, t)
		c.keyN, c.keyM = toolKeys[t].name, toolKeys[t].mods()
		if t == ToolLine {
			c.keyN = e.lineKey()
		}
		cs = append(cs, c)
	}
	cs = append(cs, gap(),
		tip(b("fliph", cIcon, icons.FlipHorizontal2, "", actFlip, 0), tr.T("gfx_flip_h"), e.flipHKey(), 0),
		tip(b("flipv", cIcon, icons.FlipVertical2, "", actFlip, 1), tr.T("gfx_flip_v"), "V", 0),
		tip(b("rot", cIcon, icons.RotateCw, "", actFlip, 2), tr.T("gfx_rotate"), "", 0),
		gap(),
		tip(b("shl", cIcon, icons.ArrowLeft, "", actShift, 0), tr.T("gfx_shift_left"), "", 0),
		tip(b("shr", cIcon, icons.ArrowRight, "", actShift, 1), tr.T("gfx_shift_right"), "", 0),
		tip(b("shu", cIcon, icons.ArrowUp, "", actShift, 2), tr.T("gfx_shift_up"), "", 0),
		tip(b("shd", cIcon, icons.ArrowDown, "", actShift, 3), tr.T("gfx_shift_down"), "", 0),
	)
	if e.Kind == KindTiles {
		mt := e.tiles.mapTool
		cs = append(cs, gap(), label(tr.T("gfx_sec_map")),
			tip(tog(b("tmtp", cIcon, icons.Pencil, "", actMapTool, int(MapPaint)), mt == MapPaint), tr.T("gfx_tm_tool_paint"), "", 0),
			tip(tog(b("tmtr", cIcon, icons.Square, "", actMapTool, int(MapRect)), mt == MapRect), tr.T("gfx_tm_tool_rect"), "", 0),
			tip(tog(b("tmtf", cIcon, icons.PaintBucket, "", actMapTool, int(MapFlood)), mt == MapFlood), tr.T("gfx_tm_tool_flood"), "", 0),
			tip(tog(b("tmts", cIcon, icons.SquareDashed, "", actMapTool, int(MapSelect)), mt == MapSelect), tr.T("gfx_tm_tool_select"), "", 0),
		)
	}
	return cs
}

func actTool(e *Editor, t int) { e.tool = Tool(t) }
func actFlip(e *Editor, a int) {
	switch a {
	case 0:
		e.FlipH()
	case 1:
		e.FlipV()
	default:
		e.Rotate()
	}
}
func actShift(e *Editor, d int) {
	switch d {
	case 0:
		e.Shift(-1, 0)
	case 1:
		e.Shift(1, 0)
	case 2:
		e.Shift(0, -1)
	default:
		e.Shift(0, 1)
	}
}
func actMapTool(e *Editor, t int) { e.SetMapTool(MapTool(t)) }

// ---- the properties of the kind ----

// kindCtls appends the controls of the kind's section of the properties
// panel and returns its heading.
func (e *Editor) kindCtls(cs []ctl) ([]ctl, string) {
	tr := e.tr
	switch e.Kind {
	case KindCharset:
		// The character is named once, under the sheet (audit 60c, P13).
		return append(cs, tog(b("cmc", cButton, onIcon(e.cs.Multi()), tr.T("gfx_multicolour"), actCharsetMulti, 0), e.cs.Multi())), tr.T("gfx_kind_charset")
	case KindScreen:
		mode := e.ts.Mode()
		seg := func(id, l string, m gfx.TextMode) ctl {
			c := b(id, cSeg, icons.None, l, actTextMode, int(m))
			c.on, c.seg = mode == m, 1
			return c
		}
		name := tr.T("gfx_font_none")
		if e.fontIdx < len(e.fonts) {
			name = e.fonts[e.fontIdx].Name
		}
		ch := label(tr.T("gfx_char"))
		ch.num, ch.hex = e.chr, true
		return append(cs,
			seg("mstd", tr.T("gfx_text_std"), gfx.TextStandard), seg("mmc", tr.T("gfx_text_mc"), gfx.TextMulticolour), seg("mecm", tr.T("gfx_text_ecm"), gfx.TextECM),
			ctl{kind: cBreak}, label(tr.T("gfx_font")), tip(b("font", cButton, icons.ChevronRight, name, actFont, 0), tr.T("gfx_font_next"), "", 0),
			ctl{kind: cBreak}, ch), tr.T("gfx_kind_screen")
	case KindSprites:
		sp := e.ss.Sprite(e.curSprite)
		n := label(tr.T("gfx_sprite"))
		n.num, n.num2 = e.curSprite, e.ss.Len()
		n.sepRaw, n.tail = ", ", tr.T("gfx_in_all")
		return append(cs,
			tog(b("smc", cButton, onIcon(sp.Multi()), tr.T("gfx_multicolour"), actSprite, 0), sp.Multi()),
			tip(tog(b("sx", cButton, icons.StretchHorizontal, tr.T("gfx_expand_x"), actSprite, 1), sp.ExpandX()), tr.T("gfx_expand_x_tip"), "", 0),
			tip(tog(b("sy", cButton, icons.StretchVertical, tr.T("gfx_expand_y"), actSprite, 2), sp.ExpandY()), tr.T("gfx_expand_y_tip"), "", 0),
			gap(),
			tog(b("sov", cButton, icons.Layers, tr.T("gfx_overlay"), actSprite, 3), sp.IsOverlay()),
			tog(b("smux", cButton, icons.Gauge, tr.T("gfx_mux"), actSprite, 4), e.mux.open),
			ctl{kind: cBreak},
			n,
			tip(b("sadd", cIcon, icons.Plus, "", actSprite, 5), tr.T("gfx_sprite_add"), "", 0),
			tip(b("sdel", cIcon, icons.Trash2, "", actSprite, 6), tr.T("gfx_sprite_remove"), "", 0),
		), tr.T("gfx_sprite")
	case KindFLI, KindNUFLI:
		return e.fliCtls(cs), KindName(tr, e.Kind)
	case KindBitmap:
		kind := tr.T("gfx_bitmap_hires")
		if e.bm.Multi() {
			kind = tr.T("gfx_bitmap_mc")
		}
		return append(cs, label(kind)), tr.T("gfx_kind_bitmap")
	}
	return cs, ""
}

// ShiftBy moves the picture (the region) by one step: dir 0 left, 1 right,
// 2 up, 3 down, as the shift buttons do.
func (e *Editor) ShiftBy(dir int) { actShift(e, dir&3) }

// StepColour gives the chosen colour slot the next (d > 0) or the previous
// colour of the 16.
func (e *Editor) StepColour(d int) {
	c := e.slotGet(e.currentTarget())
	e.setSlotColour(((c+d)%16 + 16) % 16)
}

// ToggleMulti switches a character set, or the shown sprite, between hires
// and multicolour; it tells whether the kind has the switch (a bitmap's mode
// is fixed when it is made).
func (e *Editor) ToggleMulti() bool {
	switch e.Kind {
	case KindCharset:
		actCharsetMulti(e, 0)
	case KindSprites:
		actSprite(e, 0)
	default:
		return false
	}
	return true
}

func actCharsetMulti(e *Editor, _ int) {
	e.assign(func() error { e.cs.SetMulti(!e.cs.Multi()); e.ink = min(e.ink, e.maxPen()); return nil })
}
func actTextMode(e *Editor, m int) { e.setMode(gfx.TextMode(m)) }
func actFont(e *Editor, _ int)     { e.nextFont() }

// actSprite runs the sprite properties and the sprite list's actions.
func actSprite(e *Editor, a int) {
	sp := e.ss.Sprite(e.curSprite)
	switch a {
	case 0:
		e.assign(func() error { err := sp.SetMulti(!sp.Multi()); e.ink = min(e.ink, e.maxPen()); return err })
	case 1:
		e.assign(func() error { sp.SetExpand(!sp.ExpandX(), sp.ExpandY()); return nil })
	case 2:
		e.assign(func() error { sp.SetExpand(sp.ExpandX(), !sp.ExpandY()); return nil })
	case 3:
		e.assign(func() error { return sp.SetOverlay(!sp.IsOverlay()) })
	case 4:
		e.SetMuxOpen(!e.mux.open)
	case 5:
		i := e.curSprite + 1
		e.assign(func() error { return e.ss.Add(i) })
		e.curSprite = min(i, e.ss.Len()-1)
	case 6:
		i := e.curSprite
		e.assign(func() error { return e.ss.Remove(i) })
		e.curSprite = min(i, e.ss.Len()-1)
		e.anim.clamp(e.ss)
	}
}

// fliCtls appends the controls of an FLI or NUFLI picture.
func (e *Editor) fliCtls(cs []ctl) []ctl {
	tr := e.tr
	if e.Kind == KindNUFLI {
		return e.markCtls(append(cs, label(tr.T("gfx_nufli_info"))))
	}
	cs = append(cs, label(fliModeText(tr, e.fl.Mode())), ctl{kind: cBreak})
	if e.fl.Mode() == gfx.IFLI {
		seg := func(id, l string, v FLIPreview) ctl {
			c := b(id, cSeg, icons.None, l, actFLIView, int(v))
			c.on, c.seg = e.fli.view == v, 2
			return c
		}
		cs = append(cs, label(tr.T("gfx_fli_grp_preview")), seg("fva", tr.T("gfx_fli_frame_a"), FLIFrameA), seg("fvb", tr.T("gfx_fli_frame_b"), FLIFrameB),
			seg("fvm", tr.T("gfx_fli_blend"), FLIBlend), seg("fvf", tr.T("gfx_fli_flicker"), FLIFlicker), ctl{kind: cBreak})
	}
	// The two switches are separate framed buttons (a part that is on is
	// filled), so a narrow panel wraps the second below the first instead of
	// squeezing both labels.
	opt := func(id, l string, a int, on bool) ctl {
		c := b(id, cSeg, icons.None, l, actFLIOpt, a)
		c.on, c.seg = on, 4+a
		return c
	}
	return e.markCtls(append(cs, label(tr.T("gfx_fli_grp_show")),
		opt("fedv", tr.T("gfx_fli_editor_view"), 0, e.fli.editorView),
		opt("fbug", tr.T("gfx_fli_bug"), 1, !e.fli.hideBug)))
}

// markCtls appends the buttons that step through the cells a conversion
// could not keep, while there are any.
func (e *Editor) markCtls(cs []ctl) []ctl {
	if len(e.marks) == 0 {
		return cs
	}
	tr := e.tr
	cs = append(cs, ctl{kind: cBreak},
		tip(b("mprev", cButton, icons.None, tr.T("gfx_mark_prev"), actMark, -1), tr.T("gfx_mark_prev_tip"), key.NameF8, key.ModShift),
		tip(b("mnext", cButton, icons.None, tr.T("gfx_mark_next"), actMark, 1), tr.T("gfx_mark_next_tip"), key.NameF8, 0))
	n := label(tr.T("gfx_mark_count"))
	n.num = e.markShown
	n.num2 = len(e.marks)
	n.of = tr.T("gfx_of")
	return append(cs, n)
}

func actMark(e *Editor, d int) { e.StepMark(d) }

func actFLIView(e *Editor, v int) { e.SetFLIPreview(FLIPreview(v)) }
func actFLIOpt(e *Editor, a int) {
	if a == 0 {
		e.SetEditorView(!e.fli.editorView)
		return
	}
	e.fli.hideBug = !e.fli.hideBug
	e.rev++
}

// ---- live editing ----

func actLive(e *Editor, a int) {
	if a == 0 {
		e.SetLive(!e.Live)
		if e.OnLive != nil {
			e.OnLive(e.Live)
		}
		return
	}
	e.SetLiveColours(!e.tiles.liveColours)
}

// ---- the animation bar ----

// animCtls appends the controls of the animation bar of a sprite set.
func (e *Editor) animCtls(cs []ctl) []ctl {
	tr, ss := e.tr, e.ss
	e.anim.clamp(ss)
	an, has := ss.AnimationAt(e.anim.cur)
	name := label(tr.T("gfx_anim_none"))
	if has {
		name.label = an.Name
		if an.Name == "" {
			name.label = tr.T("gfx_anim")
		}
		name.num, name.num2 = e.anim.cur+1, ss.NumAnimations()
		name.of = tr.T("gfx_of")
	}
	off := !has
	dis := func(c ctl) ctl { c.off = off; return c }
	play := tip(b("aplay", cIcon, icons.Play, "", actAnim, 4), tr.T("gfx_anim_play"), "", 0)
	if e.anim.playing {
		play.icon, play.tip = icons.Pause, tr.T("gfx_anim_stop")
	}
	play = tog(dis(play), e.anim.playing)
	speed := ctl{id: "aspeed", kind: cStep, idDec: "asl", idInc: "asr", num: noNum, num2: noNum, act: actAnimSpeed, off: off}
	if has {
		speed.num = an.Speed
	}
	frame := label(tr.T("gfx_anim_frame"))
	if has {
		frame.num, frame.num2 = e.anim.frame+1, len(an.Frames)
		frame.of = tr.T("gfx_of")
	}
	return append(cs,
		label(tr.T("gfx_anim")),
		tip(dis(b("ap", cIcon, icons.ChevronLeft, "", actAnim, 0)), tr.T("gfx_anim_prev"), "", 0),
		name,
		tip(dis(b("an", cIcon, icons.ChevronRight, "", actAnim, 1)), tr.T("gfx_anim_next"), "", 0),
		tip(b("anew", cIcon, icons.Plus, "", actAnim, 2), tr.T("gfx_anim_new"), "", 0),
		tip(dis(b("adel", cIcon, icons.Trash2, "", actAnim, 3)), tr.T("gfx_anim_delete"), "", 0),
		gap(),
		tip(dis(b("afp", cIcon, icons.StepBack, "", actAnim, 7)), tr.T("gfx_frame_prev"), "", 0),
		play,
		tip(dis(b("afn", cIcon, icons.StepForward, "", actAnim, 8)), tr.T("gfx_frame_next"), "", 0),
		frame,
		gap(),
		label(tr.T("gfx_anim_speed")), speed,
		gap(),
		tip(tog(dis(b("app", cButton, icons.Repeat2, tr.T("gfx_anim_pingpong"), actAnim, 9)), has && an.PingPong), tr.T("gfx_anim_pingpong_tip"), "", 0),
		gap(),
		dis(b("afadd", cButton, icons.Plus, tr.T("gfx_frame_add"), actAnim, 5)),
		dis(b("afdel", cButton, icons.Minus, tr.T("gfx_frame_remove"), actAnim, 6)),
	)
}

// setAnim changes the selected animation as one undo step.
func (e *Editor) setAnim(f func(a *gfx.Animation)) {
	an, ok := e.ss.AnimationAt(e.anim.cur)
	if !ok {
		return
	}
	an.Frames = append([]int(nil), an.Frames...)
	f(&an)
	i := e.anim.cur
	e.assign(func() error { return e.ss.SetAnimation(i, an) })
	e.anim.clamp(e.ss)
}

func actAnim(e *Editor, a int) {
	ss := e.ss
	switch a {
	case 0, 1:
		e.anim.cur += 2*a - 1
		e.anim.frame = 0
		e.anim.clamp(ss)
	case 2:
		an := gfx.Animation{Name: e.tr.T("gfx_anim") + " " + itoa(ss.NumAnimations()+1), Frames: []int{e.curSprite}, Speed: 4}
		e.assign(func() error { return ss.AddAnimation(an) })
		e.anim.cur = ss.NumAnimations() - 1
		e.anim.frame = 0
	case 3:
		if _, ok := ss.AnimationAt(e.anim.cur); ok {
			i := e.anim.cur
			e.SetPlaying(false, e.now)
			e.assign(func() error { return ss.RemoveAnimation(i) })
			e.anim.clamp(ss)
		}
	case 4:
		e.SetPlaying(!e.anim.playing, e.now)
	case 5:
		cur := e.curSprite
		e.setAnim(func(a *gfx.Animation) { a.Frames = append(a.Frames, cur) })
	case 6:
		f := e.anim.frame
		e.setAnim(func(a *gfx.Animation) {
			if len(a.Frames) > 1 && f < len(a.Frames) {
				a.Frames = append(a.Frames[:f:f], a.Frames[f+1:]...)
			}
		})
	case 7, 8:
		e.StepFrame(2*(a-7) - 1)
	case 9:
		e.setAnim(func(a *gfx.Animation) { a.PingPong = !a.PingPong })
	}
}

func actAnimSpeed(e *Editor, d int) {
	e.setAnim(func(a *gfx.Animation) { a.Speed = min(max(a.Speed+d, 1), 255) })
}

// StepFrame selects the previous (d < 0) or next frame of the selected
// animation and its sprite, wrapping around.
func (e *Editor) StepFrame(d int) {
	an, ok := e.ss.AnimationAt(e.anim.cur)
	if !ok || len(an.Frames) == 0 {
		return
	}
	n := len(an.Frames)
	e.anim.frame = ((e.anim.frame+d)%n + n) % n
	e.SetSprite(an.Frames[e.anim.frame])
}

// ---- the multiplexer ----

func (e *Editor) muxCtls(cs []ctl) []ctl {
	tr, m := e.tr, &e.mux
	seg := func(id, l string, s gfx.MuxSystem) ctl {
		c := b(id, cSeg, icons.None, l, actMux, int(s))
		c.on, c.seg = m.system == s, 3
		return c
	}
	ys := ctl{id: "mys", kind: cStep, idDec: "mysd", idInc: "mysi", num: m.yscroll, num2: noNum, act: actMuxYScroll}
	return append(cs,
		seg("mpal", "PAL", gfx.MuxPAL), seg("mntsc", "NTSC", gfx.MuxNTSC),
		gap(),
		tog(b("mbad", cButton, icons.None, tr.T("gfx_mux_badlines"), actMux, 10), !m.noBad),
		label("YSCROLL"), ys,
		gap(),
		b("madd", cButton, icons.Plus, tr.T("gfx_mux_add"), actMux, 11),
		b("mdel", cButton, icons.Trash2, tr.T("gfx_mux_remove"), actMux, 12),
		gap(),
		label(tr.T("gfx_mux_move")),
		b("myd10", cButton, icons.None, "−10", actMuxMove, -10),
		b("myd1", cButton, icons.None, "−1", actMuxMove, -1),
		b("myi1", cButton, icons.None, "+1", actMuxMove, 1),
		b("myi10", cButton, icons.None, "+10", actMuxMove, 10),
	)
}

func actMux(e *Editor, a int) {
	switch a {
	case 10:
		e.mux.noBad = !e.mux.noBad
		e.mux.gen++
		e.rev++
	case 11:
		e.MuxAdd(e.curSprite, e.muxNextY())
	case 12:
		e.MuxRemove()
	default:
		e.MuxSetSystem(gfx.MuxSystem(a))
	}
}
func actMuxYScroll(e *Editor, d int) { e.MuxSetYScroll((e.mux.yscroll + d + 8) % 8) }
func actMuxMove(e *Editor, d int)    { e.MuxMove(d) }

// paletteLabel is "Palette: Pepto" in the UI's language; kept while neither
// changes, so building the bar makes no strings.
func (e *Editor) paletteLabel() string {
	pre := e.tr.T("gfx_palette")
	if e.palLabel == "" || e.palPre != pre || e.palName != palettes[e.palIdx].name {
		e.palPre, e.palName = pre, palettes[e.palIdx].name
		e.palLabel = pre + ": " + e.palName
	}
	return e.palLabel
}
