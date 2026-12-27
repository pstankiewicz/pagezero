package mcp

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/lang/basic"
	"pagezero/internal/profiler"
	"pagezero/internal/settings"
)

const costBas = "10 fori=1to200:a=a+1:next\n20 gosub 100\n30 end\n100 print\"{clr}\":return\n"

func costFiles(src map[string]string) map[string]string {
	files := map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.sbas\"]\n" +
			"[[targets]]\nname = \"bas\"\nsources = [\"src/game.bas\"]\n" +
			"[[targets]]\nname = \"asm\"\nsources = [\"src/main.asm\"]\n",
		"src/main.sbas": sbasSrc, "src/game.bas": costBas, "src/main.asm": goodSrc,
	}
	for k, v := range src {
		files[k] = v
	}
	return files
}

func TestBasicCostStatic(t *testing.T) {
	r := newRig(t, opts{files: costFiles(nil)})
	r.init()
	got := r.ok("basic_cost", map[string]any{"target": "bas"})
	lines := got["lines"].([]any)
	if len(lines) != 4 {
		t.Fatalf("lines %v", got)
	}
	l0 := lines[0].(map[string]any)
	// FOR I = 1 TO 200 : A = A + 1 : NEXT, 81 49 B2 31 A4 32 30 30 3A 41 B2 41 AA 31 3A 82: 16 bytes and the header;
	// LIST shows "10 FORI=1TO200:A=A+1:NEXT".
	if l0["basic_line"].(float64) != 10 || l0["address"].(float64) != 0x0801 || l0["bytes"].(float64) != 21 || l0["tokens"].(float64) != 6 ||
		l0["list_length"].(float64) != 25 {
		t.Errorf("line 10 %v", l0)
	}
	src := l0["source"].([]any)[0].(map[string]any)
	if src["file"] != "src/game.bas" || src["line"].(float64) != 1 {
		t.Errorf("source %v", src)
	}
	total := got["total"].(map[string]any)
	if total["lines"].(float64) != 4 || total["start"].(float64) != 0x0801 {
		t.Errorf("total %v", total)
	}
	if got["profile"] != nil || got["hot"] != nil {
		t.Errorf("a profile without asking: %v", got)
	}
	// structured BASIC: the .sbas lines in each BASIC line
	got = r.ok("basic_cost", map[string]any{"max_lines": 2})
	lines = got["lines"].([]any)
	if len(lines) != 2 || !strings.Contains(got["truncated"].(string), "2 of") {
		t.Fatalf("cap: %v", got)
	}
	parts := lines[0].(map[string]any)["source"].([]any)
	if len(parts) != 2 || parts[0].(map[string]any)["line"].(float64) != 1 || parts[1].(map[string]any)["line"].(float64) != 2 {
		t.Errorf("parts %v", parts)
	}
	sum := 0.0
	for _, p := range parts {
		sum += p.(map[string]any)["bytes"].(float64)
	}
	if sum != lines[0].(map[string]any)["bytes"].(float64) {
		t.Errorf("parts add up to %v: %v", sum, lines[0])
	}
	if _, isErr, text := r.tool("basic_cost", map[string]any{"target": "asm"}); !isErr || !strings.Contains(text, "BASIC") {
		t.Errorf("asm: %q", text)
	}
	if _, isErr, text := r.tool("basic_cost", map[string]any{"target": "bas", "profile": "vice"}); !isErr || !strings.Contains(text, "run") {
		t.Errorf("vice without a run: %q", text)
	}
}

// The exact profile runs on the built-in emulator with the ROMs of the local
// VICE; it skips without one.
func TestBasicCostBuiltinProfile(t *testing.T) {
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("no VICE installation (x64sc) on the PATH")
	}
	r := newRig(t, opts{files: costFiles(nil), set: func(s *settings.Settings) { s.Vice = map[string]string{"c64": exe} }})
	r.init()
	got := r.ok("basic_cost", map[string]any{"target": "bas", "profile": "builtin", "top": 2})
	prof := got["profile"].(map[string]any)
	if prof["approximate"] != false || prof["ended"] != true || prof["source"] != "builtin" {
		t.Fatalf("profile %v", prof)
	}
	hot := got["hot"].([]any)
	if len(hot) != 2 || hot[0].(map[string]any)["basic_line"].(float64) != 10 || hot[0].(map[string]any)["file"] != "src/game.bas" {
		t.Errorf("hot %v", hot)
	}
	for _, l := range got["lines"].([]any) {
		m := l.(map[string]any)
		ms, _ := m["measured"].(map[string]any)
		if ms == nil || ms["count"].(float64) != 1 || ms["cycles"].(float64) == 0 {
			t.Errorf("line %v measured %v", m["basic_line"], ms)
		}
	}
}

