package ui

import (
	"os"
	"path/filepath"

	"pagezero/internal/disk"
	"pagezero/internal/editor/document"
	"pagezero/internal/fsutil"
	"pagezero/internal/localhist"
	"pagezero/internal/tools"
	"pagezero/internal/ui/gfxed"
)

// The save safety of the tabs that are not text: graphics, hex and disk
// image tabs. They go through the same questions as a text save (a link that
// leaves the project, a read-only file, a file that changed outside) and the
// same focus check for outside changes, written once here for the three
// kinds. A tab hands the pipeline a binSubject; the rest is shared with the
// text pipeline (saveQuestionFn, document.WriteAtomic, histKeepFile, statSig).

// binFile is what such a tab knows of its file on disk.
type binFile struct {
	tracked bool
	sig     fileSig // the stat the tab was last in step with (load, save, reload)
	seen    fileSig // the stat a toast was already shown for
	gone    bool    // the file was deleted or renamed outside
	// hash is the content hash of the file at sig (files up to extHashMax):
	// a touch or a rewrite with equal bytes is then no change.
	hash   uint64
	hashed bool
	// The answers of this tab to the save questions, as in openDoc.
	linkOK string
	roOK   bool
}

// track notes the stat (and the content hash) the tab is in step with. It is
// the call every open, save and reload of such a tab ends with.
func (g *binFile) track(path string) {
	linkOK, roOK := g.linkOK, g.roOK
	*g = binFile{tracked: true, linkOK: linkOK, roOK: roOK}
	g.sig = statSig(path)
	if g.sig.exists && g.sig.size <= extHashMax {
		if data, err := extReadFile(path); err == nil && statSig(path) == g.sig {
			g.hash, g.hashed = hashBytes(data), true
		}
	}
}

// inStep says whether the file at path is the one the tab was last in step
// with.
func (g *binFile) inStep(path string) bool {
	now := statSig(path)
	if now != g.sig || g.gone {
		return false
	}
	if g.hashed {
		if data, err := extReadFile(path); err == nil && hashBytes(data) != g.hash {
			return false
		}
	}
	return true
}

// binSubject is one such tab, seen by the shared pipeline.
type binSubject struct {
	g     *binFile
	path  string
	dirty bool
	// reload takes the file from disk into the tab, which is clean after it
	// and in step with the file (it calls g.track).
	reload func() error
	// save is the save of the tab again, after a question was answered.
	save func() bool
	// alive says the tab is still open; nil looks the subject up in
	// binSubjects (the range tabs of a !binary line are not in that list).
	alive func() bool
	// picture is set for a graphics tab: a reload that fails says the tab
	// still shows the previous picture.
	picture bool
}

func (b binSubject) name() string { return filepath.Base(b.path) }

func (s *state) gfxSubject(t *gfxTab) binSubject {
	return binSubject{g: &t.fg, path: t.ed.File.Path, dirty: t.ed.Modified(), picture: true,
		reload: func() error { return s.gfxReloadFile(t) },
		save:   func() bool { s.saveGfx(t); return !t.ed.Modified() }}
}

func (s *state) hexSubject(t *binTab) binSubject {
	return binSubject{g: &t.fg, path: t.doc.Path, dirty: t.doc.Modified(),
		reload: func() error { return s.binReloadFile(t) },
		save:   func() bool { return s.saveBin(t) }}
}

func (s *state) diskSubject(d *diskModel) binSubject {
	return binSubject{g: &d.fg, path: d.path, dirty: d.modified(),
		reload: func() error { return s.diskReloadFile(d) },
		save:   func() bool { return s.saveDiskModel(d) }}
}

// binSubjects lists the open tabs that stand for a file on disk, and the
// effects bank of the Music panel once it is loaded.
func (s *state) binSubjects() []binSubject {
	var out []binSubject
	for _, t := range s.gfx.tabs {
		if t.link == nil && t.bin == nil && t.ed.File.Path != "" {
			out = append(out, s.gfxSubject(t))
		}
	}
	seen := map[*binTab]bool{}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.bt != nil && !seen[t.bt] {
				seen[t.bt] = true
				out = append(out, s.hexSubject(t.bt))
			}
		}
	}
	for _, d := range s.disk.models {
		out = append(out, s.diskSubject(d))
	}
	if _, ok := s.sfxPath(); ok && s.mus.sfx.loaded {
		out = append(out, s.sfxSubject())
	}
	return out
}

// binSubjectOf finds the subject of g, when its tab is still open.
func (s *state) binSubjectOf(g *binFile) (binSubject, bool) {
	for _, b := range s.binSubjects() {
		if b.g == g {
			return b, true
		}
	}
	return binSubject{}, false
}

