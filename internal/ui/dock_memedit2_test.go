package ui

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

// rewindMemRig is memRig on a session that records the given Rewind timeline.
func rewindMemRig(t *testing.T, info *debugger.RewindInfo) *debugRig {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         basicSrc,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	uf := undoFake{Session: fake, to: make(chan uint64, 8), info: info}
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return uf, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.plainBasicDock = true
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	r.stopAt(1)
	r.s.dbg.memAddr = 0x0800
	r.s.selectTab(tabMemory)
	r.waitFor("memory", func() bool { return r.s.dbg.have && len(r.s.dbg.snap.Mem.Data) > 0 })
	return r
}

func rwPoints(cur uint64, ks ...uint64) *debugger.RewindInfo {
	info := &debugger.RewindInfo{Enabled: true}
	for i, k := range ks {
		id := uint64(i + 1)
		info.Entries = append(info.Entries, debugger.RewindEntry{ID: id, K: k, Kind: debugger.RewindStop})
		if id == cur {
			info.Current, info.CurrentK, info.HasCurrent = id, k, true
		}
	}
	return info
}

// A write at an older Rewind point asks first and names the points it drops;
// Cancel is the default and writes nothing.
func TestMemWriteAtOlderRewindPointAsks(t *testing.T) {
	r := rewindMemRig(t, rwPoints(2, 100, 200, 300, 400))
	r.s.memPut(0x0802, []byte{0xea})
	m := r.s.modal
	if m == nil {
		t.Fatal("no question")
	}
	if !strings.Contains(m.msg, "discards the 2 later Rewind points") {
		t.Fatalf("text %q", m.msg)
	}
	if len(m.btns) != 2 || !m.btns[1].def || !m.btns[1].cancel || m.btns[0].label != "Write" {
		t.Fatalf("buttons %+v", m.btns)
	}
	// "Nothing was written": the answer is handled on the UI thread before
	// this line; the sleep only lets a stray async write show up.
	time.Sleep(50 * time.Millisecond)
	if r.fake.Count("WriteMemory") != 0 || len(r.s.dbg.me.undo) != 0 {
		t.Fatal("Cancel wrote the byte")
	}
	m.btns[0].act()
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory cpu 0802 ea") == 1 })
	if len(r.s.dbg.me.undo) != 1 {
		t.Fatalf("undo %d", len(r.s.dbg.me.undo))
	}
}

// At the newest point nothing is lost, so nothing is asked.
func TestMemWriteAtNewestRewindPointDoesNotAsk(t *testing.T) {
	r := rewindMemRig(t, rwPoints(3, 100, 200, 300))
	r.s.memPut(0x0802, []byte{0xea})
	if r.s.modal != nil {
		t.Fatalf("asked: %q", r.s.modal.msg)
	}
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory cpu 0802 ea") == 1 })
}

// A write that goes past the shown bytes reads the old bytes from the
// machine, so it can be undone; a new write drops the Redo steps.
func TestMemWriteOutsideShownBytesIsUndoable(t *testing.T) {
	r := memRig(t)
	m := r.s.dbg.snap.Mem
	end := m.Addr + uint16(len(m.Data)) - 2
	r.fake.Mem[end], r.fake.Mem[end+1], r.fake.Mem[end+2], r.fake.Mem[end+3] = 1, 2, 3, 4
	r.s.dbg.me.redo = []memStep{{addr: 0x0802, old: []byte{0}, new: []byte{1}}}
	r.s.memPut(end, []byte{9, 9, 9, 9})
	r.waitFor("step", func() bool { r.s.pollPack(); return len(r.s.dbg.me.undo) == 1 })
	st := r.s.dbg.me.undo[0]
	if string(st.old) != "\x01\x02\x03\x04" || len(r.s.dbg.me.redo) != 0 {
		t.Fatalf("step %+v redo %d", st, len(r.s.dbg.me.redo))
	}
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory") == 1 })
}

