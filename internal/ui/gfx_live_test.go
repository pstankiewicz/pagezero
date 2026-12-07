package ui

import (
	"strings"
	"testing"
	"time"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/gfxed"
)

func TestLiveEditSendsMemoryWrites(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	ss := gfx.NewSpriteSet(1)
	ed, err := gfxed.NewEditor(r.s.tr, ss)
	if err != nil {
		t.Fatal(err)
	}
	r.s.addGfx(ed)

	// Off by default: an edit writes nothing.
	if err := ed.Edit(func() error { return ss.Sprite(0).Set(0, 0, 1) }); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if n := r.fake.Count("WriteMemory"); n != 0 {
		t.Fatalf("%d writes with live edit off", n)
	}

	if err := ed.SetLiveAddr("$2000"); err != nil {
		t.Fatal(err)
	}
	ed.SetLive(true)
	waitCalls(t, r, 1)
	calls := r.fake.Calls()
	if got := calls[len(calls)-1]; !strings.HasPrefix(got, "WriteMemory cpu 2000 80 00 00") {
		t.Fatalf("enabling pushed %q", got)
	}

	if err := ed.Edit(func() error { return ss.Sprite(0).Set(1, 0, 1) }); err != nil {
		t.Fatal(err)
	}
	waitCalls(t, r, 2)
	calls = r.fake.Calls()
	if got := calls[len(calls)-1]; got != "WriteMemory cpu 2000 c0" {
		t.Fatalf("stroke pushed %q, want a one-byte patch", got)
	}
}

func waitCalls(t *testing.T, r *debugRig, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if r.fake.Count("WriteMemory") >= n {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("expected %d writes, got %v", n, r.fake.Calls())
}
