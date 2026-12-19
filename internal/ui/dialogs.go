package ui

import (
	"errors"
	"path/filepath"
	"sync"

	"gioui.org/app"
	"gioui.org/io/event"
	gioexp "gioui.org/x/explorer"

	"pagezero/internal/editor/document"
	"pagezero/internal/ide"
)

// The native file and folder dialogs of the OS (through gioui.org/x/explorer:
// NSOpenPanel, the Windows file dialogs, the desktop portal on Linux). A
// dialog blocks, so it runs in a goroutine and its answer comes back through
// a channel that the frame loop reads.

type dlgResult struct {
	path string
	err  error
	then func(path string) // runs on the UI goroutine with the chosen path
	// paths and thenN are the same for a dialog that takes several files.
	paths []string
	thenN func(paths []string)
}

type dialogs struct {
	// The explorer is made when the first dialog opens: it costs memory the
	// window does not need until then. win is what it is made for, view the
	// last native view event, which it needs and which arrives only once.
	win  *app.Window
	exp  *gioexp.Explorer
	view event.Event
	ch   chan dlgResult
	busy bool
	mu   sync.Mutex // guards exp and view

	// The dialogs themselves; tests replace them.
	chooseFile   func() (string, error)
	chooseFolder func() (string, error)
	chooseFiles  func() ([]string, error)
	saveFile     func(name string) (string, error)
}

func (d *dialogs) init() { d.ch = make(chan dlgResult, 1) }

// attach connects the dialogs to the window. The window's events must also
// go to d.listen.
func (d *dialogs) attach(w *app.Window) {
	d.win = w
	d.chooseFile = func() (string, error) {
		rc, err := d.explorer().ChooseFile()
		if err != nil {
			return "", err
		}
		p := pathOfFile(rc)
		_ = rc.Close()
		if p == "" {
			return "", errors.New("the system did not give a file path")
		}
		return p, nil
	}
	d.chooseFolder = func() (string, error) { return d.explorer().ChooseFolder() }
	d.chooseFiles = func() ([]string, error) {
		rcs, err := d.explorer().ChooseFiles()
		if err != nil {
			return nil, err
		}
		var out []string
		for _, rc := range rcs {
			if p := pathOfFile(rc); p != "" {
				out = append(out, p)
			}
			_ = rc.Close()
		}
		if len(out) == 0 {
			return nil, errors.New("the system did not give a file path")
		}
		return out, nil
	}
	d.saveFile = func(name string) (string, error) {
		wc, err := d.explorer().CreateFile(name)
		if err != nil {
			return "", err
		}
		p := pathOfFile(wc)
		_ = wc.Close()
		if p == "" {
			return "", errors.New("the system did not give a file path")
		}
		return p, nil
	}
}

// explorer returns the native dialogs, making them on first use. A dialog
// runs on a goroutine of its own, so this is guarded.
func (d *dialogs) explorer() *gioexp.Explorer {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.exp == nil {
		d.exp = gioexp.NewExplorer(d.win)
		if d.view != nil {
			d.exp.ListenEvents(d.view)
		}
	}
	return d.exp
}

// listen sees every window event. Before the first dialog it only keeps the
// native view event for the explorer to be made later.
func (d *dialogs) listen(ev event.Event) {
	d.mu.Lock()
	exp := d.exp
	if exp == nil {
		if _, ok := ev.(app.ViewEvent); ok {
			d.view = ev
		}
	}
	d.mu.Unlock()
	exp.ListenEvents(ev) // a nil explorer ignores it
}

// pathOfFile gets the path from the file a dialog returned: *os.File has it
// as Name, the macOS file as URI.
func pathOfFile(f any) string {
	if u, ok := f.(interface{ URI() string }); ok {
		if p := u.URI(); p != "" {
			return p
		}
	}
	if n, ok := f.(interface{ Name() string }); ok {
		return n.Name()
	}
	return ""
}

// ask1 runs a dialog in the background and calls then with the result.
func (s *state) ask1(run func() (string, error), then func(string)) {
	d := &s.dlg
	if run == nil {
		s.status = s.tr.T("status_no_dialog")
		return
	}
	if d.busy {
		return
	}
	d.busy = true
	wake := s.wake
	go func() {
		defer func() {
			if r := recover(); r != nil {
				d.ch <- dlgResult{err: errors.New("the dialog failed")}
				wake()
			}
		}()
		p, err := run()
		d.ch <- dlgResult{path: p, err: err, then: then}
		wake()
	}()
}

// askFiles is ask1 for a dialog that takes several files.
func (s *state) askFiles(run func() ([]string, error), then func([]string)) {
	d := &s.dlg
	if run == nil {
		s.status = s.tr.T("status_no_dialog")
		return
	}
	if d.busy {
		return
	}
	d.busy = true
	wake := s.wake
	go func() {
		defer func() {
			if r := recover(); r != nil {
				d.ch <- dlgResult{err: errors.New("the dialog failed")}
				wake()
			}
		}()
		ps, err := run()
		d.ch <- dlgResult{paths: ps, err: err, thenN: then}
		wake()
	}()
}

