package foreignproj

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func mkCharset(chars [][]byte) []byte {
	var w wbuf
	w.u32(2)
	var inner []byte
	for _, c := range chars {
		var d wbuf
		d.u32(0)
		d.u32(1)
		d.u32(0)
		d.u32(uint32(len(c)))
		d.Write(c)
		d.str("c")
		inner = append(inner, mkChunk(chCharsetChar, d.Bytes())...)
	}
	w.Write(mkChunk(chCharsetProject, inner))
	return w.Bytes()
}

func mkSprites(sp [][]byte) []byte {
	var w wbuf
	w.u32(2)
	var inner []byte
	for _, s := range sp {
		var d wbuf
		for i := 0; i < 5; i++ {
			d.u32(0)
		}
		d.u32(uint32(len(s)))
		d.Write(s)
		d.u32(0)
		d.u32(0)
		inner = append(inner, mkChunk(chSpriteSprite, d.Bytes())...)
	}
	w.Write(mkChunk(chSpriteProject, inner))
	return w.Bytes()
}

func TestEditorConversion(t *testing.T) {
	src := t.TempDir()
	c1 := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	s1 := bytes.Repeat([]byte{0xaa}, 63)
	_ = os.WriteFile(filepath.Join(src, "chars.charsetproject"), mkCharset([][]byte{c1, c1}), 0o644)
	_ = os.WriteFile(filepath.Join(src, "spr.spriteproject"), mkSprites([][]byte{s1}), 0o644)
	_ = os.WriteFile(filepath.Join(src, "odd.charsetproject"), mkCharset([][]byte{{1, 2, 3}}), 0o644)
	_ = os.WriteFile(filepath.Join(src, "m.asm"), []byte("nop"), 0o644)
	proj := mkProject("E", "", "m.asm", 1, []elem{
		{typ: etASM, file: "m.asm"},
		{typ: etCharset, file: "chars.charsetproject"},
		{typ: etSprite, file: "spr.spriteproject"},
		{typ: etCharset, file: "odd.charsetproject"},
	}, nil, nil)
	f := filepath.Join(src, "e.c64")
	_ = os.WriteFile(f, proj, 0o644)
	dir, _, err := Import(f, filepath.Join(t.TempDir(), "o"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "chars.bin"))
	if err != nil || !bytes.Equal(b, append(append([]byte{}, c1...), c1...)) {
		t.Fatalf("chars: %v % x", err, b)
	}
	b, err = os.ReadFile(filepath.Join(dir, "spr.bin"))
	if err != nil || len(b) != 64 || b[0] != 0xaa || b[63] != 0 {
		t.Fatalf("sprites: %v % x", err, b)
	}
	if _, err := os.Stat(filepath.Join(dir, "odd.charsetproject")); err != nil {
		t.Fatal("unconvertible file not copied as it is")
	}
}
