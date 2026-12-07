package source

import (
	"strings"
)

// blankCComments returns s with comments replaced by spaces of the same
// length (so offsets stay valid). It reports false for an unclosed comment
// and for a string or character literal, which a declaration head does not
// have.
func blankCComments(s string) ([]byte, bool) {
	out := []byte(s)
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '"' || c == '\'':
			return nil, false
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			e := strings.Index(s[i+2:], "*/")
			if e < 0 {
				return nil, false
			}
			end := i + 2 + e + 2
			for k := i; k < end; k++ {
				if out[k] != '\n' {
					out[k] = ' '
				}
			}
			i = end
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			e := strings.IndexByte(s[i:], '\n')
			end := len(s)
			if e >= 0 {
				end = i + e
			}
			for k := i; k < end; k++ {
				out[k] = ' '
			}
			i = end
		default:
			i++
		}
	}
	return out, true
}

type cHead struct {
	declStart          int // where the declaration starts
	declared           int // -1 for []
	sizeStart, sizeEnd int // the digits of the size, -1 if none
	name               string
}

func isIdent(s string) bool {
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isWordByte(s[i]) || s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// cHeader reads the declaration of the array whose "{" is at brace: it must
// end in "name[N] = " or "name[] = " after the previous ";", "}" or "{".
func cHeader(text string, brace int) (cHead, bool) {
	lo := max(0, brace-maxCHeader)
	stop := -1
	for _, c := range []byte{';', '}', '{'} {
		if i := strings.LastIndexByte(text[lo:brace], c); i >= 0 && lo+i > stop {
			stop = lo + i
		}
	}
	if stop < 0 && lo > 0 {
		return cHead{}, false
	}
	base := stop + 1
	head, ok := blankCComments(text[base:brace])
	if !ok {
		return cHead{}, false
	}
	// preprocessor lines are not part of the declaration
	for ls := 0; ls < len(head); {
		le := len(head)
		if i := strings.IndexByte(string(head[ls:]), '\n'); i >= 0 {
			le = ls + i
		}
		k := ls
		for k < le && (head[k] == ' ' || head[k] == '\t') {
			k++
		}
		if k < le && head[k] == '#' {
			for j := ls; j < le; j++ {
				head[j] = ' '
			}
		}
		ls = le + 1
	}
	end := len(head)
	for end > 0 && isSpaceByte(head[end-1]) {
		end--
	}
	if end == 0 || head[end-1] != '=' {
		return cHead{}, false
	}
	end--
	for end > 0 && isSpaceByte(head[end-1]) {
		end--
	}
	if end == 0 || head[end-1] != ']' {
		return cHead{}, false
	}
	closeB := end - 1
	open := strings.LastIndexByte(string(head[:closeB]), '[')
	if open < 0 {
		return cHead{}, false
	}
	h := cHead{declStart: base, declared: -1, sizeStart: -1, sizeEnd: -1}
	a, b := trimBlanks(string(head), open+1, closeB)
	if a < b {
		size := string(head[a:b])
		if !isDigits(size, 10) || len(size) > 6 {
			return cHead{}, false
		}
		n := 0
		for i := 0; i < len(size); i++ {
			n = n*10 + int(size[i]-'0')
		}
		h.declared, h.sizeStart, h.sizeEnd = n, base+a, base+b
	}
	words := strings.Fields(strings.ReplaceAll(string(head[:open]), "*", " "))
	if len(words) == 0 {
		return cHead{}, false
	}
	for _, w := range words {
		if !isIdent(w) {
			return cHead{}, false
		}
	}
	h.name = words[len(words)-1]
	return h, true
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// lexCBody reads the initializer after the "{" at from-1: numbers separated
// by commas, comments, an optional trailing comma, up to the "}". It reports
// the position of the "}" and whether a comment spans lines.
func lexCBody(text string, from int) (toks []Token, closeAt int, multiline, ok bool) {
	lim := min(len(text), from+maxCBody)
	needComma := false
	i := from
	for i < lim {
		c := text[i]
		switch {
		case isSpaceByte(c):
			i++
		case c == '/' && i+1 < lim && text[i+1] == '*':
			e := strings.Index(text[i+2:lim], "*/")
			if e < 0 {
				return nil, 0, false, false
			}
			if strings.IndexByte(text[i:i+2+e], '\n') >= 0 {
				multiline = true
			}
			i += 2 + e + 2
		case c == '/' && i+1 < lim && text[i+1] == '/':
			e := strings.IndexByte(text[i:lim], '\n')
			if e < 0 {
				return nil, 0, false, false
			}
			i += e
		case c == ',':
			if !needComma {
				return nil, 0, false, false
			}
			needComma = false
			i++
		case c == '}':
			return toks, i, multiline, len(toks) > 0
		case c == '{' || c == '"':
			return nil, 0, false, false
		default:
			if needComma {
				return nil, 0, false, false
			}
			j := i
			if c == '\'' {
				j = i + 1
				if j < lim && text[j] == '\\' {
					j += 2
				} else {
					j++
				}
				for j < lim && text[j] != '\'' && text[j] != '\n' && j-i < 8 {
					j++
				}
				if j >= lim || text[j] != '\'' {
					return nil, 0, false, false
				}
				j++
			} else {
				for j < lim && !isCTokenEnd(text[j]) {
					j++
				}
				if j == i {
					return nil, 0, false, false
				}
			}
			v, vok := ParseNumber(text[i:j], true)
			if !vok || len(toks) >= MaxValues {
				return nil, 0, false, false
			}
			toks = append(toks, Token{i, j, byte(v)})
			needComma = true
			i = j
		}
	}
	return nil, 0, false, false
}

func isCTokenEnd(c byte) bool {
	return isSpaceByte(c) || c == ',' || c == '}' || c == '{' || c == '"' || c == '\'' || c == '/'
}

// cArray reads the array whose "{" is at brace.
func cArray(text string, brace int, eol string) (Segment, int, bool) {
	h, ok := cHeader(text, brace)
	if !ok {
		return Segment{}, 0, false
	}
	toks, closeAt, multi, ok := lexCBody(text, brace+1)
	if !ok {
		return Segment{}, 0, false
	}
	var rows []row
	ti := 0
	for ls := brace + 1; ls <= closeAt; {
		le, next := closeAt, closeAt+1
		if i := strings.IndexByte(text[ls:closeAt], '\n'); i >= 0 {
			le, next = ls+i, ls+i+1
		}
		if le > ls && le < closeAt && text[le-1] == '\r' {
			le--
		}
		r := row{start: ls, end: le, num: -1, inline: ls == brace+1}
		for ti < len(toks) && toks[ti].Start < next {
			r.toks = append(r.toks, toks[ti])
			ti++
		}
		r.indent = leadingBlanks(text[ls:le])
		rows = append(rows, r)
		ls = next
	}
	first, last := -1, -1
	for i, r := range rows {
		if len(r.toks) > 0 {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return Segment{}, 0, false
	}
	s := buildSegment(text, rows[first:last+1], h.name, C, eol)
	s.Start, s.End = brace+1, closeAt
	s.Declared, s.DeclStart, s.DeclEnd = h.declared, h.sizeStart, h.sizeEnd
	s.fragile = multi
	return s, h.declStart, true
}

// findC finds the C array around pos (or on the caret's line after it) and
// the arrays declared right before and after it.
func findC(text string, pos int) ([]Segment, int, error) {
	brace := strings.LastIndexByte(text[:pos], '{')
	if brace >= 0 && strings.IndexByte(text[brace:pos], '}') >= 0 {
		brace = -1
	}
	if brace < 0 {
		le := len(text)
		if i := strings.IndexByte(text[pos:], '\n'); i >= 0 {
			le = pos + i
		}
		i := strings.IndexByte(text[pos:le], '{')
		if i < 0 {
			return nil, 0, ErrNoData
		}
		brace = pos + i
	}
	eol := detectEOL(text)
	found, declStart, ok := cArray(text, brace, eol)
	if !ok {
		return nil, 0, ErrNoData
	}
	segs := []Segment{found}
	caret := 0
	// the one before: "}" ";" right before this declaration
	lo := max(0, declStart-maxCGap)
	before := strings.TrimRight(text[lo:declStart], " \t\r\n\v\f")
	if strings.HasSuffix(before, ";") {
		inner := strings.TrimRight(before[:len(before)-1], " \t\r\n\v\f")
		if strings.HasSuffix(inner, "}") {
			closeAt := lo + len(inner) - 1
			from := max(0, closeAt-8*MaxValues)
			if open := strings.LastIndexByte(text[from:closeAt], '{'); open >= 0 {
				if prev, _, ok := cArray(text, from+open, eol); ok && prev.End == closeAt {
					segs = append([]Segment{prev}, segs...)
					caret = 1
				}
			}
		}
	}
	// the one after: "};" then a declaration with "= {"
	afterClose := found.End + 1
	hi := min(len(text), afterClose+maxCGap)
	if i := strings.IndexByte(text[afterClose:hi], ';'); i >= 0 {
		semi := afterClose + i
		if strings.TrimSpace(text[afterClose:semi]) == "" {
			nhi := min(len(text), semi+maxCGap)
			if j := strings.IndexByte(text[semi:nhi], '{'); j >= 0 {
				nxt := semi + j
				gap := text[semi+1 : nxt]
				if !strings.ContainsAny(gap, ";}") {
					if following, ds, ok := cArray(text, nxt, eol); ok && ds == semi+1 {
						segs = append(segs, following)
					}
				}
			}
		}
	}
	return segs, caret, nil
}
