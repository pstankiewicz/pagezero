package ui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"pagezero/internal/ui/kit"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"pagezero/internal/extools"
	"pagezero/internal/settings"
)

// The Tools window (Tools > Tools and Emulators…): every external program
// and data file PageZero can use, with its state (found, version and path;
// missing; too old; not working) and what can be done about it: install it
// with a package manager or a checked download, locate it with a file
// dialog, open its homepage, check again. Nothing here uses the network
// except an install the user confirmed; the checks run the tools' version
// probes off the UI goroutine.

type xtBtn struct {
	label string
	act   func()
}

// xtCheckingDelay is how long a scan runs before the title shows it.
const xtCheckingDelay = 400 * time.Millisecond

// xtRow is a row of the list: a group title (tool < 0) or a tool (an index
// into xtUI.tools).
type xtRow struct {
	head string // the message ID of a group title
	tool int
}

// xtRetry is the build or run that failed for want of a tool: it starts
// again once a check finds that tool.
type xtRetry struct {
	on   bool
	tool string
	kind jobKind
}

type xtUI struct {
	open    bool
	tools   []extools.Tool
	rows    []xtRow // what the list shows: the filter and the groups applied
	retry   xtRetry
	room    int // rows of the list that fit
	states  map[string]extools.State
	gen     int // the generation of the running checks; older answers are dropped
	pending int
	// scanSince is when the running scan began (the note shows after a wait).
	scanSince time.Time
	sel       int
	top       int
	focus     bool
	note      string

	tag, scrim, box, list hit
	probHit               hit // the details: the tooltip of the Problem line
	probHover             bool
	probAt                time.Time
	btnHits               []*hit

	filter, pathEd         widget.Editor // the filter box and the typed path
	filterSeen             string
	pathFor                string // the tool the path box shows
	focusFilter, focusPath bool
	ring                   dlgRing
	pathUse                hit

	log    extools.Log
	busy   bool
	cancel context.CancelFunc
	ch     chan func()
	chOnce sync.Once
	// done is closed at shutdown, so a check that finishes after the window
	// is gone does not wait forever for a frame to take its result.
	done     chan struct{}
	doneOnce sync.Once

	// The outside world; tests replace these.
	check    func(context.Context, extools.Tool, extools.Env) extools.State
	runner   extools.Runner
	get      extools.Getter
	toolsDir func() (string, error)
	openURL  func(string) error
	goos     string

	// missing is the tool of the last "not found" message, for the status
	// bar's Install or Locate link ("" for none).
	missing  string
	missText string // the status message missing goes with
	missHit  hit
	missSeen uint64
	// bodyTop is how far the part between the title and the buttons is
	// scrolled (px) when the window is too low for all of it; bodyAr takes
	// the wheel over it; bodyFocus is the field that last had the keyboard.
	bodyTop   int
	bodyAr    hit
	bodyBar   scrollBar
	bodyFocus int
	// bodyVP is the viewport of that scrolling part at the last draw, and
	// bodyFull its whole height; semantic bounds of what is scrolled out lie
	// outside the viewport (a test reads them).
	bodyVP   image.Rectangle
	bodyFull int
	// footBtns are the rectangles of the foot buttons at the last draw, so a
	// test can tell them from rows scrolled out of the body.
	footBtns []image.Rectangle
}

const xtVisible = 12

func (s *state) xtInit() *xtUI {
	x := &s.xt
	x.chOnce.Do(func() {
		x.ch = make(chan func(), 16)
		x.done = make(chan struct{})
		if x.check == nil {
			x.check = extools.Check
		}
		if x.toolsDir == nil {
			x.toolsDir = extools.ToolsDir
		}
		if x.openURL == nil {
			x.openURL = extools.OpenURL
		}
		if x.get == nil {
			x.get = extools.Curl(nil)
		}
		if x.goos == "" {
			x.goos = runtime.GOOS
		}
		if x.runner.GOOS == "" {
			x.runner.GOOS = x.goos
		}
		wake := s.wake
		x.log.Notify = wake
	})
	return x
}

// post runs f on the UI goroutine at the next frame.
func (s *state) xtPost(f func()) {
	x := &s.xt
	select {
	case x.ch <- f:
	case <-x.done:
		return
	}
	if s.wake != nil {
		s.wake()
	}
}

// pollXT runs what the background work handed back.
func (s *state) pollXT() {
	x := &s.xt
	if x.ch == nil {
		return
	}
	for {
		select {
		case f := <-x.ch:
			f()
		default:
			return
		}
	}
}

// openTools opens the window, on the tool id when it is not "".
func (s *state) openTools(id string) {
	x := s.xtInit()
	s.closeMenus()
	s.pal.open = false
	x.tools = extools.All()
	for len(x.btnHits) < 12 {
		x.btnHits = append(x.btnHits, new(hit))
	}
	x.open, x.focus, x.note = true, true, ""
	x.ring.reset()
	x.filter.SingleLine, x.pathEd.SingleLine = true, true
	x.filter.SetText("")
	x.filterSeen, x.pathFor = "", ""
	x.focusFilter = true
	x.sel, x.top = 0, 0
	for i, t := range x.tools {
		if t.ID == id {
			x.sel = i
		}
	}
	x.rebuildRows(requiredTools(s.ws.Project))
	x.scrollToSel()
	s.xtRecheck()
}

// rebuildRows makes the rows of the list: the tools the project needs first,
// under their own title, then the others; the filter keeps the tools whose
// name, ID or program contains its text (any case). A selection that the
// filter hides moves to the first tool shown.
// toolName is the name of a tool in the UI's language: a few names are
// words ("C64 ROMs (from VICE)") and have a message "xt_name_<id>"; product
// names stay as they are.
func (s *state) toolName(t extools.Tool) string {
	if n := s.tr.T("xt_name_" + t.ID); n != "xt_name_"+t.ID {
		return n
	}
	return t.Name
}

