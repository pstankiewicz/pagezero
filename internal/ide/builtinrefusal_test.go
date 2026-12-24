package ide

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/disk"
	"pagezero/internal/machine"
	"pagezero/internal/project"
)

// What the built-in debugger refuses (and Debug then sends to VICE).
func TestBuiltinRefusal(t *testing.T) {
	cases := []struct {
		name string
		res  build.Result
		mach machine.Profile
		want error
	}{
		{"plain prg", build.Result{Output: "/p/out.prg"}, machine.C64, nil},
		{"basic", build.Result{Language: project.LangBASIC, Output: "/p/out.prg"}, machine.C64, ErrBuiltinBasic},
		{"disk image", build.Result{Language: project.LangDisk, Output: "/p/out.d64"}, machine.C64, nil},
		{"d64 output", build.Result{Output: "/p/out.d64"}, machine.C64, nil},
		{"d71 output", build.Result{Output: "/p/out.D71"}, machine.C64, nil},
		{"d81 output", build.Result{Output: "/p/out.d81"}, machine.C64, nil},
		{"loader disk", build.Result{Language: project.LangDisk, Output: "/p/out.d64", Loader: "spindle"}, machine.C64, ErrBuiltinExtension},
		{"tape image", build.Result{Language: project.LangDisk, Output: "/p/out.t64"}, machine.C64, ErrBuiltinNotPRG},
		{"tap output", build.Result{Output: "/p/out.tap"}, machine.C64, ErrBuiltinNotPRG},
		{"cartridge", build.Result{Language: project.LangCart, Output: "/p/out.crt"}, machine.C64, ErrBuiltinNotPRG},
		{"extension", build.Result{Dialect: "simons", Output: "/p/out.prg"}, machine.C64, ErrBuiltinExtension},
		{"vic20", build.Result{Output: "/p/out.prg"}, machine.VIC20, ErrBuiltinMachine},
	}
	for _, c := range cases {
		if got := builtinRefusal(&c.res, c.mach); !errors.Is(got, c.want) || (c.want == nil && got != nil) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The start address of a disk build is the SYS of its first PRG.
func TestStartOptionsDiskImage(t *testing.T) {
	w, err := disk.New(disk.Options{Name: "T", ID: "01"})
	if err != nil {
		t.Fatal(err)
	}
	stub := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '1', 0x00, 0x00, 0x00, 0x60}
	if err := w.Add("GAME", disk.PRG, stub); err != nil {
		t.Fatal(err)
	}
	img, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "game.d64")
	if err := os.WriteFile(p, img, 0o600); err != nil {
		t.Fatal(err)
	}
	got := startOptions(&build.Result{Output: p}, machine.C64)
	if !got.HasStartAddr || got.StartAddr != 0x080D {
		t.Fatalf("%+v", got)
	}
}