// histKeepsPath says whether the local history will keep the version of a
// file on disk (it is on, and the file passes the store's size and binary
// rule). It words the questions that promise a copy.
func (s *state) histKeepsPath(path string) bool {
	if s.lh.isOff() {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > localhist.MaxFileBytes {
		return false
	}
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 8192)
	n, _ := f.Read(head)
	return localhist.Skip(head[:n]) == ""
}

// binSaveAsks looks at the file before a save of such a tab. When the save
// needs an answer it asks and reports true: the save does not go on, and the
// answer saves again by itself (and carries on the flow the save is part of).
func (s *state) binSaveAsks(b binSubject) bool {
	if !b.g.tracked {
		b.g.track(b.path)
	}
	if s.binAsksAccess(b) {
		return true
	}
	return s.binBlocksSave(b)
}

// binAsksAccess is the first half of binSaveAsks: a link that leaves the
// project and a read-only file. It asks and reports true when the save must
// wait for the answer.
func (s *state) binAsksAccess(b binSubject) bool {
	g := b.g
	name := b.name()
	target, link, err := document.ResolveLink(b.path)
	if err != nil {
		to, _ := os.Readlink(b.path)
		s.status = s.tr.TF("save_broken_link", map[string]any{"Name": name, "Target": to})
		return true
	}
	args := map[string]any{"Name": name, "Target": target}
	askLink := link && s.ws.Project != nil && g.linkOK != target && s.projectFile(b.path) && !s.projectHolds(target)
	askRO := (&document.Document{Path: b.path}).ReadOnlyFile() && !g.roOK
	alive := b.alive
	if alive == nil {
		alive = func() bool { _, ok := s.binSubjectOf(g); return ok }
	}
	switch {
	case askLink && askRO:
		s.saveQuestionFn(s.tr.TF("save_multi_title", args),
			s.tr.TF("save_multi_link", args)+"\n"+s.tr.TF("save_multi_ro", args), s.tr.T("save_multi_yes"),
			func() bool {
				if alive() {
					g.linkOK, g.roOK = target, true
				}
				return alive()
			}, b.save)
		return true
	case askLink:
		s.saveQuestionFn(s.tr.T("save_link_title"), s.tr.TF("save_link_msg", args), s.tr.T("save_link_yes"),
			func() bool {
				if alive() {
					g.linkOK = target
				}
				return alive()
			}, b.save)
		return true
	case askRO:
		s.saveQuestionFn(s.tr.T("save_ro_title"), s.tr.TF("save_ro_msg", args), s.tr.T("save_ro_yes"),
			func() bool {
				if alive() {
					g.roOK = true
				}
				return alive()
			}, b.save)
		return true
	}
	return false
}

// binBlocksSave is extBlocksSave for such a tab: the file is gone, or changed
// outside since the tab last saw it.
func (s *state) binBlocksSave(b binSubject) bool {
	g := b.g
	now := statSig(b.path)
	args := map[string]any{"Name": b.name()}
	then := s.ext.then
	s.ext.then = nil
	after := func() {
		if then != nil {
			s.extResume(then)
		}
	}
	force := func() {
		cur, ok := s.binSubjectOf(g)
		if !ok {
			return
		}
		g.sig, g.gone = statSig(cur.path), false
		g.hashed = false
		if !g.sig.exists {
			_ = os.MkdirAll(filepath.Dir(cur.path), 0o755)
		}
		if cur.save() {
			after()
		}
	}
	switch {
	case !now.exists && (g.gone || g.sig.exists):
		s.showModal(s.tr.T("ext_save_gone_title"), s.tr.TF("ext_save_gone_msg", args),
			modalBtn{label: s.tr.T("ext_save_gone_yes"), def: true, act: force},
			modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true})
		s.ext.then = nil
		return true
	case now.exists && !g.inStep(b.path):
		msg := s.tr.TF("ext_save_newer_msg_off", args)
		if s.histKeepsPath(b.path) {
			msg = s.tr.TF("ext_save_newer_msg", args)
		}
		s.showModal(s.tr.T("ext_save_newer_title"), msg,
			modalBtn{label: s.tr.T("ext_save_newer_reload"), danger: true, act: func() {
				cur, ok := s.binSubjectOf(g)
				if !ok {
					return
				}
				if err := cur.reload(); err != nil {
					s.binReloadFailed(cur, err)
					return
				}
				s.status = s.tr.TF("ext_reloaded_lost_off", args)
				after()
			}},
			modalBtn{label: s.tr.T("ext_save_newer_yes"), danger: true, act: force},
			modalBtn{label: s.tr.T("ext_save_cancel"), cancel: true, def: true})
		return true
	}
	s.ext.then = then
	return false
}

