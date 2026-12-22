package ide

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func renameProject(t *testing.T) (string, *SymbolIndex) {
	return symProject(t, map[string]string{
		"main.asm":     "start\tjsr util ; util in a comment\r\n\tlda #'u'\r\n\tjsr utility\r\n\tjsr util\r\nmsg\t.text \"util\"\r\n\t.include \"lib/util.asm\"\r\n",
		"lib/util.asm": "util\trts\n",
	})
}

func allSrcs(x *SymbolIndex, rel string) []RefSource {
	var out []RefSource
	for _, f := range x.Component(rel) {
		out = append(out, RefSource{Rel: f})
	}
	return out
}

func TestPlanRenameMultiFileSkipsCommentsAndStrings(t *testing.T) {
	root, x := renameProject(t)
	p, err := PlanRename(x, allSrcs(x, "main.asm"), "main.asm", "asm", "util", "helper")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Refs) != 3 || len(p.Files) != 2 {
		t.Fatalf("refs %+v files %v", p.Refs, p.Files)
	}
	for _, f := range p.Files {
		if _, err := p.RewriteFile(root, f); err != nil {
			t.Fatal(f, err)
		}
	}
	a, _ := os.ReadFile(filepath.Join(root, "main.asm"))
	want := "start\tjsr helper ; util in a comment\r\n\tlda #'u'\r\n\tjsr utility\r\n\tjsr helper\r\nmsg\t.text \"util\"\r\n\t.include \"lib/util.asm\"\r\n"
	if string(a) != want {
		t.Errorf("CRLF file:\n%q\nwant\n%q", a, want)
	}
	b, _ := os.ReadFile(filepath.Join(root, "lib/util.asm"))
	if string(b) != "helper\trts\n" {
		t.Errorf("lib: %q", b)
	}
}

func TestPlanRenameUnsavedBufferStandsInForFile(t *testing.T) {
	_, x := renameProject(t)
	srcs := []RefSource{{Rel: "main.asm", Data: []byte("start jsr util\n jsr util\n")}, {Rel: "lib/util.asm"}}
	p, err := PlanRename(x, srcs, "main.asm", "asm", "util", "go_on")
	if err != nil || len(p.Refs) != 3 {
		t.Fatalf("%v %+v", err, p)
	}
	spans, ok := p.Spans("main.asm", srcs[0].Data)
	if !ok || len(spans) != 2 {
		t.Fatalf("spans %v %v", spans, ok)
	}
	if _, ok := p.Spans("main.asm", []byte("start jsr other\n jsr util\n")); ok {
		t.Error("a changed text must not match")
	}
}

func TestPlanRenameRefusals(t *testing.T) {
	_, x := symProject(t, map[string]string{
		"main.asm": "start\tjsr util\n.loop\tjmp .loop\n_tmp\trts\nutil\trts\nother\trts\ndup\trts\n\t.proc inner\ndeep\trts\n\t.endproc\nblk {\nbraced\trts\n}\n\tjsr util.field\n\tjsr deep\n",
		"b.asm":    "dup\trts\n",
		"c.c":      "int g_count;\nint f(void) { return 1; }\n",
	})
	srcs := allSrcs(x, "main.asm")
	cases := []struct {
		old, new string
		want     error
	}{
		{".loop", "again", ErrRenameLocal},
		{"_tmp", "tmp", ErrRenameLocal},
		{"nothere", "x1", ErrRenameUnknown},
		{"deep", "deeper", ErrRenameScope},
		{"braced", "b2", ErrRenameScope},
		{"other", "start", ErrRenameExists},
		{"other", "jsr", ErrRenameBadName},
		{"other", "lda", ErrRenameBadName},
		{"other", "9x", ErrRenameBadName},
		{"other", "a b", ErrRenameBadName},
		{"other", "other", ErrRenameSame},
		{"util", "newutil", ErrRenameQualified},
		{"start", "other", ErrRenameExists},
	}
	for _, c := range cases {
		if _, err := PlanRename(x, srcs, "main.asm", "asm", c.old, c.new); !errors.Is(err, c.want) {
			t.Errorf("%s -> %s: %v, want %v", c.old, c.new, err, c.want)
		}
	}
	if _, err := PlanRename(x, srcs, "main.asm", "basic", "x", "y"); !errors.Is(err, ErrRenameLang) {
		t.Errorf("basic: %v", err)
	}
	if _, err := PlanRename(x, allSrcs(x, "c.c"), "c.c", "c", "g_count", "total"); !errors.Is(err, ErrRenameScope) {
		t.Errorf("C variable: %v", err)
	}
	if _, err := PlanRename(x, allSrcs(x, "c.c"), "c.c", "c", "f", "int"); !errors.Is(err, ErrRenameBadName) {
		t.Errorf("C keyword: %v", err)
	}
	// Defined in two files of one program: the scope is unclear.
	_, x2 := symProject(t, map[string]string{"a.asm": "dup rts\n\t.include \"b.asm\"\n", "b.asm": "dup rts\n"})
	if _, err := PlanRename(x2, allSrcs(x2, "a.asm"), "a.asm", "asm", "dup", "uno"); !errors.Is(err, ErrRenameAmbiguous) {
		t.Errorf("duplicate: %v", err)
	}
}

