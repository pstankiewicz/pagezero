package ui

import (
	"path/filepath"
)

// Unsaved work has one registry. Every editor whose changes live in memory
// until the user saves them is an unsavedWork: the quit, close project,
// switch project, close all and Save All paths read this list and nothing
// else, so a new editor cannot be forgotten by one of them. A new editor
// adds an adapter here and its type name to unsavedRegistered; the test
// TestUnsavedRegistry fails for a type with a dirty flag that is in neither
// that list nor unsavedExempt.

// unsavedWork is one piece of work that can be lost.
type unsavedWork interface {
	// Name is what the question lists.
	Name() string
	// Dirty says the work differs from what is saved.
	Dirty() bool
	// Save writes the work. It reports whether that is done now. With resume
	// nil, work that has no file yet is skipped (reported as done); with
	// resume set, such work asks for a file first, and resume runs once it
	// is saved (Save then reports false).
	Save(resume func()) bool
}

// unsavedRegistered names the types that unsavedItems wraps.
var unsavedRegistered = []string{"openDoc", "gfxTab", "diskModel", "binTab", "sfxUI"}

// unsavedExempt names types with a dirty flag that is not unsaved work, and
// why.
var unsavedExempt = map[string]string{
	"flowState":   "a redraw flag of the flow view",
	"xrayState":   "a redraw flag of the x-ray view",
	"projectTree": "a redraw flag of the file tree",
	"tab":         "asks its own document, which is registered",
	"binSubject":  "a view of a graphics, hex or disk tab, which are registered",
	"gitPanel":    "a refresh is wanted",
	"toolDlg":     "a field of the settings dialog was touched; the dialog asks on its own",
}

// unsavedItems lists the work of every editor, in the order of saving.
func (s *state) unsavedItems() []unsavedWork {
	var out []unsavedWork
	for _, od := range s.docs {
		out = append(out, docWork{s, od})
	}
	for _, g := range s.gfx.tabs {
		out = append(out, gfxWork{s, g})
	}
	for _, d := range s.disk.models {
		out = append(out, diskWork{s, d})
	}
	seen := map[*binTab]bool{}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.bt != nil && !seen[t.bt] {
				seen[t.bt] = true
				out = append(out, binWork{s, t.bt})
			}
		}
	}
	out = append(out, sfxWork{s})
	return out
}

type docWork struct {
	s  *state
	od *openDoc
}

func (w docWork) Path() string { return w.od.doc.Path }
func (w docWork) Dirty() bool  { return w.od.doc.Buf.Modified() }
func (w docWork) Name() string {
	if n := w.od.doc.Name(); n != "" {
		return n
	}
	return w.s.tr.T("untitled")
}
func (w docWork) Save(resume func()) bool {
	if w.od.doc.Path == "" {
		if resume != nil {
			w.s.saveAsDoc(w.od, resume)
			return false
		}
		return true
	}
	return w.s.saveDoc(w.od)
}

type gfxWork struct {
	s *state
	t *gfxTab
}

func (w gfxWork) Dirty() bool {
	if w.t.bin != nil {
		return w.t.ed.Modified() // a write of the range that waits for an answer
	}
	return w.t.link == nil && (w.t.ed.Modified() || w.t.ed.File.Path == "")
}
func (w gfxWork) Name() string { return w.t.ed.Name }
func (w gfxWork) Path() string { return w.t.ed.File.Path }
func (w gfxWork) Save(resume func()) bool {
	if w.t.bin != nil {
		return w.s.binRangeSave(w.t)
	}
	if w.t.ed.File.Path == "" {
		if resume != nil {
			w.s.askSaveGfxAs(w.t, resume)
			return false
		}
		return true
	}
	w.s.saveGfx(w.t)
	return !w.t.ed.Modified()
}

type diskWork struct {
	s *state
	d *diskModel
}

func (w diskWork) Dirty() bool      { return w.d.modified() }
func (w diskWork) Name() string     { return filepath.Base(w.d.path) }
func (w diskWork) Path() string     { return w.d.path }
func (w diskWork) Save(func()) bool { return w.s.saveDiskModel(w.d) }

type binWork struct {
	s *state
	t *binTab
}

func (w binWork) Dirty() bool      { return w.t.doc.Modified() }
func (w binWork) Name() string     { return filepath.Base(w.t.doc.Path) }
func (w binWork) Path() string     { return w.t.doc.Path }
func (w binWork) Save(func()) bool { return w.s.saveBin(w.t) }

// sfxWork is the sound effects bank of the Music panel.
type sfxWork struct{ s *state }

func (w sfxWork) Dirty() bool  { return w.s.mus.sfx.dirty }
func (w sfxWork) Name() string { return sfxFileRel }
func (w sfxWork) Save(func()) bool {
	if _, ok := w.s.sfxPath(); !ok {
		w.s.saveFailNotice(w.s.tr.T("sfx_no_project"))
		return false
	}
	w.s.sfxSave()
	if w.s.mus.sfx.asking {
		return false // a question is on the screen; its answer saves and carries on
	}
	if w.s.mus.sfx.dirty {
		// The reason is in the Music panel note, which may be hidden: say it
		// where the user is.
		w.s.saveFailNotice(w.s.mus.note)
		return false
	}
	return true
}

// saveFailNotice shows why a save from the unsaved flow failed, in the status
// line and as a toast.
func (s *state) saveFailNotice(text string) {
	s.status = text
	s.notify(notice{kind: toastError, key: "sfx-save-fail", text: text})
}

// sfxReset drops the effects bank when the project goes away; the next
// opening of the panel reads the new project's file.
func (s *state) sfxReset() {
	s.sfxStopAudition()
	s.mus.sfx = sfxUI{}
}
