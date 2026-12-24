package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/routines"
)

// rtHarness opens a small ACME project with main.asm shown.
func rtHarness(t *testing.T, toml string) (*harness, string) {
	t.Helper()
	root := t.TempDir()
	if toml == "" {
		toml = "[[targets]]\nname = \"main\"\nassembler = \"acme\"\nsources = [\"main.asm\"]\n"
	}
	for n, c := range map[string]string{"pagezero.toml": toml, "main.asm": "* = $0801\n        rts\n"} {
		if err := os.WriteFile(filepath.Join(root, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := newHarnessOpts(t, Options{Path: filepath.Join(root, "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.doc.Path != "" })
	return h, root
}

func TestRoutinesCommandOpensWindowAndFilters(t *testing.T) {
	h, _ := rtHarness(t, "")
	s := h.s
	s.runCommand(ide.CmdHelpRoutines)
	h.frame()
	w := &s.rw
	if !w.open || len(w.shown) < 10 {
		t.Fatalf("open %v shown %d", w.open, len(w.shown))
	}
	all := len(w.shown)
	w.search.SetText("joystick")
	h.frame()
	if len(w.shown) != 1 || w.shown[0].ID != "joystick" {
		t.Fatalf("filter gave %d", len(w.shown))
	}
	w.search.SetText("zzzz")
	h.frame()
	if len(w.shown) != 0 {
		t.Fatal("a nonsense filter matched")
	}
	w.search.SetText("")
	h.frame()
	if len(w.shown) != all {
		t.Fatal("clearing the filter did not restore the list")
	}
	// Keyboard: Down moves, Escape closes.
	h.press(key.NameDownArrow, 0)
	if w.sel != 1 {
		t.Fatalf("sel %d", w.sel)
	}
	h.press(key.NameEscape, 0)
	if w.open {
		t.Fatal("Escape did not close the window")
	}
}

func TestRoutinesInsertIsOneUndoStep(t *testing.T) {
	h, _ := rtHarness(t, "")
	s := h.s
	s.openRoutines()
	h.frame()
	buf := s.doc.Buf
	before := string(buf.Bytes())
	s.rw.zp.SetText("$40")
	h.frame()
	h.press(key.NameReturn, 0)
	got := string(buf.Bytes())
	if s.rw.open || !strings.Contains(got, "Game routine: Joystick read") || !strings.Contains(got, "joy_zp = $40") {
		t.Fatalf("not inserted:\n%s", got)
	}
	buf.Undo()
	if string(buf.Bytes()) != before {
		t.Fatalf("one undo gives %q", buf.Bytes())
	}
}

func TestRoutinesDialectFollowsTarget(t *testing.T) {
	h, _ := rtHarness(t, "[[targets]]\nname = \"main\"\nassembler = \"kickass\"\nsources = [\"main.asm\"]\n")
	s := h.s
	s.openRoutines()
	if d, un := s.rtDialect(); d != routines.KickAss || un != "" {
		t.Fatalf("dialect %v %q", d, un)
	}
	s.rw.dial = 1
	if d, _ := s.rtDialect(); d != routines.Tass64 {
		t.Fatalf("picked dialect %v", d)
	}
	h2, _ := rtHarness(t, "[[targets]]\nname = \"main\"\nassembler = \"ca65\"\nsources = [\"main.asm\"]\n")
	h2.s.openRoutines()
	if d, un := h2.s.rtDialect(); d != routines.ACME || un != "ca65" {
		t.Fatalf("fallback %v %q", d, un)
	}
}

func TestRoutinesAddAsFileAsksBeforeOverwrite(t *testing.T) {
	h, root := rtHarness(t, "")
	s := h.s
	s.openRoutines()
	h.frame()
	s.rtAdd()
	lib, test := filepath.Join(root, "lib", "joystick.asm"), filepath.Join(root, "lib", "joystick_test.asm")
	for _, p := range []string{lib, test} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("not written: %v", err)
		}
	}
	// A second add must not overwrite: it asks.
	if err := os.WriteFile(lib, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.openRoutines()
	s.rtAdd()
	if b, _ := os.ReadFile(lib); string(b) != "mine\n" {
		t.Fatal("the file was overwritten without asking")
	}
	a := s.gfx.ask
	if a == nil || len(a.buttons) != 2 || !strings.Contains(a.label, "lib/joystick.asm") {
		t.Fatalf("no question naming the file: %+v", a)
	}
	a.buttons[0].act()
	if b, _ := os.ReadFile(lib); string(b) == "mine\n" {
		t.Fatal("Overwrite did not write")
	}
}

func TestRoutinesDisabledReasonsAndZeroPage(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.openRoutines()
	h.frame()
	if why := s.rtWhy(true); why == "" {
		t.Fatal("Add as File without a project gave no reason")
	}
	s.rw.zp.SetText("$ff")
	if why := s.rtWhy(false); !strings.Contains(why, "$02") && !strings.Contains(why, "strony zerowej") {
		t.Fatalf("bad zero page gave %q", why)
	}
	if _, ok := s.rtZP(s.rw.shown[0]); ok {
		t.Fatal("a base that does not fit was accepted")
	}
	h.frame() // draws with the buttons off
}

func TestRoutinesBothLocalesAndNarrow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"routines_title", "routines_insert", "routines_add", "routines_hint", "routines_exists", "routines_zp_use", "cmd_help_routines"} {
			if tr.T(k) == k {
				t.Errorf("%s: no text for %s", lang, k)
			}
		}
	}
	h, _ := rtHarness(t, "")
	h.size.X = 560
	h.s.openRoutines()
	for _, v := range []int{rtViewHelp, rtViewCode, rtViewTest} {
		h.s.rw.view = v
		h.frame()
		h.frame()
	}
	if !h.s.rw.open || len(h.s.rw.lines) == 0 {
		t.Fatal("the narrow layout drew no preview")
	}
}

// The help view sets paragraphs and entry points apart (V60B-R2).
func TestRoutinesHelpHasSpacingAndEntryNames(t *testing.T) {
	h, _ := rtHarness(t, "")
	h.s.openRoutines()
	h.s.rw.view = rtViewHelp
	h.frame()
	h.frame()
	var gaps, heads, fns, inds int
	for _, b := range h.s.rw.lines {
		switch {
		case b.gap:
			gaps++
		case b.head:
			heads++
		case b.fn:
			fns++
		case b.ind:
			inds++
		}
	}
	if gaps < 3 || heads < 3 || fns == 0 || inds < 3 {
		t.Errorf("gaps %d heads %d fns %d inds %d", gaps, heads, fns, inds)
	}
}
