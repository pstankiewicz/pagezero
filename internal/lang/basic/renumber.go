package basic

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
)

// Token values Renumber cares about.
const (
	tokenGoto  = 0x89
	tokenRun   = 0x8a
	tokenGosub = 0x8d
	tokenList  = 0x9b
	tokenTo    = 0xa4
	tokenThen  = 0xa7
	tokenMinus = 0xab
)

// target is a line number written after GOTO, GOSUB, THEN, RUN or LIST.
type target struct {
	start, end int // columns in the source line
	number     int
}

// Renumber gives the numbered lines of src the numbers start, start+step, …
// and rewrites every line number that GOTO, GO TO, GOSUB, THEN, ON … GOTO /
// GOSUB, RUN and LIST name. Strings, REM and DATA text are never touched,
// and neither are spacing, case and line ends: only the digits change.
// References to lines that do not exist stay as they are; RenumberReport
// lists them.
//
// It fails, leaving nothing changed, when start is negative, step is below 1,
// a line has no number, numbers repeat or go down, or the new numbers pass
// MaxLineNumber.
func Renumber(src []byte, start, step int) ([]byte, error) {
	out, _, err := RenumberReport(src, start, step)
	return out, err
}

// RenumberReport is Renumber that also returns a warning for each reference
// to a line that does not exist.
func RenumberReport(src []byte, start, step int) ([]byte, []Diagnostic, error) {
	return RenumberDialect(src, start, step, nil)
}

// RenumberDialect is RenumberReport for a program in a dialect (nil is BASIC
// V2); a #dialect directive in src overrides def, and the directive line
// stays as it is.
func RenumberDialect(src []byte, start, step int, def *Dialect) ([]byte, []Diagnostic, error) {
	d := ResolveDialect(src, def)
	if start < 0 || step < 1 {
		return nil, nil, errors.New("basic: renumber needs a start of 0 or more and a step of 1 or more")
	}
	type numbered struct {
		line      int
		textStart int
		numCol    [2]int
		number    int
		targets   []target
	}
	var (
		lines []numbered
		seen  = map[int]int{}
		last  = -1
	)
	idx := -1
	for pos := 0; pos < len(src); {
		end := pos
		for end < len(src) && src[end] != '\n' && src[end] != '\r' {
			end++
		}
		eol := end
		if eol < len(src) {
			if src[eol] == '\r' && eol+1 < len(src) && src[eol+1] == '\n' {
				eol++
			}
			eol++
		}
		idx++
		text := src[pos:end]
		next := eol
		if len(text) == 0 || text[0] == ';' || isBlank(text) || isDirectiveLine(text) {
			pos = next
			continue
		}
		num, ok, rest := parseLineNumber(text)
		if !ok {
			return nil, nil, fmt.Errorf("basic: line %d has no line number", idx+1)
		}
		a, b := numberSpan(text)
		switch {
		case num > MaxLineNumber:
			return nil, nil, fmt.Errorf("basic: line %d: line number above %d", idx+1, MaxLineNumber)
		case a < len(text) && (text[a] == '-' || text[a] == '+'):
			return nil, nil, fmt.Errorf("basic: line %d: line number with a sign", idx+1)
		}
		if first, dup := seen[num]; dup {
			return nil, nil, fmt.Errorf("basic: line %d repeats line number %d of line %d", idx+1, num, first+1)
		}
		if num < last {
			return nil, nil, fmt.Errorf("basic: line %d: number %d does not go up", idx+1, num)
		}
		seen[num] = idx
		last = num
		n := numbered{line: idx, textStart: pos, numCol: [2]int{a, b}, number: num}
		baseCol := len(text) - len(rest)
		var ld lineDiags
		tokenizeBody(d, nil, rest, baseCol, &ld, collectTargets(text, &n.targets))
		lines = append(lines, n)
		pos = next
	}
	if len(lines) > 0 && start+step*(len(lines)-1) > MaxLineNumber {
		return nil, nil, fmt.Errorf("basic: %d lines from %d by %d go past %d", len(lines), start, step, MaxLineNumber)
	}
	mapping := make(map[int]int, len(lines))
	for k, l := range lines {
		mapping[l.number] = start + step*k
	}
	type edit struct {
		at, end int
		text    string
	}
	var (
		edits []edit
		diags []Diagnostic
	)
	for _, l := range lines {
		base := l.textStart
		edits = append(edits, edit{base + l.numCol[0], base + l.numCol[1], strconv.Itoa(mapping[l.number])})
		for _, t := range l.targets {
			if nn, ok := mapping[t.number]; ok {
				edits = append(edits, edit{base + t.start, base + t.end, strconv.Itoa(nn)})
				continue
			}
			diags = append(diags, Diagnostic{Line: l.line, Col: t.start, End: t.end, Severity: Warning, Code: CodeRenumber,
				Message: MessageText("bas_no_line", strconv.Itoa(t.number)), Key: "bas_no_line", Args: []string{strconv.Itoa(t.number)}})
		}
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].at < edits[j].at })
	out := make([]byte, 0, len(src)+len(edits))
	pos := 0
	for _, e := range edits {
		out = append(out, src[pos:e.at]...)
		out = append(out, e.text...)
		pos = e.end
	}
	out = append(out, src[pos:]...)
	return out, diags, nil
}

