package debuginfo

import (
	"pagezero/internal/lang/basic"
	"pagezero/internal/lang/sbasic"
)

// basicRange returns the address range of a tokenized BASIC line.
func basicRange(l basic.LineInfo) (start, end uint32, ok bool) {
	if l.Size <= 0 {
		return 0, 0, false
	}
	start = uint32(l.Address)
	return start, min(start+uint32(l.Size), 0x10000), true
}

// AddBasic records the lines of a BASIC V2 program tokenized from the source
// file `file`: the bytes of each BASIC line (link, number, tokens, terminator)
// belong to the source line it came from, and Loc.Basic carries the BASIC line
// number. lines is the table basic.Tokenize returns.
func (b *Builder) AddBasic(file string, lines []basic.LineInfo) {
	first, last := uint32(0x10000), uint32(0)
	for _, l := range lines {
		start, end, ok := basicRange(l)
		if !ok {
			continue
		}
		if b.AddLine(Line{File: file, Line: l.SourceLine + 1, Start: start, End: end, Basic: l.Number}) {
			first, last = min(first, start), max(last, end)
		}
	}
	if last > first {
		b.AddSegment(Segment{Name: "BASIC", Start: first, Size: last - first})
	}
}

// AddSBasic records the lines of a structured BASIC (.sbas) program: the
// BASIC lines that basic.Tokenize made from the compiler's numbered listing
// (lines) are mapped through the compiler's source map (res) to the .sbas
// files and lines they came from. One BASIC line can hold several source
// lines; every one of them gets the BASIC line's address range, and the
// first one is what LineAt reports.
func (b *Builder) AddSBasic(res *sbasic.Result, lines []basic.LineInfo) {
	if res == nil {
		return
	}
	byNumber := make(map[int]int, len(res.Lines))
	for i, l := range res.Lines {
		if _, dup := byNumber[l.Number]; !dup {
			byNumber[l.Number] = i
		}
	}
	first, last := uint32(0x10000), uint32(0)
	for _, l := range lines {
		start, end, ok := basicRange(l)
		if !ok {
			continue
		}
		i, ok := byNumber[l.Number]
		if !ok {
			continue
		}
		var seen [4]sbasic.Part // few parts per line: a linear scan beats a map
		n := 0
	parts:
		for _, p := range res.Lines[i].Parts {
			for _, q := range seen[:n] {
				if q.File == p.File && q.Line == p.Line {
					continue parts
				}
			}
			if n < len(seen) {
				seen[n] = p
				n++
			}
			if b.AddLine(Line{File: p.File, Line: p.Line, Start: start, End: end, Basic: l.Number}) {
				first, last = min(first, start), max(last, end)
			}
		}
	}
	if last > first {
		b.AddSegment(Segment{Name: "BASIC", Start: first, Size: last - first})
	}
}
