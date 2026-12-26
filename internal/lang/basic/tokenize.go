package basic

import (
	"fmt"
	"strconv"
)

// Limits of BASIC lines. The load address, the end of BASIC RAM and the
// screen line length belong to the machine: Dialect.LoadAddress, MemoryEnd
// and ScreenLine read them from its profile (package machine).
const (
	// MaxLineNumber is the highest line number BASIC accepts when typing.
	MaxLineNumber = 63999
	// MaxLineBytes is the most tokenized bytes (after the line number) a
	// line may hold: the BASIC input line is 255 bytes with its header.
	MaxLineBytes = 250
)

// Options tune Tokenize.
type Options struct {
	// LoadAddress is the address of the first line; 0 means the start of the
	// dialect's machine: $0801 for the C64, $1001 for BASIC 3.5 and $1C01
	// for BASIC 7.0.
	LoadAddress uint16
	// Dialect is the BASIC extension whose words are tokenized too; nil is
	// BASIC V2. A #dialect directive in the source overrides it.
	Dialect *Dialect
}

// LineInfo ties a BASIC line to its source line and its place in memory.
type LineInfo struct {
	Number     int    // line number as stored in the program (0-65535)
	SourceLine int    // 0-based line of the source text
	Address    uint16 // address of the line's link pointer
	Size       int    // bytes the line takes: link, number, text, terminator
	// ListLen is the number of characters LIST shows for the line: the
	// number, a space and the text with keywords spelled out.
	ListLen int
	// Tokens is the number of keyword tokens in the line (a dialect word
	// of two bytes counts once).
	Tokens int
}

// Tokenize turns petcat text into a .prg the way `petcat -w2` does, byte for
// byte. src may use LF, CRLF or CR line ends. A line without a number gets
// the previous number plus 2 (10 for the first line), a line with a number
// and nothing else is dropped, a line starting with ';' is a comment, and lower case letters are the C64's normal
// letters, as in petcat.
//
// prg is nil when petcat would refuse the text (an unknown or unterminated
// {code}); the other diagnostics describe programs petcat converts but the
// C64 would not accept (numbers above 63999, numbers out of order, lines
// too long), so callers decide what to do with the bytes.
//
// Bytes petcat does not treat as text pass through unchanged. A NUL byte
// ends the line, as it does in petcat.
func Tokenize(src []byte, opts Options) (prg []byte, lines []LineInfo, diags []Diagnostic) {
	dialect := ResolveDialect(src, opts.Dialect)
	load := opts.LoadAddress
	if load == 0 {
		load = dialect.LoadAddress()
	}
	dirs := map[int]Directive{}
	for _, dir := range Directives(src) {
		dirs[dir.Line] = dir
	}
	var (
		body    []byte
		fatal   bool
		auto    = 10 // number for the next line without one
		seen    = map[int]int{}
		last    = -1
		srcLine = -1
		out     = []byte{byte(load), byte(load >> 8)}
		addr    = uint32(load)
		ntok    int
	)
	count := func(uint16, int, int) { ntok++ }
	for pos := 0; pos <= len(src); {
		end := pos
		for end < len(src) && src[end] != '\n' && src[end] != '\r' {
			end++
		}
		srcLine++
		text := src[pos:end]
		if end < len(src) {
			if src[end] == '\r' && end+1 < len(src) && src[end+1] == '\n' {
				end++
			}
		}
		pos = end + 1
		if len(text) == 0 || text[0] == ';' { // petcat skips comment lines
			continue
		}
		if dir, ok := dirs[srcLine]; ok {
			diags = append(diags, directiveDiags(dir)...)
			continue
		}
		var ld lineDiags
		ld.line = srcLine
		num, numbered, rest := parseLineNumber(text)
		start := len(text) - len(rest)
		body = body[:0]
		ntok = 0
		var fat bool
		body, fat = tokenizeBody(dialect, body, rest, start, &ld, count)
		fatal = fatal || fat
		diags = append(diags, ld.list...)
		if numbered {
			auto = num
		} else {
			num = auto
		}
		if len(body) == 0 {
			continue
		}
		auto = (num + 2) & 0xffff
		if !numbered {
			diags = append(diags, newDiag(srcLine, 0, len(text), Warning, CodeNoNumber, "bas_no_number", strconv.Itoa(num)))
		}
		diags = append(diags, checkLine(dialect, srcLine, text, num, numbered, rest, start, body, seen, &last)...)
		size := len(body) + 5
		lines = append(lines, LineInfo{Number: num, SourceLine: srcLine, Address: uint16(addr), Size: size,
			ListLen: listLength(dialect, num, body), Tokens: ntok})
		addr += uint32(size)
		out = append(out, byte(addr), byte(addr>>8), byte(num), byte(num>>8))
		out = append(out, body...)
		out = append(out, 0)
	}
	out = append(out, 0, 0)
	if end := uint32(dialect.MemoryEnd()); addr+2 > end {
		diags = append(diags, newDiag(0, 0, 0, Error, CodeProgramSize, "bas_program_size",
			fmt.Sprintf("%04X", addr+2), fmt.Sprintf("%04X", end)))
	}
	if fatal {
		return nil, lines, diags
	}
	return out, lines, diags
}

