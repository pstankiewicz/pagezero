package ui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget/material"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/view"
	"pagezero/internal/editor/vim"
	"pagezero/internal/format"
	"pagezero/internal/fsutil"
	"pagezero/internal/ide"
	"pagezero/internal/lang/basic"
	"pagezero/internal/localhist"
	"pagezero/internal/settings"
)

// The Vim mode of the window: the [editor] vim setting (and :set vim) turns
// it on in every editor; one vim.Shared holds the registers, marks, options
// and mappings of all of them. Nothing of it exists while the mode is off,
// so it costs no startup time.

// vimUI is the window's side of the Vim mode.
type vimUI struct {
	on bool
	sh *vim.Shared // made, and vim.toml read, the first time the mode is on
}

// vimShared returns the window's Vim state, reading vim.toml the first time.
func (s *state) vimShared() *vim.Shared {
	if s.vim.sh != nil {
		return s.vim.sh
	}
	sh := vim.NewShared()
	sh.Wake = s.wake // "!" filters run in the background; nil: inside the key
	ids := make([]string, 0, len(ide.AllCommands))
	for _, c := range ide.AllCommands {
		ids = append(ids, string(c))
	}
	for _, c := range ide.CommandAliases() { // old IDs keep working
		ids = append(ids, string(c))
	}
	sh.SetCommands(ids)
	s.vim.sh = sh
	if s.cfg != nil && s.cfg.Dir != "" {
		path := vim.FindConfig(vim.ConfigPaths(s.cfg.Dir))
		if path == "" {
			return sh
		}
		probs, err := sh.LoadConfig(path)
		switch {
		case err != nil:
			s.status = s.tr.TF("vim_config_error", map[string]any{"Err": s.osErrText(err)})
		case len(probs) > 0:
			s.status = s.tr.TF("vim_config_problems", map[string]any{"N": len(probs), "First": s.vimProblemText(probs[0])})
		}
	}
	return sh
}

// vimProblemText says where and what one problem of the configuration is.
func (s *state) vimProblemText(p vim.ConfigProblem) string {
	what := s.vimMsgText(p.Msg)
	if p.Vimrc {
		return s.tr.TF("vim_problem_vimrc", map[string]any{"Line": p.Line, "Msg": what})
	}
	return s.tr.TF("vim_problem_toml", map[string]any{"Key": p.Key, "Msg": what})
}

// applyVim turns the Vim mode of one view on or off to match the window.
func (s *state) applyVim(e *view.Editor) {
	switch {
	case s.vim.on && e.Vim() == nil:
		e.SetVim(s.vimShared())
	case !s.vim.on && e.Vim() != nil:
		e.SetVim(nil)
	}
}

// setVim turns the Vim mode on or off in every view; save writes the choice
// to the settings file.
func (s *state) setVim(on, save bool) {
	s.vim.on = on
	// Set first: reading vim.toml may replace it with its problems.
	if on {
		s.status = s.tr.T("vim_on")
	} else {
		s.status = s.tr.T("vim_off")
	}
	for _, od := range s.docs {
		s.applyVim(od.ed)
	}
	for _, g := range s.groups() {
		for _, t := range g.tabs {
			if t.ed != nil {
				s.applyVim(t.ed)
			}
		}
	}
	if on && save {
		s.vimNotice()
	}
	if !save || s.cfg == nil {
		return
	}
	path := s.cfg.SettingsPath()
	s.saveSetting(func(x *settings.Settings) { x.Editor.Vim = on }, func() error { return settings.SetEditorVim(path, on) },
		func() { s.setVim(!on, false) }, nil)
}

// vimNotice says once, the first time the Vim mode is turned on, which keys
// the IDE moved: Vim takes Ctrl+letter on Windows and Linux. A Mac keeps
// its Cmd keys.
func (s *state) vimNotice() {
	if s.sess == nil || s.sess.VimNoticeShown {
		return
	}
	s.sess.VimNoticeShown = true
	s.touch()
	text := s.tr.T("vim_notice")
	if runtime.GOOS == "darwin" {
		text = s.tr.T("vim_notice_mac")
	}
	s.notify(notice{kind: toastInfo, key: "vim-notice", text: text, sticky: true,
		acts: []toastAct{{label: s.tr.T("vim_notice_keys"), primary: true, act: func() { s.runCommand(ide.CmdHelpKeymap) }}}})
}

