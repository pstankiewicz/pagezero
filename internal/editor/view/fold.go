package view

import (
	"bytes"
	"sort"
	"strconv"
	"weak"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/fold"
)

// Code folding.
//
// The fold state is a list of collapsed regions, sorted by header line. A
// collapsed region hides the lines after its header up to its end; the
// header stays on screen and shows a "…" marker. Regions are found on demand
// by package fold, never for the whole text unless asked (fold all), so
// typing in a large file does not pay for folding.
//
// Folds are tied to lines: a buffer change listener shifts them when lines
// are inserted or removed above them (as breakpoints move), and drops a fold
// when an edit reaches into its hidden lines.

// hiddenRange is a run of hidden lines, merged from overlapping folds.
type hiddenRange struct{ s, e int }

// foldState is the collapsed regions and what is derived from them.
type foldState struct {
	regions []fold.Region // collapsed, sorted by Start, unique starts
	manual  []fold.Region // made by hand (Vim's zf), open or collapsed; unique starts
	rules   fold.Rules

	// Derived, valid when ok: the union of the hidden lines, and for each
	// range the number of hidden lines before it.
	ok    bool
	hid   []hiddenRange
	cum   []int
	total int
}

// SetLanguage tells the editor which language the buffer holds (the ID of
// package lang: "asm", "sbasic", "basic", "text"), which selects the fold
// hints. Without it the editor folds by indentation, braces and the
// assembler directives.
func (e *Editor) SetLanguage(id string) {
	e.folds.rules = fold.RulesFor(id)
	e.vim.lang = id
}

// derive rebuilds the hidden ranges.
func (e *Editor) derive() {
	f := &e.folds
	if f.ok {
		return
	}
	f.hid, f.cum, f.total = f.hid[:0], f.cum[:0], 0
	last := e.Buf.Lines() - 1
	for _, r := range f.regions {
		s, en := r.Start+1, min(r.End, last)
		if s > en {
			continue
		}
		if n := len(f.hid); n > 0 && s <= f.hid[n-1].e+1 {
			if en > f.hid[n-1].e {
				f.total += en - f.hid[n-1].e
				f.hid[n-1].e = en
			}
			continue
		}
		f.hid = append(f.hid, hiddenRange{s, en})
		f.cum = append(f.cum, f.total)
		f.total += en - s + 1
	}
	f.ok = true
}

func (e *Editor) invalidateFolds() { e.folds.ok = false }

// hiddenAt returns the hidden range holding line.
func (e *Editor) hiddenAt(line int) (hiddenRange, bool) {
	e.derive()
	h := e.folds.hid
	i := sort.Search(len(h), func(i int) bool { return h[i].e >= line })
	if i < len(h) && h[i].s <= line {
		return h[i], true
	}
	return hiddenRange{}, false
}

// hiddenBefore counts the hidden lines with a number below line.
func (e *Editor) hiddenBefore(line int) int {
	e.derive()
	f := &e.folds
	i := sort.Search(len(f.hid), func(i int) bool { return f.hid[i].e >= line })
	n := f.total
	if i < len(f.hid) {
		n = f.cum[i]
		if f.hid[i].s < line {
			n += line - f.hid[i].s
		}
	}
	return n
}

// visIndex returns how many visible lines come before line.
func (e *Editor) visIndex(line int) int { return line - e.hiddenBefore(line) }

// lineOfVis is the inverse of visIndex for a visible line.
func (e *Editor) lineOfVis(v int) int {
	e.derive()
	f := &e.folds
	k := sort.Search(len(f.hid), func(i int) bool { return f.hid[i].s-f.cum[i] > v })
	if k < len(f.hid) {
		return v + f.cum[k]
	}
	return v + f.total
}

// visTotal returns the number of visible lines.
func (e *Editor) visTotal() int {
	e.derive()
	return max(e.Buf.Lines()-e.folds.total, 1)
}

// nextVisible returns the visible line after line; it can be Lines().
func (e *Editor) nextVisible(line int) int {
	n := line + 1
	if r, ok := e.hiddenAt(n); ok {
		return r.e + 1
	}
	return n
}

