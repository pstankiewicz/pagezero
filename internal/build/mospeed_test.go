package build

// A shell script stands in for java: it logs its arguments and working
// directory next to itself and does what the file "mode" next to it says
// (the format of MOSpeed's output is the one MoSpeedCL prints; see
// toolchain/mospeed.go). The real MOSpeed is run by TestBuildMoSpeedReal.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

const mospeedToml = "[[targets]]\nname = \"main\"\nlanguage = \"basic\"\ncompiler = \"mospeed\"\nsources = [\"src/main.bas\"]\nmospeed_options = [\"nlangopt=false\"]\n"

var mospeedFiles = map[string]string{
	"src/main.bas": "10 print \"hi\"\r\n20 goto 10\r\n30 for i=1 to 3\r\n",
}

const fakeJavaScript = `#!/bin/sh
d=$(dirname "$0")
echo "$@" > "$d/args.txt"
pwd > "$d/cwd.txt"
mode=$(cat "$d/mode")
for a; do case "$a" in -target=*) t=${a#-target=};; esac; src=$a; done
echo "*** MOSpeed - a Commodore BASIC V2 cross compiler"
case "$mode" in
ok) echo "Compiling $src..."; printf '\001\010\000\000\000' > "$t"
  case " $* " in *" -generatesrc=true "*) cp "$d/dbg" "$t.dbg"; echo x > "$t.nl";; esac
  exit 0;;
err) printf '\n!!! Error compiling BASIC program: Error in line 30: Syntax error: 30 for i=1 to 3\r\n'; exit 10;;
silentfail) exit 15;;
slow) exec sleep 30;;
huge) i=0; while [ $i -lt 30000 ]; do echo "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"; i=$((i+1)); done; printf '\001\010\000\000\000' > "$t"; exit 0;;
noprg) echo "done"; exit 0;;
esac
`

// fakeMoSpeed returns tools whose java is the script, and a function that
// sets its mode.
func fakeMoSpeed(t *testing.T) (toolchain.MoSpeedTools, func(mode string), string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for java is a shell script")
	}
	dir := t.TempDir()
	java := executable(t, dir, "java", fakeJavaScript)
	jar := filepath.Join(dir, "basicv2.jar")
	if err := os.WriteFile(jar, []byte("PK"), 0o644); err != nil {
		t.Fatal(err)
	}
	dbg := "1\t.$818\tPROGRAMSTART:\n2\t.$818\tJSR START\n3\t.$81b\tLINE_0:\n4\t.$81b\tLINE_10:\n5\t.$81b\tLDA #$01\n" +
		"6\t.$81d\tLINE_20:\n7\t.$81d\tSTA $D020\n8\t.$820\tLINE_30:\n9\t.$820\tJMP LINE_10\n10\t.$823\tRTS\n11\t.$824\tSTART:\n"
	if err := os.WriteFile(filepath.Join(dir, "dbg"), []byte(dbg), 0o644); err != nil {
		t.Fatal(err)
	}
	set := func(mode string) {
		if err := os.WriteFile(filepath.Join(dir, "mode"), []byte(mode), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set("ok")
	return toolchain.MoSpeedTools{Jar: jar, Java: java}, set, dir
}

func TestBuildMoSpeedOK(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, _, dir := fakeMoSpeed(t)
	res, err := Build(context.Background(), p, "main", Options{Settings: settings.Default(), MoSpeedTools: &tools})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Tool != "mospeed" || res.Language != project.LangBASIC || res.LoadAddress != 0x0801 {
		t.Fatalf("result: %+v\n%s", res, res.ToolOutput)
	}
	if want := filepath.Join(p.Root, "build", "main.prg"); res.Output != want {
		t.Fatalf("output %q, want %q", res.Output, want)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args.txt"))
	want := "-Xmx768m -Djava.awt.headless=true -cp " + tools.Jar + " " + toolchain.MoSpeedMainClass +
		" -nlangopt=false -generatesrc=true -target=main.prg " + filepath.Join(p.Root, "src", "main.bas")
	if strings.TrimSpace(string(args)) != want {
		t.Errorf("args:\n%s\nwant:\n%s", args, want)
	}
	cwd, _ := os.ReadFile(filepath.Join(dir, "cwd.txt"))
	if got, _ := filepath.EvalSymlinks(strings.TrimSpace(string(cwd))); got != realPath(filepath.Join(p.Root, "build")) {
		t.Errorf("cwd %q", got)
	}
}

func TestBuildMoSpeedDebugInfo(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, _, dir := fakeMoSpeed(t)
	res, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools, Profile: project.ProfileDebug})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Debug == nil {
		t.Fatalf("result: %+v", res)
	}
	if len(res.Debug.Warnings) != 0 {
		t.Fatalf("warnings: %v", res.Debug.Warnings)
	}
	args, _ := os.ReadFile(filepath.Join(dir, "args.txt"))
	if !strings.Contains(string(args), "-generatesrc=true") {
		t.Errorf("a debug build did not ask for the assembly: %s", args)
	}
	if res.Artifacts.DebugInfo != filepath.Join(p.Root, "build", "main.prg.dbg") {
		t.Errorf("artifact %q", res.Artifacts.DebugInfo)
	}
	for line, want := range map[int][2]uint32{1: {0x81b, 0x81d}, 2: {0x81d, 0x820}, 3: {0x820, 0x824}} {
		r := res.Debug.AddrsOf("src/main.bas", line)
		if len(r) != 1 || r[0].Start != want[0] || r[0].End != want[1] {
			t.Errorf("source line %d: %+v, want %#x-%#x", line, r, want[0], want[1])
		}
	}
	if l, ok := res.Debug.LineAt(0x81e); !ok || l.File != "src/main.bas" || l.Line != 2 || l.Basic != 20 {
		t.Errorf("LineAt($81e) = %+v %v", l, ok)
	}
	if _, ok := res.Debug.LineAt(0x818); ok {
		t.Error("the stub before line 10 has a source line")
	}
	// A release build writes no listing and gives no debug info.
	res, err = Build(context.Background(), p, "main", Options{MoSpeedTools: &tools, Profile: project.ProfileRelease})
	if err != nil || !res.OK || res.Debug != nil {
		t.Fatalf("release: %v %+v", err, res)
	}
	args, _ = os.ReadFile(filepath.Join(dir, "args.txt"))
	if strings.Contains(string(args), "generatesrc") {
		t.Errorf("release asked for the assembly: %s", args)
	}
}

