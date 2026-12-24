package ui

import (
	"bytes"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/fsutil"
	"pagezero/internal/gitdiff"
	"pagezero/internal/localhist"
	"pagezero/internal/search"
)

// Changes made outside the editor to an open file (git pull, git checkout,
// another editor). Nothing polls: the window looks at the stat of every open
// file when it gets the focus, off the UI thread, and a save looks at its own
// file first. A clean tab follows the disk, a tab with unsaved edits asks, a
// file that is gone marks its tab, and a save never replaces a newer file or
// recreates a gone one without a question.

// extState is what a document knows of its file on disk.
type extState struct {
	sig  fileSig // the stat the text was last in step with (load, save, reload)
	seen fileSig // the stat a toast was already shown for
	gone bool    // the file was deleted or renamed outside
	// hash is the content hash of the file at sig, kept only when the file
	// system's mtime is coarse (see coarseSig): there a rewrite of the same
	// size within the same tick leaves the stat as it was, and only the
	// content tells.
	hash   uint64
	hashed bool
}

// extHashMax bounds what is read to hash a file or to look for a renamed one.
const extHashMax = 1 << 20

// extRenameScan bounds the directory entries looked at for a renamed file.
const extRenameScan = 500

// extUI is the window's part: one check runs at a time.
type extUI struct {
	busy bool
	// again asks for one more quiet check when the one that runs ends: git
	// changed the files while it was reading them.
	again bool
	// then is the flow a save is part of (close the tab, quit, Save All); a
	// save question asked meanwhile takes it, and its answer carries on.
	then func()
	// reloaded is set when the answer to "File changed on disk" was Reload:
	// the flow that asked (:wq) drops its write, as vim does.
	reloaded bool
}

// extResume runs a flow that saves; when a save in it asks a question, the
// answer continues the flow instead of dropping it.
func (s *state) extResume(then func()) {
	s.ext.then = then
	then()
	s.ext.then = nil
}

// saveAllThen is saveAll for a flow that goes on after it (Build, Run, Apply
// changes): when a save asks "File changed on disk" and the answer lets the
// save through, again runs the flow from its start. Cancel drops it.
func (s *state) saveAllThen(again func()) bool {
	s.ext.then = again
	ok := s.saveAll()
	s.ext.then = nil
	return ok
}

// extTrack remembers the stat the document's text is in step with.
// It is the one call every write of the document's file and every (re)load of
// its text ends with (TestExtEveryWriterTracks walks them).
func (s *state) extTrack(od *openDoc) {
	od.ext = extState{}
	if od.doc.Path != "" {
		s.extStamp(od, statSig(od.doc.Path))
	}
}

// extStamp sets the state to "in step with the file at sig". On a file system
// with a coarse mtime the content hash is read off the UI thread and added
// when it is done, if the file is still the one at sig.
func (s *state) extStamp(od *openDoc, sig fileSig) {
	od.ext = extState{sig: sig}
	if !coarseSig(sig) {
		return
	}
	path := od.doc.Path
	s.bg(func() func() {
		data, err := extReadFile(path)
		if err == nil && statSig(path) != sig {
			err = io.ErrUnexpectedEOF // changed meanwhile: no hash for this stat
		}
		return func() {
			if err == nil && s.hasDocument(od) && od.doc.Path == path && od.ext.sig == sig {
				od.ext.hash, od.ext.hashed = hashBytes(data), true
			}
		}
	})
}

// coarseSig says whether the mtime of a stat looks rounded to 2 seconds (FAT,
// some network shares): then an equal stat does not prove an equal file.
func coarseSig(sig fileSig) bool {
	return sig.exists && sig.size <= extHashMax && sig.mod.Nanosecond() == 0 && sig.mod.Unix()%2 == 0
}

func hashBytes(b []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(b)
	return h.Sum64()
}

// extReadFile reads a file of at most extHashMax bytes.
func extReadFile(path string) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, extHashMax+1))
	if err == nil && len(data) > extHashMax {
		err = io.ErrShortBuffer
	}
	return data, err
}

