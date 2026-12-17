package ui

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/op"

	"pagezero/internal/editor/view"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/macro"
	"pagezero/internal/problems"
	"pagezero/internal/search"
	"pagezero/internal/toolchain"
	"pagezero/internal/ui/icons"
)

// Keyboard macros outside the Vim mode (package macro has the steps and the
// file). The editors report the keys, the text, the pastes and the snippets
// they handle (view.Editor.MacroRec); the command dispatcher reports the
// editor commands of the menus (ide.Dispatcher.Observe). Playing sends the
// steps back to the editor of the focused tab, a slice of a frame at a time,
// so a long run shows its progress and can be stopped. A macro only does what
// an editor does: no step runs a program or a script.

const (
	macroTool = "macros"
	// userMacroFile is the file name of the problems of macros.toml.
	userMacroFile = "user macros/" + macro.FileName
	// macroMaxRepeat caps "N times".
	macroMaxRepeat = 100000
	// macroSlice is how long a frame spends playing.
	macroSlice = 6 * time.Millisecond
)

type macroState struct {
	rec     bool
	steps   []macro.Step    // the macro being recorded
	noted   map[string]bool // skipped things already reported in this recording
	last    []macro.Step    // the last recorded or played macro
	lastRun string          // its saved name, "" when it is not a saved one
	saved   []macro.Macro
	probs   []problems.Problem
	play    *macroJob

	started bool
	loaded  bool
	loadCh  chan macroLoad
	errCh   chan error
	// backed is set once macros.toml was copied to macros.toml.bak because it
	// had mistakes that a save would drop.
	backed bool
	ioMu   *sync.Mutex
	ioVer  uint64 // the version of the newest write asked for
	ioDone *uint64
}

type macroLoad struct {
	ms     []macro.Macro
	issues []macro.Issue
}

// macroJob is a macro being played.
type macroJob struct {
	ed      *view.Editor
	steps   []macro.Step
	name    string
	times   int  // how many plays; 0 to the end of the file
	toEOF   bool // stop when a play changes nothing or leaves the cursors
	done    int
	started time.Time
}

// macroPath is the user's macros file, or "".
func (s *state) macroPath() string {
	if s.cfg == nil || s.cfg.Dir == "" {
		return ""
	}
	return filepath.Join(s.cfg.Dir, macro.FileName)
}

func (s *state) registerMacroCommands() {
	d := &s.disp
	d.On(ide.CmdEditMacroRecord, s.macroToggleRecord)
	d.On(ide.CmdEditMacroPlay, func() { s.macroStart(s.mac.last, s.mac.lastRun, 1, false) })
	d.On(ide.CmdEditMacroPlayN, s.macroAskTimes)
	d.On(ide.CmdEditMacroSave, s.macroAskName)
	d.On(ide.CmdEditMacroRun, s.macroRunList)
	d.On(ide.CmdEditMacroManage, s.macroManageList)
	d.Observe = s.macroObserve
}

// ---- what can run now ----

// macroEditor is the editor of the focused tab, or nil.
func (s *state) macroEditor() *view.Editor {
	if t := s.fgroup().cur(); t != nil && t.od != nil {
		return t.ed
	}
	return nil
}

// macroReason says why a macro command cannot run now, or "" when it can.
// Every text is named by a literal so the translation checks see it used.
func (s *state) macroReason(c ide.Command) string {
	m := &s.mac
	ed := s.macroEditor()
	if m.play != nil {
		return s.tr.T("why_macro_playing")
	}
	switch c {
	case ide.CmdEditMacroRecord:
		if m.rec {
			return ""
		}
	case ide.CmdEditMacroSave:
		switch {
		case m.rec:
			return s.tr.T("why_macro_recording")
		case len(m.last) == 0:
			return s.tr.T("why_macro_none")
		}
		return ""
	case ide.CmdEditMacroManage:
		if len(m.saved) == 0 {
			return s.tr.T("why_macro_nosaved")
		}
		return ""
	}
	switch {
	case ed == nil:
		return s.tr.T("why_macro_noeditor")
	case ed.Vim() != nil:
		return s.tr.T("why_macro_vim")
	}
	if c == ide.CmdEditMacroRecord {
		return ""
	}
	switch {
	case m.rec:
		return s.tr.T("why_macro_recording")
	case ed.Buf.ReadOnly():
		return s.tr.T("why_macro_readonly")
	case c == ide.CmdEditMacroRun && len(m.saved) == 0:
		return s.tr.T("why_macro_nosaved")
	case c != ide.CmdEditMacroRun && len(m.last) == 0:
		return s.tr.T("why_macro_none")
	}
	return ""
}