// parseLineNumber reads what petcat reads before the text of a line: blanks,
// an optional sign, digits (wrapping at 16 bits), then blanks. numbered is
// false when there are no digits; rest is the text that follows.
func parseLineNumber(text []byte) (num int, numbered bool, rest []byte) {
	i := 0
	for i < len(text) && isCSpace(text[i]) {
		i++
	}
	j := i
	neg := false
	if j < len(text) && (text[j] == '+' || text[j] == '-') {
		neg = text[j] == '-'
		j++
	}
	d := j
	n := 0
	for j < len(text) && text[j] >= '0' && text[j] <= '9' {
		n = (n*10 + int(text[j]-'0')) & 0xffff
		j++
	}
	if j == d {
		return 0, false, text[i:]
	}
	if neg {
		n = -n & 0xffff
	}
	for j < len(text) && isCSpace(text[j]) {
		j++
	}
	return n, true, text[j:]
}

type lineDiags struct {
	line int
	list []Diagnostic
}

func (l *lineDiags) add(col, end int, sev Severity, code, key string, args ...string) {
	l.list = append(l.list, newDiag(l.line, col, end, sev, code, key, args...))
}

// checkLine reports what makes a line unfit for a C64.
func checkLine(d *Dialect, line int, text []byte, num int, numbered bool, rest []byte, start int, body []byte, seen map[int]int, last *int) []Diagnostic {
	var ds []Diagnostic
	numEnd := start
	numCol := 0
	for numCol < len(text) && isCSpace(text[numCol]) {
		numCol++
	}
	if numbered {
		for numEnd > numCol && isCSpace(text[numEnd-1]) {
			numEnd--
		}
		switch first, dup := seen[num]; {
		case num > MaxLineNumber:
			ds = append(ds, newDiag(line, numCol, numEnd, Error, CodeLineNumber, "bas_line_high", strconv.Itoa(num), strconv.Itoa(MaxLineNumber)))
		case dup:
			ds = append(ds, newDiag(line, numCol, numEnd, Error, CodeDuplicate, "bas_line_dup", strconv.Itoa(num), strconv.Itoa(first+1)))
		case *last >= 0 && num < *last:
			ds = append(ds, newDiag(line, numCol, numEnd, Error, CodeOrder, "bas_line_order", strconv.Itoa(num), strconv.Itoa(*last)))
		}
	} else if num > MaxLineNumber {
		ds = append(ds, newDiag(line, 0, len(text), Error, CodeLineNumber, "bas_line_high", strconv.Itoa(num), strconv.Itoa(MaxLineNumber)))
	}
	if _, ok := seen[num]; !ok {
		seen[num] = line
	}
	if num > *last {
		*last = num
	}
	if len(body) > MaxLineBytes {
		ds = append(ds, newDiag(line, 0, len(text), Warning, CodeLongLine, "bas_long_line", strconv.Itoa(len(body)), strconv.Itoa(MaxLineBytes)))
	} else if n := listLength(d, num, body); n > d.ScreenLine() {
		ds = append(ds, newDiag(line, 0, len(text), Warning, CodeScreenLine, "bas_screen_line", strconv.Itoa(n), strconv.Itoa(d.ScreenLine())))
	}
	return ds
}

