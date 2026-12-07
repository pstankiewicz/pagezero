package debuginfo

// testdata/oscar64/hello.dbj was written by hand after Compiler::WriteDbjFile
// and Linker::WriteDbjFile in the oscar64 source (see oscar64.go): the
// tests check the reader against the documented format, not against a file
// oscar64 wrote. It has a few oddities on purpose: an object whose end is
// before its start, a line of a file the project does not have, an
// "origins" list the reader does not use.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func oscarFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "oscar64", "hello.dbj"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestOscar64Debug(t *testing.T) {
	r := Resolver{Root: "/proj", Dir: "/proj", Exists: func(rel string) bool { return rel != "other/outside.c" }}
	in := parse(t, r, Oscar64Debug, oscarFixture(t))
	if len(in.Warnings) != 0 {
		t.Fatalf("warnings: %v", in.Warnings)
	}
	want := "080D-0816 src/main.c:10\n0816-0825 src/main.c:11\n0825-0834 src/main.c:12\n0834-083E src/main.c:6\n083E-0848 src/main.c:7\n"
	if got := dump(in); got != want {
		t.Errorf("line map\n%s--- want ---\n%s", got, want)
	}
	if got := in.AddrsOf("src/main.c", 7); len(got) != 1 || got[0] != (Range{0x083E, 0x0848}) {
		t.Errorf("AddrsOf 7: %v", got)
	}
	if in.AddrsOf("src/main.c", 1) != nil || in.AddrsOf("other/outside.c", 7) != nil {
		t.Error("lines of declarations or of files outside the project have code")
	}
	if len(in.Functions) != 2 || in.Functions[0] != (Function{"main", 2061, 2100, 0}) || in.Functions[1] != (Function{"bump", 2100, 2120, 0}) {
		t.Errorf("functions: %+v", in.Functions)
	}
	vars := map[string]Variable{}
	for _, v := range in.Variables {
		vars[v.Name] = v
	}
	if len(vars) != 2 || vars["counter"] != (Variable{Name: "counter", Addr: 2200, Size: 1}) || vars["total"] != (Variable{Name: "total", Addr: 2201, Size: 2}) {
		t.Errorf("variables: %+v", in.Variables)
	}
	ml := in.LocalsOf("main")
	if len(ml) != 2 {
		t.Fatalf("locals of main: %+v", ml)
	}
	if l := ml[0]; l.Name != "i" || l.Class != "stack" || !l.HasOffset || l.Offset != 4 || l.Size != 1 || l.HasAddr || !l.HasFrameReg || l.FrameReg != 2 {
		t.Errorf("i: %+v", l)
	}
	if l := ml[1]; l.Name != "tmp" || l.Class != "static" || !l.HasAddr || l.Addr != 2210 || l.Size != 2 {
		t.Errorf("tmp: %+v", l)
	}
	if l := in.LocalsOf("bump"); len(l) != 1 || l[0].Name != "n" || l[0].Class != "param" || !l[0].HasAddr || l[0].Addr != 27 {
		t.Errorf("locals of bump: %+v", l)
	}
	// "memory" gives one symbol per object, except the one with end < start
	var names []string
	for _, s := range in.Symbols() {
		names = append(names, s.Name)
	}
	if got := strings.Join(names, ","); got != "startup,main,bump,counter,total" {
		t.Errorf("symbols: %s", got)
	}
	if s, ok := in.Lookup("main"); !ok || s.Addr != 2061 || s.Size != 39 || s.Segment != "NATIVE_CODE" {
		t.Errorf("main: %+v", s)
	}
	if f, ok := in.FunctionAt(0x0840); !ok || f.Name != "bump" {
		t.Errorf("FunctionAt: %+v", f)
	}
}

func TestOscar64DebugWithWindowsPaths(t *testing.T) {
	// oscar64 does not escape file names: backslashes arrive raw and the file
	// is not valid JSON
	text := strings.ReplaceAll(oscarFixture(t), `"src/main.c"`, `"C:\proj\src\main.c"`)
	text = strings.ReplaceAll(text, `"src/inline.h"`, `"C:\proj\new\inline.h"`)
	in := parse(t, Resolver{Root: `C:\proj`, Dir: `C:\proj`, FoldCase: true}, Oscar64Debug, text)
	if len(in.Warnings) != 0 {
		t.Fatalf("warnings: %v", in.Warnings)
	}
	if rs := in.AddrsOf("src/main.c", 11); len(rs) != 1 || rs[0] != (Range{0x0816, 0x0825}) {
		t.Errorf("AddrsOf 11: %v (files %v)", rs, in.Files())
	}
	if l, ok := in.LineAt(0x083A); !ok || l.File != "src/main.c" || l.Line != 6 {
		t.Errorf("LineAt: %+v %v", l, ok)
	}
	// an escaped quote is still a quote
	in = parse(t, Resolver{Root: "/proj"}, Oscar64Debug, `{"functions": [{"name": "a\"b", "start": 10, "end": 20, "lines": []}]}`)
	if len(in.Functions) != 1 || in.Functions[0].Name != `a"b` {
		t.Errorf("functions: %+v", in.Functions)
	}
}