func TestPlanRenameC(t *testing.T) {
	root, x := symProject(t, map[string]string{
		"game.h": "int helper(int a);\n",
		"game.c": "#include \"game.h\"\n#include <helper.h>\n// helper\nint helper(int a) { return a; }\nint main(void) { return helper(\"helper\"[0]); }\n",
	})
	p, err := PlanRename(x, allSrcs(x, "game.c"), "game.c", "c", "helper", "assist")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Refs) != 3 || len(p.Files) != 2 {
		t.Fatalf("refs %+v", p.Refs)
	}
	for _, f := range p.Files {
		if _, err := p.RewriteFile(root, f); err != nil {
			t.Fatal(err)
		}
	}
	c, _ := os.ReadFile(filepath.Join(root, "game.c"))
	if strings.Count(string(c), "assist") != 2 || !strings.Contains(string(c), "<helper.h>") {
		t.Errorf("game.c: %q", c)
	}
}

func TestRewriteFileRefusesChangedFile(t *testing.T) {
	root, x := renameProject(t)
	p, err := PlanRename(x, allSrcs(x, "main.asm"), "main.asm", "asm", "util", "helper")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "lib/util.asm"), []byte("changed\trts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.RewriteFile(root, "lib/util.asm"); err == nil {
		t.Error("a file that changed since the search was rewritten")
	}
	if _, err := p.RewriteFile(root, "../x.asm"); err == nil {
		t.Error("a path outside the project was accepted")
	}
}

func TestAsmScopeDepth(t *testing.T) {
	src := []byte("a rts\n.proc p\nb rts\n.endproc\nc rts ; {\nm .macro x {\nd rts\n}\ne rts\n.block\nf rts\n.bend\ng rts\n")
	want := map[int]int{0: 0, 2: 1, 4: 0, 6: 1, 8: 0, 10: 1, 12: 0}
	for line, d := range want {
		if got := asmScopeDepthAt(src, line); got != d {
			t.Errorf("line %d: depth %d, want %d", line, got, d)
		}
	}
}

func TestPlanRenameAtLocalLabelsStayInTheirRoutine(t *testing.T) {
	src := "first\tldx #3\n.loop\tdex\n\tbne .loop\n\trts\nsecond\tldx #4\n.loop\tdex\n\tbne .loop\n\trts\n"
	_, x := symProject(t, map[string]string{"main.asm": src})
	srcs := allSrcs(x, "main.asm")
	// The caret is in the second routine: only its lines change.
	p, err := PlanRenameAt(x, srcs, "main.asm", "asm", ".loop", "again", 5)
	if err != nil {
		t.Fatal(err)
	}
	if p.New != ".again" || len(p.Refs) != 2 || p.Refs[0].Line != 5 || p.Refs[1].Line != 6 {
		t.Fatalf("plan %+v", p)
	}
	if _, err := PlanRenameAt(x, srcs, "main.asm", "asm", ".loop", "again", 1); err != nil {
		t.Fatalf("first routine: %v", err)
	}
	if _, err := PlanRenameAt(x, srcs, "main.asm", "asm", ".loop", "9 x", 1); !errors.Is(err, ErrRenameBadName) {
		t.Errorf("bad name: %v", err)
	}
	// A name already used in the routine.
	_, x2 := symProject(t, map[string]string{"m.asm": "a\tnop\n.x\tjmp .y\n.y\trts\n"})
	if _, err := PlanRenameAt(x2, allSrcs(x2, "m.asm"), "m.asm", "asm", ".x", "y", 1); !errors.Is(err, ErrRenameExists) {
		t.Errorf("exists: %v", err)
	}
	// Spans line up with the text.
	if _, ok := p.Spans("main.asm", []byte(src)); !ok {
		t.Error("spans do not match the text")
	}
}

