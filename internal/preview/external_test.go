package preview

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debuginfo"
	"pagezero/internal/project"
	"pagezero/internal/toolchain"
)

const fakeC = "int main(void) {\n}\n"

func fakeCProvider(t *testing.T) C {
	t.Helper()
	p, _ := fakeTools(t)
	return C{Tools: ToolSource{Programs: func() toolchain.Programs { return p }}}
}

func cReq() Request {
	return Request{Entry: "src/main.c", Files: files{"src/main.c": fakeC}}
}

func instrTexts(l *Listing) []string {
	var out []string
	for _, r := range l.Rows {
		out = append(out, r.Text)
	}
	return out
}

// checkMainBump checks what every fake C compiler lets the preview show.
func checkMainBump(t *testing.T, l *Listing, lines [5]int, labels bool) {
	t.Helper()
	if l.Errors != 0 {
		t.Fatalf("errors: %v", l.Diags)
	}
	if len(l.Funcs) != 2 || l.Funcs[0].Name != "main" || l.Funcs[0].Bytes != 39 || l.Funcs[0].Addr != 0x080d ||
		l.Funcs[1].Name != "bump" || l.Funcs[1].Bytes != 20 {
		t.Fatalf("funcs: %+v", l.Funcs)
	}
	var instrs int
	for _, r := range l.Rows {
		if r.Kind == KindInstr {
			instrs++
			if r.Cycles == 0 || r.Size == 0 || len(r.Bytes) != r.Size {
				t.Errorf("row %+v", r)
			}
		}
	}
	// 5+3 instructions in main (LDX LDA STA INX INX INX BNE JSR, 9 NOPs,
	// 14 NOPs, RTS) and 4+2+9+1 in bump.
	if instrs != 8+9+14+1+4+2+9+1 {
		t.Errorf("%d instructions: %v", instrs, instrTexts(l))
	}
	// Line 11 is INX, BNE, JSR and the NOPs up to $0825.
	spans := l.RowsOfLine("src/main.c", lines[1])
	if len(spans) == 0 {
		t.Fatalf("line %d has no rows", lines[1])
	}
	s := SumLines(l, "src/main.c", lines[1], lines[1])
	if s.Bytes != 15 {
		t.Errorf("line %d: %d bytes", lines[1], s.Bytes)
	}
	if got := SumLines(l, "src/main.c", lines[3], lines[3]).Bytes; got != 10 {
		t.Errorf("line %d: %d bytes", lines[3], got)
	}
	// The call to bump names it, the loop target is a label.
	var haveJSR, haveBNE, haveLabel bool
	for _, r := range l.Rows {
		switch {
		case r.Text == "JSR bump" || r.Text == "JSR _bump":
			haveJSR = true
		case strings.HasPrefix(r.Text, "BNE ") && labels && (r.Text == "BNE .L0816" || r.Text == "BNE L0001"):
			haveBNE = true
		case r.Kind == KindHeader && (r.Text == ".L0816:" || r.Text == "L0001:"):
			haveLabel = true
		}
	}
	if !haveJSR || (labels && (!haveBNE || !haveLabel)) {
		t.Errorf("labels: jsr %v bne %v label %v\n%v", haveJSR, haveBNE, haveLabel, instrTexts(l))
	}
	if l.Funcs[0].MinCycles == 0 || l.Funcs[0].MaxCycles < l.Funcs[0].MinCycles {
		t.Errorf("cycles: %+v", l.Funcs[0])
	}
	if first, ok := l.FirstRowOfLine("src/main.c", lines[0]); !ok || l.Rows[first].Text != "main:" && l.Rows[first].Text != "_main:" {
		t.Errorf("first row of line %d: %v %+v", lines[0], ok, l.Rows[first])
	}
}

func TestCProviderOscar64(t *testing.T) {
	c := fakeCProvider(t)
	l, err := c.BuildWith(context.Background(), cReq(), toolchain.Oscar64)
	if err != nil {
		t.Fatal(err)
	}
	checkMainBump(t, l, [5]int{10, 11, 12, 5, 6}, true)
	if l.Start != 0x0801 || l.SummaryBytes != 0x0850-0x0801 {
		t.Errorf("image: %#x %d", l.Start, l.SummaryBytes)
	}
}

