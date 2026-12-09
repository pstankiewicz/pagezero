package preview

import (
	"context"
	"testing"

	"pagezero/internal/machine"
)

// An X16 project's listing takes the 65C02 instructions; a C64's does not.
func TestAsmListingX16Takes65C02(t *testing.T) {
	src := "* = $0801\n stz $02\n bra *\n"
	l, err := Asm{}.Build(context.Background(), Request{Entry: "a.asm", Files: files{"a.asm": src}, Machine: machine.X16})
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors != 0 {
		t.Fatalf("x16: %v", l.Diags)
	}
	if c64 := build(t, Asm{}, "a.asm", src); c64.Errors == 0 {
		t.Fatal("c64: STZ accepted")
	}
}
