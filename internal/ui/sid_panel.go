package ui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"io/fs"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/view"
	"pagezero/internal/hvsc"
	"pagezero/internal/ide"
	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
	"pagezero/internal/sidregs"
	"pagezero/internal/ui/icons"
)

// The SID panel is a panel under the editor, like the memory map: the player,
// the HVSC browser and the SID keyboard are its three tabs. Nothing of it
// exists until it is used: sidUI is zero values, there is no session, chip,
// audio device, goroutine or timer, and no frame is asked for. While a tune
// plays the panel asks for a frame about 30 times a second when it is on screen
// and once a second when it is hidden (to notice the end of the song); when
// nothing plays it asks for none.

type sidTab int

const (
	sidTabPlayer sidTab = iota
	sidTabHVSC
	sidTabKeys
	sidTabCount
)

const (
	// sidBodyRows is the number of text rows of the panel's body.
	sidBodyRows = 22
	// sidFrameEvery is the frame interval while the panel shows a playing
	// song (about 30 frames a second).
	sidFrameEvery = 33 * time.Millisecond
	// sidHiddenEvery is how often a hidden panel looks at a playing song.
	sidHiddenEvery = time.Second
	// sidSplitDp is the height of the splitter at the top of the panel.
	sidSplitDp = 5
)

// sidCtl is a control of the panel in the last frame: a button, a slider or a
// bar. Controls can be reached with the mouse and with the keyboard (Tab,
// Shift+Tab, Left and Right, Space and Enter).
type sidCtl struct {
	id  string
	r   image.Rectangle // in panel coordinates
	act func()
	// adj is called by the arrow keys with -1 or +1 and whether Shift is held.
	adj func(dir int, big bool)
	// drag is called while the pointer is pressed on a bar or slider, with
	// the x of the pointer relative to the control, 0 to its width.
	drag func(x, w int)
	// vert: Up and Down call adj (the splitter at the top of the panel).
	vert bool
	// scrolled: the control is in the scrolled body; it is hit only where
	// the body shows it, and the keyboard focus scrolls it into view.
	scrolled bool
}

type sidUI struct {
	visible bool
	// mouse is where the pointer is over the panel (mouseIn), for the
	// hover look of its buttons.
	mouse   image.Point
	mouseIn bool
	zoom    bool
	tab     sidTab
	// The player tab scrolls when its cards are taller than the panel:
	// scroll is the offset in px, contentH the height of the cards in the
	// last frame, bodyR the body's place in the panel and followID the
	// control the body was last scrolled to.
	scroll, contentH int
	bodyR            image.Rectangle
	followID         string

	sess *sidplay.Session
	kbd  *sidplay.Keyboard
	// The notes played on the keyboard: kbdLast is the last one (MIDI, 0
	// for none); while kbdRec is on every note is kept in kbdNotes, up to
	// what an effect can hold, to become the steps of an effect.
	kbdRec   bool
	kbdNotes []int
	kbdLast  int
	chip     int // the chip the register view and the scope show
	// regLines are the register view's lines, kept from frame to frame.
	regLines []sidRegLine
	view     int    // 0 registers and scope as space allows, 1 registers, 2 scope
	note     string // a message of the panel

	tag      struct{}
	focusReq bool
	blurReq  bool // F12: drop the keyboard focus at the next frame
	hasFocus bool
	ctls     []sidCtl
	focusID  string
	grab     string // the control a drag started on
	lastHit  string // for the double click
	lastAt   time.Time

	rowH, cw int
	metric   unit.Metric
	size     image.Point
	// scopeOn says the last frame drew a scope, so the player runs the tap.
	scopeOn bool
	// frames counts the frames the panel asked for and nextAt is the time of
	// the last request (zero when none is pending); for tests.
	frames int
	nextAt time.Time
	// newOutput replaces the audio device; tests set it.
	newOutput func(rate, channels int) (sidplay.Output, error)

	// The splitter at the top of the panel and the height it sets, in dp (0:
	// the default); it is kept in the session.
	bar      splitter
	heightDp int

	hv hvscUI
	kb kbdUI

	// Kept for the segmented controls, and the tooltip being waited for.
	segR     []image.Rectangle
	segL     []kit.Segment
	segF     []color.NRGBA
	tipID    string
	tipSince time.Time
}

