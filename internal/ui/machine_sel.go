package ui

import (
	"errors"
	"path/filepath"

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
func (s *state) machineMenuItems() []menuItem {
	if s.ws.Project == nil {
		return nil
	}
	var out []menuItem
	cur := s.machineProfile()
	if s.canEditMachine() {
		busy := s.machineBusy()
		out = append(out, menuItem{label: s.tr.T("tb_machine_menu"), sub: func() []menuItem {
			var items []menuItem
			for _, id := range machine.IDs() {
				p, ok := machine.Target(id)
				if !ok {
					continue
				}
				items = append(items, menuItem{label: p.Name, checked: p.ID == cur.ID, disabled: busy, act: func() { s.setMachine(id, "") }})
			}
			return items
		}})
		if exps := machine.Expansions(cur.ID); exps != nil {
			out = append(out, menuItem{label: s.tr.T("tb_machine_exp"), sub: func() []menuItem {
				var items []menuItem
				for _, e := range exps {
					items = append(items, menuItem{label: expansionLabel(e), checked: e == cur.Expansion || (e == "none" && cur.Expansion == ""), disabled: busy, act: func() { s.setMachine(cur.ID, e) }})
				}
				return items
			}})
		}
	}
	if cur.IsVICE() && s.cfg != nil {
		ntsc := s.userSettings().Emulator.NTSC()
		out = append(out, menuItem{label: s.tr.T("tb_machine_video"), sub: func() []menuItem {
			return []menuItem{
				{label: "PAL", checked: !ntsc, act: func() { s.setVideo("pal") }},
				{label: "NTSC", checked: ntsc, act: func() { s.setVideo("ntsc") }},
			}
		}})
	}
	return out
}

// expansionLabel is a RAM expansion as the menu shows it.
func expansionLabel(e string) string {
	if e == "none" {
		return "none"
	}
	return "+" + e
}

// setMachine writes a machine (and expansion) into pagezero.toml with a
// minimal edit and reloads the project. The build cache keys on both, so
// the next Run builds again. A file the edit cannot handle is refused with
// a pointer to the file.
func (s *state) setMachine(id, expansion string) {
	p := s.ws.Project
	if !s.canEditMachine() || s.machineBusy() {
		return
	}
	if d := s.docByPath(filepath.Join(p.Root, project.FileName)); d != nil {
		s.status = s.tr.T("tb_machine_open")
		return
	}
	if !s.saveAll() {
		return
	}
	switch err := project.SetMachine(p.Root, id, expansion); {
	case errors.Is(err, project.ErrUnsafeEdit):
		s.status = s.tr.T("tb_machine_unsafe")
		return
	case err != nil:
		s.status = s.tr.TF("tb_machine_failed", map[string]any{"Err": err})
		return
	}
	s.reloadProject()
	s.tbar.pin = pinIfStillThere(s.ws.Project, s.tbar.pin)
	n, _ := s.targetNames()
	s.status = s.tr.TF("tb_machine_changed", map[string]any{"Machine": n})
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
	if err := settings.SetEmulatorVideo(s.cfg.SettingsPath(), v); err != nil {
		s.status = s.tr.TF("error_settings", map[string]any{"Err": err})
		return
	}
	s.status = s.tr.TF("tb_video_changed", map[string]any{"Video": map[string]string{"pal": "PAL", "ntsc": "NTSC"}[v]})
}
