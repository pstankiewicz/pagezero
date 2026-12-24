package ui

import (
	"path/filepath"
	"strings"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/source"
	"pagezero/internal/music"
	"pagezero/internal/ui/gfxed"
)

// The exports that need a question: the runnable program of an asset, the C
// source of a text screen, the raw files of a tile/map project, and the new
// tile/map and FLI pictures.

// askExportPRG asks for a file and writes the program that shows the asset.
func (s *state) askExportPRG() {
	t, v := s.curGfx(), s.curView()
	if t == nil {
		return
	}
	s.ask(s.tr.T("gfx_prg_prompt"), s.gfxStrip(t, "build", ".prg"), nil, func(text string) {
		s.withOutPath(text, "", func(abs string) {
			if err := v.ExportPRG(abs); err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
				return
			}
			s.tabStatus(s.tr.TF("gfx_exported", map[string]any{"Name": filepath.Base(abs)}))
			if note := v.PRGNote(); note != "" {
				s.status += " " + note
			}
			var acts []toastAct
			if a, ok := s.gfxRunAction(abs); ok {
				acts = append(acts, a)
			}
			s.gfxWritten(abs, false, acts...)
		})
	})
}

// askExportC asks for a file and writes a text screen as C source.
func (s *state) askExportC() {
	t, v := s.curGfx(), s.curView()
	if t == nil {
		return
	}
	if t.ed.Kind != gfxed.KindScreen {
		s.status = s.tr.T("gfx_c_only_screen")
		return
	}
	s.ask(s.tr.T("gfx_c_prompt"), s.gfxStrip(t, "build", ".c"), nil, func(text string) {
		s.withOutPath(text, "", func(abs string) {
			if err := v.ExportC(abs); err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
				return
			}
			s.tabStatus(s.tr.TF("gfx_exported", map[string]any{"Name": filepath.Base(abs)}))
			s.gfxWritten(abs, true)
		})
	})
}

// gfxAsmDialect is the assembler dialect an include is written in: the one of
// the assembler of the build target; for "auto" the one of the shown source,
// else ACME.
func (s *state) gfxAsmDialect() source.Dialect {
	if p := s.ws.Project; p != nil {
		name := s.buildTarget()
		for _, t := range p.Targets {
			if t.Name != name {
				continue
			}
			switch t.Assembler {
			case "kickass":
				return source.KickAss
			case "ca65":
				return source.CA65
			case "dasm":
				return source.DASM
			case "64tass", "zpasm-64tass":
				return source.Tass64
			case "acme", "zpasm-acme", "zpasm":
				return source.ACME
			}
		}
	}
	if s.cur != nil && s.cur.doc.Path != "" {
		buf := s.cur.doc.Buf
		head := string(buf.Slice(0, min(buf.Len(), 32<<10), nil))
		if d := source.DialectFor(s.cur.doc.Path, head); d != "" && d.IsAsm() {
			return d
		}
	}
	return source.ACME
}

// askExportAsm asks for a file and writes a text screen as an assembly
// include in the dialect of the project's assembler.
func (s *state) askExportAsm() {
	t, v := s.curGfx(), s.curView()
	if t == nil {
		return
	}
	if t.ed.Kind != gfxed.KindScreen {
		s.status = s.tr.T("gfx_asm_only_screen")
		return
	}
	d := s.gfxAsmDialect()
	s.ask(s.tr.T("gfx_asm_prompt"), s.gfxStrip(t, "assets", ".inc"), nil, func(text string) {
		s.withOutPath(text, "", func(abs string) {
			if err := v.ExportAsm(abs, d); err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
				return
			}
			s.tabStatus(s.tr.TF("gfx_exported", map[string]any{"Name": filepath.Base(abs)}))
			s.notifyWrittenWith(abs, true, s.includeLineActions(abs, d))
		})
	})
}

