package sid

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"pagezero/internal/m6502"
)

// The whole collection through the engine. It needs the folder of a real HVSC
// in PZ_HVSC_REAL and PZ_HVSC_ALL=1 (it takes a while: the default song of
// every tune plays for 3 s of tune time). It reports, for each tune, what the
// run showed, and sorts the findings into classes:
//
//	jam        a JAM opcode was executed (RunFrame returned a JamError)
//	error      the engine did not start, or RunFrame returned another error
//	panic      the engine panicked
//	unstable   an unstable undocumented opcode ran (XAA, LXA, SHA, TAS, SHX, SHY, LAS)
//	silent     the level did not change after the first second
//	no-basic   a BASIC tune, skipped: there are no ROM images
//
// Documented and stable undocumented opcodes are counted, not reported.
// PZ_HVSC_WORKERS sets the number of workers (default: the CPU count),
// PZ_HVSC_REPORT names a file for the lines "class<TAB>path<TAB>detail",
// PZ_HVSC_LIST names a file with paths (relative to the folder) to play
// instead of the whole collection, PZ_HVSC_SECONDS changes the 3 s, and PZ_HVSC_ROMS=1 gives every tune the ROM
// images (a tune of the RSID kind may call into them). Run it
// with
//
//	PZ_HVSC_REAL=/path/to/C64Music PZ_HVSC_ALL=1 go test -run TestRealHVSCAll -timeout 0 -v ./internal/sid
func TestRealHVSCAll(t *testing.T) {
	needChip(t)
	dir := os.Getenv("PZ_HVSC_REAL")
	if dir == "" || os.Getenv("PZ_HVSC_ALL") != "1" {
		t.Skip("PZ_HVSC_REAL and PZ_HVSC_ALL=1 are not both set")
	}
	var paths []string
	if list := os.Getenv("PZ_HVSC_LIST"); list != "" {
		f, err := os.Open(list)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if p := strings.TrimSpace(sc.Text()); p != "" {
				paths = append(paths, filepath.Join(dir, filepath.FromSlash(p)))
			}
		}
		f.Close()
	} else {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() && strings.HasSuffix(strings.ToLower(p), ".sid") {
				paths = append(paths, p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(paths)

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
	seconds := 3.0
	if s := os.Getenv("PZ_HVSC_SECONDS"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			seconds = v
		}
	}
	workers := runtime.NumCPU()
	if s := os.Getenv("PZ_HVSC_WORKERS"); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			workers = v
		}
	}

	type finding struct{ class, rel, detail string }
	var (
		mu       sync.Mutex
		findings []finding
		played   atomic.Int64
		undoc    atomic.Int64
		done     atomic.Int64
	)
	add := func(class, rel, detail string) {
		mu.Lock()
		findings = append(findings, finding{class, rel, detail})
		mu.Unlock()
	}
	jobs := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				rel, _ := filepath.Rel(dir, p)
				rel = filepath.ToSlash(rel)
				playOneOfAll(p, rel, roms, seconds, add, &played, &undoc)
				if n := done.Add(1); n%5000 == 0 {
					t.Logf("%d of %d tunes done", n, len(paths))
				}
			}
		}()
	}
	for _, p := range paths {
		jobs <- p
	}
	close(jobs)
	wg.Wait()

	sort.Slice(findings, func(i, j int) bool {
		if findings[i].class != findings[j].class {
			return findings[i].class < findings[j].class
		}
		return findings[i].rel < findings[j].rel
	})
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.class]++
	}
	t.Logf("%d tunes, %d played to the end of %.1f s, %d used stable undocumented opcodes", len(paths), played.Load(), seconds, undoc.Load())
	for _, c := range []string{"jam", "error", "panic", "unstable", "silent", "no-basic"} {
		t.Logf("class %-8s %d", c, counts[c])
	}
	if rep := os.Getenv("PZ_HVSC_REPORT"); rep != "" {
		var sb strings.Builder
		for _, f := range findings {
			fmt.Fprintf(&sb, "%s\t%s\t%s\n", f.class, f.rel, f.detail)
		}
		if err := os.WriteFile(rep, []byte(sb.String()), 0o600); err != nil {
			t.Error(err)
		}
	}
	for _, f := range findings {
		if f.class == "jam" || f.class == "error" || f.class == "panic" {
			if !knownTuneBugs[f.rel] {
				t.Errorf("%s: %s: %s", f.class, f.rel, f.detail)
			}
		}
	}
}

