package ui

import (
	"bytes"
	"path/filepath"
	"unicode/utf8"

	"pagezero/internal/fsutil"
	"pagezero/internal/problems"
)

// maxProblemCol bounds the line prefix looked at for a column.
const maxProblemCol = 1 << 16

// problemColKey keys the columns read from disk files.
type problemColKey struct {
	file      string
	line, col int
}

// charCol is the 1-based character column of the 1-based byte column col in
// a line whose bytes up to the column are prefix. A column past the prefix,
// or an invalid prefix, counts the bytes that are left as one character each.
func charCol(prefix []byte, col int) int {
	if col <= 1 {
		return col
	}
	n := col - 1
	if n > len(prefix) {
		return col - len(prefix) + utf8.RuneCount(prefix)
	}
	return utf8.RuneCount(prefix[:n]) + 1
}

// displayProblem is p with its column in characters. Diagnostic.Col is a byte
// offset by design (the caret jump uses it as one); this is for showing it:
// "ą" is one column, not two. A file that cannot be read keeps the byte
// column.
func (s *state) displayProblem(p problems.Problem) problems.Problem {
	if p.Col <= 1 || p.Line <= 0 || p.Col > maxProblemCol || p.File == "" {
		return p
	}
	abs, ok := s.scriptProblemPath(p)
	if !ok {
		abs, ok = s.snippetProblemPath(p)
	}
	if !ok {
		abs, ok = s.macroProblemPath(p)
	}
	if !ok {
		if s.ws.Project == nil {
			return p
		}
		var err error
		if abs, err = s.ws.Project.Resolve(p.File); err != nil {
			return p
		}
	}
	abs = filepath.Clean(abs)
	for _, d := range s.docs {
		if d.doc.Path != "" && filepath.Clean(d.doc.Path) == abs {
			buf := d.doc.Buf
			if p.Line > buf.Lines() {
				return p
			}
			start := buf.LineStart(p.Line - 1)
			end := min(buf.LineEnd(p.Line-1), start+p.Col-1)
			p.Col = charCol(buf.Slice(start, end, nil), p.Col)
			return p
		}
	}
	k := problemColKey{abs, p.Line, p.Col}
	if c, ok := s.probCols[k]; ok {
		p.Col = c
		return p
	}
	c := p.Col
	if b, err := fsutil.ReadCapped(abs, 4<<20); err == nil {
		c = charCol(linePrefix(b, p.Line, p.Col), p.Col)
	}
	if s.probCols == nil || len(s.probCols) >= 512 {
		s.probCols = map[problemColKey]int{}
	}
	s.probCols[k] = c
	p.Col = c
	return p
}

// linePrefix is the first col-1 bytes of the 1-based line of b.
func linePrefix(b []byte, line, col int) []byte {
	for ; line > 1; line-- {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			return nil
		}
		b = b[i+1:]
	}
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		b = b[:i]
	}
	return b[:min(len(b), col-1)]
}
