package ui

import (
	"errors"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/gfx"
	"pagezero/internal/gfx/source"
	"pagezero/internal/localhist"
	"pagezero/internal/ui/gfxed"
)

// srcLink ties a graphics editor to a data block in a code buffer: every
// committed change of the asset is written back into the text as one undo
// step of the text editor.
//
// Offsets. The buffer holds the text with LF line endings whatever the file
// uses (it writes CR LF back on save), and the offsets of package source are
// offsets into the text it is given. So the text handed to source is the
// buffer's own text and the edits it returns are applied to the buffer with
// the same offsets; added lines use "\n" and the buffer turns them into the
// file's line ending when it saves. The link keeps the offset of the start
// of the block; text edits made by the link all lie at or after it, so the
// offset stays valid across the link's own writes. When the text changed
// somewhere else (buffer version differs from the one the link left), the
// block is found again at the stored offset and checked against what the
// link expects; if it is not the same block any more the link is closed and
// the status bar says so.
type srcLink struct {
	od      *openDoc
	dialect source.Dialect
	kind    gfxed.Kind
	multi   bool

	anchor  int    // offset in the buffer of the start of the block
	label   string // label of the block's first segment
	version uint64 // buffer version after the link's last write
	counts  []int  // number of values of each segment the link writes

	writing  bool   // the link is writing: its own edits do not move the anchor
	unfollow func() // stops following the buffer; nil when it does not
}

// follow moves the anchor when text is inserted or deleted above the block,
// so that the block read is still the one written, also when an identical
// block stands elsewhere. Edits at or inside the block leave the anchor
// alone: Find then finds something else and the link is closed.
func (l *srcLink) follow(e buffer.Edit) {
	if l.writing || e.Start >= l.anchor || e.Start+e.Deleted > l.anchor {
		return
	}
	l.anchor += e.Added - e.Deleted
}

// close stops following the buffer.
func (l *srcLink) close() {
	if l != nil && l.unfollow != nil {
		l.unfollow()
		l.unfollow = nil
	}
}

// candidates lists the ways the block at the caret can be read. More than
// one is "not obvious": the user is asked.
func candidates(blk *source.Block) []gfxed.Choice {
	var out []gfxed.Choice
	seg := blk.Segments[blk.Caret]
	n := len(seg.Values)
	if _, ok := source.PickScreen(blk); ok {
		out = append(out, gfxed.Choice{ID: "gfx_choice_screen", Kind: gfxed.KindScreen, Mode: gfx.TextStandard})
	}
	if n == gfx.BitmapBytes {
		out = append(out,
			gfxed.Choice{ID: "gfx_choice_bitmap", Kind: gfxed.KindBitmap},
			gfxed.Choice{ID: "gfx_choice_bitmap_mc", Kind: gfxed.KindBitmap, Multi: true})
	}
	if _, ok := source.PickCharset(blk); ok {
		out = append(out, gfxed.Choice{ID: "gfx_choice_charset", Kind: gfxed.KindCharset})
	}
	if n > 0 && n%gfx.SpriteBlock == 0 && n/gfx.SpriteBlock <= gfx.MaxSprites {
		out = append(out, gfxed.Choice{ID: "gfx_choice_sprites", Kind: gfxed.KindSprites})
	}
	return out
}

var errNoKind = errors.New("the data cannot be read as that kind of graphics")

