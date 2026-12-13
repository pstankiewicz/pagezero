package tutorial

import "testing"

func TestMinutesFor(t *testing.T) {
	for n, want := range map[int]int{1: 5, 5: 10, 12: 25} {
		if got := minutesFor(n); got != want {
			t.Errorf("%d steps: %d min, want %d", n, got, want)
		}
	}
	for _, in := range List("en") {
		if in.Minutes < 5 {
			t.Errorf("%s: %d min", in.ID, in.Minutes)
		}
	}
}
