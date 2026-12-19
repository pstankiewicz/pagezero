package ui

import "testing"

// The import warnings and the pagezero.toml follow message use the plural
// form of the language for 1, 2 and 5 (no "(s)").
func TestWarningMessagesPlural(t *testing.T) {
	type c struct {
		n    int
		want string
	}
	cases := map[string]map[string][]c{
		"en": {
			"prgp_warn_overlap":      {{1, "1 jump leads into"}, {2, "2 jumps lead into"}, {5, "5 jumps lead into"}},
			"prgp_warn_bad_opcode":   {{1, "1 place the code reaches is not a valid instruction"}, {2, "2 places the code reaches are not valid"}, {5, "5 places the code reaches are not valid"}},
			"prgp_warn_unknown_jump": {{1, "1 indirect jump with"}, {5, "5 indirect jumps with"}},
			"toml_follow_done":       {{1, "Updated 1 path in"}, {2, "Updated 2 paths in"}, {5, "Updated 5 paths in"}},
		},
		"pl": {
			"prgp_warn_overlap":    {{1, "1 skok prowadzi"}, {2, "2 skoki prowadzą"}, {5, "5 skoków prowadzi"}},
			"prgp_warn_bad_opcode": {{1, "1 miejsce, do którego dochodzi kod, nie jest poprawną instrukcją"}, {2, "2 miejsca, do których dochodzi kod, nie są poprawnymi"}, {5, "5 miejsc, do których dochodzi kod, nie jest poprawnymi"}},
			"toml_follow_done":     {{1, "Zmieniono 1 ścieżkę w"}, {2, "Zmieniono 2 ścieżki w"}, {5, "Zmieniono 5 ścieżek w"}},
		},
	}
	for lang, keys := range cases {
		h := memProject(t, lang, map[string]string{"main.asm": "rts\n"}, "main.asm")
		for key, list := range keys {
			for _, k := range list {
				got := h.s.pluralWith(key, k.n, map[string]any{"N": k.n, "Addr": "C000", "From": "a.asm", "To": "b.asm"})
				if !contains(got, k.want) {
					t.Errorf("%s %s %d: %q, want it to contain %q", lang, key, k.n, got, k.want)
				}
			}
		}
	}
}
