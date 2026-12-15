package ui

import (
	"errors"
	"image"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pagezero/internal/ide"
	"pagezero/internal/toolchain"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// expEdit is the text field inside the tree where a name is typed: for a new
// file or folder (ph is its row, a placeholder child of dir) or for the new
// name of an existing node (n).
type expEdit struct {
	ed     widget.Editor
	n      *node // rename: the node being renamed
	ph     *node // new: the placeholder row
	dir    *node // new: the folder it is made in
	folder bool
	focus  bool // ask for the keyboard on the next frame
	armed  bool // the field had the keyboard; losing it cancels
	// err is why the typed name was refused, shown under the field while
	// the text is still the one that was refused (errFor).
	err, errFor string
	errBox      image.Rectangle // the line under the field in the last frame
}

// refuse remembers why the typed name was refused.
func (x *expEdit) refuse(text string) { x.err, x.errFor = text, x.ed.Text() }

// row is the node whose row holds the field.
func (x *expEdit) row() *node {
	if x.n != nil {
		return x.n
	}
	return x.ph
}

func newEdit(text string) *expEdit {
	x := &expEdit{focus: true}
	x.ed.SingleLine, x.ed.Submit = true, true
	x.ed.SetText(text)
	return x
}

// expStartNew opens the field for a new file or folder in the target folder.
func (s *state) expStartNew(folder bool) {
	e := &s.exp
	dir := s.expTargetDir()
	if dir == "" {
		s.status = s.tr.T("explorer_no_folder")
		return
	}
	d := s.expFind(dir)
	if d == nil || !d.dir || d.virt {
		return
	}
	if !d.open {
		s.expToggle(d)
	}
	x := newEdit("")
	x.dir, x.folder = d, folder
	x.ph = &node{parent: d, dir: folder}
	e.edit, e.dirty = x, true
	e.top = 0
	e.sel = x.ph
	e.focusReq = false
	s.touch()
}

// expStartRename opens the field on the row of n, the stem selected.
func (s *state) expStartRename(n *node) {
	e := &s.exp
	x := newEdit(n.name)
	x.n = n
	stem := n.name
	if !n.dir {
		if ext := filepath.Ext(stem); ext != "" && ext != stem {
			stem = strings.TrimSuffix(stem, ext)
		}
	}
	x.ed.SetCaret(utf8.RuneCountInString(stem), 0)
	e.edit, e.sel, e.dirty = x, n, true
	e.focusReq = false
	s.touch()
}

// expEndEdit closes the field and gives the keyboard back to the tree.
func (s *state) expEndEdit() {
	e := &s.exp
	if e.edit == nil {
		return
	}
	if e.sel == e.edit.ph {
		e.sel = e.edit.dir
	}
	e.edit, e.dirty, e.focusReq = nil, true, true
	s.touch()
}

// expCommitEdit applies the typed name. An empty name cancels; a refused one
// shows the reason and leaves the field open.
func (s *state) expCommitEdit() {
	e := &s.exp
	x := e.edit
	if x == nil || e.root == nil {
		return
	}
	name := strings.TrimSpace(x.ed.Text())
	if name == "" || (x.n != nil && name == x.n.name) {
		s.expEndEdit()
		return
	}
	root := e.root.path
	if x.n != nil {
		n := x.n
		p, err := ide.Rename(root, n.path, name)
		if err != nil {
			s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.fileErrText(err)})
			x.refuse(s.fileErrText(err))
			return
		}
		s.expEndEdit()
		if p != n.path {
			s.renamePath(n.path, p)
		}
		e.pendingSel = p
		s.expReload(filepath.Dir(n.path))
		return
	}
	dir, folder := x.dir.path, x.folder
	var p string
	var err error
	if folder {
		p, err = ide.CreateFolder(root, dir, name)
	} else {
		p, err = ide.CreateFile(root, dir, name)
	}
	if err != nil {
		s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.fileErrText(err)})
		x.refuse(s.fileErrText(err))
		return
	}
	s.expEndEdit()
	e.pendingSel = p
	s.expReload(dir)
	if !folder {
		s.openPath(p)
	}
}

// expDuplicate copies a file or folder next to itself and selects the copy.
func (s *state) expDuplicate(n *node) {
	if n.virt || n.cont || n == s.exp.root || s.exp.root == nil {
		return
	}
	p, err := ide.Duplicate(s.exp.root.path, n.path)
	if err != nil {
		s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.fileErrText(err)})
		return
	}
	s.exp.pendingSel = p
	s.expReload(filepath.Dir(n.path))
	s.status = s.tr.TF("explorer_duplicated", map[string]any{"Name": filepath.Base(p)})
}

// expCollapseAll closes every folder below the root.
func (s *state) expCollapseAll() {
	e := &s.exp
	if e.root == nil {
		return
	}
	var walk func(n *node)
	walk = func(n *node) {
		for _, k := range n.kids {
			if k.dir {
				k.open = false
				walk(k)
			}
		}
	}
	walk(e.root)
	e.pending = map[string]bool{}
	e.sel, e.multi, e.top, e.dirty = e.root, nil, 0, true
	s.touch()
}

