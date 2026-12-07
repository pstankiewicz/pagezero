package gfxed

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
)

func TestExportPointers(t *testing.T) {
	ss := gfx.NewSpriteSet(3)
	h := newHarness(t, ss)
	dir := t.TempDir()
	// $2000 is 8192 in bank 0: pointers 128, 129, 130.
	bin := filepath.Join(dir, "p.bin")
	if err := h.ed.ExportPointers(0x2000, bin); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bin); string(b) != "\x80\x81\x82" {
		t.Fatalf("bin %x", b)
	}
	asm := filepath.Join(dir, "p.s")
	if err := h.ed.ExportPointers(0x6000, asm); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(asm); string(b) != "sprite_pointers:\n    .byte $80, $81, $82\n" {
		t.Fatalf("asm %q", b)
	}
	c := filepath.Join(dir, "p.h")
	if err := h.ed.ExportPointers(0x2000, c); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(c); string(b) != "const unsigned char sprite_pointers[3] = {\n    0x80, 0x81, 0x82\n};\n" {
		t.Fatalf("c %q", b)
	}
	// A block that is not 64-aligned or crosses a bank is refused, and nothing is written.
	var ce *gfx.ConstraintError
	bad := filepath.Join(dir, "bad.bin")
	for _, a := range []int{0x2001, 0x3FC0} {
		if err := h.ed.ExportPointers(a, bad); !errors.As(err, &ce) {
			t.Errorf("addr %x: %v", a, err)
		}
	}
	if _, err := os.Stat(bad); err == nil {
		t.Error("a refused export wrote a file")
	}
}
