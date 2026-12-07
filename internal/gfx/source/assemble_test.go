package source

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The assemblers are the real tools; a test is skipped when its tool is
// not installed.

func findTool(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func run(t *testing.T, dir string, tool string, args ...string) {
	t.Helper()
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", tool, args, err, out)
	}
}

// assemble returns the bytes the tool makes from the source; false when the
// tool is not installed.
func assemble(t *testing.T, d Dialect, text string) ([]byte, bool) {
	t.Helper()
	dir := t.TempDir()
	out := filepath.Join(dir, "out.bin")
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	switch d {
	case ACME:
		tool := findTool("acme")
		if tool == "" {
			return nil, false
		}
		src := write("in.asm", "* = $2000\n"+text)
		run(t, dir, tool, "-f", "plain", "-o", out, src)
	case Tass64:
		tool := findTool("64tass")
		if tool == "" {
			return nil, false
		}
		src := write("in.asm", "* = $2000\n"+text)
		run(t, dir, tool, "--nostart", "-o", out, src)
	case CA65:
		cc, ld := findTool("ca65"), findTool("ld65")
		if cc == "" || ld == "" {
			return nil, false
		}
		src := write("in.s", ".segment \"CODE\"\n"+text)
		cfg := write("link.cfg", "MEMORY { RAM: start = $2000, size = $10000, file = %O; }\nSEGMENTS { CODE: load = RAM, type = ro; }\n")
		run(t, dir, cc, "-o", filepath.Join(dir, "in.o"), src)
		run(t, dir, ld, "-C", cfg, "-o", out, filepath.Join(dir, "in.o"))
	default:
		t.Fatalf("no assembler for %s", d)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b, true
}

var assembled = []Dialect{ACME, Tass64, CA65}

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/256)
	}
	return b
}

func commonPrefix(a, b []byte) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

func TestEmittedBlocksAssembleToTheModelBytes(t *testing.T) {
	sc := Screen{Chars: pattern(Cells), Colors: pattern(Cells), Border: 14, Background: 6}
	ran := 0
	for _, d := range assembled {
		for _, eol := range []string{"\n", "\r\n"} {
			cases := map[string]func() (string, []byte, error){
				"charset": func() (string, []byte, error) {
					data := pattern(2048)
					s, err := NewCharset(d, data, "font", eol)
					return s, data, err
				},
				"sprites": func() (string, []byte, error) {
					data := pattern(3 * 64)
					s, err := NewSprite(d, data, "sprites", eol)
					return s, data, err
				},
				"bitmap": func() (string, []byte, error) {
					data := pattern(8000)
					s, err := NewBitmap(d, data, "pic", eol)
					return s, data, err
				},
				"screen": func() (string, []byte, error) {
					s, err := NewScreen(d, sc, "scr", eol)
					want := append(append([]byte(nil), sc.Chars...), sc.Colors...)
					want = append(want, sc.Border, sc.Background)
					return s, want, err
				},
			}
			for name, mk := range cases {
				text, want, err := mk()
				if err != nil {
					t.Fatalf("%s %s: %v", d, name, err)
				}
				got, ok := assemble(t, d, text)
				if !ok {
					continue
				}
				ran++
				if !bytes.Equal(got, want) {
					t.Errorf("%s %s (eol %q): assembled %d bytes, want %d; equal prefix %d", d, name, eol, len(got), len(want), commonPrefix(got, want))
				}
			}
		}
	}
	if ran == 0 {
		t.Skip("no assembler is installed")
	}
}

// A rewrite of an existing block (changed, grown and shrunk data) still
// assembles to the new bytes.
func TestRewrittenBlocksAssembleToTheNewBytes(t *testing.T) {
	ran := 0
	for _, d := range assembled {
		base := pattern(3 * 64)
		text, err := NewSprite(d, base, "sprites", "\n")
		if err != nil {
			t.Fatal(err)
		}
		edited := append([]byte(nil), base...)
		edited[0], edited[65], edited[190] = 0xAA, 0x55, 0xFF
		for name, data := range map[string][]byte{
			"changed": edited,
			"grown":   append(append([]byte(nil), edited...), pattern(64)...),
			"shrunk":  edited[:64],
		} {
			b, err := Find(text, len(text)/2, d)
			if err != nil {
				t.Fatalf("%s: %v", d, err)
			}
			res, err := b.Segments[b.Caret].Rewrite(data, RewriteOptions{})
			if err != nil {
				t.Fatalf("%s %s: %v", d, name, err)
			}
			out, err := Apply(text, res.Edits)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := assemble(t, d, out)
			if !ok {
				continue
			}
			ran++
			if !bytes.Equal(got, data) {
				t.Errorf("%s %s: assembled %d bytes, want %d; equal prefix %d", d, name, len(got), len(data), commonPrefix(got, data))
			}
		}
	}
	if ran == 0 {
		t.Skip("no assembler is installed")
	}
}
