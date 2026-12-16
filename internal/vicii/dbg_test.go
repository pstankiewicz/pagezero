package vicii

import "testing"

func TestDbg(t *testing.T) {
	setup := "        lda #$1c\n        sta $d011\n"
	tb, at := probeTables(t, PAL, 49, 8, setup, repeat(sample, probeSamples), 10)
	t.Logf("body start: %v", at)
	for i := range tb {
		t.Logf("trial %d: %v", i, tb[i])
	}
}
