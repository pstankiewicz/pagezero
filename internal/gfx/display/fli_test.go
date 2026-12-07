package display

import (
	"bytes"
	"strings"
	"testing"

	"pagezero/internal/gfx"
)

// syntheticFLI is a picture that uses every line and column: no personal
// data, just a pattern.
func syntheticFLI(mode gfx.FLIMode, lineBg bool) *gfx.FLI {
	m := gfx.NewFLI(mode)
	if lineBg {
		m = gfx.NewFLILineBg(mode)
	}
	_ = m.SetBorder(14)
	if mode.Multi() {
		_ = m.SetBackground(6)
		if lineBg {
			for y := 0; y < 200; y++ {
				_ = m.SetLineBackground(y, y, uint8([]int{6, 0, 11, 6, 9}[y/3%5]))
			}
		}
	}
	w, h := m.Size()
	cw := 8
	if mode.Multi() {
		cw = 4
	}
	for f := 0; f < m.Frames(); f++ {
		m.SetFrame(f)
		for y := 0; y < h; y++ {
			for x := cw * gfx.FLIBugCols; x < w; x++ {
				var v int
				if mode.Multi() {
					// at most 3 colours besides the background per line
					v = []int{int(m.LineBackground(y)), 1 + (y/8+f)%15, 2 + (y/5+x/16)%13, 9 + f}[(x/2+y+f)%4]
				} else {
					v = []int{(y + f) % 16, (y*3 + 5 + x/32) % 16}[(x/2+y/2)%2]
				}
				_ = m.Set(x, y, v)
			}
		}
	}
	m.SetFrame(0)
	m.ClearHistory()
	return m
}

type fliCase struct {
	name string
	m    *gfx.FLI
}

func fliCases() []fliCase {
	return []fliCase{
		{"afli", syntheticFLI(gfx.AFLI, false)},
		{"fli", syntheticFLI(gfx.FLIMulti, false)},
		{"fli-linebg", syntheticFLI(gfx.FLIMulti, true)},
		{"ifli", syntheticFLI(gfx.IFLI, false)},
		{"ifli-linebg", syntheticFLI(gfx.IFLI, true)},
	}
}

// plainLoop is where plainBitmapPRG idles.
const plainLoop = 0x0830

// plainBitmapPRG is a hires bitmap without FLI in the bank the FLI
// displayers use, with the colours it shows.
func plainBitmapPRG(t *testing.T) ([]byte, int, []uint8) {
	t.Helper()
	mem := newMemory()
	scr := make([]byte, 1000)
	bmp := make([]byte, 8000)
	for c := range scr {
		scr[c] = byte((c*7+3)%16)<<4 | byte((c*3+1)%16)
		if scr[c]>>4 == scr[c]&15 {
			scr[c] ^= 0x10
		}
	}
	for i := range bmp {
		bmp[i] = byte(i*37 + i/8*11)
	}
	want := make([]uint8, 64000)
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			cell := y/8*40 + x/8
			if bmp[cell*8+y%8]>>(7-x%8)&1 == 1 {
				want[y*320+x] = scr[cell] >> 4
			} else {
				want[y*320+x] = scr[cell] & 15
			}
		}
	}
	if err := mem.put(fliBank0, scr); err != nil {
		t.Fatal(err)
	}
	if err := mem.put(fliBank0+0x2000, bmp); err != nil {
		t.Fatal(err)
	}
	src := basicStub + `
        sei
        lda #14
        sta $d020
        lda #$3b
        sta $d011
        lda #$08
        sta $d016
        sta $d018
        lda $dd00
        and #$fc
        ora #2
        sta $dd00
        jmp loop
* = $0830
loop    jmp loop
`
	labels, err := mem.assemble(src)
	if err != nil {
		t.Fatal(err)
	}
	if labels["loop"] != plainLoop {
		t.Fatalf("loop at $%04X", labels["loop"])
	}
	return mem.prg(), plainLoop, want
}

// TestFLIProgramLayout checks where the displayer puts the picture.
func TestFLIProgramLayout(t *testing.T) {
	for _, tc := range fliCases() {
		prg, labels, err := fliProgram(tc.m, 0)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if prg[0] != 0x01 || prg[1] != 0x08 {
			t.Fatalf("%s: load address %02x%02x", tc.name, prg[1], prg[0])
		}
		mem := func(a int) []byte { return prg[2+a-Load:] }
		scr, bmp := tc.m.Bytes(gfx.PartScreen), tc.m.Bytes(gfx.PartData)
		for f := 0; f < tc.m.Frames(); f++ {
			base := []int{fliBank0, fliStage1}[f]
			for s := 0; s < 8; s++ {
				got := mem(base + s*0x400)[:1000]
				want := scr[(f*8+s)*1000 : (f*8+s+1)*1000]
				from := 0
				if s == 0 && !tc.m.Mode().Multi() {
					from = gfx.FLIBugCols
					if !bytes.Equal(got[:from], []byte{0xFF, 0xFF, 0xFF}) {
						t.Errorf("%s: screen 0 bug cells %x", tc.name, got[:from])
					}
				}
				if !bytes.Equal(got[from:], want[from:]) {
					t.Errorf("%s: frame %d screen %d differs", tc.name, f, s)
				}
			}
			got := mem(base + 0x2000)[:8000]
			for i := range got {
				w := bmp[f*8000+i]
				if i/8%40 < gfx.FLIBugCols {
					w = 0
				}
				if got[i] != w {
					t.Fatalf("%s: frame %d bitmap byte %d is %02x, want %02x", tc.name, f, i, got[i], w)
				}
			}
		}
		if tc.m.Mode().Multi() && !bytes.Equal(mem(fliColourAt)[:1000], tc.m.Bytes(gfx.PartColour)) {
			t.Errorf("%s: colour RAM differs", tc.name)
		}
		if labels["codeend"] > fliColourAt {
			t.Errorf("%s: code reaches $%04X", tc.name, labels["codeend"])
		}
	}
}