// newSrcEditor builds the model and the editor for the block read as the
// choice.
func (s *state) newSrcEditor(od *openDoc, blk *source.Block, d source.Dialect, c gfxed.Choice) (*gfxed.Editor, *srcLink, error) {
	seg := blk.Segments[blk.Caret]
	l := &srcLink{od: od, dialect: d, kind: c.Kind, multi: c.Multi, label: seg.Label}
	var model any
	switch c.Kind {
	case gfxed.KindCharset:
		f, ok := source.PickCharset(blk)
		if !ok {
			return nil, nil, errNoKind
		}
		cs, err := gfx.NewCharsetFrom(source.CharsetOf(f.Values()), c.Multi)
		if err != nil {
			return nil, nil, err
		}
		model = cs
		l.anchor = f.Start()
		l.counts = []int{len(f.Values())}
	case gfxed.KindScreen:
		f, ok := source.PickScreen(blk)
		if !ok {
			return nil, nil, errNoKind
		}
		sc := source.ScreenOf(f.Values())
		ts, err := gfx.NewTextScreenFrom(c.Mode, sc.Chars, sc.Colors, [5]byte{sc.Border, sc.Background})
		if err != nil {
			return nil, nil, err
		}
		model = ts
		l.anchor = f.Start()
		for _, sg := range f.Segments {
			l.counts = append(l.counts, len(sg.Values))
		}
	case gfxed.KindSprites:
		ss, err := gfx.NewSpriteSetFrom(seg.Values)
		if err != nil {
			return nil, nil, err
		}
		model = ss
		l.anchor = seg.Start
		l.counts = []int{len(seg.Values)}
	case gfxed.KindBitmap:
		if len(seg.Values) != gfx.BitmapBytes {
			return nil, nil, errNoKind
		}
		def := gfx.NewBitmap(c.Multi)
		scr, col := def.Bytes(gfx.PartScreen), def.Bytes(gfx.PartColour)
		l.counts = []int{gfx.BitmapBytes}
		next := blk.Caret + 1
		if next < len(blk.Segments) && len(blk.Segments[next].Values) == gfx.Cells {
			scr = blk.Segments[next].Values
			l.counts = append(l.counts, gfx.Cells)
			next++
			if c.Multi && next < len(blk.Segments) && len(blk.Segments[next].Values) == gfx.Cells {
				col = blk.Segments[next].Values
				l.counts = append(l.counts, gfx.Cells)
			}
		}
		bm, err := gfx.NewBitmapFrom(c.Multi, seg.Values, scr, col, 14, 0)
		if err != nil {
			return nil, nil, err
		}
		model = bm
		l.anchor = seg.Start
	}
	ed, err := gfxed.NewEditor(s.tr, model)
	if err != nil {
		return nil, nil, err
	}
	l.version = od.doc.Buf.Version()
	l.unfollow = od.doc.Buf.AddOnChange(l.follow)
	return ed, l, nil
}

// errDetached is returned by sync when the block in the code is not the
// block the link started from any more.
var errDetached = errors.New("the data block moved or changed shape")

