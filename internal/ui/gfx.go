package ui

import (
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"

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

	"pagezero/internal/editor/document"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/live"
	"pagezero/internal/ide"
	"pagezero/internal/ui/gfxed"
)

// The graphics editors are tabs next to the code. Nothing of them exists
// until one is opened: gfxState is a few nil fields, the tab bar is drawn
// only while there is a graphics tab, and no goroutine, timer or frame
// request belongs to them (an animation preview asks for frames only while
// it plays).

// gfxTab is an open graphics editor.
type gfxTab struct {
	ed   *gfxed.Editor
	link *srcLink // the data block in the code the asset is edited in, or nil
	bin  *binLink // the binary file range the asset is edited in, or nil

	closeAsked bool // a close of unsaved work was refused once
}

// title is the text of the tab.
func (t *gfxTab) title() string {
	n := t.ed.Name
	if n == "" {
		n = "?"
	}
	if t.link == nil && t.bin == nil && (t.ed.Modified() || t.ed.File.Path == "") {
		n = "• " + n
	}
	return n
}

// gfxStatus is the right side of the status bar for a graphics tab.
func (s *state) gfxStatus(t *gfxTab) []string {
	out := []string{gfxed.KindName(s.tr, t.ed.Kind)}
	switch {
	case t.link != nil:
		out = append(out, s.tr.T("gfx_in_source"))
	case t.bin != nil:
		out = append(out, s.tr.T("gfx_in_binary"))
	case t.ed.Modified() || t.ed.File.Path == "":
		out = append(out, s.tr.T("status_modified"))
	}
	if t.ed.Live {
		out = append(out, s.tr.T("gfx_live_active"))
	}
	return out
}

// gfxState is the window's graphics state.
type gfxState struct {
	tabs []*gfxTab
	cur  *gfxTab // the tab being shown; nil: the code
	ask  *askStrip
	imp  *importDlg

	focusReq bool
	top      int // y of the editor area, for tests

	romLoaded bool
	rom       []byte
	romErr    error

	barHits map[int]*barHit
	askHits [8]*askTag
}

type barHit struct{ _ byte }

func (g *gfxState) active() bool { return len(g.tabs) > 0 }

// registerGfxCommands registers the commands of the graphics editors.
func (s *state) registerGfxCommands() {
	s.disp.On(ide.CmdGfxEditAtCaret, s.editAtCaret)
	s.disp.On(ide.CmdGfxImport, s.startImport)
	s.disp.On(ide.CmdGfxOpen, s.askOpen)
	s.disp.On(ide.CmdGfxNextTab, s.nextTab)
	s.disp.On(ide.CmdGfxExportPNG, s.askExportPNG)
	s.disp.On(ide.CmdGfxCloseTab, func() { s.closeGfx(s.gfx.cur) })
}

// ---- the character ROM ----

// charROM returns the character ROM of the user's VICE, read the first time
// it is asked for. It is never part of the program.
func (s *state) charROM() ([]byte, error) {
	if !s.gfx.romLoaded {
		s.gfx.romLoaded = true
		s.gfx.rom, s.gfx.romErr = s.ctl.CharROM()
	}
	return s.gfx.rom, s.gfx.romErr
}

// fonts lists the character sets a text screen can be drawn with: the two
// sets of the ROM, and the charsets open in the editors.
func (s *state) fonts() []gfxed.Font {
	var out []gfxed.Font
	if rom, err := s.charROM(); err == nil && len(rom) >= ide.CharROMSize {
		out = append(out,
			gfxed.Font{Name: s.tr.T("gfx_font_rom_upper"), Data: rom[:gfx.CharsetBytes]},
			gfxed.Font{Name: s.tr.T("gfx_font_rom_lower"), Data: rom[gfx.CharsetBytes:ide.CharROMSize]})
	}
	for _, t := range s.gfx.tabs {
		if t.ed.Kind == gfxed.KindCharset {
			out = append(out, gfxed.Font{Name: t.ed.Name, Data: t.ed.Bytes(gfx.PartData)})
		}
	}
	return out
}

