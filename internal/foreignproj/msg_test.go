package foreignproj

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

func TestReportInPolish(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "main.asm"), "rts\n")
	proj := mkProject("Demo", `C:\dev\demo\demo.c64`, "main.asm", 1, []elem{
		{typ: etASM, name: "main", file: "main.asm", target: "demo.prg", targetType: 2, asm: asmC64Studio},
		{typ: etASM, name: "evil", file: `..\..\etc\passwd`},
	}, nil, nil)
	file := filepath.Join(src, "demo.c64")
	if err := os.WriteFile(file, proj, 0o644); err != nil {
		t.Fatal(err)
	}
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	dir, res, err := ImportIn(file, filepath.Join(t.TempDir(), "o"), tr)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "IMPORT.md"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"# Raport z importu", "## Ostrzeżenia", "ścieżka odrzucona", "assembler C64 Studio jest bliski ACME"} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"Import report", "Warnings", "path refused", "is close to"} {
		if strings.Contains(got, bad) {
			t.Errorf("report still has English %q:\n%s", bad, got)
		}
	}
	if w := res.FirstWarning(tr); w == "" || strings.Contains(w, "path refused") {
		t.Errorf("first warning %q", w)
	}
	// Without a translator the report stays English.
	if en := res.Report(); !strings.Contains(en, "# Import report") || !strings.Contains(en, "## Warnings") {
		t.Errorf("English report:\n%s", en)
	}
	// English warnings stay as they were.
	if !strings.Contains(strings.Join(res.Warnings, "|"), "path refused") {
		t.Errorf("warnings %v", res.Warnings)
	}
}

func TestReportPolishPlurals(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	for n, want := range map[int]string{1: "1 projekt", 2: "2 projekty", 5: "5 projektów", 12: "12 projektów", 22: "22 projekty"} {
		if got := count("import_projects", n, "project", "projects").Render(tr); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	en, _ := i18n.New("en")
	if got := count("import_projects", 1, "project", "projects").Render(en); got != "1 project" {
		t.Errorf("English one: %q", got)
	}
}

// Every message key the package uses is in both locales.
func TestImportKeysExist(t *testing.T) {
	en, err1 := i18n.New("en")
	pl, err2 := i18n.New("pl")
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	fset := token.NewFileSet()
	files, _ := filepath.Glob("*.go")
	seen := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			k, _ := strconv.Unquote(lit.Value)
			if strings.HasPrefix(k, "import_") && !strings.ContainsAny(k, " .") {
				seen++
				for _, l := range []*i18n.Localizer{en, pl} {
					if l.T(k) == k {
						t.Errorf("%s: key %s is missing in %s", f, k, l.Language())
					}
				}
			}
			return true
		})
	}
	if seen < 40 {
		t.Fatalf("only %d keys found", seen)
	}
}
