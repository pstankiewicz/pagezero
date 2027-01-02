package ui

import "fmt"

// prjMessage translates the problems of the project file, of paths, of disk
// images and of builds (keys prj_*, path_*, disk_*, bld_*). Each ID is written
// out so the locale check can see it is used. ok is false for a key that is
// not one of them.
func (s *state) prjMessage(key, arg string) (string, bool) {
	args := map[string]any{"Value": arg}
	switch key {
	case "path_empty":
		return s.tr.T("path_empty"), true
	case "path_long":
		return s.tr.T("path_long"), true
	case "path_utf8":
		return s.tr.T("path_utf8"), true
	case "path_absolute":
		return s.tr.T("path_absolute"), true
	case "path_backslash":
		return s.tr.T("path_backslash"), true
	case "path_colon":
		return s.tr.T("path_colon"), true
	case "path_char":
		return s.tr.TF("path_char", args), true
	case "path_empty_element":
		return s.tr.T("path_empty_element"), true
	case "path_dots":
		return s.tr.TF("path_dots", args), true
	case "path_trailing":
		return s.tr.TF("path_trailing", args), true
	case "path_reserved":
		return s.tr.TF("path_reserved", args), true
	case "path_root":
		return s.tr.TF("path_root", args), true
	case "path_resolve":
		return s.tr.TF("path_resolve", args), true
	case "path_symlink":
		return s.tr.TF("path_symlink", args), true
	case "prj_syntax":
		var line, col int
		if n, _ := fmt.Sscanf(arg, "%d:%d", &line, &col); n == 2 && line > 0 && col > 0 {
			return s.tr.TF("prj_syntax_at", map[string]any{"Line": line, "Col": col}), true
		}
		return s.tr.T("prj_syntax_plain"), true
	case "prj_open":
		return s.tr.TF("prj_open", args), true
	case "prj_too_big":
		return s.tr.TF("prj_too_big", args), true
	case "prj_unknown_key":
		return s.tr.TF("prj_unknown_key", args), true
	case "prj_forbidden_key":
		return s.tr.TF("prj_forbidden_key", args), true
	case "prj_name":
		return s.tr.TF("prj_name", args), true
	case "prj_machine":
		return s.tr.TF("prj_machine", args), true
	case "prj_machine_syntax":
		return s.tr.TF("prj_machine_syntax", args), true
	case "prj_expansion":
		return s.tr.TF("prj_expansion", args), true
	case "prj_expansion_machine":
		return s.tr.TF("prj_expansion_machine", args), true
	case "prj_c64_only":
		return s.tr.TF("prj_c64_only", args), true
	case "prj_default_profile":
		return s.tr.T("prj_default_profile"), true
	case "prj_profile":
		return s.tr.TF("prj_profile", args), true
	case "prj_define":
		return s.tr.TF("prj_define", args), true
	case "prj_no_targets":
		return s.tr.T("prj_no_targets"), true
	case "prj_many_targets":
		return s.tr.TF("prj_many_targets", args), true
	case "prj_target_name":
		return s.tr.TF("prj_target_name", args), true
	case "prj_target_dup":
		return s.tr.TF("prj_target_dup", args), true
	case "prj_language":
		return s.tr.TF("prj_language", args), true
	case "prj_assembler":
		return s.tr.TF("prj_assembler", args), true
	case "prj_assembler_lang":
		return s.tr.TF("prj_assembler_lang", args), true
	case "prj_dialect":
		return s.tr.TF("prj_dialect", args), true
	case "prj_dialect_pascal":
		return s.tr.TF("prj_dialect_pascal", args), true
	case "prj_dialect_lang":
		return s.tr.T("prj_dialect_lang"), true
	case "prj_basic_start":
		return s.tr.TF("prj_basic_start", args), true
	case "prj_basic_start_lang":
		return s.tr.T("prj_basic_start_lang"), true
	case "prj_mospeed_lang":
		return s.tr.TF("prj_mospeed_lang", args), true
	case "prj_mospeed_many":
		return s.tr.TF("prj_mospeed_many", args), true
	case "prj_mospeed_option":
		return s.tr.TF("prj_mospeed_option", args), true
	case "prj_compiler":
		return s.tr.TF("prj_compiler", args), true
	case "prj_compiler_lang":
		return s.tr.TF("prj_compiler_lang", args), true
	case "prj_optimize":
		return s.tr.TF("prj_optimize", args), true
	case "prj_optimize_lang":
		return s.tr.T("prj_optimize_lang"), true
	case "prj_include_lang":
		return s.tr.T("prj_include_lang"), true
	case "prj_include_many":
		return s.tr.TF("prj_include_many", args), true
	case "prj_drive_code_many":
		return s.tr.TF("prj_drive_code_many", args), true
	case "prj_disk_sources":
		return s.tr.T("prj_disk_sources"), true
	case "prj_disk_fields":
		return s.tr.T("prj_disk_fields"), true
	case "prj_no_sources":
		return s.tr.T("prj_no_sources"), true
	case "prj_many_sources":
		return s.tr.TF("prj_many_sources", args), true
	case "prj_source_dup":
		return s.tr.TF("prj_source_dup", args), true
	case "prj_output_disk":
		return s.tr.T("prj_output_disk"), true
	case "prj_output_cart":
		return s.tr.T("prj_output_cart"), true
	case "prj_output_forth":
		return s.tr.T("prj_output_forth"), true
	case "prj_output_comal":
		return s.tr.T("prj_output_comal"), true
	case "prj_output_pascal":
		return s.tr.T("prj_output_pascal"), true
	case "prj_start":
		return s.tr.T("prj_start"), true
	case "prj_output_ext":
		return s.tr.T("prj_output_ext"), true
	case "prj_output_overwrites":
		return s.tr.TF("prj_output_overwrites", args), true
	case "prj_output_same":
		return s.tr.TF("prj_output_same", args), true
	case "prj_prog8c":
		return s.tr.T("prj_prog8c"), true
	case "prj_prog8_arg":
		return s.tr.TF("prj_prog8_arg", args), true
	case "prj_segment_name":
		return s.tr.TF("prj_segment_name", args), true
	case "prj_segment_dup":
		return s.tr.TF("prj_segment_dup", args), true
	case "prj_segment_start":
		return s.tr.TF("prj_segment_start", args), true
	case "prj_segment_size":
		return s.tr.TF("prj_segment_size", args), true
	case "prj_segment_overlap":
		return s.tr.TF("prj_segment_overlap", args), true
	case "prj_disk_no_target":
		return s.tr.TF("prj_disk_no_target", args), true
	case "prj_needs_unknown":
		return s.tr.TF("prj_needs_unknown", args), true
	case "prj_needs_cycle":
		return s.tr.TF("prj_needs_cycle", args), true
	case "prj_needs_many":
		return s.tr.TF("prj_needs_many", args), true
	case "bld_needs_failed":
		return s.tr.TF("bld_needs_failed", args), true
	case "prj_disk_in_disk":
		return s.tr.TF("prj_disk_in_disk", args), true
	case "prj_disk_empty":
		return s.tr.T("prj_disk_empty"), true
	case "prj_disk_many":
		return s.tr.TF("prj_disk_many", args), true
	case "prj_disk_name_used":
		return s.tr.TF("prj_disk_name_used", args), true
	case "prj_disk_target_required":
		return s.tr.T("prj_disk_target_required"), true
	case "prj_disk_self":
		return s.tr.T("prj_disk_self"), true
	case "prj_disk_interleave":
		return s.tr.TF("prj_disk_interleave", args), true
	case "prj_disk_type":
		return s.tr.TF("prj_disk_type", args), true
	case "disk_tracks":
		return s.tr.T("disk_tracks"), true
	case "disk_tracks_fixed":
		return s.tr.TF("disk_tracks_fixed", args), true
	case "disk_name_empty":
		return s.tr.TF("disk_name_empty", args), true
	case "disk_name_long":
		return s.tr.TF("disk_name_long", args), true
	case "disk_id_length":
		return s.tr.T("disk_id_length"), true
	case "disk_char_forbidden":
		return s.tr.TF("disk_char_forbidden", args), true
	case "disk_char_non_ascii":
		return s.tr.T("disk_char_non_ascii"), true
	case "disk_char_no_petscii":
		return s.tr.TF("disk_char_no_petscii", args), true
	case "disk_full":
		return s.tr.TF("disk_full", args), true
	case "disk_dir_full":
		return s.tr.T("disk_dir_full"), true
	case "disk_duplicate":
		return s.tr.TF("disk_duplicate", args), true
	case "prj_tape_fields":
		return s.tr.T("prj_tape_fields"), true
	case "prj_tape_ntsc":
		return s.tr.T("prj_tape_ntsc"), true
	case "prj_tap_name":
		return s.tr.T("prj_tap_name"), true
	case "prj_tape_empty":
		return s.tr.T("prj_tape_empty"), true
	case "disk_tape_name_long":
		return s.tr.T("disk_tape_name_long"), true
	case "disk_tape_no_data":
		return s.tr.T("disk_tape_no_data"), true
	case "disk_tape_not_prg":
		return s.tr.T("disk_tape_not_prg"), true
	case "disk_tape_too_large":
		return s.tr.T("disk_tape_too_large"), true
	case "disk_tape_full":
		return s.tr.T("disk_tape_full"), true
	case "disk_tape_big":
		return s.tr.T("disk_tape_big"), true
	case "disk_tape_prg_only":
		return s.tr.T("disk_tape_prg_only"), true
	case "prj_tape_many":
		return s.tr.TF("prj_tape_many", args), true
	case "prj_tape_type":
		return s.tr.TF("prj_tape_type", args), true
	case "disk_other":
		return s.tr.TF("disk_other", args), true
	case "bld_no_target":
		return s.tr.TF("bld_no_target", args), true
	case "bld_profile":
		return s.tr.TF("bld_profile", args), true
	case "bld_define_name":
		return s.tr.TF("bld_define_name", args), true
	case "bld_define_value":
		return s.tr.TF("bld_define_value", args), true
	case "bld_define_lang":
		return s.tr.TF("bld_define_lang", args), true
	case "bld_define_many":
		return s.tr.TF("bld_define_many", args), true
	case "bld_machine":
		return s.tr.TF("bld_machine", args), true
	case "bld_c64_only":
		return s.tr.TF("bld_c64_only", args), true
	case "bld_source_file":
		return s.tr.TF("bld_source_file", args), true
	case "bld_replace":
		return s.tr.TF("bld_replace", args), true
	case "bld_no_compiler":
		return s.tr.TF("bld_no_compiler", args), true
	case "bld_no_c_compiler":
		return s.tr.T("bld_no_c_compiler"), true
	case "bld_no_output":
		return s.tr.TF("bld_no_output", args), true
	case "bld_output_size":
		return s.tr.TF("bld_output_size", args), true
	case "bld_one_source":
		return s.tr.TF("bld_one_source", args), true
	case "bld_assembler":
		return s.tr.TF("bld_assembler", args), true
	case "bld_compiler":
		return s.tr.TF("bld_compiler", args), true
	case "bld_optimize":
		return s.tr.TF("bld_optimize", args), true
	case "bld_outside":
		return s.tr.TF("bld_outside", args), true
	case "bld_symlink":
		return s.tr.TF("bld_symlink", args), true
	case "bld_not_regular":
		return s.tr.TF("bld_not_regular", args), true
	case "bld_input_regular":
		return s.tr.T("bld_input_regular"), true
	case "bld_input_big":
		return s.tr.T("bld_input_big"), true
	case "bld_too_large":
		return s.tr.TF("bld_too_large", args), true
	case "bld_nothing":
		return s.tr.T("bld_nothing"), true
	case "bld_zpasm_assumed_acme":
		return s.tr.TF("bld_zpasm_assumed_acme", args), true
	case "bld_not_c_source":
		return s.tr.TF("bld_not_c_source", args), true
	case "bld_include_dir":
		return s.tr.TF("bld_include_dir", args), true
	case "prj_sid_chips_many":
		return s.tr.TF("prj_sid_chips_many", args), true
	case "prj_sid_chip":
		return s.tr.TF("prj_sid_chip", args), true
	case "prj_sid_chip_dup":
		return s.tr.TF("prj_sid_chip_dup", args), true
	case "prj_music_many":
		return s.tr.TF("prj_music_many", args), true
	case "prj_music_name":
		return s.tr.TF("prj_music_name", args), true
	case "prj_music_dup":
		return s.tr.TF("prj_music_dup", args), true
	case "prj_music_file":
		return s.tr.TF("prj_music_file", args), true
	case "prj_music_tracker":
		return s.tr.TF("prj_music_tracker", args), true
	case "prj_music_song":
		return s.tr.T("prj_music_song"), true
	case "prj_music_song_ext":
		return s.tr.TF("prj_music_song_ext", args), true
	case "prj_music_no_song":
		return s.tr.T("prj_music_no_song"), true
	case "prj_tiles_many":
		return s.tr.TF("prj_tiles_many", args), true
	case "prj_tiles_file":
		return s.tr.TF("prj_tiles_file", args), true
	case "prj_tiles_out":
		return s.tr.TF("prj_tiles_out", args), true
	case "prj_tiles_dup":
		return s.tr.TF("prj_tiles_dup", args), true
	case "prj_tiles_map":
		return s.tr.TF("prj_tiles_map", args), true
	case "prj_tiles_layout":
		return s.tr.TF("prj_tiles_layout", args), true
	case "prj_tiles_include":
		return s.tr.TF("prj_tiles_include", args), true
	case "bld_tiles":
		return s.tr.TF("bld_tiles", args), true
	case "prj_pack":
		return s.tr.TF("prj_pack", args), true
	case "prj_pack_lang":
		return s.tr.T("prj_pack_lang"), true
	case "prj_pack_start":
		return s.tr.TF("prj_pack_start", args), true
	case "prj_pack_fields":
		return s.tr.T("prj_pack_fields"), true
	case "prj_pack_many":
		return s.tr.TF("prj_pack_many", args), true
	case "prj_pack_option":
		return s.tr.TF("prj_pack_option", args), true
	case "prj_pack_data":
		return s.tr.T("prj_pack_data"), true
	case "bld_pack_no_exomizer":
		return s.tr.T("bld_pack_no_exomizer"), true
	case "bld_pack_no_tool":
		return s.tr.TF("bld_pack_no_tool", args), true
	case "bld_pack_unknown":
		return s.tr.TF("bld_pack_unknown", args), true
	case "bld_pack_bad_program":
		return s.tr.TF("bld_pack_bad_program", args), true
	case "bld_pack_no_start":
		return s.tr.TF("bld_pack_no_start", args), true
	case "bld_pack_no_output":
		return s.tr.TF("bld_pack_no_output", args), true
	case "bld_pack_big":
		return s.tr.TF("bld_pack_big", args), true
	}
	switch key {
	case "prj_preload_item":
		return s.tr.T("prj_preload_item"), true
	case "prj_preload_address":
		return s.tr.TF("prj_preload_address", args), true
	case "prj_preload_bytes":
		return s.tr.TF("prj_preload_bytes", args), true
	case "prj_preload_range":
		return s.tr.TF("prj_preload_range", args), true
	case "prj_preload_reserved":
		return s.tr.TF("prj_preload_reserved", args), true
	}
	if m, ok := s.disk8Message(key, args); ok {
		return m, true
	}
	return s.loaderMessage(key, args)
}

