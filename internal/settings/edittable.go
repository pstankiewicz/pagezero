package settings

import (
	"errors"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// EditKind says why an edit of the settings file was refused.
type EditKind int

const (
	// EditBroken: the file does not load now, and the edit would not
	// repair it.
	EditBroken EditKind = iota + 1
	// EditWouldBreak: the file loads now, but would not after the edit.
	EditWouldBreak
	// EditNotSimple: the table or the key is written in a form (a
	// multi-line inline table, a nested key) that cannot be edited in
	// place; the user edits it by hand.
	EditNotSimple
)

// EditError is returned when an edit of the settings file was refused. The
// file was not written.
type EditError struct {
	Kind EditKind
	Key  string // the dotted key of the problem, when known
	Line int    // the 1-based line of the problem, 0 when not known
	Err  error  // the load error behind EditBroken and EditWouldBreak
}

func (e *EditError) Error() string {
	var what string
	switch e.Kind {
	case EditBroken:
		what = "the settings file does not load"
	case EditWouldBreak:
		what = "the edit would make the settings file unreadable"
	default:
		what = "the settings file writes this key in a form that cannot be edited in place"
	}
	if e.Key != "" {
		what += " (" + e.Key + ")"
	}
	if e.Err != nil {
		return "settings: " + what + ": " + strings.TrimPrefix(e.Err.Error(), "settings: ")
	}
	return "settings: " + what
}

func (e *EditError) Unwrap() error { return e.Err }

// newEditError builds an EditError and takes the line and the key from a TOML
// parse error when err holds one.
func newEditError(kind EditKind, key string, err error) *EditError {
	e := &EditError{Kind: kind, Key: key, Err: err}
	var pe toml.ParseError
	if errors.As(err, &pe) {
		e.Line = pe.Position.Line
		if e.Key == "" {
			e.Key = pe.LastKey
		}
	}
	return e
}

// LoadErrorLine is the 1-based line of a settings load error, 0 when the
// error has none (a value that is out of range, an unreadable file).
func LoadErrorLine(err error) int {
	var pe toml.ParseError
	if errors.As(err, &pe) {
		return pe.Position.Line
	}
	return 0
}

// setTableKey sets "key = value" in [table] of TOML text: it replaces the
// line of the key if the table has one (and the lines its array or string
// value goes on over), else adds the line at the end of the table, else adds
// the table. A table written as dotted keys at the root ("editor.minimap =")
// or as a one-line inline table ("editor = { ... }") is edited in place; a
// form that cannot be edited simply gives an EditNotSimple error. Headers and
// keys match whatever their quoting and spacing; a UTF-8 BOM and the file's
// line ending (LF or CRLF) are kept. One pass over the lines, no pattern
// matching.
func setTableKey(text, table, key, value string) (string, error) {
	bom := ""
	if strings.HasPrefix(text, "\ufeff") {
		bom, text = "\ufeff", text[len("\ufeff"):]
	}
	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}
	cr := strings.TrimSuffix(eol, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += eol // every line then ends with a line break
	}
	want := strings.Split(table, ".")
	full := table + "." + key
	lines := strings.Split(text, "\n")
	in, root := false, true
	last, rootLast := -1, -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			root = false
			p, ok := headerPath(t)
			in = ok && samePath(p, want)
			if in {
				last = i
			}
			continue
		}
		if t == "" {
			continue
		}
		if in {
			if p, _, ok := keyPath(t); ok && len(p) == 1 && p[0] == key {
				end := valueEnd(lines, i)
				lines[i] = key + " = " + value + trailingComment(lines[end]) + lineCR(lines[end])
				lines = append(lines[:i+1], lines[end+1:]...)
				return bom + strings.Join(lines, "\n"), nil
			}
			last = i
			continue
		}
		if !root || t[0] == '#' {
			continue
		}
		p, rest, ok := keyPath(t)
		if !ok || len(p) < len(want) || !samePath(p[:len(want)], want) {
			continue
		}
		switch sub := p[len(want):]; {
		case len(sub) == 1 && sub[0] == key:
			end := valueEnd(lines, i)
			head := l[:strings.Index(l, t)] + strings.TrimSpace(t[:len(t)-len(rest)-1])
			lines[i] = head + " = " + value + trailingComment(lines[end]) + lineCR(lines[end])
			lines = append(lines[:i+1], lines[end+1:]...)
			return bom + strings.Join(lines, "\n"), nil
		case len(sub) == 0:
			nl, err := setInlineKey(l, rest, key, value, full)
			if err != nil {
				return "", err
			}
			lines[i] = nl
			return bom + strings.Join(lines, "\n"), nil
		default:
			rootLast = valueEnd(lines, i) // after the whole value, an array may go on over lines
		}
	}
	add := func(at int, line string) string {
		lines = append(lines[:at+1], append([]string{line + cr}, lines[at+1:]...)...)
		return bom + strings.Join(lines, "\n")
	}
	switch {
	case last >= 0:
		return add(last, key+" = "+value), nil
	case rootLast >= 0:
		return add(rootLast, full+" = "+value), nil
	}
	out := strings.TrimRight(text, "\r\n")
	if out != "" {
		out += eol + eol
	}
	return bom + out + "[" + table + "]" + eol + key + " = " + value + eol, nil
}

