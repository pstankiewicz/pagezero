package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func symProject(t *testing.T, files map[string]string) (string, *SymbolIndex) {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	x := &SymbolIndex{}
	done := make(chan struct{})
	x.Start(root, nil, func() { close(done) })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the index did not finish")
	}
	return root, x
}

func TestSymbolIndexDefinitionsFollowIncludes(t *testing.T) {
	_, x := symProject(t, map[string]string{
		"main.asm":          "start\tjsr util\n\t.include \"lib/util.asm\"\n\t.include \"../outside.asm\"\n",
		"lib/util.asm":      "util\trts\nshared nop\n",
		"other/prog.asm":    "shared\tnop\nmain2 jsr shared\n",
		"other/lone.asm":    "util\trts\n",
		"src/game.c":        "#include \"game.h\"\nint run(int a) { return a; }\n",
		"src/game.h":        "int run(int a);\n#define SPEED 3\n",
		"readme.txt":        "util\n",
		"build/ignored.asm": "x\n",
	})
	hits := x.Definitions("main.asm", "asm", "util")
	if len(hits) != 1 || hits[0].File != "lib/util.asm" || hits[0].Line != 0 {
		t.Fatalf("util: %+v", hits)
	}
	// "shared" is in lib/util.asm (reachable) and in another program.
	hits = x.Definitions("main.asm", "asm", "shared")
	if len(hits) != 1 || hits[0].File != "lib/util.asm" {
		t.Fatalf("shared from main: %+v", hits)
	}
	hits = x.Definitions("other/prog.asm", "asm", "shared")
	if len(hits) != 1 || hits[0].File != "other/prog.asm" {
		t.Fatalf("shared from other: %+v", hits)
	}
	// A name that is defined only in an unrelated file is still found.
	hits = x.Definitions("main.asm", "asm", "main2")
	if len(hits) != 1 || hits[0].File != "other/prog.asm" {
		t.Fatalf("main2: %+v", hits)
	}
	// The C definition wins over the prototype of the header.
	hits = x.Definitions("src/game.c", "c", "run")
	if len(hits) != 1 || hits[0].File != "src/game.c" {
		t.Fatalf("run: %+v", hits)
	}
	if got := x.Definitions("src/game.c", "c", "SPEED"); len(got) != 1 || got[0].File != "src/game.h" {
		t.Fatalf("SPEED: %+v", got)
	}
	// Languages do not mix.
	if got := x.Definitions("main.asm", "c", "util"); got != nil {
		t.Errorf("a C file found an assembly label: %+v", got)
	}
	reach := x.Reach("main.asm")
	if strings.Join(reach, ",") != "main.asm,lib/util.asm" {
		t.Errorf("reach %v", reach)
	}
	comp := x.Component("lib/util.asm")
	if strings.Join(comp, ",") != "lib/util.asm,main.asm" {
		t.Errorf("component %v", comp)
	}
	for _, h := range x.Symbols() {
		if strings.HasPrefix(h.File, "readme") {
			t.Errorf("a text file was indexed: %+v", h)
		}
	}
}

func TestSymbolIndexUpdateAndRemove(t *testing.T) {
	root, x := symProject(t, map[string]string{"a.asm": "one\tnop\n"})
	if len(x.Lookup("one")) != 1 || len(x.Lookup("two")) != 0 {
		t.Fatal("first state wrong")
	}
	x.Update("a.asm", []byte("two nop\n"))
	if len(x.Lookup("one")) != 0 || len(x.Lookup("two")) != 1 {
		t.Fatal("update did not replace the symbols")
	}
	if err := os.WriteFile(filepath.Join(root, "b.asm"), []byte("three nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	x.UpdateFile("b.asm")
	if len(x.Lookup("three")) != 1 {
		t.Fatal("a new file was not read")
	}
	if err := os.Remove(filepath.Join(root, "b.asm")); err != nil {
		t.Fatal(err)
	}
	x.UpdateFile("b.asm")
	if len(x.Lookup("three")) != 0 {
		t.Fatal("a deleted file is still listed")
	}
	// Names that leave the project are refused.
	x.Update("../evil.asm", []byte("evil nop\n"))
	x.UpdateFile("../evil.asm")
	if len(x.Lookup("evil")) != 0 {
		t.Fatal("a path outside the project was indexed")
	}
}

func TestSymbolIndexRank(t *testing.T) {
	_, x := symProject(t, map[string]string{
		"a.asm": "init_screen nop\nclear_screen nop\nplay_music nop\n",
		"b.p8":  "main {\n  sub start() {\n  }\n}\n",
	})
	got := x.Rank("scr", 10, nil)
	names := map[string]bool{}
	for _, h := range got {
		names[h.Name] = true
	}
	if !names["init_screen"] || !names["clear_screen"] || names["play_music"] {
		t.Errorf("rank scr: %+v", got)
	}
	if got := x.Rank("start", 5, nil); len(got) == 0 || got[0].Name != "start" {
		t.Errorf("rank start: %+v", got)
	}
	scoped := x.Rank("", 10, func(f string) bool { return f == "b.p8" })
	for _, h := range scoped {
		if h.File != "b.p8" {
			t.Errorf("scope leaked %+v", h)
		}
	}
}
