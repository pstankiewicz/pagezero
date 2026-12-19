package ui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/problems"
	"pagezero/internal/scripts"
	"pagezero/internal/toolchain"
)

// User scripts (package scripts): Lua files in the scripts folder of the
// user's config folder and of the project. Project scripts are read only
// when the user trusts the project folder; a project never makes itself
// trusted. Loading and running happen on goroutines; what a run did to the
// text is applied here, on the window's goroutine, and only when the
// document has not changed since the run began. Nothing is read or made
// while there are no scripts.

// scriptTool is the tag of the problems that come from scripts.
const scriptTool = "lua"

type scriptState struct {
	started bool
	root    string // the project folder of the last load
	trusted bool   // whether it was trusted then

	list []scriptEntry
	cmds map[ide.Command]scriptCmd
	// order is the commands in the order the scripts registered them.
	order []ide.Command

	loadProbs []problems.Problem
	runProbs  []problems.Problem

	loadCh     chan []scriptEntry
	loadCancel context.CancelFunc
	announce   bool // say what the load found when it is done

	runCh  chan scripts.Result
	run    *scriptRun
	cancel context.CancelFunc
}

// scriptEntry is one script file that was found.
type scriptEntry struct {
	sc        *scripts.Script // nil when it was not read
	name      string
	path      string
	origin    scripts.Origin
	cmds      []scripts.Command
	err       *scripts.Error
	untrusted bool // a project script of a folder that is not trusted
}

type scriptCmd struct {
	sc    *scripts.Script
	id    string
	title string
}

// scriptRun is the command that is running.
type scriptRun struct {
	cmd   ide.Command
	title string
	od    *openDoc
	ed    *view.Editor
	ver   uint64 // the document's version when the run began
}

// scriptRoot is the project folder scripts read files from, or "".
func (s *state) scriptRoot() string {
	if s.wsLoaded && s.ws.Project != nil {
		return s.ws.Project.Root
	}
	return ""
}

// userScriptDir is the user's scripts folder, or "".
func (s *state) userScriptDir() string {
	if s.cfg == nil || s.cfg.Dir == "" {
		return ""
	}
	return filepath.Join(s.cfg.Dir, scripts.DirName)
}

