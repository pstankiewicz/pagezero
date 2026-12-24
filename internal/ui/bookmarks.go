package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/syntax"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// Bookmarks: commands, the list panel and the glue to the session. The store
// is ide.Bookmarks; a bookmark follows its line like a breakpoint does.

const (
	bmPanelRows  = 8
	bmPreviewMax = 200       // characters of the line text shown
	bmFileMax    = 256 << 10 // largest file read for a preview
)

// bookmarksPanel is the bottom panel that lists the bookmarks. It draws and
// handles input only while visible.
type bookmarksPanel struct {
	visible  bool
	focusReq bool
	closeReq bool
	sel, top int
	// vis is how many list rows fit in the height the shell gives the panel;
	// 0 means bmPanelRows.
	vis int
	// activated is the row to jump to, or -1; renameReq the row to rename.
	activated int
	renameReq bool
	removeReq bool
	clearReq  bool
	// hover is the row under the pointer plus one, or 0; menuReq asks for the context
	// menu at menuAt (panel coordinates); yOff is the panel's offset in the
	// stack of bottom panels.
	hover   int
	menuReq bool
	menuAt  image.Point
	yOff    int

	list    []ide.Bookmark
	listSeq uint64
	// files holds the lines of files that are not open, read in the
	// background (nil until they arrive); loads brings them back. gen says
	// which showing of the list a load belongs to.
	files map[string]*[]string
	loads chan bmLoad
	gen   int

	clicks rowClicks

	rowH, headerH                            int
	chrome                                   listChrome
	closeBtn, renameBtn, removeBtn, clearBtn btnState
}

// bmKey is the key of a document in the bookmark store: its project-relative
// path, else its absolute path with slashes (kept for the session only), else
// "" for a file that has no name yet.
func (s *state) bmKey(od *openDoc) string {
	if od == nil {
		return ""
	}
	if rel := s.relPath(od); rel != "" {
		return rel
	}
	if od.doc.Path == "" {
		return ""
	}
	return filepath.ToSlash(od.doc.Path)
}

// bmCount says "3 bookmarks" in the right plural form.
func (s *state) bmCount(n int) string {
	data := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("bm_count_one", data)
	case 1:
		return s.tr.TF("bm_count_few", data)
	}
	return s.tr.TF("bm_count_many", data)
}

// bmWhere is "file:line" of a bookmark for messages.
func bmWhere(b ide.Bookmark) string {
	return b.File + ":" + itoaInt(b.Line)
}

// bmCaret is the document and the 1-based caret line of the shown editor.
func (s *state) bmCaret() (od *openDoc, line int, ok bool) {
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return nil, 0, false
	}
	l, _ := t.ed.Caret()
	return t.od, l + 1, true
}

// toggleBookmarkAtCaret is Toggle Bookmark.
func (s *state) toggleBookmarkAtCaret() {
	od, line, ok := s.bmCaret()
	if !ok {
		return
	}
	s.toggleBookmark(od, line)
}

// toggleBookmark toggles the bookmark on a 1-based line of a document.
func (s *state) toggleBookmark(od *openDoc, line int) {
	key := s.bmKey(od)
	if key == "" {
		s.status = s.tr.T("status_bm_no_file")
		return
	}
	on, ok := s.ctl.Bookmarks.Toggle(key, line)
	switch {
	case !ok:
		s.status = s.tr.TF("status_bm_full", map[string]any{"Max": ide.MaxBookmarks})
	case on:
		s.status = s.tr.TF("status_bm_added", map[string]any{"Where": key + ":" + itoaInt(line), "Key": s.bmListKey()})
	default:
		old := ide.Bookmark{File: key, Line: line}
		s.status = s.tr.TF("status_bm_removed", map[string]any{"Where": bmWhere(old)})
	}
	s.touch()
}

// bmListKey is the key text that shows the list, or the menu path when the
// command has no key.
func (s *state) bmListKey() string {
	if k := s.shortcut(ide.CmdViewBookmarks); k != "" {
		return k
	}
	return s.tr.T("bm_where_menu")
}