func (x *xtUI) rebuildRows(required []string) {
	q := strings.ToLower(strings.TrimSpace(x.filter.Text()))
	if len(q) > 100 {
		q = q[:100]
	}
	match := func(t extools.Tool) bool {
		return q == "" || strings.Contains(strings.ToLower(t.Name), q) || strings.Contains(strings.ToLower(t.ID), q) || strings.Contains(strings.ToLower(t.Program), q)
	}
	isReq := map[string]bool{}
	for _, id := range required {
		isReq[id] = true
	}
	var req, other []xtRow
	for i, t := range x.tools {
		if !match(t) {
			continue
		}
		if isReq[t.ID] {
			req = append(req, xtRow{tool: i})
		} else {
			other = append(other, xtRow{tool: i})
		}
	}
	x.rows = x.rows[:0]
	if len(req) > 0 {
		x.rows = append(x.rows, xtRow{head: "xt_group_required", tool: -1})
		x.rows = append(x.rows, req...)
		if len(other) > 0 {
			x.rows = append(x.rows, xtRow{head: "xt_group_other", tool: -1})
		}
	}
	x.rows = append(x.rows, other...)
	if x.rowOf(x.sel) < 0 {
		for _, r := range x.rows {
			if r.tool >= 0 {
				x.sel = r.tool
				break
			}
		}
	}
	x.scrollToSel()
}

// rowOf is the row showing tool i, -1 when none does.
func (x *xtUI) rowOf(i int) int {
	for n, r := range x.rows {
		if r.tool == i {
			return n
		}
	}
	return -1
}

// move selects the tool n tool rows further (back with n < 0); titles are
// skipped and the ends stop it.
func (x *xtUI) move(n int) {
	pos := x.rowOf(x.sel)
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for ; n > 0; n-- {
		next := pos + step
		for next >= 0 && next < len(x.rows) && x.rows[next].tool < 0 {
			next += step
		}
		if next < 0 || next >= len(x.rows) {
			break
		}
		pos = next
	}
	if pos >= 0 && pos < len(x.rows) {
		x.sel = x.rows[pos].tool
	}
	x.scrollToSel()
}

func (s *state) closeTools() {
	s.xt.open = false
	if x := &s.xt; x.retry.on {
		// The window closed and no check found the tool: the waiting job is off.
		x.retry.on = false
		s.status = s.tr.T("status_vice_run_cancelled")
		if x.retry.tool != viceToolID {
			name := x.retry.tool
			if tl, ok := extools.ByID(name); ok {
				name = s.toolName(tl)
			}
			s.status = s.tr.TF("status_tool_job_cancelled", map[string]any{"Name": name})
		}
	}
	s.refocus()
}

func (x *xtUI) scrollToSel() {
	x.sel = min(max(x.sel, 0), max(len(x.tools)-1, 0))
	room := x.visible()
	if r := x.rowOf(x.sel); r >= 0 {
		first := r
		if r > 0 && x.rows[r-1].tool < 0 {
			first = r - 1 // keep the group title in view
		}
		if first < x.top {
			x.top = first
		}
		if r >= x.top+room {
			x.top = r - room + 1
		}
	}
	x.top = min(max(x.top, 0), max(len(x.rows)-room, 0))
}

// visible is how many list rows fit.
func (x *xtUI) visible() int {
	if x.room <= 0 {
		return xtVisible
	}
	return x.room
}

func (x *xtUI) selected() (extools.Tool, bool) {
	if x.sel < 0 || x.sel >= len(x.tools) {
		return extools.Tool{}, false
	}
	if len(x.rows) == 0 && strings.TrimSpace(x.filter.Text()) != "" {
		return extools.Tool{}, false // the filter hides every tool: nothing is selected
	}
	return x.tools[x.sel], true
}

// xtRecheck checks every tool again in the background. The probes of
// different tools run one after the other on one goroutine, so at most one
// tool's program runs at a time.
func (s *state) xtRecheck() {
	x := s.xtInit()
	x.gen++
	gen := x.gen
	// The last results stay on the rows until the new check replaces them,
	// so reopening the window is not a wall of "checking".
	if x.states == nil {
		x.states = map[string]extools.State{}
	}
	x.pending = len(x.tools)
	x.scanSince = time.Now()
	tools := append([]extools.Tool(nil), x.tools...)
	check, goos := x.check, x.goos
	go func() {
		env := extools.Env{Settings: s.loadSettingsFile(), GOOS: goos}
		defer func() { _ = recover() }()
		for _, t := range tools {
			st := check(context.Background(), t, env)
			s.xtPost(func() {
				if x.gen == gen {
					x.states[t.ID] = st
					x.pending--
					if t.ID == viceToolID {
						s.viceChecked(st)
					} else {
						s.xtResume(t.ID, st)
					}
				}
			})
		}
	}()
}

// xtStateText is the state column of a tool.
func (s *state) xtStateText(t extools.Tool) (string, bool) {
	st, ok := s.xt.states[t.ID]
	if !ok {
		// No result yet: the title says "checking", the row stays empty
		// instead of repeating the word on every line.
		return "", false
	}
	switch st.Status {
	case extools.Found:
		if st.Version != "" {
			return s.tr.TF("xt_state_found_version", map[string]any{"Version": st.Version}), true
		}
		return s.tr.T("xt_state_found"), true
	case extools.Old:
		return s.tr.TF("xt_state_old", map[string]any{"Version": st.Version, "Min": t.MinVersion}), false
	case extools.Broken:
		return s.tr.T("xt_state_broken"), false
	}
	return s.tr.T("xt_state_missing"), false
}

