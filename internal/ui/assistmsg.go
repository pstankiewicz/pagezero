package ui

// assistText translates the reasons and the quick fix titles of the BASIC
// assistant (keys bas_why_* and fix_*). args are the values, shown as
// {{.Arg1}}, {{.Arg2}} and so on. Each ID is written out so the locale check
// can see it is used. ok is false for a key that is not one of them.
func (s *state) assistText(key string, args []string) (string, bool) {
	data := map[string]any{}
	for i, a := range args {
		data["Arg"+string(rune('1'+i))] = a
	}
	switch key {
	case "bas_why_target":
		return s.tr.TF("bas_why_target", data), true
	case "bas_why_two_letters":
		return s.tr.TF("bas_why_two_letters", data), true
	case "bas_why_keywords":
		return s.tr.TF("bas_why_keywords", data), true
	case "bas_why_capitals":
		return s.tr.TF("bas_why_capitals", data), true
	case "bas_why_dialect":
		return s.tr.TF("bas_why_dialect", data), true
	case "bas_why_number":
		return s.tr.TF("bas_why_number", data), true
	case "bas_why_string":
		return s.tr.TF("bas_why_string", data), true
	case "bas_why_range":
		return s.tr.TF("bas_why_range", data), true
	case "bas_why_div":
		return s.tr.TF("bas_why_div", data), true
	case "bas_why_type":
		return s.tr.TF("bas_why_type", data), true
	case "bas_why_dim":
		return s.tr.TF("bas_why_dim", data), true
	case "bas_why_fn":
		return s.tr.TF("bas_why_fn", data), true
	case "bas_why_for_stack":
		return s.tr.TF("bas_why_for_stack", data), true
	case "bas_why_next":
		return s.tr.TF("bas_why_next", data), true
	case "bas_why_data":
		return s.tr.TF("bas_why_data", data), true
	case "bas_why_flow":
		return s.tr.TF("bas_why_flow", data), true
	case "bas_why_return":
		return s.tr.TF("bas_why_return", data), true
	case "bas_why_gosub_stack":
		return s.tr.TF("bas_why_gosub_stack", data), true
	case "fix_low_byte":
		return s.tr.TF("fix_low_byte", data), true
	case "fix_wrap":
		return s.tr.TF("fix_wrap", data), true
	case "fix_add_dim":
		return s.tr.TF("fix_add_dim", data), true
	case "fix_def_fn":
		return s.tr.TF("fix_def_fn", data), true
	case "fix_insert_end":
		return s.tr.TF("fix_insert_end", data), true
	case "fix_nearest_line":
		return s.tr.TF("fix_nearest_line", data), true
	case "fix_create_line":
		return s.tr.TF("fix_create_line", data), true
	case "fix_rename":
		return s.tr.TF("fix_rename", data), true
	}
	return "", false
}
