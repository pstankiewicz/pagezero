package ui

import (
	"pagezero/internal/editor/view"
	"pagezero/internal/toolchain"
)

// buildSquiggles underlines the errors and warnings of the last build in the
// files that are open, so the places the Problems panel lists are marked in
// the editor too. They end when the next build replaces them or when the
// file is edited (the line numbers would no longer be right).
type buildSquiggles struct {
	docs map[*openDoc]*buildSqDoc
}

type buildSqDoc struct {
	ver   uint64 // the text version the build's lines belong to
	lines map[int][]view.Squiggle
}

// set replaces the underlines with those of a build's diagnostics.
func (b *buildSquiggles) set(s *state, diags []toolchain.Diagnostic) {
	b.docs = nil
	for _, od := range s.docs {
		rel := s.relPath(od)
		if rel == "" {
			continue
		}
		var d *buildSqDoc
		buf := od.doc.Buf
		for _, x := range diags {
			if x.File != rel || x.Line <= 0 || x.Line > buf.Lines() || x.Key != "" ||
				(x.Severity != toolchain.Error && x.Severity != toolchain.Warning) {
				continue
			}
			if d == nil {
				d = &buildSqDoc{ver: buf.Version(), lines: map[int][]view.Squiggle{}}
			}
			sq := view.SquiggleError
			if x.Severity == toolchain.Warning {
				sq = view.SquiggleWarning
			}
			start, end := 0, -1 // no column: the whole line
			if x.Col > 0 {
				start = x.Col - 1
				ls := buf.LineStart(x.Line - 1)
				line := buf.Slice(ls, buf.LineEnd(x.Line-1), nil)
				end = start
				for end < len(line) && line[end] != ' ' && line[end] != '\t' && line[end] != ',' && line[end] != ')' {
					end++
				}
			}
			d.lines[x.Line-1] = append(d.lines[x.Line-1], view.Squiggle{Start: start, End: end, Severity: sq})
		}
		if d != nil {
			if b.docs == nil {
				b.docs = map[*openDoc]*buildSqDoc{}
			}
			b.docs[od] = d
		}
	}
}

// forget drops the underlines of a document that was closed, so the map does
// not keep its buffer and view alive.
func (b *buildSquiggles) forget(od *openDoc) { delete(b.docs, od) }

// squiggles adds the build's underlines of a line of a document.
func (b *buildSquiggles) squiggles(s *state, od *openDoc, line int, dst []view.Squiggle) []view.Squiggle {
	d := b.docs[od]
	if d == nil {
		return dst
	}
	if d.ver != od.doc.Buf.Version() {
		delete(b.docs, od)
		return dst
	}
	// The checks of the editor may underline the same place already.
	for _, q := range d.lines[line] {
		dup := false
		for _, o := range dst {
			if o.Severity == q.Severity {
				dup = true
			}
		}
		if !dup {
			dst = append(dst, q)
		}
	}
	return dst
}
