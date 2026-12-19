package i18n

import "testing"

// [[Key:one|other]] in a message picks the form for the count in data[Key]:
// one, two and five in English and Polish, with two counts in one message.
func TestInlinePlurals(t *testing.T) {
	cases := []struct {
		lang string
		id   string
		data map[string]any
		want string
	}{
		{"en", "status_apply_ok", map[string]any{"Bytes": 1, "Chunks": 1}, "Applied changes: 1 byte in 1 range, the program keeps running."},
		{"en", "status_apply_ok", map[string]any{"Bytes": 2, "Chunks": 5}, "Applied changes: 2 bytes in 5 ranges, the program keeps running."},
		{"pl", "status_apply_ok", map[string]any{"Bytes": 2, "Chunks": 1}, "Zastosowano zmiany: 2 B w 1 zakresie, program działa dalej."},
		{"pl", "status_apply_ok", map[string]any{"Bytes": 2, "Chunks": 5}, "Zastosowano zmiany: 2 B w 5 zakresach, program działa dalej."},
		{"en", "explorer_moved", map[string]any{"Count": 1, "Name": "d"}, "Moved 1 item to d"},
		{"en", "explorer_moved", map[string]any{"Count": 2, "Name": "d"}, "Moved 2 items to d"},
		{"en", "explorer_moved", map[string]any{"Count": 5, "Name": "d"}, "Moved 5 items to d"},
		{"pl", "explorer_moved", map[string]any{"Count": 1, "Name": "d"}, "Przeniesiono 1 element do d"},
		{"pl", "explorer_moved", map[string]any{"Count": 2, "Name": "d"}, "Przeniesiono 2 elementy do d"},
		{"pl", "explorer_moved", map[string]any{"Count": 5, "Name": "d"}, "Przeniesiono 5 elementów do d"},
		{"pl", "explorer_moved", map[string]any{"Count": 12, "Name": "d"}, "Przeniesiono 12 elementów do d"},
		{"pl", "explorer_moved", map[string]any{"Count": 22, "Name": "d"}, "Przeniesiono 22 elementy do d"},
		{"en", "mc_stack", map[string]any{"Arg1": "f", "Arg2": "1"}, "f pushes 1 more byte than it pulls before it returns: the return address is taken from the wrong place"},
	}
	// One Localizer per language, all cases in turn: the message is cached
	// by the first use, so the form must follow each call's count.
	locs := map[string]*Localizer{}
	for _, c := range cases {
		l := locs[c.lang]
		if l == nil {
			var err error
			if l, err = New(c.lang); err != nil {
				t.Fatal(err)
			}
			locs[c.lang] = l
		}
		if got := l.TF(c.id, c.data); got != c.want {
			t.Errorf("%s %s %v: %q, want %q", c.lang, c.id, c.data, got, c.want)
		}
	}
}
