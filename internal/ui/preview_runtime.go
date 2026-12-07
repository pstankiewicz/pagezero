package ui

// Generated once from the table of internal/preview/runtime.go: every message
// is named by a literal so the translation checks can see it is used.

// runtimeText is the translated description of a cc65 runtime routine named
// by RuntimeRoutine: a routine by its name, a family by its prefix and the
// number or word that follows it.
func (s *state) runtimeText(base, arg string, family bool) string {
	if family {
		d := map[string]any{"N": arg}
		switch base {
		case "incsp":
			return s.tr.TF("rt_fam_incsp", d)
		case "decsp":
			return s.tr.TF("rt_fam_decsp", d)
		case "push":
			return s.tr.TF("rt_fam_push", d)
		case "incax":
			return s.tr.TF("rt_fam_incax", d)
		case "decax":
			return s.tr.TF("rt_fam_decax", d)
		case "aslax":
			return s.tr.TF("rt_fam_aslax", d)
		case "asrax":
			return s.tr.TF("rt_fam_asrax", d)
		case "shlax":
			return s.tr.TF("rt_fam_shlax", d)
		case "shrax":
			return s.tr.TF("rt_fam_shrax", d)
		case "mulax":
			return s.tr.TF("rt_fam_mulax", d)
		case "bool":
			return s.tr.TF("rt_fam_bool", d)
		}
		return ""
	}
	switch base {
	case "pushax":
		return s.tr.T("rt_pushax")
	case "pusha":
		return s.tr.T("rt_pusha")
	case "pusha0":
		return s.tr.T("rt_pusha0")
	case "popax":
		return s.tr.T("rt_popax")
	case "popa":
		return s.tr.T("rt_popa")
	case "addysp":
		return s.tr.T("rt_addysp")
	case "subysp":
		return s.tr.T("rt_subysp")
	case "ldax0sp":
		return s.tr.T("rt_ldax0sp")
	case "ldaxysp":
		return s.tr.T("rt_ldaxysp")
	case "ldaxi":
		return s.tr.T("rt_ldaxi")
	case "ldaxidx":
		return s.tr.T("rt_ldaxidx")
	case "ldauidx":
		return s.tr.T("rt_ldauidx")
	case "ldaidx":
		return s.tr.T("rt_ldaidx")
	case "stax0sp":
		return s.tr.T("rt_stax0sp")
	case "staxysp":
		return s.tr.T("rt_staxysp")
	case "staspidx":
		return s.tr.T("rt_staspidx")
	case "leaaxsp":
		return s.tr.T("rt_leaaxsp")
	case "tosaddax":
		return s.tr.T("rt_tosaddax")
	case "tossubax":
		return s.tr.T("rt_tossubax")
	case "tosmulax":
		return s.tr.T("rt_tosmulax")
	case "tosumulax":
		return s.tr.T("rt_tosumulax")
	case "tosdivax":
		return s.tr.T("rt_tosdivax")
	case "tosudivax":
		return s.tr.T("rt_tosudivax")
	case "tosmodax":
		return s.tr.T("rt_tosmodax")
	case "tosumodax":
		return s.tr.T("rt_tosumodax")
	case "tosandax":
		return s.tr.T("rt_tosandax")
	case "tosorax":
		return s.tr.T("rt_tosorax")
	case "tosxorax":
		return s.tr.T("rt_tosxorax")
	case "tosaslax":
		return s.tr.T("rt_tosaslax")
	case "tosasrax":
		return s.tr.T("rt_tosasrax")
	case "tosshlax":
		return s.tr.T("rt_tosshlax")
	case "tosshrax":
		return s.tr.T("rt_tosshrax")
	case "tosicmp":
		return s.tr.T("rt_tosicmp")
	case "toseqax":
		return s.tr.T("rt_toseqax")
	case "tosneax":
		return s.tr.T("rt_tosneax")
	case "tosltax":
		return s.tr.T("rt_tosltax")
	case "tosleax":
		return s.tr.T("rt_tosleax")
	case "tosgtax":
		return s.tr.T("rt_tosgtax")
	case "tosgeax":
		return s.tr.T("rt_tosgeax")
	case "tosultax":
		return s.tr.T("rt_tosultax")
	case "tosuleax":
		return s.tr.T("rt_tosuleax")
	case "tosugtax":
		return s.tr.T("rt_tosugtax")
	case "tosugeax":
		return s.tr.T("rt_tosugeax")
	case "negax":
		return s.tr.T("rt_negax")
	case "complax":
		return s.tr.T("rt_complax")
	case "bnegax":
		return s.tr.T("rt_bnegax")
	case "bnega":
		return s.tr.T("rt_bnega")
	case "axlong":
		return s.tr.T("rt_axlong")
	case "axulong":
		return s.tr.T("rt_axulong")
	case "callax":
		return s.tr.T("rt_callax")
	}
	return ""
}
