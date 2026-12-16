package ui

// loaderKeys lists the keys loaderMessage knows (for tests).
var loaderKeys = []string{
	"prj_loader",
	"prj_loader_lang",
	"prj_loader_fields",
	"prj_loader_output",
	"prj_loader_files",
	"prj_loader_tracks",
	"prj_loader_entry",
	"prj_loader_page",
	"prj_loader_resident",
	"prj_loader_same_page",
	"prj_loader_zp",
	"prj_loader_no_parts",
	"prj_loader_many",
	"prj_loader_first",
	"prj_loader_part",
	"prj_loader_target_fields",
	"prj_loader_name",
	"prj_loader_range",
	"prj_loader_not_prg",
	"bld_spindle_no_tool",
	"bld_spindle_no_disk",
	"bld_spindle_input",
	"bld_spindle_script",
}

func init() { prjKeys = append(prjKeys, loaderKeys...) }

// loaderMessage translates the problems of loader disks (Spindle): the
// project file checks (prj_loader_*) and the build problems (bld_spindle_*).
// Each ID is written out so the locale check can see it is used.
func (s *state) loaderMessage(key string, args map[string]any) (string, bool) {
	switch key {
	case "prj_loader":
		return s.tr.TF("prj_loader", args), true
	case "prj_loader_lang":
		return s.tr.T("prj_loader_lang"), true
	case "prj_loader_fields":
		return s.tr.T("prj_loader_fields"), true
	case "prj_loader_output":
		return s.tr.T("prj_loader_output"), true
	case "prj_loader_files":
		return s.tr.T("prj_loader_files"), true
	case "prj_loader_tracks":
		return s.tr.TF("prj_loader_tracks", args), true
	case "prj_loader_entry":
		return s.tr.TF("prj_loader_entry", args), true
	case "prj_loader_page":
		return s.tr.TF("prj_loader_page", args), true
	case "prj_loader_resident":
		return s.tr.T("prj_loader_resident"), true
	case "prj_loader_same_page":
		return s.tr.T("prj_loader_same_page"), true
	case "prj_loader_zp":
		return s.tr.TF("prj_loader_zp", args), true
	case "prj_loader_no_parts":
		return s.tr.T("prj_loader_no_parts"), true
	case "prj_loader_many":
		return s.tr.TF("prj_loader_many", args), true
	case "prj_loader_first":
		return s.tr.T("prj_loader_first"), true
	case "prj_loader_part":
		return s.tr.T("prj_loader_part"), true
	case "prj_loader_target_fields":
		return s.tr.T("prj_loader_target_fields"), true
	case "prj_loader_name":
		return s.tr.TF("prj_loader_name", args), true
	case "prj_loader_range":
		return s.tr.TF("prj_loader_range", args), true
	case "prj_loader_not_prg":
		return s.tr.TF("prj_loader_not_prg", args), true
	case "bld_spindle_no_tool":
		return s.tr.T("bld_spindle_no_tool"), true
	case "bld_spindle_no_disk":
		return s.tr.T("bld_spindle_no_disk"), true
	case "bld_spindle_input":
		return s.tr.TF("bld_spindle_input", args), true
	case "bld_spindle_script":
		return s.tr.TF("bld_spindle_script", args), true
	}
	return "", false
}
