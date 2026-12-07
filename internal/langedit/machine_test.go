package langedit

import (
	"strings"
	"testing"

	"pagezero/internal/machine"
)

// The hover of an address takes the memory map of the machine: the C64's
// for BASIC V2 (unchanged text), none for BASIC 3.5 and 7.0, whose profiles
// are syntax only, so a POKE 53280 there is no longer called the C64's
// border colour.
func TestHoverAddressFollowsTheMachine(t *testing.T) {
	for _, c := range []struct {
		src  string
		want bool
	}{
		{"10 poke 53280,0\n", true},
		{"#dialect basic35\n10 poke 53280,0\n", false},
		{"#dialect basic7\n10 poke 53280,0\n", false},
	} {
		p := For("basic", Env{Suffix: ".bas"})
		h, ok := p.Hover(buf(c.src), at(c.src, "53280", 1))
		if !ok || !strings.Contains(h.Markdown, "53280") {
			t.Fatalf("%q: no hover %q", c.src, h.Markdown)
		}
		if got := strings.Contains(h.Markdown, "C64: EXTCOL"); got != c.want {
			t.Errorf("%q: memory map %v, want %v: %q", c.src, got, c.want, h.Markdown)
		}
	}
	// The assembler takes the project's machine.
	src := "lda $d020\n"
	h, ok := For("asm", Env{Suffix: ".asm", Machine: func() machine.Profile { return machine.C64 }}).Hover(buf(src), at(src, "$d020", 2))
	if !ok || !strings.Contains(h.Markdown, "C64: EXTCOL") {
		t.Errorf("asm hover %q", h.Markdown)
	}
}

// Register names are completed from the profile's I/O chips.
func TestRegisterItemsFollowTheMachine(t *testing.T) {
	has := func(items []Item, label, insert string) bool {
		for _, it := range items {
			if it.Label == label && it.Insert == insert {
				return true
			}
		}
		return false
	}
	if c64 := registerItems(machine.C64); !has(c64, "VIC_EXTCOL", "$D020") || len(c64) != 109 {
		t.Errorf("C64 registers: %d items", len(c64))
	}
	if p4 := registerItems(machine.Plus4); len(p4) != 0 {
		t.Errorf("the Plus/4 profile has %d register items", len(p4))
	}
}
