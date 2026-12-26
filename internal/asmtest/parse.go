// Package asmtest runs unit tests of 6502 routines without VICE: a test is a
// comment directive in the assembler source that names a routine, the
// registers and memory it starts with and what it must leave behind. The
// runner loads the assembled program into a 64 KB memory, calls the routine
// on the CPU core of package m6502 and compares the outcome, including the
// cycles it took.
//
// A directive is one comment line:
//
//	; @test "adds two bytes" call add a=$10 mem[$fb]=$01,$02 expect a=$30 c=0 mem[$fd]=$03 cycles<=40
//
// mem[addr] sets or reads memory as the CPU sees it, through the banking of
// $01 (under a visible ROM it reads the ROM); ram[addr] always sets or reads
// the RAM underneath.
//
// The comment may start with ";" (ACME, 64tass, ca65, DASM, Prog8) or "//"
// (KickAssembler). Everything is read by a hand-written scanner that is linear
// in the input, and every value is bounded.
package asmtest

import (
	"strconv"
	"strings"
)

// Limits of the directives.
const (
	// MaxLine is the longest directive line that is read.
	MaxLine = 2048
	// MaxTests is the most tests one run takes; the rest are reported once.
	MaxTests = 1000
	// MaxName is the longest test name.
	MaxName = 120
	// MaxBytes is the most bytes one mem[...] or ram[...] item sets or checks.
	MaxBytes = 256
	// MaxItems is the most setup and expect items of one test.
	MaxItems = 128
	// MaxFileSize is the largest source file that is scanned for tests.
	MaxFileSize = 4 << 20
	// DefaultLimit is the cycle limit of a test that sets none: a routine
	// that has not returned by then is stopped (an endless loop).
	DefaultLimit = 1_000_000
	// MaxLimit bounds the limit=N of a test.
	MaxLimit = 100_000_000
)

// Part selects a byte of a value: the whole value, its low or its high byte
// (the "<" and ">" prefixes of the assemblers).
type Part uint8

const (
	Whole Part = iota
	Low
	High
)

// Value is a number or a label with an offset, as written in a directive.
type Value struct {
	Label string // "" for a plain number
	Num   int64  // the number, or the offset added to the label
	Part  Part
	Text  string // as written, for messages
}

// Kind tells what an Item sets or checks.
type Kind uint8

const (
	KindReg    Kind = iota // a, x, y, sp, p
	KindFlag               // c, z, i, d, v, n
	KindMem                // mem[addr]=b,b,... or ram[addr]=b,b,... (Item.RAM)
	KindCycles             // cycles<=N (expect only)
)

// Cmp is the comparison of a cycles item.
type Cmp uint8

const (
	CmpEq Cmp = iota
	CmpLe
	CmpGe
	CmpLt
	CmpGt
)

func (c Cmp) String() string {
	switch c {
	case CmpLe:
		return "<="
	case CmpGe:
		return ">="
	case CmpLt:
		return "<"
	case CmpGt:
		return ">"
	}
	return "="
}

// Item is one setting before the call or one check after it.
type Item struct {
	Kind Kind
	// Name is the register ("a", "x", "y", "sp", "p") or the flag ("c",
	// "z", "i", "d", "v", "n"), lower case.
	Name   string
	Addr   Value   // mem: the first address
	Values []Value // reg and flag: one value; mem: the bytes
	Cmp    Cmp     // cycles
	Cycles uint64  // cycles
	// RAM is set for ram[...]: the RAM underneath, whatever $01 banks in.
	// Without it mem[...] goes through the banking, like the CPU.
	RAM bool
}

// Test is one @test directive.
type Test struct {
	File   string // project-relative slash path
	Line   int    // 1-based
	Col    int    // 1-based column of "@test"
	Name   string
	Call   Value
	Setup  []Item
	Expect []Item
	// Limit is the cycle limit (DefaultLimit when the test sets none).
	Limit uint64
}

// ParseError is a directive that could not be read. Code names the message
// ("t65_err_..."); Arg is the text it is about.
type ParseError struct {
	File string
	Line int
	Col  int
	Code string
	Arg  string
}

// The codes of ParseError.
const (
	ErrName    = "t65_err_name"    // no name, or the closing quote is missing
	ErrCall    = "t65_err_call"    // no "call routine"
	ErrItem    = "t65_err_item"    // an item that is not known
	ErrValue   = "t65_err_value"   // a value that is not a number or label, or out of range
	ErrLong    = "t65_err_long"    // the line is over MaxLine
	ErrMany    = "t65_err_many"    // more than MaxTests tests
	ErrBytes   = "t65_err_bytes"   // a mem or ram item with more than MaxBytes bytes
	ErrTwice   = "t65_err_twice"   // call or expect written twice
	ErrPlace   = "t65_err_place"   // cycles before expect, limit after it
	ErrTooMany = "t65_err_items"   // more than MaxItems items
	ErrNoItems = "t65_err_noitems" // expect with nothing after it
)

