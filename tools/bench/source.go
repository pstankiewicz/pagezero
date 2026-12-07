package main

import (
	"bytes"
	"fmt"
)

// generateSource returns about size bytes of plausible 6502 assembly with
// labels, directives, comments and block comments, so the open budget
// covers every lexer path.
func generateSource(size int) []byte {
	var b bytes.Buffer
	b.Grow(size + 256)
	for i := 0; b.Len() < size; i++ {
		switch i % 16 {
		case 0:
			fmt.Fprintf(&b, "routine%d:\n", i)
		case 5:
			fmt.Fprintf(&b, "        !byte $%02x, %%01010101, 'a', \"text %d\"\n", i%256, i)
		case 9:
			b.WriteString("/* a block comment\n   over two lines */\n")
		default:
			fmt.Fprintf(&b, "        lda table+%d,x     ; fetch entry %d\n        sta $d020\n", i%256, i)
		}
	}
	return b.Bytes()
}
