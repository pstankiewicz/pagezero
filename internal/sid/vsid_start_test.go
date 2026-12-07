package sid

import "testing"

// TestVsidPSIDStart plays a PSID tune in vsid and in the engine (with the
// ROMs, as the collection is played) whose init stores $0000-$03FF and the
// registers of the CIAs and $D011, $D012, $D01A of the VIC in SID registers,
// for a VBI song, a CIA song and a tune without a play address: the machine
// a PSID tune starts on must be the reference player's. The stack page and
// the vectors at $0314-$0319 hold addresses of each driver and are not
// compared; a running timer A and the raster line neither.
func TestVsidPSIDStart(t *testing.T) {
	exe := viceExe(t)
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip(err)
	}
	ciaRegs := []uint16{0xDC04, 0xDC05, 0xDC06, 0xDC07, 0xDC0E, 0xDC0F, 0xDD04, 0xDD05, 0xDD06, 0xDD07,
		0xDD0E, 0xDD0F, 0xDD00, 0xDD02, 0xDC02, 0xDC03, 0xDC00, 0xD011, 0xD012, 0xD01A}
	var code []byte
	for page := 0; page < 4; page++ {
		// LDX #0; loop: LDA page*256,X; STA $D400; INX; BNE loop
		code = append(code, 0xA2, 0x00, 0xBD, 0x00, byte(page), 0x8D, 0x00, 0xD4, 0xE8, 0xD0, 0xF7)
	}
	for _, a := range ciaRegs {
		code = cat(code, ldaAbs(a), sta(0xD401))
	}
	code = append(code, 0x60)
	for _, c := range []struct {
		name   string
		speed  uint32
		noPlay bool
	}{{"VBI", 0, false}, {"CIA", 1, false}, {"no play", 0, true}} {
		speed := c.speed
		t.Run(c.name, func(t *testing.T) {
			play := uint16(0x1000 + len(code))
			if c.noPlay {
				play = 0
			}
			f := sidFile{load: 0x1000, init: 0x1000, play: play, speed: speed, data: cat(code, rts())}
			raw := f.bytes()
			split := func(w []traceWrite) (ram, cia []byte) {
				for _, x := range w {
					switch x.reg {
					case 0:
						ram = append(ram, x.val)
					case 1:
						cia = append(cia, x.val)
					}
				}
				return
			}
			got := vsidWrites(t, raw, 200000)
			_, eng, err := engineTraceErr(t, raw, 1, 3, roms)
			if err != nil {
				t.Fatal(err)
			}
			vr, vc := split(got)
			er, ec := split(eng)
			if len(vr) < 0x400 || len(er) < 0x400 || len(vc) < len(ciaRegs) || len(ec) < len(ciaRegs) {
				t.Fatalf("stores: vsid %d+%d, engine %d+%d", len(vr), len(vc), len(er), len(ec))
			}
			bad := 0
			for a := 0; a < 0x400; a++ {
				if a >= 0x100 && a < 0x200 || a >= 0x314 && a < 0x31A {
					continue
				}
				if vr[a] != er[a] {
					if bad++; bad <= 16 {
						t.Errorf("$%04X: vsid $%02X, engine $%02X", a, vr[a], er[a])
					}
				}
			}
			if bad > 16 {
				t.Errorf("%d bytes of $0000-$03FF differ", bad)
			}
			for i, a := range ciaRegs {
				if (speed == 1 || c.noPlay) && (a == 0xDC04 || a == 0xDC05) || a == 0xD012 {
					continue
				}
				if vc[i] != ec[i] {
					t.Errorf("$%04X: vsid $%02X, engine $%02X", a, vc[i], ec[i])
				}
			}
		})
	}
}

// TestVsidPSIDNoPlay: a PSID tune without a play address whose init points
// $0314 at its own handler. vsid runs CIA 1 timer A at about 60 Hz with its
// interrupt, for a VBI song too, and no raster interrupt. The handler stores
// a counter; the spacing of the stores is checked in vsid and in the engine.
func TestVsidPSIDNoPlay(t *testing.T) {
	viceExe(t)
	const handler = 0x1040
	init := cat(lda(0), sta(0x1100), setVector(0x0314, handler), rts())
	h := cat(inc(0x1100), ldaAbs(0x1100), sta(0xD400), lda(0xFF), sta(0xD019), ldaAbs(0xDC0D), jmp(kernalIRQExit))
	data := make([]byte, 0x40)
	copy(data, init)
	data = cat(data, h)
	for _, speed := range []uint32{0, 1} {
		f := sidFile{load: 0x1000, init: 0x1000, speed: speed, data: data}
		raw := f.bytes()
		got := vsidWrites(t, raw, 200000)
		_, eng, err := engineTraceErr(t, raw, 1, 10, nil)
		if err != nil {
			t.Fatal(err)
		}
		gaps := func(w []traceWrite) []int64 {
			var out []int64
			var prev uint64
			n := 0
			for _, x := range w {
				if x.reg != 0 {
					continue
				}
				if n > 0 {
					out = append(out, int64(x.cycle)-int64(prev))
				}
				prev = x.cycle
				n++
			}
			return out
		}
		g, e := gaps(got), gaps(eng)
		const want = 16422
		if len(g) < 5 || len(e) < 5 {
			t.Fatalf("speed %d: %d interrupts in vsid, %d in the engine", speed, len(g)+1, len(e)+1)
		}
		for i := 0; i < 5; i++ {
			// The idle loop and badlines move an interrupt by up to 46 cycles.
			if d := g[i] - want; d < -46 || d > 46 {
				t.Errorf("speed %d: vsid's interrupt %d came %d cycles after the previous, want %d", speed, i+1, g[i], want)
			}
			if d := e[i] - want; d < -46 || d > 46 {
				t.Errorf("speed %d: the engine's interrupt %d came %d cycles after the previous, want %d", speed, i+1, e[i], want)
			}
		}
	}
}
