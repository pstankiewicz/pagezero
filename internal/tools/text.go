package tools

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"pagezero/internal/c64/petscii"
)

// Limits of the text converter.
const (
	MaxText = 16384 // bytes of input text
	MaxPad  = 255   // padding spaces at either end of a scroller
)

// TextSpec is the text to convert to C64 codes.
type TextSpec struct {
	Text string
	// Screen gives screen codes (what is poked into screen memory); false
	// gives PETSCII (what CHROUT prints).
	Screen bool
	// Lower selects the lower case / upper case character set (the one
	// SHIFT+C= switches to). Without it the upper case / graphics set is
	// meant, where a letter of either case gives the capital.
	Lower bool
	// Braces turns on {name}, {$hh} and {nnn} codes: control codes by name
	// ({clr}, {red}, {rvs on}), or a byte by number. A literal { is {{.
	Braces bool
	// PadStart and PadEnd add spaces at the ends: a scroller starts with a
	// screen's width of blanks and ends with one.
	PadStart, PadEnd int
	// Terminator is a byte to put at the end (a scroller reads up to it);
	// a negative value adds none.
	Terminator int
	// Bit7 sets bit 7 of the last character instead of (or before) the
	// terminator: the "last byte has the high bit" end of string.
	Bit7 bool
}

// Errors of the converter.
var (
	ErrTextLong = errors.New("text is too long")
	ErrPad      = errors.New("padding is too large")
)

// Convert turns the text into bytes.
func Convert(s TextSpec) ([]byte, error) {
	if len(s.Text) > MaxText {
		return nil, ErrTextLong
	}
	if s.PadStart < 0 || s.PadEnd < 0 || s.PadStart > MaxPad || s.PadEnd > MaxPad {
		return nil, ErrPad
	}
	space := byte(0x20)
	var out []byte
	for range s.PadStart {
		out = append(out, space)
	}
	text := s.Text
	for i := 0; i < len(text); {
		c := text[i]
		if c == '{' && s.Braces {
			if i+1 < len(text) && text[i+1] == '{' {
				b, err := s.char('{')
				if err != nil {
					return nil, err
				}
				out = append(out, b)
				i += 2
				continue
			}
			end := strings.IndexByte(text[i:], '}')
			if end < 0 || end > 40 {
				return nil, fmt.Errorf("missing } for the { at %d", i+1)
			}
			b, err := s.code(text[i+1 : i+end])
			if err != nil {
				return nil, err
			}
			out = append(out, b)
			i += end + 1
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == utf8.RuneError && size <= 1 {
			return nil, fmt.Errorf("byte %d is not valid text", i+1)
		}
		i += size
		if r == '\r' {
			continue // CRLF: the LF alone ends the line
		}
		b, err := s.char(r)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	for range s.PadEnd {
		out = append(out, space)
	}
	if s.Bit7 && len(out) > 0 {
		out[len(out)-1] |= 0x80
	}
	if s.Terminator >= 0 {
		out = append(out, byte(s.Terminator))
	}
	return out, nil
}

// petsciiOf maps one character to a PETSCII code.
func petsciiOf(r rune, lower bool) (byte, bool) {
	switch {
	case r >= 'a' && r <= 'z':
		return byte(r-'a') + 0x41, true
	case r >= 'A' && r <= 'Z':
		if lower {
			return byte(r-'A') + 0xC1, true
		}
		return byte(r-'A') + 0x41, true
	case r >= 0x20 && r <= 0x40: // space, digits, punctuation
		return byte(r), true
	}
	switch r {
	case '[':
		return 0x5B, true
	case ']':
		return 0x5D, true
	case '\\', '£':
		return 0x5C, true
	case '^', '↑':
		return 0x5E, true
	case '_', '←':
		return 0x5F, true
	case '|':
		return 0x7D, true
	case '~', 'π':
		return 0x7E, true
	case '`':
		return 0x27, true
	case '{':
		return 0x7B, true
	case '}':
		return 0x7D, true
	case '\n':
		return 0x0D, true
	case '\t':
		return 0x20, true
	}
	return 0, false
}

// char converts one character in the mode of the spec.
func (s TextSpec) char(r rune) (byte, error) {
	if r == '\n' && s.Screen {
		return 0, errors.New("a screen has no line break; use one line")
	}
	p, ok := petsciiOf(r, s.Lower)
	if !ok {
		return 0, fmt.Errorf("%q has no C64 code", r)
	}
	if !s.Screen {
		return p, nil
	}
	sc, ok := petscii.ToScreenCode(p)
	if !ok {
		return 0, fmt.Errorf("%q has no screen code", r)
	}
	return sc, nil
}

// controlCodes maps the squashed name of a PETSCII control code to it.
var controlCodes = func() map[string]byte {
	m := map[string]byte{}
	for c := 0; c < 256; c++ {
		if n, ok := petscii.ControlName(byte(c)); ok {
			m[squash(n)] = byte(c)
		}
	}
	m["clear"] = 0x93
	m["cls"] = 0x93
	m["cr"] = 0x0D
	m["enter"] = 0x0D
	m["lf"] = 0x0A
	m["delete"] = 0x14
	m["del"] = 0x14
	m["rvson"] = 0x12
	m["rvsoff"] = 0x92
	m["reverseon"] = 0x12
	m["reverseoff"] = 0x92
	m["white"] = 0x05
	m["black"] = 0x90
	m["red"] = 0x1C
	m["cyan"] = 0x9F
	m["purple"] = 0x9C
	m["green"] = 0x1E
	m["blue"] = 0x1F
	m["yellow"] = 0x9E
	m["orange"] = 0x81
	m["brown"] = 0x95
	m["lightred"] = 0x96
	m["darkgrey"] = 0x97
	m["grey"] = 0x98
	m["lightgreen"] = 0x99
	m["lightblue"] = 0x9A
	m["lightgrey"] = 0x9B
	m["up"] = 0x91
	m["down"] = 0x11
	m["left"] = 0x9D
	m["right"] = 0x1D
	m["space"] = 0x20
	return m
}()

// squash makes a code name comparable: lower case without spaces, dashes
// and underscores.
func squash(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			b = append(b, c+32)
		case c == ' ' || c == '-' || c == '_':
		default:
			b = append(b, c)
		}
	}
	return string(b)
}