// nameBookmarkAtCaret is Name Bookmark: it asks for a name and makes the
// bookmark on the caret's line, or renames the one that is there.
func (s *state) nameBookmarkAtCaret() {
	od, line, ok := s.bmCaret()
	if !ok {
		return
	}
	key := s.bmKey(od)
	if key == "" {
		s.status = s.tr.T("status_bm_no_file")
		return
	}
	cur, _ := s.ctl.Bookmarks.Get(key, line)
	s.ask(s.tr.T("bm_prompt_name"), cur.Name, nil, func(text string) {
		added, ok := s.ctl.Bookmarks.Set(key, line, text)
		switch {
		case !ok:
			s.status = s.tr.TF("status_bm_full", map[string]any{"Max": ide.MaxBookmarks})
		case added:
			s.status = s.tr.TF("status_bm_added", map[string]any{"Where": key + ":" + itoaInt(line), "Key": s.bmListKey()})
		default:
			s.status = s.tr.TF("status_bm_renamed", map[string]any{"Where": key + ":" + itoaInt(line)})
		}
		s.touch()
	})
}

// stepBookmark jumps to the next (1) or previous (-1) bookmark of all files,
// going round the ends.
func (s *state) stepBookmark(dir int) {
	bms := &s.ctl.Bookmarks
	if bms.Len() == 0 {
		s.status = s.tr.T("status_bm_none")
		return
	}
	key, line := "", 0
	if od, l, ok := s.bmCaret(); ok {
		key, line = s.bmKey(od), l
	}
	b, ok := bms.Next(key, line, dir)
	if !ok {
		return
	}
	if s.jumpBookmark(b) && bms.Len() > 1 {
		s.status = s.tr.TF("status_bm_at", map[string]any{"Where": bmWhere(b), "Name": b.Name})
	}
}

// jumpBookmark opens the file of a bookmark at its line.
func (s *state) jumpBookmark(b ide.Bookmark) bool {
	if ide.IsAbsBookmarkFile(b.File) {
		p := filepath.FromSlash(b.File)
		if !s.openPath(p) {
			return false
		}
		if t := s.fgroup().cur(); t != nil && t.od != nil {
			gotoPos(t.ed, b.Line-1, 0)
		}
		return true
	}
	return s.openFileLine(b.File, b.Line, 0)
}

// clearBookmarks removes all bookmarks; a toast offers Undo.
func (s *state) clearBookmarks() {
	old := s.ctl.Bookmarks.Clear()
	if len(old) == 0 {
		return
	}
	s.touch()
	s.bmUndoToast(old, s.tr.TF("toast_bm_cleared", map[string]any{"Count": s.bmCount(len(old))}))
}

func (s *state) bmUndoToast(old []ide.Bookmark, text string) {
	s.notify(notice{kind: toastInfo, key: "bookmarks", text: text,
		acts: []toastAct{{label: s.tr.T("bulk_undo_btn"), primary: true, act: func() {
			s.ctl.Bookmarks.Add(old)
			s.touch()
			s.status = s.tr.TF("status_bm_restored", map[string]any{"Count": s.bmCount(len(old))})
		}}}})
}

// removeBookmark deletes one bookmark of the list; a toast offers Undo.
func (s *state) removeBookmark(b ide.Bookmark) {
	if _, ok := s.ctl.Bookmarks.Remove(b.File, b.Line); !ok {
		return
	}
	s.touch()
	s.bmUndoToast([]ide.Bookmark{b}, s.tr.TF("toast_bm_removed", map[string]any{"Where": bmWhere(b)}))
}

// shiftBookmarks moves the bookmarks of a document with its text, says when
// an edit dropped some and returns them.
func (s *state) shiftBookmarks(od *openDoc, e buffer.Edit) []ide.Bookmark {
	if s.ctl.Bookmarks.Len() == 0 {
		return nil
	}
	key := s.bmKey(od)
	if key == "" {
		return nil
	}
	dropped := s.ctl.Bookmarks.ShiftDropped(key, e)
	if n := len(dropped); n > 0 {
		s.status = s.tr.TF("status_bm_dropped", map[string]any{"Count": s.bmCount(n)})
	}
	return dropped
}

// bookmarkAt tells whether a 0-based line of a document has a bookmark.
func (s *state) bookmarkAt(od *openDoc, line int) bool {
	if s.ctl.Bookmarks.Len() == 0 {
		return false
	}
	key := s.bmKey(od)
	return key != "" && s.ctl.Bookmarks.Has(key, line+1)
}

