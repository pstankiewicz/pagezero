package ui

import (
	"bytes"
	"encoding/json"
	"os"
)

// The -smoke-report flag lets an outside test harness (tools/smoke) see what
// the window shows without reading pixels: the harness drives the real
// window with a fake keyboard and file drops and reads this file. Nothing
// here runs without the flag, and the report holds no more than the window
// shows (titles, paths, the question being asked).

// SmokeReport is the content of the file written for -smoke-report.
type SmokeReport struct {
	Title    string   `json:"title"`
	Root     string   `json:"root,omitempty"`     // project folder, if any
	Project  string   `json:"project,omitempty"`  // project name
	Tabs     []string `json:"tabs,omitempty"`     // paths of the tabs, in layout order
	Unsaved  []string `json:"unsaved,omitempty"`  // names with unsaved changes
	Music    []string `json:"music,omitempty"`    // [[music]] files of the project
	Modal    string   `json:"modal,omitempty"`    // title of the open question
	Buttons  []string `json:"buttons,omitempty"`  // its buttons
	Selected int      `json:"selected,omitempty"` // the button Enter would press
	Status   string   `json:"status,omitempty"`
	Closing  bool     `json:"closing,omitempty"` // the window was destroyed
}

// smokeReport describes the state now.
func (s *state) smokeReport() SmokeReport {
	r := SmokeReport{Title: s.windowTitle(), Root: s.exp.rootPath(), Unsaved: s.unsavedNames(), Status: s.status}
	if p := s.ws.Project; p != nil {
		r.Project = p.Name
		for _, m := range p.Music {
			r.Music = append(r.Music, m.File)
		}
	}
	for _, row := range s.grid.rows {
		for _, g := range row {
			for _, t := range g.tabs {
				if p := t.path(); p != "" {
					r.Tabs = append(r.Tabs, p)
				}
			}
		}
	}
	if m := s.modal; m != nil {
		r.Modal, r.Selected = m.title, m.sel
		for _, b := range m.btns {
			r.Buttons = append(r.Buttons, b.label)
		}
	}
	return r
}

// smokeWriter writes the report when it changed.
type smokeWriter struct {
	path string
	last []byte
}

func (w *smokeWriter) write(r SmokeReport) {
	if w == nil || w.path == "" {
		return
	}
	data, err := json.Marshal(r)
	if err != nil || bytes.Equal(data, w.last) {
		return
	}
	w.last = data
	tmp := w.path + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		_ = os.Rename(tmp, w.path)
	}
}
