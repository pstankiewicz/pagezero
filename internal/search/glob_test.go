package search

import (
	"strings"
	"testing"
	"time"
)

func foldsCase() bool {
	g, _ := ParseGlobs("a")
	return g.fold
}

func TestGlobMatch(t *testing.T) {
	tests := []struct {
		spec string
		path string
		want bool
	}{
		{"*.asm", "main.asm", true},
		{"*.asm", "src/lib/main.asm", true}, // no slash: any depth
		{"*.asm", "main.asmx", false},
		{"*.asm, *.inc", "x/y.inc", true},
		{"*.asm; *.inc", "x/y.inc", true},
		{"src/*.asm", "src/a.asm", true},
		{"src/*.asm", "src/lib/a.asm", false}, // * stops at a slash
		{"src/**/*.asm", "src/a.asm", true},
		{"src/**/*.asm", "src/lib/deep/a.asm", true},
		{"src/**/*.asm", "other/a.asm", false},
		{"src/**", "src/a/b.txt", true},
		{"**/old/*", "a/b/old/x", true},
		{"**/old/*", "old/x", true},
		{"**/old/*", "a/bold/x", false},
		{"**/x", "ax", false},
		{"**/x", "x", true},
		{"a?c.txt", "abc.txt", true},
		{"a?c.txt", "a/c.txt", false},
		{`src\*.asm`, "src/a.asm", true}, // Windows separators
		{"*.asm, !build/**", "build/a.asm", false},
		{"*.asm, !build/**", "src/a.asm", true},
		{"!*.bak", "a.txt", true},
		{"!*.bak", "dir/a.bak", false},
		{"!old", "a/old", false},
		{"*.ASM", "main.asm", foldsCase()},
		{"żółć*", "ŻÓŁĆ.txt", foldsCase()},
		{"", "anything", true},
	}
	for _, tc := range tests {
		g, err := ParseGlobs(tc.spec)
		if err != nil {
			t.Fatalf("%q: %v", tc.spec, err)
		}
		if got := g.MatchFile(tc.path); got != tc.want {
			t.Errorf("%q on %q: got %v, want %v", tc.spec, tc.path, got, tc.want)
		}
	}
}

func TestGlobSkipDir(t *testing.T) {
	g, _ := ParseGlobs("!build/**, !**/old, !tmp/")
	for dir, want := range map[string]bool{"build": true, "src/old": true, "old": true, "tmp": true, "src": false, "build2": false} {
		if got := g.SkipDir(dir); got != want {
			t.Errorf("SkipDir(%q) = %v, want %v", dir, got, want)
		}
	}
	if (*Globs)(nil).SkipDir("x") {
		t.Error("a nil filter skips a folder")
	}
}

func TestGlobLimitsAndLinear(t *testing.T) {
	if _, err := ParseGlobs(strings.Repeat("a,", MaxGlobSpec)); err != ErrBadGlob {
		t.Errorf("a long filter: %v", err)
	}
	if _, err := ParseGlobs(strings.Repeat("a,", maxGlobs+1)); err != ErrBadGlob {
		t.Errorf("many patterns: %v", err)
	}
	// Patterns that make a backtracking matcher explode.
	g, _ := ParseGlobs("*a*a*a*a*a*a*a*a*a*a*b, **/**/**/**/x")
	start := time.Now()
	if g.MatchFile(strings.Repeat("a", 3000)) {
		t.Error("matched")
	}
	if g.MatchFile(strings.Repeat("d/", 1000) + "y") {
		t.Error("matched")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
}

func TestFindInFilesWithGlobs(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a.asm": "x\n", "b.inc": "x\n", "c.txt": "x\n",
		"build/d.asm": "x\n", "src/e.asm": "x\n", "src/old/f.asm": "x\n",
	})
	run := func(spec string) string {
		g, err := ParseGlobs(spec)
		if err != nil {
			t.Fatal(err)
		}
		files, _ := runSearch(t, compile(t, "x", Options{}), FilesOptions{Root: root, Globs: g})
		return rels(files)
	}
	if got := run("*.asm, *.inc"); got != "a.asm b.inc build/d.asm src/e.asm src/old/f.asm" {
		t.Errorf("includes: %q", got)
	}
	if got := run("*.asm, !build/**, !**/old"); got != "a.asm src/e.asm" {
		t.Errorf("excludes: %q", got)
	}
	if got := run(`!src\**`); got != "a.asm b.inc build/d.asm c.txt" {
		t.Errorf("windows separators: %q", got)
	}
}
