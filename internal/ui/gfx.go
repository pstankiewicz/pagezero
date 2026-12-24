package ui

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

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
	"pagezero/internal/tilegen"
	"pagezero/internal/tools"
	"pagezero/internal/ui/gfxed"
	"pagezero/internal/ui/kit"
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

	fg binFile // what the tab knows of its file on disk (binguard.go)
}

// title is the text of the tab.
func (t *gfxTab) title() string {
	n := t.ed.Name
	if n == "" {
		n = "?"
	}
	if t.bin != nil && t.ed.Modified() || t.link == nil && t.bin == nil && (t.ed.Modified() || t.ed.File.Path == "") {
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
	if c := t.ed.CursorStatus(); c != "" {
		out = append(out, c)
	}
	return out
}

// gfxState is the window's graphics state.
type gfxState struct {
	tabs []*gfxTab
	cur  *gfxTab // the tab being shown; nil: the code
	ask  *askStrip
	// askQueue holds the questions that wait for the shown one.
	askQueue []*askStrip
	imp      *importDlg

	// impPrefs are the choices of the last import dialog (this session).
	impPrefs impPrefs

	// liveWanted is the choice of the Live button, kept for the session: new
	// editors of code data switch it on when a session runs.
	liveWanted bool

	lastExport string // the file the last export wrote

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
	for c, d := range map[ide.Command]int{ide.CmdGfxShiftLeft: 0, ide.CmdGfxShiftRight: 1, ide.CmdGfxShiftUp: 2, ide.CmdGfxShiftDown: 3} {
		s.disp.On(c, func() {
			if t := s.curGfx(); t != nil {
				t.ed.ShiftBy(d)
			}
		})
	}
	s.disp.On(ide.CmdGfxColourNext, func() {
		if t := s.curGfx(); t != nil {
			t.ed.StepColour(1)
		}
	})
	s.disp.On(ide.CmdGfxColourPrev, func() {
		if t := s.curGfx(); t != nil {
			t.ed.StepColour(-1)
		}
	})
	s.disp.On(ide.CmdGfxMulti, func() {
		if t := s.curGfx(); t != nil {
			t.ed.ToggleMulti()
		}
	})
	s.disp.On(ide.CmdGfxExportPNG, s.askExportPNG)
	s.disp.On(ide.CmdGfxD018, s.askD018)
	s.disp.On(ide.CmdGfxExportPRG, s.askExportPRG)
	s.disp.On(ide.CmdGfxExportC, s.askExportC)
	s.disp.On(ide.CmdGfxExportAsm, s.askExportAsm)
	s.disp.On(ide.CmdGfxExportBins, s.askExportBins)
	s.disp.On(ide.CmdGfxNewTiles, s.askNewTiles)
	s.disp.On(ide.CmdGfxNew, s.askNewGfx)
	s.disp.On(ide.CmdGfxInsertBinary, s.gfxInsertBinary)
	s.disp.On(ide.CmdGfxNewFLI, s.askNewFLI)
	s.disp.On(ide.CmdGfxConvertFLI, s.askConvertFLI)
	s.disp.On(ide.CmdGfxCloseTab, func() { s.closeGfx(s.curGfx()) })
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
			gfxed.Font{Name: s.tr.T("gfx_font_rom_upper"), Data: rom[:gfx.CharsetBytes], ROM: true},
			gfxed.Font{Name: s.tr.T("gfx_font_rom_lower"), Data: rom[gfx.CharsetBytes:ide.CharROMSize], ROM: true})
	}
	for _, t := range s.gfx.tabs {
		if t.ed.Kind == gfxed.KindCharset {
			out = append(out, gfxed.Font{Name: t.ed.Name, Data: t.ed.Bytes(gfx.PartData)})
		}
	}
	return out
}

// ---- tabs ----