// bookmarkMenu are the bookmark rows of the gutter menu for a line.
func (s *state) bookmarkMenu(od *openDoc, line int) []menuItem {
	if s.bmKey(od) == "" {
		return nil
	}
	return []menuItem{
		{label: s.tr.T("cmd_edit_toggleBookmark"), act: func() { s.toggleBookmark(od, line+1) }},
		{label: s.tr.T("cmd_edit_nameBookmark"), act: func() {
			if t := s.fgroup().cur(); t != nil && t.od == od {
				t.ed.RevealLine(line)
				gotoPos(t.ed, line, 0)
			}
			s.nameBookmarkAtCaret()
		}},
	}
}

// bookmarksFrame keeps the session and the list up to date. It runs once per
// frame and does a version check only.
func (s *state) bookmarksFrame() {
	p := &s.bm
	seq := s.ctl.Bookmarks.Seq()
	if seq != s.bmSeq {
		s.bmSeq = seq
		if s.wsLoaded {
			s.touch()
		}
	}
	if !p.visible {
		return
	}
	if p.closeReq {
		p.closeReq = false
		p.hide()
		s.focus = true
		return
	}
	s.bmTake()
	if seq != p.listSeq {
		s.bmRebuild()
	}
	if p.renameReq {
		p.renameReq = false
		if b, ok := p.selected(); ok {
			s.ask(s.tr.T("bm_prompt_name"), b.Name, nil, func(text string) {
				s.ctl.Bookmarks.Rename(b.File, b.Line, text)
				s.touch()
			})
		}
	}
	if p.removeReq {
		p.removeReq = false
		if b, ok := p.selected(); ok {
			s.removeBookmark(b)
			s.bmRebuild()
		}
	}
	if p.clearReq {
		p.clearReq = false
		s.clearBookmarks()
		s.bmRebuild()
	}
	if i := p.activated; i >= 0 {
		p.activated = -1
		if i < len(p.list) {
			if s.jumpBookmark(p.list[i]) {
				p.focusReq, s.focus = true, false
			}
		}
	}
}

func (p *bookmarksPanel) hide() {
	p.visible, p.list, p.files = false, nil, nil
	p.gen++
}

// bmLoad is the text of a file read in the background.
type bmLoad struct {
	gen   int
	key   string
	lines []string
}

// bmReadLines reads the lines of a small file; a variable so a test can
// hold the read back.
var bmReadLines = readSmallLines