func isBlank(text []byte) bool {
	for _, c := range text {
		if !isCSpace(c) {
			return false
		}
	}
	return true
}

// numberSpan is the column range of the line number in a numbered line.
func numberSpan(text []byte) (int, int) {
	i := 0
	for i < len(text) && isCSpace(text[i]) {
		i++
	}
	j := i
	if j < len(text) && (text[j] == '+' || text[j] == '-') {
		j++
	}
	for j < len(text) && text[j] >= '0' && text[j] <= '9' {
		j++
	}
	return i, j
}

// collectTargets returns a tokenizer hook that records the line numbers
// following the keywords that take one.
func collectTargets(text []byte, into *[]target) func(tok uint16, start, end int) {
	// The tokens come one at a time, so GO TO and the number after a
	// keyword are looked up in the source text.
	return func(tok uint16, start, end int) {
		switch tok {
		case tokenGoto, tokenGosub:
			targetList(text, end, into)
		case tokenThen, tokenRun:
			number(text, end, into)
		case tokenList:
			j := number(text, end, into)
			if k := skipSpaces(text, j); k < len(text) && text[k] == '-' {
				number(text, k+1, into)
			}
		case tokenGo:
			// GO TO: the second word is the keyword TO, lower case,
			// possibly abbreviated by a capital in its last letter.
			k := skipSpaces(text, end)
			if k+1 < len(text) && text[k] == 't' && (text[k+1] == 'o' || text[k+1] == 'O') {
				targetList(text, k+2, into)
			}
		}
	}
}

func skipSpaces(text []byte, i int) int {
	for i < len(text) && text[i] == ' ' {
		i++
	}
	return i
}

// number records the line number at text[i:] (blanks first) and returns the
// column after it, or the column after the blanks when there is none.
func number(text []byte, i int, into *[]target) int {
	i = skipSpaces(text, i)
	j := i
	n := 0
	for j < len(text) && text[j] >= '0' && text[j] <= '9' {
		if n < 1<<20 {
			n = n*10 + int(text[j]-'0')
		}
		j++
	}
	if j > i {
		*into = append(*into, target{start: i, end: j, number: n})
	}
	return j
}

// targetList records a comma separated list of line numbers: ON X GOTO 10,20.
func targetList(text []byte, i int, into *[]target) {
	j := number(text, i, into)
	for {
		k := skipSpaces(text, j)
		if k >= len(text) || text[k] != ',' {
			return
		}
		next := number(text, k+1, into)
		if next == skipSpaces(text, k+1) {
			return // no number after the comma
		}
		j = next
	}
}