// wireGfx connects an editor to the window: live memory, address names, fonts.
func (s *state) wireGfx(t *gfxTab) {
	ed := t.ed
	ed.Push = s.pushMemory
	ed.OnLive = func(on bool) { s.gfx.liveWanted = on }
	ed.Session = s.ctl.SessionRunning
	ed.ResolveAddr = func(text string) (int, error) {
		a, err := ide.ParseAddr(s.ctl.DebugInfo(), text)
		if err != nil {
			err = errors.New(s.errText(err)) // the editor shows it in the UI's language
		}
		return int(a), err
	}
	ed.FontsFn = s.fonts
	ed.KeyText = func(n key.Name, m key.Modifiers) string { return s.keymap.Format(n, m) }
	ed.Keys = func(cmd string) []gfxed.Chord {
		var cs []gfxed.Chord
		for _, b := range s.keymap.Keys(ide.Command(cmd)) {
			cs = append(cs, gfxed.Chord{Name: b.Name, Mods: b.Modifiers})
		}
		return cs
	}
	if ed.Kind == gfxed.KindTiles {
		// The character set of a project that has a [[tiles]] entry is the
		// label the generated include file gives it, as the last build knows it.
		ed.LabelAddr = func() (int, bool) { return s.labelAddr(s.tilesCharsLabel(ed.File.Path)) }
	}
	if ed.Kind == gfxed.KindScreen {
		ed.SetFonts(s.fonts())
	}
}

// autoLive switches live editing on for a new editor when the user had it on
// and an emulator session runs and the address of the data is known.
func (s *state) autoLive(ed *gfxed.Editor) {
	if !s.gfx.liveWanted || ed.Live || !s.ctl.SessionRunning() {
		return
	}
	known := ed.LiveAddr >= 0
	if !known && ed.LabelAddr != nil {
		_, known = ed.LabelAddr()
	}
	if known {
		ed.SetLive(true)
	}
}

// addGfx adds an editor as a tab and shows it.
func (s *state) addGfx(ed *gfxed.Editor) *gfxTab {
	t := &gfxTab{ed: ed}
	if ed.File.Path != "" {
		t.fg.track(ed.File.Path)
	}
	s.wireGfx(t)
	s.gfx.tabs = append(s.gfx.tabs, t)
	s.showGfx(t)
	return t
}

// openGfxQuiet opens a graphics file for the session restore: an ambiguous
// file (which kind of data?) is not asked about and counts as an error.
func openGfxQuiet(s *state, abs string) (*gfxed.Editor, error) {
	ed, err := gfxed.Open(s.tr, abs, nil)
	var amb *gfxed.AmbiguousError
	if errors.As(err, &amb) {
		if id := s.gfxKinds[s.gfxKindKey(abs)]; id != "" && id != gfxHexChoice {
			for _, c := range amb.Choices {
				if c.ID == id {
					return gfxed.Open(s.tr, abs, &c)
				}
			}
		}
		return nil, err
	}
	return ed, err
}

// ---- memory ----

// pushMemory writes live edits to the emulator.
func (s *state) pushMemory(ws []live.Write) error {
	if !s.ctl.SessionRunning() {
		return s.liveWriteErr(ide.ErrNoSession)
	}
	for _, w := range ws {
		if err := s.ctl.WriteMemory(w.Addr, w.Data); err != nil {
			return s.liveWriteErr(err)
		}
	}
	return nil
}

// liveWriteErr turns the error of a live write into one whose text is a
// sentence in the UI's language (the editors show it inside gfx_live_error).
func (s *state) liveWriteErr(err error) error {
	return errors.New(s.liveWriteText(err))
}

// liveWriteText is the sentence for the error of a live write.
func (s *state) liveWriteText(err error) string {
	switch {
	case errors.Is(err, ide.ErrNoSession):
		return s.tr.T("gfx_live_no_session")
	case errors.Is(err, ide.ErrWritesBusy):
		return s.tr.T("dbgerr_busy")
	}
	return s.viceErrText(err)
}

// ---- opening files ----

// resolveUserPath turns what the user typed into a file path: absolute, or
// relative to the project (or to the folder of the open file).
func (s *state) resolveUserPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errEmptyPath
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
	// Typing the path asks again what a raw file is, so a remembered answer
	// can be changed here.
	s.ask(s.tr.T("gfx_open_prompt"), "", []askButton{{label: s.tr.T("newproj_browse"), act: func() {
		s.ask1(s.dlg.chooseFile, func(p string) { s.openGfxFileAsk(p, true) })
	}}}, func(text string) { s.openGfxFileAsk(text, true) })
	s.gfx.ask.wide = true
}

