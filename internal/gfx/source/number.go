package source

import (
	"strconv"
	"strings"
)

// Style is how the numbers of a block are written.
type Style struct {
	Radix string // "$", "%", "0x", "0X", "0b", "0B", or "" for decimal
	Upper bool   // hex digits in upper case
	Width int    // digits, zero-padded (hex and binary)
}

// ParseNumber reads a literal byte value: $3c, %00111100, 0x3c, 0b1, 60. With
// c set it reads C literals instead: 0x3c, 0b1, an octal 074, a decimal with
// a u or l suffix, and a character literal such as 'A' or '\n'. It reports
// false for anything else and for values above 255.
func ParseNumber(token string, c bool) (int, bool) {
	t := strings.TrimSpace(token)
	if t == "" || len(t) > 12 {
		return 0, false
	}
	if c {
		if t[0] == '\'' {
			return parseCharLiteral(t)
		}
		for len(t) > 1 && strings.IndexByte("uUlL", t[len(t)-1]) >= 0 {
			t = t[:len(t)-1]
		}
	}
	switch {
	case t[0] == '$' && !c:
		return parseDigits(t[1:], 16)
	case t[0] == '%' && !c:
		return parseDigits(t[1:], 2)
	case len(t) > 2 && (t[:2] == "0x" || t[:2] == "0X"):
		return parseDigits(t[2:], 16)
	case len(t) > 2 && (t[:2] == "0b" || t[:2] == "0B"):
		return parseDigits(t[2:], 2)
	case c && len(t) > 1 && t[0] == '0':
		return parseDigits(t[1:], 8)
	}
	return parseDigits(t, 10)
}

func digitValue(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0')
	case b >= 'a' && b <= 'f':
		return int(b-'a') + 10
	case b >= 'A' && b <= 'F':
		return int(b-'A') + 10
	}
	return -1
}

func parseDigits(s string, base int) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		d := digitValue(s[i])
		if d < 0 || d >= base {
			return 0, false
		}
		n = n*base + d
		if n > 0xFF {
			return 0, false
		}
	}
	return n, true
}

// parseCharLiteral reads 'A', '\n', '\\', '\”, '\x41', '\101'.
func parseCharLiteral(t string) (int, bool) {
	if len(t) < 3 || t[len(t)-1] != '\'' {
		return 0, false
	}
	b := t[1 : len(t)-1]
	if b[0] != '\\' {
		if len(b) != 1 || b[0] == '\'' {
			return 0, false
		}
		return int(b[0]), true
	}
	if len(b) == 2 {
		switch b[1] {
		case 'n':
			return 10, true
		case 'r':
			return 13, true
		case 't':
			return 9, true
		case 'a':
			return 7, true
		case 'b':
			return 8, true
		case 'f':
			return 12, true
		case 'v':
			return 11, true
		case '0':
			return 0, true
		case '\\', '\'', '"', '?':
			return int(b[1]), true
		}
	}
	if len(b) > 2 && b[1] == 'x' {
		return parseDigits(b[2:], 16)
	}
	if len(b) > 1 && b[1] >= '0' && b[1] <= '7' {
		return parseDigits(b[1:], 8)
	}
	return 0, false
}

func isDigits(s string, base int) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if d := digitValue(s[i]); d < 0 || d >= base {
			return false
		}
	}
	return true
}

// StyleOf reads the style of a block from the tokens of its first line: the
// radix of the first token, the case of the hex digits and the zero padding.
// An octal, suffixed or character value in C gives 0x.
func StyleOf(tokens []string, c bool) Style {
	first := ""
	if len(tokens) > 0 {
		first = strings.TrimSpace(tokens[0])
	}
	radix, digits := "$", ""
	if c {
		radix = "0x"
	}
	found := false
	for _, p := range []string{"$", "%", "0x", "0X", "0b", "0B"} {
		if strings.HasPrefix(first, p) && !(c && (p == "$" || p == "%")) {
			radix, digits, found = p, first[len(p):], true
			break
		}
	}
	if !found && isDigits(first, 10) && !(c && len(first) > 1 && first[0] == '0') {
		return Style{}
	}
	st := Style{Radix: radix}
	last := radix[len(radix)-1]
	if last == 'x' || last == 'X' || last == '$' {
		letters, upper := 0, 0
		for _, t := range tokens {
			t = strings.TrimSpace(t)
			if len(t) <= len(radix) {
				continue
			}
			for i := len(radix); i < len(t); i++ {
				if b := t[i]; b >= 'a' && b <= 'z' {
					letters++
				} else if b >= 'A' && b <= 'Z' {
					letters++
					upper++
				}
			}
		}
		st.Upper = letters > 0 && upper == letters
		st.Width = 2
		if isDigits(digits, 16) {
			st.Width = len(digits)
		}
	} else {
		st.Width = 8
		if isDigits(digits, 2) {
			st.Width = len(digits)
		}
	}
	st.Width = max(1, min(st.Width, 8))
	return st
}

// Format writes v in the style.
func (s Style) Format(v byte) string {
	switch s.Radix {
	case "":
		return strconv.Itoa(int(v))
	case "%", "0b", "0B":
		return s.Radix + pad(strconv.FormatUint(uint64(v), 2), s.Width)
	}
	d := strconv.FormatUint(uint64(v), 16)
	if s.Upper {
		d = strings.ToUpper(d)
	}
	return s.Radix + pad(d, s.Width)
}

func pad(d string, width int) string {
	if len(d) >= width {
		return d
	}
	return strings.Repeat("0", width-len(d)) + d
}
