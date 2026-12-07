package ide

import (
	"context"
	"errors"
	"sync"

	"pagezero/internal/c64/memgfx"
	"pagezero/internal/debugger"
	"pagezero/internal/heat"
)

// heatSample is how many instructions of history one sample reads.
const heatSample = 8192

// heatState is the memory heat map of a debug session.
type heatState struct {
	mu   sync.Mutex
	m    heat.Map
	gen  uint64 // the stop last sampled
	done bool
}

// GfxRequest says what the memory graphics tab draws.
type GfxRequest struct {
	Opts memgfx.Options
	Addr uint16
	// ScreenAt, when set, reads the 1000-byte screen matrix at ScreenAddr and
	// the colour RAM for bitmap colours.
	ScreenAt   bool
	ScreenAddr uint16
}

// HeatRequest says what the heat map tab shows.
type HeatRequest struct {
	Mode heat.Mode
	// Fade dims the old counts at every sample.
	Fade bool
	// Reset clears the counts before the sample.
	Reset bool
}

// HeatAt returns the counts of an address.
func (d *Debug) HeatAt(addr uint16) heat.Counts {
	d.heat.mu.Lock()
	defer d.heat.mu.Unlock()
	return d.heat.m.At(addr)
}

// HeatReset clears the heat map; the next stop starts counting again.
func (d *Debug) HeatReset() {
	d.heat.mu.Lock()
	d.heat.m.Reset()
	d.heat.mu.Unlock()
	d.bump()
}

// ErrHeatEmpty says the emulator's history is still empty: let the program
// run for a moment and sample again.
var ErrHeatEmpty = errors.New("the CPU history is still empty")

// SampleHeat reads the CPU history and the memory of the stopped program and
// counts the instructions that are new. It returns how many it counted.
func (d *Debug) SampleHeat(ctx context.Context, fade bool) (int, error) {
	hc, err := d.sess.CaptureHistory(ctx, heatSample)
	if err != nil {
		if errors.Is(err, debugger.ErrHistoryEmpty) {
			return 0, ErrHeatEmpty
		}
		return 0, err
	}
	if len(hc.CPU) != len(hc.Entries) {
		return 0, errors.New("the history has no registers")
	}
	mem := make([]byte, 0, 0x10000)
	for _, base := range []uint16{0, 0x8000} {
		mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, base, 0x8000)
		if err != nil {
			return 0, err
		}
		mem = append(mem, mv.Data...)
	}
	items := make([]heat.Item, len(hc.Entries))
	for i, e := range hc.Entries {
		c := hc.CPU[i]
		items[i] = heat.Item{PC: e.PC, Clock: e.Clock, A: c.A, X: c.X, Y: c.Y, SP: c.SP, P: c.P}
	}
	d.heat.mu.Lock()
	defer d.heat.mu.Unlock()
	if fade {
		d.heat.m.Fade(3, 4)
	}
	return d.heat.m.Ingest(items, mem), nil
}

// fetchHeat samples once per stop and draws the map.
func (d *Debug) fetchHeat(ctx context.Context, snap *Snapshot, req HeatRequest) {
	if req.Reset {
		d.heat.mu.Lock()
		d.heat.m.Reset()
		d.heat.done = false
		d.heat.mu.Unlock()
	}
	d.heat.mu.Lock()
	need := !d.heat.done || d.heat.gen != snap.Gen
	d.heat.mu.Unlock()
	if need {
		if _, err := d.SampleHeat(ctx, req.Fade); err != nil {
			snap.fail(WantHeat, err)
		} else {
			d.heat.mu.Lock()
			d.heat.gen, d.heat.done = snap.Gen, true
			d.heat.mu.Unlock()
		}
	}
	d.heat.mu.Lock()
	snap.Heat = d.heat.m.Image(req.Mode)
	snap.HeatTotal = d.heat.m.Total()
	d.heat.mu.Unlock()
}

// fetchGfx reads the bytes at the address and draws them.
func (d *Debug) fetchGfx(ctx context.Context, snap *Snapshot, req GfxRequest) {
	o := req.Opts
	n := min(memgfx.Need(o), 0x10000-int(req.Addr))
	mv, err := d.sess.ReadMemory(ctx, debugger.BankCPU, req.Addr, n)
	if err != nil {
		snap.fail(WantMemGfx, err)
		return
	}
	if req.ScreenAt && (o.Mode == memgfx.Bitmap || o.Mode == memgfx.BitmapMulti) {
		if sm, err := d.sess.ReadMemory(ctx, debugger.BankCPU, req.ScreenAddr, min(1000, 0x10000-int(req.ScreenAddr))); err == nil {
			o.Screen = sm.Data
		}
		if cm, err := d.sess.ReadMemory(ctx, debugger.BankIO, 0xD800, 1000); err == nil {
			o.Color = cm.Data
		}
	}
	snap.Gfx = memgfx.Render(mv.Data, o)
}
