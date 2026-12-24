package i18n

import (
	"strings"
	"testing"
)

// pluralFree lists messages where a count placeholder before a word needs
// no plural group: the number is a limit or a value that is never 1 (or
// 2-4 in Polish), a position ("N of M", "line N"), a unit ("N s"), or the
// word is not a noun of the count.
var pluralFree = map[string]bool{
	"ask_waiting": true, "dbg_history_head": true, "goto_basic_several": true, "preview_truncated": true,
	"lang_msg_long_line": true, "rt_fam_push": true, "rt_fam_incax": true, "rt_fam_decax": true,
	"tl_busy": true, "tl_frame_n": true, "memdoc_offset": true, "disk_rec_pos": true, "disk_rec_written": true,
	"disk_summary": true, "disk_imported_some": true, "status_apply_partial": true, "git_commit_ahead": true,
	"vim_msg_filter_timeout": true, "vim_msg_substitutions": true, "vim_msg_matches": true,
	"t65_budget": true, "gfx_tm_imp_warn": true, "gfx_tm_opt_warn": true, "prgp_trace_n": true,
	"dbg_mem_noundo_ask": true, "bpchk_too_long": true, "bpchk_log_long": true, "bpchk_fields": true,
	"scratch_stop_limit": true, "lh_ago_min": true, "lh_ago_hour": true, "lh_ago_day": true,
	"cap_secs": true, "cap_fps": true, "tabswitch_more": true, "scratch_more": true, "rename_more": true,
	"modal_unsaved_many_off": true, "sid_hv_count": true, "xt_summary": true, "side_follow_dirty": true,
	"bulk_undo_done_skipped": true, "git_abort_copies_some": true, "git_abort_replayed": true,
	"git_stash_dirty_message": true, "git_stash_dirty_pop_message": true, "dbg_mem_rw_ask": true,
	"status_bm_dropped": true, "status_bm_restored": true, "ptr_more_than_eight": true,
	// Cycle counts of measured code (hundreds and up in practice); not yet
	// given plural groups (R67A-R5 did the profiler totals).
	"dbg_stopwatch_total": true, "dbg_stopwatch_cycles": true, "preview_sum": true,
	"preview_cmp_cell": true, "preview_tip_cost": true, "t65_pass": true, "t65_fail": true,
	"gfx_mux_line": true, "tl_hover": true,
}

var countNames = []string{"N", "Count", "Files", "Lines", "Done", "Total", "Cycles"}

// R65E-P3: a count followed by a word ("{{.N}} files") is inside a plural
// group ([[N:file|files]]) or a message with _one/_few/_many forms, in
// English and in Polish (one, few, many), unless pluralFree lists it.
func TestPluralCountsHaveGroups(t *testing.T) {
	for i, f := range localeFiles {
		m, err := readLocale(i)
		if err != nil {
			t.Fatal(err)
		}
		for id, text := range m {
			if pluralFree[id] || isPluralForm(id) || m[id+"_one"] != "" {
				continue
			}
			if name, word, ok := bareCount(text); ok {
				t.Errorf("%s %s: {{.%s}} %s… has no plural group", f.name, id, name, word)
			}
		}
	}
}

func isPluralForm(id string) bool {
	for _, s := range []string{"_one", "_few", "_many", "_other"} {
		if strings.HasSuffix(id, s) {
			return true
		}
	}
	return false
}

// bareCount finds "{{.Name}} word" with a count name and a lower-case word
// right after it, outside [[...]] groups. One pass over the text.
func bareCount(text string) (name, word string, ok bool) {
	for len(text) > 0 {
		i := strings.Index(text, "{{.")
		if i < 0 {
			return "", "", false
		}
		text = text[i+3:]
		j := strings.Index(text, "}}")
		if j < 0 {
			return "", "", false
		}
		n, rest := text[:j], text[j+2:]
		text = rest
		if !isCountName(n) || !strings.HasPrefix(rest, " ") {
			continue
		}
		rest = rest[1:]
		ahead := rest
		if e := strings.Index(ahead, "{{."); e >= 0 {
			ahead = ahead[:e]
		}
		if strings.Contains(ahead, "[["+n+":") {
			continue // "{{.N}} new [[N:character|characters]]"
		}
		k := 0
		for k < len(rest) && (rest[k] >= 'a' && rest[k] <= 'z' || rest[k] >= 0x80) {
			k++
		}
		if k > 0 && (rest[0] >= 'a' && rest[0] <= 'z' || rest[0] >= 0xC3) {
			return n, rest[:k], true
		}
	}
	return "", "", false
}

func isCountName(n string) bool {
	for _, c := range countNames {
		if n == c {
			return true
		}
	}
	return false
}

// The Polish forms come out right for 1, 2-4, 5+ and the teens.
func TestPluralCountsPolishForms(t *testing.T) {
	l, err := New("pl")
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range map[int]string{1: "1 podpowiedź", 3: "3 podpowiedzi", 12: "12 podpowiedzi", 22: "22 podpowiedzi"} {
		if got := l.TF("lint_done", map[string]any{"N": n}); !strings.Contains(got, want) {
			t.Errorf("lint_done %d: %q", n, got)
		}
	}
	for n, want := range map[int]string{1: "1 plik.", 2: "2 pliki.", 5: "5 plików.", 13: "13 plików.", 24: "24 pliki."} {
		if got := l.TF("status_pack_imported", map[string]any{"Name": "x", "Files": n}); !strings.Contains(got, want) {
			t.Errorf("status_pack_imported %d: %q", n, got)
		}
	}
	e, _ := New("en")
	if got := e.TF("tbl_clipped", map[string]any{"N": 1}); !strings.Contains(got, "1 value did not fit the type and was limited") {
		t.Errorf("tbl_clipped 1: %q", got)
	}
}
