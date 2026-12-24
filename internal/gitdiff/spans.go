package gitdiff

import (
	"bytes"
	"strings"
)

// MaxSpanBytes is the largest text, old or new, that Spans compares. Spans
// runs on the UI goroutine (a reload, a local history restore), so it stays
// well under MaxBytes.
const MaxSpanBytes = 2 << 20

// Span is a replacement of the old bytes [Start, End) by Text.
type Span struct {
	Start, End int
	Text       []byte
}

// Spans returns the replacements, ascending and not overlapping, that turn
// old into cur: one per changed run of whole lines, so the lines between two
// changes are not touched. It reports false when the texts are not compared
// (over MaxSpanBytes, a CR in either, the diff limits reached); the caller
// then replaces the differing middle as one span. Equal texts give no spans.
func Spans(old, cur []byte) ([]Span, bool) {
	if bytes.Equal(old, cur) {
		return nil, true
	}
	if len(old) > MaxSpanBytes || len(cur) > MaxSpanBytes ||
		bytes.IndexByte(old, '\r') >= 0 || bytes.IndexByte(cur, '\r') >= 0 {
		return nil, false
	}
	// The diff compares lines without their line breaks; with a line break
	// after every line, a line run maps to an exact byte run.
	a, b := withEOL(old), withEOL(cur)
	r := Diff(a, b)
	if r == nil || r.Capped {
		return nil, false
	}
	ao, bo := lineStarts(a), lineStarts(b)
	out := make([]Span, 0, len(r.Hunks)+1)
	for _, h := range r.Hunks {
		out = append(out, Span{
			Start: ao[h.BaseStart], End: ao[h.BaseStart+h.BaseLen],
			Text: []byte(b[bo[h.CurStart]:bo[h.CurStart+h.CurLen]]),
		})
	}
	// The spans turn a into b. A last span that reaches the line break added
	// to old takes it in its text, so that on old they give b, or b without
	// its last byte when no span reaches the end.
	if n := len(out); n > 0 && out[n-1].End > len(old) {
		l := &out[n-1]
		s := min(l.Start, len(old))
		l.Text = append([]byte(a[s:l.Start]), l.Text...)
		l.Start, l.End = s, len(old)
	}
	out = fixTail(old, cur, out)
	if !bytes.Equal(apply(old, out), cur) {
		return nil, false
	}
	return out, true
}

// fixTail mends the spans when their result and cur differ only in a line
// break at the very end, which the line comparison does not see. Spans checks
// the result, so a case not handled here only costs the caller the marks.
func fixTail(old, cur []byte, out []Span) []Span {
	r := apply(old, out)
	n := len(out)
	atEnd := n > 0 && out[n-1].End == len(old)
	switch {
	case len(r) == len(cur)+1 && r[len(r)-1] == '\n': // one line break too many
		switch {
		case atEnd && len(out[n-1].Text) > 0:
			out[n-1].Text = out[n-1].Text[:len(out[n-1].Text)-1]
		case atEnd && out[n-1].Start > 0 && (n == 1 || out[n-2].End < out[n-1].Start):
			out[n-1].Start--
		case !atEnd && len(old) > 0:
			out = append(out, Span{Start: len(old) - 1, End: len(old)})
		}
	case len(r)+1 == len(cur) && cur[len(cur)-1] == '\n': // one missing
		if atEnd {
			out[n-1].Text = append(out[n-1].Text, '\n')
		} else {
			out = append(out, Span{Start: len(old), End: len(old), Text: []byte{'\n'}})
		}
	}
	return out
}

func withEOL(b []byte) string {
	if len(b) == 0 || b[len(b)-1] == '\n' {
		return string(b)
	}
	return string(b) + "\n"
}

// lineStarts returns the offset of every line of text (which ends with a line
// break or is empty) and len(text) after the last.
func lineStarts(text string) []int {
	out := make([]int, 0, strings.Count(text, "\n")+1)
	out = append(out, 0)
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			out = append(out, i+1)
		}
	}
	return out
}

func apply(data []byte, rs []Span) []byte {
	out := make([]byte, 0, len(data))
	pos := 0
	for _, r := range rs {
		if r.Start < pos || r.End < r.Start || r.End > len(data) {
			return nil
		}
		out = append(out, data[pos:r.Start]...)
		out = append(out, r.Text...)
		pos = r.End
	}
	return append(out, data[pos:]...)
}
