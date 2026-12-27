package prginfo

import "testing"

func TestUpperOutsideCodes(t *testing.T) {
	for in, want := range map[string]string{
		`10 print "{clr}hello";a$`: `10 PRINT "{clr}HELLO";A$`,
		"20 {unclosed x\n30 b=1":   "20 {UNCLOSED X\n30 B=1",
		"":                         "",
		"{a}b{c}":                  "{a}B{c}",
	} {
		if got := UpperOutsideCodes(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestExportText(t *testing.T) {
	l := Listing{Dialect: "v2", Text: "10 print \"a\"\n"}
	if got := ExportText(l, ExportOptions{}); got != l.Text {
		t.Errorf("zero options changed the text: %q", got)
	}
	got := ExportText(l, ExportOptions{Upper: true, Vars: []ExportVar{{"score", "sc"}}})
	want := "10 PRINT \"A\"\n\nVariables:\nSCORE = SC\n"
	if got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if ExportName("game", 0, l) != "game" || ExportName("game", 2, Listing{Dialect: "tsb"}) != "game.tsb" {
		t.Error("ExportName")
	}
}
