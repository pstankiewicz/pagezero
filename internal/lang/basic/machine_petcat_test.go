package basic

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestMachineWordsMatchPetcat compares Tokenize with `petcat -w3` and
// `petcat -w70` on every word, written whole (DOPEN included).
// Abbreviations are not compared: petcat takes the last keyword of its table
// where the ROM takes the first (see docs/basic-dialects.md).
func TestMachineWordsMatchPetcat(t *testing.T) {
	petcat := petcatPath(t)
	for _, c := range []struct {
		d    *Dialect
		flag string
	}{{BASIC35, "-w3"}, {BASIC7, "-w70"}} {
		var src strings.Builder
		var words []Word
		words = append(words, Word{Text: "print"})
		words = append(words, c.d.Words()...)
		for i, w := range words {
			src.WriteString(strconv.Itoa(10+i) + " " + w.Text + "\n")
		}
		dir := t.TempDir()
		in, out := filepath.Join(dir, "in.bas"), filepath.Join(dir, "out.prg")
		if err := os.WriteFile(in, []byte(src.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := exec.Command(petcat, c.flag, "-o", out, "--", in).Run(); err != nil {
			t.Fatalf("%s: %v", c.flag, err)
		}
		want, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		got, _, _ := Tokenize([]byte(src.String()), Options{Dialect: c.d})
		if !bytes.Equal(got, want) {
			t.Errorf("%s: Tokenize and petcat differ (load address %x/%x, %d/%d bytes)", c.flag, got[:2], want[:2], len(got), len(want))
		}
	}
}

// TestMachineListMatchesPetcat compares DetokenizeDialect with `petcat -3`
// and `-70` on programs that hold every token.
func TestMachineListMatchesPetcat(t *testing.T) {
	petcat := petcatPath(t)
	for _, c := range []struct {
		d    *Dialect
		flag string
	}{{BASIC35, "-3"}, {BASIC7, "-70"}} {
		var src strings.Builder
		for i, w := range c.d.Words() {
			src.WriteString(strconv.Itoa(10+i) + " " + w.Text + "\n")
		}
		prg, _, _ := Tokenize([]byte(src.String()), Options{Dialect: c.d})
		dir := t.TempDir()
		in := filepath.Join(dir, "in.prg")
		if err := os.WriteFile(in, prg, 0o644); err != nil {
			t.Fatal(err)
		}
		want, err := exec.Command(petcat, "-nh", c.flag, "--", in).Output()
		if err != nil {
			t.Fatal(err)
		}
		got, err := DetokenizeDialect(prg, c.d)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s: listing differs from petcat\n got %q\nwant %q", c.flag, got, want)
		}
	}
}
