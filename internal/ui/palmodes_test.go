package ui

import (
	"fmt"
	"strings"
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
	// R7 (audit 60a): the Panels open without a session, so no reason.
	if en, _ := s.cmdState(ide.CmdPanelRegs); !en {
		t.Error("Debug Panel: Registers is disabled without a session")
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

func TestCmdStateAgreesWithEnabledAndGivesReasons(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	specific := map[ide.Command]string{
		ide.CmdBuild: whyProject, ide.CmdStepOver: whySession, ide.CmdFileSave: whyFile,
		ide.CmdGfxExportPNG: whyGfx, ide.CmdEditFind: whyFile, ide.CmdStop: whySession,
	}
	for _, c := range ide.AllCommands {
		on, why := s.cmdState(c)
		if on != s.cmdEnabled(c) {
			t.Errorf("%s: cmdState %v, cmdEnabled %v", c, on, s.cmdEnabled(c))
		}
		r := s.cmdDisabledReason(c)
		switch {
		case on && (why != "" || r != ""):
			t.Errorf("%s: enabled with reason %q / %q", c, why, r)
		case !on && (why == "" || r == ""):
			t.Errorf("%s: disabled without a reason", c)
		}
		if want, ok := specific[c]; ok && !on && why != want {
			t.Errorf("%s: reason %q, want %q", c, why, want)
		}
	}
}

func TestPaletteShowsAndMatchesCategory(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	if got := s.cmdCategory(ide.CmdViewSplitRight); got != s.tr.T("menu_view") {
		t.Fatalf("category: %q", got)
	}
	if got := s.cmdCategory(ide.CmdSettingsOpen); got != "Settings" {
		t.Fatalf("settings category: %q", got)
	}
	if got := s.cmdCategory("machine.c64"); got != s.tr.T("tb_machine_menu") {
		t.Fatalf("machine category: %q", got)
	}
	if palCategory("SID", "SID: Stop") != "" || palCategory("Debug", "Debug Panel: Memory") != "" {
		t.Error("a category doubled")
	}
	if palCategory("View", "Split Right") != "View" {
		t.Error("category dropped")
	}
	s.disp.Do(ide.CmdViewPalette)
	s.pal.ed.SetText(">")
	s.refilter()
	s.pal.ed.SetText(">view split")
	s.refilter()
	var got palItem
	for _, it := range s.pal.items {
		if it.cmd == ide.CmdViewSplitRight {
			got = it
		}
	}
	if got.cmd == "" || got.cat != s.tr.T("menu_view") {
		t.Fatalf("View Split Right not found by its category: %+v", s.pal.items)
	}
	for i, c := range s.pal.cmds {
		if cat := s.pal.cats[i]; cat != "" && strings.EqualFold(s.pal.titles[i][:min(len(cat), len(s.pal.titles[i]))], cat) {
			t.Errorf("%s: category %q doubles the title %q", c, cat, s.pal.titles[i])
		}
	}
}

// A greyed command says why in words of its own and sits below the commands
// that can run; the Close Folder row says that no folder is open.
func TestPaletteReasonsAndOrder(t *testing.T) {
	h := startHarness(t, Options{})
	h.frame()
	s := h.s
	if got := s.cmdDisabledReason(ide.CmdFileCloseFolder); got != "no folder open" {
		t.Errorf("close folder: %q", got)
	}
	if got := s.cmdDisabledReason(ide.CmdFileSaveAll); got != "nothing unsaved" {
		t.Errorf("save all: %q", got)
	}
	if got := s.cmdDisabledReason(ide.CmdViewCloseGroup); got != "only one editor group" {
		t.Errorf("close group: %q", got)
	}
	s.openPalette(palCommands)
	if len(s.pal.items) == 0 {
		t.Fatal("no commands")
	}
	seenOff := false
	for _, it := range s.pal.items {
		if !it.enabled {
			seenOff = true
			if it.reason == "" || it.reason == s.tr.T("palette_why_generic") && s.specificReason(it.cmd) != "" {
				t.Errorf("%s: reason %q", it.cmd, it.reason)
			}
		} else if seenOff {
			t.Fatalf("enabled row %s after a greyed one", it.cmd)
		}
	}
	// The same with a query.
	s.pal.ed.SetText(">close")
	s.refilter()
	// Inside a score band the rows that can run come first (B31-N1).
	for i := 1; i < len(s.pal.items); i++ {
		a, b := s.pal.items[i-1], s.pal.items[i]
		if a.score/palBand == b.score/palBand && !a.enabled && b.enabled {
			t.Fatalf("query: enabled row %s after a greyed one in its band", b.cmd)
		}
	}
	// Clicking a greyed menu row would say why.
	if got := s.disabledText(ide.CmdFileCloseFolder); !strings.HasSuffix(got, ": no folder open") {
		t.Errorf("status text %q", got)
	}
}

// "$boot.asm" is a file name: with no address that fits and a file that does,
// the prefix does not hijack the search.
func TestPalettePrefixDoesNotHijackFileNames(t *testing.T) {
	root := writeProject(t, map[string]string{"pagezero.toml": "[[targets]]\nsources = [\"main.asm\"]\n", "main.asm": "rts\n", "$boot.asm": "rts\n"})
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	s.openPalette(palFiles)
	h.waitFor("index", func() bool {
		s.ensureIndex()
		_, done, _ := s.pal.idx.Files()
		return done
	})
	s.pal.ed.SetText("$boot.asm")
	s.refilter()
	if s.pal.mode != palFiles || len(s.pal.items) != 1 || s.pal.items[0].title != "$boot.asm" {
		t.Fatalf("mode %v items %+v", s.pal.mode, s.pal.items)
	}
	// Without such a file the address mode keeps its message.
	s.pal.ed.SetText("$zzzz")
	s.refilter()
	if s.pal.mode != palAddr || len(s.pal.items) != 0 || s.pal.note == "" {
		t.Fatalf("mode %v items %d note %q", s.pal.mode, len(s.pal.items), s.pal.note)
	}
}

// palFound returns the commands the palette lists for ">"+query.
func palFound(h *harness, query string) []ide.Command {
	s := h.s
	s.disp.Do(ide.CmdViewPalette)
	s.pal.ed.SetText(">" + query)
	s.refilter()
	var out []ide.Command
	for _, it := range s.pal.items {
		out = append(out, it.cmd)
	}
	return out
}

func hasCmd(cs []ide.Command, c ide.Command) bool {
	for _, x := range cs {
		if x == c {
			return true
		}
	}
	return false
}

// B30-N1: "quit" and "preferences" find Exit and Settings (keywords, not
// renamed titles), in both languages.
func TestPaletteKeywords(t *testing.T) {
	h := newHarness(t, "", nil)
	for _, q := range []string{"quit", "exit"} {
		if !hasCmd(palFound(h, q), ide.CmdFileExit) {
			t.Errorf("en %q does not find Exit", q)
		}
	}
	for _, q := range []string{"preferences", "options", "settings"} {
		if !hasCmd(palFound(h, q), ide.CmdSettingsOpen) {
			t.Errorf("en %q does not find Settings", q)
		}
	}
	h.s.runCommand(ide.CmdViewLanguagePl)
	h.frame()
	h.s.pal.cmdsReady = false
	for _, q := range []string{"quit", "wyjdz", "wyjście", "zakoncz"} {
		if !hasCmd(palFound(h, q), ide.CmdFileExit) {
			t.Errorf("pl %q does not find Exit", q)
		}
	}
	for _, q := range []string{"preferencje", "opcje", "ustawienia"} {
		if !hasCmd(palFound(h, q), ide.CmdSettingsOpen) {
			t.Errorf("pl %q does not find Settings", q)
		}
	}
}

// B30-N2: the palette ignores Polish diacritics in the query and the titles.
func TestPaletteIgnoresPolishDiacritics(t *testing.T) {
	h := newHarness(t, "", nil)
	h.s.runCommand(ide.CmdViewLanguagePl)
	h.frame()
	h.s.pal.cmdsReady = false
	with, without := palFound(h, "przełącz"), palFound(h, "przelacz")
	if len(with) == 0 || len(with) != len(without) {
		t.Fatalf("przełącz finds %d rows, przelacz %d", len(with), len(without))
	}
	if n := len(palFound(h, "PAMIĘĆ")); n != len(palFound(h, "pamiec")) {
		t.Errorf("pamięć and pamiec differ: %d", n)
	}
}

// B34-R3: "d64" finds the disk image commands and "crt" the cartridge ones,
// in both languages.
func TestPaletteDiskAndCartridgeKeywords(t *testing.T) {
	h := newHarness(t, "", nil)
	check := func(lang string) {
		for q, cmds := range map[string][]ide.Command{
			"d64": {ide.CmdFileNewDisk, ide.CmdHWDisk1541},
			"crt": {ide.CmdRunUltimate, ide.CmdHWTeensyROM},
		} {
			found := palFound(h, q)
			for _, c := range cmds {
				if !hasCmd(found, c) {
					t.Errorf("%s %q does not find %s", lang, q, c)
				}
			}
		}
	}
	check("en")
	h.s.runCommand(ide.CmdViewLanguagePl)
	h.frame()
	h.s.pal.cmdsReady = false
	check("pl")
}