// sync writes the asset back into the buffer as one undo step.
func (l *srcLink) sync(ed *gfxed.Editor) (warnings []string, changed bool, err error) {
	buf := l.od.doc.Buf
	text := string(buf.Bytes())
	blk, err := source.Find(text, l.anchor, l.dialect)
	if err != nil {
		return nil, false, errDetached
	}
	var edits []source.Edit
	opts := source.RewriteOptions{EOL: "\n"}
	switch l.kind {
	case gfxed.KindCharset:
		f, ok := source.PickCharset(blk)
		if !ok || len(f.Values()) != l.counts[0] || f.Start() != l.anchor {
			return nil, false, errDetached
		}
		var n int
		edits, n, err = source.CharsetEdits(f, ed.Bytes(gfx.PartData), "\n")
		if err != nil {
			return nil, false, err
		}
		l.counts[0] = n * source.CharBytes
	case gfxed.KindScreen:
		f, ok := source.PickScreen(blk)
		if !ok || f.Start() != l.anchor || !sameCounts(f, l.counts) {
			return nil, false, errDetached
		}
		regs := ed.Bytes(gfx.PartRegs)
		sc := source.Screen{Chars: ed.Bytes(gfx.PartScreen), Colors: ed.Bytes(gfx.PartColour), Border: regs[0] & 15, Background: regs[1] & 15}
		var note string
		edits, note, err = source.ScreenEdits(f, sc, "\n")
		if err != nil {
			return nil, false, err
		}
		if note != "" {
			warnings = append(warnings, note)
		}
		l.counts = l.counts[:0]
		for _, sg := range f.Segments {
			l.counts = append(l.counts, len(sg.Values))
		}
		if len(edits) > 0 {
			// The block grew (colours were added): read the counts again after
			// the write.
			l.counts = nil
		}
	case gfxed.KindSprites:
		sg := blk.Segments[blk.Caret]
		if sg.Start != l.anchor || len(sg.Values) != l.counts[0] {
			return nil, false, errDetached
		}
		res, err := sg.Rewrite(ed.Bytes(gfx.PartData), opts)
		if err != nil {
			return nil, false, err
		}
		edits, warnings = res.Edits, res.Warnings
		l.counts[0] = len(ed.Bytes(gfx.PartData))
	case gfxed.KindBitmap:
		parts := []gfx.Part{gfx.PartData, gfx.PartScreen, gfx.PartColour}
		for i := range l.counts {
			idx := blk.Caret + i
			if idx >= len(blk.Segments) || len(blk.Segments[idx].Values) != l.counts[i] || (i == 0 && blk.Segments[idx].Start != l.anchor) {
				return nil, false, errDetached
			}
			res, err := blk.Segments[idx].Rewrite(ed.Bytes(parts[i]), opts)
			if err != nil {
				return nil, false, err
			}
			edits = append(edits, res.Edits...)
			warnings = append(warnings, res.Warnings...)
		}
	}
	if len(edits) == 0 {
		return warnings, false, nil
	}
	l.apply(edits)
	if l.counts == nil {
		// Screen: count the segments of the block now.
		if b2, err := source.Find(string(buf.Bytes()), l.anchor, l.dialect); err == nil {
			if f, ok := source.PickScreen(b2); ok {
				for _, sg := range f.Segments {
					l.counts = append(l.counts, len(sg.Values))
				}
			}
		}
	}
	return warnings, true, nil
}

func sameCounts(f *source.Found, counts []int) bool {
	if len(f.Segments) != len(counts) {
		return false
	}
	for i, sg := range f.Segments {
		if len(sg.Values) != counts[i] {
			return false
		}
	}
	return true
}

// apply puts the edits into the buffer as one undo step. The edits refer to
// the text before any of them; they are applied from the last to the first
// so that every offset is still right when its turn comes.
func (l *srcLink) apply(edits []source.Edit) {
	buf := l.od.doc.Buf
	l.writing = true
	defer func() { l.writing = false }()
	buf.Batch(func() {
		for i := len(edits) - 1; i >= 0; i-- {
			e := edits[i]
			if _, err := buf.Edit(e.Off, e.Off+e.Len, []byte(e.Text), buffer.Other); err != nil {
				return
			}
		}
	})
	if hl := l.od.ed.HL; hl != nil {
		hl.Reset()
	}
	l.od.ed.SetCaret(min(l.od.ed.CaretOffset(), buf.Len()))
	l.version = buf.Version()
}

// binLink ties an editor to the byte range a !binary or .incbin names. Every
// committed change is written to the file, which is replaced atomically.
type binLink struct {
	abs string
	ref source.BinaryRef
	fg  binFile // the answers of this tab to the read-only and link questions
	// kept is set once the file was copied to the local history, which happens
	// before the first write of the tab.
	kept bool
}

