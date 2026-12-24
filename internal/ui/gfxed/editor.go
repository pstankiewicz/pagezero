// Package gfxed holds the graphics editors of the window: charset, text
// screen, sprites with animations and bitmaps. They are Gio widgets on top of
// the models of package gfx; this package decides what the mouse and the
// keys do, the models decide what the C64 can show.
//
// Nothing here exists until an editor is opened: no state, no goroutine, no
// timer. An editor draws only when the window redraws, and asks for frames
// only while an animation plays.
package gfxed

import (
	"errors"
	"image"
	"image/color"
	"time"

	"gioui.org/io/key"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/live"
	"pagezero/internal/ui/kit"
	"pagezero/internal/ui/motion"
)

// ErrLiveNoSession is what Push returns when no emulator runs; the editor
// then shows gfx_live_no_session alone.
var ErrLiveNoSession = errors.New("gfxed: no live session")

// liveErrMsg is the message for a failed live push.
func (e *Editor) liveErrMsg(err error) string {
	if errors.Is(err, ErrLiveNoSession) {
		return e.tr.T("gfx_live_no_session")
	}
	return e.tr.TF("gfx_live_error", map[string]any{"Err": err})
}

// Translator looks UI texts up; *i18n.Localizer implements it.
type Translator interface {
	T(id string) string
	TF(id string, data map[string]any) string
}

// Tool is a drawing tool.
type Tool int

// The tools.
const (
	ToolPencil Tool = iota
	ToolLine
	ToolRect
	ToolRectFill
	ToolEllipse
	ToolEllipseFill
	ToolFill
	ToolSelect
	numTools
)

// Font is a set of 256 characters (2048 bytes) a text screen is drawn with.
type Font struct {
	Name string
	Data []byte
	// ROM is set for a set read from the user's character ROM: it is never
	// written into a C source, and a program exported with it says so.
	ROM bool
}

// history is what the editors need from the byte store of a model; every
// model embeds gfx.Core.
type history interface {
	Undo() bool
	Redo() bool
	UndoDepth() int
	StepID() uint64
	UndoSteps() int
	HistoryTrimmed() int
	RedoDepth() int
	TakeChanges() []gfx.Patch
	ClearChanges()
	Bytes(gfx.Part) []byte
}

