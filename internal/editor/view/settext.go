package view

import (
	"bytes"

	"pagezero/internal/editor/buffer"
)

// SetText replaces the text with a reformatted version of it as one undo
// step. Only the stretch between the common beginning and end of the old and
// new text is edited, so folds, marks and breakpoints outside it stay, and the
// caret keeps its offset when it lies outside that stretch. It reports
// whether the text changed.
func (e *Editor) SetText(text []byte) bool {
	text = eolText(text)
	old := e.text()
	if bytes.Equal(old, text) {
		return false
	}
	pre := 0
	for pre < len(old) && pre < len(text) && old[pre] == text[pre] {
		pre++
	}
	suf := 0
	for suf < len(old)-pre && suf < len(text)-pre && old[len(old)-1-suf] == text[len(text)-1-suf] {
		suf++
	}
	head := e.prim().head
	before := e.selsSnapshot()
	oldEnd := len(old) - suf
	newEnd := len(text) - suf
	at := head
	switch {
	case head >= oldEnd:
		at = head + (newEnd - oldEnd)
	case head > pre:
		at = pre
	}
	e.box = nil
	e.own++
	defer func() { e.own-- }()
	e.Buf.BatchSel(buffer.Other, before, func() []buffer.Sel {
		e.rawEdit(pre, oldEnd, text[pre:newEnd])
		return []buffer.Sel{{Anchor: at, Head: at}}
	})
	e.setSels([]buffer.Sel{{Anchor: at, Head: at}})
	e.revealCarets()
	return true
}
