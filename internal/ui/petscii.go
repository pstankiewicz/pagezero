package ui

import (
	"image"
	"pagezero/internal/ui/kit"
	"runtime"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"pagezero/internal/c64/pettext"
	"pagezero/internal/editor/view"
	"pagezero/internal/format"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// The built-in pixel font, PETSCII in strings, the C64 keyboard, the PETSCII
// picker and Format Document. The look of every editor follows the window's
// settings and the language of its file.

// editorLook is the state of the settings that change how editors draw text.
type editorLook struct {
	pixelFont     bool   // [editor] pixel_font
	wordWrap      string // [editor] word_wrap
	petsciiGlyphs bool   // [editor] petscii_glyphs
	petsciiLower  bool   // [editor] petscii_charset is not "upper"
	petsciiKeys   bool   // the C64 keyboard mode (a session setting)
	autoNumber    bool   // [editor] auto_number
	autoStep      int    // [editor] auto_number_step
	format        settings.Format
	pick          petPicker
}

// petsciiLang says how the strings of a document carry PETSCII.
func (s *state) petsciiLang(od *openDoc) (pettext.Mode, string) {
	switch od.doc.Lang.ID {
	case "basic", "sbasic":
		return pettext.Basic, ""
	case "asm":
		d := strings.ToLower(s.assemblerOf(od))
		if d == "auto" {
			d = ""
		}
		return pettext.Asm, d
	}
	return pettext.None, ""
}

// styleEditor applies the window's text settings to one view of a document.
func (s *state) styleEditor(e *view.Editor, od *openDoc) {
	e.Style = tok().Editor
	e.SetPixelFont(s.look.pixelFont)
	lang, dialect := s.petsciiLang(od)
	show := s.look.petsciiGlyphs && (lang == pettext.Basic || dialect == "64tass")
	e.SetPetscii(lang, dialect, show, s.look.petsciiLower)
	e.SetPetsciiKeys(s.look.petsciiKeys)
	e.VimFormat = s.vimFormat(od)
	e.SetAutoNumber(s.look.autoNumber, s.look.autoStep)
}

// restyleEditors applies the settings to every open view.
func (s *state) restyleEditors() {
	for _, od := range s.docs {
		s.styleEditor(od.ed, od)
	}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.ed != nil && t.od != nil {
				s.styleEditor(t.ed, t.od)
			}
		}
	}
}

func (s *state) loadLook(set settings.Settings) {
	s.look.pixelFont = set.Editor.PixelFont
	s.look.petsciiGlyphs = set.Editor.PetsciiGlyphs
	s.look.petsciiLower = !strings.EqualFold(set.Editor.PetsciiCharset, "upper")
	s.look.format = set.Format
	s.look.wordWrap = set.Editor.WordWrap
	s.look.autoNumber = set.Editor.AutoNumber
	s.look.autoStep = set.Editor.AutoStep()
}

// setAutoNumber turns the automatic BASIC line numbers on or off in every
// view; save writes the choice to the settings file.
func (s *state) setAutoNumber(on, save bool) {
	s.look.autoNumber = on
	s.restyleEditors()
	if save && s.cfg != nil {
		path := s.cfg.SettingsPath()
		s.saveSetting(func(x *settings.Settings) { x.Editor.AutoNumber = on }, func() error { return settings.SetEditorAutoNumber(path, on) },
			func() { s.setAutoNumber(!on, false) }, nil)
	}
	if on {
		s.status = s.tr.T("status_autonumber_on")
	} else {
		s.status = s.tr.T("status_autonumber_off")
	}
}

func (s *state) setPixelFont(on, save bool) {
	s.look.pixelFont = on
	s.restyleEditors()
	if save && s.cfg != nil {
		path := s.cfg.SettingsPath()
		s.saveSetting(func(x *settings.Settings) { x.Editor.PixelFont = on }, func() error { return settings.SetEditorPixelFont(path, on) },
			func() { s.setPixelFont(!on, false) }, nil)
	}
}

