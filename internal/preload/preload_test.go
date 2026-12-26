package preload

import (
	"strings"
	"testing"
)

func TestFromPRG(t *testing.T) {
	b, err := FromPRG("lib", []byte{0x00, 0xC2, 1, 2, 3})
	if err != nil || b.Addr != 0xC200 || len(b.Data) != 3 || b.End() != 0xC203 {
		t.Fatalf("%+v %v", b, err)
	}
	for name, prg := range map[string][]byte{
		"empty": {0x00, 0xC2},
		"io":    append([]byte{0x00, 0xCF}, make([]byte, 0x200)...),
		"past":  {0xFF, 0xFF, 1, 2},
	} {
		if _, err := FromPRG(name, prg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestCheck(t *testing.T) {
	a := Block{Name: "a", Addr: 0xC200, Data: make([]byte, 0x100)}
	b := Block{Name: "b", Addr: 0xC300, Data: make([]byte, 0x100)}
	if err := Check([]Block{a, b}, 0x0801, 0x0900, "main"); err != nil {
		t.Fatal(err)
	}
	if err := Check([]Block{a, b}, 0, 0, ""); err != nil {
		t.Fatal("unknown main range: ", err)
	}
	if err := Check([]Block{a}, 0xC000, 0xC201, "main"); err == nil || !strings.Contains(err.Error(), "overlaps the program") {
		t.Errorf("program overlap: %v", err)
	}
	c := Block{Name: "c", Addr: 0xC2FF, Data: []byte{1, 2}}
	if err := Check([]Block{a, c}, 0, 0, ""); err == nil || !strings.Contains(err.Error(), "overlaps preload") {
		t.Errorf("block overlap: %v", err)
	}
	if err := Check(make([]Block, MaxBlocks+1), 0, 0, ""); err == nil {
		t.Error("too many")
	}
	big := Block{Name: "big", Addr: 0, Data: make([]byte, MaxBytes+1)}
	if err := Check([]Block{big}, 0, 0, ""); err == nil {
		t.Error("too big")
	}
}