// gfxRefused reports, in the status bar, that the project's machine has no
// VIC-II: the graphics editors (sprites, character sets, tiles, bitmaps, FLI)
// and the picture import are the C64's. The commands are off then
// (c64OnlyCommand); this covers the explorer, drops and typed paths.
func (s *state) gfxRefused() bool {
	m := s.machineProfile()
	if m.IsC64() {
		return false
	}
	s.status = s.tr.TF("status_c64_only_gfx", map[string]any{"Machine": m.ShortName})
	return true
}

// openGfxFile opens a graphics file: path may be typed by the user.
func (s *state) openGfxFile(path string) { s.openGfxFileAsk(path, false) }

// gfxHexChoice is the remembered answer "plain bytes, in the hex editor".
const gfxHexChoice = "hex"

// gfxKindKey is the key of a file in the remembered answers: the slash path
// relative to the project folder, or the whole path outside it.
func (s *state) gfxKindKey(abs string) string {
	if root := s.exp.rootPath(); root != "" {
		if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}

// rememberGfxKind keeps the answer for the file, for this and later runs.
func (s *state) rememberGfxKind(abs, id string) {
	if s.gfxKinds == nil {
		s.gfxKinds = map[string]string{}
	}
	if len(s.gfxKinds) >= 500 {
		if _, ok := s.gfxKinds[s.gfxKindKey(abs)]; !ok {
			return
		}
	}
	s.gfxKinds[s.gfxKindKey(abs)] = id
	s.touch()
}

// openGfxFileAsk opens a graphics file; ask makes a raw file ask what it is
// even when the answer is remembered.
func (s *state) openGfxFileAsk(path string, ask bool) {
	if s.gfxRefused() {
		return
	}
	abs, err := s.resolveUserPath(path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": path, "Err": s.osErrText(err)})
		return
	}
	if !gfxed.IsGraphicsFile(abs) {
		s.status = s.tr.TF("gfx_unknown_type", map[string]any{"Name": filepath.Base(abs)})
		return
	}
	for _, t := range s.gfx.tabs {
		if t.link == nil && t.bin == nil && t.ed.File.Path != "" && sameFile(t.ed.File.Path, abs) {
			s.showGfx(t)
			return
		}
	}
	ed, err := gfxed.Open(s.tr, abs, nil)
	var amb *gfxed.AmbiguousError
	if errors.As(err, &amb) {
		if id := s.gfxKinds[s.gfxKindKey(abs)]; id != "" && !ask {
			if id == gfxHexChoice {
				s.openBin(abs, false)
				return
			}
			for _, c := range amb.Choices {
				if c.ID == id {
					ed, err := gfxed.Open(s.tr, abs, &c)
					s.finishOpen(abs, ed, err)
					return
				}
			}
		}
		btns := s.choiceButtons(amb.Choices, func(c gfxed.Choice) {
			s.rememberGfxKind(abs, c.ID)
			ed, err := gfxed.Open(s.tr, abs, &c)
			s.finishOpen(abs, ed, err)
		})
		// Any file may be plain bytes: the hex editor is one more answer.
		btns = append(btns, askButton{label: s.tr.T("gfx_ask_hex"), act: func() {
			s.rememberGfxKind(abs, gfxHexChoice)
			s.openBin(abs, false)
		}})
		s.ask(s.tr.T("gfx_ask_kind"), "", btns, nil)
		return
	}
	s.finishOpen(abs, ed, err)
}

func (s *state) finishOpen(abs string, ed *gfxed.Editor, err error) {
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(abs), "Err": s.osErrText(err)})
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
		s.saveDoc(t.link.od)
	case t.bin != nil:
		if t.ed.Modified() {
			s.binRangeSave(t) // a write that waited for an answer
		}
		if !t.ed.Modified() {
			s.status = s.tr.T("gfx_saved_binary")
		}
	case t.ed.File.Path == "":
		s.askSaveGfxAs(t, nil)
	default:
		b := s.gfxSubject(t)
		if s.binSaveAsks(b) {
			return
		}
		if err := s.binWrite(b, func() error { return t.ed.SavePath("") }); err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": t.ed.Name, "Err": s.osErrText(err)})
			return
		}
		s.status = s.tr.T("status_saved")
		// A later Insert !binary finds this file; no toast on every Ctrl+S.
		s.gfxExported(t.ed.File.Path)
	}
}

