package sfx

import "testing"

func TestFromKeyboardMakesAValidEffect(t *testing.T) {
	p := KeyboardPatch{Wave: Saw, Ring: true, PW: 100, A: 1, D: 2, S: 3, R: 4, Filter: true, Mode: HP, Cutoff: 900, Resonance: 5, Volume: 12}
	e := FromKeyboard("kbd1", p, []int{69, 72, 76})
	if pr := e.Validate(); len(pr) != 0 {
		t.Fatalf("problems %v", pr)
	}
	if e.Note != 57 || len(e.Arp) != 3 || e.Arp[1] != 3 || e.Arp[2] != 7 || e.ArpSpeed != 4 {
		t.Fatalf("notes: %d %v %d", e.Note, e.Arp, e.ArpSpeed)
	}
	if e.Wave[0].Bits != Saw|Ring || e.A != 1 || e.R != 4 || !e.Filter.On || e.Filter.Mode != HP || e.Volume != 12 {
		t.Fatalf("patch: %+v", e)
	}
	if e.Pulse.Width != 100 || e.Pulse.Min > 100 {
		t.Fatalf("pulse %+v", e.Pulse)
	}
	// One note: no arpeggio. No waveform: the default pulse. Too many notes: capped.
	one := FromKeyboard("one", KeyboardPatch{}, []int{60})
	if len(one.Arp) != 0 || one.Note != 48 || one.Wave[0].Bits&Pulse == 0 || len(one.Validate()) != 0 {
		t.Fatalf("one: %+v", one)
	}
	many := make([]int, 20)
	for i := range many {
		many[i] = 60 + i*7
	}
	m := FromKeyboard("many", p, many)
	if len(m.Arp) != MaxArp || len(m.Validate()) != 0 {
		t.Fatalf("many: %d steps, %v", len(m.Arp), m.Validate())
	}
	// A very high note is limited to the scale.
	if hi := FromKeyboard("hi", p, []int{130}); hi.Note != MaxNote {
		t.Fatalf("note %d", hi.Note)
	}
}
