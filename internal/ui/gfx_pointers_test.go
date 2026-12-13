package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func TestSpritePointersDialogInsertsAndSaves(t *testing.T) {
	root := writeProject(t, map[string]string{"art.asm": spriteSource("\n")})
	h := newHarness(t, filepath.Join(root, "art.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	if h.s.cmdEnabled(ide.CmdGfxExportPointers) || h.s.cmdEnabled(ide.CmdToolAnimTable) {
		t.Fatal("enabled without a sprite editor")
	}
	if !h.s.cmdEnabled(ide.CmdToolMux) {
		t.Fatal("the multiplexer skeleton needs no sprite editor")
	}
	text := string(h.s.doc.Buf.Bytes())
	h.s.ed.SetCaret(strings.Index(text, "\t!byte") + 4)
	h.s.editAtCaret()
	answer(t, h, "sprites")
	if !h.s.cmdEnabled(ide.CmdGfxExportPointers) || !h.s.cmdEnabled(ide.CmdToolAnimTable) {
		t.Fatal("disabled in a sprite editor")
	}
	h.s.disp.Do(ide.CmdGfxExportPointers)
	h.frame()
	td := h.s.td
	if td == nil || td.kind != "sprptr" || td.err || !strings.Contains(td.text, "$80") {
		t.Fatalf("dialog %+v", td)
	}
	// A misaligned address says why and offers nothing to insert.
	td.fields[0].ed.SetText("$2001")
	h.frame()
	if !td.err || td.text != "" {
		t.Fatalf("misaligned: %q", td.note)
	}
	td.fields[0].ed.SetText("$2000")
	td.fields[1].idx = 1 // store code
	td.fields[5].ed.SetText("ptr.bin")
	h.frame()
	if !strings.Contains(td.text, "sta $07F8") {
		t.Fatalf("store code: %q", td.text)
	}
	// Insert goes to the code file although a sprite tab is shown.
	h.s.toolInsert()
	if h.s.td != nil {
		t.Fatalf("dialog stays: %q", h.s.status)
	}
	if !strings.Contains(string(h.s.doc.Buf.Bytes()), "sta $07F8") {
		t.Fatalf("not inserted: %q", h.s.doc.Buf.Bytes())
	}
	b, err := os.ReadFile(filepath.Join(root, "ptr.bin"))
	if err != nil || string(b) != "\x80" {
		t.Fatalf("%x %v (status %q)", b, err, h.s.status)
	}
}

func TestMuxToolInsertsOrWritesAFile(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.disp.Do(ide.CmdToolMux)
	h.frame()
	td := h.s.td
	if td == nil || td.err || !strings.Contains(td.text, "mux_sort") {
		t.Fatalf("dialog %+v", td)
	}
	td.fields[0].ed.SetText("4")
	h.frame()
	if !td.err || td.text != "" {
		t.Fatal("4 sprites accepted")
	}
	td.fields[0].ed.SetText("12")
	td.fields[2].ed.SetText("mux.asm")
	h.frame()
	h.s.toolInsert()
	b, err := os.ReadFile(filepath.Join(root, "mux.asm"))
	if err != nil || !strings.Contains(string(b), "MUX_COUNT = 12") {
		t.Fatalf("file: %v %q", err, b)
	}
	// A second run does not overwrite it.
	h.s.disp.Do(ide.CmdToolMux)
	h.frame()
	h.s.td.fields[2].ed.SetText("mux.asm")
	h.frame()
	h.s.toolInsert()
	if h.s.td == nil {
		t.Fatal("the dialog closed over an existing file")
	}
}
