package ui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"io/fs"
	"pagezero/internal/editor/buffer"
	"pagezero/internal/theme"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"pagezero/internal/disk"
	"pagezero/internal/ide"
	"pagezero/internal/ui/gfxed"
)

// The project explorer: a tree of the workspace folder on the left. Folders
// are read when they are expanded (one folder per read, in a goroutine), never
// the whole tree, and again when the window gets the focus or a build ended.
// Nothing polls.

const (
	expRowDp    = 22
	expIndentDp = 14
	expTextSp   = shellTextSp
	expDefaultW = 240 // dp
	expMinW     = 120
)

// node is a file or folder of the tree.
type node struct {
	name, path string
	dir, dim   bool
	open       bool
	loaded     bool
	loading    bool
	// again is set when a listing was asked for while one ran; the running
	// listing may have read the folder before the change.
	again  bool
	err    error
	trunc  bool
	kids   []*node
	parent *node

	// A disk image or tape (cont) is a folder whose children are virtual
	// nodes (virt), the entries of the image; see explorer_disk.go. For both,
	// img is the image file, part the partitions entered, eidx the index of
	// the entry and kind "d64", "t64" and so on.
	cont, virt bool
	img        string
	part       []int
	eidx       int
	ent        disk.Entry
	kind       string
}

type listResult struct {
	gen     int
	n       *node
	entries []ide.Entry
	trunc   bool
	err     error
	// The entries of an image node, when virt is set.
	vents []disk.Entry
	kind  string
	virt  bool
}

type row struct {
	n     *node
	depth int
}

type projectTree struct {
	visible bool
	// narrow says the window is below expNarrowDp wide (from the last
	// frame), which collapses the explorer; forced is the user showing it
	// anyway with View > Explorer.
	narrow, forced bool
	width          int // dp
	root           *node
	dimDirs        map[string]bool
	drag           dragState
	// multi is the selection of several rows (Shift or Ctrl/Cmd click); it is
	// empty for a single selected row, which is sel. anchor is where a Shift
	// click starts its range.
	multi   map[*node]bool
	anchor  *node
	org     image.Point // window position of the sidebar, as last drawn
	rows    []row
	dirty   bool
	sel     *node
	top     int // first visible row
	visRows int
	acc     float32 // scroll not yet turned into rows

	tag      hit
	focusReq bool
	bar      splitter
	openBtn  hit
	newBtn   hit
	hdr      [4]btnState
	// edit is the name field in the tree, nil when none is open.
	edit *expEdit

	results chan listResult
	gen     int
	// pending holds the open folders of the last session (slash paths
	// relative to the root) until they are met in a listing.
	pending    map[string]bool
	pendingSel string // select this path when it shows up
	// tomlDone ends when the last edit of pagezero.toml for a rename has
	// ended; the next one waits for it.
	tomlDone    chan struct{}
	lastRefresh time.Time
	// treeGen counts the changes of the tree the explorer has seen (a
	// create, rename, move or delete, a refresh, another root); the Go to
	// File index is built again when it moved.
	treeGen uint64
}

func (e *projectTree) init() {
	e.visible, e.width = true, expDefaultW
	e.results = make(chan listResult, 256)
}

// setRoot makes dir the folder of the tree. It starts listing it.
func (s *state) setExplorerRoot(dir string, open []string) {
	e := &s.exp
	e.gen++
	e.root, e.sel, e.top, e.rows, e.dirty, e.edit = nil, nil, 0, nil, true, nil
	e.pending = map[string]bool{}
	for _, p := range open {
		e.pending[p] = true
	}
	e.dimDirs = ide.BuildDirs(s.ws.Project)
	if dir == "" {
		return
	}
	e.root = &node{name: filepath.Base(dir), path: dir, dir: true, open: true}
	s.expLoad(e.root)
}

func (s *state) expLoad(n *node) {
	e := &s.exp
	if n.cont || n.virt {
		s.expLoadDisk(n)
		return
	}
	if n.loading {
		n.again = true
		return
	}
	n.loading = true
	gen, dim, wake := e.gen, e.dimDirs, s.wake
	go func() {
		defer func() { _ = recover() }()
		es, trunc, err := ide.ListDir(n.path, dim)
		e.results <- listResult{gen: gen, n: n, entries: es, trunc: trunc, err: err}
		wake()
	}()
}

// expPoll applies finished listings.
func (s *state) expPoll() {
	e := &s.exp
	for {
		select {
		case r := <-e.results:
			if r.gen != e.gen {
				continue
			}
			s.expApply(r)
		default:
			return
		}
	}
}

func (s *state) expApply(r listResult) {
	e := &s.exp
	n := r.n
	if r.virt {
		s.expApplyDisk(n, r.kind, r.vents, r.err)
		return
	}
	n.loading, n.loaded, n.err, n.trunc = false, true, r.err, r.trunc
	again := n.again
	n.again = false
	old := map[string]*node{}
	for _, k := range n.kids {
		old[k.name] = k
	}
	n.kids = n.kids[:0:0]
	for _, en := range r.entries {
		isImg := !en.Dir && isDiskPath(en.Name)
		k := old[en.Name]
		if k == nil || k.dir != (en.Dir || isImg) || k.cont != isImg {
			k = &node{name: en.Name, path: en.Path, dir: en.Dir || isImg, parent: n}
			if isImg {
				k.cont, k.img = true, en.Path
				k.kind = strings.ToLower(strings.TrimPrefix(filepath.Ext(en.Name), "."))
			}
		}
		k.dim = en.Dim
		n.kids = append(n.kids, k)
		if k.dir && !k.virt && e.pending != nil {
			if rel := ide.RelSlash(e.root.path, k.path); rel != "" && e.pending[rel] {
				delete(e.pending, rel)
				k.open = true
			}
		}
		if k.dir && k.open && !k.loaded && !k.loading {
			s.expLoad(k)
		}
		if e.pendingSel != "" && ide.PathKey(e.pendingSel) == ide.PathKey(k.path) {
			e.sel, e.pendingSel = k, ""
		}
	}
	if e.sel != nil && !s.expContains(e.sel) {
		e.sel = nil
	}
	e.dirty = true
	if again {
		s.expLoad(n)
	}
}

