package ide

// The commands of the built-in C64 emulator (docs/emulator.md): its panel,
// the run target next to VICE, and the panel's toolbar.
const (
	CmdEmuToggle      Command = "emu.toggle"
	CmdRunBuiltin     Command = "run.builtin"
	CmdDebugBuiltin   Command = "debug.builtin"
	CmdEmuPause       Command = "emu.pause"
	CmdEmuReset       Command = "emu.reset"
	CmdEmuWarp        Command = "emu.warp"
	CmdEmuJoyPort     Command = "emu.joyPort"
	CmdEmuMountDisk   Command = "emu.mountDisk"
	CmdEmuMountFolder Command = "emu.mountFolder"
)

// EmuCommands lists them in menu order.
var EmuCommands = []Command{
	CmdRunBuiltin, CmdDebugBuiltin, CmdEmuToggle, CmdEmuPause, CmdEmuReset, CmdEmuWarp, CmdEmuJoyPort, CmdEmuMountDisk, CmdEmuMountFolder,
}

func init() { AllCommands = append(AllCommands, EmuCommands...) }