// knownTuneBugs names tunes of the collection that fail in the same way in
// VICE (the evidence is in docs/sid.md).
var knownTuneBugs = map[string]bool{
	// VICE (x64sc, TestVICEJam) jams in the same place, $3E3A, after the same
	// 48 SID writes.
	"MUSICIANS/B/Brandt_Georg/Street_Gang.sid": true,
	// VICE (x64sc, TestVICEJam) jams at $0008 too: the interrupt routine of
	// these tunes returns by RTI to the zero page. They played only on a model
	// whose CIA started a timer one cycle late (before TestVICECIAReads). With
	// the RAM power-on pattern the model no longer jams (the garbage that the RTI
	// runs into does not end in a JAM), but it agrees with VICE for every write
	// VICE makes before its jam, so the entries stay.
	"DEMOS/UNKNOWN/Might_tune_1.sid":                         true,
	"MUSICIANS/S/Sarratou_Pierre/Evil_Garden_ingame_1-2.sid": true,
	"MUSICIANS/S/Sarratou_Pierre/Evil_Garden_ingame_3-6.sid": true,
	"MUSICIANS/W/Walt/Amiga_Works_II_part_1.sid":             true,
	"MUSICIANS/W/Walt/Amiga_Works_II_part_2.sid":             true,
	"MUSICIANS/W/Walt/Amiga_Works_II_part_3.sid":             true,
	"MUSICIANS/W/Walt/Amiga_Works_II_part_4.sid":             true,
}

// legalOpcodes are the 151 documented opcodes.
var legalOpcodes = func() (set [256]bool) {
	for _, b := range []byte{
		0x00, 0x01, 0x05, 0x06, 0x08, 0x09, 0x0A, 0x0D, 0x0E, 0x10, 0x11, 0x15, 0x16, 0x18, 0x19, 0x1D, 0x1E,
		0x20, 0x21, 0x24, 0x25, 0x26, 0x28, 0x29, 0x2A, 0x2C, 0x2D, 0x2E, 0x30, 0x31, 0x35, 0x36, 0x38, 0x39, 0x3D, 0x3E,
		0x40, 0x41, 0x45, 0x46, 0x48, 0x49, 0x4A, 0x4C, 0x4D, 0x4E, 0x50, 0x51, 0x55, 0x56, 0x58, 0x59, 0x5D, 0x5E,
		0x60, 0x61, 0x65, 0x66, 0x68, 0x69, 0x6A, 0x6C, 0x6D, 0x6E, 0x70, 0x71, 0x75, 0x76, 0x78, 0x79, 0x7D, 0x7E,
		0x81, 0x84, 0x85, 0x86, 0x88, 0x8A, 0x8C, 0x8D, 0x8E, 0x90, 0x91, 0x94, 0x95, 0x96, 0x98, 0x99, 0x9A, 0x9D,
		0xA0, 0xA1, 0xA2, 0xA4, 0xA5, 0xA6, 0xA8, 0xA9, 0xAA, 0xAC, 0xAD, 0xAE, 0xB0, 0xB1, 0xB4, 0xB5, 0xB6, 0xB8, 0xB9, 0xBA, 0xBC, 0xBD, 0xBE,
		0xC0, 0xC1, 0xC4, 0xC5, 0xC6, 0xC8, 0xC9, 0xCA, 0xCC, 0xCD, 0xCE, 0xD0, 0xD1, 0xD5, 0xD6, 0xD8, 0xD9, 0xDD, 0xDE,
		0xE0, 0xE1, 0xE4, 0xE5, 0xE6, 0xE8, 0xE9, 0xEA, 0xEC, 0xED, 0xEE, 0xF0, 0xF1, 0xF5, 0xF6, 0xF8, 0xF9, 0xFD, 0xFE,
	} {
		set[b] = true
	}
	return
}()

// unstableOpcodes are the undocumented opcodes whose result depends on the
// analog state of the chip (XAA, LXA, SHA, TAS, SHY, SHX, LAS).
var unstableOpcodes = [256]bool{0x8B: true, 0xAB: true, 0x93: true, 0x9F: true, 0x9B: true, 0x9C: true, 0x9E: true, 0xBB: true}

func TestLegalOpcodeCount(t *testing.T) {
	n := 0
	for _, ok := range legalOpcodes {
		if ok {
			n++
		}
	}
	if n != 151 {
		t.Fatalf("%d documented opcodes in the table, want 151", n)
	}
}

