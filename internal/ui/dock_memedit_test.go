package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/debugger"
)

// memRig is a stopped session with the Memory tab showing $0800.
func memRig(t *testing.T) *debugRig {
	t.Helper()
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.s.dbg.memAddr = 0x0800
	r.s.selectTab(tabMemory)
	r.waitFor("memory", func() bool { return r.s.dbg.have && len(r.s.dbg.snap.Mem.Data) > 0 })
	return r
}

func TestMemEditTwoNibblesWriteAndAdvance(t *testing.T) {
	r := memRig(t)
	r.s.memClick(0x0802, false)
	r.frame() // takes the keyboard focus
	r.typeText("e")
	if r.fake.Count("WriteMemory") != 0 || !r.s.dbg.me.half {
		t.Fatal("one nibble must wait for the second")
	}
	r.typeText("A")
	waitFake(t, "WriteMemory", func() bool { return r.fake.Count("WriteMemory cpu 0802 ea") == 1 })
	if r.s.dbg.me.addr != 0x0803 || r.s.dbg.me.half {
		t.Fatalf("cursor %04x half %v", r.s.dbg.me.addr, r.s.dbg.me.half)
	}
	// Non-hex input does nothing and raises no error.
	r.typeText("zq")
	if r.s.dbg.me.half || r.s.dbg.note != "" || r.s.dbg.me.addr != 0x0803 {
		t.Fatalf("invalid input changed the state: %+v note %q", r.s.dbg.me, r.s.dbg.note)
	}
	r.typeText("60")
	waitFake(t, "second byte", func() bool { return r.fake.Count("WriteMemory cpu 0803 60") == 1 })
}

func TestMemEditEscapeRevertsHalfByteThenLeaves(t *testing.T) {
	r := memRig(t)
	r.s.memClick(0x0802, false)
	r.frame()
	r.typeText("9")
	r.press(key.NameEscape, 0)
	if !r.s.dbg.me.on || r.s.dbg.me.half {
		t.Fatalf("first Escape: %+v", r.s.dbg.me)
	}
	r.typeText("1") // starts afresh: still one nibble, nothing written
	r.press(key.NameEscape, 0)
	r.press(key.NameEscape, 0)
	if r.s.dbg.me.on {
		t.Fatal("second Escape did not leave the editing")
	}
	if r.fake.Count("WriteMemory") != 0 {
		t.Fatal("a reverted byte was written")
	}
}

func TestMemEditEnterWritesHalfByteAndLeaves(t *testing.T) {
	r := memRig(t)
	r.s.memClick(0x0804, false)
	r.frame()
	r.typeText("5")
	r.press(key.NameReturn, 0)
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory cpu 0804 05") == 1 })
	if r.s.dbg.me.on {
		t.Fatal("Enter did not leave")
	}
}

func TestMemEditArrowsAndTab(t *testing.T) {
	r := memRig(t)
	r.s.memClick(0x0800, false)
	r.frame()
	r.press(key.NameDownArrow, 0)
	r.press(key.NameRightArrow, 0)
	if r.s.dbg.me.addr != 0x0811 {
		t.Fatalf("addr %04x", r.s.dbg.me.addr)
	}
	r.press(key.NameTab, 0)
	if !r.s.dbg.me.ascii {
		t.Fatal("Tab did not switch to the PETSCII column")
	}
	// Moving past the end of the view scrolls it.
	r.s.memMove(0x0800 + r.s.dbg.rows()*16)
	if r.s.dbg.memAddr == 0x0800 {
		t.Fatal("the view did not follow the cursor")
	}
	r.s.memMove(-5)
	if r.s.dbg.me.addr != 0 {
		t.Fatalf("addr %04x", r.s.dbg.me.addr)
	}
	r.s.memMove(0x20000)
	if r.s.dbg.me.addr != 0xFFFF {
		t.Fatalf("addr %04x", r.s.dbg.me.addr)
	}
}

func TestMemEditPetsciiColumn(t *testing.T) {
	r := memRig(t)
	r.s.memClick(0x0810, true)
	r.frame()
	r.typeText("A")
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory cpu 0810 41") == 1 })
	r.typeText("b") // the column draws capitals
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory cpu 0811 42") == 1 })
	r.typeText("\x01") // not a character the column can show
	if r.fake.Count("WriteMemory") != 2 || r.s.dbg.me.addr != 0x0812 {
		t.Fatalf("writes %d addr %04x", r.fake.Count("WriteMemory"), r.s.dbg.me.addr)
	}
	if b, ok := petsciiFor('.'); !ok || b != 0x2E {
		t.Fatalf("'.' is %02x %v", b, ok)
	}
}