// ---- recording ----

func (s *state) macroToggleRecord() {
	m := &s.mac
	if m.rec {
		s.macroStopRecord()
		return
	}
	m.rec, m.steps, m.noted = true, nil, map[string]bool{}
	s.status = s.tr.T("macro_rec_started")
	s.focus = true
}

func (s *state) macroStopRecord() {
	m := &s.mac
	m.rec = false
	steps := m.steps
	m.steps, m.noted = nil, nil
	if len(steps) == 0 {
		s.status = s.tr.T("macro_rec_empty")
		return
	}
	m.last, m.lastRun = steps, ""
	s.status = s.tr.TF("macro_rec_done", map[string]any{"Steps": s.macroSteps(len(steps))})
}

// macroSteps is "3 steps" with the plural form of the language.
func (s *state) macroSteps(n int) string {
	d := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("macro_steps_one", d)
	case 1:
		return s.tr.TF("macro_steps_few", d)
	}
	return s.tr.TF("macro_steps_many", d)
}

// macroTimes is "3 times" with the plural form of the language.
func (s *state) macroTimes(n int) string {
	d := map[string]any{"N": n}
	switch plCount(n) {
	case 0:
		return s.tr.TF("macro_times_one", d)
	case 1:
		return s.tr.TF("macro_times_few", d)
	}
	return s.tr.TF("macro_times_many", d)
}

// macroRecord is the editors' hook: a step the editor handled.
func (s *state) macroRecord(st macro.Step) {
	m := &s.mac
	if !m.rec || m.play != nil {
		return
	}
	if st.Kind == macro.KindSkip {
		s.macroNote(st.Text)
		return
	}
	if n := len(m.steps); n > 0 && st.Kind == macro.KindText && m.steps[n-1].Kind == macro.KindText &&
		len(m.steps[n-1].Text)+len(st.Text) <= macro.MaxText {
		m.steps[n-1].Text += st.Text // typed characters are one step
		return
	}
	if len(m.steps) >= macro.MaxSteps {
		s.macroStopRecord()
		s.status = s.tr.TF("macro_rec_full", map[string]any{"Max": macro.MaxSteps})
		return
	}
	m.steps = append(m.steps, st)
}

// macroNote tells once per recording that something is not recorded.
func (s *state) macroNote(what string) {
	m := &s.mac
	if m.noted[what] {
		return
	}
	m.noted[what] = true
	var w string
	switch what {
	case "mouse":
		w = s.tr.T("macro_skip_mouse")
	case "undo":
		w = s.tr.T("macro_skip_undo")
	case "save":
		w = s.tr.T("macro_skip_save")
	case "completion":
		w = s.tr.T("macro_skip_completion")
	case "petscii":
		w = s.tr.T("macro_skip_petscii")
	case "long":
		w = s.tr.T("macro_skip_long")
	default:
		w = what // the title of a command
	}
	s.status = s.tr.TF("macro_skipped", map[string]any{"What": w})
}

// macroQuiet are the commands that are neither recorded nor reported: the
// macro commands, and what only opens the way to a recorded one.
func macroQuiet(c ide.Command) bool {
	switch c {
	case ide.CmdViewPalette, ide.CmdViewMenu, ide.CmdEditContextMenu,
		ide.CmdEditFind, ide.CmdEditReplace, ide.CmdEditFindCase, ide.CmdEditFindWord, ide.CmdEditFindRegex,
		ide.CmdEditFindInSelection, ide.CmdEditFindPreserveCase,
		ide.CmdEditPaste: // the pasted text is recorded when the editor gets it
		return true
	}
	return slices.Contains(ide.MacroCommands, c)
}

// macroObserve is the dispatcher's hook: a command is about to run.
func (s *state) macroObserve(c ide.Command) {
	m := &s.mac
	if !m.rec || m.play != nil || macroQuiet(c) {
		return
	}
	if !macro.Commands[string(c)] {
		s.macroNote(s.cmdTitle(c))
		return
	}
	st := macro.Step{Kind: macro.KindCmd, Cmd: string(c)}
	if macro.FindCommand(string(c)) {
		b := &s.fb
		if b.files || b.find.Text() == "" || len(b.find.Text()) > search.MaxPattern {
			return // the bar finds nothing in the file; the command only opens it
		}
		st.Text = b.find.Text()
		st.Opts = macro.Opts(b.opts.Case, b.opts.Word, b.opts.Regex)
	}
	s.macroRecord(st)
}

