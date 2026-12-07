package gfxed

import "pagezero/internal/gfx"

// RuleText is the text of a VIC-II rule an edit or export would break, in the
// UI's language.
func (e *Editor) RuleText(ce *gfx.ConstraintError) string { return e.ruleText(ce) }

// ruleText is the text of a VIC-II rule the edit would break, in the UI's
// language. Each ID is written out so the locale check can see it is used.
func (e *Editor) ruleText(ce *gfx.ConstraintError) string {
	data := map[string]any{"Arg1": ce.Arg}
	switch ce.Key {
	case "gfx_rule_set_max":
		return e.tr.TF("gfx_rule_set_max", data)
	case "gfx_rule_set_min":
		return e.tr.T("gfx_rule_set_min")
	case "gfx_rule_align":
		return e.tr.T("gfx_rule_align")
	case "gfx_rule_overlay_hires":
		return e.tr.T("gfx_rule_overlay_hires")
	case "gfx_rule_overlay_multi":
		return e.tr.T("gfx_rule_overlay_multi")
	case "gfx_rule_overlay_first":
		return e.tr.T("gfx_rule_overlay_first")
	case "gfx_rule_overlay_on":
		return e.tr.T("gfx_rule_overlay_on")
	case "gfx_rule_ecm_chars":
		return e.tr.T("gfx_rule_ecm_chars")
	case "gfx_rule_ecm_bg":
		return e.tr.T("gfx_rule_ecm_bg")
	case "gfx_rule_bg_ecm":
		return e.tr.T("gfx_rule_bg_ecm")
	case "gfx_rule_fli_bug":
		return e.tr.T("gfx_rule_fli_bug")
	case "gfx_rule_nufli_colour":
		return e.tr.TF("gfx_rule_nufli_colour", data)
	case "gfx_rule_nufli_pair":
		return e.tr.T("gfx_rule_nufli_pair")
	case "gfx_rule_nufli_shared":
		return e.tr.TF("gfx_rule_nufli_shared", data)
	case "gfx_rule_nufli_cell":
		return e.tr.TF("gfx_rule_nufli_cell", data)
	case "gfx_rule_nufli_fixed":
		return e.tr.T("gfx_rule_nufli_fixed")
	}
	return e.tr.T("gfx_refused_other")
}
