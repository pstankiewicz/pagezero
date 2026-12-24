package ui

import (
	"image"
	"path/filepath"

	"pagezero/internal/symidx"
	"pagezero/internal/ui/icons"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/editor/view"
)

const (
	tabBarDp   = 26
	splitBarDp = 4
	tabTextSp  = shellTextSp
	minGroupDp = 120
)

// layoutGrid draws the groups and the bars between them.
func (s *state) layoutGrid(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	sw := gtx.Dp(splitBarDp)
	g := &s.grid
	nrows := len(g.rows)
	minPx := gtx.Dp(minGroupDp)

	split := func(total int, ratio float64) (int, int) {
		a := int(float64(total-sw) * ratio)
		a = min(max(a, min(minPx, (total-sw)/2)), total-sw-min(minPx, (total-sw)/2))
		return a, total - sw - a
	}
	hs := []int{size.Y}
	if nrows == 2 {
		h0, h1 := split(size.Y, g.rowRatio)
		hs = []int{h0, h1}
	}
	y := 0
	for r, row := range g.rows {
		h := hs[r]
		ws := []int{size.X}
		if len(row) == 2 {
			w0, w1 := split(size.X, g.colRatio[r])
			ws = []int{w0, w1}
		}
		x := 0
		for c, grp := range row {
			rect := image.Rect(x, y, x+ws[c], y+h)
			func() {
				defer op.Offset(rect.Min).Push(gtx.Ops).Pop()
				defer clip.Rect{Max: rect.Size()}.Push(gtx.Ops).Pop()
				gg := gtx
				gg.Constraints = layout.Exact(rect.Size())
				s.layoutGroup(gg, grp, r == g.fr && c == g.fc, s.mainOrg.Add(rect.Min))
			}()
			x += ws[c]
			if c == 0 && len(row) == 2 {
				bar := image.Rect(x, y, x+sw, y+h)
				fill(gtx, bar, tok().Border)
				d, ended := g.vbar[r].drag(gtx, bar, true, s.tr.T("a11y_splitter_cols"))
				if g.vbar[r].started {
					r0, ratio0 := r, g.colRatio[r]
					g.vbar[r].undo = func() { g.colRatio[r0] = ratio0 }
				}
				if d != 0 || ended {
					g.colRatio[r] = clampRatio(g.colRatio[r] + float64(d)/float64(size.X-sw))
					if ended {
						s.touch()
					}
				}
				x += sw
			}
		}
		y += h
		if r == 0 && nrows == 2 {
			bar := image.Rect(0, y, size.X, y+sw)
			fill(gtx, bar, tok().Border)
			d, ended := g.hbar.drag(gtx, bar, false, s.tr.T("a11y_splitter_rows"))
			if g.hbar.started {
				ratio0 := g.rowRatio
				g.hbar.undo = func() { g.rowRatio = ratio0 }
			}
			if d != 0 || ended {
				g.rowRatio = clampRatio(g.rowRatio + float64(d)/float64(size.Y-sw))
				if ended {
					s.touch()
				}
			}
			y += sw
		}
	}
	return layout.Dimensions{Size: size}
}

func clampRatio(r float64) float64 { return min(max(r, 0.15), 0.85) }

