package i18n

import (
	"sort"
	"strings"
	"testing"
	"unicode"

	"github.com/BurntSushi/toml"
)

// sameInPolish lists the messages whose Polish text is, on purpose, the
// English text: proper names, technical tokens, words Polish C64 and IDE
// users use as they are, and texts made of placeholders only. Any other
// message that equals its English text is an untranslated string.
var sameInPolish = map[string]bool{
	"emu_btn_reset": true, "emu_btn_warp": true,
	"import_pair": true, "cmd_disabled": true, // "{{.Title}}: {{.Reason}}" has no words
	"emu_joy_port1": true, "emu_joy_port2": true, "settings_run_target_vice": true,
	"git_tag_show_title": true, "git_stash_dirty_pop_yes": true,
	"bm_title": true, "routines_cycles": true, "panel_name_git": true, "panel_name_scratchpad": true, "flow_timing_toggle": true, "flow_summary": true, "flow_lane_title": true,
	"xray_cell_ba": true, "xray_layer_status": true, "xray_legend_row": true,
	"vars_owner_basic": true, "vars_legend_kernal": true, "vars_owner_kernal": true,
	"gfx_new_sprite": true, "av_f_format": true, "av_pane_label": true, "av_item_sprite": true, "gfx_new_charset": true, "gfx_new_charset_mc": true,
	"gfx_tm_tag_l": true, "start_title": true, "settings_hw_ult_seconds": true,
	"task_git": true, "settings_cat_debugger": true, "settings_cat_vice": true, "snap_default_name": true,
	"prgp_trace_n": true, "fth_group": true, "lgo_group": true, "template_comal_hello_title": true, "template_pascal_hello_title": true, "template_durexforth_title": true,
	"template_rascal_title": true,
	"newproj_group_c64":     true, "newproj_group_vic20": true, "newproj_group_plus4": true, "newproj_group_c128": true, "newproj_group_x16": true, "newproj_group_mega65": true,
	"window_title":                true,
	"sb_mem":                      true,
	"theme_nord":                  true,
	"theme_c64":                   true,
	"tb_machine_exp_size":         true,
	"a11y_menu":                   true,
	"a11y_panel":                  true,
	"a11y_dock":                   true,
	"a11y_panel_git":              true,
	"scratch_title":               true,
	"severity_info":               true,
	"dbg_tab_io":                  true,
	"dbg_lbl_log":                 true,
	"dbg_reason_breakpoint":       true,
	"dbg_reason_watchpoint":       true,
	"dbg_reason_brk":              true,
	"dbg_reason_irq":              true,
	"dbg_reason_nmi":              true,
	"gfx_anim_pingpong":           true,
	"gfx_dither_bayer2":           true,
	"gfx_dither_bayer4":           true,
	"gfx_dither_bayer8":           true,
	"gfx_dither_fs":               true,
	"gfx_expand_x":                true,
	"gfx_expand_y":                true,
	"gfx_grid_raster":             true,
	"gfx_imp_sprite":              true,
	"gfx_imp_sprite_mc":           true,
	"gfx_sprite":                  true,
	"gfx_text_ecm":                true,
	"memmap_rom_basic":            true,
	"memmap_rom_kernal":           true,
	"memmap_rom_char":             true,
	"memmap_rom_io":               true,
	"memmap_rom_expio":            true,
	"memmap_port":                 true,
	"btn_ok":                      true,
	"explorer_error":              true,
	"git_head_title":              true,
	"template_simons_basic_title": true,
	"template_tsb_title":          true,
	"template_prog8_title":        true,
	"preview_title":               true,
	"preview_sum_bytes":           true,
	"lsp_status_ready":            true,
	"c_hover_c64":                 true,
	"lang_hover_sbas_const":       true,
	"lang_hover_sbas_sub":         true,
	"lang_hover_petscii":          true,
	"lang_hover_c64":              true,
	"prg_title":                   true,
	"dbg_tab_profile":             true,
	"prof_error":                  true,
	"prof_head_pct":               true,
	"memmap_tune_routines":        true,
	"dbg_tab_sid":                 true,
	"music_row":                   true,
	"music_row_bad":               true,
	"music_info":                  true,
	"music_act_tracker":           true,
	"sfx_file_problem":            true,
	"sfx_err_syntax":              true,
	"sfx_err_range":               true,
	"sfx_f_attack":                true,
	"sfx_f_decay":                 true,
	"sfx_f_sustain":               true,
	"sfx_f_release":               true,
	"sid_chip":                    true,
	"memdoc_col_lines":            true,
	"memdoc_kind_cart":            true,
	"memdoc_layer_cart":           true,
	"memdoc_layer_ram":            true,
	"assist_help_word":            true,
	"menu_sid":                    true,
	"menu_lang_en":                true,
	"menu_lang_pl":                true,
	"sid_tab_hvsc":                true,
	"sid_info_format":             true,
	"sid_one_sid":                 true,
	"sid_speed_vbi":               true,
	"sid_speed_cia":               true,
	"sid_stop":                    true,
	"sid_loop_a":                  true,
	"sid_loop_b":                  true,
	"sid_clock_pal":               true,
	"sid_clock_ntsc":              true,
	"sid_auto":                    true,
	"sid_chip_n":                  true,
	"sid_pan":                     true,
	"sid_pan_l":                   true,
	"sid_mono":                    true,
	"sid_hv_stil":                 true,
	"sid_kbd_attack":              true,
	"sid_kbd_decay":               true,
	"sid_kbd_sustain":             true,
	"sid_kbd_release":             true,
	"sid_kbd_cutoff":              true,
	"disk_btn_sep":                true,
	"disk_sep_choose":             true,
	"find_opt_case":               true,
	"find_opt_word":               true,
	"find_opt_regex":              true,
	"find_btn_close":              true,
	"findfiles_file":              true,
	"bas_port_h_close":            true,
	"bas_rt_plain":                true,
	"sb_asm_err":                  true,
	"diag_in_file":                true,
	"menu_git":                    true,
	"git_title":                   true,
	"git_commit_title":            true,
	"git_tab_stash":               true,
	"git_btn_stash_pop":           true,
	"git_tag_kind":                true,
	"git_stash_kind":              true,
	"git_btn_rebase":              true,
	"git_btn_pull_rebase":         true,
	"git_op_cherry_pick":          true,
	"git_op_rebase":               true,
	"git_op_revert":               true,
	"git_mod_ok":                  true,
	"git_rebase_title":            true,
	"git_rebase_yes":              true,
	"git_btn_pick":                true,
	"git_btn_revert":              true,
	"git_pick_title":              true,
	"git_pick_yes":                true,
	"git_revert_title":            true,
	"git_revert_yes":              true,
	"vim_config_error":            true,
	"vim_problem_toml":            true,
	"vim_listing_title":           true,
	"vim_mode_normal":             true,
	"vim_mode_insert":             true,
	"vim_mode_insert_normal":      true,
	"vim_mode_replace":            true,
	"vim_mode_visual":             true,
	"vim_mode_visual_line":        true,
	"vim_mode_visual_block":       true,
	"vim_mode_pending":            true,
	"vim_msg_line_number":         true,
	"dbg_badge_label":             true,
	"dbg_group_cpu":               true,
	"dbg_raster_label":            true,
	"snip_detail":                 true,
	"tool_error":                  true,
	"tbl_off":                     true,
	"txt_petscii":                 true,
	"gfx_tm_hires":                true,
	"gfx_tm_ecm":                  true,
	"gfx_fli_mode_afli":           true,
	"gfx_imp_afli":                true,
	"gfx_imp_fli":                 true,
	"gfx_imp_ifli":                true,
	"gfx_imp_nufli":               true,
}