// VICE: samples of CURLIN from the program running under the debugger.
func TestBasicCostVICESampled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: costFiles(nil)})
	r.init()
	if run := r.ok("run", map[string]any{"target": "asm"}); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	r.dbg.Mem[0x39], r.dbg.Mem[0x3A] = 100, 0
	got := r.ok("basic_cost", map[string]any{"target": "bas", "profile": "vice", "seconds": 1})
	prof := got["profile"].(map[string]any)
	if prof["approximate"] != true || prof["samples"].(float64) < 5 {
		t.Fatalf("profile %v", prof)
	}
	hot := got["hot"].([]any)
	if len(hot) != 1 || hot[0].(map[string]any)["basic_line"].(float64) != 100 || hot[0].(map[string]any)["percent"].(float64) != 100 {
		t.Errorf("hot %v", hot)
	}
}

const loopAsm = `* = $0801
        !byte $0b, $08, $0a, $00, $9e, $32, $30, $36, $31, $00, $00, $00   ; 10 SYS 2061
start   ldx #0
spin    inx
        bne spin
        jsr $ffe4
        jmp start
`

// The profile tool on the built-in emulator: the project's routines by
// label and line, the ROM's by name, and the BASIC lines of a BASIC target.
func TestProfileBuiltin(t *testing.T) {
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("no VICE installation (x64sc) on the PATH")
	}
	r := newRig(t, opts{files: costFiles(map[string]string{"src/main.asm": loopAsm}),
		set: func(s *settings.Settings) { s.Vice = map[string]string{"c64": exe} }})
	r.init()
	got := r.ok("profile", map[string]any{"target": "asm", "seconds": 1, "top": 5})
	rows, _ := got["routines"].([]any)
	if len(rows) == 0 || len(rows) > 5 || got["approximate"] != false {
		t.Fatalf("%v", got)
	}
	first := rows[0].(map[string]any)
	if first["name"] != "spin" || first["project"] != true || first["file"] != "src/main.asm" || first["percent"].(float64) < 50 {
		t.Errorf("hottest %v", first)
	}
	named := false // a ROM routine by its name (CRUNCH tokenizes the typed SYS)
	for _, x := range rows {
		m := x.(map[string]any)
		named = named || m["project"] == false && !strings.HasPrefix(m["name"].(string), "$")
	}
	if !named {
		t.Errorf("no named ROM routine in %v", rows)
	}
	if got["basic_lines"] != nil {
		t.Errorf("BASIC lines for an assembler target: %v", got["basic_lines"])
	}
	got = r.ok("profile", map[string]any{"target": "bas"})
	if bl := got["basic_lines"].([]any); len(bl) != 4 || bl[0].(map[string]any)["basic_line"].(float64) != 10 {
		t.Errorf("BASIC lines %v", got["basic_lines"])
	}
	if _, isErr, text := r.tool("profile", map[string]any{"action": "start"}); !isErr || !strings.Contains(text, "vice") {
		t.Errorf("start on the built-in emulator: %q", text)
	}
}

