package ui

// Ported from test_of_two_identical_blocks_the_one_read_is_written of
// tests/c64_asm/test_gfx_panes.py of the c64_asm plugin of C64 Studio for
// Untitled 3000 (MIT License, Copyright (c) 2026 Marcin Staniszczak and
// contributors): of two identical blocks the one that was opened is written,
// also after text was inserted above both.

import (
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
)

func TestEditOfTwoIdenticalBlocksWritesTheOneOpened(t *testing.T) {
	block := func() string {
		var b strings.Builder
		for r := 0; r < 21; r++ {
			b.WriteString("\t!byte $00, $00, $00\n")
		}
		b.WriteString("\t!byte $00\n")
		return b.String()
	}
	src := "a\n" + block() + "\trts\nb\n" + block() + "\trts\n"
	root := writeProject(t, map[string]string{"art.asm": src})
	h := newHarness(t, filepath.Join(root, "art.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	buf := h.s.doc.Buf
	text := string(buf.Bytes())
	second := strings.Index(text, "\nb\n") + len("\nb\n")
	h.s.ed.SetCaret(second + 4)
	h.s.editAtCaret()
	answer(t, h, "sprites")
	if h.s.curGfx() == nil || h.s.curGfx().link == nil {
		t.Fatalf("no editor opened; status %q", h.s.status)
	}
	tab := h.s.curGfx()
	// text appears above both blocks: they move down
	if _, err := buf.Edit(0, 0, []byte("; moved\n"), 0); err != nil {
		t.Fatal(err)
	}
	ss := tab.ed.Model().(*gfx.SpriteSet)
	if err := tab.ed.Edit(func() error { return ss.Sprite(0).Set(0, 0, 1) }); err != nil {
		t.Fatal(err)
	}
	out := string(buf.Bytes())
	head, tail := out, ""
	if i := strings.Index(out, "\nb\n"); i >= 0 {
		head, tail = out[:i], out[i:]
	}
	if strings.Contains(head, "$80") || !strings.Contains(tail, "$80") {
		t.Errorf("the wrong block was written:\n%s", out)
	}
	if !strings.HasPrefix(out, "; moved\n") {
		t.Errorf("text above changed:\n%s", out)
	}
}