// listLength is the number of characters LIST shows for a line: the number,
// a space, keywords spelled out and everything else as one character.
func listLength(d *Dialect, num int, body []byte) int {
	n := len(fmt.Sprint(num)) + 1
	quote := false
	for i := 0; i < len(body); i++ {
		b := body[i]
		switch {
		case b == '"':
			quote = !quote
			n++
		case d.IsMachine() && !quote && b >= 0x80 && b != 0xff:
			if tok, w := machineTokenAt(d, body, i); w != "" {
				n += len(w)
				if tok > 0xff {
					i++
				}
			} else {
				n++
			}
		case b == PrefixToken && !quote && !d.IsV2() && !d.IsMachine() && i+1 < len(body):
			if w, ok := d.WordFor(body[i+1]); ok {
				n += len(w)
				i++
			} else {
				n++
			}
		case b >= 0x80 && b <= tokenGo && !quote:
			n += len(Keywords[b-0x80].Text)
		default:
			n++
		}
	}
	return n
}

const tokenGo = 0xcb

// machineTokenAt reads the token of BASIC 3.5 or 7.0 at body[i]: a byte, or
// a prefix and a number. It returns "" for a byte that is no word.
func machineTokenAt(d *Dialect, body []byte, i int) (uint16, string) {
	b := uint16(body[i])
	if w, ok := d.mt.text(b); ok {
		return b, w
	}
	if i+1 < len(body) {
		tok := b<<8 | uint16(body[i+1])
		if w, ok := d.mt.text(tok); ok {
			return tok, w
		}
	}
	return b, ""
}

// Context of a character inside a line.
type mode int

const (
	modeCode mode = iota
	modeRem
	modeData
)

// tokenizeBody turns the text of one line (after the number) into tokens.
// base is the column of text[0] in the source line. fatal is set when petcat
// would stop with an error.
func tokenizeBody(d *Dialect, out, text []byte, base int, ld *lineDiags, hook func(tok uint16, start, end int)) (_ []byte, fatal bool) {
	quote := false
	m := modeCode
	noClose := false // no } at or after the last place one was looked for
	for i := 0; i < len(text); {
		c := text[i]
		if c == 0 {
			ld.add(base+i, base+len(text), Warning, CodeNul, "bas_nul")
			break
		}
		if quote || m != modeCode {
			switch {
			case c == '"':
				quote = !quote
				out = append(out, '"')
			case c == '{' && quote:
				end := -1
				if !noClose { // a missing } stays missing: one scan per line, not one per {
					end = indexByte(text, '}', i+1)
					noClose = end < 0
				}
				if end < 0 {
					ld.add(base+i, base+len(text), Error, CodeUnterminated, "bas_unterminated")
					fatal = true
					out = append(out, textByte(c))
					i++
					continue
				}
				codes, why := ParseControlCode(text[i+1 : end])
				if why != "" {
					key := "bas_cc_unknown"
					if why == "repeat count out of range" {
						key = "bas_cc_repeat"
					}
					ld.add(base+i, base+end+1, Error, CodeControlCode, key, string(text[i+1:end]))
					fatal = true
				}
				if why == "" && len(codes) > 0 && codes[0] == 0 {
					// petcat writes the zero, which ends the line early and
					// leaves a program that does not load.
					ld.add(base+i, base+end+1, Error, CodeControlCode, "bas_cc_zero", string(text[i+1:end]))
					fatal = true
				}
				out = append(out, codes...)
				i = end + 1
				continue
			case m == modeData && !quote && c == ':':
				m = modeCode
				out = append(out, ':')
			default:
				out = append(out, textByte(c))
			}
			i++
			continue
		}
		if c == '"' {
			quote = true
			out = append(out, '"')
			i++
			continue
		}
		if c == '?' { // the ROM crunches ? to PRINT
			out = append(out, 0x99)
			if hook != nil {
				hook(0x99, base+i, base+i+1)
			}
			i++
			m = modeAfter(0x99, m)
			continue
		}
		if d.IsMachine() { // BASIC 3.5, 7.0: one table in the ROM's order
			var w machineWord
			n := 0
			if tok, k := matchAbbreviation(d, text[i:]); k > 0 {
				w, n = machineWord{tok: tok}, k
			} else if mw, ok := d.mt.match(text[i:], false); ok {
				w, n = mw, len(mw.text)
			}
			if n > 0 {
				out = appendToken(out, w.tok)
				if hook != nil {
					hook(w.tok, base+i, base+i+n)
				}
				i += n
				m = modeAfter(w.tok, m)
				continue
			}
			out = append(out, textByte(c))
			i++
			continue
		}
		if tok, n := matchAbbreviation(d, text[i:]); n > 0 {
			out = appendToken(out, tok)
			if hook != nil {
				hook(tok, base+i, base+i+n)
			}
			i += n
			m = modeAfter(tok, m)
			continue
		}
		if w, ok := d.matchWord(text[i:], false); ok {
			tok := PrefixToken<<8 | uint16(w.Sub)
			out = appendToken(out, tok)
			if hook != nil {
				hook(tok, base+i, base+i+len(w.Text))
			}
			i += len(w.Text)
			continue
		}
		if k, ok := matchExact(text[i:]); ok {
			out = append(out, k.Token)
			if hook != nil {
				hook(uint16(k.Token), base+i, base+i+len(k.Text))
			}
			i += len(k.Text)
			m = modeAfter(uint16(k.Token), m)
			continue
		}
		out = append(out, textByte(c))
		i++
	}
	return out, fatal
}