func (s *state) setPetsciiGlyphs(on, save bool) {
	s.look.petsciiGlyphs = on
	s.restyleEditors()
	if save && s.cfg != nil {
		path := s.cfg.SettingsPath()
		s.saveSetting(func(x *settings.Settings) { x.Editor.PetsciiGlyphs = on }, func() error { return settings.SetEditorPetsciiGlyphs(path, on) },
			func() { s.setPetsciiGlyphs(!on, false) }, nil)
	}
}

func (s *state) registerLookCommands() {
	d := &s.disp
	d.On(ide.CmdEditAutoNumber, func() { s.setAutoNumber(!s.look.autoNumber, true) })
	d.On(ide.CmdViewPixelFont, func() { s.setPixelFont(!s.look.pixelFont, true) })
	d.On(ide.CmdViewPetsciiGlyphs, func() { s.setPetsciiGlyphs(!s.look.petsciiGlyphs, true) })
	d.On(ide.CmdEditPetsciiKeys, func() {
		s.look.petsciiKeys = !s.look.petsciiKeys
		s.restyleEditors()
		if s.look.petsciiKeys {
			s.status = s.tr.T(petsciiKeysOnKey(runtime.GOOS))
		} else {
			s.status = s.tr.T("petscii_keys_off")
		}
	})
	d.On(ide.CmdEditPetsciiPicker, func() {
		if t := s.fgroup().cur(); t != nil && t.od != nil {
			if lang, _ := s.petsciiLang(t.od); lang != pettext.None {
				s.look.pick = petPicker{open: true, focus: true, sel: -1}
				return
			}
		}
		s.status = s.tr.T("petscii_no_language")
	})
	d.On(ide.CmdEditFormat, s.formatDocument)
	d.On(ide.CmdEditVim, func() { s.setVim(!s.vim.on, true) })
}

// petsciiCmdEnabled is cmdEnabled for the PETSCII commands.
func (s *state) petsciiCmdEnabled(c ide.Command) (enabled, known bool) {
	t := s.fgroup().cur()
	code := t != nil && t.od != nil
	switch c {
	case ide.CmdEditPetsciiKeys, ide.CmdEditPetsciiPicker:
		if !code {
			return false, true
		}
		lang, _ := s.petsciiLang(t.od)
		return lang != pettext.None, true
	case ide.CmdEditFormat:
		return code && formatKind(t.od.doc.Lang.ID) != "", true
	case ide.CmdViewPixelFont, ide.CmdViewPetsciiGlyphs:
		return true, true
	}
	return false, false
}

func formatKind(lang string) string {
	switch lang {
	case "asm", "basic", "sbasic":
		return lang
	}
	return ""
}

// formatDocument runs the formatter of the shown file's language.
func (s *state) formatDocument() {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	od := t.od
	src := od.doc.Buf.Bytes()
	var out []byte
	f := s.look.format
	switch formatKind(od.doc.Lang.ID) {
	case "asm":
		o := format.AsmOptions{Mnemonic: f.AsmMnemonic, Operand: f.AsmOperand, Comment: f.AsmComment}
		o.Dialect = strings.ToLower(s.assemblerOf(od))
		if o.Dialect == "auto" {
			o.Dialect = ""
		}
		out = format.Asm(src, o)
	case "sbasic":
		out = format.SBasic(src, format.BasicOptions{Indent: f.BasicIndent, KeywordCase: f.BasicKeywordCase})
	case "basic":
		out = format.Basic(src)
	default:
		s.status = s.tr.T("format_unsupported")
		return
	}
	if t.ed.SetText(out) {
		s.status = s.tr.T("format_done")
	} else {
		s.status = s.tr.T("format_nothing")
	}
	s.focus = true
}

// The picker: a grid of every PETSCII code drawn as the C64 shows it. A click
// types the code at the caret of the shown editor in the form the file's
// language reads.

