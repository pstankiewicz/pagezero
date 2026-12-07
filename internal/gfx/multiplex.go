package gfx

import "errors"

// Sprite multiplexer analysis: how many sprites a raster line shows, where
// more than the 8 the VIC-II has are wanted, and how many CPU cycles the
// sprite DMA leaves on each line. The sprites here are the virtual sprites
// of a multiplexer: any number, each at its own Y.

// MaxMuxSprites caps the number of sprites analysed.
const MaxMuxSprites = 4096

// MuxSystem is the video standard: its line length and number of lines.
type MuxSystem uint8

// The video standards.
const (
	MuxPAL  MuxSystem = iota // 63 cycles a line, 312 lines (6569)
	MuxNTSC                  // 65 cycles a line, 263 lines (6567R8)
)

// Lines is the number of raster lines of a frame.
func (m MuxSystem) Lines() int {
	if m == MuxNTSC {
		return 263
	}
	return 312
}

// Cycles is the number of CPU cycles of a raster line.
func (m MuxSystem) Cycles() int {
	if m == MuxNTSC {
		return 65
	}
	return 63
}

func (m MuxSystem) String() string {
	if m == MuxNTSC {
		return "NTSC"
	}
	return "PAL"
}

// The cycles the VIC-II holds the CPU, measured with VICE's x64sc (the
// probe in internal/gfx/display/mux_probe_test.go) and not read from a
// document. A stall is a run of cycles with BA low, in which the CPU halts
// on its next read; code that only writes runs a little longer.
//
//   - A bad line stalls BadLineCycles cycles, from cycle 11 (counted from 0)
//     to cycle 53.
//   - A sprite whose data are fetched for the next line stalls
//     SpriteStallCycles cycles: the 2 cycles of the fetch and the 3 cycles
//     BA is low before it. The stall of hardware sprite n starts in cycle
//     54+2n (PAL) or 55+2n (NTSC), counted from 0 from the start of the
//     line before the sprite's first line, so sprites 0-4 stall at the end
//     of the previous line and 5-7 at the start of the line itself. Stalls
//     of neighbouring sprites overlap: a run of k neighbours costs 2k+3
//     cycles, not 5k.
//   - A line without sprites and bad line costs nothing, the sprite
//     pointer fetches included.
//
// The cycles of a line r are counted from cycle WindowCycle of line r to the
// same cycle of line r+1: that includes the bad line stall of line r and
// the fetch of the sprites shown on line r+1, and no stall begins or ends on
// the boundary.
const (
	BadLineCycles     = 43
	SpriteStallCycles = 5
	WindowCycle       = 10
	badLineStart      = 11
)

// spriteStallStart is the cycle the stall of hardware sprite n starts in,
// counted from the start of the line the stall begins in.
func (m MuxSystem) spriteStallStart(n int) int {
	if m == MuxNTSC {
		return 55 + 2*n
	}
	return 54 + 2*n
}

// stallMask returns how many cycles of a line window the CPU is held when
// the sprites in mask (bit n is hardware sprite n) are fetched, and bad is
// whether the line is a bad line.
func (m MuxSystem) stallMask(mask int, bad bool) int {
	var held [128]bool
	if bad {
		for c := badLineStart; c < badLineStart+BadLineCycles; c++ {
			held[c-WindowCycle] = true
		}
	}
	for n := 0; n < HWSprites; n++ {
		if mask&(1<<n) == 0 {
			continue
		}
		for c := m.spriteStallStart(n); c < m.spriteStallStart(n)+SpriteStallCycles; c++ {
			held[c-WindowCycle] = true
		}
	}
	n := 0
	for _, h := range held {
		if h {
			n++
		}
	}
	return n
}

// MuxSprite is one virtual sprite: Y is its Y register (0-255) at the time
// it is shown; ExpandY doubles its height to 42 lines. Slot is the
// hardware sprite that shows it, 1-8, which decides which cycles its fetch
// stalls; 0 leaves it to the analysis, which deals the sprites out to the
// 8 hardware sprites in turn in the order of their Y (as a multiplexer
// does).
type MuxSprite struct {
	Y       int
	ExpandY bool
	Slot    int
}

// MuxOptions are the settings of the analysis.
type MuxOptions struct {
	System MuxSystem
	// YScroll is the vertical scroll ($D011 bits 0-2) that decides which
	// lines are bad lines: those with line & 7 == YScroll.
	YScroll int
	// NoBadLines is set when the display is off or the screen is blanked
	// ($D011 bit 4 clear in line 48): no line is a bad line.
	NoBadLines bool
}

// MuxLine is one raster line. Its CPU cycles are those from cycle
// WindowCycle of the line to the same cycle of the next line (see
// WindowCycle), so the fetch of the sprites of the next line is in them.
type MuxLine struct {
	Sprites int  // sprites shown on this line, as many as were asked for (may be above 8)
	Fetched int  // sprites fetched in the cycles of this line: those shown on the next (at most 8)
	DMA     int  // cycles the CPU is held for that fetch, bad line not included
	Left    int  // CPU cycles left on the line
	BadLine bool // a bad line, holding the CPU for BadLineCycles
}

// MuxRange is the raster lines First-Last (inclusive) of a run of lines.
type MuxRange struct {
	First, Last int
	Max         int // the most sprites on any line of the run
}