// ---- playing ----

// macroStart plays steps times times (0: to the end of the file) in the
// focused editor.
func (s *state) macroStart(steps []macro.Step, name string, times int, toEOF bool) {
	m := &s.mac
	ed := s.macroEditor()
	if ed == nil || len(steps) == 0 || m.play != nil || m.rec {
		return
	}
	m.last, m.lastRun = steps, name
	m.play = &macroJob{ed: ed, steps: steps, name: name, times: times, toEOF: toEOF, started: time.Now()}
	s.focus = true
	s.macroTick()
}

// macroCancel stops the macro that is playing.
func (s *state) macroCancel() {
	j := s.mac.play
	if j == nil {
		return
	}
	s.mac.play = nil
	s.status = s.tr.TF("macro_stopped", map[string]any{"Times": s.macroTimes(j.done)})
}

// macroTick plays for a slice of the frame. The layout calls it once a
// frame; it asks for the next frame while a macro is playing.
func (s *state) macroTick() {
	j := s.mac.play
	if j == nil || s.gtx.Ops == nil {
		return
	}
	if s.macroEditor() != j.ed || j.ed.Vim() != nil || j.ed.Buf.ReadOnly() {
		s.mac.play = nil
		s.status = s.tr.TF("macro_aborted", map[string]any{"Times": s.macroTimes(j.done)})
		return
	}
	deadline := time.Now().Add(macroSlice)
	for {
		if !s.macroOnce(j) {
			return // the run ended and said so
		}
		if j.times > 0 && j.done >= j.times {
			s.mac.play = nil
			s.status = s.tr.TF("macro_played", map[string]any{"Times": s.macroTimes(j.done)})
			return
		}
		if j.done >= macroMaxRepeat {
			s.mac.play = nil
			s.status = s.tr.TF("macro_stopped_cap", map[string]any{"Max": macroMaxRepeat})
			return
		}
		if time.Now().After(deadline) {
			break
		}
	}
	s.gtx.Execute(op.InvalidateCmd{})
}

// macroOnce plays the steps once, as one undo step. It reports false when
// the run is over (done or failed; the status says which).
func (s *state) macroOnce(j *macroJob) bool {
	ed := j.ed
	ver, carets := ed.Buf.Version(), ed.Carets()
	line0, _ := ed.Caret()
	mark := ed.MacroBegin()
	ok := true
	for _, st := range j.steps {
		if st.Kind == macro.KindCmd {
			if !s.macroCmdStep(st) {
				ok = false
				break
			}
			continue
		}
		ed.MacroStep(s.gtx, st)
	}
	ed.MacroEnd(mark)
	j.done++
	if !ok {
		s.mac.play = nil
		s.status = s.tr.TF("macro_step_failed", map[string]any{"Times": s.macroTimes(j.done - 1)})
		return false
	}
	changed := ed.Buf.Version() != ver
	moved := !slices.Equal(ed.Carets(), carets)
	line1, _ := ed.Caret()
	switch {
	case j.toEOF && (!changed || line1 <= line0):
		s.mac.play = nil
		s.status = s.tr.TF("macro_played_eof", map[string]any{"Times": s.macroTimes(j.done)})
		return false
	case !changed && !moved:
		// The same state again would give the same result: nothing more to do.
		s.mac.play = nil
		s.status = s.tr.TF("macro_played_same", map[string]any{"Times": s.macroTimes(j.done)})
		return false
	}
	return true
}

// macroCmdStep runs an editor command of a macro. It reports false when the
// command cannot run here.
func (s *state) macroCmdStep(st macro.Step) bool {
	c := ide.Command(st.Cmd)
	if !macro.Commands[st.Cmd] || !s.disp.Has(c) || !s.cmdEnabled(c) {
		return false
	}
	if macro.FindCommand(st.Cmd) && st.Text != "" && !s.macroFindPrepare(st) {
		return false
	}
	s.disp.Do(c)
	return true
}

// macroFindPrepare gives the find bar the text and the options a find step
// was recorded with, without moving the cursor.
func (s *state) macroFindPrepare(st macro.Step) bool {
	b := &s.fb
	b.init()
	if b.files {
		return false
	}
	cs, w, r := macro.ParseOpts(st.Opts)
	opts := search.Options{Case: cs, Word: w, Regex: r}
	m, err := search.Compile(st.Text, opts)
	if err != nil {
		return false
	}
	b.opts = opts
	b.find.SetText(st.Text)
	b.text, b.m, b.tpl, b.errMsg, b.note = st.Text, m, nil, "", ""
	if ed := s.findEditor(); ed != nil && b.open {
		ed.SetFind(m)
	}
	return true
}

