package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/editor/document"
	"pagezero/internal/editor/view"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/localhist"
	"pagezero/internal/ui/gfxed"
	"pagezero/internal/ui/motion"
)

// The editor area is a grid of at most 2×2 groups. Every group has its own
// tabs; a tab is a code document (with its own view of the shared buffer) or
// a graphics editor. The first tab of a document uses openDoc.ed; another
// group showing the same document gets a view of its own, so the caret and
// scroll position are separate while the text and the undo history are shared.

// tab is one tab of a group.
type tab struct {
	od *openDoc      // a code tab
	ed *view.Editor  // its view of od
	gt *gfxTab       // a graphics tab (od is nil)
	gv *gfxed.Editor // its view of gt: gt.ed, or a fork of it in another group
	dt *diskTab      // a disk image or tape (od is nil)
	bt *binTab       // a hex or disassembly tab (od is nil)
}

func (t *tab) modified() bool {
	if t.dt != nil {
		return t.dt.modified()
	}
	if t.bt != nil {
		return t.bt.doc.Modified()
	}
	if t.gt != nil {
		if t.gt.bin != nil {
			return t.gt.ed.Modified()
		}
		return t.gt.link == nil && (t.gt.ed.Modified() || t.gt.ed.File.Path == "")
	}
	return t.od.doc.Buf.Modified()
}

func (s *state) tabTitle(t *tab) string {
	if t.dt != nil {
		return filepath.Base(t.dt.path)
	}
	if t.bt != nil {
		return t.bt.title()
	}
	if t.gt != nil {
		n := t.gt.ed.Name
		if n == "" {
			n = "?"
		}
		return n
	}
	n := t.od.doc.Name()
	if t.od.title != "" {
		n = t.od.title
	}
	if n == "" {
		n = s.tr.T("untitled")
	}
	if t.od.ext.gone {
		n += s.tr.T("ext_tab_deleted")
	}
	return n
}

// path is the file of the tab, or "".
func (t *tab) path() string {
	if t.dt != nil {
		return t.dt.path
	}
	if t.bt != nil {
		return t.bt.doc.Path
	}
	if t.gt != nil {
		if t.gt.link == nil && t.gt.bin == nil {
			return t.gt.ed.File.Path
		}
		return ""
	}
	return t.od.doc.Path
}

// group is a set of tabs shown together.
type group struct {
	tabs   []*tab
	active int
	// mru is the tabs, the most recently shown first (Ctrl+Tab); mruAt is
	// the time of the last Ctrl+Tab step and mruIdx the place it reached.
	mru    []*tab
	mruAt  time.Time
	mruIdx int

	// Where the body of the group was drawn: the window position of the group
	// and the height of its tab strip, for menus opened from the editor.
	orgPx  image.Point
	bodyDy int
	sizePx image.Point

	// For the tab strip.
	hits []*hit
	// Strip scrolling: pixels scrolled, the tab last brought into view, and
	// the arrows at the ends.
	scroll         int
	scrollShown    *tab
	arrowL, arrowR hit
	rects          []image.Rectangle // tabs as last drawn, in strip coordinates
	closeAt        []int             // x of the close button of each tab, in strip coordinates
	bodyTag        hit
	hover          int  // 1-based index of the tab under the pointer; 0 for none
	dragging       bool // a tab is being dragged
	// ind is the mark of the shown tab, which slides to the next one.
	ind motion.Span
	// A tab being dragged to a new place.
	drag struct {
		tab, to int
		moved   bool
		startX  float32
	}
}

func (g *group) cur() *tab {
	if g.active < 0 || g.active >= len(g.tabs) {
		return nil
	}
	return g.tabs[g.active]
}

func (g *group) indexOfDoc(od *openDoc) int {
	for i, t := range g.tabs {
		if t.od == od {
			return i
		}
	}
	return -1
}

func (g *group) indexOfDisk(m *diskModel) int {
	for i, t := range g.tabs {
		if t.dt != nil && t.dt.diskModel == m {
			return i
		}
	}
	return -1
}

func (g *group) indexOfGfx(gt *gfxTab) int {
	for i, t := range g.tabs {
		if t.gt == gt {
			return i
		}
	}
	return -1
}

// grid is the layout of the groups.
type grid struct {
	rows     [][]*group
	rowRatio float64    // height of the first row
	colRatio [2]float64 // width of the first group of each row
	fr, fc   int        // the focused group

	vbar [2]splitter // between the groups of a row
	hbar splitter    // between the rows
}

func newGrid() grid {
	return grid{rows: [][]*group{{{}}}, rowRatio: 0.5, colRatio: [2]float64{0.5, 0.5}}
}

