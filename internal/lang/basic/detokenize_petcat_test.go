package basic

import (
	"bytes"
	"math/rand"
	"os"
	"strconv"
	"testing"
)

// buildPRG links bodies into a .prg with consecutive line numbers.
func buildPRG(bodies [][]byte) []byte {
	out := []byte{0x01, 0x08}
	addr := 0x0801
	for i, b := range bodies {
		addr += len(b) + 5
		out = append(out, byte(addr), byte(addr>>8), byte(10+i), 0)
		out = append(out, b...)
		out = append(out, 0)
	}
	return append(out, 0, 0)
}

// TestDetokenizeMatchesPetcat compares Detokenize with `petcat -nh -2` on
// random line bodies, including bytes no tokenizer makes.
func TestDetokenizeMatchesPetcat(t *testing.T) {
	petcat := petcatPath(t)
	cases := 150
	if s := os.Getenv("PAGEZERO_PETCAT_CASES"); s != "" {
		cases, _ = strconv.Atoi(s)
	}
	r := rand.New(rand.NewSource(7))
	special := []byte{'"', '"', '"', 0x83, 0x8f, ':', 0x0d, 0x0a, 0x64, 0xff, 0xa0, 0x20, 0x7f}
	fails := 0
	for i := 0; i < cases && fails < 10; i++ {
		var bodies [][]byte
		for n := 1 + r.Intn(3); n > 0; n-- {
			var b []byte
			for k := r.Intn(12); k >= 0; k-- {
				if r.Intn(3) == 0 {
					b = append(b, special[r.Intn(len(special))])
				} else {
					b = append(b, byte(1+r.Intn(255)))
				}
			}
			if b[len(b)-1] == 0x64 {
				// Outside quotes petcat then reads past the line end into
				// garbage, which Detokenize deliberately does not copy.
				b[len(b)-1] = 'a'
			}
			bodies = append(bodies, b)
		}
		prg := buildPRG(bodies)
		want, ok := listPetcat(t, petcat, prg)
		if !ok {
			continue
		}
		got, err := Detokenize(prg)
		if err != nil || !bytes.Equal(got, want) {
			fails++
			t.Errorf("prg % x (err %v)\n got %q\nwant %q", prg, err, got, want)
		}
	}
}
