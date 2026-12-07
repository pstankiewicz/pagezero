package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/problems"
)

func TestProblemToolGroups(t *testing.T) {
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr}
	for key, want := range map[string]string{
		"bas_array_no_dim": "BASIC assistant: arrays",
		"bas_fall_into":    "BASIC assistant: program flow",
		"bas_byte":         "BASIC assistant: values",
		"bas_rt_subscript": "run",
		"bas_line_dup":     "basic", // a lint finding of the build keeps its tool
	} {
		if got := s.problemTool(problems.Problem{Key: key, Tool: "basic"}); got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	row := rowText(problems.Problem{File: "a.bas", Line: 2, Key: "bas_redim", Tool: "assist", Message: "m"}, nil, s.problemTool)
	if row != "a.bas:2  m  [BASIC assistant: arrays]" {
		t.Fatalf("row %q", row)
	}
}

func TestChoosingAProblemExplainsIt(t *testing.T) {
	h := assistHarness(t, "10 print\n20 poke 53280,300\n")
	h.waitFor("the problem", func() bool {
		for i := range h.s.probs.Len() {
			if h.s.probs.At(i).Key == "bas_byte" {
				return true
			}
		}
		return false
	})
	h.s.help.visible = false
	for i := range h.s.probs.Len() {
		if h.s.probs.At(i).Key == "bas_byte" {
			h.s.panel.activated = i
		}
	}
	h.frame()
	if !h.s.help.visible {
		t.Fatal("choosing the problem showed no explanation")
	}
	md := h.s.help.md
	for _, want := range []string{"**Why:**", "Use 44 (the low byte)", "**Memory at $D020"} {
		if !strings.Contains(md, want) {
			t.Errorf("help lacks %q:\n%s", want, md)
		}
	}
}