func TestCProviderLLVMMOS(t *testing.T) {
	c := fakeCProvider(t)
	l, err := c.BuildWith(context.Background(), cReq(), toolchain.LLVMMOS)
	if err != nil {
		t.Fatal(err)
	}
	// The ELF of elftest has main on lines 10 to 12 and bump on 5 and 6.
	checkMainBump(t, l, [5]int{10, 11, 12, 5, 6}, true)
}

func TestCProviderCC65(t *testing.T) {
	c := fakeCProvider(t)
	l, err := c.BuildWith(context.Background(), cReq(), toolchain.CC65)
	if err != nil {
		t.Fatal(err)
	}
	// cc65 keeps its own label for the loop target.
	checkMainBump(t, l, [5]int{10, 11, 12, 5, 6}, true)
	if l.Tool != "cc65" || l.Optimize != "default" {
		t.Errorf("tool %q optimize %q", l.Tool, l.Optimize)
	}
	req := cReq()
	req.Options = map[string]string{"optimize": "size"}
	if l, err = c.BuildWith(context.Background(), req, toolchain.CC65); err != nil || l.Optimize != "size" {
		t.Errorf("optimize of a size build: %v %v", err, l)
	}
	req.Options = map[string]string{"optimize": "-O3; rm -rf /"}
	if l, err = c.BuildWith(context.Background(), req, toolchain.CC65); err != nil || l.Optimize != "default" {
		t.Errorf("optimize of a bad choice: %v %v", err, l)
	}
}

func TestCProviderFailureMapsDiagnostics(t *testing.T) {
	c := fakeCProvider(t)
	t.Setenv("FAKE_FAIL", "1")
	for _, k := range []toolchain.Kind{toolchain.CC65, toolchain.Oscar64, toolchain.LLVMMOS} {
		l, err := c.BuildWith(context.Background(), cReq(), k)
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		if l.Errors != 1 || len(l.Rows) != 0 || len(l.Diags) != 1 || !strings.HasPrefix(l.Diags[0], "src/main.c:3: ") {
			t.Errorf("%s: %+v", k, l)
		}
	}
}

func TestCProviderMissingTool(t *testing.T) {
	c := C{Tools: ToolSource{Programs: func() toolchain.Programs { return toolchain.Programs{} }}}
	for _, k := range []toolchain.Kind{toolchain.CC65, toolchain.Oscar64, toolchain.LLVMMOS} {
		_, err := c.BuildWith(context.Background(), cReq(), k)
		var mt *MissingTool
		if !errors.Is(err, ErrNoTool) || !errors.As(err, &mt) || mt.Tool != string(k) {
			t.Errorf("%s: %v", k, err)
		}
	}
	if _, err := (C{}).Build(context.Background(), cReq()); !errors.Is(err, ErrNoTool) {
		t.Errorf("no settings: %v", err)
	}
	if got := len((C{}).Available()); got != 0 {
		t.Errorf("available %d", got)
	}
}