func (s *state) fgroup() *group { return s.grid.rows[s.grid.fr][s.grid.fc] }

func (s *state) groups() []*group {
	var out []*group
	for _, r := range s.grid.rows {
		out = append(out, r...)
	}
	return out
}

func (s *state) groupCount() int {
	n := 0
	for _, r := range s.grid.rows {
		n += len(r)
	}
	return n
}

// locate returns the row and column of g, or -1.
func (s *state) locate(g *group) (int, int) {
	for r, row := range s.grid.rows {
		for c, x := range row {
			if x == g {
				return r, c
			}
		}
	}
	return -1, -1
}

// focusGroup makes g the group keys go to.
func (s *state) focusGroup(g *group) {
	r, c := s.locate(g)
	if r < 0 {
		return
	}
	if s.grid.fr != r || s.grid.fc != c {
		s.grid.fr, s.grid.fc = r, c
		s.touch()
	}
	s.syncCur()
}

// syncCur makes the fields that name the code being edited (cur, doc, ed,
// gfx.cur) follow the active tab of the focused group. The graphics tab
// being shown is gfx.cur; while one is, cur is still the last code document.
func (s *state) syncCur() {
	t := s.fgroup().cur()
	if t == nil {
		return
	}
	if t.dt != nil {
		s.disk.cur = t.dt
		s.disk.focusReq = true
		return
	}
	s.disk.cur = nil
	if t.gt != nil {
		s.gfx.focusReq = true
		return
	}
	if t.bt != nil {
		s.binReq = true
		return
	}
	s.cur, s.doc, s.ed = t.od, t.od.doc, t.ed
	s.focus = true
}

// newView makes a view of a document's buffer.
func (s *state) newView(od *openDoc) *view.Editor {
	e := s.newEditor(od)
	e.Marks = func(line int) view.Mark { return s.markFor(od, line) }
	e.Bookmark = func(line int) bool { return s.bookmarkAt(od, line) }
	return e
}

// viewFor returns the view a new tab of od in group g should use: the main
// one when no other tab has it.
func (s *state) viewFor(od *openDoc) *view.Editor {
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od && t.ed == od.ed {
				return s.newView(od)
			}
		}
	}
	return od.ed
}

// tabStatus is a status message about the tab that is shown now (what an
// import or a conversion did): it goes when another tab is shown, so it does
// not read as a message about that one (audit 60c, B4).
func (s *state) tabStatus(text string) {
	s.status, s.tabMsg = text, text
}

// dropTabStatus clears the message of tabStatus if it is still the status.
func (s *state) dropTabStatus() {
	if s.tabMsg != "" && s.status == s.tabMsg {
		s.status = ""
	}
	s.tabMsg = ""
}

// activate makes tab i the shown tab of g and focuses g.
func (s *state) activate(g *group, i int) {
	if i < 0 || i >= len(g.tabs) {
		return
	}
	if g.active != i || s.gfx.imp != nil {
		s.gfx.imp = nil
	}
	if g.active != i {
		s.dropTabStatus()
	}
	g.active = i
	if !s.mruWalking {
		g.touchMRU(g.tabs[i])
	}
	s.focusGroup(g)
	s.touch()
}

// touchMRU moves t to the front of the recent tabs.
func (g *group) touchMRU(t *tab) {
	g.mruSync()
	out := make([]*tab, 0, len(g.mru)+1)
	out = append(out, t)
	for _, o := range g.mru {
		if o != t {
			out = append(out, o)
		}
	}
	g.mru = out
}

// mruSync drops closed tabs from the recent list and adds tabs it lacks at
// the end, in tab order.
func (g *group) mruSync() {
	in := make(map[*tab]bool, len(g.tabs))
	for _, t := range g.tabs {
		in[t] = true
	}
	out := g.mru[:0]
	seen := make(map[*tab]bool, len(g.tabs))
	for _, t := range g.mru {
		if in[t] && !seen[t] {
			out = append(out, t)
			seen[t] = true
		}
	}
	for _, t := range g.tabs {
		if !seen[t] {
			out = append(out, t)
		}
	}
	g.mru = out
}

// mruWalkWindow is how long a Ctrl+Tab press goes on from the last one: the
// presses of one hold of Ctrl walk deeper into the recent tabs.
const mruWalkWindow = 900 * time.Millisecond

