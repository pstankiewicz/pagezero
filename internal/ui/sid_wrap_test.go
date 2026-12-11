package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"pagezero/internal/sid"
)

// The register view wraps at the card's width: no row is longer than the
// columns, the rows hold every word, and a wide card does not wrap.
func TestSIDRegistersWrap(t *testing.T) {
	h := newHarness(t, "", nil)
	var regs [32]byte
	regs[0], regs[1], regs[2], regs[3], regs[4] = 0x00, 0x1F, 0x00, 0x08, 0x41
	lines := h.s.sidRegLines(nil, regs, 0x55, 0x66, 0xD400, 0, []sid.Model{sid.MOS6581}, true, func(v int) bool { return v == 1 })
	if sidWrapRows(lines, sidRegCols) != len(lines) {
		t.Fatalf("a full-width card wraps: %d rows for %d lines", sidWrapRows(lines, sidRegCols), len(lines))
	}
	for _, cols := range []int{20, 28, 36} {
		rows := 0
		for _, l := range lines {
			var words []string
			for rest := l.text; ; {
				var head string
				head, rest = sidWrapCut(rest, cols)
				if n := utf8.RuneCountInString(head); n > cols {
					t.Fatalf("%d columns: row %q is %d long", cols, head, n)
				}
				words = append(words, strings.Fields(head)...)
				rows++
				if rest == "" {
					break
				}
			}
			if strings.Join(words, " ") != strings.Join(strings.Fields(l.text), " ") {
				t.Fatalf("%d columns: %q lost words: %q", cols, l.text, words)
			}
		}
		if rows != sidWrapRows(lines, cols) || rows <= len(lines) {
			t.Fatalf("%d columns: %d rows, counted %d, lines %d", cols, rows, sidWrapRows(lines, cols), len(lines))
		}
	}
}
