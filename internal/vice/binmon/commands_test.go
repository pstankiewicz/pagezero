package binmon

// Test cases of the condition checks are ported from the C64 Studio plugin
// (tests/c64_asm/test_debug_pro.py), MIT licensed; see THIRD_PARTY_NOTICES.md.
// The byte sequences below were captured from VICE 3.10 (x64sc).

import (
	"bytes"
	"encoding/hex"
	"errors"
	"net"
	"reflect"
	"strings"
	"testing"
)

func unhex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// scripted answers one request: it checks the command and the body and sends
// the given frames (each already carries the request id placeholder, which is
// filled in).
type scripted struct {
	cmd   Command
	body  string // hex of the expected request body
	reply []reply
}

type reply struct {
	typ  uint8
	err  uint8
	body string // hex
}

func serve(t *testing.T, steps ...scripted) *Client {
	t.Helper()
	addr := fakeServer(t, func(conn net.Conn) {
		for _, st := range steps {
			req, err := readRequest(conn)
			if err != nil {
				return
			}
			if req.cmd != st.cmd || !bytes.Equal(req.body, unhex(t, st.body)) {
				t.Errorf("request %#02x %x, want %#02x %s", uint8(req.cmd), req.body, uint8(st.cmd), st.body)
			}
			for _, r := range st.reply {
				conn.Write(response(r.typ, r.err, req.id, unhex(t, r.body)))
			}
		}
	})
	return dial(t, addr)
}

const (
	cpInfo1 = "01000000 00 1008 1008 01 01 04 00 00000000 00000000 00 00"
	cpInfo2 = "02000000 00 20d0 20d0 01 01 02 00 00000000 00000000 00 00"
)

func TestMemoryGetSet(t *testing.T) {
	c := serve(t,
		scripted{CmdMemoryGet, "00 2004 2304 00 0000", []reply{{uint8(CmdMemoryGet), 0, "0400 08050c0c"}}},
		scripted{CmdMemoryGet, "01 20d0 20d0 00 0300", []reply{{uint8(CmdMemoryGet), 0, "0100 0e"}}},
		scripted{CmdMemorySet, "00 20d0 21d0 00 0000 0206", []reply{{uint8(CmdMemorySet), 0, ""}}},
		scripted{CmdMemoryGet, "00 0000 0100 00 0000", []reply{{uint8(CmdMemoryGet), 0, "0300 000102"}}},  // too many bytes
		scripted{CmdMemoryGet, "00 0000 0100 00 0000", []reply{{uint8(CmdMemoryGet), 0, "0200 0001 ff"}}}, // trailing byte
		scripted{CmdMemoryGet, "00 0000 0100 00 0000", []reply{{uint8(CmdMemoryGet), 0, "01"}}},           // no length
	)
	ctx := ctxTimeout(t, 5e9)
	got, err := c.MemoryGet(ctx, MemoryRange{Start: 0x0420, End: 0x0423})
	if err != nil || !bytes.Equal(got, []byte{8, 5, 12, 12}) {
		t.Fatalf("%x %v", got, err)
	}
	got, err = c.MemoryGet(ctx, MemoryRange{Space: MemMain, Bank: 3, Start: 0xD020, End: 0xD020, SideEffects: true})
	if err != nil || !bytes.Equal(got, []byte{14}) {
		t.Fatalf("%x %v", got, err)
	}
	if err := c.MemorySet(ctx, MemMain, 0, 0xD020, []byte{2, 6}, false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := c.MemoryGet(ctx, MemoryRange{Start: 0, End: 1}); !errors.Is(err, ErrMalformed) {
			t.Errorf("malformed answer %d: %v", i, err)
		}
	}
	// Bad arguments never reach the wire.
	if _, err := c.MemoryGet(ctx, MemoryRange{Start: 5, End: 4}); err == nil {
		t.Error("backwards range accepted")
	}
	if _, err := c.MemoryGet(ctx, MemoryRange{Space: 9}); err == nil {
		t.Error("bad memspace accepted")
	}
	for _, tc := range []struct {
		start uint16
		data  []byte
	}{{0xFFFF, []byte{1, 2}}, {0, nil}, {0, make([]byte, 0x10001)}} {
		if err := c.MemorySet(ctx, MemMain, 0, tc.start, tc.data, false); err == nil {
			t.Errorf("write of %d bytes at %#x accepted", len(tc.data), tc.start)
		}
	}
}

