package ide

// The commands of the machine selector: the machine, the VIC-20's RAM
// expansion and the video standard. They are in Build > Machine and the
// command palette and have no default key. The IDs of the machines and the
// expansions are the ones of package machine (a test keeps them in step).

// MachineCommand pairs a command with the value it sets.
type MachineCommand struct {
	Cmd Command
	ID  string
}

// MachineCommands choose the machine of the project.
var MachineCommands = []MachineCommand{
	{"machine.c64", "c64"},
	{"machine.c128", "c128"},
	{"machine.plus4", "plus4"},
	{"machine.vic20", "vic20"},
	{"machine.x16", "x16"},
	{"machine.mega65", "mega65"},
}

// ExpansionCommands choose the RAM expansion of a VIC-20.
var ExpansionCommands = []MachineCommand{
	{"machine.exp.none", "none"},
	{"machine.exp.3k", "3k"},
	{"machine.exp.8k", "8k"},
	{"machine.exp.16k", "16k"},
	{"machine.exp.24k", "24k"},
	{"machine.exp.32k", "32k"},
}

// VideoCommands choose the video standard of the emulators.
var VideoCommands = []MachineCommand{
	{"machine.video.pal", "pal"},
	{"machine.video.ntsc", "ntsc"},
}

// CmdMachineMenu opens the machine selector's menu of the toolbar (the build
// target, the machine, the emulator) from the keyboard.
const CmdMachineMenu Command = "machine.menu"

func init() {
	AllCommands = append(AllCommands, CmdMachineMenu)
	for _, l := range [][]MachineCommand{MachineCommands, ExpansionCommands, VideoCommands} {
		for _, m := range l {
			AllCommands = append(AllCommands, m.Cmd)
		}
	}
}