// Parse finds the @test directives in a source file. file is the
// project-relative path stored in the tests and errors. Lines may end in LF
// or CRLF. It reads at most MaxFileSize bytes and returns at most MaxTests
// tests; the time it takes is linear in the size of src.
func Parse(file, src string) ([]Test, []ParseError) {
	if len(src) > MaxFileSize {
		src = src[:MaxFileSize]
	}
	var (
		tests []Test
		errs  []ParseError
	)
	line := 0
	for len(src) > 0 {
		line++
		var text string
		if i := strings.IndexByte(src, '\n'); i >= 0 {
			text, src = src[:i], src[i+1:]
		} else {
			text, src = src, ""
		}
		col, ok := directiveStart(text)
		if !ok {
			continue
		}
		if len(text) > MaxLine {
			errs = append(errs, ParseError{File: file, Line: line, Col: col, Code: ErrLong, Arg: strconv.Itoa(MaxLine)})
			continue
		}
		if len(tests) >= MaxTests {
			errs = append(errs, ParseError{File: file, Line: line, Col: col, Code: ErrMany, Arg: strconv.Itoa(MaxTests)})
			break
		}
		text = strings.TrimRight(text, "\r")
		t, perr := parseDirective(text[col-1+len("@test"):])
		if perr != nil {
			perr.File, perr.Line, perr.Col = file, line, col
			errs = append(errs, *perr)
			continue
		}
		t.File, t.Line, t.Col = file, line, col
		tests = append(tests, t)
	}
	return tests, errs
}

// directiveStart reports whether a line is a @test comment and the 1-based
// column of "@test": blanks, one or more ";" or "//", blanks, "@test" and a
// blank or the end of the line.
func directiveStart(s string) (int, bool) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	switch {
	case i < len(s) && s[i] == ';':
		for i < len(s) && s[i] == ';' {
			i++
		}
	case strings.HasPrefix(s[i:], "//"):
		i += 2
	default:
		return 0, false
	}
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if !strings.HasPrefix(s[i:], "@test") {
		return 0, false
	}
	j := i + len("@test")
	if j < len(s) && s[j] != ' ' && s[j] != '\t' && s[j] != '\r' && s[j] != '"' {
		return 0, false // "@tests", "@testing": not a directive
	}
	return i + 1, true
}

// IsDirective reports whether a line (without its newline) is a @test
// directive, valid or not. It is what the editor's gutter uses to put a run
// icon on the line.
func IsDirective(line string) bool {
	_, ok := directiveStart(line)
	return ok
}

// parseDirective reads what follows "@test".
func parseDirective(s string) (Test, *ParseError) {
	t := Test{Limit: DefaultLimit}
	s = strings.TrimLeft(s, " \t")
	if len(s) == 0 || s[0] != '"' {
		return t, &ParseError{Code: ErrName}
	}
	end := strings.IndexByte(s[1:], '"')
	if end < 0 {
		return t, &ParseError{Code: ErrName}
	}
	name := strings.TrimSpace(s[1 : 1+end])
	if name == "" || len(name) > MaxName {
		return t, &ParseError{Code: ErrName, Arg: clip(name)}
	}
	t.Name = name
	toks := tokens(s[2+end:])
	var (
		inExpect, haveCall bool
		items              int
	)
	for i := 0; i < len(toks); i++ {
		tok := toks[i]
		low := strings.ToLower(tok)
		switch low {
		case "call":
			if haveCall {
				return t, &ParseError{Code: ErrTwice, Arg: "call"}
			}
			if inExpect || i+1 >= len(toks) {
				return t, &ParseError{Code: ErrCall}
			}
			i++
			v, ok := parseValue(toks[i])
			if !ok || v.Part != Whole || v.Label == "" && (v.Num < 0 || v.Num > 0xFFFF) {
				return t, &ParseError{Code: ErrValue, Arg: clip(toks[i])}
			}
			t.Call, haveCall = v, true
			continue
		case "expect":
			if inExpect {
				return t, &ParseError{Code: ErrTwice, Arg: "expect"}
			}
			inExpect = true
			if i+1 >= len(toks) {
				return t, &ParseError{Code: ErrNoItems}
			}
			continue
		}
		if items++; items > MaxItems {
			return t, &ParseError{Code: ErrTooMany, Arg: strconv.Itoa(MaxItems)}
		}
		if strings.HasPrefix(low, "limit=") {
			if inExpect {
				return t, &ParseError{Code: ErrPlace, Arg: clip(tok)}
			}
			n, ok := parseNumber(tok[len("limit="):])
			if !ok || n < 1 || n > MaxLimit {
				return t, &ParseError{Code: ErrValue, Arg: clip(tok)}
			}
			t.Limit = uint64(n)
			continue
		}
		it, perr := parseItem(tok, low)
		if perr != nil {
			return t, perr
		}
		if it.Kind == KindCycles && !inExpect {
			return t, &ParseError{Code: ErrPlace, Arg: clip(tok)}
		}
		if inExpect {
			t.Expect = append(t.Expect, it)
		} else {
			t.Setup = append(t.Setup, it)
		}
	}
	if !haveCall {
		return t, &ParseError{Code: ErrCall}
	}
	return t, nil
}