// prevVisible returns the visible line before line, -1 for none.
func (e *Editor) prevVisible(line int) int {
	p := line - 1
	if r, ok := e.hiddenAt(p); ok {
		return r.s - 1
	}
	return p
}

// foldIndex returns the index of the fold whose header is line.
func (e *Editor) foldIndex(line int) (int, bool) {
	r := e.folds.regions
	i := sort.Search(len(r), func(i int) bool { return r[i].Start >= line })
	return i, i < len(r) && r[i].Start == line
}

// IsFolded reports whether the region that starts on line (0-based) is
// collapsed.
func (e *Editor) IsFolded(line int) bool {
	_, ok := e.foldIndex(line)
	return ok
}

// FoldMarker is the text of the marker after a collapsed header: an ellipsis
// and the number of lines the fold hides.
func (e *Editor) FoldMarker(line int) string {
	if i, ok := e.foldIndex(line); ok {
		return "… " + strconv.Itoa(e.folds.regions[i].End-e.folds.regions[i].Start)
	}
	return "…"
}

// FoldComments collapses every run of two or more comment lines (starting
// with ";" or "//" after blanks) and returns how many folds it made.
func (e *Editor) FoldComments() int {
	var buf []byte
	n, start := 0, -1
	end := func(last int) {
		if start >= 0 && last > start {
			e.addFold(fold.Region{Start: start, End: last})
			n++
		}
		start = -1
	}
	lines := e.Buf.Lines()
	for i := 0; i < lines; i++ {
		buf = e.Buf.Line(i, buf[:0])
		t := bytes.TrimLeft(buf, " \t")
		if len(t) > 0 && (t[0] == ';' || bytes.HasPrefix(t, []byte("//"))) {
			if start < 0 {
				start = i
			}
			continue
		}
		end(i - 1)
	}
	end(lines - 1)
	if n > 0 {
		e.foldsChanged()
	}
	return n
}

// Foldable reports whether a region starts on line (cheap, for markers).
func (e *Editor) Foldable(line int) bool {
	if _, ok := e.manualAt(line); ok {
		return true
	}
	return e.IsFolded(line) || fold.Foldable(e.Buf, e.folds.rules, line)
}

// manualAt returns the fold made by hand whose header is line.
func (e *Editor) manualAt(line int) (fold.Region, bool) {
	for _, r := range e.folds.manual {
		if r.Start == line {
			return r, true
		}
	}
	return fold.Region{}, false
}

// regionAt returns the region that starts on line: a fold made by hand wins
// over one the rules find.
func (e *Editor) regionAt(line int) (fold.Region, bool) {
	if r, ok := e.manualAt(line); ok {
		return r, true
	}
	return fold.RegionAt(e.Buf, e.folds.rules, line)
}

// CreateFold makes a fold of the lines l1 to l2 (0-based) by hand and
// collapses it, as Vim's zf does. A fold needs a header and a hidden line,
// so l2 must be below l1. It reports whether the fold was made.
func (e *Editor) CreateFold(l1, l2 int) bool {
	if l1 > l2 {
		l1, l2 = l2, l1
	}
	l2 = min(l2, e.Buf.Lines()-1)
	if l1 < 0 || l2 <= l1 {
		return false
	}
	r := fold.Region{Start: l1, End: l2}
	replaced := false
	for i := range e.folds.manual {
		if e.folds.manual[i].Start == l1 {
			e.folds.manual[i], replaced = r, true
		}
	}
	if !replaced {
		if len(e.folds.manual) >= maxManualFolds {
			return false
		}
		e.folds.manual = append(e.folds.manual, r)
	}
	e.addFold(r)
	e.foldsChanged()
	return true
}

// maxManualFolds bounds the folds made by hand.
const maxManualFolds = 10000

// DeleteFold deletes the fold made by hand that starts on line or, when
// there is none, the innermost one around it (Vim's zd).
func (e *Editor) DeleteFold(line int) bool {
	best := -1
	for i, r := range e.folds.manual {
		if r.Start == line {
			best = i
			break
		}
		if r.Start < line && line <= r.End && (best < 0 || r.Start > e.folds.manual[best].Start) {
			best = i
		}
	}
	if best < 0 {
		return false
	}
	start := e.folds.manual[best].Start
	e.folds.manual = append(e.folds.manual[:best], e.folds.manual[best+1:]...)
	if i, ok := e.foldIndex(start); ok {
		e.folds.regions = append(e.folds.regions[:i], e.folds.regions[i+1:]...)
	}
	e.foldsChanged()
	return true
}

