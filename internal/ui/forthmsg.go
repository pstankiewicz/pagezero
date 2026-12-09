package ui

import "strings"

// forthWordAtCol returns the blank-delimited word of a line at a column.
func forthWordAtCol(text []byte, col int) string {
	if col > len(text) {
		return ""
	}
	s, e := col, col
	for s > 0 && text[s-1] > ' ' {
		s--
	}
	for e < len(text) && text[e] > ' ' {
		e++
	}
	return strings.TrimSpace(string(text[s:e]))
}

// forthMessage translates the messages of the durexForth checks (keys fth_*,
// see internal/lang/forth). args are shown as {{.Arg1}}, {{.Arg2}} and so on.
func (s *state) forthMessage(key string, args []string) (string, bool) {
	data := map[string]any{}
	for i, a := range args {
		data["Arg"+string(rune('1'+i))] = a
	}
	switch key {
	case "fth_unclosed":
		return s.tr.TF("fth_unclosed", data), true
	case "fth_unexpected":
		return s.tr.TF("fth_unexpected", data), true
	case "fth_mismatch":
		return s.tr.TF("fth_mismatch", data), true
	case "fth_outside":
		return s.tr.TF("fth_outside", data), true
	case "fth_nested":
		return s.tr.TF("fth_nested", data), true
	case "fth_else_twice":
		return s.tr.TF("fth_else_twice", data), true
	case "fth_comment":
		return s.tr.TF("fth_comment", data), true
	case "fth_string":
		return s.tr.TF("fth_string", data), true
	case "fth_unknown":
		return s.tr.TF("fth_unknown", data), true
	case "fth_self":
		return s.tr.TF("fth_self", data), true
	case "fth_non_ascii":
		return s.tr.TF("fth_non_ascii", data), true
	case "lgo_no_end":
		return s.tr.TF("lgo_no_end", data), true
	case "lgo_end_alone":
		return s.tr.TF("lgo_end_alone", data), true
	case "lgo_bracket_open":
		return s.tr.TF("lgo_bracket_open", data), true
	case "lgo_bracket_close":
		return s.tr.TF("lgo_bracket_close", data), true
	case "lgo_unknown":
		return s.tr.TF("lgo_unknown", data), true
	case "lgo_long":
		return s.tr.TF("lgo_long", data), true
	case "lgo_non_ascii":
		return s.tr.TF("lgo_non_ascii", data), true
	case "bld_guest_typed":
		return s.tr.TF("bld_guest_typed", data), true
	case "bld_guest_no_source":
		return s.tr.T("bld_guest_no_source"), true
	case "bld_guest_disk":
		return s.tr.TF("bld_guest_disk", data), true
	case "bld_guest_loader":
		return s.tr.TF("bld_guest_loader", data), true
	}
	return "", false
}
