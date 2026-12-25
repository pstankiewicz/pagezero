package ide

// The cost of BASIC lines: the gutter columns of the static cost (bytes,
// LIST length, the address of the BASIC line), and the BASIC line profile
// (cycles, starts and share per line of a run on the built-in emulator,
// sampled on VICE) with its panel. They have no default key.
const (
	CmdViewBasicCost     Command = "view.basicCost"
	CmdBasicProfileStart Command = "basicProfile.start"
	CmdBasicProfileStop  Command = "basicProfile.stop"
	CmdBasicProfileClear Command = "basicProfile.clear"
	CmdViewBasicProfile  Command = "view.basicProfile"
)

// BasicCostCommands lists them in menu order.
var BasicCostCommands = []Command{CmdViewBasicCost, CmdBasicProfileStart, CmdBasicProfileStop, CmdBasicProfileClear, CmdViewBasicProfile}

func init() { AllCommands = append(AllCommands, BasicCostCommands...) }
