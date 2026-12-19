package ui

import (
	"image"
	"slices"

	"pagezero/internal/ide"
	"pagezero/internal/machine"
)

// The machine commands (Build > Machine, the palette) and the toolbar
// selector decide with the same function, machineChoice: what can be chosen
// now, why not, and which choice is the current one.

// Why a machine choice is not available (more keys of cmdState).
const (
	whyBusy   = "busy"  // a build or a debug session holds the project
	whyVIC20  = "vic20" // the RAM expansion is the VIC-20's
	whyEmulat = "vice"  // the video standard is of the machines VICE runs
)

// machineKind says what a machine command sets.
type machineKind int

const (
	mkMachine machineKind = iota + 1
	mkExpansion
	mkVideo
)

// machineCmdOf reads a machine command: what it sets and the value.
func machineCmdOf(c ide.Command) (machineKind, string, bool) {
	for _, l := range []struct {
		k  machineKind
		cs []ide.MachineCommand
	}{{mkMachine, ide.MachineCommands}, {mkExpansion, ide.ExpansionCommands}, {mkVideo, ide.VideoCommands}} {
		for _, m := range l.cs {
			if m.Cmd == c {
				return l.k, m.ID, true
			}
		}
	}
	return 0, "", false
}

// machineChoice is the one decision about a machine, expansion or video
// choice: on says it can be made now (why says what is missing when not),
// current says it is what the project has already.
func (s *state) machineChoice(k machineKind, val string) (on bool, why string, current bool) {
	cur := s.machineProfile()
	switch k {
	case mkMachine:
		current = cur.ID == val
		switch {
		case !s.canEditMachine():
			return false, whyProject, current
		case s.machineBusy():
			return false, whyBusy, current
		}
		_, known := machine.Target(val)
		return known, whyGeneric, current
	case mkExpansion:
		current = cur.Expansion == val || val == "none" && cur.Expansion == ""
		switch {
		case !s.canEditMachine():
			return false, whyProject, current
		case !slices.Contains(machine.Expansions(cur.ID), val):
			return false, whyVIC20, current
		case s.machineBusy():
			return false, whyBusy, current
		}
		return true, "", current
	case mkVideo:
		ntsc := false
		if s.cfg != nil {
			ntsc, _ = s.uiFlags()
		}
		current = ntsc == (val == "ntsc")
		switch {
		case s.ws.Project == nil:
			return false, whyProject, current
		case !cur.IsVICE() || s.cfg == nil:
			return false, whyEmulat, current
		}
		return true, "", current
	}
	return false, whyGeneric, false
}

// machineCmdState is cmdState of a machine command; ok is false for any
// other command.
func (s *state) machineCmdState(c ide.Command) (on bool, why string, ok bool) {
	k, val, ok := machineCmdOf(c)
	if !ok {
		return false, "", false
	}
	on, why, _ = s.machineChoice(k, val)
	return on, why, true
}

// machineCmdChecked says a machine command shows the current choice.
func (s *state) machineCmdChecked(c ide.Command) bool {
	k, val, ok := machineCmdOf(c)
	if !ok {
		return false
	}
	_, _, cur := s.machineChoice(k, val)
	return cur
}

// registerMachineCommands binds the machine commands.
func (s *state) registerMachineCommands() {
	s.disp.On(ide.CmdMachineMenu, s.openSelectorFromKey)
	for _, l := range [][]ide.MachineCommand{ide.MachineCommands, ide.ExpansionCommands, ide.VideoCommands} {
		for _, m := range l {
			c := m.Cmd
			s.disp.On(c, func() { s.runMachineCmd(c) })
		}
	}
}

// runMachineCmd makes the choice of a machine command.
func (s *state) runMachineCmd(c ide.Command) {
	k, val, ok := machineCmdOf(c)
	if !ok {
		return
	}
	if on, why, _ := s.machineChoice(k, val); !on {
		s.status = s.machineWhy(why)
		return
	}
	switch k {
	case mkMachine:
		s.setMachine(val, "")
	case mkExpansion:
		s.setMachine(s.machineProfile().ID, val)
	case mkVideo:
		s.setVideo(val)
	}
}

// machineWhy is the text of a reason of machineChoice, the same as the
// palette shows.
func (s *state) machineWhy(why string) string {
	switch why {
	case whyProject:
		return s.tr.T("palette_why_project")
	case whyBusy:
		return s.tr.T("tb_machine_busy")
	case whyVIC20:
		return s.tr.T("palette_why_vic20")
	case whyEmulat:
		return s.tr.T("palette_why_vice")
	}
	return s.tr.T("palette_why_generic")
}

// machineCmdTitle is the title of a machine command.
func (s *state) machineCmdTitle(c ide.Command) (string, bool) {
	k, val, ok := machineCmdOf(c)
	if !ok {
		return "", false
	}
	switch k {
	case mkMachine:
		name := val
		if p, ok := machine.Target(val); ok {
			name = p.Name
		}
		return s.tr.TF("cmd_machine", map[string]any{"Name": name}), true
	case mkExpansion:
		return s.tr.TF("cmd_machine_exp", map[string]any{"Name": s.expansionLabel(val)}), true
	}
	return s.tr.TF("cmd_machine_video", map[string]any{"Name": videoLabel(val)}), true
}

// videoLabel is the name of a video standard.
func videoLabel(v string) string {
	if v == "ntsc" {
		return "NTSC"
	}
	return "PAL"
}

// machineSubmenu is Build > Machine.
func (s *state) machineSubmenu() []menuItem {
	var out []menuItem
	for _, l := range [][]ide.MachineCommand{ide.MachineCommands, ide.ExpansionCommands, ide.VideoCommands} {
		if len(out) > 0 {
			out = append(out, menuItem{sep: true})
		}
		for _, m := range l {
			out = append(out, menuItem{cmd: m.Cmd})
		}
	}
	return out
}

// openSelectorFromKey opens the selector's menu under the selector of the
// toolbar (at the top left when the toolbar is hidden).
func (s *state) openSelectorFromKey() {
	at := image.Pt(gtxDefaultX, gtxDefaultY)
	if r, ok := s.tbar.rects["sel"]; ok && s.toolbarShown() {
		at = image.Pt(r.Min.X, r.Max.Y+2)
	}
	s.openTargetSelector(at)
}

const gtxDefaultX, gtxDefaultY = 80, 60