func playOneOfAll(p, rel string, roms *ROMs, seconds float64, add func(class, rel, detail string), played, undoc *atomic.Int64) {
	defer func() {
		if r := recover(); r != nil {
			add("panic", rel, fmt.Sprint(r))
		}
	}()
	b, err := os.ReadFile(p)
	if err != nil {
		add("error", rel, err.Error())
		return
	}
	tune, err := Parse(b)
	if err != nil {
		add("error", rel, "parse: "+err.Error())
		return
	}
	cfg := Config{Channels: 2}
	if tune.BASIC {
		if roms == nil {
			add("no-basic", rel, "")
			return
		}
		cfg.ROMs = roms
	} else if os.Getenv("PZ_HVSC_ROMS") == "1" && roms != nil {
		cfg.ROMs = roms // the real BASIC and KERNAL for tunes that call them
	}
	e, err := NewEngine(tune, cfg)
	if err != nil {
		add("error", rel, "engine: "+err.Error())
		return
	}
	defer e.Close()
	if err := e.Start(tune.StartSong); err != nil {
		add("error", rel, "start: "+err.Error())
		return
	}
	// Count what the tune writes to the chips: a silent tune that never
	// writes a voice register is a different case from one that does.
	var writes, voiceWrites atomic.Int64
	for _, d := range e.m.sids {
		d.chip = &countChip{Chip: d.chip, writes: &writes, voice: &voiceWrites}
	}
	var seenUnstable [256]int
	var usedUndoc bool
	emptyROM := uint16(0)
	e.trace = func(c *m6502.CPU) {
		if c.PC >= 0xA000 && c.PC < 0xC000 || c.PC >= 0xE000 {
			// The stub KERNAL has nothing at most ROM addresses, and the
			// BASIC area is RAM: an opcode 0 fetched there means the tune
			// called a routine of the real ROMs.
			op := e.m.ram[c.PC]
			if c.PC >= 0xE000 && e.m.bank()&2 != 0 {
				op = e.m.kernal[c.PC-0xE000]
			}
			if op == 0 && emptyROM == 0 && !e.m.hasROM {
				emptyROM = c.PC
			}
		}
		if c.PC >= 0xA000 && c.PC < 0xC000 || c.PC >= 0xD000 {
			return // may be a ROM or I/O: the RAM under it is not the code
		}
		op := e.m.ram[c.PC]
		if legalOpcodes[op] {
			return
		}
		if unstableOpcodes[op] {
			seenUnstable[op]++
		} else {
			usedUndoc = true
		}
	}
	frames := int(math.Round(seconds * e.FrameRate()))
	lo, hi := math.MaxInt, math.MinInt
	var runErr error
	for i := 0; i < frames; i++ {
		out, err := e.RunFrame()
		if err != nil {
			runErr = err
			break
		}
		if i >= int(e.FrameRate()) {
			for _, v := range out {
				lo, hi = min(lo, int(v)), max(hi, int(v))
			}
		}
	}
	if runErr != nil {
		var je *JamError
		switch {
		case errors.As(runErr, &je):
			d := fmt.Sprintf("$%04X in frame %d", je.PC, je.Frame)
			if emptyROM != 0 {
				d += fmt.Sprintf("; first fetch of an empty ROM address $%04X", emptyROM)
			}
			add("jam", rel, d)
		default:
			add("error", rel, runErr.Error())
		}
		return
	}
	played.Add(1)
	if usedUndoc {
		undoc.Add(1)
	}
	var un []string
	for op, n := range seenUnstable {
		if n > 0 {
			un = append(un, fmt.Sprintf("$%02X x%d", op, n))
		}
	}
	if len(un) > 0 {
		add("unstable", rel, strings.Join(un, " "))
	}
	if hi-lo < 200 {
		add("silent", rel, fmt.Sprintf("level range %d; %d register writes, %d to voices and filter", hi-lo, writes.Load(), voiceWrites.Load()))
	}
}

// countChip counts the register writes a tune makes ($D400-$D417 are the
// voices and the filter, $D418 the volume).
type countChip struct {
	Chip
	writes, voice *atomic.Int64
}

func (c *countChip) Write(reg, v uint8) {
	c.writes.Add(1)
	if reg < 0x18 {
		c.voice.Add(1)
	}
	c.Chip.Write(reg, v)
}