func TestCProviderMissingPart(t *testing.T) {
	cases := []struct {
		name string
		p    toolchain.Programs
		want toolchain.Part
	}{
		{"program", toolchain.Programs{}, toolchain.PartTool},
		{"binutils", toolchain.Programs{CC65: "/x/cc65"}, toolchain.PartBinutils},
		{"home", toolchain.Programs{CC65: "/x/cc65", Ca65: "/x/ca65", Ld65: "/x/ld65"}, toolchain.PartHome},
	}
	for _, c := range cases {
		p := c.p
		prov := C{Tools: ToolSource{Programs: func() toolchain.Programs { return p }}}
		_, err := prov.BuildWith(context.Background(), cReq(), toolchain.CC65)
		var mt *MissingTool
		if !errors.As(err, &mt) || mt.Part != c.want || mt.Hint == "" {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestCProviderPick(t *testing.T) {
	c := fakeCProvider(t)
	if k := c.Pick(Request{Options: map[string]string{"compiler": "oscar64"}}); k != toolchain.Oscar64 {
		t.Errorf("pick %s", k)
	}
	if k := c.Pick(Request{}); k != toolchain.CC65 {
		t.Errorf("default %s", k) // the first installed, in the toolchain's order
	}
	if k := c.Pick(Request{Options: map[string]string{"compiler": "gcc; rm -rf /"}}); k != toolchain.CC65 {
		t.Errorf("garbage %s", k)
	}
	if !c.Handles("a/b/MAIN.C") || c.Handles("a.cpp") || c.Handles("a.h") || c.Handles("a.p8") {
		t.Error("Handles")
	}
	if !c.External() || !(Prog8{}).External() || (Prog8{}).Handles("x.c") || !(Prog8{}).Handles("x.p8") {
		t.Error("External/Handles")
	}
}

func TestCProviderTimeoutAndCancel(t *testing.T) {
	p, _ := fakeTools(t)
	t.Setenv("FAKE_SLEEP", "1")
	c := C{Tools: ToolSource{Programs: func() toolchain.Programs { return p }, Timeout: 300 * time.Millisecond}}
	start := time.Now()
	_, err := c.BuildWith(context.Background(), cReq(), toolchain.Oscar64)
	if !errors.Is(err, toolchain.ErrTimeout) {
		t.Fatalf("timeout: %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("the tool was not stopped: %v", time.Since(start))
	}

	c.Tools.Timeout = time.Minute
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	start = time.Now()
	_, err = c.BuildWith(ctx, cReq(), toolchain.Oscar64)
	if !errors.Is(err, context.Canceled) || time.Since(start) > 10*time.Second {
		t.Fatalf("cancel: %v after %v", err, time.Since(start))
	}
	// A context that is done before the start starts nothing.
	if _, err := c.BuildWith(ctx, cReq(), toolchain.Oscar64); !errors.Is(err, context.Canceled) {
		t.Errorf("done: %v", err)
	}
}

func TestCProviderOversizedOutput(t *testing.T) {
	c := fakeCProvider(t)
	t.Setenv("FAKE_NOISE", "1") // 4 MB on stderr, then success
	l, err := c.BuildWith(context.Background(), cReq(), toolchain.Oscar64)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Diags) > MaxDiags || l.Errors != 0 || len(l.Rows) == 0 {
		t.Errorf("diags %d errors %d rows %d", len(l.Diags), l.Errors, len(l.Rows))
	}
	t.Setenv("FAKE_FAIL", "1") // 4 MB, then an error
	l, err = c.BuildWith(context.Background(), cReq(), toolchain.Oscar64)
	if err != nil || l.Errors == 0 || len(l.Rows) != 0 {
		t.Errorf("failed run: %v %+v", err, l)
	}
}

func TestCProviderGarbledOutput(t *testing.T) {
	c := fakeCProvider(t)
	// A debug file that is not JSON: no rows, a warning, no error.
	for _, junk := range []string{"{{{{", "\x01\x02\xff", `{"functions": 5, "memory": "x"}`, strings.Repeat("[", 5000)} {
		t.Setenv("FAKE_DBJ", junk)
		l, err := c.BuildWith(context.Background(), cReq(), toolchain.Oscar64)
		if err != nil || len(l.Rows) != 0 || l.Errors != 0 {
			t.Errorf("%q: %v %+v", junk, err, l)
		}
	}
	t.Setenv("FAKE_DBJ", "")
	// A program that is too short or too big.
	for _, v := range []string{"short", "huge"} {
		t.Setenv("FAKE_PRG", v)
		if _, err := c.BuildWith(context.Background(), cReq(), toolchain.Oscar64); !errors.Is(err, ErrNoProgram) {
			t.Errorf("prg %s: %v", v, err)
		}
	}
	// A program that does not hold the code the debug file points at: the
	// windows are clipped to it.
	t.Setenv("FAKE_PRG", "\x0d\x08\xea\xea\xea")
	l, err := c.BuildWith(context.Background(), cReq(), toolchain.Oscar64)
	if err != nil || len(l.Rows) == 0 || l.Rows[len(l.Rows)-1].Addr > 0x0810 {
		t.Errorf("clipped: %v %+v", err, l)
	}
	// An ELF without DWARF: nothing to map.
	t.Setenv("FAKE_PRG", "")
	t.Setenv("FAKE_NODWARF", "1")
	l, err = c.BuildWith(context.Background(), cReq(), toolchain.LLVMMOS)
	if err != nil || len(l.Rows) != 0 {
		t.Errorf("no dwarf: %v %+v", err, l)
	}
}

func TestCProviderLeavesNothingBehind(t *testing.T) {
	c := fakeCProvider(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	for _, fail := range []string{"", "1"} {
		t.Setenv("FAKE_FAIL", fail)
		if _, err := c.BuildWith(context.Background(), cReq(), toolchain.Oscar64); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FAKE_FAIL", "")
	t.Setenv("FAKE_SLEEP", "1")
	c.Tools.Timeout = 200 * time.Millisecond
	_, _ = c.BuildWith(context.Background(), cReq(), toolchain.Oscar64)
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Errorf("left in the temp folder: %v", ents)
	}
}

func TestCProviderTooLargeEntry(t *testing.T) {
	c := fakeCProvider(t)
	req := Request{Entry: "src/main.c", Files: files{"src/main.c": strings.Repeat("x", MaxSource+1)}}
	if _, err := c.BuildWith(context.Background(), req, toolchain.Oscar64); !errors.Is(err, ErrTooLarge) {
		t.Errorf("%v", err)
	}
	req.Files = nil
	if _, err := c.BuildWith(context.Background(), req, toolchain.Oscar64); err == nil {
		t.Error("no files")
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"src/main.c":                   "main.c",
		`src\my game.c`:                "my_game.c",
		"-rf.c":                        "_rf.c",
		"":                             "source.c",
		"a/b/../../etc/x.c":            "x.c",
		"naïve.c":                      "na__ve.c",
		strings.Repeat("a", 90) + ".c": strings.Repeat("a", 40) + ".c",
	} {
		if got := safeName(in, ".c"); got != want {
			t.Errorf("safeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestConfinedDirAndIncludes(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"src", "inc", "src/deep"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil && runtime.GOOS != "windows" {
		t.Skipf("no symlinks: %v", err)
	}
	for rel, ok := range map[string]bool{
		".": true, "src": true, "src/deep": true, "inc": true,
		"../x": false, "src/../../x": false, "/etc": false, `C:\Windows`: false, "nope": false,
		"escape": false, "src/main.c": false,
	} {
		if _, got := confinedDir(root, rel); got != ok {
			t.Errorf("confinedDir(%q) = %v, want %v", rel, got, ok)
		}
	}
	req := Request{Entry: "src/deep/main.c", Options: map[string]string{
		"root": root, "include": "inc\n../evil\nescape\n\n src \n" + strings.Repeat("inc\n", 100),
	}}
	got := includeDirs(req)
	if len(got) < 3 || len(got) > 34 {
		t.Fatalf("includeDirs: %v", got)
	}
	for _, d := range got {
		if strings.Contains(d, "evil") || strings.HasPrefix(d, outside) {
			t.Errorf("escaped: %s", d)
		}
	}
	// No root: nothing.
	if got := includeDirs(Request{Entry: "src/main.c"}); len(got) != 0 {
		t.Errorf("without root: %v", got)
	}
	if got := includeDirs(Request{Entry: "../../x.c", Options: map[string]string{"root": root}}); len(got) != 0 {
		t.Errorf("entry outside: %v", got)
	}
}

// ---- windows and rows ----

func buildInfo(t *testing.T, lines []debuginfo.Line, funcs bool) *debuginfo.Info {
	t.Helper()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/w"})
	for _, l := range lines {
		b.AddLine(l)
	}
	return b.Info()
}

func TestCodeWindowsPathological(t *testing.T) {
	info := buildInfo(t, []debuginfo.Line{
		{File: "/w/a.c", Line: 1, Start: 0x1000, End: 0x1010},
		{File: "/w/a.c", Line: 2, Start: 0x1008, End: 0x1020}, // overlaps
		{File: "/w/a.c", Line: 3, Start: 0x1020, End: 0x1030}, // adjacent
		{File: "/w/a.c", Line: 4, Start: 0x2000, End: 0x2000}, // empty
		{File: "/w/a.c", Line: 5, Start: 0x3000, End: 0xFFFF}, // huge
		{File: "/w/a.c", Line: 6, Start: 0x0100, End: 0x0200}, // before the program
		{File: "/w/a.c", Line: 7, Start: 0xF000, End: 0x10000},
		{File: "/w/b.c", Line: 1, Start: 0x1800, End: 0x1810}, // another file
		{File: "/w/a.c", Line: 8, Start: 0x1900, End: 0x1910, Data: true},
	}, false)
	ws := codeWindows(info, "a.c", 0x1000, 0x8000)
	if len(ws) != 2 {
		t.Fatalf("windows: %+v", ws)
	}
	if ws[0].start != 0x1000 || ws[0].end != 0x1030 {
		t.Errorf("merged: %+v", ws[0])
	}
	if ws[1].start != 0x3000 || ws[1].end-ws[1].start != maxWindow {
		t.Errorf("clipped: %+v", ws[1])
	}
	if got := codeWindows(info, "none.c", 0, 0x10000); len(got) != 0 {
		t.Errorf("other file: %+v", got)
	}
	if got := codeWindows(info, "a.c", 0x5000, 0x5000); len(got) != 0 {
		t.Errorf("empty program: %+v", got)
	}
}

func TestSymNameSkipsLinkerConstants(t *testing.T) {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/w"})
	b.AddSymbol(debuginfo.Symbol{Name: "__HEADER_FILEOFFS__", Addr: 2})
	b.AddSymbol(debuginfo.Symbol{Name: "sp", Addr: 2})
	b.AddSymbol(debuginfo.Symbol{Name: "__ONLY__", Addr: 3})
	in := b.Info()
	if n, ok := symName(in, 2); !ok || n != "sp" {
		t.Errorf("2: %q %v", n, ok)
	}
	if _, ok := symName(in, 3); ok {
		t.Error("3")
	}
	if _, ok := symName(in, 4); ok {
		t.Error("4")
	}
}

func TestListingCapRows(t *testing.T) {
	// A debug file that maps 16 KB of code to one line: the listing keeps its
	// row cap and says so.
	info := buildInfo(t, []debuginfo.Line{{File: "/w/a.c", Line: 1, Start: 0x1000, End: 0x5000}}, false)
	mem := make([]byte, 0x6000)
	for i := range mem {
		mem[i] = 0xEA
	}
	l := &Listing{}
	if err := fillListing(context.Background(), l, info, 0x1000, mem[:0x4000], "a.c", "a.c"); err != nil {
		t.Fatal(err)
	}
	if len(l.Rows) != 0x4000 || l.Truncated {
		t.Errorf("rows %d truncated %v", len(l.Rows), l.Truncated)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := fillListing(ctx, &Listing{}, info, 0x1000, mem[:0x4000], "a.c", "a.c"); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
}

func TestPathsAreProjectRelativeOnWindows(t *testing.T) {
	// A Windows-style tool path resolves lexically: no drive letters leak.
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "C:/Users/x/pagezero-preview-1", Dir: "C:/Users/x/pagezero-preview-1/src", FoldCase: true})
	b.AddLine(debuginfo.Line{File: `C:\Users\X\pagezero-preview-1\src\main.c`, Line: 3, Start: 0x1000, End: 0x1004})
	b.AddLine(debuginfo.Line{File: `main.c`, Line: 4, Start: 0x1004, End: 0x1008})
	b.AddLine(debuginfo.Line{File: `C:\Windows\x.c`, Line: 4, Start: 0x1008, End: 0x100c})
	in := b.Info()
	for _, w := range codeWindows(in, "src/main.c", 0, 0x10000) {
		if w.start != 0x1000 || w.end != 0x1008 {
			t.Errorf("window %+v", w)
		}
	}
	_ = project.FoldCase
}
