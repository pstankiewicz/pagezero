package langedit

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

func TestMachineDialectHover(t *testing.T) {
	src := "#dialect c128\n10 dopen#1,\"A\"\n20 poke 1,2\n"
	p := For("basic", Env{Suffix: ".bas"})
	contains(t, hoverOf(t, p, buf(src), at(src, "dopen", 1)), "**DOPEN**", "BASIC 7.0", "token $FE $0D", "disk file")
	// POKE is a word of BASIC V2: its token and the 7.0 abbreviation rule.
	contains(t, hoverOf(t, p, buf(src), at(src, "poke", 1)), "**POKE**", "token $97")
	src35 := "#dialect basic35\n10 color 0,1\n"
	p = For("basic", Env{Suffix: ".bas"})
	contains(t, hoverOf(t, p, buf(src35), at(src35, "color", 1)), "**COLOR**", "BASIC 3.5", "token $E7")
}

func TestMachineDialectHoverPolish(t *testing.T) {
	l, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	src := "#dialect basic7\n10 sleep 2\n"
	p := For("basic", Env{Suffix: ".bas", Tr: l.TF, Lang: func() string { return "pl" }})
	contains(t, hoverOf(t, p, buf(src), at(src, "sleep", 1)), "**SLEEP**", "czeka")
}

func TestMachineDialectCompletion(t *testing.T) {
	src := "#dialect basic7\n10 dop"
	p := For("basic", Env{Suffix: ".bas"})
	c, ok := p.Complete(buf(src), len(src))
	if !ok {
		t.Fatal("no completion")
	}
	found := false
	for _, it := range c.Items {
		if it.Label == "dopen" && strings.Contains(it.Detail, "$FE $0D") {
			found = true
		}
	}
	if !found {
		t.Error("dopen is not offered with its token")
	}
}
