package ui

// comalMessage translates the messages of the COMAL checks (keys cml_*, see
// internal/lang/comal) and of the build of a COMAL target (bld_cml_*). args
// are shown as {{.Arg1}}, {{.Arg2}} and so on.
func (s *state) comalMessage(key string, args []string) (string, bool) {
	data := map[string]any{}
	for i, a := range args {
		data["Arg"+string(rune('1'+i))] = a
	}
	switch key {
	case "cml_unclosed":
		return s.tr.TF("cml_unclosed", data), true
	case "cml_unexpected":
		return s.tr.TF("cml_unexpected", data), true
	case "cml_mismatch":
		return s.tr.TF("cml_mismatch", data), true
	case "cml_stray":
		return s.tr.TF("cml_stray", data), true
	case "cml_else_twice":
		return s.tr.TF("cml_else_twice", data), true
	case "cml_exit":
		return s.tr.TF("cml_exit", data), true
	case "cml_return":
		return s.tr.TF("cml_return", data), true
	case "cml_string":
		return s.tr.TF("cml_string", data), true
	case "cml_non_ascii":
		return s.tr.TF("cml_non_ascii", data), true
	case "cml_mixed":
		return s.tr.TF("cml_mixed", data), true
	case "cml_number_max":
		return s.tr.TF("cml_number_max", data), true
	case "cml_number_ord":
		return s.tr.TF("cml_number_ord", data), true
	case "bld_cml_lines":
		return s.tr.TF("bld_cml_lines", data), true
	case "bld_cml_number":
		return s.tr.TF("bld_cml_number", data), true
	case "bld_cml_too_long":
		return s.tr.TF("bld_cml_too_long", data), true
	}
	return "", false
}