// The profile tool on VICE: start, stop, and a measure with the BASIC lines.
func TestProfileVICE(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script emulator")
	}
	r := newRig(t, opts{files: costFiles(nil)})
	r.init()
	if _, isErr, text := r.tool("profile", map[string]any{"emulator": "vice"}); !isErr || !strings.Contains(text, "run") {
		t.Fatalf("no session: %q", text)
	}
	r.dbg.Prof = &profiler.Profile{Total: 100, Instrs: []profiler.InstrStat{
		{Addr: 0xB0A0, Cycles: 60, Count: 1, Func: 0xB08B}, {Addr: 0x0810, Cycles: 40, Count: 1, Func: 0x0810},
	}}
	if run := r.ok("run", map[string]any{"target": "asm"}); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	r.dbg.Mem[0x39], r.dbg.Mem[0x3A] = 20, 0
	if _, isErr, text := r.tool("profile", map[string]any{"emulator": "vice", "action": "stop"}); !isErr || !strings.Contains(text, "start") {
		t.Errorf("stop before start: %q", text)
	}
	got := r.ok("profile", map[string]any{"emulator": "vice", "target": "bas", "seconds": 1})
	rows := got["routines"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["name"] != "PTRGET" || rows[0].(map[string]any)["address"] != "$B08B" {
		t.Errorf("routines %v", rows)
	}
	bl := got["basic_lines"].([]any)
	if len(bl) != 1 || bl[0].(map[string]any)["basic_line"].(float64) != 20 || bl[0].(map[string]any)["line"].(float64) != 2 {
		t.Errorf("BASIC lines %v", bl)
	}
	if st := r.ok("profile", map[string]any{"emulator": "vice", "action": "start"}); st["counting"] != true {
		t.Errorf("start %v", st)
	}
	if got := r.ok("profile", map[string]any{"emulator": "vice", "action": "stop"}); got["routines"] == nil {
		t.Errorf("stop %v", got)
	}
}

const subsSbas = "for i = 1 to 20\n  call inner()\n  call outer()\nnext\nend\nsub inner()\n  for k = 1 to 30 : next\nend sub\nsub outer()\n  y = y + 1\n  call inner()\nend sub\n"

func subsFiles() map[string]string {
	f := costFiles(map[string]string{"src/subs.sbas": subsSbas})
	f["pagezero.toml"] += "[[targets]]\nname = \"subs\"\nsources = [\"src/subs.sbas\"]\n"
	return f
}

// Spans and SUBs: the arguments are checked before anything runs.
func TestProfileSpanArguments(t *testing.T) {
	r := newRig(t, opts{files: subsFiles()})
	r.init()
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"basic_cost", map[string]any{"target": "subs", "from": "10", "to": "20"}, "use profile \"builtin\""},
		{"basic_cost", map[string]any{"target": "subs", "profile": "builtin", "from": "10"}, "needs a start"},
		{"basic_cost", map[string]any{"target": "subs", "profile": "builtin", "from": "src/subs.sbas:99", "to": "10"}, "from: src/subs.sbas has no source line"},
		{"profile", map[string]any{"target": "subs", "from": "10", "to": "nowhere.sbas:1"}, "to: no source file \"nowhere.sbas\""},
		{"profile", map[string]any{"target": "subs", "emulator": "vice", "from": "10", "to": "20"}, "use emulator \"builtin\""},
		{"profile", map[string]any{"target": "subs", "from": "nowhere.sbas:1", "to": "10"}, "path from the project root"},
		{"profile", map[string]any{"target": "subs", "from": "nowhere.sbas:1", "to": "10"}, "src/subs.sbas"},
		{"profile", map[string]any{"target": "subs", "from_sub": "nope", "to": "10"}, "inner, outer"},
		{"profile", map[string]any{"target": "subs", "sub": "inner", "to": "10"}, "use it alone"},
		{"profile", map[string]any{"target": "subs", "from": "10", "from_sub": "inner", "to": "10"}, "not both"},
		{"profile", map[string]any{"target": "subs", "sub": "inner"}, "fits in BASIC line"},
		{"profile", map[string]any{"target": "subs", "from_sub": "inner"}, "needs a start"},
		{"profile", map[string]any{"target": "asm", "from": "10", "to": "20"}, "BASIC targets: main, bas, subs; pass target \"main\""},
	} {
		_, isErr, text := r.tool(c.tool, c.args)
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%s %v: %v %q, want %q", c.tool, c.args, isErr, text, c.want)
		}
	}
}

