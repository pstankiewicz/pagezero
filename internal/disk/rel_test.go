package disk

import (
	"bytes"
	"errors"
	"testing"
)

func relName(s string) []byte { b, _ := FileName(s); return b }

func TestCreateRELAllFormats(t *testing.T) {
	for _, f := range allFormats {
		t.Run(f.String(), func(t *testing.T) {
			im := mustCreate(t, f, Options{Name: "rel"})
			free := im.FreeBlocks()
			i, err := im.CreateREL(relName("records"), 50, 100)
			if err != nil {
				t.Fatal(err)
			}
			info, err := im.RELInfo(i)
			if err != nil {
				t.Fatal(err)
			}
			// 100 records of 50 bytes = 5000 bytes = 20 blocks, one side sector.
			want := 20 + 1
			if f == D81 {
				want++ // the super side sector
			}
			if info.RecordLen != 50 || info.DataBlocks != 20 || info.SideBlocks != want-20 || info.Records < 100 {
				t.Fatalf("%+v", info)
			}
			if got := free - im.FreeBlocks(); got != want {
				t.Errorf("used %d blocks, want %d", got, want)
			}
			if errs := im.Check(); len(errs) != 0 {
				t.Fatalf("check: %v", errs)
			}
			ents, _ := im.Entries()
			if ents[i].Type != REL || ents[i].Blocks != want {
				t.Errorf("entry %+v", ents[i])
			}
			rec, err := im.ReadRecord(i, 7)
			if err != nil || len(rec) != 50 || rec[0] != 0xFF || !bytes.Equal(rec[1:], make([]byte, 49)) {
				t.Errorf("empty record %x %v", rec, err)
			}
			// Write, read back, including records that run over a block end.
			for n := 0; n < 100; n++ {
				if err := im.WriteRecord(i, n, bytes.Repeat([]byte{byte(n + 1)}, 40)); err != nil {
					t.Fatal(n, err)
				}
			}
			for n := 0; n < 100; n++ {
				rec, err := im.ReadRecord(i, n)
				if err != nil || !bytes.Equal(rec, append(bytes.Repeat([]byte{byte(n + 1)}, 40), make([]byte, 10)...)) {
					t.Fatalf("record %d: %x %v", n, rec, err)
				}
			}
			if err := im.WriteRecord(i, 0, make([]byte, 51)); !errors.Is(err, ErrRecordLen) {
				t.Errorf("too long: %v", err)
			}
			if _, err := im.ReadRecord(i, 1<<20); !errors.Is(err, ErrRecord) {
				t.Errorf("beyond: %v", err)
			}
			if errs := im.Check(); len(errs) != 0 {
				t.Fatalf("check after writes: %v", errs)
			}
			// Delete gives every block back.
			if err := im.Delete(i); err != nil {
				t.Fatal(err)
			}
			if im.FreeBlocks() != free {
				t.Errorf("free %d, want %d", im.FreeBlocks(), free)
			}
		})
	}
}

func TestRELGrowsAndAddsSideSectors(t *testing.T) {
	for _, f := range allFormats {
		t.Run(f.String(), func(t *testing.T) {
			im := mustCreate(t, f, Options{Name: "grow"})
			mustAdd(t, im, "other", PRG, bytes.Repeat([]byte{1}, 3000)) // so the blocks are not in one run
			i, err := im.CreateREL(relName("g"), 100, 5)
			if err != nil {
				t.Fatal(err)
			}
			// Record 700 of 100 bytes: 70100 bytes, 276 blocks, 3 side sectors.
			if err := im.WriteRecord(i, 700, []byte("far away")); err != nil {
				t.Fatal(err)
			}
			info, _ := im.RELInfo(i)
			if info.DataBlocks != 276 || info.Records < 701 {
				t.Fatalf("%+v", info)
			}
			if errs := im.Check(); len(errs) != 0 {
				t.Fatalf("%v", errs)
			}
			rec, err := im.ReadRecord(i, 700)
			if err != nil || string(rec[:8]) != "far away" || rec[8] != 0 {
				t.Errorf("%q %v", rec[:10], err)
			}
			// A record in between stayed empty.
			if rec, _ := im.ReadRecord(i, 300); rec[0] != 0xFF || rec[1] != 0 {
				t.Errorf("gap record %x", rec[:4])
			}
			if err := im.WriteRecord(i, 2, []byte("x")); err != nil {
				t.Fatal(err)
			}
			info2, _ := im.RELInfo(i)
			wantSides := 3
			if f == D81 {
				wantSides++
			}
			if info2.SideBlocks != wantSides {
				t.Errorf("side blocks %d, want %d", info2.SideBlocks, wantSides)
			}
		})
	}
}

func TestRELLimits(t *testing.T) {
	im := mustCreate(t, D64, Options{Name: "lim"})
	if _, err := im.CreateREL(relName("a"), 0, 1); !errors.Is(err, ErrRecordLen) {
		t.Errorf("%v", err)
	}
	if _, err := im.CreateREL(relName("a"), 255, 1); !errors.Is(err, ErrRecordLen) {
		t.Errorf("%v", err)
	}
	if _, err := im.CreateREL(relName("a"), 254, 701); !errors.Is(err, ErrRELFull) {
		t.Errorf("%v", err)
	}
	if _, err := im.CreateREL(relName("a"), 254, 600); err != nil {
		t.Fatal(err)
	}
	if _, err := im.CreateREL(relName("a"), 10, 1); err == nil {
		t.Error("duplicate name")
	}
	if _, err := im.CreateREL(relName("b"), 254, 600); !errors.Is(err, ErrDiskFull) {
		t.Errorf("full: %v", err)
	}
	if err := im.WriteRecord(0, 1, nil); err != nil {
		t.Errorf("%v", err)
	}
	// Not a REL entry.
	j := mustAdd(t, im, "p", PRG, []byte{1})
	if _, err := im.ReadRecord(j, 0); !errors.Is(err, ErrNotREL) {
		t.Errorf("%v", err)
	}
	if im.errsEmpty() != nil {
		t.Error("check")
	}
}

func (im *Image) errsEmpty() error {
	if e := im.Check(); len(e) > 0 {
		return e[0]
	}
	return nil
}

func TestRELSideSectorBytes(t *testing.T) {
	im := mustCreate(t, D64, Options{Name: "bytes"})
	i, err := im.CreateREL(relName("x"), 254, 3)
	if err != nil {
		t.Fatal(err)
	}
	raw := im.slotRaw(i)
	side := im.sector(int(raw[21]), int(raw[22]))
	if side[0] != 0 || side[1] != 16+2*3-1 || side[2] != 0 || side[3] != 254 {
		t.Errorf("side sector header %x", side[:8])
	}
	if int(side[4]) != int(raw[21]) || int(side[5]) != int(raw[22]) {
		t.Errorf("side table %x", side[4:8])
	}
	if int(side[16]) != int(raw[3]) || int(side[17]) != int(raw[4]) {
		t.Errorf("first data pair %x vs %d/%d", side[16:18], raw[3], raw[4])
	}
	if raw[23] != 254 || raw[2] != 0x84 {
		t.Errorf("entry %x", raw)
	}
	// 3 records of 254 bytes: 3 blocks; the last one is full: byte 1 = 255.
	data := im.chainOf(int(raw[3]), int(raw[4]))
	if last := im.sector(data[2][0], data[2][1]); last[0] != 0 || last[1] != 255 {
		t.Errorf("last data block link %x", last[:2])
	}
}
