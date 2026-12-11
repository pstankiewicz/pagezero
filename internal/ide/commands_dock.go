package ide

// The commands that show one panel of the debug dock. The dock groups its
// panels (CPU, Memory, Chips, Profiling, Time travel, Breakpoints); a panel
// command selects the panel's group and the panel, and shows the dock if
// it was hidden. They are in Debug > Panels and the command palette and
// have no default key.
const (
	CmdPanelRegs      Command = "debug.panel.regs"
	CmdPanelStack     Command = "debug.panel.stack"
	CmdPanelDisasm    Command = "debug.panel.disasm"
	CmdPanelLocals    Command = "debug.panel.locals"
	CmdPanelVars      Command = "debug.panel.vars"
	CmdPanelWatch     Command = "debug.panel.watch"
	CmdPanelMemory    Command = "debug.panel.memory"
	CmdPanelScreen    Command = "debug.panel.screen"
	CmdPanelGfx       Command = "debug.panel.gfx"
	CmdPanelHeat      Command = "debug.panel.heat"
	CmdPanelIO        Command = "debug.panel.io"
	CmdPanelSID       Command = "debug.panel.sid"
	CmdPanelVIC       Command = "debug.panel.vic"
	CmdPanelProfile   Command = "debug.panel.profile"
	CmdPanelTimeline  Command = "debug.panel.timeline"
	CmdPanelCoverage  Command = "debug.panel.coverage"
	CmdPanelHistory   Command = "debug.panel.history"
	CmdPanelRewind    Command = "debug.panel.rewind"
	CmdPanelSnapshots Command = "debug.panel.snapshots"
	CmdPanelPoints    Command = "debug.panel.points"
)

// PanelCommands lists them in the order of the dock's groups.
var PanelCommands = []Command{
	CmdPanelRegs, CmdPanelStack, CmdPanelDisasm, CmdPanelLocals, CmdPanelVars, CmdPanelWatch,
	CmdPanelMemory, CmdPanelScreen, CmdPanelGfx, CmdPanelHeat,
	CmdPanelIO, CmdPanelSID, CmdPanelVIC,
	CmdPanelProfile, CmdPanelTimeline, CmdPanelCoverage,
	CmdPanelHistory, CmdPanelRewind, CmdPanelSnapshots,
	CmdPanelPoints,
}

func init() { AllCommands = append(AllCommands, PanelCommands...) }