// stepMRU is Ctrl+Tab (dir 1) and Ctrl+Shift+Tab (dir -1): a press goes to
// the previously shown tab; presses in quick succession go further back (or
// forward again) without changing the order until the walk ends.
func (s *state) stepMRU(dir int) {
	g := s.fgroup()
	if len(g.tabs) < 2 {
		return
	}
	now := time.Now()
	// A walk goes on while Ctrl is held (the switcher shows) or, when the
	// window does not report Ctrl, within mruWalkWindow of the last press.
	live := !g.mruAt.IsZero() && (s.mruSw.on && s.mruSw.ctrl || now.Sub(g.mruAt) <= mruWalkWindow)
	if g.active >= 0 && g.active < len(g.tabs) && !live {
		g.mruSync()
		g.touchMRU(g.tabs[g.active])
		g.mruIdx = 0
		s.mruSw.steps = 0
		s.mruSw.since = now
	} else {
		g.mruSync()
	}
	n := len(g.mru)
	g.mruIdx = ((g.mruIdx+dir)%n + n) % n
	g.mruAt = now
	s.mruSw.on, s.mruSw.g = true, g
	s.mruSw.steps++
	target := g.mru[g.mruIdx]
	for i, t := range g.tabs {
		if t == target {
			s.mruWalking = true
			s.activate(g, i)
			s.mruWalking = false
			return
		}
	}
}

// stepTabOrder shows the next (dir 1) or previous (dir -1) tab of the focused
// group in the order of the tab strip, wrapping around.
func (s *state) stepTabOrder(dir int) {
	if s.stepResultTab(dir) {
		return // the keyboard is in the result area: its tabs step
	}
	g := s.fgroup()
	n := len(g.tabs)
	if n < 2 || g.active < 0 || g.active >= n {
		return
	}
	s.activate(g, ((g.active+dir)%n+n)%n)
}

// insertTab adds a tab after the active one and makes it the shown one.
func (s *state) insertTab(g *group, t *tab) {
	at := len(g.tabs)
	if g.active >= 0 && g.active < len(g.tabs) {
		at = g.active + 1
	}
	g.tabs = append(g.tabs, nil)
	copy(g.tabs[at+1:], g.tabs[at:])
	g.tabs[at] = t
	s.gfx.imp = nil
	g.active = at
	g.touchMRU(t)
	s.focusGroup(g)
	s.touch()
}

// show makes od the document being edited: its tab in the focused group, or
// in the group that has it, or a new tab in the focused group.
func (s *state) show(od *openDoc) {
	g := s.fgroup()
	if i := g.indexOfDoc(od); i >= 0 {
		s.activate(g, i)
		return
	}
	for _, o := range s.groups() {
		if i := o.indexOfDoc(od); i >= 0 {
			s.activate(o, i)
			return
		}
	}
	s.insertTab(g, &tab{od: od, ed: s.viewFor(od)})
}

// showGfx shows a graphics editor, in the group that has it or the focused one.
func (s *state) showGfx(t *gfxTab) {
	for _, g := range s.groups() {
		if i := g.indexOfGfx(t); i >= 0 {
			s.activate(g, i)
			return
		}
	}
	s.insertTab(s.fgroup(), &tab{gt: t, gv: s.gfxViewFor(t)})
}

// gfxViewFor returns the view a new tab of t should use: the asset's own
// editor when no tab shows it, else a fork with a state of its own, so the
// same asset can be open in two groups, each with its own tool, zoom and
// input over the one model.
func (s *state) gfxViewFor(t *gfxTab) *gfxed.Editor {
	for _, g := range s.groups() {
		for _, x := range g.tabs {
			if x.gt == t && x.gv == t.ed {
				return t.ed.Fork()
			}
		}
	}
	return t.ed
}

// groupAt returns the group whose area holds the window point p, or nil.
func (s *state) groupAt(p image.Point) *group {
	for _, g := range s.groups() {
		if g.sizePx.X > 0 && p.In(image.Rectangle{Min: g.orgPx, Max: g.orgPx.Add(g.sizePx)}) {
			return g
		}
	}
	return nil
}

// showTabIn shows the asset of tab t in group g too: a new view of a graphics
// editor or of a document, or the tab it already has there.
func (s *state) showTabIn(g *group, t *tab) {
	switch {
	case t.gt != nil:
		if i := g.indexOfGfx(t.gt); i >= 0 {
			s.activate(g, i)
			return
		}
		s.insertTab(g, &tab{gt: t.gt, gv: s.gfxViewFor(t.gt)})
	case t.od != nil:
		if i := g.indexOfDoc(t.od); i >= 0 {
			s.activate(g, i)
			return
		}
		s.insertTab(g, &tab{od: t.od, ed: s.viewFor(t.od)})
	}
}

// openGfxIn opens a second view of a graphics asset in group g.
func (s *state) openGfxIn(g *group, t *gfxTab) { s.showTabIn(g, &tab{gt: t}) }

// showCode goes back to code: od, in the focused group.
func (s *state) showCode(od *openDoc) { s.show(od) }

