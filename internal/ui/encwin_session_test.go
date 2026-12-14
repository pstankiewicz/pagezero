package ui

import (
	"testing"

	"pagezero/internal/ide"
)

// The Encyclopedia comes back open on the same entry in the next session.
func TestEncyclopediaStateInSession(t *testing.T) {
	encCatalogueOverride = synthCatalogue(t)
	defer func() { encCatalogueOverride = nil }()
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	h := newHarnessOpts(t, Options{Config: cfg})
	s := h.s
	s.openEncyclopedia("")
	if len(s.enc.shown) < 2 {
		t.Fatal("no entries")
	}
	s.enc.selectShown(1)
	want := s.enc.cur
	s.saveSession()

	h2 := newHarnessOpts(t, Options{Config: cfg})
	if !h2.s.enc.open || h2.s.enc.cur != want {
		t.Fatalf("restored open %v entry %q, want %q", h2.s.enc.open, h2.s.enc.cur, want)
	}
	h2.s.closeEncyclopedia()
	h2.s.saveSession()
	h3 := newHarnessOpts(t, Options{Config: cfg})
	if h3.s.enc.open {
		t.Fatal("restored a closed window")
	}
}