// ---- commands ----

func (s *state) registerSIDCommands() {
	d := &s.disp
	d.On(ide.CmdToggleSID, s.toggleSID)
	d.On(ide.CmdSIDPlayPause, s.sidPlayPause)
	d.On(ide.CmdSIDStop, s.sidStop)
	d.On(ide.CmdSIDHVSC, func() { s.sidShow(sidTabHVSC) })
	d.On(ide.CmdSIDKeyboard, func() { s.sidShow(sidTabKeys) })
	d.On(ide.CmdSIDAddToProject, s.sidAddToProject)
}

func (s *state) toggleSID() {
	u := &s.sid
	if u.visible {
		s.sidHide()
		return
	}
	s.sidShow(u.tab)
}

// sidShow shows the panel on a tab and gives it the keyboard.
func (s *state) sidShow(t sidTab) {
	u := &s.sid
	u.visible = true
	u.focusReq = true
	s.focus = false
	s.sidSetTab(t)
}

// sidHide hides the panel. A tune goes on playing; what only the panel needs
// (the HVSC index, the keyboard) is let go.
func (s *state) sidHide() {
	u := &s.sid
	u.visible, u.zoom = false, false
	u.focusReq = false
	s.focus = true
	s.sidSetTab(sidTabPlayer)
	s.hvscRelease()
}

func (s *state) sidSetTab(t sidTab) {
	u := &s.sid
	if t < 0 || t >= sidTabCount {
		t = sidTabPlayer
	}
	if u.tab == sidTabKeys && t != sidTabKeys && u.kbd != nil {
		u.kbd.Stop()
	}
	u.tab = t
	u.focusID = ""
	if t == sidTabHVSC && u.visible {
		s.hvscEnter()
	}
}

func (s *state) sidSession() *sidplay.Session {
	u := &s.sid
	if u.sess == nil {
		u.sess = sidplay.New(s.sidDeps())
		u.sess.AutoNext = true
	}
	return u.sess
}

func (s *state) sidDeps() sidplay.Deps {
	return sidplay.Deps{
		NewOutput: s.sid.newOutput,
		LoadROMs:  s.ctl.BASICROMs,
		Lengths:   func(file []byte, t *sid.Tune) ([]time.Duration, bool) { return s.sid.hv.lens.LookupTune(file, t) },
	}
}

// isSIDFile says a path is a tune the SID panel plays.
func isSIDFile(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".sid", ".mus":
		return true
	}
	return false
}

// sidOpen opens a tune, shows the player and starts it.
func (s *state) sidOpen(path string, song int) bool {
	ok := s.sidLoad(path, song)
	s.sidShow(sidTabPlayer)
	return ok
}

// sidLoad opens a tune and starts it (song 0: the one the file names),
// leaving the panel on its tab.
func (s *state) sidLoad(path string, song int) bool {
	u := &s.sid
	sess := s.sidSession()
	if u.kbd != nil {
		u.kbd.Stop()
	}
	if err := sess.Open(path); err != nil {
		s.status = s.tr.TF("sid_open_failed", map[string]any{"Name": filepath.Base(path), "Err": s.sidErrorText(err)})
		u.note = s.status
		u.visible = true
		return false
	}
	u.chip = 0
	u.visible = true
	s.hvscWantDocs()
	if song < 1 || song > sess.Tune().Songs {
		song = sess.Tune().StartSong
	}
	u.note = ""
	if err := sess.Play(song); err != nil {
		u.note = s.sidErrorText(err)
		s.status = u.note
	}
	return true
}

// afterColon is the part of an error text after the text of its sentinel (the
// path or the name the error wraps in).
func afterColon(err, sentinel error) string {
	return strings.TrimPrefix(err.Error(), sentinel.Error()+": ")
}