func TestBuildMoSpeedDebugInfoLabelSource(t *testing.T) {
	files := map[string]string{"src/main.bas": "start:\nprint \"x\"\ngoto start\n"}
	p := newProject(t, mospeedToml, files)
	tools, _, _ := fakeMoSpeed(t)
	res, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools, Profile: project.ProfileDebug})
	if err != nil || !res.OK || res.Debug == nil || len(res.Debug.Warnings) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestBuildMoSpeedDebugInfoNoListing(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, _, dir := fakeMoSpeed(t)
	if err := os.Remove(filepath.Join(dir, "dbg")); err != nil {
		t.Fatal(err)
	}
	// The fake's cp fails, so no .dbg appears: a warning, the build still works.
	res, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools, Profile: project.ProfileDebug})
	if err != nil || !res.OK || res.Debug == nil || len(res.Debug.Warnings) == 0 {
		t.Fatalf("%v %+v", err, res)
	}
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func TestBuildMoSpeedErrorsMapped(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, set, _ := fakeMoSpeed(t)
	set("err")
	res, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || res.Output != "" {
		t.Fatalf("expected a failed build: %+v", res)
	}
	if len(res.Diagnostics) != 1 {
		t.Fatalf("diagnostics: %+v", res.Diagnostics)
	}
	d := res.Diagnostics[0]
	if d.File != "src/main.bas" || d.Line != 3 || d.Severity != toolchain.Error || d.Tool != "mospeed" {
		t.Errorf("diagnostic: %+v", d)
	}
}

func TestBuildMoSpeedFailureWithoutMessage(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, set, _ := fakeMoSpeed(t)
	set("silentfail")
	res, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !res.HasErrors() || !strings.Contains(res.Diagnostics[0].Message, "status 15") {
		t.Fatalf("%+v", res.Diagnostics)
	}
}

func TestBuildMoSpeedNoProgram(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, set, _ := fakeMoSpeed(t)
	set("noprg")
	res, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !res.HasErrors() || !strings.Contains(res.Diagnostics[0].Message, "did not write main.prg") {
		t.Fatalf("%+v", res.Diagnostics)
	}
}

func TestBuildMoSpeedTimeout(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, set, _ := fakeMoSpeed(t)
	set("slow")
	start := time.Now()
	_, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools, Timeout: 300 * time.Millisecond})
	if !errors.Is(err, toolchain.ErrTimeout) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %s", time.Since(start))
	}
}