// askExportBins asks for a base name and writes the raw files of a tile/map
// project.
func (s *state) askExportBins() {
	t, v := s.curGfx(), s.curView()
	if t == nil {
		return
	}
	if t.ed.Kind != gfxed.KindTiles {
		s.status = s.tr.T("gfx_bins_only_tiles")
		return
	}
	// A CharPad file of the open project is exported with the dialog that
	// also writes the [[tiles]] entry.
	if p := s.ws.Project; p != nil && t.ed.File.Path != "" {
		if rel, ok := p.Rel(t.ed.File.Path); ok && strings.EqualFold(filepath.Ext(rel), ".ctm") {
			cfg, out := tilesExportDefaults(p, rel)
			s.askExportTiles(v, rel, cfg, out)
			return
		}
	}
	// A new CharPad project of an open project is saved first: the entry
	// and the rebuild need the .ctm file.
	if s.ws.Project != nil && !s.ws.Implicit && t.ed.File.Path == "" {
		s.askSaveGfxAs(t, s.askExportBins)
		return
	}
	s.ask(s.tr.T("gfx_bins_prompt"), s.gfxStrip(t, "build", ""), nil, func(text string) {
		abs, err := s.resolveOutPath(text)
		if err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
			return
		}
		// Every file of the set is checked: all are named from the base.
		stem := strings.TrimSuffix(abs, filepath.Ext(abs))
		s.confirmReplaceSet(stem, tileSetSuffixes(), func(base string) {
			files, err := v.ExportTileBins(base + ".bin") // the function strips one extension
			if err != nil {
				s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
				return
			}
			s.tabStatus(s.tr.TF("gfx_bins_exported", map[string]any{"Count": len(files), "Name": filepath.Base(files[0])}))
			s.gfxWritten(files[0], false)
		})
	})
}

// parseSize reads "WxH" with W and H from 0 to 9999.
func parseSize(s string) (w, h int, ok bool) {
	i := strings.IndexAny(s, "xX")
	if i <= 0 || i == len(s)-1 {
		return 0, 0, false
	}
	num := func(t string) (int, bool) {
		if len(t) == 0 || len(t) > 4 {
			return 0, false
		}
		n := 0
		for k := 0; k < len(t); k++ {
			if t[k] < '0' || t[k] > '9' {
				return 0, false
			}
			n = n*10 + int(t[k]-'0')
		}
		return n, true
	}
	w, ok1 := num(s[:i])
	h, ok2 := num(s[i+1:])
	return w, h, ok1 && ok2
}

// newTilesFrom opens an empty project of tw x th tile cells (0x0: none) with
// a map of the size in the text (its second word; 40x25 when it has none).
func (s *state) newTilesFrom(text string, tw, th int, charset bool) {
	mw, mh := 40, 25
	if f := strings.Fields(text); len(f) > 1 {
		if w, h, ok := parseSize(f[1]); ok && w > 0 && h > 0 {
			mw, mh = w, h
		}
	}
	var ed *gfxed.Editor
	var err error
	if charset {
		ed, err = gfxed.NewCharsetProject(s.tr, mw, mh)
	} else {
		ed, err = gfxed.NewTiles(s.tr, gfx.TileHires, tw, th, mw, mh)
	}
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": text, "Err": s.osErrText(err)})
		return
	}
	ed.Name = s.tr.T("gfx_kind_tiles")
	s.addGfx(ed)
}

// askNewTiles asks for the tile and map sizes (typed, or a preset button)
// and opens an empty project.
func (s *state) askNewTiles() {
	submit := func(text string) {
		f := strings.Fields(text)
		if len(f) != 2 {
			s.status = s.tr.T("gfx_new_tiles_usage")
			return
		}
		tw, th, ok1 := parseSize(f[0])
		mw, mh, ok2 := parseSize(f[1])
		if !ok1 || !ok2 {
			s.status = s.tr.T("gfx_new_tiles_usage")
			return
		}
		ed, err := gfxed.NewTiles(s.tr, gfx.TileHires, tw, th, mw, mh)
		if err != nil {
			s.status = s.tr.TF("error_open", map[string]any{"Name": text, "Err": s.osErrText(err)})
			return
		}
		ed.Name = s.tr.T("gfx_kind_tiles")
		s.addGfx(ed)
	}
	var a *askStrip
	text := func() string { return strings.TrimSpace(a.ed.Text()) }
	preset := func(tw, th int) askButton {
		return askButton{label: itoa(tw) + "x" + itoa(th), act: func() { s.newTilesFrom(text(), tw, th, false) }}
	}
	s.ask(s.tr.T("gfx_new_tiles_prompt"), "4x4 40x25", []askButton{
		preset(1, 1), preset(2, 1), preset(1, 2), preset(2, 2), preset(4, 2), preset(2, 4), preset(4, 4),
		{label: s.tr.T("gfx_new_tiles_custom"), act: func() { submit(text()) }},
		{label: s.tr.T("gfx_new_tiles_charset"), act: func() { s.newTilesFrom(text(), 0, 0, true) }},
	}, submit)
	a = s.gfx.ask
}