// xtProblem is the sentence of why a tool is broken, in the UI's language
// with the next step (audit 49, C49-P1). The tool's own text is not in it
// (xtProblemTip has it); "" when the check gave no reason.
func (s *state) xtProblem(t extools.Tool, st extools.State) string {
	d := map[string]any{"Detail": st.Detail, "Marker": t.Probe.Marker}
	switch st.Code {
	case extools.ProblemNotAbsolute:
		return s.tr.T("xt_problem_not_absolute")
	case extools.ProblemUnreadable:
		return s.tr.T("xt_problem_unreadable")
	case extools.ProblemNotFile:
		return s.tr.T("xt_problem_not_file")
	case extools.ProblemTooLarge:
		return s.tr.T("xt_problem_too_large")
	case extools.ProblemEmpty:
		return s.tr.T("xt_problem_empty")
	case extools.ProblemNotFolder:
		return s.tr.T("xt_problem_not_folder")
	case extools.ProblemNoMarker:
		return s.tr.TF("xt_problem_no_marker", d)
	case extools.ProblemNoKernal:
		return s.tr.T("xt_problem_no_kernal")
	case extools.ProblemNotRunnable:
		return s.tr.T("xt_problem_not_runnable")
	case extools.ProblemOutput:
		return s.tr.TF("xt_problem_output", d)
	case extools.ProblemExec:
		return s.tr.T("xt_problem_exec_failed")
	}
	return ""
}

// xtProblemTip is the tooltip of the Problem line: the raw text of the check
// (a Go error or the program's output), capped. "" when there is none.
func (s *state) xtProblemTip(st extools.State) string {
	if st.Status != extools.Broken || st.Detail == "" || st.Code == extools.ProblemOutput {
		return ""
	}
	return s.tr.TF("dbgerr_detail", map[string]any{"Detail": st.Detail})
}

// xtDetails are the lines under the list for the selected tool.
func (s *state) xtDetails(t extools.Tool) []string {
	lines := []string{s.tr.T("xt_purpose_" + t.ID)}
	lines = append(lines, s.tr.TF("xt_licence", map[string]any{"Licence": t.Licence}))
	if t.Probe.Kind != extools.ProbeROM {
		// Said in words: the settings key is not shown (ux-principles 2.5).
		lines = append(lines, s.tr.T("xt_key"))
	}
	st, ok := s.xt.states[t.ID]
	if ok && st.Path != "" {
		if st.Unsaved {
			lines = append(lines, s.tr.TF("xt_path_unsaved", map[string]any{"Path": st.Path}))
		} else {
			lines = append(lines, s.tr.TF("xt_path", map[string]any{"Path": st.Path}))
		}
	}
	if ok && st.Status == extools.Broken {
		if m := s.xtProblem(t, st); m != "" {
			lines = append(lines, m)
		}
	}
	if len(t.Needs) > 0 {
		var names []string
		for _, n := range t.Needs {
			if nt, ok := extools.ByID(n); ok {
				names = append(names, s.toolName(nt))
			}
		}
		lines = append(lines, s.tr.TF("xt_needs", map[string]any{"Names": strings.Join(names, ", ")}))
	}
	switch {
	case t.Access == extools.LocateOnly:
		if t.WhereKey != "" {
			// A whole paragraph of its own, never pasted into the short sentence.
			lines = append(lines, s.tr.T(t.WhereKey))
			break
		}
		where := s.tr.T("xt_where_own_copy")
		lines = append(lines, s.tr.TF("xt_locate_only", map[string]any{"Where": where}))
	case t.WhereKey != "":
		lines = append(lines, s.tr.T(t.WhereKey))
	case len(t.RecipesFor(s.xt.goos)) == 0 && t.Homepage != "":
		lines = append(lines, s.tr.T("xt_no_recipe"))
	}
	return lines
}

// xtMethodLabel names an install button.
func (s *state) xtMethodLabel(r extools.Recipe) string {
	switch r.Method {
	case extools.Brew:
		return s.tr.T("xt_btn_brew")
	case extools.Winget:
		return s.tr.T("xt_btn_winget")
	case extools.Download:
		return s.tr.TF("xt_btn_download", map[string]any{"Version": r.Version})
	}
	return s.tr.TF("xt_btn_copy", map[string]any{"Method": string(r.Method)})
}

// xtButtons are the actions for the selected tool.
func (s *state) xtButtons() []xtBtn {
	x := &s.xt
	t, ok := x.selected()
	if !ok {
		// Nothing is selected: only the button that acts on every tool stays.
		return []xtBtn{{s.tr.T("xt_btn_recheck"), s.xtRecheck}}
	}
	var out []xtBtn
	if x.busy {
		return []xtBtn{{s.tr.T("xt_btn_cancel"), func() {
			if x.cancel != nil {
				x.cancel()
			}
		}}}
	}
	for _, r := range t.RecipesFor(x.goos) {
		out = append(out, xtBtn{s.xtMethodLabel(r), func() { s.xtAskInstall(t, r) }})
	}
	if st, ok := x.states[t.ID]; ok && st.Unsaved && st.Path != "" {
		p := st.Path
		out = append(out, xtBtn{s.tr.T("xt_btn_use"), func() { s.xtSetPath(t, p) }})
	}
	if t.Probe.Kind != extools.ProbeROM {
		out = append(out, xtBtn{s.tr.T("xt_btn_locate"), func() { s.xtLocate(t) }})
	}
	if t.Homepage != "" {
		out = append(out, xtBtn{s.tr.T("xt_btn_homepage"), func() {
			if err := x.openURL(t.Homepage); err != nil {
				x.note = s.tr.TF("xt_failed", map[string]any{"Err": s.osErrText(err)})
			}
		}})
	}
	out = append(out, xtBtn{s.tr.T("xt_btn_recheck"), s.xtRecheck})
	return out
}

