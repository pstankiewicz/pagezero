package ui

import (
	"path/filepath"

	"pagezero/internal/localhist"
	"pagezero/internal/search"
)

// A bulk edit (Replace in Files, Rename Symbol) changes open buffers, which
// have their own undo, and rewrites closed files on disk, which have none. The
// state keeps one record of the last bulk edit: the text the closed files had
// before, and the checksum of what was written, so one command (or the toast
// button) puts them back. A file that changed after the edit is left alone.

// bulkUndoMax bounds the bytes kept for the undo of one bulk edit; files past
// it are rewritten without a way back and the toast says so.
const bulkUndoMax = 16 << 20

type bulkFile struct {
	rel    string
	before []byte
	wrote  [32]byte
}

// bulkDoc is an open buffer the edit changed: ver is its version after the
// last step of the edit, steps how many undo steps the edit made in it.
type bulkDoc struct {
	od    *openDoc
	ver   uint64
	steps int
}

type bulkUndo struct {
	kind  string // "all", "matches" or "rename"
	root  string
	files []bulkFile
	docs  []bulkDoc
	size  int
	lost  int // files rewritten that the record could not keep
	// keep, when set, gets the text of a closed file before it is rewritten
	// (the local history).
	keep func(rel string, before []byte)
}

// addFile records a rewritten closed file. A file already in the record keeps
// its first text and takes the new checksum.
func (u *bulkUndo) addFile(rel string, before []byte, wrote [32]byte) {
	if u.keep != nil {
		u.keep(rel, before)
	}
	for i := range u.files {
		if u.files[i].rel == rel {
			u.files[i].wrote = wrote
			return
		}
	}
	if u.size+len(before) > bulkUndoMax {
		u.lost++
		return
	}
	u.size += len(before)
	u.files = append(u.files, bulkFile{rel, before, wrote})
}

// addDoc records one undo step made in an open buffer.
func (u *bulkUndo) addDoc(od *openDoc) {
	ver := od.doc.Buf.Version()
	for i := range u.docs {
		if u.docs[i].od == od {
			u.docs[i].ver = ver
			u.docs[i].steps++
			return
		}
	}
	u.docs = append(u.docs, bulkDoc{od, ver, 1})
}

func (u *bulkUndo) empty() bool { return len(u.files) == 0 && len(u.docs) == 0 }

// snapshotRaw reads the closed files about to be rewritten, up to the cap. A
// file that cannot be read is simply not in the result.
func snapshotRaw(root string, rels []string) map[string][]byte {
	out := make(map[string][]byte, len(rels))
	size := 0
	for _, rel := range rels {
		data, err := search.ReadRaw(root, rel)
		if err != nil || size+len(data) > bulkUndoMax {
			continue
		}
		size += len(data)
		out[rel] = data
	}
	return out
}

// beginBulk starts a record of kind, or continues the last one when it is of
// the same kind and keep is set (per-match replacements pile up in one).
func (s *state) beginBulk(kind, root string, keep bool) *bulkUndo {
	if keep && s.bulk != nil && s.bulk.kind == kind && s.bulk.root == root {
		return s.bulk
	}
	s.bulk = &bulkUndo{kind: kind, root: root}
	act := localhist.ActionReplace
	if kind == "rename" {
		act = localhist.ActionRename
	}
	s.bulk.keep = func(rel string, before []byte) {
		s.histKeep(filepath.Join(root, filepath.FromSlash(rel)), before, act)
	}
	return s.bulk
}

func (s *state) bulkUndoAvailable() bool { return s.bulk != nil && !s.bulk.empty() }

// bulkToast says what a bulk edit did and offers the undo.
func (s *state) bulkToast(text string) {
	s.status = text
	u := s.bulk
	if u == nil || u.empty() {
		s.notify(notice{kind: toastSuccess, key: "bulk", text: text})
		return
	}
	n := notice{kind: toastSuccess, key: "bulk", text: text,
		acts: []toastAct{{label: s.tr.T("bulk_undo_btn"), act: s.undoBulk, primary: true}}}
	if u.lost > 0 {
		n.detail = s.tr.TF("bulk_undo_partial", map[string]any{"Files": u.lost})
	}
	s.notify(n)
}

// undoBulk puts back the files and buffers of the last bulk edit.
func (s *state) undoBulk() {
	u := s.bulk
	if u == nil || u.empty() {
		s.status = s.tr.T("bulk_undo_none")
		return
	}
	s.bulk = nil
	s.dropToastKey("bulk")
	restored, skipped := 0, 0
	x := s.symIndex()
	for _, f := range u.files {
		if err := search.RestoreFile(u.root, f.rel, f.before, f.wrote); err != nil {
			skipped++
			continue
		}
		restored++
		s.docReloaded(filepath.Join(u.root, filepath.FromSlash(f.rel))) // a clean tab of the file takes the old text
		if x != nil {
			x.UpdateFile(f.rel)
		}
	}
	for _, d := range u.docs {
		open := false
		for _, od := range s.docs {
			if od == d.od {
				open = true
			}
		}
		if !open || d.od.doc.Buf.Version() != d.ver {
			skipped++
			continue
		}
		for i := 0; i < d.steps; i++ {
			d.od.ed.UndoStep()
		}
		restored++
	}
	args := map[string]any{"Files": restored, "Skipped": skipped}
	if skipped > 0 {
		s.status = s.tr.TF("bulk_undo_done_skipped", args)
		return
	}
	s.status = s.tr.TF("bulk_undo_done", args)
}