// TestPolishIsTranslated fails for a Polish message equal to its English
// text unless it is listed in sameInPolish, and for a listed one that is
// no longer equal (the list must not go stale).
func TestPolishIsTranslated(t *testing.T) {
	var en, pl map[string]string
	if _, err := toml.Decode(localeFiles[0].text(), &en); err != nil {
		t.Fatal(err)
	}
	if _, err := toml.Decode(localeFiles[1].text(), &pl); err != nil {
		t.Fatal(err)
	}
	var bad []string
	for k, v := range en {
		if pl[k] == v && !sameInPolish[k] {
			bad = append(bad, k)
		}
	}
	sort.Strings(bad)
	for _, k := range bad {
		t.Errorf("%s is English in pl.toml: %q (translate it, or list it in sameInPolish)", k, en[k])
	}
	for k := range sameInPolish {
		if v, ok := en[k]; !ok || pl[k] != v {
			t.Errorf("sameInPolish lists %s, which is translated or gone", k)
		}
	}
}

// TestPolishSpriteSpelling guards the owner's wording: Polish keeps the
// loanword "sprite" and never uses "sprajt" or "duszek".
func TestPolishSpriteSpelling(t *testing.T) {
	m := map[string]string{}
	if _, err := toml.DecodeFile("locales/pl.toml", &m); err != nil {
		t.Fatal(err)
	}
	for k, v := range m {
		low := strings.ToLower(v)
		for _, bad := range []string{"sprajt", "duszek", "duszk"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: %q contains %q, use sprite", k, v, bad)
			}
		}
	}
}