// DeleteAllFolds deletes every fold made by hand (Vim's zE).
func (e *Editor) DeleteAllFolds() {
	if len(e.folds.manual) == 0 {
		return
	}
	for _, m := range e.folds.manual {
		if i, ok := e.foldIndex(m.Start); ok {
			e.folds.regions = append(e.folds.regions[:i], e.folds.regions[i+1:]...)
		}
	}
	e.folds.manual = e.folds.manual[:0]
	e.foldsChanged()
}

func (e *Editor) addFold(r fold.Region) {
	i, ok := e.foldIndex(r.Start)
	if ok {
		e.folds.regions[i] = r
		return
	}
	e.folds.regions = append(e.folds.regions, fold.Region{})
	copy(e.folds.regions[i+1:], e.folds.regions[i:])
	e.folds.regions[i] = r
}

// foldsChanged settles the view after the folds changed: the top line and
// the carets must be on visible lines.
func (e *Editor) foldsChanged() {
	e.invalidateFolds()
	e.pullOutOfFolds()
	if r, ok := e.hiddenAt(e.top); ok {
		e.setTop(r.s - 1)
	}
	e.mm.dirty = true
	e.ensureVisible()
}

// pullOutOfFolds moves carets that are in hidden lines to the end of the
// header line of their fold.
func (e *Editor) pullOutOfFolds() {
	moved := false
	fix := func(off int) int {
		line, _ := e.Buf.LineOf(off)
		if r, ok := e.hiddenAt(line); ok {
			moved = true
			return e.Buf.LineEnd(r.s - 1)
		}
		return off
	}
	for i := range e.carets {
		c := &e.carets[i]
		c.anchor, c.head = fix(c.anchor), fix(c.head)
		if moved {
			c.pref = -1
		}
	}
	if moved {
		e.normalize()
	}
}

// Fold collapses the region that starts on line (0-based) and reports
// whether there is one.
func (e *Editor) Fold(line int) bool {
	if e.IsFolded(line) {
		return true
	}
	r, ok := e.regionAt(line)
	if !ok {
		return false
	}
	e.addFold(r)
	e.foldsChanged()
	return true
}

// Unfold expands the fold whose header is line.
func (e *Editor) Unfold(line int) bool {
	i, ok := e.foldIndex(line)
	if !ok {
		return false
	}
	e.folds.regions = append(e.folds.regions[:i], e.folds.regions[i+1:]...)
	e.foldsChanged()
	return true
}

// ToggleFold folds or unfolds the region that starts on line.
func (e *Editor) ToggleFold(line int) bool {
	if e.IsFolded(line) {
		return e.Unfold(line)
	}
	return e.Fold(line)
}

// RevealLine unfolds every fold that hides line.
func (e *Editor) RevealLine(line int) {
	if _, ok := e.hiddenAt(line); !ok {
		return
	}
	keep := e.folds.regions[:0]
	for _, r := range e.folds.regions {
		if r.Start < line && line <= r.End {
			continue
		}
		keep = append(keep, r)
	}
	e.folds.regions = keep
	e.invalidateFolds()
	e.mm.dirty = true
}

// FoldAll collapses every region of the text.
func (e *Editor) FoldAll() {
	all := fold.Regions(e.Buf, e.folds.rules)
	if len(e.folds.manual) > 0 {
		// The folds made by hand come first, so they win over a region of
		// the rules with the same header.
		all = append(append([]fold.Region(nil), e.folds.manual...), all...)
		sort.SliceStable(all, func(i, j int) bool { return all[i].Start < all[j].Start })
	}
	// Regions are sorted with the outermost first; keep one per header.
	out := e.folds.regions[:0]
	for _, r := range all {
		if n := len(out); n > 0 && out[n-1].Start == r.Start {
			continue
		}
		out = append(out, r)
	}
	e.folds.regions = out
	e.foldsChanged()
}

