package ide

// The zero page and memory allocator (vars.toml): the Variables Map view,
// the allocation run and the example file.
const (
	CmdViewVarsMap         Command = "view.varsMap"
	CmdProjectAllocateVars Command = "project.allocateVars"
	CmdProjectNewVarsFile  Command = "project.newVarsFile"
)

// VarsCommands lists them in menu order.
var VarsCommands = []Command{CmdViewVarsMap, CmdProjectNewVarsFile, CmdProjectAllocateVars}

func init() { AllCommands = append(AllCommands, VarsCommands...) }