// More bytes than one step keeps ask first: Cancel is the default; Write
// sends them, makes no step and drops the Redo steps.
func TestMemWriteTooLargeToUndoAsks(t *testing.T) {
	r := memRig(t)
	r.s.dbg.me.redo = []memStep{{addr: 0x0802, old: []byte{0}, new: []byte{1}}}
	r.s.memPut(0x0900, make([]byte, memStepMax+1))
	m := r.s.modal
	if m == nil || !strings.Contains(m.msg, "cannot be undone") {
		t.Fatalf("question %+v", m)
	}
	if !m.btns[1].def || !m.btns[1].cancel {
		t.Fatal("Cancel must be the default")
	}
	// "Nothing was written": the answer is handled on the UI thread before
	// this line; the sleep only lets a stray async write show up.
	time.Sleep(50 * time.Millisecond)
	if r.fake.Count("WriteMemory") != 0 || len(r.s.dbg.me.redo) != 1 {
		t.Fatal("Cancel changed something")
	}
	m.btns[0].act()
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory") == 1 })
	if len(r.s.dbg.me.undo) != 0 || len(r.s.dbg.me.redo) != 0 || r.s.dbg.me.msg == "" {
		t.Fatalf("undo %d redo %d msg %q", len(r.s.dbg.me.undo), len(r.s.dbg.me.redo), r.s.dbg.me.msg)
	}
}

// Two writes to one address before the panel reads again keep the right old
// bytes: Undo goes through both.
func TestMemTwoQuickWritesKeepBothSteps(t *testing.T) {
	r := memRig(t)
	first, _ := r.s.dbg.memBytes(0x0810, 1)
	r.s.memPut(0x0810, []byte{0xAA})
	r.s.memPut(0x0810, []byte{0xBB})
	u := r.s.dbg.me.undo
	if len(u) != 2 || u[0].old[0] != first[0] || u[1].old[0] != 0xAA {
		t.Fatalf("steps %+v (first %x)", u, first)
	}
}

// A Rewind restore (a new stop with another Seq) drops the memory steps.
func TestMemUndoDroppedOnRewindRestore(t *testing.T) {
	r := memRig(t)
	r.s.memPut(0x0802, []byte{0xea})
	r.fake.StopAt(0xA7D8, debugger.ReasonRewind, "a.bas", 1)
	r.waitFor("restore stop", func() bool { r.frame(); return len(r.s.dbg.me.undo) == 0 })
	if r.s.memCanStep(false) {
		t.Fatal("Undo is still on after a restore")
	}
}

// Undo of a write in the I/O area says the value written back is the one
// that was read, which may differ for a register.
func TestMemUndoIONoteForRegisters(t *testing.T) {
	r := memRig(t)
	r.s.dbg.memAddr = 0xDC00
	r.s.dbg.memMoved = true
	r.waitFor("memory at $DC00", func() bool { return r.s.dbg.have && r.s.dbg.snap.Mem.Addr == 0xDC00 })
	r.s.memPut(0xDC0D, []byte{0x7F})
	r.s.memUndo(false)
	if !strings.Contains(r.s.dbg.me.msg, "$DC0D") || !strings.Contains(r.s.dbg.me.msg, "register") {
		t.Fatalf("message %q", r.s.dbg.me.msg)
	}
	// RAM carries no such note.
	r.s.memPut(0x0802, []byte{1})
	r.s.memUndo(false)
	if strings.Contains(r.s.dbg.me.msg, "register") {
		t.Fatalf("note on RAM: %q", r.s.dbg.me.msg)
	}
}

// The message of an Undo asks for one redraw when it expires, so it goes
// away without input.
func TestMemMessageWakesWindowAtExpiry(t *testing.T) {
	r := memRig(t)
	old := memMsgFor
	memMsgFor = 30 * time.Millisecond
	defer func() { memMsgFor = old }()
	woke := make(chan struct{}, 4)
	r.s.wake = func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	}
	r.s.memSay("hello")
	select {
	case <-woke:
	case <-time.After(20 * time.Second):
		t.Fatal("no redraw at expiry")
	}
	if r.s.dbgMessage() == "hello" {
		t.Fatal("message still shown after expiry")
	}
}

// The Memory header says the tab edits the CPU view.
func TestMemHeaderHintIsLocalised(t *testing.T) {
	r := memRig(t)
	// B40-R2: the hint fits a 600 px dock (66 characters in the audit) in both
	// languages; the tooltip carries the whole text.
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		short, full := tr.T("dbg_mem_hint"), tr.T("dbg_mem_hint_tip")
		if n := len([]rune(short)); n > 60 || n >= len([]rune(full)) {
			t.Errorf("%s: hint %q (%d characters) against tip %q", lang, short, n, full)
		}
	}
	for _, k := range []string{"dbg_mem_hint", "dbg_mem_hint_tip", "dbg_mem_rw_ask", "dbg_mem_noundo_ask"} {
		if r.s.tr.T(k) == k {
			t.Fatalf("%s has no text", k)
		}
	}
	r.frame()
}