// vimForward gives the focused editor a Ctrl key that a shortcut of the
// window would take: in the Vim mode Ctrl-R, Ctrl-O, Ctrl-V ... are Vim's.
// Keys with Shift or Alt (Ctrl+Alt is AltGr on Windows), function keys,
// Ctrl+digit, Ctrl-S and Ctrl-Space stay the IDE's, and so do the macOS
// Command shortcuts, and the Ctrl keys of vim.toml ide_keys (in every mode,
// insert too) as far as the IDE binds them.
func (s *state) vimForward(gtx layout.Context, ke key.Event) bool {
	if ke.State != key.Press {
		return false
	}
	ed := s.vimEditor(gtx)
	if ed == nil {
		return false
	}
	m := ke.Modifiers
	if !m.Contain(key.ModCtrl) || m.Contain(key.ModShift) || m.Contain(key.ModAlt) || m.Contain(key.ModCommand) || m.Contain(key.ModSuper) {
		return false
	}
	if !vimCtrlKey(ke.Name) {
		return false
	}
	if s.vimPasses(ke.Name) {
		return false // vim.toml ide_keys: the IDE's command, not Vim's key
	}
	return ed.VimKey(gtx, ke)
}

// vimShiftOS is whether Ctrl+Shift+letter gives the IDE's Ctrl+letter
// commands back in the Vim mode: on Windows and Linux, where Vim takes
// Ctrl+letter. On macOS the IDE's shortcuts are on Cmd. Tests set it.
var vimShiftOS = runtime.GOOS != "darwin"

// vimShortcutMod is the shortcut key vimShift looks up; tests set it to play
// Windows and Linux on a Mac.
var vimShortcutMod = key.ModShortcut

// shortcut is the key text of a command for menus and messages: in the Vim
// mode it is the key that works there (ShortcutVim).
func (s *state) shortcut(c ide.Command) string {
	if s.vim.on {
		return s.keymap.ShortcutVim(c, func(n key.Name) bool { return s.vimPasses(n) })
	}
	return s.keymap.Shortcut(c)
}

// vimPasses reports whether vim.toml ide_keys hands Ctrl with the key to the
// IDE. Only on Windows and Linux, where Vim takes Ctrl+letter.
func (s *state) vimPasses(n key.Name) bool {
	return vimShiftOS && s.vim.sh.PassesToIDE(string(n))
}

// vimShiftFilters deliver Ctrl+Shift+letter to the window while the Vim
// mode has the keyboard (vimShift).
var vimShiftFilters = func() []event.Filter {
	fs := make([]event.Filter, 0, 26)
	for c := byte('A'); c <= 'Z'; c++ {
		fs = append(fs, key.Filter{Name: key.Name(string(c)), Required: key.ModCtrl | key.ModShift})
	}
	return fs
}()

// vimEditor returns the focused editor when it is in the Vim mode, else nil.
func (s *state) vimEditor(gtx layout.Context) *view.Editor {
	if !s.vim.on {
		return nil
	}
	t := s.fgroup().cur()
	if t == nil || t.ed == nil || t.od == nil || t.ed.Vim() == nil || !gtx.Focused(t.ed) {
		return nil
	}
	return t.ed
}

// vimShiftActive reports whether Ctrl+Shift+letter goes to vimShift.
func (s *state) vimShiftActive(gtx layout.Context) bool {
	return vimShiftOS && s.vimEditor(gtx) != nil
}

// vimShift runs the IDE command of Ctrl+Shift+letter in the Vim mode: the
// key's own binding, else the command Ctrl+letter has in the keymap (Vim
// took Ctrl+letter). keymap.toml decides as always: its bindings win and a
// key it frees stays free. A key with no command goes to Vim as
// Ctrl+letter, as before.
func (s *state) vimShift(gtx layout.Context, ke key.Event) bool {
	if ke.State != key.Press || ke.Modifiers != key.ModCtrl|key.ModShift || !s.vimShiftActive(gtx) {
		return false
	}
	if len(ke.Name) != 1 || ke.Name[0] < 'A' || ke.Name[0] > 'Z' {
		return false
	}
	if c, ok := s.keymap.VimShift(ke.Name, vimShortcutMod|key.ModShift); ok {
		s.disp.Do(c)
		return true
	}
	return s.vimEditor(gtx).VimKey(gtx, ke)
}

