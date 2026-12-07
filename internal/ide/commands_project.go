package ide

// The commands of the project package (.pzproj), the portability check and
// the settings dialog.
const (
	CmdProjectExport      Command = "project.export"
	CmdProjectImport      Command = "project.import"
	CmdProjectPortability Command = "project.portability"
	CmdProjectPortFix     Command = "project.portabilityFix"
	CmdSettingsOpen       Command = "settings.open"
)

// ProjectCommands lists them in menu order.
var ProjectCommands = []Command{CmdProjectExport, CmdProjectImport, CmdProjectPortability, CmdProjectPortFix, CmdSettingsOpen}

func init() { AllCommands = append(AllCommands, ProjectCommands...) }
