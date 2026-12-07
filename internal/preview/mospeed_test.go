package preview

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/toolchain"
)

const fakeBas = "10 poke 53280,1\r\n20 print \"A\"\r\n30 goto 10\r\n"

func fakeMoSpeed(t *testing.T) MoSpeed {
	t.Helper()
	tools := fakeMoSpeedTools(t)
	return MoSpeed{Tools: ToolSource{MoSpeed: func() (toolchain.MoSpeedTools, *toolchain.Diagnostic) { return tools, nil }}}
}

func basReq() Request {
	return Request{
		Entry: "src/main.bas", Files: files{"src/main.bas": fakeBas},
		Options: map[string]string{"compiler": "mospeed", "mospeed_options": "nlangopt=false\nvice=/bin/sh\n\n"},
	}
}

func TestMoSpeedProvider(t *testing.T) {
	log := filepath.Join(t.TempDir(), "args.log")
	t.Setenv("FAKE_ARGS_LOG", log)
	l, err := fakeMoSpeed(t).Build(context.Background(), basReq())
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors != 0 || l.Tool != "mospeed" {
		t.Fatalf("diags %v tool %q", l.Diags, l.Tool)
	}
	// Only the whitelisted option reaches the command line.
	args, _ := os.ReadFile(log)
	if !strings.Contains(string(args), "-nlangopt=false") || strings.Contains(string(args), "vice") ||
		!strings.Contains(string(args), "-generatesrc=true") {
		t.Errorf("args:\n%s", args)
	}
	var got []string
	for _, r := range l.Rows {
		got = append(got, r.Text)
	}
	want := []string{
		"PROGRAMSTART:", "JSR START", "line 0", "10 poke 53280,1", "LDA #$01", "STA $D020",
		"20 print \"A\"", "LDA #$41", "JSR $FFD2", "30 goto 10", "JMP LINE_10", "JSR END", "RTS",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("rows:\n%q\nwant\n%q", got, want)
	}
	// The runtime after the program is not listed.
	if l.Truncated {
		t.Error("truncated")
	}
	// Line mapping: BASIC line 10 is source line 1 and so on.
	for line, wantText := range map[int][]string{1: {"LDA #$01", "STA $D020"}, 2: {"LDA #$41", "JSR $FFD2"}, 3: {"JMP LINE_10", "JSR END", "RTS"}} {
		var texts []string
		for _, i := range l.RowsOfLines("src/main.bas", line, line) {
			if l.Rows[i].Kind != KindHeader {
				texts = append(texts, l.Rows[i].Text)
			}
		}
		if strings.Join(texts, "|") != strings.Join(wantText, "|") {
			t.Errorf("source line %d: %q, want %q", line, texts, wantText)
		}
	}
	if s := SumLines(l, "src/main.bas", 1, 1); s.Bytes != 5 || s.MinCycles != 2+4 {
		t.Errorf("line 1 sum: %+v", s)
	}
	// Bytes, cycles and the ROM call.
	for _, r := range l.Rows {
		if r.Text == "JSR $FFD2" {
			if r.Addr != 0x822 || r.Size != 3 || r.Cycles != 6 || r.Note != "ROM CHROUT" ||
				len(r.Bytes) != 3 || r.Bytes[1] != 0xD2 || r.File != "src/main.bas" || r.Line != 2 {
				t.Errorf("row: %+v", r)
			}
		}
		if r.Text == "JSR START" && r.Note != "" {
			t.Errorf("a call into the program got a ROM note: %+v", r)
		}
	}
	if l.Start != 0x801 || l.SummaryBytes == 0 {
		t.Errorf("summary: start %#x bytes %d", l.Start, l.SummaryBytes)
	}
}

func TestMoSpeedProviderChosenByOption(t *testing.T) {
	svc := NewService(Config{Providers: append(Builtin(), External(ToolSource{})...)})
	if p := svc.ProviderFor("a.bas"); p == nil || p.ID() != "basic" {
		t.Errorf("default: %v", p)
	}
	if p := svc.ProviderForOptions("a.bas", map[string]string{"compiler": "mospeed"}); p == nil || p.ID() != "mospeed" {
		t.Errorf("mospeed: %v", p)
	}
	if p := svc.ProviderForOptions("a.bas", map[string]string{"compiler": "cc65"}); p == nil || p.ID() != "basic" {
		t.Errorf("other compiler: %v", p)
	}
	if p := svc.ProviderForOptions("a.c", map[string]string{"compiler": "mospeed"}); p == nil || p.ID() != "c" {
		t.Errorf("C file: %v", p)
	}
	// Trust: the built-in BASIC preview runs live, MOSpeed only when trusted.
	if !svc.AutoBuildsOptions("a.bas", nil) {
		t.Error("the built-in BASIC preview does not run live")
	}
	if svc.AutoBuildsOptions("a.bas", map[string]string{"compiler": "mospeed"}) {
		t.Error("MOSpeed runs live in an untrusted folder")
	}
	svc.SetTrusted(true)
	if !svc.AutoBuildsOptions("a.bas", map[string]string{"compiler": "mospeed"}) {
		t.Error("MOSpeed does not run live in a trusted folder")
	}
}