// MuxResult is the analysis of a frame.
type MuxResult struct {
	System MuxSystem
	// Lines has one entry for each raster line, 0 to System.Lines()-1.
	Lines []MuxLine
	// Max is the most sprites on any line.
	Max int
	// Over lists the runs of lines with more than 8 sprites.
	Over []MuxRange
	// MinLeft is the fewest CPU cycles left on any line, and MinLeftLine
	// the first line that has it.
	MinLeft, MinLeftLine int
}

// firstBadLine and lastBadLine are the lines a bad line can be on.
const (
	firstBadLine = 0x30
	lastBadLine  = 0xF7
)

// MultiplexAnalyse counts the sprites on each raster line of a frame and
// the CPU cycles the VIC-II leaves on it.
//
// A sprite with Y is shown from line Y+1 for 21 lines (42 expanded), and
// fetched in each of them in the cycles of the line before; the VIC-II
// compares Y with the low 8 bits of the raster line, so on a line beyond
// 255 (PAL: 256-311, NTSC: 256-262) a sprite with Y 0-55 (0-6) starts
// again, and a sprite that runs over the last line goes on at the first
// lines of the next frame. A match of Y while the sprite is still running
// does nothing. The cycle counts are the ones measured in VICE (see the
// constants above).
func MultiplexAnalyse(sprites []MuxSprite, opt MuxOptions) (*MuxResult, error) {
	if len(sprites) > MaxMuxSprites {
		return nil, errors.New("gfx: too many sprites to analyse")
	}
	if opt.YScroll < 0 || opt.YScroll > 7 || opt.System > MuxNTSC {
		return nil, ErrRange
	}
	for _, s := range sprites {
		if s.Y < 0 || s.Y > MaxSpriteY || s.Slot < 0 || s.Slot > HWSprites {
			return nil, ErrRange
		}
	}
	n, cycles := opt.System.Lines(), opt.System.Cycles()
	slot := muxSlots(sprites)
	count := make([]int, n)
	mask := make([]int, n)
	for i, s := range sprites {
		h := SpriteH
		if s.ExpandY {
			h *= 2
		}
		// Two frames, the first to get the sprite running as it is when a
		// frame begins; the lines of the second are the result.
		left := 0
		for k := 0; k < 2*n; k++ {
			r := k % n
			if left == 0 && r&255 == s.Y {
				left = h // DMA starts; while it runs, a match does nothing
			}
			if left > 0 {
				left--
				if k >= n {
					next := (r + 1) % n
					count[next]++
					mask[next] |= 1 << slot[i]
				}
			}
		}
	}
	var stall [2][1 << HWSprites]int // by bad line, by mask: computed when needed
	var have [2][1 << HWSprites]bool
	res := &MuxResult{System: opt.System, Lines: make([]MuxLine, n)}
	res.MinLeft = cycles
	run := -1
	for r, c := range count {
		next := (r + 1) % n
		l := MuxLine{Sprites: c, Fetched: min(count[next], HWSprites)}
		l.BadLine = !opt.NoBadLines && r >= firstBadLine && r <= lastBadLine && r&7 == opt.YScroll
		b := 0
		if l.BadLine {
			b = 1
		}
		if !have[b][mask[next]] {
			stall[b][mask[next]] = opt.System.stallMask(mask[next], l.BadLine)
			have[b][mask[next]] = true
		}
		total := stall[b][mask[next]]
		l.DMA = opt.System.stallMask(mask[next], false)
		l.Left = cycles - total
		res.Lines[r] = l
		res.Max = max(res.Max, c)
		if l.Left < res.MinLeft {
			res.MinLeft, res.MinLeftLine = l.Left, r
		}
		if c > HWSprites {
			if run < 0 {
				res.Over = append(res.Over, MuxRange{First: r})
				run = len(res.Over) - 1
			}
			res.Over[run].Last = r
			res.Over[run].Max = max(res.Over[run].Max, c)
		} else {
			run = -1
		}
	}
	return res, nil
}

// muxSlots returns the hardware sprite (0-7) of each sprite: the Slot it
// has, or for the others a turn in the order of Y, so that they use the 8
// in rotation.
func muxSlots(sprites []MuxSprite) []int {
	slot := make([]int, len(sprites))
	// Counting sort by Y: linear, and stable.
	var at [MaxSpriteY + 2]int
	for _, s := range sprites {
		at[s.Y+1]++
	}
	for y := 1; y < len(at); y++ {
		at[y] += at[y-1]
	}
	for i, s := range sprites {
		rank := at[s.Y]
		at[s.Y]++
		if s.Slot > 0 {
			slot[i] = s.Slot - 1
		} else {
			slot[i] = rank % HWSprites
		}
	}
	return slot
}

// MuxSprites turns placements of a sprite set into the sprites of the
// analysis (any number, unlike the 8 of a displayer): the Y of each and the
// Y expansion of its sprite in the set. Their hardware sprites are left to
// the analysis.
func (s *SpriteSet) MuxSprites(pl []SpritePlacement) ([]MuxSprite, error) {
	if len(pl) > MaxMuxSprites {
		return nil, ErrRange
	}
	out := make([]MuxSprite, len(pl))
	for i, p := range pl {
		sp := s.Sprite(p.Sprite)
		if sp == nil || p.Y < 0 || p.Y > MaxSpriteY {
			return nil, ErrRange
		}
		out[i] = MuxSprite{Y: p.Y, ExpandY: sp.ExpandY()}
	}
	return out, nil
}
