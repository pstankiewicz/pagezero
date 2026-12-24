package disk

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFirstProgram(t *testing.T) {
	w, err := New(Options{Name: "T", ID: "01"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Add("DATA", SEQ, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("GAME", PRG, []byte{0x01, 0x08, 0x60}); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("LATER", PRG, []byte{0x00, 0xC0, 0x60}); err != nil {
		t.Fatal(err)
	}
	data, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	im, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	name, prg, err := im.FirstProgram()
	want, _ := FileName("GAME")
	if err != nil || !bytes.Equal(name, want) || len(prg) != 3 || prg[0] != 0x01 {
		t.Fatalf("%q %v %v", name, prg, err)
	}
	p := filepath.Join(t.TempDir(), "x.d64")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if img, prg, err := ReadProgram(p); err != nil || len(img) != len(data) || len(prg) != 3 {
		t.Fatalf("ReadProgram: %d %v %v", len(img), prg, err)
	}
}

func TestFirstProgramNone(t *testing.T) {
	w, err := New(Options{Name: "T", ID: "01"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Add("DATA", SEQ, []byte("x")); err != nil {
		t.Fatal(err)
	}
	data, _ := w.Image()
	im, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := im.FirstProgram(); !errors.Is(err, ErrNoProgram) {
		t.Fatalf("%v", err)
	}
}
