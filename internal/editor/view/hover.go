package view

import (
	"image"
	"strings"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

// HoverEvent tells the owner that the pointer rests on a word: the bytes
// [Start, End) of the buffer. The owner may answer with ShowHover.
type HoverEvent struct{ Start, End int }

// Limits of the hover popup.
const (
	hoverMaxCols  = 80
	hoverMaxRows  = 16
	hoverMaxText  = 8 << 10
	hoverMaxLine  = 4096 // longer lines get no hover (the pointer would cost a scan of the line)
	hoverMaxWord  = 256
	hoverTextCols = hoverMaxCols - 2
)

type hover struct {
	lines []string
	start int
	ver   uint64
}

// ShowHover opens the popup next to the word that starts at byte offset
// start. Text may have several lines. An empty text, or a start outside the
// buffer, closes it.
func (e *Editor) ShowHover(text string, start int) {
	if text == "" || start < 0 || start > e.Buf.Len() {
		e.hov = nil
		return
	}
	if len(text) > hoverMaxText {
		text = strings.ToValidUTF8(text[:hoverMaxText], "") + "…"
	}
	e.hov = &hover{lines: wrapLines(text, hoverTextCols), start: start, ver: e.Buf.Version()}
}

// CloseHover closes the popup.
func (e *Editor) CloseHover() { e.hov = nil }

// HoverOpen reports whether the popup is showing.
func (e *Editor) HoverOpen() bool { return e.hov != nil }

// HoverText returns the text of the popup (wrapped lines joined by newlines),
// or "" when it is closed.
func (e *Editor) HoverText() string {
	if e.hov == nil {
		return ""
	}
	return strings.Join(e.hov.lines, "\n")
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

// hoverMove follows the pointer: when it rests on another word the owner is
// asked, when it left the word the popup closes. The pointer position is in
// pixels of the editor.
func (e *Editor) hoverMove(pt image.Point) {
	if e.drag != dragNone || pt.X < e.gutterW || pt.X >= e.size.X-e.mm.w || pt.Y < 0 || e.lineH <= 0 {
		e.hoverLeave()
		return
	}
	line := e.lineAtRow(pt.Y / e.lineH)
	if line >= e.Buf.Lines() || e.lineLen(line) > hoverMaxLine {
		e.hoverLeave()
		return
	}
	e.line = e.Buf.Line(line, e.line[:0])
	e.layoutLine(e.line)
	col := e.colAt(pt.X - int(e.advance)/128) // the column under the pointer, not the nearest edge
	idx := e.offsetAtCol(col)
	if idx >= len(e.line) || !isIdent(e.line[idx]) {
		e.hoverLeave()
		return
	}
	start, end, ok := e.WordAt(e.Buf.LineStart(line) + idx)
	if !ok {
		e.hoverLeave()
		return
	}
	if start == e.hoverKey && e.hoverSeen {
		return
	}
	e.hov = nil
	e.hoverKey, e.hoverSeen = start, true
	e.events = append(e.events, HoverEvent{Start: start, End: end})
}

func (e *Editor) lineLen(line int) int { return e.Buf.LineEnd(line) - e.Buf.LineStart(line) }

// hoverLeave closes the popup and forgets the word the pointer was on.
func (e *Editor) hoverLeave() {
	e.hov = nil
	e.hoverSeen = false
}

// wrapLines cuts text into lines of at most cols runes, breaking at spaces
// where it can; at most hoverMaxRows lines are kept.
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
			if len(out) >= hoverMaxRows {
				break
			}
		}
		out = append(out, ln)
		if len(out) >= hoverMaxRows {
			out = out[:hoverMaxRows]
			out[hoverMaxRows-1] += " …"
			break
		}
	}
	return out
}

// drawHover paints the popup above the word (below it when there is no room).
func (e *Editor) drawHover(gtx, tgtx layout.Context, label widget.Label, text op.CallOp, textW int) {
	h := e.hov
	if h == nil {
		return
	}
	if h.ver != e.Buf.Version() || h.start > e.Buf.Len() || e.visLines <= 0 {
		e.hov = nil
		return
	}
	line, _ := e.Buf.LineOf(h.start)
	row := e.visIndex(line) - e.visIndex(e.top)
	if row < 0 || row >= e.visLines {
		return
	}
	cols := 8
	for _, l := range h.lines {
		cols = max(cols, utf8.RuneCountInString(l))
	}
	adv := int(e.advance) / 64
	pad := gtx.Dp(6)
	w := min(cols*adv+2*pad, textW-e.gutterW)
	hgt := len(h.lines) * e.lineH
	x := e.gutterW + int(e.colX(e.displayCol(h.start)))
	x = min(max(x, e.gutterW), max(textW-w, e.gutterW))
	y := row*e.lineH - hgt
	if y < 0 {
		y = (row + 1) * e.lineH
	}
	box := clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+hgt)}
	paint.FillShape(gtx.Ops, e.Style.Gutter, box.Op())
	paint.FillShape(gtx.Ops, e.Style.Selection, clip.Stroke{Path: box.Path(), Width: 1}.Op())
	defer box.Push(gtx.Ops).Pop()
	for i, l := range h.lines {
		e.drawText(tgtx, label, clipRunes(l, (w-2*pad)/max(adv, 1)), float32(x+pad), y+i*e.lineH, text)
	}
}