// vimAlt runs the IDE command of Alt+letter (Alt+Shift+letter when Alt+letter
// has a command of its own) in the Vim mode: the commands whose Ctrl+letter
// Vim takes and whose Ctrl+Shift+letter is another command (keymap VimAlt).
func (s *state) vimAlt(gtx layout.Context, ke key.Event) bool {
	if ke.State != key.Press || ke.Modifiers&^key.ModShift != key.ModAlt || !s.vimShiftActive(gtx) {
		return false
	}
	c, ok := s.keymap.VimAlt(ke.Name, ke.Modifiers)
	if ok {
		s.disp.Do(c)
	}
	return ok
}

// vimCtrlKey reports whether Ctrl with the key is one Vim uses: a letter or
// one of [ ] \ ^ _ @.
func vimCtrlKey(n key.Name) bool {
	if n == "S" || len(n) != 1 {
		return false
	}
	c := n[0]
	return c >= 'A' && c <= 'Z' || strings.IndexByte(`[]\^_@`, c) >= 0
}

// vimAfterEvents shows what the Vim mode of a view has to say: a message in
// the status bar, a listing (:reg, :marks, :ls) in the help panel.
func (s *state) vimAfterEvents(e *view.Editor) {
	m := e.Vim()
	if m == nil {
		return
	}
	msg, ok := m.TakeMsg()
	if !ok {
		return
	}
	text := s.vimMsgText(msg)
	if strings.Contains(text, "\n") {
		s.showHelp(s.tr.T("vim_listing_title"), text)
		return
	}
	s.status = text
}

// vimCommand carries out an ex command or a key of the IDE (":w", "gd" ...).
func (s *state) vimCommand(g *group, t *tab, c vim.Command) {
	od := t.od
	if c.Palette {
		cmd := ide.Canonical(ide.Command(c.Name))
		if !s.cmdEnabled(cmd) {
			s.status = s.tr.TF("vim_cmd_unavailable", map[string]any{"Name": c.Name})
			return
		}
		s.disp.Do(cmd)
		return
	}
	switch c.Name {
	case "write", "update":
		if c.Args != "" {
			s.vimWrite(od, c.Args, c.Bang)
			return
		}
		if c.Name == "write" || od.doc.Buf.Modified() || od.doc.Path == "" {
			s.forceReadOnly(od, c.Bang)
			s.saveDoc(od)
		}
	case "saveas":
		if c.Args == "" {
			s.saveAsDoc(od, nil)
			return
		}
		s.vimSaveAs(od, c.Args, c.Bang)
	case "wq", "xit":
		// The answer to a "File changed on disk" question runs this again.
		s.ext.reloaded = false
		s.extResume(func() {
			if s.ext.reloaded {
				// The answer was Reload: the write is abandoned and the tab
				// stays open on the disk text; the status says the reload.
				return
			}
			if c.Args == "" {
				s.forceReadOnly(od, c.Bang)
			}
			if c.Args != "" {
				if !s.vimWrite(od, c.Args, c.Bang) {
					return
				}
			} else if od.doc.Path == "" && (c.Name == "wq" || od.doc.Buf.Modified()) {
				// Save As, then quit (Cancel keeps the tab).
				s.saveAsDoc(od, func() { s.vimQuit(g, t, false) })
				return
			} else if od.doc.NotText != "" && !od.doc.Buf.Modified() {
				// Nothing to write: the file is not text and the tab is unchanged.
			} else if (c.Name == "wq" || od.doc.Buf.Modified()) && !s.saveDoc(od) {
				return
			}
			s.vimQuit(g, t, false)
		})
	case "quit", "bdelete":
		s.vimQuit(g, t, c.Bang)
	case "close":
		if s.groupCount() < 2 {
			s.status = s.tr.T("vim_last_window")
			return
		}
		s.closeGroup()
	case "qall":
		if c.Bang {
			s.vimDropAll()
			return
		}
		s.closeAllTabs()
	case "wall":
		s.saveAllCmd()
	case "wqall":
		var again func()
		again = func() {
			if s.saveAllThen(again) {
				s.closeAllTabs()
			}
		}
		again()
	case "edit":
		s.vimEdit(od, c)
	case "enew":
		s.newUntitled()
	case "split", "vsplit":
		if s.splitFocused(c.Name == "vsplit") && c.Args != "" {
			s.vimOpen(od, c.Args)
		}
	case "new", "vnew":
		if s.splitFocused(c.Name == "vnew") {
			s.newUntitled()
		}
	case "only":
		for s.groupCount() > 1 {
			for _, o := range s.groups() {
				if o != g {
					s.focusGroup(o)
					break
				}
			}
			s.closeGroup()
		}
		s.focusGroup(g)
	case "bnext", "bprevious":
		n := 1
		if v, err := strconv.Atoi(strings.TrimSpace(c.Args)); err == nil && v > 0 {
			n = v
		}
		if c.Name == "bprevious" {
			n = -n
		}
		s.stepTab(n)
	case "bfirst":
		s.activate(g, 0)
	case "blast":
		s.activate(g, len(g.tabs)-1)
	case "buffer":
		s.vimBuffer(g, c.Args)
	case "buffers":
		s.showHelp(s.tr.T("vim_listing_title"), s.vimBufferList(g))
	case "build":
		s.disp.Do(ide.CmdBuild)
	case "run":
		s.disp.Do(ide.CmdRun)
	case "debug":
		s.disp.Do(ide.CmdDebug)
	case "renumber":
		s.vimRenumber(t, c.Args)
	case "disassemble":
		s.vimDisassemble(c.Args)
	case "help":
		s.disp.Do(ide.CmdHelpSymbol)
	case "definition":
		s.disp.Do(ide.CmdGoDefinition)
	case "references":
		s.disp.Do(ide.CmdGoReferences)
	case "wincmd":
		s.vimWincmd(c.Args)
	case "vim":
		switch c.Args {
		case "novim":
			s.setVim(false, true)
		case "invvim", "vim!":
			s.setVim(!s.vim.on, true)
		default:
			s.setVim(true, true)
		}
	default:
		s.status = s.tr.TF("vim_cmd_unavailable", map[string]any{"Name": c.Name})
	}
}

