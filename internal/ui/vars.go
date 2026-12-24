package ui

import (
	"path/filepath"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/varalloc"
)

// The zero page and memory allocator. The project's vars.toml is read in the
// background when the project opens, when the file is saved, after a build
// and on the Allocate command; the layout feeds the Variables Map panel
// (vars_panel.go) and its problems go to the Problems panel.

type varsState struct {
	visible  bool
	root     string // the project folder the data is for
	res      *pzbuild.VarsResult
	probs    []problems.Problem
	busy     bool
	again    bool // a reload was asked while one ran
	lastBld  any  // the build result seen at the last reload
	sel      int  // the selected row of the list, -1 for none
	top      int  // first row shown
	hover    int  // the zero page cell under the pointer, -1 for none
	hoverRow int
	focusReq bool
	closeReq bool
	jump     int // the row to jump to, -1 for none
	tag      hit
	clicks   rowClicks

	closeBtn, allocBtn, newBtn btnState
	// Geometry of the last frame, for the pointer and the tests.
	geo varsGeo
}

func (s *state) registerVarsCommands() {
	s.vars.sel, s.vars.hover, s.vars.hoverRow, s.vars.jump = -1, -1, -1, -1
	s.disp.On(ide.CmdViewVarsMap, s.toggleVars)
	s.disp.On(ide.CmdProjectNewVarsFile, s.newVarsFile)
	s.disp.On(ide.CmdProjectAllocateVars, s.allocateVars)
}

func (s *state) varsProject() bool {
	return s.wsLoaded && s.ws.Project != nil && !s.ws.Implicit
}

// varsReason is "" when a command can run, else why not.
func (s *state) varsReason(c ide.Command) string {
	switch {
	case !s.varsProject():
		return s.tr.T("why_vars_project")
	case c == ide.CmdViewVarsMap:
		return ""
	case c == ide.CmdProjectNewVarsFile:
		if pzbuild.HasVars(s.ws.Project) {
			return s.tr.T("why_vars_exists")
		}
	case c == ide.CmdProjectAllocateVars:
		if !pzbuild.HasVars(s.ws.Project) {
			return s.tr.T("why_vars_nofile")
		}
		if s.vars.busy {
			return s.tr.T("why_vars_busy")
		}
	}
	return ""
}

func (s *state) toggleVars() {
	v := &s.vars
	v.visible = !v.visible
	if v.visible {
		v.focusReq = true
		s.closeMenus()
		s.varsReload(false)
	} else {
		s.focus = true
	}
}

// varsPoll notices a new project or a new build and reads the file again.
func (s *state) varsPoll() {
	v := &s.vars
	if !s.varsProject() {
		if v.root != "" {
			*v = varsState{sel: -1, hover: -1, hoverRow: -1, jump: -1}
			s.lspRefreshDiags()
		}
		return
	}
	if v.root != s.ws.Project.Root {
		v.root = s.ws.Project.Root
		v.res, v.probs, v.lastBld = nil, nil, nil
		s.varsReload(false)
		return
	}
	if r := s.ctl.Status().Result; r != nil && any(r) != v.lastBld {
		v.lastBld = r
		s.varsReload(false)
	}
}

// varsSaved reads the file again after vars.toml was saved in an editor.
func (s *state) varsSaved(od *openDoc) {
	if od == nil || !s.varsProject() || od.doc.Path == "" {
		return
	}
	if sameFile(od.doc.Path, filepath.Join(s.ws.Project.Root, varalloc.FileName)) {
		s.varsReload(false)
	}
}

// varsReload reads vars.toml on a goroutine; with write it also writes the
// include files and tells what happened.
func (s *state) varsReload(write bool) {
	v := &s.vars
	if !s.varsProject() {
		return
	}
	if v.busy {
		// A read in flight may have started before the file changed (a new
		// vars.toml), so any request reads again after it.
		v.again = true
		return
	}
	v.busy = true
	p := s.ws.Project
	s.bg(func() func() {
		set := s.loadSettingsFile() // read here, off the UI thread
		var r *pzbuild.VarsResult
		if write {
			r = pzbuild.RegenerateVars(p, set)
		} else {
			r = pzbuild.LoadVars(p, set)
		}
		return func() {
			v.busy = false
			if s.ws.Project != p {
				return
			}
			v.res = r
			v.probs = v.probs[:0]
			if r != nil {
				v.probs = append(v.probs, r.Diagnostics...)
			}
			if v.sel >= s.varsRowCount() {
				v.sel = -1
			}
			s.lspRefreshDiags()
			if write {
				s.varsReport(r)
			}
			if v.again {
				v.again = false
				s.varsReload(false)
			}
		}
	})
}

func (s *state) varsRowCount() int {
	if s.vars.res == nil || s.vars.res.Layout == nil {
		return 0
	}
	return len(s.vars.res.Layout.Vars)
}

