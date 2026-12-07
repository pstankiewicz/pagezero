package i18n

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// parseMessages reads a locale file: the subset of TOML that go-i18n
// message files use here, one `id = "text"` per line. It accepts bare keys,
// basic strings with the TOML escapes, comments, blank lines and CRLF line
// ends, and rejects everything else (tables, other value types, other
// string forms, duplicate keys), so a file it reads means the same to any
// TOML reader; a test compares it with the TOML package on every file.
//
// It is a single linear pass. Texts without escapes are substrings of
// data, which is embedded, so they cost no copy.
func parseMessages(data string) (map[string]string, error) {
	if !utf8.ValidString(data) {
		return nil, errors.New("not UTF-8")
	}
	m := make(map[string]string, strings.Count(data, "\n")+1)
	line := 0
	for len(data) > 0 {
		line++
		var row string
		if i := strings.IndexByte(data, '\n'); i >= 0 {
			row, data = data[:i], data[i+1:]
		} else {
			row, data = data, ""
		}
		row = strings.TrimSuffix(row, "\r")
		id, text, err := parseRow(row)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		if id == "" {
			continue
		}
		if _, dup := m[id]; dup {
			return nil, fmt.Errorf("line %d: %s is defined twice", line, id)
		}
		m[id] = text
	}
	return m, nil
}

// parseRow reads one line. A blank or comment line gives an empty id.
func parseRow(row string) (id, text string, err error) {
	s := trimSpace(row)
	if s == "" || s[0] == '#' {
		return "", "", checkComment(s)
	}
	n := 0
	for n < len(s) && isKeyByte(s[n]) {
		n++
	}
	if n == 0 {
		return "", "", errors.New("expected a message id")
	}
	id, s = s[:n], trimSpace(s[n:])
	if s == "" || s[0] != '=' {
		return "", "", fmt.Errorf("expected = after %s", id)
	}
	s = trimSpace(s[1:])
	if s == "" || s[0] != '"' || strings.HasPrefix(s, `"""`) {
		return "", "", fmt.Errorf("%s: expected a one-line \"string\"", id)
	}
	text, rest, err := parseBasicString(s[1:])
	if err != nil {
		return "", "", fmt.Errorf("%s: %w", id, err)
	}
	rest = trimSpace(rest)
	if rest != "" && rest[0] != '#' {
		return "", "", fmt.Errorf("%s: unexpected text after the string", id)
	}
	if err := checkComment(rest); err != nil {
		return "", "", fmt.Errorf("%s: %w", id, err)
	}
	return id, text, nil
}

// parseBasicString reads the rest of a basic string after its opening
// quote and returns the text and what follows the closing quote.
func parseBasicString(s string) (text, rest string, err error) {
	var b strings.Builder // used only when there are escapes
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '"':
			if start == 0 { // no escapes: a substring of the file
				return s[:i], s[i+1:], nil
			}
			b.WriteString(s[start:i])
			return b.String(), s[i+1:], nil
		case c == '\\':
			if i+1 >= len(s) {
				return "", "", errors.New("unterminated string")
			}
			b.WriteString(s[start:i])
			n, err := writeEscape(&b, s[i+1:])
			if err != nil {
				return "", "", err
			}
			i += 1 + n
			start = i
		case c < 0x20 && c != '\t' || c == 0x7f:
			return "", "", fmt.Errorf("control character %#x in a string", c)
		default:
			i++
		}
	}
	return "", "", errors.New("unterminated string")
}

// writeEscape writes the character of the escape at the start of s (after
// the backslash) and returns how many bytes of s it used.
func writeEscape(b *strings.Builder, s string) (int, error) {
	switch s[0] {
	case 'b':
		b.WriteByte('\b')
	case 't':
		b.WriteByte('\t')
	case 'n':
		b.WriteByte('\n')
	case 'f':
		b.WriteByte('\f')
	case 'r':
		b.WriteByte('\r')
	case '"':
		b.WriteByte('"')
	case '\\':
		b.WriteByte('\\')
	case 'u', 'U':
		n := 4
		if s[0] == 'U' {
			n = 8
		}
		if len(s) < 1+n {
			return 0, errors.New("short \\u escape")
		}
		var r rune
		for _, h := range []byte(s[1 : 1+n]) {
			d, ok := hexDigit(h)
			if !ok {
				return 0, errors.New("bad \\u escape")
			}
			r = r<<4 | rune(d)
		}
		if !utf8.ValidRune(r) {
			return 0, fmt.Errorf("\\u escape %X is not a character", r)
		}
		b.WriteRune(r)
		return 1 + n, nil
	default:
		return 0, fmt.Errorf("unknown escape \\%c", s[0])
	}
	return 1, nil
}

// checkComment rejects control characters in a comment, as TOML does.
func checkComment(s string) error {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 && c != '\t' || c == 0x7f {
			return fmt.Errorf("control character %#x in a comment", c)
		}
	}
	return nil
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func isKeyByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// trimSpace trims TOML whitespace (spaces and tabs).
func trimSpace(s string) string {
	return strings.Trim(s, " \t")
}