// UnfoldAll expands every fold.
func (e *Editor) UnfoldAll() {
	e.folds.regions = e.folds.regions[:0]
	e.foldsChanged()
}

// FoldCaret folds the region at the primary caret: the one that starts on
// its line, or when that is folded already or there is none, the innermost
// region around it.
func (e *Editor) FoldCaret() {
	line, _ := e.Caret()
	if !e.IsFolded(line) && e.Fold(line) {
		return
	}
	e.FoldAround(line)
}

// FoldAround collapses the innermost region around line that is not folded
// yet, and reports whether there was one.
func (e *Editor) FoldAround(line int) bool {
	best, found := fold.Region{}, false
	consider := func(r fold.Region) {
		if r.Start < line && line <= r.End && (!found || r.Start > best.Start) && !e.IsFolded(r.Start) {
			best, found = r, true
		}
	}
	for _, r := range fold.Regions(e.Buf, e.folds.rules) {
		consider(r)
	}
	for _, r := range e.folds.manual {
		consider(r)
	}
	if found {
		e.addFold(best)
		e.foldsChanged()
	}
	return found
}

// UnfoldCaret expands the fold on the caret's line.
func (e *Editor) UnfoldCaret() {
	line, _ := e.Caret()
	e.Unfold(line)
}

// FoldedLines returns the header lines (0-based, ascending) of the collapsed
// regions, for saving with the session.
func (e *Editor) FoldedLines() []int {
	out := make([]int, len(e.folds.regions))
	for i, r := range e.folds.regions {
		out[i] = r.Start
	}
	return out
}

// SetFoldedLines collapses the regions that start on the given lines and
// expands all others. Lines without a region are ignored, so a saved state
// of a file that changed on disk is harmless.
func (e *Editor) SetFoldedLines(lines []int) {
	e.folds.regions = e.folds.regions[:0]
	if len(lines) > 8 {
		byStart := map[int]fold.Region{}
		for _, r := range fold.Regions(e.Buf, e.folds.rules) {
			if _, ok := byStart[r.Start]; !ok {
				byStart[r.Start] = r
			}
		}
		for _, l := range lines {
			if r, ok := byStart[l]; ok {
				e.addFold(r)
			}
		}
	} else {
		for _, l := range lines {
			if r, ok := e.regionAt(l); ok {
				e.addFold(r)
			}
		}
	}
	e.foldsChanged()
}

// shiftFolds moves the folds with an edit, or drops those the edit reaches.
// A fold made by hand grows and shrinks with edits in its hidden lines. The
// dropped folds go into the edit's undo step (see buffer.Stash), so Undo
// brings them back.
func (e *Editor) shiftFolds(ed buffer.Edit) {
	if len(e.folds.regions) == 0 && len(e.folds.manual) == 0 || ed.Removed == 0 && ed.Inserted == 0 {
		return
	}
	var st foldStash
	if ed.Moved {
		e.moveFolds(ed, &st)
	} else {
		e.shiftFoldsBy(ed, &st)
	}
	e.invalidateFolds()
	if len(st.regions) > 0 || len(st.manual) > 0 {
		st.ed, st.buf = weak.Make(e), e.Buf
		e.Buf.Stash(&st)
	}
}

func (e *Editor) shiftFoldsBy(ed buffer.Edit, st *foldStash) {
	L, R := ed.Line, ed.Removed
	delta := ed.Inserted - R
	// below says a line is after the edit and only moves with it. When the
	// edit took out whole lines, the line after them is untouched.
	below := func(l int) bool { return l > L+R || l == L && ed.LineStart || l == L+R && ed.WholeLines }
	// last is the last line the edit touches.
	last := L + R
	if ed.WholeLines {
		last--
	}
	keep := e.folds.regions[:0]
	for _, r := range e.folds.regions {
		switch {
		case r.End < L: // above the edit
		case below(r.Start): // below it, or pushed down by it
			r.Start += delta
			r.End += delta
		default: // the edit is in the header or the hidden lines
			st.regions = append(st.regions, r)
			continue
		}
		keep = append(keep, r)
	}
	e.folds.regions = keep
	keep = e.folds.manual[:0]
	for _, r := range e.folds.manual {
		switch {
		case r.End < L:
		case below(r.Start):
			r.Start += delta
			r.End += delta
		case r.Start < L && last <= r.End && r.End+delta > r.Start:
			r.End += delta // the edit is in the body: the fold grows or shrinks
		default:
			st.manual = append(st.manual, r)
			continue
		}
		keep = append(keep, r)
	}
	e.folds.manual = keep
}

