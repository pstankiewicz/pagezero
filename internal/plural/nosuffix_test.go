package plural

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// No user-visible text may write "(s)" or "(es)": use real plurals
// (ux-principles 2.2). The test reads every non-test Go file of internal/.
func TestNoParenPluralInStrings(t *testing.T) {
	fset := token.NewFileSet()
	files := 0
	err := filepath.WalkDir("..", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		files++
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			for _, suf := range []string{"(s)", "(es)"} {
				for i := 0; ; {
					j := strings.Index(s[i:], suf)
					if j < 0 {
						break
					}
					j += i
					i = j + len(suf)
					if j > 0 && unicode.IsLetter(rune(s[j-1])) {
						t.Errorf("%s: string has %q: %q", fset.Position(lit.Pos()), suf, s)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("only %d files read", files)
	}
}
