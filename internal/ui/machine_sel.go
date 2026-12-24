package ui

import (
	"errors"
	"io/fs"

	"github.com/BurntSushi/toml"

	"pagezero/internal/machine"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// The machine part of the toolbar selector: the machine and the VIC-20's
// RAM expansion are written into pagezero.toml (they are the project's, not
// a target's); the video standard is the user's setting. The selector
// offers only what the project model names.

// canEditMachine reports whether the selector may change the machine: a
// project file on disk, and no build or debug session at work.
func (s *state) canEditMachine() bool {
	return s.ws.Project != nil && !s.ws.Implicit && s.wsLoaded
}

// machineBusy says a build or a debug session holds the project.
func (s *state) machineBusy() bool {
	return s.ctl.Status().Busy || s.dbgStatus.Active
}

// machineMenuItems are the selector's machine, expansion and video items.
// What is greyed out is decided by machineChoice, as for the commands.
func (s *state) machineMenuItems() []menuItem {
	if s.ws.Project == nil {
		return nil
	}
	var out []menuItem
	cur := s.machineProfile()
	// item is a row for a choice; the machine commands run the same code.
	item := func(label string, k machineKind, val string, act func()) menuItem {
		on, _, current := s.machineChoice(k, val)
		return menuItem{label: label, checked: current, disabled: !on, act: act}
	}
	// A busy project says so at the top of the submenu.
	busyNote := func(items []menuItem) []menuItem {
		if s.canEditMachine() && s.machineBusy() {
			return append([]menuItem{{label: s.tr.T("tb_machine_busy"), disabled: true}, {sep: true}}, items...)
		}
		return items
	}
	if s.canEditMachine() {
		out = append(out, menuItem{label: s.tr.T("tb_machine_menu"), value: cur.Name, sub: func() []menuItem {
			var items []menuItem
			for _, id := range machine.IDs() {
				p, ok := machine.Target(id)
				if !ok {
					continue
				}
				items = append(items, item(p.Name, mkMachine, id, func() { s.setMachine(id, "") }))
			}
			return busyNote(items)
		}})
		if exps := machine.Expansions(cur.ID); exps != nil {
			out = append(out, menuItem{label: s.tr.T("tb_machine_exp"), sub: func() []menuItem {
				var items []menuItem
				for _, e := range exps {
					items = append(items, item(s.expansionLabel(e), mkExpansion, e, func() { s.setMachine(cur.ID, e) }))
				}
				return busyNote(items)
			}})
		}
	}
	if cur.IsVICE() && s.cfg != nil {
		out = append(out, menuItem{label: s.tr.T("tb_machine_video"), sub: func() []menuItem {
			return []menuItem{
				item("PAL", mkVideo, "pal", func() { s.setVideo("pal") }),
				item("NTSC", mkVideo, "ntsc", func() { s.setVideo("ntsc") }),
			}
		}})
	}
	return out
}

// expansionLabel is a RAM expansion as the menu shows it: "none" or "+8k".
func (s *state) expansionLabel(e string) string {
	if e == "none" {
		return s.tr.T("tb_machine_exp_none")
	}
	return s.tr.TF("tb_machine_exp_size", map[string]any{"Size": e})
}

// setMachine writes a machine (and expansion) into pagezero.toml with a
// minimal edit and reloads the project. The build cache keys on both, so
// the next Run builds again. A file the edit cannot handle is refused with
// a pointer to the file.
func (s *state) setMachine(id, expansion string) {
	p := s.ws.Project
	if !s.canEditMachine() {
		return
	}
	if s.machineBusy() {
		s.status = s.tr.T("tb_machine_busy")
		return
	}
	if msg := s.tomlEditBlocked(); msg != "" {
		s.status = msg
		return
	}
	if !s.saveAllThen(func() { s.setMachine(id, expansion) }) {
		return
	}
	switch err := project.SetMachine(p.Root, id, expansion); {
	case errors.Is(err, project.ErrUnsafeEdit):
		s.tomlFailed(s.tr.T("tb_machine_unsafe"), err)
		return
	case err != nil:
		s.tomlFailed(s.tr.TF("tb_machine_failed", map[string]any{"Err": s.fileEditErr(err)}), err)
		return
	}
	s.tomlEdited()
	s.reloadProject()
	s.tbar.pin = pinIfStillThere(s.ws.Project, s.tbar.pin)
	n, _ := s.targetNames()
	s.status = s.tr.TF("tb_machine_changed", map[string]any{"Machine": n})
}

// fileEditErr is the reason a file edit failed (the project file or the
// settings), in the UI's language and without the text of the system.
func (s *state) fileEditErr(err error) string {
	switch {
	case isSettingsEditErr(err):
		return s.settingsEditErrText(err)
	case errors.Is(err, fs.ErrNotExist):
		return s.tr.T("err_edit_missing")
	case errors.Is(err, fs.ErrPermission):
		return s.tr.T("err_edit_denied")
	}
	line, col := 0, 0
	var pe toml.ParseError
	var ve *project.ValidationError
	switch {
	case errors.As(err, &pe):
		line, col = pe.Position.Line, pe.Position.Col
	case errors.As(err, &ve):
		for _, is := range ve.Issues {
			if is.Key == "prj_syntax" && is.Line > 0 {
				line, col = is.Line, is.Col
				break
			}
		}
	}
	switch {
	case line > 0 && col > 0:
		return s.tr.TF("err_edit_at_col", map[string]any{"Line": line, "Col": col})
	case line > 0:
		return s.tr.TF("err_edit_at", map[string]any{"Line": line})
	}
	return s.tr.T("err_edit_other")
}

// pinIfStillThere keeps the pinned target when the reloaded project has it.
func pinIfStillThere(p *project.Project, pin string) string {
	for _, t := range p.Targets {
		if t.Name == pin {
			return pin
		}
	}
	return ""
}

// setVideo writes the video standard into the user's settings.
func (s *state) setVideo(v string) {
	if s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Emulator.Video = v },
		func() error { return settings.SetEmulatorVideo(path, v) }, nil, nil)
	s.emuSetVideo(v) // the built-in machine takes it at its next reset
	s.status = s.tr.TF("tb_video_changed", map[string]any{"Video": videoLabel(v)})
}
