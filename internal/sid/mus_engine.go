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
		e.mus = append(e.mus, newMUSPlayer(t.mus[i], uint64(e.clockHz), period, func(reg, val byte) {
			d.sync(e.musCycle)
			d.write(reg, val)
			e.musCycle += 6 // the time of an LDA #, STA abs
		}))
	}
	e.musNext = period
	e.idle = 0xFFFF
	e.song = song
	e.frame = 0
	e.base = 0
	e.started = true
	return nil
}

// musFrame runs the jiffies that fall before the end of the frame.
func (e *Engine) musFrame(end uint64) {
	for e.musNext < end {
		for _, p := range e.mus {
			e.musCycle = e.musNext
			p.tick()
		}
		e.musNext += e.mus[0].period
	}
	e.m.cpu.Cycles = end
}
