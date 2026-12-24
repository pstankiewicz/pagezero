package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/lang/basic"
	"pagezero/internal/toolchain"
)

func assistHarness(t *testing.T, src string) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         src,
	})
	h := newHarness(t, filepath.Join(root, "a.bas"), nil)
	h.waitFor("the file", func() bool { return h.s.doc != nil && h.s.doc.Name() == "a.bas" })
	return h
}

func (h *harness) assistOf() *assistDoc {
	for _, od := range h.s.docs {
		if od.doc == h.s.doc {
			return h.s.as.docs[od]
		}
	}
	return nil
}

func (h *harness) curOD() *openDoc {
	for _, od := range h.s.docs {
		if od.doc == h.s.doc {
			return od
		}
	}
	return nil
}

func TestAssistWhileTyping(t *testing.T) {
	h := assistHarness(t, "10 poke 1024,300\n20 print\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && len(d.finds) > 0 })
	od := h.curOD()
	if sq := h.s.lspSquiggles(od, 0, nil); len(sq) != 1 || sq[0].Start != 13 || sq[0].End != 16 {
		t.Fatalf("squiggles %+v", sq)
	}
	found := false
	for i := range h.s.probs.Len() {
		p := h.s.probs.At(i)
		if p.Key == "bas_byte" && p.File == "a.bas" && p.Line == 1 && p.Col == 14 && p.Tool == assistTool && p.Severity == toolchain.Error {
			found = true
		}
	}
	if !found {
		t.Fatalf("no problem for POKE 300")
	}
	if h.s.ed.Bulb == nil || !h.s.ed.Bulb(0) || h.s.ed.Bulb(1) {
		t.Fatal("the lightbulb is not on line 1 only")
	}
	// typing changes the findings after the text rests
	buf := h.s.doc.Buf
	if _, err := buf.Edit(buf.Len(), buf.Len(), []byte("30 return\n"), 0); err != nil {
		t.Fatal(err)
	}
	h.waitFor("the new check", func() bool {
		d := h.assistOf()
		for _, f := range d.finds {
			if f.Code == basic.CodeReturnNoGosub {
				return true
			}
		}
		return false
	})
}

func TestQuickFixKeyAppliesAsOneUndoStep(t *testing.T) {
	h := assistHarness(t, "10 poke 1024,300\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && len(d.finds) > 0 })
	h.s.ed.SetCaret(14)
	h.frame()
	h.press(".", key.ModShortcut)
	pop := h.s.menu.pop
	if pop == nil || len(pop.items) == 0 {
		t.Fatal("Ctrl+. opened no menu")
	}
	if pop.items[0].label != "Use 44 (the low byte)" {
		t.Fatalf("first item %q", pop.items[0].label)
	}
	var explain bool
	for _, it := range pop.items {
		explain = explain || strings.HasPrefix(it.label, "Explain: ")
	}
	if !explain {
		t.Fatal("no explanation in the menu")
	}
	pop.items[0].act()
	h.s.closeMenus()
	buf := h.s.doc.Buf
	if got := string(buf.Bytes()); got != "10 poke 1024,44\n" {
		t.Fatalf("text %q", got)
	}
	if !strings.HasPrefix(h.s.status, "Fixed: ") {
		t.Fatalf("status %q", h.s.status)
	}
	buf.Undo()
	if got := string(buf.Bytes()); got != "10 poke 1024,300\n" {
		t.Fatalf("one undo gives %q", got)
	}
}

func TestQuickFixRenameIsOneUndoStep(t *testing.T) {
	src := "10 fort=1\n20 print fort\n"
	h := assistHarness(t, src)
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && len(d.finds) > 0 })
	h.s.ed.SetCaret(4)
	h.frame()
	h.s.runCommand("edit.quickFix")
	pop := h.s.menu.pop
	if pop == nil || pop.items[0].label != "Rename FORT to F" {
		t.Fatalf("menu %+v", pop)
	}
	pop.items[0].act()
	buf := h.s.doc.Buf
	if got := string(buf.Bytes()); got != "10 f=1\n20 print f\n" {
		t.Fatalf("text %q", got)
	}
	buf.Undo()
	if got := string(buf.Bytes()); got != src {
		t.Fatalf("one undo gives %q", got)
	}
}