// allocateVars regenerates the include files now.
func (s *state) allocateVars() {
	if why := s.varsReason(ide.CmdProjectAllocateVars); why != "" {
		s.status = why
		return
	}
	s.status = s.tr.T("vars_working")
	s.varsReload(true)
}

// varsReport says what an allocation run did.
func (s *state) varsReport(r *pzbuild.VarsResult) {
	switch {
	case r == nil:
		s.status = s.tr.T("why_vars_nofile")
	case r.Layout == nil:
		s.status = s.tr.T("vars_errors")
		s.panel.visible = true
	case len(r.Written) > 0:
		s.status = s.tr.TF("vars_written", map[string]any{"Files": len(r.Written)})
	default:
		s.status = s.tr.T("vars_up_to_date")
	}
}

// newVarsFile writes the commented example vars.toml and opens it.
func (s *state) newVarsFile() {
	if why := s.varsReason(ide.CmdProjectNewVarsFile); why != "" {
		s.status = why
		return
	}
	abs, err := s.ws.Project.Resolve(varalloc.FileName)
	if err == nil {
		err = s.guardedWriteFile(abs, []byte(varalloc.Example()), 0o644)
	}
	if isWriteRefused(err) {
		return
	}
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": varalloc.FileName, "Err": s.osErrText(err)})
		return
	}
	s.status = s.tr.T("vars_created")
	s.openFileLine(varalloc.FileName, 1, 0)
	s.varsReload(false)
}

// varsMessage translates a problem of vars.toml. Each ID is written out so
// the locale check can see it is used.
func (s *state) varsMessage(d problems.Problem) (string, bool) {
	if d.Tool != varalloc.Tool {
		return "", false
	}
	data := map[string]any{"Value": d.Arg, "Arg1": "", "Arg2": "", "Arg3": "", "Arg4": "", "Name": "", "Desc": ""}
	args := d.ArgList()
	for i, a := range args {
		if i < 4 {
			data["Arg"+string(rune('1'+i))] = a
		}
	}
	if d.Key == varalloc.KeyClash && len(args) >= 2 && s.ws.Project != nil {
		if a, ok := varalloc.ParseNum(args[1]); ok {
			_, text := varalloc.CellInfo(s.ws.Project.Machine, a, s.memLangTag())
			data["Desc"] = text
		}
	}
	switch d.Key {
	case "var_toml":
		return s.tr.TF("var_toml", data), true
	case "var_too_big":
		return s.tr.TF("var_too_big", data), true
	case "var_too_many":
		return s.tr.TF("var_too_many", data), true
	case "var_unknown_key":
		return s.tr.TF("var_unknown_key", data), true
	case "var_forbidden_key":
		return s.tr.TF("var_forbidden_key", data), true
	case "var_bad_value":
		return s.tr.TF("var_bad_value", data), true
	case "var_missing":
		return s.tr.TF("var_missing", data), true
	case "var_bad_name":
		return s.tr.TF("var_bad_name", data), true
	case "var_dup_name":
		return s.tr.TF("var_dup_name", data), true
	case "var_bad_type":
		return s.tr.TF("var_bad_type", data), true
	case "var_size_conflict":
		return s.tr.TF("var_size_conflict", data), true
	case "var_bad_kind":
		return s.tr.TF("var_bad_kind", data), true
	case "var_zp_range":
		return s.tr.TF("var_zp_range", data), true
	case "var_ram_in_zp":
		return s.tr.TF("var_ram_in_zp", data), true
	case "var_ram_no_range":
		return s.tr.TF("var_ram_no_range", data), true
	case "var_ram_outside":
		return s.tr.TF("var_ram_outside", data), true
	case "var_addr_end":
		return s.tr.TF("var_addr_end", data), true
	case "var_overlap":
		return s.tr.TF("var_overlap", data), true
	case "var_clash":
		return s.tr.TF("var_clash", data), true
	case "var_cpu_port":
		return s.tr.TF("var_cpu_port", data), true
	case "var_zp_full":
		return s.tr.TF("var_zp_full", data), true
	case "var_ram_full":
		return s.tr.TF("var_ram_full", data), true
	case "var_machine":
		return s.tr.TF("var_machine", data), true
	case "var_group_unused":
		return s.tr.TF("var_group_unused", data), true
	case "var_no_dialect":
		return s.tr.TF("var_no_dialect", data), true
	case "var_path":
		return s.tr.TF("var_path", data), true
	case "var_foreign":
		return s.tr.TF("var_foreign", data), true
	case "var_write":
		return s.tr.TF("var_write", data), true
	case "var_read":
		return s.tr.TF("var_read", data), true
	}
	return "", false
}

// varsProblems is what the Problems panel lists for vars.toml.
func (s *state) varsProblems() []problems.Problem { return s.vars.probs }
