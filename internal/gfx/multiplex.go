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

// Cycle costs. A sprite shown on a line has the VIC-II read its 3 bytes
// with 2 cycles taken from the CPU; a bad line takes 40 (the character
// pointer fetches). The 3 cycles before a DMA in which a CPU read stops, and
// the sprite pointer fetch (which is a VIC-II half cycle), are not counted.
// A sprite is charged to the lines it is shown on, although the VIC-II
// fetches its data a little before the line starts.
const (
	SpriteDMACycles = 2
	BadLineCycles   = 40
)

// MuxSprite is one virtual sprite: Y is its Y register (0-255) at the time
// it is shown; ExpandY doubles its height to 42 lines.
type MuxSprite struct {
	Y       int
	ExpandY bool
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

// MuxLine is one raster line.
type MuxLine struct {
	Sprites int  // sprites shown, as many as were asked for (may be above 8)
	DMA     int  // CPU cycles the sprite DMA takes: at most 8 sprites are shown
	Left    int  // CPU cycles left on the line (0 when the DMA takes them all)
	BadLine bool // a bad line, taking BadLineCycles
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

// MultiplexAnalyse counts the sprites on each raster line of a frame.
//
// A sprite with Y shown from line Y+1 for 21 lines (42 expanded); the VIC-II
// compares Y with the low 8 bits of the raster line, so on a line beyond 255
// (PAL: 256-311, NTSC: 256-262) a sprite with Y 0-55 (0-6) starts again, and
// a sprite that runs over the last line continues on the first lines of the
// next frame. A line shows each sprite at most once, however it got there.
func MultiplexAnalyse(sprites []MuxSprite, opt MuxOptions) (*MuxResult, error) {
	if len(sprites) > MaxMuxSprites {
		return nil, errors.New("gfx: too many sprites to analyse")
	}
	if opt.YScroll < 0 || opt.YScroll > 7 || opt.System > MuxNTSC {
		return nil, ErrRange
	}
	n, cycles := opt.System.Lines(), opt.System.Cycles()
	count := make([]int, n)
	stamp := make([]int, n) // the last sprite (1-based) counted on a line
	for i, s := range sprites {
		if s.Y < 0 || s.Y > MaxSpriteY {
			return nil, ErrRange
		}
		h := SpriteH
		if s.ExpandY {
			h *= 2
		}
		for start := s.Y; start < n; start += 256 {
			for k := 1; k <= h; k++ {
				r := (start + k) % n
				if stamp[r] != i+1 {
					stamp[r] = i + 1
					count[r]++
				}
			}
		}
	}
	res := &MuxResult{System: opt.System, Lines: make([]MuxLine, n)}
	res.MinLeft = cycles
	run := -1
	for r, c := range count {
		l := MuxLine{Sprites: c, DMA: SpriteDMACycles * min(c, HWSprites)}
		l.BadLine = !opt.NoBadLines && r >= firstBadLine && r <= lastBadLine && r&7 == opt.YScroll
		l.Left = cycles - l.DMA
		if l.BadLine {
			l.Left -= BadLineCycles
		}
		l.Left = max(l.Left, 0)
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

// MuxSprites turns placements of a sprite set into the sprites of the
// analysis (any number, unlike the 8 of a displayer): the Y of each and the
// Y expansion of its sprite in the set.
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
