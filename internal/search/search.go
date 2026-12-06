// Package search is the text search of the editor and of find in files.
//
// The engine is Go's regexp (RE2): every search runs in time linear in the
// text, whatever the pattern. This package is the one place of the program
// that imports regexp (the rest of the program reads text with hand-written
// scanners), because the user types the patterns here. Plain text is searched
// with the same engine, with the pattern quoted, so that case folding and
// whole words work the same way in both modes.
//
// Texts are LF-normalised byte slices (the editor's buffer holds them so, and
// find in files normalises what it reads). Offsets are byte offsets.
package search

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits. Patterns and replacements are bounded so that a pasted megabyte
// cannot stall the editor; counts and lists are bounded so that a pattern that
// matches everywhere cannot exhaust memory.
const (
	MaxPattern     = 1000  // bytes of a pattern
	MaxReplacement = 10000 // bytes of a replacement template
	MaxMatches     = 10000 // matches counted or listed for display
	// MaxReplaceBytes bounds the text a replace all produces for the matches.
	MaxReplaceBytes = 64 << 20
)

// Errors of Compile.
var (
	ErrEmpty   = errors.New("search: empty pattern")
	ErrTooLong = errors.New("search: pattern too long")
)

// Options say how a pattern is read.
type Options struct {
	Case  bool // case sensitive
	Word  bool // whole words only
	Regex bool // the pattern is a regular expression
}

// Matcher finds the matches of one pattern. It is safe for concurrent use.
type Matcher struct {
	re      *regexp.Regexp
	opts    Options
	pattern string
	// context is true when the result at one place depends on the text before
	// it (anchors, word boundaries), so a search that starts in the middle of
	// a line must start at the line's beginning.
	context bool
	// word: a literal pattern that must be a whole word; wordL and wordR say
	// which ends of the pattern are word characters and so need a boundary.
	word, wordL, wordR bool
}

