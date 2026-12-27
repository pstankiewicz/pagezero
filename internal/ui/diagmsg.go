package ui

import (
	"errors"
	"strconv"

	"pagezero/internal/ide"
)

// errText is the text of an address or watchpoint error in the UI's language;
// any other error shows its own text. Each ID is written out so the locale
// check can see it is used.
func (s *state) errText(err error) string {
	var me *ide.MsgError
	if !errors.As(err, &me) {
		return err.Error()
	}
	data := map[string]any{"Arg1": ""}
	for i, a := range me.Args {
		data["Arg"+string(rune('1'+i))] = a
	}
	switch me.Key {
	case "addr_empty":
		return s.tr.TF("addr_empty", data)
	case "addr_range":
		return s.tr.TF("addr_range", data)
	case "addr_unknown":
		return s.tr.TF("addr_unknown", data)
	case "watch_access":
		return s.tr.TF("watch_access", data)
	case "watch_syntax":
		return s.tr.TF("watch_syntax", data)
	case "watch_length":
		return s.tr.TF("watch_length", data)
	case "watch_basicvar":
		return s.tr.TF("watch_basicvar", data)
	case "mark_kind":
		return s.tr.TF("mark_kind", data)
	case "mark_order":
		return s.tr.TF("mark_order", data)
	case "mark_full":
		return s.tr.TF("mark_full", data)
	case "mark_syntax":
		return s.tr.TF("mark_syntax", data)
	case "watchx_empty", "watchx_too_long", "watchx_syntax", "watchx_unknown", "watchx_div_zero", "watchx_addr",
		"watchx_read", "watchx_format", "watchx_reads", "watchx_no_value", "watchx_full":
		return s.watchErrText(me.Key, data["Arg1"].(string), me.Text)
	case "watch_range_order":
		return s.tr.TF("watch_range_order", data)
	case "xw_size":
		return s.tr.TF("xw_size", data)
	}
	return me.Text
}