// binRangeSave writes the range of a !binary tab to its file, through the
// shared questions (a link that leaves the project, a read-only file) and
// with the file kept in the local history before the first write. The edits
// stay in the editor, unsaved, while a question waits. It reports whether
// the file was written.
func (s *state) binRangeSave(t *gfxTab) bool {
	bl, ed := t.bin, t.ed
	b := binSubject{g: &bl.fg, path: bl.abs, dirty: ed.Modified(),
		alive: func() bool { return s.hasGfxTab(t) },
		save:  func() bool { return s.binRangeSave(t) }}
	if s.binAsksAccess(b) {
		return false
	}
	keeps := s.histKeepsBinaryFile(bl.abs)
	if !bl.kept {
		s.histKeepFileMode(bl.abs, localhist.ActionSave, true)
	}
	if err := bl.sync(ed); err != nil {
		ed.SetStatus(s.tr.TF("error_save", map[string]any{"Name": bl.ref.Path, "Err": s.osErrText(err)}))
		return false
	}
	if !bl.kept {
		bl.kept = true
		args := map[string]any{"Name": bl.ref.Path}
		if keeps {
			ed.SetStatus(s.tr.TF("gfx_saved_binary_at_once", args))
		} else { // history off or file too big
			ed.SetStatus(s.tr.TF("gfx_saved_binary_at_once_nohist", args))
		}
	}
	ed.MarkSaved()
	return true
}

// hasGfxTab says the graphics tab is still open.
func (s *state) hasGfxTab(t *gfxTab) bool {
	for _, x := range s.gfx.tabs {
		if x == t {
			return true
		}
	}
	return false
}

func (b *binLink) sync(ed *gfxed.Editor) error {
	data, _, err := ed.Encode("")
	if err != nil {
		return err
	}
	return source.WriteBinary(b.abs, b.ref, data)
}

// editAtCaret opens the graphics editor for the data at the caret of the
// code: a block of byte directives, a C array, BASIC DATA lines, or the file
// a !binary/.incbin line names.
func (s *state) editAtCaret() {
	if s.curGfx() != nil || s.gfx.imp != nil {
		return
	}
	od := s.cur
	text := string(od.doc.Buf.Bytes())
	pos := od.ed.CaretOffset()
	if ref, ok := source.BinaryRefAt(text, pos); ok {
		s.editBinary(od, ref)
		return
	}
	d := source.DialectFor(od.doc.Path, text)
	blk, err := source.Find(text, pos, d)
	if err != nil {
		if errors.Is(err, source.ErrNoData) {
			s.status = s.tr.T("gfx_no_data")
		} else {
			s.status = s.tr.TF("gfx_data_error", map[string]any{"Err": s.osErrText(err)})
		}
		return
	}
	cands := candidates(blk)
	switch len(cands) {
	case 0:
		s.status = s.tr.T("gfx_not_graphics")
	case 1:
		s.openSource(od, blk, d, cands[0])
	default:
		s.ask(s.tr.T("gfx_ask_kind"), "", s.choiceButtons(cands, func(c gfxed.Choice) { s.openSource(od, blk, d, c) }), nil)
	}
}