// Compile prepares a pattern. In regular expression mode the pattern is RE2
// syntax with ^ and $ matching at every line; in plain mode it is literal.
// Whole word mode requires a word boundary at the ends of the match (for a
// plain pattern only at an end that is itself a word character).
func Compile(pattern string, o Options) (*Matcher, error) {
	if pattern == "" {
		return nil, ErrEmpty
	}
	if len(pattern) > MaxPattern {
		return nil, ErrTooLong
	}
	expr := pattern
	if !o.Regex {
		expr = regexp.QuoteMeta(pattern)
	}
	m := &Matcher{opts: o, pattern: pattern, context: o.Regex || o.Word}
	switch {
	case o.Word && o.Regex:
		// RE2's \b knows ASCII word characters only.
		expr = `\b(?:` + expr + `)\b`
	case o.Word:
		// A literal is checked by hand, with Unicode letters and digits.
		f, _ := utf8.DecodeRuneInString(pattern)
		g, _ := utf8.DecodeLastRuneInString(pattern)
		m.wordL, m.wordR, m.word = isWordRune(f), isWordRune(g), true
	}
	flags := "(?m"
	if !o.Case {
		flags += "i"
	}
	flags += ")"
	re, err := regexp.Compile(flags + expr)
	if err != nil {
		return nil, err
	}
	m.re = re
	return m, nil
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Options returns the options the matcher was compiled with.
func (m *Matcher) Options() Options { return m.opts }

// Pattern returns the pattern as typed.
func (m *Matcher) Pattern() string { return m.pattern }

// SameAs reports whether two matchers find the same things.
func (m *Matcher) SameAs(o *Matcher) bool {
	return m == o || m != nil && o != nil && m.pattern == o.pattern && m.opts == o.opts
}

// lineStart returns the offset of the start of the line holding off.
func lineStart(data []byte, off int) int {
	for off > 0 && data[off-1] != '\n' {
		off--
	}
	return off
}

// Find returns the first non-empty match of data that starts at or after from.
func (m *Matcher) Find(data []byte, from int) (start, end int, ok bool) {
	loc := m.findLoc(data, from, false)
	if loc == nil {
		return 0, 0, false
	}
	return loc[0], loc[1], true
}

// all returns the matches of data in order as index pairs (with the groups'
// indexes when asked for), at most n of them (all when n < 0). Empty matches
// are included, as Regexp does.
func (m *Matcher) all(data []byte, n int, groups bool) [][]int {
	switch {
	case m.word:
		return m.allWord(data, n)
	case groups:
		return m.re.FindAllSubmatchIndex(data, n)
	}
	pairs := m.re.FindAllIndex(data, n)
	out := make([][]int, len(pairs))
	for i, p := range pairs {
		out[i] = p
	}
	return out
}

// allWord finds the occurrences of a literal that are whole words. A refused
// occurrence is skipped one character on, so the search stays linear.
func (m *Matcher) allWord(data []byte, n int) [][]int {
	var out [][]int
	for pos := 0; pos <= len(data) && (n < 0 || len(out) < n); {
		loc := m.re.FindIndex(data[pos:])
		if loc == nil {
			break
		}
		s, e := pos+loc[0], pos+loc[1]
		if m.wordOK(data, s, e) {
			out = append(out, []int{s, e})
			pos = max(e, s+1)
			continue
		}
		_, w := utf8.DecodeRune(data[s:])
		pos = s + max(w, 1)
	}
	return out
}

func (m *Matcher) wordOK(data []byte, s, e int) bool {
	if m.wordL && s > 0 {
		if r, _ := utf8.DecodeLastRune(data[:s]); isWordRune(r) {
			return false
		}
	}
	if m.wordR && e < len(data) {
		if r, _ := utf8.DecodeRune(data[e:]); isWordRune(r) {
			return false
		}
	}
	return true
}

// shifted returns loc moved by base (indexes of groups that did not take part
// stay -1).
func shifted(loc []int, base int) []int {
	out := make([]int, len(loc))
	for i, v := range loc {
		if v >= 0 {
			v += base
		}
		out[i] = v
	}
	return out
}

// findLoc is Find that can also return the submatch indexes (for replacing).
func (m *Matcher) findLoc(data []byte, from int, groups bool) []int {
	if from < 0 {
		from = 0
	}
	if from > len(data) {
		return nil
	}
	base := from
	if m.context {
		base = lineStart(data, from)
	}
	// Matches that start before from are skipped, and there are at most
	// two per byte of the stretch before it; so n matches always reach the
	// first one at or after from.
	n := 2*(from-base) + 8
	for {
		locs := m.all(data[base:], n, groups)
		for _, l := range locs {
			if base+l[0] >= from && l[1] > l[0] {
				return shifted(l, base)
			}
		}
		if len(locs) < n {
			return nil
		}
		n *= 4
	}
}

// FindLast returns the last non-empty match that starts before the offset
// before.
func (m *Matcher) FindLast(data []byte, before int) (start, end int, ok bool) {
	loc := m.findLastLoc(data, before, false)
	if loc == nil {
		return 0, 0, false
	}
	return loc[0], loc[1], true
}

func (m *Matcher) findLastLoc(data []byte, before int, groups bool) []int {
	before = min(before, len(data))
	win := 1 << 16
	for {
		ws := lineStart(data, max(before-win, 0))
		var last []int
		for _, l := range m.all(data[ws:], -1, groups) {
			if ws+l[0] >= before {
				break
			}
			if l[1] > l[0] {
				last = l
			}
		}
		if last != nil {
			return shifted(last, ws)
		}
		if ws == 0 {
			return nil
		}
		win *= 4
	}
}

// Span is a match: the bytes [Start, End).
type Span struct{ Start, End int }

// FindAll returns the non-empty matches of data in order, at most limit of
// them (all when limit <= 0), and whether there were more.
func (m *Matcher) FindAll(data []byte, limit int) (spans []Span, more bool) {
	if limit <= 0 {
		for _, l := range m.all(data, -1, false) {
			if l[1] > l[0] {
				spans = append(spans, Span{l[0], l[1]})
			}
		}
		return spans, false
	}
	// Empty matches count against the number asked for, so ask for more and
	// filter; ask again for more when empty matches used them up.
	for n := 2*limit + 2; ; n *= 4 {
		spans = spans[:0]
		locs := m.all(data, n, false)
		for _, l := range locs {
			if l[1] <= l[0] {
				continue
			}
			if len(spans) == limit {
				return spans, true
			}
			spans = append(spans, Span{l[0], l[1]})
		}
		if len(locs) < n {
			return spans, false
		}
	}
}

// At reports whether data[start:end] is exactly one match found in its
// context, and returns the submatch indexes of it.
func (m *Matcher) At(data []byte, start, end int) (loc []int, ok bool) {
	if start < 0 || end > len(data) || end <= start {
		return nil, false
	}
	loc = m.findLoc(data, start, true)
	if loc == nil || loc[0] != start || loc[1] != end {
		return nil, false
	}
	return loc, true
}

// Replacement is the text that replaces data[Start:End].
type Replacement struct {
	Start, End int
	Text       []byte
}

// Template is a replacement text. In regular expression mode it may use $1,
// ${1} and ${name} for groups, $$ for a dollar sign, and \n, \t and \\;
// otherwise it is literal.
type Template struct {
	m    *Matcher
	text string
}

// Template prepares a replacement text for the matcher.
func (m *Matcher) Template(text string) (*Template, error) {
	if len(text) > MaxReplacement {
		return nil, ErrTooLong
	}
	t := &Template{m: m, text: text}
	if m.opts.Regex {
		t.text = unescape(text)
	}
	return t, nil
}

// unescape turns \n, \t and \\ into the characters and \$ into $$, so that
// what remains is a template for Regexp.Expand.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '$' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
			// $1x is group 1 followed by x (Regexp would read a group named 1x).
			j := i + 1
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			b.WriteString("${" + s[i+1:j] + "}")
			i = j - 1
			continue
		}
		if c == '$' && i+1 < len(s) && (s[i+1] == '$' || s[i+1] == '{') {
			// $$ and ${...} are Regexp's own: copy them whole.
			b.WriteByte(c)
			b.WriteByte(s[i+1])
			i++
			continue
		}
		if c != '\\' || i+1 == len(s) {
			b.WriteByte(c)
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '\\':
			b.WriteByte('\\')
		case '$':
			b.WriteString("$$")
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// Expand returns the replacement for the match loc (submatch indexes of data,
// as returned by At).
func (t *Template) Expand(data []byte, loc []int) []byte {
	if !t.m.opts.Regex {
		return []byte(t.text)
	}
	return t.m.re.Expand(nil, []byte(t.text), data, loc)
}

// ReplaceAt is the replacement for the match data[start:end]; ok is false when
// that is not a match.
func (t *Template) ReplaceAt(data []byte, start, end int) (text []byte, ok bool) {
	loc, ok := t.m.At(data, start, end)
	if !ok {
		return nil, false
	}
	return t.Expand(data, loc), true
}

// ReplaceAll returns the replacements of every non-empty match of data, in
// order. Their total size is bounded by MaxReplaceBytes; truncated says the
// list was cut.
func (t *Template) ReplaceAll(data []byte) (rs []Replacement, truncated bool) {
	size := 0
	for _, loc := range t.m.all(data, -1, true) {
		if loc[1] <= loc[0] {
			continue
		}
		text := t.Expand(data, loc)
		size += len(text) + loc[1] - loc[0]
		if size > MaxReplaceBytes {
			return rs, true
		}
		rs = append(rs, Replacement{loc[0], loc[1], text})
	}
	return rs, false
}

// Apply returns data with the replacements (ascending, not overlapping)
// made.
func Apply(data []byte, rs []Replacement) []byte {
	out := make([]byte, 0, len(data))
	pos := 0
	for _, r := range rs {
		out = append(out, data[pos:r.Start]...)
		out = append(out, r.Text...)
		pos = r.End
	}
	return append(out, data[pos:]...)
}

// MatchList is the matches of a text, capped.
type MatchList struct {
	Spans  []Span
	Capped bool // there are more matches than listed
}

// Count lists the matches of data (at most MaxMatches).
func (m *Matcher) Count(data []byte) MatchList {
	spans, more := m.FindAll(data, MaxMatches)
	return MatchList{Spans: spans, Capped: more}
}

// IndexOf returns the 0-based position in the list of the match that starts
// at start.
func (l MatchList) IndexOf(start int) (int, bool) {
	lo, hi := 0, len(l.Spans)
	for lo < hi {
		mid := (lo + hi) / 2
		if l.Spans[mid].Start < start {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(l.Spans) && l.Spans[lo].Start == start {
		return lo, true
	}
	return lo, false
}

// Matcher returns the matcher the template belongs to.
func (t *Template) Matcher() *Matcher { return t.m }
