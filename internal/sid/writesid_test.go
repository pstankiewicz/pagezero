package sid

import "testing"

func TestSilentTuneWritesByHand(t *testing.T) {
	factory, chips := fakeFactory()
	e, err := NewEngine(SilentTune(ClockOnlyPAL, Model8580Only), Config{NewChip: factory})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.RunFrame(); err != nil {
		t.Fatal(err)
	}
	if e.Models()[0] != CSG8580 {
		t.Fatalf("model %v", e.Models())
	}
	e.WriteSID(0, 4, 0x21)
	e.WriteSID(0, 24, 0x0F)
	e.WriteSID(1, 4, 1) // no such chip
	e.WriteSID(0, 32, 1)
	if got := e.Snapshot().SIDs[0].Regs; got[4] != 0x21 || got[24] != 0x0F {
		t.Fatalf("regs %v", got)
	}
	c := (*chips)[0]
	if w := c.writesTo(4); len(w) != 1 || w[0].Val != 0x21 {
		t.Fatalf("chip writes %v", w)
	}
	if _, err := e.RunFrame(); err != nil {
		t.Fatal(err)
	}
	// A tune that never writes leaves the value alone.
	if e.Snapshot().SIDs[0].Regs[4] != 0x21 {
		t.Fatal("value lost")
	}
}

func TestPlayerWriteSID(t *testing.T) {
	factory, chips := fakeFactory()
	e, err := NewEngine(SilentTune(ClockUnknown, ModelUnknown), Config{NewChip: factory})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	o := newFakeOut()
	p, err := NewPlayer(e, o)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	if err := p.Play(1); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, p, o, 2)
	if err := p.WriteSID(0, 0, 0x34); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteSID(3, 0, 1); err == nil {
		t.Error("write to a chip the tune lacks")
	}
	if err := p.WriteSID(0, 40, 1); err == nil {
		t.Error("write to register 40")
	}
	waitFrames(t, p, o, int(p.frame.Load())+3)
	if got := p.Snapshot().SIDs[0].Regs[0]; got != 0x34 {
		t.Fatalf("register 0 = %#x", got)
	}
	p.Pause()
	if err := p.WriteSID(0, 1, 0x12); err != nil { // paused: applied at once
		t.Fatal(err)
	}
	if w := (*chips)[0].writesTo(1); len(w) != 1 || w[0].Val != 0x12 {
		t.Fatalf("writes while paused: %v", w)
	}
}

func TestPlayerMutesEveryChip(t *testing.T) {
	// A tune with 4 chips: the mute of chip 3 works.
	factory, chips := fakeFactory()
	tune := SilentTune(ClockUnknown, ModelUnknown)
	tune.ExtraSIDs = []uint16{0xD420, 0xD440, 0xD460}
	e, err := NewEngine(tune, Config{NewChip: factory})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	p, err := NewPlayer(e, newFakeOut())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	p.SetVoiceMute(3, 1, true)
	p.SetVoiceMute(MaxSIDs, 1, true) // out of range: ignored
	if !p.VoiceMuted(3, 1) || p.VoiceMuted(3, 0) {
		t.Fatal("mute of chip 3 not kept")
	}
	if !(*chips)[3].mute[1] {
		t.Fatal("chip 3 not muted")
	}
}
