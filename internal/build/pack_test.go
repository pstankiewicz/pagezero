package build

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// runFakePack stands in for exomizer and for a user's packer. It records its
// command line in $FAKE_PACK_LOG and writes the packed file named after "-o"
// (exomizer style) or the argument "OUT=" (custom style).
func runFakePack(args []string) int {
	if log := os.Getenv("FAKE_PACK_LOG"); log != "" {
		_ = os.WriteFile(log, []byte(strings.Join(args, "\n")), 0o644)
	}
	if cnt := os.Getenv("FAKE_PACK_COUNT"); cnt != "" {
		if f, err := os.OpenFile(cnt, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = f.WriteString("x")
			f.Close()
		}
	}
	var in, out string
	for i, a := range args {
		switch {
		case a == "-o" && i+1 < len(args):
			out = args[i+1]
		case strings.HasPrefix(a, "OUT="):
			out = strings.TrimPrefix(a, "OUT=")
		case strings.HasPrefix(a, "IN="):
			in = strings.TrimPrefix(a, "IN=")
		}
	}
	if in == "" && len(args) > 0 {
		in = args[len(args)-1]
	}
	if os.Getenv("FAKE_PACK_POSITIONAL") != "" && len(args) >= 2 {
		// tscrunch and zx0 style: "... in out"
		in, out = args[len(args)-2], args[len(args)-1]
	}
	if os.Getenv("FAKE_PACK_FAIL") != "" {
		os.Stderr.WriteString("exomizer 3.1\nerror: cannot pack the input\nWarning: odd\nreduced 12%\n")
		return 1
	}
	data, err := os.ReadFile(in)
	if err != nil || out == "" {
		os.Stderr.WriteString("error: no input\n")
		return 1
	}
	switch os.Getenv("FAKE_PACK_MODE") {
	case "empty":
		_ = os.WriteFile(out, nil, 0o644)
	case "huge":
		_ = os.WriteFile(out, make([]byte, maxPRG+1), 0o644)
	case "none":
		_ = os.Remove(out)
	case "bigger":
		_ = os.WriteFile(out, append([]byte{0x01, 0x08}, append(data, make([]byte, 30)...)...), 0o644)
	default:
		_ = os.WriteFile(out, []byte{0x01, 0x08, 0xa9, 0x01, 0x60}, 0o644)
	}
	return 0
}

const packToml = "[[targets]]\nname = \"main\"\nassembler = \"zpasm\"\nsources = [\"main.asm\"]\n"

func packProject(t *testing.T, extra string) *project.Project {
	t.Helper()
	return newProject(t, packToml+extra, map[string]string{"main.asm": goodSrc})
}

func packSettings(t *testing.T) settings.Settings {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "pack")
	s := settings.Default()
	s.Tools.Exomizer = exe
	s.Packers["mine"] = settings.Packer{Program: exe, Args: []string{"IN={in}", "OUT={out}", "start={start}"}}
	s.Packers["nostart"] = settings.Packer{Program: exe, Args: []string{"IN={in}", "OUT={out}"}}
	return s
}

func readLog(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(b), "\n")
}

