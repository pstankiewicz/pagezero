package source

import (
	"strings"
	"sync"

	"pagezero/internal/m6502"
)

type lineKind int

const (
	kindOther   lineKind = iota
	kindBlank            // empty, or a comment
	kindLabel            // a label alone
	kindData             // byte directive
	kindLabeled          // a label and a byte directive
)

// asmLine is the classification of one source line; offsets are relative to
// the line.
type asmLine struct {
	kind                lineKind
	label               string
	dirAt, dirEnd, head int // directive start and end, first value start
	toks                []Token
	num                 int // BASIC line number, -1 when none
	numStart, numEnd    int
}

var (
	mnemonicsOnce sync.Once
	mnemonics     map[string]bool
)

func isMnemonic(word string) bool {
	mnemonicsOnce.Do(func() {
		mnemonics = make(map[string]bool, 80)
		for i := range m6502.Opcodes {
			if m := m6502.Opcodes[i].Mnemonic; m != "" {
				mnemonics[m] = true
			}
		}
	})
	return mnemonics[strings.ToUpper(word)]
}

// lineBounds returns the start of the line containing pos, its end without
// the line ending, and the start of the next line (-1 at the end of text).
func lineBounds(text string, pos int) (start, end, next int) {
	start = strings.LastIndexByte(text[:pos], '\n') + 1
	i := strings.IndexByte(text[pos:], '\n')
	if i < 0 {
		end, next = len(text), -1
	} else {
		end, next = pos+i, pos+i+1
	}
	if end > start && text[end-1] == '\r' {
		end--
	}
	return start, end, next
}

// codeLen is the length of the line without its comment: ";", and "//" for
// KickAssembler (and for others when the line has no ";").
func codeLen(line string, d Dialect) int {
	cut := strings.IndexByte(line, ';')
	if d == KickAss || cut < 0 {
		if s := strings.Index(line, "//"); s >= 0 && (cut < 0 || s < cut) {
			cut = s
		}
	}
	if cut < 0 {
		return len(line)
	}
	return cut
}

func isLabelStart(c byte) bool {
	return c == '_' || c == '@' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// isLabelWord matches a label token: a start character, word characters, '.'
// and '@', and an optional ":" at the end.
func isLabelWord(s string) bool {
	if s == "" || !isLabelStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if isWordByte(c) || c == '.' || c == '@' {
			continue
		}
		return c == ':' && i == len(s)-1
	}
	return true
}

// isLabelIn says whether word, found in code, is a label: with a colon
// always; without one only at the start of the line and not as an
// instruction or a directive.
func isLabelIn(word, code string) bool {
	if strings.HasSuffix(word, ":") {
		return len(word) > 1
	}
	if code != "" && (code[0] == ' ' || code[0] == '\t' || code[0] == '\v' || code[0] == '\f') || word[0] == '.' {
		return false
	}
	return !isMnemonic(word)
}

func isDirectiveName(n string) bool {
	switch strings.ToLower(n) {
	case "byte", "byt", "by", "08", "8", "db", "char":
		return true
	}
	return false
}

// findDirective finds the first byte directive in code: !byte, !by, !8,
// .byte, .byt, .db, .char, dc.b (case-insensitive), not preceded by a word
// character, '.' or '!' and not followed by a word character or '.'.
func findDirective(code string) (start, end int, ok bool) {
	for i := 0; i < len(code); i++ {
		c := code[i]
		if c != '!' && c != '.' && c != 'd' && c != 'D' {
			continue
		}
		if i > 0 {
			if p := code[i-1]; isWordByte(p) || p == '.' || p == '!' {
				continue
			}
		}
		j := i
		if c == '!' || c == '.' {
			j = i + 1
			for j < len(code) && (isWordByte(code[j]) && code[j] != '_' && code[j] < 0x80) {
				j++
			}
			if !isDirectiveName(code[i+1 : j]) {
				continue
			}
		} else {
			if i+4 > len(code) || !strings.EqualFold(code[i:i+4], "dc.b") {
				continue
			}
			j = i + 4
		}
		if j < len(code) && (isWordByte(code[j]) || code[j] == '.') {
			continue
		}
		return i, j, true
	}
	return 0, 0, false
}

func trimBlanks(s string, from, to int) (int, int) {
	for from < to && (isBlank(s[from]) || s[from] == '\v' || s[from] == '\f' || s[from] == '\r') {
		from++
	}
	for to > from && (isBlank(s[to-1]) || s[to-1] == '\v' || s[to-1] == '\f' || s[to-1] == '\r') {
		to--
	}
	return from, to
}