// openSource opens the editor of a block.
func (s *state) openSource(od *openDoc, blk *source.Block, d source.Dialect, c gfxed.Choice) {
	// The block was found before the question was asked; the text may have
	// changed since, so find it again.
	text := string(od.doc.Buf.Bytes())
	pos := blk.Segments[blk.Caret].Start
	if b2, err := source.Find(text, pos, d); err == nil {
		blk = b2
	}
	ed, link, err := s.newSrcEditor(od, blk, d, c)
	if err != nil {
		s.status = s.tr.TF("gfx_data_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	name := blk.Segments[blk.Caret].Label
	if name == "" {
		name = s.tr.T("gfx_unnamed")
	}
	ed.Name = name + " ↔ " + baseName(od.doc.Path)
	tab := s.addGfx(ed)
	tab.link = link
	ed.LabelAddr = func() (int, bool) { return s.labelAddr(link.label) }
	if a, ok := s.labelAddr(link.label); ok {
		ed.LiveAddr = a
	}
	ed.OnCommit = func() { s.syncLink(tab) }
	s.autoLive(ed)
	s.status = s.tr.TF("gfx_source_opened", map[string]any{"Name": name})
}

func baseName(p string) string {
	if p == "" {
		return ""
	}
	i := len(p)
	for i > 0 && p[i-1] != '/' && p[i-1] != '\\' {
		i--
	}
	return p[i:]
}

// syncLink writes a committed change into the code.
func (s *state) syncLink(t *gfxTab) {
	l := t.link
	if l == nil {
		return
	}
	warns, _, err := l.sync(t.ed)
	switch {
	case err == nil:
		if len(warns) > 0 {
			t.ed.SetStatus(warns[0])
		}
	case errors.Is(err, errDetached):
		t.link.close()
		t.link = nil
		t.ed.OnCommit = nil
		t.ed.SetStatus(s.tr.T("gfx_link_lost"))
	default:
		t.ed.SetStatus(s.tr.TF("gfx_data_error", map[string]any{"Err": s.osErrText(err)}))
	}
}

// editBinary opens the file range of a binary reference.
func (s *state) editBinary(od *openDoc, ref source.BinaryRef) {
	if ref.Dynamic {
		s.status = s.tr.T("gfx_binary_dynamic")
		return
	}
	if s.ws.Project == nil {
		s.status = s.tr.T("gfx_binary_no_project")
		return
	}
	rel := s.relPath(od)
	if rel == "" {
		s.status = s.tr.T("gfx_binary_no_project")
		return
	}
	abs, err := source.ResolveBinary(s.ws.Project, rel, ref)
	if err != nil {
		s.status = s.tr.TF("gfx_data_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	// A part of a tile export opens the CharPad project it comes from.
	if ctm, part, ok := s.tilesSource(abs); ok {
		s.openGfxFile(ctm)
		if t := s.curGfx(); t != nil && t.ed.File.Path == ctm {
			t.ed.FocusTilePart(part)
		}
		return
	}
	// A whole file of a kind that has its own format (a CharPad project, an
	// FLI or NUFLI picture) is edited as that file, not as raw bytes.
	if ref.Skip == 0 && ref.Size < 0 && gfxed.OwnFormat(abs) {
		s.openGfxFile(abs)
		return
	}
	data, err := source.ReadBinary(abs, ref)
	if err != nil {
		s.status = s.tr.TF("gfx_data_error", map[string]any{"Err": s.osErrText(err)})
		return
	}
	choices := gfxed.Choices(len(data))
	open := func(c gfxed.Choice) {
		fi := gfxed.FileInfo{Format: gfxed.FormatBin}
		model, err := gfxed.BuildBin(&fi, data, c)
		if err != nil {
			s.status = s.tr.TF("gfx_data_error", map[string]any{"Err": s.osErrText(err)})
			return
		}
		ed, err := gfxed.NewEditor(s.tr, model)
		if err != nil {
			s.status = s.tr.TF("gfx_data_error", map[string]any{"Err": s.osErrText(err)})
			return
		}
		ed.File = fi
		ed.Name = baseName(ref.Path) + " ↔ " + baseName(od.doc.Path)
		tab := s.addGfx(ed)
		tab.bin = &binLink{abs: abs, ref: ref}
		ed.OnCommit = func() { s.binRangeSave(tab) }
		s.status = s.tr.TF("gfx_source_opened", map[string]any{"Name": ref.Path})
	}
	switch len(choices) {
	case 0:
		s.status = s.tr.TF("gfx_binary_size", map[string]any{"Size": len(data)})
	case 1:
		open(choices[0])
	default:
		s.ask(s.tr.T("gfx_ask_kind"), "", s.choiceButtons(choices, open), nil)
	}
}

// labelAddr finds the address of a label in the debug information of the
// last build.
func (s *state) labelAddr(label string) (int, bool) {
	if label == "" {
		return 0, false
	}
	in := s.ctl.DebugInfo()
	if in == nil {
		return 0, false
	}
	sym, ok := in.Lookup(label)
	if !ok {
		return 0, false
	}
	return int(sym.Addr), true
}

func (s *state) choiceButtons(cs []gfxed.Choice, pick func(gfxed.Choice)) []askButton {
	var out []askButton
	for _, c := range cs {
		c := c
		out = append(out, askButton{label: c.Label(s.tr), act: func() { pick(c) }})
	}
	return out
}