// expContains reports whether n is still in the tree.
func (s *state) expContains(n *node) bool {
	for p := n; p != nil; p = p.parent {
		if p == s.exp.root {
			return true
		}
		if p.parent != nil {
			found := false
			for _, k := range p.parent.kids {
				if k == p {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return false
}

// expRefresh lists every open folder again, at most every 300 ms.
func (s *state) expRefresh() {
	e := &s.exp
	if e.root == nil || time.Since(e.lastRefresh) < 300*time.Millisecond {
		return
	}
	e.lastRefresh = time.Now()
	e.treeGen++
	var walk func(n *node)
	walk = func(n *node) {
		if !n.dir || !n.open || !n.loaded {
			return
		}
		s.expLoad(n)
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(e.root)
}

// expReload lists one folder again. Every change of the tree (create, rename,
// move, delete and their undo) ends here, so it also asks the Git panel to
// look again.
func (s *state) expReload(dir string) {
	s.gitDirty()
	s.exp.treeGen++
	if n := s.expFind(dir); n != nil && n.loaded {
		s.expLoad(n)
	}
}

func (s *state) expFind(path string) *node {
	e := &s.exp
	if e.root == nil {
		return nil
	}
	rel := ide.RelSlash(e.root.path, path)
	if rel == "" && ide.PathKey(path) != ide.PathKey(e.root.path) {
		return nil
	}
	n := e.root
	if rel == "." {
		return n
	}
	for _, part := range strings.Split(rel, "/") {
		var next *node
		for _, k := range n.kids {
			if k.name == part {
				next = k
				break
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}

// expOpenDirs lists the open folders for the session.
func (e *projectTree) openDirs() []string {
	if e.root == nil {
		return nil
	}
	var out []string
	var walk func(n *node)
	walk = func(n *node) {
		for _, k := range n.kids {
			if k.dir && k.open && !k.virt {
				if rel := ide.RelSlash(e.root.path, k.path); rel != "" {
					out = append(out, rel)
				}
				walk(k)
			}
		}
	}
	walk(e.root)
	for p := range e.pending {
		out = append(out, p) // not met yet, keep them
	}
	return out
}

// flatten rebuilds the list of visible rows.
func (e *projectTree) flatten() {
	e.rows = e.rows[:0]
	if e.root == nil {
		return
	}
	var walk func(n *node, depth int)
	walk = func(n *node, depth int) {
		e.rows = append(e.rows, row{n, depth})
		if n.dir && n.open {
			if e.edit != nil && e.edit.ph != nil && e.edit.dir == n {
				e.rows = append(e.rows, row{e.edit.ph, depth + 1})
			}
			for _, k := range n.kids {
				walk(k, depth+1)
			}
		}
	}
	walk(e.root, 0)
	e.dirty = false
}

func (e *projectTree) indexOf(n *node) int {
	for i, r := range e.rows {
		if r.n == n {
			return i
		}
	}
	return -1
}

func (e *projectTree) ensureVisible() {
	i := e.indexOf(e.sel)
	if i < 0 {
		return
	}
	if i < e.top {
		e.top = i
	}
	if e.visRows > 0 && i >= e.top+e.visRows {
		e.top = i - e.visRows + 1
	}
}

// ---- actions ----

func (s *state) expToggle(n *node) {
	if !n.dir {
		return
	}
	n.open = !n.open
	if n.open && !n.loaded {
		s.expLoad(n)
	}
	s.exp.dirty = true
	s.touch()
}

// expActivate opens a file or toggles a folder.
func (s *state) expActivate(n *node) {
	if n.inImage() {
		s.expActivateDisk(n)
		return
	}
	if n.dir {
		s.expToggle(n)
		return
	}
	s.openPath(n.path)
}

func (s *state) toggleExplorer() {
	if s.exp.narrow {
		// In a narrow window the explorer is collapsed by itself; the
		// command shows it for now without changing the saved setting.
		s.exp.forced = !s.exp.forced
		if s.exp.forced {
			s.exp.focusReq = true
		} else {
			s.refocus()
		}
		return
	}
	s.exp.visible = !s.exp.visible
	if s.exp.visible {
		s.exp.focusReq = true
	} else {
		s.refocus()
	}
	s.touch()
}

// expSelect moves the selection by delta rows.
func (s *state) expMove(delta int) {
	e := &s.exp
	if e.dirty {
		e.flatten()
	}
	if len(e.rows) == 0 {
		return
	}
	i := e.indexOf(e.sel)
	if i < 0 {
		i = 0
	} else {
		i = min(max(i+delta, 0), len(e.rows)-1)
	}
	e.sel, e.multi = e.rows[i].n, nil
	e.ensureVisible()
}

func (s *state) expKey(name key.Name, mods key.Modifiers) {
	e := &s.exp
	if e.dirty {
		e.flatten()
	}
	n := e.sel
	switch name {
	case key.NameUpArrow:
		s.expMove(-1)
	case key.NameDownArrow:
		s.expMove(1)
	case key.NamePageUp:
		s.expMove(-max(e.visRows-1, 1))
	case key.NamePageDown:
		s.expMove(max(e.visRows-1, 1))
	case key.NameHome:
		s.expMove(-len(e.rows))
	case key.NameEnd:
		s.expMove(len(e.rows))
	case key.NameLeftArrow:
		switch {
		case n == nil:
		case n.dir && n.open && n != e.root:
			s.expToggle(n)
		case n.parent != nil:
			e.sel = n.parent
			e.ensureVisible()
		}
	case key.NameRightArrow:
		switch {
		case n == nil:
			s.expMove(1)
		case n.dir && !n.open:
			s.expToggle(n)
		case n.dir && len(n.kids) > 0:
			e.sel = n.kids[0]
			e.ensureVisible()
		}
	case key.NameReturn, key.NameEnter, key.NameSpace:
		if n != nil {
			s.expActivate(n)
		}
	case key.NameF2:
		if n != nil && n != e.root {
			s.expRename(n)
		}
	case key.NameDeleteForward, key.NameDeleteBackward:
		if n != nil && n != e.root && (name == key.NameDeleteForward || mods&key.ModShortcut != 0) {
			s.expDelete(n)
		}
	case key.NameEscape:
		s.refocus()
	}
}

// expTargetDir is the folder a new file goes to.
func (s *state) expTargetDir() string {
	e := &s.exp
	switch {
	case e.root == nil:
		return ""
	case e.sel == nil:
		return e.root.path
	}
	return e.sel.realDir()
}

func (s *state) expNew(folder bool) { s.expStartNew(folder) }

func (s *state) expRename(n *node) {
	if n.virt {
		s.expDiskRename(n)
		return
	}
	s.expStartRename(n)
}

// expDelete deletes n; when n is part of a multiple selection, the whole
// selection goes in one step.
func (s *state) expDelete(n *node) {
	if n.virt {
		s.expDiskDelete(n)
		return
	}
	s.expDeleteNodes(s.expDeleteTargets(n))
}

// expDeleteTargets are the nodes a delete started on n takes: the multiple
// selection when n is in it (without the root, the entries of disk images and
// the items that lie inside another selected folder), else n alone.
func (s *state) expDeleteTargets(n *node) []*node {
	e := &s.exp
	if len(e.multi) < 2 || !e.multi[n] {
		return []*node{n}
	}
	var out []*node
	for _, c := range s.expDragSources(n) {
		if c.virt || c == e.root || c.inImage() {
			continue
		}
		out = append(out, c)
	}
	// Linear: remember the selected nodes, then walk each parent chain once.
	// The tree's parent links give the same answer as comparing path prefixes.
	selected := make(map[*node]bool, len(out))
	for _, c := range out {
		selected[c] = true
	}
	var kept []*node
	for _, c := range out {
		inside := false
		for p := c.parent; p != nil; p = p.parent {
			if selected[p] {
				inside = true
				break
			}
		}
		if !inside {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 {
		return []*node{n}
	}
	return kept
}

// deleteMenuLabel is "Delete", or "Delete 3 items" on a multiple selection.
func (s *state) deleteMenuLabel(n *node) string {
	if t := s.expDeleteTargets(n); len(t) > 1 {
		return s.tr.TF("explorer_delete_many", map[string]any{"Name": s.deleteLabel(t)})
	}
	return s.tr.T("explorer_delete")
}

// deleteLabel names what a delete takes: the file, or "N items".
func (s *state) deleteLabel(nodes []*node) string {
	if len(nodes) == 1 {
		return nodes[0].name
	}
	if plCount(len(nodes)) == 2 {
		return s.tr.TF("explorer_items_many", map[string]any{"Count": len(nodes)})
	}
	return s.tr.TF("explorer_items", map[string]any{"Count": len(nodes)})
}

// plCount picks the Polish plural form of a count: 0 for 1, 1 for 2-4 (but
// not 12-14, also 22-24, ...), 2 for the rest. English texts give the same
// words for forms 1 and 2.
func plCount(n int) int {
	if n < 0 {
		n = -n
	}
	switch {
	case n == 1:
		return 0
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return 1
	}
	return 2
}

// dropDeleted takes deleted nodes out of the multiple selection, so a later
// Delete does not retry them. A selected row that is gone moves to the first
// row that is still selected, or else to the parent folder.
func (s *state) dropDeleted(gone []*node) {
	e := &s.exp
	for _, n := range gone {
		delete(e.multi, n)
	}
	if len(e.multi) == 0 {
		e.multi = nil
	}
	if len(gone) == 0 {
		return
	}
	s.staleAfterDelete()
	isGone := func(n *node) bool {
		for _, g := range gone {
			if g == n {
				return true
			}
		}
		return false
	}
	if e.anchor != nil && isGone(e.anchor) {
		e.anchor = nil
	}
	if e.sel != nil && !isGone(e.sel) {
		return
	}
	e.sel = nil
	for _, r := range e.rows {
		if e.multi[r.n] {
			e.sel = r.n
			return
		}
	}
	if p := gone[0].parent; p != nil && s.expContains(p) {
		e.sel = p
	}
}

// expDeleteNodes moves nodes to the trash after one question. Unsaved tabs
// below any of them are warned about, and Undo Delete brings everything back
// as one step.
func (s *state) expDeleteNodes(nodes []*node) {
	root := s.exp.root.path
	trash := func() {
		type done struct {
			n      *node
			open   []string
			unsave map[string][]byte
		}
		var ok []done
		var undos []func() error
		var noTrash []*node
		var firstErr error
		var firstFail *node
		failed := 0
		for _, n := range nodes {
			d := done{n: n, open: s.openPathsUnder(n.path), unsave: s.unsavedTextsUnder(n.path)}
			undo, err := ide.MoveToTrashUndo(root, n.path)
			if errors.Is(err, ide.ErrCancelled) {
				break // the user said No to the system's question: nothing more
			}
			switch {
			case errors.Is(err, ide.ErrNoTrash):
				noTrash = append(noTrash, n)
			case err != nil:
				failed++
				if firstErr == nil {
					firstErr, firstFail = err, n
				}
			default:
				ok = append(ok, d)
				if undo != nil {
					undos = append(undos, undo)
				}
			}
		}
		if len(ok) > 0 {
			var reopen []string
			unsaved := map[string][]byte{}
			var dirs []string
			var names []*node
			for _, d := range ok {
				s.closePath(d.n.path)
				reopen = append(reopen, d.open...)
				for k, v := range d.unsave {
					unsaved[k] = v
				}
				dirs = append(dirs, filepath.Dir(d.n.path))
				names = append(names, d.n)
			}
			for _, dir := range uniqueDirs(dirs) {
				s.expReload(dir)
			}
			s.dropDeleted(names)
			var undo func() error
			if len(undos) > 0 {
				undo = groupUndo(undos)
			}
			s.status = s.tr.TF("explorer_deleted", map[string]any{"Name": s.deleteLabel(names)})
			note := trashNote{noUndo: len(ok) - len(undos)}
			if firstErr != nil {
				note.failed, note.first, note.err = failed, firstFail.name, s.fileErrText(firstErr)
			}
			s.trashToast(names, undo, reopen, unsaved, note)
		}
		if firstErr != nil {
			s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.fileErrText(firstErr)})
			if len(ok) == 0 { // nothing went: warn the same way a partial failure does
				s.notify(notice{kind: toastWarning, key: "trash", text: s.tr.TF("explorer_delete_failed", map[string]any{
					"Failed": failed, "First": firstFail.name, "Err": s.fileErrText(firstErr)})})
			}
		}
		if len(noTrash) == 0 {
			return
		}
		// No trash here: delete for good only if the user says so.
		pl := s.deleteLabel(noTrash)
		s.showModal(s.tr.T("explorer_delete_title"), s.tr.TF("explorer_delete_permanent", map[string]any{"Name": pl}),
			modalBtn{label: s.tr.T("btn_delete"), danger: true, act: func() {
				var dirs []string
				var gone []*node
				var perr error
				for _, n := range noTrash {
					if err := ide.Remove(root, n.path); err != nil {
						if perr == nil {
							perr = err
						}
						continue
					}
					s.closePath(n.path)
					gone = append(gone, n)
					dirs = append(dirs, filepath.Dir(n.path))
				}
				for _, dir := range uniqueDirs(dirs) {
					s.expReload(dir)
				}
				s.dropDeleted(gone)
				if len(gone) > 0 {
					s.status = s.tr.TF("explorer_deleted_permanent", map[string]any{"Name": s.deleteLabel(gone)})
				}
				if perr != nil {
					s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.fileErrText(perr)})
				}
			}},
			modalBtn{label: s.tr.T("btn_cancel"), def: true, cancel: true})
	}
	var dirty []string
	seen := map[string]bool{}
	for _, n := range nodes {
		for _, p := range s.dirtyPathsUnder(n.path) {
			if k := ide.PathKey(p); !seen[k] {
				seen[k] = true
				dirty = append(dirty, p)
			}
		}
	}
	// A habit built on single files must not delete a whole selection unasked.
	if s.sess != nil && s.sess.TrashNoAsk && len(dirty) == 0 && len(nodes) == 1 {
		trash()
		return
	}
	lost := false
	for _, p := range dirty {
		if s.docByPath(p) == nil { // a picture, disk or hex tab: no Undo restores it
			lost = true
			break
		}
	}
	// With changes that are lost for good, Enter must not confirm.
	btns := []modalBtn{{label: s.tr.T("btn_move_to_trash"), def: !lost, act: trash}}
	if s.sess != nil && len(dirty) == 0 {
		btns = append(btns, modalBtn{label: s.tr.T("btn_trash_no_ask"), act: func() {
			s.sess.TrashNoAsk = true
			s.touch()
			trash()
		}})
	}
	btns = append(btns, modalBtn{label: s.tr.T("btn_cancel"), def: lost, cancel: true})
	var msg string
	msg = s.tr.TF("explorer_delete_confirm", map[string]any{"Name": s.deleteLabel(nodes)})
	if len(nodes) > 1 {
		for i, n := range nodes {
			if i == 6 {
				msg += "\n…"
				break
			}
			msg += "\n" + n.name
		}
	}
	if len(dirty) > 0 {
		msg += "\n\n" + s.tr.TF("explorer_delete_unsaved", map[string]any{"Count": len(dirty), "Name": filepath.Base(dirty[0])})
		if lost {
			msg += "\n\n" + s.tr.T("explorer_delete_unsaved_lost")
		}
	}
	s.showModal(s.tr.T("explorer_delete_title"), msg, btns...)
}

// uniqueDirs drops the repeated folders of a list, keeping the order.
func uniqueDirs(dirs []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range dirs {
		if k := ide.PathKey(d); !seen[k] {
			seen[k] = true
			out = append(out, d)
		}
	}
	return out
}

// groupUndo is one undo of several: it runs the undos not done yet, remembers
// the ones that worked, and reports an error the user can fix in preference to
// any other, so Undo Delete keeps the entry when something can still be done.
func groupUndo(undos []func() error) func() error {
	done := make([]bool, len(undos))
	return func() error {
		var first error
		for i, u := range undos {
			if done[i] {
				continue
			}
			err := u()
			if err == nil || errors.Is(err, ide.ErrNotInTrash) {
				done[i] = true
			}
			if err != nil && (first == nil || (!undoRetryable(first) && undoRetryable(err))) {
				first = err
			}
		}
		return first
	}
}

// unsavedTextsUnder is the text of the open files at or below path that have
// unsaved edits, by path.
func (s *state) unsavedTextsUnder(path string) map[string][]byte {
	var out map[string][]byte
	for _, p := range s.dirtyPathsUnder(path) {
		if d := s.docByPath(p); d != nil {
			if out == nil {
				out = map[string][]byte{}
			}
			out[p] = d.doc.Buf.Bytes()
		}
	}
	return out
}

// dirtyPathsUnder lists the open files at or below path that have unsaved
// edits (code, graphics, disk and hex tabs); deleting them closes their tabs
// and the edits are gone.
func (s *state) dirtyPathsUnder(path string) []string {
	key := ide.PathKey(path)
	var out []string
	seen := map[string]bool{}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			p := t.path()
			if p == "" || !t.modified() {
				continue
			}
			k := ide.PathKey(p)
			if seen[k] || (k != key && !strings.HasPrefix(k, key+string(filepath.Separator))) {
				continue
			}
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// trashStackMax is how many deletes Edit > Undo Delete remembers.
const trashStackMax = 10

// trashEntry is one delete that can be undone.
// trashNote carries what went wrong in a delete that partly worked.
type trashNote struct {
	failed int    // items that could not go
	first  string // name of the first of them
	err    string // why
	noUndo int    // deleted items that Undo Delete cannot bring back
}

type trashEntry struct {
	name   string
	dir    string
	dirs   []string // every folder the delete took items from (dir when empty)
	undo   func() error
	reopen []string // the tabs the delete closed
	// unsaved is the text of the tabs that had unsaved edits, by path: Undo
	// Delete puts it back into the reopened tab, still unsaved.
	unsaved map[string][]byte
}

// undoLastDelete undoes the newest delete that is still remembered.
func (s *state) undoLastDelete() {
	if n := len(s.trashStack); n > 0 {
		s.undoDelete(s.trashStack[n-1])
	}
}

// undoDelete puts e back and forgets it once that worked or the item is no
// longer in the trash. A failure the user can fix (the name is taken again,
// access denied) keeps the entry so Undo Delete can be tried again.
func (s *state) undoDelete(e *trashEntry) {
	err := e.undo()
	if err == nil || errors.Is(err, ide.ErrNotInTrash) || !undoRetryable(err) {
		for i, x := range s.trashStack {
			if x == e {
				s.trashStack = append(s.trashStack[:i:i], s.trashStack[i+1:]...)
				break
			}
		}
	}
	if err != nil {
		s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.fileErrText(err)})
		return
	}
	if len(e.dirs) == 0 {
		s.expReload(e.dir)
	}
	for _, d := range e.dirs {
		s.expReload(d)
	}
	for _, p := range e.reopen { // the tabs the delete closed come back
		if text, ok := e.unsaved[p]; ok {
			if od, err := s.openFile(p); err == nil {
				if !bytes.Equal(text, od.doc.Buf.Bytes()) {
					_, _ = od.doc.Buf.Edit(0, od.doc.Buf.Len(), text, buffer.Other)
				}
				s.show(od)
			}
			continue
		}
		s.openPath(p)
	}
	s.status = s.tr.TF("explorer_trash_restored", map[string]any{"Name": e.name})
}

// undoRetryable tells whether a failed undo may work later, after the user
// renames the clashing file or fixes the permission.
func undoRetryable(err error) bool {
	return errors.Is(err, ide.ErrExists) || errors.Is(err, fs.ErrExist) ||
		errors.Is(err, fs.ErrPermission) || errors.Is(err, ide.ErrInUse)
}

// openPathsUnder lists the files of the open tabs (code, pictures, disk
// images, hex) at or below path.
func (s *state) openPathsUnder(path string) []string {
	key := ide.PathKey(path)
	var out []string
	seen := map[string]bool{}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			p := t.path()
			if p == "" {
				continue
			}
			k := ide.PathKey(p)
			if seen[k] || (k != key && !strings.HasPrefix(k, key+string(filepath.Separator))) {
				continue
			}
			seen[k] = true
			out = append(out, p)
		}
	}
	return out
}

// trashToast tells that nodes went to the trash and offers to bring them back
// (where the system allows it) and, after "don't ask again", to ask again.
func (s *state) trashToast(nodes []*node, undo func() error, reopen []string, unsaved map[string][]byte, note trashNote) {
	var acts []toastAct
	kind := toastSuccess
	label := s.deleteLabel(nodes)
	text := s.tr.TF("explorer_deleted", map[string]any{"Name": label})
	if note.noUndo > 0 && undo != nil {
		text = s.tr.TF("explorer_deleted_some_no_undo", map[string]any{"Name": label, "NoUndo": note.noUndo})
	}
	if note.failed > 0 {
		kind = toastWarning
		args := map[string]any{"Name": label, "Failed": note.failed, "First": note.first, "Err": note.err, "NoUndo": note.noUndo}
		switch {
		case undo == nil:
			text = s.tr.TF("explorer_deleted_partial_no_undo", args)
		case note.noUndo > 0:
			text = s.tr.TF("explorer_deleted_partial_some_no_undo", args)
		default:
			text = s.tr.TF("explorer_deleted_partial", args)
		}
	}
	if undo != nil {
		var dirs []string
		for _, n := range nodes {
			dirs = append(dirs, filepath.Dir(n.path))
		}
		e := &trashEntry{name: s.deleteLabel(nodes), dir: filepath.Dir(nodes[0].path), dirs: uniqueDirs(dirs), undo: undo, reopen: reopen, unsaved: unsaved}
		s.trashStack = append(s.trashStack, e)
		if len(s.trashStack) > trashStackMax {
			s.trashStack = s.trashStack[len(s.trashStack)-trashStackMax:]
		}
		acts = append(acts, toastAct{label: s.tr.T("explorer_trash_undo"), primary: true, act: func() { s.undoDelete(e) }})
	} else {
		// Windows after the shell's own "delete for good?" question, a network
		// share, or an item that was not found in the Recycle Bin.
		if note.failed == 0 {
			text = s.tr.TF("explorer_deleted_no_undo", map[string]any{"Name": label})
		}
		s.status = text
	}
	if s.sess != nil && s.sess.TrashNoAsk {
		acts = append(acts, toastAct{label: s.tr.T("explorer_trash_ask_again"), act: func() {
			s.sess.TrashNoAsk = false
			s.touch()
			s.status = s.tr.T("explorer_trash_asking")
		}})
	}
	s.notify(notice{kind: kind, key: "trash", text: text, acts: acts})
}

func (s *state) finishDelete(n *node, err error, permanent bool) {
	if err != nil {
		s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.fileErrText(err)})
		return
	}
	s.closePath(n.path)
	s.expReload(filepath.Dir(n.path))
	if permanent {
		s.status = s.tr.TF("explorer_deleted_permanent", map[string]any{"Name": n.name})
		return
	}
	s.status = s.tr.TF("explorer_deleted", map[string]any{"Name": n.name})
}

func (s *state) expReveal(n *node) {
	s.revealPath(n.path)
}

// revealPath shows path in the system file manager; a failure shows a
// translated reason, not the system's text.
func (s *state) revealPath(path string) {
	if err := ide.Reveal(path); err != nil {
		s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.tr.T("fileerr_reveal")})
	}
}

