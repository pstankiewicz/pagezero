// Package ide holds the logic of the IDE shell that needs no window: command
// identifiers and key bindings, finding the project of a file, and the state
// machine that builds and runs in the background. The Gio code in package ui
// only draws and forwards events, so everything here is tested headlessly.
package ide

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
)

// Command is the identifier of an action. Identifiers are never translated,
// so key maps and config files work in every language.
type Command string

// The commands of the IDE shell.
const (
	CmdBuild          Command = "build"
	CmdRun            Command = "run"
	CmdStop           Command = "stop"
	CmdToggleProblems Command = "problems.toggle"
	CmdNextProblem    Command = "problems.next"
	CmdPrevProblem    Command = "problems.prev"

	// The debugger. CmdDebug starts a debug session, or continues a stopped
	// one: F5 does both, like the VS Code preset. The others work on the
	// running session and do nothing without one.
	CmdDebug            Command = "debug"
	CmdContinue         Command = "continue"
	CmdPause            Command = "pause"
	CmdStepOver         Command = "stepOver"
	CmdStepInto         Command = "stepInto"
	CmdStepOut          Command = "stepOut"
	CmdRunToCursor      Command = "runToCursor"
	CmdToggleBreakpoint Command = "breakpoint.toggle"
	CmdToggleDebugDock  Command = "debug.panels.toggle"

	// The cycle stopwatch: CmdStopwatchReset zeroes it, CmdMeasureFunction
	// measures the function at the caret (or the selected call-stack row) and
	// CmdMeasureCancel ends a measurement under way. They have no default key.
	CmdStopwatchReset  Command = "stopwatch.reset"
	CmdMeasureFunction Command = "measure.function"
	CmdMeasureCancel   Command = "measure.cancel"

	// The graphics editors: edit the data block at the caret, import a
	// picture, open a graphics file, and switch between the open editors and
	// the code.
	CmdGfxEditAtCaret Command = "gfx.editAtCaret"
	CmdGfxImport      Command = "gfx.import"
	CmdGfxOpen        Command = "gfx.open"
	CmdGfxNextTab     Command = "gfx.nextTab"
	CmdGfxExportPNG   Command = "gfx.exportPNG"
	CmdGfxCloseTab    Command = "gfx.closeTab"
)

// Binding ties a key to a command.
type Binding struct {
	Command   Command
	Name      key.Name
	Modifiers key.Modifiers
}

// Bindings are the default key bindings. Ctrl and Cmd are the platform's
// shortcut key (Ctrl on Windows and Linux, Cmd on macOS); Ctrl+F5 and Ctrl+F10
// are the real Ctrl key everywhere, because Cmd+F5 belongs to the macOS
// accessibility shortcuts. The debugger keys are the VS Code preset.
var Bindings = []Binding{
	{CmdBuild, "B", key.ModShortcut | key.ModShift},
	{CmdToggleProblems, "M", key.ModShortcut | key.ModShift},
	{CmdRun, key.NameF5, key.ModCtrl},
	{CmdStop, key.NameF5, key.ModShift},
	{CmdDebug, key.NameF5, 0},
	{CmdPause, key.NameF6, 0},
	{CmdToggleBreakpoint, key.NameF9, 0},
	{CmdStepOver, key.NameF10, 0},
	{CmdRunToCursor, key.NameF10, key.ModCtrl},
	{CmdStepInto, key.NameF11, 0},
	{CmdStepOut, key.NameF11, key.ModShift},
	{CmdNextProblem, key.NameF8, 0},
	{CmdPrevProblem, key.NameF8, key.ModShift},
	{CmdGfxEditAtCaret, "G", key.ModShortcut | key.ModShift},
	{CmdGfxImport, "I", key.ModShortcut | key.ModShift},
	{CmdGfxOpen, "O", key.ModShortcut | key.ModShift},
	{CmdGfxNextTab, key.NameTab, key.ModCtrl},
	{CmdGfxExportPNG, "E", key.ModShortcut | key.ModShift},
	{CmdGfxCloseTab, "W", key.ModShortcut | key.ModShift},
}

// Filters returns the input filters that deliver the bound keys, whoever has
// the focus.
func Filters() []event.Filter {
	fs := make([]event.Filter, len(Bindings))
	for i, b := range Bindings {
		fs[i] = key.Filter{Name: b.Name, Required: b.Modifiers}
	}
	return fs
}

// Match returns the command bound to a key press.
func Match(ev key.Event) (Command, bool) {
	if ev.State != key.Press {
		return "", false
	}
	for _, b := range Bindings {
		if b.Name == ev.Name && b.Modifiers == ev.Modifiers {
			return b.Command, true
		}
	}
	return "", false
}

// Dispatcher runs the handler registered for a command.
type Dispatcher struct {
	handlers map[Command]func()
}

// On registers the handler of a command, replacing an earlier one.
func (d *Dispatcher) On(c Command, f func()) {
	if d.handlers == nil {
		d.handlers = map[Command]func(){}
	}
	d.handlers[c] = f
}

// Do runs the handler of c. It reports false when there is none.
func (d *Dispatcher) Do(c Command) bool {
	f, ok := d.handlers[c]
	if !ok {
		return false
	}
	f()
	return true
}