// sidErrorText is the text of an error of the player, the session or a file
// in the language of the interface. An error it does not know is shown as it
// is.
func (s *state) sidErrorText(err error) string {
	var pe *fs.PathError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, sidplay.ErrNoTune):
		return s.tr.T("sid_err_no_tune")
	case errors.Is(err, sidplay.ErrTooLarge):
		return s.tr.TF("sid_err_too_large", map[string]any{"Max": sid.MaxFileSize})
	case errors.Is(err, sidplay.ErrOutput):
		return s.tr.TF("sid_err_output", map[string]any{"Detail": afterColon(err, sidplay.ErrOutput)})
	case errors.Is(err, fs.ErrNotExist):
		return s.tr.TF("sid_err_not_found", map[string]any{"Name": pathErrName(err, &pe)})
	case errors.Is(err, fs.ErrPermission):
		return s.tr.TF("sid_err_denied", map[string]any{"Name": pathErrName(err, &pe)})
	}
	return sid.ErrorText(s.tr, err)
}

// pathErrName is the name of the file of a path error, or "".
func pathErrName(err error, pe **fs.PathError) string {
	if errors.As(err, pe) {
		return filepath.Base((*pe).Path)
	}
	return ""
}

// hvscErrorText is the text of an error of the HVSC folder or index.
func (s *state) hvscErrorText(err error) string {
	var pe *fs.PathError
	switch {
	case errors.Is(err, context.Canceled):
		return s.tr.T("sid_hv_err_cancelled")
	case errors.Is(err, hvsc.ErrNoFolder):
		return s.tr.T("sid_hv_err_no_folder")
	case errors.Is(err, hvsc.ErrNotFolder):
		return s.tr.TF("sid_hv_err_not_folder", map[string]any{"Path": afterColon(err, hvsc.ErrNotFolder)})
	case errors.Is(err, hvsc.ErrBadPath):
		return s.tr.TF("sid_hv_err_bad_path", map[string]any{"Path": afterColon(err, hvsc.ErrBadPath)})
	case errors.Is(err, fs.ErrNotExist):
		p := ""
		if errors.As(err, &pe) {
			p = pe.Path
		}
		return s.tr.TF("sid_hv_err_missing", map[string]any{"Path": p})
	case errors.Is(err, fs.ErrPermission):
		p := ""
		if errors.As(err, &pe) {
			p = pe.Path
		}
		return s.tr.TF("sid_hv_err_denied", map[string]any{"Path": p})
	}
	return s.sidErrorText(err)
}

func (s *state) sidPlayPause() {
	u := &s.sid
	if u.sess == nil || u.sess.Tune() == nil {
		return
	}
	if err := u.sess.TogglePause(); err != nil {
		u.note = s.sidErrorText(err)
	}
}

func (s *state) sidStop() {
	if s.sid.sess != nil {
		s.sid.sess.Stop()
	}
}

// sidShutdown ends everything at exit: no audio is left running.
func (s *state) sidShutdown() {
	if s.sid.sess != nil {
		s.sid.sess.Close()
	}
	if s.sid.kbd != nil {
		s.sid.kbd.Close()
	}
	s.hvscRelease()
}

// ---- every frame ----

// sidFrame runs at the start of every frame: it takes in what the workers
// finished, lets the session notice the end of a song, and asks for the next
// frame while something plays.
func (s *state) sidFrame(gtx layout.Context) {
	u := &s.sid
	s.hvscPoll()
	var playing bool
	if sess := u.sess; sess != nil {
		if sess.State() == sid.Playing {
			if sess.Tick() {
				u.note = ""
			}
		}
		if sess.State() == sid.Stopped && sess.Err() != nil {
			u.note = s.sidErrorText(sess.Err())
		}
		playing = sess.State() == sid.Playing
		mask := uint16(0)
		if u.visible && u.tab == sidTabPlayer && u.scopeOn && playing {
			mask = 1 << u.chip
		}
		sess.SetScope(mask)
	}
	if u.kbd != nil {
		u.kbd.Maintain(gtx.Now)
		if u.kbd.Playing() && u.visible && u.tab == sidTabKeys {
			playing = true
		}
		if u.kbd.Err() != nil && u.tab == sidTabKeys {
			u.note = s.sidErrorText(u.kbd.Err())
		}
	}
	u.nextAt = time.Time{}
	if playing {
		every := sidHiddenEvery
		if u.visible {
			every = sidFrameEvery
		}
		u.frames++
		u.nextAt = gtx.Now.Add(every)
		gtx.Execute(op.InvalidateCmd{At: u.nextAt})
	}
	u.scopeOn = false
}

