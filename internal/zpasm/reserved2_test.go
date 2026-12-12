package zpasm

import (
	"bytes"
	"testing"
)

func TestMnemonicLabelThenStatement(t *testing.T) {
	cases := []struct {
		d    Dialect
		src  string
		want []byte
	}{
		{ACME, "* = $c000\ntop lda #1\n", []byte{0xa9, 0x01}},
		{Tass64, "* = $c000\ntop lda #1\n", []byte{0xa9, 0x01}},
		{Tass64, "* = $c000\ntop: lda #1\n", []byte{0xa9, 0x01}},
		{ACME, "* = $c000\ntop: lda #1\n", []byte{0xa9, 0x01}},
		{ACME, "* = $c000\ntop !byte 7\n", []byte{0x07}},
		{Tass64, "* = $c000\ntop .byte 7\n", []byte{0x07}},
		// instructions with a symbol operand named like a mnemonic stay instructions
		{ACME, "* = $c000\nlda top+1\ntop = 2\n", []byte{0xad, 0x03, 0x00}},
		{Tass64, "* = $c000\njmp top\ntop = $c003\n", []byte{0x4c, 0x03, 0xc0}},
		{ACME, "top = $10\n* = $c000\nlda top,x\n", []byte{0xb5, 0x10}},
	}
	for _, c := range cases {
		r := one(t, c.d, c.src)
		if !r.OK() {
			t.Errorf("%v %q: %s", c.d, c.src, diagText(r))
			continue
		}
		if got := r.Image(); !bytes.Equal(got, c.want) {
			t.Errorf("%v %q: image % x, want % x", c.d, c.src, got, c.want)
		}
	}
}

// '%' after a symbol named like a mnemonic is a modulo, after an instruction
// a binary literal.
func TestPercentAfterMnemonicName(t *testing.T) {
	for _, d := range []Dialect{ACME, Tass64} {
		r := one(t, d, "* = $c000\ntop = 7\n lda #top %4\n lda %101\n")
		mustOK(t, r)
		if got, want := r.Image(), []byte{0xa9, 0x03, 0xa5, 0x05}; !bytes.Equal(got, want) {
			t.Errorf("%v: image % x, want % x", d, got, want)
		}
	}
}
