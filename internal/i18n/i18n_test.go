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
	for _, f := range localeFiles {
		ids, err := messageIDs(f.name)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range diff(base, ids) {
			t.Errorf("%s.toml: missing message %q", f.name, id)
		}
		for _, id := range diff(ids, base) {
			t.Errorf("%s.toml: message %q is not in en.toml", f.name, id)
		}
	}
}

// TestLocaleFilesListed checks that localeFiles names every file in
// locales/ and holds its content.
func TestLocaleFilesListed(t *testing.T) {
	entries, err := os.ReadDir("locales")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]string{}
	for _, f := range localeFiles {
		listed[f.name] = f.text()
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".toml") // the .toml.z files are checked by zdata
		if !ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join("locales", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		got, ok := listed[name]
		if !ok {
			t.Errorf("locales/%s is not in localeFiles", e.Name())
		} else if got != string(data) {
			t.Errorf("localeFiles[%s] is not the content of locales/%s", name, e.Name())
		}
		delete(listed, name)
	}
	for name := range listed {
		t.Errorf("localeFiles names %s, which has no file in locales/", name)
	}
}

// messageIDs returns the message IDs of one embedded locale file, e.g. "en".
func messageIDs(lang string) (map[string]bool, error) {
	for i, f := range localeFiles {
		if f.name != lang {
			continue
		}
		m, err := readLocale(i)
		if err != nil {
			return nil, err
		}
		ids := make(map[string]bool, len(m))
		for k := range m {
			ids[k] = true
		}
		return ids, nil
	}
	return nil, os.ErrNotExist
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
		if strings.HasPrefix(id, "basic_kw_") || strings.HasPrefix(id, "basic_v2_") || strings.HasPrefix(id, "basic_ctl_") || strings.HasPrefix(id, "bas_port_h_") || strings.HasPrefix(id, "opcode_title_") || strings.HasPrefix(id, "xt_purpose_") || strings.HasPrefix(id, "xt_note_") || strings.HasPrefix(id, "xt_where_") || strings.HasPrefix(id, "xt_name_") || strings.HasPrefix(id, "theme_") || strings.HasPrefix(id, "snip_b_") ||
			strings.HasPrefix(id, "guide_") && id != "guide_never" && id != "guide_reset" {
			continue // looked up by the keyword (langedit; the guide hints in internal/ui; the Tools window by tool ID; the theme names by theme); their tests check each word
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
			if p != root {
				// Another module or checkout nested in the tree (a git worktree
				// of a parallel session) is not this code.
				if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
					return filepath.SkipDir
				}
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
			if id, ok := call.Fun.(*ast.Ident); ok && (id.Name == "msg" || id.Name == "count") && strings.HasSuffix(filepath.ToSlash(p), "internal/foreignproj/"+filepath.Base(p)) {
				// The import report (internal/foreignproj) names its message
				// in the first argument of msg and count.
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if key, err := strconv.Unquote(lit.Value); err == nil {
						used[key] = true
					}
				}
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if ok && (sel.Sel.Name == "plural" && len(call.Args) == 2 || sel.Sel.Name == "pluralWith" && len(call.Args) == 3) {
				// plural("base", n) and pluralWith("base", n, data) use base_one, base_few and base_many.
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if base, err := strconv.Unquote(lit.Value); err == nil {
						for _, suf := range []string{"_one", "_few", "_many"} {
							used[base+suf] = true
						}
					}
				}
				return true
			}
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

// TestCommandTitlesUseOneEllipsis checks that no command title ends in three
// dots: the real ellipsis is the one style.
func TestCommandTitlesUseOneEllipsis(t *testing.T) {
	for _, f := range localeFiles {
		b, err := os.ReadFile(filepath.Join("locales", f.name+".toml"))
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "cmd_") && strings.HasSuffix(strings.TrimSpace(l), `..."`) {
				t.Errorf("%s.toml:%d: title ends in three dots, use the ellipsis: %s", f.name, i+1, l)
			}
		}
	}
}

// TestNoAsciiEllipsis checks that a message ends or starts with the single
// character "…", not three dots. Three dots inside a message stay where they
// are syntax (BASIC keywords, "mem[...]").
func TestNoAsciiEllipsis(t *testing.T) {
	for i, f := range localeFiles {
		m, err := readLocale(i)
		if err != nil {
			t.Fatal(err)
		}
		for id, s := range m {
			if strings.HasPrefix(id, "basic_kw_") {
				continue // BASIC syntax
			}
			if strings.HasSuffix(s, "...") || strings.HasPrefix(s, "...") {
				t.Errorf("%s: message %q uses three dots: %q", f.name, id, s)
			}
		}
	}
}

// TestEnglishSaysCursorNotCaret keeps the UI wording to "cursor": no value
// in en.toml may say "caret". Key names are not user-visible and may keep it.
func TestEnglishSaysCursorNotCaret(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("locales", "en.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for i, l := range strings.Split(string(b), "\n") {
		_, v, ok := strings.Cut(l, "=")
		if ok && strings.Contains(strings.ToLower(v), "caret") {
			t.Errorf("en.toml:%d: user-visible \"caret\", say \"cursor\": %s", i+1, l)
		}
	}
}