func isDir(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// scriptsPoll starts the first load once the workspace is known, loads
// again when the project changes, and takes in finished loads and runs.
func (s *state) scriptsPoll() {
	sc := &s.scr
	if s.wsLoaded && (!sc.started || sc.root != s.scriptRoot()) {
		sc.started = true
		s.scriptsReload(false)
	}
	if sc.loadCh != nil {
		select {
		case list := <-sc.loadCh:
			sc.loadCh, sc.loadCancel = nil, nil
			s.scriptsLoaded(list)
		default:
		}
	}
	if sc.runCh != nil {
		select {
		case res := <-sc.runCh:
			run := sc.run
			sc.runCh, sc.run, sc.cancel = nil, nil, nil
			s.scriptDone(run, res)
		default:
		}
	}
}

// scriptsReload reads the scripts again. announce says the user asked, so
// the result is reported even when nothing changed.
func (s *state) scriptsReload(announce bool) {
	sc := &s.scr
	if sc.loadCancel != nil {
		sc.loadCancel() // an older load is not needed any more
	}
	root := s.scriptRoot()
	sc.root = root
	sc.trusted = root != "" && s.trustedBy(root) != ""
	userDir := s.userScriptDir()
	projDir := ""
	if root != "" {
		projDir = filepath.Join(root, scripts.DirName)
	}
	// Two stats on this goroutine decide whether there is anything to do,
	// so a window without scripts starts no goroutine and no Lua.
	hasUser, hasProj := isDir(userDir), isDir(projDir)
	if !hasUser && !hasProj {
		sc.loadCh, sc.loadCancel = nil, nil
		s.scriptsLoaded(nil)
		if announce {
			s.status = s.tr.TF("scripts_none", map[string]any{"Dir": userDir})
		}
		return
	}
	if !hasUser {
		userDir = ""
	}
	if !hasProj {
		projDir = ""
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan []scriptEntry, 1)
	sc.loadCh, sc.loadCancel, sc.announce = ch, cancel, announce
	trusted, wake := sc.trusted, s.wake
	go func() {
		var list []scriptEntry
		defer func() {
			if recover() != nil {
				list = nil // a bug here must not take the IDE down
			}
			ch <- list
			if wake != nil {
				wake()
			}
		}()
		list = loadScripts(ctx, userDir, projDir, root, trusted)
	}()
}

// loadScripts reads, compiles and loads the scripts of the two folders.
// Project scripts of a folder that is not trusted are only listed.
func loadScripts(ctx context.Context, userDir, projDir, root string, trusted bool) []scriptEntry {
	var list []scriptEntry
	add := func(dir, prefix string, origin scripts.Origin, run bool) {
		files, err := scripts.Find(dir)
		if err != nil {
			return
		}
		for _, f := range files {
			if ctx.Err() != nil {
				return
			}
			e := scriptEntry{name: prefix + filepath.Base(f), path: f, origin: origin}
			if !run {
				e.untrusted = true
				list = append(list, e)
				continue
			}
			sc, err := scripts.Read(f, e.name, origin)
			e.sc, e.err = sc, err
			if err == nil {
				res := scripts.Load(ctx, sc, scripts.Env{Root: root})
				e.cmds, e.err = res.Commands, res.Err
			}
			list = append(list, e)
		}
	}
	add(userDir, scripts.UserPrefix, scripts.User, true)
	add(projDir, scripts.DirName+"/", scripts.Project, trusted)
	return list
}

// scriptsLoaded takes in the result of a load.
func (s *state) scriptsLoaded(list []scriptEntry) {
	sc := &s.scr
	sc.list = list
	sc.cmds, sc.order = nil, nil
	var probs []problems.Problem
	ncmd, nerr, nskip := 0, 0, 0
	for _, e := range list {
		if e.untrusted {
			nskip++
			continue
		}
		if e.err != nil {
			nerr++
			probs = append(probs, s.scriptProblem(e.err, e.origin))
			continue
		}
		for _, c := range e.cmds {
			id := ide.ScriptCommand(e.name, c.ID)
			if sc.cmds == nil {
				sc.cmds = map[ide.Command]scriptCmd{}
			}
			sc.cmds[id] = scriptCmd{sc: e.sc, id: c.ID, title: c.Title}
			sc.order = append(sc.order, id)
			ncmd++
		}
	}
	changed := len(sc.loadProbs) > 0 || len(probs) > 0
	sc.loadProbs = probs
	if changed {
		s.scriptsRefreshProblems()
	}
	switch {
	case nerr > 0:
		s.status = s.tr.TF("scripts_errors", map[string]any{"N": nerr})
		if sc.announce {
			s.panel.visible = true
		}
	case nskip > 0:
		s.status = s.tr.TF("scripts_untrusted", map[string]any{"N": nskip})
	case sc.announce:
		s.status = s.tr.TF("scripts_loaded", map[string]any{"N": len(list), "Commands": ncmd})
	}
	sc.announce = false
}

// scriptsRefreshProblems puts the problems of scripts into the panel.
func (s *state) scriptsRefreshProblems() {
	s.lspRefreshDiags()
}

// scriptProblems adds the problems of scripts to a list.
func (s *state) scriptProblems(all []problems.Problem) []problems.Problem {
	all = append(all, s.scr.loadProbs...)
	return append(all, s.scr.runProbs...)
}

// scriptProblem turns a script's error into a problem: at the script's
// file in the project, or with the name in the text for a user script.
func (s *state) scriptProblem(e *scripts.Error, origin scripts.Origin) problems.Problem {
	msg := e.Msg
	switch e.Kind {
	case scripts.ErrTime:
		msg = s.tr.T("script_time_limit")
	case scripts.ErrMemory:
		msg = s.tr.T("script_memory_limit")
	case scripts.ErrRead:
		msg = s.tr.TF("script_read_error", map[string]any{"Err": e.Msg})
	}
	return s.scriptLine(e.Name, e.Line, msg, toolchain.Error, origin)
}

func (s *state) scriptLine(name string, line int, msg string, sev toolchain.Severity, origin scripts.Origin) problems.Problem {
	p := problems.Problem{File: name, Line: line, Severity: sev, Message: msg, Tool: scriptTool}
	if origin == scripts.User && !strings.HasPrefix(name, scripts.UserPrefix) {
		p.File = "" // a chunk of loadstring
	}
	return p
}

// scriptProblemPath is the file a problem of a user script is about: the
// user's scripts are outside the project, so jump cannot resolve them.
func (s *state) scriptProblemPath(p problems.Problem) (string, bool) {
	base, ok := strings.CutPrefix(p.File, scripts.UserPrefix)
	if p.Tool != scriptTool || !ok || base == "" || strings.ContainsAny(base, `/\:`) {
		return "", false
	}
	dir := s.userScriptDir()
	if dir == "" {
		return "", false
	}
	return filepath.Join(dir, base), true
}

// isScriptFile reports whether path is a script in one of the scripts
// folders, so saving it loads the scripts again.
func (s *state) isScriptFile(path string) bool {
	if path == "" || !strings.EqualFold(filepath.Ext(path), ".lua") {
		return false
	}
	dir := filepath.Dir(path)
	if u := s.userScriptDir(); u != "" && sameFile(dir, u) {
		return true
	}
	root := s.scriptRoot()
	return root != "" && sameFile(dir, filepath.Join(root, scripts.DirName))
}

func sameFile(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if a == b {
		return true
	}
	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

// scriptSaved loads the scripts again after a script was saved.
func (s *state) scriptSaved(od *openDoc) {
	s.snippetSaved(od)
	s.macroSaved(od)
	s.varsSaved(od)
	s.flowSaved(od)
	s.xraySaved(od)
	s.bmForget(od)
	if od != nil && s.isScriptFile(od.doc.Path) {
		s.scriptsReload(true)
	}
}

// scriptCmdTitle is the palette title of a script's command.
func (s *state) scriptCmdTitle(c ide.Command) (string, bool) {
	if !c.IsScript() {
		return "", false
	}
	if sc, ok := s.scr.cmds[c]; ok {
		return s.tr.TF("script_cmd_title", map[string]any{"Title": sc.title}), true
	}
	return string(c), true
}

// runScriptCmd runs a script's command on a copy of the shown text.
func (s *state) runScriptCmd(c ide.Command) {
	sc := &s.scr
	cmd, ok := sc.cmds[c]
	if !ok {
		s.status = s.tr.TF("status_no_command", map[string]any{"Name": string(c)})
		return
	}
	if sc.run != nil {
		s.status = s.tr.T("script_busy")
		return
	}
	run := &scriptRun{cmd: c, title: cmd.title}
	env := scripts.Env{Root: s.scriptRoot()}
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		buf := t.od.doc.Buf
		if buf.Len() > scripts.MaxString {
			s.status = s.tr.T("script_too_large")
			return
		}
		a, b := t.ed.Selection()
		head := t.ed.CaretOffset()
		anchor := a
		if head == a {
			anchor = b
		}
		file := s.relPath(t.od)
		if file == "" && t.od.doc.Path != "" {
			file = filepath.Base(t.od.doc.Path)
		}
		env.Doc = &scripts.Doc{Text: string(buf.Bytes()), Anchor: anchor, Head: head, File: file}
		run.od, run.ed, run.ver = t.od, t.ed, buf.Version()
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan scripts.Result, 1)
	sc.run, sc.runCh, sc.cancel = run, ch, cancel
	wake := s.wake
	go func() {
		var res scripts.Result
		defer func() {
			if recover() != nil {
				res = scripts.Result{Err: &scripts.Error{Name: cmd.sc.Name, Msg: "internal error"}}
			}
			cancel()
			ch <- res
			if wake != nil {
				wake()
			}
		}()
		res = scripts.Run(ctx, cmd.sc, cmd.id, env)
	}()
	s.status = s.tr.TF("script_running", map[string]any{"Title": cmd.title})
}

// scriptDone applies what a run did.
func (s *state) scriptDone(run *scriptRun, res scripts.Result) {
	sc := &s.scr
	origin := scripts.Project
	if c, ok := sc.cmds[run.cmd]; ok && c.sc != nil {
		origin = c.sc.Origin
	} else if strings.HasPrefix(string(run.cmd), "script:"+scripts.UserPrefix) {
		origin = scripts.User
	}
	var probs []problems.Problem
	for _, l := range res.Output {
		probs = append(probs, s.scriptLine(l.Name, l.Line, l.Text, toolchain.Info, origin))
	}
	if res.OutputCut {
		probs = append(probs, problems.Problem{Severity: toolchain.Info, Message: s.tr.T("script_output_cut"), Tool: scriptTool})
	}
	if res.Err != nil {
		probs = append(probs, s.scriptProblem(res.Err, origin))
	}
	if len(probs) > 0 || len(sc.runProbs) > 0 {
		sc.runProbs = probs
		s.scriptsRefreshProblems()
	}
	if len(probs) > 0 {
		s.panel.visible = true
	}
	if res.Err != nil {
		s.status = s.tr.TF("script_failed", map[string]any{"Title": run.title})
		return
	}
	if res.TextChanged || res.SelChanged {
		if !s.scriptApply(run, res) {
			s.status = s.tr.T("script_doc_changed")
			return
		}
	}
	if res.HasStatus {
		s.status = res.Status
	} else {
		s.status = s.tr.TF("script_done", map[string]any{"Title": run.title})
	}
}

// scriptApply puts the text and selection of a run into its document, as
// one undo step. It reports false when the document was closed or changed
// while the script ran.
func (s *state) scriptApply(run *scriptRun, res scripts.Result) bool {
	od := run.od
	if od == nil || !slices.Contains(s.docs, od) || od.doc.Buf.Version() != run.ver {
		return false
	}
	ed := od.ed
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.od == od && t.ed == run.ed {
				ed = run.ed
			}
		}
	}
	if res.TextChanged {
		ed.SetText([]byte(res.Text))
	}
	if res.SelChanged {
		n := od.doc.Buf.Len()
		ed.SetCarets([]buffer.Sel{{Anchor: min(res.Anchor, n), Head: min(res.Head, n)}})
	}
	s.focus = true
	return true
}