// Editor edits one asset. The zero value is not usable: see NewEditor.
type Editor struct {
	tr   Translator
	Kind Kind
	// Name is the title of the tab.
	Name string
	File FileInfo

	cs *gfx.Charset
	ts *gfx.TextScreen
	ss *gfx.SpriteSet
	bm *gfx.Bitmap
	tm *gfx.TileMap
	fl *gfx.FLI
	nf *gfx.NUFLI
	h  history
	// trimSeen is the number of dropped undo steps already reported.
	trimSeen int

	// Per view state of the tile editor, the FLI preview and the
	// multiplexer panel (see tiles.go, fli.go and mux.go).
	tiles tileState
	fli   fliState
	mux   muxState

	// OnCommit is called after every committed change (a stroke, a tool,
	// undo, redo) with the model already changed. The window uses it to write
	// the data back into the source code.
	OnCommit func()
	// Push writes to the memory of a running emulator while Live is on. It
	// returns an error when nothing can take the write.
	Push func([]live.Write) error
	// OnLive is called when the user switches live editing on or off with
	// the button; the window remembers the choice for the session. Session
	// says whether an emulator session is running (for the chip).
	OnLive  func(on bool)
	Session func() bool
	// ResolveAddr turns what the user typed into an address (a number or a
	// label of the last build).
	ResolveAddr func(string) (int, error)
	// FontsFn lists the character sets a text screen can be drawn with.
	FontsFn func() []Font
	// LabelAddr returns the address of the asset's label in the last
	// build, when there is one.
	LabelAddr func() (int, bool)

	// HJKL moves with h, j, k and l (the Vim mode's gfxhjkl option): the
	// character of a sheet, the sprite, or the view of a bitmap.
	HJKL bool

	// Live editing: Live is the toggle; LiveAddr is the address of the
	// asset's data (a text screen: of its screen RAM), -1 when unknown;
	// ScreenAddr is the screen RAM of a bitmap.
	Live       bool
	LiveAddr   int
	ScreenAddr int
	addrEd     widget.Editor
	scrEd      widget.Editor
	saveReq    bool
	addrFed    bool

	tool                      Tool
	ink, paper                int
	target                    int
	curChar                   int
	curSprite                 int
	chr                       int // text screen: the character a click puts
	ecmBg                     int
	zoom                      int // 0: fit the window
	panX, panY                int
	gridChar                  bool
	gridPixel                 bool
	gridRaster                bool
	pal                       *screen.Palette
	palIdx                    int
	palLabel, palPre, palName string // the cached label of the palette button
	sel                       *gfx.Rect
	clip                      *gfx.Clip
	conflict                  *gfx.Conflict
	marks                     []gfx.Conflict // places a conversion could not keep, until the first edit
	markShown                 int            // 1 + the index of the mark StepMark showed last, 0 for none
	msg                       string
	rev                       int
	savedID                   uint64 // the StepID at the last save (not the depth: see StepID)
	savedStruct               bool
	fonts                     []Font
	fontIdx                   int
	anim                      animState
	spriteScroll              int

	// The stroke or shape being drawn.
	drawing bool
	// hover is the pixel the pencil would change under the pointer, and
	// hoverRefused tells that the status shows why it would not.
	hover        *image.Point
	hoverRefused bool
	button       int // 0 primary, 1 secondary
	last         image.Point
	pressPt      image.Point // the pixel the last press was on
	start        image.Point
	cur          image.Point
	depth0       int
	refusedAt    string

	cache imgCache
	hits  map[string]*hit
	// sem is what the next area tells assistive technology (a11y.go).
	sem      semInfo
	a11y     a11yCache
	btnHover map[string]bool          // the buttons under the pointer
	hoverV   map[string]*motion.Value // how far each button's hover has faded in
	rects    map[string]image.Rectangle
	layout   layoutInfo

	// The chrome (chrome.go, bars.go): the controls of each part, kept from
	// frame to frame so that laying them out allocates nothing, the measured
	// texts and the tooltip.
	cBar, cTools, cSlots, cKind, cAnim, cMux, cTile, cMeta, cLive []ctl
	tg                                                            []target
	ws                                                            []int
	segParts                                                      []image.Rectangle
	segLooks                                                      []kit.Segment
	segFg                                                         []color.NRGBA
	tw                                                            map[twKey]int
	twMetric                                                      unit.Metric
	twTheme                                                       *material.Theme
	tipID                                                         string
	tipSince                                                      time.Time
	tipCtl                                                        ctl
	tipR                                                          image.Rectangle
	// The keyboard ring of the chrome: Tab walks the controls drawn in the
	// last frame (ringList), the one at ring (-1: the canvas) shows its
	// ring and Enter or Space presses it. ringBuild collects this frame's.
	ring int
	// The group the next control joins, the id of the control the ring is
	// on (it survives a change of the list), the control each group was left
	// on, and whether the panel must scroll to the ring (ring.go).
	grp        int
	ringID     string
	ringMem    map[int]string
	ringReveal bool
	// Where the control the ring is on was drawn, and the part of the window
	// it can be seen in (empty: all of it); for tests.
	ringAt, ringClip image.Rectangle
	// The scroll offset and the visible part of the panel being drawn, and
	// the offset of the tool palette.
	scrollTo   *int
	scrollVis  image.Rectangle
	toolScroll int
	// The pixel cursor of the keyboard (kbd.go): where Space draws, whether
	// it is shown, whether the view must scroll to it, and the state of a
	// stroke made with Space.
	pc                       image.Point
	pcShown, pcReveal        bool
	spaceDown, kbdStroke     bool
	ringList                 []ctl
	ringBuild                []ctl
	tipSet, tipSide, sideNow bool
	propScroll               int
	visR                     image.Rectangle // where controls can be seen
	propHit                  hit
	now                      time.Time
	// KeyText formats a key for the tooltips with the window's keymap;
	// nil shows none.
	KeyText func(key.Name, key.Modifiers) string
	// Keys gives the keys the window's keymap binds to an editing command
	// (edit.undo, edit.redo, edit.copy, edit.paste, file.save); nil uses the
	// built-in keys.
	Keys func(cmd string) []Chord
	// Wakeups counts the frames the editor asked for (animation only).
	Wakeups int

	// A view made with Fork has an owner, the editor that made the asset's
	// file and hooks; shared counts the commits of all views, so that each
	// view redraws after a change made in another.
	owner  *Editor
	shared *sharedGen
	seen   int
}

