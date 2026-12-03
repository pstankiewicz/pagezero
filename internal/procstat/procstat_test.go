package procstat

import (
	"testing"
	"time"
)

func TestSample(t *testing.T) {
	buf := make([]byte, 8<<20)
	for i := range buf {
		buf[i] = byte(i)
	}
	// Windows counts CPU time in scheduler ticks (about 15.6 ms), so burn
	// CPU until the counter moves.
	deadline := time.Now().Add(5 * time.Second)
	var s Stats
	var err error
	for x := 0; ; x++ {
		buf[x%len(buf)]++
		if x%1_000_000 != 0 {
			continue
		}
		if s, err = Sample(); err != nil {
			t.Fatal(err)
		}
		if s.CPU > 0 || time.Now().After(deadline) {
			break
		}
	}
	if s.CPU <= 0 {
		t.Errorf("CPU = %v, want > 0", s.CPU)
	}
	if s.Memory < 8<<20 {
		t.Errorf("Memory = %d, want >= %d", s.Memory, 8<<20)
	}
	_ = buf[len(buf)-1]
}