// tokens splits the items at blanks. Blanks after "=", ",", "[", "<" and
// ">" and before "=", "," and "]" do not split, nor blanks between "cycles"
// and its comparison, so "mem[ $fb ] = 1, 2", "a = <buf" and "cycles <= 40"
// read as one item each. A token that starts with ";" ends the directive (a
// trailing comment). Linear in len(s).
func tokens(s string) []string {
	var (
		out []string
		cur []byte
	)
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		if c != ' ' && c != '\t' {
			if len(cur) == 0 && c == ';' {
				break
			}
			cur = append(cur, c)
			i++
			continue
		}
		j := i
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if len(cur) > 0 && j < len(s) {
			last, next := cur[len(cur)-1], s[j]
			cycles := len(cur) == len("cycles") && strings.EqualFold(string(cur), "cycles")
			if last == '=' || last == ',' || last == '[' || last == '<' || last == '>' ||
				next == '=' || next == ',' || next == ']' ||
				cycles && (next == '<' || next == '>') {
				i = j
				continue
			}
		}
		flush()
		i = j
	}
	flush()
	return out
}

// parseItem reads a register, flag, mem, ram or cycles item.
func parseItem(tok, low string) (Item, *ParseError) {
	bad := func() (Item, *ParseError) { return Item{}, &ParseError{Code: ErrItem, Arg: clip(tok)} }
	badValue := func() (Item, *ParseError) { return Item{}, &ParseError{Code: ErrValue, Arg: clip(tok)} }
	if strings.HasPrefix(low, "cycles") {
		rest := tok[len("cycles"):]
		var cmp Cmp
		switch {
		case strings.HasPrefix(rest, "<="):
			cmp, rest = CmpLe, rest[2:]
		case strings.HasPrefix(rest, ">="):
			cmp, rest = CmpGe, rest[2:]
		case strings.HasPrefix(rest, "=="):
			cmp, rest = CmpEq, rest[2:]
		case strings.HasPrefix(rest, "="):
			cmp, rest = CmpEq, rest[1:]
		case strings.HasPrefix(rest, "<"):
			cmp, rest = CmpLt, rest[1:]
		case strings.HasPrefix(rest, ">"):
			cmp, rest = CmpGt, rest[1:]
		default:
			return bad()
		}
		n, ok := parseNumber(rest)
		if !ok || n < 0 || n > MaxLimit {
			return badValue()
		}
		return Item{Kind: KindCycles, Cmp: cmp, Cycles: uint64(n)}, nil
	}
	if strings.HasPrefix(low, "mem[") || strings.HasPrefix(low, "ram[") {
		close := strings.IndexByte(tok, ']')
		if close < 0 || close+1 >= len(tok) || tok[close+1] != '=' {
			return bad()
		}
		addr, ok := parseValue(tok[4:close])
		if !ok || addr.Part != Whole || addr.Label == "" && (addr.Num < 0 || addr.Num > 0xFFFF) {
			return badValue()
		}
		list := tok[close+2:]
		if list == "" {
			return badValue()
		}
		it := Item{Kind: KindMem, Addr: addr, RAM: low[0] == 'r'}
		for len(list) > 0 {
			var part string
			if k := strings.IndexByte(list, ','); k >= 0 {
				part, list = list[:k], list[k+1:]
				if list == "" {
					return badValue() // a trailing comma
				}
			} else {
				part, list = list, ""
			}
			if len(it.Values) >= MaxBytes {
				return Item{}, &ParseError{Code: ErrBytes, Arg: strconv.Itoa(MaxBytes)}
			}
			v, ok := parseValue(part)
			if !ok || !byteOK(v) {
				return Item{}, &ParseError{Code: ErrValue, Arg: clip(part)}
			}
			it.Values = append(it.Values, v)
		}
		return it, nil
	}
	eq := strings.IndexByte(low, '=')
	if eq <= 0 {
		return bad()
	}
	name := low[:eq]
	v, ok := parseValue(tok[eq+1:])
	switch name {
	case "a", "x", "y", "sp", "p":
		if !ok || !byteOK(v) {
			return badValue()
		}
		return Item{Kind: KindReg, Name: name, Values: []Value{v}}, nil
	case "c", "z", "i", "d", "v", "n":
		if !ok || v.Label != "" || v.Part != Whole || v.Num != 0 && v.Num != 1 {
			return badValue()
		}
		return Item{Kind: KindFlag, Name: name, Values: []Value{v}}, nil
	}
	return bad()
}