// sharedGen is the count of the changes committed in any view of an asset.
type sharedGen struct{ n int }

// Fork makes another view of the same asset: the model and its undo history
// are shared, the tool, zoom, selection, scroll and the rest of the state
// are the view's own, and so is its keyboard and pointer input. A change made
// in a view is committed through the owner (the editor that was forked), so
// the code link and live editing see it once.
func (e *Editor) Fork() *Editor {
	o := e
	if e.owner != nil {
		o = e.owner
	}
	v := &Editor{ring: -1, tr: e.tr, Kind: e.Kind, Name: e.Name, File: e.File,
		cs: e.cs, ts: e.ts, ss: e.ss, bm: e.bm, tm: e.tm, fl: e.fl, nf: e.nf, h: e.h,
		LiveAddr: -1, ScreenAddr: e.ScreenAddr, pal: e.pal, ink: e.ink, paper: e.paper, chr: e.chr,
		hits: map[string]*hit{}, owner: o, shared: o.shared,
		ResolveAddr: e.ResolveAddr, OnLive: e.OnLive, Session: e.Session, FontsFn: e.FontsFn, fonts: e.fonts, KeyText: e.KeyText, Keys: e.Keys}
	v.mux.sel, v.mux.line = -1, -1
	v.addrEd.SingleLine, v.addrEd.Submit = true, true
	v.scrEd.SingleLine, v.scrEd.Submit = true, true
	if v.tm != nil {
		v.tiles.init(v.tm)
	}
	v.seen = o.shared.n
	return v
}

// NewEditor makes an editor for a model: *gfx.Charset, *gfx.TextScreen,
// *gfx.SpriteSet or *gfx.Bitmap.
func NewEditor(tr Translator, model any) (*Editor, error) {
	e := &Editor{ring: -1, tr: tr, LiveAddr: -1, ScreenAddr: live.ScreenRAM, pal: &screen.Pepto, ink: 1, chr: 1,
		hits: map[string]*hit{}}
	e.mux.sel, e.mux.line = -1, -1
	e.shared = &sharedGen{}
	switch m := model.(type) {
	case *gfx.Charset:
		e.Kind, e.cs, e.h = KindCharset, m, m
		e.ink = 1
	case *gfx.TextScreen:
		e.Kind, e.ts, e.h = KindScreen, m, m
		e.ink = 14
	case *gfx.SpriteSet:
		e.Kind, e.ss, e.h = KindSprites, m, m
	case *gfx.Bitmap:
		e.Kind, e.bm, e.h = KindBitmap, m, m
		e.ink, e.paper = 1, 0
	case *gfx.TileMap:
		e.Kind, e.tm, e.h = KindTiles, m, m
		e.ink = 1
		e.tiles.init(m)
		// Live: the characters go to $2000 unless a label says better, and
		// the colours (when asked for) to the start of colour RAM.
		e.LiveAddr, e.ScreenAddr = defaultCharsAddr, live.ColourRAM
	case *gfx.FLI:
		e.Kind, e.fl, e.h = KindFLI, m, m
		e.ink, e.paper = 1, 0
	case *gfx.NUFLI:
		e.Kind, e.nf, e.h = KindNUFLI, m, m
		e.ink, e.paper = 1, 0
	default:
		return nil, errors.New("gfxed: unknown kind of graphics")
	}
	e.addrEd.SingleLine, e.addrEd.Submit = true, true
	e.scrEd.SingleLine, e.scrEd.Submit = true, true
	e.MarkSaved()
	return e, nil
}

func (e *Editor) model() any {
	switch e.Kind {
	case KindCharset:
		return e.cs
	case KindScreen:
		return e.ts
	case KindSprites:
		return e.ss
	case KindTiles:
		return e.tm
	case KindFLI:
		return e.fl
	case KindNUFLI:
		return e.nf
	}
	return e.bm
}

