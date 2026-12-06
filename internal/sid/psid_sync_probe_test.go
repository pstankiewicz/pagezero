package sid

import (
	"os"
	"testing"
	"time"
)

// psidProbe plays a PSID tune made of init and play code (at $1000 and
// $1040, or the next multiple of $40 after a longer init; the play routine
// is called by the driver's raster interrupt at line 0)
// for frames frames, PAL and NTSC, in the engine and in VICE on the synced
// PSID start (viceTracePSIDSynced), and wants the same SID writes at the same
// cycles.
func psidProbe(t *testing.T, initCode, play []byte, frames int) {
	t.Helper()
	psidProbeTol(t, initCode, play, frames, nil)
}

// psidProbeTol is psidProbe where the time to write i since write i-1 may
// differ by up to tol(i) cycles (VICE has random timings).
func psidProbeTol(t *testing.T, initCode, play []byte, frames int, tol func(i int) int64) {
	t.Helper()
	psidProbeBuild(t, func(*testing.T, bool, *ROMs) ([]byte, []byte) { return initCode, play }, frames, tol)
}

// psidProbeImage is the PSID file of a probe tune.
func psidProbeImage(initCode, play []byte, ntsc bool) []byte {
	const base = 0x1000
	playOff := 0x40
	for playOff < len(initCode) {
		playOff += 0x40
	}
	data := make([]byte, playOff+len(play))
	copy(data, initCode)
	copy(data[playOff:], play)
	var flags uint16 = 1 << 2 // PAL
	if ntsc {
		flags = 2 << 2
	}
	f := sidFile{magic: "PSID", version: 2, load: base, init: base, play: base + uint16(playOff), flags: flags, data: data}
	return f.bytes()
}

// psidProbeBuild is psidProbeTol with the code made for each video standard.
func psidProbeBuild(t *testing.T, build func(t *testing.T, ntsc bool, roms *ROMs) (initCode, play []byte), frames int, tol func(i int) int64) {
	t.Helper()
	exe := viceExe(t)
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip(err)
	}
	for _, ntsc := range []bool{false, true} {
		name := "PAL"
		if ntsc {
			name = "NTSC"
		}
		t.Run(name, func(t *testing.T) {
			initCode, play := build(t, ntsc, roms)
			psidSettle(t, ntsc)
			e, eng, runErr := engineTraceErr(t, psidProbeImage(initCode, play, ntsc), 1, frames, roms)
			if runErr != nil {
				t.Fatal(runErr)
			}
			if len(eng) < 1 {
				t.Fatalf("the engine made %d writes", len(eng))
			}
			_, start, got, jam := viceTracePSIDSynced(t, exe, e, len(eng), 90*time.Second, true)
			if jam >= 0 {
				t.Fatalf("VICE jammed at %d", jam)
			}
			if os.Getenv("PZ_PROBE_LIST") != "" {
				for i := range min(len(eng), len(got)) {
					t.Logf("%4d engine %v VICE %v", i, eng[i], got[i])
				}
			}
			if d := diffTraces(eng, got); d != "" {
				t.Fatal(d)
			}
			// VICE stops after the store, the engine records its cycle: the
			// distance is the start and the store's last cycle (STA abs: 1).
			eng = engineAbs(eng, start)
			off := int64(got[0].cycle) - int64(eng[0].cycle)
			if off < 0 || off > 1 {
				t.Errorf("the first write: engine %v, VICE %v", eng[0], got[0])
			}
			shift := int64(0)
			for i := range min(len(eng), len(got)) {
				d := int64(got[i].cycle) - int64(eng[i].cycle) - off - shift
				lim := int64(0)
				if tol != nil {
					lim = tol(i)
				}
				if d < -lim || d > lim {
					t.Fatalf("the cycles differ at write %d by %d (allowed %d): engine %v, VICE %v", i, d, lim, eng[i], got[i])
				}
				if d != 0 {
					t.Logf("write %d: VICE %+d cycles (allowed %d)", i, d, lim)
				}
				shift += d
			}
		})
	}
}

// probeReads reads each address and stores it in the SID from register sid
// on, with a NOP after every second read (the next read an odd number of
// cycles later).
func probeReads(sid uint16, addrs ...uint16) []byte {
	var out []byte
	for i, a := range addrs {
		out = cat(out, ldaAbs(a), sta(sid+uint16(i)))
		if i%2 == 1 {
			out = append(out, 0xEA)
		}
	}
	return out
}

