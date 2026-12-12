package binmon

import (
	"encoding/binary"
	"errors"
	"testing"
)

// histItem builds one history item the way VICE 3.10 sends it: the six CPU
// registers, the raster line and cycle as 0xFFFF, the clock and four
// instruction bytes behind a length byte.
func histItem(pc uint16, clock uint64, instr ...byte) []byte {
	var regs []byte
	for _, r := range []RegisterValue{{3, pc}, {0, 0}, {1, 0}, {2, 0xA7}, {4, 0xFD}, {5, 0xA5}, {0x35, 0xFFFF}, {0x36, 0xFFFF}} {
		regs = append(regs, 3, r.ID, byte(r.Value), byte(r.Value>>8))
	}
	b := []byte{0, 0}
	binary.LittleEndian.PutUint16(b, 8)
	b = append(b, regs...)
	b = binary.LittleEndian.AppendUint64(b, clock)
	b = append(b, byte(len(instr)))
	b = append(b, instr...)
	return append([]byte{byte(len(b))}, b...)
}

func histBody(items ...[]byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(items)))
	for _, it := range items {
		b = append(b, it...)
	}
	return b
}

func TestParseCPUHistory(t *testing.T) {
	// The first item is the one VICE 3.10 sent for a BNE at $FD84 (captured).
	real := unhex(t, "2f 0800 0303 84fd 0300 0000 0301 0000 0302 a700 0304 fd00 0305 a500 0335 ffff 0336 ffff 8199000000000000 04 d0e800ff")
	body := append(binary.LittleEndian.AppendUint32(nil, 2), real...)
	body = append(body, histItem(0x0841, 0x9984, 0xCA, 0xD0, 0xFD, 0)...)
	got, err := ParseCPUHistory(body, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Clock != 0x9981 || got[1].Clock != 0x9984 {
		t.Fatalf("%+v", got)
	}
	if pc, ok := got[0].Register(3); !ok || pc != 0xFD84 {
		t.Fatalf("pc %#x %v", pc, ok)
	}
	if v, ok := got[0].Register(0x35); !ok || v != 0xFFFF {
		t.Fatalf("lin %#x %v", v, ok)
	}
	if _, ok := got[0].Register(0x77); ok {
		t.Fatal("register that is not there")
	}
	if got[0].Bytes[0] != 0xD0 || len(got[0].Bytes) != 4 || got[1].Bytes[0] != 0xCA {
		t.Fatalf("bytes %x %x", got[0].Bytes, got[1].Bytes)
	}
	if v, _ := got[1].Register(3); v != 0x0841 {
		t.Fatalf("second pc %#x", v)
	}
	if l, err := ParseCPUHistory(histBody(), 5); err != nil || len(l) != 0 {
		t.Fatalf("empty history: %v %v", l, err)
	}
}

func TestParseCPUHistoryRejects(t *testing.T) {
	ok := histItem(0x0841, 100, 0xCA, 0, 0, 0)
	ok2 := histItem(0x0842, 102, 0xD0, 0xFD, 0, 0)
	cut := func(b []byte, n int) []byte { return b[:len(b)-n] }
	bad := map[string][]byte{
		"empty":              nil,
		"short count":        {1, 0},
		"more than asked":    histBody(ok, ok2, ok),
		"huge count":         {0xFF, 0xFF, 0xFF, 0xFF},
		"count without data": {1, 0, 0, 0},
		"cut short":          cut(histBody(ok, ok2), 3),
		"trailing":           append(histBody(ok), 0),
		"zero clock":         histBody(histItem(1, 0, 0xEA, 0, 0, 0)),
		"clock goes back":    histBody(ok2, ok),
		"item size lies":     histBody(flip(ok, 0, 0x7F)),
		"item too small":     histBody([]byte{3, 0, 0, 0}),
		"too many registers": histBody(flip(ok, 1, 0xFF)),
		"register size 2":    histBody(flip(ok, 3, 2)),
		"no instruction":     histBody(flip(ok, len(ok)-5, 0)),
		"instr length lies":  histBody(flip(ok, len(ok)-5, 5)),
		"instr length huge":  histBody(flip(ok, len(ok)-5, 200)),
	}
	for name, b := range bad {
		if _, err := ParseCPUHistory(b, 2); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func flip(b []byte, i int, v byte) []byte {
	c := append([]byte{}, b...)
	c[i] = v
	return c
}

func TestCPUHistoryCommand(t *testing.T) {
	body := histBody(histItem(0x0841, 100, 0xCA, 0, 0, 0), histItem(0x0842, 102, 0xD0, 0xFD, 0, 0))
	c := serve(t,
		scripted{CmdCPUHistoryGet, "00 02000000", []reply{{uint8(CmdCPUHistoryGet), 0, hexOf(body)}}},
		scripted{CmdCPUHistoryGet, "00 05000000", []reply{{uint8(CmdCPUHistoryGet), 0x83, ""}}}, // an older VICE
	)
	ctx := ctxTimeout(t, 5e9)
	h, err := c.CPUHistory(ctx, MemMain, 2)
	if err != nil || len(h) != 2 || h[1].Clock != 102 {
		t.Fatalf("%+v %v", h, err)
	}
	var ce *CommandError
	if _, err := c.CPUHistory(ctx, MemMain, 5); !errors.As(err, &ce) || ce.Code != ErrCodeUnknownCommand {
		t.Fatalf("unknown command: %v", err)
	}
	for _, n := range []int{0, -1, MaxHistoryItems + 1} {
		if _, err := c.CPUHistory(ctx, MemMain, n); err == nil {
			t.Errorf("count %d accepted", n)
		}
	}
	if _, err := c.CPUHistory(ctx, 9, 1); err == nil {
		t.Error("bad memspace accepted")
	}
}

func TestResourceInt(t *testing.T) {
	name := "4d6f6e69746f72436869734c696e6573" // MonitorChisLines
	c := serve(t,
		scripted{CmdResourceGet, "10 " + name, []reply{{uint8(CmdResourceGet), 0, "01 04 00200000"}}},
		scripted{CmdResourceSet, "01 10 " + name + " 04 00280000", []reply{{uint8(CmdResourceSet), 0, ""}}},
		scripted{CmdResourceGet, "10 " + name, []reply{{uint8(CmdResourceGet), 0, "00 04 61626364"}}}, // a string
	)
	ctx := ctxTimeout(t, 5e9)
	if v, err := c.ResourceInt(ctx, "MonitorChisLines"); err != nil || v != 8192 {
		t.Fatalf("%d %v", v, err)
	}
	if err := c.SetResourceInt(ctx, "MonitorChisLines", 10240); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ResourceInt(ctx, "MonitorChisLines"); !errors.Is(err, ErrMalformed) {
		t.Fatalf("string resource: %v", err)
	}
	for _, n := range []string{"", "a b", "caf\u00e9", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"} {
		if _, err := c.ResourceInt(ctx, n); err == nil {
			t.Errorf("name %q accepted", n)
		}
		if err := c.SetResourceInt(ctx, n, 1); err == nil {
			t.Errorf("set of name %q accepted", n)
		}
	}
	if err := c.SetResourceInt(ctx, "X", 1<<40); err == nil {
		t.Error("value above 32 bits accepted")
	}
}

func hexOf(b []byte) string {
	const d = "0123456789abcdef"
	out := make([]byte, 0, 2*len(b))
	for _, v := range b {
		out = append(out, d[v>>4], d[v&15])
	}
	return string(out)
}

func FuzzParseCPUHistory(f *testing.F) {
	f.Add(histBody(histItem(0x0841, 100, 0xCA, 0, 0, 0), histItem(0x0842, 102, 0xD0, 0xFD, 0, 0)))
	f.Add([]byte{})
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF, 1, 2, 3})
	f.Fuzz(func(t *testing.T, b []byte) {
		items, err := ParseCPUHistory(b, 64)
		if err != nil {
			return
		}
		var prev uint64
		for _, it := range items {
			if it.Clock < prev || it.Clock == 0 || len(it.Bytes) < 1 {
				t.Fatalf("accepted %+v", it)
			}
			prev = it.Clock
		}
	})
}

func TestParseResourceString(t *testing.T) {
	if s, err := ParseResourceString([]byte{0, 3, 'a', 'b', 'c'}); err != nil || s != "abc" {
		t.Fatalf("%q %v", s, err)
	}
	for _, b := range [][]byte{nil, {0}, {1, 1, 'a'}, {0, 2, 'a'}, {0, 0, 'a'}} {
		if _, err := ParseResourceString(b); err == nil {
			t.Errorf("accepted %v", b)
		}
	}
}

func TestParseCPUHistoryLoose(t *testing.T) {
	a := histItem(0x0841, 500, 0xCA, 0, 0, 0)
	b := histItem(0x0842, 100, 0xD0, 0xFD, 0, 0) // the clock goes back: a restore
	z := histItem(0x0000, 0, 0xEA, 0, 0, 0)      // an empty item of a resized history
	got, err := ParseCPUHistoryLoose(histBody(a, b, z), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Clock != 500 || got[1].Clock != 100 || got[0].Blank || got[1].Blank || !got[2].Blank {
		t.Fatalf("%+v", got)
	}
	for name, body := range map[string][]byte{
		"empty":           nil,
		"more than asked": histBody(a, b, a),
		"trailing":        append(histBody(a), 0),
		"cut short":       histBody(a)[:10],
		"item size lies":  histBody(flip(a, 0, 0x7F)),
	} {
		if _, err := ParseCPUHistoryLoose(body, 2); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzParseCPUHistoryLoose(f *testing.F) {
	f.Add(histBody(histItem(0x0841, 500, 0xCA, 0, 0, 0), histItem(1, 0, 0xEA)))
	f.Fuzz(func(t *testing.T, b []byte) {
		got, err := ParseCPUHistoryLoose(b, 64)
		if err == nil && len(got) > 64 {
			t.Fatalf("%d items", len(got))
		}
	})
}
