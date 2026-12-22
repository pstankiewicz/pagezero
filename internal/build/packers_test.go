package build

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// sysPRG is a program file with the BASIC line "10 SYS 2064" and some bytes.
func sysPRG() []byte {
	return []byte{0x01, 0x08, 0x0C, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '4', 0x00, 0x00, 0x00, 0xA9, 0x01, 0x60}
}

func knownSettings(t *testing.T) settings.Settings {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "pack")
	s := settings.Default()
	s.Tools.Exomizer, s.Tools.TSCrunch, s.Tools.Dali, s.Tools.ZX0 = exe, exe, exe, exe
	return s
}

func TestPackFileKnownPackers(t *testing.T) {
	s := knownSettings(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.prg")
	if err := os.WriteFile(in, sysPRG(), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id   string
		pos  bool
		opts []string
		want string // the command line, joined with "|"
	}{
		// the start comes from the SYS line of the program
		{"tscrunch", true, []string{"-q", "-x2"}, "-q|-x2|0x0810|" + in + "|" + filepath.Join(dir, "out.prg")},
		{"dali", false, []string{"--small"}, "--small|--sfx|0x0810|-o|" + filepath.Join(dir, "out.prg") + "|" + in},
		{"exomizer", false, []string{"-q"}, "sfx|sys|-q|-o|" + filepath.Join(dir, "out.prg") + "|" + in},
		{"zx0", true, nil, "-f|" + filepath.Join(dir, "out.prg") + ".in|" + filepath.Join(dir, "out.prg")},
	}
	for _, c := range cases {
		logf := filepath.Join(dir, c.id+".log")
		t.Setenv("FAKE_PACK_LOG", logf)
		if c.pos {
			t.Setenv("FAKE_PACK_POSITIONAL", "1")
		} else {
			t.Setenv("FAKE_PACK_POSITIONAL", "")
		}
		out := filepath.Join(dir, "out.prg")
		_, problem, err := PackFile(context.Background(), s, PackFileRequest{ID: c.id, In: in, Out: out, Options: c.opts})
		if err != nil || problem != nil {
			t.Fatalf("%s: %v %+v", c.id, err, problem)
		}
		// the packer writes a temporary file next to out; show it as out
		parts := readLog(t, logf)
		for i, a := range parts {
			if strings.HasPrefix(filepath.Base(filepath.Dir(a)), ".pagezero-pack-") {
				parts[i] = out
				if filepath.Base(a) == "in.bin" {
					parts[i] = out + ".in"
				}
			}
		}
		got := strings.Join(parts, "|")
		if got != c.want {
			t.Errorf("%s: command line %q, want %q", c.id, got, c.want)
		}
		if _, err := os.Stat(out + ".in"); err == nil {
			t.Errorf("%s: the data copy was left behind", c.id)
		}
		if left, _ := filepath.Glob(filepath.Join(dir, ".pagezero-pack-*")); len(left) > 0 {
			t.Errorf("%s: the working folder was left behind: %v", c.id, left)
		}
	}
}

func TestPackFileProblems(t *testing.T) {
	s := knownSettings(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.prg")
	out := filepath.Join(dir, "out.prg")
	// no SYS line and no start: tscrunch and dali cannot be planned
	if err := os.WriteFile(in, []byte{0x00, 0xC0, 0xA9, 0x01, 0x60}, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"tscrunch", "dali"} {
		_, problem, err := PackFile(context.Background(), s, PackFileRequest{ID: id, In: in, Out: out})
		if err != nil || problem == nil || problem.Key != "bld_pack_no_start" {
			t.Errorf("%s without a start: %v %+v", id, err, problem)
		}
	}
	// pack_start given: fine
	t.Setenv("FAKE_PACK_POSITIONAL", "1")
	if _, problem, err := PackFile(context.Background(), s, PackFileRequest{ID: "tscrunch", In: in, Out: out, Start: 0xC000, HasStart: true}); err != nil || problem != nil {
		t.Errorf("tscrunch with a start: %v %+v", err, problem)
	}
	// the tool fails: its own message is kept
	t.Setenv("FAKE_PACK_FAIL", "1")
	_, problem, err := PackFile(context.Background(), s, PackFileRequest{ID: "dali", In: in, Out: out, Start: 0xC000, HasStart: true})
	if err != nil || problem == nil || !strings.Contains(problem.Message, "cannot pack the input") {
		t.Errorf("failing tool: %v %+v", err, problem)
	}
	t.Setenv("FAKE_PACK_FAIL", "")
	// a failed run keeps the old output and leaves no temporary file
	if err := os.WriteFile(out, []byte("old output"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_PACK_FAIL", "1")
	if _, problem, _ := PackFile(context.Background(), s, PackFileRequest{ID: "dali", In: in, Out: out, Start: 0xC000, HasStart: true}); problem == nil {
		t.Error("the failing tool gave no problem")
	}
	t.Setenv("FAKE_PACK_FAIL", "")
	if got, err := os.ReadFile(out); err != nil || string(got) != "old output" {
		t.Errorf("old output after a failed pack: %q %v", got, err)
	}
	if ents, _ := filepath.Glob(filepath.Join(dir, ".pagezero-pack-*")); len(ents) != 0 {
		t.Errorf("temporary files left: %v", ents)
	}
	// an option that names a file is refused before anything runs
	_, problem, err = PackFile(context.Background(), s, PackFileRequest{ID: "dali", In: in, Out: out, Start: 0xC000, HasStart: true, Options: []string{"--prefix-file", "/etc/passwd"}})
	if err != nil || problem == nil {
		t.Errorf("forbidden option: %v %+v", err, problem)
	}
}

func TestPackFileNotInstalled(t *testing.T) {
	s := settings.Default()
	s.Tools.TSCrunch = filepath.Join(t.TempDir(), "missing-tscrunch")
	t.Setenv("PATH", t.TempDir())
	_, problem, err := PackFile(context.Background(), s, PackFileRequest{ID: "tscrunch", In: "/x/in.prg", Out: "/x/out.prg"})
	if err != nil || problem == nil || problem.Key != "bld_pack_no_tool" || problem.Arg != "tscrunch" {
		t.Fatalf("%v %+v", err, problem)
	}
	_, problem, _ = PackFile(context.Background(), s, PackFileRequest{ID: "exomizer", In: "/x/in.prg", Out: "/x/out.prg"})
	if problem == nil || problem.Key != "bld_pack_no_exomizer" {
		t.Fatalf("exomizer: %+v", problem)
	}
}

func TestPackTSCrunchInBuild(t *testing.T) {
	p := packProject(t, "pack = \"tscrunch\"\npack_start = 0x0810\npack_options = [\"-q\", \"-b\"]\n")
	s := knownSettings(t)
	t.Setenv("FAKE_PACK_POSITIONAL", "1")
	logf := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_PACK_LOG", logf)
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.PackTool != "tscrunch" || res.PackedTo != 5 {
		t.Fatalf("result: %+v", res)
	}
	got := readLog(t, logf)
	if len(got) != 6 || strings.Join(got[:4], "|") != "-q|-b|-x|0x0810" {
		t.Errorf("command line %q", got)
	}
	leftovers(t, p)
}

func TestPackStartFromSysInBuild(t *testing.T) {
	var req toolchain.PackRequest
	req.ID = toolchain.PackDali
	dir := t.TempDir()
	f := filepath.Join(dir, "a.prg")
	if err := os.WriteFile(f, sysPRG(), 0o644); err != nil {
		t.Fatal(err)
	}
	fillStart(&req, f)
	if !req.HasStart || req.Start != 2064 {
		t.Fatalf("start: %+v", req)
	}
	// exomizer reads the SYS line itself; BASIC programs get nothing
	r2 := toolchain.PackRequest{ID: toolchain.PackExomizer}
	fillStart(&r2, f)
	r3 := toolchain.PackRequest{ID: toolchain.PackDali, Basic: true}
	fillStart(&r3, f)
	if r2.HasStart || r3.HasStart {
		t.Errorf("unexpected start: %+v %+v", r2, r3)
	}
}

// B47-P3: a link planted at the old predictable name <out>.in is not
// written through.
func TestPackFileZX0IgnoresPlantedLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	s := knownSettings(t)
	t.Setenv("FAKE_PACK_LOG", filepath.Join(t.TempDir(), "log"))
	t.Setenv("FAKE_PACK_POSITIONAL", "1")
	dir := t.TempDir()
	in := filepath.Join(dir, "in.prg")
	if err := os.WriteFile(in, sysPRG(), 0o644); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(dir, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.prg")
	if err := os.Symlink(victim, out+".in"); err != nil {
		t.Fatal(err)
	}
	if _, problem, err := PackFile(context.Background(), s, PackFileRequest{ID: "zx0", In: in, Out: out}); err != nil || problem != nil {
		t.Fatalf("%v %+v", err, problem)
	}
	if b, _ := os.ReadFile(victim); string(b) != "keep" {
		t.Fatalf("the link target was overwritten: %q", b)
	}
}
