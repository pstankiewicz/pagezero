package ui

import (
	"strings"
	"testing"
	"time"

	"pagezero/internal/ide"
)

func TestInlayHintsOnAssembly(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm": "* = $0801\nVIC = $d000\nstart\tlda #$00\n\tsta VIC+$20\nmsg\t!byte 1,2,3\n\tjmp start\n",
	}, "main.asm")
	h.s.gut.SetDebounce(15 * time.Millisecond)
	h.s.gut.Touch()
	h.waitFor("the assembly", func() bool { h.frame(); return h.s.gut.Latest().Cell("main.asm", 2).OK })
	h.frame()
	if h.s.ed.Inlay == nil {
		t.Fatal("the view has no inlay hints")
	}
	if got := h.s.ed.Inlay(1); got != "= 53248" {
		t.Errorf("constant: %q", got)
	}
	if got := h.s.ed.Inlay(2); !strings.HasPrefix(got, "$") {
		t.Errorf("label: %q", got)
	}
	if got := h.s.ed.Inlay(4); !strings.Contains(got, "3 bytes") && !strings.Contains(got, "$") {
		t.Errorf("data: %q", got)
	}
	if got := h.s.ed.Inlay(3); got != "" {
		t.Errorf("a plain instruction has a hint: %q", got)
	}

	h.s.disp.Do(ide.CmdViewInlayHints)
	h.frame()
	if h.s.inlay || h.s.ed.Inlay != nil {
		t.Fatal("the hints are still on")
	}
	h.s.disp.Do(ide.CmdViewInlayHints)
	h.frame()
	if h.s.ed.Inlay == nil {
		t.Fatal("the hints did not come back")
	}
}

func TestInlayHintsOnBasic(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.bas": "10 poke 53280,2:hero=1\n",
	}, "main.bas")
	h.frame()
	got := h.s.ed.Inlay(0)
	if !strings.Contains(got, "red") || !strings.Contains(got, "hero → HE") {
		t.Errorf("BASIC hint: %q", got)
	}
}
