package ui

import "testing"

// B35-P2: a pattern that is a title, or starts one, ranks above rows that
// only share a word with the category or the middle of a title.
func TestPaletteTitleRanksFirst(t *testing.T) {
	cases := []struct {
		pl         bool
		query, top string
	}{
		{false, "build", "Build"},
		{false, "stop", "Stop"},
		{false, "rebuild", "Rebuild Target"},
		{false, "step", ""},
		{true, "zbuduj", "Zbuduj"},
	}
	for _, c := range cases {
		h := palRig(t, c.pl)
		rows := palRowsOf(h, c.query)
		if len(rows) == 0 {
			t.Errorf("pl=%v >%s: no rows", c.pl, c.query)
			continue
		}
		if c.top != "" && rows[0].title != c.top {
			t.Errorf("pl=%v >%s: first %q, want %q (%v)", c.pl, c.query, rows[0].title, c.top, rowTitles(rows[:min(len(rows), 5)]))
		}
		if c.query == "step" && rows[0].title == "Next Step" {
			t.Errorf(">step first is %q: %v", rows[0].title, rowTitles(rows[:min(len(rows), 5)]))
		}
	}
}
