package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
)

// The icon-only close buttons of the Git panel and the Help panel have an
// accessible name and a tooltip (B44-P4).
func TestPanelCloseButtonsHaveNameAndTip(t *testing.T) {
	check := func(t *testing.T, h *harness, what string) {
		t.Helper()
		h.frame()
		name := h.s.tr.T("btn_close")
		d, ok := h.find(semantic.Button, name)
		if !ok {
			t.Fatalf("%s: no button %q in the semantic tree", what, name)
		}
		var tips []string
		tipSpy = func(n, _ string) { tips = append(tips, n) }
		defer func() { tipSpy = nil }()
		c := d.Bounds.Min.Add(d.Bounds.Max).Div(2)
		h.pointerAt(pointer.Move, c)
		h.frameAt(time.Now().Add(2 * tipDelay))
		h.frameAt(time.Now().Add(2 * tipDelay))
		found := false
		for _, n := range tips {
			found = found || n == name
		}
		if !found {
			t.Fatalf("%s: no tooltip %q at %v, got %v", what, name, c, tips)
		}
	}
	t.Run("git", func(t *testing.T) {
		h := narrowGitPanel(t, "en", 1280)
		check(t, h, "git")
	})
	t.Run("help", func(t *testing.T) {
		h := quietHarness(t)
		h.size = image.Pt(1000, 700)
		h.s.showHelp("x", "text")
		h.frame()
		check(t, h, "help")
	})
}
