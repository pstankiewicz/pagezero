package ui

import "testing"

// "Replaced N matches" and "N matches in M files" use the right plural form
// in English (one, other) and Polish (one, few, many).
func TestReplaceMessagesPlural(t *testing.T) {
	en := map[int]string{1: "Replaced 1 match", 2: "Replaced 2 matches", 5: "Replaced 5 matches", 12: "Replaced 12 matches", 22: "Replaced 22 matches"}
	pl := map[int]string{1: "Zamieniono 1 trafienie", 2: "Zamieniono 2 trafienia", 5: "Zamieniono 5 trafień", 12: "Zamieniono 12 trafień", 22: "Zamieniono 22 trafienia"}
	for lang, want := range map[string]map[int]string{"en": en, "pl": pl} {
		h := memProject(t, lang, map[string]string{"main.asm": "rts\n"}, "main.asm")
		for n, w := range want {
			if got := h.s.plural("find_replaced", n); got != w {
				t.Errorf("%s find_replaced %d: %q, want %q", lang, n, got, w)
			}
		}
	}
	both := map[string]map[[2]int]string{
		"en": {{1, 1}: "Replaced 1 match in 1 file", {2, 2}: "Replaced 2 matches in 2 files", {5, 5}: "Replaced 5 matches in 5 files", {12, 12}: "Replaced 12 matches in 12 files", {22, 22}: "Replaced 22 matches in 22 files"},
		"pl": {{1, 1}: "Zamieniono 1 trafienie w 1 pliku", {2, 2}: "Zamieniono 2 trafienia w 2 plikach", {5, 5}: "Zamieniono 5 trafień w 5 plikach", {12, 12}: "Zamieniono 12 trafień w 12 plikach", {22, 22}: "Zamieniono 22 trafienia w 22 plikach"},
	}
	for lang, cases := range both {
		h := memProject(t, lang, map[string]string{"main.asm": "rts\n"}, "main.asm")
		for k, w := range cases {
			got := h.s.tr.TF("findfiles_done", map[string]any{"Matches": h.s.plural("findfiles_matches", k[0]), "Files": h.s.plural("findfiles_files", k[1])})
			if got != w {
				t.Errorf("%s findfiles_done %v: %q, want %q", lang, k, got, w)
			}
		}
	}
}

// The backup toast counts further backups with the right plural form.
func TestBackupMorePlural(t *testing.T) {
	want := map[string]map[int]string{
		"en": {1: " 1 more backup is in the same folder.", 2: " 2 more backups are in the same folder.", 5: " 5 more backups are in the same folder."},
		"pl": {1: " Jeszcze 1 kopia jest w tym folderze.", 2: " Jeszcze 2 kopie są w tym folderze.", 5: " Jeszcze 5 kopii jest w tym folderze."},
	}
	for lang, cases := range want {
		h := memProject(t, lang, map[string]string{"main.asm": "rts\n"}, "main.asm")
		for n, w := range cases {
			if got := h.s.plural("backup_more", n); got != w {
				t.Errorf("%s backup_more %d: %q, want %q", lang, n, got, w)
			}
		}
	}
}