// ---- tabs ----

// addGfx adds an editor as a tab and shows it.
func (s *state) addGfx(ed *gfxed.Editor) *gfxTab {
	t := &gfxTab{ed: ed}
	ed.Push = s.pushMemory
	ed.ResolveAddr = func(text string) (int, error) {
		a, err := ide.ParseAddr(s.ctl.DebugInfo(), text)
		return int(a), err
	}
	ed.FontsFn = s.fonts
	if ed.Kind == gfxed.KindScreen {
		ed.SetFonts(s.fonts())
	}
	s.gfx.tabs = append(s.gfx.tabs, t)
	s.showGfx(t)
	return t
}

func (s *state) showGfx(t *gfxTab) {
	s.gfx.cur = t
	s.gfx.focusReq = true
}

// showCode goes back to the code.
func (s *state) showCode(od *openDoc) {
	s.gfx.cur = nil
	s.show(od)
}

func (s *state) nextTab() {
	n := len(s.gfx.tabs)
	if n == 0 {
		return
	}
	if s.gfx.cur == nil {
		s.showGfx(s.gfx.tabs[0])
		return
	}
	for i, t := range s.gfx.tabs {
		if t == s.gfx.cur {
			if i+1 < n {
				s.showGfx(s.gfx.tabs[i+1])
			} else {
				s.showCode(s.cur)
			}
			return
		}
	}
}

// closeGfx closes a tab. Work that is only in the editor (a file not saved)
// is lost, so the first close asks again.
func (s *state) closeGfx(t *gfxTab) {
	if t == nil {
		return
	}
	if t.link == nil && t.bin == nil && (t.ed.Modified() || t.ed.File.Path == "") && !t.closeAsked {
		t.closeAsked = true
		s.status = s.tr.T("gfx_close_unsaved")
		return
	}
	for i, x := range s.gfx.tabs {
		if x == t {
			s.gfx.tabs = append(s.gfx.tabs[:i:i], s.gfx.tabs[i+1:]...)
			break
		}
	}
	if s.gfx.cur == t {
		s.gfx.cur = nil
		if n := len(s.gfx.tabs); n > 0 {
			s.gfx.cur = s.gfx.tabs[n-1]
		} else {
			s.focus = true
		}
	}
	s.gfx.focusReq = s.gfx.cur != nil
}

// ---- memory ----

// pushMemory writes live edits to the emulator.
func (s *state) pushMemory(ws []live.Write) error {
	if !s.ctl.SessionRunning() {
		return ide.ErrNoSession
	}
	for _, w := range ws {
		if err := s.ctl.WriteMemory(w.Addr, w.Data); err != nil {
			return err
		}
	}
	return nil
}

// ---- opening files ----

// resolveUserPath turns what the user typed into a file path: absolute, or
// relative to the project (or to the folder of the open file).
func (s *state) resolveUserPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("empty path")
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	if s.ws.Project != nil {
		return s.ws.Project.Resolve(filepath.ToSlash(p))
	}
	dir := "."
	if s.doc.Path != "" {
		dir = filepath.Dir(s.doc.Path)
	}
	return filepath.Join(dir, p), nil
}

// askOpen asks for the path of a graphics file.
func (s *state) askOpen() {
	s.ask(s.tr.T("gfx_open_prompt"), "", nil, func(text string) { s.openGfxFile(text) })
}

// openGfxFile opens a graphics file: path may be typed by the user.
func (s *state) openGfxFile(path string) {
	abs, err := s.resolveUserPath(path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": path, "Err": err})
		return
	}
	if !gfxed.IsGraphicsFile(abs) {
		s.status = s.tr.TF("gfx_unknown_type", map[string]any{"Name": filepath.Base(abs)})
		return
	}
	for _, t := range s.gfx.tabs {
		if t.link == nil && t.bin == nil && t.ed.File.Path == abs {
			s.showGfx(t)
			return
		}
	}
	ed, err := gfxed.Open(s.tr, abs, nil)
	var amb *gfxed.AmbiguousError
	if errors.As(err, &amb) {
		s.ask(s.tr.T("gfx_ask_kind"), "", s.choiceButtons(amb.Choices, func(c gfxed.Choice) {
			ed, err := gfxed.Open(s.tr, abs, &c)
			s.finishOpen(abs, ed, err)
		}), nil)
		return
	}
	s.finishOpen(abs, ed, err)
}