// prjKeys lists the keys prjMessage knows (for tests).
var prjKeys = []string{
	"prj_preload_item",
	"prj_preload_address",
	"prj_preload_bytes",
	"prj_preload_range",
	"prj_preload_reserved",
	"path_empty",
	"path_long",
	"path_utf8",
	"path_absolute",
	"path_backslash",
	"path_colon",
	"path_char",
	"path_empty_element",
	"path_dots",
	"path_trailing",
	"path_reserved",
	"path_root",
	"path_resolve",
	"path_symlink",
	"prj_syntax",
	"prj_open",
	"prj_too_big",
	"prj_unknown_key",
	"prj_forbidden_key",
	"prj_name",
	"prj_machine",
	"prj_machine_syntax",
	"prj_expansion",
	"prj_expansion_machine",
	"prj_c64_only",
	"prj_default_profile",
	"prj_profile",
	"prj_define",
	"prj_no_targets",
	"prj_many_targets",
	"prj_target_name",
	"prj_target_dup",
	"prj_language",
	"prj_assembler",
	"prj_assembler_lang",
	"prj_dialect",
	"prj_dialect_pascal",
	"prj_dialect_lang",
	"prj_basic_start",
	"prj_basic_start_lang",
	"prj_mospeed_lang",
	"prj_mospeed_many",
	"prj_mospeed_option",
	"prj_compiler",
	"prj_compiler_lang",
	"prj_optimize",
	"prj_optimize_lang",
	"prj_include_lang",
	"prj_include_many",
	"prj_drive_code_many",
	"prj_disk_sources",
	"prj_disk_fields",
	"prj_no_sources",
	"prj_many_sources",
	"prj_source_dup",
	"prj_output_disk",
	"prj_output_cart",
	"prj_output_forth",
	"prj_output_comal",
	"prj_output_pascal",
	"prj_start",
	"prj_output_ext",
	"prj_output_overwrites",
	"prj_output_same",
	"prj_prog8c",
	"prj_prog8_arg",
	"prj_segment_name",
	"prj_segment_dup",
	"prj_segment_start",
	"prj_segment_size",
	"prj_segment_overlap",
	"prj_disk_no_target",
	"prj_needs_unknown",
	"prj_needs_cycle",
	"prj_needs_many",
	"bld_needs_failed",
	"prj_disk_in_disk",
	"prj_disk_empty",
	"prj_disk_many",
	"prj_disk_name_used",
	"prj_disk_target_required",
	"prj_disk_self",
	"prj_disk_interleave",
	"prj_disk_type",
	"prj_sid_chips_many",
	"prj_sid_chip",
	"prj_sid_chip_dup",
	"prj_music_many",
	"prj_music_name",
	"prj_music_dup",
	"prj_music_file",
	"prj_music_tracker",
	"prj_music_song",
	"prj_music_song_ext",
	"prj_music_no_song",
	"prj_tiles_many",
	"prj_tiles_file",
	"prj_tiles_out",
	"prj_tiles_dup",
	"prj_tiles_map",
	"prj_tiles_layout",
	"prj_tiles_include",
	"bld_tiles",
	"prj_pack",
	"prj_pack_lang",
	"prj_pack_start",
	"prj_pack_fields",
	"prj_pack_many",
	"prj_pack_option",
	"prj_pack_data",
	"bld_pack_no_exomizer",
	"bld_pack_no_tool",
	"bld_pack_unknown",
	"bld_pack_bad_program",
	"bld_pack_no_start",
	"bld_pack_no_output",
	"bld_pack_big",
	"disk_tracks",
	"disk_tracks_fixed",
	"disk_name_empty",
	"disk_name_long",
	"disk_id_length",
	"disk_char_forbidden",
	"disk_char_non_ascii",
	"disk_char_no_petscii",
	"disk_full",
	"disk_dir_full",
	"disk_duplicate",
	"disk_other",
	"prj_tape_fields",
	"prj_tape_ntsc",
	"prj_tap_name",
	"prj_tape_empty",
	"disk_tape_name_long",
	"disk_tape_no_data",
	"disk_tape_not_prg",
	"disk_tape_too_large",
	"disk_tape_full",
	"disk_tape_big",
	"disk_tape_prg_only",
	"prj_tape_many",
	"prj_tape_type",
	"bld_no_target",
	"bld_profile",
	"bld_define_name",
	"bld_define_value",
	"bld_define_lang",
	"bld_define_many",
	"bld_machine",
	"bld_c64_only",
	"bld_source_file",
	"bld_replace",
	"bld_no_compiler",
	"bld_no_c_compiler",
	"bld_no_output",
	"bld_output_size",
	"bld_one_source",
	"bld_assembler",
	"bld_compiler",
	"bld_optimize",
	"bld_outside",
	"bld_symlink",
	"bld_not_regular",
	"bld_input_regular",
	"bld_input_big",
	"bld_too_large",
	"bld_nothing",
	"bld_zpasm_assumed_acme",
	"bld_not_c_source",
	"bld_include_dir",
}
