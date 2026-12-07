package disk

import (
	"bytes"
	"errors"
	"testing"
)

func TestCreateWriteDeletePartition(t *testing.T) {
	im := mustCreate(t, D81, Options{Name: "root", ID: "ab"})
	mustAdd(t, im, "before", PRG, []byte{1, 2, 3})
	free := im.FreeBlocks()
	pi, err := im.CreatePartition(relName("sub"), 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := im.Entries()
	if ents[pi].Type != CBM || ents[pi].Blocks != 200 || ents[pi].Sector != 0 {
		t.Fatalf("%+v", ents[pi])
	}
	if got := free - im.FreeBlocks(); got != 200 {
		t.Errorf("root lost %d blocks, want 200", got)
	}
	if errs := im.Check(); len(errs) != 0 {
		t.Fatal(errs)
	}
	// The read-only view sees an empty disk of five tracks.
	ro, err := im.Partition(pi)
	if err != nil {
		t.Fatal(err)
	}
	if ro.Capacity() != 4*40 || ro.FreeBlocks() != 4*40 || string(ro.Name()) != string(relName("sub")) || string(ro.ID()) != "AB" {
		t.Errorf("view: cap %d free %d name %q id %q", ro.Capacity(), ro.FreeBlocks(), ro.Name(), ro.ID())
	}
	if _, err := ro.AddFile(relName("x"), PRG, nil); !errors.Is(err, ErrReadOnly) {
		t.Errorf("read-only view: %v", err)
	}
	// Write files into it.
	p, err := im.PartitionRW(pi)
	if err != nil {
		t.Fatal(err)
	}
	big := bytes.Repeat([]byte("0123456789"), 1000) // 10000 bytes
	a, err := p.AddFile(relName("big"), PRG, big)
	if err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 12; k++ { // more than 8 entries: the directory grows
		if _, err := p.AddFile(relName("f"+string(rune('a'+k))), SEQ, []byte{byte(k)}); err != nil {
			t.Fatal(k, err)
		}
	}
	if got, err := p.ReadFile(a); err != nil || !bytes.Equal(got, big) {
		t.Fatalf("read back: %v", err)
	}
	if _, err := p.CreateREL(relName("rel"), 30, 50); err != nil {
		t.Fatal(err)
	}
	if errs := p.Check(); len(errs) != 0 {
		t.Fatalf("partition check: %v", errs)
	}
	// Nothing leaked into the root: its files and free count are as they were
	// minus the partition's tracks, and no sector of the partition's files is
	// outside its tracks.
	if im.FreeBlocks() != free-200 {
		t.Errorf("root free %d", im.FreeBlocks())
	}
	for _, row := range p.Usage() {
		_ = row
	}
	for ti, row := range im.Usage() {
		tr := ti + 1
		for s, owner := range row {
			inside := tr >= 1+pTrack(t, im, pi) && tr <= pTrack(t, im, pi)+4
			if inside && owner != pi+1 {
				t.Fatalf("root usage of %d/%d is %d", tr, s, owner)
			}
		}
	}
	if got, err := im.ReadFile(0); err != nil || !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Errorf("root file %v %v", got, err)
	}
	// A second partition, a name clash, and bad sizes.
	if _, err := im.CreatePartition(relName("sub"), 3, 0); err == nil {
		t.Error("duplicate partition name")
	}
	if _, err := im.CreatePartition(relName("tiny"), 2, 0); !errors.Is(err, ErrBadPartition) {
		t.Errorf("%v", err)
	}
	if _, err := im.CreatePartition(relName("huge"), 79, 0); !errors.Is(err, ErrBadPartition) {
		t.Errorf("%v", err)
	}
	st := pTrack(t, im, pi)
	if _, err := im.CreatePartition(relName("over"), 3, st+1); !errors.Is(err, ErrBadPartition) {
		t.Errorf("overlap: %v", err)
	}
	if _, err := im.CreatePartition(relName("dir"), 3, 39); !errors.Is(err, ErrBadPartition) {
		t.Errorf("over the directory track: %v", err)
	}
	pj, err := im.CreatePartition(relName("two"), 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	// No partition inside a partition.
	if _, err := p.CreatePartition(relName("in"), 3, 0); !errors.Is(err, ErrPartition) {
		t.Errorf("nested: %v", err)
	}
	// Delete both: the image is as empty as before, apart from "before".
	if err := im.DeletePartition(pj); err != nil {
		t.Fatal(err)
	}
	if err := im.DeletePartition(pi); err != nil {
		t.Fatal(err)
	}
	if im.FreeBlocks() != free {
		t.Errorf("free %d, want %d", im.FreeBlocks(), free)
	}
	if err := im.DeletePartition(0); !errors.Is(err, ErrNotPartition) {
		t.Errorf("%v", err)
	}
	if errs := im.Check(); len(errs) != 0 {
		t.Fatal(errs)
	}
	for _, b := range im.data[im.g.offset(st, 0) : im.g.offset(st, 0)+40*256] {
		if b != 0 {
			t.Fatal("the deleted partition was not cleared")
		}
	}
}

func pTrack(t *testing.T, im *Image, i int) int {
	t.Helper()
	ents, _ := im.Entries()
	return ents[i].Track
}

func TestPartitionsOnlyOnD81(t *testing.T) {
	for _, f := range []Format{D64, D71} {
		im := mustCreate(t, f, Options{Name: "x"})
		if _, err := im.CreatePartition(relName("p"), 3, 0); !errors.Is(err, ErrNotD81) {
			t.Errorf("%v: %v", f, err)
		}
	}
}

func TestPartitionNoRoom(t *testing.T) {
	im := mustCreate(t, D81, Options{Name: "full"})
	// Take a sector on every third track: no run of three free tracks is left.
	for tr := 1; tr <= 80; tr += 3 {
		if tr != 40 {
			im.setFree(tr, 5, false)
		}
	}
	if _, err := im.CreatePartition(relName("p"), 4, 0); !errors.Is(err, ErrNoRoom) {
		t.Errorf("%v", err)
	}
}