func (s *state) finishOpen(abs string, ed *gfxed.Editor, err error) {
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(abs), "Err": err})
		return
	}
	t := s.addGfx(ed)
	s.status = s.tr.TF("gfx_opened", map[string]any{"Name": ed.Name})
	_ = t
}

// openCommandLineGfx opens the graphics file named on the command line, when
// it is one. It reports whether it was.
func (s *state) isGfxArg(path string) bool {
	if path == "" || !gfxed.IsGraphicsFile(path) {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

// ---- saving ----

// saveGfx saves a tab: the file it came from, or the code it is part of.
func (s *state) saveGfx(t *gfxTab) {
	switch {
	case t.link != nil:
		if t.link.od.doc.Path == "" {
			s.status = s.tr.T("error_no_path")
			return
		}
		if err := t.link.od.doc.Save(); err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": t.link.od.doc.Name(), "Err": err})
			return
		}
		s.status = s.tr.T("status_saved")
	case t.bin != nil:
		s.status = s.tr.T("gfx_saved_binary")
	case t.ed.File.Path == "":
		s.ask(s.tr.T("gfx_save_as_prompt"), "", nil, func(text string) {
			abs, err := s.resolveUserPath(text)
			if err == nil && !gfxed.IsGraphicsFile(abs) {
				err = errors.New(s.tr.TF("gfx_unknown_type", map[string]any{"Name": filepath.Base(abs)}))
			}
			if err == nil {
				err = t.ed.SavePath(abs)
			}
			if err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": err})
				return
			}
			s.status = s.tr.T("status_saved")
		})
	default:
		if err := t.ed.SavePath(""); err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": t.ed.Name, "Err": err})
			return
		}
		s.status = s.tr.T("status_saved")
	}
}

func (s *state) askExportPNG() {
	t := s.gfx.cur
	if t == nil {
		return
	}
	initial := ""
	if p := t.ed.File.Path; p != "" {
		initial = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)) + ".png"
	}
	s.ask(s.tr.T("gfx_export_prompt"), initial, nil, func(text string) {
		abs, err := s.resolveUserPath(text)
		if err == nil {
			err = t.ed.ExportPNG(abs)
		}
		if err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": err})
			return
		}
		s.status = s.tr.TF("gfx_exported", map[string]any{"Name": filepath.Base(abs)})
	})
}

// ---- layout ----

// mainChildren is the content area above the panels: the tab bar when there
// is a graphics tab, then the code, a graphics editor or the import dialog.
func (s *state) mainChildren() []layout.FlexChild {
	var ch []layout.FlexChild
	if s.gfx.active() {
		ch = append(ch, layout.Rigid(s.layoutTabBar))
	}
	switch {
	case s.gfx.imp != nil:
		ch = append(ch, layout.Flexed(1, s.layoutImport))
	case s.gfx.cur != nil:
		ch = append(ch, layout.Flexed(1, s.layoutGfx))
	default:
		ch = append(ch, layout.Flexed(1, s.ed.Layout))
	}
	if s.gfx.ask != nil {
		ch = append(ch, layout.Rigid(s.layoutAsk))
	}
	return ch
}

func (s *state) layoutGfx(gtx layout.Context) layout.Dimensions {
	t := s.gfx.cur
	if s.gfx.focusReq && s.gfx.ask == nil {
		s.gfx.focusReq = false
		t.ed.Focus(gtx)
	}
	dims := t.ed.Layout(gtx, s.th)
	if t.ed.SaveRequested() {
		s.saveGfx(t)
	}
	return dims
}

