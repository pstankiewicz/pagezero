package mcp

import (
	"testing"
	"time"

	"pagezero/internal/debugger"
)

// pushGosub and pushFor lay frames down from top (exclusive) like BASIC
// does: the token ends up at the lowest address. They return the new top.
func pushGosub(page []byte, top, line int) int {
	top -= 2
	page[top], page[top+1] = 0xE9, 0xA7
	i := top - gosubSize
	page[i], page[i+1], page[i+2], page[i+3], page[i+4] = 0x8D, byte(line), byte(line>>8), 0x34, 0x08
	return i
}

func pushFor(page []byte, top, line, varPtr int, neg bool) int {
	i := top - forFrameSize
	page[i], page[i+1], page[i+2], page[i+8] = 0x81, byte(varPtr), byte(varPtr>>8), 0x01
	if neg {
		page[i+8] = 0xFF
	}
	page[i+14], page[i+15] = byte(line), byte(line>>8)
	page[i+16], page[i+17] = 0x08, 0x10
	return i
}

func TestBasicFramesWalk(t *testing.T) {
	page := make([]byte, 0x100)
	top := stackBasicEnd
	top = pushFor(page, top, 10, 0x0A00, false)
	top = pushGosub(page, top, 100)
	top = pushFor(page, top, 110, 0x0A07, true)
	top = pushGosub(page, top, 0xFFFF) // direct mode: line $FFxx
	// CPU junk between SP and the frames: a JSR return address, a byte
	sp := top - 4
	page[top-1], page[top-2], page[top-3] = 0x0A, 0xB5, 0x42
	fs, ok := basicFrames(page, sp)
	if !ok || len(fs) != 4 {
		t.Fatalf("%v %+v", ok, fs)
	}
	want := []struct {
		kind string
		line int
	}{{"gosub", -1}, {"for", 110}, {"gosub", 100}, {"for", 10}}
	for i, w := range want {
		if fs[i].Kind != w.kind || fs[i].Line != w.line {
			t.Errorf("frame %d: %+v", i, fs[i])
		}
	}
	if !fs[1].StepNeg || fs[1].VarPtr != 0x0A07 || fs[3].StepNeg {
		t.Errorf("for frames %+v", fs)
	}
}

func TestBasicFramesNoneAndBroken(t *testing.T) {
	page := make([]byte, 0x100)
	if fs, ok := basicFrames(page, 0xF9); !ok || len(fs) != 0 {
		t.Errorf("empty: %v %v", ok, fs)
	}
	// a broken frame is not listed (only a frame that passes the checks is)
	top := pushFor(page, stackBasicEnd, 10, 0x0A00, false)
	page[top] = 0x00
	if fs, _ := basicFrames(page, top-1); len(fs) != 0 {
		t.Error("broken token must not tile")
	}
	// bad step sign and bad line
	top = pushFor(page, stackBasicEnd, 10, 0x0A00, false)
	page[top+8] = 0x07
	if fs, _ := basicFrames(page, top-1); len(fs) != 0 {
		t.Error("bad sign")
	}
	page[top+8] = 1
	page[top+15] = 0xFA // line > 63999
	if fs, _ := basicFrames(page, top-1); len(fs) != 0 {
		t.Error("bad line")
	}
	if _, ok := basicFrames(page[:10], 0); ok {
		t.Error("short page")
	}
}

