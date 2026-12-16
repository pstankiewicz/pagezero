package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetTargetPack(t *testing.T) {
	root := t.TempDir()
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(root, FileName), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string { b, _ := os.ReadFile(filepath.Join(root, FileName)); return string(b) }
	write("# my project\n[[targets]]\nname = \"main\"\noutput = \"build/main.prg\" # out\nsources = [\"main.asm\"]\n\n[[targets]]\nname = \"other\"\nsources = [\"o.asm\"]\n")
	prev, err := SetTargetPack(root, "main", "tscrunch")
	if err != nil || prev != "" {
		t.Fatal(prev, err)
	}
	want := "# my project\n[[targets]]\nname = \"main\"\noutput = \"build/main.prg\" # out\npack = \"tscrunch\"\nsources = [\"main.asm\"]\n\n[[targets]]\nname = \"other\"\nsources = [\"o.asm\"]\n"
	if got := read(); got != want {
		t.Fatalf("got\n%s", got)
	}
	// change an existing key; the comment stays
	write(strings.Replace(want, "pack = \"tscrunch\"", "pack = \"exomizer\" # best", 1))
	prev, err = SetTargetPack(root, "main", "dali")
	if err != nil || prev != "exomizer" {
		t.Fatal(prev, err)
	}
	if got := read(); !strings.Contains(got, "pack = \"dali\" # best\n") {
		t.Fatalf("got\n%s", got)
	}
	// undo by writing the old value back; "" removes the key
	if _, err = SetTargetPack(root, "main", ""); err != nil {
		t.Fatal(err)
	}
	if got := read(); strings.Contains(got, "pack") {
		t.Fatalf("got\n%s", got)
	}
	// the second target, CRLF
	write(strings.ReplaceAll(want, "\n", "\r\n"))
	if _, err = SetTargetPack(root, "other", "dali"); err != nil {
		t.Fatal(err)
	}
	if got := read(); !strings.Contains(got, "name = \"other\"\r\npack = \"dali\"\r\nsources") {
		t.Fatalf("got %q", got)
	}
	// options of another packer make the file invalid: nothing is written
	write(strings.Replace(want, "pack = \"tscrunch\"", "pack = \"exomizer\"\npack_options = [\"-q\", \"-p3\"]", 1))
	before := read()
	if _, err = SetTargetPack(root, "main", "dali"); err == nil {
		t.Error("the change was accepted")
	}
	if read() != before {
		t.Error("the file changed")
	}
	if _, err = SetTargetPack(root, "nope", "dali"); err == nil {
		t.Error("unknown target accepted")
	}
	if _, err = SetTargetPack(root, "main", "../x"); err == nil {
		t.Error("bad id accepted")
	}
}
