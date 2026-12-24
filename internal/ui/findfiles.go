package ui

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/ide"
	"pagezero/internal/search"
)

// Find in files: the find bar in "files" mode searches the project folder in
// a goroutine (search.Start) and lists the matches grouped by file. A click or
// Enter on a match opens the file at it. With a replacement the list shows each
// line as it will be, and "Replace All" asks first: files open in the editor
// are changed in the editor (one undo step each, not saved), the others are
// rewritten on disk. A file open with unsaved edits is searched in its buffer,
// so the hits, the counts and the replacements are those of the editor.

const (
	findFileRows  = 8
	findFileRowDp = 20
)

// ffRow is a row of the results list: a file (hit < 0) or a match in it.
type ffRow struct{ file, hit int }

type filesState struct {
	run   *search.Run
	root  string
	m     *search.Matcher
	rtext string // the replacement the previews were made with
	files []search.FileResult
	st    search.Stats
	seq   int
	rows  []ffRow

	sel, top  int
	vis       int // rows of the list that fit the area at the last frame
	activated int

	applying bool
	applyCh  chan replaceDone
	cancel   context.CancelFunc
	pending  int // matches replaced in open documents, added to the disk count
	pendingF int

	due time.Time // when the search is run again after an edit (zero: not due)

	// want is where the selection goes when the search that follows a
	// single replacement is done: the first match after the replaced one.
	want *ffPos
	// The buttons of the selected row and of a file row.
	rowRepl, rowSkip, fileRepl btnState

	// open is the open documents the running search was given, with their
	// paths then (search.FileResult.Doc points here).
	open     []*openDoc
	openPath []string
}

// ffPos is a place in a file of the results.
type ffPos struct {
	rel       string
	line, col int
}

// replaceDone is what the goroutine of Replace All hands back: the outcome
// per file, and the files as they were (for the undo) with the checksum of
// what was written.
type replaceDone struct {
	outs   []search.Outcome
	before map[string][]byte
	wrote  map[string][32]byte
	lost   int
}

// filesRerunDelay is how long the pattern, the options, the file filter or the
// replacement rest before the search of find in files runs again.
const filesRerunDelay = 250 * time.Millisecond

// filesSchedule arms the debounced search again; each edit moves the time on,
// so a burst of keys runs one search.
func (s *state) filesSchedule() {
	f := &s.fb.ff
	f.due = time.Now().Add(filesRerunDelay)
	time.AfterFunc(filesRerunDelay+10*time.Millisecond, s.wake)
}

// filesHeight is the height of the results list: findFileRows rows, or fewer
// when the area under the bar is shorter (the list shrinks like the other
// result lists, never below one row). It also records the rows that fit.
func (s *state) filesHeight(gtx layout.Context, barH int) int {
	f := &s.fb.ff
	rh := max(gtx.Dp(findFileRowDp), 1)
	f.vis = findFileRows
	if mx := gtx.Constraints.Max.Y; mx > 0 && mx < 1<<20 {
		f.vis = min(max((mx-barH)/rh, 1), findFileRows)
	}
	return f.vis * rh
}

// fileRows is how many result rows are shown (before the first frame, all).
func (f *filesState) fileRows() int {
	if f.vis < 1 {
		return findFileRows
	}
	return f.vis
}

// startFiles runs the search for the pattern in the bar.
func (s *state) startFiles() {
	b := &s.fb
	f := &b.ff
	s.findChanged()
	s.stopFiles()
	f.due = time.Time{}
	globs, err := search.ParseGlobs(b.glob.Text())
	b.globBad = err != nil
	if err != nil {
		b.errMsg = s.tr.TF("findfiles_bad_glob", map[string]any{"Max": search.MaxGlobSpec})
		return
	}
	root := s.exp.rootPath()
	if b.m == nil || root == "" {
		return
	}
	var tpl *search.Template
	if b.repl {
		tpl = b.tpl
	}
	f.root, f.m, f.rtext = root, b.m, b.rtext
	f.files, f.st, f.rows, f.sel, f.top, f.seq = nil, search.Stats{}, nil, 0, 0, -1
	// The open documents go with the search: those with unsaved edits are
	// searched in their text, and each result names its document, so that
	// nothing on this thread looks at the disk to pair them later.
	f.open, f.openPath = f.open[:0], f.openPath[:0]
	var open []search.OpenDoc
	for _, od := range s.docs {
		if od.doc.Path == "" {
			continue
		}
		d := search.OpenDoc{Path: od.doc.Path}
		if od.doc.Buf.Modified() && od.doc.NotText == "" {
			d.Text = od.doc.Buf.Bytes()
		}
		open = append(open, d)
		f.open, f.openPath = append(f.open, od), append(f.openPath, od.doc.Path)
	}
	f.run = search.Start(b.m, search.FilesOptions{Root: root, Skip: s.exp.dimDirs, Template: tpl, Globs: globs, Open: open}, s.wake)
}

