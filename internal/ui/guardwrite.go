package ui

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"pagezero/internal/editor/document"
	"pagezero/internal/localhist"
)

// The one guarded way for the app to write a file that may be open in a tab
// (TestNoUnguardedWriters keeps every other writer in internal/ui on a short,
// explained list). A write of such a file:
//
//  1. is refused when its tab holds unsaved edits (the same rule as
//     writeBlocked), so neither side loses text;
//  2. keeps the text the file has on disk in the local history first;
//  3. writes;
//  4. takes the new text into a clean open tab through the one reload path
//     (reloadDoc), which stamps it as in step with the file, so the next
//     focus check does not report "changed outside".

// writeRefused is the error of a write that the guard did not let through; its
// text is the message that is already on the status line.
type writeRefused struct{ msg string }

func (e *writeRefused) Error() string { return e.msg }

// isWriteRefused reports whether err is a refusal of the guard.
func isWriteRefused(err error) bool {
	var w *writeRefused
	return errors.As(err, &w)
}

// guardWriteBefore is steps 1 and 2: it reports whether the file at abs may
// be written now. When not, the reason is on the status line.
func (s *state) guardWriteBefore(abs string) bool {
	if msg := s.writeBlocked(abs); msg != "" {
		s.status = msg
		return false
	}
	s.histKeepFileMode(abs, localhist.ActionReplace, true)
	return true
}

// guardWriteAfter is step 4; call it after the file was written.
func (s *state) guardWriteAfter(abs string) { s.docReloaded(abs) }

// guardedWrite runs write, which writes the file at abs, between the two
// halves. It returns a *writeRefused when the guard said no.
func (s *state) guardedWrite(abs string, write func() error) error {
	if !s.guardWriteBefore(abs) {
		return &writeRefused{msg: s.status}
	}
	err := write()
	s.guardWriteAfter(abs)
	return err
}

// guardedWriteFile is guardedWrite for os.WriteFile.
// It writes atomically next to the target of a symbolic link and keeps the
// link; a link that leads out of the project is refused, not followed.
func (s *state) guardedWriteFile(abs string, data []byte, perm os.FileMode) error {
	target, link, err := document.ResolveLink(abs)
	if err != nil {
		return err
	}
	if link && s.ws.Project != nil && s.projectFile(abs) && !s.projectHolds(target) {
		s.status = s.tr.TF("write_link_outside", map[string]any{"Name": filepath.Base(abs), "Target": target})
		return &writeRefused{msg: s.status}
	}
	return s.guardedWrite(abs, func() error {
		return document.WriteAtomic(abs, perm, func(w io.Writer) error { _, err := w.Write(data); return err })
	})
}

// guardedWriteSet is guardedWrite for several files written together: all
// must be free to write, none is written otherwise.
func (s *state) guardedWriteSet(paths []string, write func() error) error {
	for _, p := range paths {
		if msg := s.writeBlocked(p); msg != "" {
			s.status = msg
			return &writeRefused{msg: msg}
		}
	}
	for _, p := range paths {
		s.histKeepFileMode(p, localhist.ActionReplace, true)
	}
	err := write()
	for _, p := range paths {
		s.guardWriteAfter(p)
	}
	return err
}

// otherDocAt is a document other than od that shows the file at p.
func (s *state) otherDocAt(od *openDoc, p string) *openDoc {
	for _, d := range s.docs {
		if d != od && d.doc.Path != "" && sameFile(d.doc.Path, p) {
			return d
		}
	}
	return nil
}

// guardSaveAsBefore says whether od may be saved as p: not over a file whose
// other tab holds unsaved edits. The file it replaces goes to the history.
func (s *state) guardSaveAsBefore(od *openDoc, p string) bool {
	if d := s.otherDocAt(od, p); d != nil && d.doc.Buf.Modified() {
		s.status = s.tr.TF("replace_open_dirty", map[string]any{"Name": filepath.Base(p)})
		return false
	}
	s.histKeepFileMode(p, localhist.ActionSave, true)
	return true
}

// guardSaveAsAfter takes the new text into a clean other tab of the file.
func (s *state) guardSaveAsAfter(od *openDoc, p string) {
	if d := s.otherDocAt(od, p); d != nil {
		s.reloadFromDisk(d)
	}
}