// macroAskTimes asks how many times to play the last macro.
func (s *state) macroAskTimes() {
	last, name := s.mac.last, s.mac.lastRun
	btns := []askButton{{label: s.tr.T("macro_to_eof"), act: func() { s.macroStart(last, name, 0, true) }}}
	s.ask(s.tr.T("macro_ask_times"), "2", btns, func(text string) {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < 1 || n > macroMaxRepeat {
			s.status = s.tr.TF("macro_bad_count", map[string]any{"Max": macroMaxRepeat})
			return
		}
		s.macroStart(last, name, n, false)
	})
}

// ---- saved macros ----

// macroAskName asks for a name and keeps the last macro under it.
func (s *state) macroAskName() {
	steps := s.mac.last
	if len(steps) == 0 {
		return
	}
	s.ask(s.tr.T("macro_ask_name"), s.macroFreeName(), nil, func(text string) {
		name := strings.TrimSpace(text)
		switch {
		case name == "" || strings.ContainsAny(name, "\r\n"):
			s.status = s.tr.T("macro_bad_name")
			return
		case len(name) > macro.MaxName:
			s.status = s.tr.TF("macro_name_long", map[string]any{"Max": macro.MaxName})
			return
		}
		if i := macro.Find(s.mac.saved, name); i >= 0 {
			old := s.mac.saved[i].Name
			s.ask(s.tr.TF("macro_ask_replace", map[string]any{"Name": old}), "", []askButton{
				{label: s.tr.T("macro_replace"), act: func() { s.macroKeep(old, steps) }},
				{label: s.tr.T("btn_cancel"), act: func() {}},
			}, nil)
			return
		}
		s.macroKeep(name, steps)
	})
}

// macroFreeName is "Macro 1", "Macro 2" ... the first name not taken.
func (s *state) macroFreeName() string {
	for i := 1; ; i++ {
		n := s.tr.TF("macro_default_name", map[string]any{"N": i})
		if macro.Find(s.mac.saved, n) < 0 {
			return n
		}
	}
}

// macroKeep stores a macro under a name (replacing one of that name) and
// writes the file.
func (s *state) macroKeep(name string, steps []macro.Step) {
	m := &s.mac
	if len(m.saved) >= macro.MaxMacro && macro.Find(m.saved, name) < 0 {
		s.status = s.tr.TF("macro_too_many_saved", map[string]any{"Max": macro.MaxMacro})
		return
	}
	if s.macroPath() == "" {
		s.status = s.tr.T("macro_no_dir")
		return
	}
	cp := macro.Macro{Name: name, Steps: slices.Clone(steps)}
	if i := macro.Find(m.saved, name); i >= 0 {
		m.saved[i] = cp
	} else {
		m.saved = append(m.saved, cp)
	}
	m.lastRun = name
	s.macroPersist()
	s.status = s.tr.TF("macro_saved", map[string]any{"Name": name})
}

// macroRunList lists the saved macros; a row plays one.
func (s *state) macroRunList() {
	var items []palItem
	for _, sm := range s.mac.saved {
		items = append(items, palItem{
			title:   sm.Name + "  " + s.macroSteps(len(sm.Steps)),
			cat:     s.tr.T("macro_cat"),
			enabled: true,
			run:     func() { s.macroStart(sm.Steps, sm.Name, 1, false) },
		})
	}
	s.openRefs(s.tr.T("macro_run_hint"), items)
	s.pal.refEmpty = s.tr.T("macro_none_yet")
}

// macroManageList lists the saved macros; a row asks what to do with it.
func (s *state) macroManageList() {
	var items []palItem
	for _, sm := range s.mac.saved {
		items = append(items, palItem{
			title:   sm.Name + "  " + s.macroSteps(len(sm.Steps)),
			cat:     s.tr.T("macro_cat"),
			enabled: true,
			run:     func() { s.macroManageOne(sm.Name) },
		})
	}
	s.openRefs(s.tr.T("macro_manage_hint"), items)
	s.pal.refEmpty = s.tr.T("macro_none_yet")
}