// statSig stats a path.
func statSig(path string) fileSig {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return fileSig{}
	}
	return fileSig{exists: true, mod: fi.ModTime(), size: fi.Size()}
}

// extWatched says whether a document stands for a file the checks apply to.
func extWatched(od *openDoc) bool {
	return od != nil && od.doc.Path != "" && od.gitDiff == nil && od.cmpBase == nil && od.prg == nil && od.title == ""
}

// extName is the name of a document's file in messages.
func (s *state) extName(od *openDoc) string {
	if r := s.relPath(od); r != "" {
		return r
	}
	return od.doc.Name()
}

type extJob struct {
	od   *openDoc
	path string
	sig  fileSig
	gone bool
	// hash is the content hash of the file at sig (hashed: it is known).
	hash   uint64
	hashed bool
	// known is the text the file had at sig, to look for a renamed file by
	// content; nil when not known.
	known []byte
}

type extResult struct {
	extJob
	now     fileSig
	data    []byte
	vanish  bool
	changed bool
	moved   string // the file a vanished one was renamed to (same folder)
}

// extCheckAll looks at every open file off the UI thread.
func (s *state) extCheckAll() { s.extCheck(false) }

// extCheck is extCheckAll; a quiet check (after a Git operation) keeps the
// status line, so the Git note is not replaced by "reloaded".
func (s *state) extCheck(quiet bool) {
	if s.ext.busy {
		if quiet {
			s.ext.again = true
		}
		return
	}
	var jobs []extJob
	for _, od := range s.docs {
		if extWatched(od) {
			j := extJob{od: od, path: od.doc.Path, sig: od.ext.sig, gone: od.ext.gone, hash: od.ext.hash, hashed: od.ext.hashed}
			if od.hDisk != nil && od.hMod.Equal(od.ext.sig.mod) && od.hSize == od.ext.sig.size {
				j.known = od.hDisk
			}
			jobs = append(jobs, j)
		}
	}
	bjobs := s.binJobs()
	if len(jobs) == 0 && len(bjobs) == 0 {
		return
	}
	s.ext.busy = true
	s.bg(func() func() {
		var res []extResult
		for _, j := range jobs {
			now := statSig(j.path)
			switch {
			case !now.exists:
				if !j.gone && j.sig.exists {
					res = append(res, extResult{extJob: j, vanish: true, moved: s.extFindMoved(j)})
				}
			case now != j.sig || j.gone:
				if now.size > document.MaxSize {
					continue
				}
				data, err := fsutil.ReadRegular(j.path)
				if err != nil {
					continue
				}
				res = append(res, extResult{extJob: j, now: now, data: data, changed: true})
			case j.hashed:
				// The stat is the same, but it cannot tell on this file system.
				if data, err := extReadFile(j.path); err == nil && hashBytes(data) != j.hash {
					res = append(res, extResult{extJob: j, now: now, data: data, changed: true})
				}
			}
		}
		var bres []binResult
		for _, j := range bjobs {
			if r, ok := binCheck(j); ok {
				bres = append(bres, r)
			}
		}
		return func() {
			s.ext.busy = false
			status := s.status
			for _, r := range res {
				s.extApply(r)
			}
			for _, r := range bres {
				s.binExtApply(r)
			}
			if quiet {
				s.status = status
			}
			if s.ext.again {
				s.ext.again = false
				s.extCheck(true)
			}
		}
	})
}

// extFindMoved looks in the folder of a vanished file for one with the same
// size and the same content (an outside rename). It runs off the UI thread.
func (s *state) extFindMoved(j extJob) string {
	var want uint64
	switch {
	case j.known != nil:
		want = hashBytes(j.known)
	case j.hashed:
		want = j.hash
	default:
		return ""
	}
	if j.sig.size > extHashMax {
		return ""
	}
	dir := filepath.Dir(j.path)
	f, err := os.Open(dir)
	if err != nil {
		return ""
	}
	defer f.Close()
	ents, _ := f.ReadDir(extRenameScan)
	for _, e := range ents {
		p := filepath.Join(dir, e.Name())
		if p == j.path || !e.Type().IsRegular() {
			continue
		}
		if fi, err := e.Info(); err != nil || fi.Size() != j.sig.size {
			continue
		}
		if data, err := extReadFile(p); err == nil && hashBytes(data) == want {
			return p
		}
	}
	return ""
}

