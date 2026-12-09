package gametest

import (
	"context"
	"testing"
)

func TestRealTypeAndPins(t *testing.T) {
	d, done := realSession(t)
	defer done()
	ctx := context.Background()
	tst, err := Parse([]byte("[[input]]\nframe = 3\ntype = \"ab\"\n\n[[assert]]\nframe = 6\nmem = \"$c6\"\neq = \"2\"\n\n[[assert]]\nframe = 6\nmem = \"$0277\"\neq = \"$61 $62\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Play(ctx, d, tst, 0); !r.OK() {
		t.Fatalf("%+v", r)
	}
	// the pins read idle (nothing is pressed in VICE) and the direction
	// registers are as they were
	j1, j2, err := d.Pins(ctx)
	if err != nil || j1 != 0 || j2 != 0 {
		t.Fatalf("pins %x %x %v", j1, j2, err)
	}
	ddr, _ := d.Read(ctx, 0xDC02, 2)
	if ddr[0] != 0xFF || ddr[1] != 0x00 {
		t.Fatalf("direction registers %x", ddr)
	}
}
