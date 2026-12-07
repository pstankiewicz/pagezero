package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

func TestExportSpritePointersFromTheUI(t *testing.T) {
	root := writeProject(t, map[string]string{"art.asm": spriteSource("\n")})
	h := newHarness(t, filepath.Join(root, "art.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	if h.s.cmdEnabled(ide.CmdGfxExportPointers) {
		t.Fatal("enabled without a sprite editor")
	}
	text := string(h.s.doc.Buf.Bytes())
	h.s.ed.SetCaret(strings.Index(text, "\t!byte") + 4)
	h.s.editAtCaret()
	answer(t, h, "sprites")
	if !h.s.cmdEnabled(ide.CmdGfxExportPointers) {
		t.Fatal("disabled in a sprite editor")
	}
	h.s.disp.Do(ide.CmdGfxExportPointers)
	if h.s.gfx.ask == nil {
		t.Fatal("no question")
	}
	h.s.gfx.ask.submit("$2000 ptr.bin")
	b, err := os.ReadFile(filepath.Join(root, "ptr.bin"))
	if err != nil || string(b) != "\x80" {
		t.Fatalf("%x %v (status %q)", b, err, h.s.status)
	}
	h.s.gfx.ask.submit("$2001 bad.bin")
	if _, err := os.Stat(filepath.Join(root, "bad.bin")); err == nil {
		t.Fatal("a misaligned export wrote a file")
	}
}