// TestPolishGitTermsAreConsistent pins one term per Git concept in the Polish
// texts: stash (never "schowek", which is the clipboard), scal- for merge,
// wypchnij for push.
func TestPolishGitTermsAreConsistent(t *testing.T) {
	m, err := messageIDs("pl")
	if err != nil || len(m) == 0 {
		t.Fatal(err)
	}
	var i int
	for j, f := range localeFiles {
		if f.name == "pl" {
			i = j
		}
	}
	msgs, err := readLocale(i)
	if err != nil {
		t.Fatal(err)
	}
	for id, s := range msgs {
		if !strings.HasPrefix(id, "git_") && !strings.HasPrefix(id, "cmd_git_") {
			continue
		}
		low := strings.ToLower(s)
		for _, bad := range []string{"schowek", "schowk", "wyślij", "wysłan", "wysłano", "merge lub", "merge "} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: %q uses %q, which is not the agreed term", id, s, bad)
			}
		}
		// A button or command that is a verb says "wypchnij", not "push"; the
		// noun in a sentence ("Push odrzucony") may stay.
		// The Fetch and Pull buttons carry the same verb as their menu items.
		if id == "git_btn_pull" && !strings.HasPrefix(msgs["cmd_git_pull"], s) {
			t.Errorf("%s: %q does not match the menu %q", id, s, msgs["cmd_git_pull"])
		}
		if id == "git_btn_fetch" && !strings.HasPrefix(msgs["cmd_git_fetch"], s) {
			t.Errorf("%s: %q does not match the menu %q", id, s, msgs["cmd_git_fetch"])
		}
		if id == "git_btn_push" || id == "git_btn_commit_push" {
			if strings.HasPrefix(low, "push") || strings.HasSuffix(low, " push") {
				t.Errorf("%s: %q should say wypchnij", id, s)
			}
		}
	}
}

