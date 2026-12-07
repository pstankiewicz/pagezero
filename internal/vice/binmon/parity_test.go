package binmon

// Cases ported from tests/c64_asm/test_debug_pro.py and test_debug_parts.py of
// the c64_asm plugin of C64 Studio for Untitled 3000 (MIT License, Copyright
// (c) 2026 Marcin Staniszczak and contributors): the exact bytes of the
// checkpoint and memory set requests, and the short answers of VICE.

import (
	"errors"
	"testing"
)

// test_checkpoint_encoding and test_memory_set_encoding: the bytes on the wire
func TestParityRequestBytes(t *testing.T) {
	c := serve(t,
		// STORE on $D020: 20d0 20d0 stop enabled op=2 temporary=0
		scripted{CmdCheckpointSet, "20d0 20d0 01 01 02 00", []reply{{uint8(CmdCheckpointGet), 0, "01000000 00 20d0 20d0 01 01 02 00 00000000 00000000 00 00"}}},
		// LOAD|STORE on $0400-$07E7
		scripted{CmdCheckpointSet, "0004 e707 01 01 03 00", []reply{{uint8(CmdCheckpointGet), 0, "02000000 00 0004 e707 01 01 03 00 00000000 00000000 00 00"}}},
		// a temporary exec checkpoint
		scripted{CmdCheckpointSet, "1008 1008 01 01 04 01", []reply{{uint8(CmdCheckpointGet), 0, "03000000 00 1008 1008 01 01 04 01 00000000 00000000 00 00"}}},
		// memory set at $D020: side effects off, main space, bank 0, one byte
		scripted{CmdMemorySet, "00 20d0 20d0 00 0000 02", []reply{{uint8(CmdMemorySet), 0, ""}}},
		scripted{CmdMemorySet, "00 ffff ffff 00 0000 01", []reply{{uint8(CmdMemorySet), 0, ""}}},
	)
	ctx := ctxTimeout(t, 5e9)
	for _, s := range []CheckpointSpec{
		{Start: 0xD020, End: 0xD020, Op: OpStore, Stop: true, Enabled: true},
		{Start: 0x0400, End: 0x07E7, Op: OpLoad | OpStore, Stop: true, Enabled: true},
		{Start: 0x0810, End: 0x0810, Op: OpExec, Stop: true, Enabled: true, Temporary: true},
	} {
		if _, err := c.CheckpointSet(ctx, s); err != nil {
			t.Fatalf("%+v: %v", s, err)
		}
	}
	if err := c.MemorySet(ctx, MemMain, 0, 0xD020, []byte{2}, false); err != nil {
		t.Fatal(err)
	}
	if err := c.MemorySet(ctx, MemMain, 0, 0xFFFF, []byte{1}, false); err != nil {
		t.Fatal(err)
	}
	// the ranges the plugin refuses (0x10 > 0x0F, 0..0x10000, no op, op 8)
	for _, s := range []CheckpointSpec{{Start: 0x10, End: 0x0F, Op: OpExec}, {Start: 0, End: 1, Op: 0}, {Start: 0, End: 1, Op: 8}} {
		if _, err := c.CheckpointSet(ctx, s); err == nil {
			t.Errorf("%+v accepted", s)
		}
	}
}

// test_short_register_answers
func TestParityShortRegisterAnswers(t *testing.T) {
	names := unhex(t, "0100 05031002 5043")
	regs := unhex(t, "0100 03030d08")
	if meta, err := ParseRegistersAvailable(names); err != nil || len(meta) != 1 || meta[0].Name != "PC" || meta[0].ID != 3 {
		t.Fatalf("names: %+v %v", meta, err)
	}
	if vals, err := ParseRegisters(regs); err != nil || len(vals) != 1 || vals[0].Value != 0x080D {
		t.Fatalf("regs: %+v %v", vals, err)
	}
	for _, body := range [][]byte{nil, {1}, regs[:4], names[:5]} {
		if _, err := ParseRegisters(body); !errors.Is(err, ErrMalformed) {
			t.Errorf("registers %x: %v", body, err)
		}
		if _, err := ParseRegistersAvailable(body); !errors.Is(err, ErrMalformed) {
			t.Errorf("register names %x: %v", body, err)
		}
	}
}

// test_short_memory_answers
func TestParityShortMemoryAnswers(t *testing.T) {
	body := unhex(t, "0300 a90160")
	if got, err := ParseMemory(body, 3); err != nil || string(got) != "\xa9\x01\x60" {
		t.Fatalf("%x %v", got, err)
	}
	// more bytes than said: the plugin cuts them; PageZero calls it malformed
	// (differs by design: a reply that disagrees with itself is not trusted)
	if _, err := ParseMemory(append(append([]byte{}, body...), 0), 3); !errors.Is(err, ErrMalformed) {
		t.Errorf("trailing byte: %v", err)
	}
	for _, short := range [][]byte{nil, {3}, body[:4], body[:len(body)-1]} {
		if _, err := ParseMemory(short, 3); !errors.Is(err, ErrMalformed) {
			t.Errorf("%x accepted: %v", short, err)
		}
	}
}

// test_banks: a cut-short answer gives no half names
func TestParityBanksCutShort(t *testing.T) {
	full := unhex(t, "0200 0a000007 64656661756c74 06000003 637075")
	if banks, err := ParseBanks(full); err != nil || len(banks) != 2 {
		t.Fatalf("%+v %v", banks, err)
	}
	for _, short := range [][]byte{nil, {6}, full[:12], full[:13]} {
		if _, err := ParseBanks(short); !errors.Is(err, ErrMalformed) {
			t.Errorf("%x: %v", short, err)
		}
	}
}
