package ide

import "strings"

// The commands of user scripts (see package scripts). CmdScriptsReload reads
// the scripts again; CmdScriptsShow lists the scripts that were found, with
// their state, and opens the one chosen.
const (
	CmdScriptsReload Command = "scripts.reload"
	CmdScriptsShow   Command = "scripts.show"
	// CmdScriptsNew writes a new script from a template into the user's
	// scripts folder and opens it.
	CmdScriptsNew Command = "scripts.new"
)

// ScriptCommands lists them in menu order.
var ScriptCommands = []Command{CmdScriptsNew, CmdScriptsReload, CmdScriptsShow}

func init() { AllCommands = append(AllCommands, ScriptCommands...) }

// scriptPrefix starts the identifier of a command a script registered. Such
// commands are not in AllCommands: they come and go with the scripts.
const scriptPrefix = "script:"

// ScriptCommand is the identifier of command id of the script named name
// ("scripts/tools.lua").
func ScriptCommand(name, id string) Command {
	return Command(scriptPrefix + name + "#" + id)
}

// IsScript reports whether c is a command a script registered.
func (c Command) IsScript() bool { return strings.HasPrefix(string(c), scriptPrefix) }