// code reads the inside of {...}.
func (s TextSpec) code(in string) (byte, error) {
	in = strings.TrimSpace(in)
	if in == "" {
		return 0, errors.New("empty {}")
	}
	if in[0] == '$' || isDigit(in[0]) {
		v, err := ParseInt(in)
		if err != nil || v < 0 || v > 255 {
			return 0, fmt.Errorf("{%s} is not a byte", in)
		}
		return byte(v), nil
	}
	if s.Screen {
		return 0, fmt.Errorf("{%s}: screen codes take numbers only", in)
	}
	if b, ok := controlCodes[squash(in)]; ok {
		return b, nil
	}
	return 0, fmt.Errorf("{%s} is not a known code", in)
}

// ParseInt reads a whole number the way the dialogs take them: decimal, $hex,
// 0xhex, %binary or 0bbinary, with an optional minus sign.
func ParseInt(s string) (int, error) {
	s = strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(s, "-") {
		neg, s = true, strings.TrimSpace(s[1:])
	}
	base := 10
	switch {
	case strings.HasPrefix(s, "$"):
		base, s = 16, s[1:]
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
		base, s = 16, s[2:]
	case strings.HasPrefix(s, "%"):
		base, s = 2, s[1:]
	case strings.HasPrefix(s, "0b"), strings.HasPrefix(s, "0B"):
		base, s = 2, s[2:]
	}
	if s == "" || len(s) > 18 {
		return 0, errors.New("not a number")
	}
	v, err := strconv.ParseInt(s, base, 64)
	if err != nil || v > 1<<40 {
		return 0, errors.New("not a number")
	}
	if neg {
		v = -v
	}
	return int(v), nil
}

// ParseBytes reads a list of byte values separated by commas, spaces or
// semicolons ("$41, 66 0x43"). It reads at most MaxText bytes of text.
func ParseBytes(s string) ([]byte, error) {
	if len(s) > MaxText {
		return nil, ErrTextLong
	}
	var out []byte
	for _, tok := range splitStops(s) {
		tok = strings.TrimPrefix(tok, "!byte")
		tok = strings.TrimPrefix(tok, ".byte")
		if tok == "" {
			continue
		}
		v, err := ParseInt(tok)
		if err != nil || v < 0 || v > 255 {
			return nil, fmt.Errorf("%q is not a byte", tok)
		}
		out = append(out, byte(v))
	}
	return out, nil
}

// Decode turns C64 codes back into text. Letters and punctuation come out as
// the characters that Convert accepts; other codes as {name} for PETSCII
// control codes, else {$hh}, so Convert with Braces turns the text back into
// the same bytes.
func Decode(b []byte, screen, lower bool) string {
	var rev [256]rune
	// The first character that gives a code is its text: capitals come
	// before lower case letters in ASCII, so the upper case set shows
	// capitals.
	for r := rune(0x20); r < 0x7F; r++ {
		if r == '{' || r == '}' {
			continue
		}
		s := TextSpec{Screen: screen, Lower: lower}
		if c, err := s.char(r); err == nil && rev[c] == 0 {
			rev[c] = r
		}
	}
	var sb strings.Builder
	for _, c := range b {
		switch {
		case rev[c] != 0:
			sb.WriteRune(rev[c])
		case !screen && controlName(c) != "":
			sb.WriteString("{" + controlName(c) + "}")
		default:
			sb.WriteString("{" + hexDigits(int(c), 2, "$") + "}")
		}
	}
	return sb.String()
}

func controlName(c byte) string {
	n, ok := petscii.ControlName(c)
	if !ok {
		return ""
	}
	return strings.ToLower(n)
}