// cycles is the time of the instructions the timed code uses.
var cycles = map[string]int{
	"lda #": 2, "lda zp": 3, "lda abs": 4, "lda zp,x": 4, "eor #": 2, "and #": 2,
	"ora zp,x": 4, "sta zp": 3, "sta abs": 4, "tax": 2, "nop": 2, "bit zp": 3, "inc zp": 5,
}

// timedCode returns the instructions of src from label from up to label to,
// with the cycle each one ends in, counted from the start of from.
type timed struct {
	text string
	end  int
}

func timedCode(t *testing.T, src, from, to string) []timed {
	t.Helper()
	var out []timed
	in, cyc := false, 0
	for _, line := range strings.Split(src, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if !strings.HasPrefix(line, " ") {
			if f[0] == from {
				in = true
			} else if f[0] == to {
				return out
			}
			f = f[1:]
		}
		if !in || len(f) == 0 {
			continue
		}
		op := f[0]
		var mode string
		if len(f) > 1 {
			a := f[1]
			switch {
			case strings.HasPrefix(a, "#"):
				mode = "#"
			case strings.HasSuffix(a, ",x"):
				mode = "zp,x"
			case a == "frame" || a == "dummy" || a == "$ea":
				mode = "zp"
			default:
				mode = "abs"
			}
		}
		key := strings.TrimSpace(op + " " + mode)
		c, ok := cycles[key]
		if !ok {
			t.Fatalf("no timing for %q", line)
		}
		cyc += c
		out = append(out, timed{strings.Join(f, " "), cyc})
	}
	t.Fatalf("no label %s", to)
	return nil
}

// TestFLILineTiming counts the cycles of the generated code: each line up to
// 196 takes 23 cycles from cycle 55, writes $D018 and $D021 in the border
// and $D011 in cycle 14; lines 197-199 only get their background, in cycle
// 3; the interrupt reaches the sync "inc" in fliSyncCycle of line 51.
func TestFLILineTiming(t *testing.T) {
	for _, tc := range fliCases() {
		src := fliSource(tc.m, 0)
		code := timedCode(t, src, "line1", "done")
		if len(code) == 0 {
			t.Fatal("no line code")
		}
		start, k := 0, 1
		for i, in := range code {
			// a write lands in the last cycle of the instruction; the
			// line's code starts in cycle 55
			c := (55 + in.end - start - 1 - 1) % 63
			c++
			switch in.text {
			case "sta $d018":
				if c != 60 {
					t.Errorf("%s line %d: $D018 in cycle %d", tc.name, k, c)
				}
			case "sta $d021":
				if c != 3 {
					t.Errorf("%s line %d: $D021 in cycle %d", tc.name, k, c)
				}
			case "sta $d011":
				if c != 14 || in.end-start != 23 {
					t.Errorf("%s line %d: $D011 in cycle %d after %d cycles", tc.name, k, c, in.end-start)
				}
				start = in.end
				k++
			}
			_ = i
		}
		if k != gfx.FLILastBadLine+1 {
			t.Errorf("%s: %d FLI lines", tc.name, k-1)
		}
		bgs := strings.Count(strings.SplitN(src, "line1", 2)[1], "sta $d021")
		if tc.m.HasLineBackgrounds() != (bgs == 199) || (!tc.m.HasLineBackgrounds() && bgs != 0) {
			t.Errorf("%s: %d background writes", tc.name, bgs)
		}
		lead := timedCode(t, src, "irq", "line1")
		n := len(lead)
		if lead[n-1].text != "inc dummy" {
			t.Fatalf("%s: the lead ends with %s", tc.name, lead[n-1].text)
		}
		startInc := fliIRQEntry + lead[n-2].end - (fliFirstLine-fliIRQLine)*63
		if startInc != fliSyncCycle {
			t.Errorf("%s: the sync inc starts in cycle %d of line 51", tc.name, startInc)
		}
	}
}

func TestEmitDelay(t *testing.T) {
	for n := 0; n < 300; n++ {
		if n == 1 {
			continue
		}
		var sb strings.Builder
		emitDelay(&sb, n)
		got := 0
		for _, l := range strings.Split(strings.TrimSpace(sb.String()), "\n") {
			switch strings.TrimSpace(l) {
			case "nop":
				got += 2
			case "bit $ea":
				got += 3
			case "":
			default:
				t.Fatalf("delay %d: %q", n, l)
			}
		}
		if got != n {
			t.Errorf("delay %d takes %d", n, got)
		}
	}
}
