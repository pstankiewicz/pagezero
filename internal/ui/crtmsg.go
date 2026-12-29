package ui

// crtMessage translates the problems of cartridge targets: the project file
// issues (crt_cfg_*), the build problems and the .crt reader's. Each ID is
// written out so the locale check can see it is used. ok is false for a key
// that is not one of them.
func (s *state) crtMessage(key, arg string) (string, bool) {
	args := map[string]any{"Value": arg}
	switch key {
	case "crt_bad_signature":
		return s.tr.T("crt_bad_signature"), true
	case "crt_truncated":
		return s.tr.T("crt_truncated"), true
	case "crt_too_big":
		return s.tr.TF("crt_too_big", args), true
	case "crt_bad_header":
		return s.tr.TF("crt_bad_header", args), true
	case "crt_bad_name":
		return s.tr.TF("crt_bad_name", args), true
	case "crt_bad_hardware":
		return s.tr.TF("crt_bad_hardware", args), true
	case "crt_bad_mode":
		return s.tr.TF("crt_bad_mode", args), true
	case "crt_bad_chip":
		return s.tr.TF("crt_bad_chip", args), true
	case "crt_bad_size":
		return s.tr.TF("crt_bad_size", args), true
	case "crt_bad_address":
		return s.tr.TF("crt_bad_address", args), true
	case "crt_bad_bank":
		return s.tr.TF("crt_bad_bank", args), true
	case "crt_duplicate_chip":
		return s.tr.TF("crt_duplicate_chip", args), true
	case "crt_missing_bank":
		return s.tr.TF("crt_missing_bank", args), true
	case "crt_no_chips":
		return s.tr.TF("crt_no_chips", args), true
	case "crt_trailing":
		return s.tr.T("crt_trailing"), true
	case "crt_no_boot":
		return s.tr.TF("crt_no_boot", args), true
	case "crt_overlap":
		return s.tr.TF("crt_overlap", args), true
	case "crt_outside":
		return s.tr.TF("crt_outside", args), true
	case "crt_bank_count":
		return s.tr.TF("crt_bank_count", args), true
	case "crt_unknown_type":
		return s.tr.TF("crt_unknown_type", args), true
	case "crt_bad_eapi":
		return s.tr.TF("crt_bad_eapi", args), true
	case "crt_input_read":
		return s.tr.TF("crt_input_read", args), true
	case "crt_input_short":
		return s.tr.TF("crt_input_short", args), true
	case "crt_input_range":
		return s.tr.TF("crt_input_range", args), true
	case "crt_cfg_type":
		return s.tr.TF("crt_cfg_type", args), true
	case "crt_cfg_name":
		return s.tr.TF("crt_cfg_name", args), true
	case "crt_cfg_no_input":
		return s.tr.T("crt_cfg_no_input"), true
	case "crt_cfg_input":
		return s.tr.T("crt_cfg_input"), true
	case "crt_cfg_chip":
		return s.tr.TF("crt_cfg_chip", args), true
	case "crt_cfg_bank":
		return s.tr.TF("crt_cfg_bank", args), true
	case "crt_cfg_address":
		return s.tr.TF("crt_cfg_address", args), true
	case "crt_cfg_target":
		return s.tr.TF("crt_cfg_target", args), true
	case "crt_cfg_fields":
		return s.tr.T("crt_cfg_fields"), true
	case "crt_cfg_sources":
		return s.tr.T("crt_cfg_sources"), true
	case "crt_cfg_many":
		return s.tr.TF("crt_cfg_many", args), true
	case "crt_cfg_eapi":
		return s.tr.TF("crt_cfg_eapi", args), true
	case "crt_cfg_range":
		return s.tr.TF("crt_cfg_range", args), true
	case "crt_cfg_spread":
		return s.tr.TF("crt_cfg_spread", args), true
	}
	return "", false
}