// Model returns the asset: *gfx.Charset, *gfx.TextScreen, *gfx.SpriteSet,
// *gfx.Bitmap, *gfx.TileMap, *gfx.FLI or *gfx.NUFLI.
func (e *Editor) Model() any { return e.model() }

// Bytes returns a copy of a part of the asset.
func (e *Editor) Bytes(p gfx.Part) []byte { return e.h.Bytes(p) }

// Status returns the message of the last refused or failed action ("" for
// none).
func (e *Editor) Status() string { return e.msg }

// SetTranslator switches the language of the editor's texts. The last
// message stays as it is; the caller words it again with SetStatus.
func (e *Editor) SetTranslator(tr Translator) { e.tr = tr; e.a11y = a11yCache{} }

// SetStatus sets the message shown in the status bar.
func (e *Editor) SetStatus(s string) { e.msg = s }

// Conflict returns the cell the last refused edit was about, nil for none.
func (e *Editor) Conflict() *gfx.Conflict { return e.conflict }

// MarkSaved remembers the current state as the saved one.
func (e *Editor) MarkSaved() {
	e.savedID = e.h.StepID()
	e.savedStruct = false
}

// Modified reports whether the asset differs from the last save.
func (e *Editor) Modified() bool { return e.h.StepID() != e.savedID }

// Rev changes whenever the asset or what is drawn of it changed.
func (e *Editor) Rev() int { return e.rev }

// CanUndo says whether Undo has a change to revert.
func (e *Editor) CanUndo() bool { return e.h.UndoSteps() > 0 }

// CanRedo says whether Redo has a change to apply again.
func (e *Editor) CanRedo() bool { return e.h.RedoDepth() > 0 }

// Undo reverts the last change.
func (e *Editor) Undo() bool {
	if !e.h.Undo() {
		return false
	}
	e.conflict, e.msg = nil, ""
	e.afterHistory()
	return true
}

// Redo re-applies the last undone change.
func (e *Editor) Redo() bool {
	if !e.h.Redo() {
		return false
	}
	e.conflict, e.msg = nil, ""
	e.afterHistory()
	return true
}

func (e *Editor) afterHistory() {
	if e.ss != nil {
		e.curSprite = min(e.curSprite, e.ss.Len()-1)
		e.anim.clamp(e.ss)
	}
	e.commit()
}

// commit is called after a change of the bytes: it pushes the change to the
// emulator when live editing is on and tells the owner.
func (e *Editor) commit() {
	e.noteTrim()
	e.rev++
	e.marks, e.markShown = nil, 0
	e.shared.n++
	if e.owner != nil {
		e.owner.commit()
		return
	}
	if e.Live && e.Push != nil {
		m := e.liveMap()
		var w []live.Write
		if e.Kind == KindTiles {
			e.h.ClearChanges()
			w = e.tileLiveWrites()
		} else {
			w = m.Writes(e.h.TakeChanges())
		}
		if len(w) > 0 {
			if err := e.Push(w); err != nil {
				e.tiles.liveData, e.tiles.liveCol = nil, nil
				e.msg = e.liveErrMsg(err)
			}
		}
	} else {
		e.h.ClearChanges()
	}
	if e.OnCommit != nil {
		e.OnCommit()
	}
}

// canLive reports whether the kind can be written to a running emulator.
func (e *Editor) canLive() bool {
	return e.Kind != KindFLI && e.Kind != KindNUFLI
}

// liveMap is where the parts of the asset are in C64 memory.
func (e *Editor) liveMap() live.Map {
	hasData := e.Kind != KindScreen
	m := live.NewMap(e.LiveAddr, hasData)
	if e.Kind == KindBitmap {
		m.Screen = e.ScreenAddr
	}
	if e.Kind == KindTiles {
		// Only the characters, and the colours when the user opted in: the
		// screen, the map and the VIC-II registers of a game are its own.
		m.Screen, m.Regs, m.Colour = live.Unset, live.Unset, live.Unset
		if e.tiles.liveColours {
			m.Colour = e.ScreenAddr
		}
	}
	return m
}

