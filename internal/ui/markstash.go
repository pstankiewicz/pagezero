package ui

import (
	"weak"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/ide"
)

// shiftMarkers moves the bookmarks and breakpoints of a document with an
// edit of its text. Those the edit took away with its lines go into the undo
// step of the edit, so that Undo puts them back (see buffer.Stash).
func (s *state) shiftMarkers(od *openDoc, e buffer.Edit) {
	bps := s.shiftBreakpoints(od, e)
	bms := s.shiftBookmarks(od, e)
	if len(bps) == 0 && len(bms) == 0 {
		return
	}
	od.doc.Buf.Stash(&markStash{s: s, od: weak.Make(od), bms: bms, bps: bps})
}

// markStash holds the bookmarks (with their names) and the breakpoints (with
// their conditions, counts, log messages and enabled state) an edit of a
// document dropped, on the lines they had before it. The document is held
// weakly: a closed one is not kept alive by the undo history of a buffer that
// outlives it, and gets nothing back.
type markStash struct {
	s   *state
	od  weak.Pointer[openDoc]
	bms []ide.Bookmark
	bps []ide.Breakpoint
}

// Restore puts the markers back, under the document's name of today (it may
// have been renamed since).
func (m *markStash) Restore() {
	od := m.od.Value()
	if od == nil || od.unEdit == nil {
		return
	}
	if len(m.bms) > 0 {
		if key := m.s.bmKey(od); key != "" {
			list := append([]ide.Bookmark(nil), m.bms...)
			for i := range list {
				list[i].File = key
			}
			m.s.ctl.Bookmarks.Add(list)
		}
	}
	if len(m.bps) > 0 {
		if rel := m.s.relPath(od); rel != "" {
			m.s.ctl.Breakpoints.PutBack(rel, m.bps)
		}
	}
}

// Size is about what the stash holds, for the undo size limit.
func (m *markStash) Size() int {
	n := 64
	for _, b := range m.bms {
		n += 48 + len(b.File) + len(b.Name)
	}
	for _, b := range m.bps {
		n += 200 + len(b.File) + len(b.Condition) + len(b.Log) + len(b.SrcFile) + len(b.Err)
	}
	return n
}
