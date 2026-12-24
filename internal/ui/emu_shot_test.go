package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"
)

// TestEmuPanelShots writes screenshots of the built-in emulator panel (synthetic
// ROMs) when PZ_SHOTS names a directory.
func TestEmuPanelShots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	emuTestHooks(t, nil, &emuTestOut{})
	root := writeProject(t, map[string]string{"a.asm": "; demo\n\tnop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	t.Cleanup(h.s.emuShutdown)
	for _, w := range []int{1280, 600} {
		h.size = image.Pt(w, 800)
		h.s.emuShow()
		h.waitFor("the notes", func() bool { return h.s.emu.driveChecked })
		h.frame()
		h.frame()
		h.shot(t, dir, "emu-"+map[int]string{1280: "wide", 600: "narrow"}[w]+".png")
	}
}