// parseValueList reads comma-separated numbers from code[from:]. Offsets of
// the tokens are relative to code.
func parseValueList(code string, from int, c bool) ([]Token, bool) {
	var toks []Token
	i := from
	for {
		j := strings.IndexByte(code[i:], ',')
		pe := len(code)
		if j >= 0 {
			pe = i + j
		}
		a, b := trimBlanks(code, i, pe)
		if a == b {
			return nil, false
		}
		v, ok := ParseNumber(code[a:b], c)
		if !ok {
			return nil, false
		}
		toks = append(toks, Token{Start: a, End: b, Value: byte(v)})
		if len(toks) > MaxValues {
			return nil, false
		}
		if j < 0 {
			return toks, true
		}
		i = pe + 1
	}
}

func classifyAsm(line string, d Dialect) asmLine {
	code := line[:codeLen(line, d)]
	if strings.TrimSpace(code) == "" {
		return asmLine{kind: kindBlank, num: -1}
	}
	if ds, de, ok := findDirective(code); ok {
		before := code[:ds]
		toks, ok := parseValueList(code, de, false)
		if !ok {
			return asmLine{}
		}
		a := asmLine{kind: kindData, dirAt: ds, dirEnd: de, toks: toks, head: toks[0].Start, num: -1}
		bt := strings.TrimSpace(before)
		if bt == "" {
			return a
		}
		if isLabelWord(bt) && isLabelIn(bt, before) {
			a.kind = kindLabeled
			a.label = strings.TrimSuffix(bt, ":")
			return a
		}
		return asmLine{}
	}
	word := strings.TrimSpace(code)
	if isLabelWord(word) && isLabelIn(word, code) {
		return asmLine{kind: kindLabel, label: strings.TrimSuffix(word, ":"), num: -1}
	}
	return asmLine{}
}

type scannedLine struct {
	start, end int
	c          asmLine
}

// openSeg collects the rows of a segment while the run is read.
type openSeg struct {
	rows    []row
	pending []row
	label   string
}

func markOf(s string) string {
	semi, slash := strings.IndexByte(s, ';'), strings.Index(s, "//")
	if slash >= 0 && (semi < 0 || slash < semi) {
		return "//"
	}
	if semi >= 0 {
		return ";"
	}
	return ""
}

// findAsm finds the segments of the run of byte lines around pos and the
// index of the caret's segment.
func findAsm(text string, pos int, d Dialect) ([]Segment, int, error) {
	return findRun(text, pos, d, func(l string) asmLine { return classifyAsm(l, d) })
}

// findRun is findAsm with the line classifier given, so that BASIC DATA lines
// share the run logic.
func findRun(text string, pos int, d Dialect, classify func(string) asmLine) ([]Segment, int, error) {
	start, end, next := lineBounds(text, pos)
	caret := scannedLine{start, end, classify(text[start:end])}
	if caret.c.kind == kindOther {
		return nil, 0, ErrNoData
	}
	var above []scannedLine
	for a := start; a > 0 && len(above) < MaxLines; {
		b := strings.LastIndexByte(text[:a-1], '\n') + 1
		le := a - 1
		if le > b && text[le-1] == '\r' {
			le--
		}
		c := classify(text[b:le])
		if c.kind == kindOther {
			break
		}
		above = append(above, scannedLine{b, le, c})
		a = b
	}
	var below []scannedLine
	for b := next; b >= 0 && b <= len(text) && len(below) < MaxLines; {
		e := strings.IndexByte(text[b:], '\n')
		le, nb := len(text), -1
		if e >= 0 {
			le, nb = b+e, b+e+1
		}
		if le > b && text[le-1] == '\r' {
			le--
		}
		c := classify(text[b:le])
		if c.kind == kindOther {
			break
		}
		below = append(below, scannedLine{b, le, c})
		b = nb
	}
	lines := make([]scannedLine, 0, len(above)+1+len(below))
	for i := len(above) - 1; i >= 0; i-- {
		lines = append(lines, above[i])
	}
	lines = append(lines, caret)
	lines = append(lines, below...)

	eol := detectEOL(text)
	var segs []Segment
	var cur *openSeg
	var lastLabel string
	caretSeg, total := 0, 0
	closeSeg := func() {
		if cur != nil {
			segs = append(segs, buildSegment(text, cur.rows, cur.label, d, eol))
			cur = nil
		}
	}
	for i, ln := range lines {
		c := ln.c
		if c.kind == kindLabel || c.kind == kindLabeled {
			closeSeg()
			lastLabel = c.label
		}
		if c.kind == kindBlank && cur != nil {
			cur.pending = append(cur.pending, row{start: ln.start, end: ln.end, num: -1})
		}
		if c.kind == kindData || c.kind == kindLabeled {
			total += len(c.toks)
			if total > MaxValues {
				return nil, 0, ErrTooLarge
			}
			r := row{start: ln.start, end: ln.end, num: c.num, labeled: c.kind == kindLabeled}
			if c.num >= 0 {
				r.numStart, r.numEnd = ln.start+c.numStart, ln.start+c.numEnd
			}
			r.toks = make([]Token, len(c.toks))
			for k, t := range c.toks {
				r.toks[k] = Token{t.Start + ln.start, t.End + ln.start, t.Value}
			}
			r.indent = text[ln.start : ln.start+firstNonBlank(text[ln.start:ln.start+c.dirAt])]
			if c.kind == kindData {
				r.indent = text[ln.start : ln.start+c.dirAt]
			}
			r.dir = text[ln.start+c.dirAt : ln.start+c.dirEnd]
			r.after = text[ln.start+c.dirEnd : ln.start+c.head]
			r.dirAt = ln.start + c.dirAt
			if cur == nil {
				cur = &openSeg{label: lastLabel}
			} else {
				cur.rows = append(cur.rows, cur.pending...)
				cur.pending = nil
			}
			cur.rows = append(cur.rows, r)
		}
		if i == len(above) {
			caretSeg = len(segs)
		}
	}
	closeSeg()
	if len(segs) == 0 {
		return nil, 0, ErrNoData
	}
	return segs, min(caretSeg, len(segs)-1), nil
}

