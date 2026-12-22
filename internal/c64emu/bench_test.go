package c64emu

import "testing"

// BenchmarkRunFrame runs PAL frames of the booted BASIC (the READY prompt,
// keyboard scan and cursor blink in the system interrupt), without video and
// audio. It needs the ROMs of a VICE installation.
func BenchmarkRunFrame(b *testing.B) {
	m, err := New(Config{ROMs: realROMs(b)})
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 150; i++ {
		m.RunFrame()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.RunFrame()
	}
}

// BenchmarkRunFrameBusy runs a tight loop of memory writes with the screen
// on (badlines) on the synthetic ROMs.
func BenchmarkRunFrameBusy(b *testing.B) {
	m := newSynth(b, Config{})
	m.Poke(0xD011, 0x1B)
	// loop: INC $2000,X; INX; JMP loop
	copy(m.ram[0x1000:], []byte{0xFE, 0x00, 0x20, 0xE8, 0x4C, 0x00, 0x10})
	r := m.Registers()
	r.PC = 0x1000
	m.SetRegisters(r)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.RunFrame()
	}
}

func TestRunFrameDoesNotAllocate(t *testing.T) {
	m := newSynth(t, Config{Video: &fakeVideo{}, Audio: &fakeAudio{}})
	m.RunFrame()
	if n := testing.AllocsPerRun(10, func() { m.RunFrame() }); n != 0 {
		t.Fatalf("%v allocations per frame", n)
	}
}