func TestBuildMoSpeedCancel(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, set, _ := fakeMoSpeed(t)
	set("slow")
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	start := time.Now()
	_, err := Build(ctx, p, "main", Options{MoSpeedTools: &tools})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %s", time.Since(start))
	}
}

func TestBuildMoSpeedHugeOutputIsCapped(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	tools, set, _ := fakeMoSpeed(t)
	set("huge")
	res, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	if len(res.ToolOutput) > toolchain.DefaultMaxOutput {
		t.Errorf("tool output of %d bytes", len(res.ToolOutput))
	}
}

func TestBuildMoSpeedRefusals(t *testing.T) {
	tools, _, _ := fakeMoSpeed(t)
	// Two sources.
	files := copyFiles(mospeedFiles)
	files["src/b.bas"] = "10 end\n"
	two := strings.Replace(mospeedToml, `["src/main.bas"]`, `["src/main.bas", "src/b.bas"]`, 1)
	p := newProject(t, two, files)
	if _, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools}); err == nil {
		t.Error("two sources accepted")
	}
	// A language auto target with a non-BASIC source.
	files = map[string]string{"src/main.p8": "main {}\n"}
	p = newProject(t, "[[targets]]\nname = \"main\"\ncompiler = \"mospeed\"\nsources = [\"src/main.p8\"]\n", files)
	if _, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools}); err == nil || !strings.Contains(err.Error(), "BASIC") {
		t.Errorf("non-BASIC source: %v", err)
	}
	// An output name MOSpeed cannot take as -target=.
	bad := strings.Replace(mospeedToml, "sources =", "output = \"build/a=b.prg\"\nsources =", 1)
	p = newProject(t, bad, copyFiles(mospeedFiles))
	if _, err := Build(context.Background(), p, "main", Options{MoSpeedTools: &tools}); err == nil {
		t.Error("output with = accepted")
	}
}

func TestBuildMoSpeedNotSetUp(t *testing.T) {
	p := newProject(t, mospeedToml, copyFiles(mospeedFiles))
	s := settings.Default()
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || len(res.Diagnostics) != 1 || res.Diagnostics[0].Key != KeyMoSpeedNoJar {
		t.Fatalf("%+v", res.Diagnostics)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "main.prg")); err == nil {
		t.Error("a program was written")
	}
}