// ffDocs returns the lookup of the open document of a result file: the one
// the search paired it with while it is still open at the same path, else one
// opened since at the same path. It touches no disk; build it once per action.
func (s *state) ffDocs() func(fr search.FileResult) *openDoc {
	f := &s.fb.ff
	live := make(map[*openDoc]bool, len(s.docs))
	byKey := make(map[string]*openDoc, len(s.docs))
	for _, od := range s.docs {
		live[od] = true
		if od.doc.Path != "" {
			byKey[ide.PathKey(od.doc.Path)] = od
		}
	}
	return func(fr search.FileResult) *openDoc {
		if i := fr.Doc - 1; i >= 0 && i < len(f.open) {
			if od := f.open[i]; live[od] && od.doc.Path == f.openPath[i] {
				return od
			}
		}
		return byKey[ide.PathKey(fr.Path)]
	}
}

func (s *state) stopFiles() {
	f := &s.fb.ff
	if f.run != nil {
		f.run.Cancel()
		f.run = nil
	}
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
	f.files, f.rows, f.st = nil, nil, search.Stats{}
	clear(f.open) // no closed document stays referenced
	f.open, f.openPath = f.open[:0], f.openPath[:0]
}

// filesFrame takes in new results and finished replacements.
func (s *state) filesFrame() {
	f := &s.fb.ff
	if !f.due.IsZero() && !time.Now().Before(f.due) {
		f.due = time.Time{}
		if s.fb.files {
			s.startFiles()
		}
	}
	if f.run != nil {
		files, st, seq := f.run.Snapshot()
		if seq != f.seq || st.Done != f.st.Done {
			f.files, f.st, f.seq = files, st, seq
			f.rows = f.rows[:0]
			for i, fr := range files {
				f.rows = append(f.rows, ffRow{i, -1})
				for j := range fr.Hits {
					f.rows = append(f.rows, ffRow{i, j})
				}
			}
			f.sel = min(f.sel, max(len(f.rows)-1, 0))
		} else {
			f.st = st
		}
		s.selectWanted()
	}
	if f.applyCh != nil {
		select {
		case d := <-f.applyCh:
			f.applyCh, f.applying = nil, false
			s.finishReplaceInFiles(d)
		default:
		}
	}
}

func (s *state) filesSummary() string {
	f := &s.fb.ff
	if f.run == nil && len(f.files) == 0 {
		return ""
	}
	if !f.st.Done {
		return s.tr.TF("findfiles_running", map[string]any{"Matches": f.st.Matches})
	}
	if f.st.Refused {
		return s.tr.T("too_large_to_index")
	}
	if f.st.Matches == 0 {
		return s.tr.T("findfiles_none")
	}
	if f.st.Truncated {
		return s.tr.TF("findfiles_summary_cut", map[string]any{"Matches": f.st.Matches, "Files": len(f.files)})
	}
	return s.tr.TF("findfiles_summary", map[string]any{"Matches": f.st.Matches, "Files": len(f.files)})
}

func (s *state) filesCanReplace() bool {
	f := &s.fb.ff
	return f.run != nil && f.st.Done && f.st.Matches > 0 && !f.applying && s.fb.tpl != nil
}

