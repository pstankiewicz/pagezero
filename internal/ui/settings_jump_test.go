package ui

import (
	"testing"

	"gioui.org/io/key"
)

// PageDown and PageUp move between the categories of the Settings dialog, and
// the quick-links under the search field use the same jump.
func TestSettingsCategoryJump(t *testing.T) {
	h := ringHarness(t)
	s := h.s
	s.openSettings()
	for range 3 {
		h.frame()
	}
	st := &s.setd
	if got := st.settingsCategory(st.sel); got != 0 {
		t.Fatalf("category of the first row = %d", got)
	}
	h.press(key.NamePageDown, 0)
	h.frame()
	if c := st.settingsCategory(st.sel); c == 0 || st.rows[c].title != "settings_cat_editor" || st.rows[st.sel].kind == setHeader {
		t.Fatalf("PageDown: sel %d category %d", st.sel, c)
	}
	h.press(key.NamePageUp, 0)
	h.frame()
	if c := st.settingsCategory(st.sel); c != 0 {
		t.Fatalf("PageUp: category %d", c)
	}
	last := 0
	for i, r := range st.rows {
		if r.kind == setHeader {
			last = i
		}
	}
	s.settingsJump(last)
	h.frame()
	if st.top > last || st.settingsCategory(st.sel) != last {
		t.Fatalf("jump to the last category: top %d sel %d", st.top, st.sel)
	}
	s.settingsJumpStep(1) // no further category: stays
	if st.settingsCategory(st.sel) != last {
		t.Fatalf("PageDown past the last category moved to %d", st.sel)
	}
}
