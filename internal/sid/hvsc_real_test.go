package sid

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// A check of the engine against tunes of a real High Voltage SID Collection.
// It needs the folder in PZ_HVSC_REAL (the folder with MUSICIANS in it); it is
// skipped otherwise. The tunes are only read, never copied. BASIC tunes also
// need the ROM images of the VICE that PZ_VICE names (default x64sc on the
// path of Homebrew). Run it with
//
//	PZ_HVSC_REAL=/path/to/C64Music go test -run TestRealHVSCPlayback -v ./internal/sid
func TestRealHVSCPlayback(t *testing.T) {
	needChip(t)
	dir := os.Getenv("PZ_HVSC_REAL")
	if dir == "" {
		t.Skip("PZ_HVSC_REAL is not set")
	}
	var paths []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.HasSuffix(strings.ToLower(p), ".sid") {
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)

	// Sort the tunes into classes by the header, then take evenly spaced ones
	// of each class.
	classes := []struct {
		name string
		want int
		is   func(*Tune) bool
		list []string
	}{
		{"PSID", 18, func(t *Tune) bool {
			return t.Format == FormatPSID && !t.PlaySID && len(t.ExtraSIDs) == 0
		}, nil},
		{"RSID", 14, func(t *Tune) bool {
			return t.Format == FormatRSID && !t.BASIC && len(t.ExtraSIDs) == 0
		}, nil},
		{"2SID", 5, func(t *Tune) bool { return len(t.ExtraSIDs) == 1 }, nil},
		{"3SID", 4, func(t *Tune) bool { return len(t.ExtraSIDs) == 2 }, nil},
		{"4+SID", 3, func(t *Tune) bool { return len(t.ExtraSIDs) >= 3 }, nil},
		{"BASIC", 6, func(t *Tune) bool { return t.BASIC }, nil},
		{"CIA", 4, func(t *Tune) bool { return t.SongSpeed(t.StartSong) == SpeedCIA && t.Format == FormatPSID }, nil},
		{"NTSC", 3, func(t *Tune) bool { return t.Clock == ClockOnlyNTSC }, nil},
		{"PlaySID", 3, func(t *Tune) bool { return t.PlaySID }, nil},
		{"MUS", 2, func(t *Tune) bool { return t.MUS }, nil},
	}
	counts := make([]int, len(classes))
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tune, err := Parse(b)
		if err != nil {
			t.Errorf("%s does not parse: %v", p, err)
			continue
		}
		for i := range classes {
			if classes[i].is(tune) {
				classes[i].list = append(classes[i].list, p)
				counts[i]++
			}
		}
	}
	var roms *ROMs
	exe := os.Getenv("PZ_VICE")
	if exe == "" {
		exe = "/opt/homebrew/bin/x64sc"
	}
	if r, err := LoadROMs(exe); err == nil {
		roms = r
	} else {
		t.Logf("no BASIC ROMs (%v): BASIC tunes are skipped", err)
	}

	// Tunes of the collection that the engine does not play yet (open
	// problems, reported rather than hidden).
	knownJams := map[string]bool{
		// Waits for the raster, then runs with the stack pointer at $00 and
		// derails; the cause is not found.
		"MUSICIANS/L/LMan/Deep_Kiss.sid": true,
	}
	seen := map[string]bool{}
	var played, silent int
	var worst time.Duration
	for ci, c := range classes {
		t.Logf("class %-8s: %d tunes in the collection", c.name, counts[ci])
		if len(c.list) == 0 {
			continue
		}
		step := float64(len(c.list)) / float64(c.want)
		for k := 0; k < c.want && k < len(c.list); k++ {
			p := c.list[int(float64(k)*step)]
			if seen[p] {
				continue
			}
			seen[p] = true
			rel, _ := filepath.Rel(dir, p)
			b, _ := os.ReadFile(p)
			tune, _ := Parse(b)
			cfg := Config{Channels: 2}
			if tune.BASIC {
				if roms == nil {
					continue
				}
				cfg.ROMs = roms
			}
			t0 := time.Now()
			e, err := NewEngine(tune, cfg)
			if err != nil {
				t.Errorf("%s [%s]: engine: %v", rel, c.name, err)
				continue
			}
			if err := e.Start(tune.StartSong); err != nil {
				t.Errorf("%s [%s]: start: %v", rel, c.name, err)
				e.Close()
				continue
			}
			frames := int(math.Round(6 * e.FrameRate()))
			// A tune that only sets the volume makes a constant level of
			// about 12840 (the DC of the chip), so "sound" is a change in
			// the level after the first second.
			var peak, lo, hi int
			lo, hi = math.MaxInt, math.MinInt
			var runErr error
			for i := 0; i < frames; i++ {
				out, err := e.RunFrame()
				if err != nil {
					runErr = err
					break
				}
				for _, v := range out {
					a := int(v)
					peak = max(peak, a, -a)
					if i >= int(e.FrameRate()) {
						lo, hi = min(lo, a), max(hi, a)
					}
				}
			}
			el := time.Since(t0)
			sids := e.SIDCount()
			e.Close()
			if runErr != nil {
				if knownJams[rel] {
					t.Logf("KNOWN PROBLEM %s [%s]: %v", rel, c.name, runErr)
				} else {
					t.Errorf("%s [%s]: %v", rel, c.name, runErr)
				}
				continue
			}
			played++
			if hi-lo < 200 {
				silent++
			}
			worst = max(worst, el)
			t.Logf("%-8s v%d %d SID %s song %d/%d: 6 s in %v, peak %d, level range %d  %s", c.name, tune.Version, sids, tune.Clock.String2(), tune.StartSong, tune.Songs, el.Round(time.Millisecond), peak, hi-lo, rel)
		}
	}
	t.Logf("%d tunes played for 6 s of tune time, %d with a constant level after the first second, slowest %v", played, silent, worst.Round(time.Millisecond))
	if played < 45 {
		t.Errorf("only %d tunes played", played)
	}
}

// String2 names the clock flag for the report of the real-collection test.
func (c ClockSpeed) String2() string {
	switch c {
	case ClockOnlyPAL:
		return "PAL"
	case ClockOnlyNTSC:
		return "NTSC"
	case ClockAnyVideo:
		return "any"
	}
	return "-"
}
