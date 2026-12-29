package ui

// disk8Keys lists the keys disk8Message knows (for tests).
var disk8Keys = []string{
	"prj_drive8_value",
	"prj_disk8_bad",
	"prj_disk8_conflict",
	"prj_disk8_not_disk",
	"prj_disk8_own",
}

func init() { prjKeys = append(prjKeys, disk8Keys...) }

// disk8Message translates the problems of a target's disk8 and drive8 keys.
// Each ID is written out so the locale check can see it is used.
func (s *state) disk8Message(key string, args map[string]any) (string, bool) {
	switch key {
	case "prj_drive8_value":
		return s.tr.TF("prj_drive8_value", args), true
	case "prj_disk8_bad":
		return s.tr.TF("prj_disk8_bad", args), true
	case "prj_disk8_conflict":
		return s.tr.T("prj_disk8_conflict"), true
	case "prj_disk8_not_disk":
		return s.tr.TF("prj_disk8_not_disk", args), true
	case "prj_disk8_own":
		return s.tr.TF("prj_disk8_own", args), true
	}
	return "", false
}