// scriptsShow lists the scripts that were found; choosing one opens it.
func (s *state) scriptsShow() {
	sc := &s.scr
	if len(sc.list) == 0 {
		s.status = s.tr.TF("scripts_none", map[string]any{"Dir": s.userScriptDir()})
		return
	}
	items := make([]palItem, 0, len(sc.list))
	for _, e := range sc.list {
		var state string
		switch {
		case e.untrusted:
			state = s.tr.T("scripts_state_untrusted")
		case e.err != nil:
			state = s.tr.T("scripts_state_error")
		default:
			state = s.tr.TF("scripts_state_commands", map[string]any{"N": len(e.cmds)})
		}
		items = append(items, palItem{title: e.name + "  —  " + state, enabled: true, abs: e.path})
	}
	s.openRefs(s.tr.T("scripts_show_title"), items)
}

func (s *state) registerScriptCommands() {
	s.disp.On(ide.CmdScriptsReload, func() { s.scriptsReload(true) })
	s.disp.On(ide.CmdScriptsShow, s.scriptsShow)
	s.disp.On(ide.CmdScriptsNew, s.scriptsNew)
}

// scriptTemplate is the example of the manual (section "Scripts"): a command
// that upper-cases the selection.
const scriptTemplate = `-- A PageZero script: it adds the command "Upper Case Selection" to the
-- command palette and to Tools > Scripts. Save the file to load it.
pz.command("upper", "Upper Case Selection", function()
  local text = pz.selection()
  if text == "" then
    pz.status("Select some text first")
    return
  end
  pz.replace_selection(text:upper())
end)
`

