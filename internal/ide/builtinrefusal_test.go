package ide

import (
	"errors"
	"testing"

	"pagezero/internal/build"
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
		{"disk image", build.Result{Language: project.LangDisk, Output: "/p/out.d64"}, machine.C64, ErrBuiltinNotPRG},
		{"d64 output", build.Result{Output: "/p/out.d64"}, machine.C64, ErrBuiltinNotPRG},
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