func TestQuickFixStaleAndNothing(t *testing.T) {
	h := assistHarness(t, "10 poke 1024,300\n20 print\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && len(d.finds) > 0 })
	od := h.curOD()
	ver := h.s.doc.Buf.Version()
	fx := h.assistOf().finds[0].Fixes[0]
	h.s.doc.Buf.Edit(0, 0, []byte(" "), 0)
	h.s.applyFix(od, ver, fx)
	if h.s.status != "The text changed: ask for the quick fix again" {
		t.Fatalf("status %q", h.s.status)
	}
	h.s.ed.SetCaret(h.s.doc.Buf.LineStart(1))
	h.s.quickFix()
	if h.s.menu.pop != nil || h.s.status != "Nothing to fix on this line" {
		t.Fatalf("status %q", h.s.status)
	}
}

func TestExplainShowsWhyAndHelp(t *testing.T) {
	h := assistHarness(t, "10 a(15)=1\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && len(d.finds) > 0 })
	h.s.explainFinding(h.assistOf().finds[0], nil)
	if !h.s.help.visible {
		t.Fatal("the help panel is hidden")
	}
	md := h.s.help.md
	for _, want := range []string{"**Why:**", "Add DIM A(15) at the start", "**DIM:**"} {
		if !strings.Contains(md, want) {
			t.Errorf("help lacks %q:\n%s", want, md)
		}
	}
}

func TestAssistMessagesInPolish(t *testing.T) {
	tr, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	s := &state{tr: tr}
	for _, f := range basic.Assist([]byte("10 poke 1024,300:a(15)=1\n20 return\n30 fort=1:goto 99\n"), nil) {
		if txt, ok := s.diagMessage(f.Key, f.Args); !ok || txt == f.Message || strings.Contains(txt, "<no value>") {
			t.Errorf("%s: %q %v", f.Key, txt, ok)
		}
		if txt, ok := s.assistText(f.WhyKey, nil); !ok || txt == f.Why {
			t.Errorf("%s: %q %v", f.WhyKey, txt, ok)
		}
		for _, fx := range f.Fixes {
			if txt, ok := s.assistText(fx.Key, fx.Args); !ok || txt == fx.Title || strings.Contains(txt, "<no value>") {
				t.Errorf("%s: %q %v", fx.Key, txt, ok)
			}
		}
	}
}

// Closing a document releases it from every map keyed by it, so a closed
// document is not kept alive.
func TestClosedDocumentIsReleasedByAssistant(t *testing.T) {
	h := assistHarness(t, "10 poke 1024,300\n20 print\n")
	h.waitFor("the check", func() bool { d := h.assistOf(); return d != nil && len(d.finds) > 0 })
	s := h.s
	od := h.curOD()
	s.mcSnapshot(od) // a check in flight shares the text
	g := s.groups()[0]
	for i := len(g.tabs) - 1; i >= 0; i-- {
		s.dropTab(g, i)
	}
	h.frame()
	h.frame()
	if s.as.docs[od] != nil {
		t.Error("closed document still held by the assistant")
	}
	if _, ok := s.as.snaps[od]; ok {
		t.Error("closed document still held by the shared snapshots")
	}
	if s.buildSq.docs[od] != nil || s.lsp.docs[od] != nil || s.cs.checks[od] != nil {
		t.Error("closed document still held by another map")
	}
	// a finished check for the closed document is ignored
	s.as.mu.Lock()
	s.as.done = append(s.as.done, mcResult{job: &mcJob{od: od}})
	s.as.running++
	s.as.mu.Unlock()
	if s.mcApply() {
		t.Error("a finished check of a closed document changed something")
	}
}
