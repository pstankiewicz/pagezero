package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
	"pagezero/internal/sidregs"
)

// The SID keyboard plays the computer keyboard as a piano on a live chip, so a
// sound can be tried: the waveform, the envelope, the pulse width and the
// filter are set on the screen and written to the registers of a silent tune
// running on the engine, and the registers written are shown. The engine and
// the audio start with the first key and are paused again a few seconds after
// the last one; leaving the tab or hiding the panel stops them.

type kbdUI struct {
	_ byte
}

func (s *state) sidKeyboard() *sidplay.Keyboard {
	u := &s.sid
	if u.kbd == nil {
		u.kbd = sidplay.NewKeyboard(s.sidDeps())
	}
	return u.kbd
}

// kbdKey plays or releases the note of a key.
func (s *state) kbdKey(gtx layout.Context, e key.Event) {
	k := s.sidKeyboard()
	// The keyboard and the player share the audio output of nobody: a tune in
	// the player is stopped when the keyboard starts.
	switch e.State {
	case key.Press:
		if !k.Playing() && s.sid.sess != nil && s.sid.sess.State() == sid.Playing {
			s.sid.sess.Stop()
		}
		k.NoteOn(string(e.Name), gtx.Now)
	case key.Release:
		k.NoteOff(string(e.Name), gtx.Now)
	}
}

// kbdSpecialKey handles the non-note keys of the tab: Up and Down shift the
// octave.
func (s *state) kbdSpecialKey(e key.Event) bool {
	k := s.sidKeyboard()
	switch e.Name {
	case key.NameUpArrow:
		k.SetOctave(k.Octave + 1)
	case key.NameDownArrow:
		k.SetOctave(k.Octave - 1)
	default:
		return false
	}
	return true
}

