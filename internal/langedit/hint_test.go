package langedit

import (
	"strings"
	"testing"
)

func hintOf(t *testing.T, lang, src string, line int) string {
	t.Helper()
	h, ok := For(lang, Env{Suffix: map[string]string{"basic": ".bas", "sbasic": ".sbas"}[lang]}).(Hinter)
	if !ok {
		t.Fatalf("%s has no hints", lang)
	}
	return h.Hint(buf(src), line)
}

func TestBasicHintShowsShortNames(t *testing.T) {
	got := hintOf(t, "basic", "10 hero=lives+1:a$=name$\n", 0)
	for _, w := range []string{"hero → HE", "lives → LI", "name$ → NA$"} {
		if !strings.Contains(got, w) {
			t.Errorf("hint %q lacks %q", got, w)
		}
	}
	if strings.Contains(got, "a$") {
		t.Errorf("a short name has a hint: %q", got)
	}
	if hintOf(t, "basic", "10 print \"hero\":rem hero\n", 0) != "" {
		t.Error("a word in a string or a comment got a hint")
	}
}

func TestBasicHintNamesPokedColours(t *testing.T) {
	if got := hintOf(t, "basic", "10 poke 53280,5\n", 0); !strings.Contains(got, "green") {
		t.Errorf("border hint %q", got)
	}
	if got := hintOf(t, "basic", "10 poke 53281, 0 : poke 646,1\n", 0); !strings.Contains(got, "black") || !strings.Contains(got, "white") {
		t.Errorf("background and text hint %q", got)
	}
	if got := hintOf(t, "basic", "10 poke 1024,1\n", 0); got != "" {
		t.Errorf("a plain poke has the hint %q", got)
	}
}

func TestStructuredBasicHintShowsMappedNames(t *testing.T) {
	src := "score = 1\nlives = score + 1\nprint lives\n"
	got := hintOf(t, "sbasic", src, 1)
	if !strings.Contains(strings.ToLower(got), "score → sc") || !strings.Contains(strings.ToLower(got), "lives → li") {
		t.Errorf("hint %q", got)
	}
	if hintOf(t, "sbasic", src, 99) != "" {
		t.Error("a line past the end has a hint")
	}
}

func TestBasicHintShowsKeywordInName(t *testing.T) {
	got := hintOf(t, "basic", "10 score=1\n", 0)
	if !strings.Contains(got, "score is tokenized as SC OR E") {
		t.Errorf("hint %q", got)
	}
	if got := hintOf(t, "basic", "10 total=1\n", 0); !strings.Contains(got, "TO") {
		t.Errorf("total: %q", got)
	}
}

func TestBasicLineVars(t *testing.T) {
	p, ok := For("basic", Env{Suffix: ".bas"}).(VarLister)
	if !ok {
		t.Fatal("basic does not list variables")
	}
	got := p.LineVars(buf("10 hero=lives+1:a$=name$:x%=a(3):hero=2\n20 print \"zz\":rem qq\n"), 0)
	want := []string{"HE", "LI", "A$", "NA$", "X%"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("vars %v, want %v", got, want)
	}
	if got := p.LineVars(buf("10 hero=1\n20 print \"zz\":rem qq\n"), 1); len(got) != 0 {
		t.Errorf("string and comment: %v", got)
	}
	if _, ok := For("sbasic", Env{Suffix: ".sbas"}).(VarLister); ok {
		if got := For("sbasic", Env{Suffix: ".sbas"}).(VarLister).LineVars(buf("x=1\n"), 0); len(got) != 0 {
			t.Errorf("structured BASIC: %v", got)
		}
	}
}
