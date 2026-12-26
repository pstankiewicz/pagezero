package ui

import (
	"strings"
	"testing"

	pzbuild "pagezero/internal/build"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

func TestBuildStatusShowsPackingAndUpToDate(t *testing.T) {
	for _, c := range []struct {
		tag  string
		r    pzbuild.Result
		want []string
	}{
		{"en", pzbuild.Result{Language: project.LangASM, Size: 620, LoadAddress: 0x801, PackTool: "exomizer", PackedFrom: 1000, PackedTo: 620},
			[]string{"packed 1000 to 620 bytes (62%)", "$0801"}},
		{"pl", pzbuild.Result{Language: project.LangASM, Size: 620, LoadAddress: 0x801, PackTool: "exomizer", PackedFrom: 1000, PackedTo: 620},
			[]string{"spakowano 1000 do 620 B (62%)"}},
		{"en", pzbuild.Result{Language: project.LangASM, Size: 99, Skipped: true}, []string{"up to date", "99 bytes"}},
		{"pl", pzbuild.Result{Language: project.LangASM, Size: 99, Skipped: true}, []string{"aktualny", "99 B"}},
		{"en", pzbuild.Result{Language: project.LangASM, Size: 99, Skipped: true, PackedFrom: 200, PackedTo: 99}, []string{"up to date", "packed 200 to 99"}},
	} {
		tr, err := i18n.New(c.tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		r := c.r
		got := s.describe(ide.Status{Kind: ide.KindBuilt, Target: "main", Result: &r})
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q does not contain %q", c.tag, got, w)
			}
		}
	}
	if packPercent(0, 5) != 0 || packPercent(3, 4) != 133 {
		t.Error("packPercent")
	}
}

// A negative estimate is shown as "over by N", never as "about -N free"
// (audit 72, R72-R4).
func TestBuildStatusBasicOverIsNotNegative(t *testing.T) {
	for _, c := range []struct{ tag, want string }{{"en", "over BASIC memory by about 500 bytes"}, {"pl", "przekroczenie pamięci BASIC-a o około 500 B"}} {
		tr, err := i18n.New(c.tag)
		if err != nil {
			t.Fatal(err)
		}
		s := &state{tr: tr}
		r := pzbuild.Result{Language: project.LangBASIC, Size: 99, BasicMemory: &pzbuild.BasicMemory{Free: -500}}
		for _, w := range []int{0, 2} {
			got := s.describe(ide.Status{Kind: ide.KindBuilt, Target: "main", Result: &r, Warnings: w})
			if !strings.Contains(got, c.want) || strings.Contains(got, "-500") {
				t.Errorf("%s: %q", c.tag, got)
			}
		}
	}
}
