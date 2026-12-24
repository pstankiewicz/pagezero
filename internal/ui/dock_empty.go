package ui

import (
	"image"
	"pagezero/internal/heat"

	"gioui.org/layout"

	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// An empty state fills a panel that has nothing to show: an icon, one or
// two lines of text and, where there is something to do about it, a
// button. Its texts name the real keys of the active keymap.

// emptyText is the text of an empty state, kept while its inputs are the
// same so a frame makes no strings.
type emptyText struct {
	key, arg string
	text     string
}

// emptyBtn is the button of an empty state; act actNone for none.
type emptyBtn struct {
	act  actID
	icon icons.Icon
}

// layoutEmpty draws an empty state centred in r (painter coordinates).
func (s *state) layoutEmpty(pp *dockPainter, r image.Rectangle, ic icons.Icon, text string, b emptyBtn) {
	gtx := pp.gtx
	t := theme.Active()
	is := gtx.Dp(24)
	lineH := s.textH(gtx, dockChromeSp) + gtx.Dp(2)
	maxW := max(r.Dx()-gtx.Dp(16), gtx.Dp(40))
	l1, l2 := s.splitLine(gtx, text, maxW)
	lines := 1
	if l2 != "" {
		lines = 2
	}
	h := is + gtx.Dp(8) + lines*lineH
	var bs btnSpec
	bw := 0
	if b.act != actNone {
		bs = btnSpec{label: s.actLabel(b.act), icon: b.icon, size: kit.Small, textSp: dockChromeSp}
		bw = s.btnW(gtx, bs)
		h += gtx.Dp(10) + kit.Height(gtx, kit.Small)
	}
	y := r.Min.Y + max((r.Dy()-h)/2, 0)
	cx := r.Min.X + r.Dx()/2
	o := pp.org
	icons.Draw(gtx.Ops, ic, image.Rect(cx-is/2, y, cx-is/2+is, y+is).Add(o), t.TextSecondary)
	y += is + gtx.Dp(8)
	for _, l := range [2]string{l1, l2} {
		if l == "" {
			continue
		}
		w := min(s.textW(gtx, l, dockChromeSp), maxW)
		s.drawText(gtx, image.Pt(cx-w/2, y).Add(o), l, dockChromeSp, t.TextSecondary, maxW)
		y += lineH
	}
	if b.act != actNone {
		y += gtx.Dp(10)
		br := image.Rect(cx-bw/2, y, cx-bw/2+bw, y+kit.Height(gtx, kit.Small))
		s.paintBtn(gtx, br.Add(o), bs, pp.d.mouse.In(br.Add(o)), false)
		pp.zoneK(br, zEmpty, int(b.act), sem{role: roleButton, label: bs.label})
	}
}

// splitLine breaks a text that is wider than w into two lines at the space
// nearest its middle that lets the first line fit. The lines are slices of
// the text.
func (s *state) splitLine(g layout.Context, text string, w int) (string, string) {
	if s.textW(g, text, dockChromeSp) <= w {
		return text, ""
	}
	best := -1
	for i := 0; i < len(text); i++ {
		if text[i] != ' ' {
			continue
		}
		if s.textW(g, text[:i], dockChromeSp) <= w {
			best = i
		} else {
			break
		}
	}
	if best <= 0 {
		return text, ""
	}
	return text[:best], text[best+1:]
}

// stale reports whether the text must be made again for the key and
// argument; set keeps the new one.
func (c *emptyText) stale(key, arg string) bool {
	return c.text == "" || c.key != key || c.arg != arg
}

func (c *emptyText) set(key, arg, text string) string {
	c.key, c.arg, c.text = key, arg, text
	return text
}

// emptyRunning is the state of a panel while the program runs: it fills in
// at the next stop; Pause stops it.
func (s *state) emptyRunning(pp *dockPainter, r image.Rectangle) {
	if s.dbg != nil && s.liveTab() && s.liveRate() == 0 {
		// Memory, Screen and Watch are not read while the program runs
		// unless the live preview is on; the button turns it on.
		text := s.tr.T("dbg_watch_live_off")
		switch s.dbg.tab {
		case tabMemory:
			text = s.tr.T("dbg_mem_live_off")
		case tabScreen:
			text = s.tr.T("dbg_screen_live_off")
		}
		s.layoutEmpty(pp, r, icons.Eye, text, emptyBtn{act: actLivePreview, icon: icons.Eye})
		return
	}
	if s.dbg != nil && s.dbg.tab == tabHeat && s.dbg.hg.heatMode == heat.ModeChanges && s.liveRate() == 0 {
		s.layoutEmpty(pp, r, icons.Eye, s.tr.T("dbg_heat_live_off"), emptyBtn{act: actLivePreview, icon: icons.Eye})
		return
	}
	s.layoutEmpty(pp, r, icons.Play, s.tr.T("dbg_running"), emptyBtn{act: actPause, icon: icons.Pause})
}

// emptyNoSession is a panel of a dock kept after its session: it needs a
// debug session; the button starts one.
func (s *state) emptyNoSession(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	name := s.panelName(d.tab)
	c := &d.emptyCache[d.tab]
	if c.stale("dbg_empty_session", name) {
		c.set("dbg_empty_session", name, s.tr.TF("dbg_empty_session", map[string]any{"Panel": name}))
	}
	text := c.text
	s.layoutEmpty(pp, r, panelDefs[d.tab].icon, text, emptyBtn{act: actDebug, icon: icons.Bug})
}

// emptyPoints is the Breakpoints panel without breakpoints, watchpoints or
// log lines; it names the key of Toggle Breakpoint.
func (s *state) emptyPoints(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	k := s.shortcut(ide.CmdToggleBreakpoint)
	c := &d.emptyCache[tabPoints]
	if c.stale("dbg_points_empty", k) {
		if k == "" {
			c.set("dbg_points_empty", k, s.tr.T("dbg_points_empty_nokey"))
		} else {
			c.set("dbg_points_empty", k, s.tr.TF("dbg_points_empty", map[string]any{"Key": k}))
		}
	}
	text := c.text
	s.layoutEmpty(pp, r, icons.CircleDot, text, emptyBtn{act: s.pointsEmptyAct(), icon: icons.CircleDot})
}

// emptySnapshots is the Snapshots panel without snapshots; it names the
// keys of Save Snapshot and Restore Snapshot.
func (s *state) emptySnapshots(pp *dockPainter, r image.Rectangle) {
	d := s.dbg
	save, restore := s.shortcut(ide.CmdSnapshotSave), s.shortcut(ide.CmdSnapshotRestore)
	c := &d.emptyCache[tabSnapshots]
	if c.stale(save, restore) {
		if save == "" || restore == "" {
			c.set(save, restore, s.tr.T("dbg_snap_empty_nokey"))
		} else {
			c.set(save, restore, s.tr.TF("dbg_snap_empty", map[string]any{"Save": save, "Restore": restore}))
		}
	}
	text := c.text
	s.layoutEmpty(pp, r, icons.Camera, text, emptyBtn{act: actSnapSave, icon: icons.Camera})
}

// pointsEmptyAct is the button of the empty Breakpoints panel: a breakpoint
// at the caret when a source file is open, else a watchpoint.
func (s *state) pointsEmptyAct() actID {
	if s.relPath(s.cur) != "" {
		return actBreakAtCursor
	}
	return actPointAdd
}