func TestCheckpointCommands(t *testing.T) {
	c := serve(t,
		scripted{CmdCheckpointSet, "1008 1008 01 01 04 00", []reply{{uint8(CmdCheckpointGet), 0, cpInfo1}}},
		scripted{CmdCheckpointSet, "20d0 20d0 01 01 02 00", []reply{{uint8(CmdCheckpointGet), 0, cpInfo2 + "00"}}},
		scripted{CmdCheckpointGet, "01000000", []reply{{uint8(CmdCheckpointGet), 0, cpInfo1}}},
		scripted{CmdCheckpointGet, "09000000", []reply{{uint8(CmdCheckpointGet), ErrCodeNoObject, ""}}},
		scripted{CmdCheckpointList, "", []reply{
			{uint8(CmdCheckpointGet), 0, cpInfo1}, {uint8(CmdCheckpointGet), 0, cpInfo2}, {uint8(CmdCheckpointList), 0, "02000000"}}},
		scripted{CmdCheckpointList, "", []reply{{uint8(CmdCheckpointList), 0, "00000000"}}},
		scripted{CmdCheckpointList, "", []reply{{uint8(CmdCheckpointGet), 0, cpInfo1}, {uint8(CmdCheckpointList), 0, "05000000"}}},
		scripted{CmdCheckpointDelete, "02000000", []reply{{uint8(CmdCheckpointDelete), 0, ""}}},
		scripted{CmdCheckpointToggle, "01000000 00", []reply{{uint8(CmdCheckpointToggle), 0, ""}}},
		scripted{CmdConditionSet, "01000000 08 4120 3d3d 2024 3230", []reply{{uint8(CmdConditionSet), 0, ""}}},
	)
	ctx := ctxTimeout(t, 5e9)
	cp, err := c.CheckpointSet(ctx, CheckpointSpec{Start: 0x0810, End: 0x0810, Op: OpExec, Stop: true, Enabled: true})
	if err != nil || cp.Number != 1 || cp.Op != OpExec || !cp.Stop || !cp.Enabled || cp.Hit || cp.Temporary {
		t.Fatalf("%+v %v", cp, err)
	}
	cp, err = c.CheckpointSet(ctx, CheckpointSpec{Start: 0xD020, End: 0xD020, Op: OpStore, Stop: true, Enabled: true})
	if err != nil || cp.Number != 2 || cp.Op != OpStore {
		t.Fatalf("%+v %v", cp, err)
	}
	if cp, err = c.CheckpointGet(ctx, 1); err != nil || cp.Number != 1 {
		t.Fatalf("%+v %v", cp, err)
	}
	var ce *CommandError
	if _, err = c.CheckpointGet(ctx, 9); !errors.As(err, &ce) || ce.Code != ErrCodeNoObject {
		t.Fatalf("%v", err)
	}
	list, err := c.CheckpointList(ctx)
	if err != nil || len(list) != 2 || list[1].Number != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	if list, err = c.CheckpointList(ctx); err != nil || len(list) != 0 {
		t.Fatalf("empty list: %+v %v", list, err)
	}
	if _, err = c.CheckpointList(ctx); !errors.Is(err, ErrMalformed) {
		t.Fatalf("a total that disagrees: %v", err)
	}
	if err := c.CheckpointDelete(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckpointToggle(ctx, 1, false); err != nil {
		t.Fatal(err)
	}
	if err := c.ConditionSet(ctx, 1, " A == $20 "); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CheckpointSet(ctx, CheckpointSpec{Start: 2, End: 1, Op: OpExec}); err == nil {
		t.Error("backwards range accepted")
	}
	if _, err := c.CheckpointSet(ctx, CheckpointSpec{Op: 0}); err == nil {
		t.Error("empty op accepted")
	}
	if _, err := c.CheckpointSet(ctx, CheckpointSpec{Op: 8}); err == nil {
		t.Error("op 8 accepted")
	}
	if err := c.ConditionSet(ctx, 1, ""); err == nil {
		t.Error("empty condition accepted")
	}
}

func TestCheckpointSetMustMatchTheRequest(t *testing.T) {
	c := serve(t, scripted{CmdCheckpointSet, "1008 1008 01 01 04 00", []reply{{uint8(CmdCheckpointGet), 0, cpInfo2}}})
	if _, err := c.CheckpointSet(ctxTimeout(t, 5e9), CheckpointSpec{Start: 0x0810, End: 0x0810, Op: OpExec, Stop: true, Enabled: true}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("%v", err)
	}
}

func TestParseCheckpoint(t *testing.T) {
	// A hit of checkpoint 1 on stores to $D020 with a condition, as VICE 3.10 sent it.
	body := unhex(t, "010000000120d020d00101020001000000000000000100")
	cp, err := ParseCheckpoint(body)
	if err != nil {
		t.Fatal(err)
	}
	want := Checkpoint{Number: 1, Hit: true, Start: 0xD020, End: 0xD020, Stop: true, Enabled: true, Op: OpStore, HitCount: 1, HasCondition: true}
	if cp != want {
		t.Fatalf("%+v", cp)
	}
	bad := map[string][]byte{
		"short":          body[:21],
		"flag":           flipped(body, 4, 2),
		"stop flag":      flipped(body, 9, 7),
		"temporary flag": flipped(body, 12, 3),
		"condition flag": flipped(body, 21, 9),
		"op 0":           flipped(body, 11, 0),
		"op 8":           flipped(body, 11, 8),
		"backwards":      flipped(body, 5, 0xFF),
		"memspace":       flipped(body, 22, 9),
	}
	for name, b := range bad {
		if _, err := ParseCheckpoint(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func flipped(b []byte, i int, v byte) []byte {
	c := append([]byte{}, b...)
	c[i] = v
	return c
}

func TestRegisters(t *testing.T) {
	// VICE 3.10, x64sc.
	avail := "0a00 05031002 5043 04000801 41 04010801 58 04020801 59 05040802 5350 05370802 3030 05380802 3031 05050802 464c 06351003 4c494e 06361003 435943"
	regs := "0a00 030375fd 03000000 03010000 03023000 0304fd00 03372f00 03383700 03050700 03350000 03360100"
	c := serve(t,
		scripted{CmdRegistersAvailable, "00", []reply{{uint8(CmdRegistersAvailable), 0, avail}}},
		scripted{CmdRegistersGet, "00", []reply{{uint8(CmdRegistersGet), 0, regs}}},
		scripted{CmdRegistersSet, "00 0200 03030008 03004200", []reply{{uint8(CmdRegistersSet), 0, regs}}},
		scripted{CmdRegistersGet, "00", []reply{{uint8(CmdRegistersGet), 0, "0100 03000000 0300"}}}, // cut short
		scripted{CmdRegistersGet, "00", []reply{{uint8(CmdRegistersGet), 0, "0200 03000000 03000100"}}},
		scripted{CmdRegistersAvailable, "00", []reply{{uint8(CmdRegistersAvailable), 0, "0100 05 00 08 09 41"}}},
	)
	ctx := ctxTimeout(t, 5e9)
	meta, err := c.RegistersAvailable(ctx, MemMain)
	if err != nil || len(meta) != 10 || meta[0] != (RegisterMeta{3, 16, "PC"}) || meta[9] != (RegisterMeta{0x36, 16, "CYC"}) {
		t.Fatalf("%+v %v", meta, err)
	}
	vals, err := c.Registers(ctx, MemMain)
	if err != nil || len(vals) != 10 || vals[0] != (RegisterValue{3, 0xFD75}) || vals[3] != (RegisterValue{2, 0x30}) {
		t.Fatalf("%+v %v", vals, err)
	}
	vals, err = c.RegistersSet(ctx, MemMain, []RegisterValue{{3, 0x0800}, {0, 0x42}})
	if err != nil || len(vals) != 10 {
		t.Fatalf("%+v %v", vals, err)
	}
	for _, what := range []string{"cut short", "duplicate id"} {
		if _, err := c.Registers(ctx, MemMain); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := c.RegistersAvailable(ctx, MemMain); !errors.Is(err, ErrMalformed) {
		t.Errorf("name longer than its item: %v", err)
	}
	if _, err := c.RegistersSet(ctx, MemMain, nil); err == nil {
		t.Error("empty set accepted")
	}
	if _, err := c.Registers(ctx, 7); err == nil {
		t.Error("bad memspace accepted")
	}
}

func TestParseListsAreBounded(t *testing.T) {
	for name, body := range map[string][]byte{
		"empty":          nil,
		"one byte":       {1},
		"huge count":     {0xFF, 0xFF},
		"count w/o data": {2, 0},
		"trailing":       unhex(t, "0100 03 0300 4e 00 00"),
	} {
		if _, err := ParseRegisters(body); !errors.Is(err, ErrMalformed) {
			t.Errorf("registers %s: %v", name, err)
		}
		if _, err := ParseBanks(body); !errors.Is(err, ErrMalformed) {
			t.Errorf("banks %s: %v", name, err)
		}
		if _, err := ParseRegistersAvailable(body); !errors.Is(err, ErrMalformed) {
			t.Errorf("available %s: %v", name, err)
		}
	}
}

func TestBanks(t *testing.T) {
	body := "0600 0a000007 64656661756c74 06000003 637075 06010003 72616d 06020003 726f6d 05030002 696f 07040004 63617274"
	c := serve(t, scripted{CmdBanksAvailable, "", []reply{{uint8(CmdBanksAvailable), 0, body}}})
	banks, err := c.BanksAvailable(ctxTimeout(t, 5e9))
	// The item sizes of the capture: size byte first (0a 00 00 07 ...: 10 bytes).
	want := []Bank{{0, "default"}, {0, "cpu"}, {1, "ram"}, {2, "rom"}, {3, "io"}, {4, "cart"}}
	if err != nil || !reflect.DeepEqual(banks, want) {
		t.Fatalf("%+v %v", banks, err)
	}
	// Names with control characters are refused.
	if _, err := ParseBanks(unhex(t, "0100 04 0000 01 07")); !errors.Is(err, ErrMalformed) {
		t.Errorf("%v", err)
	}
}

func TestRunningCommands(t *testing.T) {
	c := serve(t,
		scripted{CmdAdvanceInstructions, "00 0100", []reply{{uint8(CmdAdvanceInstructions), 0, ""}}},
		scripted{CmdAdvanceInstructions, "01 0300", []reply{{uint8(CmdAdvanceInstructions), 0, ""}}},
		scripted{CmdExecuteUntilReturn, "", []reply{{uint8(CmdExecuteUntilReturn), 0, ""}}},
		scripted{CmdKeyboardFeed, "03 616263", []reply{{uint8(CmdKeyboardFeed), 0, ""}}},
		scripted{CmdReset, "00", []reply{{uint8(CmdReset), 0, ""}}},
		scripted{CmdReset, "0b", []reply{{uint8(CmdReset), 0, ""}}},
	)
	ctx := ctxTimeout(t, 5e9)
	for _, err := range []error{
		c.Advance(ctx, false, 1), c.Advance(ctx, true, 3), c.ExecuteUntilReturn(ctx),
		c.KeyboardFeed(ctx, "abc"), c.Reset(ctx, ResetSoft), c.Reset(ctx, ResetDrive11),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, err := range map[string]error{
		"advance 0":    c.Advance(ctx, false, 0),
		"empty keys":   c.KeyboardFeed(ctx, ""),
		"long keys":    c.KeyboardFeed(ctx, strings.Repeat("a", 256)),
		"control keys": c.KeyboardFeed(ctx, "a\x01"),
		"reset 2":      c.Reset(ctx, 2),
		"reset 12":     c.Reset(ctx, 12),
	} {
		if err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestSnapshotsAndInfo(t *testing.T) {
	c := serve(t,
		scripted{CmdDump, "00 01 06 2f732e767366", []reply{{uint8(CmdDump), 0, ""}}},
		scripted{CmdUndump, "06 2f732e767366", []reply{{uint8(CmdUndump), 0, "b1e5"}}},
		scripted{CmdViceInfo, "", []reply{{uint8(CmdViceInfo), 0, "04030a0000 04 00000000"}}},
		scripted{CmdViceInfo, "", []reply{{uint8(CmdViceInfo), 0, "0203"}}},
	)
	ctx := ctxTimeout(t, 5e9)
	if err := c.Dump(ctx, "/s.vsf", false, true); err != nil {
		t.Fatal(err)
	}
	if err := c.Undump(ctx, "/s.vsf"); err != nil {
		t.Fatal(err)
	}
	v, err := c.ViceInfo(ctx)
	if err != nil || v.Major != 3 || v.Minor != 10 {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := c.ViceInfo(ctx); !errors.Is(err, ErrMalformed) {
		t.Fatalf("%v", err)
	}
	for _, name := range []string{"", "a\x00b", strings.Repeat("x", 256)} {
		if c.Dump(ctx, name, false, false) == nil || c.Undump(ctx, name) == nil {
			t.Errorf("name %q accepted", name)
		}
	}
}

func TestDisplay(t *testing.T) {
	// A 4x2 frame with a 2x1 visible area at (1,1), 8 bits per pixel.
	head := "0d000000 0400 0200 0100 0100 0200 0100 08 08000000"
	c := serve(t,
		scripted{CmdDisplayGet, "01 00", []reply{{uint8(CmdDisplayGet), 0, head + "0001020304050607"}}},
		scripted{CmdDisplayGet, "00 00", []reply{{uint8(CmdDisplayGet), 0, head + "00010203"}}},
	)
	ctx := ctxTimeout(t, 5e9)
	d, err := c.DisplayGet(ctx, true)
	if err != nil || d.DebugWidth != 4 || d.InnerWidth != 2 || len(d.Pixels) != 8 || d.Pixels[7] != 7 {
		t.Fatalf("%+v %v", d, err)
	}
	// VICE 3.10 leaves out the last 4 pixels of the image it declares.
	d, err = c.DisplayGet(ctx, false)
	if err != nil || len(d.Pixels) != 8 || d.Pixels[3] != 3 || d.Pixels[7] != 0 {
		t.Fatalf("image cut by 4: %+v %v", d, err)
	}
	if _, err := ParseDisplay(unhex(t, head+"000102")); !errors.Is(err, ErrMalformed) {
		t.Fatalf("short image: %v", err)
	}
	for name, b := range map[string][]byte{
		"short":      unhex(t, "0d000000 0400"),
		"huge info":  unhex(t, "ffffff7f 0400 0200 0100 0100 0200 0100 08 08000000 0001020304050607"),
		"depth":      unhex(t, "0d000000 0400 0200 0100 0100 0200 0100 07 08000000 0001020304050607"),
		"outside":    unhex(t, "0d000000 0400 0200 0300 0100 0200 0100 08 08000000 0001020304050607"),
		"zero depth": unhex(t, "0d000000 0400 0200 0100 0100 0200 0100 00 08000000 0001020304050607"),
	} {
		if _, err := ParseDisplay(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDecodeEvent(t *testing.T) {
	regs := unhex(t, "0a00 030375fd 03000000 03010000 03023000 0304fd00 03372f00 03383700 03050700 03350000 03360100")
	cases := []struct {
		m    Message
		want Event
	}{
		{Message{Type: EvStopped, Body: []byte{0x75, 0xFD}}, Stopped{0xFD75}},
		{Message{Type: EvResumed, Body: []byte{0x0D, 0x08}}, Resumed{0x080D}},
		{Message{Type: EvJam, Body: []byte{0x02, 0x08}}, Jam{0x0802}},
		{Message{Type: 0x77, Body: []byte{1}}, UnknownEvent{Type: 0x77, Body: []byte{1}}},
	}
	for _, tc := range cases {
		got, err := DecodeEvent(tc.m)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%+v: %+v, %v", tc.m, got, err)
		}
	}
	ev, err := DecodeEvent(Message{Type: EvCheckpointInfo, Body: unhex(t, "020000000120d020d00101020001000000000000000000")})
	if err != nil {
		t.Fatal(err)
	}
	if hit := ev.(CheckpointHit); !hit.Checkpoint.Hit || hit.Checkpoint.Number != 2 || hit.Checkpoint.HitCount != 1 {
		t.Errorf("%+v", hit)
	}
	ev, err = DecodeEvent(Message{Type: EvRegisters, Body: regs})
	if err != nil || len(ev.(RegistersEvent).Registers) != 10 {
		t.Errorf("%+v %v", ev, err)
	}
	for _, m := range []Message{
		{Type: EvStopped, Body: []byte{1}}, {Type: EvResumed}, {Type: EvJam, Body: nil},
		{Type: EvCheckpointInfo, Body: []byte{1, 2, 3}}, {Type: EvRegisters, Body: []byte{9}},
	} {
		if _, err := DecodeEvent(m); !errors.Is(err, ErrMalformed) {
			t.Errorf("%+v: %v", m, err)
		}
	}
}

func TestCallMultiLimits(t *testing.T) {
	// A hostile monitor that never ends a list must not hold the client.
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		for i := 0; i < maxMulti+10; i++ {
			conn.Write(response(uint8(CmdCheckpointGet), 0, req.id, unhex(t, cpInfo1)))
		}
	})
	c := dial(t, addr)
	if _, err := c.CheckpointList(ctxTimeout(t, 5e9)); err == nil {
		t.Fatal("endless list accepted")
	}
	// The connection is still usable for the next call (the reader dropped the rest).
}

// A list of few but huge messages stops at the byte cap, not at 4 GiB (audit
// 65B, R65B-R2).
func TestCallMultiByteCap(t *testing.T) {
	big := make([]byte, MaxBody)
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		for i := 0; i < maxMultiBytes/MaxBody+4; i++ {
			if _, err := conn.Write(response(uint8(CmdCheckpointGet), 0, req.id, big)); err != nil {
				return
			}
		}
	})
	c := dial(t, addr)
	_, err := c.CheckpointList(ctxTimeout(t, 20e9))
	if err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Fatalf("huge list: %v", err)
	}
}

func TestValidateCondition(t *testing.T) {
	for _, text := range []string{
		"A == $20", "X > 5", "@io:$d012 == $30", "RL == 100", "(A == $20) && (X == 1)",
		"(A == $20) || (Y != 0)", "PC == $0810", "@cpu:$d020 == 1", "(@cpu:$39 == $0a) && (@cpu:$3a == $00)",
	} {
		if got, err := ValidateCondition("  " + text + " "); err != nil || got != text {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
	if got, err := ValidateCondition("  \n"); err != nil || got != "" {
		t.Errorf("blank: %q, %v", got, err)
	}
	for _, text := range []string{
		"A == $20; quit", `A == "x"`, "X == \xff", "A == 1\x00", "A == $20\nquit", "A == `1`",
		"(A == 1", "A == 1)", ")A == 1(", "A", "A == " + strings.Repeat("1", MaxCondition),
	} {
		if _, err := ValidateCondition(text); !errors.Is(err, ErrCondition) {
			t.Errorf("%q accepted: %v", text, err)
		}
	}
}

// A drive checkpoint carries the memory space as a ninth request byte, and
// the answer must name the same space (layout measured with VICE 3.10 and
// a checkpoint in drive 8's memory).
func TestCheckpointSetDriveSpace(t *testing.T) {
	const drive8 = "01000000 00 0205 0205 01 01 04 00 00000000 00000000 00 01"
	c := serve(t,
		scripted{CmdCheckpointSet, "0205 0205 01 01 04 00 01", []reply{{uint8(CmdCheckpointGet), 0, drive8}}},
		scripted{CmdCheckpointSet, "0205 0205 01 01 04 00 01", []reply{{uint8(CmdCheckpointGet), 0, "01000000 00 0205 0205 01 01 04 00 00000000 00000000 00 00"}}},
		scripted{CmdCheckpointSet, "0205 0205 01 01 04 00 02", []reply{{uint8(CmdCheckpointGet), 0, "01000000 00 0205 0205 01 01 04 00 00000000 00000000 00"}}},
	)
	ctx := ctxTimeout(t, 5e9)
	cp, err := c.CheckpointSet(ctx, CheckpointSpec{Start: 0x0502, End: 0x0502, Op: OpExec, Stop: true, Enabled: true, Space: MemDrive8})
	if err != nil || cp.MemSpace != MemDrive8 {
		t.Fatalf("%+v %v", cp, err)
	}
	// VICE answered for the computer: refused.
	if _, err := c.CheckpointSet(ctx, CheckpointSpec{Start: 0x0502, End: 0x0502, Op: OpExec, Stop: true, Enabled: true, Space: MemDrive8}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("wrong space accepted: %v", err)
	}
	// A VICE that does not report the space cannot be trusted with a drive.
	if _, err := c.CheckpointSet(ctx, CheckpointSpec{Start: 0x0502, End: 0x0502, Op: OpExec, Stop: true, Enabled: true, Space: MemDrive9}); !errors.Is(err, ErrMalformed) {
		t.Fatalf("unreported space accepted: %v", err)
	}
	if _, err := c.CheckpointSet(ctx, CheckpointSpec{Start: 1, End: 1, Op: OpExec, Space: 7}); err == nil {
		t.Fatal("memory space 7 accepted")
	}
}

func TestVisibleBorder(t *testing.T) {
	for _, c := range []struct {
		name       string
		d          Display
		x, y, w, h int
		ok         bool
	}{
		// measured on VICE 3.10: the grab and the area its window shows
		{"pal", Display{DebugWidth: 504, DebugHeight: 312, InnerX: 136, InnerY: 51, InnerWidth: 320, InnerHeight: 200}, 104, 15, 384, 272, true},
		{"ntsc", Display{DebugWidth: 520, DebugHeight: 263, InnerX: 136, InnerY: 31, InnerWidth: 320, InnerHeight: 200}, 104, 8, 384, 247, true},
		{"6567r56a", Display{DebugWidth: 512, DebugHeight: 262, InnerX: 136, InnerY: 31, InnerWidth: 320, InnerHeight: 200}, 104, 8, 384, 247, true},
		{"other height", Display{DebugWidth: 504, DebugHeight: 300, InnerX: 136, InnerY: 51, InnerWidth: 320, InnerHeight: 200}, 0, 0, 0, 0, false},
		{"no window", Display{DebugWidth: 504, DebugHeight: 312}, 0, 0, 0, 0, false},
		{"outside", Display{DebugWidth: 400, DebugHeight: 312, InnerX: 136, InnerY: 51, InnerWidth: 320, InnerHeight: 200}, 0, 0, 0, 0, false},
	} {
		x, y, w, h, ok := c.d.VisibleBorder()
		if x != c.x || y != c.y || w != c.w || h != c.h || ok != c.ok {
			t.Errorf("%s: %d %d %d %d %v", c.name, x, y, w, h, ok)
		}
	}
}
