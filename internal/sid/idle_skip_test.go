package sid

import "testing"

// The driver's idle loop, skipped by RunFrame, takes the raster interrupt at
// the cycle a running loop does: the CLI before the loop is seen by the poll
// after the loop's first pass, also when that pass is skipped (the interrupt
// came a pass late; TestVICERasterIRQCycle).
func TestIdleSkipTakesInterruptAsStepping(t *testing.T) {
	play := cat(ldaAbs(0xDC04), sta(0xD400), rts())
	f := sidFile{load: 0x1000, init: 0x1000, play: 0x1003, data: cat(rts(), []byte{0xEA, 0xEA}, play)}
	var runs [2][]fakeWrite
	for i := range runs {
		e, chips := newTestEngine(t, f, Config{})
		if err := e.Start(1); err != nil {
			t.Fatal(err)
		}
		end := 5 * e.m.frameCyc
		for e.m.cpu.Cycles < end {
			if i == 0 {
				if _, err := e.RunFrame(); err != nil {
					t.Fatal(err)
				}
				continue
			}
			e.m.sync()
			e.m.cpu.Step()
		}
		runs[i] = (*chips)[0].writesTo(0)
	}
	if len(runs[0]) < 4 || len(runs[0]) > len(runs[1]) {
		t.Fatalf("%d writes skipping, %d stepping", len(runs[0]), len(runs[1]))
	}
	for i, w := range runs[0] {
		if w != runs[1][i] {
			t.Fatalf("write %d: skipping %v, stepping %v", i, w, runs[1][i])
		}
	}
}
