package build

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// runFakeSpin stands in for spin. It logs its command line, its working
// folder and the script ($FAKE_SPIN_LOG), and writes the disk named by -o.
func runFakeSpin(args []string) int {
	if log := os.Getenv("FAKE_SPIN_LOG"); log != "" {
		wd, _ := os.Getwd()
		script, _ := os.ReadFile(args[len(args)-1])
		_ = os.WriteFile(log, []byte(strings.Join(args, "\n")+"\n--cwd\n"+wd+"\n--script\n"+string(script)), 0o644)
	}
	if os.Getenv("FAKE_SPIN_SLEEP") != "" {
		time.Sleep(30 * time.Second)
	}
	if os.Getenv("FAKE_SPIN_FAIL") != "" {
		os.Stderr.WriteString("spin: fopen: data/music.sid: No such file or directory\n")
		return 1
	}
	out := ""
	for i, a := range args {
		if a == "-o" && i+1 < len(args) {
			out = args[i+1]
		}
	}
	if os.Getenv("FAKE_SPIN_NOOUT") != "" {
		return 0
	}
	_ = os.WriteFile(out, make([]byte, 174848), 0o644)
	os.Stderr.WriteString(out + ": 557 blocks free (538 for DOS).\n")
	return 0
}

const trackmoToml = `
[[targets]]
name = "intro"
assembler = "zpasm"
sources = ["intro.asm"]

[[targets]]
name = "part2"
assembler = "zpasm"
sources = ["part2.asm"]

[[targets]]
name = "demo"
language = "disk"
loader = "spindle"
tracks = 40
entry = 0x0810
parts = [
  { target = "intro" },
  { file = "data/music.sid", load = 0x1000, offset = 0x7e, with_previous = true },
  { target = "part2" },
]
`

func trackmoProject(t *testing.T) *project.Project {
	t.Helper()
	return newProject(t, trackmoToml, map[string]string{
		"intro.asm": goodSrc, "part2.asm": goodSrc, "data/music.sid": "PSID" + strings.Repeat("\x00", 200),
	})
}

func spinSettings(t *testing.T) settings.Settings {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "spin")
	s := settings.Default()
	s.Tools.Spindle = exe
	return s
}

func TestTrackmoBuild(t *testing.T) {
	p := trackmoProject(t)
	logf := filepath.Join(t.TempDir(), "log.txt")
	t.Setenv("FAKE_SPIN_LOG", logf)
	res, err := Build(context.Background(), p, "demo", Options{Settings: spinSettings(t)})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Loader != "spindle" || res.Size != 174848 || filepath.Base(res.Output) != "demo.d64" {
		t.Fatalf("result: %+v", res)
	}
	log := strings.Join(readLog(t, logf), "\n")
	for _, want := range []string{"-F\n", "-e\n810\n", "-t\ndemo\n", "-i\n01\n", "--cwd\n", "--script\n# Written by PageZero",
		"\"build/intro.prg\"\n\"data/music.sid\" 1000 7e\n\n\"build/part2.prg\"\n"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if !strings.Contains(log, "--cwd\n"+p.Root) && !strings.Contains(log, filepath.Base(p.Root)) {
		t.Errorf("not run in the project folder:\n%s", log)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "demo.spin")); err != nil {
		t.Errorf("script not in build/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "demo.spin")); err == nil {
		t.Error("script written into the sources")
	}
	leftovers(t, p)
}

func TestTrackmoSpinFails(t *testing.T) {
	p := trackmoProject(t)
	t.Setenv("FAKE_SPIN_FAIL", "1")
	res, err := Build(context.Background(), p, "demo", Options{Settings: spinSettings(t)})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !res.HasErrors() {
		t.Fatalf("%+v", res)
	}
	d := res.Diagnostics[len(res.Diagnostics)-1]
	if d.File != "data/music.sid" || !strings.Contains(d.Message, "No such file") || d.Tool != "spindle" {
		t.Errorf("diagnostic: %+v", d)
	}
	if _, err := os.Stat(res.Output); err == nil {
		t.Error("output left behind")
	}
	leftovers(t, p)
}

func TestTrackmoNoDisk(t *testing.T) {
	p := trackmoProject(t)
	t.Setenv("FAKE_SPIN_NOOUT", "1")
	// the temporary file exists but is empty: no disk
	res, err := Build(context.Background(), p, "demo", Options{Settings: spinSettings(t)})
	if err != nil || res.OK || !res.HasErrors() {
		t.Fatalf("%v %+v", err, res)
	}
	leftovers(t, p)
}

func TestTrackmoNoTool(t *testing.T) {
	p := trackmoProject(t)
	s := settings.Default()
	s.Tools.Spindle = filepath.Join(t.TempDir(), "missing-spin")
	t.Setenv("PATH", t.TempDir())
	res, err := Build(context.Background(), p, "demo", Options{Settings: s})
	if err != nil || res.OK || len(res.Diagnostics) == 0 || res.Diagnostics[0].Key != KeySpindleNoTool || res.Diagnostics[0].Arg != "spindle" {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestTrackmoPartFailsToBuild(t *testing.T) {
	p := newProject(t, trackmoToml, map[string]string{"intro.asm": "  bogus_op\n", "part2.asm": goodSrc, "data/music.sid": "x"})
	logf := filepath.Join(t.TempDir(), "log.txt")
	t.Setenv("FAKE_SPIN_LOG", logf)
	res, err := Build(context.Background(), p, "demo", Options{Settings: spinSettings(t)})
	if err != nil || res.OK || !res.HasErrors() {
		t.Fatalf("%v %+v", err, res)
	}
	if _, err := os.Stat(logf); err == nil {
		t.Error("spin ran although a part did not build")
	}
}

func TestTrackmoMissingDataFile(t *testing.T) {
	p := newProject(t, trackmoToml, map[string]string{"intro.asm": goodSrc, "part2.asm": goodSrc})
	res, err := Build(context.Background(), p, "demo", Options{Settings: spinSettings(t)})
	if err != nil || res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Key == KeySpindleInput && d.File == "data/music.sid" {
			found = true
		}
	}
	if !found {
		t.Errorf("%+v", res.Diagnostics)
	}
}

func TestTrackmoCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process kill timing differs on Windows")
	}
	p := trackmoProject(t)
	t.Setenv("FAKE_SPIN_SLEEP", "1")
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(1500 * time.Millisecond); cancel() }()
	start := time.Now()
	res, err := Build(ctx, p, "demo", Options{Settings: spinSettings(t)})
	if err == nil && (res == nil || res.OK) {
		t.Fatalf("cancel not noticed: %+v", res)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	leftovers(t, p)
}

func TestTrackmoRealSpin(t *testing.T) {
	prog := os.Getenv("PAGEZERO_TEST_SPIN")
	if prog == "" {
		t.Skip("set PAGEZERO_TEST_SPIN to the path of a real spin to run this test")
	}
	p := trackmoProject(t)
	s := settings.Default()
	s.Tools.Spindle = prog
	res, err := Build(context.Background(), p, "demo", Options{Settings: s})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v %s", err, res.Diagnostics, res.ToolOutput)
	}
}
