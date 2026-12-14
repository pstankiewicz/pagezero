package ide

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/snapshot"
)

func TestSnapshotSaveAndRestore(t *testing.T) {
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	st, err := snapshot.Open(r.proj.Root)
	if err != nil {
		t.Fatal(err)
	}
	fake.Mem[0x0900] = 0x11
	if err := r.ctl.SaveSnapshot(st, "before the bug", "note"); err != nil {
		t.Fatal(err)
	}
	s := r.wait("saved", func(s Status) bool { return s.Kind == KindSnapshotSaved && !s.Busy })
	if s.Snapshot != "before the bug" {
		t.Fatalf("status %+v", s)
	}
	list, err := st.List()
	if err != nil || len(list) != 1 || list[0].Note != "note" || list[0].Target != "main" {
		t.Fatalf("list %+v %v", list, err)
	}
	if list[0].Build != r.ctl.BuildStamp() {
		t.Fatalf("build %q, running %q", list[0].Build, r.ctl.BuildStamp())
	}
	fake.Mem[0x0900] = 0x22
	if err := r.ctl.RestoreSnapshot(st, list[0].ID); err != nil {
		t.Fatal(err)
	}
	r.wait("restored", func(s Status) bool { return s.Kind == KindSnapshotRestored && !s.Busy })
	if fake.Mem[0x0900] != 0x11 || fake.Count("LoadSnapshot") != 1 {
		t.Fatalf("memory %02x calls %q", fake.Mem[0x0900], fake.Calls())
	}
	// An unknown snapshot and a failing VICE are reported, not fatal.
	if err := r.ctl.RestoreSnapshot(st, "../../x"); err != nil {
		t.Fatal(err)
	}
	s = r.wait("unknown", func(s Status) bool { return s.Kind == KindSnapshotFailed && !s.Busy })
	if !errors.Is(s.Err, snapshot.ErrNotFound) {
		t.Fatalf("err %v", s.Err)
	}
	fake.Fail = fmt.Errorf("vice said no")
	if err := r.ctl.SaveSnapshot(st, "x", ""); err != nil {
		t.Fatal(err)
	}
	r.wait("failed", func(s Status) bool {
		return s.Kind == KindSnapshotFailed && !s.Busy && s.Err != nil && s.Err.Error() == "vice said no"
	})
	if l, _ := st.List(); len(l) != 1 {
		t.Fatalf("a failed save is listed: %+v", l)
	}
}

func TestSnapshotNeedsARunningProgram(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	st, _ := snapshot.Open(r.proj.Root)
	if err := r.ctl.SaveSnapshot(st, "", ""); !errors.Is(err, ErrNoSession) {
		t.Fatalf("save: %v", err)
	}
	if err := r.ctl.RestoreSnapshot(st, "x"); !errors.Is(err, ErrNoSession) {
		t.Fatalf("restore: %v", err)
	}
}

func TestFileStampFollowsContent(t *testing.T) {
	d := t.TempDir()
	a, b := filepath.Join(d, "a.prg"), filepath.Join(d, "b.prg")
	os.WriteFile(a, []byte{1, 2, 3}, 0o600)
	os.WriteFile(b, []byte{1, 2, 3}, 0o600)
	if fileStamp(a) == "" || fileStamp(a) != fileStamp(b) {
		t.Fatalf("same content: %q %q", fileStamp(a), fileStamp(b))
	}
	os.WriteFile(b, []byte{1, 2, 4}, 0o600)
	if fileStamp(a) == fileStamp(b) {
		t.Fatal("different content, same stamp")
	}
	if fileStamp(filepath.Join(d, "none")) != "" || fileStamp(d) != "" {
		t.Fatal("a missing file or a folder has a stamp")
	}
}

func TestBuildStampStaysWhileBuildOnlyRunsDuringSession(t *testing.T) {
	r, _ := startAsmDebug(t)
	defer r.ctl.Shutdown()
	before := r.ctl.BuildStamp()
	if before == "" {
		t.Fatal("no stamp for a running program")
	}
	writeSrc(t, r, fmt.Sprintf(asmSrc, 9))
	st := r.job(Job{Target: "main"})
	if st.Kind != KindBuilt || st.Result == nil || !st.Result.OK {
		t.Fatalf("build %+v", st)
	}
	if now := fileStamp(st.Result.Output); now == before {
		t.Fatal("the build did not change the file on disk; the test proves nothing")
	}
	if got := r.ctl.BuildStamp(); got != before {
		t.Fatalf("stamp followed the file on disk: %q, emulator still runs %q", got, before)
	}
	// Apply Changes puts the new build into the emulator: the stamp follows.
	seq := r.ctl.Status().Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	r.wait("reload", func(s Status) bool { return s.Kind == KindReloaded && s.Seq > seq && !s.Busy })
	if got := r.ctl.BuildStamp(); got == before || got != fileStamp(st.Result.Output) {
		t.Fatalf("stamp after apply %q (before %q)", got, before)
	}
}
