package gfxed

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/gfx"
)

// A raw charset of N x 8 bytes opens as a charset and is written back with
// the same size.
func TestShortCharsetBinOpensAndKeepsItsSize(t *testing.T) {
	for _, n := range []int{1, 3, 25, 255, 256} {
		if !hasCharsetChoice(Choices(n * 8)) {
			t.Fatalf("%d characters: no charset choice", n)
		}
	}
	for _, size := range []int{0, 7, 2049, 2056, 512} {
		if hasCharsetChoice(Choices(size)) {
			t.Fatalf("%d bytes offered as a charset", size)
		}
	}
	data := make([]byte, 24)
	for i := range data {
		data[i] = byte(i + 1)
	}
	path := filepath.Join(t.TempDir(), "small.bin")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var ch Choice
	for _, c := range Choices(len(data)) {
		if c.Kind == KindCharset && !c.Multi {
			ch = c
		}
	}
	ed, err := Open(tr(t), path, &ch)
	if err != nil {
		t.Fatal(err)
	}
	cs := ed.Model().(*gfx.Charset)
	if g := cs.Glyph(2); g[0] != 17 || g[7] != 24 || cs.Glyph(3) != [8]byte{} {
		t.Fatalf("glyphs %v %v", g, cs.Glyph(3))
	}
	out, f, err := ed.Encode("")
	if err != nil || f != FormatBin || !bytes.Equal(out, data) {
		t.Fatalf("written %d bytes (%v), want the %d read", len(out), err, len(data))
	}
	// Saved in another format it is the whole set.
	if out, _, err := ed.Encode("x.64c"); err != nil || len(out) != 2+gfx.CharsetBytes {
		t.Fatalf(".64c: %d bytes, %v", len(out), err)
	}
}

func hasCharsetChoice(cs []Choice) bool {
	for _, c := range cs {
		if c.Kind == KindCharset {
			return true
		}
	}
	return false
}
