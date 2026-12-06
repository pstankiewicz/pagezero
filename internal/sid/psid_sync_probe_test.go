package sid

import (
	"testing"
	"time"
)

// psidProbe plays a PSID tune made of init and play code (at $1000 and
// $1040, the play routine called by the driver's raster interrupt at line 0)
// for frames frames, PAL and NTSC, in the engine and in VICE on the synced
// PSID start (viceTracePSIDSynced), and wants the same SID writes at the same
// cycles.
func psidProbe(t *testing.T, initCode, play []byte, frames int) {
	t.Helper()
	exe := viceExe(t)
	roms, err := LoadROMs(exe)
	if err != nil {
		t.Skip(err)
	}
	const base = 0x1000
	data := make([]byte, 0x40+len(play))
	copy(data, initCode)
	copy(data[0x40:], play)
	for _, ntsc := range []bool{false, true} {
		name := "PAL"
		var flags uint16 = 1 << 2 // PAL
		if ntsc {
			name, flags = "NTSC", 2<<2
		}
		t.Run(name, func(t *testing.T) {
			f := sidFile{magic: "PSID", version: 2, load: base, init: base, play: base + 0x40, flags: flags, data: data}
			e, eng, runErr := engineTraceErr(t, f.bytes(), 1, frames, roms)
			if runErr != nil {
				t.Fatal(runErr)
			}
			if len(eng) < 2 {
				t.Fatalf("the engine made %d writes", len(eng))
			}
			_, start, got, jam := viceTracePSIDSynced(t, exe, e, len(eng), 90*time.Second, true)
			if jam >= 0 {
				t.Fatalf("VICE jammed at %d", jam)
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
			if i := diffCycles(eng, got, off); i >= 0 {
				t.Errorf("the cycles differ at write %d: engine %v, VICE %v", i, eng[i], got[i])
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