// diagMessage translates the problems of the BASIC and structured BASIC
// builds (keys bas_*, sb_*, bld_*). args are the values of the message, shown
// as {{.Arg1}}, {{.Arg2}} and so on. Each ID is written out so the locale
// check can see it is used. ok is false for a key that is not one of them.
func (s *state) diagMessage(key string, args []string) (string, bool) {
	data := map[string]any{}
	for i, a := range args {
		data["Arg"+string(rune('1'+i))] = a
	}
	switch key {
	case "lint_unused_label":
		return s.tr.TF("lint_unused_label", data), true
	case "lint_branch_page":
		return s.tr.TF("lint_branch_page", data), true
	case "lint_index_page":
		return s.tr.TF("lint_index_page", data), true
	case "lint_slow_mode":
		return s.tr.TF("lint_slow_mode", data), true
	case "lint_rmw_indexed":
		return s.tr.TF("lint_rmw_indexed", data), true
	case "lint_tail_call":
		return s.tr.TF("lint_tail_call", data), true
	case "lint_inline":
		return s.tr.TF("lint_inline", data), true
	case "bas_no_line":
		return s.tr.TF("bas_no_line", data), true
	case "bas_same_var":
		return s.tr.TF("bas_same_var", data), true
	case "bas_keyword_name":
		return s.tr.TF("bas_keyword_name", data), true
	case "bas_capitals":
		return s.tr.TF("bas_capitals", data), true
	case "bld_pack_bigger":
		return s.tr.TF("bld_pack_bigger", data), true
	case "hot_patch_applied":
		return s.tr.TF("hot_patch_applied", data), true
	case "hot_patch_refused":
		data["Why"] = s.reloadWhy(reloadInfoOf(args))
		return s.tr.TF("hot_patch_refused", data), true
	case "bas_dialect_word":
		return s.tr.TF("bas_dialect_word", data), true
	case "bas_port_word":
		return s.tr.TF("bas_port_word", data), true
	case "bas_port_hint":
		data["Hint"] = s.tr.T("bas_port_h_" + args[2])
		return s.tr.TF("bas_port_hint", data), true
	case "bas_no_number":
		return s.tr.TF("bas_no_number", data), true
	case "bas_program_size":
		return s.tr.TF("bas_program_size", data), true
	case "bas_line_high":
		return s.tr.TF("bas_line_high", data), true
	case "bas_line_dup":
		return s.tr.TF("bas_line_dup", data), true
	case "bas_line_order":
		return s.tr.TF("bas_line_order", data), true
	case "bas_long_line":
		return s.tr.TF("bas_long_line", data), true
	case "bas_screen_line":
		return s.tr.TF("bas_screen_line", data), true
	case "bas_nul":
		return s.tr.TF("bas_nul", data), true
	case "bas_unterminated":
		return s.tr.TF("bas_unterminated", data), true
	case "bas_cc_unknown":
		return s.tr.TF("bas_cc_unknown", data), true
	case "bas_cc_repeat":
		return s.tr.TF("bas_cc_repeat", data), true
	case "bas_cc_zero":
		return s.tr.TF("bas_cc_zero", data), true
	case "bas_dir_name":
		return s.tr.TF("bas_dir_name", data), true
	case "bas_dir_unknown":
		return s.tr.TF("bas_dir_unknown", data), true
	case "bas_dir_ignored":
		return s.tr.TF("bas_dir_ignored", data), true
	case "bas_overflow":
		return s.tr.TF("bas_overflow", data), true
	case "bas_string_long":
		return s.tr.TF("bas_string_long", data), true
	case "bas_address":
		return s.tr.TF("bas_address", data), true
	case "bas_byte":
		return s.tr.TF("bas_byte", data), true
	case "bas_div_zero":
		return s.tr.TF("bas_div_zero", data), true
	case "bas_int_range":
		return s.tr.TF("bas_int_range", data), true
	case "bas_type_str_to_num":
		return s.tr.TF("bas_type_str_to_num", data), true
	case "bas_type_num_to_str":
		return s.tr.TF("bas_type_num_to_str", data), true
	case "bas_redim":
		return s.tr.TF("bas_redim", data), true
	case "bas_dim_after_use":
		return s.tr.TF("bas_dim_after_use", data), true
	case "bas_array_bound":
		return s.tr.TF("bas_array_bound", data), true
	case "bas_array_no_dim":
		return s.tr.TF("bas_array_no_dim", data), true
	case "bas_fn_undefined":
		return s.tr.TF("bas_fn_undefined", data), true
	case "bas_for_depth":
		return s.tr.TF("bas_for_depth", data), true
	case "bas_next_no_for_any":
		return s.tr.TF("bas_next_no_for_any", data), true
	case "bas_next_no_for":
		return s.tr.TF("bas_next_no_for", data), true
	case "bas_next_cross":
		return s.tr.TF("bas_next_cross", data), true
	case "bas_no_data":
		return s.tr.TF("bas_no_data", data), true
	case "bas_out_of_data":
		return s.tr.TF("bas_out_of_data", data), true
	case "bas_fall_into":
		return s.tr.TF("bas_fall_into", data), true
	case "bas_return_main":
		return s.tr.TF("bas_return_main", data), true
	case "bas_unreachable":
		return s.tr.TF("bas_unreachable", data), true
	case "bas_gosub_recursive":
		return s.tr.TF("bas_gosub_recursive", data), true
	case "bas_gosub_deep":
		return s.tr.TF("bas_gosub_deep", data), true
	case "bas_rt_plain":
		return s.tr.TF("bas_rt_plain", data), true
	case "bas_rt_end":
		return s.tr.TF("bas_rt_end", data), true
	case "bas_rt_break":
		return s.tr.TF("bas_rt_break", data), true
	case "bas_rt_subscript":
		return s.tr.TF("bas_rt_subscript", data), true
	case "bas_rt_zero":
		return s.tr.TF("bas_rt_zero", data), true
	case "bas_rt_redim":
		return s.tr.TF("bas_rt_redim", data), true
	case "sb_too_long":
		return s.tr.TF("sb_too_long", data), true
	case "sb_asm_no_end":
		return s.tr.TF("sb_asm_no_end", data), true
	case "sb_inc_quote":
		return s.tr.TF("sb_inc_quote", data), true
	case "sb_inc_close":
		return s.tr.TF("sb_inc_close", data), true
	case "sb_inc_trailing":
		return s.tr.TF("sb_inc_trailing", data), true
	case "sb_inc_empty":
		return s.tr.TF("sb_inc_empty", data), true
	case "sb_inc_deep":
		return s.tr.TF("sb_inc_deep", data), true
	case "sb_inc_nofs":
		return s.tr.TF("sb_inc_nofs", data), true
	case "sb_inc_cycle":
		return s.tr.TF("sb_inc_cycle", data), true
	case "sb_inc_read":
		return s.tr.TF("sb_inc_read", data), true
	case "sb_too_many_vars":
		return s.tr.TF("sb_too_many_vars", data), true
	case "sb_emit_long":
		return s.tr.TF("sb_emit_long", data), true
	case "sb_emit_reserved":
		return s.tr.TF("sb_emit_reserved", data), true
	case "sb_emit_keyword":
		return s.tr.TF("sb_emit_keyword", data), true
	case "sb_unassigned_n":
		return s.tr.TF("sb_unassigned_n", data), true
	case "sb_unassigned_s":
		return s.tr.TF("sb_unassigned_s", data), true
	case "sb_asm_origin":
		return s.tr.TF("sb_asm_origin", data), true
	case "sb_asm_noasm":
		return s.tr.TF("sb_asm_noasm", data), true
	case "sb_asm_err":
		return s.tr.TF("sb_asm_err", data), true
	case "sb_asm_empty":
		return s.tr.TF("sb_asm_empty", data), true
	case "sb_asm_fit":
		return s.tr.TF("sb_asm_fit", data), true
	case "sb_data_settle":
		return s.tr.TF("sb_data_settle", data), true
	case "sb_line_over":
		return s.tr.TF("sb_line_over", data), true
	case "sb_long":
		return s.tr.TF("sb_long", data), true
	case "sb_screen":
		return s.tr.TF("sb_screen", data), true
	case "sb_machine_dialect":
		return s.tr.TF("sb_machine_dialect", data), true
	case "sb_first_line":
		return s.tr.TF("sb_first_line", data), true
	case "sb_cannot_here":
		return s.tr.TF("sb_cannot_here", data), true
	case "sb_over_65535":
		return s.tr.TF("sb_over_65535", data), true
	case "sb_label_end":
		return s.tr.TF("sb_label_end", data), true
	case "sb_const_label":
		return s.tr.TF("sb_const_label", data), true
	case "sb_label_again":
		return s.tr.TF("sb_label_again", data), true
	case "sb_const_syntax":
		return s.tr.TF("sb_const_syntax", data), true
	case "sb_const_again":
		return s.tr.TF("sb_const_again", data), true
	case "sb_define_unknown":
		return s.tr.TF("sb_define_unknown", data), true
	case "sb_define_clash":
		return s.tr.TF("sb_define_clash", data), true
	case "sb_define_skipped":
		return s.tr.TF("sb_define_skipped", data), true
	case "sb_define_dup":
		return s.tr.TF("sb_define_dup", data), true
	case "sb_define_string":
		return s.tr.TF("sb_define_string", data), true
	case "sb_sub_syntax":
		return s.tr.TF("sb_sub_syntax", data), true
	case "sb_sub_parens":
		return s.tr.TF("sb_sub_parens", data), true
	case "sb_sub_params":
		return s.tr.TF("sb_sub_params", data), true
	case "sb_param_again":
		return s.tr.TF("sb_param_again", data), true
	case "sb_no_end":
		return s.tr.TF("sb_no_end", data), true
	case "sb_cannot_start":
		return s.tr.TF("sb_cannot_start", data), true
	case "sb_next_open":
		return s.tr.TF("sb_next_open", data), true
	case "sb_sub_nested":
		return s.tr.TF("sb_sub_nested", data), true
	case "sb_without":
		return s.tr.TF("sb_without", data), true
	case "sb_else_twice":
		return s.tr.TF("sb_else_twice", data), true
	case "sb_elseif_syntax":
		return s.tr.TF("sb_elseif_syntax", data), true
	case "sb_else_alone":
		return s.tr.TF("sb_else_alone", data), true
	case "sb_keyword_name":
		return s.tr.TF("sb_keyword_name", data), true
	case "sb_for_once":
		return s.tr.TF("sb_for_once", data), true
	case "sb_loop_jump":
		s.loopJumpCounts(data, args)
		return s.tr.TF("sb_loop_jump", data), true
	case "sb_loop_jump_subs":
		s.loopJumpCounts(data, args)
		return s.tr.TF("sb_loop_jump_subs", data), true
	case "sb_varconst_type":
		return s.tr.TF("sb_varconst_type", data), true
	case "sb_const_expr":
		return s.tr.TF("sb_const_expr", data), true
	case "sb_const_expr_var":
		return s.tr.TF("sb_const_expr_var", data), true
	case "sb_const_expr_pow":
		return s.tr.TF("sb_const_expr_pow", data), true
	case "sb_const_expr_frac":
		return s.tr.TF("sb_const_expr_frac", data), true
	case "sb_const_expr_div":
		return s.tr.TF("sb_const_expr_div", data), true
	case "sb_const_expr_range":
		return s.tr.TF("sb_const_expr_range", data), true
	case "sb_label_dropped":
		return s.tr.TF("sb_label_dropped", data), true
	case "sb_def_dropped":
		return s.tr.TF("sb_def_dropped", data), true
	case "sb_pack_arg":
		return s.tr.TF("sb_pack_arg", data), true
	case "sb_without_loop":
		return s.tr.TF("sb_without_loop", data), true
	case "sb_loop_mismatch":
		return s.tr.TF("sb_loop_mismatch", data), true
	case "sb_no_condition":
		return s.tr.TF("sb_no_condition", data), true
	case "sb_cond_syntax":
		return s.tr.TF("sb_cond_syntax", data), true
	case "sb_label_value":
		return s.tr.TF("sb_label_value", data), true
	case "sb_no_numbers":
		return s.tr.TF("sb_no_numbers", data), true
	case "sb_no_numbers_r":
		return s.tr.TF("sb_no_numbers_r", data), true
	case "sb_no_label":
		return s.tr.TF("sb_no_label", data), true
	case "sb_inside_stmt":
		return s.tr.TF("sb_inside_stmt", data), true
	case "sb_label_missing":
		return s.tr.TF("sb_label_missing", data), true
	case "sb_exit_outside":
		return s.tr.TF("sb_exit_outside", data), true
	case "sb_call_syntax":
		return s.tr.TF("sb_call_syntax", data), true
	case "sb_args_close":
		return s.tr.TF("sb_args_close", data), true
	case "sb_no_sub":
		return s.tr.TF("sb_no_sub", data), true
	case "sb_arg_count":
		return s.tr.TF("sb_arg_count", data), true
	case "sb_arg_missing":
		return s.tr.TF("sb_arg_missing", data), true
	case "sb_proc_syntax":
		return s.tr.TF("sb_proc_syntax", data), true
	case "sb_func_syntax":
		return s.tr.TF("sb_func_syntax", data), true
	case "sb_proc_nested":
		return s.tr.TF("sb_proc_nested", data), true
	case "sb_local_syntax":
		return s.tr.TF("sb_local_syntax", data), true
	case "sb_local_again":
		return s.tr.TF("sb_local_again", data), true
	case "sb_local_clash":
		return s.tr.TF("sb_local_clash", data), true
	case "sb_local_outside":
		return s.tr.TF("sb_local_outside", data), true
	case "sb_func_return":
		return s.tr.TF("sb_func_return", data), true
	case "sb_proc_return":
		return s.tr.TF("sb_proc_return", data), true
	case "sb_proc_value":
		return s.tr.TF("sb_proc_value", data), true
	case "sb_no_proc":
		return s.tr.TF("sb_no_proc", data), true
	case "sb_fn_call":
		return s.tr.TF("sb_fn_call", data), true
	case "sb_case_first":
		return s.tr.TF("sb_case_first", data), true
	case "sb_case_after_else":
		return s.tr.TF("sb_case_after_else", data), true
	case "sb_case_value":
		return s.tr.TF("sb_case_value", data), true
	case "sb_select_value":
		return s.tr.TF("sb_select_value", data), true
	case "sb_inc_outside":
		return s.tr.TF("sb_inc_outside", data), true
	case "bld_machine_dialect":
		return s.tr.TF("bld_machine_dialect", data), true
	case "bld_not_converted":
		return s.tr.TF("bld_not_converted", data), true
	case "bas_mem_over":
		return s.tr.TF("bas_mem_over", data), true
	case "bas_mem_low":
		return s.tr.TF("bas_mem_low", data), true
	case "bas_mem_top":
		return s.tr.TF("bas_mem_top", data), true
	}
	return s.mcMessage(key, args)
}

// reloadInfoOf reads the reason of a refused Apply Changes back from the values of its
// Problems entry: the reason's ID, the detail and two addresses in hex.
func reloadInfoOf(args []string) ide.ReloadInfo {
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	hex := func(t string) uint16 {
		v, err := strconv.ParseUint(t, 16, 16)
		if err != nil {
			return 0
		}
		return uint16(v)
	}
	return ide.ReloadInfo{Reason: ide.ReloadReasonByID(arg(0)), Detail: arg(1), At: hex(arg(2)), To: hex(arg(3))}
}

// loopJumpCounts adds the line and cycle counts of a loop-jump message to
// data with the right plural form (Arg3 is the lines, Arg4 the cycles).
func (s *state) loopJumpCounts(data map[string]any, args []string) {
	n := func(i int) int {
		if i >= len(args) {
			return 0
		}
		v, _ := strconv.Atoi(args[i])
		return v
	}
	data["LinesText"] = s.plural("bc_lines", n(2))
	data["CyclesText"] = s.plural("cycles", n(3))
}