// sidKeysTab draws the keyboard tab.
func (s *state) sidKeysTab(p *sidPainter, area image.Rectangle) {
	u := &s.sid
	k := s.sidKeyboard()
	cw, rh := u.cw, u.rowH

	// The two rows of keys: the upper row is an octave above the lower one.
	held := map[int]bool{}
	for _, m := range k.Held() {
		held[m] = true
	}
	keyW := 4 * cw
	for row, keys := range [][17]string{sidregs.PianoUpper, sidregs.PianoLower} {
		y := (1 + 3*row) * rh
		for i, kn := range keys {
			midi, ok := sidregs.MIDIOf(kn, k.Octave)
			r := image.Rect(i*keyW, y+1, (i+1)*keyW-2, y+2*rh-1)
			black := i%12 == 1 || i%12 == 3 || i%12 == 6 || i%12 == 8 || i%12 == 10
			bg := tok().Chrome
			if black {
				bg = tok().Base
			}
			if ok && held[midi] {
				bg = tok().Selection
			}
			p.fill(r, bg)
			p.frame(r, tok().Selection)
			label := ""
			if ok {
				label = sidregs.MIDIName(midi)
			}
			p.text(r.Min.X+cw/2, y, keyW, kn, tok().Accent)
			p.text(r.Min.X+cw/2, y+rh, keyW, label, tok().TextSecondary)
			if ok {
				kn := kn
				u.ctls = append(u.ctls, sidCtl{id: "pk:" + kn, r: r, act: func() { k.NoteOn(kn, p.gtx.Now) }})
			}
		}
	}

	// Octave, clock and chip.
	y := 7 * rh
	x := 0
	p.text(x, y, 8*cw, s.tr.T("sid_kbd_octave"), tok().TextSecondary)
	x = 8 * cw
	x = p.button("oct-", x, y, "-", false, func() { k.SetOctave(k.Octave - 1) })
	p.text(x, y, 3*cw, fmt.Sprint(k.Octave), tok().Text)
	x += 3 * cw
	x = p.button("oct+", x, y, "+", false, func() { k.SetOctave(k.Octave + 1) })
	x += cw
	x = p.button("kpal", x, y, s.tr.T("sid_clock_pal"), k.PAL(), func() { k.Video = sid.VideoPAL; s.sidErr(k.Restart()) })
	x = p.button("kntsc", x, y, s.tr.T("sid_clock_ntsc"), !k.PAL(), func() { k.Video = sid.VideoNTSC; s.sidErr(k.Restart()) })
	x += cw
	x = p.button("k6581", x, y, "6581", k.Model6581(), func() { k.Model = sid.Force6581; s.sidErr(k.Restart()) })
	p.button("k8580", x, y, "8580", !k.Model6581(), func() { k.Model = sid.Force8580; s.sidErr(k.Restart()) })

	// The waveform.
	in := k.Inst
	set := func(f func(*sidplay.Instrument)) func() {
		return func() { n := k.Inst; f(&n); k.SetInstrument(n) }
	}
	y = 8 * rh
	x = 0
	p.text(x, y, 8*cw, s.tr.T("sid_kbd_wave"), tok().TextSecondary)
	x = 8 * cw
	for _, w := range []struct {
		id, label string
		bit       byte
	}{{"wtri", "TRI", sidregs.CtlTri}, {"wsaw", "SAW", sidregs.CtlSaw}, {"wpul", "PUL", sidregs.CtlPulse}, {"wnoi", "NOI", sidregs.CtlNoise}} {
		bit := w.bit
		x = p.button(w.id, x, y, w.label, in.Wave&bit != 0, set(func(n *sidplay.Instrument) { n.Wave ^= bit }))
	}
	x = p.button("wring", x, y, "RING", in.Ring, set(func(n *sidplay.Instrument) { n.Ring = !n.Ring }))
	p.button("wsync", x, y, "SYNC", in.Sync, set(func(n *sidplay.Instrument) { n.Sync = !n.Sync }))

	// The sliders of the voice at the left, of the filter at the right.
	bw := 33 * cw
	bar := func(id string, col, row int, label string, val, lo, hi int, apply func(*sidplay.Instrument, int)) {
		r := image.Rect(col*cw, row*rh+2, col*cw+bw, (row+1)*rh-1)
		p.bar(id, r, fmt.Sprintf("%s %d", label, val), val, lo, hi, func(v int) {
			n := k.Inst
			apply(&n, v)
			k.SetInstrument(n)
		})
	}
	bar("pw", 0, 9, s.tr.T("sid_kbd_pw"), int(in.PW), 0, 4095, func(n *sidplay.Instrument, v int) { n.PW = uint16(v) })
	bar("att", 0, 10, s.tr.T("sid_kbd_attack"), int(in.Attack), 0, 15, func(n *sidplay.Instrument, v int) { n.Attack = byte(v) })
	bar("dec", 0, 11, s.tr.T("sid_kbd_decay"), int(in.Decay), 0, 15, func(n *sidplay.Instrument, v int) { n.Decay = byte(v) })
	bar("sus", 0, 12, s.tr.T("sid_kbd_sustain"), int(in.Sustain), 0, 15, func(n *sidplay.Instrument, v int) { n.Sustain = byte(v) })
	bar("rel", 0, 13, s.tr.T("sid_kbd_release"), int(in.Release), 0, 15, func(n *sidplay.Instrument, v int) { n.Release = byte(v) })

	fx := 35 * cw
	y = 9 * rh
	x = fx
	x = p.button("filt", x, y, s.tr.T("sid_filter"), in.Filter, set(func(n *sidplay.Instrument) { n.Filter = !n.Filter }))
	for _, m := range []struct {
		id, label string
		bit       byte
	}{{"flp", "LP", sidregs.ModeLP}, {"fbp", "BP", sidregs.ModeBP}, {"fhp", "HP", sidregs.ModeHP}} {
		bit := m.bit
		x = p.button(m.id, x, y, m.label, in.Mode&bit != 0, set(func(n *sidplay.Instrument) { n.Mode ^= bit }))
	}
	bar2 := func(id string, row int, label string, val, lo, hi int, apply func(*sidplay.Instrument, int)) {
		r := image.Rect(fx, row*rh+2, fx+bw-cw, (row+1)*rh-1)
		p.bar(id, r, fmt.Sprintf("%s %d", label, val), val, lo, hi, func(v int) {
			n := k.Inst
			apply(&n, v)
			k.SetInstrument(n)
		})
	}
	bar2("cut", 10, s.tr.T("sid_kbd_cutoff"), int(in.Cutoff), 0, 2047, func(n *sidplay.Instrument, v int) { n.Cutoff = uint16(v) })
	bar2("res", 11, s.tr.T("sid_kbd_resonance"), int(in.Resonance), 0, 15, func(n *sidplay.Instrument, v int) { n.Resonance = byte(v) })
	bar2("vol", 12, s.tr.T("sid_volume"), int(in.Volume), 0, 15, func(n *sidplay.Instrument, v int) { n.Volume = byte(v) })

	// The notes that sound, and the state of the engine.
	var names []string
	for _, m := range k.Held() {
		names = append(names, sidregs.MIDIName(m))
	}
	status := s.tr.T("sid_kbd_off")
	switch {
	case k.Playing():
		status = s.tr.T("sid_kbd_running")
	case k.Active():
		status = s.tr.T("sid_kbd_paused")
	}
	p.text(0, 0, 70*cw, status+"   "+strings.Join(names, " "), tok().Text)
	for i, l := range wrapText(s.tr.T("sid_kbd_help"), 68) {
		if i < 2 {
			p.text(0, (15+i)*rh, 72*cw, l, tok().TextSecondary)
		}
	}

	// The registers: decoded, and what was written last.
	rx := 72 * cw
	if area.Dx()-rx < (sidRegCols+1)*cw {
		return
	}
	snap := k.Snapshot()
	var regs [32]byte
	var osc3, env3 byte
	if len(snap.SIDs) > 0 {
		regs, osc3, env3 = snap.SIDs[0].Regs, snap.SIDs[0].Osc3, snap.SIDs[0].Env3
	}
	model := sid.MOS6581
	if !k.Model6581() {
		model = sid.CSG8580
	}
	s.sidDrawRegs(p, rx, 0, 0, regs, osc3, env3, 0xD400, 0, []sid.Model{model}, k.PAL(), nil)
	p.text(rx, 13*rh, area.Dx()-rx, s.tr.T("sid_kbd_written"), tok().TextSecondary)
	w := k.Writes()
	if len(w) > 12 {
		w = w[len(w)-12:]
	}
	var parts []string
	for _, x := range w {
		parts = append(parts, fmt.Sprintf("$D4%02X=%02X", x.Reg, x.Val))
	}
	for i, l := range wrapText(strings.Join(parts, " "), (area.Dx()-rx)/cw) {
		if i >= 3 {
			break
		}
		p.text(rx, (14+i)*rh, area.Dx()-rx, l, tok().Text)
	}
}

// offsetOp offsets what is drawn next and returns the function that undoes it.
func offsetOp(gtx layout.Context, pt image.Point) func() {
	st := op.Offset(pt).Push(gtx.Ops)
	return st.Pop
}
