package sid

import "fmt"

// Stereo output.
//
// A tune can have up to three SID chips. With a stereo engine
// (Config.Channels = 2) each chip is placed on the left, the centre or the
// right; the frames RunFrame returns are interleaved left and right samples.
// A mono engine, and a stereo one with fold-down on, mix all chips into one
// signal that goes to both channels.
//
// The default placement is the one the file asks for. A version 5 SID file
// has a panning layout and mode in its header (see PanLayout); for the older
// versions it is the "standard" layout of the SID file format document: one
// chip is in the centre; with several chips they alternate left and right,
// starting with the left (two chips: left and right; three: left, right,
// left). A chip in the centre is played on both channels at full level when
// every chip is in the centre (so a one-chip tune is as loud as in mono), and
// 3 dB down on each channel when the others are panned (constant power, so it
// does not stand out). Chips are added with saturation, as in mono.

// Pan is where a SID chip is heard.
type Pan uint8

// Pan values. PanDefault is the placement described above.
const (
	PanDefault Pan = iota
	PanLeft
	PanCentre
	PanRight
)

func (p Pan) String() string {
	switch p {
	case PanLeft:
		return "left"
	case PanCentre:
		return "centre"
	case PanRight:
		return "right"
	}
	return "default"
}

// gains in Q15.
const (
	gainUnity   = 1 << 15
	gainCentre  = 23170 // 1/sqrt(2)
	gainShiftQ  = 15
	maxChannels = 2
)

// SetPan places a chip (0..2). PanDefault goes back to the default for the
// number of chips of the tune. It takes effect with the next frame.
func (e *Engine) SetPan(sid int, p Pan) error {
	if sid < 0 || sid >= MaxSIDs {
		return fmt.Errorf("sid: no chip %d", sid)
	}
	if p > PanRight {
		return fmt.Errorf("sid: unknown pan %d", p)
	}
	e.pan[sid] = p
	return nil
}

// PanOf returns where chip sid is heard now, the default resolved.
func (e *Engine) PanOf(sid int) Pan {
	if sid < 0 || sid >= MaxSIDs {
		return PanCentre
	}
	if e.pan[sid] != PanDefault {
		return e.pan[sid]
	}
	// The default is the layout of the header: the standard one, or the
	// panning of a version 5 file.
	if pans := e.tune.Pans(); sid < len(pans) && len(pans) == len(e.m.sids) {
		return pans[sid]
	}
	return PanCentre
}

// SetFoldDown turns the mono fold-down of a stereo engine on or off: with it
// on, every chip goes to both channels at full level, as in a mono engine.
func (e *Engine) SetFoldDown(on bool) { e.foldDown = on }

// FoldDown reports the setting of SetFoldDown.
func (e *Engine) FoldDown() bool { return e.foldDown }

// Channels is the number of channels RunFrame returns: 1 or 2.
func (e *Engine) Channels() int { return e.channels }

// gainsFor returns the left and right gain of every chip.
func (e *Engine) gainsFor() (gl, gr [MaxSIDs]int32) {
	n := len(e.m.sids)
	if e.foldDown {
		for i := 0; i < n; i++ {
			gl[i], gr[i] = gainUnity, gainUnity
		}
		return
	}
	allCentre := true
	for i := 0; i < n; i++ {
		if e.PanOf(i) != PanCentre {
			allCentre = false
		}
	}
	for i := 0; i < n; i++ {
		switch e.PanOf(i) {
		case PanLeft:
			gl[i] = gainUnity
		case PanRight:
			gr[i] = gainUnity
		default:
			c := int32(gainCentre)
			if allCentre {
				c = gainUnity
			}
			gl[i], gr[i] = c, c
		}
	}
	return
}

func sat16(s int32) int16 {
	if s > 32767 {
		return 32767
	}
	if s < -32768 {
		return -32768
	}
	return int16(s)
}

// drainStereo mixes the chips' samples into interleaved left and right
// samples.
func (e *Engine) drainStereo(n int) []int16 {
	sids := e.m.sids
	gl, gr := e.gainsFor()
	e.mix = e.mix[:0]
	for k := 0; k < n; k++ {
		var l, r int32
		for i, d := range sids {
			s := int32(d.out[k])
			if gl[i] != 0 {
				l += s * gl[i] >> gainShiftQ
			}
			if gr[i] != 0 {
				r += s * gr[i] >> gainShiftQ
			}
		}
		e.mix = append(e.mix, sat16(l), sat16(r))
	}
	return e.mix
}
