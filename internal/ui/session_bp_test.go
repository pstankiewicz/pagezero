package ui

import (
	"path/filepath"
	"testing"

	"pagezero/internal/ide"
)

// TestSessionKeepsBreakpoints checks that breakpoints with conditions, ignore
// counts and log messages come back in a new run.
func TestSessionKeepsBreakpoints(t *testing.T) {
	root := demoProject(t)
	cfg := &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
	h := newHarnessOpts(t, Options{Path: root, Config: cfg})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	bp := &h.s.ctl.Breakpoints
	bp.Toggle("src/irq.asm", 3)
	bp.Toggle("src/irq.asm", 7)
	bp.Update("src/irq.asm", 7, func(b *ide.Breakpoint) { b.Condition = "A == $10"; b.Ignore = 2; b.Log = "x={A}"; b.Disabled = true })
	h.s.saveSession()
	want := bp.Export()
	h2 := newHarnessOpts(t, Options{Config: cfg})
	h2.waitFor("restored", func() bool { return h2.s.wsLoaded && h2.s.ctl.Breakpoints.Len() == 2 })
	got := h2.s.ctl.Breakpoints.Export()
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] || got[1].Condition != "A == $10" || got[1].Ignore != 2 || got[1].Log != "x={A}" || !got[1].Disabled {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
