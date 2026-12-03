package procstat

import "testing"

func TestSample(t *testing.T) {
	// Burn a little CPU and memory so both numbers are non-zero.
	buf := make([]byte, 8<<20)
	for i := range buf {
		buf[i] = byte(i)
	}
	s, err := Sample()
	if err != nil {
		t.Fatal(err)
	}
	if s.CPU <= 0 {
		t.Errorf("CPU = %v, want > 0", s.CPU)
	}
	if s.PeakRSS < 8<<20 {
		t.Errorf("PeakRSS = %d, want >= %d", s.PeakRSS, 8<<20)
	}
	_ = buf[len(buf)-1]
}
