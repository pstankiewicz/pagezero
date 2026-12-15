package ui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/project"
)

// maxReload caps what a tab of a text file reads back after an edit.
const maxReload = 1 << 20

// tomlDoc is the open document of the project's pagezero.toml, or nil.
func (s *state) tomlDoc() *openDoc {
	p := s.ws.Project
	if p == nil {
		return nil
	}
	return s.docByPath(filepath.Join(p.Root, project.FileName))
}

// tomlEditBlocked is the text to show when pagezero.toml may not be edited on
// disk now: its tab holds changes that are not saved, and writing under it
// would lose them (or the next Save would lose the edit). Empty when the
// edit may go ahead. Every code path that edits pagezero.toml on disk asks
// this first and calls tomlEdited after a successful write.
func (s *state) tomlEditBlocked() string {
	if od := s.tomlDoc(); od != nil && od.doc.Buf.Modified() {
		return s.tr.T("toml_open_dirty")
	}
	return ""
}

// tomlEdited reloads the tab of pagezero.toml (when one is open and clean)
// from the file after an edit on disk, so a later Save cannot write the old
// text over the edit.
func (s *state) tomlEdited() {
	if p := s.ws.Project; p != nil {
		s.docReloaded(filepath.Join(p.Root, project.FileName))
	}
}

// docReloaded reloads the tab of the text file at path (when one is open and
// clean) after something else wrote the file on disk, so a later edit and
// Save cannot write the old text over the new file. It is the one helper
// every export, replace and edit of a file on disk calls afterwards.
func (s *state) docReloaded(path string) {
	od := s.docByPath(path)
	if od == nil || od.doc.Buf.Modified() {
		return
	}
	f, err := os.Open(od.doc.Path)
	if err != nil {
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxReload+1))
	if err != nil || len(data) > maxReload {
		return
	}
	buf := od.doc.Buf
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if _, err := buf.Edit(0, buf.Len(), []byte(text), buffer.Other); err != nil {
		return
	}
	buf.ClearHistory() // Undo must not bring the old text back as an unsaved change
	buf.MarkSaved()
	if hl := od.ed.HL; hl != nil {
		hl.Reset()
	}
	od.ed.SetCaret(min(od.ed.CaretOffset(), buf.Len()))
}

// writeBlocked is the text to show when the file at abs may not be written
// now: a tab holds unsaved changes to it (writing under it would lose them,
// or the next Save would lose the write), or a graphics tab has it open.
// Empty when the write may go ahead; call docReloaded after it.
func (s *state) writeBlocked(abs string) string {
	if od := s.docByPath(abs); od != nil && od.doc.Buf.Modified() {
		return s.tr.TF("replace_open_dirty", map[string]any{"Name": filepath.Base(abs)})
	}
	for _, t := range s.gfx.tabs {
		if t.link == nil && t.bin == nil && t.ed.File.Path != "" && sameFile(t.ed.File.Path, abs) {
			return s.tr.TF("replace_open_gfx", map[string]any{"Name": filepath.Base(abs)})
		}
	}
	return ""
}

// tomlFailed shows why an edit of pagezero.toml was refused and offers to open
// the file, at the mistake when err names one (a TOML syntax error).
func (s *state) tomlFailed(text string, err error) {
	s.status = text
	if s.ws.Project == nil {
		return
	}
	line, col := tomlErrPos(err)
	s.notify(notice{kind: toastError, key: "toml-edit", text: text, acts: []toastAct{{
		label: s.tr.T("toml_open_action"), primary: true,
		act: func() { s.openFileLine(project.FileName, line, col) },
	}}})
}

// tomlErrPos is the line (1-based) and column (0-based) of the mistake that
// err names in pagezero.toml, or the start of the file.
func tomlErrPos(err error) (line, col int) {
	line, col = 1, 0
	var pe toml.ParseError
	var ve *project.ValidationError
	switch {
	case errors.As(err, &pe):
		line, col = pe.Position.Line, max(pe.Position.Col-1, 0)
	case errors.As(err, &ve):
		for _, is := range ve.Issues {
			if is.Key == "prj_syntax" && is.Line > 0 {
				line, col = is.Line, max(is.Col-1, 0)
				break
			}
		}
	}
	return line, col
}

// isTomlErr is true when err is a mistake in the text of pagezero.toml (a
// syntax error or a validation issue), so that opening the file helps.
func isTomlErr(err error) bool {
	var pe toml.ParseError
	var ve *project.ValidationError
	return errors.As(err, &pe) || errors.As(err, &ve)
}