// askNewFLI asks which mode and opens an empty picture of it.
func (s *state) askNewFLI() {
	mk := func(label string, f func() (*gfxed.Editor, error)) askButton {
		return askButton{label: label, act: func() {
			ed, err := f()
			if err != nil {
				s.status = s.tr.TF("error_open", map[string]any{"Name": label, "Err": s.osErrText(err)})
				return
			}
			ed.Name = label
			s.addGfx(ed)
		}}
	}
	mode := func(m gfx.FLIMode) func() (*gfxed.Editor, error) {
		return func() (*gfxed.Editor, error) { return gfxed.NewFLI(s.tr, m) }
	}
	s.ask(s.tr.T("gfx_new_fli_ask"), "", []askButton{
		mk("AFLI", mode(gfx.AFLI)),
		mk("FLI", mode(gfx.FLIMulti)),
		mk("IFLI", mode(gfx.IFLI)),
		mk("NUFLI", func() (*gfxed.Editor, error) { return gfxed.NewNUFLIEditor(s.tr) }),
	}, nil)
}

// askConvertFLI asks for the mode and opens the picture converted to it in a
// new tab; the picture itself is not changed. The cells that do not fit the
// new mode are left empty and marked.
func (s *state) askConvertFLI() {
	t, v := s.curGfx(), s.curView()
	if t == nil {
		return
	}
	cur, ok := v.Target()
	if !ok {
		return
	}
	var btns []askButton
	for _, o := range []struct {
		name string
		to   gfxed.FLITarget
	}{{"AFLI", gfxed.TargetAFLI}, {"FLI", gfxed.TargetFLI}, {"IFLI", gfxed.TargetIFLI}, {"NUFLI", gfxed.TargetNUFLI}} {
		o := o
		if o.to == cur {
			continue
		}
		btns = append(btns, askButton{label: o.name, act: func() {
			ed, bad, err := v.ConvertTo(o.to)
			if err != nil {
				s.status = s.tr.TF("gfx_convert_failed", map[string]any{"Err": s.osErrText(err)})
				return
			}
			ed.Name = strings.TrimSuffix(t.ed.Name, filepath.Ext(t.ed.Name)) + " " + o.name
			s.addGfx(ed)
			s.tabStatus(s.tr.TF("gfx_converted", map[string]any{"Mode": o.name, "N": len(bad)}))
		}})
	}
	s.ask(s.tr.T("gfx_convert_ask"), "", btns, nil)
}

// includeLine is the line that includes the assembly file rel in the
// dialect d, or "" when the dialect has no such line (or rel is not safe in
// a string).
func includeLine(d source.Dialect, rel string) string {
	if !music.SafeRel(rel) {
		return ""
	}
	switch d {
	case source.ACME:
		return "!source \"" + rel + "\"\n"
	case source.Tass64, source.CA65:
		return ".include \"" + rel + "\"\n"
	case source.KickAss:
		return "#import \"" + rel + "\"\n"
	case source.DASM:
		return "\tinclude \"" + rel + "\"\n"
	}
	return ""
}

// includeLineActions is the toast action that puts the include line of an
// exported .inc file at the caret of the shown source; none when the file is
// outside the project, no source is shown or the dialect has no such line.
func (s *state) includeLineActions(abs string, d source.Dialect) []toastAct {
	p := s.ws.Project
	if p == nil || s.cur == nil || s.cur.doc.Path == "" {
		return nil
	}
	rel, inside := p.Rel(abs)
	if !inside {
		return nil
	}
	doc := s.cur
	line := includeLine(d, music.RelPath(s.relPath(doc), filepath.ToSlash(rel)))
	if line == "" {
		return nil
	}
	return []toastAct{{label: s.tr.T("gfx_act_include"), act: func() {
		// The path in the line is relative to the document it was made for.
		if !s.hasDoc(doc) {
			return
		}
		if s.cur != doc {
			s.show(doc)
		}
		if s.cur == doc && s.insertAtCaret(line) {
			s.show(s.cur)
			s.focus = true
			s.status = s.tr.TF("gfx_bin_inserted", map[string]any{"Line": strings.TrimSpace(line)})
		}
	}}}
}
