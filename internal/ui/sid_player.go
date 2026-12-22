package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"pagezero/internal/ide"
	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
	"pagezero/internal/sidregs"
	"pagezero/internal/ui/icons"
)

// sidLeftCols is the width of the left column of the player tab (the tune,
// the transport and the options), in characters.
const (
	sidLeftCols = 44
	sidRegCols  = 52
	sidScopeMin = 22
)

// fmtDur is a time as m:ss.
func fmtDur(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	sec := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// fmtDurTenths is a time as m:ss.t.
func fmtDurTenths(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	t := int(d / (100 * time.Millisecond))
	return fmt.Sprintf("%d:%02d.%d", t/600, t/10%60, t%10)
}

func (s *state) sidClockName(pal bool) string {
	if pal {
		return s.tr.T("sid_clock_pal")
	}
	return s.tr.T("sid_clock_ntsc")
}

func modelName(m sid.Model) string {
	if m == sid.CSG8580 {
		return "8580"
	}
	return "6581"
}

// sidModels summarises the models of the chips: "6581", or "6581+8580".
func sidModels(ms []sid.Model) string {
	var parts []string
	for i, m := range ms {
		if i > 0 && m == ms[i-1] && len(parts) == 1 {
			continue
		}
		if len(parts) > 0 && parts[len(parts)-1] == modelName(m) {
			continue
		}
		parts = append(parts, modelName(m))
	}
	return strings.Join(parts, "+")
}

func (s *state) sidSpeedName(t *sid.Tune) string {
	if t.Format == sid.FormatRSID || t.SongSpeed(t.StartSong) == sid.SpeedCIA {
		if t.Format == sid.FormatRSID {
			return s.tr.T("sid_speed_own")
		}
		return s.tr.T("sid_speed_cia")
	}
	return s.tr.T("sid_speed_vbi")
}

// sidCardGeo is where a card of the player sits: its left edge and width.
type sidCardGeo struct{ x0, w int }

// sidPlayerTab draws the player. It lays out the cards by the width: beside
// each other (the tune and its controls at the left, the registers and the
// oscilloscope at the right) when the registers fit in full, else stacked in
// one column. The caller scrolls the body when the cards are taller than it;
// the height they take is kept in u.contentH.
func (s *state) sidPlayerTab(p *sidPainter, area image.Rectangle) {
	u := &s.sid
	sess := u.sess
	cw, rh := u.cw, u.rowH
	u.contentH = 0
	if sess == nil || sess.Tune() == nil {
		p.at(0, 0, 0, s.tr.T("sid_no_tune"), tok().Text)
		p.at(0, 2, 0, s.tr.T("sid_no_tune_help"), tok().TextSecondary)
		x := p.button("hvsc", 0, 4*rh, s.tr.T("sid_tab_hvsc"), false, func() { s.sidSetTab(sidTabHVSC) })
		p.button("keys", x, 4*rh, s.tr.T("sid_tab_keys"), false, func() { s.sidSetTab(sidTabKeys) })
		return
	}
	t := sess.Tune()
	two := area.Dx() >= (sidLeftCols+sidRegCols+2)*cw
	g := sidCardGeo{0, (sidLeftCols - 1) * cw}
	if !two {
		g.w = max(area.Dx()-cw, 20*cw)
	}
	y := s.sidTuneCard(p, g, 0, sess, t)
	y = s.sidPlaybackCard(p, g, y, sess, t)
	n := t.SIDCount()
	u.chip = min(max(u.chip, 0), n-1)
	chip := u.chip
	y = s.sidVoicesCard(p, g, y, sess, t)
	u.contentH = y

	// Registers and scope: at the right, or under the cards.
	models := sess.Models()
	snap := sess.Snapshot()
	var regs [32]byte
	var osc3, env3 byte
	if chip < len(snap.SIDs) {
		regs, osc3, env3 = snap.SIDs[chip].Regs, snap.SIDs[chip].Osc3, snap.SIDs[chip].Env3
	}
	base := uint16(0xD400)
	if chip > 0 && chip-1 < len(t.ExtraSIDs) {
		base = t.ExtraSIDs[chip-1]
	}
	muted := func(v int) bool { return sess.Muted(chip, v) }
	cpad := p.gtx.Dp(sidCardPad)
	u.regLines = s.sidRegLines(u.regLines[:0], regs, osc3, env3, base, chip, models, sess.PAL(), muted)
	if !two {
		// Stacked: the registers, then the scope, each in a card of its own.
		h := p.gtx.Dp(3) + (len(u.regLines)+1)*rh + cpad
		ry := p.card(image.Rect(0, y, g.w, y+h), s.tr.T("sid_sec_registers"))
		s.sidDrawRegs(p, cw, ry, (g.w-2*cw)/cw, regs, osc3, env3, base, chip, models, sess.PAL(), muted)
		y += h + cpad
		sh := p.gtx.Dp(3) + 11*rh + cpad
		sy := p.card(image.Rect(0, y, g.w, y+sh), s.tr.T("sid_sec_scope"))
		s.sidDrawScope(p, image.Rect(cw, sy, g.w-cw, y+sh-cpad), sess, chip)
		u.contentH = y + sh + cpad
		return
	}
	rx := (sidLeftCols + 1) * cw
	rw := area.Dx() - rx - cw
	both := rw >= (sidRegCols+sidScopeMin+1)*cw
	cardH := max(area.Dy(), 17*rh, y)
	u.contentH = cardH
	ry := p.card(image.Rect(rx-cw/2, 0, area.Dx(), cardH), s.tr.T("sid_sec_registers"))
	showRegs, showScope := true, true
	if !both {
		switch u.view {
		case 2:
			showRegs = false
		default:
			showScope = false
		}
		lbl := s.tr.T("sid_view_scope")
		if showScope {
			lbl = s.tr.T("sid_view_regs")
		}
		vx := area.Dx() - (utf8.RuneCountInString(lbl)+3)*cw
		p.button("view", vx, p.gtx.Dp(3), lbl, false, func() {
			if u.view == 2 {
				u.view = 1
			} else {
				u.view = 2
			}
		})
	}
	if showRegs {
		s.sidDrawRegs(p, rx, ry, sidRegCols, regs, osc3, env3, base, chip, models, sess.PAL(), muted)
	}
	if showScope {
		sx := rx
		if both {
			sx = rx + (sidRegCols+1)*cw
		}
		s.sidDrawScope(p, image.Rect(sx, ry, area.Dx()-cw/2, cardH-cpad), sess, chip)
	}
}

// sidTuneCard draws the card with the tune's facts at y and returns the y of
// the next card.
func (s *state) sidTuneCard(p *sidPainter, g sidCardGeo, top int, sess *sidplay.Session, t *sid.Tune) int {
	u := &s.sid
	cw, rh := u.cw, u.rowH
	cpad := p.gtx.Dp(sidCardPad)
	ix, iw := g.x0+cw, g.w-2*cw
	rows := 7
	warn, warnCol := "", tok().TextSecondary
	switch {
	case t.FMOPL:
		warn, warnCol = s.tr.T("sid_warn_fmopl"), tok().Error
	case len(t.Warnings) > 0:
		warn = t.Warnings[0]
		if len(t.WarningMsgs) > 0 {
			warn = sid.MessageText(s.tr, t.WarningMsgs[0])
		}
	}
	if warn != "" {
		rows++
	}
	if t.SIDCount() > 1 {
		rows++
	}
	h := p.gtx.Dp(3) + (rows+1)*rh + cpad
	y := p.card(image.Rect(g.x0, top, g.x0+g.w, top+h), s.tr.T("sid_sec_tune"))
	title := t.Title
	if title == "" {
		title = s.tr.T("sid_unknown")
	}
	p.text(ix, y, iw, title, tok().Accent)
	y += rh
	by := t.Author
	if t.Released != "" {
		by += "  ·  " + t.Released
	}
	p.text(ix, y, iw, by, tok().Text)
	y += rh
	info := s.tr.TF("sid_info_format", map[string]any{
		"Format": t.Format.String(), "Version": t.Version, "Models": sidModels(sess.Models()), "Clock": s.sidClockName(sess.PAL()),
	})
	if t.SIDCount() == 1 {
		info += "  " + s.tr.T("sid_one_sid")
	} else {
		info += "  " + s.tr.TF("sid_n_sids", map[string]any{"N": t.SIDCount()})
	}
	p.text(ix, y, iw, info, tok().Text)
	y += rh
	songs := s.tr.TF("sid_info_songs", map[string]any{"Songs": t.Songs, "Start": t.StartSong, "Speed": s.sidSpeedName(t)})
	var flags []string
	if t.BASIC {
		flags = append(flags, "BASIC")
	}
	if t.MUS {
		flags = append(flags, "MUS")
	}
	if t.PlaySID {
		flags = append(flags, "PlaySID")
	}
	if len(flags) > 0 {
		songs += "  " + strings.Join(flags, " ")
	}
	p.text(ix, y, iw, songs, tok().Text)
	y += rh
	p.text(ix, y, iw, fmt.Sprintf("Load $%04X-$%04X  Init $%04X  Play $%04X", t.LoadAddr, t.EndAddr()-1, t.InitAddr, t.PlayAddr), tok().TextSecondary)
	y += rh
	if warn != "" {
		p.text(ix, y, iw, warn, warnCol)
		y += rh
	}
	if t.SIDCount() > 1 {
		addrs := []string{"$D400"}
		for _, a := range t.ExtraSIDs {
			addrs = append(addrs, fmt.Sprintf("$%04X", a))
		}
		p.text(ix, y, iw, "SID: "+strings.Join(addrs, " "), tok().TextSecondary)
		y += rh
	}
	p.text(ix, y, iw, shortPath(sess.Path(), iw/cw), tok().TextSecondary)
	y += rh
	p.button("addproj", ix, y, s.tr.T("sid_add_to_project"), false, s.sidAddToProject)
	return top + h + cpad
}

// sidPlaybackCard draws the transport (the only one on this tab), the seek
// bar, the loop and the clock and model choices; it returns the y of the next
// card.
func (s *state) sidPlaybackCard(p *sidPainter, g sidCardGeo, top int, sess *sidplay.Session, t *sid.Tune) int {
	u := &s.sid
	cw, rh := u.cw, u.rowH
	cpad := p.gtx.Dp(sidCardPad)
	ix := g.x0 + cw
	right := g.x0 + g.w
	st := sess.State()
	rows := 7
	_, _, lenKnown := sess.Length()
	setHVSC := !lenKnown && s.ctl.HVSCPath() == "" // the length line gets a button
	if setHVSC {
		rows++
	}
	h := p.gtx.Dp(3) + rows*rh + cpad
	y := p.card(image.Rect(g.x0, top, right, top+h), s.tr.T("sid_sec_playback"))
	x := ix
	playIc, playTip := icons.Play, s.tr.T("sid_play")
	if st == sid.Playing {
		playIc, playTip = icons.Pause, s.tr.T("sid_pause")
	}
	x = p.iconBtn("play", x, y, playIc, playTip, ide.CmdSIDPlayPause, st == sid.Playing, s.sidPlayPause)
	x = p.iconBtn("stop", x, y, icons.Square, s.tr.T("sid_stop"), ide.CmdSIDStop, false, s.sidStop)
	x += cw / 2
	x = p.iconBtn("prev", x, y, icons.SkipBack, s.tr.T("sid_prev_song"), "", false, func() { s.sidSong(-1) })
	songTxt := s.tr.TF("sid_song_n", map[string]any{"N": sess.Song(), "Of": t.Songs})
	p.text(x, y, (utf8.RuneCountInString(songTxt)+1)*cw, songTxt, tok().Text)
	x += (utf8.RuneCountInString(songTxt) + 1) * cw
	x = p.iconBtn("next", x, y, icons.SkipForward, s.tr.T("sid_next_song"), "", false, func() { s.sidSong(1) })
	p.button("auto", x+cw, y, s.tr.T("sid_auto_next"), sess.AutoNext, func() { sess.AutoNext = !sess.AutoNext })
	y += rh

	// The seek bar and the length.
	pos := sess.Position()
	length, src, known := sess.Length()
	bar := image.Rect(ix, y+2, right-cw, y+rh-2)
	label := fmtDur(pos) + " / --:--"
	if known {
		label = fmtDur(pos) + " / " + fmtDur(length)
	}
	if st == sid.Stopped {
		pos = 0
		label = "0:00 / --:--"
		if known {
			label = "0:00 / " + fmtDur(length)
		}
	}
	denom := int(length / time.Millisecond)
	if !known {
		denom = 180_000
	}
	p.bar("seek", bar, label, int(pos/time.Millisecond), 0, denom, func(v int) {
		if st != sid.Stopped {
			_ = sess.Seek(time.Duration(v) * time.Millisecond)
		}
	})
	// Left and Right move by 5 s, with Shift by 30 s.
	p.ctlAdjust("seek", func(dir int, big bool) {
		step := 5 * time.Second
		if big {
			step = 30 * time.Second
		}
		if st != sid.Stopped {
			_ = sess.Seek(max(sess.Position()+time.Duration(dir)*step, 0))
		}
	})
	y += rh
	var ls string
	switch {
	case !known:
		ls = s.tr.T("sid_len_none") + ": " + s.tr.T("sid_len_none_hint")
	case src == sidplay.LengthFile:
		ls = s.tr.T("sid_len_file")
	default:
		ls = s.tr.T("sid_len_db")
	}
	p.text(ix, y, g.w-2*cw, ls, tok().TextSecondary)
	y += rh
	// Without a Songlengths database (it comes with the HVSC folder), offer to
	// set the folder: the HVSC tab has the chooser.
	if setHVSC {
		p.button("lenhvsc", ix, y, s.tr.T("sid_len_set_hvsc"), false, func() { s.sidSetTab(sidTabHVSC) })
		y += rh
	}

	// The loop of a fragment.
	from, to, on := sess.LoopPoints()
	p.text(ix, y, 10*cw, s.tr.T("sid_loop_label"), tok().TextSecondary)
	x = ix + 10*cw
	x = p.button("loopA", x, y, s.tr.T("sid_loop_a"), false, func() { s.sidLoopMark(true) })
	x = p.button("loopB", x, y, s.tr.T("sid_loop_b"), false, func() { s.sidLoopMark(false) })
	x = p.iconBtn("loop", x, y, icons.Repeat, s.tr.T("sid_loop"), "", on, func() { s.sidLoopToggle() })
	if to > from {
		p.text(x, y, right-x, fmtDurTenths(from)+" - "+fmtDurTenths(to), tok().Text)
	}
	y += rh

	// PAL, NTSC and the SID model.
	p.text(ix, y, 10*cw, s.tr.T("sid_clock"), tok().TextSecondary)
	setV := func(v sid.VideoStandard) func() { return func() { s.sidErr(sess.SetVideo(v)) } }
	p.seg(ix+10*cw, y, []sidSeg{
		{"vauto", s.tr.T("sid_auto"), sess.Video == sid.VideoAuto, setV(sid.VideoAuto)},
		{"vpal", s.tr.T("sid_clock_pal"), sess.Video == sid.VideoPAL, setV(sid.VideoPAL)},
		{"vntsc", s.tr.T("sid_clock_ntsc"), sess.Video == sid.VideoNTSC, setV(sid.VideoNTSC)},
	})
	y += rh
	p.text(ix, y, 10*cw, s.tr.T("sid_model"), tok().TextSecondary)
	setM := func(m sid.ModelChoice) func() { return func() { s.sidErr(sess.SetModel(m)) } }
	p.seg(ix+10*cw, y, []sidSeg{
		{"mauto", s.tr.T("sid_auto"), sess.Model == sid.ModelAuto, setM(sid.ModelAuto)},
		{"m6581", "6581", sess.Model == sid.Force6581, setM(sid.Force6581)},
		{"m8580", "8580", sess.Model == sid.Force8580, setM(sid.Force8580)},
	})
	return top + h + cpad
}

// sidVoicesCard draws the card of the voices: which chip the registers and the
// scope show, the mutes of its voices and its panning. It returns the y under
// the card.
func (s *state) sidVoicesCard(p *sidPainter, g sidCardGeo, top int, sess *sidplay.Session, t *sid.Tune) int {
	u := &s.sid
	cw, rh := u.cw, u.rowH
	cpad := p.gtx.Dp(sidCardPad)
	right := g.x0 + g.w
	n, chip := t.SIDCount(), u.chip
	h := p.gtx.Dp(3) + 3*rh + cpad
	y := p.card(image.Rect(g.x0, top, right, top+h), s.tr.T("sid_sec_voices"))
	x := g.x0 + cw
	if n > 1 {
		x = p.iconBtn("chipprev", x, y, icons.ChevronLeft, s.tr.T("sid_chip_prev"), "", false, func() { u.chip = (u.chip + n - 1) % n })
		lbl := s.tr.TF("sid_chip_n", map[string]any{"N": chip + 1, "Of": n})
		p.text(x, y, (utf8.RuneCountInString(lbl)+1)*cw, lbl, tok().Text)
		x += (utf8.RuneCountInString(lbl) + 1) * cw
		x = p.iconBtn("chipnext", x, y, icons.ChevronRight, s.tr.T("sid_chip_next"), "", false, func() { u.chip = (u.chip + 1) % n })
	} else {
		lbl := s.tr.TF("sid_chip_n", map[string]any{"N": 1, "Of": 1})
		p.text(x, y, (utf8.RuneCountInString(lbl)+1)*cw, lbl, tok().Text)
		x += (utf8.RuneCountInString(lbl) + 1) * cw
	}
	for v := 0; v < 3; v++ {
		v := v
		x = p.button(fmt.Sprintf("mute%d", v), x, y, fmt.Sprintf("V%d", v+1), !sess.Muted(chip, v), func() {
			sess.SetMute(chip, v, !sess.Muted(chip, v))
		})
	}
	p.text(x, y, right-x, s.tr.T("sid_mute_hint"), tok().TextSecondary)
	y += rh
	p.text(g.x0+cw, y, 10*cw, s.tr.T("sid_pan"), tok().TextSecondary)
	setP := func(pv sid.Pan) func() { return func() { sess.SetPan(chip, pv) } }
	pc := sess.PanChoice(chip)
	x = p.seg(g.x0+11*cw, y, []sidSeg{
		{"panl", s.tr.T("sid_pan_l"), pc == sid.PanLeft, setP(sid.PanLeft)},
		{"panc", s.tr.T("sid_pan_c"), pc == sid.PanCentre, setP(sid.PanCentre)},
		{"panr", s.tr.T("sid_pan_r"), pc == sid.PanRight, setP(sid.PanRight)},
		{"pand", s.tr.T("sid_auto"), pc == sid.PanDefault, setP(sid.PanDefault)},
	})
	p.button("mono", x, y, s.tr.T("sid_mono"), sess.FoldDown, func() { sess.SetFoldDown(!sess.FoldDown) })
	return top + h + cpad
}

// ctlAdjust sets the arrow-key handler of a control collected in this frame.
func (p *sidPainter) ctlAdjust(id string, adj func(dir int, big bool)) {
	if c := p.u.ctlByID(id); c != nil {
		c.adj = adj
	}
}

// shortPath is the last two elements of a path (the folder and the file), cut
// from the left to fit cols characters.
func shortPath(p string, cols int) string {
	p = filepath.ToSlash(p)
	if parts := strings.Split(p, "/"); len(parts) > 2 {
		p = strings.Join(parts[len(parts)-2:], "/")
	}
	if r := []rune(p); len(r) > cols {
		return "…" + string(r[len(r)-cols+1:])
	}
	return p
}

func (s *state) sidErr(err error) {
	if err != nil {
		s.sid.note = s.sidErrorText(err)
	}
}

// sidSong goes to the previous or next song.
func (s *state) sidSong(d int) {
	u := &s.sid
	sess := u.sess
	if sess == nil || sess.Tune() == nil {
		return
	}
	n := sess.Song() + d
	if n < 1 || n > sess.Tune().Songs {
		return
	}
	s.sidErr(sess.Choose(n))
}

// sidLoopMark sets the start (a) or the end of the loop to the position now.
func (s *state) sidLoopMark(a bool) {
	sess := s.sid.sess
	if sess == nil || sess.State() == sid.Stopped {
		return
	}
	from, to, _ := sess.LoopPoints()
	pos := sess.Position()
	if a {
		from = pos
		if to <= from {
			to = from + 10*time.Second
			if l, _, ok := sess.Length(); ok && to > l {
				to = l
			}
		}
	} else {
		to = pos
		if from >= to {
			from = max(to-10*time.Second, 0)
		}
	}
	s.sidErr(sess.SetLoopPoints(from, to))
}

func (s *state) sidLoopToggle() {
	sess := s.sid.sess
	if sess == nil {
		return
	}
	_, _, on := sess.LoopPoints()
	if !on {
		from, to, _ := sess.LoopPoints()
		if to <= from {
			// No fragment chosen: the whole song, when its length is known.
			l, _, ok := sess.Length()
			if !ok {
				l = 60 * time.Second
			}
			s.sidErr(sess.SetLoopPoints(0, l))
		}
	}
	s.sidErr(sess.SetLoop(!on))
}

// ---- registers ----

// sidDrawRegs draws the decoded registers of one chip with the top left at
// (x0, y0), in rows.
// sidRegLine is one line of the register view.
type sidRegLine struct {
	text string
	col  color.NRGBA
}

// sidRegLines appends the lines of the register view of one chip to dst.
func (s *state) sidRegLines(dst []sidRegLine, regs [32]byte, osc3, env3 byte, base uint16, chip int, models []sid.Model, pal bool, muted func(v int) bool) []sidRegLine {
	clock := sidregs.ClockPAL
	if !pal {
		clock = sidregs.ClockNTSC
	}
	c := sidregs.Decode(regs, osc3, env3)
	model := ""
	if chip < len(models) {
		model = modelName(models[chip])
	}
	dst = append(dst, sidRegLine{fmt.Sprintf("SID %d  $%04X  %s", chip+1, base, model), tok().Accent})
	for v := 0; v < 3; v++ {
		vc := c.Voices[v]
		col := tok().Text
		off := muted != nil && muted(v)
		if off {
			col = tok().TextSecondary
		}
		note, cents, hz := sidregs.NoteName(vc.Freq, clock)
		ns := "---"
		if note != "" {
			ns = fmt.Sprintf("%s %+dc", note, cents)
		}
		dst = append(dst, sidRegLine{fmt.Sprintf("V%d $%04X %-9s %7.1fHz PW $%03X %3d%%", v+1, vc.Freq, ns, hz, vc.PW, int(vc.PW)*100/4095), col})
		flags := func(b bool, l string) string {
			if b {
				return l
			}
			return "-"
		}
		line := fmt.Sprintf("   %s %s%s%s%s  A%X D%X S%X R%X  %dms/%dms", vc.WaveName(),
			flags(vc.Gate, "G"), flags(vc.Sync, "S"), flags(vc.Ring, "R"), flags(vc.Test, "T"),
			vc.Attack, vc.Decay, vc.Sustain, vc.Release, sidregs.AttackMs(vc.Attack), sidregs.DecayMs(vc.Release))
		dst = append(dst, sidRegLine{line, tok().TextSecondary})
		if off {
			dst = append(dst, sidRegLine{"   " + s.tr.T("sid_muted"), tok().Error})
		}
	}
	on := func(b bool, l string) string {
		if b {
			return l
		}
		return strings.Repeat("-", len(l))
	}
	dst = append(dst, sidRegLine{fmt.Sprintf("%s $%03X res %d  %s %s %s %s  %s %s %s", s.tr.T("sid_filter"), c.Cutoff, c.Resonance,
		on(c.Voices[0].FilterRouted, "1"), on(c.Voices[1].FilterRouted, "2"), on(c.Voices[2].FilterRouted, "3"), on(c.ExtRouted, "E"),
		on(c.LP, "LP"), on(c.BP, "BP"), on(c.HP, "HP")+" "+on(c.Off3, "3OFF")), tok().Text})
	dst = append(dst, sidRegLine{fmt.Sprintf("%s %2d   OSC3 $%02X  ENV3 $%02X", s.tr.T("sid_volume"), c.Volume, c.Osc3, c.Env3), tok().Text})
	for _, h := range sidregs.Hex(regs, base) {
		dst = append(dst, sidRegLine{h, tok().TextSecondary})
	}
	return dst
}

// sidDrawRegs draws the register view of one chip at (x0, y0), one row for
// each line: a line wider than cols characters ends in an ellipsis and never
// breaks. It returns the rows it took.
func (s *state) sidDrawRegs(p *sidPainter, x0, y0, cols int, regs [32]byte, osc3, env3 byte, base uint16, chip int, models []sid.Model, pal bool, muted func(v int) bool) int {
	u := p.u
	if cols <= 0 || cols > sidRegCols {
		cols = sidRegCols
	}
	u.regLines = s.sidRegLines(u.regLines[:0], regs, osc3, env3, base, chip, models, pal, muted)
	for row, l := range u.regLines {
		p.text(x0, y0+row*u.rowH, cols*u.cw, l.text, l.col)
	}
	return len(u.regLines)
}

// ---- the oscilloscope ----

func sidVoiceColours() [3]color.NRGBA {
	h := &tok().Hue
	return [3]color.NRGBA{h.Blue, h.Green, h.Yellow}
}

// sidDrawScope draws the three voices of one chip as they are before the
// filter, for the last frame the player ran (20 ms).
func (s *state) sidDrawScope(p *sidPainter, r image.Rectangle, sess *sidplay.Session, chip int) {
	u := p.u
	u.scopeOn = true
	rh := u.rowH
	p.text(r.Min.X, r.Min.Y, r.Dx(), s.tr.T("sid_scope_note"), tok().TextSecondary)
	top := r.Min.Y + rh
	boxH := (r.Max.Y - top - 2*p.gtx.Dp(3)) / 3
	if boxH < 8 {
		return
	}
	fr := sess.ScopeHistory()
	var blocks [3][]int16
	if chip < len(fr.SIDs) {
		blocks = fr.SIDs[chip]
	}
	// Each voice is drawn from a rising crossing over whole periods, so a held
	// note stands still (sidregs.ScopeSpan).
	for v := range blocks {
		a, b := sidregs.ScopeSpan(blocks[v], 4)
		blocks[v] = blocks[v][a:b]
	}
	// One scale for the three voices, so their levels compare.
	peak := 2000
	for _, b := range blocks {
		for _, v := range b {
			a := int(v)
			if a < 0 {
				a = -a
			}
			peak = max(peak, a)
		}
	}
	for v := 0; v < 3; v++ {
		box := image.Rect(r.Min.X, top+v*(boxH+p.gtx.Dp(3)), r.Max.X, top+v*(boxH+p.gtx.Dp(3))+boxH)
		p.fill(box, tok().Chrome)
		mid := (box.Min.Y + box.Max.Y) / 2
		p.fill(image.Rect(box.Min.X, mid, box.Max.X, mid+1), tok().Selection)
		p.text(box.Min.X+2, box.Min.Y-1, 4*u.cw, fmt.Sprintf("V%d", v+1), sidVoiceColours()[v])
		samples := blocks[v]
		w := box.Dx()
		if len(samples) == 0 || w < 2 {
			continue
		}
		half := box.Dy()/2 - 2
		for x := 0; x < w; x++ {
			a, b := x*len(samples)/w, (x+1)*len(samples)/w
			if b <= a {
				b = a + 1
			}
			lo, hi := int(samples[a]), int(samples[a])
			for _, sv := range samples[a:min(b, len(samples))] {
				lo, hi = min(lo, int(sv)), max(hi, int(sv))
			}
			y1 := mid - hi*half/peak
			y2 := mid - lo*half/peak
			p.fill(image.Rect(box.Min.X+x, y1, box.Min.X+x+1, y2+1), sidVoiceColours()[v])
		}
	}
}
