package ui

import (
	"testing"

	"pagezero/internal/symidx"
)

func TestBasicRenameShortcutIsWholeWord(t *testing.T) {
	h := newHarnessOpts(t, Options{Path: demoProject(t)})
	h.waitTree()
	s := h.s
	s.fb.init()
	s.fb.opts.Word, s.fb.opts.Case = false, true
	s.renameUnsupported(symidx.LangBasic, "I")
	acts := toastActLabels(s, "rename_lang")
	if len(acts) != 1 {
		t.Fatalf("acts %+v", acts)
	}
	acts[0].act()
	if !s.fb.opts.Word || s.fb.opts.Case || s.fb.find.Text() != "I" || !s.fb.files {
		t.Fatalf("word %v case %v text %q files %v", s.fb.opts.Word, s.fb.opts.Case, s.fb.find.Text(), s.fb.files)
	}
}
