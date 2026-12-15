package ui

import (
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/theme"
	"pagezero/internal/ui/kit"
)

// mruSwitcher is the state of the Ctrl+Tab overlay: the recent tabs listed
// while Ctrl is held. Releasing Ctrl (or Enter) keeps the tab shown, Escape
// goes back to the tab the walk started from.
type mruSwitcher struct {
	on    bool      // a walk is under way
	ctrl  bool      // Ctrl is known to be held
	g     *group    // the group being walked
	steps int       // presses of this walk
	since time.Time // the first press of this walk
}

const (
	// mruSwitchDelay is how long a walk waits before the list shows: a
	// single tap flips between two tabs without flashing it.
	mruSwitchDelay = 250 * time.Millisecond
	// mruSwitchRows is the most tabs the list shows at once.
	mruSwitchRows = 8
)

// mruKeys are the keys the switcher reads besides the window's shortcuts.
var mruKeys = []key.Name{key.NameEscape, key.NameReturn, key.NameEnter}

// mruKeyFilters are the filters for Ctrl (to see it let go) and, while a
// walk is under way, for Escape and Enter.
func (s *state) mruKeyFilters() []key.Filter {
	const all = key.ModCtrl | key.ModShift | key.ModAlt | key.ModSuper | key.ModCommand
	fs := []key.Filter{{Name: key.NameCtrl, Optional: all}}
	if s.mruSw.on {
		for _, n := range mruKeys {
			fs = append(fs, key.Filter{Name: n})
		}
	}
	return fs
}

// mruKey handles a key event for the switcher and says whether it took it.
func (s *state) mruKey(ke key.Event) bool {
	w := &s.mruSw
	switch {
	case ke.Name == key.NameCtrl && ke.State == key.Press:
		w.ctrl = true
		return true
	case ke.Name == key.NameCtrl:
		w.ctrl = false
		s.mruEnd(false)
		return true
	case !w.on || ke.State != key.Press:
		return false
	case ke.Name == key.NameEscape:
		s.mruEnd(true)
		return true
	case ke.Name == key.NameReturn || ke.Name == key.NameEnter:
		s.mruEnd(false)
		return true
	}
	return false
}

// mruEnd closes the switcher; with cancel the tab the walk started from is
// shown again. The next Ctrl+Tab starts a new walk.
func (s *state) mruEnd(cancel bool) {
	w := &s.mruSw
	if !w.on {
		return
	}
	g := w.g
	w.on, w.g, w.steps = false, nil, 0
	if g == nil {
		return
	}
	g.mruAt = time.Time{}
	if !cancel || len(g.mru) == 0 {
		if g.active >= 0 && g.active < len(g.tabs) {
			g.touchMRU(g.tabs[g.active])
		}
		return
	}
	g.mruSync()
	origin := g.mru[0]
	for i, t := range g.tabs {
		if t == origin {
			s.mruWalking = true
			s.activate(g, i)
			s.mruWalking = false
			return
		}
	}
}

// layoutMRUSwitcher draws the list of recent tabs, centred over the window,
// while a walk is under way. A walk that Ctrl never reports ends by itself
// mruWalkWindow after the last press.
func (s *state) layoutMRUSwitcher(gtx layout.Context) {
	w := &s.mruSw
	if !w.on {
		return
	}
	g := w.g
	if g == nil || len(g.mru) < 2 {
		w.on = false
		return
	}
	if !w.ctrl && gtx.Now.Sub(g.mruAt) > mruWalkWindow {
		s.mruEnd(false)
		return
	}
	if !w.ctrl {
		gtx.Execute(op.InvalidateCmd{At: g.mruAt.Add(mruWalkWindow + 20*time.Millisecond)})
	}
	if w.steps < 2 && gtx.Now.Sub(w.since) < mruSwitchDelay {
		gtx.Execute(op.InvalidateCmd{At: w.since.Add(mruSwitchDelay)})
		return
	}
	n := len(g.mru)
	rows := min(n, mruSwitchRows)
	first := min(max(g.mruIdx-rows+1, 0), n-rows)
	if g.mruIdx < rows {
		first = 0
	}
	sp := unit.Sp(13)
	rowH, padX, padY := gtx.Dp(24), gtx.Dp(12), gtx.Dp(8)
	width := gtx.Dp(180)
	titles := make([]string, rows)
	for i := range titles {
		titles[i] = s.tabTitle(g.mru[first+i])
		width = max(width, s.textW(gtx, titles[i], sp)+2*padX+gtx.Dp(20))
	}
	win := gtx.Constraints.Max
	width = min(width, win.X-gtx.Dp(32))
	if width < gtx.Dp(100) {
		return
	}
	more := n - rows // tabs the list cannot show at once
	extra := 0
	if more > 0 {
		extra = rowH
	}
	r := image.Rect(0, 0, width, rows*rowH+extra+2*padY)
	r = r.Add(image.Pt((win.X-width)/2, max((win.Y-r.Dy())/3, 0)))
	kit.FillRRect(gtx.Ops, r.Inset(-1), gtx.Dp(theme.Space1)+1, tok().Border)
	kit.FillRRect(gtx.Ops, r, gtx.Dp(theme.Space1), tok().Overlay)
	for i, title := range titles {
		row := image.Rect(r.Min.X+gtx.Dp(4), r.Min.Y+padY+i*rowH, r.Max.X-gtx.Dp(4), r.Min.Y+padY+(i+1)*rowH)
		col := tok().Text
		if first+i == g.mruIdx {
			kit.FillRRect(gtx.Ops, row, gtx.Dp(theme.Space1), tok().Selection)
		}
		if g.mru[first+i].modified() {
			title += " ●"
		}
		s.drawText(gtx, image.Pt(row.Min.X+padX-gtx.Dp(4), row.Min.Y+(rowH-s.textH(gtx, sp))/2), title, sp, col, row.Dx()-2*padX+gtx.Dp(8))
	}
	if more > 0 {
		y := r.Min.Y + padY + rows*rowH + (rowH-s.textH(gtx, sp))/2
		s.drawText(gtx, image.Pt(r.Min.X+padX, y), s.tr.TF("tabswitch_more", map[string]any{"N": more}), sp, tok().TextSecondary, r.Dx()-2*padX)
	}
}