// trailingComment returns the comment that ends the last line of a value
// (the spaces before the "#" included, no line break), or "" when there is
// none. A "#" inside a string is not a comment; a line it cannot tell is read
// as having none.
func trailingComment(l string) string {
	var quote byte
	for k := 0; k < len(l); k++ {
		c := l[k]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				k++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#':
			s := k
			for s > 0 && (l[s-1] == ' ' || l[s-1] == '\t') {
				s--
			}
			return strings.TrimRight(l[s:], "\r")
		}
	}
	return ""
}

// lineCR is "\r" when the line (split at "\n") ended in CRLF.
func lineCR(l string) string {
	if strings.HasSuffix(l, "\r") {
		return "\r"
	}
	return ""
}

func samePath(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// headerPath reads the name of a table header line ("[ a . "b" ] # c"). An
// array of tables ("[[a]]") or a malformed header gives ok false.
func headerPath(t string) ([]string, bool) {
	if strings.HasPrefix(t, "[[") {
		return nil, false
	}
	p, rest, ok := scanKeyPath(t[1:])
	if !ok || !strings.HasPrefix(rest, "]") {
		return nil, false
	}
	rest = strings.TrimSpace(rest[1:])
	return p, rest == "" || rest[0] == '#'
}

// keyPath reads the key of a "key = value" line and returns the text after
// the "=".
func keyPath(t string) ([]string, string, bool) {
	p, rest, ok := scanKeyPath(t)
	if !ok || !strings.HasPrefix(rest, "=") {
		return nil, "", false
	}
	return p, rest[1:], true
}

// scanKeyPath reads a dotted TOML key at the start of s: bare, "basic" or
// 'literal' parts with optional spaces around the dots. rest is what follows
// the key and the spaces after it.
func scanKeyPath(s string) (parts []string, rest string, ok bool) {
	for {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			return nil, "", false
		}
		var part string
		switch s[0] {
		case '"':
			end := 1
			for end < len(s) && s[end] != '"' {
				if s[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(s) {
				return nil, "", false
			}
			u, err := strconv.Unquote(s[:end+1])
			if err != nil {
				u = s[1:end] // an escape Go does not know: it matches nothing we write
			}
			part, s = u, s[end+1:]
		case '\'':
			end := strings.IndexByte(s[1:], '\'')
			if end < 0 {
				return nil, "", false
			}
			part, s = s[1:1+end], s[end+2:]
		default:
			end := 0
			for end < len(s) && isBareKeyByte(s[end]) {
				end++
			}
			if end == 0 {
				return nil, "", false
			}
			part, s = s[:end], s[end:]
		}
		parts = append(parts, part)
		s = strings.TrimLeft(s, " \t")
		if !strings.HasPrefix(s, ".") {
			return parts, s, true
		}
		s = s[1:]
	}
}

func isBareKeyByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// setInlineKey sets key in the one-line inline table that is the value of the
// root line l (rest is the text after its "="). A table that goes on over
// more lines, a nested key or a value that is not an inline table gives an
// EditNotSimple error.
func setInlineKey(l, rest, key, value, full string) (string, error) {
	notSimple := &EditError{Kind: EditNotSimple, Key: full}
	v := strings.TrimLeft(rest, " \t")
	if !strings.HasPrefix(v, "{") {
		return "", notSimple
	}
	start := len(l) - len(v) // the "{" in l
	pairs, end, ok := splitInline(v)
	if !ok {
		return "", notSimple
	}
	found := false
	var out []string
	for _, p := range pairs {
		p = strings.TrimSpace(p)
		if p == "" {
			if len(pairs) == 1 {
				continue // "{}"
			}
			return "", notSimple
		}
		kp, _, ok := keyPath(p)
		if !ok {
			return "", notSimple
		}
		if kp[0] == key {
			if len(kp) != 1 {
				return "", notSimple
			}
			p, found = key+" = "+value, true
		}
		out = append(out, p)
	}
	if !found {
		out = append(out, key+" = "+value)
	}
	return l[:start] + "{ " + strings.Join(out, ", ") + " }" + v[end+1:], nil
}

// splitInline splits the inline table that starts v ("{ ... }") at its
// top-level commas and returns the index of the closing brace. A table that
// does not close on this line, or holds a multi-line string, gives ok false.
func splitInline(v string) (pairs []string, end int, ok bool) {
	depth, from := 0, 1
	var quote byte
	for k := 0; k < len(v); k++ {
		c := v[k]
		switch {
		case quote != 0:
			if c == '\\' && quote == '"' {
				k++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			if strings.HasPrefix(v[k:], string([]byte{c, c, c})) {
				return nil, 0, false
			}
			quote = c
		case c == '{' || c == '[':
			depth++
		case c == '}' || c == ']':
			depth--
			if depth == 0 {
				if c != '}' {
					return nil, 0, false
				}
				return append(pairs, v[from:k]), k, true
			}
		case c == ',' && depth == 1:
			pairs = append(pairs, v[from:k])
			from = k + 1
		case c == '#':
			return nil, 0, false
		}
	}
	return nil, 0, false
}
