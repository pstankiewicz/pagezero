package sfx

import (
	"testing"

	"pagezero/internal/zpasm"
)

// The player is small: the code and its variables, without the effects, fit
// in 200 bytes (the docs say about that).
func TestPlayerSize(t *testing.T) {
	e := blip()
	e.Length, e.Gate = 1, 1
	b := &Bank{Effects: []Effect{e}}
	player, err := Export(b, Options{Target: TargetACME})
	if err != nil {
		t.Fatal(err)
	}
	res := zpasm.Assemble(zpasm.Options{Dialect: zpasm.ACME, Entry: "a.asm", Files: zpasm.MapSource{"a.asm": "* = $1000\n" + player}})
	if !res.OK() {
		t.Fatal(res.Diagnostics)
	}
	n := len(res.Image()) - len(Stream(e, ClockPAL)) - 2 // the table of one effect
	t.Logf("player: %d bytes", n)
	if n > 200 {
		t.Errorf("the player is %d bytes", n)
	}
}