// ---- layout ----

func (u *sidUI) measure(gtx layout.Context, th *material.Theme) {
	if u.cw != 0 && u.metric == gtx.Metric {
		return
	}
	u.metric = gtx.Metric
	u.rowH = gtx.Dp(18)
	// The width of a character, rounded up: a text is given a box of its
	// length in characters and must not be cut short.
	lb := material.Label(th, 12, strings.Repeat("M", 40))
	lb.Font = view.MonoFont
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	dims := lb.Layout(g)
	m.Stop()
	u.cw = max((dims.Size.X+39)/40, 1)
}

// sidPainter draws the panel on a grid of characters and collects the controls.
type sidPainter struct {
	gtx layout.Context
	th  *material.Theme
	u   *sidUI
	s   *state
	// off is where the body being drawn is in the panel: the pointer is
	// in the panel's coordinates.
	off image.Point
	// maxW is the width of the area being drawn in (0 for no limit): text
	// that does not fit ends in an ellipsis.
	maxW int
}

// text draws s in the cell at (x, y) of width w pixels, clipped; a text wider
// than the cell, or than the area, ends in an ellipsis.
func (p *sidPainter) text(x, y, w int, s string, c color.NRGBA) {
	w = cellW(x, w, p.maxW)
	if w <= 0 || s == "" {
		return
	}
	if textSpy != nil {
		textSpy(s)
	}
	lb := material.Label(p.th, 12, s)
	lb.Color, lb.MaxLines = c, 1
	lb.Font = view.MonoFont
	lb.Truncator = "…"
	g := p.gtx
	g.Constraints = layout.Exact(image.Pt(w, p.u.rowH))
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(p.gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(w, p.u.rowH)}.Push(p.gtx.Ops).Pop()
	lb.Layout(g)
}

// at draws s at column col of row row.
func (p *sidPainter) at(x0, row, col int, s string, c color.NRGBA) {
	p.text(x0+col*p.u.cw, row*p.u.rowH, (utf8.RuneCountInString(s)+3)*p.u.cw, s, c)
}

func (p *sidPainter) fill(r image.Rectangle, c color.NRGBA) {
	if !r.Empty() {
		paint.FillShape(p.gtx.Ops, c, clip.Rect(r).Op())
	}
}

func (p *sidPainter) frame(r image.Rectangle, c color.NRGBA) {
	outline(p.gtx, r, c)
}

// focusMark draws the frame of the control that has the keyboard.
func (p *sidPainter) focusMark(id string, r image.Rectangle) {
	if p.u.hasFocus && p.u.focusID == id {
		p.frame(r.Inset(-1), tok().Accent)
	}
}

// button draws a button of the width of its label at (x, y) and registers it.
// on shows a toggle that is on. It returns the right edge.
func (p *sidPainter) button(id string, x, y int, label string, on bool, act func()) int {
	cw := p.u.cw
	w := (utf8.RuneCountInString(label) + 2) * cw
	r := image.Rect(x, y+1, x+w, y+p.u.rowH-1)
	spec := btnSpec{label: label, variant: kit.Secondary, size: kit.Small, on: on, mono: true, textSp: 12,
		focused: p.u.hasFocus && p.u.focusID == id}
	if on {
		spec.variant = kit.Toggle
	}
	p.s.paintBtn(p.gtx, r, spec, p.hoverAt(r), p.u.grab == id)
	p.u.ctls = append(p.u.ctls, sidCtl{id: id, r: r, act: act})
	return x + w + cw/2
}