func TestMoSpeedProviderFailure(t *testing.T) {
	p := fakeMoSpeed(t)
	t.Setenv("FAKE_FAIL", "1")
	l, err := p.Build(context.Background(), basReq())
	if err != nil || l.Errors != 1 || len(l.Rows) != 0 {
		t.Fatalf("%v %+v", err, l)
	}
	if l.Diags[0] != "src/main.bas:2: Syntax error: 20 print" {
		t.Errorf("diag: %q", l.Diags[0])
	}
}

func TestMoSpeedProviderMissingTools(t *testing.T) {
	for _, ts := range []ToolSource{
		{},
		{MoSpeed: func() (toolchain.MoSpeedTools, *toolchain.Diagnostic) {
			return toolchain.MoSpeedTools{}, &toolchain.Diagnostic{Message: "no jar", Key: "mospeed_no_jar"}
		}},
	} {
		_, err := MoSpeed{Tools: ts}.Build(context.Background(), basReq())
		var mt *MissingTool
		if !errors.Is(err, ErrNoTool) || !errors.As(err, &mt) || mt.Tool != "mospeed" {
			t.Errorf("%v", err)
		}
	}
	ts := ToolSource{MoSpeed: func() (toolchain.MoSpeedTools, *toolchain.Diagnostic) {
		return toolchain.MoSpeedTools{}, &toolchain.Diagnostic{Message: "m", Key: "mospeed_bad_java", Arg: "/j"}
	}}
	var mt *MissingTool
	if _, err := (MoSpeed{Tools: ts}).Build(context.Background(), basReq()); !errors.As(err, &mt) || mt.Key != "mospeed_bad_java" || mt.Arg != "/j" {
		t.Errorf("key: %v", err)
	}
}

func TestMoSpeedProviderTimeoutAndCancel(t *testing.T) {
	p := fakeMoSpeed(t)
	t.Setenv("FAKE_SLEEP", "1")
	p.Tools.Timeout = 300 * time.Millisecond
	if _, err := p.Build(context.Background(), basReq()); !errors.Is(err, toolchain.ErrTimeout) {
		t.Errorf("timeout: %v", err)
	}
	p.Tools.Timeout = 0
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	if _, err := p.Build(ctx, basReq()); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
}

func TestMoSpeedProviderCaps(t *testing.T) {
	p := fakeMoSpeed(t)
	// 4 MB of output is cut, the build still works.
	t.Setenv("FAKE_NOISE", "1")
	p.Tools.MaxOutput = 64 << 10
	l, err := p.Build(context.Background(), basReq())
	if err != nil || l.Errors != 0 || len(l.Rows) == 0 {
		t.Errorf("noise: %v %+v", err, l)
	}
	// A program that is not one.
	t.Setenv("FAKE_NOISE", "")
	t.Setenv("FAKE_PRG", "short")
	if _, err := p.Build(context.Background(), basReq()); !errors.Is(err, ErrNoProgram) {
		t.Errorf("short program: %v", err)
	}
	t.Setenv("FAKE_PRG", "huge")
	if _, err := p.Build(context.Background(), basReq()); !errors.Is(err, ErrNoProgram) {
		t.Errorf("huge program: %v", err)
	}
	// A program too small for the addresses in the listing: no panic, no rows
	// with bytes beyond it.
	t.Setenv("FAKE_PRG", "\x01\x08\xea\xea\xea")
	l, err = p.Build(context.Background(), basReq())
	if err != nil {
		t.Fatalf("%v", err)
	}
	for _, r := range l.Rows {
		if r.Size > len(r.Bytes) && r.Size > MaxRowBytes {
			t.Errorf("row %+v", r)
		}
	}
	// No listing: a warning, no rows.
	t.Setenv("FAKE_PRG", "")
	t.Setenv("FAKE_NODBG", "1")
	l, err = p.Build(context.Background(), basReq())
	if err != nil || len(l.Rows) != 0 || len(l.Diags) == 0 || l.Errors != 0 {
		t.Errorf("no listing: %v %+v", err, l)
	}
}

func TestParseMoSpeedDbg(t *testing.T) {
	in := "1\t.$818\tJSR START\r\n" +
		"junk line\n" +
		"2\t.$zzz\tNOP\n" +
		"3\t.$12345\tNOP\n" +
		"4\t.$ffff\tRTS\n" +
		"5\t.$800\t\n" + // empty text
		strings.Repeat("9\t.$800\t", 1) + strings.Repeat("x", 5000) + "\n" + // too long
		"6\t$81b\tLDA #1\n"
	got := ParseMoSpeedDbg([]byte(in))
	if len(got) != 3 || got[0] != (MoSpeedEntry{Addr: 0x818, Text: "JSR START"}) || got[1].Addr != 0xffff || got[2].Addr != 0x81b {
		t.Fatalf("%+v", got)
	}
	// A huge file is capped.
	big := strings.Repeat("1\t.$800\tNOP\n", maxMoSpeedEntries+10)
	if n := len(ParseMoSpeedDbg([]byte(big))); n != maxMoSpeedEntries {
		t.Errorf("%d entries", n)
	}
}