func TestBasicFramesDeepStackCapped(t *testing.T) {
	page := make([]byte, 0x100)
	top := stackBasicEnd
	n := 0
	for top-gosubSize-2 > 0x20 {
		top = pushGosub(page, top, 20)
		n++
	}
	out, err := stackReport(func(a uint16, n int) ([]byte, error) { return page[a-stackBase:][:n], nil }, top-1, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out["gosub_frames"] != n || len(out["frames"].([]map[string]any)) != n {
		t.Errorf("%v", out)
	}
	if out["note"] != nil {
		t.Errorf("room left, no note: %v", out["note"])
	}
}

func TestStackReportNearlyFull(t *testing.T) {
	page := make([]byte, 0x100)
	read := func(a uint16, n int) ([]byte, error) { return page[a-stackBase:][:n], nil }
	pushFor(page, stackBasicEnd, 70, 0x0A00, false)
	out, err := stackReport(read, 5, false, nil)
	if err != nil || out["free_bytes"] != 6 || out["used_bytes"] != 0xFA || out["note"] == nil || out["frames"] != nil {
		t.Fatalf("%v %v", out, err)
	}
	named := func(ptr int) (string, bool) { return "I", ptr == 0x0A00 }
	out, _ = stackReport(read, stackBasicEnd-forFrameSize-1, true, named)
	fr := out["frames"].([]map[string]any)
	if out["for_frames"] != 1 || len(fr) != 1 || fr[0]["variable"] != "I" || fr[0]["line"] != 70 {
		t.Errorf("%v", out)
	}
}

func TestLowWater(t *testing.T) {
	lo, hi, ok := markRange(0xF0)
	if !ok || lo != 0x10 || hi != 0xE8 {
		t.Fatalf("range %x %x %v", lo, hi, ok)
	}
	if _, _, ok := markRange(0x20); ok {
		t.Error("no room")
	}
	page := make([]byte, 0x100)
	for i := lo; i <= hi; i++ {
		page[i] = stackMarkByte
	}
	m := &stackMark{lo: lo, hi: hi}
	if w := lowWater(m, page); w["lowest_sp"] != "$E8" || w["estimate"] != true {
		t.Errorf("untouched %v", w)
	}
	page[0x90] = 0x00
	if w := lowWater(m, page); w["lowest_sp"] != "$8F" || w["min_free_bytes"] != 0x90 {
		t.Errorf("touched %v", w)
	}
	page[lo] = 0
	if w := lowWater(m, page); w["note"] == nil {
		t.Errorf("floor %v", w)
	}
}

// The tool on the fake session: stopped with SP set, the stack comes back,
// and mark then a later call report the low water.
func TestBasicHeapToolStack(t *testing.T) {
	r := liveRig(t)
	m := newHeapImage()
	copy(r.dbg.Mem[:], m.mem[:])
	top := pushFor(r.dbg.Mem[stackBase:stackBase+0x100], stackBasicEnd, 20, 0x0810, false)
	top = pushGosub(r.dbg.Mem[stackBase:stackBase+0x100], top, 30)
	r.dbg.SetRegs(debugger.Registers{SP: uint8(top - 1)})
	r.dbg.StopAt(0xB526, debugger.ReasonPause, "", 0)
	// The stop reaches the debug state through the event channel: a read
	// before that is refused as "not stopped".
	for d, end := r.srv.controller().Debug(), time.Now().Add(5*time.Second); !d.Status().Stopped() && time.Now().Before(end); {
		time.Sleep(2 * time.Millisecond)
	}
	out := r.ok("basic_heap", map[string]any{"mark": true})
	st, _ := out["stack"].(map[string]any)
	if st == nil || st["sp"] == nil || st["mark"] == nil {
		t.Fatalf("stack %v", out)
	}
	if r.dbg.Mem[stackBase+0x20] != stackMarkByte || r.dbg.Mem[stackBase+top] != 0x8D {
		t.Errorf("mark wrote wrong: %x %x", r.dbg.Mem[stackBase+0x20], r.dbg.Mem[stackBase+top])
	}
	r.dbg.Mem[stackBase+0x60] = 0x11 // the program went down to $0160
	out = r.ok("basic_heap", nil)
	st, _ = out["stack"].(map[string]any)
	lw, _ := st["low_water"].(map[string]any)
	if lw == nil || lw["lowest_sp"] != "$5F" {
		t.Fatalf("low water %v", st)
	}
}
