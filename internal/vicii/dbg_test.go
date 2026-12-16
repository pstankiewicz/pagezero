package vicii

import "testing"

func TestDbg(t *testing.T) {
	setup := "        lda #$1c\n        sta $d011\n"
	r := probeModel(t, PAL, probeSource(49, 8, setup, repeat(sample, probeSamples)), 10)
	t.Logf("body start: %v", r.At)
	for i := 0; i < 8; i++ {
		t.Logf("trial %d: %v", i, r.Diff(i))
	}
}
