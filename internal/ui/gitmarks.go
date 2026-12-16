package ui

import (
	"pagezero/internal/assetdiff"
	"path/filepath"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/editor/view"
	"pagezero/internal/gitdiff"
	"pagezero/internal/lang"
	"pagezero/internal/settings"
	"pagezero/internal/syntax"
)

// Git change markers in the gutter, and the comparison with HEAD.
//
// The text of a file at HEAD is read by the user's own git program in a
// worker goroutine (package gitdiff); there is no built-in git client. A
// frame only compares a version number per shown file, may arm the debounce
// timer and, once it fired, copies the text of the files that changed for a
// job. Nothing here waits for git. The base text is read when a file is first
// shown, after a save and on focus regain when HEAD moved (a few stats), and
// no timer runs while nothing is edited.

// The marks of the gitdiff package are the ChangeMarks of the view.
var (
	_ = [1]struct{}{}[gitdiff.Added-uint8(view.ChangeAdded)]
	_ = [1]struct{}{}[gitdiff.Modified-uint8(view.ChangeModified)]
	_ = [1]struct{}{}[gitdiff.DelAbove-uint8(view.ChangeDelAbove)]
	_ = [1]struct{}{}[gitdiff.DelBelow-uint8(view.ChangeDelBelow)]
	_ = [1]struct{}{}[gitdiff.Removed-uint8(view.ChangeRemoved)]
)

// gitProgram resolves the git program: tools.git of the user's settings, else
// "git" in PATH; "" when there is none. It runs in the worker.
func (s *state) gitProgram() string {
	load := s.lsp.load
	var set settings.Settings
	if load != nil {
		if v, err := load(); err == nil {
			set = v
		}
	}
	p, err := settings.Resolve(set.Tools.Git, "git")
	if err != nil {
		return ""
	}
	return p
}

// setGitMarkers shows or hides the markers; save writes the choice to the
// settings file.
func (s *state) setGitMarkers(on, save bool) {
	s.gitMarks = on
	if !on {
		s.git.Clear()
		for _, od := range s.docs {
			od.gitVer = 0
		}
	}
	if !save || s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Editor.GitMarkers = on }, func() error { return settings.SetEditorGitMarkers(path, on) },
		func() { s.setGitMarkers(!on, false) }, nil)
}

// gitTrack returns the handle of a document, made and asked for its base
// text on the first call (and when the file got another path).
func (s *state) gitTrack(od *openDoc) *gitdiff.Handle {
	path := od.doc.Path
	if od.git != nil && od.gitPath == path {
		return od.git
	}
	if od.git != nil {
		s.git.Untrack(od.git)
	}
	od.git, od.gitPath = s.git.Track(path), path
	s.gitRequest(od, gitdiff.Force)
	return od.git
}

// gitRequest hands the current text of a document to the worker.
func (s *state) gitRequest(od *openDoc, mode gitdiff.Refetch) {
	if od.git == nil {
		return
	}
	od.gitVer = od.doc.Buf.Version()
	n := od.doc.Buf.Len()
	if n > gitdiff.MaxBytes {
		s.git.Request(od.git, "", mode) // refreshes the base; the diff is nil
		return
	}
	s.git.Request(od.git, string(od.doc.Buf.Slice(0, n, make([]byte, 0, n))), mode)
}

// changeFor is the Change function of a view of a document.
func changeFor(od *openDoc) func(line int) view.ChangeMark {
	return func(line int) view.ChangeMark {
		if od.git == nil {
			return 0
		}
		return view.ChangeMark(od.git.Result().CurMark(line))
	}
}

// changeForBase is the Change function of the view of the text at HEAD that
// belongs to the document src: removed lines and the ones that were changed.
func changeForBase(src *openDoc) func(line int) view.ChangeMark {
	return func(line int) view.ChangeMark {
		if src.git == nil {
			return 0
		}
		return view.ChangeMark(src.git.Result().BaseMark(line))
	}
}

// gitFrame runs once per frame, before the layout.
func (s *state) gitFrame() {
	// The shown documents: only they are compared.
	var shown []*tab
	for _, g := range s.groups() {
		if t := g.cur(); t != nil && t.od != nil && t.ed != nil {
			shown = append(shown, t)
		}
	}
	for _, t := range shown {
		od := t.od
		switch {
		case od.gitDiff != nil:
			if t.ed.Change == nil {
				t.ed.Change = diffMarks(od)
			}
		case od.cmpSrc != nil:
			s.gitCompareFrame(t)
		case !s.gitMarks || od.doc.Path == "":
			if t.ed.Change != nil {
				t.ed.Change = nil
			}
		default:
			s.gitTrack(od)
			if t.ed.Change == nil {
				t.ed.Change = changeFor(od)
			}
			switch {
			case od.gitStale:
				od.gitStale = false
				s.gitRequest(od, gitdiff.IfMoved)
			case od.doc.Buf.Version() != od.gitVer:
				od.gitVer = od.doc.Buf.Version()
				s.git.Touch(od.git)
			}
		}
	}
	if s.cmpWant != nil {
		s.gitCompareWanted()
	}
	s.gitPanelFrame()
	for _, h := range s.git.TakeDue() {
		for _, od := range s.docs {
			if od.git == h {
				s.gitRequest(od, gitdiff.Keep)
			}
		}
	}
}