// xtConfirmText says exactly what an install will do: the command, or the
// address, the checksum and the folder, and the licence.
func (s *state) xtConfirmText(t extools.Tool, r extools.Recipe) string {
	var b strings.Builder
	var cmds []string
	for _, c := range r.Commands() {
		cmds = append(cmds, extools.Display(c))
	}
	data := map[string]any{"Name": s.toolName(t), "Licence": t.Licence, "Command": strings.Join(cmds, "\n"), "Key": string(t.Setting)}
	switch {
	case r.Method == extools.Download:
		dir, err := s.xt.toolsDir()
		if err != nil {
			dir = "?"
		}
		dest := filepath.Join(dir, r.Dir)
		data["URL"], data["Version"], data["SHA"], data["Dest"] = r.URL, r.Version, r.SHA256, dest
		data["Size"] = fmt.Sprintf("%.1f MB", float64(r.Size)/(1<<20))
		data["Binary"] = filepath.Join(dest, filepath.FromSlash(r.Binary))
		b.WriteString(s.tr.TF("xt_confirm_download", data))
		if extools.HasQuarantine {
			b.WriteString("\n\n" + s.tr.T("xt_confirm_quarantine"))
		}
	case r.Method.Runs():
		b.WriteString(s.tr.TF("xt_confirm_run", data))
	default:
		b.WriteString(s.tr.TF("xt_confirm_copy", data))
	}
	if r.NoteKey != "" {
		b.WriteString("\n\n" + s.tr.T(r.NoteKey))
	}
	return b.String()
}

// xtAskInstall shows what will happen and waits for the user.
func (s *state) xtAskInstall(t extools.Tool, r extools.Recipe) {
	title := s.tr.TF("xt_confirm_title", map[string]any{"Name": s.toolName(t)})
	msg := s.xtConfirmText(t, r)
	if !r.Method.Runs() {
		var cmds []string
		for _, c := range r.Commands() {
			cmds = append(cmds, extools.Display(c))
		}
		text := strings.Join(cmds, "\n")
		s.showModal(title, msg,
			modalBtn{label: s.tr.T("xt_btn_copy_command"), act: func() { s.xtCopy(text) }, def: true},
			modalBtn{label: s.tr.T("btn_close"), cancel: true})
		return
	}
	s.showModal(title, msg,
		modalBtn{label: s.tr.T("xt_btn_install"), act: func() { s.xtInstall(t, r) }, def: true},
		modalBtn{label: s.tr.T("btn_cancel"), cancel: true})
}

func (s *state) xtCopy(text string) {
	s.xt.note = s.tr.T("xt_copied")
	if s.gtx.Ops == nil {
		return
	}
	s.gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))})
}

// xtInstall runs a confirmed recipe in the background, with its output in
// the log pane.
func (s *state) xtInstall(t extools.Tool, r extools.Recipe) {
	x := s.xtInit()
	if x.busy {
		return
	}
	x.busy, x.note = true, s.tr.TF("xt_installing", map[string]any{"Name": s.toolName(t)})
	x.log.Reset()
	ctx, cancel := context.WithCancel(context.Background())
	x.cancel = cancel
	runner, get, toolsDir := x.runner, x.get, x.toolsDir
	go func() {
		defer cancel()
		var bin, dest string
		var err error
		func() {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("install failed: %v", p)
				}
			}()
			if r.Method == extools.Download {
				var dir string
				if dir, err = toolsDir(); err != nil {
					return
				}
				dest = filepath.Join(dir, r.Dir)
				bin, err = extools.Install(ctx, get, r, dir, &x.log)
				if err == nil {
					err = extools.MarkQuarantine(dest)
				}
				return
			}
			err = runner.Run(ctx, r, &x.log)
		}()
		s.xtPost(func() { s.xtInstalled(t, r, bin, dest, err) })
	}()
}

// xtErrText says an install error in the UI's language: PageZero's own
// errors get a sentence, a tool's or curl's text is quoted (first line).
func (s *state) xtErrText(err error) string {
	var ne *extools.NamedError
	if errors.As(err, &ne) {
		switch {
		case errors.Is(err, extools.ErrNoBinary):
			return s.tr.TF("xt_err_no_binary", map[string]any{"Name": ne.Name})
		case errors.Is(err, extools.ErrForeignFolder):
			return s.tr.TF("xt_err_foreign_folder", map[string]any{"Name": ne.Name})
		}
	}
	switch {
	case errors.Is(err, extools.ErrNotHTTPS):
		return s.tr.T("xt_err_not_https")
	case errors.Is(err, extools.ErrTooLarge):
		return s.tr.T("xt_err_too_large")
	case errors.Is(err, extools.ErrHashMismatch):
		return s.tr.T("xt_err_hash")
	case errors.Is(err, extools.ErrUnsafePath):
		return s.tr.T("xt_err_unsafe_path")
	case errors.Is(err, extools.ErrLink):
		return s.tr.T("xt_err_link")
	case errors.Is(err, extools.ErrNoCurl):
		return s.tr.T("xt_err_no_curl")
	}
	return firstLine(err)
}

// xtInstalled runs on the UI goroutine after an install.
func (s *state) xtInstalled(t extools.Tool, r extools.Recipe, bin, dest string, err error) {
	x := &s.xt
	x.busy, x.cancel = false, nil
	if err != nil {
		x.log.Printf("%v", err)
		x.note = s.tr.TF("xt_install_failed", map[string]any{"Err": s.xtErrText(err)})
		if errors.Is(err, context.Canceled) {
			x.note = s.tr.T("xt_install_cancelled")
			return
		}
		id := t.ID
		s.notify(notice{kind: toastError, key: "tools", text: x.note,
			acts: []toastAct{{label: s.tr.T("toast_show_log"), act: func() { s.openTools(id) }, primary: true}}})
		return
	}
	x.note = s.tr.TF("xt_installed", map[string]any{"Name": s.toolName(t)})
	s.notify(notice{kind: toastSuccess, key: "tools", text: x.note})
	if bin != "" {
		s.xtSetPath(t, bin)
		if extools.HasQuarantine && dest != "" && t.Kind == extools.KindProgram {
			s.xtAskQuarantine(dest)
		}
		return
	}
	// A package manager: look again; a tool outside PATH (a keg-only
	// formula, a winget portable package) is saved when found.
	check, goos := x.check, x.goos
	go func() {
		env := extools.Env{Settings: s.loadSettingsFile(), GOOS: goos}
		st := check(context.Background(), t, env)
		s.xtPost(func() {
			if st.Unsaved && st.Path != "" {
				s.xtSetPath(t, st.Path)
				return
			}
			s.xtRecheck()
		})
	}()
}

