package vim

import (
	"strings"
	"unicode/utf8"
)

// gq and gw: format lines to 'textwidth'.
//
// A paragraph is a run of lines with text, ended by a blank line, by a line
// without text after its comment leader, or by a line whose leader differs.
// It is joined into one line and broken again at blanks so that no line is
// wider than 'textwidth', except for a word that is wider by itself. Every
// line takes the indent of the first one; a comment leader (";", "//" and
// their repeats) stays in front of every line of its paragraph. Trailing
// blanks are dropped and blank lines are kept as they are.

// defaultTextWidth is the width gq uses when 'textwidth' is 0, as in Vim.
const defaultTextWidth = 79

// fmtLine is a line split into its indent, comment leader and text.
type fmtLine struct {
	indent string
	leader string // the leader with the blanks after it
	lead   string // the leader alone, for comparing
	text   string // the words, without the blanks around them
}

// splitFmtLine splits a line.
func splitFmtLine(l string) fmtLine {
	var f fmtLine
	i := 0
	for i < len(l) && (l[i] == ' ' || l[i] == '\t') {
		i++
	}
	f.indent = l[:i]
	rest := l[i:]
	j := 0
	switch {
	case strings.HasPrefix(rest, ";"):
		for j < len(rest) && rest[j] == ';' {
			j++
		}
	case strings.HasPrefix(rest, "//"):
		for j < len(rest) && rest[j] == '/' {
			j++
		}
	}
	f.lead = rest[:j]
	k := j
	for k < len(rest) && (rest[k] == ' ' || rest[k] == '\t') {
		k++
	}
	f.leader = rest[:k]
	f.text = strings.TrimRight(rest[k:], " \t\r")
	return f
}

// fmtWidth is the display width of s starting at column col.
func fmtWidth(s string, col, ts int) int {
	for i := 0; i < len(s); {
		if s[i] == '\t' {
			col += ts - col%ts
			i++
			continue
		}
		_, n := utf8.DecodeRuneInString(s[i:])
		col++
		i += n
	}
	return col
}

// formatText formats lines (without line breaks) to width tw.
func formatText(lines []string, tw, ts int, joinSpaces bool) []string {
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); {
		f := splitFmtLine(lines[i])
		if f.text == "" {
			// A blank line, or a leader alone: kept (blanks at its end go).
			out = append(out, strings.TrimRight(lines[i], " \t\r"))
			i++
			continue
		}
		para := []string{f.text}
		j := i + 1
		for j < len(lines) {
			g := splitFmtLine(lines[j])
			if g.text == "" || g.lead != f.lead {
				break
			}
			para = append(para, g.text)
			j++
		}
		out = append(out, breakParagraph(f, para, tw, ts, joinSpaces)...)
		i = j
	}
	return out
}

// breakParagraph joins the lines of text of a paragraph and breaks them
// again to width tw. first holds the indent and the leader.
func breakParagraph(first fmtLine, para []string, tw, ts int, joinSpaces bool) []string {
	var b strings.Builder
	for i, t := range para {
		if i > 0 {
			prev := para[i-1]
			b.WriteByte(' ')
			if joinSpaces && strings.IndexByte(".!?", prev[len(prev)-1]) >= 0 {
				b.WriteByte(' ')
			}
		}
		b.WriteString(t)
	}
	text := b.String()
	prefix := first.indent + first.leader
	var out []string
	cur := prefix
	empty := true // nothing but the prefix on the line yet
	for p := 0; p < len(text); {
		// A word and the blanks before it.
		g := p
		for p < len(text) && (text[p] == ' ' || text[p] == '\t') {
			p++
		}
		gap := text[g:p]
		w := p
		for p < len(text) && text[p] != ' ' && text[p] != '\t' {
			p++
		}
		word := text[w:p]
		if word == "" {
			break
		}
		switch {
		case empty:
			cur += word
			empty = false
		case fmtWidth(gap+word, fmtWidth(cur, 0, ts), ts) <= tw:
			cur += gap + word
		default:
			out = append(out, cur)
			cur = prefix + word
		}
	}
	return append(out, cur)
}

// opFormat is gq and gw on the lines l1 to l2. gw keeps the cursor on the
// same text (counted in characters that are not blank); gq puts it on the
// first non-blank of the last formatted line.
func (m *Machine) opFormat(l1, l2 int, keep bool, from int) bool {
	tw := m.sh.Opt.TextWidth
	if tw <= 0 {
		tw = defaultTextWidth
	}
	d := m.data()
	s := m.buf.LineStart(l1)
	e := lineEnd(d, m.buf.LineStart(l2))
	old := string(d.Slice(s, e))
	lines := formatText(strings.Split(old, "\n"), tw, m.ts(), m.sh.Opt.JoinSpaces)
	text := strings.Join(lines, "\n")
	// The cursor of gw: how many non-blank characters come before it.
	nb := -1
	if keep && from >= s && from <= e {
		nb = countNonBlank(old[:from-s])
	}
	if text != old {
		m.h.Edit(s, e, []byte(text))
	}
	switch {
	case nb >= 0:
		m.setCur(offsetOfNonBlank(text, nb) + s)
	case keep && from > e:
		m.setCur(from + len(text) - len(old))
	case keep:
		m.setCur(from)
	default:
		m.setCur(m.firstNB(l1 + len(lines) - 1))
	}
	return true
}

// countNonBlank counts the bytes of s that are not blanks.
func countNonBlank(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\n' {
			n++
		}
	}
	return n
}

// offsetOfNonBlank returns the offset of the n-th (0-based) byte of s that
// is not a blank, or len(s) when there are fewer.
func offsetOfNonBlank(s string, n int) int {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\n' {
			if n == 0 {
				return i
			}
			n--
		}
	}
	return len(s)
}
