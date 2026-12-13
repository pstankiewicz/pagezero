package ui

import (
	"slices"
	"sync/atomic"

	"gioui.org/io/event"
	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// The native menu bar (macOS).
//
// On macOS the menus live in the system's bar at the top of the screen, not
// in the window. They are built from the same model as the drawn bar
// (s.menu.tops), flattened into rows (nmRow) that the platform code
// (nativemenu_darwin.go) turns into an NSMenu tree. The rows are rebuilt when
// the language, the keymap or the recent lists change; between rebuilds only
// the enabled and checked state of the rows is sent, and only when it
// changed since the last frame. All of it is computed on the UI goroutine
// and handed to the main thread, which owns the NSMenu objects.
//
// A chosen item comes back the other way: the main thread queues its tag
// (nmQueue) and wakes the window; the next frame runs the item, as a click on
// the drawn menu would.
//
// Keys: the items of the IDE's menus show the shortcut of their command, but
// the menu never acts on it. The key goes to the window as before, and the
// keymap and the focused widget decide what it does (an editor's Cmd+C, the
// Vim mode, the PETSCII keyboard mode). So a key is never handled twice, and
// the native bar changes nothing about keys. Only the standard items of the
// application and Window menus (Quit, Hide, Settings, Minimize, ...) act on
// their keys themselves, as in every Mac application; a standard key that the
// keymap binds to a command is left out.

// nmKind is the kind of a row.
type nmKind uint8

const (
	nmItem    nmKind = iota // an item that runs something
	nmSep                   // a separator
	nmSubmenu               // an item with a submenu: the rows up to its nmEnd
	nmEnd                   // the end of a submenu
)

// nmRole is what a row is to macOS.
type nmRole uint8

const (
	roleNone       nmRole = iota // an item of the IDE: runs its menuItem
	roleAppMenu                  // the application menu (a submenu of the bar)
	roleWindowMenu               // the Window menu
	roleHelpMenu                 // the Help menu (macOS adds its search field)
	roleServices                 // the Services submenu, filled by macOS
	roleHide                     // hide:
	roleHideOthers               // hideOtherApplications:
	roleShowAll                  // unhideAllApplications:
	roleMinimize                 // performMiniaturize:
	roleZoom                     // performZoom:
	roleFullScreen               // toggleFullScreen:
	roleBringAll                 // arrangeInFront:
)

// NSEventModifierFlags, the modifier mask of a key equivalent.
const (
	nsShift   uint = 1 << 17
	nsControl uint = 1 << 18
	nsOption  uint = 1 << 19
	nsCommand uint = 1 << 20
)

// nmRow is one row of the native menu bar, in the order of a depth-first
// walk of the menus.
type nmRow struct {
	kind  nmKind
	role  nmRole
	title string
	// key and mods are the key equivalent: the character AppKit takes and
	// the NSEventModifierFlags. An empty key shows none.
	key  string
	mods uint
	// perform: the menu itself acts on the key (the standard items). The
	// IDE's items only show their key.
	perform bool
	item    menuItem // what an IDE row runs and what its state comes from
}

// The bits of a row's state.
const (
	nmEnabled byte = 1 << iota
	nmChecked
)

// nmBackend is the platform side: it owns the native menu bar.
type nmBackend interface {
	// install replaces the menu bar with rows and their state. gen tags the
	// rows: an action reports gen and the row's index.
	install(gen uint32, rows []nmRow, state []byte)
	// update sets the state of the rows of generation gen.
	update(gen uint32, state []byte)
	// replyTerminate answers macOS's question whether the application may
	// quit (applicationShouldTerminate:, answered later). After a "yes"
	// macOS ends the process.
	replyTerminate(ok bool)
	// terminate asks macOS to quit the application ([NSApp terminate:]),
	// which comes back as a request (nmTerminateTag).
	terminate()
}

// nmBeforeQuit runs before the application answers "yes" to macOS: the
// session is saved, VICE stopped and the other AtExit functions run, as
// Exit does on the other systems. A variable for tests.
var nmBeforeQuit = func(s *state) {
	s.saveSession()
	runAtExit()
}

// nativeMenu is the state of the native menu bar.
type nativeMenu struct {
	be     nmBackend // nil: the menus are drawn in the window
	gen    uint32    // generation of the installed rows, 0 for none
	rows   []nmRow
	state  []byte // the state last sent
	next   []byte // the state of this frame (reused)
	km     *ide.Keymap
	mgen   int      // s.menu.gen the rows were made from
	recent []string // the recent folders and files the rows show
	q      *nmQueue
	// quitAsked: macOS asked to quit (Dock, logout, restart) and waits for
	// the answer; quitting: the user agreed and the window is closing.
	quitAsked, quitting bool
}

// nmTerminateTag is what the platform queues when macOS asks to quit.
const nmTerminateTag = ^uint64(0)

// on reports whether the native bar replaces the drawn one.
func (n *nativeMenu) on() bool { return n.be != nil }

// nmQueue passes chosen items from the main thread to the UI goroutine.
//
// Its methods never block their caller, which is AppKit's main thread. The
// main thread must not wait for anything of Go: in particular it must not
// call the window's Invalidate. Gio's Invalidate holds the window's
// invalidation lock while it wakes the event loop, and on the main thread
// that wakeup runs at once and takes the same lock again (Window.Invalidate,
// eventLoop.Invalidate, runOnMain, eventLoop.FlushEvents, Window.nextEvent):
// the main thread deadlocks and the application hangs. So the wakeup goes
// to a goroutine of its own, from where Gio dispatches it to the main thread
// asynchronously.
type nmQueue struct {
	tags chan uint64
	wake atomic.Pointer[func()]
}

// maxNMQueue bounds the items queued before a frame takes them.
const maxNMQueue = 16

func newNMQueue() *nmQueue { return &nmQueue{tags: make(chan uint64, maxNMQueue)} }

// push queues a chosen item, dropping it when the queue is full, and asks
// for a frame. It never blocks.
func (q *nmQueue) push(tag uint64) {
	select {
	case q.tags <- tag:
	default:
	}
	q.poke()
}

// poke asks for a frame (a menu opens: its state is refreshed). It never
// blocks: see nmQueue.
func (q *nmQueue) poke() {
	if w := q.wake.Load(); w != nil {
		go (*w)()
	}
}

func (q *nmQueue) setWake(f func()) { q.wake.Store(&f) }

// take returns the queued items.
func (q *nmQueue) take() []uint64 {
	var out []uint64
	for {
		select {
		case t := <-q.tags:
			out = append(out, t)
		default:
			return out
		}
	}
}

// nmSink is the queue of the window; the platform code pushes to it.
var nmSink atomic.Pointer[nmQueue]

// nmTag packs a generation and a row index into an item's tag.
func nmTag(gen uint32, row int) uint64 { return uint64(gen)<<32 | uint64(uint32(row)) }

func nmUntag(tag uint64) (gen uint32, row int) { return uint32(tag >> 32), int(uint32(tag)) }

// nativeMenuEvent is called for every window event. The platform code turns
// the native view event into a backend; from then on the bar is native.
func (s *state) nativeMenuEvent(ev event.Event) {
	if be := nativeMenuListen(ev); be != nil && s.nm.be == nil {
		s.nm.be = be
		s.nm.q = newNMQueue()
		s.nm.q.setWake(s.wake)
		nmSink.Store(s.nm.q)
		s.closeMenus()
	}
}

// nativeMenuFrame runs the items chosen in the native menus since the last
// frame.
func (s *state) nativeMenuFrame() {
	if !s.nm.on() {
		return
	}
	for _, tag := range s.nm.q.take() {
		if tag == nmTerminateTag {
			s.nativeTerminate()
			continue
		}
		gen, i := nmUntag(tag)
		if gen != s.nm.gen || i < 0 || i >= len(s.nm.rows) {
			continue // the menus were rebuilt since
		}
		r := s.nm.rows[i]
		if r.kind != nmItem || r.role != roleNone || s.nmBlocked() || !s.enabledItem(r.item) {
			continue
		}
		s.closeMenus()
		if r.item.cmd != "" {
			s.runCommand(r.item.cmd)
		} else if r.item.act != nil {
			r.item.act()
		}
	}
	// The question about unsaved files was answered with Cancel (or saving
	// failed): the application stays, and macOS learns it.
	if n := &s.nm; n.quitAsked && !n.quitting && s.modal == nil {
		n.quitAsked = false
		n.be.replyTerminate(false)
	}
}

// nativeTerminate handles macOS's request to quit: Quit PageZero (Cmd+Q)
// and File > Exit come here too (through [NSApp terminate:]), and so do
// Quit in the Dock, logout and restart. It asks about unsaved files. Every
// request ends with one answer: "no" (Cancel, a failed save, a dialog of
// the window already open) or "yes" after nmBeforeQuit; macOS then ends the
// process.
//
// The window is not closed on the way: macOS waits for the answer in a run
// loop of its own, and a closed window is freed only after that wait, so
// Gio's DestroyEvent (which ends Run and calls Exit elsewhere) would never
// come and the process would stay without a window.
func (s *state) nativeTerminate() {
	n := &s.nm
	if n.quitAsked || n.quitting {
		return // asked already
	}
	if s.nmBlocked() {
		n.be.replyTerminate(false)
		return
	}
	n.quitAsked = true
	s.closeMenus()
	s.askUnsaved(func() {
		n.quitting = true
		nmBeforeQuit(s)
		n.be.replyTerminate(true)
	})
}

// nativeMenuSync brings the native bar up to date after a frame: it rebuilds
// the rows when what they show changed, and sends the state when it changed.
func (s *state) nativeMenuSync() {
	n := &s.nm
	if !n.on() {
		return
	}
	if n.gen == 0 || n.km != s.keymap || n.mgen != s.menu.gen || !s.sameRecent() {
		n.rows = s.nativeMenuRows()
		n.km, n.mgen = s.keymap, s.menu.gen
		n.recent = append(append(n.recent[:0], s.sess.RecentFolders...), s.sess.RecentFiles...)
		n.gen++
		if n.gen == 0 {
			n.gen = 1
		}
		n.state = s.nativeMenuState(n.rows, n.state[:0])
		n.be.install(n.gen, n.rows, n.state)
		return
	}
	n.next = s.nativeMenuState(n.rows, n.next[:0])
	if !slices.Equal(n.next, n.state) {
		n.state, n.next = n.next, n.state
		n.be.update(n.gen, n.state)
	}
}

// sameRecent reports whether the recent lists are those the rows show.
func (s *state) sameRecent() bool {
	r := s.nm.recent
	a, b := s.sess.RecentFolders, s.sess.RecentFiles
	return len(r) == len(a)+len(b) && slices.Equal(r[:len(a)], a) && slices.Equal(r[len(a):], b)
}

// nmAppName is the name the standard items show (Hide PageZero, Quit
// PageZero). The bold title of the application menu is the bundle's name;
// macOS draws it, whatever the title of the row says.
const nmAppName = "PageZero"

// nmOmit tells which commands the native bar leaves out of the IDE's menus:
// the application menu has About, Settings and Quit, and there is no bar in
// the window to put the keyboard on.
func nmOmit(c ide.Command) bool {
	switch c {
	case ide.CmdFileExit, ide.CmdSettingsOpen, ide.CmdHelpAbout, ide.CmdViewMenu:
		return true
	}
	return false
}

// nativeMenuRows builds the rows of the whole bar: the application menu, the
// IDE's menus with the Window menu before Help (the last one), as macOS
// orders them.
func (s *state) nativeMenuRows() []nmRow {
	tr := s.tr
	name := map[string]any{"Name": nmAppName}
	var rows []nmRow
	add := func(r ...nmRow) { rows = append(rows, r...) }
	sep := nmRow{kind: nmSep}
	end := nmRow{kind: nmEnd}

	add(nmRow{kind: nmSubmenu, role: roleAppMenu, title: nmAppName})
	add(s.nmStdCmd(ide.CmdHelpAbout, "", "", 0), sep)
	add(s.nmStdCmd(ide.CmdSettingsOpen, "", ",", key.ModCommand), sep)
	add(nmRow{kind: nmSubmenu, role: roleServices, title: tr.T("menu_app_services")}, end, sep)
	add(s.nmStd(roleHide, tr.TF("menu_app_hide", name), "H", key.ModCommand))
	add(s.nmStd(roleHideOthers, tr.T("menu_app_hide_others"), "H", key.ModCommand|key.ModAlt))
	add(s.nmStd(roleShowAll, tr.T("menu_app_show_all"), "", 0), sep)
	add(s.nmStdCmd(ide.CmdFileExit, tr.TF("menu_app_quit", name), "Q", key.ModCommand), end)

	for i, top := range s.menu.tops {
		if i == len(s.menu.tops)-1 {
			add(nmRow{kind: nmSubmenu, role: roleWindowMenu, title: tr.T("menu_window")})
			add(s.nmStd(roleMinimize, tr.T("menu_window_minimize"), "M", key.ModCommand))
			add(s.nmStd(roleZoom, tr.T("menu_window_zoom"), "", 0), sep)
			add(s.nmStd(roleFullScreen, tr.T("menu_window_fullscreen"), "F", key.ModCommand|key.ModCtrl), sep)
			add(s.nmStd(roleBringAll, tr.T("menu_window_bring_all"), "", 0), end)
		}
		r := nmRow{kind: nmSubmenu, title: top.title, item: menuItem{label: top.title}}
		if i == len(s.menu.tops)-1 {
			r.role = roleHelpMenu
		}
		add(r)
		rows = s.nmAppend(rows, top.items())
		add(end)
	}
	return nmTidy(rows)
}

// nmAppend adds the rows of the IDE's menu items.
func (s *state) nmAppend(rows []nmRow, items []menuItem) []nmRow {
	for _, it := range items {
		switch {
		case it.sep:
			rows = append(rows, nmRow{kind: nmSep})
		case it.cmd != "" && nmOmit(it.cmd):
		case it.cmd != "" && nmHas(rows, it.cmd):
			// One command, one item: a key equivalent of the native bar
			// must not name two items (the drawn menus may repeat a command).
		case it.sub != nil:
			rows = append(rows, nmRow{kind: nmSubmenu, title: s.itemTitle(it), item: it})
			rows = s.nmAppend(rows, it.sub())
			rows = append(rows, nmRow{kind: nmEnd})
		default:
			r := nmRow{kind: nmItem, title: s.itemTitle(it), item: it}
			if it.cmd != "" {
				r.key, r.mods = s.nmCmdKey(it.cmd)
			}
			rows = append(rows, r)
		}
	}
	return rows
}

// nmHas reports whether a row already runs the command.
func nmHas(rows []nmRow, c ide.Command) bool {
	for i := range rows {
		if rows[i].kind == nmItem && rows[i].item.cmd == c {
			return true
		}
	}
	return false
}

// nmCmdKey is the key equivalent a command's item shows: the key the drawn
// menu shows (the first binding), if a menu can show it. A chord (Cmd+K,
// then a key) shows none.
func (s *state) nmCmdKey(c ide.Command) (string, uint) {
	bs := s.keymap.Keys(c)
	if len(bs) == 0 {
		return "", 0
	}
	k, m, _ := nsKeyEquivalent(bs[0].Name, bs[0].Modifiers)
	return k, m
}

// nmStd is a standard item that macOS handles. Its key is left out when the
// keymap binds that key to a command.
func (s *state) nmStd(role nmRole, title string, name key.Name, mods key.Modifiers) nmRow {
	r := nmRow{kind: nmItem, role: role, title: title, perform: true}
	r.key, r.mods = s.nmFreeKey(name, mods)
	return r
}

// nmStdCmd is a standard item that runs a command (About, Settings, Quit).
// Its key is the command's own binding, else the standard key when the
// keymap leaves that free. An empty title is the command's.
func (s *state) nmStdCmd(c ide.Command, title string, name key.Name, mods key.Modifiers) nmRow {
	if title == "" {
		title = s.cmdTitle(c)
	}
	r := nmRow{kind: nmItem, title: title, perform: true, item: menuItem{cmd: c}}
	if bs := s.keymap.Keys(c); len(bs) > 0 {
		r.key, r.mods, _ = nsKeyEquivalent(bs[0].Name, bs[0].Modifiers)
	} else {
		r.key, r.mods = s.nmFreeKey(name, mods)
	}
	return r
}

// nmFreeKey is the key equivalent of a standard key, or none when the keymap
// binds the key to a command: the command wins.
func (s *state) nmFreeKey(name key.Name, mods key.Modifiers) (string, uint) {
	if name == "" {
		return "", 0
	}
	if _, bound := s.keymap.Match(key.Event{Name: name, Modifiers: mods, State: key.Press}); bound {
		return "", 0
	}
	k, m, _ := nsKeyEquivalent(name, mods)
	return k, m
}

// nmTidy drops the separators the left-out items leave at the top or the
// bottom of a menu or next to another separator.
func nmTidy(rows []nmRow) []nmRow {
	out := rows[:0]
	for _, r := range rows {
		last := nmKind(255)
		if len(out) > 0 {
			last = out[len(out)-1].kind
		}
		switch r.kind {
		case nmSep:
			if last == nmSubmenu || last == nmSep || last == 255 {
				continue
			}
		case nmEnd:
			if last == nmSep {
				out = out[:len(out)-1]
			}
		}
		out = append(out, r)
	}
	return out
}

// nmBlocked reports whether a dialog in the window takes the input: then the
// IDE's items are greyed out, as the keys and the drawn bar are blocked.
func (s *state) nmBlocked() bool {
	return s.modal != nil || s.np.open || s.exw.open || s.enc.open || s.setd.open || s.xt.open || s.disk.rel.open || s.td != nil
}

// nativeMenuState appends the state of each row to out.
func (s *state) nativeMenuState(rows []nmRow, out []byte) []byte {
	blocked := s.nmBlocked()
	for _, r := range rows {
		var b byte
		if r.kind == nmItem || r.kind == nmSubmenu {
			switch {
			case r.role != roleNone: // macOS decides
				b |= nmEnabled
			case r.kind == nmItem && blocked:
			case s.enabledItem(r.item):
				b |= nmEnabled
			}
			if r.role == roleNone && r.item.cmd != "" && s.itemChecked(r.item) {
				b |= nmChecked
			}
		}
		out = append(out, b)
	}
	return out
}

// The private-use characters AppKit takes for the function keys
// (NSUpArrowFunctionKey and the others in NSEvent.h).
const (
	nsUpArrow    = ''
	nsDownArrow  = ''
	nsLeftArrow  = ''
	nsRightArrow = ''
	nsF1         = ''
	nsDelete     = ''
	nsHome       = ''
	nsEnd        = ''
	nsPageUp     = ''
	nsPageDown   = ''
)

var nsKeyNames = map[key.Name]string{
	key.NameUpArrow:        string(nsUpArrow),
	key.NameDownArrow:      string(nsDownArrow),
	key.NameLeftArrow:      string(nsLeftArrow),
	key.NameRightArrow:     string(nsRightArrow),
	key.NameDeleteForward:  string(nsDelete),
	key.NameHome:           string(nsHome),
	key.NameEnd:            string(nsEnd),
	key.NamePageUp:         string(nsPageUp),
	key.NamePageDown:       string(nsPageDown),
	key.NameReturn:         "\r",
	key.NameEnter:          "\x03",
	key.NameEscape:         "\x1b",
	key.NameTab:            "\t",
	key.NameSpace:          " ",
	key.NameDeleteBackward: "\b",
}

// nsKeyEquivalent turns a key of the keymap into an NSMenuItem key equivalent
// and its modifier mask. A letter is lower case with Shift in the mask (an
// upper case equivalent would add Shift by itself). ok is false for a key a
// menu cannot show.
func nsKeyEquivalent(name key.Name, mods key.Modifiers) (equiv string, mask uint, ok bool) {
	if mods.Contain(key.ModSuper) {
		return "", 0, false
	}
	switch {
	case len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z':
		equiv = string(rune(name[0] - 'A' + 'a'))
	case len(name) == 1 && name[0] > ' ' && name[0] < 0x7f:
		equiv = string(name)
	case len(name) >= 2 && len(name) <= 3 && name[0] == 'F':
		n := 0
		for _, c := range name[1:] {
			if c < '0' || c > '9' {
				return "", 0, false
			}
			n = n*10 + int(c-'0')
		}
		if n < 1 || n > 35 {
			return "", 0, false
		}
		equiv = string(rune(nsF1 + n - 1))
	default:
		e, found := nsKeyNames[name]
		if !found {
			return "", 0, false
		}
		equiv = e
	}
	if mods.Contain(key.ModShift) {
		mask |= nsShift
	}
	if mods.Contain(key.ModCtrl) {
		mask |= nsControl
	}
	if mods.Contain(key.ModAlt) {
		mask |= nsOption
	}
	if mods.Contain(key.ModCommand) {
		mask |= nsCommand
	}
	return equiv, mask, true
}
