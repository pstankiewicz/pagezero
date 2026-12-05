package ide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/disk"
)

const tsbProject = "[[targets]]\nsources = [\"a.tsb\"]\n"

func loaderRig(t *testing.T) (*rig, string) {
	t.Helper()
	r := newRig(t, map[string]string{"a.tsb": "10 cls\n"}, tsbProject)
	loader := filepath.Join(t.TempDir(), "tsb.prg")
	if err := os.WriteFile(loader, []byte{1, 8, 0, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	r.set.Dialects["tsb"] = loader
	return r, loader
}

// The disk version of TSB is a PRG: VICE autostarts it, the IDE waits for its
// prompt and then puts the program in without a reset.
func TestDialectLoaderPRG(t *testing.T) {
	r, loader := loaderRig(t)
	r.start(true)
	cfg := <-r.launches
	prog := <-r.progs
	if cfg.Cartridge.Path != "" || prog.Path != loader {
		t.Fatalf("cartridge %+v, program %+v", cfg.Cartridge, prog)
	}
	if got := <-r.loaded; got != "wait:"+loader {
		t.Fatalf("first %q", got)
	}
	if got := <-r.loaded; got != "run:"+filepath.Join(r.proj.Root, "build", "main.prg") {
		t.Fatalf("second %q", got)
	}
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning })
}

func TestDialectLoaderFailureStopsVICE(t *testing.T) {
	r, _ := loaderRig(t)
	r.loaderFn = func(context.Context, Session, string) error { return errors.New("no prompt") }
	r.start(true)
	st := r.wait("crashed", func(st Status) bool { return st.Kind == KindCrashed })
	if st.Err == nil {
		t.Errorf("status %+v", st)
	}
	s := <-r.sessions
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stops == 0 {
		t.Error("VICE was left running")
	}
}

// A .d64 works as the image too: VICE autostarts its first program.
func TestDialectLoaderD64(t *testing.T) {
	r := newRig(t, map[string]string{"a.tsb": "10 cls\n"}, tsbProject)
	w, err := disk.New(disk.Options{Name: "TSB"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Add("loader", disk.PRG, []byte{1, 8, 0, 0}); err != nil {
		t.Fatal(err)
	}
	img, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tsb.d64")
	if err := os.WriteFile(path, img, 0o644); err != nil {
		t.Fatal(err)
	}
	r.set.Dialects["tsb"] = path
	r.start(true)
	cfg := <-r.launches
	prog := <-r.progs
	if cfg.Cartridge.Path != "" || prog.Path != path {
		t.Fatalf("cartridge %+v, program %+v", cfg.Cartridge, prog)
	}
	if got := <-r.loaded; got != "wait:"+path {
		t.Fatalf("first %q", got)
	}
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning })
}