func (s *state) copyPath(p string) {
	if s.gtx.Ops == nil {
		return
	}
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(p))})
	s.status = s.tr.T("explorer_path_copied")
}

// expMenu opens the context menu of a node.
func (s *state) expMenu(n *node, at image.Point) {
	if n.inImage() {
		s.expDiskMenu(n, at)
		return
	}
	items := []menuItem{
		{label: s.tr.T("explorer_new_file"), act: func() { s.exp.sel = n; s.expNew(false) }},
		{label: s.tr.T("explorer_new_folder"), act: func() { s.exp.sel = n; s.expNew(true) }},
	}
	if n == s.exp.root {
		items = append(items, menuItem{sep: true},
			menuItem{label: s.cmdTitle(ide.CmdFileCloseFolder), act: func() { s.runCommand(ide.CmdFileCloseFolder) }})
	} else {
		items = append(items, menuItem{sep: true},
			menuItem{label: s.tr.T("explorer_rename"), act: func() { s.expRename(n) }},
			menuItem{label: s.tr.T("explorer_duplicate"), disabled: n.cont, act: func() { s.expDuplicate(n) }},
			menuItem{label: s.deleteMenuLabel(n), act: func() { s.expDelete(n) }})
	}
	if add := s.diskTargetItems(n); len(add) > 0 {
		items = append(items, menuItem{sep: true})
		items = append(items, add...)
	}
	items = append(items, menuItem{sep: true},
		menuItem{label: s.tr.T("explorer_reveal"), act: func() { s.expReveal(n) }},
		menuItem{label: s.tr.T("explorer_copy_path"), act: func() { s.copyPath(n.path) }},
		menuItem{label: s.tr.T("explorer_refresh"), act: func() { s.exp.lastRefresh = time.Time{}; s.expRefresh() }})
	s.openContext(items, at)
}