// The time per SUB and a span, on the built-in emulator with real ROMs.
func TestProfileSubsAndSpan(t *testing.T) {
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("no VICE installation (x64sc) on the PATH")
	}
	r := newRig(t, opts{files: subsFiles(), set: func(s *settings.Settings) { s.Vice = map[string]string{"c64": exe} }})
	r.init()
	// The listing: 10 for...:gosub 20:gosub 30:next:end, 20 inner, 30 outer.
	got := r.ok("profile", map[string]any{"target": "subs", "from": "src/subs.sbas:10", "to": "src/subs.sbas:7"})
	subs, _ := got["subs"].([]any)
	if len(subs) != 2 {
		t.Fatalf("subs %v", got["subs"])
	}
	in, out := subs[0].(map[string]any), subs[1].(map[string]any)
	if in["name"] != "inner" || in["entries"].(float64) != 40 || out["name"] != "outer" || out["entries"].(float64) != 20 ||
		in["file"] != "src/subs.sbas" || in["line"].(float64) != 6 || in["cycles"].(float64) <= out["cycles"].(float64) {
		t.Errorf("subs %v", subs)
	}
	if !strings.Contains(got["subs_note"].(string), "not inclusive") {
		t.Errorf("note %v", got["subs_note"])
	}
	sp := got["span"].(map[string]any)
	// the source lines the two BASIC lines hold, with their first characters
	if fs, _ := sp["from_source"].([]any); len(fs) != 3 || fs[0].(map[string]any)["text"] != "y = y + 1" || fs[0].(map[string]any)["line"].(float64) != 10 {
		t.Errorf("from_source %v", sp["from_source"])
	}
	if sp["from_basic_line"].(float64) != 30 || sp["to_basic_line"].(float64) != 20 || sp["count"].(float64) != 20 ||
		sp["min_cycles"].(float64) == 0 || sp["avg_cycles"].(float64) < sp["min_cycles"].(float64) {
		t.Errorf("span %v", sp)
	}
	// a bare file name and a SUB give the same span as the full path
	byName := r.ok("profile", map[string]any{"target": "subs", "from": "subs.sbas:10", "to": "subs.sbas:7"})["span"].(map[string]any)
	if byName["from_basic_line"] != sp["from_basic_line"] || byName["to_basic_line"] != sp["to_basic_line"] {
		t.Errorf("by name %v", byName)
	}
	bySub := r.ok("profile", map[string]any{"target": "subs", "from_sub": "outer", "to_sub": "inner"})["span"].(map[string]any)
	if bySub["count"].(float64) == 0 || bySub["from"] != "entry of outer" || bySub["to_source"] == nil {
		t.Errorf("by SUB %v", bySub)
	}
	// basic_cost gives the same SUBs and the span.
	got = r.ok("basic_cost", map[string]any{"target": "subs", "profile": "builtin", "from": "20", "to": "20"})
	if sp := got["span"].(map[string]any); sp["count"].(float64) != 39 {
		t.Errorf("span 20-20 %v", sp)
	}
	if subs, _ := got["subs"].([]any); len(subs) != 2 {
		t.Errorf("subs %v", got["subs"])
	}
}

// Item 40: a file:line argument takes a file name or a path from the source
// folder; an ambiguous name lists the candidates.
func TestBreakpointFileByName(t *testing.T) {
	f := subsFiles()
	f["src/a/util.sbas"], f["lib/util.sbas"] = "x = 1\n", "y = 1\n"
	r := newRig(t, opts{files: f})
	r.init()
	got := r.ok("set_breakpoint", map[string]any{"file": "subs.sbas", "line": 7})
	if got["location"] != "src/subs.sbas:7" || got["warning"] != nil {
		t.Errorf("by name %v", got)
	}
	_, isErr, text := r.tool("set_breakpoint", map[string]any{"file": "util.sbas", "line": 1})
	if !isErr || !strings.Contains(text, "ambiguous") || !strings.Contains(text, "lib/util.sbas") || !strings.Contains(text, "src/a/util.sbas") {
		t.Errorf("ambiguous: %v %q", isErr, text)
	}
	got = r.ok("set_breakpoint", map[string]any{"file": "none.sbas", "line": 3})
	if got["location"] != "none.sbas:3" || got["warning"] == nil {
		t.Errorf("no match %v", got)
	}
}