// extSameText says whether the file just read holds the text the tab is
// already in step with: a touch, or a rewrite with equal bytes.
func extSameText(od *openDoc, data []byte) bool {
	if !od.doc.Buf.Modified() {
		var b bytes.Buffer
		return od.doc.Buf.Encode(&b) == nil && bytes.Equal(b.Bytes(), data)
	}
	if od.ext.hashed && hashBytes(data) == od.ext.hash {
		return true
	}
	return od.hDisk != nil && od.hMod.Equal(od.ext.sig.mod) && od.hSize == od.ext.sig.size && bytes.Equal(od.hDisk, data)
}

// extApply takes one result in, unless the document moved on meanwhile.
func (s *state) extApply(r extResult) {
	od := r.od
	if !s.hasDocument(od) || od.doc.Path != r.path || od.ext.sig != r.sig || od.ext.gone != r.gone {
		return
	}
	name := s.extName(od)
	if r.vanish {
		od.ext.gone, od.ext.sig = true, fileSig{}
		s.status = s.tr.TF("ext_gone_toast", map[string]any{"Name": name})
		n := notice{kind: toastWarning, key: "ext:" + r.path, sticky: true, text: s.status}
		if r.moved != "" {
			to := r.moved
			n.acts = []toastAct{{label: s.tr.TF("ext_follow", map[string]any{"Name": filepath.Base(to)}), primary: true, act: func() {
				if s.hasDocument(od) && od.doc.Path == r.path {
					s.renamePath(r.path, to)
					s.extStamp(od, statSig(od.doc.Path))
					s.status = s.tr.TF("ext_followed", map[string]any{"Name": filepath.Base(to)})
				}
			}}}
		}
		s.notify(n)
		return
	}
	if extSameText(od, r.data) {
		// A touch or an equal rewrite: nothing to tell.
		if od.hDisk != nil && bytes.Equal(od.hDisk, r.data) {
			od.hMod, od.hSize = r.now.mod, r.now.size
		}
		s.extStamp(od, r.now)
		return
	}
	nt := buffer.New(r.data)
	s.histKeepMode(r.path, r.data, localhist.ActionOutside, true)
	if !od.doc.Buf.Modified() {
		if s.reloadDoc(od, nt, r.now, true) {
			s.status = s.tr.TF("ext_status_reloaded", map[string]any{"Name": name})
		}
		return
	}
	if od.ext.seen == r.now {
		return
	}
	od.ext.seen = r.now
	diskBinary := document.NotText(r.data) != ""
	toastText := s.tr.TF("ext_dirty_toast", map[string]any{"Name": name})
	if diskBinary {
		// The file is not text now. Keep mine must not mark the disk version as
		// in step: a save still asks (extBlocksSave) and keeps a copy of it.
		toastText = s.tr.TF("ext_dirty_binary_toast", map[string]any{"Name": name})
	}
	s.notify(notice{kind: toastWarning, key: "ext:" + r.path, sticky: true,
		text: toastText,
		acts: []toastAct{
			{label: s.tr.T("ext_dirty_reload"), danger: true, act: func() {
				if s.hasDocument(od) && od.doc.Path == r.path {
					kept := s.histKeeps(od)
					s.histKeepBuffer(od, localhist.ActionDiscard)
					if s.reloadDoc(od, nt, r.now, true) {
						s.status = s.reloadedLostMsg(kept, map[string]any{"Name": name})
					}
				}
			}},
			{label: s.tr.T("ext_dirty_keep"), primary: true, act: func() {
				if s.hasDocument(od) && od.doc.Path == r.path {
					if !diskBinary {
						od.ext.sig, od.ext.gone = r.now, false
					}
					if diskBinary {
						s.status = s.tr.TF("ext_kept_binary", map[string]any{"Name": name})
					} else {
						s.status = s.tr.TF("ext_kept", map[string]any{"Name": name})
					}
				}
			}},
		}})
}

