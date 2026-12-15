package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/gfx"
	"pagezero/internal/ide"
	"pagezero/internal/tools"
	"pagezero/internal/ui/gfxed"
)

// The sprite tools: the pointer table and its set-up code, an animation
// frame table, and a multiplexer skeleton. They are tool dialogs (see
// tooldlg.go): fields, a preview and Insert / Copy. The generators are in
// package tools; the pointer values come from the sprite editor that was
// shown when the dialog was opened.

// spriteEd is the sprite editor shown now, nil when another tab is.
func (s *state) spriteEd() *gfxed.Editor {
	t := s.curGfx()
	if t == nil || t.ed.Kind != gfxed.KindSprites {
		return nil
	}
	return t.ed
}

// spriteToolFields fills in the dialog of a sprite tool; false when the tool
// cannot open (its status line says why).
func (s *state) spriteToolFields(td *toolDlg) bool {
	switch td.kind {
	case "sprptr", "anim":
		ed := s.spriteEd()
		if ed == nil {
			s.status = s.tr.T("gfx_pointers_not_sprites")
			return false
		}
		td.ed = ed
	}
	switch td.kind {
	case "sprptr":
		td.title = s.tr.T("cmd_gfx_exportPointers")
		td.fields = []*tdField{
			s.textField(s.tr.T("ptr_addr"), "$2000"),
			s.choiceField(s.tr.T("ptr_mode"), 0, s.tr.T("ptr_mode_table"), s.tr.T("ptr_mode_store"), s.tr.T("ptr_mode_loop")),
			s.textField(s.tr.T("ptr_screen"), "$0400"),
			s.choiceField(s.tr.T("ptr_first"), 0, "0", "1", "2", "3", "4", "5", "6", "7"),
			s.textField(s.tr.T("tool_name"), "sprite_ptr"),
			s.textField(s.tr.T("ptr_file"), ""),
			s.syntaxField(),
		}
		td.compute = s.computeSpritePointers
		td.insert = s.insertSpritePointers
	case "anim":
		td.title = s.tr.T("cmd_tools_animTable")
		anims := td.ed.Animations()
		names := make([]string, 0, len(anims))
		for i, a := range anims {
			n := a.Name
			if n == "" {
				n = fmt.Sprintf("%s %d", s.tr.T("gfx_anim"), i+1)
			}
			names = append(names, n)
		}
		if len(names) == 0 {
			names = []string{s.tr.T("anim_none")}
		}
		td.fields = []*tdField{
			s.choiceField(s.tr.T("anim_which"), min(td.ed.CurrentAnimation(), len(names)-1), names...),
			s.textField(s.tr.T("ptr_addr"), "$2000"),
			s.textField(s.tr.T("anim_delay"), "0"),
			s.choiceField(s.tr.T("anim_loop"), 0, s.tr.T("anim_loop_on"), s.tr.T("anim_loop_off")),
			s.textField(s.tr.T("tool_name"), "anim"),
			s.syntaxField(),
		}
		td.compute = s.computeAnimTable
	case "mux":
		td.title = s.tr.T("cmd_tools_mux")
		count := "16"
		if ed := s.spriteEd(); ed != nil {
			if n := len(ed.MuxPlacements()); n >= 9 && n <= 64 {
				count = fmt.Sprint(n)
			}
		}
		td.fields = []*tdField{
			s.textField(s.tr.T("mux_count"), count),
			s.textField(s.tr.T("ptr_screen"), "$0400"),
			s.textField(s.tr.T("mux_file"), ""),
			s.syntaxField(),
		}
		td.compute = s.computeMux
		td.insert = s.insertMux
	}
	return true
}

// spriteAddr reads the address field of a sprite tool.
func (s *state) spriteAddr(f *tdField) (int, error) {
	a, err := ide.ParseAddr(s.ctl.DebugInfo(), f.value())
	if err != nil {
		return 0, errors.New(s.tr.TF("gfx_addr_error", map[string]any{"Err": s.errText(err)}))
	}
	return int(a), nil
}

// spriteFail shows an error of a sprite tool in the dialog; a constraint of
// the sprite editor is said in its own words.
func (s *state) spriteFail(td *toolDlg, err error) {
	var ce *gfx.ConstraintError
	if errors.As(err, &ce) && td.ed != nil {
		td.note = s.tr.TF("gfx_refused", map[string]any{"Why": td.ed.RuleText(ce)})
	} else {
		td.note = s.tr.TF("tool_error", map[string]any{"Err": s.osErrText(err)})
	}
	td.err = true
}

func (s *state) setSpriteOut(td *toolDlg, txt string) {
	td.text = txt
	td.out = strings.Split(strings.TrimRight(txt, "\n"), "\n")
}

