package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func padHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, "", nil)
	h.s.runCommand(ide.CmdViewScratchpad)
	h.frame()
	h.frame()
	if !h.s.pad.visible {
		t.Fatal("the scratchpad did not show")
	}
	return h
}

// padRun types an entry and runs it with the command, and waits for the end.
func (h *harness) padRun(src string) {
	h.t.Helper()
	p := &h.s.pad
	p.ed.SetText(src)
	h.frame()
	h.s.runCommand(ide.CmdScratchpadRun)
	h.waitFor("the scratchpad run", func() bool { return !p.running })
}

func TestScratchpadRunCarriesStateAndResets(t *testing.T) {
	h := padHarness(t)
	p := &h.s.pad
	h.padRun("lda #$01\nsta $d020")
	if p.res == nil || !p.res.ok || p.res.out.A != 1 || p.res.out.Cycles != 6 {
		t.Fatalf("%+v", p.res)
	}
	if len(p.res.out.Changes) != 1 || p.res.out.Changes[0].Addr != 0xD020 {
		t.Fatalf("changes %+v", p.res.out.Changes)
	}
	if p.ed.Text() != "" {
		t.Fatal("the input was not cleared after a run")
	}
	h.padRun("tax\ninx")
	if p.res.out.X != 2 || p.res.out.A != 1 {
		t.Fatalf("registers did not carry on: %+v", p.res.out)
	}
	h.frame()
	if len(p.rows) == 0 {
		t.Fatal("nothing drawn")
	}
	h.s.runCommand(ide.CmdScratchpadReset)
	if p.res != nil || p.sess != nil || len(p.entries) != 0 {
		t.Fatal("reset left state")
	}
	h.padRun("nop")
	if p.res.out.A != 0 || p.res.out.X != 0 {
		t.Fatalf("after reset %+v", p.res.out)
	}
}

func TestScratchpadAssemblerErrorIsInline(t *testing.T) {
	h := padHarness(t)
	p := &h.s.pad
	h.padRun("lda #1\nlda nosuch")
	if p.res == nil || p.res.ok || len(p.res.diags) != 1 {
		t.Fatalf("%+v", p.res)
	}
	if p.ed.Text() == "" {
		t.Fatal("the input was cleared after an error")
	}
	h.frame()
	txt := strings.Join(p.rows, "\n")
	if !strings.Contains(txt, "Line 2, column 5") || !strings.Contains(txt, "nosuch") {
		t.Fatalf("rows %q", txt)
	}
	if len(p.entries) != 0 {
		t.Fatal("a failed entry was kept")
	}
}

func TestScratchpadInstructionLimitAndChangeCap(t *testing.T) {
	h := padHarness(t)
	p := &h.s.pad
	h.padRun("loop: jmp loop")
	if p.res.out.Stop != "limit" {
		t.Fatalf("%+v", p.res.out)
	}
	h.frame()
	if !strings.Contains(strings.Join(p.rows, "\n"), "1000000") {
		t.Fatalf("rows %q", p.rows)
	}
	h.s.runCommand(ide.CmdScratchpadReset)
	h.padRun("ldx #0\nl: txa\nsta $0400,x\ninx\nbne l")
	h.frame()
	rows := strings.Join(p.rows, "\n")
	if !strings.Contains(rows, "and 191 more") || !strings.Contains(rows, "$0401  $00 → $01") {
		t.Fatalf("rows %q", rows)
	}
}

func TestScratchpadHistoryWithUpAndDown(t *testing.T) {
	h := padHarness(t)
	p := &h.s.pad
	h.padRun("lda #1")
	h.padRun("ldx #2")
	p.focusReq = true
	h.frame()
	h.press(key.NameUpArrow, 0)
	if p.ed.Text() != "ldx #2" {
		t.Fatalf("got %q", p.ed.Text())
	}
	h.press(key.NameUpArrow, 0)
	if p.ed.Text() != "lda #1" {
		t.Fatalf("got %q", p.ed.Text())
	}
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	if p.ed.Text() != "" {
		t.Fatalf("got %q", p.ed.Text())
	}
}