func TestMemEditReadOnlyWhileRunning(t *testing.T) {
	r := memRig(t)
	r.s.memClick(0x0802, false)
	r.frame()
	if err := r.fake.Continue(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.waitFor("running", func() bool { return r.s.dbgStatus.State == debugger.Running })
	r.typeText("ea")
	if r.fake.Count("WriteMemory") != 0 {
		t.Fatal("wrote while running")
	}
	if r.s.dbg.me.on || r.s.dbg.note != r.s.tr.T("dbg_mem_ro_running") {
		t.Fatalf("on %v note %q", r.s.dbg.me.on, r.s.dbg.note)
	}
	r.s.memClick(0x0802, false)
	if r.s.dbg.me.on || r.s.dbg.note != r.s.tr.T("dbg_mem_ro_running") {
		t.Fatal("a click while running must only explain")
	}
}

func TestMemEditFailedWriteIsReported(t *testing.T) {
	r := memRig(t)
	r.fake.Fail = errors.New("monitor gone")
	r.s.memClick(0x0802, false)
	r.frame()
	r.typeText("ea")
	r.waitFor("error shown", func() bool { return r.s.dbgStatus.Err != "" })
	if got := r.s.dbgStatus.Err; got != "write $0802: monitor gone" {
		t.Fatalf("status %q", got)
	}
	// The dock shows a translated sentence around the debugger's text (A47-P1).
	if msg := r.s.dbgMessage(); msg != r.s.tr.TF("dbgerr_other", map[string]any{"Detail": r.s.dbgStatus.Err}) || !strings.Contains(msg, "monitor gone") {
		t.Fatalf("the dock does not show the error: %q", msg)
	}
}

func TestMemEditByteActionKeepsThePrompt(t *testing.T) {
	r := memRig(t)
	r.s.memClick(0x0802, false)
	r.s.runDockAct(actMemBytes)
	if !r.s.dbg.prompt.active {
		t.Fatal("no prompt")
	}
	r.s.dbg.prompt.commit("ea 60")
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory cpu 0802 ea 60") == 1 })
}

// Losing the keyboard focus (a click in the editor or elsewhere) ends the
// editing: no stale cursor, no keys going to the old byte.
func TestMemEditLeavesOnBlur(t *testing.T) {
	r := memRig(t)
	r.s.memClick(0x0802, false)
	r.frame()
	r.frame()
	r.typeText("e")
	if !r.s.dbg.me.on || !r.s.dbg.me.had {
		t.Fatalf("not editing with the focus: %+v", r.s.dbg.me)
	}
	r.click(r.s.mainOrg.X+40, r.s.mainOrg.Y+60) // in the editor
	r.frame()
	if r.s.dbg.me.on || r.s.dbg.me.half {
		t.Fatalf("still editing after the focus left: %+v", r.s.dbg.me)
	}
	if r.fake.Count("WriteMemory") != 0 {
		t.Fatal("a half typed byte was written on blur")
	}
}

// Cmd/Ctrl+Z and Edit > Undo/Redo take back memory edits while the memory
// cursor has the keyboard; the source text is not touched.
func TestMemEditUndoRedo(t *testing.T) {
	r := memRig(t)
	src := string(r.s.cur.doc.Buf.Bytes())
	r.s.memClick(0x0802, false)
	r.frame()
	r.frame()
	before, _ := r.s.dbg.memBytes(0x0802, 2)
	r.typeText("ea")
	waitFake(t, "write", func() bool { return r.fake.Count("WriteMemory cpu 0802 ea") == 1 })
	r.waitFor("the new byte shown", func() bool { b, _ := r.s.dbg.memBytes(0x0802, 1); return len(b) == 1 && b[0] == 0xea })
	r.frame()
	if !r.s.canStep(false) || r.s.canStep(true) {
		t.Fatal("Edit > Undo must be on, Redo off")
	}
	r.press("Z", key.ModShortcut)
	back := fmt.Sprintf("WriteMemory cpu 0802 %02x", before[0])
	waitFake(t, "undo", func() bool { return r.fake.Count(back) >= 1 })
	if !strings.Contains(r.s.dbg.me.msg, "$0802") || !strings.Contains(r.s.dbg.me.msg, fmt.Sprintf("$%02X", before[0])) {
		t.Fatalf("status %q", r.s.dbg.me.msg)
	}
	if !r.s.canStep(true) || r.s.canStep(false) {
		t.Fatal("after Undo: Redo on, Undo off")
	}
	r.s.editStep(true) // Edit > Redo
	waitFake(t, "redo", func() bool { return r.fake.Count("WriteMemory cpu 0802 ea") == 2 })
	r.s.editStep(false) // Edit > Undo
	waitFake(t, "undo again", func() bool { return r.fake.Count(back) >= 2 })
	if string(r.s.cur.doc.Buf.Bytes()) != src {
		t.Fatal("the source text changed")
	}
}

// The memory undo stack is bounded.
func TestMemEditUndoStackIsBounded(t *testing.T) {
	r := memRig(t)
	for i := 0; i < memUndoMax+10; i++ {
		r.s.memPut(0x0802, []byte{byte(i + 1)})
	}
	if n := len(r.s.dbg.me.undo); n != memUndoMax {
		t.Fatalf("stack %d", n)
	}
}

// The machine moving on (a new stop) drops the memory steps and the message:
// Undo would write over what the program has changed since.
func TestMemEditUndoDroppedWhenTheMachineMovesOn(t *testing.T) {
	r := memRig(t)
	r.s.memPut(0x0802, []byte{0xea})
	r.s.dbg.me.msg, r.s.dbg.me.msgAt = "$0802 is back to $00.", time.Now()
	r.frame()
	if !r.s.memCanStep(false) {
		t.Fatal("Undo must be on after an edit")
	}
	r.stopAt(2)
	r.frame()
	e := &r.s.dbg.me
	if len(e.undo) != 0 || len(e.redo) != 0 || e.msg != "" {
		t.Fatalf("after a new stop: undo %d redo %d msg %q", len(e.undo), len(e.redo), e.msg)
	}
	if r.s.memCanStep(false) {
		t.Fatal("Edit > Undo is still on after the machine moved")
	}
}

// The message of an Undo does not hide the measure text for long.
func TestMemEditUndoMessageExpires(t *testing.T) {
	r := memRig(t)
	e := &r.s.dbg.me
	e.msg, e.msgAt = "$0802 is back to $EA.", time.Now()
	if r.s.dbgMessage() != e.msg {
		t.Fatalf("fresh message hidden: %q", r.s.dbgMessage())
	}
	e.msgAt = time.Now().Add(-memMsgFor - time.Second)
	if got := r.s.dbgMessage(); got == e.msg {
		t.Fatalf("old message still shown: %q", got)
	}
}