func TestMoSpeedRowsTailStops(t *testing.T) {
	// The program part ends at a runtime label even without an RTS.
	es := []MoSpeedEntry{
		{Addr: 0x800, Text: "LINE_10:"}, {Addr: 0x800, Text: "LDA #$01"}, {Addr: 0x802, Text: "FORLOOP0:"}, {Addr: 0x802, Text: "NOP"},
		{Addr: 0x803, Text: "BASICSTART LDA #0"}, {Addr: 0x805, Text: "NOP"},
	}
	l := &Listing{}
	mospeedRows(context.Background(), l, es, 0x800, []byte{0xA9, 1, 0xEA, 0xEA}, nil, "m.bas", nil)
	var got []string
	for _, r := range l.Rows {
		got = append(got, r.Text)
	}
	if strings.Join(got, "|") != "line 10|LDA #$01|FORLOOP0:|NOP" {
		t.Errorf("%q", got)
	}
	// A directive and an unknown mnemonic keep their bytes but no cycles.
	es = []MoSpeedEntry{{Addr: 0x800, Text: "LINE_10:"}, {Addr: 0x800, Text: ".byte 1,2"}, {Addr: 0x802, Text: "LDX #1"}, {Addr: 0x803, Text: "RTS"}}
	l = &Listing{}
	mospeedRows(context.Background(), l, es, 0x800, []byte{1, 2, 0xA9, 0x60}, nil, "m.bas", nil)
	if len(l.Rows) != 4 || l.Rows[1].Kind != KindData || l.Rows[1].Size != 2 || l.Rows[2].Cycles != 0 || l.Rows[2].Size != 1 || l.Rows[3].Cycles != 6 {
		t.Errorf("%+v", l.Rows)
	}
}

func TestRomName(t *testing.T) {
	for a, want := range map[int]string{0xFFD2: "ROM CHROUT", 0xC000: "", 0x0801: "", 0xD020: "", 0xA000: "ROM $A000"} {
		if got := romName(a, nil); got != want {
			t.Errorf("romName(%#x) = %q, want %q", a, got, want)
		}
	}
}

// TestMoSpeedRealPreview runs the real MOSpeed (PAGEZERO_MOSPEED_TESTS=1,
// PAGEZERO_MOSPEED_JAR=<absolute path of basicv2.jar>, java on PATH). The
// layout of its .dbg file was never seen when the provider was written, so
// this checks only that rows come out, and logs them to compare by eye.
func TestMoSpeedRealPreview(t *testing.T) {
	jar := os.Getenv("PAGEZERO_MOSPEED_JAR")
	if os.Getenv("PAGEZERO_MOSPEED_TESTS") != "1" || jar == "" {
		t.Skip("set PAGEZERO_MOSPEED_TESTS=1 and PAGEZERO_MOSPEED_JAR to run")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java is not on PATH")
	}
	p := MoSpeed{Tools: ToolSource{
		MoSpeed: func() (toolchain.MoSpeedTools, *toolchain.Diagnostic) {
			return toolchain.MoSpeedTools{Jar: jar, Java: java}, nil
		},
		Timeout: 2 * time.Minute,
	}}
	src := "10 poke 53280,5\r\n20 print \"hello\"\r\n30 goto 20\r\n"
	l, err := p.Build(context.Background(), Request{Entry: "src/main.bas", Files: files{"src/main.bas": src}})
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors != 0 || len(l.Rows) == 0 {
		t.Fatalf("diags %v, %d rows", l.Diags, len(l.Rows))
	}
	for i, r := range l.Rows {
		if i < 60 {
			t.Logf("%04X %-6d %s:%d  %s  %s", r.Addr, r.Size, r.File, r.Line, r.Text, r.Note)
		}
	}
	if len(l.RowsOfLines("src/main.bas", 1, 3)) == 0 {
		t.Error("no row is mapped to a source line")
	}
	// A source with labels.
	l, err = p.Build(context.Background(), Request{Entry: "src/main.bas", Files: files{"src/main.bas": "start:\r\npoke 53280,5\r\nprint \"hi\"\r\ngoto start\r\n"}})
	if err != nil || l.Errors != 0 {
		t.Fatalf("labels: %v %+v", err, l)
	}
	for line := 2; line <= 4; line++ {
		if len(l.RowsOfLine("src/main.bas", line)) == 0 {
			t.Errorf("label source: line %d has no rows", line)
		}
	}
	// A broken source gives its error at its line and no rows.
	l, err = p.Build(context.Background(), Request{Entry: "src/main.bas", Files: files{"src/main.bas": "10 print 1\r\n20 foo bar\r\n"}})
	if err != nil || l.Errors != 1 || len(l.Rows) != 0 || !strings.HasPrefix(l.Diags[0], "src/main.bas:2: ") {
		t.Errorf("error: %v %+v", err, l)
	}
}