// bar draws a slider of width w: a value from lo to hi shown as a filled part,
// with the label inside. set is called with the new value.
func (p *sidPainter) bar(id string, r image.Rectangle, label string, val, lo, hi int, set func(int)) {
	p.fill(r, tok().Chrome)
	if hi > lo {
		f := min(max(val-lo, 0), hi-lo)
		p.fill(image.Rect(r.Min.X, r.Min.Y, r.Min.X+r.Dx()*f/(hi-lo), r.Max.Y), tok().Selection)
	}
	p.text(r.Min.X+p.u.cw/2, r.Min.Y-1, r.Dx(), label, tok().Text)
	p.focusMark(id, r)
	step := max((hi-lo)/16, 1)
	p.u.ctls = append(p.u.ctls, sidCtl{
		id: id, r: r,
		drag: func(x, w int) {
			if w > 0 {
				set(lo + ((hi-lo)*min(max(x, 0), w)+w/2)/w)
			}
		},
		adj: func(dir int, big bool) {
			d := dir
			if big {
				d = dir * step
			}
			set(min(max(val+d, lo), hi))
		},
	})
}

// sidHeight is the height of the panel.
func (u *sidUI) height() int { return u.rowH * (sidBodyRows + 2) }

// layoutSID draws the panel; called only while it is visible.
func (s *state) layoutSID(gtx layout.Context) layout.Dimensions {
	u := &s.sid
	u.measure(gtx, s.th)
	if u.focusReq {
		u.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &u.tag})
	}
	s.sidHandle(gtx)
	u.ctls = u.ctls[:0]

	h := u.height()
	switch {
	case u.zoom:
		h = gtx.Constraints.Max.Y
	case u.heightDp > 0:
		h = min(max(gtx.Dp(unit.Dp(u.heightDp)), u.rowH*6), max(gtx.Constraints.Max.Y*4/5, u.rowH*6))
	default:
		h = min(h, max(gtx.Constraints.Max.Y*3/5, u.rowH*6))
	}
	size := image.Pt(gtx.Constraints.Max.X, h)
	u.size = size
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	p := &sidPainter{gtx: gtx, th: s.th, u: u, s: s}
	p.fill(image.Rectangle{Max: size}, tok().Base)
	panelSem(s.tr.T("a11y_panel_sid"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &u.tag)

	// The splitter on top: drag it, or focus it and press Up and Down.
	top := 0
	if !u.zoom {
		top = gtx.Dp(sidSplitDp)
		bar := image.Rect(0, 0, size.X, top)
		p.fill(bar, tok().Border)
		u.bar.noKeys = true // the panel's own keys (the "split" control below)
		d, ended := u.bar.drag(gtx, bar, false, s.tr.T("a11y_splitter_sid"))
		if u.bar.started {
			h0 := u.heightDp
			u.bar.undo = func() { u.heightDp = h0 }
		}
		if d != 0 || ended {
			if d != 0 {
				u.heightDp = max(int(float32(h-d)/gtx.Metric.PxPerDp), 1)
			}
			if ended {
				s.touch()
			}
		}
		if u.hasFocus && u.focusID == "split" {
			p.fill(image.Rect(size.X/2-gtx.Dp(30), 0, size.X/2+gtx.Dp(30), top), tok().Accent)
		}
		u.ctls = append(u.ctls, sidCtl{id: "split", r: bar, vert: true, adj: func(dir int, big bool) {
			step := u.rowH
			if big {
				step *= 4
			}
			u.heightDp = max(int(float32(h+dir*step)/gtx.Metric.PxPerDp), 1)
			s.touch()
		}})
	}

	// The tab strip.
	stripH := u.rowH + gtx.Dp(2)
	p.fill(image.Rect(0, top, size.X, top+stripH), tok().Chrome)
	x := gtx.Dp(6)
	for i, name := range []string{s.tr.T("sid_tab_player"), s.tr.T("sid_tab_hvsc"), s.tr.T("sid_tab_keys")} {
		t := sidTab(i)
		x = p.button("tab"+string(rune('0'+i)), x, top, name, u.tab == t, func() { s.sidSetTab(t) })
	}
	rx := size.X - gtx.Dp(6)
	closeLbl := s.tr.T("sid_close")
	rx -= (utf8.RuneCountInString(closeLbl) + 2) * u.cw
	p.button("close", rx, top, closeLbl, false, s.sidHide)
	zoomLbl := s.tr.T("sid_zoom")
	rx -= (utf8.RuneCountInString(zoomLbl)+2)*u.cw + u.cw
	p.button("zoom", rx, top, zoomLbl, u.zoom, func() { u.zoom = !u.zoom })
	// The player tab has the transport in its Playback card: one row of it.
	if u.tab != sidTabPlayer {
		x = s.sidMiniPlayer(p, x+u.cw, top, rx)
	}
	if u.note != "" {
		nx := x + u.cw
		p.text(nx, top+1, max(rx-nx-u.cw, 0), u.note, tok().Error)
	}

	body := image.Rect(gtx.Dp(8), top+stripH+gtx.Dp(2), size.X-gtx.Dp(8), size.Y)
	u.bodyR = body
	scrolls := u.tab == sidTabPlayer
	if scrolls {
		u.scroll = min(max(u.scroll, 0), max(u.contentH-body.Dy(), 0))
	} else {
		u.scroll = 0
	}
	func() {
		defer clip.Rect(body).Push(gtx.Ops).Pop()
		off := body.Min
		if scrolls {
			off.Y -= u.scroll
		}
		defer op.Offset(off).Push(gtx.Ops).Pop()
		p.off, p.maxW = off, body.Dx()
		defer func() { p.off, p.maxW = image.Point{}, 0 }()
		// Controls are collected in body coordinates: shift them to the panel's.
		n := len(u.ctls)
		area := image.Rectangle{Max: body.Size()}
		switch u.tab {
		case sidTabPlayer:
			s.sidPlayerTab(p, area)
		case sidTabHVSC:
			s.sidHVSCTab(p, area)
		case sidTabKeys:
			s.sidKeysTab(p, area)
		}
		for i := n; i < len(u.ctls); i++ {
			u.ctls[i].r = u.ctls[i].r.Add(off)
			u.ctls[i].scrolled = scrolls
		}
	}()
	if scrolls {
		s.sidScrollBar(gtx, body)
		s.sidFollowFocus(gtx, body)
	}
	return layout.Dimensions{Size: size}
}

