package ide

import (
	"strings"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/machine"
	"pagezero/internal/project"
)

func TestAttachRefusal(t *testing.T) {
	c64 := machine.Default()
	disk := &build.Result{Output: "/p/build/g.d64"}
	for name, c := range map[string]struct {
		job  Job
		res  *build.Result
		mach machine.Profile
		want string
	}{
		"ok":      {Job{Attach: true}, disk, c64, ""},
		"ok d81":  {Job{Attach: true}, &build.Result{Output: `C:\p\g.D81`}, c64, ""},
		"debug":   {Job{Attach: true, Debug: true}, disk, c64, "without the debugger"},
		"prg":     {Job{Attach: true}, &build.Result{Output: "/p/g.prg"}, c64, "disk image"},
		"tape":    {Job{Attach: true}, &build.Result{Output: "/p/g.t64"}, c64, "disk image"},
		"cart":    {Job{Attach: true}, &build.Result{Output: "/p/g.d64", Language: project.LangCart}, c64, "plain disk"},
		"dialect": {Job{Attach: true}, &build.Result{Output: "/p/g.d64", Dialect: "simons"}, c64, "plain disk"},
	} {
		got := attachRefusal(c.job, c.res, c.mach)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
