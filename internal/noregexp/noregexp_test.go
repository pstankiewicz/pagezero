// Package noregexp holds one test: the program code uses no regular
// expressions. It replaces test_regex_speed.py of the c64_asm plugin of C64
// Studio for Untitled 3000 (MIT License, Copyright (c) 2026 Marcin Staniszczak
// and contributors), which tried every pattern of the plugin on pathological
// text. PageZero reads text with hand-written linear scanners instead, and
// each of them has its own pathological-input test (for example
// TestDetectPathologicalIsFast, TestParsersPathologicalAreFast,
// TestPathologicalInputsAreFast, TestLinear).
package noregexp

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// allowed lists the packages that may import regexp: find and replace takes
// patterns from the user, and the spec names Go's regexp (RE2, linear) as its
// safe engine. Nothing else in the program may use it.
var allowed = map[string]bool{
	filepath.Join("internal", "search"): true,
}

func TestNoRegexpInTheProgram(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			if rel, err := filepath.Rel(root, filepath.Dir(path)); err == nil && allowed[rel] {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range f.Imports {
				if imp.Path.Value == `"regexp"` || imp.Path.Value == `"regexp/syntax"` {
					t.Errorf("%s imports %s: use a hand-written scanner", path, imp.Path.Value)
				}
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}
