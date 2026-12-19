package ide

// Keyboard macros of the editor (outside the Vim mode, which has its own
// registers). CmdEditMacroRecord starts and stops the recording,
// CmdEditMacroPlay plays the last macro, CmdEditMacroPlayN plays it N times
// or to the end of the file, CmdEditMacroSave keeps it under a name,
// CmdEditMacroRun plays a saved one and CmdEditMacroManage renames and
// deletes the saved ones.
const (
	CmdEditMacroRecord Command = "edit.macroRecord"
	CmdEditMacroPlay   Command = "edit.macroPlay"
	CmdEditMacroPlayN  Command = "edit.macroPlayN"
	CmdEditMacroSave   Command = "edit.macroSave"
	CmdEditMacroRun    Command = "edit.macroRun"
	CmdEditMacroManage Command = "edit.macroManage"
)

// MacroCommands lists the macro commands, in the order of the Macros menu.
var MacroCommands = []Command{
	CmdEditMacroRecord, CmdEditMacroPlay, CmdEditMacroPlayN, CmdEditMacroSave, CmdEditMacroRun, CmdEditMacroManage,
}

func init() { AllCommands = append(AllCommands, MacroCommands...) }