// TestPolishTermChoices pins the owner's term decisions: "procedura" (never
// "rutyna"), "badline" as a loanword (never "bad linie"), and "Sticky scroll"
// with a lower-case s.
func TestPolishTermChoices(t *testing.T) {
	m := map[string]string{}
	if _, err := toml.DecodeFile("locales/pl.toml", &m); err != nil {
		t.Fatal(err)
	}
	for k, v := range m {
		low := strings.ToLower(v)
		// One word each (the one v1.4.0 used most): "strona zerowa" (never "zero
		// page"), "instrukcja" (never "rozkaz"), "stacja" (never "napęd"), and
		// a snippet tab stop is no "punkt zatrzymania" (that is a breakpoint).
		for _, bad := range []string{"rutyn", "duszk", "bad lin", "zero page", "rozkaz", "napęd", "punkt zatrzymania", "punktu zatrzymania", "punktów zatrzymania"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: %q contains %q", k, v, bad)
			}
		}
		// A tab (editor, graphics, hex, debugger dock) is a "karta"; "zakładka"
		// is a code bookmark only, and "karta" also stays for a memory card
		// (karta SD).
		if !isBookmarkKey(k) && hasBookmarkWord(low) {
			t.Errorf("%s: %q uses \"zakładka\" for a tab, write \"karta\"", k, v)
		}
		// Local history is "historia lokalna" in every case, never "lokalna
		// historia" (one word order, as the menu has it).
		for _, bad := range []string{"lokalna histori", "lokalnej histori", "lokalną histori", "lokalne histori", "lokalnych histori"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: %q contains %q, write \"historia lokalna\"", k, v, bad)
			}
		}
		// "debugger" stays as it is; its inflected forms use one stem, "debugera"
		// and "debugerem" (the form most strings and the spec use).
		for _, bad := range []string{"debuggera", "debuggerem", "debuggerze", "debuggerowi"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s: %q contains %q, write \"debuger...\"", k, v, bad)
			}
		}
		if strings.Contains(v, "Sticky Scroll") {
			t.Errorf("%s: %q contains \"Sticky Scroll\", write \"Sticky scroll\"", k, v)
		}
	}
}

func isBookmarkKey(k string) bool {
	k = strings.ToLower(k)
	return strings.Contains(k, "bookmark") || strings.Contains(k, "_bm_") || strings.HasPrefix(k, "bm_")
}

// bookmarkWord says w is a form of "zakładka" (zakładki, zakładce, zakładek,
// ...), not the verb "zakładam".
func bookmarkWord(w string) bool {
	return strings.HasPrefix(w, "zakładk") || w == "zakładce" || w == "zakładek"
}

func hasBookmarkWord(s string) bool {
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if bookmarkWord(w) {
			return true
		}
	}
	return false
}

// A code bookmark is a "zakładka" and an editor tab is a "karta": the
// bookmark messages say "zakładka" without "w kodzie" and never "karta".
func TestPolishBookmarksAreNotTabs(t *testing.T) {
	m := map[string]string{}
	if _, err := toml.DecodeFile("locales/pl.toml", &m); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for k, v := range m {
		if !isBookmarkKey(k) {
			continue
		}
		seen++
		low := strings.ToLower(v)
		if hasKartWord(low) {
			t.Errorf("%s: %q uses \"karta\" for a bookmark, write \"zakładka\"", k, v)
		}
		if strings.Contains(low, "zakładk") && strings.Contains(low, " w kodzie") {
			t.Errorf("%s: %q says \"w kodzie\", a bookmark is just \"zakładka\"", k, v)
		}
	}
	if seen < 20 {
		t.Fatalf("only %d bookmark messages found", seen)
	}
	for k, want := range map[string]string{
		"cmd_tab_order_next": "Następna karta", "cmd_file_close": "Zamknij kartę",
		"cmd_go_nextBookmark": "Następna zakładka", "cmd_view_bookmarks": "Zakładki",
	} {
		if m[k] != want {
			t.Errorf("%s = %q, want %q", k, m[k], want)
		}
	}
}

// hasKartWord says whether s has a word "karta" (any form), not "kartridż".
func hasKartWord(s string) bool {
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }) {
		// "karta" has the forms karta, karty, karcie, kartę, kart.
		if (strings.HasPrefix(w, "kart") || strings.HasPrefix(w, "karc")) && !strings.HasPrefix(w, "kartri") {
			return true
		}
	}
	return false
}
