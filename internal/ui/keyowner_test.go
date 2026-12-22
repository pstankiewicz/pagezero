package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

// usePreset puts a keymap preset of the host OS in the window.
func usePreset(t *testing.T, h *harness, preset string) {
	t.Helper()
	km, ok := ide.PresetFor(preset, runtime.GOOS == "darwin")
	if !ok {
		t.Fatalf("no preset %q", preset)
	}
	h.s.keymap = km
	h.s.setFilters()
}

// recordCommands notes every command the dispatcher runs.
func recordCommands(h *harness) *[]ide.Command {
	var ran []ide.Command
	h.s.disp.Observe = func(c ide.Command) { ran = append(ran, c) }
	return &ran
}

// U57-B1: F3, Cmd/Ctrl+F and Cmd/Ctrl+G reach the focused hex view through
// the real router in every preset: F3 finds the next hit, the shortcut F asks
// for bytes, the shortcut G for an address, and no window command runs.
func TestHexViewKeepsItsFindAndGoToKeys(t *testing.T) {
	for _, preset := range []string{ide.PresetVSCode, ide.PresetJetBrains} {
		t.Run(preset, func(t *testing.T) {
			h, dir := binRig(t)
			usePreset(t, h, preset)
			p := filepath.Join(dir, "data.bin")
			data := make([]byte, 64)
			data[10], data[11], data[40], data[41] = 0xA9, 0x00, 0xA9, 0x00
			must(t, os.WriteFile(p, data, 0o644))
			bt := openHexTab(t, h, p)
			for range 4 {
				h.frame()
			}
			if !h.router.Source().Focused(&bt.tag) {
				t.Fatal("the hex view did not get the keyboard")
			}
			ran := recordCommands(h)
			bt.pat, bt.cur = []byte{0xA9, 0x00}, 0
			h.press(key.NameF3, 0)
			if bt.cur != 10 {
				t.Fatalf("F3: cursor %d, want 10", bt.cur)
			}
			h.press(key.NameF3, 0)
			if bt.cur != 40 {
				t.Fatalf("second F3: cursor %d, want 40", bt.cur)
			}
			for _, c := range []struct {
				name  key.Name
				label string
			}{{"F", "hex_find"}, {"G", "hex_goto"}} {
				h.press(c.name, key.ModShortcut)
				if a := h.s.gfx.ask; a == nil || a.label != h.s.tr.T(c.label) {
					t.Fatalf("shortcut %s: the %s strip did not open (%+v)", c.name, c.label, a)
				}
				h.s.closeAsk()
				h.s.binReq = true
				for range 3 {
					h.frame()
				}
			}
			if len(*ran) != 0 {
				t.Fatalf("window commands ran with the hex view focused: %v", *ran)
			}
		})
	}
}