// moveFolds takes the folds along with lines that moved (Move Line Up or
// Down, Vim's :m). A fold whose lines no longer stay together (one part
// moved, the other did not) is dropped.
func (e *Editor) moveFolds(ed buffer.Edit, st *foldStash) {
	keep := e.folds.regions[:0]
	for _, r := range e.folds.regions {
		s, t, ok := ed.MovedRange(r.Start, r.End)
		if !ok {
			st.regions = append(st.regions, r)
			continue
		}
		r.Start, r.End = s, t
		keep = append(keep, r)
	}
	sort.Slice(keep, func(i, j int) bool { return keep[i].Start < keep[j].Start })
	e.folds.regions = keep
	keep = e.folds.manual[:0]
	for _, r := range e.folds.manual {
		s, t, ok := ed.MovedRange(r.Start, r.End)
		if !ok {
			st.manual = append(st.manual, r)
			continue
		}
		r.Start, r.End = s, t
		keep = append(keep, r)
	}
	e.folds.manual = keep
}

// foldStash is the folds an edit dropped, with their lines before it: the
// collapsed ones and those made by hand. The editor is held weakly, so a
// closed view is not kept alive by the undo history of its buffer.
type foldStash struct {
	ed              weak.Pointer[Editor]
	buf             *buffer.Buffer // the buffer whose history holds the stash
	regions, manual []fold.Region
}

// Restore puts the folds back: a fold made by hand where there is none with
// the same header, and the collapsed state where the line is not collapsed.
func (st *foldStash) Restore() {
	e := st.ed.Value()
	if e == nil || e.unlisten == nil || e.Buf != st.buf {
		return
	}
	last := e.Buf.Lines() - 1
	for _, r := range st.manual {
		if _, ok := e.manualAt(r.Start); !ok && r.Start < r.End && r.End <= last && len(e.folds.manual) < maxManualFolds {
			e.folds.manual = append(e.folds.manual, r)
		}
	}
	for _, r := range st.regions {
		if _, ok := e.foldIndex(r.Start); !ok && r.Start < r.End && r.End <= last {
			e.addFold(r)
		}
	}
	e.invalidateFolds()
	e.mm.dirty = true
}

// Size is about what the stash holds, for the undo size limit.
func (st *foldStash) Size() int { return 48 + 24*(len(st.regions)+len(st.manual)) }

// foldW is the width of the fold marker column.
func (e *Editor) foldColW() int { return e.lineH * 7 / 10 }

// drawFoldMarker draws the marker of a header line at pixel row y: a
// triangle that points right when the fold is collapsed and down when it
// could be.
func (e *Editor) drawFoldMarker(gtx layout.Context, collapsed bool, y int) {
	w := e.foldColW()
	x0 := float32(e.gutterW - w)
	r := float32(w) * 0.28
	cx, cy := x0+float32(w)/2, float32(y)+float32(e.lineH)/2
	var path clip.Path
	path.Begin(gtx.Ops)
	if collapsed {
		path.MoveTo(f32.Pt(cx-r*0.6, cy-r))
		path.LineTo(f32.Pt(cx+r*0.8, cy))
		path.LineTo(f32.Pt(cx-r*0.6, cy+r))
	} else {
		path.MoveTo(f32.Pt(cx-r, cy-r*0.6))
		path.LineTo(f32.Pt(cx+r, cy-r*0.6))
		path.LineTo(f32.Pt(cx, cy+r*0.8))
	}
	path.Close()
	c := e.Style.GutterText
	if !collapsed {
		c.A = 0x90
	}
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: path.End()}.Op())
}
