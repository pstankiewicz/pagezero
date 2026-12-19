package ui

import (
	"image"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"pagezero/internal/editor/fold"
	"pagezero/internal/editor/view"
	"pagezero/internal/settings"
)

// Sticky scroll and breadcrumbs. Sticky scroll lives in the editor widget
// (view.Editor.SetSticky); this file holds the two settings and the
// breadcrumb bar above the text: the project-relative path of the file in
// segments, then the scopes that hold the caret. A click on a segment (or
// Enter on it, when the bar has the keyboard) opens the list of its siblings
// in the palette's list, which filters as you type.

const (
	crumbBarDp  = 24
	crumbTextSp = tabTextSp
	crumbMaxRow = 500 // rows of a sibling list
)

// crumbSeg is one segment of the bar.
type crumbSeg struct {
	label string
	// dir is the folder (a slash path relative to the project, "" for its
	// root) that a path segment shares with its siblings; scope is the
	// index in the editor's scope list of a scope segment, else -1.
	dir   string
	scope int
	path  bool
	// menu says that the segment has a list of siblings.
	menu bool
	// hidden holds the segments an ellipsis stands for.
	hidden []crumbSeg
	more   bool
}

type crumbState struct {
	stickyOn, barOn bool
	tag             hit
	want, focus     bool
	sel             int
	hover           int
	hits            []*hit
	// segs are the segments of the last frame, and bar its rectangle in the
	// body of the group (for tests).
	segs []crumbSeg
	bar  image.Rectangle
	rect []image.Rectangle
}

