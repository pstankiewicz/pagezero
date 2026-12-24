package ui

import (
	"image"
	"strings"
	"testing"

	"pagezero/internal/editor/view"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// A build of the built-in assembler that fails underlines the lines the
// Problems panel lists; an edit or the next build ends the underlines.
func TestBuildErrorsAreUnderlined(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"m\"\n[[targets]]\nname = \"main\"\nassembler = \"zpasm\"\nsources = [\"main.asm\"]\n",
		"main.asm":      "* = $0801\nstart lda #1\n  sta $d020\n  bogus $1234\n  rts\n",
	})
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(Options{Tr: tr, Path: root}, func() {})
	h.ensureFlush()
	h.frame()
	h.waitFor("main.asm shown", func() bool { return h.s.doc != nil && strings.HasSuffix(h.s.doc.Path, "main.asm") })
	s := h.s
	s.disp.Do(ide.CmdBuild)
	h.waitFor("failed", func() bool { return s.ctl.Status().Kind == ide.KindBuildFailed && !s.ctl.Status().Busy })
	h.frame()
	h.frame()
	if s.probs.Errors == 0 {
		t.Fatalf("no errors: %+v", s.ctl.Status().Diagnostics)
	}
	var od *openDoc
	for _, d := range s.docs {
		od = d
	}
	var found []int
	for ln := 0; ln < 6; ln++ {
		for _, q := range s.lspSquiggles(od, ln, nil) {
			if q.Severity == view.SquiggleError {
				found = append(found, ln)
			}
		}
	}
	if len(found) == 0 {
		t.Fatalf("no underline for %+v", s.ctl.Status().Diagnostics)
	}
	for _, p := range s.ctl.Status().Diagnostics {
		t.Logf("problem line %d col %d: %s; underlined %v", p.Line, p.Col, p.Message, found)
	}
	_, _ = od.doc.Buf.Edit(0, 0, []byte("; "), 0)
	if q := s.lspSquiggles(od, found[0], nil); len(q) != 0 {
		t.Fatalf("underline stays after an edit: %+v", q)
	}
}

// Closing a file after a failed build drops its underlines, so the map does
// not keep the closed document alive.
func TestClosedDocumentIsReleasedByBuildUnderlines(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"m\"\n[[targets]]\nname = \"main\"\nassembler = \"zpasm\"\nsources = [\"main.asm\"]\n",
		"main.asm":      "* = $0801\nstart lda #1\n  sta $d020\n  bogus $1234\n  rts\n",
	})
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(Options{Tr: tr, Path: root}, func() {})
	h.ensureFlush()
	h.frame()
	h.waitFor("main.asm shown", func() bool { return h.s.doc != nil && strings.HasSuffix(h.s.doc.Path, "main.asm") })
	s := h.s
	s.disp.Do(ide.CmdBuild)
	h.waitFor("failed", func() bool { return s.ctl.Status().Kind == ide.KindBuildFailed && !s.ctl.Status().Busy })
	h.frame()
	h.frame()
	if len(s.buildSq.docs) == 0 {
		t.Fatal("no underlines to release")
	}
	g := s.groups()[0]
	for i := len(g.tabs) - 1; i >= 0; i-- {
		s.dropTab(g, i)
	}
	if n := len(s.buildSq.docs); n != 0 {
		t.Errorf("%d closed documents are still held by the build underlines", n)
	}
}