// nextTab moves to the next (or previous) tab of the focused group.
func (s *state) stepTab(delta int) {
	g := s.fgroup()
	n := len(g.tabs)
	if n < 2 {
		return
	}
	s.activate(g, ((g.active+delta)%n+n)%n)
}

// nextTab is the old graphics command: the next tab.
func (s *state) nextTab() { s.stepTab(1) }

// ---- closing ----

// tabsOf counts the tabs that show od.
func (s *state) tabsOf(od *openDoc) int {
	n := 0
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od {
				n++
			}
		}
	}
	return n
}

// needsSave is true when closing the tab would lose work.
func (s *state) needsSave(t *tab) bool {
	if t.dt != nil {
		return t.dt.modified() && t.dt.viewCount() == 1
	}
	if t.bt != nil {
		return t.bt.doc.Modified()
	}
	if t.gt != nil {
		return t.modified()
	}
	return t.od.doc.Buf.Modified() && s.tabsOf(t.od) == 1
}

// closeTab closes tab i of g, asking first when work would be lost.
func (s *state) closeTab(g *group, i int) {
	if i < 0 || i >= len(g.tabs) {
		return
	}
	t := g.tabs[i]
	if !s.needsSave(t) {
		s.dropTab(g, i)
		return
	}
	name := s.tabTitle(t)
	closeIt := func() {
		if j := indexOfTab(g, t); j >= 0 {
			s.dropTab(g, j)
		}
	}
	msg := s.tr.TF("modal_unsaved_close_off", map[string]any{"Name": name})
	if t.od != nil && s.histKeepsDoc(t.od) {
		msg = s.tr.TF("modal_unsaved_close", map[string]any{"Name": name})
	}
	s.showModal(s.tr.T("modal_unsaved_title"), msg,
		modalBtn{label: s.tr.T("btn_save"), def: true, act: func() {
			s.extResume(func() {
				switch {
				case !s.needsSave(t):
					closeIt()
				case t.od != nil && t.od.doc.Path == "":
					s.saveAsDoc(t.od, closeIt) // Cancel there keeps the tab
				case t.gt != nil && t.gt.link == nil && t.gt.bin == nil && t.gt.ed.File.Path == "":
					s.askSaveGfxAs(t.gt, closeIt)
				case s.saveTab(t):
					closeIt()
				}
			})
		}},
		modalBtn{label: s.tr.T("btn_dont_save"), danger: true, act: func() {
			if t.od != nil && s.tabsOf(t.od) == 1 {
				s.histKeepBuffer(t.od, localhist.ActionDiscard)
			}
			if j := indexOfTab(g, t); j >= 0 {
				s.dropTab(g, j)
			}
		}},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true},
	)
}

func indexOfTab(g *group, t *tab) int {
	for i, x := range g.tabs {
		if x == t {
			return i
		}
	}
	return -1
}

// closeActive closes the shown tab of the focused group.
func (s *state) closeActive() {
	g := s.fgroup()
	s.closeTab(g, g.active)
}

// dropTab removes a tab without asking.
func (s *state) dropTab(g *group, i int) {
	t := g.tabs[i]
	g.tabs = append(g.tabs[:i:i], g.tabs[i+1:]...)
	g.mruSync() // a closed tab must not stay reachable from the recent list
	switch {
	case g.active > i, g.active >= len(g.tabs):
		g.active--
	}
	g.active = max(g.active, 0)
	switch {
	case t.bt != nil:
		// nothing to release: the bytes go with the tab
	case t.dt != nil:
		s.dropDisk(t.dt)
	case t.gt != nil:
		s.dropGfx(t.gt)
	default:
		s.dropDocView(t)
	}
	s.afterTabsChanged(g)
}

// closeLinks stops every graphics link from following its buffer.
func (s *state) closeLinks() {
	for _, t := range s.gfx.tabs {
		t.link.close()
	}
}

// dropGfx forgets a graphics editor that has no tab any more.
func (s *state) dropGfx(gt *gfxTab) {
	for _, g := range s.groups() {
		if g.indexOfGfx(gt) >= 0 {
			return
		}
	}
	gt.link.close()
	for i, x := range s.gfx.tabs {
		if x == gt {
			s.gfx.tabs = append(s.gfx.tabs[:i:i], s.gfx.tabs[i+1:]...)
			break
		}
	}
	if s.curGfx() == gt {
	}
}

