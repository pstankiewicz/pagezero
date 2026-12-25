package ui

import (
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func TestAsmInfoFollowsTyping(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	h.s.gut.SetDebounce(15 * time.Millisecond)
	if !h.s.asmInfo {
		t.Fatal("the columns are off by default")
	}
	h.s.gut.Touch()
	h.waitFor("the first snapshot", func() bool { return h.s.gut.Latest().Cell("src/main.asm", 2).OK })
	if h.s.ed.Info == nil {
		t.Fatal("the editor has no info columns")
	}
	if c := h.s.ed.Info(2); !c.OK || c.Addr != 0x803 || c.Cycles != 4 || c.Bytes != 3 {
		t.Fatalf("sta line: %+v", c)
	}

	// An unsaved edit shows up without a build and without saving.
	h.press(key.NameEnd, key.ModShortcut)
	h.typeText("\tnop\n")
	h.waitFor("the new line", func() bool { return h.s.gut.Latest().Cell("src/main.asm", 4).OK })
	if c := h.s.ed.Info(4); c.Addr != 0x809 || c.Cycles != 2 || c.Bytes != 1 {
		t.Fatalf("nop line: %+v", c)
	}
	if !h.s.cur.doc.Buf.Modified() {
		t.Fatal("the buffer was saved")
	}

	// The command switches the columns off and on.
	h.s.disp.Do(ide.CmdViewAsmInfo)
	h.frame()
	if h.s.asmInfo || h.s.ed.Info != nil || h.s.gut.Latest() != nil {
		t.Fatal("columns still on")
	}
	h.s.disp.Do(ide.CmdViewAsmInfo)
	h.waitFor("the snapshot after switching on", func() bool { return h.s.gut.Latest().Cell("src/main.asm", 4).OK })
	if h.s.ed.Info == nil {
		t.Fatal("columns did not come back")
	}
}

func TestAsmInfoOnlyForAssembler(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"b\"\n[[targets]]\nname = \"main\"\nsources = [\"main.bas\"]\n",
		"main.bas":      "10 print 1\n",
	})
	h := newHarnessOpts(t, Options{Path: root})
	for range 10 {
		h.frame()
		time.Sleep(2 * time.Millisecond)
	}
	// BASIC has its own columns (the cost of each line), not the assembler's.
	if h.s.ed.Info != nil && h.s.ed.Info(0).OK && !h.s.ed.Info(0).Basic {
		t.Fatal("BASIC has the assembler's info columns")
	}
	if h.s.gut.Latest() != nil {
		t.Fatal("something was assembled")
	}
}