type petPicker struct {
	open  bool
	focus bool
	sel   int
	scrim hit
	grid  hit
	tag   hit
}

const (
	petCols   = 16
	petCellDp = 28
	petUnit   = 2
)

func (s *state) layoutPetPicker(gtx layout.Context) {
	p := &s.look.pick
	if !p.open {
		return
	}
	win := gtx.Constraints.Max
	for _, pe := range area(gtx, &p.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault) {
		if pe.Kind == pointer.Press {
			p.open = false
			s.refocus()
			return
		}
	}
	// Esc reaches the picker as the editor's EscapeEvent (see tabsview.go):
	// the editor keeps the keyboard focus, so typing and the C64 keys still
	// work while the picker is open.
	entries := pettext.Entries(s.look.petsciiLower)
	cell := gtx.Dp(petCellDp)
	rows := (len(entries) + petCols - 1) / petCols
	head := gtx.Dp(30)
	box := image.Rect(0, 0, petCols*cell, head+rows*cell)
	box = box.Add(image.Pt((win.X-box.Dx())/2, gtx.Dp(40)))
	kit.Card(gtx.Ops, gtx, box) // rounded, like every floating card
	gridR := image.Rect(box.Min.X, box.Min.Y+head, box.Max.X, box.Max.Y)
	for _, pe := range areaS(gtx, &p.grid, gridR, pointer.Press|pointer.Move, pointer.CursorPointer, panelSem(s.cmdTitle(ide.CmdEditPetsciiPicker), s.tr.T("a11y_dialog"))) {
		i := int(pe.Position.Y)/cell*petCols + int(pe.Position.X)/cell
		if pe.Position.X < 0 || pe.Position.Y < 0 || i >= len(entries) {
			continue
		}
		switch pe.Kind {
		case pointer.Move:
			p.sel = i
		case pointer.Press:
			if t := s.fgroup().cur(); t != nil && t.od != nil {
				if !t.ed.InsertPetscii(entries[i].Code) {
					s.status = s.tr.T("petscii_cannot_insert")
				}
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	title := s.tr.T("petscii_picker_title")
	if p.sel >= 0 && p.sel < len(entries) {
		title = entries[p.sel].Name
	}
	s.drawText(gtx, image.Pt(box.Min.X+gtx.Dp(8), box.Min.Y+gtx.Dp(6)), title, unit.Sp(13), tok().Text, 0)
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: tok().Text}.Add(gtx.Ops)
	mat := m.Stop()
	u := max(gtx.Dp(petUnit), 1)
	pix := u * 8
	for i, e := range entries {
		x := gridR.Min.X + (i%petCols)*cell
		y := gridR.Min.Y + (i/petCols)*cell
		if i == p.sel {
			fill(gtx, image.Rect(x, y, x+cell, y+cell), tok().Selection)
		}
		view.DrawCell(gtx, e.R, u, x+(cell-pix)/2, y+(cell-pix)/2, mat)
	}
}

// petsciiForward gives the focused editor the keys of the C64 keyboard mode
// that a shortcut of the window would take: Ctrl+1..4 are the editor groups
// on Windows and Linux, Alt+Shift+F is Format, and so on. The editor's own
// key table (pettext.KeyCode) decides which keys the mode uses; the mode wins
// where it applies (a BASIC or assembler file with the mode on).
func (s *state) petsciiForward(gtx layout.Context, ke key.Event) bool {
	if !s.look.petsciiKeys || len(ke.Name) != 1 {
		return false
	}
	t := s.fgroup().cur()
	if t == nil || t.ed == nil || !gtx.Focused(t.ed) {
		return false
	}
	return t.ed.PetsciiKey(ke)
}

// petsciiKeysOnKey is the message that names the keys of the C64 keyboard: on
// macOS the Alt key is Option.
func petsciiKeysOnKey(goos string) string {
	if goos == "darwin" {
		return "petscii_keys_on_mac"
	}
	return "petscii_keys_on"
}
