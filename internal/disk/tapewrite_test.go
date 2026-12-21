package disk

import (
	"bytes"
	"errors"
	"testing"
)

func prgOf(start int, body []byte) []byte {
	return append([]byte{byte(start), byte(start >> 8)}, body...)
}

func nameOf(t *testing.T, s string) []byte {
	t.Helper()
	n, err := FileName(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func exportAll(t *testing.T, v Volume) [][]byte {
	t.Helper()
	ents, err := v.Entries()
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for _, e := range ents {
		d, err := v.Export(e.Index)
		if err != nil {
			t.Fatalf("export %q: %v", ASCII(e.Name), err)
		}
		out = append(out, d)
	}
	return out
}

func TestT64WriteRoundTrip(t *testing.T) {
	tn, err := TapeName("My Tape")
	if err != nil {
		t.Fatal(err)
	}
	tp, err := NewT64(tn)
	if err != nil {
		t.Fatal(err)
	}
	if ents, _ := tp.Entries(); len(ents) != 0 {
		t.Fatalf("new tape has %d entries", len(ents))
	}
	files := [][]byte{
		prgOf(0x0801, randBytes(10, 1)),
		prgOf(0xC000, randBytes(300, 2)),
		prgOf(0x0002, randBytes(0xFFFE, 3)), // reaches $10000
	}
	for i, f := range files {
		at, err := tp.AddFile(nameOf(t, []string{"hello", "World", "big"}[i]), f)
		if err != nil || at != i {
			t.Fatalf("add %d: %d %v", i, at, err)
		}
	}
	v, err := Load("x.t64", tp.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if string(ASCII(v.Title())) != "My Tape" {
		t.Errorf("title %q", ASCII(v.Title()))
	}
	got := exportAll(t, v)
	for i := range files {
		if !bytes.Equal(got[i], files[i]) {
			t.Errorf("file %d differs (%d vs %d bytes)", i, len(got[i]), len(files[i]))
		}
	}
	// Header fields.
	b := tp.Bytes()
	if string(b[:20]) != t64Sig || b[0x20] != 0 || b[0x21] != 1 || le16(b[0x22:]) != 3 || le16(b[0x24:]) != 3 {
		t.Errorf("bad header % x", b[:0x30])
	}
	e0 := b[t64Header:]
	if e0[0] != 1 || e0[1] != 0x82 || le16(e0[2:]) != 0x0801 || le16(e0[4:]) != 0x0801+10 || le32(e0[8:]) != int64(t64Header+3*t64Entry) {
		t.Errorf("bad entry % x", e0[:32])
	}
	if !bytes.HasPrefix(e0[16:32], nameOf(t, "hello")) || e0[31] != 0x20 {
		t.Errorf("entry name % x", e0[16:32])
	}
	if b[0x39] != 0x20 || b[0x3F] != 0x20 {
		t.Errorf("tape name not padded with $20: % x", b[0x28:0x40])
	}
}

func TestT64Edit(t *testing.T) {
	tp, _ := NewT64([]byte("T"))
	a, b, c := prgOf(0x0801, randBytes(20, 1)), prgOf(0x1000, randBytes(30, 2)), prgOf(0x2000, randBytes(40, 3))
	for i, f := range [][]byte{a, b, c} {
		if _, err := tp.AddFile(nameOf(t, string(rune('a'+i))), f); err != nil {
			t.Fatal(err)
		}
	}
	if err := tp.Rename(1, nameOf(t, "renamed")); err != nil {
		t.Fatal(err)
	}
	ents, _ := tp.Entries()
	if ASCII(ents[1].Name) != "renamed" {
		t.Errorf("rename: %q", ASCII(ents[1].Name))
	}
	if err := tp.Move(2, 0); err != nil {
		t.Fatal(err)
	}
	got := exportAll(t, tp)
	if !bytes.Equal(got[0], c) || !bytes.Equal(got[1], a) || !bytes.Equal(got[2], b) {
		t.Error("move: order wrong")
	}
	if err := tp.Delete(1); err != nil {
		t.Fatal(err)
	}
	got = exportAll(t, tp)
	if len(got) != 2 || !bytes.Equal(got[0], c) || !bytes.Equal(got[1], b) {
		t.Error("delete: wrong files left")
	}
	if err := tp.SetName([]byte("NEW")); err != nil || string(tp.Title()) != "NEW" {
		t.Errorf("set name: %v %q", err, tp.Title())
	}
	// Undo by Restore.
	saved := append([]byte(nil), tp.Bytes()...)
	if err := tp.Delete(0); err != nil {
		t.Fatal(err)
	}
	if err := tp.Restore(saved); err != nil {
		t.Fatal(err)
	}
	if ents, _ := tp.Entries(); len(ents) != 2 {
		t.Errorf("restore: %d entries", len(ents))
	}
	for _, e := range []error{tp.Delete(5), tp.Rename(-1, []byte("x")), tp.Move(0, 9)} {
		if !errors.Is(e, ErrNoEntry) {
			t.Errorf("want ErrNoEntry, got %v", e)
		}
	}
	// Delete everything: still a valid, empty tape.
	_ = tp.Delete(0)
	_ = tp.Delete(0)
	if v, err := Load("e.t64", tp.Bytes()); err != nil {
		t.Fatal(err)
	} else if ents, _ := v.Entries(); len(ents) != 0 {
		t.Errorf("%d entries", len(ents))
	}
}

func TestT64WriteErrors(t *testing.T) {
	tp, _ := NewT64(nil)
	cases := []struct {
		name string
		prg  []byte
		want error
	}{
		{"x", nil, ErrNotAPRG},
		{"x", []byte{1}, ErrNotAPRG},
		{"x", []byte{1, 8}, ErrNoData},
		{"x", prgOf(0xFFFF, []byte{1, 2}), ErrTooLarge},
		{"", prgOf(0x801, []byte{1}), ErrEmptyName},
		{"01234567890123456", prgOf(0x801, []byte{1}), ErrNameLength},
	}
	for _, c := range cases {
		n, _ := PETSCII(c.name, 99, "")
		if _, err := tp.AddFile(n, c.prg); !errors.Is(err, c.want) {
			t.Errorf("%q: %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := TapeName("0123456789012345678901234"); !errors.Is(err, ErrTapeName) {
		t.Errorf("long tape name: %v", err)
	}
	if ents, _ := tp.Entries(); len(ents) != 0 {
		t.Error("a failed add changed the tape")
	}
}

func TestT64KeepsSnapshot(t *testing.T) {
	raw := buildT64(4, 2, []t64File{
		{"SNAP", 0, 0, randBytes(50, 7)},
		{"HELLO", 0x0801, 0x0801 + 10, randBytes(10, 1)},
	}, 1)
	raw[t64Header] = 3 // the first entry is a snapshot
	tp, err := OpenT64(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tp.AddFile(nameOf(t, "new"), prgOf(0x1000, []byte{9, 9})); err != nil {
		t.Fatal(err)
	}
	ents, _ := tp.Entries()
	if len(ents) != 3 || ents[0].Note != NoteSnapshot {
		t.Fatalf("entries %+v", ents)
	}
	if !bytes.Contains(tp.Bytes(), randBytes(50, 7)) {
		t.Error("snapshot data lost")
	}
}

func TestTapWriteRoundTrip(t *testing.T) {
	for _, ntsc := range []bool{false, true} {
		w := NewTapWriter(TapOptions{NTSC: ntsc, EndOfTape: true})
		files := [][]byte{
			prgOf(0x0801, randBytes(100, 1)),
			prgOf(0xC000, randBytes(1000, 2)),
			prgOf(0x0801, []byte{0x55}),
		}
		names := []string{"basic", "Code", "one"}
		for i, f := range files {
			if err := w.AddFile(nameOf(t, names[i]), f); err != nil {
				t.Fatal(err)
			}
		}
		b, err := w.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		b2, _ := w.Bytes()
		if !bytes.Equal(b, b2) {
			t.Error("Bytes is not repeatable")
		}
		if string(b[:12]) != tapSig || b[12] != 1 || int(le32(b[16:])) != len(b)-tapHeader {
			t.Errorf("bad header % x", b[:20])
		}
		if (b[14] == 1) != ntsc {
			t.Errorf("video byte %d", b[14])
		}
		tp, err := OpenTAP(b)
		if err != nil {
			t.Fatal(err)
		}
		ents, _ := tp.Entries()
		if len(ents) != len(files) {
			t.Fatalf("ntsc=%v: %d entries", ntsc, len(ents))
		}
		for i, e := range ents {
			if e.Note != "" || e.Damaged || ASCII(e.Name) != names[i] {
				t.Errorf("entry %d: %+v", i, e)
			}
			d, err := tp.Export(e.Index)
			if err != nil || !bytes.Equal(d, files[i]) {
				t.Errorf("ntsc=%v file %d: %v, %d bytes want %d", ntsc, i, err, len(d), len(files[i]))
			}
		}
		// The first leader is about 10 s, so the tape is longer than that.
		if tp.Seconds < 10 {
			t.Errorf("tape is %d s long", tp.Seconds)
		}
	}
}

func TestTapWriteHeaderBlock(t *testing.T) {
	w := NewTapWriter(TapOptions{})
	if err := w.AddFile(nameOf(t, "x"), prgOf(0xC000, []byte{1, 2, 3})); err != nil {
		t.Fatal(err)
	}
	b, _ := w.Bytes()
	var cls []byte
	forEachPulse(b[tapHeader:], 1, func(c int) { cls = append(cls, classify(c)) })
	blocks := decodeBlocks(cls)
	if len(blocks) != 4 || blocks[0].rep || !blocks[1].rep {
		t.Fatalf("%d blocks", len(blocks))
	}
	h := blocks[0].payload
	if len(h) != 192 || h[0] != 3 || le16(h[1:]) != 0xC000 || le16(h[3:]) != 0xC003 || h[6] != 0x20 || h[191] != 0x20 {
		t.Errorf("header % x", h[:24])
	}
	if !bytes.Equal(blocks[0].payload, blocks[1].payload) || !bytes.Equal(blocks[2].payload, []byte{1, 2, 3}) {
		t.Error("copies differ")
	}
	for i, bl := range blocks {
		if !bl.ok {
			t.Errorf("block %d: checksum", i)
		}
	}
}

func TestTapWriteErrors(t *testing.T) {
	w := NewTapWriter(TapOptions{})
	if err := w.AddFile(nameOf(t, "x"), []byte{1}); !errors.Is(err, ErrNotAPRG) {
		t.Errorf("%v", err)
	}
	if _, err := w.Bytes(); !errors.Is(err, ErrNotAPRG) {
		t.Errorf("Bytes after an error: %v", err)
	}
	w = NewTapWriter(TapOptions{})
	if err := w.AddFile(nameOf(t, "x"), prgOf(0xFFFF, []byte{1, 2})); !errors.Is(err, ErrTooLarge) {
		t.Errorf("%v", err)
	}
	// An empty tape is a valid .tap with no files.
	w = NewTapWriter(TapOptions{})
	b, err := w.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if tp, err := OpenTAP(b); err != nil {
		t.Fatal(err)
	} else if ents, _ := tp.Entries(); len(ents) != 0 {
		t.Errorf("%d entries", len(ents))
	}
}

func TestTapWriteTruncatedReads(t *testing.T) {
	w := NewTapWriter(TapOptions{})
	_ = w.AddFile(nameOf(t, "x"), prgOf(0x0801, randBytes(200, 4)))
	b, _ := w.Bytes()
	for n := tapHeader; n < len(b); n += 997 {
		if _, err := OpenTAP(b[:n]); err != nil {
			t.Fatalf("cut at %d: %v", n, err)
		}
	}
}

// B47-R2: a PRG of 65536 bytes at $0000 has an end address of 0 in a T64, so
// it is refused instead of losing a byte on the next rebuild.
func TestT64FullPRGAtZeroIsRefused(t *testing.T) {
	tp, _ := NewT64(nil)
	if _, err := tp.AddFile(nameOf(t, "x"), prgOf(0, make([]byte, 0x10000))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if _, err := tp.AddFile(nameOf(t, "y"), prgOf(1, make([]byte, 0xFFFF))); err != nil {
		t.Fatalf("a file that ends at $10000 from $0001: %v", err)
	}
}
