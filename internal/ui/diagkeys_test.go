package ui

import (
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/preview"
	"pagezero/internal/problems"
	"pagezero/internal/toolchain"
)

func TestKeyedDiagnosticsInPreviewAndOutsideFiles(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr}
	// A problem about a file outside the project keeps its key; the file is
	// put in front by a separate template.
	d := problems.Problem{Key: "sb_no_label", Arg: toolchain.PackArgs([]string{"x"}), Where: "/o/inc.sbas", Message: "/o/inc.sbas: there is no label x"}
	if got := s.problemMessage(d); got != "/o/inc.sbas: Nie ma etykiety x." {
		t.Fatalf("got %q", got)
	}
	// The first diagnostic of a listing is translated.
	l := &preview.Listing{}
	l.AddDiagKey("a.bas:2: line 10 again (first on line 1)", preview.DiagKey{Loc: "a.bas:2: ", Key: "bas_line_dup", Args: []string{"10", "1"}}, true)
	if got := s.firstDiagText(l); !strings.HasPrefix(got, "a.bas:2: Linia 10 jeszcze raz") {
		t.Fatalf("got %q", got)
	}
	l2 := &preview.Listing{}
	l2.AddDiag("zpasm says", true)
	if got := s.firstDiagText(l2); got != "zpasm says" {
		t.Fatalf("got %q", got)
	}
}