func TestOscar64DebugDamagedFiles(t *testing.T) {
	text := oscarFixture(t)
	// cut off in the middle of the first function: what was read stays
	cut := text[:strings.Index(text, `"origins"`)]
	b := NewBuilder(Resolver{Root: "/proj"})
	if err := b.Parse(Oscar64Debug, []byte(cut)); err != nil {
		t.Fatal(err)
	}
	in := b.Info()
	if len(in.Warnings) != 1 || !strings.Contains(in.Warnings[0], "oscar64") {
		t.Errorf("warnings: %v", in.Warnings)
	}
	if len(in.Symbols()) != 5 || len(in.Variables) != 2 {
		t.Errorf("what was before the cut is lost: %d symbols, %d variables", len(in.Symbols()), len(in.Variables))
	}
	for _, bad := range []string{"", "   ", "[]", "null", "{", `{"functions": 5}`, `{"functions": [1, "x", null, [], {}]}`,
		`{"functions": [{"name": "f", "start": -5, "end": 99999999999, "lines": [{"start": 1, "end": 2, "line": 99999999999}]}]}`,
		`{"functions": [{"name": "f", "start": 70000, "end": 70010}]}`, "\x00\xff{{{", `{"a": tru}`, `{"a": "unterminated`,
	} {
		b := NewBuilder(Resolver{Root: "/proj"})
		b.Parse(Oscar64Debug, []byte(bad))
		in := b.Info()
		if in.NumLines() != 0 || len(in.Functions) != 0 {
			t.Errorf("%q: %d lines, %d functions", bad, in.NumLines(), len(in.Functions))
		}
	}
}

func TestOscar64DebugPathological(t *testing.T) {
	inputs := []string{
		strings.Repeat("[", 1<<20),
		strings.Repeat(`{"a":`, 1<<18),
		`{"functions": [` + strings.Repeat(`{"name":"f","start":1,"end":2,"lines":[{"start":1,"end":2,"source":"a","line":1}]},`, 200000) + `{}]}`,
		`{"memory": [` + strings.Repeat(`{"name":"f","start":1,"end":2},`, 300000) + `{}]}`,
		strings.Repeat(`"`, 1<<20),
		strings.Repeat(`\"`, 1<<20),
		`{"x": "` + strings.Repeat(`\`, 1<<20),
		strings.Repeat("-", 1<<20),
		strings.Repeat("1,", 1<<20),
	}
	start := time.Now()
	for _, in := range inputs {
		b := NewBuilder(Resolver{Root: "/proj"})
		b.Parse(Oscar64Debug, []byte(in))
		b.Info()
	}
	limit := 5 * time.Second
	if raceEnabled {
		limit = 60 * time.Second // the race detector is 10 times slower, more when loaded
	}
	if d := time.Since(start); d > limit {
		t.Fatalf("pathological files took %s", d)
	}
}

// A function whose first line starts after its first byte has a prologue; the
// stack locals name the zero-page pointer they are relative to.
func TestOscar64DebugBody(t *testing.T) {
	r := Resolver{Root: "/proj", Dir: "/proj", Exists: func(string) bool { return true }}
	const src = `{"functions":[{"name":"rec","start":2222,"end":2380,"source":"/proj/m.c","line":3,
	"lines":[{"start":2290,"end":2380,"source":"/proj/m.c","line":9},{"start":2244,"end":2290,"source":"/proj/m.c","line":5}],
	"variables":[{"name":"n","start":12,"end":14,"base":35,"typeid":1},{"name":"loc","start":7,"end":9,"base":300,"enter":5,"leave":12,"typeid":1}]}]}`
	in := parse(t, r, Oscar64Debug, src)
	if len(in.Functions) != 1 || in.Functions[0].Body != 2244 {
		t.Fatalf("functions: %+v", in.Functions)
	}
	ls := in.LocalsOf("rec")
	if len(ls) != 2 || !ls[0].HasFrameReg || ls[0].FrameReg != 35 || ls[0].Offset != 12 {
		t.Errorf("locals: %+v", ls)
	}
	if ls[1].HasFrameReg {
		t.Errorf("a base outside zero page is used: %+v", ls[1])
	}
}