// SetLive switches live editing on or off. Switching on writes the whole
// asset to the emulator so that both agree.
func (e *Editor) SetLive(on bool) {
	if on && !e.canLive() {
		e.msg = e.tr.T("gfx_live_unsupported")
		return
	}
	if on {
		if e.LabelAddr != nil {
			if a, ok := e.LabelAddr(); ok {
				e.LiveAddr = a
				e.addrEd.SetText(formatAddr(a))
			}
		}
		if e.LiveAddr < 0 {
			e.msg = e.tr.T("gfx_live_need_addr")
			return
		}
		if e.Push == nil {
			e.msg = e.tr.T("gfx_live_no_session")
			return
		}
		w := e.liveMap().All(e.h.Bytes)
		if e.Kind == KindTiles {
			e.tiles.liveData, e.tiles.liveCol = nil, nil
			w = e.tileLiveWrites()
		}
		if err := e.Push(w); err != nil {
			e.tiles.liveData, e.tiles.liveCol = nil, nil
			e.msg = e.liveErrMsg(err)
			return
		}
		e.h.ClearChanges()
		e.msg = e.tr.T("gfx_live_on")
	}
	e.Live = on
}

// SetLiveAddr sets the address live edits go to from what the user typed.
func (e *Editor) SetLiveAddr(text string) error {
	if e.ResolveAddr == nil {
		return errors.New("no addresses")
	}
	a, err := e.ResolveAddr(text)
	if err != nil {
		e.msg = e.tr.TF("gfx_addr_error", map[string]any{"Err": err})
		return err
	}
	e.LiveAddr = a
	e.tiles.liveData, e.tiles.liveCol = nil, nil // the next write sends everything
	e.addrEd.SetText(formatAddr(a))
	e.addrFed = true
	return nil
}

func formatAddr(a int) string {
	const hex = "0123456789ABCDEF"
	return string([]byte{'$', hex[a>>12&15], hex[a>>8&15], hex[a>>4&15], hex[a&15]})
}

// canvas is the grid the drawing tools work on.
func (e *Editor) canvas() gfx.Canvas {
	switch e.Kind {
	case KindCharset:
		return e.cs.Char(e.curChar)
	case KindScreen:
		return e.ts
	case KindSprites:
		return e.ss.Sprite(e.curSprite)
	case KindTiles:
		return e.tm.CharCanvas(e.tiles.char, e.tiles.charMulti(e.tm))
	case KindFLI:
		e.fl.SetFrame(e.fli.editFrame())
		return e.fl
	case KindNUFLI:
		return e.nf
	}
	return e.bm
}

// bitmapLike is true for the kinds drawn with colours on a bitmap grid.
func (e *Editor) bitmapLike() bool {
	return e.Kind == KindBitmap || e.Kind == KindFLI || e.Kind == KindNUFLI
}

func (e *Editor) multi() bool {
	switch e.Kind {
	case KindTiles:
		return e.tiles.charMulti(e.tm)
	case KindFLI:
		return e.fl.Mode().Multi()
	case KindCharset:
		return e.cs.Multi()
	case KindSprites:
		return e.ss.Sprite(e.curSprite).Multi()
	case KindBitmap:
		return e.bm.Multi()
	}
	return false
}

// maxPen is the highest pen of a charset or sprite canvas.
func (e *Editor) maxPen() int {
	if e.multi() {
		return 3
	}
	return 1
}

// inkValue is the value the primary button draws.
func (e *Editor) inkValue() int {
	switch e.Kind {
	case KindScreen:
		return e.textValue(e.chr, e.ink)
	case KindBitmap, KindFLI, KindNUFLI:
		return e.ink
	}
	return min(e.ink, e.maxPen())
}

// paperValue is the value the secondary button draws (erases).
func (e *Editor) paperValue() int {
	switch e.Kind {
	case KindScreen:
		return e.textValue(32, e.ink)
	case KindBitmap, KindFLI, KindNUFLI:
		return e.paper
	}
	return 0
}

func (e *Editor) textValue(code, colour int) int {
	if e.ts.Mode() == gfx.TextECM {
		code = code&63 | e.ecmBg<<6
	}
	return code&0xFF | colour&15<<8
}

func (e *Editor) valueFor(button int) int {
	if button == 1 {
		return e.paperValue()
	}
	return e.inkValue()
}