func (s *state) macroManageOne(name string) {
	s.ask(s.tr.TF("macro_manage_ask", map[string]any{"Name": name}), "", []askButton{
		{label: s.tr.T("macro_rename"), act: func() { s.macroAskRename(name) }},
		{label: s.tr.T("macro_delete"), act: func() { s.macroAskDelete(name) }},
		{label: s.tr.T("btn_cancel"), act: func() {}},
	}, nil)
}

func (s *state) macroAskRename(name string) {
	s.ask(s.tr.TF("macro_rename_ask", map[string]any{"Name": name}), name, nil, func(text string) {
		nn := strings.TrimSpace(text)
		i := macro.Find(s.mac.saved, name)
		switch {
		case i < 0 || nn == "" || strings.ContainsAny(nn, "\r\n"):
			s.status = s.tr.T("macro_bad_name")
		case len(nn) > macro.MaxName:
			s.status = s.tr.TF("macro_name_long", map[string]any{"Max": macro.MaxName})
		case macro.Find(s.mac.saved, nn) >= 0 && !strings.EqualFold(nn, name):
			s.status = s.tr.TF("macro_name_taken", map[string]any{"Name": nn})
		default:
			s.mac.saved[i].Name = nn
			if s.mac.lastRun == name {
				s.mac.lastRun = nn
			}
			s.macroPersist()
			s.status = s.tr.TF("macro_renamed", map[string]any{"Name": nn})
		}
	})
}

func (s *state) macroAskDelete(name string) {
	s.ask(s.tr.TF("macro_delete_ask", map[string]any{"Name": name}), "", []askButton{
		{label: s.tr.T("macro_delete"), act: func() {
			if i := macro.Find(s.mac.saved, name); i >= 0 {
				s.mac.saved = slices.Delete(s.mac.saved, i, i+1)
				s.macroPersist()
				s.status = s.tr.TF("macro_deleted", map[string]any{"Name": name})
			}
		}},
		{label: s.tr.T("btn_cancel"), act: func() {}},
	}, nil)
}

// ---- the file ----

// macroPoll starts the first load once the settings folder is known and
// takes in a finished load or write.
func (s *state) macroPoll() {
	m := &s.mac
	if !m.started && s.cfg != nil && s.macroPath() != "" {
		m.started = true
		m.ioMu, m.ioDone = new(sync.Mutex), new(uint64)
		m.loadCh, m.errCh = make(chan macroLoad, 1), make(chan error, 8)
		s.macroLoad(m.loadCh)
	}
	if m.loadCh != nil {
		select {
		case r := <-m.loadCh:
			m.loadCh = nil
			s.macroLoaded(r)
		default:
		}
	}
	if m.errCh != nil {
		select {
		case err := <-m.errCh:
			s.status = s.tr.TF("macro_save_failed", map[string]any{"Err": s.osErrText(err)})
		default:
		}
	}
}

// macroLoad reads macros.toml on a goroutine.
func (s *state) macroLoad(ch chan macroLoad) {
	path := s.macroPath()
	wake := s.wake
	go func() {
		var r macroLoad
		defer func() {
			_ = recover() // a bug here must not take the IDE down
			ch <- r
			if wake != nil {
				wake()
			}
		}()
		f, err := os.Open(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				r.issues = []macro.Issue{{Line: 1, Key: "macro_read", Msg: "cannot read the file"}}
			}
			return
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, macro.MaxFile+1))
		if err != nil {
			r.issues = []macro.Issue{{Line: 1, Key: "macro_read", Msg: "cannot read the file"}}
			return
		}
		r.ms, r.issues = macro.Parse(data)
	}()
}

func (s *state) macroLoaded(r macroLoad) {
	m := &s.mac
	m.loaded = true
	m.saved = r.ms
	m.probs = m.probs[:0]
	for _, is := range r.issues {
		m.probs = append(m.probs, problems.Problem{File: userMacroFile, Line: is.Line, Col: 1, Severity: toolchain.Error,
			Key: is.Key, Arg: is.Arg, Message: is.Msg, Tool: macroTool})
	}
	s.lspRefreshDiags()
}

// macroSaved loads the macros again after macros.toml was saved in an editor.
func (s *state) macroSaved(od *openDoc) {
	p := s.macroPath()
	if od == nil || p == "" || od.doc.Path == "" || !sameFile(od.doc.Path, p) || s.mac.loadCh != nil {
		return
	}
	s.mac.loadCh = make(chan macroLoad, 1)
	s.macroLoad(s.mac.loadCh)
}