// ---- drawing ----

// chip is the icon of a file: a letter in a box of a hue of the theme.
type chip struct {
	letter string
	hue    chipHue
}

type chipHue uint8

const (
	hueBlue chipHue = iota
	hueGreen
	hueOrange
	huePurple
	hueRed
	hueText
	hueGrey
)

// col is the chip's colour in the active theme.
func (c chip) col() color.NRGBA {
	h := &tok().Hue
	switch c.hue {
	case hueBlue:
		return h.Blue
	case hueGreen:
		return h.Green
	case hueOrange:
		return h.Orange
	case huePurple:
		return h.Purple
	case hueRed:
		return h.Red
	case hueText:
		return tok().TextSecondary
	}
	return h.Grey
}

var (
	chipAsm   = chip{"A", hueBlue}
	chipBasic = chip{"B", hueGreen}
	chipC     = chip{"C", hueOrange}
	chipGfx   = chip{"G", huePurple}
	chipBin   = chip{"#", hueRed}
	chipText  = chip{"T", hueText}
	chipMD    = chip{"M", hueText}
	chipCfg   = chip{"=", hueText}
	chipOther = chip{"·", hueGrey}
)

// fileChip picks the icon of a file by its type.
func fileChip(name string) chip {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".asm", ".s", ".a65", ".a", ".inc", ".tas", ".src", ".dasm":
		return chipAsm
	case ".bas", ".sbs", ".tsb", ".sbas", ".pet":
		return chipBasic
	case ".c", ".h", ".cc", ".cpp", ".p8":
		return chipC
	case ".prg", ".bin", ".d64", ".d71", ".d81", ".crt", ".t64", ".tap", ".sid", ".p00":
		return chipBin
	case ".md":
		return chipMD
	case ".toml", ".json", ".cfg", ".ini":
		return chipCfg
	case ".txt":
		return chipText
	}
	if gfxed.IsGraphicsFile(name) {
		return chipGfx
	}
	return chipOther
}

