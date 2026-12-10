package zpasm

import (
	"bytes"
	"strings"
	"testing"
)

// Mnemonics, word operators and function names as constant names, used in
// an operand and in an expression.
func TestWordsAsSymbolNames(t *testing.T) {
	words := []string{"top", "TOP", "Top", "dop", "skw", "lda", "nop", "and", "or", "xor", "div", "mod", "eor", "sin", "len", "x", "a"}
	for _, d := range []Dialect{ACME, Tass64} {
		for _, w := range words {
			src := "* = $c000\n" + w + " = $10\n lda #" + w + "+1\n lda " + w + "\n"
			r := one(t, d, src)
			if !r.OK() {
				t.Errorf("%v constant %q: %s", d, w, diagText(r))
				continue
			}
			if got, want := r.Image(), []byte{0xa9, 0x11, 0xa5, 0x10}; !bytes.Equal(got, want) {
				t.Errorf("%v constant %q: image % x, want % x", d, w, got, want)
			}
		}
	}
}

func TestTopRegression(t *testing.T) {
	for _, d := range []Dialect{ACME, Tass64} {
		r := one(t, d, "top = $10\n* = $c000\n lda top\n")
		mustOK(t, r)
		if got := r.Image(); !bytes.Equal(got, []byte{0xa5, 0x10}) {
			t.Errorf("%v: image % x", d, got)
		}
		// a label: TOP has no operand-less form, so it cannot be an instruction
		r = one(t, d, "* = $c000\nTOP:\n jmp TOP\n")
		mustOK(t, r)
		if got := r.Image(); !bytes.Equal(got, []byte{0x4c, 0x00, 0xc0}) {
			t.Errorf("%v: label image % x", d, got)
		}
		// still an instruction when it has an operand
		r = one(t, d, "* = $c000\n top $1234\n")
		mustOK(t, r)
		if got := r.Image(); !bytes.Equal(got, []byte{0x0c, 0x34, 0x12}) {
			t.Errorf("%v: instruction image % x", d, got)
		}
	}
}

// Implied mnemonics in column 0 stay instructions.
func TestImpliedMnemonicStaysInstruction(t *testing.T) {
	for _, d := range []Dialect{ACME, Tass64} {
		r := one(t, d, "* = $c000\nrts\n")
		mustOK(t, r)
		if got := r.Image(); !bytes.Equal(got, []byte{0x60}) {
			t.Errorf("%v: image % x", d, got)
		}
	}
}

func TestReservedConstantNames(t *testing.T) {
	for _, w := range []string{"pi", "PI", "true", "false"} {
		r := one(t, Tass64, w+" = 3\n")
		if r.OK() {
			t.Errorf("%q: no error", w)
			continue
		}
		if txt := diagText(r); !strings.Contains(txt, "'"+w+"' is a reserved word and cannot be a symbol name") {
			t.Errorf("%q: %s", w, txt)
		}
		// ACME has no such constants
		mustOK(t, one(t, ACME, w+" = 3\n"))
	}
}