// A write that waits for a background read of its old bytes is not passed by
// a later write in view: both reach the machine in the order they were made,
// and Redo is cleared at once (audit 40, proposal 1).
func TestMemWritesWaitBehindAPendingRead(t *testing.T) {
	r := memRig(t)
	m := r.s.dbg.snap.Mem
	end := m.Addr + uint16(len(m.Data)) - 2
	gate := make(chan struct{})
	r.fake.ReadGate = gate
	r.s.dbg.me.redo = []memStep{{addr: 0x0802, old: []byte{0}, new: []byte{1}}}
	r.s.memPut(end, []byte{0x91, 0x92, 0x93, 0x94}) // runs out of view: reads first
	r.s.memPut(end, []byte{0xA1, 0xA2})             // in view
	if len(r.s.dbg.me.redo) != 0 {
		t.Error("Redo not cleared while the first write waits")
	}
	// The read is gated shut, so no write can go out until close(gate): the
	// sleep only gives a wrongly eager write time to show up.
	time.Sleep(50 * time.Millisecond)
	if n := r.fake.Count("WriteMemory"); n != 0 {
		t.Fatalf("%d writes went out before the read returned", n)
	}
	close(gate)
	r.waitFor("both steps", func() bool { r.s.pollPack(); return len(r.s.dbg.me.undo) == 2 })
	// Two writes in order, or one when the second waited behind the first
	// and was merged into it (audit 47, A47-P4): the bytes end the same.
	waitFake(t, "writes", func() bool {
		return bytes.Equal(r.fake.MemBytes(end, 4), []byte{0xA1, 0xA2, 0x93, 0x94})
	})
	var writes []string
	for _, c := range r.fake.Calls() {
		if strings.HasPrefix(c, "WriteMemory") {
			writes = append(writes, c)
		}
	}
	switch len(writes) {
	case 1:
		if !strings.Contains(writes[0], "a1 a2 93 94") {
			t.Errorf("merged %q", writes)
		}
	case 2:
		if !strings.Contains(writes[0], "91 92 93 94") || !strings.Contains(writes[1], "a1 a2") {
			t.Errorf("order %q", writes)
		}
	default:
		t.Errorf("writes %q", writes)
	}
}

// Audit 41 A, proposal 1: Edit > Undo and Redo are off while a write waits
// for the read of its old bytes, so Undo cannot take the older step.
func TestMemCanStepFalseWhileWriteWaitsForRead(t *testing.T) {
	r := memRig(t)
	m := r.s.dbg.snap.Mem
	end := m.Addr + uint16(len(m.Data)) - 2
	gate := make(chan struct{})
	r.fake.ReadGate = gate
	r.s.dbg.me.undo = []memStep{{addr: 0x0802, old: []byte{0}, new: []byte{1}}}
	r.s.dbg.me.redo = []memStep{{addr: 0x0803, old: []byte{0}, new: []byte{1}}}
	if !r.s.memCanStep(false) || !r.s.memCanStep(true) {
		t.Fatal("no step before the write")
	}
	r.s.memPut(end, []byte{0x91, 0x92, 0x93, 0x94}) // out of view: reads first
	if !r.s.dbg.me.reading {
		t.Fatal("the write is not waiting for its read")
	}
	r.s.dbg.me.redo = []memStep{{addr: 0x0803, old: []byte{0}, new: []byte{1}}}
	if r.s.memCanStep(false) || r.s.memCanStep(true) {
		t.Error("Undo or Redo is on while the write waits")
	}
	n := len(r.s.dbg.me.undo)
	r.s.memUndo(false)
	if len(r.s.dbg.me.undo) != n {
		t.Error("memUndo took a step while the write waits")
	}
	close(gate)
	r.waitFor("the step", func() bool { r.s.pollPack(); return !r.s.dbg.me.reading })
	if !r.s.memCanStep(false) {
		t.Error("Undo stays off after the read")
	}
}