// vimQuit closes the tab; bang drops it without asking about changes (Vim
// refuses ":q" on a changed buffer instead of asking: E37).
func (s *state) vimQuit(g *group, t *tab, bang bool) {
	i := indexOfTab(g, t)
	if i < 0 {
		return
	}
	if !bang && s.needsSave(t) {
		s.status = s.tr.T("vim_unsaved")
		return
	}
	if bang && t.od != nil && s.needsSave(t) {
		s.histKeepBuffer(t.od, localhist.ActionDiscard)
	}
	s.dropTab(g, i)
}

// vimDropAll is ":qa!": every tab closes and changes are lost.
func (s *state) vimDropAll() {
	s.keepDiscarded(s.unsavedDirty())
	for _, g := range s.groups() {
		// Counted: dropping the last tab adds an Untitled one, which must not
		// keep the loop alive.
		for n := len(g.tabs); n > 0 && len(g.tabs) > 0; n-- {
			s.dropTab(g, len(g.tabs)-1)
		}
	}
}

// vimPath turns a file name typed on the command line into a path: "~/" is
// the home folder, a relative name is in the project folder, else next to
// the document.
func (s *state) vimPath(od *openDoc, name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 4096 || strings.IndexByte(name, 0) >= 0 {
		return "", false
	}
	if name == "%" && od != nil && od.doc.Path != "" {
		return od.doc.Path, true
	}
	if strings.HasPrefix(name, "~/") || strings.HasPrefix(name, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		name = filepath.Join(home, name[2:])
	}
	if filepath.IsAbs(name) {
		return filepath.Clean(name), true
	}
	base := s.exp.rootPath()
	if base == "" && od != nil && od.doc.Path != "" {
		base = filepath.Dir(od.doc.Path)
	}
	if base == "" {
		var err error
		if base, err = os.Getwd(); err != nil {
			return "", false
		}
	}
	return filepath.Join(base, name), true
}

