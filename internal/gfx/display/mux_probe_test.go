package display

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"pagezero/internal/gfx"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The multiplexer probe measures, in a real VICE (x64sc), how many CPU
// cycles the VIC-II leaves on each raster line. A chain of NOPs runs over
// many lines with a checkpoint on every NOP: the checkpoint reports the
// raster line and the cycle in which the CPU tried to fetch the NOP, so a
// gap of more than 2 cycles to the next NOP is a stall (BA low, the CPU
// halted on a read cycle).

// probeSprite is one hardware sprite of the probe.
type probeSprite struct {
	slot int // hardware sprite 0-7
	y    int
	exY  bool
}

// probe is the program: sprites, the raster line the NOP chain starts at,
// and its length.
type probe struct {
	sprites []probeSprite
	start   int // raster line (0-311) the chain starts on
	nops    int
}

// probeProgram builds the .prg and returns the chain's first and last
// address.
func probeProgram(p probe) ([]byte, int, int, error) {
	var sb strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&sb, format+"\n", a...) }
	sb.WriteString(basicStub)
	w("        sei")
	w("        lda #$7f")
	w("        sta $dc0d")
	w("        sta $dd0d")
	w("        lda $dc0d")
	w("        lda $dd0d")
	var en, exY int
	for _, s := range p.sprites {
		en |= 1 << s.slot
		if s.exY {
			exY |= 1 << s.slot
		}
		w("        lda #%d", s.y)
		w("        sta $d%03x", 2*s.slot+1)
	}
	w("        lda #%d", exY)
	w("        sta $d017")
	w("        lda #%d", en)
	w("        sta $d015")
	msb := 0
	if p.start > 255 {
		msb = 0x80
	}
	w("wait    lda $d011")
	w("        and #$80")
	w("        cmp #%d", msb)
	w("        bne wait")
	w("        lda $d012")
	w("        cmp #%d", p.start&255)
	w("        bne wait")
	w("chain")
	for i := 0; i < p.nops; i++ {
		w("        nop")
	}
	w("chainend")
	w("done    jmp done")
	mem := newMemory()
	labels, err := mem.assemble(sb.String())
	if err != nil {
		return nil, 0, 0, err
	}
	return mem.prg(), labels["chain"], labels["chainend"] - 1, nil
}

// sample is where one NOP of the chain was fetched.
type sample struct{ lin, cyc int }

// trace runs the probe and returns the fetch time of each NOP.
func (r *run) trace(lo, hi, n int) []sample {
	r.t.Helper()
	c := r.s.Client()
	cp, err := c.CheckpointSet(r.ctx(), binmon.CheckpointSpec{Start: uint16(lo), End: uint16(hi), Op: binmon.OpExec, Stop: true, Enabled: true})
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = c.CheckpointDelete(r.ctx(), cp.Number) }()
	if err := c.Resume(r.ctx()); err != nil {
		r.t.Fatal(err)
	}
	var out []sample
	deadline := time.After(120 * time.Second)
	for len(out) < n {
		select {
		case m := <-c.Events():
			ev, err := binmon.DecodeEvent(m)
			if err != nil {
				r.t.Fatal(err)
			}
			st, ok := ev.(binmon.Stopped)
			if !ok || int(st.PC) < lo || int(st.PC) > hi {
				continue
			}
			vals, err := c.Registers(r.ctx(), binmon.MemMain)
			if err != nil {
				r.t.Fatal(err)
			}
			var s sample
			for _, v := range vals {
				switch v.ID {
				case r.ids["LIN"]:
					s.lin = int(v.Value)
				case r.ids["CYC"]:
					s.cyc = int(v.Value)
				}
			}
			out = append(out, s)
			if err := c.Resume(r.ctx()); err != nil {
				r.t.Fatal(err)
			}
		case <-deadline:
			r.t.Fatalf("the chain stopped %d times of %d", len(out), n)
		}
	}
	return out
}

func probeConfig(cfg vice.Config, sys gfx.MuxSystem) vice.Config {
	if sys == gfx.MuxNTSC {
		cfg.Video = vice.NTSC
	}
	return cfg
}

func runProbe(t *testing.T, cfg vice.Config, sys gfx.MuxSystem, p probe) []sample {
	t.Helper()
	prg, lo, hi, err := probeProgram(p)
	if err != nil {
		t.Fatal(err)
	}
	r := startPRG(t, probeConfig(cfg, sys), prg)
	return r.trace(lo, hi, p.nops)
}

// heldRun is a stall with its start time counted in cycles from the start of
// the frame the trace began in (not wrapped), and its elapsed time: the 2
// cycles of the NOP it stopped plus the cycles it held the CPU.
type heldRun struct{ at, held int }

