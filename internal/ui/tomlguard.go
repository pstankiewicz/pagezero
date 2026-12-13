package ui

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/project"
)

// maxTomlReload caps what a tab of pagezero.toml reads back after an edit.
const maxTomlReload = 1 << 20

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
	od := s.tomlDoc()
	if od == nil || od.doc.Buf.Modified() {
		return
	}
	f, err := os.Open(od.doc.Path)
	if err != nil {
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxTomlReload+1))
	if err != nil || len(data) > maxTomlReload {
		return
	}
	buf := od.doc.Buf
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if _, err := buf.Edit(0, buf.Len(), []byte(text), buffer.Other); err != nil {
		return
	}
	buf.MarkSaved()
	if hl := od.ed.HL; hl != nil {
		hl.Reset()
	}
	od.ed.SetCaret(min(od.ed.CaretOffset(), buf.Len()))
}
