package ide

import (
	"context"
	"errors"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
)

func entry(pc uint16, text string, cycle uint64, b ...byte) debugger.HistoryEntry {
	return debugger.HistoryEntry{PC: pc, Bytes: b, Text: text, Cycle: cycle, HasCycle: true, P: debugger.FlagU}
}

func debugWithFake(t *testing.T) (*rig, *idetest.Session, *Debug) {
	t.Helper()
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	d := r.ctl.Debug()
	if d == nil {
		t.Fatal("no debug session")
	}
	return r, fake, d
}

func TestRunDoesNotStartTheTextMonitor(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Running && !st.Busy })
	if cfg := <-r.launches; cfg.TextMonitor {
		t.Fatal("a plain run asked for the text monitor")
	}
	r.ctl.Shutdown()

	r = newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.attachFn = func(debugger.Options) (DebugSession, error) { return idetest.New(), nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	if cfg := <-r.launches; !cfg.TextMonitor {
		t.Fatal("debugging did not ask for the text monitor")
	}
	r.ctl.Shutdown()
}

func TestHistorySettingReachesTheSession(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.set.Debug.HistoryLength = 200
	r.attachFn = func(debugger.Options) (DebugSession, error) { return idetest.New(), nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	if n := r.ctl.Debug().HistoryLength(); n != 200 {
		t.Fatalf("length %d", n)
	}
	r.ctl.Shutdown()
	if (&Debug{}).HistoryLength() != 64 {
		t.Fatal("default is not 64")
	}
	if clampHistory(5000) != debugger.MaxHistory {
		t.Fatal("not clamped")
	}
}

func TestFetchHistoryOncePerStop(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	fake.Hist = []debugger.HistoryEntry{
		entry(0x080D, "LDX #$00", 100, 0xA2, 0x00),
		entry(0x080F, "JSR $081A", 102, 0x20, 0x1A, 0x08),
		entry(0x081A, "INX", 108, 0xE8),
	}
	fake.StopAt(0x0812, debugger.ReasonBreakpoint, "", 0)
	r.wait("stop", func(st Status) bool { return st.Debug.Stopped() })
	ctx := context.Background()

	// Nothing is read unless asked.
	snap := d.Fetch(ctx, Request{Want: WantRegs})
	if snap.History != nil || fake.Count("History") != 0 {
		t.Fatalf("history read without being asked: %v, %v", snap.History, fake.Calls())
	}

	snap = d.Fetch(ctx, Request{Want: WantHistory, HistoryLen: 64})
	if len(snap.History) != 3 || snap.Errs[WantHistory] != "" {
		t.Fatalf("%+v %v", snap.History, snap.Errs)
	}
	// Newest first, with the disassembly from the bytes.
	if snap.History[0].PC != 0x081A || snap.History[0].Text != "INX" || snap.History[2].Text != "LDX #$00" || snap.History[1].Text != "JSR $081a" {
		t.Fatalf("%+v", snap.History)
	}
	// A second fetch at the same stop uses what was read.
	d.Fetch(ctx, Request{Want: WantHistory | WantRegs, HistoryLen: 64})
	if n := fake.Count("History"); n != 1 {
		t.Fatalf("%d reads for one stop", n)
	}
	// A new stop reads again; a different length too.
	fake.Hist = fake.Hist[:2]
	fake.StopAt(0x0815, debugger.ReasonBreakpoint, "", 0)
	r.wait("second stop", func(st Status) bool { return st.Debug.Stopped() && st.Debug.Stop.PC == 0x0815 })
	snap = d.Fetch(ctx, Request{Want: WantHistory, HistoryLen: 64})
	if len(snap.History) != 2 || fake.Count("History") != 2 {
		t.Fatalf("%d rows, %d reads", len(snap.History), fake.Count("History"))
	}
	d.Fetch(ctx, Request{Want: WantHistory, HistoryLen: 1})
	if fake.Count("History 1") != 1 {
		t.Fatalf("%v", fake.Calls())
	}
	// The length is clamped to the limits.
	d.Fetch(ctx, Request{Want: WantHistory, HistoryLen: 99999})
	if fake.Count("History 1024") != 1 {
		t.Fatalf("%v", fake.Calls())
	}
}

func TestFetchHistoryNamesAndSources(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 7, Start: 0x080F, End: 0x0812})
	b.AddSymbol(debuginfo.Symbol{Name: "loop", Addr: 0x080F})
	b.AddSymbol(debuginfo.Symbol{Name: "sub", Addr: 0x081A})
	d.infoP.Store(b.Info())
	fake.Hist = []debugger.HistoryEntry{
		entry(0x080F, "JSR $081A", 102, 0x20, 0x1A, 0x08),
		entry(0x081A, "INX", 108, 0xE8),
	}
	fake.StopAt(0x081B, debugger.ReasonBreakpoint, "", 0)
	r.wait("stop", func(st Status) bool { return st.Debug.Stopped() })
	snap := d.Fetch(context.Background(), Request{Want: WantHistory, HistoryLen: 8})
	if len(snap.History) != 2 {
		t.Fatalf("%+v %v", snap.History, snap.Errs)
	}
	inx, jsr := snap.History[0], snap.History[1]
	if inx.Label != "sub" || inx.HasLine {
		t.Fatalf("%+v", inx)
	}
	if jsr.Label != "loop" || !jsr.HasLine || jsr.File != "main.asm" || jsr.Line != 7 || jsr.Text != "JSR sub" {
		t.Fatalf("%+v", jsr)
	}
}

func TestFetchHistoryFailures(t *testing.T) {
	r, fake, d := debugWithFake(t)
	defer r.ctl.Shutdown()
	ctx := context.Background()

	// Not stopped: nothing is read.
	snap := d.Fetch(ctx, Request{Want: WantHistory, HistoryLen: 8})
	if snap.History != nil || fake.Count("History") != 0 {
		t.Fatalf("read while running: %v", fake.Calls())
	}

	// The CPU moved: reported, and not retried for the same stop.
	fake.HistErr = debugger.ErrHistoryMoved
	fake.StopAt(0x0812, debugger.ReasonBreakpoint, "", 0)
	r.wait("stop", func(st Status) bool { return st.Debug.Stopped() })
	snap = d.Fetch(ctx, Request{Want: WantHistory, HistoryLen: 8})
	if snap.History != nil || snap.Errs[WantHistory] == "" || snap.HistoryNone {
		t.Fatalf("%+v %v", snap.History, snap.Errs)
	}
	d.Fetch(ctx, Request{Want: WantHistory, HistoryLen: 8})
	if fake.Count("History") != 1 {
		t.Fatalf("retried for one stop: %v", fake.Calls())
	}

	// No text monitor: a quiet "none", not an error.
	fake.HistErr = errors.Join(debugger.ErrUnsupported)
	fake.StopAt(0x0815, debugger.ReasonBreakpoint, "", 0)
	r.wait("second stop", func(st Status) bool { return st.Debug.Stopped() && st.Debug.Stop.PC == 0x0815 })
	snap = d.Fetch(ctx, Request{Want: WantHistory, HistoryLen: 8})
	if !snap.HistoryNone || snap.Errs[WantHistory] != "" {
		t.Fatalf("%+v %v", snap.HistoryNone, snap.Errs)
	}
}
