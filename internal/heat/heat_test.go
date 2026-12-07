package heat

import "testing"

func TestIngestAddressingModes(t *testing.T) {
	mem := make([]byte, 0x10000)
	copy(mem[0x0800:], []byte{
		0xAD, 0x00, 0x20, // LDA $2000
		0x9D, 0x00, 0x30, // STA $3000,X
		0xB1, 0xFB, // LDA ($FB),Y
		0xE6, 0x10, // INC $10
		0x48, // PHA
	})
	mem[0xFB], mem[0xFC] = 0x00, 0x40
	var m Map
	items := []Item{
		{PC: 0x0800, Clock: 10, SP: 0xFF},
		{PC: 0x0803, Clock: 14, X: 5, SP: 0xFF},
		{PC: 0x0806, Clock: 19, Y: 3, SP: 0xFF},
		{PC: 0x0808, Clock: 24, SP: 0xFF},
		{PC: 0x080A, Clock: 29, SP: 0xFF},
	}
	if n := m.Ingest(items, mem); n != 5 {
		t.Fatalf("counted %d", n)
	}
	check := func(what string, got, want uint32) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %d, want %d", what, got, want)
		}
	}
	check("exec $0800", m.At(0x0800).Exec, 1)
	check("exec $0802 (operand fetch)", m.At(0x0802).Exec, 1)
	check("read $2000", m.At(0x2000).Read, 1)
	check("write $3005", m.At(0x3005).Write, 1)
	check("read $4003", m.At(0x4003).Read, 1)
	check("read $FB (pointer)", m.At(0xFB).Read, 1)
	check("read $10", m.At(0x10).Read, 1)
	check("write $10", m.At(0x10).Write, 2) // read-modify-write writes twice
	check("write $01FF (PHA)", m.At(0x01FF).Write, 1)
	check("exec is not read", m.At(0x0800).Read, 0)
	if m.Total() != 5 {
		t.Errorf("total %d", m.Total())
	}
	// The same history again counts nothing; a newer instruction counts.
	if n := m.Ingest(items, mem); n != 0 {
		t.Errorf("recounted %d", n)
	}
	if n := m.Ingest(append(items, Item{PC: 0x0800, Clock: 40, SP: 0xFF}), mem); n != 1 {
		t.Errorf("new instruction: %d", n)
	}
	check("exec $0800 twice", m.At(0x0800).Exec, 2)
}

func TestFadeResetImage(t *testing.T) {
	mem := make([]byte, 0x10000)
	copy(mem[0x0800:], []byte{0x8D, 0x20, 0xD0}) // STA $D020
	var m Map
	for i := 0; i < 8; i++ {
		m.Ingest([]Item{{PC: 0x0800, Clock: uint64(100 + i)}}, mem)
	}
	if m.At(0xD020).Write != 8 {
		t.Fatalf("writes %d", m.At(0xD020).Write)
	}
	img := m.Image(ModeAll)
	o := 0xD0*img.Stride + 0x20*4
	if img.Pix[o] < 200 || img.Pix[o+1] != 0 {
		t.Errorf("pixel of $D020: %v", img.Pix[o:o+4])
	}
	for mode := ModeWrites; mode < NumModes; mode++ {
		if m.Image(mode).Bounds().Dx() != 256 {
			t.Error("size")
		}
	}
	m.Fade(1, 2)
	if m.At(0xD020).Write != 4 {
		t.Errorf("faded %d", m.At(0xD020).Write)
	}
	m.Reset()
	if m.At(0xD020).Write != 0 || m.Total() != 0 {
		t.Error("reset")
	}
	if m.Ingest([]Item{{PC: 0x0800, Clock: 1}}, mem[:100]) != 0 {
		t.Error("short memory accepted")
	}
	var empty Map
	if empty.Image(ModeAll).Bounds().Dx() != 256 || empty.At(5) != (Counts{}) {
		t.Error("empty map")
	}
}
