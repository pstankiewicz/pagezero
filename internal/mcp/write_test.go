package mcp

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseHexBytes(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []byte
		bad  bool
	}{
		{"14 00 0a", []byte{0x14, 0, 0x0A}, false},
		{"14000A", []byte{0x14, 0, 0x0A}, false},
		{" ff\t00 ", []byte{0xFF, 0}, false},
		{"", nil, true},
		{"   ", nil, true},
		{"1", nil, true},
		{"1 23", nil, true},
		{"1 2 3 4", nil, true},
		{"4 0 0a", nil, true},
		{"1400 0a", []byte{0x14, 0, 0x0A}, false},
		{"zz", nil, true},
		{"$14", nil, true},
		{"0x14", nil, true},
		{strings.Repeat("00", 4097), nil, true},
		{strings.Repeat(" ", 20000) + "00", nil, true},
	} {
		got, msg := parseHexBytes(c.in)
		if c.bad != (msg != "") || !bytes.Equal(got, c.want) {
			t.Errorf("%q: %x %q", c.in, got, msg)
		}
	}
	if got, msg := parseHexBytes(strings.Repeat("ab", 4096)); msg != "" || len(got) != 4096 {
		t.Errorf("4096 bytes: %d %q", len(got), msg)
	}
}

func TestWriteMemoryNoSession(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	if _, isErr, text := r.tool("write_memory", map[string]any{"address": 0x400, "bytes": "01"}); !isErr || !strings.Contains(text, "run first") {
		t.Fatalf("no session: %v %q", isErr, text)
	}
}

// write_memory on a running program: it pokes, reads back, and the program
// is not stopped by it.
func TestWriteMemory(t *testing.T) {
	r := liveRig(t)
	got := r.ok("write_memory", map[string]any{"address": "$C000", "bytes": "14 00 0a"})
	if got["hex"] != "14000a" || got["matches"] != true || got["address"].(float64) != 0xC000 || got["length"].(float64) != 3 {
		t.Fatalf("write_memory %v", got)
	}
	if !bytes.Equal(r.dbg.Mem[0xC000:0xC003], []byte{0x14, 0, 0x0A}) {
		t.Fatalf("memory %x", r.dbg.Mem[0xC000:0xC003])
	}
	if mem := r.ok("pause", nil); mem["state"] != "stopped" {
		// the fake may not stop on pause; the write must work either way
		t.Logf("pause %v", mem)
	}
	r.ok("write_memory", map[string]any{"address": 0xFFFF, "bytes": "55"})
	if r.dbg.Mem[0xFFFF] != 0x55 {
		t.Fatal("last byte not written")
	}
	for _, bad := range []map[string]any{
		{"address": 0xFFFF, "bytes": "01 02"},
		{"address": 0x400, "bytes": ""},
		{"address": 0x400, "bytes": "0"},
		{"address": 0x400, "bytes": "xy"},
		{"address": 0x400, "bytes": strings.Repeat("00", 4097)},
		{"address": 70000, "bytes": "00"},
		{"address": "nope", "bytes": "00"},
		{"bytes": "00"},
		{"address": 0x400},
	} {
		before := r.dbg.Mem[0x400]
		if _, isErr, _ := r.tool("write_memory", bad); !isErr {
			t.Errorf("accepted %v", bad)
		}
		if r.dbg.Mem[0x400] != before {
			t.Errorf("%v wrote", bad)
		}
	}
}
