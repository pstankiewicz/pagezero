package ui

import (
	"os"
	"testing"

	"pagezero/internal/ide"
)

// TestMacMenuScreenshot renders menus with the macOS key glyphs. It runs only
// with PZ_SHOTS=<dir>.
func TestMacMenuScreenshot(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	for i, name := range []string{"menu_file.png", "menu_go.png", "menu_debug.png"} {
		h := newMenuHarness(t)
		km, _ := ide.PresetFor(ide.PresetVSCode, true)
		h.s.keymap, h.s.filters = km, km.Filters()
		h.frame()
		openMenuByClick(t, h, []int{0, 4, 6}[i])
		h.frame()
		h.shot(t, dir, name)
	}
}
