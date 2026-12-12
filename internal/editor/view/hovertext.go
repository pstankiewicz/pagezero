package view

import (
	"strings"
	"unicode/utf8"
)

// Plain-text help, for owners whose answer is a block of text (clangd, the C
// header index) and not styled lines. It goes through the same ShowHover as
// every other help.
const (
	hoverMaxText  = 8 << 10
	hoverTextCols = maxHoverCols - 2
	hoverMaxWord  = 256
)

// ShowHoverText shows text (several lines allowed, wrapped to the box) as
// help for the bytes [start, end) of the buffer. An empty text or a range
// outside the buffer shows nothing.
func (e *Editor) ShowHoverText(text string, start, end int) {
	if text == "" {
		return
	}
	if len(text) > hoverMaxText {
		text = strings.ToValidUTF8(text[:hoverMaxText], "") + "…"
	}
	lines := wrapLines(text, hoverTextCols)
	out := make([]HoverLine, len(lines))
	for i, l := range lines {
		out[i] = HoverLine{Text: l}
	}
	e.ShowHover(HoverInfo{Start: start, End: end, Lines: out})
}

// HoverText returns the text of the help (lines joined by newlines), or ""
// when none is showing.
func (e *Editor) HoverText() string {
	if e.hov.info == nil {
		return ""
	}
	var b strings.Builder
	for i, l := range e.hov.info.Lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l.Text)
	}
	return b.String()
}

// WordAt returns the identifier that contains byte offset (or ends at it):
// [start, end), and false when there is none.
func (e *Editor) WordAt(offset int) (start, end int, ok bool) {
	n := e.Buf.Len()
	if offset < 0 || offset > n {
		return 0, 0, false
	}
	start, end = offset, offset
	for start > 0 && offset-start < hoverMaxWord && isIdent(e.Buf.ByteAt(start-1)) {
		start--
	}
	for end < n && end-offset < hoverMaxWord && isIdent(e.Buf.ByteAt(end)) {
		end++
	}
	return start, end, end > start
}

// wrapLines cuts text into lines of at most cols runes, breaking at spaces
// where it can; at most maxHoverRows lines are kept.
func wrapLines(text string, cols int) []string {
	var out []string
	for _, ln := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		ln = strings.ReplaceAll(ln, "\t", "    ")
		for utf8.RuneCountInString(ln) > cols {
			r := []rune(ln)
			cut := cols
			for i := cols; i > cols/2; i-- {
				if r[i] == ' ' {
					cut = i
					break
				}
			}
			out = append(out, strings.TrimRight(string(r[:cut]), " "))
			ln = strings.TrimLeft(string(r[cut:]), " ")
			if len(out) >= maxHoverRows {
				break
			}
		}
		out = append(out, ln)
		if len(out) >= maxHoverRows {
			out = out[:maxHoverRows]
			out[maxHoverRows-1] += " …"
			break
		}
	}
	return out
}

// PrependHover puts lines before the help that shows for the same text; with
// no help showing it shows them alone.
func (e *Editor) PrependHover(h HoverInfo) {
	cur := e.hov.info
	if cur == nil || e.hov.ver != e.Buf.Version() || cur.End <= h.Start || h.End <= cur.Start || len(h.Lines) == 0 {
		e.ShowHover(h)
		return
	}
	lines := append(append([]HoverLine{}, h.Lines...), cur.Lines...)
	e.ShowHover(HoverInfo{Start: min(h.Start, cur.Start), End: max(h.End, cur.End), Lines: lines})
}