// readSmallLines reads the lines of a regular file up to bmFileMax bytes, or
// returns nil.
func readSmallLines(path string) []string {
	if fi, err := os.Stat(path); err != nil || fi.Size() > bmFileMax || !fi.Mode().IsRegular() {
		return nil
	}
	data, err := fsutil.ReadRegular(path)
	if err != nil {
		return nil
	}
	return strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

// bmForget drops what was read of a file (it was saved).
func (s *state) bmForget(od *openDoc) {
	if s.bm.files != nil {
		delete(s.bm.files, s.bmKey(od))
		s.bm.listSeq = ^uint64(0) // read it again at the next frame
	}
}

func (p *bookmarksPanel) selected() (ide.Bookmark, bool) {
	if p.sel < 0 || p.sel >= len(p.list) {
		return ide.Bookmark{}, false
	}
	return p.list[p.sel], true
}

// showBookmarks opens the list.
func (s *state) showBookmarks() {
	p := &s.bm
	p.visible, p.focusReq, p.closeReq, p.activated = true, true, false, -1
	s.revealResult(resBookmarks)
	s.bmRebuild()
	p.sel, p.top = 0, 0
	s.closeMenus()
}

// bmRebuild makes the list again and starts the background reads of the
// files that are not open (small files only). The UI never waits on the
// disk: a row has no line text until its file arrives.
func (s *state) bmRebuild() {
	p := &s.bm
	p.list = s.ctl.Bookmarks.List()
	p.listSeq = s.ctl.Bookmarks.Seq()
	p.sel = min(max(p.sel, 0), max(len(p.list)-1, 0))
	if p.files == nil {
		p.files = map[string]*[]string{}
	}
	if p.loads == nil {
		p.loads = make(chan bmLoad, 32)
	}
	open := map[string]bool{}
	for _, od := range s.docs {
		open[s.bmKey(od)] = true
	}
	for _, b := range p.list {
		if _, ok := p.files[b.File]; ok || open[b.File] {
			continue
		}
		path := s.bmPath(b.File)
		if path == "" {
			continue
		}
		p.files[b.File] = nil // asked for
		gen, key, ch, wake := p.gen, b.File, p.loads, s.wake
		go func() {
			l := bmLoad{gen: gen, key: key, lines: bmReadLines(path)}
			select {
			case ch <- l:
			default: // the list was closed and nobody reads: drop it
			}
			if wake != nil {
				wake()
			}
		}()
	}
}

// bmTake takes in the files read in the background.
func (s *state) bmTake() {
	p := &s.bm
	for {
		select {
		case l := <-p.loads:
			if _, asked := p.files[l.key]; asked && l.gen == p.gen {
				ls := l.lines
				p.files[l.key] = &ls
			}
		default:
			return
		}
	}
}

// bmPath is the file of a bookmark key on disk, or "".
func (s *state) bmPath(key string) string {
	if ide.IsAbsBookmarkFile(key) {
		return filepath.FromSlash(key)
	}
	if s.ws.Project == nil {
		return ""
	}
	abs, err := s.ws.Project.Resolve(key)
	if err != nil {
		return ""
	}
	return abs
}

// bmPreview is the text of the bookmarked line, trimmed.
func (s *state) bmPreview(b ide.Bookmark) string {
	text, found := "", false
	for _, od := range s.docs {
		if s.bmKey(od) == b.File {
			if buf := od.doc.Buf; b.Line-1 < buf.Lines() && b.Line >= 1 {
				a, e := buf.LineStart(b.Line-1), buf.LineEnd(b.Line-1)
				text, found = string(buf.Slice(a, min(e, a+4*bmPreviewMax), nil)), true
			}
			break
		}
	}
	if !found {
		if ls := s.bm.files[b.File]; ls != nil && b.Line >= 1 && b.Line-1 < len(*ls) {
			text = (*ls)[b.Line-1]
		}
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\t", " "))
	if r := []rune(text); len(r) > bmPreviewMax {
		text = string(r[:bmPreviewMax])
	}
	return text
}

func (p *bookmarksPanel) move(d int) {
	p.sel = min(max(p.sel+d, 0), max(len(p.list)-1, 0))
	p.reveal()
}

func (p *bookmarksPanel) reveal() {
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+p.rows() {
		p.top = p.sel - p.rows() + 1
	}
}

func (p *bookmarksPanel) rows() int {
	if p.vis <= 0 {
		return bmPanelRows
	}
	return p.vis
}

func (p *bookmarksPanel) filters() []event.Filter {
	fs := []event.Filter{
		key.FocusFilter{Target: p},
		pointer.Filter{Target: p, Kinds: pointer.Press | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
	}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd,
		key.NameReturn, key.NameEnter, key.NameEscape, key.NameDeleteForward, key.NameDeleteBackward, key.NameF2} {
		fs = append(fs, key.Filter{Focus: p, Name: n})
	}
	return fs
}

func (p *bookmarksPanel) update(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(p.filters()...)
		if !ok {
			return
		}
		switch ev := ev.(type) {
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			switch ev.Name {
			case key.NameUpArrow:
				p.move(-1)
			case key.NameDownArrow:
				p.move(1)
			case key.NamePageUp:
				p.move(-p.rows())
			case key.NamePageDown:
				p.move(p.rows())
			case key.NameHome:
				p.move(-len(p.list))
			case key.NameEnd:
				p.move(len(p.list))
			case key.NameReturn, key.NameEnter:
				if len(p.list) > 0 {
					p.activated = p.sel
				}
			case key.NameDeleteForward, key.NameDeleteBackward:
				p.removeReq = true
			case key.NameF2:
				p.renameReq = true
			case key.NameEscape:
				p.closeReq = true
			}
		case pointer.Event:
			switch ev.Kind {
			case pointer.Move, pointer.Enter:
				p.hover = 0
				if p.rowH > 0 && ev.Position.Y >= float32(p.headerH) {
					if row := (ev.Position.Round().Y-p.headerH)/p.rowH + p.top; row >= 0 && row < len(p.list) {
						p.hover = row + 1
					}
				}
			case pointer.Leave, pointer.Cancel:
				p.hover = 0
			case pointer.Press:
				gtx.Execute(key.FocusCmd{Tag: p})
				secondary := ev.Buttons == pointer.ButtonSecondary
				if (ev.Buttons != pointer.ButtonPrimary && !secondary) || p.rowH == 0 || ev.Position.Y < float32(p.headerH) {
					continue
				}
				row := (ev.Position.Round().Y-p.headerH)/p.rowH + p.top
				if row < 0 || row >= len(p.list) {
					continue
				}
				p.sel = row
				if secondary {
					p.menuReq, p.menuAt = true, ev.Position.Round()
					p.clicks.reset()
					continue
				}
				if p.clicks.click(row, gtx.Now) {
					p.activated = row
				}
			case pointer.Scroll:
				switch {
				case ev.Scroll.Y > 0:
					p.top += 3
				case ev.Scroll.Y < 0:
					p.top -= 3
				}
			}
		}
	}
}

// layoutBookmarks draws the panel.
func (s *state) layoutBookmarks(gtx layout.Context) layout.Dimensions {
	p := &s.bm
	p.rowH = gtx.Dp(20)
	p.headerH = p.rowH + gtx.Dp(8)
	p.vis = min(max((gtx.Constraints.Max.Y-p.headerH)/p.rowH, 1), bmPanelRows)
	size := image.Pt(gtx.Constraints.Max.X, p.headerH+p.vis*p.rowH)
	if p.focusReq {
		p.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: p})
	}
	p.update(gtx)
	if p.menuReq {
		p.menuReq = false
		if p.sel >= 0 && p.sel < len(p.list) {
			sel := p.sel
			s.openContext([]menuItem{
				{label: s.tr.T("problems_goto"), act: func() { p.activated = sel }},
				{label: s.tr.T("bm_rename"), act: func() { p.renameReq = true }},
				{label: s.tr.T("bm_remove"), act: func() { p.removeReq = true }},
			}, s.stackAt(p.yOff, p.menuAt))
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	p.top = min(max(p.top, 0), max(len(p.list)-p.vis, 0))
	p.reveal()

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	st := tok().Editor
	title := s.tr.TF("bm_title", map[string]any{"Count": s.bmCount(len(p.list))})
	paint.FillShape(gtx.Ops, st.Background, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, st.Gutter, clip.Rect{Max: image.Pt(size.X, p.headerH)}.Op())
	panelSem(title, s.tr.T("a11y_panel")).add(gtx.Ops)
	event.Op(gtx.Ops, p)
	selColor := p.chrome.begin(gtx, p, size)

	label := func(x, y, w int, txt string, c color.NRGBA) {
		txt = printable(txt)
		if txt == "" || w < 1 {
			return
		}
		if textSpy != nil {
			textSpy(txt)
		}
		lb := material.Label(s.th, unit.Sp(12), txt)
		lb.Color, lb.MaxLines, lb.Truncator = c, 1, "…"
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, p.rowH))
		defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(y)))).Push(gtx.Ops).Pop()
		lb.Layout(g)
	}
	pad := gtx.Dp(8)
	bs := p.headerH - gtx.Dp(6)
	by := gtx.Dp(3)
	x := size.X - bs - gtx.Dp(4)
	btn := func(st *btnState, ic icons.Icon, tip string, off bool, cmd ide.Command) bool {
		r := image.Rect(x, by, x+bs, by+bs)
		x -= bs + gtx.Dp(2)
		return s.btn(gtx, st, r, btnSpec{icon: ic, variant: kit.Ghost, size: kit.Small, tip: tip, off: off, cmd: cmd})
	}
	if s.ownClose() && btn(&p.closeBtn, icons.X, s.tr.T("bm_close"), false, "") {
		p.closeReq = true
	}
	none := len(p.list) == 0
	if btn(&p.clearBtn, icons.Eraser, s.tr.T("cmd_edit_clearBookmarks"), none, ide.CmdEditClearBookmarks) {
		p.clearReq = true
	}
	if btn(&p.removeBtn, icons.Trash2, s.tr.T("bm_remove"), none, "") {
		p.removeReq = true
	}
	if btn(&p.renameBtn, icons.Pencil, s.tr.T("bm_rename"), none, "") {
		p.renameReq = true
	}
	label(pad, (p.headerH-p.rowH)/2, max(x-pad, 1), title, st.Kinds[syntax.Plain])

	if none {
		s.layoutBookmarksEmpty(gtx, image.Rect(0, p.headerH, size.X, size.Y))
		return layout.Dimensions{Size: size}
	}
	wide := size.X >= gtx.Dp(520)
	fileW := min(max(size.X/4, gtx.Dp(110)), gtx.Dp(260))
	nameW := 0
	if wide {
		nameW = min(size.X/4, gtx.Dp(200))
	}
	for i := 0; i < p.vis && p.top+i < len(p.list); i++ {
		idx := p.top + i
		b := p.list[idx]
		y := p.headerH + i*p.rowH
		if idx == p.sel {
			paint.FillShape(gtx.Ops, selColor, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		} else if idx+1 == p.hover {
			paint.FillShape(gtx.Ops, tok().Hover, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(size.X, y+p.rowH)}.Op())
		}
		semOnly(gtx, image.Rect(0, y, size.X, y+p.rowH), listRowSem(s.bmRowLabel(b), idx == p.sel))
		ic := p.rowH - gtx.Dp(6)
		icons.Draw(gtx.Ops, icons.Bookmark, image.Rect(pad, y+gtx.Dp(3), pad+ic, y+gtx.Dp(3)+ic), st.Bookmark)
		cx := pad + ic + gtx.Dp(6)
		label(cx, y, fileW, bmWhere(b), st.GutterText)
		cx += fileW + pad
		prev := s.bmPreview(b)
		if wide {
			label(cx, y, nameW, b.Name, st.Kinds[syntax.Plain])
			cx += nameW + pad
			label(cx, y, size.X-cx-pad, prev, st.Kinds[syntax.Comment])
			continue
		}
		txt, c := b.Name, st.Kinds[syntax.Plain]
		if txt == "" {
			txt, c = prev, st.Kinds[syntax.Comment]
		}
		label(cx, y, size.X-cx-pad, txt, c)
	}
	return layout.Dimensions{Size: size}
}