// expHeaderButtons draws the four icon buttons at the right of the header
// (hh high, w wide) and returns the x they start at.
func (s *state) expHeaderButtons(gtx layout.Context, w, hh int) int {
	e := &s.exp
	type hb struct {
		icon icons.Icon
		tip  string
		act  func()
	}
	bs := []hb{
		{icons.FilePlus, s.tr.T("explorer_tip_new_file"), func() { s.expStartNew(false) }},
		{icons.FolderPlus, s.tr.T("explorer_tip_new_folder"), func() { s.expStartNew(true) }},
		{icons.ChevronsDownUp, s.tr.T("explorer_collapse_all"), s.expCollapseAll},
		{icons.RefreshCw, s.tr.T("explorer_refresh"), func() { e.lastRefresh = time.Time{}; s.expRefresh() }},
	}
	bw := gtx.Dp(22)
	by := (hh - bw) / 2
	x := w - gtx.Dp(4) - len(bs)*bw
	start := x
	for i, b := range bs {
		r := image.Rect(x, by, x+bw, by+bw)
		if s.btn(gtx, &e.hdr[i], r, btnSpec{icon: b.icon, variant: kit.Ghost, size: kit.Small, tip: b.tip}) {
			b.act()
		}
		x += bw
	}
	return start
}

// layoutEdit draws the field in the row r from x on and handles its keys.
func (s *state) layoutEdit(gtx layout.Context, r image.Rectangle, x int) {
	e := &s.exp
	ed := e.edit
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &ed.ed, Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			s.expEndEdit()
			return
		}
	}
	for {
		ev, ok := ed.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			s.expCommitEdit()
			if e.edit != ed {
				return
			}
		}
	}
	if ed.focus {
		ed.focus = false
		gtx.Execute(key.FocusCmd{Tag: &ed.ed})
		gtx.Execute(op.InvalidateCmd{})
	} else if gtx.Source.Focused(&ed.ed) {
		ed.armed = true
	} else if ed.armed {
		s.expEndEdit()
		return
	}
	box := image.Rect(x-gtx.Dp(2), r.Min.Y+1, r.Max.X-gtx.Dp(4), r.Max.Y-1)
	ed.errBox = image.Rect(box.Min.X, box.Max.Y, r.Max.X-gtx.Dp(2), box.Max.Y+r.Dy())
	fill(gtx, box, tok().Base)
	outline(gtx, box, tok().Focus)
	defer clip.Rect(box).Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(x, box.Min.Y)).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(image.Pt(max(box.Dx()-gtx.Dp(2), 1), box.Dy()))
	m := material.Editor(s.th, &ed.ed, "")
	m.TextSize = unit.Sp(expTextSp)
	m.Color = tok().Text
	m.Layout(g)
}

// drawEditErr draws the reason a name was refused on a line under the field,
// after the rows so the next row does not cover it. It goes away when the
// text changes.
func (s *state) drawEditErr(gtx layout.Context, size image.Point) {
	x := s.exp.edit
	if x == nil || x.err == "" {
		return
	}
	if x.ed.Text() != x.errFor {
		x.err = ""
		return
	}
	box := x.errBox
	if box.Empty() {
		return
	}
	box.Max.X = min(box.Max.X, size.X)
	fill(gtx, box, tok().Base)
	outline(gtx, box, tok().Error)
	s.drawText(gtx, image.Pt(box.Min.X+gtx.Dp(4), box.Min.Y+s.vcenter(gtx, expTextSp, box.Dy())), x.err, expTextSp, tok().Error, box.Dx()-gtx.Dp(8))
}

// fileErrText is the reason a file operation of the explorer failed, in the
// UI's language. Each ID is written out so the locale check can see it is
// used.
func (s *state) fileErrText(err error) string {
	var k *toolchain.Keyed
	switch {
	case errors.As(err, &k):
		if t, ok := s.prjMessage(k.Key, k.Arg); ok {
			return t
		}
	case errors.Is(err, ide.ErrNameEmpty):
		return s.tr.T("fileerr_name_empty")
	case errors.Is(err, ide.ErrNameSlash):
		return s.tr.T("fileerr_name_slash")
	case errors.Is(err, ide.ErrNameLong):
		return s.tr.T("fileerr_name_long")
	case errors.Is(err, ide.ErrOutside):
		return s.tr.T("fileerr_outside")
	case errors.Is(err, ide.ErrNotFolder):
		return s.tr.T("fileerr_not_folder")
	case errors.Is(err, ide.ErrIntoItself):
		return s.tr.T("fileerr_into_itself")
	case errors.Is(err, ide.ErrExists), errors.Is(err, ide.ErrNameTaken), errors.Is(err, fs.ErrExist):
		return s.tr.T("fileerr_exists")
	case errors.Is(err, ide.ErrNotInTrash):
		return s.tr.T("fileerr_not_in_trash")
	case errors.Is(err, ide.ErrInUse):
		return s.tr.T("fileerr_in_use")
	case errors.Is(err, ide.ErrTrashFailed):
		return s.tr.T("fileerr_trash_failed")
	case errors.Is(err, ide.ErrSymlinkCopy):
		return s.tr.T("fileerr_symlink")
	case errors.Is(err, ide.ErrTooMany):
		return s.tr.T("fileerr_too_many")
	case errors.Is(err, fs.ErrPermission):
		return s.tr.T("fileerr_denied")
	case errors.Is(err, fs.ErrNotExist):
		return s.tr.T("fileerr_missing")
	}
	return s.tr.T("fileerr_other")
}
