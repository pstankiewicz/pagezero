package gfxed

import (
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/i18n"
)

func TestSetTranslatorRewordsEditor(t *testing.T) {
	en, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	ed, err := NewEditor(en, gfx.NewBitmap(false))
	if err != nil {
		t.Fatal(err)
	}
	label := func() string {
		for _, it := range ed.toolItems() {
			if it.id == "undo" {
				return it.label
			}
		}
		return ""
	}
	ed.SetStatus("old message")
	if label() != en.T("gfx_undo") {
		t.Fatalf("english label %q", label())
	}
	ed.SetTranslator(pl)
	if label() != pl.T("gfx_undo") || label() == en.T("gfx_undo") {
		t.Fatalf("label after switch %q", label())
	}
	if ed.Status() != "old message" {
		t.Fatalf("message changed: %q", ed.Status())
	}
}
