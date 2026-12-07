package ide

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

const rebuildProject = `
[[targets]]
name = "main"
assembler = "zpasm-acme"
sources = ["main.asm"]

[[targets]]
name = "side"
assembler = "zpasm-acme"
sources = ["side.asm"]
`

const rebuildSrc = "* = $0801\n  lda #1\n  rts\n"

func rebuildRig(t *testing.T, side string) (*rig, *atomic.Int32) {
	t.Helper()
	r := newRig(t, map[string]string{"main.asm": rebuildSrc, "side.asm": side}, rebuildProject)
	var n atomic.Int32
	r.buildFn = func(context.Context) error { n.Add(1); return nil }
	return r, &n
}

func (r *rig) job(j Job) Status {
	r.t.Helper()
	j.Project = r.proj
	if err := r.ctl.Start(j); err != nil {
		r.t.Fatal(err)
	}
	return r.wait("job", idle)
}

func TestRebuildTargetBuildsOnlyTheTargetAndForcesIt(t *testing.T) {
	r, n := rebuildRig(t, rebuildSrc)
	if st := r.job(Job{Target: "main"}); st.Kind != KindBuilt || st.Result.Skipped {
		t.Fatalf("first: %+v", st)
	}
	if st := r.job(Job{Target: "main"}); !st.Result.Skipped {
		t.Fatal("an unchanged target should be skipped")
	}
	before := n.Load()
	st := r.job(Job{Target: "main", Rebuild: true})
	if st.Kind != KindBuilt || st.Result.Skipped || n.Load()-before != 1 {
		t.Fatalf("Rebuild: skipped=%v builds=%d", st.Result.Skipped, n.Load()-before)
	}
	if _, err := os.Stat(filepath.Join(r.proj.Root, "build", "side.prg")); err == nil {
		t.Fatal("Rebuild of one target built another one")
	}
}

func TestRebuildAllBuildsEveryTargetAgain(t *testing.T) {
	r, n := rebuildRig(t, rebuildSrc)
	r.job(Job{Target: "main"})
	r.job(Job{Target: "side"})
	side := filepath.Join(r.proj.Root, "build", "side.prg")
	if err := os.Remove(side); err != nil {
		t.Fatal(err)
	}
	// Make the other target's output stale in a way only a forced build fixes:
	// the file is there with the right content, so a normal build would skip it.
	if err := os.WriteFile(side, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := n.Load()
	st := r.job(Job{Target: "main", RebuildAll: true})
	if st.Kind != KindBuilt || st.Result.Skipped || st.Result.Target != "main" {
		t.Fatalf("Rebuild All: %+v", st)
	}
	if got := n.Load() - before; got != 2 {
		t.Fatalf("expected both targets to build, got %d builds", got)
	}
	data, err := os.ReadFile(side)
	if err != nil || string(data) == "old" {
		t.Fatalf("the other target was not rebuilt: %q %v", data, err)
	}
	// Afterwards the targets are up to date again.
	if st := r.job(Job{Target: "side"}); !st.Result.Skipped {
		t.Fatal("the cache should be refreshed by Rebuild All")
	}
}

func TestRebuildAllFailsWhenAnotherTargetFails(t *testing.T) {
	r, _ := rebuildRig(t, "* = $0801\n  bogus_opcode\n")
	st := r.job(Job{Target: "main", RebuildAll: true})
	if st.Kind != KindBuildFailed || st.Result.OK || st.Errors == 0 {
		t.Fatalf("a failing target must fail Rebuild All: %+v", st)
	}
	if len(st.Diagnostics) == 0 {
		t.Fatal("the problems of the other target are missing")
	}
	// A plain build of the good target still works and does not touch the other.
	if st := r.job(Job{Target: "main"}); st.Kind != KindBuilt {
		t.Fatalf("%+v", st)
	}
}
