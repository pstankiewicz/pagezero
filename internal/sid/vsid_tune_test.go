package sid

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestVsidRealTunes plays the PSID files named in PZ_VSID_TUNES (paths
// separated by commas; nothing is in the repository) in vsid and in the
// engine for PZ_VSID_FRAMES frames (150 by default) of their start song, and
// compares the SID writes as a sequence of registers and values. The cycles
// are not compared: vsid and the engine do not start at the same raster
// position. Run it with PZ_TRACE_REALCHIP=1 for tunes that read OSC3 or ENV3.
// It logs whether the tune writes the volume register: vsid's driver sets the
// volume to 15 before init, the engine's does not (see docs/sid.md).
func TestVsidRealTunes(t *testing.T) {
	list := os.Getenv("PZ_VSID_TUNES")
	if list == "" {
		t.Skip("set PZ_VSID_TUNES to PSID files to compare with vsid")
	}
	frames := 150
	if s := os.Getenv("PZ_VSID_FRAMES"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 3000 {
			t.Fatalf("PZ_VSID_FRAMES %q", s)
		}
		frames = n
	}
	roms, err := LoadROMs(viceExe(t))
	if err != nil {
		t.Skip(err)
	}
	for _, path := range strings.Split(list, ",") {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		tune, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if tune.Format != FormatPSID || tune.SIDCount() != 1 {
			// vsid's dump has the register numbers of every chip as 0-31.
			t.Logf("%s: not a PSID tune for one chip, skipped", path)
			continue
		}
		name := path[strings.LastIndexAny(path, `/\`)+1:]
		t.Run(name, func(t *testing.T) {
			e, eng, runErr := engineTraceErr(t, raw, 0, frames, roms)
			if runErr != nil {
				t.Fatal(runErr)
			}
			cycles := frames * int(e.m.frameCyc)
			var got []traceWrite
			for _, w := range vsidWrites(t, raw, cycles) {
				if w.reg <= 0x1C {
					got = append(got, w)
				}
			}
			// vsid's driver sets the volume to 15 before init; the
			// engine's chips get it with their reset, which is not a write
			// of the trace.
			if len(got) > 0 && got[0].reg == 0x18 && got[0].val == 0x0F {
				got = got[1:]
			}
			vol := false
			for _, w := range eng {
				vol = vol || w.reg == 0x18
			}
			t.Logf("engine %d writes, vsid %d; the tune writes the volume: %v", len(eng), len(got), vol)
			if os.Getenv("PZ_VSID_LIST") != "" {
				for i := range max(len(eng), len(got)) {
					var a, b any = "-", "-"
					if i < len(eng) {
						a = eng[i]
					}
					if i < len(got) {
						b = got[i]
					}
					t.Logf("%5d engine %-30v vsid %v", i, a, b)
				}
			}
			if d := diffTraces(eng, got); d != "" {
				t.Error(d)
			} else if len(eng) != len(got) {
				t.Errorf("the engine made %d writes, vsid %d", len(eng), len(got))
			}
		})
	}
}
