package ui

import (
	"strings"

	"pagezero/internal/memdoc"
	"pagezero/internal/problems"
)

// How the Problems panel presents the BASIC assistant: its problems carry
// the group of their check as the tag ("[BASIC assistant: arrays]" instead of
// the tool's name), so the findings of a kind read together, and choosing
// one shows its explanation (why, fixes, help, memory) in the help panel.

// assistGroups maps the keys of the assistant's findings to their group.
var assistGroups = map[string]string{
	"bas_same_var": "names", "bas_keyword_name": "names", "bas_capitals": "names", "bas_dialect_word": "names", "bas_port_word": "names", "bas_port_hint": "names",
	"bas_overflow": "values", "bas_string_long": "values", "bas_address": "values", "bas_byte": "values",
	"bas_div_zero": "values", "bas_int_range": "values", "bas_type_str_to_num": "values", "bas_type_num_to_str": "values",
	"bas_redim": "arrays", "bas_dim_after_use": "arrays", "bas_array_bound": "arrays", "bas_array_no_dim": "arrays",
	"bas_fn_undefined": "fn",
	"bas_for_depth":    "loops", "bas_next_no_for_any": "loops", "bas_next_no_for": "loops", "bas_next_cross": "loops",
	"bas_no_data": "data", "bas_out_of_data": "data",
	"bas_no_line": "flow", "bas_fall_into": "flow", "bas_return_main": "flow", "bas_unreachable": "flow",
	"bas_gosub_recursive": "flow", "bas_gosub_deep": "flow",
}

// problemTool is the tag of a problem in the panel: the group of an
// assistant's finding, else the tool's name.
func (s *state) problemTool(p problems.Problem) string {
	if t := s.mcGroupTag(p.Key); t != "" {
		return t
	}
	group := assistGroups[p.Key]
	if strings.HasPrefix(p.Key, "bas_rt_") {
		group = "run"
	}
	switch group {
	case "names":
		return s.tr.T("assist_group_names")
	case "values":
		return s.tr.T("assist_group_values")
	case "arrays":
		return s.tr.T("assist_group_arrays")
	case "fn":
		return s.tr.T("assist_group_fn")
	case "loops":
		return s.tr.T("assist_group_loops")
	case "data":
		return s.tr.T("assist_group_data")
	case "flow":
		return s.tr.T("assist_group_flow")
	case "run":
		return s.tr.T("assist_group_run")
	}
	return p.Tool
}

// explainProblem shows the explanation of a problem the user chose in the
// panel, when the assistant has a finding for it at its line.
func (s *state) explainProblem(p problems.Problem) {
	if !strings.HasPrefix(p.Key, "bas_") && !isMCKey(p.Key) || p.Line <= 0 {
		return
	}
	t := s.fgroup().cur()
	if t == nil || t.od == nil {
		return
	}
	d := s.assistFresh(t.od)
	if d == nil {
		return
	}
	for _, f := range d.all() {
		if f.Line == p.Line-1 && f.Key == p.Key {
			s.explainFinding(f, d.varsOf(f))
			return
		}
	}
}

// memoryHelp is the documentation of the address of a finding, "" for none.
func (s *state) memoryHelp(addr int) string {
	if addr < 0 || addr > 0xFFFF {
		return ""
	}
	set := s.memSet()
	c := set.Cell(uint16(addr))
	if c.Name() == "" {
		return ""
	}
	return s.tr.TF("assist_help_memory", map[string]any{"Title": c.Title()}) + "\n\n" +
		set.Markdown(c, memdoc.Options{Lang: s.memLangTag(), L: s.memLabels(), Compact: true})
}
