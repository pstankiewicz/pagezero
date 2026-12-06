package sid

import (
	"os"
	"os/exec"
	"testing"

	"pagezero/internal/vicerom"
)

// lowRAMTune is a PSID tune whose init copies two bytes it never wrote, $FF
// and $0287, to $D400 and $D401.
func lowRAMTune() sidFile {
	code := cat(ldaZP(0xFF), sta(0xD400), ldaAbs(0x0287), sta(0xD401), []byte{0x60})
	return sidFile{load: 0x1000, init: 0x1000, play: 0, songs: 1, start: 1, data: code}
}

func lowRAMWrites(t *testing.T, r *ROMs) (ff, b287 byte) {
	t.Helper()
	e, chips := newTestEngineROMs(t, lowRAMTune(), r)
	if err := e.Start(1); err != nil {
		t.Fatal(err)
	}
	e.RunFrame()
	got := map[uint8]uint8{}
	for _, w := range (*chips)[0].writes {
		got[w.Reg] = w.Val
	}
	return got[0x00], got[0x01]
}

// A PSID tune starts on the stub KERNAL, but with the user's ROMs the zero
// page and page 2 are those of a booted machine. The "KERNAL" here is
// synthetic: it writes $20 to $FF and $5A to $0287, then READY. to the screen.
func TestPSIDLowRAMIsTheBootedOne(t *testing.T) {
	k := make([]byte, 0x2000)
	text := []byte{18, 5, 1, 4, 25, 46}
	const textAt = 0x60
	code := cat(
		sei(), ldx(0xFF), []byte{0x9A},
		lda(0x20), staZP(0xFF), lda(0x5A), sta(0x0287),
		[]byte{0xA0, 0x00},               // LDY #0
		[]byte{0xB9, byte(textAt), 0xE0}, // LDA text,Y
		[]byte{0x99, 0x00, 0x04},         // STA $0400,Y
		[]byte{0xC8},                     // INY
		[]byte{0xC0, 0x06},               // CPY #6
		[]byte{0xD0, 0xF5},               // BNE loop
	)
	code = cat(code, jmp(uint16(0xE000+len(code))))
	copy(k, code)
	copy(k[textAt:], text)
	k[0x1FFC], k[0x1FFD] = 0x00, 0xE0
	k[0x1FFE], k[0x1FFF] = 0x00, 0xE0
	roms := &ROMs{Basic: make([]byte, 0x2000), Kernal: k}

	if ff, c := lowRAMWrites(t, roms); ff != 0x20 || c != 0x5A {
		t.Errorf("with ROMs: $FF = $%02X, $0287 = $%02X; want $20, $5A", ff, c)
	}
	// Again, from the cache.
	if ff, c := lowRAMWrites(t, roms); ff != 0x20 || c != 0x5A {
		t.Errorf("second start: $FF = $%02X, $0287 = $%02X; want $20, $5A", ff, c)
	}
	// Without ROMs the stub's RAMTAS has cleared both.
	if ff, c := lowRAMWrites(t, nil); ff != 0 || c != 0 {
		t.Errorf("without ROMs: $FF = $%02X, $0287 = $%02X; want 0, 0", ff, c)
	}
}

// With the ROMs of the local VICE, $FF is $20 as after a real boot
// (Prohibition reads it).
func TestRealROMsPSIDLowRAM(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") == "" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run with the ROMs of the local VICE")
	}
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("VICE (x64sc) is not installed")
	}
	if _, err := vicerom.Find(exe, vicerom.Basic); err != nil {
		t.Skip("no BASIC ROM in this VICE:", err)
	}
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip("ROMs:", err)
	}
	if ff, _ := lowRAMWrites(t, roms); ff != 0x20 {
		t.Errorf("$FF = $%02X, want $20", ff)
	}
}
