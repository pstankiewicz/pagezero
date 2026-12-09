package pascal_test

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/helpref"
	"pagezero/internal/lang/pascal"
	"pagezero/internal/project"
)

func TestHelpPages(t *testing.T) {
	// every word of the table has a page in both languages, and the Polish
	// text differs from the English one
	for _, w := range pascal.All() {
		en, ok := helpref.PascalWord("en", w.Name)
		if !ok || en.Markdown == "" {
			t.Errorf("%s: no English page", w.Name)
			continue
		}
		pl, ok := helpref.PascalWord("pl", w.Name)
		if !ok || pl.Markdown == "" || pl.Markdown == en.Markdown {
			t.Errorf("%s: no Polish page", w.Name)
		}
	}
}

func TestAutoLanguagePascalDialect(t *testing.T) {
	dir := t.TempDir()
	toml := "name=\"a\"\n[[targets]]\ndialect=\"oxford\"\nsources=[\"m.pas\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "pagezero.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := project.Load(dir); err != nil {
		t.Errorf("auto language with a .pas main: %v", err)
	}
}

func TestProjectValidation(t *testing.T) {
	dir := t.TempDir()
	write := func(toml string) error {
		if err := os.WriteFile(filepath.Join(dir, "pagezero.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := project.Load(dir)
		return err
	}
	if err := write("name=\"a\"\n[[targets]]\nlanguage=\"pascal\"\ndialect=\"oxford\"\nsources=[\"m.pas\"]\n"); err != nil {
		t.Errorf("valid oxford: %v", err)
	}
	if err := write("name=\"a\"\n[[targets]]\nlanguage=\"pascal\"\ndialect=\"pascal64\"\nsources=[\"m.pas\"]\n"); err != nil {
		t.Errorf("valid pascal64: %v", err)
	}
	if err := write("name=\"a\"\n[[targets]]\nlanguage=\"pascal\"\ndialect=\"turbo\"\nsources=[\"m.pas\"]\n"); err == nil {
		t.Error("unknown dialect accepted")
	}
	if err := write("name=\"a\"\n[[targets]]\nlanguage=\"pascal\"\nsources=[\"m.pas\"]\noutput=\"build/a.prg\"\n"); err == nil {
		t.Error("a .prg output accepted")
	}
	if err := write("name=\"a\"\nmachine=\"vic20\"\n[[targets]]\nlanguage=\"pascal\"\nsources=[\"m.pas\"]\n"); err == nil {
		t.Error("pascal on a VIC-20 accepted")
	}
	if err := write("name=\"a\"\n[[targets]]\nlanguage=\"basic\"\ndialect=\"oxford\"\nsources=[\"m.bas\"]\n"); err == nil {
		t.Error("oxford dialect on a basic target accepted")
	}
}
