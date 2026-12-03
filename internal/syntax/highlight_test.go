package syntax_test

import (
	"math/rand/v2"
	"slices"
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
	pieces := []string{"lda #1", " /* ", " */ ", "\n", "x", "; c", "\n\n", "rts"}
	for round := 0; round < 300; round++ {
		r := rand.New(rand.NewPCG(uint64(round), 4))
		b := buffer.New([]byte("a\n/* b\nc */\nd\ne"))
		h := syntax.NewHighlighter(asm.Lexer{})
		for step := 0; step < 40; step++ {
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

			// Look at a random line only now and then, like a viewport.
			if r.IntN(3) != 0 {
				continue
			}
			fresh := syntax.NewHighlighter(asm.Lexer{})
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
