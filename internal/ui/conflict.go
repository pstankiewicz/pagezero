package ui

import (
	"sort"

	"pagezero/internal/conflict"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/view"
)

// The merge conflict lens: the blocks of conflict markers of a file get the
// chips Accept Current, Accept Incoming and Accept Both after the <<<<<<<
// line, and the commands next and previous conflict go from block to block.
// The blocks are found by one linear scan of the text and kept for one
// version of it.

// maxConflictScan bounds the size of a text that is scanned for markers.
const maxConflictScan = 16 << 20

// conflictsOf returns the blocks of a document; the scan runs again only
// when the text changed.
func (s *state) conflictsOf(od *openDoc) []conflict.Block {
	if od == nil || od.ed == nil || od.doc == nil || od.prg != nil {
		return nil
	}
	buf := od.doc.Buf
	if ver := buf.Version(); od.conflSeen && od.conflVer == ver {
		return od.conflBlocks
	} else {
		od.conflVer, od.conflSeen = ver, true
	}
	od.conflBlocks = nil
	if buf.Len() > maxConflictScan || buf.Len() < 7*3 {
		return nil
	}
	od.conflBlocks = conflict.Scan(buf.Bytes())
	return od.conflBlocks
}

// conflictCount is the number of blocks in the shown document.
func (s *state) conflictCount() int {
	if s.cur == nil {
		return 0
	}
	return len(s.conflictsOf(s.cur))
}

// lensFor is the Lens function of a document's views.
func (s *state) lensFor(od *openDoc) func(line int) []string {
	return func(line int) []string {
		bl := s.conflictsOf(od)
		if len(bl) == 0 {
			return nil
		}
		i := sort.Search(len(bl), func(i int) bool { return bl[i].Start >= line })
		if i >= len(bl) || bl[i].Start != line {
			return nil
		}
		return []string{s.tr.T("conflict_current"), s.tr.T("conflict_incoming"), s.tr.T("conflict_both")}
	}
}

// conflictAtCaret finds the block that holds the caret line of the shown
// document.
func (s *state) conflictAtCaret() (conflict.Block, bool) {
	if s.cur == nil || s.ed == nil {
		return conflict.Block{}, false
	}
	line, _ := s.ed.Caret()
	for _, b := range s.conflictsOf(s.cur) {
		if line >= b.Start && line <= b.End {
			return b, true
		}
	}
	return conflict.Block{}, false
}

// conflictStep moves the caret to the start of the next or previous block,
// wrapping around at the ends of the file.
func (s *state) conflictStep(next bool) {
	if s.cur == nil || s.ed == nil {
		return
	}
	bl := s.conflictsOf(s.cur)
	if len(bl) == 0 {
		s.status = s.tr.T("conflict_none")
		return
	}
	line, _ := s.ed.Caret()
	pick := -1
	if next {
		pick = 0
		for i, b := range bl {
			if b.Start > line {
				pick = i
				break
			}
		}
	} else {
		pick = len(bl) - 1
		for i := len(bl) - 1; i >= 0; i-- {
			if bl[i].Start < line {
				pick = i
				break
			}
		}
	}
	buf := s.cur.doc.Buf
	s.ed.SetCaret(buf.LineStart(bl[pick].Start))
	s.focus = true
}

// conflictAcceptAtCaret resolves the block at the caret.
func (s *state) conflictAcceptAtCaret(c conflict.Choice) {
	b, ok := s.conflictAtCaret()
	if !ok {
		s.status = s.tr.T("conflict_none")
		return
	}
	s.conflictResolve(s.cur, s.ed, b, c)
}

// conflictLens handles a click on chip index of the block that starts on
// line.
func (s *state) conflictLens(od *openDoc, ed *view.Editor, line, index int) {
	for _, b := range s.conflictsOf(od) {
		if b.Start == line && index >= 0 && index <= int(conflict.Both) {
			s.conflictResolve(od, ed, b, conflict.Choice(index))
			return
		}
	}
}

// conflictResolve replaces the block with the chosen side as one undo step.
func (s *state) conflictResolve(od *openDoc, ed *view.Editor, b conflict.Block, c conflict.Choice) {
	buf := od.doc.Buf
	start := buf.LineStart(b.Start)
	end := buf.Len()
	if b.End+1 < buf.Lines() {
		end = buf.LineStart(b.End + 1)
	}
	rel := conflict.Block{Start: 0, Base: -1, Mid: b.Mid - b.Start, End: b.End - b.Start}
	if b.Base >= 0 {
		rel.Base = b.Base - b.Start
	}
	text, ok := conflict.Resolve(buf.Slice(start, end, nil), rel, c)
	if !ok {
		return
	}
	if _, err := buf.Edit(start, end, text, buffer.Other); err != nil {
		s.status = s.tr.T("conflict_failed")
		return
	}
	buf.Seal()
	ed.SetCaret(start)
	s.status = s.tr.T("conflict_resolved")
}