// sidScrollBar draws the thumb of the scrolled body at its right edge when
// the cards are taller than the body.
func (s *state) sidScrollBar(gtx layout.Context, body image.Rectangle) {
	u := &s.sid
	if u.contentH <= body.Dy() || body.Dy() <= 0 {
		return
	}
	w := gtx.Dp(4)
	h := max(body.Dy()*body.Dy()/u.contentH, gtx.Dp(16))
	y := body.Min.Y + (body.Dy()-h)*u.scroll/max(u.contentH-body.Dy(), 1)
	kit.FillRRect(gtx.Ops, image.Rect(body.Max.X+gtx.Dp(7)-w, y, body.Max.X+gtx.Dp(7), y+h), w/2, tok().Border)
}

// sidFollowFocus scrolls the body so the control that just got the keyboard
// focus (Tab) is in view.
func (s *state) sidFollowFocus(gtx layout.Context, body image.Rectangle) {
	u := &s.sid
	if u.focusID == u.followID {
		return
	}
	u.followID = u.focusID
	c := u.ctlByID(u.focusID)
	if c == nil || !c.scrolled {
		return
	}
	switch {
	case c.r.Max.Y > body.Max.Y:
		u.scroll += c.r.Max.Y - body.Max.Y + gtx.Dp(4)
	case c.r.Min.Y < body.Min.Y:
		u.scroll -= body.Min.Y - c.r.Min.Y + gtx.Dp(4)
	default:
		return
	}
	u.scroll = min(max(u.scroll, 0), max(u.contentH-body.Dy(), 0))
	gtx.Execute(op.InvalidateCmd{})
}

