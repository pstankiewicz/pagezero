package asmtest

import "testing"

// The worked example of the manual (section 10.1) passes, and with a tighter
// cycle bound it fails with the values the manual shows.
func TestRunManualExample(t *testing.T) {
	src := "* = $c000\n" +
		"; @test \"adds two words\" call add16 mem[$fb]=$ff,$01 mem[$fd]=$01,$02 expect mem[$fb]=$00,$04 c=0 cycles<=30\n" +
		"; @test \"carry out\" call add16 mem[$fb]=$ff,$ff mem[$fd]=$01,$00 expect mem[$fb]=$00,$00 c=1\n" +
		"; @test \"too slow\" call add16 expect cycles<=20\n" +
		"add16   clc\n        lda $fb\n        adc $fd\n        sta $fb\n        lda $fc\n        adc $fe\n        sta $fc\n        rts\n"
	res := runAll(t, src, nil)
	for _, r := range res[:2] {
		if r.Status != Pass || r.Cycles != 26 {
			t.Fatalf("%s: %+v", r.Test.Name, r)
		}
	}
	if m := res[2].Mismatches; res[2].Status != Fail || len(m) != 1 || m[0] != (Mismatch{"cycles", "26", "<= 20", ""}) {
		t.Fatalf("too slow: %+v", res[2])
	}
}