// region is the selection, or the whole canvas.
func (e *Editor) region() gfx.Rect {
	if e.sel != nil {
		return *e.sel
	}
	return gfx.Full(e.canvas())
}

// refuse records why an edit was not made: the status bar says it, and a
// colour conflict marks the cell.
func (e *Editor) refuse(err error) {
	e.conflict = nil
	var c *gfx.Conflict
	var ce *gfx.ConstraintError
	switch {
	case errors.As(err, &c):
		e.conflict = c
		names := ""
		for i, col := range c.Colours {
			if i > 0 {
				names += ", "
			}
			names += colourName(e.tr, int(col))
		}
		e.msg = e.tr.TF("gfx_conflict", map[string]any{
			"Colour": colourName(e.tr, int(c.Want)), "X": c.CellX + 1, "Y": c.CellY + 1,
			"Count": len(c.Colours), "Limit": c.Limit, "Colours": names,
		})
	case errors.As(err, &ce):
		e.msg = e.tr.TF("gfx_refused", map[string]any{"Why": e.ruleText(ce)})
	case errors.Is(err, gfx.ErrClipType):
		e.msg = e.tr.T("gfx_clip_type")
	case errors.Is(err, gfx.ErrRange):
		e.msg = e.tr.T("gfx_out_of_range")
	default:
		e.msg = e.tr.TF("gfx_refused", map[string]any{"Why": e.tr.T("gfx_refused_other")})
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// noteTrim says in the status when the memory cap has just dropped the
// oldest undo steps (once for a history, like the text editor).
func (e *Editor) noteTrim() {
	t := e.h.HistoryTrimmed()
	if t > 0 && e.trimSeen == 0 && e.tr != nil {
		e.msg = e.tr.T("gfx_undo_trimmed")
	}
	e.trimSeen = t
}

// run does an action on the canvas as one undo step and commits it.
func (e *Editor) run(f func(c gfx.Canvas) error) bool {
	before := e.h.UndoDepth()
	err := f(e.canvas())
	if err != nil {
		e.refuse(err)
		return false
	}
	e.conflict, e.msg = nil, ""
	if e.h.UndoDepth() != before {
		e.commit()
		return true
	}
	return false
}

// Edit applies a change made by the caller (an import, say) as one undo
// step: f runs between Begin and End on the model's canvas. On an error the
// change is reverted.
func (e *Editor) Edit(f func() error) error {
	c := e.canvas()
	before := e.h.UndoDepth()
	c.Begin()
	err := f()
	if err != nil {
		c.Abort()
		e.refuse(err)
		return err
	}
	c.End()
	if e.h.UndoDepth() != before {
		e.conflict, e.msg = nil, ""
		if e.ss != nil {
			e.curSprite = min(e.curSprite, e.ss.Len()-1)
		}
		e.commit()
	}
	return nil
}

// ---- actions ----

// Flip, rotate, shift, swap, clear, copy and paste work on the selection, or
// the whole canvas.

// FlipH mirrors the region left to right.
func (e *Editor) FlipH() { r := e.region(); e.run(func(c gfx.Canvas) error { return gfx.FlipH(c, r) }) }

// FlipV mirrors the region top to bottom.
func (e *Editor) FlipV() { r := e.region(); e.run(func(c gfx.Canvas) error { return gfx.FlipV(c, r) }) }

// Rotate rotates the region by 90 degrees (it must be square).
func (e *Editor) Rotate() {
	r := e.region()
	e.run(func(c gfx.Canvas) error { return gfx.Rotate90(c, r) })
}

// Shift moves the region with wrap-around.
func (e *Editor) Shift(dx, dy int) {
	r := e.region()
	e.run(func(c gfx.Canvas) error { return gfx.Shift(c, r, dx, dy) })
}

// Swap exchanges the ink and paper colours (pens) in the region.
func (e *Editor) Swap() {
	r := e.region()
	if e.Kind == KindScreen || e.Kind == KindNUFLI {
		return
	}
	a, b := e.inkValue(), e.paperValue()
	e.run(func(c gfx.Canvas) error { return gfx.SwapColours(c, r, a, b) })
}

// Clear fills the region with the paper value.
func (e *Editor) Clear() {
	r := e.region()
	v := e.paperValue()
	e.run(func(c gfx.Canvas) error {
		return gfx.Rectangle(c, r.X, r.Y, r.X+r.W-1, r.Y+r.H-1, v, true)
	})
}

// Copy puts the region on the editor's clipboard.
func (e *Editor) Copy() {
	cl, err := gfx.Copy(e.canvas(), e.region())
	if err != nil {
		e.refuse(err)
		return
	}
	e.clip = cl
	e.msg = ""
}

// Paste puts the clipboard at the top left of the selection (or the canvas).
func (e *Editor) Paste() {
	if e.clip == nil {
		return
	}
	x, y := 0, 0
	if e.sel != nil {
		x, y = e.sel.X, e.sel.Y
	}
	e.run(func(c gfx.Canvas) error { return gfx.Paste(c, e.clip, x, y) })
}

// SetTool selects a drawing tool.
func (e *Editor) SetTool(t Tool) { e.tool = t }

// CurrentTool returns the selected tool.
func (e *Editor) CurrentTool() Tool { return e.tool }

// Ink and Paper return the current drawing values (see the package gfx for
// what a value means per kind).
func (e *Editor) Ink() int { return e.ink }

// SetInk sets the colour or pen the primary button draws.
func (e *Editor) SetInk(v int) { e.ink = v }

// SetChar selects the character of a text screen click, or the character
// edited in a charset.
func (e *Editor) SetChar(code int) {
	if e.Kind == KindTiles {
		e.tiles.char = min(max(code, 0), e.tm.Chars()-1)
		e.sel = nil
		return
	}
	code = min(max(code, 0), 255)
	if e.Kind == KindCharset {
		e.curChar = code
		e.sel = nil
	} else {
		e.chr = code
	}
}

// SetSprite selects the sprite to edit.
func (e *Editor) SetSprite(i int) {
	if e.ss != nil && i >= 0 && i < e.ss.Len() {
		e.curSprite = i
		e.sel = nil
	}
}

// CurrentSprite returns the sprite being edited.
func (e *Editor) CurrentSprite() int { return e.curSprite }

// CurrentChar returns the charset character being edited.
func (e *Editor) CurrentChar() int { return e.curChar }

// SetZoom sets the zoom (screen pixels per logical pixel), 0 to fit.
func (e *Editor) SetZoom(z int) {
	e.zoom = min(max(z, 0), 32)
	e.panX, e.panY = 0, 0
}

// Zoom returns the zoom in use.
func (e *Editor) Zoom() int {
	if e.zoom > 0 {
		return e.zoom
	}
	return e.layout.fitZoom
}

// SetFonts sets the character sets a text screen can use.
func (e *Editor) SetFonts(f []Font) {
	e.fonts = f
	if e.fontIdx >= len(f) {
		e.fontIdx = 0
	}
	e.rev++
}

// Selection returns the selected region, nil for none.
func (e *Editor) Selection() *gfx.Rect { return e.sel }

// Select sets the selected region.
func (e *Editor) Select(r *gfx.Rect) { e.sel = r }

// CanvasRect is where the canvas was drawn in the last frame, relative to
// the editor.
func (e *Editor) CanvasRect() image.Rectangle { return e.layout.canvas }

// SheetRect is where the character sheet (charset and text screen) was
// drawn in the last frame.
func (e *Editor) SheetRect() image.Rectangle { return e.layout.sheet }

// ListRect is where the sprite list was drawn in the last frame.
func (e *Editor) ListRect() image.Rectangle { return e.layout.list }

// PixelAt returns the position, relative to the editor, of the centre of
// logical pixel (x, y) of the canvas as drawn in the last frame, for tests
// that click on it.
func (e *Editor) PixelAt(x, y int) image.Point {
	z := e.Zoom()
	uw, uh := e.unit()
	return e.layout.origin.Add(image.Pt(x*uw*z+uw*z/2, y*uh*z+uh*z/2))
}

// SetPalette selects the C64 palette used for display.
func (e *Editor) SetPalette(p *screen.Palette) { e.pal = p; e.rev++ }

func (e *Editor) rgb(c int) color.NRGBA { return e.pal[c&15] }
