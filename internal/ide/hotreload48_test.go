package ide

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

// Two changes 13 bytes apart: two writes.
func twoChangeSrc(a, b int) string {
	return "        * = $0810\n        lda #" + fmt.Sprint(a) + "\n" +
		strings.Repeat("        nop\n", 12) +
		"        ldx #" + fmt.Sprint(b) + "\nl       jmp l\n"
}

func startTwoChangeDebug(t *testing.T) (*rig, *idetest.Session) {
	t.Helper()
	r := newRig(t, map[string]string{"main.asm": twoChangeSrc(1, 1)}, asmProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy && st.Kind == KindRunning })
	return r, fake
}

// An Apply Changes that stops part way says how far it got, and the next one
// writes the rest instead of refusing the bytes it wrote itself (audit 48,
// A48-P6).
func TestApplyChangesPartialWriteLetsTheNextApplyFinish(t *testing.T) {
	r, fake := startTwoChangeDebug(t)
	defer r.ctl.Shutdown()
	fake.WriteFailAt, fake.WriteErr = 0x081F, context.DeadlineExceeded
	writeSrc(t, r, twoChangeSrc(2, 2))
	seq := r.ctl.Status().Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("the failure", func(st Status) bool { return st.Kind == KindReloadFailed && st.Seq > seq && !st.Busy })
	var part *ReloadPartialError
	if !errors.As(st.Err, &part) || part.Done != 1 || part.Total != 2 || !errors.Is(st.Err, context.DeadlineExceeded) {
		t.Fatalf("err %v", st.Err)
	}
	fake.WriteFailAt = 0
	seq = st.Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st = r.wait("the rest", func(st Status) bool { return st.Seq > seq && !st.Busy && st.Kind != KindBuilding })
	if st.Kind != KindReloaded || st.Reload.Bytes != 1 {
		t.Fatalf("status %v %+v err %v", st.Kind, st.Reload, st.Err)
	}
	if fake.Mem[0x0811] != 2 || fake.Mem[0x081F] != 2 {
		t.Fatalf("memory %02x %02x", fake.Mem[0x0811], fake.Mem[0x081F])
	}
}

// A jump after Apply Changes that fails says the bytes are in, and the
// program that was running runs on (audit 48, A48-R1).
func TestApplyChangesFailedJumpRunsOn(t *testing.T) {
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	fake.RegFail = errors.New("vice said no")
	writeSrc(t, r, fmt.Sprintf(asmSrc, 2))
	if err := r.ctl.ApplyChanges(ReloadOptions{Jump: "$0810"}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("the failure", func(st Status) bool { return st.Kind == KindReloadFailed && !st.Busy })
	var je *ReloadJumpError
	if !errors.As(st.Err, &je) || je.Addr != 0x0810 {
		t.Fatalf("err %v", st.Err)
	}
	if fake.Count("Pause") != 1 || fake.Count("Continue") != 1 || fake.State() != debugger.Running {
		t.Fatalf("state %v calls %q", fake.State(), fake.Calls())
	}
	if fake.Mem[0x0811] != 2 {
		t.Fatal("the change was not written")
	}
}