// saveNewerMsg is the question before a save over a newer file; it says the
// replaced version is kept only when the local history keeps it.
func (s *state) saveNewerMsg(od *openDoc, args map[string]any) string {
	if s.histKeepsFile(od) {
		return s.tr.TF("ext_save_newer_msg", args)
	}
	return s.tr.TF("ext_save_newer_msg_off", args)
}

// reloadedLostMsg is the status after a reload that dropped unsaved edits; it
// says the edits are in the history only when kept is true.
func (s *state) reloadedLostMsg(kept bool, args map[string]any) string {
	if kept {
		return s.tr.TF("ext_reloaded_lost", args)
	}
	return s.tr.TF("ext_reloaded_lost_off", args)
}

// reloadDoc is the one way a document takes the text of its file from disk
// (outside change, ":e!", a reload after the app wrote the file). It touches
// only the span that differs so the cursors and the scroll position stay
// where they are and the lines between two changes keep their bookmarks,
// breakpoints and folds (see lineSpans), takes the line ending and the mixed mark from the disk
// text (so a Save keeps the file's style), marks the tab saved and in step
// with the stat at now. With undoable false the undo history is dropped too,
// so Undo cannot bring the old text back as an unsaved change.
//
// It decides again whether the new bytes are text (document.NotText): bytes
// that are not text make the tab read-only with the not-text notice, and
// text in a tab that was not text makes it editable again. It reports true
// when the tab holds text after the reload; a caller says "reloaded" only
// then.
func (s *state) reloadDoc(od *openDoc, nt *buffer.Buffer, now fileSig, undoable bool) bool {
	b := od.doc.Buf
	why := document.NotText(nt.Bytes())
	wasNot := od.doc.NotText != ""
	b.SetReadOnly(false) // the new text may be swapped in; read-only is set again below
	old, text := b.Bytes(), nt.Bytes()
	if !bytes.Equal(old, text) {
		before := od.ed.Carets()
		rs := lineSpans(old, text)
		od.ed.ReplaceSpans(rs)
		// Every cursor and selection stays where it was, moved by the change.
		for i := range before {
			before[i] = buffer.Sel{Anchor: min(spanMoved(before[i].Anchor, rs), b.Len()), Head: min(spanMoved(before[i].Head, rs), b.Len())}
		}
		od.ed.SetCarets(before)
		od.reloadAt = b.UndoPos() // Undo past this point brings back text the disk no longer has
	}
	if !undoable || why != "" || wasNot {
		b.ClearHistory()
		od.reloadAt = 0
	}
	b.SetLineEndings(nt.EOL(), nt.Mixed())
	b.MarkSaved()
	od.doc.NotText = why
	b.SetReadOnly(why != "")
	if hl := od.ed.HL; hl != nil {
		hl.Reset()
	}
	s.extStamp(od, now)
	s.histTrack(od)
	s.gitSaved(od)
	if why != "" {
		s.notTextNotice(od.doc)
		return false
	}
	return true
}

