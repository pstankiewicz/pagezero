package sid

import (
	"os"
	"os/exec"
	"testing"

	"pagezero/internal/vicerom"
)

// lowRAMTune is a PSID tune whose init copies three bytes it never wrote,
// $FF, $0287 and $02A6, to $D400-$D402.
func lowRAMTune() sidFile {
	code := cat(ldaZP(0xFF), sta(0xD400), ldaAbs(0x0287), sta(0xD401), ldaAbs(0x02A6), sta(0xD402), []byte{0x60})
	return sidFile{load: 0x1000, init: 0x1000, play: 0, songs: 1, start: 1, data: code}
}

func lowRAMWrites(t *testing.T, r *ROMs) (ff, b287, b2a6 byte) {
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
	return got[0x00], got[0x01], got[0x02]
}

// A PSID tune starts on a machine whose $0002-$03FF are zero but for the PAL
// flag at $02A6 and the vectors, as libsidplayfp's psiddrv and VICE's vsid
// leave it (TestVsidPSIDStart), with the user's ROMs too: their reset goes
// straight to the driver, not through the KERNAL. Until December 2026 the
// model gave a PSID tune the low RAM of a booted machine when it had the
// ROMs ($FF = $20, the sign of "BYTES FREE"; Prohibition reads it).
func TestPSIDLowRAMIsZero(t *testing.T) {
	k := make([]byte, 0x2000)
	code := cat(sei(), lda(0x20), staZP(0xFF), lda(0x5A), sta(0x0287))
	code = cat(code, jmp(uint16(0xE000+len(code))))
	copy(k, code)
	k[0x1FFC], k[0x1FFD] = 0x00, 0xE0
	k[0x1FFE], k[0x1FFF] = 0x00, 0xE0
	roms := &ROMs{Basic: make([]byte, 0x2000), Kernal: k}
	for _, r := range []*ROMs{roms, nil} {
		if ff, c, pal := lowRAMWrites(t, r); ff != 0 || c != 0 || pal != 1 {
			t.Errorf("ROMs %v: $FF = $%02X, $0287 = $%02X, $02A6 = $%02X; want 0, 0, 1", r != nil, ff, c, pal)
		}
	}
}

// With the ROMs of the local VICE too.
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
	if ff, c, _ := lowRAMWrites(t, roms); ff != 0 || c != 0 {
		t.Errorf("$FF = $%02X, $0287 = $%02X, want 0, 0", ff, c)
	}
}
