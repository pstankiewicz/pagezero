package ui

import (
	"errors"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
)

func TestHistoryTabReadsOnlyWhenShownAndOncePerStop(t *testing.T) {
	r := newDebugRig(t)
	r.fake.Hist = []debugger.HistoryEntry{
		{PC: 0x080D, Bytes: []byte{0xA2, 0x00}, Text: "LDX #$00", P: debugger.FlagU},
		{PC: 0x080F, Bytes: []byte{0x20, 0x1A, 0x08}, Text: "JSR $081A", P: debugger.FlagU},
	}
	r.startDebugging()
	r.stopAt(1)
	r.frame()
	// The call stack tab is the first: no history is read for it.
	if n := r.fake.Count("History"); n != 0 {
		t.Fatalf("history read for another tab: %v", r.fake.Calls())
	}
	if len(r.s.dockTabNames()) != int(numTabs) {
		t.Fatalf("%d tab names for %d tabs", len(r.s.dockTabNames()), numTabs)
	}

	r.s.selectTab(tabHistory)
	waitFake(t, "history read", func() bool { return r.fake.Count("History 64") == 1 })
	r.waitFor("history in the snapshot", func() bool { return r.s.dbg.have && len(r.s.dbg.snap.History) == 2 })
	r.frame()
	// Newest first; a click on a row without a source line shows its bytes.
	if h := r.s.dbg.snap.History; h[0].PC != 0x080F || h[1].PC != 0x080D {
		t.Fatalf("%+v", h)
	}
	var hit func()
	for _, z := range r.s.dbg.zones {
		// The second history row: below the group and panel rows, right of
		// the registers, two rows down (the first is the heading).
		top := r.s.dbg.bodyTop() + r.s.dbg.metric.Dp(2)
		if z.r.Min.Y == top+2*r.s.dbg.rowH && z.r.Min.X > 30*r.s.dbg.cw {
			hit = z.act
		}
	}
	if hit == nil {
		t.Fatalf("no clickable row: %d zones", len(r.s.dbg.zones))
	}
	hit() // the second row: $080D
	if row := r.s.dbg.snap.History[1]; row.HasLine {
		// The build's own line table knows the address: the source opens.
		if line, _ := r.s.ed.Caret(); row.File != "a.bas" || line != row.Line-1 {
			t.Fatalf("the click went to line %d, row is %s:%d", line+1, row.File, row.Line)
		}
	} else if r.s.dbg.tab != tabMemory || r.s.dbg.memAddr != 0x080D {
		t.Fatalf("tab %d, address %#04x", r.s.dbg.tab, r.s.dbg.memAddr)
	}

	// Back on the history tab at the same stop: it is not read again.
	r.s.selectTab(tabHistory)
	r.waitFor("snapshot", func() bool { return r.s.dbg.have && len(r.s.dbg.snap.History) == 2 })
	// Let every background read end before the program moves on: a read that
	// is still queued would otherwise run against the next stop and count as
	// a read of it.
	r.waitFor("the reads to end", func() bool { return !r.s.dbg.busy && !r.s.dbg.again })
	if n := r.fake.Count("History"); n != 1 {
		t.Fatalf("%d reads for one stop", n)
	}
	// A hidden dock reads nothing at the next stop; showing it reads once.
	r.s.toggleDock()
	r.fake.StopAt(0xA7D8, debugger.ReasonStep, "a.bas", 2)
	r.waitFor("stop", func() bool { return r.s.dbgStatus.Stopped() && r.s.dbgStatus.Stop.Line == 2 })
	r.frame()
	if n := r.fake.Count("History"); n != 1 {
		t.Fatalf("a hidden dock read the history: %d reads", n)
	}
	r.s.toggleDock()
	waitFake(t, "second read", func() bool { return r.fake.Count("History") == 2 })
}

func TestHistoryTabSaysWhyItIsEmpty(t *testing.T) {
	r := newDebugRig(t)
	r.fake.HistErr = debugger.ErrHistoryMoved
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabHistory)
	r.waitFor("error in the snapshot", func() bool {
		return r.s.dbg.have && r.s.dbg.snap.Errs[ide.WantHistory] != ""
	})
	r.frame() // draws the message without panicking

	r.fake.HistErr = errors.Join(debugger.ErrUnsupported)
	r.fake.StopAt(0xA7D8, debugger.ReasonStep, "a.bas", 2)
	r.waitFor("none", func() bool { return r.s.dbg.have && r.s.dbg.snap.HistoryNone })
	r.frame()
}

// A click on a history row selects it; a double click or Enter acts on it,
// as in the other lists (B34-R1).
func TestDockListRowsSelectOnClickActOnDoubleClickOrEnter(t *testing.T) {
	r := newDebugRig(t)
	r.fake.Hist = []debugger.HistoryEntry{
		{PC: 0x080D, Bytes: []byte{0xA2, 0x00}, Text: "LDX #$00", P: debugger.FlagU},
		{PC: 0x080F, Bytes: []byte{0x20, 0x1A, 0x08}, Text: "JSR $081A", P: debugger.FlagU},
	}
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabHistory)
	r.waitFor("history", func() bool { return r.s.dbg.have && len(r.s.dbg.snap.History) == 2 })
	r.frame()
	d := r.s.dbg
	acted := 0
	rows := 0
	for i := range d.zones {
		if d.zones[i].kind == zRow {
			rows++
			d.zones[i].act = func() { acted++ }
		}
	}
	if rows != 2 {
		t.Fatalf("%d row zones", rows)
	}
	var second zone
	for _, z := range d.zones {
		if z.kind == zRow && z.arg == 1 {
			second = z
		}
	}
	now := time.Now()
	d.clickAt = now
	r.s.clickZone(second)
	if d.sel[tabHistory] != 2 || acted != 0 {
		t.Fatalf("a click: sel %d, acted %d", d.sel[tabHistory], acted)
	}
	d.clickAt = now.Add(100 * time.Millisecond)
	r.s.clickZone(second)
	if acted != 1 {
		t.Fatalf("a double click acted %d times", acted)
	}
	d.clickAt = now.Add(time.Second)
	r.s.clickZone(second)
	d.clickAt = now.Add(2 * time.Second)
	r.s.clickZone(second)
	if acted != 1 {
		t.Fatalf("two slow clicks acted: %d", acted)
	}
	// Up moves the selection, Enter acts on it.
	d.listKey(key.NameUpArrow)
	if d.sel[tabHistory] != 1 {
		t.Fatalf("Up: sel %d", d.sel[tabHistory])
	}
	d.listKey(key.NameReturn)
	if acted != 2 {
		t.Fatalf("Enter acted %d times in all", acted)
	}
}