// R70-R2: a name that fits files in the source folders of several targets is
// ambiguous, not the first target's file.
func TestBreakpointFileInSeveralTargetFolders(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{
		"pagezero.toml":   "name = \"demo\"\n[[targets]]\nname = \"a\"\nsources = [\"src/a/start.asm\"]\n[[targets]]\nname = \"b\"\nsources = [\"src/b/start.asm\"]\n",
		"src/a/start.asm": "nop\n", "src/b/start.asm": "nop\n", "src/a/main.asm": "nop\n", "src/b/main.asm": "nop\n", "src/b/only.asm": "nop\n",
	}})
	r.init()
	_, isErr, text := r.tool("set_breakpoint", map[string]any{"file": "main.asm", "line": 1})
	if !isErr || !strings.Contains(text, "several targets") || !strings.Contains(text, "src/a/main.asm") || !strings.Contains(text, "src/b/main.asm") {
		t.Errorf("several folders: %v %q", isErr, text)
	}
	if got := r.ok("set_breakpoint", map[string]any{"file": "only.asm", "line": 1}); got["location"] != "src/b/only.asm:1" {
		t.Errorf("one folder: %v", got)
	}
}

// R70-R2: past the search cap a single match may not be the only one.
func TestFindProjectFileCap(t *testing.T) {
	r := newRig(t, opts{files: map[string]string{"pagezero.toml": tomlOne, "src/main.asm": "nop\n", "lib/util.asm": "nop\n"}})
	r.init()
	ws, _ := r.srv.open("")
	old := srcSearchMax
	srcSearchMax = 2
	defer func() { srcSearchMax = old }()
	if rel, found, err := findProjectFile(ws.Project(), "util.asm"); err == nil || found || !strings.Contains(err.Error(), "too many files") {
		t.Errorf("capped: %q %v %v", rel, found, err)
	}
}

// R70-R3: a breakpoint kept as given is cleared by the same argument, also
// after a file that fits the name appears.
func TestClearBreakpointAsGiven(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	got := r.ok("set_breakpoint", map[string]any{"file": "util.asm", "line": 4})
	if got["location"] != "util.asm:4" || got["warning"] == nil {
		t.Fatalf("set %v", got)
	}
	if err := os.WriteFile(filepath.Join(r.root, "src", "util.asm"), []byte("nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got = r.ok("clear_breakpoint", map[string]any{"file": "util.asm", "line": 4})
	if got["set"] != false || got["breakpoints"].(float64) != 0 {
		t.Errorf("clear %v", got)
	}
}

func TestBasicCostBackJumps(t *testing.T) {
	var sb strings.Builder
	for n := 10; n <= 600; n += 10 {
		switch n {
		case 600:
			sb.WriteString("600 k=k+1:ifk<9then500\n")
		case 590:
			sb.WriteString("590 goto 600\n")
		default:
			sb.WriteString(strings.Replace("N x=x+1\n", "N", itoa(n), 1))
		}
	}
	r := newRig(t, opts{files: costFiles(map[string]string{"src/game.bas": sb.String()})})
	r.init()
	got := r.ok("basic_cost", map[string]any{"target": "bas", "max_lines": 1000})
	if got["back_jump_count"].(float64) != 1 {
		t.Fatalf("back_jump_count: %v", got["back_jump_count"])
	}
	bj := got["back_jumps"].([]any)[0].(map[string]any)
	if bj["basic_line"].(float64) != 600 || bj["to_line"].(float64) != 500 || bj["lines_scanned"].(float64) != 50 ||
		bj["cycles"].(float64) != float64(50*basic.ScanLineCycles) || bj["file"] != "src/game.bas" || bj["line"].(float64) != 60 {
		t.Errorf("back jump %v", bj)
	}
	// The same figure is on the line itself.
	for _, l := range got["lines"].([]any) {
		m := l.(map[string]any)
		has := m["back_jump"] != nil
		if has != (m["basic_line"].(float64) == 600) {
			t.Errorf("line %v back_jump %v", m["basic_line"], m["back_jump"])
		}
	}
	// costBas only goes forward (GOSUB 100) and NEXT: no list.
	r2 := newRig(t, opts{files: costFiles(nil)})
	r2.init()
	got = r2.ok("basic_cost", map[string]any{"target": "bas"})
	if _, ok := got["back_jumps"]; ok {
		t.Errorf("back_jumps for a program with none: %v", got["back_jumps"])
	}
}
