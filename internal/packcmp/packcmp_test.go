package packcmp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/project"
	"pagezero/internal/settings"
)

// stubPacked is a packed program made by hand: the BASIC line "SYS 2064", and
// at $0810 a loop that copies the five bytes at $0830 to $C000 and jumps there.
func stubPacked(payload []byte) []byte {
	b := make([]byte, 0x30+len(payload))
	copy(b, []byte{0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '4', 0x00, 0x00, 0x00})
	copy(b[0x0F:], []byte{
		0xA2, 0x00, // LDX #0
		0xBD, 0x30, 0x08, // LDA $0830,X
		0x9D, 0x00, 0xC0, // STA $C000,X
		0xE8,       // INX
		0xE0, 0x05, // CPX #5
		0xD0, 0xF5, // BNE loop
		0x4C, 0x00, 0xC0, // JMP $C000
	})
	copy(b[0x2F:], payload)
	return append([]byte{0x01, 0x08}, b...)
}

// the program: five bytes at $C000
var orig = []byte{0x00, 0xC0, 0xA9, 0x01, 0x60, 0xEA, 0xEA}

func TestMeasure(t *testing.T) {
	packed := stubPacked(orig[2:])
	m, err := Measure(context.Background(), packed, orig, 0xC000, 0)
	if err != nil {
		t.Fatal(err)
	}
	// 5 rounds of LDX/LDA/STA/INX/CPX/BNE: about 85 cycles
	if m.Cycles < 50 || m.Cycles > 200 || m.Differs {
		t.Errorf("%+v", m)
	}
	// the result differs from the original
	bad := append([]byte(nil), orig...)
	bad[3] = 0x77
	if m, err := Measure(context.Background(), packed, bad, 0xC000, 0); err != nil || !m.Differs {
		t.Errorf("differs: %+v %v", m, err)
	}
	// it never reaches another entry point: timeout
	if _, err := Measure(context.Background(), packed, orig, 0xC123, 5000); !errors.Is(err, ErrTimeout) {
		t.Errorf("timeout: %v", err)
	}
	// no SYS line
	if _, err := Measure(context.Background(), []byte{0, 0xC0, 0x60, 0x60, 0x60, 0x60, 0x60, 0x60, 0x60}, orig, 0xC000, 0); !errors.Is(err, ErrNoSys) {
		t.Errorf("no sys: %v", err)
	}
	// cancelled: an endless loop at the start address stops
	loop := stubPacked(nil)
	copy(loop[2+0x0F:], []byte{0x4C, 0x10, 0x08})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Measure(ctx, loop, orig, 0xC000, 1<<40); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
	// a JAM opcode
	jam := stubPacked(nil)
	jam[2+0x0F] = 0x02
	if _, err := Measure(context.Background(), jam, orig, 0xC000, 0); !errors.Is(err, ErrJammed) {
		t.Errorf("jam: %v", err)
	}
	// too big a file
	if _, err := Measure(context.Background(), append(stubPacked(nil), make([]byte, 0x10000)...), orig, 0xC000, 0); err == nil {
		t.Error("an oversized program was accepted")
	}
}

const fakeEnv = "PAGEZERO_FAKE_PACKCMP"

