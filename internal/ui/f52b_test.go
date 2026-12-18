package ui

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

// B36-R1: a click on a Rewind point selects it; a double click or Enter
// restores the machine.
func TestRewindRowsSelectOnClickRestoreOnDoubleClickOrEnter(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         basicSrc,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	uf := undoFake{Session: fake, to: make(chan uint64, 8), info: &debugger.RewindInfo{
		Entries: []debugger.RewindEntry{{ID: 7, K: 100, Kind: debugger.RewindStop}, {ID: 8, K: 900, Kind: debugger.RewindStop}},
		Current: 8, CurrentK: 900, HasCurrent: true,
	}}
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return uf, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.plainBasicDock = true
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabRewind)
	r.frame()
	d := r.s.dbg
	var second zone // newest first: row 1 is point 7
	for _, z := range d.zones {
		if z.kind == zRow && z.arg == 1 {
			second = z
		}
	}
	if second.act == nil {
		t.Fatal("no row zone on the Rewind tab")
	}
	got := func() []uint64 {
		var ids []uint64
		for {
			select {
			case id := <-uf.to:
				ids = append(ids, id)
			case <-time.After(200 * time.Millisecond):
				return ids
			}
		}
	}
	now := time.Now()
	d.clickAt = now
	r.s.clickZone(second)
	if ids := got(); len(ids) != 0 || d.sel[tabRewind] != 2 {
		t.Fatalf("a single click: restored %v, sel %d", ids, d.sel[tabRewind])
	}
	d.clickAt = now.Add(100 * time.Millisecond)
	r.s.clickZone(second)
	if ids := got(); len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("a double click restored %v, want [7]", ids)
	}
	d.listKey(key.NameReturn)
	if ids := got(); len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("Enter restored %v, want [7]", ids)
	}
}