// askSaveGfxAs asks where to save an asset that has no file yet; then, when
// not nil, runs once it is saved.
func (s *state) askSaveGfxAs(t *gfxTab, then func()) { s.askSaveGfxAsWith(t, then, nil) }

// askSaveGfxAsWith is askSaveGfxAs with toast actions that come before the
// usual ones once the file is written (more may be made for the new file).
func (s *state) askSaveGfxAsWith(t *gfxTab, then func(), more func(t *gfxTab, abs string) []toastAct) {
	s.ask(s.tr.T("gfx_save_as_prompt"), s.gfxStrip(t, "assets", gfxSaveExtOf(t.ed)), nil, func(text string) {
		abs, err := s.resolveOutPath(text)
		if err == nil && !gfxed.IsGraphicsFile(abs) {
			err = errors.New(s.tr.TF("gfx_unknown_type", map[string]any{"Name": filepath.Base(abs)}))
		}
		if err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
			return
		}
		if t.ed.File.Path != "" && sameFile(abs, t.ed.File.Path) {
			s.saveGfx(t)
			if then != nil && !t.ed.Modified() {
				then()
			}
			return
		}
		s.confirmReplace(abs, t.ed.File.Path, func(abs string) {
			if err := t.ed.SavePath(abs); err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
				return
			}
			t.fg.track(abs)
			s.status = s.tr.T("status_saved")
			var acts []toastAct
			if more != nil {
				acts = more(t, abs)
			}
			s.gfxWritten(abs, false, acts...)
			if then != nil {
				then()
			}
		})
	})
}

func (s *state) askExportPNG() {
	t, v := s.curGfx(), s.curView()
	if t == nil {
		return
	}
	s.ask(s.tr.T("gfx_export_prompt"), s.gfxStrip(t, "build", ".png"), nil, func(text string) {
		s.withOutPath(text, "", func(abs string) {
			if err := v.ExportPNG(abs); err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
				return
			}
			s.status = s.tr.TF("gfx_exported", map[string]any{"Name": filepath.Base(abs)})
			s.notifyWritten(abs, false)
		})
	})
}

// askD018 asks for the addresses of a character set and a screen and says
// the $D018 value that selects them.
func (s *state) askD018() {
	t := s.curGfx()
	if t == nil || t.ed.Kind != gfxed.KindCharset {
		return
	}
	s.ask(s.tr.T("gfx_d018_prompt"), "$2000 $0400", nil, func(text string) {
		fields := strings.Fields(text)
		if len(fields) != 2 {
			s.status = s.tr.T("gfx_d018_usage")
			return
		}
		var v [2]int
		for i, f := range fields {
			a, err := ide.ParseAddr(s.ctl.DebugInfo(), f)
			if err != nil {
				s.status = s.tr.TF("gfx_addr_error", map[string]any{"Err": s.errText(err)})
				return
			}
			v[i] = int(a)
		}
		r, err := tools.D018For(v[0], v[1])
		if err != nil {
			s.status = s.tr.TF("gfx_d018_error", map[string]any{"Err": s.errText(err)})
			return
		}
		s.status = s.tr.TF("gfx_d018_result", map[string]any{
			"Value": fmt.Sprintf("$%02X", r.Value), "Bank": r.Bank, "Bits": fmt.Sprintf("%%%02b", r.BankBits)})
	})
}

// ---- layout ----

// layoutGfxTab draws a graphics editor. Only the focused group's editor takes
// the keyboard focus.
func (s *state) layoutGfxTab(gtx layout.Context, tb *tab, focused bool) layout.Dimensions {
	t, v := tb.gt, tb.view()
	if focused && s.gfx.focusReq && s.gfx.ask == nil {
		s.gfx.focusReq = false
		v.Focus(gtx)
	}
	v.HJKL = s.vimHJKL()
	dims := v.Layout(gtx, s.th)
	if v.SaveRequested() {
		s.saveGfx(t)
	}
	return dims
}

// view is the editor view a graphics tab draws and takes input with.
func (t *tab) view() *gfxed.Editor {
	if t.gv != nil {
		return t.gv
	}
	return t.gt.ed
}

// curGfx is the graphics asset of the shown tab of the focused group, nil
// when that tab is not a graphics tab.
func (s *state) curGfx() *gfxTab {
	if t := s.fgroup().cur(); t != nil {
		return t.gt
	}
	return nil
}

