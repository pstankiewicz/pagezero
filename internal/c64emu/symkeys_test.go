package c64emu

import (
	"slices"
	"testing"
)

func TestSymbolicKeysEveryPrintableASCII(t *testing.T) {
	const noKey = "\\|~{}`"
	for r := rune(0x20); r < 0x7F; r++ {
		chord, ok := SymbolicKeys(r)
		none := false
		for _, x := range noKey {
			none = none || x == r
		}
		if ok == none {
			t.Errorf("%q: mapped %v, want unmapped %v", r, ok, none)
		}
		if ok && (len(chord) == 0 || len(chord) > 2) {
			t.Errorf("%q: chord %v", r, chord)
		}
	}
	for _, r := range []rune{0, '\r', '\n', '\t', 0x7F, 'ą', 'Ł', 'ö', 'ß', '€', 0xF700} {
		if _, ok := SymbolicKeys(r); ok {
			t.Errorf("%U is mapped", r)
		}
	}
}

func TestSymbolicKeysMatrix(t *testing.T) {
	sh := 1<<3 | 7
	k := func(row, col int) int { return row<<3 | col }
	for r, want := range map[rune][]int{
		'a': {k(1, 2)}, 'A': {sh, k(1, 2)}, 'z': {k(1, 4)}, 'q': {k(7, 6)},
		'1': {k(7, 0)}, '0': {k(4, 3)}, '9': {k(4, 0)},
		'"': {sh, k(7, 3)}, '!': {sh, k(7, 0)}, '(': {sh, k(3, 3)}, ')': {sh, k(4, 0)}, '\'': {sh, k(3, 0)},
		'@': {k(5, 6)}, '*': {k(6, 1)}, '+': {k(5, 0)}, '-': {k(5, 3)}, '=': {k(6, 5)},
		':': {k(5, 5)}, ';': {k(6, 2)}, ',': {k(5, 7)}, '.': {k(5, 4)}, '/': {k(6, 7)},
		'<': {sh, k(5, 7)}, '>': {sh, k(5, 4)}, '?': {sh, k(6, 7)}, '[': {sh, k(5, 5)}, ']': {sh, k(6, 2)},
		' ': {k(7, 4)}, '£': {k(6, 0)}, '^': {k(6, 6)}, '_': {k(7, 1)}, '#': {sh, k(1, 0)},
	} {
		got, ok := SymbolicKeys(r)
		if !ok || !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", r, got, want)
		}
	}
	// Unshifted characters never come with SHIFT, whichever the host used.
	for _, r := range ":;=+-*@,./" {
		if c, _ := SymbolicKeys(r); slices.Contains(c, sh) {
			t.Errorf("%q has SHIFT", r)
		}
	}
}