// dropDocView deals with a code tab that went away: the document is dropped
// with its last tab, and another tab becomes its main view.
func (s *state) dropDocView(t *tab) {
	od := t.od
	t.ed.Close()
	if s.tabsOf(od) > 0 {
		if t.ed == od.ed {
			for _, g := range s.groups() {
				for _, x := range g.tabs {
					if x.od == od {
						x.ed.CopyExec(od.ed)
						od.ed = x.ed
						return
					}
				}
			}
		}
		return
	}
	if s.execDoc == od {
		s.execDoc = nil
	}
	if s.execHostDoc == od {
		s.execHostDoc = nil
	}
	od.free()
	s.forgetDoc(od)
	for i, d := range s.docs {
		if d == od {
			s.docs = append(s.docs[:i:i], s.docs[i+1:]...)
			break
		}
	}
}

// afterTabsChanged repairs the grid after a tab was removed: an empty group
// goes away, and there is always a tab to show.
func (s *state) afterTabsChanged(g *group) {
	if len(g.tabs) == 0 && s.groupCount() > 1 {
		s.removeGroup(g)
	}
	if s.totalTabs() == 0 {
		od := s.add(document.New())
		s.insertTab(s.fgroup(), &tab{od: od, ed: od.ed})
	}
	if s.fgroup().cur() == nil {
		for _, o := range s.groups() {
			if o.cur() != nil {
				s.focusGroup(o)
				break
			}
		}
	}
	if len(s.docs) == 0 || s.cur == nil || !s.hasDoc(s.cur) {
		// Only graphics editors are left: keep a document for the code.
		var od *openDoc
		if len(s.docs) > 0 {
			od = s.docs[0]
		} else {
			od = s.add(document.New())
		}
		s.cur, s.doc, s.ed = od, od.doc, od.ed
	}
	s.syncCur()
	s.touch()
}

func (s *state) hasDoc(od *openDoc) bool {
	for _, d := range s.docs {
		if d == od {
			return true
		}
	}
	return false
}

func (s *state) totalTabs() int {
	n := 0
	for _, g := range s.groups() {
		n += len(g.tabs)
	}
	return n
}

// closeGfx closes a graphics tab, asking when its work would be lost.
func (s *state) closeGfx(t *gfxTab) {
	if t == nil {
		return
	}
	for _, g := range s.groups() {
		if i := g.indexOfGfx(t); i >= 0 {
			s.closeTab(g, i)
			return
		}
	}
}

// closePath closes without asking the tabs of a file or of a folder's files
// that was deleted.
func (s *state) closePath(p string) {
	key := ide.PathKey(p)
	under := func(q string) bool {
		k := ide.PathKey(q)
		return k == key || strings.HasPrefix(k, key+string(filepath.Separator))
	}
	for again := true; again; {
		again = false
		for _, g := range s.groups() {
			for i, t := range g.tabs {
				if q := t.path(); q != "" && under(q) {
					s.dropTab(g, i)
					again = true
					break
				}
			}
			if again {
				break
			}
		}
	}
	for i := 0; i < len(s.docs); i++ {
		if d := s.docs[i]; d.doc.Path != "" && under(d.doc.Path) && s.tabsOf(d) == 0 {
			d.free()
			s.forgetDoc(d)
			s.docs = append(s.docs[:i:i], s.docs[i+1:]...)
			i--
		}
	}
}

// renamePath is the one rename event: every holder of a file path follows a
// rename or a move of a file or folder from one path to another (see
// pathHolders). Undo of a move comes here too, with the two paths swapped.
func (s *state) renamePath(from, to string) {
	s.followWarn = ""
	for _, h := range s.pathHolders() {
		h.follow(from, to)
	}
}

// closeAllTabs closes every tab, asking once about unsaved work.
func (s *state) closeAllTabs() {
	s.askUnsaved(func() {
		s.closeViews()
		for _, g := range s.groups() {
			g.tabs, g.mru = nil, nil
		}
		s.closeLinks()
		s.gfx.tabs, s.gfx.imp = nil, nil
		s.disk.models, s.disk.cur = nil, nil
		s.cleanRunDir()
		s.docs = nil
		s.buildSq.docs, s.as.docs, s.as.snaps = nil, nil, nil
		s.execDoc, s.execHostDoc = nil, nil
		for len(s.grid.rows) > 1 || len(s.grid.rows[0]) > 1 {
			s.removeGroup(s.groups()[len(s.groups())-1])
		}
		s.cur = nil
		s.afterTabsChanged(s.fgroup())
	})
}

// unsavedDirty lists the work with unsaved changes.
func (s *state) unsavedDirty() []unsavedWork {
	var out []unsavedWork
	for _, w := range s.unsavedItems() {
		if w.Dirty() {
			out = append(out, w)
		}
	}
	return out
}

// unsavedNames lists the names of the work with unsaved changes.
func (s *state) unsavedNames() []string { return workNames(s.unsavedDirty()) }