// curView is the view of the shown graphics tab of the focused group: the
// tool, zoom and selection that belong to that group.
func (s *state) curView() *gfxed.Editor {
	if t := s.fgroup().cur(); t != nil && t.gt != nil {
		return t.view()
	}
	return nil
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
	wide    bool // a long text field beside the buttons (a path)
	// enterDefault makes Enter press the first button (a strip without text)
	enterDefault bool
	submit       func(string)
	// down, when set, takes the Down arrow of the text field.
	down    func(layout.Context)
	buttons []askButton
	focus   bool
	// promoted is when a queued question became the shown one; Enter is
	// ignored for a moment after that, so a double tap does not answer it.
	promoted time.Time
	// hint is a line of help after the field (the syntax, with an example).
	hint string
	// allowEmpty sends an empty text too (it clears a value).
	allowEmpty bool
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
	if s.askIsShownOrQueued(label, buttons) {
		return
	}
	if cur := s.gfx.ask; cur != nil && !cur.hasText && !a.hasText && len(cur.buttons) > 0 && len(a.buttons) > 0 {
		// A second question waits for the answer to the first. When the
		// queue is full the new one is refused (and said so); the shown and
		// the waiting ones stay.
		if len(s.gfx.askQueue) >= maxAskQueue {
			s.status = s.tr.T("ask_overflow_ignored")
			return
		}
		s.gfx.askQueue = append(s.gfx.askQueue, a)
		return
	}
	s.gfx.ask = a
	s.gfx.askQueue = nil
}

// askIsShownOrQueued reports whether the same chooser question is already
// shown or waiting, so pressing a command twice does not ask twice.
func (s *state) askIsShownOrQueued(label string, buttons []askButton) bool {
	if len(buttons) == 0 {
		return false
	}
	same := func(a *askStrip) bool {
		if a == nil || a.hasText || a.label != label || len(a.buttons) != len(buttons) {
			return false
		}
		// Same words on the same buttons: a different question that shares
		// a label (another file) has other button texts or none to compare.
		for i := range buttons {
			if a.buttons[i].label != buttons[i].label {
				return false
			}
		}
		return true
	}
	if same(s.gfx.ask) {
		return true
	}
	for _, q := range s.gfx.askQueue {
		if same(q) {
			return true
		}
	}
	return false
}

// askWithLabel finds the shown or a waiting chooser question by its label.
func (s *state) askWithLabel(label string) *askStrip {
	if a := s.gfx.ask; a != nil && !a.hasText && a.label == label {
		return a
	}
	for _, q := range s.gfx.askQueue {
		if !q.hasText && q.label == label {
			return q
		}
	}
	return nil
}

// askLabel is the text of a question; the shown one tells how many wait.
func (s *state) askLabel(a *askStrip) string {
	if n := len(s.gfx.askQueue); n > 0 && a == s.gfx.ask {
		return a.label + " " + s.tr.TF("ask_waiting", map[string]any{"N": n})
	}
	return a.label
}

// askEnterGuard is how long Enter and Escape are ignored after a queued question appears.
const askEnterGuard = 300 * time.Millisecond

// maxAskQueue is how many questions may wait behind the shown one.
const maxAskQueue = 4

func (s *state) closeAsk() {
	s.gfx.ask = nil
	if q := s.gfx.askQueue; len(q) > 0 {
		s.gfx.ask, s.gfx.askQueue = q[0], q[1:]
		s.gfx.ask.promoted = time.Now()
		return
	}
	s.refocus()
}

// askHintLayout lays out the hint of the ask strip over the whole width; with
// draw false it only measures.
func (s *state) askHintLayout(gtx layout.Context, hint string, draw bool) layout.Dimensions {
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-gtx.Dp(16), 0), 1<<20)}
	l := material.Label(s.th, unit.Sp(12), hint)
	l.Color = tok().TextSecondary
	if draw {
		return l.Layout(g)
	}
	m := op.Record(gtx.Ops)
	d := l.Layout(g)
	m.Stop()
	return d
}

