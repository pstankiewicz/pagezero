package view

import (
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
)

// InlineSeg is one value shown after a line while the program is stopped.
type InlineSeg struct {
	Text string
	// Changed marks a value that differs from the previous stop.
	Changed bool
}

// inlineGap is the space between two values and before the register note, in
// characters.
const inlineGap = 2

// fitInline returns the leading segments that fit in the room between x
// (where the first one starts) and the right edge, each with the gap before
// the next, and the width in pixels they take. A segment that does not fit
// is left out, and so are the ones after it: a half value says little.
func fitInline(segs []InlineSeg, x, right, advance float32) ([]InlineSeg, float32) {
	end := x
	n := 0
	for _, s := range segs {
		w := float32(utf8.RuneCountInString(s.Text)) * advance
		if end+w > right {
			break
		}
		end += w + inlineGap*advance
		n++
	}
	return segs[:n], end - x
}

// drawInline draws the values after a line and the note (the registers of the
// stop line) after them when it fits and no value was left out.
func (e *Editor) drawInline(gtx layout.Context, label widget.Label, segs []InlineSeg, note string, x float32, y, right int, mat, changed op.CallOp) {
	adv := float32(e.advance) / 64
	fit, _ := fitInline(segs, x, float32(right), adv)
	for _, s := range fit {
		m := mat
		if s.Changed {
			m = changed
		}
		e.drawText(gtx, label, s.Text, x, y, m)
		x += (float32(utf8.RuneCountInString(s.Text)) + inlineGap) * adv
	}

	if note != "" && (len(fit) == len(segs) || len(fit) == 0) && x+float32(utf8.RuneCountInString(note))*adv <= float32(right) {
		e.drawText(gtx, label, note, x, y, mat)
	}
}
