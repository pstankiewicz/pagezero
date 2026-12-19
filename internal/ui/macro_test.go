package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/macro"
	"pagezero/internal/problems"
)

func macroHarness(t *testing.T, src string) *harness {
	t.Helper()
	return memProject(t, "en", map[string]string{"main.asm": src}, "main.asm")
}

func (h *harness) text() string { return string(h.s.ed.Buf.Bytes()) }

// play runs frames until the macro job is over.
func (h *harness) macroDone() {
	h.t.Helper()
	for i := 0; i < 2000 && h.s.mac.play != nil; i++ {
		h.frame()
	}
	if h.s.mac.play != nil {
		h.t.Fatalf("the macro never ended: %d plays, text %q, steps %+v", h.s.mac.play.done, h.text(), h.s.mac.play.steps)
	}
}

func TestMacroRecordsTypingMovesAndPlaysAsOneUndoStep(t *testing.T) {
	h := macroHarness(t, "one\ntwo\nthree\n")
	h.s.ed.SetCaret(0)
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.frame()
	if !h.s.mac.rec {
		t.Fatal("not recording")
	}
	h.press(key.NameHome, 0)
	h.typeText("; ")
	h.typeText("x")
	h.press(key.NameDownArrow, 0)
	h.s.disp.Do(ide.CmdEditMacroRecord)
	if h.s.mac.rec || len(h.s.mac.last) != 3 {
		t.Fatalf("rec=%v last=%+v", h.s.mac.rec, h.s.mac.last)
	}
	if h.s.mac.last[1].Text != "; x" {
		t.Fatalf("typed text not one step: %+v", h.s.mac.last)
	}
	if got := h.text(); got != "; xone\ntwo\nthree\n" {
		t.Fatalf("text %q", got)
	}
	h.s.disp.Do(ide.CmdEditMacroPlay)
	h.macroDone()
	if got := h.text(); got != "; xone\n; xtwo\nthree\n" {
		t.Fatalf("after play %q", got)
	}
	h.s.disp.Do(ide.CmdEditUndo)
	h.frame()
	if got := h.text(); got != "; xone\ntwo\nthree\n" {
		t.Fatalf("one undo step expected, got %q", got)
	}
}

func TestMacroPlayNTimesIsOneUndoStepPerPlay(t *testing.T) {
	h := macroHarness(t, "a\nb\nc\nd\n")
	h.s.ed.SetCaret(0)
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.press(key.NameHome, 0)
	h.typeText("-")
	h.press(key.NameDownArrow, 0)
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.s.macroStart(h.s.mac.last, "", 2, false)
	h.macroDone()
	if got := h.text(); got != "-a\n-b\n-c\nd\n" {
		t.Fatalf("text %q", got)
	}
	h.s.disp.Do(ide.CmdEditUndo)
	h.frame()
	if got := h.text(); got != "-a\n-b\nc\nd\n" {
		t.Fatalf("undo went back more than one play: %q", got)
	}
}

func TestMacroUntilEndOfFileStops(t *testing.T) {
	h := macroHarness(t, "a\nb\nc\n")
	h.s.ed.SetCaret(0)
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.press(key.NameHome, 0)
	h.typeText("#")
	h.press(key.NameDownArrow, 0)
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.s.macroStart(h.s.mac.last, "", 0, true)
	h.macroDone()
	if got := h.text(); !strings.HasPrefix(got, "#a\n#b\n#c\n") || strings.Count(got, "#") > 4 {
		t.Fatalf("text %q", got)
	}
	if !strings.Contains(h.s.status, "Macro stopped after") {
		t.Fatalf("status %q", h.s.status)
	}
}