// filesStep moves to the next or previous match of the results.
func (s *state) filesStep(next bool) {
	f := &s.fb.ff
	if len(f.rows) == 0 {
		return
	}
	s.showResult(resFind) // the selected match shows in its tab
	d := 1
	if !next {
		d = -1
	}
	for i := 1; i <= len(f.rows); i++ {
		j := ((f.sel+d*i)%len(f.rows) + len(f.rows)) % len(f.rows)
		if f.rows[j].hit >= 0 {
			f.sel = j
			s.revealRow(j)
			s.jumpToHit(f.rows[j])
			return
		}
	}
}

func (s *state) revealRow(i int) {
	f := &s.fb.ff
	if i < f.top {
		f.top = i
	}
	if i >= f.top+f.fileRows() {
		f.top = i - f.fileRows() + 1
	}
}

// jumpToHit opens the file of a match and selects it.
func (s *state) jumpToHit(r ffRow) {
	f := &s.fb.ff
	if r.file < 0 || r.file >= len(f.files) {
		return
	}
	fr := f.files[r.file]
	if r.hit < 0 || r.hit >= len(fr.Hits) {
		return
	}
	h := fr.Hits[r.hit]
	od, err := s.openFile(fr.Path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": fr.Rel, "Err": s.osErrText(err)})
		return
	}
	s.show(od)
	ed := s.ed
	buf := od.doc.Buf
	line := min(h.Line, buf.Lines()) - 1
	off := min(buf.LineStart(line)+h.Col-1, buf.LineEnd(line))
	ed.SetCarets([]buffer.Sel{{Anchor: off, Head: min(off+h.End-h.Start, buf.Len())}})
	s.focus = true
}

