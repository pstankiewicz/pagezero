package ui

import (
	"testing"

	"pagezero/internal/i18n"
)

// The bar's text has a screen reader label (audit 49, C49-R3).
func TestViceBarHasLabel(t *testing.T) {
	h := ringHarness(t)
	forceViceBar(h, true)
	want := h.s.tr.T("vice_bar_text")
	found := false
	for _, n := range h.semNodes() {
		if n.Desc.Label == want {
			found = true
		}
	}
	if !found {
		t.Errorf("no node labelled %q", want)
	}
}

// With no settings folder a failed Run says so once, with a next step.
func TestNoConfigFolderToast(t *testing.T) {
	var msgs []string
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		s.cfg = nil
		s.xt.missing = viceToolID
		s.viceRunFailed()
		s.viceRunFailed()
		n := 0
		for _, tt := range s.toasts.list {
			if tt.key == "nocfg" {
				n++
				msgs = append(msgs, tt.text)
			}
		}
		if n != 1 {
			t.Errorf("%s: %d toasts, want 1", lang, n)
		}
	}
	if len(msgs) == 2 && msgs[0] == msgs[1] {
		t.Error("Polish toast equals English")
	}
}
