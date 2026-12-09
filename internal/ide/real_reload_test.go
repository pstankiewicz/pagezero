package ide

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/snapshot"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// Apply Changes and snapshots against a real VICE:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/ide/ -run RealReload -v
//
// The program keeps the value of its immediate in $C100 and counts its start
// in $C101, so a test can tell a reload (the count stays 1) from a restart.

const reloadSrc = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
        lda #0
        sta $c101
        inc $c101
loop    lda #%d
        sta $c100
        jmp loop
`

const reloadProject = "[[targets]]\nname = \"main\"\nassembler = \"zpasm\"\nsources = [\"main.asm\"]\n"

type memReader func(addr uint16) byte

func (r *realDebug) src(n int) {
	r.t.Helper()
	writeFile(r.t, r.prj.Root, "main.asm", fmt.Sprintf(reloadSrc, n))
}

func (r *realDebug) waitMem(what string, read memReader, addr uint16, want byte) {
	r.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if read(addr) == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.t.Fatalf("%s: $%04X is $%02X, want $%02X", what, addr, read(addr), want)
}

func (r *realDebug) debugReader() memReader {
	return func(addr uint16) byte {
		d := r.ctl.Debug()
		if d == nil {
			return 0xFF
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		v, err := d.sess.ReadMemory(ctx, debugger.BankCPU, addr, 1)
		if err != nil || len(v.Data) != 1 {
			r.t.Logf("read $%04X: %v", addr, err)
			return 0xFE
		}
		return v.Data[0]
	}
}

func (r *realDebug) plainReader() memReader {
	return func(addr uint16) byte {
		s := vice.Active()
		if s == nil {
			return 0xFF
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		defer func() { _ = s.Client().Resume(ctx) }()
		b, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Start: addr, End: addr})
		if err != nil || len(b) != 1 {
			return 0xFE
		}
		return b[0]
	}
}

func (r *realDebug) waitKind(what string, k Kind, after uint64) Status {
	r.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		st := r.ctl.Status()
		if st.Seq > after && st.Kind == k && !st.Busy {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.t.Fatalf("timed out waiting for %s; status %+v err %v", what, r.ctl.Status(), r.ctl.Status().Err)
	return Status{}
}

func testReload(t *testing.T, debug bool) {
	r := newRealDebug(t, map[string]string{"main.asm": fmt.Sprintf(reloadSrc, 1)}, reloadProject)
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true, Debug: debug}); err != nil {
		t.Fatal(err)
	}
	read := r.plainReader()
	if debug {
		read = r.debugReader()
	}
	r.waitMem("start", read, 0xC100, 1)
	r.waitMem("start count", read, 0xC101, 1)

	// Same size, one byte changed: no restart, the new value shows up.
	r.src(9)
	seq := r.ctl.Status().Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st := r.waitKind("reload", KindReloaded, seq)
	if st.Reload.Bytes != 1 {
		t.Fatalf("reload %+v", st.Reload)
	}
	r.waitMem("reloaded", read, 0xC100, 9)
	if got := read(0xC101); got != 1 {
		t.Fatalf("the program was restarted (start count %d)", got)
	}

	// With a jump to the loop label the program goes on from there.
	r.src(5)
	seq = r.ctl.Status().Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{Jump: "loop"}); err != nil {
		t.Fatal(err)
	}
	st = r.waitKind("reload with jump", KindReloaded, seq)
	if !st.Reload.Jumped || st.Reload.Jump != 0x0815 {
		t.Fatalf("reload %+v", st.Reload)
	}
	r.waitMem("jumped", read, 0xC100, 5)
	if got := read(0xC101); got != 1 {
		t.Fatalf("the program was restarted (start count %d)", got)
	}

	// A bigger program cannot be patched: it is refused, with the reason,
	// and the old program runs on.
	writeFile(t, r.prj.Root, "main.asm", fmt.Sprintf(reloadSrc, 3)+"        nop\n")
	seq = r.ctl.Status().Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st = r.waitKind("refused", KindReloadRefused, seq)
	if st.Reload.Reason != ReloadSize {
		t.Fatalf("reload %+v", st.Reload)
	}
	if got := read(0xC100); got != 5 || read(0xC101) != 1 {
		t.Fatalf("after a refusal: $C100 %d", got)
	}
}

func TestRealReloadDebug(t *testing.T) { testReload(t, true) }
func TestRealReloadPlain(t *testing.T) { testReload(t, false) }

// A reload keeps the breakpoints: one set on the loop still stops after it.
func TestRealReloadKeepsBreakpoints(t *testing.T) {
	r := newRealDebug(t, map[string]string{"main.asm": fmt.Sprintf(reloadSrc, 1)}, reloadProject)
	r.ctl.Breakpoints.Toggle("main.asm", 8) // sta $c100
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.waitStop("first stop", 0)
	r.wantStop("first stop", st, "main.asm", 8, debugger.ReasonBreakpoint)
	r.ctl.Debug().Continue()
	r.waitStop("second stop", st.Debug.Gen)

	r.src(4)
	seq := r.ctl.Status().Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	r.waitKind("reload", KindReloaded, seq)
	// The program was stopped at the breakpoint; let it run and it stops again.
	gen := r.ctl.Status().Debug.Gen
	r.ctl.Debug().Continue()
	st = r.waitStop("stop after the reload", gen)
	r.wantStop("stop after the reload", st, "main.asm", 8, debugger.ReasonBreakpoint)
}

func TestRealSnapshotSaveRestore(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprintf("debug=%v", debug), func(t *testing.T) {
			r := newRealDebug(t, map[string]string{"main.asm": fmt.Sprintf(reloadSrc, 1)}, reloadProject)
			if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true, Debug: debug}); err != nil {
				t.Fatal(err)
			}
			read := r.plainReader()
			if debug {
				read = r.debugReader()
			}
			r.waitMem("start", read, 0xC100, 1)
			set := func(v byte) {
				if debug {
					ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
					defer cancel()
					if err := r.ctl.Debug().sess.WriteMemory(ctx, debugger.BankCPU, 0xC103, []byte{v}); err != nil {
						t.Fatal(err)
					}
					return
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				defer func() { _ = vice.Active().Client().Resume(ctx) }()
				if err := vice.Active().Client().MemorySet(ctx, binmon.MemMain, 0, 0xC103, []byte{v}, false); err != nil {
					t.Fatal(err)
				}
			}
			store, err := snapshot.Open(r.prj.Root)
			if err != nil {
				t.Fatal(err)
			}
			set(0xAA)
			seq := r.ctl.Status().Seq
			if err := r.ctl.SaveSnapshot(store, "before the bug", ""); err != nil {
				t.Fatal(err)
			}
			st := r.waitKind("saved", KindSnapshotSaved, seq)
			if st.Snapshot != "before the bug" {
				t.Fatalf("status %+v", st)
			}
			list, err := store.List()
			if err != nil || len(list) != 1 || list[0].Size < 1000 {
				t.Fatalf("list %+v %v", list, err)
			}
			set(0xBB)
			r.waitMem("changed", read, 0xC103, 0xBB)
			seq = r.ctl.Status().Seq
			if err := r.ctl.RestoreSnapshot(store, list[0].ID); err != nil {
				t.Fatal(err)
			}
			r.waitKind("restored", KindSnapshotRestored, seq)
			r.waitMem("restored", read, 0xC103, 0xAA)
			// The program runs on after the restore.
			r.waitMem("running", read, 0xC100, 1)
		})
	}
}

func writeFile(t *testing.T, root, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
