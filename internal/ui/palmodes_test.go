package ui

import (
	"fmt"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func TestPaletteModeOf(t *testing.T) {
	for _, c := range []struct {
		in   string
		mode palMode
		body string
	}{
		{"", palFiles, ""},
		{"main", palFiles, "main"},
		{"main:40", palFiles, "main:40"},
		{">", palCommands, ""},
		{">  split", palCommands, "split"},
		{"@util", palSymbols, "util"},
		{":12", palLine, "12"},
		{"$c000", palAddr, "c000"},
	} {
		if m, b := palModeOf(c.in); m != c.mode || b != c.body {
			t.Errorf("%q: %v %q, want %v %q", c.in, m, b, c.mode, c.body)
		}
	}
}

func TestPaletteShortcutsOpenTheirMode(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	for _, c := range []struct {
		cmd  ide.Command
		mode palMode
		text string
	}{
		{ide.CmdViewPalette, palCommands, ">"},
		{ide.CmdGoQuickOpen, palFiles, ""},
		{ide.CmdGoSymbol, palSymbols, "@"},
		{ide.CmdGoAddress, palAddr, "$"},
	} {
		s.disp.Do(c.cmd)
		h.frame()
		if !s.pal.open || s.pal.mode != c.mode || s.pal.ed.Text() != c.text {
			t.Errorf("%s: open %v mode %v text %q, want mode %v text %q", c.cmd, s.pal.open, s.pal.mode, s.pal.ed.Text(), c.mode, c.text)
		}
		s.closePalette()
	}
	// Go to Line needs an open file.
	s.openPath(root + "/src/main.asm")
	h.frame()
	s.disp.Do(ide.CmdGoLine)
	h.frame()
	if !s.pal.open || s.pal.mode != palLine || s.pal.ed.Text() != ":" {
		t.Fatalf("go to line: mode %v text %q", s.pal.mode, s.pal.ed.Text())
	}
	// The same shortcut again closes it; another one switches the mode.
	s.disp.Do(ide.CmdGoLine)
	if s.pal.open {
		t.Fatal("the same shortcut did not close the palette")
	}
	s.disp.Do(ide.CmdGoLine)
	s.disp.Do(ide.CmdViewPalette)
	if !s.pal.open || s.pal.mode != palCommands || s.pal.ed.Text() != ">" {
		t.Fatalf("switch: mode %v text %q", s.pal.mode, s.pal.ed.Text())
	}
}

func TestPaletteSwitchesModeLiveAndBackspaceReturnsToFiles(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.disp.Do(ide.CmdGoQuickOpen)
	h.frame()
	s.pal.ed.SetText(">")
	s.refilter()
	if s.pal.mode != palCommands || len(s.pal.items) == 0 {
		t.Fatalf("after >: mode %v, %d items", s.pal.mode, len(s.pal.items))
	}
	s.pal.ed.SetText(":5")
	s.refilter()
	if s.pal.mode != palLine || s.pal.body != "5" {
		t.Fatalf("after :5: mode %v body %q", s.pal.mode, s.pal.body)
	}
	s.pal.ed.SetText(">")
	s.pal.ed.SetCaret(1, 1)
	s.refilter()
	h.press(key.NameDeleteBackward, 0)
	if s.pal.ed.Text() != "" || s.pal.mode != palFiles {
		t.Fatalf("backspace on the bare prefix: text %q mode %v", s.pal.ed.Text(), s.pal.mode)
	}
}

func TestPaletteMRUOrderAndCap(t *testing.T) {
	var l []string
	for i := 0; i < ide.MaxPaletteMRU+5; i++ {
		l = ide.PushMRU(l, fmt.Sprintf("c:x%d", i))
	}
	if len(l) != ide.MaxPaletteMRU || l[0] != fmt.Sprintf("c:x%d", ide.MaxPaletteMRU+4) {
		t.Fatalf("cap or order: %d %v", len(l), l[:2])
	}
	l = ide.PushMRU(l, "c:x10")
	if l[0] != "c:x10" || len(l) != ide.MaxPaletteMRU {
		t.Fatalf("a repeat moves to the front once: %v", l[:3])
	}
	n := 0
	for _, e := range l {
		if e == "c:x10" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d copies", n)
	}
}

func TestPaletteRecentCommandsAndFilesFirst(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.sess.PaletteMRU = nil
	s.palRemember("c:" + string(ide.CmdViewSplitRight))
	s.palRemember("c:" + string(ide.CmdToggleBreakpoint))
	s.palRemember("f:src/lib/util.asm")
	s.palRemember("f:gone.asm") // not in the project: skipped
	s.disp.Do(ide.CmdViewPalette)
	h.frame()
	if len(s.pal.items) < 2 || s.pal.items[0].cmd != ide.CmdToggleBreakpoint || s.pal.items[1].cmd != ide.CmdViewSplitRight {
		t.Fatalf("recent commands not first: %+v", s.pal.items[:2])
	}
	for _, it := range s.pal.items[2:] {
		if it.cmd == ide.CmdViewSplitRight || it.cmd == ide.CmdToggleBreakpoint {
			t.Fatal("a recent command is listed twice")
		}
	}
	s.closePalette()
	s.disp.Do(ide.CmdGoQuickOpen)
	h.waitFor("the index", func() bool { h.frame(); _, d, _ := s.pal.idx.Files(); return d && len(s.pal.items) > 0 })
	if s.pal.items[0].title != "src/lib/util.asm" {
		t.Fatalf("recent file not first: %+v", s.pal.items)
	}
	for _, it := range s.pal.items {
		if it.title == "gone.asm" {
			t.Fatal("a file outside the index is listed")
		}
	}
	// Running a command puts it first and saves it with the session.
	s.closePalette()
	s.palRemember("c:" + string(ide.CmdViewSplitRight))
	if got := s.palRecent("c:"); got[0] != string(ide.CmdViewSplitRight) {
		t.Fatalf("recent: %v", got)
	}
}

func TestPaletteDisabledCommandsKeepAReason(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.disp.Do(ide.CmdViewPalette)
	h.frame()
	found := map[ide.Command]palItem{}
	for _, it := range s.pal.items {
		found[it.cmd] = it
	}
	s.pal.ed.SetText(">")
	s.refilter()
	s.pal.ed.SetText(">step over")
	s.refilter()
	var step palItem
	for _, it := range s.pal.items {
		if it.cmd == ide.CmdStepOver {
			step = it
		}
	}
	if step.cmd == "" || step.enabled || step.reason != s.tr.T("palette_why_session") {
		t.Fatalf("Step Over: %+v", step)
	}
	if r := s.cmdDisabledReason(ide.CmdBuild); r != s.tr.T("palette_why_project") {
		t.Errorf("Build: %q", r)
	}
	if r := s.cmdDisabledReason(ide.CmdViewSplitRight); r != s.tr.T("palette_why_generic") {
		t.Errorf("generic: %q", r)
	}
	for _, it := range s.pal.items {
		if !it.enabled && it.reason == "" {
			t.Errorf("%s is disabled without a reason", it.cmd)
		}
	}
	// Enter on it does not run and says why.
	s.pal.sel = 0
	for i, it := range s.pal.items {
		if it.cmd == ide.CmdStepOver {
			s.pal.sel = i
		}
	}
	s.paletteRun(s.pal.sel)
	if !s.pal.open {
		t.Error("a disabled row closed the palette")
	}
}

func TestPaletteLineAndAddressModes(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.openPath(root + "/src/main.asm")
	h.frame()
	s.disp.Do(ide.CmdGoLine)
	s.pal.ed.SetText(":3")
	s.refilter()
	if len(s.pal.items) != 1 || s.pal.items[0].line != 3 {
		t.Fatalf("line row: %+v", s.pal.items)
	}
	s.paletteRun(0)
	if s.pal.open {
		t.Fatal("still open")
	}
	if l, _ := s.fgroup().cur().ed.Buf.LineOf(s.fgroup().cur().ed.CaretOffset()); l != 2 {
		t.Fatalf("caret on line %d", l+1)
	}
	s.disp.Do(ide.CmdGoAddress)
	s.pal.ed.SetText("$c000")
	s.refilter()
	if len(s.pal.items) != 1 || s.pal.items[0].arg != "$c000" {
		t.Fatalf("address row: %+v note %q", s.pal.items, s.pal.note)
	}
	s.pal.ed.SetText("$zz!")
	s.refilter()
	if len(s.pal.items) != 0 || s.pal.note == "" {
		t.Fatalf("a bad address: %+v", s.pal.items)
	}
}

func TestPaletteFuzzyResultsCapped(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.disp.Do(ide.CmdViewPalette)
	s.pal.ed.SetText(">e")
	s.refilter()
	if len(s.pal.items) > palMax {
		t.Fatalf("%d results", len(s.pal.items))
	}
}