// vimOpen opens a file named on the command line.
func (s *state) vimOpen(od *openDoc, name string) bool {
	p, ok := s.vimPath(od, name)
	if !ok {
		s.status = s.tr.TF("vim_bad_name", map[string]any{"Name": clipText(name, 80)})
		return false
	}
	return s.openPath(p)
}

// vimEdit is ":e": a file, or with a line (a file mark) a place in it; ":e!"
// without a name reloads the file from disk.
func (s *state) vimEdit(od *openDoc, c vim.Command) {
	if c.Args == "" {
		switch {
		case c.Bang && od.doc.Path != "":
			s.vimReload(od)
		case c.Bang:
			s.status = s.tr.T("why_reload_none")
		}
		return
	}
	if !s.vimOpen(od, c.Args) {
		return
	}
	if c.Range && c.Line1 > 0 {
		if t := s.fgroup().cur(); t != nil && t.ed != nil && t.od != nil {
			line := min(c.Line1, t.od.doc.Buf.Lines()) - 1
			t.ed.SetCaret(t.od.doc.Buf.LineStart(line))
		}
	}
}

// vimReload replaces the text with the file on disk, as one undo step.
func (s *state) vimReload(od *openDoc) {
	now := statSig(od.doc.Path)
	data, err := readFileCapped(od.doc.Path)
	if err != nil {
		s.status = s.tr.TF("error_open", map[string]any{"Name": od.doc.Name(), "Err": s.osErrText(err)})
		return
	}
	dirty := od.doc.Buf.Modified()
	kept := s.histKeeps(od)
	if dirty {
		s.histKeepBuffer(od, localhist.ActionDiscard) // the edits this reload drops
	}
	if !s.reloadDoc(od, buffer.New(data), now, true) {
		return // the not-text notice is the status
	}
	name := map[string]any{"Name": s.extName(od)}
	if dirty {
		s.status = s.reloadedLostMsg(kept, name)
	} else {
		s.status = s.tr.TF("status_reloaded_disk", name)
	}
}

// maxVimReload bounds what ":e!" reads.
const maxVimReload = 64 << 20

func readFileCapped(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxVimReload {
		return nil, errors.New("file too large")
	}
	return fsutil.ReadRegular(path)
}

// vimWrite is ":w name": the text goes to another file and the document
// keeps its own (a document without a file takes the name, as in Vim). An
// existing file is only replaced with "!". It reports whether it wrote.
func (s *state) vimWrite(od *openDoc, name string, bang bool) bool {
	p, ok := s.vimPath(od, name)
	if !ok {
		s.status = s.tr.TF("vim_bad_name", map[string]any{"Name": clipText(name, 80)})
		return false
	}
	if od.doc.Path == "" {
		return s.vimSaveAs(od, name, bang)
	}
	if od.doc.NotText != "" {
		s.notTextNotice(od.doc) // a text copy would change the bytes
		return false
	}
	if sameFile(p, od.doc.Path) {
		s.forceReadOnly(od, bang)
		return s.saveDoc(od)
	}
	if _, err := os.Stat(p); err == nil && !bang {
		s.status = s.tr.TF("vim_file_exists", map[string]any{"Name": filepath.Base(p)})
		return false
	}
	var b bytes.Buffer
	if err := od.doc.Buf.Encode(&b); err == nil {
		err = s.guardedWriteFile(p, b.Bytes(), 0o644)
		if isWriteRefused(err) {
			return false // the status line says why
		}
		if err == nil {
			s.status = s.tr.TF("vim_written", map[string]any{"Name": filepath.Base(p)})
			s.expReloadFor(p)
			return true
		}
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(p), "Err": s.osErrText(err)})
	}
	return false
}

// forceReadOnly makes ":w!" skip the read-only question only. The other save
// questions stay on purpose: a link that leaves the project and an outside
// change to the file can lose data or touch a file the user did not mean, and
// the bang of Vim does not speak for them.
func (s *state) forceReadOnly(od *openDoc, bang bool) {
	if bang {
		od.roOK = true
	}
}