// xtAskQuarantine asks before removing macOS's downloaded-file mark from a
// tool PageZero installed itself. It is never removed without asking.
func (s *state) xtAskQuarantine(dest string) {
	s.showModal(s.tr.T("xt_quarantine_title"), s.tr.TF("xt_quarantine_message", map[string]any{"Dir": dest}),
		modalBtn{label: s.tr.T("xt_quarantine_remove"), act: func() {
			if err := extools.ClearQuarantine(dest); err != nil {
				s.xt.note = s.tr.TF("xt_failed", map[string]any{"Err": s.osErrText(err)})
			}
			s.xtRecheck()
		}},
		modalBtn{label: s.tr.T("xt_quarantine_keep"), cancel: true, def: true})
}

// xtHasPath reports whether the user's settings already name a file for t.
func (s *state) xtHasPath(t extools.Tool) bool {
	if s.cfg == nil {
		return false
	}
	_, key, ok := strings.Cut(string(t.Setting), ".")
	return ok && key != "" && s.userSettings().Images[key] != ""
}

// xtSetPath writes the tool's settings key and checks again; it says whether the path was saved.
func (s *state) xtSetPath(t extools.Tool, p string) bool {
	return s.xtSetPathThen(t, p, nil)
}

// xtSetPathThen is xtSetPath with a step to run once the write has ended; it
// gets the result. The file is written on a goroutine, so the check that
// follows (and then) waits for it. The return value says only that a write
// was started.
func (s *state) xtSetPathThen(t extools.Tool, p string, then func(ok bool)) bool {
	x := &s.xt
	if s.cfg == nil {
		x.note = s.tr.T("xt_no_settings")
		return false
	}
	path, key := s.cfg.SettingsPath(), string(t.Setting)
	x.note = s.tr.TF("xt_saved", map[string]any{"Key": key, "Path": p})
	s.saveSetting(nil, func() error { return settings.SetPath(path, key, p) }, nil, func(err error) {
		if err != nil {
			x.note = s.tr.TF("xt_failed", map[string]any{"Err": s.osErrText(err)})
		} else {
			s.reloadTrust()
			s.xtRecheck()
		}
		if then != nil {
			then(err == nil)
		}
	})
	return true
}

// xtLocate lets the user pick the file or folder and saves it.
func (s *state) xtLocate(t extools.Tool) {
	run := s.dlg.chooseFile
	if t.Kind == extools.KindFolder {
		run = s.dlg.chooseFolder
	}
	s.ask1(run, func(p string) {
		// A chosen folder is refused, except a macOS .app bundle, which
		// stands for the program inside it (audit 49, C49-P2).
		if t.Kind != extools.KindFolder {
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				exe, ok := xtAppExecutable(t, p)
				if !ok {
					s.xt.note = s.xtPathNote("xt_path_not_file", map[string]any{"Path": p})
					return
				}
				p = exe
			}
		}
		s.xtSetPath(t, p)
	})
}