func leftovers(t *testing.T, p *project.Project) {
	t.Helper()
	ents, _ := os.ReadDir(filepath.Join(p.Root, "build"))
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".pagezero-") {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestPackExomizerSfx(t *testing.T) {
	p := packProject(t, "pack = \"exomizer\"\npack_start = 0x0810\npack_options = [\"-q\", \"-p5\"]\n")
	s := packSettings(t)
	logf := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_PACK_LOG", logf)
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.PackTool != "exomizer" {
		t.Fatalf("result: %+v", res)
	}
	if res.PackedFrom != 8 || res.PackedTo != 5 || res.Size != 5 || res.LoadAddress != 0x0801 {
		t.Fatalf("sizes: from %d to %d size %d load %x", res.PackedFrom, res.PackedTo, res.Size, res.LoadAddress)
	}
	args := readLog(t, logf)
	if len(args) != 7 || args[0] != "sfx" || args[1] != "0x0810" || args[2] != "-q" || args[3] != "-p5" || args[4] != "-o" ||
		args[6] != res.Output {
		t.Fatalf("exomizer command line: %q (output %s)", args, res.Output)
	}
	if filepath.Dir(args[5]) != filepath.Dir(res.Output) {
		t.Fatalf("temporary output %q is not next to %q", args[5], res.Output)
	}
	got, _ := os.ReadFile(res.Output)
	if !bytes.Equal(got, []byte{0x01, 0x08, 0xa9, 0x01, 0x60}) {
		t.Fatalf("output file: % x", got)
	}
	leftovers(t, p)
}

func TestPackExomizerDefaultsToSys(t *testing.T) {
	p := packProject(t, "pack = \"exomizer\"\n")
	s := packSettings(t)
	logf := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_PACK_LOG", logf)
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	if args := readLog(t, logf); len(args) != 5 || args[0] != "sfx" || args[1] != "sys" {
		t.Fatalf("command line: %q", args)
	}
}

func TestPackFailureKeepsUnpackedOutput(t *testing.T) {
	p := packProject(t, "pack = \"exomizer\"\n")
	s := packSettings(t)
	t.Setenv("FAKE_PACK_FAIL", "1")
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !res.HasErrors() || res.Debug != nil {
		t.Fatalf("a failing packer must fail the build: %+v", res)
	}
	var msgs []string
	for _, d := range res.Diagnostics {
		msgs = append(msgs, d.Tool+"|"+d.Message)
	}
	joined := strings.Join(msgs, "\n")
	if !strings.Contains(joined, "exomizer|cannot pack the input") || !strings.Contains(joined, "exomizer|odd") {
		t.Fatalf("diagnostics: %q", msgs)
	}
	if strings.Contains(joined, "reduced") || strings.Contains(joined, "3.1") {
		t.Fatalf("statistics lines must not become diagnostics: %q", msgs)
	}
	got, err := os.ReadFile(filepath.Join(p.Root, "build", "main.prg"))
	if err != nil || len(got) != 8 {
		t.Fatalf("the unpacked PRG should stay: %v %d", err, len(got))
	}
	leftovers(t, p)
}

func TestPackRejectsBadPackerOutput(t *testing.T) {
	for _, mode := range []string{"empty", "huge", "none"} {
		t.Run(mode, func(t *testing.T) {
			p := packProject(t, "pack = \"exomizer\"\n")
			s := packSettings(t)
			t.Setenv("FAKE_PACK_MODE", mode)
			res, err := Build(context.Background(), p, "main", Options{Settings: s})
			if err != nil {
				t.Fatal(err)
			}
			if res.OK || !res.HasErrors() {
				t.Fatalf("a bad packer output must fail: %+v", res)
			}
			if got, _ := os.ReadFile(filepath.Join(p.Root, "build", "main.prg")); len(got) != 8 {
				t.Fatalf("the unpacked PRG should stay, got %d bytes", len(got))
			}
			leftovers(t, p)
		})
	}
}

func TestPackBiggerIsAWarning(t *testing.T) {
	p := packProject(t, "pack = \"exomizer\"\n")
	s := packSettings(t)
	t.Setenv("FAKE_PACK_MODE", "bigger")
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Key == "bld_pack_bigger" && d.Severity != 0 {
			found = true
		}
	}
	if !found || res.PackedTo <= res.PackedFrom {
		t.Fatalf("expected a warning: %+v", res)
	}
}

func TestPackProblemsAreKeyed(t *testing.T) {
	cases := []struct {
		name, extra, key string
		edit             func(*settings.Settings)
	}{
		{"exomizer missing", "pack = \"exomizer\"\n", "bld_pack_no_exomizer", func(s *settings.Settings) {
			s.Tools.Exomizer = filepath.Join(os.TempDir(), "no-such-dir", "exomizer")
		}},
		{"unknown packer", "pack = \"nope\"\n", "bld_pack_unknown", nil},
		{"program missing", "pack = \"mine\"\npack_start = 2064\n", "bld_pack_bad_program", func(s *settings.Settings) {
			s.Packers["mine"] = settings.Packer{Program: filepath.Join(os.TempDir(), "no-such-dir", "pk")}
		}},
		{"start needed", "pack = \"mine\"\n", "bld_pack_no_start", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := packProject(t, c.extra)
			s := packSettings(t)
			if c.edit != nil {
				c.edit(&s)
			}
			res, err := Build(context.Background(), p, "main", Options{Settings: s})
			if err != nil {
				t.Fatal(err)
			}
			if res.OK || len(res.Diagnostics) == 0 || res.Diagnostics[len(res.Diagnostics)-1].Key != c.key {
				t.Fatalf("want key %s: %+v", c.key, res.Diagnostics)
			}
		})
	}
}

func TestPackCustomPackerPlaceholders(t *testing.T) {
	p := packProject(t, "pack = \"mine\"\npack_start = 2064\n")
	s := packSettings(t)
	logf := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_PACK_LOG", logf)
	res, err := Build(context.Background(), p, "main", Options{Settings: s})
	if err != nil || !res.OK || res.PackTool != "mine" {
		t.Fatalf("%v %+v", err, res)
	}
	args := readLog(t, logf)
	if len(args) != 3 || args[0] != "IN="+res.Output || !strings.HasPrefix(args[1], "OUT="+filepath.Dir(res.Output)) || args[2] != "start=0x0810" {
		t.Fatalf("command line: %q", args)
	}
}

func TestPackNeverNamesAProgram(t *testing.T) {
	for _, key := range []string{"pack_program", "pack_args", "pack_command"} {
		toml := packToml + "pack = \"exomizer\"\n" + key + " = \"/bin/sh\"\n"
		if _, err := project.Parse([]byte(toml), t.TempDir()); err == nil {
			t.Errorf("%s must not be accepted in a project", key)
		}
	}
}
