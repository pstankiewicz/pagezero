package langedit

import (
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/lang/asm"
)

// TestOpcodeTitles checks that every instruction has a title in both languages
// and that Polish differs from English.
func TestOpcodeTitles(t *testing.T) {
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	en := &asmProv{env: Env{}}
	p := &asmProv{env: Env{Tr: pl.TF}}
	for _, name := range asm.Mnemonics() {
		in, _ := asm.Lookup(name)
		if in.Title == "" {
			continue // illegal opcodes have no title
		}
		if got := en.title(in); got != in.Title {
			t.Errorf("%s: English %q, want %q", name, got, in.Title)
		}
		if got := p.title(in); got == in.Title || got == "" {
			t.Errorf("%s: Polish title %q", name, got)
		}
	}
}