func TestMacroSelectionsMultiCursorAndFind(t *testing.T) {
	h := macroHarness(t, "foo bar foo\nfoo\n")
	h.s.ed.SetCaret(0)
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.press(key.NameRightArrow, key.ModShift) // select "f"
	h.press(key.NameRightArrow, key.ModShift)
	h.press(key.NameRightArrow, key.ModShift)
	h.press("D", key.ModShortcut) // add next occurrence: "foo" twice
	h.typeText("X")
	h.s.disp.Do(ide.CmdEditMacroRecord)
	if got := h.text(); got != "X bar X\nfoo\n" {
		t.Fatalf("recorded run: %q", got)
	}
	h.s.ed.SetCaret(len("X bar X\n"))
	h.s.disp.Do(ide.CmdEditMacroPlay)
	h.macroDone()
	if got := h.text(); !strings.HasSuffix(got, "X\n") {
		t.Fatalf("play: %q", got)
	}

	// Find next carries the search text and options.
	h2 := macroHarness(t, "lda #1\nsta $d020\nlda #2\n")
	h2.s.ed.SetCaret(0)
	h2.s.fb.init()
	h2.s.fb.find.SetText("lda")
	h2.s.fb.opts.Case = true
	h2.s.disp.Do(ide.CmdEditMacroRecord)
	h2.s.disp.Do(ide.CmdEditFindNext)
	h2.s.disp.Do(ide.CmdEditMacroRecord)
	if len(h2.s.mac.last) != 1 || h2.s.mac.last[0].Text != "lda" || h2.s.mac.last[0].Opts != "case" {
		t.Fatalf("find step %+v", h2.s.mac.last)
	}
	h2.s.fb.find.SetText("zzz")
	h2.s.ed.SetCaret(0)
	h2.s.disp.Do(ide.CmdEditMacroPlay)
	h2.macroDone()
	if lo, hi := h2.s.ed.Selection(); hi-lo != 3 || h2.text()[lo:hi] != "lda" {
		t.Fatalf("the macro did not search for its own text: %d-%d", lo, hi)
	}
}

func TestMacroSkipsWindowCommandsAndSaysSo(t *testing.T) {
	h := macroHarness(t, "x\n")
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.s.disp.Do(ide.CmdViewMinimap)
	if !strings.Contains(h.s.status, "Not recorded") {
		t.Fatalf("status %q", h.s.status)
	}
	h.typeText("a")
	h.s.disp.Do(ide.CmdEditMacroRecord)
	if len(h.s.mac.last) != 1 || h.s.mac.last[0].Kind != macro.KindText {
		t.Fatalf("last %+v", h.s.mac.last)
	}
}

func TestMacroEscapeDoesNotStopRecording(t *testing.T) {
	h := macroHarness(t, "x\n")
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.press(key.NameEscape, 0)
	if !h.s.mac.rec {
		t.Fatal("Escape stopped the recording")
	}
	h.s.disp.Do(ide.CmdEditMacroRecord)
	if len(h.s.mac.last) != 1 || h.s.mac.last[0].Key != "Esc" {
		t.Fatalf("last %+v", h.s.mac.last)
	}
}

func TestMacroDisabledReasons(t *testing.T) {
	h := macroHarness(t, "x\n")
	if on, _ := h.s.cmdState(ide.CmdEditMacroPlay); on {
		t.Fatal("play without a recording")
	}
	if r := h.s.cmdDisabledReason(ide.CmdEditMacroPlay); !strings.Contains(r, "record a macro first") {
		t.Fatalf("reason %q", r)
	}
	if r := h.s.cmdDisabledReason(ide.CmdEditMacroSave); !strings.Contains(r, "record a macro first") {
		t.Fatalf("reason %q", r)
	}
	if r := h.s.cmdDisabledReason(ide.CmdEditMacroManage); !strings.Contains(r, "no macro is saved") {
		t.Fatalf("reason %q", r)
	}
	h.s.mac.last = []macro.Step{{Kind: macro.KindText, Text: "a"}}
	if on, _ := h.s.cmdState(ide.CmdEditMacroPlay); !on {
		t.Fatal("play disabled with a macro")
	}
	h.s.ed.Buf.SetReadOnly(true)
	if r := h.s.cmdDisabledReason(ide.CmdEditMacroPlay); !strings.Contains(r, "read only") {
		t.Fatalf("reason %q", r)
	}
	h.s.ed.Buf.SetReadOnly(false)
	h.s.setVim(true, false)
	h.frame()
	for _, c := range []ide.Command{ide.CmdEditMacroRecord, ide.CmdEditMacroPlay, ide.CmdEditMacroPlayN} {
		if r := h.s.cmdDisabledReason(c); !strings.Contains(r, "Vim") {
			t.Fatalf("%s: reason %q", c, r)
		}
	}
	// Vim mode records nothing.
	h.s.setVim(false, false)
}