func TestResolveMoSpeed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts as programs")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Cleanup(settings.SetExtraDirs(func() []string { return nil }))
	t.Setenv("JAVA_HOME", "")
	s := settings.Default()
	if _, d := ResolveMoSpeed(s); d == nil || d.Key != KeyMoSpeedNoJar || d.Message == "" || d.Severity != toolchain.Error {
		t.Fatalf("no jar: %+v", d)
	}
	s.Tools.MoSpeedJar = "rel/basicv2.jar"
	if _, d := ResolveMoSpeed(s); d == nil || d.Key != KeyMoSpeedBadJar || d.Arg != "rel/basicv2.jar" {
		t.Fatalf("relative jar: %+v", d)
	}
	jar := filepath.Join(bin, "basicv2.jar")
	if err := os.WriteFile(jar, []byte("PK"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Tools.MoSpeedJar = jar
	withJavaProbe(t, func(string) bool { return false })
	if _, d := ResolveMoSpeed(s); d == nil || d.Key != KeyMoSpeedNoJava {
		t.Fatalf("no java: %+v", d)
	}
	java := executable(t, bin, "java", "#!/bin/sh\n")
	withJavaProbe(t, func(path string) bool { return path == java })
	tools, d := ResolveMoSpeed(s)
	if d != nil || tools.Jar != jar || tools.Java != java {
		t.Fatalf("ok: %+v %+v", tools, d)
	}
	s.Tools.Java = executable(t, t.TempDir(), "java", "#!/bin/sh\n")
	if _, d := ResolveMoSpeed(s); d == nil || d.Key != KeyMoSpeedBadJava || d.Arg != s.Tools.Java {
		t.Fatalf("bad java: %+v", d)
	}
}

// realMoSpeedSettings returns settings with the jar of the environment, or
// skips the test.
func realMoSpeedSettings(t *testing.T) settings.Settings {
	t.Helper()
	if os.Getenv("PAGEZERO_MOSPEED_TESTS") != "1" {
		t.Skip("set PAGEZERO_MOSPEED_TESTS=1 and PAGEZERO_MOSPEED_JAR to run")
	}
	s := settings.Default()
	s.Tools.MoSpeedJar = os.Getenv("PAGEZERO_MOSPEED_JAR")
	if _, d := ResolveMoSpeed(s); d != nil {
		t.Skipf("MOSpeed not available: %s", d.Message)
	}
	return s
}

// TestBuildMoSpeedReal compiles a small program with the real MOSpeed. It
// runs only with PAGEZERO_MOSPEED_TESTS=1 and tools.mospeed_jar set in the
// environment (PAGEZERO_MOSPEED_JAR), and a working Java.
func TestBuildMoSpeedReal(t *testing.T) {
	s := realMoSpeedSettings(t)
	files := map[string]string{"src/main.bas": "10 poke 53280,5\r\n20 poke 53281,6\r\n30 print \"hello\"\r\n40 goto 30\r\n"}
	p := newProject(t, mospeedToml, files)
	res, err := Build(context.Background(), p, "main", Options{Settings: s, Timeout: 2 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("build failed: %+v\n%s", res.Diagnostics, res.ToolOutput)
	}
	if res.LoadAddress != 0x0801 {
		t.Errorf("load address %#x", res.LoadAddress)
	}
	runInVICE(t, res.Output)
	// A debug build maps BASIC lines to addresses.
	res, err = Build(context.Background(), p, "main", Options{Settings: s, Profile: project.ProfileDebug, Timeout: 2 * time.Minute})
	if err != nil || !res.OK || res.Debug == nil {
		t.Fatalf("debug build: %v %+v", err, res)
	}
	t.Logf("debug warnings: %v", res.Debug.Warnings)
	for line := 1; line <= 4; line++ {
		t.Logf("source line %d: %+v", line, res.Debug.AddrsOf("src/main.bas", line))
	}
	if len(res.Debug.AddrsOf("src/main.bas", 3)) == 0 {
		t.Error("source line 3 has no address")
	}
	// A syntax error maps to its line.
	files["src/main.bas"] = "10 print \"a\"\r\n20 poke 1,\r\n"
	p = newProject(t, mospeedToml, files)
	res, err = Build(context.Background(), p, "main", Options{Settings: s, Timeout: 2 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !res.HasErrors() {
		t.Fatalf("a broken program built: %+v", res)
	}
	t.Logf("diagnostics: %+v", res.Diagnostics)
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].File != "src/main.bas" || res.Diagnostics[0].Line != 2 {
		t.Errorf("the error is not at src/main.bas:2: %+v", res.Diagnostics)
	}
	// A syntax error, and a jump to a line that is not there (an assembler
	// error, reported at the line that jumps).
	for src, want := range map[string]struct {
		line int
		text string
	}{
		"10 print \"a\"\r\n20 foo bar\r\n":     {2, "Syntax error"},
		"10 print \"a\"\r\n20 goto 99\r\n":     {2, "Missing line number in BASIC program: 99"},
		"start:\r\nprint \"a\"\r\nfoo bar\r\n": {3, "Syntax error"},
	} {
		p = newProject(t, mospeedToml, map[string]string{"src/main.bas": src})
		res, err = Build(context.Background(), p, "main", Options{Settings: s, Timeout: 2 * time.Minute})
		if err != nil || res.OK || len(res.Diagnostics) != 1 {
			t.Errorf("%q: %v %+v", src, err, res)
			continue
		}
		if d := res.Diagnostics[0]; d.Line != want.line || !strings.Contains(d.Message, want.text) {
			t.Errorf("%q: %+v", src, d)
		}
	}
	// A source with labels: the debug build maps the renumbered lines back.
	p = newProject(t, mospeedToml, map[string]string{"src/main.bas": "start:\r\npoke 53280,5\r\nprint \"hi\"\r\ngoto start\r\n"})
	res, err = Build(context.Background(), p, "main", Options{Settings: s, Profile: project.ProfileDebug, Timeout: 2 * time.Minute})
	if err != nil || !res.OK || res.Debug == nil {
		t.Fatalf("label build: %v %+v", err, res)
	}
	for line := 2; line <= 4; line++ {
		if len(res.Debug.AddrsOf("src/main.bas", line)) == 0 {
			t.Errorf("label source: line %d has no address (warnings %v)", line, res.Debug.Warnings)
		}
	}
}

// realVICE starts a real VICE with no program (PAGEZERO_VICE_TESTS=1, x64sc
// on PATH, -sounddev dummy) and attaches the debugger; it returns nil when
// VICE is not asked for. The tests load the program through the monitor, as
// the debugger does, and set breakpoints first. (A program given to
// vice.Launch with -autostart loads too; it was only a read of the memory of a
// running VICE that looked as if it did not: such a read can be stale, so the
// tests pause before they read.)
func realVICE(t *testing.T) (*vice.Session, *debugger.Session) {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Log("PAGEZERO_VICE_TESTS is not 1: the program is not run in VICE")
		return nil, nil
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Logf("%s is not on PATH: the program is not run in VICE", vice.DefaultExeName())
		return nil, nil
	}
	exe, _ = filepath.Abs(exe)
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
	vs, err := vice.Launch(context.Background(), cfg, vice.Program{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dbg, err := debugger.Attach(ctx, vs.Client(), debugger.Options{})
	if err != nil {
		vs.Stop()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		dbg.Close()
		vs.Stop()
	})
	return vs, dbg
}

// runInVICE loads the program in a real VICE and waits for the border colour
// the program pokes (5) to show up at $D020.
func runInVICE(t *testing.T, prg string) {
	t.Helper()
	vs, dbg := realVICE(t)
	if vs == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := dbg.Autostart(ctx, prg, debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		time.Sleep(time.Second)
		// A running emulator answers memory reads from the monitor's own view
		// of the machine; pause it for a read that shows what the CPU sees.
		if err := dbg.Pause(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := dbg.WaitStopped(ctx); err != nil {
			t.Fatal(err)
		}
		c, cc := context.WithTimeout(context.Background(), 5*time.Second)
		mem, err := vs.Client().MemoryGet(c, binmon.MemoryRange{Start: 0xD020, End: 0xD020})
		cc()
		t.Logf("border %x %v", mem, err)
		if err == nil && len(mem) == 1 && mem[0]&0x0f == 5 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("border colour at $D020 did not become 5 (last read %v, err %v)", mem, err)
		}
		if err := dbg.Continue(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// TestMoSpeedRealBreakpointOnBasicLine builds a program with MOSpeed in the
// debug profile, puts a breakpoint at the address the debug info gives for a
// BASIC line, runs the program in a real VICE and checks that it stops there
// and that the stop maps back to the source line. Gated like
// TestBuildMoSpeedReal, and by PAGEZERO_VICE_TESTS=1.
func TestMoSpeedRealBreakpointOnBasicLine(t *testing.T) {
	s := realMoSpeedSettings(t)
	files := map[string]string{"src/main.bas": "10 poke 53280,5\r\n20 poke 53281,6\r\n30 for i=1 to 3\r\n40 print \"hello\"\r\n50 next i\r\n60 goto 60\r\n"}
	p := newProject(t, mospeedToml, files)
	res, err := Build(context.Background(), p, "main", Options{Settings: s, Profile: project.ProfileDebug, Timeout: 2 * time.Minute})
	if err != nil || !res.OK || res.Debug == nil {
		t.Fatalf("debug build: %v %+v", err, res)
	}
	vs, dbg := realVICE(t)
	if vs == nil {
		return
	}
	// Source line 4 is BASIC line 40, inside the loop: the breakpoint is hit
	// again and again.
	ranges := res.Debug.AddrsOf("src/main.bas", 4)
	if len(ranges) == 0 {
		t.Fatalf("source line 4 has no address (warnings %v)", res.Debug.Warnings)
	}
	addr := uint16(ranges[0].Start)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := dbg.AddBreakpoint(ctx, debugger.BreakpointSpec{Addr: addr}); err != nil {
		t.Fatal(err)
	}
	if err := dbg.Autostart(ctx, res.Output, debugger.AutostartOptions{}); err != nil {
		t.Fatal(err)
	}
	st, err := dbg.WaitStopped(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.PC != addr || st.Reason != debugger.ReasonBreakpoint {
		t.Fatalf("stopped at %#04x for %v, want %#04x for a breakpoint", st.PC, st.Reason, addr)
	}
	if l, ok := res.Debug.LineAt(st.PC); !ok || l.File != "src/main.bas" || l.Line != 4 || l.Basic != 40 {
		t.Errorf("LineAt(%#04x) = %+v %v", st.PC, l, ok)
	}
	// The border was set by the lines before the breakpoint.
	mem, err := vs.Client().MemoryGet(ctx, binmon.MemoryRange{Start: 0xD020, End: 0xD020})
	if err != nil || mem[0]&0x0f != 5 {
		t.Errorf("border %v, %v", mem, err)
	}
}
