package ui

import (
	"strings"
	"testing"
)

func navProject(t *testing.T) *harness {
	return memProject(t, "en", map[string]string{
		"main.asm":     "\t* = $0801\nstart\tjsr util\n\tjsr shared\n\t.include \"lib/util.asm\"\n",
		"lib/util.asm": "util\tjsr shared\n\trts\nshared\trts\n",
		"game.c":       "#include \"game.h\"\nint main(void) { return helper(1); }\n",
		"game.h":       "int helper(int a);\n#define LIMIT 3\n",
		"prog.p8":      "main {\n  sub start() {\n    other.go()\n  }\n}\nother {\n  sub go() {\n  }\n}\n",
	}, "main.asm")
}

func (h *harness) waitSymbols() {
	h.t.Helper()
	h.s.symIndex()
	h.waitFor("the symbol index", func() bool { d, _ := h.s.sym.idx.Done(); return d })
}

func TestDefinitionAcrossIncludedFiles(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	h.at("util")
	h.s.langDefinition()
	h.frame()
	cur := h.s.fgroup().cur()
	if cur == nil || !strings.HasSuffix(cur.od.doc.Path, "util.asm") {
		t.Fatalf("shown file %v, status %q", cur, h.s.status)
	}
	if line, _ := cur.ed.Caret(); line != 0 {
		t.Errorf("caret on line %d", line)
	}
}

func TestDefinitionInCAndProg8(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	h.s.openPath(h.s.ws.Project.Root + "/game.c")
	h.frame()
	h.s.ed.SetCaret(strings.Index(string(h.s.doc.Buf.Bytes()), "helper") + 2)
	h.s.langDefinition()
	h.frame()
	cur := h.s.fgroup().cur()
	if cur == nil || !strings.HasSuffix(cur.od.doc.Path, "game.h") {
		t.Fatalf("C: shown file %v, status %q", cur, h.s.status)
	}

	h.s.openPath(h.s.ws.Project.Root + "/prog.p8")
	h.frame()
	text := string(h.s.doc.Buf.Bytes())
	h.s.ed.SetCaret(strings.Index(text, "go()") + 1)
	h.s.langDefinition()
	h.frame()
	cur = h.s.fgroup().cur()
	if line, _ := cur.ed.Caret(); line != 6 {
		t.Errorf("Prog8: caret on line %d, want 6", line)
	}
}

func TestReferencesAcrossFiles(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	h.at("shared")
	h.s.langReferences()
	h.waitFor("the references", func() bool { h.frame(); return h.s.refs.visible })
	if h.s.pal.open {
		t.Error("the references opened the palette")
	}
	files := map[string]int{}
	for _, it := range h.s.refs.items {
		files[it.file]++
	}
	if files["main.asm"] != 1 || files["lib/util.asm"] != 2 {
		t.Errorf("uses by file: %v", files)
	}
}

func TestIndexCompletionForProg8AndC(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	root := h.s.ws.Project.Root

	h.s.openPath(root + "/game.c")
	h.frame()
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.typeText("hel")
	h.frame()
	if !h.s.indexComplete(h.s.cur, h.s.ed, false) {
		t.Fatal("C: the project's function is not offered")
	}

	h.s.openPath(root + "/prog.p8")
	h.frame()
	h.s.ed.SetCaret(h.s.doc.Buf.Len())
	h.typeText("other.g")
	h.frame()
	if !h.s.indexComplete(h.s.cur, h.s.ed, false) || !h.s.ed.CompletionOpen() {
		t.Fatal("Prog8: the members of the block are not offered")
	}
}

func TestCompletionOffersSymbolsOfIncludedFiles(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	items := h.s.projectItems(h.s.cur)
	found := false
	for _, it := range items {
		if it.Label == "util" && strings.Contains(it.Detail, "lib/util.asm") {
			found = true
		}
	}
	if !found {
		t.Errorf("util is not offered: %+v", items)
	}
}
