package ui

import (
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/gfx"
	"pagezero/internal/ide"
	"pagezero/internal/music"
	"pagezero/internal/ui/gfxed"
)

// New Graphics: one strip makes an empty sprite set, character set, bitmap or
// text screen as a file of the project and opens it in its editor. The text
// is the path without an extension (assets/new); the button picks the kind and
// so the extension and the sizes.

// gfxNewKind describes what a button of the strip makes.
type gfxNewKind struct {
	label  string // the translated button text
	ext    string
	choice string // message ID of the remembered answer for a raw .bin, or ""
	model  func() any
}

func (s *state) gfxNewKinds() []gfxNewKind {
	return []gfxNewKind{
		{s.tr.T("gfx_new_sprites"), ".spd", "", func() any { return gfx.NewSpriteSet(8) }},
		{s.tr.T("gfx_new_sprite"), ".spd", "", func() any { return gfx.NewSpriteSet(1) }},
		{s.tr.T("gfx_new_charset"), ".64c", "", func() any { return gfx.NewCharset(false) }},
		{s.tr.T("gfx_new_charset_mc"), ".bin", "gfx_choice_charset_mc", func() any { return gfx.NewCharset(true) }},
		{s.tr.T("gfx_new_bitmap"), ".art", "", func() any { return gfx.NewBitmap(false) }},
		{s.tr.T("gfx_new_bitmap_mc"), ".koa", "", func() any { return gfx.NewBitmap(true) }},
		{s.tr.T("gfx_new_screen"), ".bin", "gfx_choice_screen", func() any { return gfx.NewTextScreen(gfx.TextStandard) }},
	}
}

// askNewGfx asks for the name and the kind.
func (s *state) askNewGfx() {
	if s.gfxRefused() {
		return
	}
	if s.ws.Project == nil {
		s.status = s.tr.T("gfx_new_noproject")
		return
	}
	var a *askStrip
	text := func() string { return strings.TrimSpace(a.ed.Text()) }
	var btns []askButton
	for _, k := range s.gfxNewKinds() {
		k := k
		btns = append(btns, askButton{label: k.label, act: func() { s.newGfx(text(), k) }})
	}
	s.ask(s.tr.T("gfx_new_prompt"), "assets/new", btns, func(t string) { s.newGfx(strings.TrimSpace(t), s.gfxNewKinds()[0]) })
	a = s.gfx.ask
}

// newGfx writes an empty asset of the kind under the name and opens it. A
// name that is taken gets a number; nothing is overwritten.
func (s *state) newGfx(name string, k gfxNewKind) {
	if s.ws.Project == nil {
		s.status = s.tr.T("gfx_new_noproject")
		return
	}
	if name == "" {
		s.status = s.tr.T("gfx_new_usage")
		return
	}
	if strings.EqualFold(filepath.Ext(name), k.ext) {
		name = name[:len(name)-len(k.ext)]
	}
	var abs string
	for n := 1; n < 1000; n++ {
		cand := name + k.ext
		if n > 1 {
			cand = name + "-" + itoa(n) + k.ext
		}
		p, err := s.resolveUserPath(cand)
		if err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": cand, "Err": err})
			return
		}
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			abs = p
			break
		}
	}
	if abs == "" {
		s.status = s.tr.T("gfx_new_usage")
		return
	}
	ed, err := gfxed.NewEditor(s.tr, k.model())
	if err == nil {
		err = os.MkdirAll(filepath.Dir(abs), 0o755)
	}
	if err == nil {
		err = ed.SavePath(abs)
	}
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(abs), "Err": err})
		return
	}
	if k.choice != "" {
		s.rememberGfxKind(abs, k.choice)
	}
	s.addGfx(ed)
	s.status = s.tr.TF("gfx_new_made", map[string]any{"Name": s.gfxDisplayPath(abs)})
}

// gfxDisplayPath is the project-relative path of a file, or its name.
func (s *state) gfxDisplayPath(abs string) string {
	if p := s.ws.Project; p != nil {
		if rel, ok := p.Rel(abs); ok {
			return rel
		}
	}
	return filepath.Base(abs)
}

// ---- after an export ----

// gfxExported remembers the file the last export wrote, for Insert !binary.
func (s *state) gfxExported(abs string) { s.gfx.lastExport = abs }

// gfxRunAction is the toast action that runs an exported program in VICE; ok
// is false when the project cannot (no project, or not a C64).
func (s *state) gfxRunAction(prg string) (toastAct, bool) {
	p := s.ws.Project
	if p == nil || s.ws.Implicit || !p.IsC64() {
		return toastAct{}, false
	}
	return toastAct{label: s.tr.T("gfx_act_run"), primary: true, act: func() { s.runProgram(prg) }}, true
}

// gfxBinaryAction is the toast action that inserts the !binary line.
func (s *state) gfxBinaryAction(path string) (toastAct, bool) {
	if s.ws.Project == nil {
		return toastAct{}, false
	}
	return toastAct{label: s.tr.T("gfx_act_binary"), act: func() { s.gfx.lastExport = path; s.gfxInsertBinary() }}, true
}

// runProgram starts a finished PRG in the emulator.
func (s *state) runProgram(prg string) { s.runProgramEntry(prg, 0) }

// runProgramEntry is runProgram for a disk image with the number of the file
// to start (VICE counts from 1; 0 starts the first file).
func (s *state) runProgramEntry(prg string, entry uint16) {
	p := s.ws.Project
	if p == nil {
		return
	}
	if !s.wsLoaded {
		s.status = s.tr.T("status_loading_project")
		return
	}
	if err := s.ctl.Start(ide.Job{Project: p, Target: s.buildTarget(), Program: prg, ProgramEntry: entry}); err != nil {
		if err == ide.ErrBusy {
			s.status = s.tr.T("status_build_busy")
		} else {
			s.status = s.tr.TF("status_build_error", map[string]any{"Err": s.compilerErrText(err)})
		}
		return
	}
	s.poll()
}

// gfxInsertBinary writes the line that includes the last exported file at the
// caret of the shown source, for the assembler that builds it.
func (s *state) gfxInsertBinary() {
	abs := s.gfx.lastExport
	switch {
	case abs == "":
		s.status = s.tr.T("gfx_bin_none")
		return
	case s.ws.Project == nil || s.cur == nil || s.cur.doc.Path == "":
		s.status = s.tr.T("music_no_doc")
		return
	}
	rel, inside := s.ws.Project.Rel(abs)
	if !inside {
		s.status = s.tr.T("gfx_bin_outside")
		return
	}
	d, ok := s.musicDialect()
	if !ok {
		s.status = s.tr.T("gfx_bin_no_dialect")
		return
	}
	rel = music.RelPath(s.relPath(s.cur), filepath.ToSlash(rel))
	line := ""
	if music.SafeRel(rel) {
		line = music.BinaryLine(d, rel)
	}
	if line == "" {
		s.status = s.tr.T("gfx_bin_no_dialect")
		return
	}
	if s.doc.Buf.EOL().String() == "CRLF" {
		line = strings.ReplaceAll(line, "\n", "\r\n")
	}
	s.ed.InsertText(line)
	s.focus = true
	s.status = s.tr.TF("gfx_bin_inserted", map[string]any{"Line": strings.TrimSpace(line)})
}
