package ide

// The Flow view: the call graph of the assembly program and the chain of its
// raster interrupts.
const (
	CmdViewFlow    Command = "view.flow"
	CmdFlowRefresh Command = "flow.refresh"
)

// FlowCommands lists them in menu order.
var FlowCommands = []Command{CmdViewFlow, CmdFlowRefresh}

func init() { AllCommands = append(AllCommands, FlowCommands...) }