// gitOnFocus marks every document: its HEAD is looked at again when it is
// shown (cheap unless HEAD moved).
func (s *state) gitOnFocus() {
	s.gitDirty()
	for _, od := range s.docs {
		od.gitStale = true
	}
}

// gitSaved is called after a document was saved: the user may have committed
// outside the window, and HEAD is looked at again.
func (s *state) gitSaved(od *openDoc) {
	s.gitDirty()
	od.gitStale = true
}

// closeGit forgets the git data of a closed document.
func (s *state) closeGit(od *openDoc) {
	od.avd = nil
	if od.git != nil {
		s.git.Untrack(od.git)
		od.git = nil
	}
}

// ---- comparison with HEAD ----

// compareWithHEAD opens a read-only view of the file of the shown document at
// HEAD beside it, with the differences marked. The text is read in the
// background; the view opens in a later frame (gitCompareWanted).
func (s *state) compareWithHEAD() {
	if t := s.fgroup().cur(); t != nil && assetdiff.IsAssetPath(t.path()) {
		s.assetCompareHEAD(t.path())
		return
	}
	od := s.cur
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		od = t.od
	}
	switch {
	case od == nil:
		return
	case od.cmpSrc != nil:
		s.status = s.tr.T("status_git_compare_self")
		return
	case od.doc.Path == "":
		s.status = s.tr.T("status_git_no_file")
		return
	}
	s.gitTrack(od)
	s.gitRequest(od, gitdiff.IfMoved)
	s.cmpWant = od
}

// gitCompareWanted opens the comparison once the base text is known.
func (s *state) gitCompareWanted() {
	od := s.cmpWant
	if od.git == nil || !s.hasDocument(od) {
		s.cmpWant = nil
		return
	}
	b := od.git.Base()
	if b == nil {
		return // still being read
	}
	s.cmpWant = nil
	var msg string
	switch b.Status {
	case gitdiff.StatusOK:
	case gitdiff.StatusNoGit:
		msg = s.tr.T("status_git_no_git")
	case gitdiff.StatusNotRepo:
		msg = s.tr.T("status_git_not_repo")
	case gitdiff.StatusUntracked:
		msg = s.tr.T("status_git_untracked")
	case gitdiff.StatusTooBig:
		msg = s.tr.T("status_git_too_big")
	default:
		msg = s.tr.T("status_git_error")
	}
	if msg != "" {
		s.status = msg
		return
	}
	// One comparison per document: show the one that is open.
	for _, d := range s.docs {
		if d.cmpSrc == od {
			s.show(d)
			return
		}
	}
	doc := &document.Document{Buf: buffer.New([]byte(b.Text)), Lang: lang.ForPath(od.doc.Path)}
	if doc.Lang.Lexer != nil {
		doc.HL = syntax.NewHighlighter(doc.Lang.Lexer)
	}
	doc.Buf.SetReadOnly(true)
	cmp := s.add(doc)
	cmp.cmpSrc, cmp.cmpBase = od, b
	cmp.title = s.tr.TF("git_head_title", map[string]any{"Name": filepath.Base(od.doc.Path)})
	if !s.splitWith(true, cmp, true) {
		s.show(cmp)
	}
}

// gitCompareFrame keeps the view of a document at HEAD in step: its text
// follows the base (HEAD moved) and its marks the diff.
func (s *state) gitCompareFrame(t *tab) {
	cmp := t.od
	src := cmp.cmpSrc
	if src.git == nil || !s.hasDocument(src) {
		t.ed.Change = nil
		return
	}
	if t.ed.Change == nil {
		t.ed.Change = changeForBase(src)
	}
	if v := src.doc.Buf.Version(); v != src.gitVer {
		src.gitVer = v
		s.git.Touch(src.git)
	}
	if b := src.git.Base(); b != nil && b != cmp.cmpBase && b.Status == gitdiff.StatusOK {
		cmp.cmpBase = b
		buf := cmp.doc.Buf
		buf.SetReadOnly(false)
		_, _ = buf.Edit(0, buf.Len(), []byte(b.Text), buffer.Other)
		buf.MarkSaved()
		buf.SetReadOnly(true)
		if cmp.doc.HL != nil {
			cmp.doc.HL.Reset()
		}
	}
}

// hasDocument reports whether od is still open.
func (s *state) hasDocument(od *openDoc) bool {
	for _, d := range s.docs {
		if d == od {
			return true
		}
	}
	return false
}

// diffMarks gives the lines of a diff tab the bars of the gutter: added lines
// green, removed ones red, so the diff reads like the change markers.
func diffMarks(od *openDoc) func(line int) view.ChangeMark {
	return func(line int) view.ChangeMark {
		b := od.doc.Buf
		if line < 0 || line >= b.Lines() {
			return 0
		}
		start := b.LineStart(line)
		var buf [3]byte
		head := b.Slice(start, min(start+3, b.LineEnd(line)), buf[:0])
		switch {
		case len(head) == 0:
			return 0
		case head[0] == '+' && string(head) != "+++":
			return view.ChangeAdded
		case head[0] == '-' && string(head) != "---":
			return view.ChangeRemoved
		}
		return 0
	}
}