// sidMiniPlayer draws play or pause, stop, the song and the time in the strip
// of the panel, so playback is controlled and seen on every tab. It draws
// nothing without a tune or when there is no room before limit; it returns
// the right edge.
func (s *state) sidMiniPlayer(p *sidPainter, x, y, limit int) int {
	u := &s.sid
	sess := u.sess
	if sess == nil || sess.Tune() == nil {
		return x
	}
	st := sess.State()
	pos := sess.Position()
	if st == sid.Stopped {
		pos = 0
	}
	label := fmtDur(pos)
	if length, _, known := sess.Length(); known {
		label += " / " + fmtDur(length)
	}
	song := s.tr.TF("sid_song_n", map[string]any{"N": sess.Song(), "Of": sess.Tune().Songs})
	w := 4*(u.rowH+p.gtx.Dp(6)+u.cw/2) + (utf8.RuneCountInString(song)+utf8.RuneCountInString(label)+3)*u.cw
	if x+w > limit {
		return x
	}
	playIc, playTip := icons.Play, s.tr.T("sid_play")
	if st == sid.Playing {
		playIc, playTip = icons.Pause, s.tr.T("sid_pause")
	}
	x = p.iconBtn("mini_play", x, y, playIc, playTip, ide.CmdSIDPlayPause, st == sid.Playing, s.sidPlayPause)
	x = p.iconBtn("mini_stop", x, y, icons.Square, s.tr.T("sid_stop"), ide.CmdSIDStop, false, s.sidStop)
	x = p.iconBtn("mini_prev", x, y, icons.SkipBack, s.tr.T("sid_prev_song"), "", false, func() { s.sidSong(-1) })
	p.text(x, y, (utf8.RuneCountInString(song)+1)*u.cw, song, tok().Text)
	x += (utf8.RuneCountInString(song) + 1) * u.cw
	x = p.iconBtn("mini_next", x, y, icons.SkipForward, s.tr.T("sid_next_song"), "", false, func() { s.sidSong(1) })
	p.text(x, y, utf8.RuneCountInString(label)*u.cw+u.cw, label, tok().Text)
	return x + (utf8.RuneCountInString(label)+1)*u.cw
}

// ---- input ----

func (s *state) sidFilters() []event.Filter {
	u := &s.sid
	fs := []event.Filter{
		key.FocusFilter{Target: &u.tag},
		pointer.Filter{Target: &u.tag, Kinds: pointer.Press | pointer.Release | pointer.Drag | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameTab, key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
		key.NameSpace, key.NameReturn, key.NameEnter, key.NameEscape, key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &u.tag, Name: n, Optional: key.ModShift})
	}
	if u.tab == sidTabHVSC {
		fs = append(fs, key.Filter{Focus: &u.tag, Name: "A", Optional: key.ModShift})
	}
	if u.tab == sidTabKeys {
		for _, k := range sidregs.PianoKeys() {
			fs = append(fs, key.Filter{Focus: &u.tag, Name: key.Name(k), Optional: key.ModShift})
		}
	}
	return fs
}

func (s *state) sidHandle(gtx layout.Context) {
	u := &s.sid
	fs := s.sidFilters()
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			u.hasFocus = e.Focus
			if !e.Focus && u.kbd != nil {
				u.kbd.AllOff(gtx.Now)
			}
		case key.Event:
			s.sidKey(gtx, e)
		case pointer.Event:
			s.sidPointer(gtx, e)
		}
	}
}

func (u *sidUI) ctlAt(pos image.Point) *sidCtl {
	for i := len(u.ctls) - 1; i >= 0; i-- {
		if pos.In(u.ctls[i].r) && (!u.ctls[i].scrolled || pos.In(u.bodyR)) {
			return &u.ctls[i]
		}
	}
	return nil
}

func (u *sidUI) ctlByID(id string) *sidCtl {
	for i := range u.ctls {
		if u.ctls[i].id == id {
			return &u.ctls[i]
		}
	}
	return nil
}

