package sid

import (
	"testing"

	"pagezero/internal/machine"
)

// With CHAREN low the CPU reads the character ROM at $D000-$DFFF: the user's
// image when there is one (Blood_n_Guts read $DC0D there and got 0 instead of
// VICE's $99), zeros without it.
func TestCharacterROMRead(t *testing.T) {
	tm := machine.C64.PAL
	m := newC64(tm.CyclesPerFrame(), tm.CyclesPerLine, palClockHz, 50)
	m.reset()
	img := make([]byte, 0x1000)
	for i := range img {
		img[i] = byte(i*7 + i>>8)
	}
	m.setChargen(img)
	m.Write(1, 0x33) // CHAREN low, the KERNAL and BASIC on
	for _, a := range []uint16{0xD000, 0xD418, 0xDC0D, 0xDFFF} {
		if v := m.Read(a); v != img[a-0xD000] {
			t.Errorf("$%04X reads $%02X, want $%02X", a, v, img[a-0xD000])
		}
	}
	m.setChargen(nil)
	if v := m.Read(0xDC0D); v != 0 {
		t.Errorf("without a character ROM $DC0D reads $%02X", v)
	}
	m.Write(1, 0x37)
	if v := m.Read(0xD800) & 0x0F; v != m.colorRAM[0] {
		t.Errorf("with I/O on, $D800 reads $%02X", v)
	}
}