// TestVICEPSIDSyncedStart checks the synced PSID start of the harness
// against the engine: the tune reads the counters of CIA1, the raster
// position and the processor port at a few cycles of its init and of its
// play and stores what it reads in the SID. VICE, started on the engine's
// machine at the engine's cycle, has to store the same values at the same
// cycles: its timers then count as the engine's from the first cycle.
func TestVICEPSIDSyncedStart(t *testing.T) {
	psidProbe(t,
		cat(probeReads(0xD400, 0xDC04, 0xDC04, 0xDC05, 0xDC04, 0xD012, 0xD011, 0xDC06, 0xDC0D, 0x0001, 0x0000), rts()),
		cat(probeReads(0xD40A, 0xDC04, 0xDC04, 0xDC0D, 0xDC0D, 0xD012, 0xDC05, 0x0001), rts()),
		4)
}

// TestVICERasterIRQCycle measures the cycle at which the CPU takes the raster
// interrupt of a few lines, line 0 among them, at every phase of the driver's
// 3-cycle idle loop: the play routine reads timer A of CIA1 (it runs from the
// start) and the raster line, sets the next line to interrupt at, and leaves
// after a delay of 0 to 2 cycles that sets the phase of the loop for the next
// interrupt.
func TestVICERasterIRQCycle(t *testing.T) {
	const cnt = 0xFB
	const lines = 0x1100
	play := cat(
		probeReads(0xD400, 0xDC04, 0xD012, 0xDC05),
		[]byte{0xE6, cnt},                    // INC cnt
		ldaZP(cnt), []byte{0x29, 0x07, 0xAA}, // AND #7 TAX
		[]byte{0xBD, lines & 0xFF, lines >> 8}, // LDA lines,X
		sta(0xD012),
		ldaZP(cnt), []byte{0x29, 0x08, 0xF0, 0x00}, // AND #8 BEQ *+2
		ldaZP(cnt), []byte{0x29, 0x10, 0xF0, 0x00}, // AND #$10 BEQ *+2
		rts(),
	)
	// The next line is never the one the play routine runs in.
	table := []byte{0x80, 0x00, 0x10, 0xF8, 0x01, 0x33, 0x02, 0x37}
	full := make([]byte, lines-0x1040+len(table))
	copy(full, play)
	copy(full[lines-0x1040:], table)
	psidProbe(t, cat(lda(0), []byte{0x85, cnt}, rts()), full, 36)
}

// TestVICEProcessorPort measures how the processor port reads in x64sc: the
// level of each line set to input (the pull-ups, P3 and P5), and the charge
// that bits 6 and 7 keep after a switch from output to input, to the cycle it
// falls off (a wait for each bit at six phases of the 6-cycle loop). The init
// routine does it all with the interrupts off and never returns.
func TestVICEProcessorPort(t *testing.T) {
	var code []byte
	reg := uint16(0)
	store := func() {
		code = cat(code, sta(0xD400+reg%0x19))
		reg++
	}
	ddr := func(v byte) { code = cat(code, lda(v), []byte{0x85, 0x00}) }
	data := func(v byte) { code = cat(code, lda(v), []byte{0x85, 0x01}) }
	read := func() {
		code = cat(code, ldaZP(0x01))
		store()
		code = cat(code, ldaZP(0x00))
		store()
	}
	// The banking lines stay at 1 (I/O visible) whenever they are outputs.
	read()
	ddr(0x00)
	read() // all lines inputs
	ddr(0x08)
	data(0x07)
	ddr(0x00)
	read() // P3 driven 0, then an input
	ddr(0x08)
	data(0x0F)
	ddr(0x00)
	read() // P3 driven 1, then an input
	data(0x00)
	read() // a write while P3 is an input
	ddr(0x3F)
	data(0x07)
	read() // P4 and P5 driven 0
	ddr(0x0F)
	read() // P4 and P5 inputs
	ddr(0xFF)
	data(0xC7)
	read() // bits 6 and 7 outputs at 1
	data(0x07)
	read() // at 0
	ddr(0x2F)
	data(0xC7)
	read() // a write to bits 6 and 7 as inputs charges nothing
	// The fall-off: bit 7, then bit 6, charged alone, switched to input,
	// then a wait (BIT $01, BMI/BVS back: 6 cycles a pass) after a delay of
	// 0 to 5 cycles (mod 6).
	delays := [][]byte{nil, {0xEA, 0xEA, 0xA5, 0x02}, {0xEA}, {0xA5, 0x02}, {0xEA, 0xEA}, {0xEA, 0xA5, 0x02}}
	for _, bit := range []byte{0x80, 0x40} {
		branch := byte(0x30) // BMI
		if bit == 0x40 {
			branch = 0x70 // BVS
		}
		for _, d := range delays {
			ddr(0xEF)
			data(0x07 | bit)
			ddr(0x2F)
			code = cat(code, d, []byte{0x24, 0x01, branch, 0xFC})
			code = cat(code, lda(bit))
			store()
		}
	}
	code = cat(code, jmp(0x1000+uint16(len(code))))
	waits := int(reg) - 12
	psidProbeTol(t, code, rts(), 12*(portFallOff+35000)/17095+20, func(i int) int64 {
		if i >= waits {
			return 35000 + 6 // VICE's random part, and a pass of the wait
		}
		return 0
	})
}