// vimSaveAs is ":saveas name".
func (s *state) vimSaveAs(od *openDoc, name string, bang bool) bool {
	p, ok := s.vimPath(od, name)
	if !ok {
		s.status = s.tr.TF("vim_bad_name", map[string]any{"Name": clipText(name, 80)})
		return false
	}
	if od.doc.NotText != "" {
		s.notTextNotice(od.doc)
		return false
	}
	if od.doc.Path != "" && sameFile(p, od.doc.Path) {
		// The tab's own file under another spelling or link: a plain save.
		s.forceReadOnly(od, bang)
		return s.saveDoc(od)
	}
	if _, err := os.Stat(p); err == nil && !bang {
		s.status = s.tr.TF("vim_file_exists", map[string]any{"Name": filepath.Base(p)})
		return false
	}
	if !s.guardSaveAsBefore(od, p) {
		return false
	}
	if err := od.doc.SaveAs(p); err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": filepath.Base(p), "Err": s.osErrText(err)})
		return false
	}
	s.guardSaveAsAfter(od, p)
	s.afterSaveAs(od)
	s.histTrack(od)
	s.extTrack(od)
	s.status = s.tr.T("status_saved")
	s.recordRecent(p, false)
	s.expReloadFor(p)
	return true
}

// vimBuffer is ":b N" (the N-th tab of the group) or ":b name" (the one tab
// whose title contains name).
func (s *state) vimBuffer(g *group, arg string) {
	arg = strings.TrimSpace(arg)
	if n, err := strconv.Atoi(arg); err == nil {
		if n < 1 || n > len(g.tabs) {
			s.status = s.tr.TF("vim_no_buffer", map[string]any{"Name": arg})
			return
		}
		s.activate(g, n-1)
		return
	}
	found := -1
	for i, t := range g.tabs {
		if arg != "" && strings.Contains(strings.ToLower(s.tabTitle(t)), strings.ToLower(arg)) {
			if found >= 0 {
				s.status = s.tr.TF("vim_many_buffers", map[string]any{"Name": clipText(arg, 80)})
				return
			}
			found = i
		}
	}
	if found < 0 {
		s.status = s.tr.TF("vim_no_buffer", map[string]any{"Name": clipText(arg, 80)})
		return
	}
	s.activate(g, found)
}