// binWrite runs write, which writes the file of the tab, and keeps the file
// it replaces in the local history first (where the history keeps such a
// file). The tab is in step with the file after a good write.
func (s *state) binWrite(b binSubject, write func() error) error {
	s.histKeepFileMode(b.path, localhist.ActionSave, true)
	if err := write(); err != nil {
		return err
	}
	b.g.track(b.path)
	return nil
}

// binJob is the part of a focus check for one such tab.
type binJob struct {
	g    *binFile
	path string
	sig  fileSig
	gone bool
}

type binResult struct {
	binJob
	now    fileSig
	vanish bool
}

// binJobs lists the tabs the focus check looks at (UI thread).
func (s *state) binJobs() []binJob {
	var out []binJob
	for _, b := range s.binSubjects() {
		if !b.g.tracked {
			b.g.track(b.path)
			continue
		}
		out = append(out, binJob{g: b.g, path: b.path, sig: b.g.sig, gone: b.g.gone})
	}
	return out
}

// binCheck is the work of the focus check for one job; it runs off the UI
// thread and only stats.
func binCheck(j binJob) (binResult, bool) {
	now := statSig(j.path)
	switch {
	case !now.exists:
		if !j.gone && j.sig.exists {
			return binResult{binJob: j, vanish: true}, true
		}
	case now != j.sig || j.gone:
		return binResult{binJob: j, now: now}, true
	}
	return binResult{}, false
}

// binExtApply takes one result in, unless the tab moved on meanwhile.
func (s *state) binExtApply(r binResult) {
	b, ok := s.binSubjectOf(r.g)
	if !ok || b.path != r.path || r.g.sig != r.sig || r.g.gone != r.gone {
		return
	}
	g := r.g
	args := map[string]any{"Name": b.name()}
	if r.vanish {
		g.gone, g.sig = true, fileSig{}
		s.status = s.tr.TF("ext_gone_toast", args)
		s.notify(notice{kind: toastWarning, key: "ext:" + r.path, sticky: true, text: s.status})
		return
	}
	var data []byte
	if d, err := extReadFile(b.path); err == nil {
		data = d
		if g.hashed && hashBytes(d) == g.hash {
			g.sig, g.gone = r.now, false // a touch or an equal rewrite
			return
		}
	}
	if data != nil {
		s.histKeepMode(b.path, data, localhist.ActionOutside, true)
	}
	if !b.dirty {
		if err := b.reload(); err != nil {
			g.sig, g.gone = r.now, false
			s.binReloadFailed(b, err)
			return
		}
		s.status = s.tr.TF("ext_status_reloaded", args)
		return
	}
	if g.seen == r.now {
		return
	}
	g.seen = r.now
	s.notify(notice{kind: toastWarning, key: "ext:" + r.path, sticky: true,
		text: s.tr.TF("ext_dirty_toast", args),
		acts: []toastAct{
			{label: s.tr.T("ext_dirty_reload"), danger: true, act: func() {
				if cur, ok := s.binSubjectOf(g); ok && cur.path == r.path {
					if err := cur.reload(); err != nil {
						s.binReloadFailed(cur, err)
						return
					}
					s.status = s.tr.TF("ext_reloaded_lost_off", args)
				}
			}},
			{label: s.tr.T("ext_dirty_keep"), primary: true, act: func() {
				if cur, ok := s.binSubjectOf(g); ok && cur.path == r.path {
					g.sig, g.gone = r.now, false
					g.hashed = false
					s.status = s.tr.TF("ext_kept", args)
				}
			}},
		}})
}

// binReloaded takes the new file into every clean such tab of path that is
// not in step with it, after the app wrote the file (the part of docReloaded
// for these tabs).
func (s *state) binReloaded(path string) {
	for _, b := range s.binSubjects() {
		if !b.dirty && sameFile(b.path, path) && !b.g.inStep(b.path) {
			_ = b.reload()
		}
	}
}

// ---- reloading ----

// binReloadFile takes the file into a hex tab.
func (s *state) binReloadFile(t *binTab) error {
	doc, err := tools.OpenHex(t.doc.Path)
	if err != nil {
		return err
	}
	t.doc = doc
	t.list, t.marks, t.marksN = nil, nil, 0
	last := max(doc.Len()-1, 0)
	t.cur, t.anchor, t.nib = min(t.cur, last), min(t.anchor, last), 0
	t.top = min(t.top, last/16)
	t.fg.track(doc.Path)
	return nil
}