// projectRel is the slash path of abs relative to the project folder, and
// false when there is no project or the file is outside it.
func (s *state) projectRel(abs string) (string, bool) {
	root := s.exp.rootPath()
	if root == "" || abs == "" {
		return "", false
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// crumbSegs lists the segments for a text tab: the path, then the scopes of
// the caret line.
func (s *state) crumbSegs(t *tab) []crumbSeg {
	var out []crumbSeg
	if rel, ok := s.projectRel(t.od.doc.Path); ok {
		parts := strings.Split(rel, "/")
		for i, p := range parts {
			out = append(out, crumbSeg{label: p, dir: strings.Join(parts[:i], "/"), scope: -1, path: true, menu: true})
		}
	} else {
		out = append(out, crumbSeg{label: s.tabTitle(t), scope: -1, path: true})
	}
	line, _ := t.ed.Caret()
	list := t.ed.Scopes()
	for _, i := range fold.ScopeChain(list, line, nil) {
		name := list[i].Name
		if name == "" {
			name = "_"
		}
		out = append(out, crumbSeg{label: name, scope: i, menu: true})
	}
	return out
}

// fitCrumbs shortens the segments to the width: middle segments go behind an
// ellipsis, and the last one is cut with one when it is still too long. The
// first segment goes too in a very narrow bar. It returns the segments to
// draw and the width of the last one.
func (s *state) fitCrumbs(gtx layout.Context, segs []crumbSeg, w int) ([]crumbSeg, int) {
	pad, sep := gtx.Dp(6), gtx.Dp(12)
	width := func(c crumbSeg) int { return s.textW(gtx, c.label, crumbTextSp) + 2*pad }
	total := func(l []crumbSeg) int {
		n := 0
		for i, c := range l {
			n += width(c)
			if i > 0 {
				n += sep
			}
		}
		return n
	}
	w -= gtx.Dp(8)
	if total(segs) <= w {
		return segs, 0
	}
	ell := crumbSeg{label: "…", scope: -1, more: true, menu: true}
	cur := append([]crumbSeg(nil), segs...)
	// Hide from the second segment on, keeping the first and the last.
	hide := 0
	build := func(h, dropFirst int) []crumbSeg {
		var out []crumbSeg
		e := ell
		if dropFirst > 0 {
			e.hidden = append(e.hidden, cur[0])
		}
		e.hidden = append(e.hidden, cur[1:1+h]...)
		if len(e.hidden) > 0 {
			out = append(out, e)
		}
		if dropFirst == 0 {
			out = append([]crumbSeg{cur[0]}, out...)
		}
		return append(out, cur[1+h:]...)
	}
	if len(cur) < 2 {
		return cur, max(w-2*pad, 0)
	}
	for hide = 0; hide <= len(cur)-2; hide++ {
		if l := build(hide, 0); total(l) <= w {
			return l, 0
		}
	}
	// Even first, ellipsis and last do not fit: drop the first and cut the last.
	l := build(len(cur)-2, 1)
	if len(l) == 0 {
		return cur, 0
	}
	rest := w - total(l[:len(l)-1]) - sep - 2*pad
	return l, max(rest, gtx.Dp(24))
}

// layoutCrumbBar draws the bar at the top of the body of a group, h pixels
// high, and handles its pointer and keys.
func (s *state) layoutCrumbBar(gtx layout.Context, g *group, t *tab, focused bool, h int) {
	c := &s.crumb
	w := gtx.Constraints.Max.X
	bar := image.Rect(0, 0, w, h)
	c.bar = bar
	fill(gtx, bar, tok().Base)
	fill(gtx, image.Rect(0, h-1, w, h), tok().Border)
	semOnly(gtx, bar, sem{role: roleGroup, label: s.tr.T("a11y_breadcrumbs")})

	segs, lastW := s.fitCrumbs(gtx, s.crumbSegs(t), w)
	c.segs = segs
	for len(c.hits) < len(segs) {
		c.hits = append(c.hits, new(hit))
	}
	// Keyboard focus.
	if c.want && focused {
		c.want = false
		c.sel = len(segs) - 1
		gtx.Execute(key.FocusCmd{Tag: &c.tag})
	}
	{
		st := clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops)
		event.Op(gtx.Ops, &c.tag)
		st.Pop()
	}
	c.sel = min(max(c.sel, 0), max(len(segs)-1, 0))
	fs := []event.Filter{key.FocusFilter{Target: &c.tag}}
	for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameHome, key.NameEnd, key.NameReturn, key.NameEnter, key.NameDownArrow, key.NameSpace, key.NameEscape} {
		fs = append(fs, key.Filter{Focus: &c.tag, Name: n})
	}
	open := -1
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		switch ev := ev.(type) {
		case key.FocusEvent:
			c.focus = ev.Focus
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			switch ev.Name {
			case key.NameLeftArrow:
				c.sel = max(c.sel-1, 0)
			case key.NameRightArrow:
				c.sel = min(c.sel+1, len(segs)-1)
			case key.NameHome:
				c.sel = 0
			case key.NameEnd:
				c.sel = len(segs) - 1
			case key.NameReturn, key.NameEnter, key.NameDownArrow, key.NameSpace:
				open = c.sel
			case key.NameEscape:
				c.focus = false
				s.refocus()
			}
		}
	}

	pad, sep := gtx.Dp(6), gtx.Dp(12)
	x := gtx.Dp(4)
	c.rect = c.rect[:0]
	for i, seg := range segs {
		label := seg.label
		sw := s.textW(gtx, label, crumbTextSp) + 2*pad
		if i == len(segs)-1 && lastW > 0 && sw > lastW+2*pad {
			label = s.ellipsizeW(gtx, label, crumbTextSp, lastW)
			sw = s.textW(gtx, label, crumbTextSp) + 2*pad
		}
		if i > 0 {
			chevron(gtx, image.Rect(x, 0, x+sep, h-1), false, tok().TextSecondary)
			x += sep
		}
		r := image.Rect(x, 2, min(x+sw, w), h-3)
		c.rect = append(c.rect, r)
		role := s.tr.T("a11y_crumb_scope")
		switch {
		case seg.more:
			role = s.tr.T("a11y_crumb_more")
		case seg.path && i == len(segs)-1 && seg.scope < 0 && !seg.menu:
			role = s.tr.T("a11y_crumb_file")
		case seg.path:
			role = s.tr.T("a11y_crumb_path")
		}
		d := sem{role: roleButton, label: seg.label, desc: role}
		if seg.more {
			d.label = s.tr.T("a11y_crumb_more_label")
		}
		cursor := pointer.CursorPointer
		if !seg.menu {
			cursor = pointer.CursorDefault
		}
		for _, pe := range areaS(gtx, c.hits[i], r, pointer.Press|pointer.Enter|pointer.Leave, cursor, d) {
			switch pe.Kind {
			case pointer.Enter:
				c.hover = i
				gtx.Execute(op.InvalidateCmd{})
			case pointer.Leave:
				if c.hover == i {
					c.hover = -1
					gtx.Execute(op.InvalidateCmd{})
				}
			case pointer.Press:
				c.sel = i
				open = i
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if c.hover == i && seg.menu {
			fill(gtx, r, tok().Hover)
		}
		if c.focus && c.sel == i {
			outline(gtx, r, tok().Focus)
		}
		col := tok().TextSecondary
		if i == len(segs)-1 {
			col = tok().Text
		}
		s.drawText(gtx, image.Pt(r.Min.X+pad, r.Min.Y+s.vcenter(gtx, crumbTextSp, r.Dy())), label, crumbTextSp, col, r.Dx()-pad)
		x = r.Max.X
	}
	if open >= 0 && open < len(segs) && segs[open].menu {
		s.openCrumb(t, segs[open])
	}
}

// openCrumb lists the siblings of a segment in the palette's list.
func (s *state) openCrumb(t *tab, seg crumbSeg) {
	switch {
	case seg.more:
		var items []palItem
		for _, h := range seg.hidden {
			h := h
			items = append(items, palItem{title: h.label, enabled: true, run: func() { s.openCrumb(t, h) }})
		}
		s.openRefs(s.tr.T("crumb_hint_more"), items)
	case seg.scope >= 0:
		s.openCrumbScopes(t, seg)
	default:
		s.openCrumbDir(seg.dir, seg.label)
	}
}

// openCrumbScopes lists the scopes that share the parent of a scope.
func (s *state) openCrumbScopes(t *tab, seg crumbSeg) {
	ed := t.ed
	list := ed.Scopes()
	if seg.scope >= len(list) {
		return
	}
	parent := list[seg.scope].Parent
	owner := s.tabTitle(t)
	if parent >= 0 {
		owner = list[parent].Name
	}
	var items []palItem
	cur := 0
	for i, sc := range list {
		if sc.Parent != parent || len(items) >= crumbMaxRow {
			continue
		}
		if i == seg.scope {
			cur = len(items)
		}
		start := sc.Start
		name := sc.Name
		if name == "" {
			name = "_"
		}
		items = append(items, palItem{title: name, shortcut: ":" + strconv.Itoa(start+1), enabled: true, run: func() { jumpTo(ed, start) }})
	}
	s.openRefs(s.tr.TF("crumb_hint_scope", map[string]any{"Name": owner}), items)
	s.pal.sel, s.pal.preSel = cur, cur+1
}

// jumpTo moves the caret of an editor to the start of a line.
func jumpTo(ed *view.Editor, line int) { ed.JumpToLine(line) }

// openCrumbDir lists the files and folders of a project folder, from the
// file index of quick open (built in the background, never read here).
func (s *state) openCrumbDir(dir, current string) {
	s.ensureIndex()
	idx := s.pal.idx
	title := dir
	if title == "" {
		title = s.tr.T("crumb_project_root")
	}
	hint := s.tr.TF("crumb_hint_dir", map[string]any{"Dir": title})
	if idx == nil {
		s.openRefs(hint, nil)
		return
	}
	files, done, _ := idx.Files()
	if !done {
		s.openRefs(hint, []palItem{{title: s.tr.T("palette_indexing")}})
		return
	}
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	seen := map[string]bool{}
	var dirs, names []string
	for _, f := range files {
		if !strings.HasPrefix(f, prefix) {
			continue
		}
		name, _, more := strings.Cut(f[len(prefix):], "/")
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if more {
			dirs = append(dirs, name)
		} else {
			names = append(names, name)
		}
	}
	less := func(l []string) func(a, b int) bool {
		return func(a, b int) bool { return strings.ToLower(l[a]) < strings.ToLower(l[b]) }
	}
	sort.Slice(dirs, less(dirs))
	sort.Slice(names, less(names))
	root := idx.Root
	var items []palItem
	cur := 0
	for _, d := range dirs {
		d := d
		if len(items) >= crumbMaxRow {
			break
		}
		if d == current {
			cur = len(items)
		}
		items = append(items, palItem{title: d + "/", enabled: true, run: func() { s.openCrumbDir(prefix+d, "") }})
	}
	for _, n := range names {
		n := n
		if len(items) >= crumbMaxRow {
			break
		}
		if n == current {
			cur = len(items)
		}
		items = append(items, palItem{title: n, enabled: true, run: func() { s.openPath(filepath.Join(root, filepath.FromSlash(prefix+n))) }})
	}
	s.openRefs(hint, items)
	s.pal.sel, s.pal.preSel = cur, cur+1
}

// crumbHeight is the height of the bar for a tab: 0 when it is off, in a
// window too short for it, or the tab has no text.
func (s *state) crumbHeight(gtx layout.Context, t *tab) int {
	if !s.crumb.barOn || t == nil || t.od == nil || t.ed == nil {
		return 0
	}
	h := gtx.Dp(crumbBarDp)
	if gtx.Constraints.Max.Y < 6*h {
		return 0
	}
	return h
}

// layoutEditor draws the editor of a tab with the breadcrumb bar above it.
func (s *state) layoutEditor(gtx layout.Context, g *group, t *tab, focused bool) {
	h := s.crumbHeight(gtx, t)
	if h == 0 {
		s.crumb.bar, s.crumb.segs = image.Rectangle{}, nil
		t.ed.Layout(gtx)
		return
	}
	s.layoutCrumbBar(gtx, g, t, focused, h)
	max := gtx.Constraints.Max
	defer op.Offset(image.Pt(0, h)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(max.X, max.Y-h)}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(max.X, max.Y-h))
	g.bodyDy += h // menus opened from the editor sit under the bar
	t.ed.Layout(gtx)
}

// setStickyScroll turns sticky scroll on or off in every view; save writes
// the choice to the settings file.
func (s *state) setStickyScroll(on, save bool) {
	s.crumb.stickyOn = on
	for _, od := range s.docs {
		od.ed.SetSticky(on)
	}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.ed != nil {
				t.ed.SetSticky(on)
			}
		}
	}
	if !save || s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Editor.StickyScroll = on }, func() error { return settings.SetEditorStickyScroll(path, on) },
		func() { s.setStickyScroll(!on, false) }, nil)
}

// setBreadcrumbs shows or hides the breadcrumb bar.
func (s *state) setBreadcrumbs(on, save bool) {
	s.crumb.barOn = on
	if !on {
		s.crumb.focus, s.crumb.want = false, false
	}
	if !save || s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Editor.Breadcrumbs = on }, func() error { return settings.SetEditorBreadcrumbs(path, on) },
		func() { s.setBreadcrumbs(!on, false) }, nil)
}

// focusBreadcrumbs puts the keyboard on the bar; a hidden bar is shown.
func (s *state) focusBreadcrumbs() {
	if !s.crumb.barOn {
		s.setBreadcrumbs(true, true)
	}
	s.crumb.want = true
}