// vimBufferList is ":ls": the tabs of the group, as Vim lists buffers.
func (s *state) vimBufferList(g *group) string {
	var b strings.Builder
	for i, t := range g.tabs {
		flag := " "
		if i == g.active {
			flag = "%"
		}
		mod := " "
		if t.modified() {
			mod = "+"
		}
		fmt.Fprintf(&b, "%3d %s%s %s\n", i+1, flag, mod, s.tabTitle(t))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// vimRenumber is ":renumber [start [step]]" in BASIC.
func (s *state) vimRenumber(t *tab, args string) {
	if id := t.od.doc.Lang.ID; id != "basic" {
		s.status = s.tr.T("vim_renumber_basic")
		return
	}
	start, step := 10, 10
	f := strings.Fields(args)
	if len(f) > 2 {
		s.status = s.tr.TF("vim_bad_argument", map[string]any{"Arg": clipText(args, 80)})
		return
	}
	for i, a := range f {
		v, err := strconv.Atoi(a)
		if err != nil || v < 0 || v > 63999 {
			s.status = s.tr.TF("vim_bad_argument", map[string]any{"Arg": clipText(a, 80)})
			return
		}
		if i == 0 {
			start = v
		} else {
			step = v
		}
	}
	out, err := basic.Renumber(t.od.doc.Buf.Bytes(), start, step)
	if err != nil {
		s.status = s.tr.TF("vim_renumber_failed", map[string]any{"Err": s.osErrText(err)})
		return
	}
	t.ed.SetText(out)
	s.status = s.tr.T("vim_renumbered")
}

// vimDisassemble is ":dis addr": the memory view of the debug dock at an
// address or a label.
func (s *state) vimDisassemble(arg string) {
	if s.dbg == nil || s.ctl.Debug() == nil {
		s.status = s.tr.T("vim_no_session")
		return
	}
	v, err := ide.ParseAddr(s.debugInfo(), arg)
	if err != nil {
		s.status = s.tr.TF("dbg_err_value", map[string]any{"Text": clipText(strings.TrimSpace(arg), 80)})
		return
	}
	s.dbg.hidden = false
	s.dbg.memMoved = true
	s.gotoDisasm(v)
}

// vimWincmd is Ctrl-W and ":wincmd": moving between, making and closing the
// editor groups.
func (s *state) vimWincmd(w string) {
	all := s.groups()
	cur := 0
	for i, g := range all {
		if g == s.fgroup() {
			cur = i
		}
	}
	switch w {
	case "w", "j", "l", "<Down>", "<Right>":
		s.focusNth((cur + 1) % len(all))
	case "W", "p", "k", "h", "<Up>", "<Left>":
		s.focusNth((cur - 1 + len(all)) % len(all))
	case "t":
		s.focusNth(0)
	case "b":
		s.focusNth(len(all) - 1)
	case "s", "S":
		s.splitFocused(false)
	case "v":
		s.splitFocused(true)
	case "c", "q":
		if s.groupCount() < 2 {
			s.status = s.tr.T("vim_last_window")
			return
		}
		s.closeGroup()
	case "o":
		s.vimCommand(s.fgroup(), s.fgroup().cur(), vim.Command{Name: "only"})
	case "n":
		if s.splitFocused(false) {
			s.newUntitled()
		}
	}
}

// vimFormat is the "=" operator of assembler files: the lines aligned in
// the columns of Format Document.
func (s *state) vimFormat(od *openDoc) func([]byte) ([]byte, bool) {
	if od.doc.Lang.ID != "asm" {
		return nil
	}
	return func(src []byte) ([]byte, bool) {
		f := s.look.format
		o := format.AsmOptions{Mnemonic: f.AsmMnemonic, Operand: f.AsmOperand, Comment: f.AsmComment}
		o.Dialect = strings.ToLower(s.assemblerOf(od))
		if o.Dialect == "auto" {
			o.Dialect = ""
		}
		return format.Asm(src, o), true
	}
}

// vimHJKL reports whether h, j, k and l move in the graphics editors and
// the memory view: the Vim mode is on with its gfxhjkl option.
func (s *state) vimHJKL() bool {
	return s.vim.on && s.vim.sh != nil && s.vim.sh.Opt.GfxHJKL
}

// vimModeText is the mode as the status bar shows it.
func (s *state) vimModeText(m *vim.Machine) string {
	var mode string
	switch m.Mode() {
	case vim.Insert:
		if m.InsertNormal() {
			mode = s.tr.T("vim_mode_insert_normal")
		} else {
			mode = s.tr.T("vim_mode_insert")
		}
	case vim.Replace:
		mode = s.tr.T("vim_mode_replace")
	case vim.Visual:
		mode = s.tr.T("vim_mode_visual")
	case vim.VisualLine:
		mode = s.tr.T("vim_mode_visual_line")
	case vim.VisualBlock:
		mode = s.tr.T("vim_mode_visual_block")
	case vim.CmdLine:
		mode = s.tr.T("vim_mode_cmdline")
	case vim.OpPending:
		mode = s.tr.T("vim_mode_pending")
	default:
		mode = s.tr.T("vim_mode_normal")
	}
	if r := m.Recording(); r != 0 {
		mode += "  " + s.tr.TF("vim_recording", map[string]any{"Reg": string(rune(r))})
	}
	if sc := m.ShowCmd(); sc != "" {
		mode += "  " + clipText(sc, 20)
	}
	return mode
}

// vimStatusLeft draws the command line being typed with its caret, or
// reports false when there is none.
func (s *state) vimStatusLeft(gtx layout.Context, m *vim.Machine) (layout.Dimensions, bool) {
	kind, text, caret, ok := m.CmdLine()
	if !ok {
		return layout.Dimensions{}, false
	}
	line := string(kind) + text
	// The caret in bytes of line: the kind is one byte.
	at := 1
	for i := 0; i < caret && at < len(line); i++ {
		_, n := utf8.DecodeRuneInString(line[at:])
		at += n
	}
	lb := material.Label(s.th, shellTextSp, line)
	lb.MaxLines = 1
	dims := lb.Layout(gtx)
	x := min(s.textW(gtx, line[:at], shellTextSp), max(gtx.Constraints.Max.X-1, 0))
	h := max(dims.Size.Y, gtx.Dp(14))
	fill(gtx, image.Rect(x, 0, x+max(gtx.Dp(1), 1), h), tok().Text)
	return dims, true
}

// clipText bounds a text shown in a message.
func clipText(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}
