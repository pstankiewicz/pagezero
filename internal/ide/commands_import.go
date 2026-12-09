package ide

// CmdFileImportProject imports a project of C64 Studio (.s64, .c64) or
// CBM prg Studio (.cbmprj) into a new PageZero project.
const CmdFileImportProject Command = "file.importProject"

func init() { AllCommands = append(AllCommands, CmdFileImportProject) }
