package ide

// The Frame X-ray: one frame of the program, cycle by cycle, on a model of the
// VIC-II bus timing (package vicii).
const (
	CmdDebugFrameXray Command = "debug.frameXray"
	CmdXrayRefresh    Command = "xray.refresh"
)

// XrayCommands lists them in menu order.
var XrayCommands = []Command{CmdDebugFrameXray, CmdXrayRefresh}

func init() { AllCommands = append(AllCommands, XrayCommands...) }