func (s *state) computeSpritePointers(td *toolDlg) {
	f := td.fields
	td.out, td.text, td.note, td.err = nil, "", "", false
	addr, err := s.spriteAddr(f[0])
	if err != nil {
		s.spriteFail(td, err)
		return
	}
	scr, err := s.spriteAddr(f[2])
	if err != nil {
		s.spriteFail(td, err)
		return
	}
	ptr, err := td.ed.PointerBytes(addr)
	if err != nil {
		s.spriteFail(td, err)
		return
	}
	txt, err := tools.SpritePointers(tools.SpritePointerSpec{Dialect: td.dialect(s, f[6]), Name: f[4].value(),
		Pointers: ptr, Mode: tools.PointerMode(f[1].idx), Screen: scr, First: f[3].idx})
	if err != nil {
		s.spriteFail(td, err)
		return
	}
	s.setSpriteOut(td, txt)
	td.note = s.tr.TF("ptr_count", map[string]any{"N": len(ptr)})
	if len(ptr) > tools.MaxHardwareSprites-f[3].idx && f[1].idx != 0 {
		td.note = s.tr.TF("ptr_more_than_eight", map[string]any{"N": len(ptr), "Max": tools.MaxHardwareSprites - f[3].idx})
	}
}

// insertSpritePointers puts the code at the caret and, when a file is named,
// writes the table there too (the file type picks the form, as it always did).
// The code goes in first: when the caret refuses it, no file is written. A
// file that exists is never replaced; the table goes to a free numbered name
// (name-2) instead and the status names it.
func (s *state) insertSpritePointers(txt string) bool {
	td := s.td
	name := td.fields[5].value()
	if name == "" {
		return s.insertAtCaret(txt)
	}
	addr, err := s.spriteAddr(td.fields[0])
	var abs string
	if err == nil {
		abs, err = s.resolveOutPath(name)
	}
	if err == nil {
		if _, serr := os.Lstat(abs); serr == nil {
			if abs = freeName(abs); abs == "" {
				err = errors.New(s.tr.T("mux_file_exists"))
			}
		}
	}
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": name, "Err": s.osErrText(err)})
		return false
	}
	if !s.insertAtCaret(txt) {
		return false
	}
	if err := td.ed.ExportPointers(addr, abs); err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": name, "Err": s.osErrText(err)})
		return true
	}
	s.status = s.tr.TF("gfx_exported", map[string]any{"Name": filepath.Base(abs)})
	s.gfxWritten(abs, false)
	return true
}

func (s *state) computeAnimTable(td *toolDlg) {
	f := td.fields
	td.out, td.text, td.note, td.err = nil, "", "", false
	anims := td.ed.Animations()
	if len(anims) == 0 {
		td.note, td.err = s.tr.T("anim_no_animation"), true
		return
	}
	i := min(f[0].idx, len(anims)-1)
	addr, err := s.spriteAddr(f[1])
	if err != nil {
		s.spriteFail(td, err)
		return
	}
	delay, ok := f[2].intval(0)
	if !ok {
		td.note, td.err = s.tr.T("tool_bad_number"), true
		return
	}
	if delay == 0 {
		delay = max(anims[i].Speed, 1)
	}
	ptr, err := td.ed.AnimationPointers(i, addr)
	if err != nil {
		s.spriteFail(td, err)
		return
	}
	name := f[4].value()
	if name == "" {
		name = anims[i].Name
	}
	txt, err := tools.AnimTable(tools.AnimSpec{Dialect: td.dialect(s, f[5]), Name: name, Frames: ptr, Delay: delay, Loop: f[3].idx == 0})
	if err != nil {
		s.spriteFail(td, err)
		return
	}
	s.setSpriteOut(td, txt)
	td.note = s.tr.TF("anim_count", map[string]any{"N": len(ptr), "Delay": delay})
}

func (s *state) computeMux(td *toolDlg) {
	f := td.fields
	td.out, td.text, td.note, td.err = nil, "", "", false
	n, ok := f[0].intval(0)
	if !ok {
		td.note, td.err = s.tr.T("tool_bad_number"), true
		return
	}
	scr, err := s.spriteAddr(f[1])
	if err != nil {
		s.spriteFail(td, err)
		return
	}
	txt, err := tools.MuxSkeleton(tools.MuxSpec{Dialect: td.dialect(s, f[3]), Count: n, Screen: scr})
	if err != nil {
		if errors.Is(err, tools.ErrNeedsAsm) {
			td.note, td.err = s.tr.T("mux_asm_only"), true
		} else {
			s.spriteFail(td, err)
		}
		return
	}
	s.setSpriteOut(td, txt)
	td.note = s.tr.T("mux_note")
}

// insertMux writes the skeleton into a new file when one is named (it must
// not exist), else at the caret.
func (s *state) insertMux(txt string) bool {
	name := s.td.fields[2].value()
	if name == "" {
		return s.insertAtCaret(txt)
	}
	abs, err := s.resolveOutPath(name)
	if err == nil {
		// Exclusive create: no stat-then-write race, never replaces a file.
		if err = writeExcl(abs, []byte(txt)); errors.Is(err, os.ErrExist) {
			err = errors.New(s.tr.T("mux_file_exists"))
		}
	}
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": name, "Err": s.osErrText(err)})
		return false
	}
	s.status = s.tr.TF("gfx_exported", map[string]any{"Name": filepath.Base(abs)})
	s.notifyWritten(abs, true)
	s.openPath(abs)
	return true
}