// workNames names the items now. Items with the same name are told apart by
// the shortest folder suffix that differs: "main.asm (src)", "main.asm (lib)".
func workNames(items []unsavedWork) []string {
	names := make([]string, len(items))
	count := map[string]int{}
	for i, w := range items {
		names[i] = w.Name()
		count[names[i]]++
	}
	for i, w := range items {
		pw, ok := w.(interface{ Path() string })
		if count[names[i]] < 2 || !ok || pw.Path() == "" {
			continue
		}
		var others []string
		for j, x := range items {
			if px, ok := x.(interface{ Path() string }); ok && j != i && names[j] == names[i] && px.Path() != "" {
				others = append(others, px.Path())
			}
		}
		if sfx := distinguishingSuffix(pw.Path(), others); sfx != "" {
			names[i] += " (" + sfx + ")"
		}
	}
	return names
}

// distinguishingSuffix is the shortest run of the folders of path (nearest
// first, joined by "/") that no path in others ends with; "" when there is
// none.
func distinguishingSuffix(path string, others []string) string {
	parts := splitDirs(path)
	for k := 1; k <= len(parts); k++ {
		mine := strings.Join(parts[len(parts)-k:], "/")
		clash := false
		for _, o := range others {
			op := splitDirs(o)
			if len(op) >= k && strings.Join(op[len(op)-k:], "/") == mine {
				clash = true
				break
			}
		}
		if !clash {
			return mine
		}
	}
	return ""
}

// splitDirs is the folder names of a file path, outermost first (either
// separator, so a Windows path splits on any system).
func splitDirs(path string) []string {
	f := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(f) == 0 {
		return nil
	}
	return f[:len(f)-1]
}

// unsavedMessage is the question text for n unsaved files named in list:
// one file gets its own singular wording, several get the count. kept adds
// that "Don't Save" leaves the text in local history.
func unsavedMessage(tr *i18n.Localizer, n int, list string, kept bool) string {
	args := map[string]any{"N": n, "Names": list}
	switch {
	case n == 1 && kept:
		return tr.TF("modal_unsaved_one", args)
	case n == 1:
		return tr.TF("modal_unsaved_one_off", args)
	case kept:
		return tr.TF("modal_unsaved_many", args)
	}
	return tr.TF("modal_unsaved_many_off", args)
}

// histKeepsDoc says whether discarding the unsaved text of od leaves a copy
// in the local history: the document has a file, and the history is on and
// the text not over the cap.
func (s *state) histKeepsDoc(od *openDoc) bool {
	return od.doc.Path != "" && s.histKeeps(od)
}

// keepDiscarded puts the unsaved text of the dirty documents among items in
// the local history, before "Don't Save" drops it.
func (s *state) keepDiscarded(items []unsavedWork) {
	for _, w := range items {
		if dw, ok := w.(docWork); ok {
			s.histKeepBuffer(dw.od, localhist.ActionDiscard)
		}
	}
}

// askUnsaved runs then at once when nothing is unsaved; otherwise it asks:
// save all, discard, or cancel.
func (s *state) askUnsaved(then func()) {
	items := s.unsavedDirty()
	names := workNames(items)
	if len(names) == 0 {
		then()
		return
	}
	kept := true // only a text document with a file is kept: say so when all are
	for _, w := range items {
		if dw, ok := w.(docWork); !ok || !s.histKeepsDoc(dw.od) {
			kept = false
		}
	}
	list := strings.Join(names[:min(len(names), 6)], ", ")
	if len(names) > 6 {
		list += ", …"
	}
	s.showModal(s.tr.T("modal_unsaved_title"), unsavedMessage(s.tr, len(names), list, kept),
		modalBtn{label: s.tr.T("btn_save_all"), def: true, act: func() {
			s.extResume(func() { s.saveAllNamed(then) })
		}},
		modalBtn{label: s.tr.T("btn_dont_save"), danger: true, act: func() {
			s.keepDiscarded(items)
			then()
		}},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true},
	)
}

// saveAllNamed is Save All for a flow that goes on after it (quit, close all):
// it saves every file with a path, then opens Save As for each new file
// without one, in turn; when all are saved, then runs. A question, an error or
// a cancelled Save As stops the flow and leaves the rest as it is.
func (s *state) saveAllNamed(then func()) {
	if !s.saveAll() {
		return
	}
	resume := func() { s.extResume(func() { s.saveAllNamed(then) }) }
	for _, w := range s.unsavedItems() {
		if w.Dirty() && !w.Save(resume) {
			return
		}
	}
	if len(s.unsavedNames()) == 0 {
		then()
	}
}

// ---- splitting ----