func TestScratchpadCommandReasons(t *testing.T) {
	h := padHarness(t)
	s := h.s
	for _, c := range []ide.Command{ide.CmdScratchpadRun, ide.CmdScratchpadReset, ide.CmdScratchpadCopy, ide.CmdScratchpadSymbols} {
		on, _ := s.cmdState(c)
		if on {
			t.Fatalf("%s enabled in a fresh scratchpad", c)
		}
		if s.specificReason(c) == "" {
			t.Fatalf("%s has no reason", c)
		}
	}
	if on, _ := s.cmdState(ide.CmdViewScratchpad); !on {
		t.Fatal("view.scratchpad must always work")
	}
	s.pad.ed.SetText("nop")
	if !s.cmdEnabled(ide.CmdScratchpadRun) || !s.cmdEnabled(ide.CmdScratchpadCopy) {
		t.Fatal("run and copy need only text")
	}
	h.padRun("nop")
	if !s.cmdEnabled(ide.CmdScratchpadReset) || !s.cmdEnabled(ide.CmdScratchpadCopy) {
		t.Fatal("reset and copy after a run")
	}
	s.pad.running = true
	if s.cmdEnabled(ide.CmdScratchpadReset) {
		t.Fatal("reset while running")
	}
	s.pad.running = false
	// every command has a title in both locales, and is in the palette list
	for _, c := range []ide.Command{ide.CmdViewScratchpad, ide.CmdScratchpadRun, ide.CmdScratchpadReset, ide.CmdScratchpadCopy, ide.CmdScratchpadSymbols} {
		if ttl := s.cmdTitle(c); ttl == "" || strings.HasPrefix(ttl, "cmd_") {
			t.Fatalf("%s title %q", c, ttl)
		}
		found := false
		for _, a := range ide.AllCommands {
			found = found || a == c
		}
		if !found {
			t.Fatalf("%s not in AllCommands", c)
		}
	}
}

func TestScratchpadBothLocalesAndNarrowLayout(t *testing.T) {
	for _, lang := range []ide.Command{ide.CmdViewLanguageEn, ide.CmdViewLanguagePl} {
		for _, w := range []int{600, 1100} {
			h := padHarness(t)
			h.s.disp.Do(lang)
			h.size = image.Pt(w, 640)
			var drawn []string
			textSpy = func(x string) { drawn = append(drawn, x) }
			h.frame()
			h.padRun("lda #$01\nsta $d020")
			h.s.pad.ed.SetText("")
			h.frame()
			h.s.runCommand(ide.CmdScratchpadReset)
			h.frame()
			textSpy = nil
			for _, d := range drawn {
				if strings.HasPrefix(d, "scratch_") || strings.HasPrefix(d, "why_scratch") || strings.HasPrefix(d, "cmd_") {
					t.Fatalf("raw key drawn: %q", d)
				}
			}
			p := &h.s.pad
			for name, r := range map[string]image.Rectangle{"run": p.rects.run, "reset": p.rects.reset, "copy": p.rects.copy, "sym": p.rects.sym} {
				if r.Max.X > w || r.Min.X < 0 {
					t.Errorf("%s %d: %s button %v leaves the panel", lang, w, name, r)
				}
			}
			if p.rects.out.Dy() <= 0 || p.rects.input.Dy() <= 0 {
				t.Errorf("%d wide: no room for the input and output: %v %v", w, p.rects.input, p.rects.out)
			}
			// the empty state explains what to type
			txt := strings.Join(p.rows, "\n")
			if !strings.Contains(txt, "lda #$01") || !strings.Contains(txt, "sta $d020") {
				t.Errorf("empty state without the example: %q", txt)
			}
		}
	}
}

func TestScratchpadEnterRunsAndEscapeCloses(t *testing.T) {
	h := padHarness(t)
	p := &h.s.pad
	p.ed.SetText("ldy #7")
	p.focusReq = true
	h.frame()
	h.press(key.NameReturn, 0)
	h.waitFor("run by Enter", func() bool { return !p.running && p.res != nil })
	if !p.res.ok || p.res.out.Y != 7 {
		t.Fatalf("%+v", p.res)
	}
	p.focusReq = true
	h.frame()
	h.press(key.NameEscape, 0)
	if p.visible {
		t.Fatal("Escape did not close")
	}
}
