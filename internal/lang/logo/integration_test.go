package logo_test

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/editor/fold"
	"pagezero/internal/helpref"
	"pagezero/internal/lang"
	"pagezero/internal/lang/logo"
	"pagezero/internal/project"
	"pagezero/internal/symidx"
)

type lines []string

func (l lines) Lines() int { return len(l) }
func (l lines) Line(i int, dst []byte) []byte {
	return append(dst[:0], l[i]...)
}

func TestFoldProcedures(t *testing.T) {
	src := lines{"; header", "TO A", "  FD 1", "END", "TO B :X ; c", "  FD :X", "  RT 1", "END", "TO C END"}
	got := fold.Regions(src, fold.RulesFor("logo"))
	want := map[fold.Region]bool{{Start: 1, End: 2}: true, {Start: 4, End: 6}: true}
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
	for _, n := range []string{"a.lgo", "a.LOGO"} {
		if lang.ForPath(n).ID != "logo" {
			t.Errorf("%s", n)
		}
	}
	in := symidx.Scan("x.lgo", []byte("TO SQ :S\nFD :S\nEND\nMAKE \"N 5\n"))
	if in == nil || len(in.Syms) != 2 || in.Syms[0].Name != "SQ" || in.Syms[0].Kind != symidx.KindFunc || in.Syms[1].Kind != symidx.KindVar {
		t.Errorf("%+v", in)
	}
}

func TestEveryPrimitiveHasAPage(t *testing.T) {
	for _, w := range logo.All() {
		for _, l := range []string{"en", "pl"} {
			for _, n := range []string{w.Name, w.Alias} {
				if n == "" {
					continue
				}
				d, ok := helpref.LogoWord(l, n)
				if !ok || d.Markdown == "" {
					t.Errorf("%s/%s: no page", n, l)
				}
			}
		}
	}
	for _, k := range helpref.Keys("logo") {
		for _, l := range []string{"en", "pl"} {
			if d, ok := helpref.LogoWord(l, k); !ok || d.Example == "" {
				t.Errorf("%s/%s: page or example missing", k, l)
			}
		}
	}
	for _, w := range []string{"to", "end"} {
		if _, ok := helpref.LogoWord("pl", w); !ok {
			t.Errorf("%s", w)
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
	if _, err := write("name=\"a\"\n[[targets]]\nlanguage=\"logo\"\nsources=[\"m.lgo\"]\nstart=\"spiral\"\n"); err != nil {
		t.Errorf("valid: %v", err)
	}
	if _, err := write("name=\"a\"\n[[targets]]\nlanguage=\"logo\"\nsources=[\"m.lgo\"]\nstart=\"two words\"\n"); err == nil {
		t.Error("start with a blank accepted")
	}
	if _, err := write("name=\"a\"\nmachine=\"vic20\"\n[[targets]]\nlanguage=\"logo\"\nsources=[\"m.lgo\"]\n"); err == nil {
		t.Error("logo on a VIC-20 accepted")
	}
	if _, err := write("name=\"a\"\n[[targets]]\nlanguage=\"logo\"\nsources=[\"m.lgo\"]\noutput=\"build/a.prg\"\n"); err == nil {
		t.Error("logo with a .prg output accepted")
	}
}