// splitFocused opens a new group beside (right) or below the focused one,
// showing the same document. It reports false when the layout is full.
func (s *state) splitFocused(right bool) bool {
	return s.splitWith(right, nil, false)
}

// splitWith is splitFocused with the document the new group shows: od, or
// the one of the focused group when od is nil. keepFocus leaves the keyboard
// in the group that was focused.
func (s *state) splitWith(right bool, od *openDoc, keepFocus bool) bool {
	if s.groupCount() >= 4 {
		s.status = s.tr.T("status_split_full")
		return false
	}
	g := s.fgroup()
	if right && len(s.grid.rows[s.grid.fr]) >= 2 || !right && len(s.grid.rows) >= 2 {
		s.status = s.tr.T("status_split_full")
		return false
	}
	// The new group shows the code of the focused one (a graphics editor is
	// only in one place).
	if od == nil {
		od = s.cur
		if t := g.cur(); t != nil && t.od != nil {
			od = t.od
		}
	}
	ng := &group{}
	if t := g.cur(); t != nil && t.dt != nil {
		ng.tabs = []*tab{{dt: t.dt.diskModel.newView()}}
	} else {
		ng.tabs = []*tab{{od: od, ed: s.viewFor(od)}}
		if t := g.cur(); t != nil && t.od == od && t.ed != nil {
			ng.tabs[0].ed.SetWrap(t.ed.Wrap()) // the new view wraps as the one it came from
		}
	}
	if right {
		row := s.grid.rows[s.grid.fr]
		s.grid.rows[s.grid.fr] = append(row[:s.grid.fc+1:s.grid.fc+1], append([]*group{ng}, row[s.grid.fc+1:]...)...)
		s.grid.colRatio[s.grid.fr] = 0.5
		s.grid.fc++
	} else {
		s.grid.rows = append(s.grid.rows, []*group{ng})
		s.grid.rowRatio = 0.5
		s.grid.fr, s.grid.fc = len(s.grid.rows)-1, 0
	}
	if keepFocus {
		s.focusGroup(g)
	}
	s.syncCur()
	s.touch()
	return true
}

// removeGroup takes a group out of the grid. Its tabs must be gone or moved.
func (s *state) removeGroup(g *group) {
	r, c := s.locate(g)
	if r < 0 || s.groupCount() < 2 {
		return
	}
	row := s.grid.rows[r]
	row = append(row[:c:c], row[c+1:]...)
	if len(row) == 0 {
		s.grid.rows = append(s.grid.rows[:r:r], s.grid.rows[r+1:]...)
	} else {
		s.grid.rows[r] = row
	}
	s.grid.fr = min(s.grid.fr, len(s.grid.rows)-1)
	if s.grid.fr == r || s.grid.fr >= len(s.grid.rows) {
		s.grid.fr = min(r, len(s.grid.rows)-1)
	}
	s.grid.fc = min(s.grid.fc, len(s.grid.rows[s.grid.fr])-1)
	s.touch()
}

// closeGroup merges the focused group's tabs into a neighbour and removes it.
func (s *state) closeGroup() {
	if s.groupCount() < 2 {
		return
	}
	g := s.fgroup()
	all := s.groups()
	var target *group
	for i, o := range all {
		if o == g {
			target = all[(i+1)%len(all)]
			if i > 0 {
				target = all[i-1]
			}
		}
	}
	tabs := g.tabs
	g.tabs, g.mru = nil, nil
	for _, t := range tabs {
		dup := false
		switch {
		case t.od != nil:
			dup = target.indexOfDoc(t.od) >= 0
		case t.gt != nil:
			dup = target.indexOfGfx(t.gt) >= 0
		case t.dt != nil:
			dup = target.indexOfDisk(t.dt.diskModel) >= 0
		}
		if dup {
			switch {
			case t.od != nil:
				s.dropDocView(t)
			case t.dt != nil:
				s.dropDisk(t.dt)
			}
			continue
		}
		target.tabs = append(target.tabs, t)
	}
	s.removeGroup(g)
	if target.cur() == nil && len(target.tabs) > 0 {
		target.active = 0
	}
	s.focusGroup(target)
	s.afterTabsChanged(target)
}

// focusNth focuses the n-th group (0-based), if there is one.
func (s *state) focusNth(n int) {
	if all := s.groups(); n >= 0 && n < len(all) {
		s.focusGroup(all[n])
		s.refocus()
	}
}

// refocus asks for the keyboard focus to go back to the editor.
func (s *state) refocus() {
	if t := s.fgroup().cur(); t != nil && t.dt != nil {
		s.disk.focusReq = true
		return
	}
	if t := s.fgroup().cur(); t != nil && t.gt != nil {
		s.gfx.focusReq = true
		return
	}
	if t := s.fgroup().cur(); t != nil && t.bt != nil {
		s.binReq = true
		return
	}
	s.focus = true
}