// gfxReloadFile takes the file into a graphics tab: a new editor replaces the
// old one, in every view of the tab.
func (s *state) gfxReloadFile(t *gfxTab) error {
	path := t.ed.File.Path
	ne, err := openGfxQuiet(s, path)
	if err != nil {
		return err
	}
	t.ed = ne
	s.wireGfx(t)
	first := true
	for _, g := range s.groups() {
		for _, x := range g.tabs {
			if x.gt == t {
				if first {
					x.gv, first = ne, false
				} else {
					x.gv = ne.Fork()
				}
			}
		}
	}
	t.fg.track(path)
	return nil
}

// diskReloadFile takes the file into a disk image model and its views.
func (s *state) diskReloadFile(m *diskModel) error {
	data, err := readDiskFile(m.path)
	if err != nil {
		return err
	}
	v, err := disk.Load(m.path, data)
	if err != nil {
		return err
	}
	m.vol, m.img, m.tape = v, nil, nil
	if im, ok := v.(*disk.Image); ok {
		m.img = im
	}
	if tp, ok := v.(*disk.Tape); ok {
		m.tape = tp
	}
	m.undo, m.redo, m.savedPos = nil, nil, 0
	for _, d := range m.views {
		d.view, d.trail, d.sel = m.vol, nil, -1
		d.refresh()
		if len(d.ents) > 0 {
			d.sel = 0
		}
	}
	m.fg.track(m.path)
	if len(m.views) > 0 {
		s.diskChanged(m.views[0])
	}
	return nil
}

// ---- Save As ----

// saveAsInitial is the text the Save As strip starts with: the path of the
// file, relative to the project when it is in one.
func (s *state) saveAsInitial(path string) string {
	if s.ws.Project != nil {
		if rel, ok := s.ws.Project.Rel(path); ok {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.Base(path)
}

// binSaveAs saves a hex tab under a new name; the tab follows the new file.
func (s *state) binSaveAs(t *binTab) {
	if t.doc.ReadOnly() {
		s.status = s.tr.T("hex_capped")
		return
	}
	s.ask(s.tr.T("gfx_save_as_prompt"), s.saveAsInitial(t.doc.Path), nil, func(text string) {
		abs, err := s.resolveOutPath(text)
		if err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
			return
		}
		if sameFile(abs, t.doc.Path) {
			s.saveBin(t)
			return
		}
		s.confirmReplace(abs, "", func(abs string) {
			old := t.doc.Path
			t.doc.Path = abs
			if err := t.doc.Save(gfxed.WriteFileAtomic); err != nil {
				t.doc.Path = old
				s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(abs), "Err": s.osErrText(err)})
				return
			}
			t.fg = binFile{}
			t.fg.track(abs)
			s.status = s.tr.T("status_saved")
			s.recordRecent(abs, false)
			s.notifyWritten(abs, false)
		})
	})
}

// diskSaveAs saves a disk image or tape under a new name; its tabs follow it.
func (s *state) diskSaveAs(d *diskModel) {
	if d.img == nil && d.tape == nil {
		s.status = s.tr.T("disk_err_readonly")
		return
	}
	s.ask(s.tr.T("gfx_save_as_prompt"), s.saveAsInitial(d.path), nil, func(text string) {
		abs, err := s.resolveOutPath(text)
		if err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": text, "Err": s.osErrText(err)})
			return
		}
		if sameFile(abs, d.path) {
			s.saveDiskModel(d)
			return
		}
		s.confirmReplace(abs, "", func(abs string) {
			old := d.path
			d.path = abs
			if err := d.save(); err != nil {
				d.path = old
				s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(abs), "Err": s.osErrText(err)})
				return
			}
			d.fg = binFile{}
			d.fg.track(abs)
			s.status = s.tr.TF("disk_saved", map[string]any{"Name": filepath.Base(abs)})
			s.recordRecent(abs, false)
			s.notifyWritten(abs, false)
		})
	})
}

// binReloadFailed tells that the file of a tab changed on disk but cannot be
// read as what the tab holds. The tab keeps what it showed; the raw error is
// only the detail.
func (s *state) binReloadFailed(b binSubject, err error) {
	path := b.path
	args := map[string]any{"Name": b.name(), "Err": s.osErrText(err)}
	if b.picture {
		s.status = s.tr.TF("bin_reload_failed_gfx", args)
	} else {
		s.status = s.tr.TF("bin_reload_failed", args)
	}
	n := notice{kind: toastWarning, key: "ext:" + path, text: s.status}
	if b.picture {
		n.acts = []toastAct{{label: s.tr.T("notext_open_hex"), primary: true, act: func() { s.openBin(path, false) }}}
	}
	s.notify(n)
}