func TestMain(m *testing.M) {
	if os.Getenv(fakeEnv) != "" {
		os.Exit(fakePacker(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakePacker writes the stub for every packer but zx0, which gets raw bytes.
func fakePacker(args []string) int {
	j := strings.Join(args, " ")
	out := args[len(args)-1]
	data := stubPacked(orig[2:])
	switch {
	case strings.Contains(j, "sfx"): // exomizer sfx ... -o out in; dali --sfx ... -o out in
		for i, a := range args {
			if a == "-o" {
				out = args[i+1]
			}
		}
	case strings.HasPrefix(j, "-f "):
		data = []byte{1, 2, 3}
	}
	if os.Getenv("FAKE_HANG") != "" && strings.Contains(j, "-x ") {
		data = stubPacked(nil)
		copy(data[2+0x0F:], []byte{0x4C, 0x10, 0x08})
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return 1
	}
	return 0
}

func compareInput(t *testing.T) Input {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEnv, "1")
	prg := filepath.Join(t.TempDir(), "main.prg")
	if err := os.WriteFile(prg, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	s := settings.Default()
	s.Tools.Exomizer, s.Tools.TSCrunch, s.Tools.ZX0 = exe, exe, exe
	s.Tools.Dali = filepath.Join(t.TempDir(), "no-such-dali")
	t.Setenv("PATH", t.TempDir())
	return Input{Settings: s, Program: prg, Entry: 0xC000, Start: 0xC000, HasStart: true, MaxCycles: 100000}
}

func TestCompare(t *testing.T) {
	in := compareInput(t)
	var seen []string
	rows, err := Compare(context.Background(), in, func(done, total int, id string) {
		seen = append(seen, id)
		if total != 4 {
			t.Errorf("total %d", total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 || strings.Join(seen, ",") != "exomizer,tscrunch,dali,zx0," {
		t.Fatalf("rows %d, progress %v", len(rows), seen)
	}
	by := map[string]Row{}
	for _, r := range rows {
		by[r.ID] = r
	}
	if r := by["exomizer"]; r.Status != OK || r.Size != len(stubPacked(orig[2:])) || r.Cycles == 0 || r.Frames <= 0 || r.Percent <= 100 {
		t.Errorf("exomizer: %+v", r)
	}
	if r := by["tscrunch"]; r.Status != OK || r.Differs {
		t.Errorf("tscrunch: %+v", r)
	}
	if r := by["dali"]; r.Status != Missing {
		t.Errorf("dali: %+v", r)
	}
	if r := by["zx0"]; r.Status != DataOnly || r.Size != 3 || r.Cycles != 0 {
		t.Errorf("zx0: %+v", r)
	}
}

func TestCompareTimeoutAndCancel(t *testing.T) {
	in := compareInput(t)
	t.Setenv("FAKE_HANG", "1")
	rows, err := Compare(context.Background(), in, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ID == "tscrunch" && r.Status != Timeout {
			t.Errorf("tscrunch: %+v", r)
		}
		if r.ID == "exomizer" && r.Status != OK {
			t.Errorf("exomizer: %+v", r)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Compare(ctx, in, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
	// a program that is not a program file
	in.Program = filepath.Join(t.TempDir(), "nope.prg")
	if _, err := Compare(context.Background(), in, nil); err == nil {
		t.Error("missing program accepted")
	}
	_ = bytes.Equal
}

func TestClip(t *testing.T) {
	got := clip("a\x00b\n" + strings.Repeat("x", 500))
	if len(got) > maxDetail || strings.ContainsAny(got, "\x00\n") {
		t.Errorf("%q", got)
	}
}

func TestBuildTarget(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pagezero.toml"),
		[]byte("[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\npack = \"exomizer\"\npack_options = [\"-q\"]\n\n[[targets]]\nname = \"disk\"\nlanguage = \"basic\"\nsources = [\"b.bas\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	var gotTarget project.Target
	good := func(ctx context.Context, bp *project.Project, name string) (*build.Result, error) {
		tg, _ := bp.Target(name)
		gotTarget = *tg
		abs, err := bp.Resolve(tg.Output)
		if err != nil {
			return nil, err
		}
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		prg := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '4', 0x00, 0x00, 0x00, 0x60}
		_ = os.WriteFile(abs, prg, 0o644)
		return &build.Result{OK: true, Output: abs}, nil
	}
	b, err := BuildTarget(context.Background(), p, "main", good)
	if err != nil {
		t.Fatal(err)
	}
	if b.Entry != 2064 || b.HasStart || gotTarget.Pack != "" || len(gotTarget.PackOptions) != 0 ||
		!strings.Contains(gotTarget.Output, ".pagezero-compare") || len(b.Options["exomizer"]) != 1 {
		t.Errorf("built %+v, target %+v", b, gotTarget)
	}
	if p.Targets[0].Pack != "exomizer" {
		t.Error("the project was changed")
	}
	b.Cleanup()
	if _, err := os.Stat(filepath.Join(root, "build", ".pagezero-compare")); err == nil {
		t.Error("files left behind")
	}
	if _, err := BuildTarget(context.Background(), p, "disk", good); !errors.Is(err, ErrNotProgram) {
		t.Errorf("disk: %v", err)
	}
	if _, err := BuildTarget(context.Background(), p, "x", good); !errors.Is(err, ErrNoTarget) {
		t.Errorf("unknown: %v", err)
	}
	bad := func(context.Context, *project.Project, string) (*build.Result, error) { return &build.Result{}, nil }
	if _, err := BuildTarget(context.Background(), p, "main", bad); !errors.Is(err, ErrBuildFailed) {
		t.Errorf("failed build: %v", err)
	}
}