// macroPersist writes the saved macros on a goroutine. When the file had
// mistakes that the write would drop, the old file is first kept as
// macros.toml.bak.
func (s *state) macroPersist() {
	m := &s.mac
	path := s.macroPath()
	if path == "" || m.ioMu == nil {
		return
	}
	if !s.guardWriteBefore(path) {
		return // macros.toml is open with unsaved edits; the status line says so
	}
	backup := len(m.probs) > 0 && !m.backed
	if backup {
		m.backed = true
		s.status = s.tr.T("macro_backup")
	}
	snap := slices.Clone(m.saved)
	m.ioVer++
	ver, mu, done, errCh := m.ioVer, m.ioMu, m.ioDone, m.errCh
	s.bg(func() func() {
		mu.Lock()
		defer mu.Unlock()
		if ver < *done {
			return func() {} // a newer write already went through
		}
		*done = ver
		err := writeMacros(path, snap, backup)
		return func() {
			if err != nil {
				select {
				case errCh <- err:
				default:
				}
			}
			s.guardWriteAfter(path) // a clean tab of macros.toml takes the new text
		}
	})
}

// writeMacros writes the file atomically (a temporary file renamed over it).
func writeMacros(path string, ms []macro.Macro, backup bool) error {
	data, err := macro.Encode(ms)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if backup {
		if old, err := os.ReadFile(path); err == nil && len(old) <= 4*macro.MaxFile {
			_ = os.WriteFile(path+".bak", old, 0o644)
		}
	}
	tmp, err := fsutil.CreateTemp(filepath.Dir(path), ".macros-*.tmp", path)
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// macroProblemPath is the file of a problem of macros.toml.
func (s *state) macroProblemPath(p problems.Problem) (string, bool) {
	if p.Tool != macroTool || p.File != userMacroFile || s.macroPath() == "" {
		return "", false
	}
	return s.macroPath(), true
}

// macroMessage translates a problem of macros.toml. Each ID is written out
// so the locale check can see it is used.
func (s *state) macroMessage(d problems.Problem) (string, bool) {
	if d.Tool != macroTool {
		return "", false
	}
	data := map[string]any{"Value": d.Arg, "Arg1": "", "Arg2": "", "Arg3": ""}
	for i, a := range d.ArgList() {
		if i < 3 {
			data["Arg"+string(rune('1'+i))] = a
		}
	}
	switch d.Key {
	case "macro_toml":
		return s.tr.TF("macro_toml", data), true
	case "macro_too_big":
		return s.tr.TF("macro_too_big", data), true
	case "macro_too_many":
		return s.tr.TF("macro_too_many", data), true
	case "macro_read":
		return s.tr.TF("macro_read", data), true
	case "macro_bad_name":
		return s.tr.TF("macro_bad_name_file", data), true
	case "macro_dup_name":
		return s.tr.TF("macro_dup_name", data), true
	case "macro_no_steps":
		return s.tr.TF("macro_no_steps", data), true
	case "macro_many_steps":
		return s.tr.TF("macro_many_steps", data), true
	case "macro_step_kind":
		return s.tr.TF("macro_step_kind", data), true
	case "macro_step_key":
		return s.tr.TF("macro_step_key", data), true
	case "macro_step_cmd":
		return s.tr.TF("macro_step_cmd", data), true
	case "macro_step_empty":
		return s.tr.TF("macro_step_empty", data), true
	case "macro_step_long":
		return s.tr.TF("macro_step_long", data), true
	}
	return "", false
}

// ---- the status bar ----

// macroSeg is the status bar's part for a recording or a playing macro.
func (s *state) macroSeg() (sbSeg, bool) {
	m := &s.mac
	switch {
	case m.rec:
		return sbSeg{id: "macro", icon: icons.Circle, iconCol: tok().Error, text: s.tr.T("sb_macro_rec"), keep: 9,
			tip: s.tr.T("sb_macro_rec_tip"), keys: s.shortcut(ide.CmdEditMacroRecord),
			act: func() { s.disp.Do(ide.CmdEditMacroRecord) }}, true
	case m.play != nil:
		j := m.play
		txt := s.tr.TF("sb_macro_play", map[string]any{"Done": j.done, "Total": j.times})
		if j.times == 0 {
			txt = s.tr.TF("sb_macro_play_eof", map[string]any{"Done": j.done})
		}
		return sbSeg{id: "macro", icon: icons.LoaderCircle, iconCol: tok().TextSecondary, spin: true, text: txt, keep: 9,
			tip: s.tr.T("sb_macro_play_tip"), act: s.macroCancel}, true
	}
	return sbSeg{}, false
}
