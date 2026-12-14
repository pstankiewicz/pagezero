package ui

import (
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/gfx"
	"pagezero/internal/ide"
	"pagezero/internal/music"
	"pagezero/internal/project"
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
		cand := numbered(name, k.ext, n)
		p, err := s.resolveUserPath(cand)
		if err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": cand, "Err": s.osErrText(err)})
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
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(abs), "Err": s.osErrText(err)})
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

// gfxWritten is what every export and Save of an asset does at the end: it
// remembers the file for Insert !binary and shows the toast with that action
// (after extra, which come first). A PNG is the exception: it is not code
// data and calls notifyWritten itself.
func (s *state) gfxWritten(abs string, text bool, extra ...toastAct) {
	s.gfxExported(abs)
	acts := extra
	if a, ok := s.gfxBinaryAction(abs); ok {
		acts = append(acts, a)
	}
	s.notifyWrittenWith(abs, text, acts)
}

// gfxStem is the file name stem the strips offer for an asset: the name of
// its file, else its tab title when that is a plain word, else "new".
func gfxStem(t *gfxTab) string {
	name := t.ed.Name
	if p := t.ed.File.Path; p != "" {
		name = filepath.Base(p)
	}
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "new"
	}
	return b.String()
}

// gfxStrip is the text a strip starts with for a file of the asset: dir (assets
// for the sources of a project, build for what is made from them), the stem
// and the extension. Without a project there is no folder to name.
func (s *state) gfxStrip(t *gfxTab, dir, ext string) string {
	if s.ws.Project == nil || dir == "" {
		return gfxStem(t) + ext
	}
	return dir + "/" + gfxStem(t) + ext
}

// gfxSaveExt is the extension of the file a new asset of the kind is saved as.
func gfxSaveExt(k gfxed.Kind) string {
	switch k {
	case gfxed.KindSprites:
		return ".spd"
	case gfxed.KindCharset:
		return ".64c"
	case gfxed.KindBitmap:
		return ".koa"
	case gfxed.KindTiles:
		return ".ctm"
	}
	return ".bin"
}

// gfxSaveExtOf is gfxSaveExt for an open asset: a hires bitmap is an Art
// Studio file, a multicolour one a Koala file.
func gfxSaveExtOf(ed *gfxed.Editor) string {
	if bm, ok := ed.Model().(*gfx.Bitmap); ok && !bm.Multi() {
		return ".art"
	}
	return gfxSaveExt(ed.Kind)
}

// gfxShowActions is the toast action after a bitmap was saved: it writes the
// program that shows the picture to build/<name>-view.prg (never the
// project's own build/<name>.prg) and starts it in VICE,
// so that import, save and look are one flow. None when the project cannot run
// a program.
func (s *state) gfxShowActions(t *gfxTab, abs string) []toastAct {
	if _, ok := s.gfxRunAction(""); !ok {
		return nil
	}
	return []toastAct{{label: s.tr.T("gfx_act_show"), primary: true, act: func() {
		prg, err := s.resolveOutPath("build/" + gfxStem(t) + "-view.prg")
		if err == nil {
			err = t.ed.ExportPRG(prg)
		}
		if err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": gfxStem(t) + "-view.prg", "Err": s.osErrText(err)})
			return
		}
		s.runProgram(prg)
	}}}
}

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
	if s.recordingBlocks() {
		return
	}
	p := s.ws.Project
	target := ""
	if p == nil {
		// No project (a disk image opened on its own): a stand-in for the
		// folder of the file, a C64, with nothing to build.
		var err error
		target = "disk"
		if p, err = project.Parse([]byte("name = \"disk\"\n[[targets]]\nname = \"disk\"\nsources = [\"disk.asm\"]\n"), filepath.Dir(prg)); err != nil {
			return
		}
	}
	if !s.wsLoaded {
		s.status = s.tr.T("status_loading_project")
		return
	}
	if target == "" {
		target = s.buildTarget()
	}
	if err := s.ctl.Start(ide.Job{Project: p, Target: target, Program: prg, ProgramEntry: entry}); err != nil {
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
	if !ok && s.curAssembler() == "dasm" {
		d, ok = music.DASM, true // incbin; the music includes do not cover DASM
	}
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
	// Show the file the text went into, so the user sees it.
	s.show(s.cur)
	s.focus = true
	s.status = s.tr.TF("gfx_bin_inserted", map[string]any{"Line": strings.TrimSpace(line)})
}

// resolveOutPath is resolveUserPath for a file about to be written: the
// folder it names inside the project (assets/, build/) is made when missing.
// With a project open, a typed absolute path outside it is refused: what the
// IDE writes stays inside the project folder.
func (s *state) resolveOutPath(text string) (string, error) {
	abs, err := s.resolveUserPath(text)
	if err != nil {
		return "", err
	}
	if p := s.ws.Project; p != nil && !s.ws.Implicit {
		if _, in := p.Rel(abs); !in {
			return "", errOutsideProject
		}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	return abs, nil
}