// layoutTabBar draws the tabs: the code documents and the graphics editors.
func (s *state) layoutTabBar(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(26)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, colBar, clip.Rect{Max: size}.Op())
	if s.gfx.barHits == nil {
		s.gfx.barHits = map[int]*barHit{}
	}
	x := 4
	n := 0
	tab := func(label string, active bool, closable bool, act, closeAct func()) {
		w := gtx.Dp(unit.Dp(len([]rune(label))*7 + 18))
		if closable {
			w += gtx.Dp(18)
		}
		r := image.Rect(x, 2, min(x+w, size.X), h)
		if r.Dx() < gtx.Dp(20) {
			return
		}
		hit := s.gfx.barHits[n]
		if hit == nil {
			hit = new(barHit)
			s.gfx.barHits[n] = hit
		}
		n++
		st := op.Offset(r.Min).Push(gtx.Ops)
		f := pointer.Filter{Target: hit, Kinds: pointer.Press}
		for {
			ev, ok := gtx.Event(f)
			if !ok {
				break
			}
			if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Press {
				if closable && int(pe.Position.X) > r.Dx()-gtx.Dp(20) {
					closeAct()
				} else {
					act()
				}
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		cl := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
		event.Op(gtx.Ops, hit)
		cl.Pop()
		st.Pop()
		bg := color.NRGBA{R: 0x32, G: 0x37, B: 0x41, A: 0xff}
		if active {
			bg = colBg
		}
		paint.FillShape(gtx.Ops, bg, clip.Rect(r).Op())
		txt := label
		st = op.Offset(r.Min.Add(image.Pt(gtx.Dp(8), gtx.Dp(4)))).Push(gtx.Ops)
		l := material.Label(s.th, unit.Sp(12), txt)
		l.Color, l.MaxLines = colText, 1
		g := gtx
		g.Constraints.Min = image.Point{}
		g.Constraints.Max = image.Pt(r.Dx()-gtx.Dp(8), h)
		l.Layout(g)
		st.Pop()
		if closable {
			st = op.Offset(image.Pt(r.Max.X-gtx.Dp(16), r.Min.Y+gtx.Dp(4))).Push(gtx.Ops)
			c := material.Label(s.th, unit.Sp(12), "×")
			c.Color = colDim
			c.Layout(g)
			st.Pop()
		}
		x = r.Max.X + gtx.Dp(2)
	}
	for _, od := range s.docs {
		od := od
		name := od.doc.Name()
		if name == "" {
			name = s.tr.T("untitled")
		}
		if od.doc.Buf.Modified() {
			name = "• " + name
		}
		tab(name, s.gfx.cur == nil && s.cur == od && s.gfx.imp == nil, false, func() { s.gfx.imp = nil; s.showCode(od) }, nil)
	}
	for _, t := range s.gfx.tabs {
		t := t
		tab(t.title(), s.gfx.cur == t && s.gfx.imp == nil, true, func() { s.gfx.imp = nil; s.showGfx(t) }, func() { s.closeGfx(t) })
	}
	return layout.Dimensions{Size: size}
}

// ---- the question strip ----

type askButton struct {
	label string
	act   func()
}

// askStrip is the one-line question above the status bar: a text to type
// (a file name) or a few buttons (the kind of data).
type askStrip struct {
	label   string
	ed      widget.Editor
	hasText bool
	submit  func(string)
	buttons []askButton
	focus   bool
}

type askTag struct{ _ byte }

var askKeyTag = new(askTag)

// ask opens the strip. With buttons it is a chooser; without, a text field
// whose text goes to submit on Enter.
func (s *state) ask(label, initial string, buttons []askButton, submit func(string)) {
	a := &askStrip{label: label, buttons: buttons, submit: submit, hasText: submit != nil, focus: true}
	a.ed.SingleLine, a.ed.Submit = true, true
	a.ed.SetText(initial)
	a.ed.SetCaret(len(initial), len(initial))
	s.gfx.ask = a
}

func (s *state) closeAsk() {
	s.gfx.ask = nil
	if s.gfx.cur != nil {
		s.gfx.focusReq = true
	} else {
		s.focus = true
	}
}

func (s *state) layoutAsk(gtx layout.Context) layout.Dimensions {
	a := s.gfx.ask
	h := gtx.Dp(28)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, colBar, clip.Rect{Max: size}.Op())

	// Escape closes the strip, Enter sends the text.
	for {
		ev, ok := gtx.Event(key.Filter{Focus: askKeyTag, Name: key.NameEscape}, key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			s.closeAsk()
			return layout.Dimensions{Size: size}
		}
	}
	if a.hasText {
		for {
			ev, ok := a.ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				text := strings.TrimSpace(a.ed.Text())
				s.closeAsk()
				if text != "" && a.submit != nil {
					a.submit(text)
				}
				return layout.Dimensions{Size: size}
			}
		}
	}
	if a.focus {
		a.focus = false
		if a.hasText {
			gtx.Execute(key.FocusCmd{Tag: &a.ed})
		} else {
			gtx.Execute(key.FocusCmd{Tag: askKeyTag})
		}
	}
	clipArea := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, askKeyTag)
	clipArea.Pop()

	x := gtx.Dp(8)
	lbl := func(text string, x int) int {
		st := op.Offset(image.Pt(x, gtx.Dp(6))).Push(gtx.Ops)
		l := material.Label(s.th, unit.Sp(12), text)
		l.Color, l.MaxLines = colDim, 1
		g := gtx
		g.Constraints.Min = image.Point{}
		d := l.Layout(g)
		st.Pop()
		return x + d.Size.X + gtx.Dp(8)
	}
	x = lbl(a.label, x)
	if a.hasText {
		r := image.Rect(x, gtx.Dp(3), min(x+gtx.Dp(420), size.X-gtx.Dp(8)), h-gtx.Dp(3))
		paint.FillShape(gtx.Ops, colBg, clip.Rect(r).Op())
		st := op.Offset(r.Min.Add(image.Pt(gtx.Dp(4), gtx.Dp(2)))).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size().Sub(image.Pt(gtx.Dp(8), gtx.Dp(2))))
		m := material.Editor(s.th, &a.ed, "")
		m.TextSize = unit.Sp(13)
		m.Color = colText
		m.Layout(g)
		st.Pop()
		return layout.Dimensions{Size: size}
	}
	for i, b := range a.buttons {
		w := gtx.Dp(unit.Dp(len([]rune(b.label))*7 + 18))
		r := image.Rect(x, gtx.Dp(3), x+w, h-gtx.Dp(3))
		hit := s.askHit(i)
		st := op.Offset(r.Min).Push(gtx.Ops)
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: hit, Kinds: pointer.Press})
			if !ok {
				break
			}
			if pe, ok := ev.(pointer.Event); ok && pe.Kind == pointer.Press {
				act := b.act
				s.closeAsk()
				act()
				gtx.Execute(op.InvalidateCmd{})
				st.Pop()
				return layout.Dimensions{Size: size}
			}
		}
		cl := clip.Rect{Max: r.Size()}.Push(gtx.Ops)
		event.Op(gtx.Ops, hit)
		cl.Pop()
		st.Pop()
		paint.FillShape(gtx.Ops, color.NRGBA{R: 0x3d, G: 0x6a, B: 0xb8, A: 0xff}, clip.Rect(r).Op())
		st = op.Offset(r.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(3)))).Push(gtx.Ops)
		l := material.Label(s.th, unit.Sp(12), b.label)
		l.Color, l.MaxLines = colText, 1
		g := gtx
		g.Constraints.Min = image.Point{}
		l.Layout(g)
		st.Pop()
		x = r.Max.X + gtx.Dp(4)
	}
	return layout.Dimensions{Size: size}
}

func (s *state) askHit(i int) *askTag {
	i = min(i, len(s.gfx.askHits)-1)
	if s.gfx.askHits[i] == nil {
		s.gfx.askHits[i] = new(askTag)
	}
	return s.gfx.askHits[i]
}

// openDocForGfx is used by tests to reach the code document of a link.
func (t *gfxTab) doc() *document.Document {
	if t.link == nil {
		return nil
	}
	return t.link.od.doc
}
