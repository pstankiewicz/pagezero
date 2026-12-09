package basic

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The golden PRGs in testdata/basic65 were written by VICE's petcat
// (petcat -w65): every BASIC 65 word on its own line, and a short program
// with prefixed words, operators and strings. PageZero's tokenizer gives
// the same bytes, link addresses from $2001 included.
func TestBASIC65PetcatGolden(t *testing.T) {
	for _, name := range []string{"keywords", "sample"} {
		src, err := os.ReadFile(filepath.Join("testdata", "basic65", name+".bas"))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("testdata", "basic65", name+".prg"))
		if err != nil {
			t.Fatal(err)
		}
		prg, _, diags := Tokenize(src, Options{Dialect: BASIC65})
		if HasErrors(diags) {
			t.Fatalf("%s: %v", name, diags)
		}
		if !bytes.Equal(prg, want) {
			for i := range min(len(prg), len(want)) {
				if prg[i] != want[i] {
					t.Fatalf("%s: byte %d ($%04x): got %02x, want %02x", name, i, 0x2001+i-2, prg[i], want[i])
				}
			}
			t.Fatalf("%s: %d bytes, want %d", name, len(prg), len(want))
		}
		// And it lists back.
		text, err := DetokenizeDialect(prg, BASIC65)
		if err != nil {
			t.Fatal(err)
		}
		again, _, diags := Tokenize(text, Options{Dialect: BASIC65})
		if HasErrors(diags) || !bytes.Equal(again, prg) {
			t.Errorf("%s: listing does not tokenize back: %v", name, diags)
		}
	}
}

// With petcat installed, a program run through both tokenizers matches.
func TestBASIC65RealPetcat(t *testing.T) {
	petcat, err := exec.LookPath("petcat")
	if err != nil {
		t.Skip("petcat is not installed")
	}
	src := "10 graphic clr:screen 0,320,200,2\n20 pen 0,1:line 0,0,319,199\n30 getkey a$:if a$=\"q\" then end\n40 sprite 1,1:movspr 1,100,100\n50 print rwindow(2),log10(100)\n60 trap 100:fread#1,a,2\n100 resume next\n"
	dir := t.TempDir()
	in := filepath.Join(dir, "p.bas")
	out := filepath.Join(dir, "p.prg")
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := exec.Command(petcat, "-w65", "-o", out, "--", in).CombinedOutput(); err != nil {
		t.Fatalf("petcat: %v %s", err, msg)
	}
	want, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	prg, _, diags := Tokenize([]byte(src), Options{Dialect: BASIC65})
	if HasErrors(diags) || !bytes.Equal(prg, want) {
		t.Errorf("tokenizer and petcat differ:\n got % x\nwant % x\n%v", prg, want, diags)
	}
}

// A BASIC 65 PRG is recognised by its load address.
func TestBASIC65Detect(t *testing.T) {
	if d := DetectDialect([]byte{0x01, 0x20, 0, 0}); d != BASIC65 {
		t.Errorf("DetectDialect($2001) = %v", d)
	}
	if d, ok := DialectByID("mega65"); !ok || d != BASIC65 {
		t.Error("alias mega65")
	}
}
