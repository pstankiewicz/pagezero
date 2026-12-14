package ui

import (
	"path/filepath"

	"pagezero/internal/ide"
)

// Dragging files and folders of the tree onto a folder moves them there. The
// move stays inside the project folder, never replaces an entry of the same
// name, and can be undone from the toast (Move back).

type movedPair struct{ from, to string }

// expMoveMany moves the real (not disk-image) nodes of srcs into the folder of
// over (over itself when it is a folder, else the folder it is in).
func (s *state) expMoveMany(srcs []*node, over *node) {
	e := &s.exp
	if e.root == nil || over == nil || over.virt {
		return
	}
	dir := over.realDir()
	root := e.root.path
	var done []movedPair
	var failed error
	for _, n := range srcs {
		if n == e.root || n.inImage() || n.virt || n.path == "" {
			continue
		}
		to, err := ide.Move(root, n.path, dir)
		if err != nil {
			failed = err
			continue
		}
		if to == n.path {
			continue
		}
		s.renamePath(n.path, to)
		done = append(done, movedPair{n.path, to})
	}
	if failed != nil {
		s.status = s.tr.TF("explorer_error", map[string]any{"Err": s.fileErrText(failed)})
	}
	if len(done) == 0 {
		return
	}
	for _, p := range done {
		s.expReload(filepath.Dir(p.from))
	}
	s.expReload(dir)
	e.pendingSel = done[0].to
	s.moveToast(done, dir)
}

func (s *state) moveToast(done []movedPair, dir string) {
	text := s.tr.TF("explorer_moved", map[string]any{"Count": len(done), "Name": filepath.Base(dir)})
	s.status = text
	s.notify(notice{kind: toastSuccess, key: "move", text: text,
		acts: []toastAct{{label: s.tr.T("explorer_move_undo"), act: func() { s.undoMove(done) }, primary: true}}})
}

// undoMove puts the moved entries back where they were; one whose old place
// is taken now stays where it is.
func (s *state) undoMove(done []movedPair) {
	e := &s.exp
	if e.root == nil {
		return
	}
	back, left := 0, 0
	for i := len(done) - 1; i >= 0; i-- {
		p := done[i]
		to, err := ide.Move(e.root.path, p.to, filepath.Dir(p.from))
		if err != nil || to != p.from {
			left++
			continue
		}
		s.renamePath(p.to, p.from)
		s.expReload(filepath.Dir(p.to))
		s.expReload(filepath.Dir(p.from))
		back++
	}
	s.status = s.tr.TF("explorer_move_undone", map[string]any{"Count": back, "Left": left})
}