// layoutFileResults draws the list of matches and handles its input.
func (s *state) layoutFileResults(gtx layout.Context) {
	f := &s.fb.ff
	rowH := gtx.Dp(findFileRowDp)
	size := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: size}, tok().Base)
	b := &s.fb

	fs := []event.Filter{
		key.FocusFilter{Target: &b.list},
		pointer.Filter{Target: &b.list, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd, key.NameReturn, key.NameEnter, key.NameEscape} {
		fs = append(fs, key.Filter{Focus: &b.list, Name: n})
	}
	// Mod+Enter replaces the selected match (or the file of a file row).
	for _, n := range []key.Name{key.NameReturn, key.NameEnter} {
		fs = append(fs, key.Filter{Focus: &b.list, Name: n, Required: key.ModShortcut})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			n := len(f.rows)
			if ev.Modifiers.Contain(key.ModShortcut) && (ev.Name == key.NameReturn || ev.Name == key.NameEnter) {
				if f.sel < n {
					s.replaceRow(f.rows[f.sel])
				}
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				f.sel = max(f.sel-1, 0)
			case key.NameDownArrow:
				f.sel = min(f.sel+1, max(n-1, 0))
			case key.NamePageUp:
				f.sel = max(f.sel-f.fileRows(), 0)
			case key.NamePageDown:
				f.sel = min(f.sel+f.fileRows(), max(n-1, 0))
			case key.NameHome:
				f.sel = 0
			case key.NameEnd:
				f.sel = max(n-1, 0)
			case key.NameEscape:
				s.closeFind()
				return
			case key.NameReturn, key.NameEnter:
				if f.sel < n {
					s.jumpToHit(f.rows[f.sel])
				}
			}
			s.revealRow(f.sel)
		case pointer.Event:
			switch ev.Kind {
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: &b.list})
				if row := int(ev.Position.Y)/rowH + f.top; row < len(f.rows) {
					f.sel = row
					s.jumpToHit(f.rows[row])
				}
			case pointer.Scroll:
				if ev.Scroll.Y > 0 {
					f.top += 3
				} else if ev.Scroll.Y < 0 {
					f.top -= 3
				}
			}
		}
	}
	f.top = min(max(f.top, 0), max(len(f.rows)-f.fileRows(), 0))
	cl := clip.Rect{Max: size}.Push(gtx.Ops)
	panelSem(s.tr.T("a11y_find_results"), s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, &b.list)
	cl.Pop()

	if len(f.rows) == 0 {
		msg := s.tr.T("findfiles_empty")
		if f.run != nil && f.st.Done {
			msg = s.tr.T("findfiles_none")
		}
		s.drawText(gtx, image.Pt(gtx.Dp(8), s.vcenter(gtx, findBtnSp, rowH)), msg, findBtnSp, tok().TextSecondary, size.X-gtx.Dp(16))
		return
	}
	pad := gtx.Dp(8)
	for i := 0; i < f.fileRows() && f.top+i < len(f.rows); i++ {
		idx := f.top + i
		r := f.rows[idx]
		y := i * rowH
		row := image.Rect(0, y, size.X, y+rowH)
		if idx == f.sel {
			fill(gtx, row, tok().Selection)
		}
		ty := y + s.vcenter(gtx, findBtnSp, rowH)
		fr := f.files[r.file]
		// Text on the selected row keeps its contrast.
		on := func(c color.NRGBA) color.NRGBA {
			if idx == f.sel {
				return tok().OnSelection(c)
			}
			return c
		}
		canRepl := b.repl && b.tpl != nil && !f.applying && f.st.Done
		if r.hit < 0 {
			w := size.X - 2*pad
			if canRepl && idx == f.sel {
				lbl := s.tr.T("findfiles_btn_file")
				bw := s.textW(gtx, lbl, findBtnSp) + 2*gtx.Dp(8)
				br := image.Rect(size.X-pad-bw, y+1, size.X-pad, y+rowH-1)
				w -= bw + pad
				defer func() {
					if s.barButton(gtx, &f.fileRepl, br, lbl, "", true) {
						s.replaceFileHits(r)
					}
				}()
			}
			name := s.tr.TF("findfiles_file", map[string]any{"Name": fr.Rel, "N": fr.Total})
			s.drawText(gtx, image.Pt(pad, ty), name, findBtnSp, on(tok().Symbol), w)
			continue
		}
		rightEdge := size.X
		if canRepl && idx == f.sel {
			rl, sl := s.tr.T("findfiles_btn_hit"), s.tr.T("findfiles_btn_skip")
			rw, sw := s.textW(gtx, rl, findBtnSp)+2*gtx.Dp(8), s.textW(gtx, sl, findBtnSp)+2*gtx.Dp(8)
			rr := image.Rect(size.X-pad-rw, y+1, size.X-pad, y+rowH-1)
			sr := image.Rect(rr.Min.X-gtx.Dp(4)-sw, y+1, rr.Min.X-gtx.Dp(4), y+rowH-1)
			rightEdge = sr.Min.X - pad
			defer func() {
				if s.barButton(gtx, &f.rowSkip, sr, sl, "", true) {
					s.filesStep(true)
				}
				if s.barButton(gtx, &f.rowRepl, rr, rl, "", true) {
					s.replaceHit(r)
				}
			}()
		}
		h := fr.Hits[r.hit]
		x := pad + gtx.Dp(14)
		pos := itoa(h.Line) + ":" + itoa(h.Col)
		x += s.drawText(gtx, image.Pt(x, ty), pos, findBtnSp, on(tok().TextSecondary), 0) + gtx.Dp(10)
		x += s.drawText(gtx, image.Pt(x, ty), h.Text[:h.Lo], findBtnSp, on(tok().Text), rightEdge-x-pad)
		x += s.drawText(gtx, image.Pt(x, ty), h.Text[h.Lo:h.Hi], findBtnSp, on(tok().Accent), rightEdge-x-pad)
		x += s.drawText(gtx, image.Pt(x, ty), h.Text[h.Hi:], findBtnSp, on(tok().Text), rightEdge-x-pad)
		if h.Preview != "" && x < rightEdge-pad {
			x += gtx.Dp(8)
			s.drawText(gtx, image.Pt(x, ty), "→ "+h.Preview, findBtnSp, on(tok().Changed), rightEdge-x-pad)
		}
	}
}

// ---- replace in files ----