func TestPlanRenameAtScopedLabel(t *testing.T) {
	src := "start\tjsr util\n\t.proc inner\ndeep\tdex\n\tbne deep\n\trts\n\t.endproc\nother\tnop\n"
	_, x := symProject(t, map[string]string{"main.asm": src})
	srcs := allSrcs(x, "main.asm")
	p, err := PlanRenameAt(x, srcs, "main.asm", "asm", "deep", "spin", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Refs) != 2 || p.Refs[0].Line != 2 || p.Refs[1].Line != 3 {
		t.Fatalf("plan %+v", p.Refs)
	}
	// A qualified use from outside would be left behind: refused.
	_, x2 := symProject(t, map[string]string{"main.asm": src + "\tjsr inner.deep\n"})
	if _, err := PlanRenameAt(x2, allSrcs(x2, "main.asm"), "main.asm", "asm", "deep", "spin", 2); !errors.Is(err, ErrRenameQualified) {
		t.Errorf("qualified: %v", err)
	}
}

func TestRewriteFileKeepsHardLink(t *testing.T) {
	root, x := renameProject(t)
	link := filepath.Join(root, "lib", "util_link.asm")
	if err := os.Link(filepath.Join(root, "lib", "util.asm"), link); err != nil {
		t.Skip(err)
	}
	p, err := PlanRename(x, allSrcs(x, "main.asm"), "main.asm", "asm", "util", "helper")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range p.Files {
		if _, err := p.RewriteFile(root, f); err != nil {
			t.Fatal(f, err)
		}
	}
	b, _ := os.ReadFile(link)
	if string(b) != "helper\trts\n" {
		t.Errorf("link: %q", b)
	}
	a, _ := os.Stat(filepath.Join(root, "lib", "util.asm"))
	l, _ := os.Stat(link)
	if !os.SameFile(a, l) {
		t.Error("the hard link was broken")
	}
}

func TestWriteKeepModeKeepsSymlinkAndMode(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real.txt")
	if err := os.WriteFile(real, []byte("old"), 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "ln.txt")
	if err := os.Symlink("real.txt", link); err != nil {
		t.Skip(err)
	}
	if err := writeKeepMode(link, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
	if b, _ := os.ReadFile(real); string(b) != "new" {
		t.Errorf("target: %q", b)
	}
	if st, _ := os.Stat(real); st.Mode().Perm() != 0o640 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
}

func TestRewriteFileSkipsReadOnly(t *testing.T) {
	root, x := renameProject(t)
	file := filepath.Join(root, "lib", "util.asm")
	before, _ := os.ReadFile(file)
	if err := os.Chmod(file, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(file, 0o644) })
	p, err := PlanRename(x, allSrcs(x, "main.asm"), "main.asm", "asm", "util", "helper")
	if err != nil {
		t.Fatal(err)
	}
	if f, err := os.OpenFile(file, os.O_WRONLY, 0); err == nil {
		f.Close()
		t.Skip("file is writable despite mode 0444 (running as root?)")
	}
	n, err := p.RewriteFile(root, "lib/util.asm")
	if !errors.Is(err, ErrRenameReadOnly) || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if after, _ := os.ReadFile(file); string(after) != string(before) {
		t.Errorf("read-only file changed:\n%s", after)
	}
}
