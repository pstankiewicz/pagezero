package sbasic

import (
	"strconv"
	"strings"
)

const (
	defaultAsmOrigin = 0xC000
	asmBytesPerData  = 16
)

// parseNumber reads a decimal, $hex or %binary number.
func parseNumber(s string) (int, bool) {
	s = strings.TrimSpace(s)
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		base, s = 16, s[1:]
	case strings.HasPrefix(s, "%"):
		base, s = 2, s[1:]
	}
	v, err := strconv.ParseUint(s, base, 32)
	if err != nil {
		return 0, false
	}
	return int(v), true
}

// stripAsmComment cuts a ; or ' comment (outside quotes) from a line.
func stripAsmComment(s string) string {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"':
			quote = c
		case c == ';' || c == '\'' && !(i > 0 && isIdent(s[i-1])):
			return s[:i]
		}
	}
	return s
}

// hexBytes parses lines that hold only hex bytes ("a9 00", "$a9,$00").
func hexBytes(lines []srcLine) ([]byte, bool) {
	var out []byte
	for _, l := range lines {
		f := strings.FieldsFunc(stripAsmComment(l.text), func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
		for _, w := range f {
			w = strings.TrimPrefix(w, "$")
			if len(w) == 0 || len(w) > 2 {
				return nil, false
			}
			v, err := strconv.ParseUint(w, 16, 8)
			if err != nil {
				return nil, false
			}
			out = append(out, byte(v))
		}
	}
	return out, true
}

// asmUnit compiles an asm block: the bytes go into DATA, a loop POKEs them
// to RAM and SYS runs them. The DATA pointer is saved and restored, so the
// program's own READs are not disturbed.
func (c *compiler) asmUnit(b *asmBlock) {
	fi, ln := b.head.file, b.head.line
	off := len(b.head.text) - len(strings.TrimLeft(b.head.text, " \t"))
	at := tok{file: fi, line: ln, col: off, end: off + 3}
	origin := c.asmNext
	if origin == 0 {
		origin = defaultAsmOrigin
		if c.opts.AsmOrigin > 0 {
			origin = c.opts.AsmOrigin
		}
	}
	if r := strings.TrimSpace(stripAsmComment(b.rest)); r != "" {
		v, ok := parseNumber(r)
		if !ok || v > 0xFFFF {
			c.problem(at, Error, CodeAsm, "asm takes an origin address, e.g. asm $c000")
			return
		}
		origin = v
	}
	code, ok := hexBytes(b.lines)
	if !ok {
		if c.opts.Assemble == nil {
			c.problem(at, Error, CodeAsm, "asm holds assembly, but no assembler is available: write hex bytes (a9 00 60)")
			return
		}
		var sb strings.Builder
		for _, l := range b.lines {
			sb.WriteString(l.text)
			sb.WriteByte('\n')
		}
		var err error
		if code, err = c.opts.Assemble([]byte(sb.String()), origin); err != nil {
			c.problem(at, Error, CodeAsm, "asm: "+err.Error())
			return
		}
	}
	switch {
	case len(code) == 0:
		c.problem(at, Error, CodeAsm, "the asm block is empty")
		return
	case origin+len(code) > 0x10000:
		c.problem(at, Error, CodeAsm, "the asm block does not fit below $10000")
		return
	}
	c.asmNext = origin + len(code)

	data := c.newLabel()
	num := func(n int) tok { return mk(kNum, itoa(n), at) }
	name := func(s string) tok { return mk(kName, s, at) }
	kw := func(s string) tok { return mk(kKw, s, at) }
	op := func(s string) tok { return mk(kOp, s, at) }
	colon := mk(kColon, ":", at)
	const p, q, i, bt = "asm.p", "asm.q", "asm.i", "asm.b"

	c.emit([]tok{
		name(p), op("="), kw("peek"), op("("), num(65), op(")"), colon,
		name(q), op("="), kw("peek"), op("("), num(66), op(")"), colon,
		kw("poke"), num(65), op(","), c.addr(data, at, false), colon,
		kw("poke"), num(66), op(","), c.addr(data, at, true),
	}, at, false)
	c.emit([]tok{
		kw("for"), name(i), op("="), num(0), kw("to"), num(len(code) - 1), colon,
		kw("read"), name(bt), colon,
		kw("poke"), num(origin), op("+"), name(i), op(","), name(bt), colon,
		kw("next"), colon,
		kw("poke"), num(65), op(","), name(p), colon,
		kw("poke"), num(66), op(","), name(q), colon,
		kw("sys"), num(origin),
	}, at, false)
	for k := 0; k < len(code); k += asmBytesPerData {
		end := min(k+asmBytesPerData, len(code))
		var sb strings.Builder
		for j := k; j < end; j++ {
			if j > k {
				sb.WriteByte(',')
			}
			sb.WriteString(itoa(int(code[j])))
		}
		if k == 0 {
			c.place(data)
		}
		c.emit([]tok{kw("data"), mk(kRaw, " "+sb.String(), at)}, at, true)
	}
}