func firstNonBlank(s string) int {
	i := 0
	for i < len(s) && isBlank(s[i]) {
		i++
	}
	return i
}

// buildSegment makes the Segment of rows: values, ranges and layout.
func buildSegment(text string, rows []row, label string, d Dialect, eol string) Segment {
	s := Segment{src: text, rows: rows, Label: label, Declared: -1, DeclStart: -1, DeclEnd: -1}
	for _, r := range rows {
		for _, t := range r.toks {
			s.Values = append(s.Values, t.Value)
		}
	}
	first := rows[0]
	s.Start = first.dirAt
	s.End = rows[len(rows)-1].end
	s.finishLayout(d, eol)
	return s
}

// finishLayout fills Layout from the rows.
func (s *Segment) finishLayout(d Dialect, eol string) {
	lay := Layout{Dialect: d, EOL: eol}
	var firstToks []string
	var pend []string
	sepSet := false
	for i, r := range s.rows {
		if len(r.toks) == 0 {
			raw := s.src[r.start:r.end]
			pend = append(pend, raw)
			if lay.CommentMark == "" {
				lay.CommentMark = markOf(raw)
			}
			continue
		}
		if len(lay.Lines) > 0 {
			lay.Between = append(lay.Between, pend)
		}
		pend = nil
		ll := LineLayout{
			Start: r.start, End: r.end, Indent: r.indent, Directive: r.dir,
			Count: len(r.toks), Number: r.num,
		}
		if r.labeled {
			ll.Label = strings.TrimSpace(s.src[r.start+len(r.indent) : r.dirAt])
		}
		tail := s.src[r.toks[len(r.toks)-1].End:r.end]
		ll.Comment = tailComment(tail)
		if lay.CommentMark == "" {
			lay.CommentMark = markOf(tail)
		}
		ll.Sep = ","
		if len(r.toks) > 1 {
			gap := s.src[r.toks[0].End:r.toks[1].Start]
			if strings.Contains(gap, " ") {
				ll.Sep = ", "
			}
			if !sepSet {
				lay.Sep, sepSet = ll.Sep, true
			}
		}
		if i == 0 || len(lay.Lines) == 0 {
			lay.Directive, lay.After = r.dir, r.after
			for _, t := range r.toks {
				firstToks = append(firstToks, s.src[t.Start:t.End])
			}
		}
		lay.Lines = append(lay.Lines, ll)
	}
	if !sepSet {
		lay.Sep = ","
		if d == C {
			lay.Sep = ", "
		}
	}
	lay.Style = StyleOf(firstToks, d == C)
	if n := len(lay.Lines); n > 0 {
		last := s.rows[len(s.rows)-1]
		lay.TrailingComma = strings.HasPrefix(strings.TrimLeft(s.src[last.toks[len(last.toks)-1].End:last.end], " \t"), ",")
	}
	s.Layout = lay
}

// tailComment returns the comment of a line tail (the text after the last
// value), "" when it holds only blanks and commas.
func tailComment(tail string) string {
	t := strings.TrimLeft(tail, " \t,")
	if t == "" {
		return ""
	}
	return tail
}