func (s *state) layoutAsk(gtx layout.Context) layout.Dimensions {
	a := s.gfx.ask
	h := gtx.Dp(28)
	// A hint wraps on lines of its own below the field, so it is readable in
	// a narrow window too; the strip grows by the height of those lines.
	hintH := 0
	if a.hasText && a.hint != "" {
		hintH = s.askHintLayout(gtx, a.hint, false).Size.Y + gtx.Dp(6)
	}
	// A long question text must not squeeze the field: it wraps on lines of
	// its own above the field.
	labelH := 0
	textStack := a.hasText && s.askTextStacked(gtx, a)
	if textStack {
		labelH = s.askHintLayout(gtx, s.askLabel(a), false).Size.Y + gtx.Dp(6)
	}
	h += labelH
	fieldH := h
	h += hintH
	stacked, btnPos, h := s.askButtonsLayout(gtx, a, h)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, tok().Chrome, clip.Rect{Max: size}.Op())

	// Escape closes the strip, Enter sends the text.
	for {
		ev, ok := gtx.Event(key.Filter{Focus: askKeyTag, Name: key.NameEscape}, key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			// Like Enter, Escape is ignored for a moment on a question that
			// just came from the queue, so a double tap does not cancel two.
			if !a.promoted.IsZero() && time.Since(a.promoted) < askEnterGuard {
				continue
			}
			s.closeAsk()
			return layout.Dimensions{Size: size}
		}
	}
	if a.enterDefault && !a.hasText && len(a.buttons) > 0 {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: askKeyTag, Name: key.NameReturn}, key.Filter{Focus: askKeyTag, Name: key.NameEnter})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				if !a.promoted.IsZero() && time.Since(a.promoted) < askEnterGuard {
					continue
				}
				act := a.buttons[0].act
				s.closeAsk()
				act()
				return layout.Dimensions{Size: size}
			}
		}
	}
	if a.hasText && a.down != nil {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: &a.ed, Name: key.NameDownArrow})
			if !ok {
				break
			}
			if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
				a.down(gtx)
			}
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
				if (text != "" || a.allowEmpty) && a.submit != nil {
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
		l.Color, l.MaxLines = tok().TextSecondary, 1
		g := gtx
		g.Constraints.Min = image.Point{}
		d := l.Layout(g)
		st.Pop()
		return x + d.Size.X + gtx.Dp(8)
	}
	if stacked || textStack {
		st := op.Offset(image.Pt(gtx.Dp(8), gtx.Dp(6))).Push(gtx.Ops)
		s.askHintLayout(gtx, s.askLabel(a), true)
		st.Pop()
	} else {
		x = lbl(s.askLabel(a), x)
	}
	if a.hasText {
		width := 420
		if len(a.buttons) > 0 && !a.wide {
			width = 150
		}
		r := image.Rect(x, gtx.Dp(3)+labelH, min(x+gtx.Dp(unit.Dp(width)), size.X-gtx.Dp(8)), fieldH-gtx.Dp(3))
		paint.FillShape(gtx.Ops, tok().Base, clip.Rect(r).Op())
		m := material.Editor(s.th, &a.ed, "")
		m.TextSize = unit.Sp(13)
		m.Color = tok().Text
		kit.LineEditor(gtx, s.th, m, r, gtx.Dp(4))
		if hintH > 0 {
			st := op.Offset(image.Pt(gtx.Dp(8), fieldH-gtx.Dp(4))).Push(gtx.Ops)
			s.askHintLayout(gtx, a.hint, true)
			st.Pop()
		}
		if len(a.buttons) == 0 {
			return layout.Dimensions{Size: size}
		}
		x = r.Max.X + gtx.Dp(8)
	}
	for i, b := range a.buttons {
		w := s.askBtnW(gtx, b)
		r := image.Rect(x, gtx.Dp(3), x+w, gtx.Dp(25))
		if btnPos != nil {
			r = image.Rect(btnPos[i].X, btnPos[i].Y+gtx.Dp(3), btnPos[i].X+w, btnPos[i].Y+gtx.Dp(25))
		} else if hintH > 0 {
			r.Max.Y = h - gtx.Dp(3)
		}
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
		btnSem(b.label).add(gtx.Ops)
		event.Op(gtx.Ops, hit)
		cl.Pop()
		st.Pop()
		paint.FillShape(gtx.Ops, tok().AccentFill, clip.Rect(r).Op())
		st = op.Offset(r.Min.Add(image.Pt(gtx.Dp(6), gtx.Dp(3)))).Push(gtx.Ops)
		l := material.Label(s.th, unit.Sp(12), b.label)
		l.Color, l.MaxLines = tok().Text, 1
		g := gtx
		g.Constraints.Min = image.Point{}
		l.Layout(g)
		st.Pop()
		x = r.Max.X + gtx.Dp(4)
	}
	return layout.Dimensions{Size: size}
}