// askReplaceInFiles asks before rewriting files.
func (s *state) askReplaceInFiles() {
	f := &s.fb.ff
	b := &s.fb
	if !s.filesCanReplace() {
		return
	}
	// The matches do not depend on the replacement: only a changed pattern or
	// option makes the list stale (a search is already due then).
	if !f.m.SameAs(b.m) {
		s.status = s.tr.T("findfiles_stale")
		return
	}
	open := 0
	docOf := s.ffDocs()
	for _, fr := range f.files {
		if docOf(fr) != nil {
			open++
		}
	}
	s.showModal(s.tr.T("findfiles_confirm_title"),
		s.tr.TF("findfiles_confirm", map[string]any{"Matches": f.st.Matches, "Files": len(f.files), "Open": open}),
		modalBtn{label: s.tr.T("findfiles_btn_replace_ok"), act: s.replaceInFiles, danger: true, def: true, enter: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

// docByPath returns the open document of a file.
func (s *state) docByPath(path string) *openDoc {
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	for _, d := range s.docs {
		if d.doc.Path == "" {
			continue
		}
		if ds, err := os.Stat(d.doc.Path); err == nil && os.SameFile(st, ds) {
			return d
		}
	}
	return nil
}

func (s *state) replaceInFiles() {
	f := &s.fb.ff
	tpl := s.fb.tpl
	if tpl == nil || f.applying {
		return
	}
	f.pending, f.pendingF = 0, 0
	u := s.beginBulk("all", f.root, false)
	var disk []string
	docOf := s.ffDocs()
	for _, fr := range f.files {
		if od := docOf(fr); od != nil {
			od.ed.ClearFindScope()
			if n := od.ed.ReplaceAll(tpl); n > 0 {
				f.pending += n
				f.pendingF++
				u.addDoc(od)
			}
			continue
		}
		disk = append(disk, fr.Rel)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan replaceDone, 1)
	f.applying, f.applyCh, f.cancel = true, ch, cancel
	root, wake := f.root, s.wake
	go func() {
		defer func() { _ = recover() }()
		before := snapshotRaw(root, disk)
		outs := search.ReplaceInFiles(ctx, root, tpl, disk)
		d := replaceDone{outs: outs, before: before, wrote: map[string][32]byte{}}
		for _, o := range outs {
			if o.Skipped != nil || o.Replaced == 0 {
				continue
			}
			if data, err := search.ReadRaw(root, o.Rel); err == nil {
				d.wrote[o.Rel] = search.Sum(data)
			}
		}
		ch <- d
		wake()
	}()
}

func (s *state) finishReplaceInFiles(d replaceDone) {
	f := &s.fb.ff
	n, files, skipped := f.pending, f.pendingF, 0
	u := s.bulk
	for _, o := range d.outs {
		if o.Skipped != nil {
			skipped++
		} else if o.Replaced > 0 {
			n += o.Replaced
			files++
			sum, ok := d.wrote[o.Rel]
			before, kept := d.before[o.Rel]
			if u != nil && ok && kept {
				u.addFile(o.Rel, before, sum)
			} else if u != nil {
				u.lost++
			}
		}
	}
	text := s.tr.TF("findfiles_done", map[string]any{"Matches": s.plural("findfiles_matches", n), "Files": s.plural("findfiles_files", files)})
	if skipped > 0 {
		text = s.pluralWith("findfiles_done_skipped", skipped, map[string]any{"Matches": s.plural("findfiles_matches", n), "Files": s.plural("findfiles_files", files), "Skipped": skipped})
	}
	s.bulkToast(text)
	s.startFiles() // list what is left
}

// ---- one match, one file ----

// replaceHit replaces the match of a row of the results (the replacement of
// the bar) and selects the next match. The file is read again: a match that is
// no longer there is not replaced.
func (s *state) replaceHit(r ffRow) {
	f := &s.fb.ff
	tpl := s.fb.tpl
	if tpl == nil || f.applying || r.hit < 0 || r.file < 0 || r.file >= len(f.files) || !f.m.SameAs(s.fb.m) {
		return
	}
	fr := f.files[r.file]
	if r.hit >= len(fr.Hits) {
		return
	}
	h := fr.Hits[r.hit]
	u := s.beginBulk("matches", f.root, true)
	n := 0 // length of the replacement
	var err error
	if od := s.ffDocs()(fr); od != nil {
		n, err = replaceHitInDoc(od, tpl, h.Start, h.End)
		if err == nil {
			u.addDoc(od)
		}
	} else {
		var before []byte
		before, _ = search.ReadRaw(f.root, fr.Rel)
		n, err = search.ReplaceHit(f.root, tpl, fr.Rel, h.Start, h.End)
		if err == nil {
			if after, e := search.ReadRaw(f.root, fr.Rel); e == nil && before != nil {
				u.addFile(fr.Rel, before, search.Sum(after))
			} else {
				u.lost++
			}
		}
	}
	if errors.Is(err, search.ErrReadOnly) {
		// As Replace All and the per-file replace: a read-only file is left alone.
		s.status = s.tr.TF("findfiles_file_readonly", map[string]any{"Name": fr.Rel})
		s.startFiles()
		return
	}
	if err != nil {
		s.status = s.tr.T("findfiles_hit_stale")
		s.startFiles()
		return
	}
	s.status = s.tr.T("findfiles_hit_done")
	s.startFiles()
	f.want = &ffPos{rel: fr.Rel, line: h.Line, col: h.Col + n}
}

// replaceHitInDoc replaces the one match at [start,end) of an open buffer as
// one undo step and returns the length of the text put in.
func replaceHitInDoc(od *openDoc, t *search.Template, start, end int) (int, error) {
	data := od.doc.Buf.Bytes()
	rs, _ := t.ReplaceAll(data)
	for _, r := range rs {
		if r.Start == start && r.End == end {
			od.ed.ReplaceSpans([]search.Replacement{r})
			return len(r.Text), nil
		}
	}
	return 0, search.ErrStaleMatch
}

// replaceFileHits replaces every match of one file of the results.
func (s *state) replaceFileHits(r ffRow) {
	f := &s.fb.ff
	tpl := s.fb.tpl
	if tpl == nil || f.applying || r.file < 0 || r.file >= len(f.files) || !f.m.SameAs(s.fb.m) {
		return
	}
	fr := f.files[r.file]
	u := s.beginBulk("matches", f.root, true)
	n := 0
	readOnly := false
	if od := s.ffDocs()(fr); od != nil {
		od.ed.ClearFindScope()
		if n = od.ed.ReplaceAll(tpl); n > 0 {
			u.addDoc(od)
		}
	} else {
		before, _ := search.ReadRaw(f.root, fr.Rel)
		outs := search.ReplaceInFiles(context.Background(), f.root, tpl, []string{fr.Rel})
		// A read-only file is left alone here too, as in Replace All; say why.
		readOnly = len(outs) == 1 && errors.Is(outs[0].Skipped, search.ErrReadOnly)
		if len(outs) == 1 && outs[0].Skipped == nil && outs[0].Replaced > 0 {
			n = outs[0].Replaced
			if after, e := search.ReadRaw(f.root, fr.Rel); e == nil && before != nil {
				u.addFile(fr.Rel, before, search.Sum(after))
			} else {
				u.lost++
			}
		}
	}
	if readOnly {
		s.status = s.tr.TF("findfiles_file_readonly", map[string]any{"Name": fr.Rel})
		s.startFiles()
		return
	}
	s.status = s.tr.TF("findfiles_file_done", map[string]any{"Matches": s.plural("findfiles_matches", n), "Name": fr.Rel})
	s.startFiles()
}

// selectWanted moves the selection to the match after the one just replaced,
// when a search that follows a single replacement is done.
func (s *state) selectWanted() {
	f := &s.fb.ff
	w := f.want
	if w == nil || !f.st.Done {
		return
	}
	f.want = nil
	pick := -1
	for i, r := range f.rows {
		if r.hit < 0 {
			continue
		}
		fr := f.files[r.file]
		h := fr.Hits[r.hit]
		if fr.Rel == w.rel && (h.Line > w.line || h.Line == w.line && h.Col >= w.col) {
			pick = i
			break
		}
	}
	if pick < 0 { // nothing later in that file: the first match of the next files
		seen := false
		for i, r := range f.rows {
			if r.hit < 0 {
				seen = seen || f.files[r.file].Rel == w.rel
				continue
			}
			if seen && f.files[r.file].Rel != w.rel {
				pick = i
				break
			}
		}
	}
	if pick >= 0 {
		f.sel = pick
		s.revealRow(pick)
	}
}

// replaceRow is the Mod+Enter of the results: the selected match is replaced,
// or all the matches of the selected file.
func (s *state) replaceRow(r ffRow) {
	if r.hit < 0 {
		s.replaceFileHits(r)
		return
	}
	s.replaceHit(r)
}
