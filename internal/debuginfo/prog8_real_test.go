package debuginfo

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testdata/prog8_real holds what prog8c 12.3.5 and the second 64tass run of
// PageZero (64tass 1.60.3243) wrote for main.p8: the generated assembly, the
// listing with line numbers and the VICE labels, and the program. prog8c ran
// in the source folder, so the "; source:" paths are relative to it
// ("main.p8"), and the project had main.p8 in src/.
func TestProg8RealFiles(t *testing.T) {
	read := func(n string) []byte {
		data, err := os.ReadFile(filepath.Join("testdata", "prog8_real", n))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	prg := read("main.prg")
	for _, crlf := range []bool{false, true} {
		asm, lst, vs := read("main.asm"), read("main.lines.lst"), read("main.lines.vs")
		if crlf {
			for _, b := range []*[]byte{&asm, &lst, &vs} {
				*b = bytes.ReplaceAll(*b, []byte("\n"), []byte("\r\n"))
			}
		}
		b := NewBuilder(Resolver{Root: "/proj", Dir: "/proj/src", FoldCase: true})
		b.ParseProg8(asm, lst)
		if err := b.Parse(VICELabels, vs); err != nil {
			t.Fatal(err)
		}
		in := b.Info()
		if len(in.Warnings) != 0 {
			t.Errorf("crlf=%v warnings: %v", crlf, in.Warnings)
		}
		// main.p8: line 6 "@($d020) = 5", line 7 "@($d021) = 6".
		code := map[int][]byte{6: {0xA9, 0x05, 0x8D, 0x20, 0xD0}, 7: {0xA9, 0x06, 0x8D, 0x21, 0xD0}}
		for line, want := range code {
			got := in.AddrsOf("src/main.p8", line)
			if len(got) != 1 {
				t.Fatalf("crlf=%v line %d: %v", crlf, line, got)
			}
			off := int(got[0].Start) - 0x0801 + 2
			if off < 2 || off+len(want) > len(prg) || !bytes.Equal(prg[off:off+len(want)], want) {
				t.Errorf("crlf=%v line %d at %04X: program has % x, want % x", crlf, line, got[0].Start, prg[off:min(off+len(want), len(prg))], want)
			}
		}
		// The for loop body of helper.work is mapped too, and the library's
		// own lines are not.
		if len(in.AddrsOf("src/main.p8", 16)) == 0 {
			t.Errorf("crlf=%v: the loop body has no address", crlf)
		}
		for _, f := range in.Files() {
			if f != "src/main.p8" {
				t.Errorf("crlf=%v: unexpected file %q", crlf, f)
			}
		}
		if s, ok := in.Lookup("prog8_program_start"); !ok || s.Addr != 0x0801 {
			t.Errorf("crlf=%v: label: %v %v", crlf, s, ok)
		}
		if !strings.Contains(string(asm), "; source: main.p8:6") {
			t.Error("the fixture no longer has the source comment")
		}
	}
}
