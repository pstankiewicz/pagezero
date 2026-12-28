package ui

// mcMessage translates the messages, reasons and quick fix titles of the machine
// code assistant (keys mc_* and mcrt_*, see internal/lang/mcassist). args are the
// values, shown as {{.Arg1}}, {{.Arg2}} and so on. Each ID is written out so the
// locale check can see it is used. ok is false for a key that is not one of them.
func (s *state) mcMessage(key string, args []string) (string, bool) {
	data := map[string]any{}
	for i, a := range args {
		data["Arg"+string(rune('1'+i))] = a
	}
	switch key {
	case "mc_branch_range":
		return s.tr.TF("mc_branch_range", data), true
	case "mc_imm_16bit":
		return s.tr.TF("mc_imm_16bit", data), true
	case "mc_missing_hash":
		return s.tr.TF("mc_missing_hash", data), true
	case "mc_zp_pointer_ff":
		return s.tr.TF("mc_zp_pointer_ff", data), true
	case "mc_zp_pointer_big":
		return s.tr.TF("mc_zp_pointer_big", data), true
	case "mc_jmp_indirect":
		return s.tr.TF("mc_jmp_indirect", data), true
	case "mc_abs_for_zp":
		return s.tr.TF("mc_abs_for_zp", data), true
	case "mc_write_readonly":
		return s.tr.TF("mc_write_readonly", data), true
	case "mc_write_unused":
		return s.tr.TF("mc_write_unused", data), true
	case "mc_write_rom":
		return s.tr.TF("mc_write_rom", data), true
	case "mc_no_rts":
		return s.tr.TF("mc_no_rts", data), true
	case "mc_dup_label":
		return s.tr.TF("mc_dup_label", data), true
	case "mc_undef_label":
		return s.tr.TF("mc_undef_label", data), true
	case "mc_scope_include":
		return s.tr.TF("mc_scope_include", data), true
	case "mc_scope_unread":
		return s.tr.TF("mc_scope_unread", data), true
	case "mc_scope_limit":
		return s.tr.TF("mc_scope_limit", data), true
	case "mc_scope_cut":
		return s.tr.TF("mc_scope_cut", data), true
	case "mc_unreachable":
		return s.tr.TF("mc_unreachable", data), true
	case "mc_irq_save":
		return s.tr.TF("mc_irq_save", data), true
	case "mc_irq_ack_vic":
		return s.tr.TF("mc_irq_ack_vic", data), true
	case "mc_irq_ack_cia":
		return s.tr.TF("mc_irq_ack_cia", data), true
	case "mc_irq_rti":
		return s.tr.TF("mc_irq_rti", data), true
	case "mc_stack":
		return s.tr.TF("mc_stack", data), true
	case "mc_smc":
		return s.tr.TF("mc_smc", data), true
	case "mc_illegal":
		return s.tr.TF("mc_illegal", data), true
	case "mc_no_origin":
		return s.tr.TF("mc_no_origin", data), true
	case "mc_segment_basic":
		return s.tr.TF("mc_segment_basic", data), true
	case "mc_segment_io":
		return s.tr.TF("mc_segment_io", data), true
	case "mc_segment_kernal":
		return s.tr.TF("mc_segment_kernal", data), true
	case "mc_segment_cross":
		return s.tr.TF("mc_segment_cross", data), true
	case "mc_c_volatile":
		return s.tr.TF("mc_c_volatile", data), true
	case "mc_c_local":
		return s.tr.TF("mc_c_local", data), true
	case "mc_c_loop":
		return s.tr.TF("mc_c_loop", data), true
	case "mc_c_write":
		return s.tr.TF("mc_c_write", data), true
	case "mc_why_branch":
		return s.tr.TF("mc_why_branch", data), true
	case "mc_why_imm":
		return s.tr.TF("mc_why_imm", data), true
	case "mc_why_hash":
		return s.tr.TF("mc_why_hash", data), true
	case "mc_why_zp_wrap":
		return s.tr.TF("mc_why_zp_wrap", data), true
	case "mc_why_zp_need":
		return s.tr.TF("mc_why_zp_need", data), true
	case "mc_why_jmp_ind":
		return s.tr.TF("mc_why_jmp_ind", data), true
	case "mc_why_zp_short":
		return s.tr.TF("mc_why_zp_short", data), true
	case "mc_why_readonly":
		return s.tr.TF("mc_why_readonly", data), true
	case "mc_why_rom":
		return s.tr.TF("mc_why_rom", data), true
	case "mc_why_rts":
		return s.tr.TF("mc_why_rts", data), true
	case "mc_why_labels":
		return s.tr.TF("mc_why_labels", data), true
	case "mc_why_dead":
		return s.tr.TF("mc_why_dead", data), true
	case "mc_why_irq_save":
		return s.tr.TF("mc_why_irq_save", data), true
	case "mc_why_irq_ack":
		return s.tr.TF("mc_why_irq_ack", data), true
	case "mc_why_irq_rti":
		return s.tr.TF("mc_why_irq_rti", data), true
	case "mc_why_stack":
		return s.tr.TF("mc_why_stack", data), true
	case "mc_why_smc":
		return s.tr.TF("mc_why_smc", data), true
	case "mc_why_illegal":
		return s.tr.TF("mc_why_illegal", data), true
	case "mc_why_origin":
		return s.tr.TF("mc_why_origin", data), true
	case "mc_why_segment":
		return s.tr.TF("mc_why_segment", data), true
	case "mc_why_c_vol":
		return s.tr.TF("mc_why_c_vol", data), true
	case "mc_why_c_local":
		return s.tr.TF("mc_why_c_local", data), true
	case "mc_why_c_loop":
		return s.tr.TF("mc_why_c_loop", data), true
	case "mc_fix_far_branch":
		return s.tr.TF("mc_fix_far_branch", data), true
	case "mc_fix_imm_lo":
		return s.tr.TF("mc_fix_imm_lo", data), true
	case "mc_fix_imm_hi":
		return s.tr.TF("mc_fix_imm_hi", data), true
	case "mc_fix_hash":
		return s.tr.TF("mc_fix_hash", data), true
	case "mc_fix_zp":
		return s.tr.TF("mc_fix_zp", data), true
	case "mc_fix_add_rts":
		return s.tr.TF("mc_fix_add_rts", data), true
	case "mc_fix_label":
		return s.tr.TF("mc_fix_label", data), true
	case "mc_fix_ack_vic":
		return s.tr.TF("mc_fix_ack_vic", data), true
	case "mc_fix_ea81":
		return s.tr.TF("mc_fix_ea81", data), true
	case "mc_fix_origin":
		return s.tr.TF("mc_fix_origin", data), true
	case "mc_fix_cpu":
		return s.tr.TF("mc_fix_cpu", data), true
	case "mc_fix_volatile":
		return s.tr.TF("mc_fix_volatile", data), true
	case "mc_fix_static":
		return s.tr.TF("mc_fix_static", data), true
	case "mc_fix_uchar":
		return s.tr.TF("mc_fix_uchar", data), true
	case "mcrt_jam":
		return s.tr.TF("mcrt_jam", data), true
	case "mcrt_brk":
		return s.tr.TF("mcrt_brk", data), true
	case "mcrt_stack_over":
		return s.tr.TF("mcrt_stack_over", data), true
	case "mcrt_stack_under":
		return s.tr.TF("mcrt_stack_under", data), true
	case "mcrt_bad_jump":
		return s.tr.TF("mcrt_bad_jump", data), true
	case "mcrt_bad_rts":
		return s.tr.TF("mcrt_bad_rts", data), true
	case "mcrt_io_exec":
		return s.tr.TF("mcrt_io_exec", data), true
	case "mcrt_why_jam":
		return s.tr.TF("mcrt_why_jam", data), true
	case "mcrt_why_brk":
		return s.tr.TF("mcrt_why_brk", data), true
	case "mcrt_why_stack":
		return s.tr.TF("mcrt_why_stack", data), true
	case "mcrt_why_under":
		return s.tr.TF("mcrt_why_under", data), true
	case "mcrt_why_bad_jump":
		return s.tr.TF("mcrt_why_bad_jump", data), true
	case "mcrt_why_io":
		return s.tr.TF("mcrt_why_io", data), true
	}
	if t, ok := s.pascalMessage(key, args); ok {
		return t, true
	}
	if t, ok := s.comalMessage(key, args); ok {
		return t, true
	}
	return s.forthMessage(key, args)
}