// askButtonsLayout places the buttons of a question without a text field. They
// share a row with the label when all fit. Otherwise the label wraps over the
// full width and the buttons go on rows below, so they never leave the strip.
// It returns whether the strip is stacked, the button positions and the new
// strip height.
func (s *state) askButtonsLayout(gtx layout.Context, a *askStrip, h int) (bool, []image.Point, int) {
	if len(a.buttons) == 0 || (a.hasText && a.wide) {
		return false, nil, h
	}
	if a.hasText {
		// Label, short field and buttons in one row when they fit; else the
		// buttons wrap onto rows below the field and its hint.
		total := gtx.Dp(8) + s.askLabelW(gtx, a) + gtx.Dp(150) + gtx.Dp(8)
		for _, b := range a.buttons {
			total += s.askBtnW(gtx, b) + gtx.Dp(4)
		}
		if total <= gtx.Constraints.Max.X && !s.askTextStacked(gtx, a) {
			return false, nil, h
		}
		var pos []image.Point
		x, y := gtx.Dp(8), h
		for _, b := range a.buttons {
			w := s.askBtnW(gtx, b)
			if x+w > gtx.Constraints.Max.X-gtx.Dp(8) && x > gtx.Dp(8) {
				x, y = gtx.Dp(8), y+gtx.Dp(28)
			}
			pos = append(pos, image.Pt(x, y))
			x += w + gtx.Dp(4)
		}
		return false, pos, y + gtx.Dp(28)
	}
	total := gtx.Dp(8)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	l := material.Label(s.th, unit.Sp(12), s.askLabel(a))
	l.MaxLines = 1
	total += l.Layout(g).Size.X + gtx.Dp(8)
	m.Stop()
	for _, b := range a.buttons {
		total += s.askBtnW(gtx, b) + gtx.Dp(4)
	}
	if total <= gtx.Constraints.Max.X {
		return false, nil, h
	}
	var pos []image.Point
	x, y := gtx.Dp(8), s.askHintLayout(gtx, s.askLabel(a), false).Size.Y+gtx.Dp(6)
	for _, b := range a.buttons {
		w := s.askBtnW(gtx, b)
		if x+w > gtx.Constraints.Max.X-gtx.Dp(8) && x > gtx.Dp(8) {
			x, y = gtx.Dp(8), y+gtx.Dp(28)
		}
		pos = append(pos, image.Pt(x, y))
		x += w + gtx.Dp(4)
	}
	return true, pos, y + gtx.Dp(28)
}

// askMinFieldDp is the least width of the text field of a question.
const askMinFieldDp = 120

// askTextStacked reports whether the label of a text question is too long to
// leave the field its least width on the same row; the label then wraps above
// the field.
func (s *state) askTextStacked(gtx layout.Context, a *askStrip) bool {
	return gtx.Dp(8)+s.askLabelW(gtx, a)+gtx.Dp(8)+gtx.Dp(askMinFieldDp)+gtx.Dp(8) > gtx.Constraints.Max.X
}

// askLabelW is the width of the question text on one line.
func (s *state) askLabelW(gtx layout.Context, a *askStrip) int {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	l := material.Label(s.th, unit.Sp(12), s.askLabel(a))
	l.MaxLines = 1
	w := l.Layout(g).Size.X
	m.Stop()
	return w
}

// askBtnW is the width of an ask strip button.
func (s *state) askBtnW(gtx layout.Context, b askButton) int {
	return gtx.Dp(unit.Dp(len([]rune(b.label))*7 + 18))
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

// tilesCharsLabel is the label of the character images in the include file of
// the [[tiles]] entry of the .ctm file abs, or "".
func (s *state) tilesCharsLabel(abs string) string {
	p := s.ws.Project
	if p == nil || abs == "" {
		return ""
	}
	rel, ok := p.Rel(abs)
	if !ok {
		return ""
	}
	e, ok := p.TilesByFile(rel)
	if !ok || e.Include == "" {
		return ""
	}
	return tilegen.Prefix(e.Out) + "_chars"
}
