package sid

import "testing"

// TestVICEOSC3 compares OSC3 and ENV3 ($D41B, $D41C) of the engine's chip
// (reSIDfp) with VICE's reSID for the same writes at the same cycles: voice 3
// runs a slow sawtooth, then a triangle, a pulse, noise, and a triangle with
// the gate off, with an envelope, and the init routine reads both registers
// at a few cycles of each and stores them in other registers.
func TestVICEOSC3(t *testing.T) {
	t.Setenv("PZ_TRACE_REALCHIP", "1")
	var code []byte
	reg := uint16(0)
	read := func() {
		for _, a := range []uint16{0xD41B, 0xD41C} {
			code = cat(code, ldaAbs(a), sta(0xD400+reg%7))
			reg++
		}
		for i := 0; i < 40; i++ {
			code = append(code, 0xEA)
		}
	}
	code = cat(code, sei(), lda(0x75), sta(0xD40E), lda(0x00), sta(0xD40F), lda(0x08), sta(0xD411))
	code = cat(code, lda(0x22), sta(0xD413), lda(0xA5), sta(0xD414))
	for _, ctrl := range []byte{0x21, 0x11, 0x41, 0x81, 0x10} {
		code = cat(code, lda(ctrl), sta(0xD412))
		for i := 0; i < 12; i++ {
			read()
		}
	}
	code = cat(code, lda(0xA5), sta(0xD418))
	code = cat(code, jmp(0x1000+uint16(len(code))))
	psidProbe(t, code, rts(), 4)
}
