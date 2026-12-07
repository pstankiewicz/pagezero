package memmap

import (
	"errors"
	"strconv"
	"strings"

	"pagezero/internal/gfx/source"
)

// Why a drag is refused.
var (
	ErrNoOrigin       = errors.New("no origin directive before the segment")
	ErrExpression     = errors.New("the origin is not a plain number")
	ErrSeveralOrigins = errors.New("the segment contains more than one origin")
	ErrMismatch       = errors.New("the origin does not match the segment's address")
	ErrOutOfRange     = errors.New("the new address does not fit in memory")
	ErrNoSource       = errors.New("the segment has no source line")
)

// maxLineScan bounds how many bytes of source are read to find an origin.
const maxLineScan = 8 << 20

// Origin is the number of the origin directive that places a segment: the
// 6502 assemblers' "* = $c000" (ACME, 64tass, KickAssembler) and "!org",
// ".org", ".pc" or "org" followed by a number.
type Origin struct {
	Line     int    // 1-based line of the directive
	Off, Len int    // the number's bytes in the text
	Value    uint32 // its value
	Prefix   string // "$", "%", "0x", "0X" or "" for decimal
	Digits   int    // digits written (without the prefix)
	Upper    bool   // hex digits written in upper case
	Padded   bool   // decimal written with leading zeros
}

// originKind is what a line is.
type originKind uint8

const (
	notOrigin originKind = iota
	plainOrigin
	complexOrigin
)

// FindOrigin finds the one origin directive that places the segment of
// text whose first byte is at start and whose source lines are first..last
// (1-based; last 0 means only first). It refuses, with one of the Err
// values, when the origin is not unique and plain: no directive, a directive
// with an expression, another directive inside the segment, or a number that
// is not the segment's start. The text may use LF or CR LF.
func FindOrigin(text string, first, last int, start uint32) (Origin, error) {
	if first < 1 {
		return Origin{}, ErrNoSource
	}
	if last < first {
		last = first
	}
	if len(text) > maxLineScan {
		text = text[:maxLineScan]
	}
	var (
		prev   Origin
		have   bool
		prevOK bool
		later  int
	)
	line, pos := 1, 0
	for pos <= len(text) && line <= last {
		end := strings.IndexByte(text[pos:], '\n')
		next := len(text) + 1
		if end < 0 {
			end = len(text)
		} else {
			end += pos
			next = end + 1
		}
		le := end
		if le > pos && text[le-1] == '\r' {
			le--
		}
		kind, o := scanOrigin(text[pos:le])
		if kind != notOrigin {
			if line <= first {
				have, prevOK = true, kind == plainOrigin
				prev = o
				prev.Line = line
				prev.Off += pos
			} else {
				later++
			}
		}
		line++
		pos = next
	}
	switch {
	case !have:
		return Origin{}, ErrNoOrigin
	case later > 0:
		return Origin{}, ErrSeveralOrigins
	case !prevOK:
		return Origin{}, ErrExpression
	case prev.Value != start:
		return Origin{}, ErrMismatch
	}
	return prev, nil
}

// scanOrigin classifies one line (without its line ending). For a plain
// origin the returned Origin has the number's offset relative to the line.
func scanOrigin(line string) (originKind, Origin) {
	code := stripComment(line)
	i := skipBlanks(code, 0)
	rest := ""
	switch {
	case i < len(code) && code[i] == '*':
		j := skipBlanks(code, i+1)
		if j >= len(code) || code[j] != '=' || j+1 < len(code) && code[j+1] == '=' {
			return notOrigin, Origin{}
		}
		rest, i = code[j+1:], j+1
	default:
		n := directiveLen(code[i:])
		if n == 0 {
			return notOrigin, Origin{}
		}
		j := i + n
		if k := skipBlanks(code, j); k < len(code) && code[k] == '=' {
			j = k + 1
		}
		rest, i = code[j:], j
	}
	s := skipBlanks(rest, 0)
	e := len(rest)
	for e > s && (rest[e-1] == ' ' || rest[e-1] == '\t') {
		e--
	}
	o, ok := parseOriginNumber(rest[s:e])
	if !ok {
		return complexOrigin, Origin{}
	}
	o.Off = i + s
	o.Len = e - s
	return plainOrigin, o
}

