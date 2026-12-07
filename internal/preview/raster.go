package preview

import "pagezero/internal/machine"

// BadlineMode says how the VIC-II treats the raster lines the code runs on.
type BadlineMode uint8

const (
	// BadlinesOff: the code runs outside the display window (border, vertical
	// blank, or the screen is off with DEN clear): every line gives the CPU
	// all of its cycles.
	BadlinesOff BadlineMode = iota
	// BadlinesDisplay: the code runs inside the 200 line display window, in
	// which one line in 8 is a badline.
	BadlinesDisplay
)

// maxIterations keeps the arithmetic far from overflow.
const maxIterations = 1 << 24

// Budget is the raster time of a selection run a number of times.
//
// The model: the selection costs MinCycles to MaxCycles per run (see Sum).
// A raster line gives the CPU Timing.CyclesPerLine cycles. Inside the
// display window every Timing.BadlineEvery-th line is a badline that
// takes Timing.BadlineCycles of them away, so on average a line gives
// Timing.BadlineFreeCycles. The lines are the total cycles divided by that,
// not rounded. The phase of the code against the badlines, sprite DMA and
// interrupts are not modelled: the figure is an estimate to plan with, not
// a measurement. All machine numbers come from machine.Timing.
type Budget struct {
	Iterations           int
	MinCycles, MaxCycles uint64 // total over all iterations
	// CyclesPerLine is what one line gives the CPU in the chosen mode.
	CyclesPerLine float64
	MinLines      float64
	MaxLines      float64
	// MaxFrameShare is MaxLines as a share of the frame's lines (1 = all).
	MaxFrameShare float64
	Timing        string // "PAL" or "NTSC"
	Mode          BadlineMode
}

// RasterBudget computes the budget of a selection run iterations times on
// the given video timing. iterations below 1 count as 1.
func RasterBudget(s Sum, iterations int, t machine.Timing, mode BadlineMode) Budget {
	iterations = min(max(iterations, 1), maxIterations)
	b := Budget{
		Iterations: iterations,
		MinCycles:  uint64(max(s.MinCycles, 0)) * uint64(iterations),
		MaxCycles:  uint64(max(s.MaxCycles, 0)) * uint64(iterations),
		Timing:     t.Name,
		Mode:       mode,
	}
	b.CyclesPerLine = float64(t.CyclesPerLine)
	if mode == BadlinesDisplay {
		b.CyclesPerLine = t.BadlineFreeCycles()
	}
	if b.CyclesPerLine <= 0 {
		b.CyclesPerLine = 1
	}
	b.MinLines = float64(b.MinCycles) / b.CyclesPerLine
	b.MaxLines = float64(b.MaxCycles) / b.CyclesPerLine
	if t.Lines > 0 {
		b.MaxFrameShare = b.MaxLines / float64(t.Lines)
	}
	return b
}