// pollDialogs takes in the answer of a dialog.
func (s *state) pollDialogs() {
	select {
	case r := <-s.dlg.ch:
		s.dlg.busy = false
		switch {
		case errors.Is(r.err, gioexp.ErrUserDecline):
		case r.err != nil:
			s.status = s.tr.TF("error_dialog", map[string]any{"Err": s.osErrText(r.err)})
		case r.then != nil && r.path != "":
			r.then(r.path)
		case r.thenN != nil && len(r.paths) > 0:
			r.thenN(r.paths)
		}
		s.refocus()
		if s.np.open {
			s.np.focus = true // the dialog asked for a folder: its field takes the keys back
		}
	default:
	}
}

// ---- the commands ----

func (s *state) dlgOpenFile() {
	s.ask1(s.dlg.chooseFile, func(p string) { s.openPath(p) })
}

func (s *state) dlgOpenFolder() {
	s.ask1(s.dlg.chooseFolder, func(p string) { s.openFolderPath(p) })
}

// saveAsDoc asks where to save a document and saves it there.
func (s *state) saveAsDoc(od *openDoc, then func()) {
	if od.doc.NotText != "" {
		s.notTextNotice(od.doc)
		return
	}
	name := od.doc.Name()
	if name == "" {
		name = s.tr.T("untitled") + ".asm"
	}
	s.ask1(func() (string, error) {
		if s.dlg.saveFile == nil {
			return "", errors.New("no dialog")
		}
		return s.dlg.saveFile(name)
	}, func(p string) {
		if !s.guardSaveAsBefore(od, filepath.Clean(p)) { // also keeps the file Save As overwrites
			return
		}
		if err := od.doc.SaveAs(filepath.Clean(p)); err != nil {
			s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(p), "Err": s.osErrText(err)})
			return
		}
		s.guardSaveAsAfter(od, filepath.Clean(p))
		s.afterSaveAs(od)
		s.histTrack(od)
		s.extTrack(od)
		s.status = s.tr.T("status_saved")
		s.recordRecent(p, false)
		s.expReloadFor(p)
		if then != nil {
			then()
		}
	})
}

// afterSaveAs gives the views the highlighter of the new language.
func (s *state) afterSaveAs(od *openDoc) {
	od.ed.HL = od.doc.HL
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od {
				t.ed.HL = od.doc.HL
			}
		}
	}
	od.relProj = nil
	s.setLanguage(od)
	if od.doc.HL != nil {
		od.doc.HL.LexAll(od.doc.Buf)
	}
}

// expReloadFor lists the folder of a file the shell wrote.
func (s *state) expReloadFor(path string) { s.expReload(filepath.Dir(path)) }

// saveDoc saves a document: to its file, or through Save As when it has none.
// It reports whether the file was written now.
func (s *state) saveDoc(od *openDoc) bool {
	if od.doc.Path == "" {
		s.saveAsDoc(od, nil)
		return false
	}
	if od.doc.NotText != "" {
		s.notTextNotice(od.doc) // a text save would change the bytes
		return false
	}
	if s.saveAsks(od) || s.extBlocksSave(od) {
		return false
	}
	s.histBeforeSave(od) // the text the save replaces, known without a read
	mixed, eol := od.doc.Buf.Mixed(), od.doc.Buf.EOL().String()
	if err := od.doc.Save(); err != nil {
		s.saveFailed(od, err)
		return false
	}
	od.reloadAt = 0
	s.status = s.tr.T("status_saved")
	s.mixedNotice(od, mixed, eol)
	s.histTrack(od)
	s.extTrack(od)
	s.gitSaved(od)
	s.csCheckOnSave(od)
	s.rascalCheckOnSave(od)
	s.symSaved(od)
	s.scriptSaved(od)
	s.previewSaved()
	s.applySaved(od)
	return true
}

// saveTab saves what a tab holds. It reports whether that is done now.
func (s *state) saveTab(t *tab) bool {
	if t.dt != nil {
		return s.saveDiskTab(t.dt)
	}
	if t.bt != nil {
		return s.saveBin(t.bt)
	}
	if t.gt != nil {
		s.saveGfx(t.gt)
		return !t.modified()
	}
	return s.saveDoc(t.od)
}

// saveAs saves the shown document under a new name.
func (s *state) saveAsCurrent() {
	t := s.fgroup().cur()
	switch {
	case t == nil:
	case t.od != nil:
		s.saveAsDoc(t.od, nil)
	case t.gt != nil && t.gt.link == nil && t.gt.bin == nil:
		s.askSaveGfxAs(t.gt, nil)
	case t.bt != nil:
		s.binSaveAs(t.bt)
	case t.dt != nil:
		s.diskSaveAs(t.dt.diskModel)
	default:
		s.status = s.tr.T("status_save_as_code")
	}
}

// newUntitled opens an empty document in a tab.
func (s *state) newUntitled() {
	od := s.add(document.New())
	s.insertTab(s.fgroup(), &tab{od: od, ed: od.ed})
}

// recordRecent remembers a file or folder in the Open Recent lists.
func (s *state) recordRecent(path string, folder bool) {
	if path == "" || s.sess == nil {
		return
	}
	if folder {
		s.sess.RecentFolders = ide.PushRecent(s.sess.RecentFolders, path)
	} else {
		s.sess.RecentFiles = ide.PushRecent(s.sess.RecentFiles, path)
	}
	s.touch()
}
