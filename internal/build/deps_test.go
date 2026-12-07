package build

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCandidateNames(t *testing.T) {
	src := "!source \"a.asm\"\r\n.include \"b/c.inc\" ; \"in comment.txt\"\n#include \"x.h\"\n#include <stdio.h>\n" +
		"include dasm.asm\n%import textio\n  incbin data.bin,0\nlda #1\n!text \"a.asm\"\n" + `x "unterminated`
	got := candidateNames([]byte(src))
	want := []string{"a.asm", "b/c.inc", "in comment.txt", "x.h", "dasm.asm", "textio", "data.bin"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	// Control characters and long names are dropped.
	if n := candidateNames([]byte("\"a\x01b\" \"" + strings.Repeat("x", 300) + "\"")); len(n) != 0 {
		t.Fatalf("%q", n)
	}
}

func TestScanDepsStaysInsideTheProject(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := newIncrEnv(t, incrToml)
	// A name that leads out of the project, absolute or relative, is never followed.
	e.write("src/main.asm", "* = $0801\n!source \""+filepath.ToSlash(outside)+"\"\n!binary \"../../../../../../../../../../../../"+strings.TrimPrefix(filepath.ToSlash(outside), "/")+"\"\n rts\n")
	g := scanDeps(e.p, []string{filepath.Join(e.p.Root, "src", "main.asm")}, nil, nil)
	for _, f := range g.Files {
		if strings.Contains(f.Rel, "secret") {
			t.Fatalf("followed a name out of the project: %+v", g.Files)
		}
	}
	if len(g.Files) != 1 || g.Files[0].Rel != "src/main.asm" {
		t.Fatalf("files: %+v", g.Files)
	}
}

func TestScanDepsTerminatesOnCycles(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	e.write("inc/a.asm", "!source \"b.asm\"\n")
	e.write("inc/b.asm", "!source \"a.asm\"\n!source \"b.asm\"\n")
	g := scanDeps(e.p, []string{filepath.Join(e.p.Root, "inc", "a.asm")}, nil, nil)
	if len(g.Files) != 2 || g.Truncated {
		t.Fatalf("%+v", g)
	}
}

func TestScanDepsIncludeDirsAndBinaryFiles(t *testing.T) {
	e := newIncrEnv(t, incrToml)
	e.write("src/main.c", "#include \"lib.h\"\n#include \"gen.bin\"\n")
	e.write("headers/lib.h", "#include \"sub.h\"\n")
	e.write("headers/sub.h", "int x;\n")
	e.write("headers/gen.bin", "\x00\x01\x02 \"nothing.h\"")
	g := scanDeps(e.p, []string{filepath.Join(e.p.Root, "src", "main.c")}, []string{filepath.Join(e.p.Root, "headers")}, nil)
	var rels []string
	for _, f := range g.Files {
		rels = append(rels, f.Rel)
	}
	want := []string{"headers/gen.bin", "headers/lib.h", "headers/sub.h", "src/main.c"}
	if !reflect.DeepEqual(rels, want) {
		t.Fatalf("files %q, want %q", rels, want)
	}
	// A binary file is hashed but not read for names.
	for _, m := range g.Missing {
		if m == "nothing.h" {
			t.Fatal("a binary file was scanned for names")
		}
	}
}
