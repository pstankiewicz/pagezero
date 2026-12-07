package sid

import "fmt"

// Jiffy periods: the KERNAL's CIA 1 timer A setting for 60 Hz, plus one.
const (
	musJiffyPAL  = 0x4025 + 1
	musJiffyNTSC = 0x4295 + 1
)

// startMUS sets up the players of a MUS tune. The chips are already reset.
func (e *Engine) startMUS(song int) error {
	t, m := e.tune, e.m
	if len(t.mus) == 0 {
		return fmt.Errorf("sid: the MUS tune has no voice data")
	}
	period := uint64(musJiffyPAL)
	if e.timing.Name == "NTSC" {
		period = musJiffyNTSC
	}
	e.mus = e.mus[:0]
	for i := range t.mus {
		if i >= len(m.sids) {
			break
		}
		d := m.sids[i]
		p := newMUSPlayer(t.mus[i], uint64(e.clockHz), period, func(reg, val byte) {
			d.sync(e.musCycle)
			d.write(reg, val)
			e.musCycle += 6 // the time of an LDA #, STA abs
		})
		p.read = func(reg byte) byte { // OSC3 and ENV3
			d.sync(e.musCycle)
			return d.chip.Peek(reg)
		}
		p.next = period
		e.mus = append(e.mus, p)
	}
	e.idle = 0xFFFF
	e.song = song
	e.frame = 0
	e.base = 0
	e.started = true
	return nil
}

// musFrame runs the jiffies that fall before the end of the frame.
func (e *Engine) musFrame(end uint64) {
	for {
		// The player whose jiffy comes first (each has its own clock: a JIF
		// command changes it).
		var first *musPlayer
		for _, p := range e.mus {
			if p.next < end && (first == nil || p.next < first.next) {
				first = p
			}
		}
		if first == nil {
			break
		}
		e.musCycle = first.next
		first.tick()
		first.next += first.period
	}
	e.m.cpu.Cycles = end
}

// MUSStatus is what a MUS tune leaves for the program that plays it: the
// values of the commands that make no sound.
type MUSStatus struct {
	// Flag and Aux are the last FLG and AUX values.
	Flag, Aux byte
	// Utility is the utility jiffy of all voices (UTL), UtilityVoice those of
	// the voices (UTV); they count down to 0 each jiffy.
	Utility      int
	UtilityVoice [3]int
	// Measure is the measure number of each voice (MS#).
	Measure [3]int
	// Halted tells which voices have reached their HLT.
	Halted [3]bool
}

// MUSStatus returns the status of the player of SID chip sid, false if the
// tune is not a MUS tune or has no such chip.
func (e *Engine) MUSStatus(sid int) (MUSStatus, bool) {
	if sid < 0 || sid >= len(e.mus) {
		return MUSStatus{}, false
	}
	p := e.mus[sid]
	s := MUSStatus{Flag: p.flag, Aux: p.aux, Utility: p.util}
	for i := range p.v {
		s.UtilityVoice[i] = p.v[i].utility
		s.Measure[i] = p.v[i].measure
		s.Halted[i] = p.v[i].halted
	}
	return s, true
}
