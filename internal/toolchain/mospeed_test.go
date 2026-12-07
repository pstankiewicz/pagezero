package toolchain

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMoSpeedOption(t *testing.T) {
	good := map[string]string{
		"nlangopt=false":                "-nlangopt=false",
		"/FloatOpt=TRUE":                "-floatopt=true",
		"-compactlevel=4":               "-compactlevel=4",
		"compactlevel=0":                "-compactlevel=0",
		"progstart=$C000":               "-progstart=$C000",
		"varend=40960":                  "-varend=40960",
		"forcedints=a,b%,p()":           "-forcedints=a,b%,p()",
		"forcedints=ALL!":               "-forcedints=ALL!",
		"memhole=$c000-$cfff":           "-memhole=$c000-$cfff",
		"memhole=2048-4095,$c000-$cfff": "-memhole=2048-4095,$c000-$cfff",
	}
	for in, want := range good {
		got, ok := MoSpeedOption(in)
		if !ok || got != want {
			t.Errorf("MoSpeedOption(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	bad := []string{
		"", "target=x.prg", "vice=/bin/sh", "deploy=1.2.3.4", "specops=/etc/passwd", "symboltable=x",
		"platform=x16", "generatesrc=true", "multipart=true", "compression=true", "addressheader=false",
		"nlangopt", "nlangopt=maybe", "nlangopt=true=1", "compactlevel=100", "compactlevel=x",
		"progstart=70000", "progstart=$12345", "progstart=-1", "forcedints=", "forcedints=a;b",
		"forcedints=a b", "memhole=1-2-3", "memhole=1", "memhole=1-x", "unknown=true", "?=1",
		"memhole=" + strings.Repeat("1-2,", 20), "forcedints=" + strings.Repeat("a", 300),
	}
	for _, in := range bad {
		if got, ok := MoSpeedOption(in); ok {
			t.Errorf("MoSpeedOption(%q) = %q, want refused", in, got)
		}
	}
}

func absPath(p string) string {
	if filepath.Separator == '\\' {
		return `C:\` + strings.ReplaceAll(p, "/", `\`)
	}
	return "/" + p
}

func TestPlanMoSpeed(t *testing.T) {
	tools := MoSpeedTools{Jar: absPath("tools/basicv2.jar"), Java: absPath("jdk/bin/java")}
	req := MoSpeedRequest{
		Source: absPath("p/src/main.bas"), Output: absPath("p/build/main.prg"),
		Args: []string{"nlangopt=false", "compactlevel=4"}, GenerateSrc: true,
	}
	plan, files, err := PlanMoSpeed(req, tools)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 1 || plan.Kind != MoSpeed {
		t.Fatalf("plan = %+v", plan)
	}
	c := plan.Steps[0]
	want := []string{"-Xmx768m", "-Djava.awt.headless=true", "-cp", tools.Jar, MoSpeedMainClass,
		"-nlangopt=false", "-compactlevel=4", "-generatesrc=true", "-target=main.prg", req.Source}
	if strings.Join(c.Args, "|") != strings.Join(want, "|") {
		t.Errorf("args = %q\nwant   %q", c.Args, want)
	}
	if c.Path != tools.Java || c.Dir != filepath.Dir(req.Output) {
		t.Errorf("path %q dir %q", c.Path, c.Dir)
	}
	if files.NL != req.Output+".nl" || files.DBG != req.Output+".dbg" {
		t.Errorf("files = %+v", files)
	}
	req.GenerateSrc = false
	plan, _, _ = PlanMoSpeed(req, tools)
	if strings.Contains(strings.Join(plan.Steps[0].Args, " "), "generatesrc") {
		t.Error("generatesrc given when not asked for")
	}
}

func TestPlanMoSpeedRefuses(t *testing.T) {
	tools := MoSpeedTools{Jar: absPath("j.jar"), Java: absPath("java")}
	ok := MoSpeedRequest{Source: absPath("p/a.bas"), Output: absPath("p/build/a.prg")}
	cases := map[string]func(*MoSpeedRequest, *MoSpeedTools){
		"relative source": func(r *MoSpeedRequest, _ *MoSpeedTools) { r.Source = "a.bas" },
		"relative output": func(r *MoSpeedRequest, _ *MoSpeedTools) { r.Output = "a.prg" },
		"equals in name":  func(r *MoSpeedRequest, _ *MoSpeedTools) { r.Output = absPath("p/build/a=b.prg") },
		"option as name":  func(r *MoSpeedRequest, _ *MoSpeedTools) { r.Output = absPath("p/build/-a.prg") },
		"option source":   func(r *MoSpeedRequest, _ *MoSpeedTools) { r.Source = absPath("p/-a.bas") },
		"bad option":      func(r *MoSpeedRequest, _ *MoSpeedTools) { r.Args = []string{"vice=x"} },
		"no jar":          func(_ *MoSpeedRequest, t *MoSpeedTools) { t.Jar = "" },
		"no java":         func(_ *MoSpeedRequest, t *MoSpeedTools) { t.Java = "" },
	}
	for name, mod := range cases {
		r, tl := ok, tools
		mod(&r, &tl)
		if _, _, err := PlanMoSpeed(r, tl); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestBasicLines(t *testing.T) {
	src := "10 print \"a\"\r\n  20 goto 10\r\n\r\nrem x\n20 dup\n30 end"
	b := NewBasicLines("src/m.bas", []byte(src))
	for n, want := range map[int]int{10: 1, 20: 2, 30: 6} {
		if l, ok := b.Line(n); !ok || l != want {
			t.Errorf("Line(%d) = %d, %v; want %d", n, l, ok, want)
		}
	}
	if _, ok := b.Line(99); ok {
		t.Error("line 99 found")
	}
	if b.Text(20) != "goto 10" {
		t.Errorf("Text(20) = %q", b.Text(20))
	}
	var nilLines *BasicLines
	if _, ok := nilLines.Line(1); ok {
		t.Error("nil lines found a line")
	}
	// A label source is numbered by MOSpeed from 100 in steps of 10, over the
	// lines that are not empty and do not start with "!".
	l := NewBasicLines("x", []byte("loop:\n\n! note\n print 1\r\ngoto loop"))
	for n, want := range map[int]int{100: 1, 110: 4, 120: 5} {
		if got, ok := l.Line(n); !ok || got != want {
			t.Errorf("label source: Line(%d) = %d, %v; want %d", n, got, ok, want)
		}
	}
	if _, ok := l.Line(10); ok {
		t.Error("label source has line 10")
	}
}

func TestMoSpeedParse(t *testing.T) {
	lines := NewBasicLines("src/m.bas", []byte("10 print\n20 goto 10\n30 for i=1\n"))
	out := "*** MOSpeed - a Commodore BASIC V2 cross compiler\r\n(w) by EgonOlsen\r\n" +
		"Compiling m.bas...\r\nChecking source file...\r\n**\r\n" +
		"Error in line 30: Syntax error: 30 for i=1\r\n" +
		"\r\n!!! Error compiling BASIC program: Error in line 30: Syntax error: 30 for i=1\r\n" +
		"Caused by: NEXT without FOR\r\n" +
		"\r\n!!! Error compiling: Unknown term: x\r\nError at: 20 goto 10\r\n" +
		"WARNING: Compiled program's length exceeds memory limit: 50000>40960\r\n" +
		"\r\nREADY.\r\n"
	ds := MoSpeedParse(out, lines)
	if len(ds) != 3 {
		t.Fatalf("got %d diagnostics: %+v", len(ds), ds)
	}
	if d := ds[0]; d.File != "src/m.bas" || d.Line != 3 || d.Severity != Error ||
		d.Message != "Syntax error: 30 for i=1 (NEXT without FOR)" || d.Tool != "mospeed" {
		t.Errorf("ds[0] = %+v", d)
	}
	if d := ds[1]; d.File != "src/m.bas" || d.Line != 2 || d.Message != "Unknown term: x" {
		t.Errorf("ds[1] = %+v", d)
	}
	if d := ds[2]; d.Severity != Warning || d.Line != 0 {
		t.Errorf("ds[2] = %+v", d)
	}
}

func TestMoSpeedParseUnmapped(t *testing.T) {
	lines := NewBasicLines("m.bas", []byte("loop:\n"))
	ds := MoSpeedParse("!!! Error compiling BASIC program: Error in line 40: Syntax error\n", lines)
	if len(ds) != 1 || ds[0].Line != 0 || !strings.HasPrefix(ds[0].Message, "BASIC line 40: ") {
		t.Fatalf("got %+v", ds)
	}
	ds = MoSpeedParse("!!! Error compiling BASIC program: Error in line ??: boom\n", nil)
	if len(ds) != 1 || ds[0].Message != "boom" {
		t.Fatalf("got %+v", ds)
	}
	ds = MoSpeedParse("Failed to load source file (x.bas): nope\nException in thread \"main\" java.lang.OutOfMemoryError\n", nil)
	if len(ds) != 2 || ds[0].Severity != Error {
		t.Fatalf("got %+v", ds)
	}
}

func TestMoSpeedParseCaps(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		b.WriteString("!!! Error compiling: problem " + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + string(rune('0'+i%10)) + "\n")
		b.WriteString("Error in line " + strings.Repeat("9", 30) + ": huge " + strings.Repeat("z", i%50) + "\n")
	}
	b.WriteString("!!! Error compiling: " + strings.Repeat("y", 1<<16) + "\n") // line too long: dropped
	ds := MoSpeedParse(b.String(), nil)
	if len(ds) > maxDiagnostics {
		t.Errorf("%d diagnostics, cap %d", len(ds), maxDiagnostics)
	}
	for _, d := range ds {
		if len(d.Message) > maxMessageLen+40 {
			t.Fatalf("message of %d bytes", len(d.Message))
		}
	}
	ds = MoSpeedParse("!!! Error compiling: bad\x1b[31m\x00 text\n", nil)
	if len(ds) != 1 || strings.ContainsAny(ds[0].Message, "\x1b\x00") {
		t.Errorf("got %+v", ds)
	}
}

func TestBasicLinesLinear(t *testing.T) {
	src := strings.Repeat(" ", 1<<20) + "\n" + strings.Repeat("1", 1<<20) + "\n" + strings.Repeat("10 x\n", 100000)
	b := NewBasicLines("m.bas", []byte(src))
	if _, ok := b.Line(10); !ok {
		t.Error("line 10 missing")
	}
}

func TestMoSpeedBlocks(t *testing.T) {
	dbg := "1\t.$818\tPROGRAMSTART:\n2\t.$818\tJSR START\n3\t.$81b\tLINE_0:\n4\t.$81b\tLINE_10:\n5\t.$81b\tLDA #$01\n" +
		"6\t.$81d\tLINE_20: STA $D020\r\n7\t.$820\tLINE_30:\n8\t.$820\tFORLOOP0:\n9\t.$820\tJMP LINE_10\n10\t.$823\tJSR END\n11\t.$826\tRTS\n12\t.$827\tSTART:\n13\t.$827\tNOP\n"
	got := MoSpeedBlocks(ParseMoSpeedDbg([]byte(dbg)))
	want := []MoSpeedBlock{{10, 0x81b, 0x81d}, {20, 0x81d, 0x820}, {30, 0x820, 0x827}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("block %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	// No labels, no blocks; a listing that ends inside the last block still closes it.
	if b := MoSpeedBlocks(ParseMoSpeedDbg([]byte("1\t.$800\tNOP\n"))); b != nil {
		t.Errorf("%+v", b)
	}
	b := MoSpeedBlocks([]MoSpeedEntry{{Addr: 0x800, Text: "LINE_5:"}, {Addr: 0x800, Text: "NOP"}})
	if len(b) != 1 || b[0].End != 0x801 {
		t.Errorf("%+v", b)
	}
	// A huge run after the last label is bounded.
	es := []MoSpeedEntry{{Addr: 0x800, Text: "LINE_5:"}}
	for i := 0; i < 20000; i++ {
		es = append(es, MoSpeedEntry{Addr: 0x801 + i%1000, Text: "NOP"})
	}
	if b := MoSpeedBlocks(es); len(b) > 1 {
		t.Errorf("%d blocks", len(b))
	}
}

func TestBasicLinesJumps(t *testing.T) {
	src := "10 print \"goto 99\": goto 20\r\n" +
		"20 on x gosub 30, 40 ,50: if a then 60 else 70\r\n" +
		"30 rem goto 99\r\n" +
		"40 data 1,goto 99,3: run 10\r\n" +
		"50 GOTO 10: gO   tO 11: list 20: go to12\r\n" +
		"60 THEN10\r\n" +
		"70 x=a*5: y=run\r\n"
	b := NewBasicLines("m.bas", []byte(src))
	want := map[int][]int{
		20: {1, 5}, 30: {2}, 40: {2}, 50: {2}, 60: {2}, 10: {4, 5, 6}, 11: {5}, 12: {5},
	}
	for n, lines := range want {
		got := b.Jumps(n)
		if len(got) != len(lines) {
			t.Errorf("Jumps(%d) = %v, want %v", n, got, lines)
			continue
		}
		for i := range lines {
			if got[i] != lines[i] {
				t.Errorf("Jumps(%d) = %v, want %v", n, got, lines)
			}
		}
	}
	for _, n := range []int{99, 70} {
		if got := b.Jumps(n); len(got) != 0 {
			t.Errorf("Jumps(%d) = %v", n, got)
		}
	}
	var nilLines *BasicLines
	if nilLines.Jumps(1) != nil {
		t.Error("nil lines")
	}
}

func TestMoSpeedMissingLineGoesToEveryJump(t *testing.T) {
	src := "10 goto 99\n20 on a gosub 10,99\n30 print 99\n40 end\n"
	lines := NewBasicLines("m.bas", []byte(src))
	out := "!!! Error running assembler: Line 7\t.x\tMissing line number in BASIC program: 99\t\n"
	ds := MoSpeedParse(out, lines)
	if len(ds) != 2 || ds[0].Line != 1 || ds[1].Line != 2 || ds[0].File != "m.bas" ||
		ds[0].Message != "Missing line number in BASIC program: 99" || ds[0].Severity != Error {
		t.Fatalf("%+v", ds)
	}
	// Nobody jumps there: one diagnostic with no line.
	ds = MoSpeedParse(out, NewBasicLines("m.bas", []byte("10 end\n")))
	if len(ds) != 1 || ds[0].Line != 0 {
		t.Fatalf("%+v", ds)
	}
	// Many jumps are bounded.
	many := strings.Repeat("10 goto 99\n", 1000)
	if ds := MoSpeedParse(out, NewBasicLines("m.bas", []byte(many))); len(ds) > maxMissingRefs {
		t.Errorf("%d diagnostics", len(ds))
	}
}
