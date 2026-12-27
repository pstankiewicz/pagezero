package ide

import (
	"context"
	"errors"
	"pagezero/internal/toolchain"
	"strings"
	"sync"
	"testing"
	"time"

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
		var got string
		err := attachRefusal(c.job, c.res, c.mach)
		if err != nil {
			got = err.Error()
			var k *toolchain.Keyed
			if !errors.As(err, &k) || !strings.HasPrefix(k.Key, "attach_") {
				t.Errorf("%s: not a keyed attach error: %#v", name, err)
			}
		}
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

const attachPreloadToml = `name = "p"
[[targets]]
name = "main"
sources = ["main.asm"]
[[targets]]
name = "lib"
sources = ["lib.asm"]
[[targets]]
name = "game"
output = "build/game.d64"
programs = [{ target = "main", name = "game" }]
preload = ["lib"]
`

func attachRig(t *testing.T) *rig {
	t.Helper()
	return newRig(t, map[string]string{"main.asm": "* = $0801\n rts\n", "lib.asm": "* = $c000\n rts\n"}, attachPreloadToml)
}

// R76-R1: a preload is refused with boot attach, not dropped.
func TestAttachRefusesPreload(t *testing.T) {
	r := attachRig(t)
	st := r.job(Job{Target: "game", Run: true, Attach: true})
	var k *toolchain.Keyed
	if st.Kind != KindError || !errors.As(st.Err, &k) || k.Key != "attach_preload" {
		t.Fatalf("status %v err %#v", st.Kind, st.Err)
	}
}

// typeSession is a session whose screen never shows READY.
type typeSession struct {
	*fakeSession
	seen  bool
	typed int
}

func (s *typeSession) TypeIfReady(_ context.Context, _, keys string, _ time.Duration) (bool, error) {
	if s.seen {
		s.typed++
	}
	return s.seen, nil
}

// R76-R2: no READY. in time means no typing and an error.
func TestTypeAttachNotReady(t *testing.T) {
	s := &typeSession{fakeSession: newFakeSession()}
	err := typeAttach(context.Background(), s, attachReady, "run\r", time.Second)
	var k *toolchain.Keyed
	if !errors.As(err, &k) || k.Key != "attach_not_ready" || s.typed != 0 {
		t.Fatalf("%#v typed %d", err, s.typed)
	}
	s.seen = true
	if err := typeAttach(context.Background(), s, attachReady, "run\r", time.Second); err != nil || s.typed != 1 {
		t.Fatalf("%v typed %d", err, s.typed)
	}
}

// R76-P2: the targets a preload names are built without the call's defines.
func TestPreloadTargetsGetNoDefines(t *testing.T) {
	r := newRig(t, map[string]string{"main.asm": "* = $0801\n rts\n", "lib.asm": "* = $c000\n rts\n"}, `name = "p"
[[targets]]
name = "main"
sources = ["main.asm"]
preload = ["lib"]
[[targets]]
name = "lib"
sources = ["lib.asm"]
`)
	var mu sync.Mutex
	seen := map[string]map[string]int64{}
	inner := r.ctl.deps.Build
	r.ctl.deps.Build = func(ctx context.Context, p *project.Project, target string, o build.Options) (*build.Result, error) {
		mu.Lock()
		seen[target] = o.Defines
		mu.Unlock()
		return inner(ctx, p, target, o)
	}
	r.job(Job{Target: "main", Run: true, Defines: map[string]int64{"debug": 0}})
	mu.Lock()
	defer mu.Unlock()
	if seen["main"]["debug"] != 0 || len(seen["main"]) != 1 {
		t.Errorf("main defines %v", seen["main"])
	}
	if d, ok := seen["lib"]; !ok || len(d) != 0 {
		t.Errorf("lib built=%v defines %v", ok, d)
	}
}
