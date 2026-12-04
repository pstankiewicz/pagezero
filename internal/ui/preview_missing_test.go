package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/preview"
	"pagezero/internal/toolchain"
)

func TestMissingToolTexts(t *testing.T) {
	cases := []struct {
		name, tool     string
		part           toolchain.Part
		hint           string
		wantEN, wantPL string
	}{
		{"program", "cc65", toolchain.PartTool, "cc65 not found",
			"cc65 is not set up: give its path in the settings or put it in PATH",
			"Brak cc65: podaj ścieżkę w ustawieniach lub dodaj do PATH"},
		{"binutils", "cc65", toolchain.PartBinutils, "ca65 and ld65 not found",
			"ca65 and ld65 are not set up (cc65 needs them): give their paths in the settings or put them in PATH",
			"Brak ca65 i ld65 (cc65 ich potrzebuje): podaj ich ścieżki w ustawieniach lub dodaj do PATH"},
		{"home", "cc65", toolchain.PartHome, "cc65 data directory not found",
			"The cc65 data folder was not found: set tools.cc65_home in the settings or CC65_HOME",
			"Nie znaleziono folderu danych cc65: ustaw tools.cc65_home w ustawieniach lub CC65_HOME"},
		{"hint", "prog8c", "", "Prog8 needs Java\nsecond line",
			"prog8c cannot run: Prog8 needs Java",
			"prog8c nie może działać: Prog8 needs Java"},
		{"no hint", "prog8c", "", "",
			"prog8c is not set up: give its path in the settings or put it in PATH",
			"Brak prog8c: podaj ścieżkę w ustawieniach lub dodaj do PATH"},
	}
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, c := range cases {
			want := c.wantEN
			if lang == "pl" {
				want = c.wantPL
			}
			if got := s.missingToolText(c.tool, c.part, c.hint); got != want {
				t.Errorf("%s/%s: %q, want %q", lang, c.name, got, want)
			}
		}
	}
}

// The status line of the panel shows the text of the missing piece, not the
// "give its path" one, when cc65 is found but its folder is not.
func TestPreviewStatusMissingPieces(t *testing.T) {
	h := previewCHarness(t)
	h.s.disp.Do(ide.CmdTogglePreview)
	h.frame()
	p := &h.s.prev
	p.waiting, p.stale, p.have = false, false, true
	p.out = preview.Outcome{Provider: "c", Entry: "main.c", Err: &preview.MissingTool{
		Tool: "cc65", Part: toolchain.PartHome, Hint: "cc65 data directory not found"}}
	want := "The cc65 data folder was not found: set tools.cc65_home in the settings or CC65_HOME"
	if got, _ := h.s.previewStatus(); got != want {
		t.Errorf("status %q, want %q", got, want)
	}
}

// Build and check on save word the same cases, through the error they get.
func TestCompilerErrText(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		for _, part := range []toolchain.Part{toolchain.PartTool, toolchain.PartBinutils, toolchain.PartHome} {
			cp := &toolchain.CompilerProblem{Kind: toolchain.CC65, Part: part, Msg: "english text"}
			err := fmt.Errorf("wrap: %w", cp)
			want := s.missingToolText("cc65", part, "english text")
			if got := s.compilerErrText(err); got != want || strings.Contains(got, "english text") {
				t.Errorf("%s/%s: %q, want %q", lang, part, got, want)
			}
			if got := s.compilerErrLine(err); got != want {
				t.Errorf("%s/%s line: %q", lang, part, got)
			}
		}
		other := errors.New("boom\nmore")
		if got := s.compilerErrText(other); got != "boom\nmore" {
			t.Errorf("other: %q", got)
		}
		if got := s.compilerErrLine(other); got != "boom" {
			t.Errorf("other line: %q", got)
		}
	}
}
