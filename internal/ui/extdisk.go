package ui

import (
	"bytes"
	"os"
	"path/filepath"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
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
}

// extUI is the window's part: one check runs at a time.
type extUI struct{ busy bool }

// extTrack remembers the stat the document's text is in step with.
func (s *state) extTrack(od *openDoc) {
	od.ext = extState{}
	if od.doc.Path != "" {
		od.ext.sig = statSig(od.doc.Path)
	}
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
}

type extResult struct {
	extJob
	now     fileSig
	data    []byte
	vanish  bool
	changed bool
}

// extCheckAll looks at every open file off the UI thread.
func (s *state) extCheckAll() {
	if s.ext.busy {
		return
	}
	var jobs []extJob
	for _, od := range s.docs {
		if extWatched(od) {
			jobs = append(jobs, extJob{od, od.doc.Path, od.ext.sig, od.ext.gone})
		}
	}
	if len(jobs) == 0 {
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
					res = append(res, extResult{extJob: j, vanish: true})
				}
			case now != j.sig || j.gone:
				if now.size > document.MaxSize {
					continue
				}
				data, err := os.ReadFile(j.path)
				if err != nil {
					continue
				}
				res = append(res, extResult{extJob: j, now: now, data: data, changed: true})
			}
		}
		return func() {
			s.ext.busy = false
			for _, r := range res {
				s.extApply(r)
			}
		}
	})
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
		s.notify(notice{kind: toastWarning, key: "ext:" + r.path, sticky: true, text: s.status})
		return
	}
	nt := buffer.New(r.data)
	s.histKeep(r.path, r.data, localhist.ActionOutside)
	if !od.doc.Buf.Modified() {
		s.extReload(od, nt, r.now)
		s.status = s.tr.TF("ext_status_reloaded", map[string]any{"Name": name})
		return
	}
	if od.ext.seen == r.now {
		return
	}
	od.ext.seen = r.now
	s.notify(notice{kind: toastWarning, key: "ext:" + r.path, sticky: true,
		text: s.tr.TF("ext_dirty_toast", map[string]any{"Name": name}),
		acts: []toastAct{
			{label: s.tr.T("ext_dirty_reload"), act: func() {
				if s.hasDocument(od) && od.doc.Path == r.path {
					s.histKeepBuffer(od, localhist.ActionDiscard)
					s.extReload(od, nt, r.now)
					s.status = s.tr.TF("ext_reloaded_lost", map[string]any{"Name": name})
				}
			}},
			{label: s.tr.T("ext_dirty_keep"), primary: true, act: func() {
				if s.hasDocument(od) && od.doc.Path == r.path {
					od.ext.sig, od.ext.gone = r.now, false
					s.status = s.tr.TF("ext_kept", map[string]any{"Name": name})
				}
			}},
		}})
}

// extReload makes the buffer the text read from disk, touching only the span
// that differs so the cursors and the scroll position stay where they are.
func (s *state) extReload(od *openDoc, nt *buffer.Buffer, now fileSig) {
	b := od.doc.Buf
	old, text := b.Bytes(), nt.Bytes()
	if !b.ReadOnly() && !bytes.Equal(old, text) {
		p := 0
		for p < len(old) && p < len(text) && old[p] == text[p] {
			p++
		}
		q := 0
		for q < len(old)-p && q < len(text)-p && old[len(old)-1-q] == text[len(text)-1-q] {
			q++
		}
		od.ed.ReplaceSpans([]search.Replacement{{Start: p, End: len(old) - q, Text: text[p : len(text)-q]}})
	}
	b.SetEOL(nt.EOL())
	b.MarkSaved()
	od.ext = extState{sig: now}
	s.histTrack(od)
	s.gitSaved(od)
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
	switch {
	case !now.exists && (od.ext.gone || od.ext.sig.exists):
		s.showModal(s.tr.T("ext_save_gone_title"), s.tr.TF("ext_save_gone_msg", args),
			modalBtn{label: s.tr.T("ext_save_gone_yes"), def: true, act: func() { s.extSaveForce(od) }},
			modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true})
		return true
	case now.exists && now != od.ext.sig:
		s.showModal(s.tr.T("ext_save_newer_title"), s.tr.TF("ext_save_newer_msg", args),
			modalBtn{label: s.tr.T("ext_save_newer_reload"), danger: true, act: func() {
				if data, err := os.ReadFile(od.doc.Path); err == nil && s.hasDocument(od) {
					s.histKeepBuffer(od, localhist.ActionDiscard)
					s.extReload(od, buffer.New(data), statSig(od.doc.Path))
					s.status = s.tr.TF("ext_reloaded_lost", args)
				}
			}},
			modalBtn{label: s.tr.T("ext_save_newer_yes"), danger: true, act: func() {
				if data, err := os.ReadFile(od.doc.Path); err == nil {
					s.histKeep(od.doc.Path, data, localhist.ActionOutside)
				}
				s.extSaveForce(od)
			}},
			modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true, def: true})
		return true
	}
	return false
}

// extSaveForce saves after the question was answered yes.
func (s *state) extSaveForce(od *openDoc) {
	if !s.hasDocument(od) {
		return
	}
	od.ext.sig, od.ext.gone = statSig(od.doc.Path), false
	if !od.ext.sig.exists {
		// The folder may be gone too; the save reports it.
		_ = os.MkdirAll(filepath.Dir(od.doc.Path), 0o755)
	}
	s.saveDoc(od)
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