// bmRowLabel is the text a screen reader gets for a bookmark row: where it
// is, then its name (or, without one, the line).
func (s *state) bmRowLabel(b ide.Bookmark) string {
	if b.Name != "" {
		return bmWhere(b) + ", " + b.Name
	}
	if prev := s.bmPreview(b); prev != "" {
		return bmWhere(b) + ", " + prev
	}
	return bmWhere(b)
}

// layoutBookmarksEmpty explains what fills the list, with the key.
func (s *state) layoutBookmarksEmpty(gtx layout.Context, r image.Rectangle) {
	p := &s.bm
	st := tok().Editor
	is := gtx.Dp(24)
	pad := gtx.Dp(12)
	text := s.tr.T("bm_empty_nokey")
	if k := s.shortcut(ide.CmdEditToggleBookmark); k != "" {
		text = s.tr.TF("bm_empty", map[string]any{"Key": spaceKeyGlyphs(k)})
	}
	icons.Draw(gtx.Ops, icons.Bookmark, image.Rect(pad, r.Min.Y+gtx.Dp(6), pad+is, r.Min.Y+gtx.Dp(6)+is), st.Bookmark)
	if textSpy != nil {
		textSpy(text)
	}
	x := pad + is + gtx.Dp(8)
	w := max(r.Dx()-x-pad, gtx.Dp(40))
	lb := material.Label(s.th, unit.Sp(12), text)
	lb.Color, lb.MaxLines = st.Kinds[syntax.Plain], 4
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(w, p.rowH*4)}
	defer op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(r.Min.Y+gtx.Dp(6))))).Push(gtx.Ops).Pop()
	lb.Layout(g)
}

// spaceKeyGlyphs puts a thin space between the symbols of a macOS chord
// ("⌥⇧⌘H"): in running text they are drawn tiny and run together. Other
// shortcuts ("Ctrl+B") are returned as they are.
func spaceKeyGlyphs(k string) string {
	mac := false
	for _, r := range k {
		if r >= 0x2300 && r < 0x2400 || r == 0x21E7 {
			mac = true
			break
		}
	}
	if !mac {
		return k
	}
	var b strings.Builder
	for i, r := range []rune(k) {
		if i > 0 {
			b.WriteRune('\u2009')
		}
		b.WriteRune(r)
	}
	return b.String()
}
