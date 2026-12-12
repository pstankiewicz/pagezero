package ui

// pascalMessage translates the messages of the Pascal checks (keys pas_*,
// see internal/lang/pascal) and of the build of a Pascal target
// (bld_pas_*). args are shown as {{.Arg1}}, {{.Arg2}} and so on.
func (s *state) pascalMessage(key string, args []string) (string, bool) {
	data := map[string]any{}
	for i, a := range args {
		data["Arg"+string(rune('1'+i))] = a
	}
	switch key {
	case "pas_unclosed":
		return s.tr.TF("pas_unclosed", data), true
	case "pas_unexpected":
		return s.tr.TF("pas_unexpected", data), true
	case "pas_mismatch":
		return s.tr.TF("pas_mismatch", data), true
	case "pas_comment":
		return s.tr.TF("pas_comment", data), true
	case "pas_string":
		return s.tr.TF("pas_string", data), true
	case "pas_no_header":
		return s.tr.TF("pas_no_header", data), true
	case "pas_non_ascii":
		return s.tr.TF("pas_non_ascii", data), true
	case "pas_number_max":
		return s.tr.TF("pas_number_max", data), true
	case "pas_number_ord":
		return s.tr.TF("pas_number_ord", data), true
	case "pas_brace":
		return s.tr.TF("pas_brace", data), true
	case "pas_untypable":
		return s.tr.TF("pas_untypable", data), true
	case "bld_pas_no_run":
		return s.tr.TF("bld_pas_no_run", data), true
	}
	return "", false
}
