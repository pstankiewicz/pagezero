package vim

import (
	"testing"

	"pagezero/internal/editor/buffer"
)

func TestClicked(t *testing.T) {
	m, h := newMachine(t, "|abc\ndef")
	// A click on the line break lands on the last character.
	h.SetSels([]buffer.Sel{{Anchor: 3, Head: 3}}, 0)
	m.Clicked()
	if got := marked(m); got != "ab|c\ndef" {
		t.Fatalf("click: %q", got)
	}
	// A drag selects in visual mode, the cursor on the last character.
	h.SetSels([]buffer.Sel{{Anchor: 1, Head: 6}}, 0)
	m.Clicked()
	if m.Mode() != Visual {
		t.Fatalf("mode %d", m.Mode())
	}
	if at, ok := m.VisualCursor(); !ok || at != 5 {
		t.Fatalf("visual cursor %d", at)
	}
	for _, k := range ParseKeys("d", "") {
		m.Feed(k)
	}
	if got := marked(m); got != "a|f" {
		t.Fatalf("after d: %q", got)
	}
	// A click leaves visual mode.
	for _, k := range ParseKeys("v", "") {
		m.Feed(k)
	}
	h.SetSels([]buffer.Sel{{Anchor: 0, Head: 0}}, 0)
	m.Clicked()
	if m.Mode() != Normal || marked(m) != "|af" {
		t.Fatalf("mode %d %q", m.Mode(), marked(m))
	}
	// Insert mode stays.
	for _, k := range ParseKeys("i", "") {
		m.Feed(k)
	}
	h.SetSels([]buffer.Sel{{Anchor: 2, Head: 2}}, 0)
	m.Clicked()
	if m.Mode() != Insert {
		t.Fatalf("mode %d", m.Mode())
	}
}
