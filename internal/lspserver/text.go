package lspserver

import (
	"strings"

	"pagezero/internal/lsp"
)

// MaxDocBytes is the largest document the server analyses. A bigger one is
// kept (the editor still edits it) but gets no answers.
const MaxDocBytes = 2 << 20

// text is one version of a document. It implements langedit.Text (and
// addrref.Text) over the raw bytes of the editor, so byte offsets are those
// of the client's text, with CRLF as it is; only the lines are cut as the
// protocol cuts them (LF, CRLF or a lone CR).
type text struct {
	s   string
	idx *lsp.LineIndex
	ver uint64
}

func newText(s string, ver uint64) *text {
	return &text{s: s, idx: lsp.NewLineIndex(s), ver: ver}
}

func (t *text) Len() int        { return len(t.s) }
func (t *text) Lines() int      { return t.idx.Lines() }
func (t *text) Version() uint64 { return t.ver }
func (t *text) Bytes() []byte   { return []byte(t.s) }

func (t *text) LineStart(line int) int { return t.idx.LineStart(line) }

func (t *text) LineOf(offset int) (line, col int) {
	offset = min(max(offset, 0), len(t.s))
	line = t.idx.Position(offset).Line
	return line, offset - t.idx.LineStart(line)
}

func (t *text) Slice(start, end int, dst []byte) []byte {
	start = min(max(start, 0), len(t.s))
	end = min(max(end, start), len(t.s))
	return append(dst, t.s[start:end]...)
}

// lineSpan is the byte range of the content of a line, without its break.
func (t *text) lineSpan(line int) (int, int) {
	if line < 0 || line >= t.idx.Lines() {
		return len(t.s), len(t.s)
	}
	start := t.idx.LineStart(line)
	end := len(t.s)
	if line+1 < t.idx.Lines() {
		end = t.idx.LineStart(line + 1)
	}
	if end > start && t.s[end-1] == '\n' {
		end--
	}
	if end > start && t.s[end-1] == '\r' {
		end--
	}
	return start, end
}

// Line appends the bytes of a 0-based line without its break.
func (t *text) Line(line int, dst []byte) []byte {
	a, b := t.lineSpan(line)
	return append(dst, t.s[a:b]...)
}

// lineString is a line as a string, without its break.
func (t *text) lineString(line int) string {
	a, b := t.lineSpan(line)
	return t.s[a:b]
}

// pos converts a byte offset into a protocol position.
func (t *text) pos(off int) lsp.Position { return t.idx.Position(off) }

// rng converts a byte range into a protocol range.
func (t *text) rng(a, b int) lsp.Range { return lsp.Range{Start: t.pos(a), End: t.pos(b)} }

// colRange is the range of a 0-based line from byte column c0 to c1 of it.
func (t *text) colRange(line, c0, c1 int) lsp.Range {
	s, e := t.lineSpan(line)
	a := min(s+max(c0, 0), e)
	b := min(max(s+c1, a), e)
	return t.rng(a, b)
}

// applyChange replaces the range of s by repl and returns the new text. A
// nil range replaces everything.
func applyChange(s string, r *lsp.Range, repl string) string {
	if r == nil {
		return repl
	}
	x := lsp.NewLineIndex(s)
	a, b := x.Offset(r.Start), x.Offset(r.End)
	if b < a {
		a, b = b, a
	}
	var sb strings.Builder
	sb.Grow(len(s) - (b - a) + len(repl))
	sb.WriteString(s[:a])
	sb.WriteString(repl)
	sb.WriteString(s[b:])
	return sb.String()
}