// byteOK reports whether a value can be a byte: a label (checked when it is
// resolved), or a number 0-255 (or -128..-1, taken as its two's complement).
func byteOK(v Value) bool {
	if v.Label != "" || v.Part != Whole {
		return true
	}
	return v.Num >= -128 && v.Num <= 255
}

// parseValue reads [<|>] (number | label) [(+|-) number].
func parseValue(s string) (Value, bool) {
	v := Value{Text: s}
	if s == "" || len(s) > 64 {
		return v, false
	}
	switch s[0] {
	case '<':
		v.Part, s = Low, s[1:]
	case '>':
		v.Part, s = High, s[1:]
	}
	if s == "" {
		return v, false
	}
	if s[0] == '-' { // a negative number
		n, ok := parseNumber(s[1:])
		if !ok {
			return v, false
		}
		v.Num = -n
		return v, true
	}
	// split off an offset after the atom
	atom, off := s, ""
	for i := 1; i < len(s); i++ {
		if s[i] == '+' || s[i] == '-' {
			atom, off = s[:i], s[i:]
			break
		}
	}
	if isLabelStart(atom[0]) {
		for i := 0; i < len(atom); i++ {
			if !isLabelChar(atom[i]) {
				return v, false
			}
		}
		v.Label = atom
	} else {
		n, ok := parseNumber(atom)
		if !ok {
			return v, false
		}
		v.Num = n
	}
	if off != "" {
		n, ok := parseNumber(off[1:])
		if !ok {
			return v, false
		}
		if off[0] == '-' {
			n = -n
		}
		v.Num += n
	}
	return v, true
}

func isLabelStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '.' || c == '@'
}

func isLabelChar(c byte) bool {
	return isLabelStart(c) || c >= '0' && c <= '9' || c == ':'
}

// parseNumber reads $hex, 0xhex, %binary or decimal, at most 32 bits.
func parseNumber(s string) (int64, bool) {
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		base, s = 16, s[1:]
	case strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X"):
		base, s = 16, s[2:]
	case strings.HasPrefix(s, "%"):
		base, s = 2, s[1:]
	}
	if s == "" || len(s) > 32 {
		return 0, false
	}
	n, err := strconv.ParseUint(s, base, 32)
	if err != nil {
		return 0, false
	}
	return int64(n), true
}

// Collect parses the tests of several files, read with read (which reports
// false for a file it cannot read), at most MaxTests in all. Each file is
// read once, in the order given.
func Collect(files []string, read func(string) (string, bool)) ([]Test, []ParseError) {
	var (
		tests []Test
		errs  []ParseError
		seen  = make(map[string]bool, len(files))
	)
	for _, f := range files {
		if seen[f] {
			continue
		}
		seen[f] = true
		src, ok := read(f)
		if !ok || !strings.Contains(src, "@test") {
			continue
		}
		ts, es := Parse(f, src)
		errs = append(errs, es...)
		if room := MaxTests - len(tests); len(ts) > room {
			first := ts[room]
			errs = append(errs, ParseError{File: f, Line: first.Line, Col: first.Col, Code: ErrMany, Arg: strconv.Itoa(MaxTests)})
			tests = append(tests, ts[:room]...)
			break
		}
		tests = append(tests, ts...)
	}
	return tests, errs
}

// clip shortens text quoted in a message.
func clip(s string) string {
	const max = 40
	if len(s) <= max {
		return s
	}
	// do not cut a UTF-8 sequence
	i := max
	for i > 0 && s[i]&0xC0 == 0x80 {
		i--
	}
	return s[:i] + "…"
}
