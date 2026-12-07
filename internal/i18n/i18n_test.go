package i18n

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestNewFallsBackToEnglish(t *testing.T) {
	for _, tag := range []string{"", "xx", "not a tag", "de-DE"} {
		l, err := New(tag)
		if err != nil {
			t.Fatal(err)
		}
		if got := l.Language(); got != Base {
			t.Errorf("New(%q).Language() = %v, want %v", tag, got, Base)
		}
	}
}

func TestPolish(t *testing.T) {
	for _, tag := range []string{"pl", "pl-PL"} {
		l, err := New(tag)
		if err != nil {
			t.Fatal(err)
		}
		if got := l.TF("status_position", map[string]any{"Line": 3, "Col": 7}); got != "Wiersz 3, kol. 7" {
			t.Errorf("New(%q).TF(status_position) = %q", tag, got)
		}
	}
}

func TestMissingIDGivesID(t *testing.T) {
	l, err := New("en")
	if err != nil {
		t.Fatal(err)
	}
	if got := l.T("no_such_message"); got != "no_such_message" {
		t.Errorf("T(no_such_message) = %q", got)
	}
}

func TestPosixLocaleTag(t *testing.T) {
	cases := map[string]string{
		"":            "",
		"C":           "",
		"POSIX":       "",
		"C.UTF-8":     "",
		"pl_PL.UTF-8": "pl-PL",
		"pl_PL@euro":  "pl-PL",
		"en":          "en",
	}
	for in, want := range cases {
		if got := posixLocaleTag(in); got != want {
			t.Errorf("posixLocaleTag(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestLocalesComplete checks that every language has exactly the message
// IDs of the base language: none missing, none left over.
func TestLocalesComplete(t *testing.T) {
	base, err := messageIDs("en")
	if err != nil {
		t.Fatal(err)
	}
	files, err := fs.Glob(locales, "locales/*.toml")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		lang := strings.TrimSuffix(filepath.Base(f), ".toml")
		ids, err := messageIDs(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range diff(base, ids) {
			t.Errorf("%s: missing message %q", f, id)
		}
		for _, id := range diff(ids, base) {
			t.Errorf("%s: message %q is not in en.toml", f, id)
		}
	}
}

// TestMessagesUsed checks that the Go code uses every message ID of the
// base language and uses no ID that does not exist. A use is a call of a
// method named T or TF with a string literal as its first argument.
func TestMessagesUsed(t *testing.T) {
	base, err := messageIDs("en")
	if err != nil {
		t.Fatal(err)
	}
	used, err := usedIDs(moduleRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range diff(base, used) {
		if strings.HasPrefix(id, "basic_kw_") || strings.HasPrefix(id, "basic_v2_") || strings.HasPrefix(id, "basic_ctl_") || strings.HasPrefix(id, "bas_port_h_") || strings.HasPrefix(id, "opcode_title_") ||
			strings.HasPrefix(id, "guide_") && id != "guide_never" && id != "guide_reset" {
			continue // looked up by the keyword (langedit; the guide hints in internal/ui); their tests check each word
		}
		t.Errorf("message %q is never used", id)
	}
	for _, id := range diff(used, base) {
		t.Errorf("message %q is used but missing from en.toml", id)
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func usedIDs(root string) (map[string]bool, error) {
	used := map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if p != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "dist") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "T" || len(call.Args) != 1) && (sel.Sel.Name != "TF" || len(call.Args) != 2) {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if id, err := strconv.Unquote(lit.Value); err == nil {
				used[id] = true
			}
			return true
		})
		return nil
	})
	return used, err
}

// diff returns the sorted keys of a that are not in b.
func diff(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
