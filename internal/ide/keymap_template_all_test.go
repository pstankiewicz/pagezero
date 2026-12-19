package ide

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strconv"
	"strings"
	"testing"
)

// Every command id declared in this package is listed in the comment of the
// keymap.toml template, so the list cannot drift from the commands (audit 44,
// C proposal 2). The ids are read from the source: a new Cmd constant fails
// this test until the template names it.
func TestKeymapTemplateListsEveryCommand(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			ast.Inspect(f, func(x ast.Node) bool {
				vs, ok := x.(*ast.ValueSpec)
				if !ok {
					return true
				}
				for i, name := range vs.Names {
					if !strings.HasPrefix(name.Name, "Cmd") || i >= len(vs.Values) {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					id, _ := strconv.Unquote(lit.Value)
					n++
					if !hasWord(KeymapTemplate, id) {
						t.Errorf("command %s (%s) is not in the keymap template", name.Name, id)
					}
				}
				return true
			})
		}
	}
	if n < 300 {
		t.Fatalf("only %d command ids found", n)
	}
}

// hasWord reports whether id stands in s as a whole list entry, not as a part
// of a longer id.
func hasWord(s, id string) bool {
	for i := 0; ; {
		j := strings.Index(s[i:], id)
		if j < 0 {
			return false
		}
		a, b := i+j, i+j+len(id)
		before := a == 0 || strings.ContainsRune(" ,\n#", rune(s[a-1]))
		after := b == len(s) || strings.ContainsRune(", \n", rune(s[b]))
		if before && after {
			return true
		}
		i = b
	}
}
