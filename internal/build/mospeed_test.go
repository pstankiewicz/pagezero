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
ok) echo "Compiling $src..."; printf '\001\010\000\000\000' > "$t"; exit 0;;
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
		" -nlangopt=false -target=main.prg " + filepath.Join(p.Root, "src", "main.bas")
	if strings.TrimSpace(string(args)) != want {
		t.Errorf("args:\n%s\nwant:\n%s", args, want)
	}
	cwd, _ := os.ReadFile(filepath.Join(dir, "cwd.txt"))
	if got, _ := filepath.EvalSymlinks(strings.TrimSpace(string(cwd))); got != realPath(filepath.Join(p.Root, "build")) {
		t.Errorf("cwd %q", got)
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

// TestBuildMoSpeedReal compiles a small program with the real MOSpeed. It
// runs only with PAGEZERO_MOSPEED_TESTS=1 and tools.mospeed_jar set in the
// environment (PAGEZERO_MOSPEED_JAR), and a working Java.
func TestBuildMoSpeedReal(t *testing.T) {
	if os.Getenv("PAGEZERO_MOSPEED_TESTS") != "1" {
		t.Skip("set PAGEZERO_MOSPEED_TESTS=1 and PAGEZERO_MOSPEED_JAR to run")
	}
	s := settings.Default()
	s.Tools.MoSpeedJar = os.Getenv("PAGEZERO_MOSPEED_JAR")
	if _, d := ResolveMoSpeed(s); d != nil {
		t.Skipf("MOSpeed not available: %s", d.Message)
	}
	files := map[string]string{"src/main.bas": "10 poke 53280,5\r\n20 poke 53281,6\r\n30 print \"hello\"\r\n40 goto 40\r\n"}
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
}

// runInVICE starts the program in a real VICE (PAGEZERO_VICE_TESTS=1, x64sc
// on PATH, -sounddev dummy) and waits for the border colour the program
// pokes (5) to show up at $D020. It skips when VICE is not asked for.
func runInVICE(t *testing.T, prg string) {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Log("PAGEZERO_VICE_TESTS is not 1: the program was not run in VICE")
		return
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Logf("%s is not on PATH: the program was not run in VICE", vice.DefaultExeName())
		return
	}
	exe, _ = filepath.Abs(exe)
	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: prg})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	deadline := time.Now().Add(20 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		mem, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Start: 0xD020, End: 0xD020})
		cancel()
		if err == nil && len(mem) == 1 && mem[0]&0x0f == 5 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("border colour at $D020 did not become 5 (last read %v, err %v)", mem, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