// heldRuns lists the stalls of a trace and gives the time of its first
// and last NOP.
func heldRuns(tr []sample, sys gfx.MuxSystem) (list []heldRun, first, last int) {
	lc, frame := sys.Cycles(), sys.Cycles()*sys.Lines()
	u := tr[0].lin*lc + tr[0].cyc
	first = u
	for i := 0; i+1 < len(tr); i++ {
		d := (tr[i+1].lin-tr[i].lin)*lc + tr[i+1].cyc - tr[i].cyc
		d = (d%frame + frame) % frame
		if d != 2 {
			list = append(list, heldRun{u, d - 2})
		}
		u += d
	}
	return list, first, u
}

// TestRealMux measures the cycles the VIC-II leaves on each raster line
// with sprites at many Y and in many hardware sprites, on bad lines and
// others, at the edges of a sprite and at the wrap of Y, and checks that
// gfx.MultiplexAnalyse gives exactly what VICE does.
func TestRealMux(t *testing.T) {
	cfg := realConfig(t)
	stagger := func() []probeSprite {
		var sp []probeSprite
		for k := 0; k < 8; k++ {
			sp = append(sp, probeSprite{k, 50 + 3*k, k%3 == 1})
		}
		return sp
	}
	all8 := func(y int) []probeSprite {
		var sp []probeSprite
		for k := 0; k < 8; k++ {
			sp = append(sp, probeSprite{k, y, false})
		}
		return sp
	}
	for _, tc := range []struct {
		name    string
		sys     gfx.MuxSystem
		sprites []probeSprite
		start   int
		lines   int
	}{
		{"pal-none", gfx.MuxPAL, nil, 44, 20},
		{"pal-stagger", gfx.MuxPAL, stagger(), 46, 60},
		{"pal-all8", gfx.MuxPAL, all8(100), 96, 30},
		{"pal-gaps", gfx.MuxPAL, []probeSprite{{1, 120, false}, {4, 120, false}, {6, 120, false}, {7, 125, true}}, 112, 60},
		{"pal-y-low", gfx.MuxPAL, []probeSprite{{3, 10, false}}, 4, 30},
		{"pal-y-low-again", gfx.MuxPAL, []probeSprite{{3, 10, false}}, 262, 30},
		{"pal-y0", gfx.MuxPAL, []probeSprite{{2, 0, true}}, 305, 60},
		{"pal-y255", gfx.MuxPAL, []probeSprite{{0, 255, true}}, 250, 55},
		{"ntsc-stagger", gfx.MuxNTSC, stagger(), 46, 60},
		{"ntsc-all8", gfx.MuxNTSC, all8(100), 96, 30},
		{"ntsc-frame-wrap", gfx.MuxNTSC, []probeSprite{{1, 250, false}, {5, 3, true}}, 250, 70},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lc := tc.sys.Cycles()
			p := probe{sprites: tc.sprites, start: tc.start, nops: tc.lines * lc / 2}
			tr := runProbe(t, cfg, tc.sys, p)
			var mux []gfx.MuxSprite
			for _, s := range tc.sprites {
				mux = append(mux, gfx.MuxSprite{Y: s.y, ExpandY: s.exY, Slot: s.slot + 1})
			}
			res, err := gfx.MultiplexAnalyse(mux, gfx.MuxOptions{System: tc.sys, YScroll: 3})
			if err != nil {
				t.Fatal(err)
			}
			list, first, last := heldRuns(tr, tc.sys)
			lines := tc.sys.Lines()
			// The cycles of line window w (counted in lines from the start
			// of the frame the trace began in) are the cycles from cut(w) to
			// cut(w+1). A cut is clean when no stall spans it: a stall that
			// does cannot be shared between the two windows by measuring
			// (the CPU runs a cycle in it, and the NOP is 2 cycles long).
			// Between two clean cuts the stalled cycles are measured exactly.
			cut := func(w int) int { return w*lc + gfx.WindowCycle }
			clean := func(w int) bool {
				if cut(w) < first || cut(w) > last-8 {
					return false
				}
				for _, st := range list {
					if st.at < cut(w) && cut(w) < st.at+2+st.held {
						return false
					}
				}
				return true
			}
			compared, withSprites := 0, 0
			prev := -1
			for w := 0; cut(w) <= last; w++ {
				if !clean(w) {
					continue
				}
				if prev >= 0 {
					held, model := 0, 0
					for _, st := range list {
						if st.at >= cut(prev) && st.at < cut(w) {
							held += st.held
						}
					}
					for k := prev; k < w; k++ {
						l := res.Lines[k%lines]
						model += lc - l.Left
						if l.DMA > 0 {
							withSprites++
						}
					}
					compared += w - prev
					if held != model {
						t.Errorf("lines %d-%d: VICE holds the CPU %d cycles, the analysis %d", prev%lines, (w-1)%lines, held, model)
					}
				}
				prev = w
			}
			t.Logf("%d line windows compared, %d with sprite fetches", compared, withSprites)
			if compared < tc.lines-3 {
				t.Errorf("only %d windows covered", compared)
			}
			if len(tc.sprites) > 0 && withSprites < 3 {
				t.Errorf("the probe saw only %d lines with sprites", withSprites)
			}
		})
	}
}