func modeAfter(tok uint16, m mode) mode {
	switch tok {
	case tokenRem:
		return modeRem
	case tokenData:
		return modeData
	}
	return m
}

// appendToken writes a token: one byte for BASIC V2, $64 and a number for a
// dialect word.
func appendToken(out []byte, tok uint16) []byte {
	if tok > 0xff {
		return append(out, byte(tok>>8), byte(tok))
	}
	return append(out, byte(tok))
}

func indexByte(s []byte, c byte, from int) int {
	for i := from; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// textByte converts one character of petcat text to PETSCII: lower case
// letters are the C64's letters (0x41-0x5a), capitals its shifted ones
// (0xc1-0xda). Bytes of any other kind pass unchanged.
func textByte(c byte) byte {
	switch {
	case c >= 'a' && c <= 'z':
		return c - 0x20
	case c >= 'A' && c <= 'Z':
		return c + 0x80
	}
	switch c {
	case '`':
		return 0x40
	case '~':
		return 0xff
	case '|', '\\':
		return 0x5c
	case '{':
		return 0x5b
	case '}':
		return 0x5d
	}
	return c
}

// matchExact finds the keyword at the start of s in lower case, taking the
// first one in ROM order.
func matchExact(s []byte) (Keyword, bool) {
	for _, k := range Keywords {
		if len(s) < len(k.Text) || s[0] != k.Text[0] {
			continue
		}
		if string(s[:len(k.Text)]) == k.Text {
			return k, true
		}
	}
	return Keyword{}, false
}

// maxKeywordText bounds the length of a keyword's text (parity_test.go
// checks it against the table).
const maxKeywordText = 8

// matchAbbreviation finds a keyword abbreviated with a capital letter
// (pO, goT): lower case letters up to the first capital, which together
// start a keyword. Like the ROM it takes the first keyword in table order
// with that beginning (pO is POKE, not POS; pR is PRINT#, not PRINT), as
// a real VICE confirms (TestRealVICEAbbreviations). A dialect's words are
// tried before those of BASIC V2. It returns the token and the bytes used,
// or 0.
func matchAbbreviation(d *Dialect, s []byte) (uint16, int) {
	j := 0
	// No keyword is longer than maxKeywordText, so a longer run of lower
	// case letters cannot be an abbreviation; stopping there keeps a long
	// run of letters from being rescanned at every position.
	for j < len(s) && j <= maxKeywordText && s[j] >= 'a' && s[j] <= 'z' {
		j++
	}
	if j == 0 || j > maxKeywordText || j >= len(s) || s[j] < 'A' || s[j] > 'Z' {
		return 0, 0
	}
	n := j + 1
	if d.IsMachine() {
		if w, ok := d.mt.abbrev(s, n); ok {
			return w.tok, n
		}
		return 0, 0
	}
	if w, ok := d.matchAbbreviation(s, n); ok {
		return PrefixToken<<8 | uint16(w.Sub), n
	}
	for t := 0; t < len(Keywords); t++ {
		k := Keywords[t].Text
		if len(k) < n || k[0] != s[0] {
			continue
		}
		match := true
		for x := 0; x < n; x++ {
			if lower(s[x]) != k[x] {
				match = false
				break
			}
		}
		if match {
			return uint16(Keywords[t].Token), n
		}
	}
	return 0, 0
}