// TestVICERasterCompareWrite measures a write of the raster compare register
// that makes it equal to the current line: x64sc compares in every cycle and
// interrupts when the compare goes from no match to a match. The init routine
// waits for line 5, then after a delay of 0 to 70 cycles (so that the write
// falls in every cycle of line 5 and in the first of line 6) acknowledges
// the VIC, clears the I flag and writes 5 to $D012; the play routine (the
// driver's interrupt handler calls it) stores timer A of CIA1, $D019 and the
// raster line.
func TestVICERasterCompareWrite(t *testing.T) {
	var code []byte
	for k := 0; k <= 70; k++ {
		code = cat(code, sei(), lda(0xFE), sta(0xD012))
		code = cat(code, []byte{0xAD, 0x12, 0xD0, 0xC9, 0x05, 0xD0, 0xF9}) // LDA $D012 CMP #5 BNE
		// 2 cycles at least: every delay can be made.
		d := k + 2
		if d%2 == 1 {
			code = append(code, 0xA5, 0x02) // LDA zp: 3
			d -= 3
		}
		for ; d > 0; d -= 2 {
			code = append(code, 0xEA)
		}
		code = cat(code, lda(0x01), sta(0xD019), cli(), lda(0x05), sta(0xD012))
		for i := 0; i < 16; i++ {
			code = append(code, 0xEA)
		}
	}
	// Then around the end of line 5: a write of $FE over a compare of 6
	// (before line 6 the interrupt of line 6 is gone, after it it was
	// taken), and a write of $D011 that clears bit 8 of a compare of $105.
	for k := 0; k <= 70; k++ {
		for _, d011 := range []bool{false, true} {
			code = cat(code, sei(), lda(0x06), sta(0xD012))
			if d011 {
				code = cat(code, lda(0x05), sta(0xD012), lda(0x80), sta(0xD011))
			}
			code = cat(code, []byte{0xAD, 0x12, 0xD0, 0xC9, 0x05, 0xD0, 0xF9})
			d := k + 2
			if d%2 == 1 {
				code = append(code, 0xA5, 0x02)
				d -= 3
			}
			for ; d > 0; d -= 2 {
				code = append(code, 0xEA)
			}
			code = cat(code, lda(0x01), sta(0xD019), cli())
			if d011 {
				code = cat(code, lda(0x00), sta(0xD011))
			} else {
				code = cat(code, lda(0xFE), sta(0xD012))
			}
			for i := 0; i < 16; i++ {
				code = append(code, 0xEA)
			}
			code = cat(code, sei(), lda(0x00), sta(0xD011))
		}
	}
	// The last write marks the end: VICE's writes up to the engine's count
	// end with it only when VICE made no other writes.
	code = cat(code, sei(), lda(0xA5), sta(0xD418))
	code = cat(code, jmp(0x1000+uint16(len(code))))
	play := cat(probeReads(0xD400, 0xDC04, 0xD019, 0xD012), rts())
	psidProbe(t, code, play, 240)
}
