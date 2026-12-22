package ui

import (
	"fmt"
	"image"
	"strings"

	"pagezero/internal/c64/io"
	"pagezero/internal/ide"
	"pagezero/internal/music"
	"pagezero/internal/ui/icons"
)

// The SID tab of the debug dock: the registers of every SID chip of the
// project's tunes at a stop, decoded as the I/O tab decodes them, and the
// time the music player takes in raster lines. Nothing is read unless the tab
// is shown.

// sidRowsPerChip is the rows one chip takes: its header, three voices, the
// filter line.
const sidRowsPerChip = 5

// playEntry is the play routine of the first tune that has one.
func (s *state) playEntry() (uint16, bool) {
	p := s.ws.Project
	if p == nil {
		return 0, false
	}
	for i, e := range p.Music {
		if i >= maxDeclaredTunes {
			break
		}
		if abs, err := p.Resolve(e.File); err == nil {
			if in, err := music.Read(abs); err == nil {
				if a, ok := in.PlayEntry(); ok {
					return a, true
				}
			}
		}
	}
	return 0, false
}

func (s *state) layoutSIDTab(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	clock := io.ClockPAL
	if s.dbgStatus.Timing.Name == "NTSC" {
		clock = io.ClockNTSC
	}
	total := len(snap.SID)*sidRowsPerChip + 2
	top := min(d.top[tabSID], max(total-d.rows(), 0))
	d.top[tabSID] = top
	n := 0
	draw := func(f func(row int)) {
		if n >= top && n < top+d.rows() {
			f(n - top)
		}
		n++
	}
	for _, c := range snap.SID {
		c := c
		draw(func(row int) {
			pp.text(0, row*d.rowH, 12*d.cw, s.tr.TF("sid_chip", map[string]any{"Addr": fmt.Sprintf("%04X", c.Addr)}), tok().Accent)
			if c.Addr != 0xD400 {
				pp.text(14*d.cw, row*d.rowH, r.Dx()-14*d.cw, s.tr.T("sid_chip_note"), tok().TextSecondary)
			}
		})
		for v := range c.Voices {
			v := v
			vc := c.Voices[v]
			draw(func(row int) {
				col := tok().Text
				if c.Changed[v*7] || c.Changed[v*7+1] || c.Changed[v*7+4] {
					col = tok().Accent
				}
				gate := "-"
				if vc.Gate {
					gate = "G"
				}
				line := fmt.Sprintf("V%d  $%04X %7.1fHz  PW %5.1f%%  %-17s %s  AD $%X%X SR $%X%X",
					v+1, vc.Freq, vc.Hz(clock), vc.PulseDuty(), vc.Waveform, gate, vc.Attack, vc.Decay, vc.Sustain, vc.Release)
				if vc.Sync || vc.Ring || vc.Test {
					var f []string
					if vc.Sync {
						f = append(f, "SYNC")
					}
					if vc.Ring {
						f = append(f, "RING")
					}
					if vc.Test {
						f = append(f, "TEST")
					}
					line += "  " + strings.Join(f, "+")
				}
				pp.text(0, row*d.rowH, r.Dx(), line, col)
			})
		}
		draw(func(row int) {
			f := c.Filter
			var modes []string
			for _, m := range []struct {
				on bool
				n  string
			}{{f.LowPass, "LP"}, {f.BandPass, "BP"}, {f.HighPass, "HP"}} {
				if m.on {
					modes = append(modes, m.n)
				}
			}
			if f.Voice3Off {
				modes = append(modes, "3OFF")
			}
			var routed []string
			for i, on := range f.Voice {
				if on {
					routed = append(routed, fmt.Sprintf("V%d", i+1))
				}
			}
			if f.External {
				routed = append(routed, "EXT")
			}
			pp.text(0, row*d.rowH, r.Dx(), s.tr.TF("sid_filter_regs", map[string]any{
				"Cutoff": f.Cutoff, "Res": f.Resonance, "Modes": strings.Join(modes, "+"),
				"Routed": strings.Join(routed, "+"), "Vol": f.Volume,
			}), tok().Text)
		})
	}
	// The player's time.
	draw(func(row int) {})
	draw(func(row int) {
		play, ok := s.playEntry()
		if !ok {
			pp.text(0, row*d.rowH, r.Dx(), s.tr.T("sid_no_play"), tok().TextSecondary)
			return
		}
		ds := s.dbgStatus
		m := ds.Measure
		text := s.tr.TF("sid_player_measure", map[string]any{"Addr": fmt.Sprintf("%04X", play)})
		tw := (len([]rune(text)) + 1) * d.cw
		pp.text(0, row*d.rowH, tw, text, tok().Text)
		// The measure action is a real button, not text that happens to click.
		mb := dockBtn{label: s.tr.T("dbg_btn_measure"), icon: icons.Gauge, enabled: true, tip: s.tr.T("sid_player_measure_tip"),
			act: func() { s.startMeasure(ide.MeasureTarget{Name: "play", Entry: play}) }}
		br := s.drawDockBtn(pp, image.Pt(tw, row*d.rowH), mb)
		w := br.Max.X + 2*d.cw
		if m.Target.Entry == play && m.Done && m.Err == "" && len(m.Result.Samples) > 0 && !m.Cancelled {
			c := m.Avg(ds.Timing)
			pp.text(w, row*d.rowH, 60*d.cw, s.tr.TF("sid_player_cost", costData(c)), tok().Accent)
		} else if m.Running && m.Target.Entry == play {
			pp.text(w, row*d.rowH, 60*d.cw, s.tr.T("sid_player_running"), tok().TextSecondary)
		}
	})
}