func TestMacroStatusSegment(t *testing.T) {
	h := macroHarness(t, "x\n")
	if _, ok := h.s.macroSeg(); ok {
		t.Fatal("segment without a recording")
	}
	h.s.disp.Do(ide.CmdEditMacroRecord)
	g, ok := h.s.macroSeg()
	if !ok || g.text != "Recording macro" || g.act == nil {
		t.Fatalf("seg %+v", g)
	}
	h.frame()
	g.act() // a click stops it
	if h.s.mac.rec {
		t.Fatal("the click did not stop the recording")
	}
}

func TestMacroSaveLoadAndBadFile(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "a\nb\n",
	})
	h, cfg := scriptWindow(t, root, nil)
	h.waitFor("the load", func() bool { h.frame(); return h.s.mac.loaded })
	h.s.mac.last = []macro.Step{{Kind: macro.KindKey, Key: "End"}, {Kind: macro.KindText, Text: ";"}}
	h.s.macroKeep("Semi", h.s.mac.last)
	h.waitFor("the file", func() bool {
		b, err := os.ReadFile(filepath.Join(cfg.Dir, macro.FileName))
		return err == nil && strings.Contains(string(b), "Semi")
	})
	// A new window reads it back.
	h2, _ := scriptWindowAt(t, root, cfg.Dir)
	h2.waitFor("the load", func() bool { h2.frame(); return h2.s.mac.loaded })
	if len(h2.s.mac.saved) != 1 || h2.s.mac.saved[0].Name != "Semi" || len(h2.s.mac.saved[0].Steps) != 2 {
		t.Fatalf("saved %+v", h2.s.mac.saved)
	}
	h2.s.macroStart(h2.s.mac.saved[0].Steps, "Semi", 1, false)
	h2.macroDone()
	if got := h2.text(); got != "a;\nb\n" && got != "a\nb\n;" {
		// the caret starts at the top: End then ';'.
		t.Fatalf("saved macro played: %q", got)
	}

	// A bad file: a problem entry that jumps to the file, the good macro stays.
	bad := "[[macro]]\nname = \"bad\"\n[[macro.step]]\nkind = \"cmd\"\ncmd = \"build.run\"\n\n" +
		"[[macro]]\nname = \"good\"\n[[macro.step]]\nkind = \"key\"\nkey = \"End\"\n"
	must(t, os.WriteFile(filepath.Join(cfg.Dir, macro.FileName), []byte(bad), 0o644))
	h3, _ := scriptWindowAt(t, root, cfg.Dir)
	h3.waitFor("the load", func() bool { h3.frame(); return h3.s.mac.loaded })
	if len(h3.s.mac.saved) != 1 || h3.s.mac.saved[0].Name != "good" || len(h3.s.mac.probs) != 1 {
		t.Fatalf("saved %+v probs %+v", h3.s.mac.saved, h3.s.mac.probs)
	}
	p := h3.s.mac.probs[0]
	if msg := h3.s.problemMessage(p); !strings.Contains(msg, "build.run") || msg == p.Key {
		t.Fatalf("message %q", msg)
	}
	if path, ok := h3.s.macroProblemPath(p); !ok || path != filepath.Join(cfg.Dir, macro.FileName) {
		t.Fatalf("path %q", path)
	}
	// Saving keeps the bad file as a backup.
	h3.s.macroKeep("More", []macro.Step{{Kind: macro.KindKey, Key: "Home"}})
	h3.waitFor("the backup", func() bool {
		b, err := os.ReadFile(filepath.Join(cfg.Dir, macro.FileName+".bak"))
		return err == nil && strings.Contains(string(b), "build.run")
	})
}

func scriptWindowAt(t *testing.T, root, cfgDir string) (*harness, *ide.UserConfig) {
	t.Helper()
	h, cfg := scriptWindow(t, root, nil)
	_ = cfg
	// scriptWindow made its own folder; point a fresh state at the old one.
	h.s.cfg.Dir = cfgDir
	h.s.mac = macroState{}
	return h, h.s.cfg
}