// scriptsNew writes the template to a free name in the user's scripts folder
// and opens it; saving it loads the script.
func (s *state) scriptsNew() {
	dir := s.userScriptDir()
	if dir == "" {
		s.status = s.tr.T("scripts_new_nodir")
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": dir, "Err": s.osErrText(err)})
		return
	}
	path, err := freeScriptName(dir)
	if err == nil {
		err = writeExcl(path, []byte(scriptTemplate))
	}
	if err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(dir), "Err": s.osErrText(err)})
		return
	}
	s.scriptsReload(false)
	s.openPath(path)
	s.status = s.tr.TF("scripts_new_made", map[string]any{"Name": filepath.Base(path)})
}

// freeScriptName returns a path in dir for a new script that does not exist.
func freeScriptName(dir string) (string, error) {
	for n := 1; n < 1000; n++ {
		name := "new-script.lua"
		if n > 1 {
			name = "new-script-" + itoa(n) + ".lua"
		}
		p := filepath.Join(dir, name)
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			return p, nil
		}
	}
	return "", os.ErrExist
}

func (s *state) scriptCmdTitleFixed(c ide.Command) (string, bool) {
	switch c {
	case ide.CmdScriptsNew:
		return s.tr.T("cmd_scripts_new"), true
	case ide.CmdScriptsReload:
		return s.tr.T("cmd_scripts_reload"), true
	case ide.CmdScriptsShow:
		return s.tr.T("cmd_scripts_show"), true
	}
	return s.scriptCmdTitle(c)
}

// scriptMenu is the Scripts submenu of Tools: the two commands and the
// commands of the scripts.
func (s *state) scriptMenu() []menuItem {
	items := cmds(ide.CmdScriptsNew, ide.CmdScriptsReload, ide.CmdScriptsShow)
	if len(s.scr.order) > 0 {
		items = append(items, menuItem{sep: true})
		for _, c := range s.scr.order {
			items = append(items, menuItem{cmd: c})
		}
	}
	return items
}

// scriptsShutdown stops what runs when the window closes.
func (s *state) scriptsShutdown() {
	if s.scr.loadCancel != nil {
		s.scr.loadCancel()
	}
	if s.scr.cancel != nil {
		s.scr.cancel()
	}
}