// drawChip draws a file's icon in the box ic (dim: a hidden file).
func (s *state) drawChip(gtx layout.Context, ic image.Rectangle, c chip, dim bool) {
	col := c.col()
	if dim {
		col.A = 0x80
	}
	fill(gtx, ic, theme.Mix(tok().Chrome, c.col(), 0.22))
	outline(gtx, ic, col)
	lw := s.textW(gtx, c.letter, unit.Sp(9))
	s.drawText(gtx, image.Pt(ic.Min.X+(ic.Dx()-lw)/2, ic.Min.Y+s.vcenter(gtx, unit.Sp(9), ic.Dy())-1), c.letter, unit.Sp(9), col, 0)
}

// layoutSidebar draws the explorer in its own area.
func (s *state) layoutSidebar(gtx layout.Context, org image.Point) {
	e := &s.exp
	e.org = org
	size := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: size}, tok().Chrome)
	hh := gtx.Dp(26)
	titleW := size.X - gtx.Dp(16)
	if e.root != nil {
		titleW = s.expHeaderButtons(gtx, size.X, hh) - gtx.Dp(14)
	}
	s.drawText(gtx, image.Pt(gtx.Dp(10), s.vcenter(gtx, expTextSp, hh)), strings.ToUpper(s.tr.T("explorer_title")), expTextSp, tok().TextSecondary, titleW)

	if e.root == nil {
		msg := s.tr.T("explorer_empty")
		s.drawText(gtx, image.Pt(gtx.Dp(10), hh+gtx.Dp(8)), msg, expTextSp, tok().TextSecondary, size.X-gtx.Dp(20))
		btn := image.Rect(gtx.Dp(10), hh+gtx.Dp(34), size.X-gtx.Dp(10), hh+gtx.Dp(60))
		s.dialogBtn(gtx, &e.openBtn, btn, s.cmdTitle(ide.CmdFileOpenFolder), expTextSp, true, func() { s.runCommand(ide.CmdFileOpenFolder) })
		btn2 := btn.Add(image.Pt(0, btn.Dy()+gtx.Dp(6)))
		s.dialogBtn(gtx, &e.newBtn, btn2, s.cmdTitle(ide.CmdFileNewProject), expTextSp, false, func() { s.runCommand(ide.CmdFileNewProject) })
		return
	}

	rowH := gtx.Dp(expRowDp)
	list := image.Rect(0, hh, size.X, size.Y)
	e.visRows = max(list.Dy()/rowH, 1)
	if e.dirty {
		e.flatten()
	}
	e.top = min(max(e.top, 0), max(len(e.rows)-e.visRows, 0))

	// Keys and the keyboard focus.
	if e.focusReq {
		e.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &e.tag})
	}
	fs := e.keyFilters()
	focused := gtx.Source.Focused(&e.tag)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			s.expKey(ke.Name, ke.Modifiers)
		}
	}
	if e.dirty {
		e.flatten()
	}

	// Mouse.
	for _, pe := range areaS(gtx, &e.tag, list, pointer.Press|pointer.Scroll|pointer.Drag|pointer.Release|pointer.Cancel, pointer.CursorDefault,
		sem{label: s.tr.T("explorer_title"), desc: s.tr.T("a11y_tree")}) {
		switch pe.Kind {
		case pointer.Drag:
			if e.drag.src == nil {
				break
			}
			if !e.drag.active && (pe.Position.Sub(e.drag.start).X > dragThreshold || pe.Position.Sub(e.drag.start).X < -dragThreshold ||
				pe.Position.Sub(e.drag.start).Y > dragThreshold || pe.Position.Sub(e.drag.start).Y < -dragThreshold) {
				e.drag.active = true
			}
			if e.drag.active {
				e.drag.over = nil
				if i := e.top + int(pe.Position.Y)/rowH; pe.Position.Y >= 0 && i >= 0 && i < len(e.rows) {
					e.drag.over = e.rows[i].n
				}
				gtx.Execute(op.InvalidateCmd{})
			}
		case pointer.Release, pointer.Cancel:
			d := e.drag
			e.drag = dragState{}
			if d.active && pe.Kind == pointer.Release {
				s.expDropMany(s.expDragSources(d.src), d.over)
			} else if d.collapse != nil && pe.Kind == pointer.Release {
				e.sel, e.multi, e.anchor = d.collapse, nil, d.collapse
				s.expActivate(d.collapse)
			}
			gtx.Execute(op.InvalidateCmd{})
		case pointer.Scroll:
			e.acc += pe.Scroll.Y
			if d := int(e.acc) / rowH; d != 0 {
				e.top = min(max(e.top+d, 0), max(len(e.rows)-e.visRows, 0))
				e.acc -= float32(d * rowH)
			}
		case pointer.Press:
			e.focusReq = true
			i := e.top + (int(pe.Position.Y))/rowH
			if i < 0 || i >= len(e.rows) {
				break
			}
			n := e.rows[i].n
			inMulti := len(e.multi) > 1 && e.multi[n]
			prev := e.sel
			if !inMulti || pe.Buttons == pointer.ButtonSecondary && !inMulti {
				e.sel = n
			}
			if pe.Buttons == pointer.ButtonPrimary && n != e.root && (!n.dir && !n.cont || n.virt) {
				e.drag = dragState{src: n, start: pe.Position}
			}
			switch {
			case pe.Buttons == pointer.ButtonSecondary:
				s.expMenu(n, org.Add(image.Pt(int(pe.Position.X), hh+int(pe.Position.Y))))
			case pe.Buttons != pointer.ButtonPrimary:
			case pe.Modifiers&key.ModShift != 0:
				s.expSelectRange(n, prev)
			case pe.Modifiers&key.ModShortcut != 0:
				s.expSelectToggle(n, prev)
			case inMulti:
				// A press inside the selection may start a drag of all of it;
				// without a drag the release collapses it to this row.
				e.drag.collapse = n
			default:
				e.multi, e.anchor = nil, n
				s.expActivate(n)
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	// Rows.
	defer clip.Rect(list).Push(gtx.Ops).Pop()
	indent, chev := gtx.Dp(expIndentDp), gtx.Dp(14)
	for i := e.top; i < len(e.rows) && i < e.top+e.visRows+1; i++ {
		rw := e.rows[i]
		y := hh + (i-e.top)*rowH
		r := image.Rect(0, y, size.X, y+rowH)
		semOnly(gtx, r, s.treeRowSem(rw.n, rw.n == e.sel || e.multi[rw.n]))
		if rw.n == e.sel || e.multi[rw.n] {
			c := tok().Hover
			if focused {
				c = tok().Selection
			}
			fill(gtx, r, c)
		}
		x := gtx.Dp(6) + rw.depth*indent
		fg, chevC := tok().Text, tok().TextSecondary
		if rw.n.dim {
			fg = tok().TextSecondary
		}
		if focused && (rw.n == e.sel || e.multi[rw.n]) {
			fg, chevC = tok().OnSelection(fg), tok().OnSelection(chevC)
		}
		if rw.n.dir {
			chevron(gtx, image.Rect(x, y, x+chev, y+rowH), rw.n.open, chevC)
		}
		x += chev + gtx.Dp(2)
		ic := image.Rect(x, y+(rowH-chev)/2, x+chev, y+(rowH+chev)/2)
		if rw.n.dir && !rw.n.cont {
			drawFolder(gtx, ic, folderColor(rw.n.dim))
		} else {
			c := fileChip(rw.n.name)
			if rw.n.virt {
				c = diskEntryChip(rw.n.ent)
			}
			s.drawChip(gtx, ic, c, rw.n.dim)
		}
		x += chev + gtx.Dp(6)
		label := rw.n.name
		if rw.n == e.root {
			label = strings.ToUpper(label)
		}
		if e.edit != nil && e.edit.row() == rw.n {
			s.layoutEdit(gtx, r, x)
			continue
		}
		w := s.drawText(gtx, image.Pt(x, y+s.vcenter(gtx, expTextSp, rowH)), label, expTextSp, fg, size.X-x-gtx.Dp(4))
		if e.drag.active && rw.n == e.drag.over {
			outline(gtx, r, tok().Focus)
		}
		if rw.n.loading && rw.n.dir {
			s.drawText(gtx, image.Pt(x+w+gtx.Dp(6), y+s.vcenter(gtx, expTextSp, rowH)), "…", expTextSp, tok().TextSecondary, 0)
		}
		if rw.n.err != nil && rw.n.dir {
			s.drawText(gtx, image.Pt(x+w+gtx.Dp(6), y+s.vcenter(gtx, expTextSp, rowH)), "!", expTextSp, tok().Error, 0)
		}
	}
	s.drawEditErr(gtx, size)
}

func folderColor(dim bool) color.NRGBA {
	if dim {
		// Half way to the background, but never below 3:1 against it.
		c := theme.Mix(tok().Chrome, tok().Hue.Yellow, 0.5)
		for f := 0.6; f <= 1 && theme.Contrast(c, tok().Chrome) < 3; f += 0.1 {
			c = theme.Mix(tok().Chrome, tok().Hue.Yellow, f)
		}
		return c
	}
	return tok().Hue.Yellow
}

// drawFolder draws a small folder in r.
func drawFolder(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	w, h := r.Dx(), r.Dy()
	tabH := max(h/5, 2)
	fill(gtx, image.Rect(r.Min.X, r.Min.Y+h/5, r.Min.X+w/2, r.Min.Y+h/5+tabH), c)
	fill(gtx, image.Rect(r.Min.X, r.Min.Y+h/5+tabH-1, r.Max.X, r.Max.Y-h/8), c)
}

// ---- the user's own file operations on disk, used by the shell ----

// expNarrowDp is the window width in dp below which the explorer collapses
// by itself; it comes back when the window is wider.
const expNarrowDp = 720

// sidebarWidthPx is the width of the explorer in pixels, 0 when hidden.
func (s *state) sidebarWidthPx(gtx layout.Context) int {
	s.exp.narrow = gtx.Constraints.Max.X < gtx.Dp(expNarrowDp)
	if !s.exp.narrow {
		s.exp.forced = false
	}
	if !s.exp.visible || s.exp.narrow && !s.exp.forced {
		return 0
	}
	w := gtx.Dp(unit.Dp(s.exp.width))
	return min(max(w, gtx.Dp(expMinW)), max(gtx.Constraints.Max.X/2, gtx.Dp(expMinW)))
}

// keyFilters are the keys the tree reads.
func (e *projectTree) keyFilters() []event.Filter {
	fs := []event.Filter{}
	for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NameReturn,
		key.NameEnter, key.NameHome, key.NameEnd, key.NamePageUp, key.NamePageDown, key.NameF2, key.NameEscape, key.NameSpace} {
		fs = append(fs, key.Filter{Focus: &e.tag, Name: n})
	}
	return append(fs, key.Filter{Focus: &e.tag, Name: key.NameDeleteForward},
		key.Filter{Focus: &e.tag, Name: key.NameDeleteBackward, Required: key.ModShortcut},
		key.FocusFilter{Target: &e.tag})
}