func TestMacroManageRenameDelete(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":  "a\n",
	})
	h, _ := scriptWindow(t, root, nil)
	h.waitFor("the load", func() bool { h.frame(); return h.s.mac.loaded })
	h.s.macroKeep("One", []macro.Step{{Kind: macro.KindKey, Key: "End"}})
	h.s.macroKeep("Two", []macro.Step{{Kind: macro.KindKey, Key: "Home"}})
	h.s.macroAskRename("One")
	h.s.gfx.ask.submit("Uno")
	if macro.Find(h.s.mac.saved, "Uno") != 0 || macro.Find(h.s.mac.saved, "One") >= 0 {
		t.Fatalf("saved %+v", h.s.mac.saved)
	}
	h.s.macroAskRename("Two")
	h.s.gfx.ask.submit("uno") // taken
	if macro.Find(h.s.mac.saved, "Two") != 1 {
		t.Fatalf("a name was taken twice: %+v", h.s.mac.saved)
	}
	h.s.macroAskDelete("Uno")
	h.s.gfx.ask.buttons[0].act()
	if len(h.s.mac.saved) != 1 || h.s.mac.saved[0].Name != "Two" {
		t.Fatalf("saved %+v", h.s.mac.saved)
	}
	h.waitFor("the file", func() bool {
		b, err := os.ReadFile(h.s.macroPath())
		return err == nil && strings.Contains(string(b), "Two") && !strings.Contains(string(b), "Uno")
	})
	// Every writer goroutine has run (or skipped itself) once the newest
	// version is done and the mutex is free.
	h.waitFor("the writers", func() bool {
		h.s.mac.ioMu.Lock()
		defer h.s.mac.ioMu.Unlock()
		return *h.s.mac.ioDone == h.s.mac.ioVer
	})
}

func TestMacroPolishAndPlurals(t *testing.T) {
	h := macroHarness(t, "x\n")
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	h.s.tr = pl
	want := map[int]string{1: "1 krok", 2: "2 kroki", 5: "5 kroków", 12: "12 kroków", 22: "22 kroki"}
	for n, w := range want {
		if got := h.s.macroSteps(n); got != w {
			t.Errorf("%d: %q want %q", n, got, w)
		}
	}
	if got := h.s.cmdTitle(ide.CmdEditMacroRecord); got != "Nagraj makro" {
		t.Errorf("title %q", got)
	}
	for _, c := range ide.MacroCommands {
		if h.s.cmdTitle(c) == "" || strings.HasPrefix(h.s.cmdTitle(c), "cmd_") {
			t.Errorf("%s has no title", c)
		}
	}
}

func TestMacroCommandsAreEditorCommands(t *testing.T) {
	for c := range macro.Commands {
		found := false
		for _, a := range ide.AllCommands {
			if string(a) == c {
				found = true
			}
		}
		if !found {
			t.Errorf("%s is not a command", c)
		}
	}
	_ = problems.Problem{}
}

func TestMacroVimModeRecordsNothing(t *testing.T) {
	h := macroHarness(t, "x\n")
	h.s.disp.Do(ide.CmdEditMacroRecord)
	h.s.setVim(true, false)
	h.frame()
	h.typeText("i")
	h.typeText("abc")
	h.press(key.NameEscape, 0)
	if n := len(h.s.mac.steps); n != 0 {
		t.Fatalf("Vim input recorded: %+v", h.s.mac.steps)
	}
	h.s.setVim(false, false)
}

func TestWriteMacrosBackupAndNoLeftovers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "macros.toml")
	first := []macro.Macro{{Name: "one", Steps: []macro.Step{{Kind: macro.KindText, Text: "a"}}}}
	second := []macro.Macro{{Name: "two", Steps: []macro.Step{{Kind: macro.KindText, Text: "b"}}}}
	if err := writeMacros(path, first, true); err != nil {
		t.Fatal(err)
	}
	old, _ := os.ReadFile(path)
	if err := writeMacros(path, second, true); err != nil {
		t.Fatal(err)
	}
	if bak, _ := os.ReadFile(path + ".bak"); string(bak) != string(old) || len(old) == 0 {
		t.Errorf("backup %q, want %q", bak, old)
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.Name() != "macros.toml" && e.Name() != "macros.toml.bak" {
			t.Errorf("leftover %s", e.Name())
		}
	}
}