// directiveLen returns the length of an origin directive name at the start of
// s ("!org", ".org", ".pc", "org"), 0 when s does not start with one. The name
// must be followed by a blank, "=" or the end.
func directiveLen(s string) int {
	for _, d := range [...]string{"!org", ".org", ".pc", "org"} {
		if len(s) >= len(d) && strings.EqualFold(s[:len(d)], d) {
			if len(s) == len(d) || s[len(d)] == ' ' || s[len(d)] == '\t' || s[len(d)] == '=' {
				return len(d)
			}
		}
	}
	return 0
}

func skipBlanks(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// stripComment cuts the comment off a line; a mark inside quotes does not
// count.
func stripComment(s string) string {
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == ';':
			return s[:i]
		case c == '/' && i+1 < len(s) && s[i+1] == '/':
			return s[:i]
		}
	}
	return s
}

// parseOriginNumber reads one literal $hex, %bin, 0xhex or decimal up to
// $FFFF and nothing else.
func parseOriginNumber(t string) (Origin, bool) {
	var o Origin
	base := 10
	digits := t
	switch {
	case strings.HasPrefix(t, "$"):
		o.Prefix, base, digits = "$", 16, t[1:]
	case strings.HasPrefix(t, "%"):
		o.Prefix, base, digits = "%", 2, t[1:]
	case len(t) > 2 && (t[:2] == "0x" || t[:2] == "0X"):
		o.Prefix, base, digits = t[:2], 16, t[2:]
	}
	if digits == "" || len(digits) > 20 {
		return o, false
	}
	var v uint32
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		d := -1
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
			o.Upper = true
		}
		if d < 0 || d >= base {
			return o, false
		}
		v = v*uint32(base) + uint32(d)
		if v > 0xFFFF {
			return o, false
		}
	}
	o.Value, o.Digits = v, len(digits)
	o.Padded = base == 10 && len(digits) > 1 && digits[0] == '0'
	return o, true
}

// Format writes v in the style of the original number: the same prefix,
// digit case and at least the same number of digits.
func (o Origin) Format(v uint32) string {
	switch o.Prefix {
	case "":
		s := strconv.FormatUint(uint64(v), 10)
		if o.Padded {
			s = pad(s, o.Digits)
		}
		return s
	case "%":
		return "%" + pad(strconv.FormatUint(uint64(v), 2), o.Digits)
	}
	s := strconv.FormatUint(uint64(v), 16)
	if o.Upper {
		s = strings.ToUpper(s)
	}
	return o.Prefix + pad(s, o.Digits)
}

func pad(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return strings.Repeat("0", width-len(s)) + s
}

// Edit returns the text edit that moves the origin to addr.
func (o Origin) Edit(addr uint32) (source.Edit, error) {
	if addr > 0xFFFF {
		return source.Edit{}, ErrOutOfRange
	}
	return source.Edit{Off: o.Off, Len: o.Len, Text: o.Format(addr)}, nil
}

// DragEdit is the whole drag: it finds the origin of seg in text and returns
// the edit that moves the segment to start at newStart. The segment must end
// below the end of the address space (size is the machine's).
func DragEdit(text string, seg Segment, newStart, size uint32) (source.Edit, error) {
	if seg.File == "" || seg.Line < 1 {
		return source.Edit{}, ErrNoSource
	}
	if seg.EndLine < seg.Line {
		return source.Edit{}, ErrNoSource // the lines of the segment are unknown
	}
	if newStart > size || seg.Size() > size-newStart {
		return source.Edit{}, ErrOutOfRange
	}
	o, err := FindOrigin(text, seg.Line, seg.EndLine, seg.Start)
	if err != nil {
		return source.Edit{}, err
	}
	return o.Edit(newStart)
}