// ---- opening files ----

// openPath opens a file the user chose: a graphics file in its editor, any
// other file as text. It reports whether a tab was shown.
func (s *state) openPath(path string) bool {
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": path, "Err": s.osErrText(err)})
		return false
	}
	if st.IsDir() {
		return false
	}
	s.noteFileBackups(path)
	if isDiskPath(path) {
		return s.openDisk(path)
	}
	if s.isGfxArg(path) {
		s.openGfxFile(path)
		return true
	}
	if isSIDFile(path) {
		// A tune is played, not edited: the SID panel takes it.
		if s.sidOpen(path, 0) {
			s.recordRecent(path, false)
			return true
		}
		return false
	}
	if isPRGFile(path) {
		return s.openPRG(path)
	}
	od, err := s.openFile(path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": filepath.Base(path), "Err": s.osErrText(err)})
		return false
	}
	s.replacePristine(od)
	s.show(od)
	s.recordRecent(path, false)
	return true
}

// replacePristine drops an empty, untouched Untitled document that is the
// only thing open, so the first real file does not sit beside it.
func (s *state) replacePristine(next *openDoc) {
	if s.totalTabs() != 1 {
		return
	}
	g := s.fgroup()
	t := g.cur()
	if t == nil || t.od == nil || t.od == next || t.od.doc.Path != "" || t.od.doc.Buf.Modified() || t.od.doc.Buf.Len() != 0 {
		return
	}
	g.tabs, g.mru = nil, nil
	s.dropDocView(t)
	g.active = 0
}

// openTabMenu opens the context menu of a tab at a window position.
func (s *state) openTabMenu(g *group, i int, at image.Point) {
	s.openContext(s.tabMenuItems(g, i), at)
}

// tabMenuItems are the rows of the context menu of tab i of a group: the
// ways to close tabs, the split commands, and the path of the file.
func (s *state) tabMenuItems(g *group, i int) []menuItem {
	t := g.tabs[i]
	path := t.path()
	saved := 0
	for _, o := range g.tabs {
		if !s.needsSave(o) {
			saved++
		}
	}
	return []menuItem{
		{label: s.tr.T("tab_close"), act: func() {
			if j := indexOfTab(g, t); j >= 0 {
				s.closeTab(g, j)
			}
		}},
		{label: s.tr.T("tab_close_others"), disabled: len(g.tabs) < 2, act: func() {
			for _, o := range append([]*tab(nil), g.tabs...) {
				if o != t {
					if j := indexOfTab(g, o); j >= 0 {
						s.closeTab(g, j)
					}
				}
			}
		}},
		{label: s.tr.T("tab_close_right"), disabled: i >= len(g.tabs)-1, act: func() {
			j := indexOfTab(g, t)
			if j < 0 {
				return
			}
			for _, o := range append([]*tab(nil), g.tabs[j+1:]...) {
				if k := indexOfTab(g, o); k >= 0 {
					s.closeTab(g, k)
				}
			}
		}},
		{label: s.tr.T("tab_close_saved"), disabled: saved == 0, act: func() {
			// Tabs with nothing to save: no question is asked.
			for _, o := range append([]*tab(nil), g.tabs...) {
				if s.needsSave(o) {
					continue
				}
				if k := indexOfTab(g, o); k >= 0 {
					s.dropTab(g, k)
				}
			}
		}},
		{sep: true},
		{cmd: ide.CmdViewSplitRight}, {cmd: ide.CmdViewSplitDown},
		{sep: true},
		{cmd: ide.CmdFileLocalHistory},
		s.tabDriveCodeItem(g, i),
		{sep: true},
		{label: s.tr.T("explorer_copy_path"), disabled: path == "", act: func() { s.copyPath(path) }},
		{label: s.tr.T("explorer_reveal"), disabled: path == "", act: func() {
			s.revealPath(path)
		}},
	}
}

// moveMarks makes the bookmarks and the line breakpoints follow a rename or a
// move of a file or folder. Their keys are project-relative; those of files
// outside the project are absolute paths with slashes.
func (s *state) moveMarks(from, to string) {
	if p := s.ws.Project; p != nil {
		rf, ok1 := p.Rel(from)
		rt, ok2 := p.Rel(to)
		if ok1 && ok2 {
			s.ctl.Bookmarks.MoveFiles(rf, rt)
			s.ctl.Breakpoints.MoveFiles(rf, rt)
		}
	}
	s.ctl.Bookmarks.MoveFiles(filepath.ToSlash(from), filepath.ToSlash(to))
}