// layoutGroup draws a tab strip and the shown tab. org is the window position
// of the group, for menus opened from it.
func (s *state) layoutGroup(gtx layout.Context, g *group, focused bool, org image.Point) {
	size := gtx.Constraints.Max
	bh := gtx.Dp(tabBarDp)
	if s.startScreenOn() {
		// The start screen shows no tab strip: the empty Untitled tab is not
		// something to see until the user types.
		bh = 0
		g.rects = nil
	}
	g.orgPx, g.bodyDy, g.sizePx = org, bh, size
	fill(gtx, image.Rectangle{Max: size}, tok().Base)
	if bh > 0 {
		s.layoutTabStrip(gtx, g, size.X, bh, focused, org)
	}

	func() {
		defer op.Offset(image.Pt(0, bh)).Push(gtx.Ops).Pop()
		bs := image.Pt(size.X, max(size.Y-bh, 0))
		defer clip.Rect{Max: bs}.Push(gtx.Ops).Pop()
		gg := gtx
		gg.Constraints = layout.Exact(bs)
		s.layoutBody(gg, g, focused)
	}()

	// A click anywhere in the group focuses it; the click goes on to
	// whatever is below.
	pass := pointer.PassOp{}.Push(gtx.Ops)
	for _, pe := range areaS(gtx, &g.bodyTag, image.Rectangle{Max: size}, pointer.Press, pointer.CursorDefault, panelSem(s.tr.T("a11y_group"), s.tr.T("a11y_panel"))) {
		if pe.Kind == pointer.Press && !focused {
			s.focusGroup(g)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	pass.Pop()
}

// layoutBody draws the shown tab of a group.
func (s *state) layoutBody(gtx layout.Context, g *group, focused bool) {
	t := g.cur()
	switch {
	case t == nil:
	case s.startScreenOn():
		s.layoutStart(gtx)
	case focused && s.gfx.imp != nil:
		s.layoutImport(gtx)
	case t.dt != nil:
		s.disk.origin = g.orgPx.Add(image.Pt(0, g.bodyDy))
		s.layoutDiskTab(gtx, t.dt, focused)
	case t.gt != nil:
		s.layoutGfxTab(gtx, t, focused)
	case t.bt != nil:
		s.layoutBinTab(gtx, t.bt, focused)
	case t.od != nil && t.od.avd != nil && t.od.avd.visual:
		s.layoutAssetDiff(gtx, t.od, focused)
	default:
		od := t.od
		if t.ed != od.ed {
			t.ed.CopyExec(od.ed)
			t.ed.Clamp()
		}
		if t.ed.Snippets == nil {
			t.ed.Snippets = func() []view.CompletionItem { return s.snippetItems(od) }
		}
		if t.ed.InfoTip == nil {
			t.ed.InfoTip = s.infoTipFor(od)
		}
		if od.doc.Lang.ID == "asm" {
			t.ed.CompleteTriggers = "!"
		}
		t.ed.FilePath = od.doc.Path
		t.ed.SemanticLabel = s.tabTitle(t)
		s.assistBulb(od, t.ed)
		s.layoutEditor(gtx, g, t, focused)
		for _, ev := range t.ed.Events() {
			switch ev := ev.(type) {
			case view.VimCommandEvent:
				s.vimCommand(g, t, ev.Cmd)
			case view.SaveEvent:
				s.saveDoc(od)
			case view.CompleteEvent:
				if !s.langComplete(od, t.ed, ev.Auto) {
					if symidx.LangOf(od.doc.Path) == symidx.LangProg8 {
						s.indexComplete(od, t.ed, ev.Auto)
					} else {
						s.lspComplete(od, t.ed, ev.Auto)
					}
				}
				s.snippetComplete(od, t.ed, ev.Auto)
			case view.HoverEvent:
				s.hover(od, t.ed, ev.Offset)
			case view.DefinitionEvent:
				s.langGoto(od, t.ed, ev.Offset)
			case view.ContextMenuEvent:
				s.openEditorMenu(g, od, t.ed, ev)
			case view.GutterClick:
				if m := s.testMarkAt(od, ev.Line); m != view.MarkNone && s.markFor(od, ev.Line) == m {
					s.runTestAt(od, ev.Line)
				} else {
					s.toggleBreakpoint(od, ev.Line+1)
				}
			case view.BookmarkClick:
				s.toggleBookmark(od, ev.Line+1)
			case view.GutterContext:
				if items := s.gutterMenu(od, ev.Line); len(items) > 0 {
					s.openContext(items, g.orgPx.Add(image.Pt(0, g.bodyDy)).Add(ev.At))
				}
			case view.BulbClick:
				s.openQuickFix(g, od, t.ed, ev.Line, -1, ev.At)
			case view.LensClick:
				s.conflictLens(od, t.ed, ev.Line, ev.Index)
			case view.EscapeEvent:
				// Esc with a single caret closes what is open on top of the
				// editor: the palette, then a menu.
				switch {
				case s.look.pick.open:
					s.look.pick.open = false
				case s.pal.open:
					s.closePalette()
				case s.menu.active():
					s.closeMenus()
				case s.mac.play != nil:
					s.macroCancel()
				case s.fb.open:
					s.closeFind()
				}
			}
		}
		s.vimAfterEvents(t.ed)
	}
}

// layoutTabStrip draws the tabs of a group and handles clicks, middle clicks
// and dragging to reorder.
func (s *state) layoutTabStrip(gtx layout.Context, g *group, w, h int, focused bool, org image.Point) {
	fill(gtx, image.Rect(0, 0, w, h), tok().Chrome)
	fill(gtx, image.Rect(0, h-1, w, h), tok().Border)
	n := len(g.tabs)
	for len(g.hits) < n {
		g.hits = append(g.hits, new(hit))
	}
	pad, closeW, minW := gtx.Dp(10), gtx.Dp(20), gtx.Dp(70)

	// Widths: natural, squeezed to fit when there are many.
	widths := make([]int, n)
	total := 0
	for i, t := range g.tabs {
		widths[i] = s.textW(gtx, s.tabTitle(t), tabTextSp) + 2*pad + closeW + s.tabChipW(gtx, t)
		total += widths[i]
	}
	if total > w {
		for i := range widths {
			widths[i] = max(widths[i]*w/total, min(minW, widths[i]))
		}
	}
	rects := make([]image.Rectangle, n)
	x := 0
	for i := range widths {
		rects[i] = image.Rect(x, 0, x+widths[i], h-1)
		x += widths[i]
	}
	// When the tabs still do not fit the strip scrolls: the wheel and the
	// arrows at both ends move it, and the shown tab is brought into view
	// whenever it changes (switch, open, Ctrl+Tab, close).
	view := image.Rect(0, 0, w, h-1)
	scrolls := n > 0 && x > w
	arrowW := gtx.Dp(18)
	maxScroll := 0
	if scrolls {
		view = image.Rect(arrowW, 0, w-arrowW, h-1)
		maxScroll = max(x-view.Dx(), 0)
		var cur *tab
		if g.active >= 0 && g.active < n {
			cur = g.tabs[g.active]
		}
		if cur != g.scrollShown {
			g.scrollShown = cur
			if cur != nil {
				r := rects[g.active]
				if r.Min.X < g.scroll {
					g.scroll = r.Min.X
				} else if r.Max.X-g.scroll > view.Dx() {
					g.scroll = r.Max.X - view.Dx()
				}
			}
		}
		g.scroll = min(max(g.scroll, 0), maxScroll)
		for i := range rects {
			rects[i] = rects[i].Sub(image.Pt(g.scroll-view.Min.X, 0))
		}
	} else {
		g.scroll, g.scrollShown = 0, nil
	}
	g.rects = rects
	// scrollBy moves the strip; the next frame shows it.
	scrollBy := func(d int) {
		if v := min(max(g.scroll+d, 0), maxScroll); v != g.scroll {
			g.scroll = v
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	closeIdx := -1
	for i := range g.tabs {
		r := rects[i]
		vis := r.Intersect(view)
		if vis.Empty() {
			continue
		}
		evs := areaXS(gtx, g.hits[i], vis, pointer.Press|pointer.Release|pointer.Drag|pointer.Enter|pointer.Leave|pointer.Cancel|pointer.Scroll, pointer.CursorPointer,
			sem{role: roleTab, label: s.tabTitle(g.tabs[i]), selected: i == g.active})
		for _, pe := range evs {
			pe.Position.X += float32(vis.Min.X - r.Min.X) // relative to the whole tab
			switch pe.Kind {
			case pointer.Scroll:
				d := pe.Scroll.X
				if d == 0 {
					d = pe.Scroll.Y
				}
				scrollBy(int(d))
			case pointer.Enter:
				g.hover = i + 1
			case pointer.Leave:
				if g.hover == i+1 {
					g.hover = 0
				}
			case pointer.Press:
				switch {
				case pe.Buttons == pointer.ButtonTertiary:
					closeIdx = i
				case pe.Buttons == pointer.ButtonSecondary:
					s.activate(g, i)
					s.openTabMenu(g, i, org.Add(r.Min).Add(image.Pt(int(pe.Position.X), int(pe.Position.Y))))
				case int(pe.Position.X) >= r.Dx()-closeW:
					closeIdx = i
				default:
					s.activate(g, i)
					g.drag.tab, g.drag.to, g.drag.moved, g.drag.startX = i, i, false, pe.Position.X
					g.dragging = true
				}
			case pointer.Drag:
				if !g.dragging || g.drag.tab != i {
					break
				}
				if d := pe.Position.X - g.drag.startX; d > 6 || d < -6 {
					g.drag.moved = true
				}
				if g.drag.moved {
					px := r.Min.X + int(pe.Position.X)
					g.drag.to = g.drag.tab
					for j, rr := range rects {
						if px >= rr.Min.X && px < rr.Max.X {
							g.drag.to = j
						}
					}
					gtx.Execute(op.InvalidateCmd{})
				}
			case pointer.Release, pointer.Cancel:
				if g.dragging && g.drag.tab == i {
					if g.drag.moved && pe.Kind == pointer.Release {
						at := org.Add(r.Min).Add(image.Pt(int(pe.Position.X), int(pe.Position.Y)))
						if o := s.groupAt(at); o != nil && o != g {
							s.showTabIn(o, g.tabs[i])
						} else if g.drag.to != i && g.drag.to >= 0 && g.drag.to < n {
							s.moveTab(g, i, g.drag.to)
						}
					}
					g.dragging, g.drag.moved = false, false
					gtx.Execute(op.InvalidateCmd{})
				}
			}
		}
	}
	hover := g.hover - 1

	tabs := clip.Rect(view).Push(gtx.Ops)
	for i, t := range g.tabs {
		r := rects[i]
		if r.Intersect(view).Empty() {
			continue
		}
		active := i == g.active
		bg := tok().Raised
		switch {
		case active:
			bg = tok().Base
		case i == hover:
			bg = tok().Hover
		}
		fill(gtx, r, bg)
		fg := tok().TextSecondary
		if active || i == hover {
			fg = tok().Text
		}
		ty := s.vcenter(gtx, tabTextSp, h)
		tx := r.Min.X + pad
		if cw := s.tabChipW(gtx, t); cw > 0 {
			ic := gtx.Dp(12)
			s.drawChip(gtx, image.Rect(tx, (h-ic)/2, tx+ic, (h-ic)/2+ic), fileChip(filepath.Base(t.path())), false)
			tx += cw
		}
		s.drawText(gtx, image.Pt(tx, ty), s.tabTitle(t), tabTextSp, fg, r.Max.X-tx-closeW)
		cx := r.Max.X - closeW + gtx.Dp(4)
		switch {
		case t.modified() && i != hover:
			s.drawText(gtx, image.Pt(cx+gtx.Dp(2), ty), "•", tabTextSp, tok().Changed, 0)
		case active || i == hover:
			ic := gtx.Dp(12)
			icons.Draw(gtx.Ops, icons.X, image.Rect(cx, (h-ic)/2, cx+ic, (h-ic)/2+ic), tok().TextSecondary)
		}
		if g.dragging && g.drag.moved && g.drag.to == i && g.drag.tab != i {
			fill(gtx, image.Rect(r.Min.X, 0, r.Min.X+gtx.Dp(2), h), tok().Focus)
		}
	}
	// The mark of the shown tab, on top: it slides to a newly shown tab.
	if g.active >= 0 && g.active < n {
		r := rects[g.active]
		x0, x1 := g.ind.At(gtx, g.active, r.Min.X, r.Max.X)
		c := tok().Border
		if focused {
			c = tok().Focus
		}
		fill(gtx, image.Rect(x0, r.Min.Y, x1, r.Min.Y+gtx.Dp(2)), c)
	} else {
		g.ind.Reset()
	}
	tabs.Pop()
	if scrolls {
		step := gtx.Dp(120)
		for _, a := range []struct {
			r    image.Rectangle
			tag  *hit
			icon icons.Icon
			name string // the accessible label
			d    int
			on   bool
		}{
			{image.Rect(0, 0, arrowW, h-1), &g.arrowL, icons.ChevronLeft, s.tr.T("a11y_tabs_prev"), -step, g.scroll > 0},
			{image.Rect(w-arrowW, 0, w, h-1), &g.arrowR, icons.ChevronRight, s.tr.T("a11y_tabs_next"), step, g.scroll < maxScroll},
		} {
			for _, pe := range areaXS(gtx, a.tag, a.r, pointer.Press|pointer.Scroll, pointer.CursorPointer, sem{role: roleButton, label: a.name, disabled: !a.on}) {
				switch pe.Kind {
				case pointer.Press:
					scrollBy(a.d)
				case pointer.Scroll:
					d := pe.Scroll.X
					if d == 0 {
						d = pe.Scroll.Y
					}
					scrollBy(int(d))
				}
			}
			c := tok().TextDisabled
			if a.on {
				c = tok().Text
			}
			fill(gtx, a.r, tok().Chrome)
			ic := min(gtx.Dp(14), a.r.Dx())
			icons.Draw(gtx.Ops, a.icon, image.Rect(a.r.Min.X+(a.r.Dx()-ic)/2, (h-ic)/2, a.r.Min.X+(a.r.Dx()-ic)/2+ic, (h-ic)/2+ic), c)
		}
	}
	if closeIdx >= 0 {
		s.closeTab(g, closeIdx)
		gtx.Execute(op.InvalidateCmd{})
	}
}

// moveTab moves tab i of g to position j.
func (s *state) moveTab(g *group, i, j int) {
	t := g.tabs[i]
	g.tabs = append(g.tabs[:i:i], g.tabs[i+1:]...)
	g.tabs = append(g.tabs[:j:j], append([]*tab{t}, g.tabs[j:]...)...)
	g.active = j
	s.touch()
}

// tabChipW is the room a tab's file icon takes (the icon and a gap), 0 for a
// tab that is not a file.
func (s *state) tabChipW(gtx layout.Context, t *tab) int {
	if t.path() == "" {
		return 0
	}
	return gtx.Dp(12) + gtx.Dp(5)
}
