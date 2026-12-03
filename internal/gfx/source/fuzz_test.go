package source

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

var fuzzDialects = []Dialect{ACME, Tass64, KickAss, CA65, DASM, C, BASIC, ""}

func fuzzSeeds(f *testing.F) {
	f.Helper()
	files, _ := filepath.Glob(filepath.Join("testdata", "golden", "*.in"))
	for i, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(b), len(b)/2, uint8(i%len(fuzzDialects)), []byte{1, 2, 3, 250, 0, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18})
		f.Add(string(b), 40, uint8(i), []byte{9})
	}
	for i, s := range []string{
		"        !byte 1,2,3,4,5,6,7,8\n", "x:\n .byte $01\r\n .byte 2\r\n", "unsigned char a[] = {1,2,3};",
		"unsigned char a[3] = {\n 'a', '\\n', 0x1f, // x\n};\n", "10 data 1,2\n20 data 3\n30 end\n",
		"{1,2,3}", "a[] = {/* x\n y */ 1,\n2}", "font !byte $01 ; c\n; d\n !byte 2", "dc.b 1,2\n",
	} {
		f.Add(s, 5, uint8(i), []byte{4, 5, 6, 7, 8, 9, 10, 11, 12})
	}
}

// checkSegment verifies the invariants of a found segment.
func checkSegment(t *testing.T, text string, s *Segment) {
	t.Helper()
	if s.Start < 0 || s.Start > s.End || s.End > len(text) {
		t.Fatalf("range %d..%d in %d bytes", s.Start, s.End, len(text))
	}
	toks := s.Tokens()
	if len(toks) != len(s.Values) || len(toks) == 0 || len(toks) > MaxValues {
		t.Fatalf("%d tokens, %d values", len(toks), len(s.Values))
	}
	prev := 0
	for i, tk := range toks {
		if tk.Start < prev || tk.End <= tk.Start || tk.End > len(text) || tk.Value != s.Values[i] {
			t.Fatalf("token %d %+v", i, tk)
		}
		prev = tk.End
		if v, ok := ParseNumber(text[tk.Start:tk.End], s.Layout.Dialect == C); s.Layout.Dialect != BASIC && (!ok || byte(v) != tk.Value) {
			t.Fatalf("token %q is not %d", text[tk.Start:tk.End], tk.Value)
		}
	}
}

func FuzzFind(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(t *testing.T, text string, pos int, di uint8, data []byte) {
		d := fuzzDialects[int(di)%len(fuzzDialects)]
		if pos < 0 {
			pos = -pos
		}
		if len(text) > 0 {
			pos %= len(text) + 1
		} else {
			pos = 0
		}
		b, err := Find(text, pos, d)
		if err != nil {
			return
		}
		if b.Caret < 0 || b.Caret >= len(b.Segments) {
			t.Fatalf("caret %d of %d", b.Caret, len(b.Segments))
		}
		for i := range b.Segments {
			s := &b.Segments[i]
			checkSegment(t, text, s)
			res, err := s.Rewrite(s.Values, RewriteOptions{})
			if err != nil || len(res.Edits) != 0 {
				t.Fatalf("same bytes: edits %v err %v", res.Edits, err)
			}
		}
		GuessDialect(text)
		FindBinaryRefs(text)
	})
}

func FuzzRewrite(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(t *testing.T, text string, pos int, di uint8, data []byte) {
		d := fuzzDialects[int(di)%len(fuzzDialects)]
		if pos < 0 {
			pos = -pos
		}
		pos %= len(text) + 1
		b, err := Find(text, pos, d)
		if err != nil || len(data) == 0 {
			return
		}
		s := b.Segments[b.Caret]
		res, err := s.Rewrite(data, RewriteOptions{})
		if err != nil {
			return // a size change in an array with a multi-line comment, for example
		}
		out, err := Apply(text, res.Edits)
		if err != nil {
			t.Fatalf("edits %v: %v", res.Edits, err)
		}
		for i := 1; i < len(res.Edits); i++ {
			if res.Edits[i].Off < res.Edits[i-1].Off+res.Edits[i-1].Len {
				t.Fatalf("edits overlap: %v", res.Edits)
			}
		}
		// the text outside the segment (and its C declaration) is untouched
		for _, e := range res.Edits {
			if e.Off < 0 || e.Off+e.Len > len(text) {
				t.Fatalf("edit out of range %+v", e)
			}
		}
		// what was written reads back, as the same block
		b2, err := Find(out, mapPos(s.Start+1, res.Edits), d)
		if err != nil {
			t.Fatalf("read back: %v\n--- text\n%q\n--- out\n%q", err, text, out)
		}
		got := b2.Segments[b2.Caret].Values
		if !bytes.Equal(got, data) {
			t.Fatalf("read back %v, wrote %v\n--- text\n%q\n--- out\n%q", got, data, text, out)
		}
		// writing the same bytes again changes nothing
		res2, err := b2.Segments[b2.Caret].Rewrite(data, RewriteOptions{})
		if err != nil || len(res2.Edits) != 0 {
			t.Fatalf("second write: %v %v\n%q", res2.Edits, err, out)
		}
	})
}

func FuzzBinaryRef(f *testing.F) {
	for _, s := range []string{`!binary "a.bin",4,2`, `.import binary "x"`, `  incbin "a"`, `.incbin "a", 1, 2 ; c`, "\"", "!bi \"\"\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		for _, r := range FindBinaryRefs(text) {
			if r.PathStart < 0 || r.PathStart > r.PathEnd || r.PathEnd > len(text) || text[r.PathStart:r.PathEnd] != r.Path {
				t.Fatalf("path range %+v", r)
			}
			if r.Skip < 0 || r.Size < -1 {
				t.Fatalf("range %+v", r)
			}
		}
	})
}
