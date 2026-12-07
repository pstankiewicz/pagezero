package i18n

import "testing"

func TestReword(t *testing.T) {
	en, err := New("en")
	if err != nil {
		t.Fatal(err)
	}
	pl, err := New("pl")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, in, want string }{
		{"plain", en.T("btn_cancel"), pl.T("btn_cancel")},
		{"long plain", en.T("gfx_import_no_rom"), pl.T("gfx_import_no_rom")},
		{"value", en.TF("music_added", map[string]any{"File": "a b.sid"}), pl.TF("music_added", map[string]any{"File": "a b.sid"})},
		{"nested", en.TF("music_add_failed", map[string]any{"Err": en.TF("music_added", map[string]any{"File": "x"})}),
			pl.TF("music_add_failed", map[string]any{"Err": pl.TF("music_added", map[string]any{"File": "x"})})},
		{"tool text", "main.asm:3: syntax error", "main.asm:3: syntax error"},
		{"empty", "", ""},
	}
	for _, c := range cases {
		if got := en.Reword(c.in, pl); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	// And back again.
	if got := pl.Reword(pl.TF("music_added", map[string]any{"File": "f"}), en); got != en.TF("music_added", map[string]any{"File": "f"}) {
		t.Errorf("back: %q", got)
	}
}
