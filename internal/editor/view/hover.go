package view

import (
	"image"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

// Hover help and go to definition. The editor only watches the pointer: when
// it rests on the text for hoverDwell it asks the owner with a HoverEvent,
// and the owner answers with ShowHover. The same wait over the info columns
// of the gutter asks the InfoTip function. A click with the platform's
// shortcut key (Cmd or Ctrl) asks for a DefinitionEvent.

// hoverDwell is how long the pointer rests before help is asked for.
const hoverDwell = 400 * time.Millisecond

// HoverEvent asks the owner for help on the text at Offset. Answer with
// ShowHover; no answer shows nothing.
type HoverEvent struct{ Offset int }

// DefinitionEvent asks the owner to go to the definition of the name at
// Offset (a Cmd/Ctrl+click).
type DefinitionEvent struct{ Offset int }

// HoverLine is a line of the help box.
type HoverLine struct {
	Text string
	Bold bool
}

// HoverInfo is the help for the bytes [Start, End) of the text.
type HoverInfo struct {
	Start, End int
	Lines      []HoverLine
}

const (
	maxHoverRows = 40
	maxHoverCols = 100
)

type hoverState struct {
	pt     image.Point
	due    time.Time
	armed  bool // waiting for the dwell time
	text   bool // the pointer is over the text (else over the info columns)
	line   int  // info columns: the line
	info   *HoverInfo
	ver    uint64 // buffer version the help was made for
	tip    string // the info columns' tooltip
	tipPt  image.Point
	hasTip bool
	top    int             // first help line shown (the box scrolls by wheel)
	rows   int             // help lines shown at the last draw
	total  int             // help lines in all
	box    image.Rectangle // where the box was drawn last (empty when not drawn)
}

// ShowHover shows help over the text. Lines beyond 40 and columns beyond 100
// are cut.
func (e *Editor) ShowHover(h HoverInfo) {
	if len(h.Lines) == 0 || h.Start < 0 || h.End < h.Start || h.End > e.Buf.Len() {
		return
	}
	if len(h.Lines) > maxHoverRows {
		h.Lines = h.Lines[:maxHoverRows]
	}
	e.hov.info, e.hov.ver, e.hov.top = &h, e.Buf.Version(), 0
}

// HideHover closes the help and the tooltip.
func (e *Editor) HideHover() {
	e.hov.info, e.hov.hasTip, e.hov.armed = nil, false, false
	e.hov.box, e.hov.top = image.Rectangle{}, 0
}

// hoverScroll scrolls a help box longer than the pane by whole rows when the
// wheel is over it; it reports whether the wheel was used.
func (e *Editor) hoverScroll(pt image.Point, dy float32) bool {
	h := &e.hov
	if h.info == nil || h.box.Empty() || !pt.In(h.box) || h.rows >= h.total || e.lineH <= 0 {
		return false
	}
	e.scrollAcc += int(dy)
	d := e.scrollAcc / e.lineH
	e.scrollAcc -= d * e.lineH
	h.top = max(min(h.top+d, h.total-h.rows), 0)
	return true
}

// hoverFit places a help box of n rows for a line whose top is at anchorY in
// a pane paneH high. It goes above the line when it fits there, else below,
// else on the side with more room with fewer rows (at least one). It returns
// the box top and the row count.
func hoverFit(anchorY, lineH, pad, paneH, n int) (y, rows int) {
	hgt := n*lineH + pad
	above := anchorY
	below := paneH - (anchorY + lineH)
	switch {
	case hgt <= above:
		return anchorY - hgt, n
	case hgt <= below:
		return anchorY + lineH, n
	case above > below:
		rows = max(min((above-pad)/lineH, n), 1)
		return max(anchorY-rows*lineH-pad, 0), rows
	}
	rows = max(min((below-pad)/lineH, n), 1)
	return anchorY + lineH, rows
}

// HoverShown reports whether help or a tooltip is showing.
func (e *Editor) HoverShown() bool { return e.hov.info != nil || e.hov.hasTip }

// hoverMove is called for every pointer move; now is the frame's time.
func (e *Editor) hoverMove(pt image.Point, now time.Time) {
	h := &e.hov
	if h.info != nil && !h.box.Empty() && pt.In(h.box) {
		return // over the box itself: it stays, so the wheel can scroll it
	}
	textW := e.size.X - e.mm.w
	inInfo := e.InfoTip != nil && e.infoW() > 0 && pt.X >= e.gutterW-e.foldColW()-e.infoW() && pt.X < e.gutterW-e.foldColW()
	inText := pt.X >= e.gutterW && pt.X < textW && pt.Y >= 0 && pt.Y < e.size.Y
	switch {
	case inInfo:
		line := e.lineAtRow(max(pt.Y, 0) / e.lineH)
		if h.hasTip && h.line == line {
			return
		}
		h.hasTip, h.info = false, nil
		h.armed, h.text, h.line, h.pt, h.due = true, false, line, pt, now.Add(hoverDwell)
	case inText:
		if h.info != nil {
			off := e.offsetAt(pt)
			if off >= h.info.Start && off <= h.info.End {
				return
			}
		}
		h.hasTip, h.info = false, nil
		h.armed, h.text, h.pt, h.due = true, true, pt, now.Add(hoverDwell)
	default:
		e.HideHover()
	}
}

// hoverTick fires the dwell timer; it returns the time to be called again
// (the zero Time for never).
func (e *Editor) hoverTick(now time.Time) time.Time {
	h := &e.hov
	if h.info != nil && h.ver != e.Buf.Version() {
		h.info = nil
	}
	if !h.armed {
		return time.Time{}
	}
	if now.Before(h.due) {
		return h.due
	}
	h.armed = false
	if h.text {
		off := e.offsetAt(h.pt)
		if e.pointOnText(h.pt) {
			e.events = append(e.events, HoverEvent{Offset: off})
		}
		return time.Time{}
	}
	if e.InfoTip != nil && h.line < e.Buf.Lines() {
		if tip := e.InfoTip(h.line); tip != "" {
			h.tip, h.tipPt, h.hasTip = tip, h.pt, true
		}
	}
	return time.Time{}
}

// pointOnText reports whether pt is over a character of its line, not past
// the end of it.
func (e *Editor) pointOnText(pt image.Point) bool {
	g, ok := e.screenRow(max(pt.Y, 0) / e.lineH)
	if !ok {
		return false
	}
	col := (max(pt.X-e.gutterW, 0)*64)/int(e.advance) + g.base
	return col < e.colOf[g.hi]
}

// hoverKey closes the help when a key is pressed.
func (e *Editor) hoverKey(ev key.Event) {
	if ev.State == key.Press {
		e.HideHover()
	}
}

// drawHover paints the help box (or the tooltip of the info columns) next to
// the place it is about.
func (e *Editor) drawHover(gtx, tgtx layout.Context, label widget.Label, text, bold, dim op.CallOp, textW int) {
	h := &e.hov
	var lines []HoverLine
	var anchor image.Point
	switch {
	case h.info != nil:
		lines = h.info.Lines
		x, row, ok := e.screenPos(h.info.Start, false)
		if !ok {
			return
		}
		anchor = image.Pt(x, row*e.lineH)
	case h.hasTip:
		lines = []HoverLine{{Text: h.tip}}
		anchor = image.Pt(h.tipPt.X, h.tipPt.Y/e.lineH*e.lineH)
	default:
		return
	}
	cols := 1
	for _, l := range lines {
		n := min(utf8.RuneCountInString(l.Text), maxHoverCols+1)
		if l.Bold {
			n += n/6 + 1 // the bold face is wider than the regular advance
		}
		cols = max(cols, n)
	}
	// The advance has a fractional part (26.6 fixed point): cutting it short
	// made the last column touch the border.
	pad := gtx.Dp(6)
	w := min((cols*int(e.advance)+63)/64+2*pad, textW)
	rowsAll := len(lines)
	y, rows := hoverFit(anchor.Y, e.lineH, pad, e.size.Y, rowsAll)
	hgt := rows*e.lineH + pad
	x := min(max(anchor.X, 0), max(textW-w, 0))
	top := 0
	if h.info != nil {
		h.top = max(min(h.top, rowsAll-rows), 0)
		top = h.top
	}
	lines = lines[top : top+rows]
	h.rows, h.total = rows, rowsAll
	box := clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+hgt)}
	h.box = image.Rectangle(box)
	paint.FillShape(gtx.Ops, e.Style.Gutter, box.Op())
	// The border is the muted text colour: the selection colour is nearly
	// invisible on a light theme.
	edge := e.Style.GutterText
	edge.A = 150
	paint.FillShape(gtx.Ops, edge, clip.Stroke{Path: box.Path(), Width: float32(max(gtx.Dp(1), 1))}.Op())
	defer box.Push(gtx.Ops).Pop()
	for i, l := range lines {
		mat := text
		if l.Bold {
			mat = bold
		}
		e.drawText(tgtx, label, clipRunes(l.Text, maxHoverCols+1), float32(x+pad), y+pad/2+i*e.lineH, mat)
	}
	_ = dim
}
