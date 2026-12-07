package syntax_test

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/lang/asm"
	"pagezero/internal/syntax"
)

// TestIncrementalMatchesFull edits a buffer at random and checks that the
// cached highlighter gives the same tokens as a fresh one, including block
// comments that open and close across lines.
func TestIncrementalMatchesFull(t *testing.T) {
	for _, every := range []int{3, 12} { // look at the text after every n-th edit, on average
		t.Run(strconv.Itoa(every), func(t *testing.T) { incrementalMatchesFull(t, every) })
	}
}

func incrementalMatchesFull(t *testing.T, every int) {
	pieces := []string{"lda #1", " /* ", " */ ", "\n", "x", "; c", "\n\n", "rts"}
	for round := 0; round < 300; round++ {
		r := rand.New(rand.NewPCG(uint64(round), 4))
		b := buffer.New([]byte(strings.Repeat("a\n/* b\nc */\nd\ne\n", 4)))
		h := syntax.NewHighlighter(asm.Lexer{})
		for step := 0; step < 60; step++ {
			start := r.IntN(b.Len() + 1)
			end := start + r.IntN(min(b.Len()-start, 6)+1)
			text := pieces[r.IntN(len(pieces))]
			if r.IntN(3) == 0 {
				text = ""
			}
			line, _ := b.LineOf(start)
			endLine, _ := b.LineOf(end)
			if _, err := b.Edit(start, end, []byte(text), buffer.Other); err != nil {
				t.Fatal(err)
			}
			h.Edited(line, endLine-line, strings.Count(text, "\n"))

			// Look at the lines only now and then, like a viewport; several
			// edits at different places pile up in between.
			if r.IntN(every) != 0 {
				continue
			}
			fresh := syntax.NewHighlighter(asm.Lexer{})
			// A single line first, as a viewport far from the edits asks.
			j := r.IntN(b.Lines())
			if got, want := h.Line(b, j, nil), fresh.Line(b, j, nil); !slices.Equal(got, want) {
				t.Fatalf("round %d step %d: line %d alone: got %v, want %v", round, step, j, got, want)
			}
			for i := 0; i < b.Lines(); i++ {
				got := h.Line(b, i, nil)
				want := fresh.Line(b, i, nil)
				if !slices.Equal(got, want) {
					t.Fatalf("round %d step %d line %d of %q:\n got %v\nwant %v",
						round, step, i, strings.ReplaceAll(string(b.Bytes()), "\n", "⏎"), got, want)
				}
			}
		}
	}
}

func BenchmarkLexAll1MB(b *testing.B) {
	src := strings.Repeat("loop    lda table,x     ; fetch the next colour\n        sta $d020\n", 1<<20/58)
	b.SetBytes(int64(len(src)))
	for b.Loop() {
		buf := buffer.New([]byte(src))
		syntax.NewHighlighter(asm.Lexer{}).LexAll(buf)
	}
}
