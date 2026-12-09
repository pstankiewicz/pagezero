package ide

// CmdToolsWindow opens Tools > Tools and Emulators: the list of every
// external program and data file PageZero can use, with its state and the
// ways to install or locate it.
const CmdToolsWindow Command = "tools.window"

func init() { AllCommands = append(AllCommands, CmdToolsWindow) }