// layoutTools draws the window over everything.
func (s *state) layoutTools(gtx layout.Context) {
	x := &s.xt
	if !x.open {
		return
	}
	win := gtx.Constraints.Max
	fill(gtx, image.Rectangle{Max: win}, tok().Scrim)
	_ = area(gtx, &x.scrim, image.Rectangle{Max: win}, pointer.Press, pointer.CursorDefault)
	win.Y -= s.toastReserve(gtx) // the box leaves the toasts their room
	if x.focus {
		x.focus = false
		gtx.Execute(key.FocusCmd{Tag: &x.tag})
	}
	if x.focusFilter {
		x.focusFilter = false
		gtx.Execute(key.FocusCmd{Tag: &x.filter})
	}
	if x.focusPath {
		x.focusPath = false
		gtx.Execute(key.FocusCmd{Tag: &x.pathEd})
	}
	var fs []event.Filter
	for _, n := range []key.Name{key.NameEscape, key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown} {
		fs = append(fs, key.Filter{Focus: &x.tag, Name: n}, key.Filter{Focus: &x.filter, Name: n})
	}
	fs = append(fs, key.FocusFilter{Target: &x.tag},
		key.Filter{Focus: &x.pathEd, Name: key.NameEscape},
		key.Filter{Focus: &x.pathEd, Name: key.NameReturn},
		key.Filter{Focus: &x.pathEd, Name: key.NameEnter})
	fs = append(fs, x.ring.filters(&x.tag, &x.filter, &x.pathEd)...)
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		ke, ok := ev.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		if x.ring.handle(gtx, ke) {
			continue
		}
		inPath := gtx.Focused(&x.pathEd)
		switch ke.Name {
		case key.NameEscape:
			if inPath {
				x.focusFilter = true // Escape in the path box goes back to the list
				continue
			}
			s.closeTools()
			return
		case key.NameReturn, key.NameEnter:
			if inPath {
				if tl, ok := x.selected(); ok {
					s.xtUsePath(tl, x.pathEd.Text())
				}
			}
		case key.NameUpArrow:
			x.move(-1)
		case key.NameDownArrow:
			x.move(1)
		case key.NamePageUp:
			x.move(-x.visible())
		case key.NamePageDown:
			x.move(x.visible())
		}
	}
	// The filter box: a changed text rebuilds the list.
	if txt := x.filter.Text(); txt != x.filterSeen {
		x.filterSeen = txt
		x.rebuildRows(requiredTools(s.ws.Project))
	}

	titleSp, bodySp := unit.Sp(14), unit.Sp(13)
	pad, gap := gtx.Dp(16), gtx.Dp(8)
	rowH, btnH, lineH := gtx.Dp(22), gtx.Dp(26), s.textH(gtx, bodySp)+gtx.Dp(2)
	boxW := min(gtx.Dp(760), win.X-2*gtx.Dp(20))
	innerW := boxW - 2*pad
	t, haveSel := x.selected()
	// The detail lines wrap by measured width (up to eight lines each: the
	// MEGA65 ROM note is long), so the text that says where to get a tool is
	// never cut.
	var details []string
	if haveSel {
		for _, l := range s.xtDetails(t) {
			details = append(details, s.wrapW(gtx, l, bodySp, innerW, 8)...)
		}
	}
	btns := s.xtButtons()

	// The buttons, wrapped into rows.
	type placed struct {
		r image.Rectangle
		b xtBtn
	}
	var bp []placed
	bx, brow := 0, 0
	for _, b := range btns {
		w := s.textW(gtx, b.label, bodySp) + 2*gtx.Dp(12)
		if bx > 0 && bx+w > innerW {
			bx, brow = 0, brow+1
		}
		bp = append(bp, placed{image.Rect(bx, brow*(btnH+gap), bx+w, brow*(btnH+gap)+btnH), b})
		bx += w + gap
	}
	logLines, _ := x.log.Lines()
	logShown := 8
	if len(logLines) == 0 {
		logShown = 0
	}
	logOf := func(n int) int {
		if n == 0 {
			return 0
		}
		return n*lineH + gap
	}
	// The path box shows for a tool that can be located.
	pathRow := 0
	if haveSel && t.Probe.Kind != extools.ProbeROM {
		pathRow = btnH + gap
	}
	// The box has three parts: the title, a body (filter, list, details, path
	// box) and the foot (buttons, note, log). It stays inside the window and
	// above the toasts: the log shortens first, then the list, and last the
	// body scrolls, so the buttons are always on screen. A window too low for
	// even that keeps the window, and the toast may cover the box edge.
	headH := pad + s.textH(gtx, titleSp) + gap
	bodyFixed := btnH + gap + gap + len(details)*lineH + gap + pathRow // all but the list rows
	footH := (brow+1)*(btnH+gap) + lineH + gap + pad
	avail := win.Y - gtx.Dp(24)
	if avail < headH+2*rowH+footH {
		avail = gtx.Constraints.Max.Y - gtx.Dp(24)
	}
	// Three rows at least when there is room (one with a toast on screen).
	minRows := 3
	if s.toastReserve(gtx) > 0 {
		minRows = 1
	}
	room := min(max((avail-headH-bodyFixed-footH-logOf(logShown))/max(rowH, 1), minRows), xtVisible)
	for headH+bodyFixed+room*rowH+footH+logOf(logShown) > avail && logShown > 2 {
		logShown--
	}
	for headH+bodyFixed+room*rowH+footH+logOf(logShown) > avail && room > 1 {
		room--
	}
	x.room = room
	rows := min(max(len(x.rows), 1), x.room)
	x.scrollToSel()
	listH := min(max(len(x.rows), 1), room) * rowH
	bodyH := bodyFixed + listH
	viewH := bodyH
	if over := headH + bodyH + footH + logOf(logShown) - avail; over > 0 {
		viewH = max(bodyH-over, min(2*rowH, bodyH))
	}
	boxH := headH + viewH + footH + logOf(logShown)
	x.bodyTop = min(max(x.bodyTop, 0), bodyH-viewH)
	top := max((win.Y-boxH)/6, 0)
	top = max(min(top, gtx.Constraints.Max.Y-boxH), 0)
	box := image.Rect((win.X-boxW)/2, top, (win.X+boxW)/2, top+boxH)
	_ = areaS(gtx, &x.tag, box, pointer.Press, pointer.CursorDefault, s.dlgSem(s.tr.T("xt_title")))
	kit.Card(gtx.Ops, gtx, box) // rounded, like every floating card
	s.toasts.dlg = s.toasts.dlg.Union(box)
	x0, y := box.Min.X+pad, box.Min.Y+pad
	s.drawDialogTitle(gtx, image.Pt(x0, y), s.tr.T("xt_title"), innerW)
	// The scan note sits at the right end, after a short wait, so the
	// title does not move and a quick scan shows nothing.
	if x.pending > 0 {
		if wait := xtCheckingDelay - gtx.Now.Sub(x.scanSince); wait > 0 {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
		} else {
			note := s.tr.T("xt_checking")
			s.drawText(gtx, image.Pt(x0+innerW-s.textW(gtx, note, shellTextSp), y+s.textH(gtx, titleSp)-s.textH(gtx, shellTextSp)), note, shellTextSp, tok().TextSecondary, 0)
		}
	} else if n := len(x.tools); n > 0 && len(x.states) >= n {
		// The scan is done: how many tools are ready, at the same place.
		ready := 0
		for _, t := range x.tools {
			if st, ok := x.states[t.ID]; ok && st.Status == extools.Found {
				ready++
			}
		}
		note := s.tr.TF("xt_summary", map[string]any{"Ready": ready, "Total": n})
		s.drawText(gtx, image.Pt(x0+innerW-s.textW(gtx, note, shellTextSp), y+s.textH(gtx, titleSp)-s.textH(gtx, shellTextSp)), note, shellTextSp, tok().TextSecondary, 0)
	}
	y += s.textH(gtx, titleSp) + gap

	// The body scrolls when the window is too low for all of it.
	vp := image.Rect(box.Min.X, y, box.Max.X, y+viewH)
	x.bodyVP, x.bodyFull = vp, bodyH
	{
		// A field that takes the keyboard scrolls into view once.
		focus, fy0, fy1 := 0, 0, 0
		switch {
		case gtx.Focused(&x.filter):
			focus, fy0, fy1 = 1, 0, btnH
		case gtx.Focused(&x.pathEd) && pathRow > 0:
			fy := bodyH - pathRow
			focus, fy0, fy1 = 2, fy, fy+btnH
		case pathRow > 0 && x.ring.cur == 2 && gtx.Focused(&x.ring.park):
			// "Use this path" shares the row of the path box (ring stop 2).
			fy := bodyH - pathRow
			focus, fy0, fy1 = 3, fy, fy+btnH
		}
		if focus != x.bodyFocus {
			x.bodyFocus = focus
			if focus != 0 {
				if fy1 > x.bodyTop+viewH {
					x.bodyTop = fy1 - viewH
				}
				x.bodyTop = min(max(min(x.bodyTop, fy0), 0), bodyH-viewH)
			}
		}
	}
	for _, pe := range area(gtx, &x.bodyAr, vp, pointer.Scroll, pointer.CursorDefault) {
		if pe.Kind == pointer.Scroll {
			x.bodyTop = min(max(x.bodyTop+int(sign(pe.Scroll.Y))*rowH, 0), bodyH-viewH)
		}
	}
	bodyClip := clip.Rect(vp).Push(gtx.Ops)
	y -= x.bodyTop

	// The filter box.
	x.ring.field(gtx, &x.filter)
	s.barInput(gtx, &x.filter, image.Rect(x0, y, x0+innerW, y+btnH), s.tr.T("xt_filter_hint"), false)
	y += btnH + gap

	// The list.
	listR := image.Rect(box.Min.X+gtx.Dp(2), y, box.Max.X-gtx.Dp(2), y+rows*rowH)
	for _, pe := range areaS(gtx, &x.list, listR, pointer.Press|pointer.Scroll, pointer.CursorPointer, sem{label: s.tr.T("xt_title")}) {
		switch pe.Kind {
		case pointer.Scroll:
			step := int(pe.Scroll.Y) / max(rowH, 1)
			if step == 0 && pe.Scroll.Y != 0 {
				step = int(sign(pe.Scroll.Y))
			}
			x.top = min(max(x.top+step, 0), max(len(x.rows)-x.visible(), 0))
		case pointer.Press:
			if n := x.top + int(pe.Position.Y)/rowH; n >= 0 && n < len(x.rows) && x.rows[n].tool >= 0 {
				x.sel = x.rows[n].tool
				x.note = ""
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	if len(x.rows) == 0 {
		s.drawText(gtx, image.Pt(x0, y+s.vcenter(gtx, bodySp, rowH)), s.tr.T("xt_no_match"), bodySp, tok().TextSecondary, innerW)
	}
	nameW := innerW * 45 / 100
	for n := 0; n < rows; n++ {
		ri := x.top + n
		if ri >= len(x.rows) {
			break
		}
		row := x.rows[ri]
		ty := y + s.vcenter(gtx, bodySp, rowH)
		if row.tool < 0 {
			head := s.tr.T("xt_group_other")
			if row.head == "xt_group_required" {
				head = s.tr.T("xt_group_required")
			}
			s.drawText(gtx, image.Pt(x0, ty), head, bodySp, tok().Accent, innerW)
			fill(gtx, image.Rect(x0, y+rowH-1, x0+innerW, y+rowH), tok().Border)
			y += rowH
			continue
		}
		i := row.tool
		tl := x.tools[i]
		rr := image.Rect(listR.Min.X, y, listR.Max.X, y+rowH)
		if i == x.sel {
			fill(gtx, rr, tok().Selection)
		}
		s.drawText(gtx, image.Pt(x0, ty), s.toolName(tl), bodySp, tok().Text, nameW)
		txt, good := s.xtStateText(tl)
		col := tok().TextSecondary
		if good {
			col = tok().Accent
		} else if st, ok := x.states[tl.ID]; ok && (st.Status == extools.Broken || st.Status == extools.Old) {
			col = tok().Error
		}
		if i == x.sel {
			col = tok().OnSelection(col) // the selected row is filled with Selection
		}
		s.drawText(gtx, image.Pt(x0+nameW+gap, ty), txt, bodySp, col, innerW-nameW-gap)
		y += rowH
	}
	y += gap
	detTop := y
	for _, l := range details {
		s.drawText(gtx, image.Pt(x0, y), l, bodySp, tok().Text, innerW+gtx.Dp(2))
		y += lineH
	}
	if haveSel {
		if tip := s.xtProblemTip(x.states[t.ID]); tip != "" && y > detTop {
			s.xtProblemHover(gtx, image.Rect(x0, detTop, x0+innerW, y), tip)
		}
	}
	y += gap
	if pathRow > 0 {
		s.layoutToolPath(gtx, t, image.Rect(x0, y, x0+innerW, y+btnH), bodySp)
		y += pathRow
	}
	bodyClip.Pop()
	if viewH < bodyH {
		s.xtBodyBar(gtx, vp, bodyH)
	}
	y = vp.Max.Y
	x.footBtns = x.footBtns[:0]
	for i, p := range bp {
		if i >= len(x.btnHits) {
			x.btnHits = append(x.btnHits, new(hit))
		}
		r := p.r.Add(image.Pt(x0, y))
		x.footBtns = append(x.footBtns, r)
		s.ringDialogBtn(gtx, &x.ring, x.btnHits[i], r, p.b.label, bodySp, i == 0 && len(bp) > 1 && !x.busy, p.b.act)
	}
	y += (brow + 1) * (btnH + gap)
	if x.note != "" {
		s.drawText(gtx, image.Pt(x0, y), x.note, bodySp, tok().TextSecondary, innerW)
	}
	y += lineH + gap
	x.ring.end(gtx)
	if logShown > 0 {
		lr := image.Rect(x0, y, box.Max.X-pad, y+logShown*lineH)
		fill(gtx, lr, tok().Base)
		semOnly(gtx, lr, sem{label: s.tr.T("xt_log"), desc: strings.Join(logLines[max(len(logLines)-logShown, 0):], "\n")})
		ly := y
		for _, l := range logLines[max(len(logLines)-logShown, 0):] {
			s.drawText(gtx, image.Pt(lr.Min.X+gtx.Dp(4), ly), l, bodySp, tok().TextSecondary, lr.Dx()-gtx.Dp(8))
			ly += lineH
		}
	}
}

// xtBodyBar draws a thin scroll bar at the right edge of the scrolled body,
// so the box does not look cut off.
func (s *state) xtBodyBar(gtx layout.Context, vp image.Rectangle, bodyH int) {
	x := &s.xt
	x.bodyBar.trackC = tok().Border
	if f, ok := x.bodyBar.draw(gtx, vp, vp.Max.X-gtx.Dp(6), bodyH, vp.Dy(), x.bodyTop, 1); ok {
		x.bodyTop = f
	}
}

// ---- the "not found" link of the status bar ----

// xtMissingLink draws "Install or locate…" at the right end of the status
// message when the last message said a tool is missing. It returns the width
// it took.
func (s *state) xtMissingLink(gtx layout.Context, size image.Point) int {
	x := &s.xt
	if x.missing == "" || s.status == "" || s.status != x.missText {
		return 0
	}
	label := s.tr.T("xt_missing_link")
	w := s.textW(gtx, label, shellTextSp) + gtx.Dp(16)
	r := image.Rect(size.X-w, 0, size.X, size.Y)
	id := x.missing
	s.dialogBtn(gtx, &x.missHit, r, label, shellTextSp, true, func() { s.openTools(id) })
	return w
}

// layoutToolPath draws the path box of the selected tool: a typed path is
// checked and saved with Enter or the Use button, besides Locate.
func (s *state) layoutToolPath(gtx layout.Context, t extools.Tool, r image.Rectangle, bodySp unit.Sp) {
	x := &s.xt
	if x.pathFor != t.ID {
		x.pathFor = t.ID
		x.pathEd.SetText(x.statePath(t))
	}
	label := s.tr.T("xt_btn_use_path")
	bw := s.textW(gtx, label, bodySp) + 2*gtx.Dp(12)
	in := image.Rect(r.Min.X, r.Min.Y, r.Max.X-bw-gtx.Dp(8), r.Max.Y)
	x.ring.field(gtx, &x.pathEd)
	s.barInput(gtx, &x.pathEd, in, s.tr.T("xt_path_hint"), false)
	s.ringDialogBtn(gtx, &x.ring, &x.pathUse, image.Rect(r.Max.X-bw, r.Min.Y, r.Max.X, r.Max.Y), label, bodySp, false, func() { s.xtUsePath(t, x.pathEd.Text()) })
}

// statePath is the path last found or saved for t, "" when none.
func (x *xtUI) statePath(t extools.Tool) string {
	if st, ok := x.states[t.ID]; ok {
		return st.Path
	}
	return ""
}

// xtUsePath checks a typed path and saves it as the tool's setting.
func (s *state) xtUsePath(t extools.Tool, raw string) {
	// The check (a PATH search and a stat) runs off the UI thread.
	s.bg(func() func() {
		p, key, data := xtCheckPath(t, raw)
		return func() {
			if key != "" {
				s.xt.note = s.xtPathNote(key, data)
				return
			}
			s.xtSetPath(t, p)
			s.xt.pathFor = "" // shows what the check finds
		}
	})
}

// xtUsable says a check found the tool and it can be used as it is.
func xtUsable(st extools.State) bool {
	return (st.Status == extools.Found || st.Status == extools.Old) && !st.Unsaved
}

// xtRunFailed notes that the last build or run failed for want of the tool
// the status names: it starts again when a check finds that tool.
func (s *state) xtRunFailed() {
	x := &s.xt
	if x.missing == "" {
		return
	}
	x.retry = xtRetry{on: true, tool: x.missing, kind: s.lastJob}
}

// xtResume starts the waiting job again when the check of its tool found it.
// The Tools window closes so the job's output shows.
func (s *state) xtResume(id string, st extools.State) {
	x := &s.xt
	if !x.retry.on || x.retry.tool != id || !xtUsable(st) {
		return
	}
	kind := x.retry.kind
	x.retry.on = false
	if x.open {
		x.open = false
		s.refocus()
	}
	s.startJob(kind)
}

// xtPathNote is the translated reason xtCheckPath gave (literal IDs, so the
// message checks see them used).
func (s *state) xtPathNote(key string, data map[string]any) string {
	switch key {
	case "xt_path_empty":
		return s.tr.TF("xt_path_empty", data)
	case "xt_path_invalid":
		return s.tr.TF("xt_path_invalid", data)
	case "xt_path_relative":
		return s.tr.TF("xt_path_relative", data)
	case "xt_path_missing":
		return s.tr.TF("xt_path_missing", data)
	case "xt_path_not_file":
		return s.tr.TF("xt_path_not_file", data)
	case "xt_path_not_dir":
		return s.tr.TF("xt_path_not_dir", data)
	case "xt_path_not_jar":
		return s.tr.TF("xt_path_not_jar", data)
	case "xt_path_vars":
		return s.tr.TF("xt_path_vars", data)
	case "xt_path_not_exec":
		return s.tr.TF("xt_path_not_exec", data)
	}
	return key
}

// xtProblemHover shows tip over r (the detail lines) after the pointer has
// rested there, and names it for a screen reader.
func (s *state) xtProblemHover(gtx layout.Context, r image.Rectangle, tip string) {
	x := &s.xt
	for _, pe := range areaS(gtx, &x.probHit, r, pointer.Enter|pointer.Leave, pointer.CursorDefault, sem{label: tip}) {
		switch pe.Kind {
		case pointer.Enter:
			x.probHover, x.probAt = true, gtx.Now
		case pointer.Leave:
			x.probHover = false
		}
	}
	if !x.probHover {
		return
	}
	if wait := tipDelay - gtx.Now.Sub(x.probAt); wait > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
		return
	}
	s.tooltip(gtx, r, tip, "", false)
}
