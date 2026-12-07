package debuginfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checkInfo verifies the invariants every Info must have, whatever the input.
func checkInfo(t *testing.T, in *Info) {
	t.Helper()
	prev := uint32(0)
	for i, s := range in.spans {
		if s.start >= s.end || s.end > 0x10000 || s.start < prev {
			t.Fatalf("span %d %+v breaks the order (prev end %x)", i, s, prev)
		}
		prev = s.end
		if int(s.ent) >= len(in.ents) {
			t.Fatalf("span %d points past the entries", i)
		}
		e := in.ents[s.ent]
		if int(e.file) >= len(in.files) || e.line < 1 || e.start >= e.end || e.end > 0x10000 {
			t.Fatalf("bad entry %+v", e)
		}
		if s.start < e.start || s.end > e.end {
			t.Fatalf("span %+v outside its entry %+v", s, e)
		}
		a := uint16(s.start)
		if l, ok := in.LineAt(a); !ok || l.File != in.files[e.file] || l.Line != int(e.line) {
			t.Fatalf("LineAt(%04X) = %+v %v, span %+v", a, l, ok, s)
		}
		if len(in.AddrsOf(in.files[e.file], int(e.line))) == 0 {
			t.Fatalf("AddrsOf lost %s:%d", in.files[e.file], e.line)
		}
	}
	for _, f := range in.files {
		if f == "" || strings.HasPrefix(f, "/") || strings.Contains(f, `\`) {
			t.Fatalf("bad file name %q", f)
		}
		for _, el := range strings.Split(f, "/") {
			if el == "" || el == "." || el == ".." {
				t.Fatalf("bad file name %q", f)
			}
		}
	}
	for i := 1; i < len(in.syms); i++ {
		if in.syms[i-1].Addr > in.syms[i].Addr {
			t.Fatal("symbols out of order")
		}
	}
	for _, s := range in.syms {
		if s.Name == "" || len(s.Name) > maxName {
			t.Fatalf("bad symbol %+v", s)
		}
		if _, off, ok := in.Symbol(s.Addr); !ok || off != 0 {
			t.Fatalf("Symbol(%04X) offset %d", s.Addr, off)
		}
		if _, ok := in.Lookup(s.Name); !ok {
			t.Fatalf("Lookup(%q) failed", s.Name)
		}
	}
	for _, sg := range in.segs {
		if sg.Start >= 0x10000 || sg.Start+sg.Size > 0x10000 {
			t.Fatalf("bad segment %+v", sg)
		}
	}
	in.LineAt(0)
	in.LineAt(0xFFFF)
	in.SegmentAt(0xFFFF)
	in.FunctionAt(0xFFFF)
	in.Symbol(0xFFFF)
}

func seed(f *testing.F, names ...string) {
	for _, n := range names {
		if data, err := os.ReadFile(filepath.Join("testdata", "real", n)); err == nil {
			f.Add(data)
		}
	}
}

func fuzzFormat(f *testing.F, format Format, seeds ...string) {
	seed(f, seeds...)
	f.Fuzz(func(t *testing.T, data []byte) {
		b := NewBuilder(Resolver{Root: "/proj", Dir: "/proj/src", FoldCase: true})
		if err := b.Parse(format, data); err != nil {
			t.Fatal(err)
		}
		checkInfo(t, b.Info())
	})
}

func FuzzACMEReport(f *testing.F) {
	f.Add([]byte(acmeReport))
	fuzzFormat(f, ACMEReport, "m.lst")
}

func FuzzTass64Listing(f *testing.F) {
	f.Add([]byte(tassListing))
	fuzzFormat(f, Tass64Listing, "t.lst")
}

func FuzzVICELabels(f *testing.F) {
	f.Add([]byte("al C:0816 .sub\nal 80d .start\nal 000810 .loop\n"))
	fuzzFormat(f, VICELabels, "m.vs", "t.vs", "m.lbl")
}

func FuzzLd65DbgFile(f *testing.F) {
	f.Add([]byte(ld65Small))
	fuzzFormat(f, Ld65DbgFile, "m.dbg")
}

func FuzzKickDebugDump(f *testing.F) {
	f.Add([]byte(kickDump))
	fuzzFormat(f, KickDebugDump)
}

func FuzzResolve(f *testing.F) {
	for _, s := range []string{"a.asm", `..\x`, `C:\proj\a.asm`, "/proj/a", "//srv/x", "a/../../b", "C:"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		for _, r := range []Resolver{
			{Root: "/proj", Dir: "/proj/src"},
			{Root: `C:\proj`, FoldCase: true},
			{Root: `\\srv\share\proj`, FoldCase: true},
		} {
			rel, ok := r.Resolve(raw)
			if !ok {
				continue
			}
			if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, `\`) {
				t.Fatalf("Resolve(%q) = %q", raw, rel)
			}
			for _, el := range strings.Split(rel, "/") {
				if el == "" || el == "." || el == ".." {
					t.Fatalf("Resolve(%q) = %q has element %q", raw, rel, el)
				}
			}
		}
	})
}