func (s *state) sidPointer(gtx layout.Context, e pointer.Event) {
	u := &s.sid
	pos := e.Position.Round()
	switch e.Kind {
	case pointer.Move, pointer.Enter:
		// Redraw only when the button under the pointer changes.
		before := u.ctlAt(u.mouse)
		was := u.mouseIn
		u.mouse, u.mouseIn = pos, true
		if after := u.ctlAt(pos); !was || after != before {
			gtx.Execute(op.InvalidateCmd{})
		}
	case pointer.Leave:
		u.mouseIn = false
		gtx.Execute(op.InvalidateCmd{})
	case pointer.Press:
		gtx.Execute(key.FocusCmd{Tag: &u.tag})
		if e.Buttons != pointer.ButtonPrimary {
			return
		}
		c := u.ctlAt(pos)
		if c == nil {
			return
		}
		u.focusID = c.id
		u.grab = c.id
		switch {
		case c.drag != nil:
			c.drag(pos.X-c.r.Min.X, c.r.Dx())
		case c.act != nil:
			c.act()
		}
	case pointer.Drag:
		if c := u.ctlByID(u.grab); c != nil && c.drag != nil {
			c.drag(pos.X-c.r.Min.X, c.r.Dx())
		}
	case pointer.Release:
		if k, ok := strings.CutPrefix(u.grab, "pk:"); ok && u.kbd != nil {
			u.kbd.NoteOff(k, gtx.Now)
		}
		u.grab = ""
	case pointer.Scroll:
		s.sidScroll(e.Scroll.Y)
	}
}

func (s *state) sidScroll(dy float32) {
	if s.sid.tab == sidTabPlayer {
		d := 3 * s.sid.rowH
		if dy < 0 {
			d = -d
		}
		s.sid.scroll += d
		return
	}
	if s.sid.tab == sidTabHVSC {
		n := 3
		if dy < 0 {
			n = -3
		}
		s.hvscScroll(n)
	}
}

// moveFocus moves the keyboard focus among the controls.
func (u *sidUI) moveFocus(dir int) {
	n := len(u.ctls)
	if n == 0 {
		return
	}
	cur := -1
	for i := range u.ctls {
		if u.ctls[i].id == u.focusID {
			cur = i
		}
	}
	switch {
	case cur < 0 && dir > 0:
		cur = 0
	case cur < 0:
		cur = n - 1
	default:
		cur = ((cur+dir)%n + n) % n
	}
	u.focusID = u.ctls[cur].id
}

func (s *state) sidKey(gtx layout.Context, e key.Event) {
	u := &s.sid
	if u.tab == sidTabKeys {
		if _, ok := sidregs.KeySemitone(string(e.Name)); ok {
			s.kbdKey(gtx, e)
			return
		}
	}
	if e.State != key.Press {
		return
	}
	big := e.Modifiers.Contain(key.ModShift)
	switch e.Name {
	case key.NameTab:
		if big {
			u.moveFocus(-1)
		} else {
			u.moveFocus(1)
		}
		return
	case key.NameEscape:
		s.sidHide()
		return
	}
	if c := u.ctlByID(u.focusID); c != nil && c.vert && c.adj != nil {
		switch e.Name {
		case key.NameUpArrow:
			c.adj(1, big)
			return
		case key.NameDownArrow:
			c.adj(-1, big)
			return
		}
	}
	if u.tab == sidTabPlayer {
		page := max(u.bodyR.Dy()-u.rowH, u.rowH)
		switch e.Name {
		case key.NamePageUp:
			u.scroll -= page
			return
		case key.NamePageDown:
			u.scroll += page
			return
		case key.NameHome:
			u.scroll = 0
			return
		case key.NameEnd:
			u.scroll = u.contentH
			return
		}
	}
	if u.tab == sidTabHVSC && s.hvscKey(gtx, e) {
		return
	}
	if u.tab == sidTabKeys && s.kbdSpecialKey(e) {
		return
	}
	c := u.ctlByID(u.focusID)
	if c == nil {
		return
	}
	switch e.Name {
	case key.NameSpace, key.NameReturn, key.NameEnter:
		if c.act != nil {
			c.act()
		}
	case key.NameLeftArrow:
		if c.adj != nil {
			c.adj(-1, big)
		}
	case key.NameRightArrow:
		if c.adj != nil {
			c.adj(1, big)
		}
	}
}