// extBlocksSave looks at the file before a save. When it is gone or newer
// than the text, it asks and reports true: the save does not go on, and the
// answer saves by itself.
func (s *state) extBlocksSave(od *openDoc) bool {
	if !extWatched(od) {
		return false
	}
	now := statSig(od.doc.Path)
	name := s.extName(od)
	args := map[string]any{"Name": name}
	then := s.ext.then
	s.ext.then = nil
	after := func() {
		if then != nil {
			s.extResume(then)
		}
	}
	switch {
	case !now.exists && (od.ext.gone || od.ext.sig.exists):
		s.showModal(s.tr.T("ext_save_gone_title"), s.tr.TF("ext_save_gone_msg", args),
			modalBtn{label: s.tr.T("ext_save_gone_yes"), def: true, act: func() { s.extSaveForce(od, after) }},
			modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true})
		return true
	case now.exists && now != od.ext.sig:
		title, msg, binary := s.tr.T("ext_save_newer_title"), "", s.diskNotText(od.doc.Path)
		btns := []modalBtn{}
		if binary {
			title = s.tr.T("ext_save_binary_title")
			msg = s.tr.TF("ext_save_binary_msg_off", args)
			if s.histKeepsBinaryFile(od.doc.Path) {
				msg = s.tr.TF("ext_save_binary_msg", args)
			}
		} else {
			msg = s.saveNewerMsg(od, args)
		}
		btns = append(btns,
			modalBtn{label: s.tr.T("ext_save_newer_reload"), danger: true, act: func() {
				if data, err := fsutil.ReadRegular(od.doc.Path); err == nil && s.hasDocument(od) {
					kept := s.histKeeps(od)
					s.histKeepBuffer(od, localhist.ActionDiscard)
					if s.reloadDoc(od, buffer.New(data), statSig(od.doc.Path), true) {
						s.status = s.reloadedLostMsg(kept, args)
					}
					s.ext.reloaded = true
					after()
					s.ext.reloaded = false
				}
			}},
			modalBtn{label: s.tr.T("ext_save_newer_yes"), danger: true, act: func() {
				s.extSaveForce(od, after) // the save keeps the file it replaces in the history
			}})
		if binary {
			btns = append(btns, modalBtn{label: s.tr.T("save_as_action"), act: func() {
				if s.hasDocument(od) {
					s.saveAsDoc(od, after)
				}
			}})
		}
		s.showModal(title, msg, append(btns, modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true, def: true})...)
		return true
	}
	return false
}

// diskNotText says whether the file on disk now is not text (the editor would
// not open it as text). It reads a file of at most document.MaxSize; a bigger
// or unreadable one counts as text, the usual question then applies.
func (s *state) diskNotText(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > document.MaxSize {
		return false
	}
	data, err := fsutil.ReadRegular(path)
	return err == nil && document.NotText(data) != ""
}

// extSaveForce saves after the question was answered yes.
func (s *state) extSaveForce(od *openDoc, after func()) {
	if !s.hasDocument(od) {
		return
	}
	od.ext.sig, od.ext.gone = statSig(od.doc.Path), false
	if !od.ext.sig.exists {
		// The folder may be gone too; the save reports it.
		_ = os.MkdirAll(filepath.Dir(od.doc.Path), 0o755)
	}
	if s.saveDoc(od) && after != nil {
		after()
	}
}

// staleAfterDelete tells the lists built from a build (the flow graph and
// the X-ray) that a file went away: a visible one is built again, a hidden
// one at its next opening. The lists that open their files by name (memory
// map, coverage) say "deleted or moved" in openFileLine instead.
func (s *state) staleAfterDelete() {
	if s.flow.visible {
		s.flowReload()
	} else {
		s.flow.dirty = true
	}
	if s.xray.visible {
		s.xrayReload()
	} else {
		s.xray.dirty = true
	}
}

// lineSpans returns the replacements that turn old into text: one per changed
// run of lines, so the unchanged lines between them keep their marks. When the
// texts are not compared (too large, see gitdiff.Spans) it is the one span
// between their common start and end.
func lineSpans(old, text []byte) []search.Replacement {
	if sp, ok := gitdiff.Spans(old, text); ok {
		rs := make([]search.Replacement, len(sp))
		for i, x := range sp {
			rs[i] = search.Replacement{Start: x.Start, End: x.End, Text: x.Text}
		}
		return rs
	}
	p := 0
	for p < len(old) && p < len(text) && old[p] == text[p] {
		p++
	}
	q := 0
	for q < len(old)-p && q < len(text)-p && old[len(old)-1-q] == text[len(text)-1-q] {
		q++
	}
	return []search.Replacement{{Start: p, End: len(old) - q, Text: text[p : len(text)-q]}}
}

// spanMoved returns where offset o of the old text is after the replacements
// rs (ascending): moved by the changes before it, and kept inside a changed
// span as far as the new text of the span reaches.
func spanMoved(o int, rs []search.Replacement) int {
	shift := 0
	for _, r := range rs {
		switch {
		case o <= r.Start:
			return o + shift
		case o < r.End:
			return r.Start + shift + min(o-r.Start, len(r.Text))
		}
		shift += len(r.Text) - (r.End - r.Start)
	}
	return o + shift
}
