package hvsc

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits on what is read from STIL.txt (the real file of HVSC 85 is 3.7 MB
// with about 19 thousand entries).
const (
	MaxSTILSize     = 64 << 20
	MaxSTILEntries  = 200_000
	maxSTILSections = 300  // per entry: the whole-file section and subtunes
	maxSTILItems    = 64   // per section
	maxSTILText     = 8192 // bytes per item
)

// Field names of STIL items.
const (
	FieldComment = "COMMENT"
	FieldName    = "NAME"
	FieldAuthor  = "AUTHOR"
	FieldTitle   = "TITLE"
	FieldArtist  = "ARTIST"
)

var stilFields = []string{FieldComment, FieldName, FieldAuthor, FieldTitle, FieldArtist}

// Item is one field of a STIL entry: a comment, or the name, author, title or
// artist of the original of a cover.
type Item struct {
	Field string
	Text  string
}

// Section is what STIL says about the whole file (Subtune 0) or about one
// subtune.
type Section struct {
	Subtune int
	Items   []Item
}

// STILEntry is the STIL entry of a file or of a directory.
type STILEntry struct {
	// Path is the path as written in STIL.txt, "/GAMES/A-F/File.sid" or
	// "/GAMES/A-F/" for a directory.
	Path     string
	Sections []Section
}

// For returns the items that apply to a subtune (1-based): those of the whole
// file first, then those of that subtune.
func (e *STILEntry) For(subtune int) []Item {
	if e == nil {
		return nil
	}
	var out []Item
	for _, s := range e.Sections {
		if s.Subtune == 0 || s.Subtune == subtune {
			out = append(out, s.Items...)
		}
	}
	return out
}

// STIL holds the entries of STIL.txt, looked up by path.
type STIL struct {
	entries map[string]*STILEntry // keyed by the folded path without the first slash
}

// Len is the number of entries (files and directories).
func (s *STIL) Len() int {
	if s == nil {
		return 0
	}
	return len(s.entries)
}

func stilKey(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(p, "/")
	return Fold(p)
}

// Lookup finds the entry of a file by its path in the collection ("GAMES/A-F/
// File.sid" or with a first slash; the case does not matter).
func (s *STIL) Lookup(path string) *STILEntry {
	if s == nil {
		return nil
	}
	return s.entries[stilKey(path)]
}

// ParseSTIL reads STIL.txt. An entry starts with a line that begins with a
// slash and names a file or, when it ends with a slash, a directory. After it
// come the fields, COMMENT, NAME, AUTHOR, TITLE and ARTIST, each a keyword and
// a colon at the start of a line (at most three spaces in: the real file
// right-aligns the keywords) and the text, which
// goes on over the lines that are indented further; a line "(#n)" starts the
// fields of subtune n. Lines that begin with a hash sign are comments of the
// file. Blank lines mean nothing. The parser is a single pass over the lines
// and never fails on content: what it does not understand is skipped. It
// reads at most MaxSTILSize bytes and keeps at most MaxSTILEntries entries;
// the error is only for a failing reader.
func ParseSTIL(r io.Reader) (*STIL, error) {
	st := &STIL{entries: map[string]*STILEntry{}}
	br := bufio.NewReaderSize(io.LimitReader(r, MaxSTILSize), 64<<10)
	var (
		cur  *STILEntry
		sec  *Section
		item *Item
		// skip: the fields of a subtune marker that was refused are dropped.
		skip bool
	)
	for {
		raw, err := readLine(br, maxLineLen)
		line := string(raw)
		if i := strings.IndexByte(line, 0); i >= 0 {
			line = line[:i]
		}
		line = stilText(strings.TrimRight(line, " \t\r"))
		switch {
		case line == "" || line[0] == '#':
			// blank or a comment of the file
		case line[0] == '/':
			if len(st.entries) >= MaxSTILEntries {
				return st, nil
			}
			cur = &STILEntry{Path: line}
			// A repeated path adds to the first entry.
			if old := st.entries[stilKey(line)]; old != nil {
				cur = old
			} else {
				st.entries[stilKey(line)] = cur
			}
			sec, item, skip = nil, nil, false
		case cur == nil:
			// text before the first entry
		case isSubtuneLine(strings.TrimLeft(line, " "), len(line)):
			t := strings.TrimLeft(line, " ")
			n, _ := strconv.Atoi(t[2 : len(t)-1])
			item = nil
			if len(cur.Sections) < maxSTILSections && n >= 1 && n <= 256 {
				cur.Sections = append(cur.Sections, Section{Subtune: n})
				sec, skip = &cur.Sections[len(cur.Sections)-1], false
			} else {
				sec, skip = nil, true
			}
		default:
			if f, text, ok := fieldLine(line); ok {
				if sec == nil && !skip && len(cur.Sections) < maxSTILSections {
					// Fields before any "(#n)": the whole file.
					if n := len(cur.Sections); n > 0 && cur.Sections[n-1].Subtune == 0 {
						sec = &cur.Sections[n-1]
					} else {
						cur.Sections = append(cur.Sections, Section{})
						sec = &cur.Sections[len(cur.Sections)-1]
					}
				}
				item = nil
				if sec != nil && len(sec.Items) < maxSTILItems {
					sec.Items = append(sec.Items, Item{Field: f, Text: clip(text, maxSTILText)})
					item = &sec.Items[len(sec.Items)-1]
				}
			} else if item != nil && (line[0] == ' ' || line[0] == '\t') {
				// A continuation of the text of the last item.
				if more := strings.TrimSpace(line); more != "" && len(item.Text) < maxSTILText {
					if item.Text != "" {
						item.Text += " "
					}
					item.Text = clip(item.Text+more, maxSTILText)
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return st, nil
		}
		if err != nil {
			return st, err
		}
	}
}

// cp1252 gives the characters of the bytes $80 to $9F of Windows-1252 (0 for
// an undefined byte).
var cp1252 = [32]rune{
	0x20AC, 0, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017D, 0,
	0, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0, 0x017E, 0x0178,
}

// stilText makes a line of STIL.txt fit to show: STIL.txt is Latin-1 text
// (with a few Windows-1252 characters in it), so a line that is not valid
// UTF-8 is converted from it, and control characters become spaces.
func stilText(l string) string {
	plain := true
	for i := 0; i < len(l); i++ {
		if c := l[i]; c < 0x20 && c != 0 || c == 0x7F {
			plain = false
			break
		}
	}
	if plain && utf8.ValidString(l) {
		return l
	}
	var sb strings.Builder
	sb.Grow(len(l) + 8)
	latin := !utf8.ValidString(l)
	for i := 0; i < len(l); {
		c := l[i]
		var r rune
		switch {
		case latin:
			r = rune(c)
			if c >= 0x80 && c < 0xA0 {
				if r = cp1252[c-0x80]; r == 0 {
					r = utf8.RuneError
				}
			}
			i++
		case c < utf8.RuneSelf:
			r = rune(c)
			i++
		default:
			var n int
			r, n = utf8.DecodeRuneInString(l[i:])
			i += n
		}
		if r < 0x20 || r == 0x7F || r >= 0x80 && r < 0xA0 {
			r = ' '
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// isSubtuneLine reports whether l is "(#n)" (n digits) with at most two spaces
// in front of it (total is the length of the line with them).
func isSubtuneLine(l string, total int) bool {
	if total-len(l) > 2 || len(l) < 4 || l[0] != '(' || l[1] != '#' || l[len(l)-1] != ')' {
		return false
	}
	for _, c := range l[2 : len(l)-1] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// fieldLine splits "KEYWORD: text" with at most three spaces before the keyword.
func fieldLine(l string) (field, text string, ok bool) {
	i := 0
	for i < len(l) && i < 4 && l[i] == ' ' {
		i++
	}
	if i > 3 {
		return "", "", false
	}
	rest := l[i:]
	for _, f := range stilFields {
		if len(rest) > len(f) && rest[len(f)] == ':' && rest[:len(f)] == f {
			return f, strings.TrimSpace(rest[len(f)+1:]), true
		}
	}
	return "", "", false
}

// clip cuts s to at most n bytes without splitting a character.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}
