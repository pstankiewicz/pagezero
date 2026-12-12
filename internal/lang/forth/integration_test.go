package forth_test

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/editor/fold"
	"pagezero/internal/helpref"
	"pagezero/internal/lang"
	"pagezero/internal/project"
	"pagezero/internal/symidx"
)

type lines []string

func (l lines) Lines() int { return len(l) }
func (l lines) Line(i int, dst []byte) []byte {
	return append(dst[:0], l[i]...)
}

func TestFoldDefinitions(t *testing.T) {
	src := lines{
		`\ header`,
		`: a ( x ) 1`,
		`  2 + ;`,
		`: b 1 ; : c 2 ;`,
		`code d`,
		`  rts,`,
		`end-code`,
		`: e`,
		`  \ ;`,
		`  3 ;`,
	}
	got := fold.Regions(src, fold.RulesFor("forth"))
	want := map[fold.Region]bool{{Start: 4, End: 5}: true, {Start: 7, End: 8}: true} // the closing line stays visible
	if len(got) != len(want) {
		t.Fatalf("regions %v", got)
	}
	for _, r := range got {
		if !want[r] {
			t.Errorf("unexpected region %v in %v", r, got)
		}
	}
}

func TestLanguageAndSymbols(t *testing.T) {
	for _, n := range []string{"a.fs", "a.FTH", "a.4th"} {
		if lang.ForPath(n).ID != "forth" {
			t.Errorf("%s", n)
		}
	}
	in := symidx.Scan("x.fs", []byte("include lib\n: sq dup * ;\nvariable cnt\n"))
	if in == nil || len(in.Syms) != 2 || in.Syms[0].Name != "sq" || in.Syms[0].Kind != symidx.KindFunc || in.Syms[1].Kind != symidx.KindVar || len(in.Includes) != 1 {
		t.Errorf("%+v", in)
	}
}

func TestHelpPages(t *testing.T) {
	for _, w := range []string{"dup", ":", "if", "lda,#", "include", "\\", "(", "hex", "."} {
		for _, l := range []string{"en", "pl"} {
			d, ok := helpref.ForthWord(l, w)
			if !ok || d.Markdown == "" {
				t.Errorf("%s/%s: no page", w, l)
			}
		}
	}
	for _, k := range helpref.Keys("forth") {
		for _, l := range []string{"en", "pl"} {
			d, ok := helpref.ForthWord(l, k)
			if !ok || d.Example == "" {
				t.Errorf("%s/%s: page or example missing", k, l)
			}
		}
	}
}

func TestProjectValidation(t *testing.T) {
	dir := t.TempDir()
	write := func(toml string) (*project.Project, error) {
		if err := os.WriteFile(filepath.Join(dir, "pagezero.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
		return project.Load(dir)
	}
	if _, err := write("name=\"a\"\n[[targets]]\nlanguage=\"forth\"\nsources=[\"m.fs\"]\nstart=\"go\"\n"); err != nil {
		t.Errorf("valid: %v", err)
	}
	if _, err := write("name=\"a\"\n[[targets]]\nlanguage=\"forth\"\nsources=[\"m.fs\"]\nstart=\"go now\"\n"); err == nil {
		t.Error("start with a blank accepted")
	}
	if _, err := write("name=\"a\"\nmachine=\"vic20\"\n[[targets]]\nlanguage=\"forth\"\nsources=[\"m.fs\"]\n"); err == nil {
		t.Error("forth on a VIC-20 accepted")
	}
	if _, err := write("name=\"a\"\n[[targets]]\nlanguage=\"asm\"\nsources=[\"m.asm\"]\nstart=\"go\"\n"); err == nil {
		t.Error("start on an asm target accepted")
	}
}
