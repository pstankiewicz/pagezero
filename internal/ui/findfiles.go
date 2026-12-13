package ui

import (
	"context"
	"image"
	"os"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/search"
)

// Find in files: the find bar in "files" mode searches the project folder in
// a goroutine (search.Start) and lists the matches grouped by file. A click or
// Enter on a match opens the file at it. With a replacement the list shows each
// line as it will be, and "Replace All" asks first: files open in the editor
// are changed in the editor (one undo step each, not saved), the others are
// rewritten on disk.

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
	activated int

	applying bool
	applyCh  chan []search.Outcome
	cancel   context.CancelFunc
	pending  int // matches replaced in open documents, added to the disk count
	pendingF int

	due time.Time // when the search is run again after an edit (zero: not due)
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

func (s *state) filesHeight(gtx layout.Context) int { return findFileRows * gtx.Dp(findFileRowDp) }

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
	f.run = search.Start(b.m, search.FilesOptions{Root: root, Skip: s.exp.dimDirs, Template: tpl, Globs: globs}, s.wake)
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
	}
	if f.applyCh != nil {
		select {
		case outs := <-f.applyCh:
			f.applyCh, f.applying = nil, false
			s.finishReplaceInFiles(outs)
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
	if i >= f.top+findFileRows {
		f.top = i - findFileRows + 1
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
		s.status = s.tr.TF("error_open", map[string]any{"Name": fr.Rel, "Err": err})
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
			switch ev.Name {
			case key.NameUpArrow:
				f.sel = max(f.sel-1, 0)
			case key.NameDownArrow:
				f.sel = min(f.sel+1, max(n-1, 0))
			case key.NamePageUp:
				f.sel = max(f.sel-findFileRows, 0)
			case key.NamePageDown:
				f.sel = min(f.sel+findFileRows, max(n-1, 0))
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
	f.top = min(max(f.top, 0), max(len(f.rows)-findFileRows, 0))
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
	for i := 0; i < findFileRows && f.top+i < len(f.rows); i++ {
		idx := f.top + i
		r := f.rows[idx]
		y := i * rowH
		row := image.Rect(0, y, size.X, y+rowH)
		if idx == f.sel {
			fill(gtx, row, tok().Selection)
		}
		ty := y + s.vcenter(gtx, findBtnSp, rowH)
		fr := f.files[r.file]
		if r.hit < 0 {
			name := s.tr.TF("findfiles_file", map[string]any{"Name": fr.Rel, "N": fr.Total})
			s.drawText(gtx, image.Pt(pad, ty), name, findBtnSp, tok().Symbol, size.X-2*pad)
			continue
		}
		h := fr.Hits[r.hit]
		x := pad + gtx.Dp(14)
		pos := itoa(h.Line) + ":" + itoa(h.Col)
		x += s.drawText(gtx, image.Pt(x, ty), pos, findBtnSp, tok().TextSecondary, 0) + gtx.Dp(10)
		x += s.drawText(gtx, image.Pt(x, ty), h.Text[:h.Lo], findBtnSp, tok().Text, size.X-x-pad)
		x += s.drawText(gtx, image.Pt(x, ty), h.Text[h.Lo:h.Hi], findBtnSp, tok().Accent, size.X-x-pad)
		x += s.drawText(gtx, image.Pt(x, ty), h.Text[h.Hi:], findBtnSp, tok().Text, size.X-x-pad)
		if h.Preview != "" && x < size.X-pad {
			x += gtx.Dp(8)
			s.drawText(gtx, image.Pt(x, ty), "→ "+h.Preview, findBtnSp, tok().Changed, size.X-x-pad)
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
	for _, fr := range f.files {
		if s.docByPath(fr.Path) != nil {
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
	var disk []string
	for _, fr := range f.files {
		if od := s.docByPath(fr.Path); od != nil {
			od.ed.ClearFindScope()
			if n := od.ed.ReplaceAll(tpl); n > 0 {
				f.pending += n
				f.pendingF++
			}
			continue
		}
		disk = append(disk, fr.Rel)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan []search.Outcome, 1)
	f.applying, f.applyCh, f.cancel = true, ch, cancel
	root, wake := f.root, s.wake
	go func() {
		defer func() { _ = recover() }()
		ch <- search.ReplaceInFiles(ctx, root, tpl, disk)
		wake()
	}()
}

func (s *state) finishReplaceInFiles(outs []search.Outcome) {
	f := &s.fb.ff
	n, files, skipped := f.pending, f.pendingF, 0
	for _, o := range outs {
		if o.Skipped != nil {
			skipped++
		} else if o.Replaced > 0 {
			n += o.Replaced
			files++
		}
	}
	s.status = s.tr.TF("findfiles_done", map[string]any{"Matches": n, "Files": files})
	if skipped > 0 {
		s.status = s.tr.TF("findfiles_done_skipped", map[string]any{"Matches": n, "Files": files, "Skipped": skipped})
	}
	s.startFiles() // list what is left
}
