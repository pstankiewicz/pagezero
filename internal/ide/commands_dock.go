package ide

// The commands that show one panel of the debug dock. The dock groups its
// panels (CPU, Memory, Chips, Profiling, Time travel); a panel
// command selects the panel's group and the panel, and shows the dock if
// it was hidden. They are in Debug > Panels and the command palette and
// have no default key; the group commands do.
const (
	CmdPanelRegs      Command = "debug.panel.regs"
	CmdPanelVariables Command = "debug.panel.variables"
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

// The commands that show one group of the dock (CPU, Memory, Chips, Profiling,
// Time travel) with the panel it showed last. They have default keys in both
// presets (see dockKeys).
const (
	CmdPanelGroup1 Command = "debug.panelGroup.1"
	CmdPanelGroup2 Command = "debug.panelGroup.2"
	CmdPanelGroup3 Command = "debug.panelGroup.3"
	CmdPanelGroup4 Command = "debug.panelGroup.4"
	CmdPanelGroup5 Command = "debug.panelGroup.5"
)

// GroupCommands lists them in the order of the dock's groups.
var GroupCommands = []Command{CmdPanelGroup1, CmdPanelGroup2, CmdPanelGroup3, CmdPanelGroup4, CmdPanelGroup5}

// PanelCommands lists them in the order of the dock's groups.
var PanelCommands = []Command{
	CmdPanelRegs, CmdPanelStack, CmdPanelDisasm, CmdPanelVariables, CmdPanelLocals, CmdPanelVars, CmdPanelWatch,
	CmdPanelMemory, CmdPanelScreen, CmdPanelGfx, CmdPanelHeat,
	CmdPanelIO, CmdPanelSID, CmdPanelVIC,
	CmdPanelProfile, CmdPanelTimeline, CmdPanelCoverage,
	CmdPanelHistory, CmdPanelRewind, CmdPanelSnapshots,
	CmdPanelPoints,
}

func init() {
	AllCommands = append(AllCommands, PanelCommands...)
	AllCommands = append(AllCommands, GroupCommands...)
}
