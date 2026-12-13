package ui

import (
	"testing"

	"pagezero/internal/encyclopedia"
)

// The encyclopedia is a bottom panel: it draws while the editor stays
// usable, keeps its entry across closing, and Insert leaves it open.
func TestEncyclopediaPanelStaysOpenOnInsert(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "\tnop\n"}, "main.asm")
	s := h.s
	s.enc.cat = synthCatalogue(t) // not the embedded one: it stays unloaded
	s.openEncyclopedia("")
	h.frame()
	h.frame()
	if !s.enc.open || s.enc.cur == "" {
		t.Fatal("the panel did not open on an entry")
	}
	if s.overlayActive() {
		t.Fatal("the panel counts as a modal overlay")
	}
	e := s.enc.entry()
	var step string
	for _, st := range e.Steps {
		step = st.ID
		break
	}
	if step == "" {
		t.Fatal("the synthetic entry has no step")
	}
	before := s.doc.Buf.Len()
	s.encInsert(step, encyclopedia.MainFile)
	h.frame()
	if !s.enc.open {
		t.Fatal("Insert closed the panel")
	}
	if s.doc.Buf.Len() <= before {
		t.Fatal("nothing inserted")
	}
	cur := s.enc.cur
	s.closeEncyclopedia()
	s.openEncyclopedia("")
	if s.enc.cur != cur {
		t.Fatalf("entry %q forgotten, now %q", cur, s.enc.cur)
	}
}
