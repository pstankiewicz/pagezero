package source

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

// goldenCase is one before/after pair: testdata/golden/<name>.in is the
// source, <name>.<op>.out is what it must become after the operation at the
// caret (the first byte of the line that has the text in `at`).
type goldenCase struct {
	name string
	d    Dialect
	at   string
	ops  []string
}

var goldenCases = []goldenCase{
	{"acme_font", ACME, "!byte $00,$7c", []string{"inc", "grow8", "grow11", "shrink5", "fill"}},
	{"acme_font_crlf", ACME, "!byte $00,$7c", []string{"inc", "grow8", "shrink5"}},
	{"tass64_sprite", Tass64, ".byte %00000000,%11111111,%00000000\n", []string{"inc", "grow3", "shrink4"}},
	{"kickass_screen", KickAss, "160", []string{"inc", "grow5", "shrink2"}},
	{"ca65_tiles", CA65, "$AA,$55", []string{"inc", "grow8", "shrink9"}},
	{"dasm_data", DASM, "$03,$ff", []string{"inc", "grow4", "shrink2"}},
	{"c_font", C, "0x7c", []string{"inc", "grow8", "grow3", "shrink8", "shrink1"}},
	{"c_inline", C, "6,", []string{"inc", "grow10", "shrink2"}},
	{"bas_sprite", BASIC, "data 192", []string{"inc", "grow8", "grow100", "shrink9"}},
	{"sbas_sprite", BASIC, "data 3,255", []string{"inc", "grow12", "shrink6"}},
}

func applyOp(t *testing.T, op string, v []byte) []byte {
	t.Helper()
	out := append([]byte(nil), v...)
	switch {
	case op == "inc":
		for i := range out {
			out[i] += 1
		}
	case op == "fill":
		for i := range out {
			out[i] = 0xAA
		}
	case strings.HasPrefix(op, "grow"):
		n, _ := strconv.Atoi(op[4:])
		for i := 0; i < n; i++ {
			out = append(out, byte(0xC0+i))
		}
	case strings.HasPrefix(op, "shrink"):
		n, _ := strconv.Atoi(op[6:])
		out = out[:len(out)-n]
	default:
		t.Fatalf("op %q", op)
	}
	return out
}

func readGolden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "golden", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func checkGolden(t *testing.T, file, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", file)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if want := readGolden(t, file); got != want {
		t.Errorf("%s differs:\n--- got\n%s\n--- want\n%s", file, got, want)
	}
}

func TestGolden(t *testing.T) {
	for _, c := range goldenCases {
		in := readGolden(t, c.name+".in")
		literal := strings.Contains(in, "\r\n") // a golden file that is CRLF itself
		variants := []string{"\n", "\r\n"}      // every case also as a CRLF file
		if literal {
			variants = []string{"\r\n"}
		}
		for _, op := range c.ops {
			for _, eol := range variants {
				t.Run(c.name+"/"+op+"/"+strconv.Quote(eol), func(t *testing.T) {
					src := strings.ReplaceAll(strings.ReplaceAll(in, "\r\n", "\n"), "\n", eol)
					at := strings.Index(src, strings.ReplaceAll(c.at, "\n", eol))
					if at < 0 {
						t.Fatalf("%q not in %s", c.at, c.name)
					}
					b, err := Find(src, at+1, c.d)
					if err != nil {
						t.Fatal(err)
					}
					seg := b.Segments[b.Caret]
					res, err := seg.Rewrite(applyOp(t, op, seg.Values), RewriteOptions{})
					if err != nil {
						t.Fatal(err)
					}
					if want := op == "grow100"; want != (len(res.Warnings) > 0) {
						t.Fatalf("warnings %v for %s", res.Warnings, op) // the new numbers reach line 200
					}
					got := mustApply(t, src, res.Edits)
					// the line endings are the file's own
					if eol == "\r\n" && strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
						t.Fatal("a bare LF in a CRLF file")
					}
					if eol == "\n" && strings.Contains(got, "\r") {
						t.Fatal("a CR in an LF file")
					}
					// what was written reads back
					b2, err := Find(got, mapPos(seg.Start+1, res.Edits), c.d)
					if err != nil {
						t.Fatalf("read back: %v\n%s", err, got)
					}
					if !bytes.Equal(b2.Segments[b2.Caret].Values, applyOp(t, op, seg.Values)) {
						t.Fatalf("read back differs:\n%s", got)
					}
					if eol == "\n" || literal {
						checkGolden(t, c.name+"."+op+".out", got)
					} else if want := strings.ReplaceAll(readGolden(t, c.name+"."+op+".out"), "\n", eol); got != want && !*update {
						t.Errorf("CRLF result differs from the LF golden file:\n%s", got)
					}
				})
			}
		}
	}
}

// mapPos moves pos over the edits that end before it.
func mapPos(pos int, edits []Edit) int {
	out := pos
	for _, e := range edits {
		if e.Off+e.Len <= pos {
			out += len(e.Text) - e.Len
		}
	}
	return out
}

func TestGoldenRoundTripIsZeroEdits(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "golden", "*.in"))
	if len(files) == 0 {
		t.Fatal("no golden files")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".in")
		var d Dialect
		for _, c := range goldenCases {
			if c.name == name {
				d = c.d
			}
		}
		src := readGolden(t, name+".in")
		for _, text := range []string{src, strings.ReplaceAll(src, "\n", "\r\n")} {
			if strings.Contains(src, "\r\n") && text != src {
				continue
			}
			n := 0
			for pos := 0; pos <= len(text); pos++ {
				b, err := Find(text, pos, d)
				if err != nil {
					continue
				}
				n++
				for _, s := range b.Segments {
					res, err := s.Rewrite(s.Values, RewriteOptions{})
					if err != nil || len(res.Edits) != 0 || len(res.Warnings) != 0 {
						t.Fatalf("%s at %d: edits %v warnings %v err %v", name, pos, res.Edits, res.Warnings, err)
					}
				}
			}
			if n == 0 {
				t.Fatalf("%s: no block found anywhere", name)
			}
		}
	}
}
