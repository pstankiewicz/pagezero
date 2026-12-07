package disk

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

var allFormats = []Format{D64, D71, D81}

func mustCreate(t testing.TB, f Format, o Options) *Image {
	t.Helper()
	im, err := Create(f, o)
	if err != nil {
		t.Fatal(err)
	}
	return im
}

func mustAdd(t testing.TB, im *Image, name string, typ FileType, data []byte) int {
	t.Helper()
	n, err := FileName(name)
	if err != nil {
		t.Fatal(err)
	}
	i, err := im.AddFile(n, typ, data)
	if err != nil {
		t.Fatalf("add %q: %v", name, err)
	}
	return i
}

func noProblems(t testing.TB, im *Image) {
	t.Helper()
	for _, err := range im.Check() {
		t.Errorf("check: %v", err)
	}
}

func TestCreateEmpty(t *testing.T) {
	cases := []struct {
		f      Format
		tracks int
		size   int
		free   int
	}{
		{D64, 35, Size35, 664}, {D64, 40, Size40, 749}, {D71, 70, SizeD71, 1328}, {D81, 80, SizeD81, 3160},
	}
	for _, c := range cases {
		for _, ei := range []bool{false, true} {
			im := mustCreate(t, c.f, Options{Name: "empty", ID: "ab", Tracks: c.tracks, ErrorInfo: ei})
			want := c.size
			if ei {
				want += im.Sectors()
			}
			if len(im.Bytes()) != want || im.HasErrorInfo() != ei {
				t.Errorf("%v/%d ei=%v: %d bytes, want %d", c.f, c.tracks, ei, len(im.Bytes()), want)
			}
			if im.FreeBlocks() != c.free || im.Capacity() != c.free {
				t.Errorf("%v/%d: free %d capacity %d, want %d", c.f, c.tracks, im.FreeBlocks(), im.Capacity(), c.free)
			}
			if string(im.Name()) != ASCIIToPET("empty") || string(im.ID()) != ASCIIToPET("ab") {
				t.Errorf("%v: name %q id %q", c.f, im.Name(), im.ID())
			}
			noProblems(t, im)
			// The bytes open again, to the same thing.
			re, err := Open(append([]byte(nil), im.Bytes()...))
			if err != nil || re.Format() != c.f || re.Tracks() != c.tracks || re.HasErrorInfo() != ei || re.FreeBlocks() != c.free {
				t.Errorf("%v: reopen: %v", c.f, err)
			}
			if ents, err := re.Entries(); err != nil || len(ents) != 0 {
				t.Errorf("%v: entries %v %v", c.f, ents, err)
			}
			d, err := Read(im.Bytes())
			if err != nil || d.Format != c.f || d.FreeBlocks != c.free {
				t.Errorf("%v: Read: %v", c.f, err)
			}
		}
	}
	if _, err := Create(D71, Options{Name: "x", Tracks: 35}); !errors.Is(err, ErrBadTracks) {
		t.Errorf("d71 with 35 tracks: %v", err)
	}
	if _, err := Create(D81, Options{Name: "x", Tracks: 40}); !errors.Is(err, ErrBadTracks) {
		t.Errorf("d81 with 40 tracks: %v", err)
	}
}

// ASCIIToPET is a test shortcut for the PETSCII of a disk name.
func ASCIIToPET(s string) string {
	b, err := DiskName(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestBAMLayoutOfEmptyImages(t *testing.T) {
	d71 := mustCreate(t, D71, Options{Name: "x"})
	b := d71.Bytes()
	o := d71.g.offset(18, 0)
	if b[o] != 18 || b[o+1] != 1 || b[o+2] != 'A' || b[o+3] != 0x80 {
		t.Errorf("d71 BAM start % x", b[o:o+4])
	}
	if b[o+0xDD] != 21 || b[o+0xDD+17] != 0 || b[o+0xDD+18] != 19 {
		t.Errorf("d71 side 2 counts % x", b[o+0xDD:o+0xDD+35])
	}
	if got := b[d71.g.offset(53, 0)+17*3 : d71.g.offset(53, 0)+18*3]; !bytes.Equal(got, []byte{0, 0, 0}) {
		t.Errorf("track 53 should be taken: % x", got)
	}
	d81 := mustCreate(t, D81, Options{Name: "x", ID: "zz"})
	h := d81.sector(40, 0)
	if h[0] != 40 || h[1] != 3 || h[2] != 'D' || h[0x19] != '3' || h[0x1A] != 'D' {
		t.Errorf("d81 header % x", h[:0x20])
	}
	b1 := d81.sector(40, 1)
	if b1[0] != 40 || b1[1] != 2 || b1[3] != 0xBB || b1[4] != d81.ID()[0] || b1[0x10] != 40 {
		t.Errorf("d81 BAM1 % x", b1[:0x18])
	}
	b2 := d81.sector(40, 2)
	if b2[0] != 0 || b2[1] != 0xFF || b2[0x10] != 40 {
		t.Errorf("d81 BAM2 % x", b2[:0x18])
	}
	if got := d81.sector(40, 1)[0x10+39*6]; got != 36 {
		t.Errorf("track 40 free count %d, want 36", got)
	}
}

func TestRoundTripAllFormats(t *testing.T) {
	for _, f := range allFormats {
		im := mustCreate(t, f, Options{Name: "round", ID: "r1"})
		sizes := []int{0, 1, 253, 254, 255, 508, 600, 5000, 20000}
		want := map[string][]byte{}
		for i, n := range sizes {
			name := fmt.Sprintf("file%d", i)
			data := randBytes(n, int64(i))
			mustAdd(t, im, name, PRG, data)
			want[name] = data
		}
		noProblems(t, im)
		re, err := Open(append([]byte(nil), im.Bytes()...))
		if err != nil {
			t.Fatal(err)
		}
		ents, err := re.Entries()
		if err != nil || len(ents) != len(sizes) {
			t.Fatalf("%v: %d entries, %v", f, len(ents), err)
		}
		blocks := 0
		for i, e := range ents {
			got, err := re.ReadFile(i)
			if err != nil || !bytes.Equal(got, want[e.ASCIIName()]) {
				t.Errorf("%v: %s: %d bytes back, %v", f, e.ASCIIName(), len(got), err)
			}
			if e.Blocks != blocksOf(len(want[e.ASCIIName()])) || e.Type != PRG || !e.Closed {
				t.Errorf("%v: %s: entry %+v", f, e.ASCIIName(), e)
			}
			blocks += e.Blocks
		}
		if re.FreeBlocks() != re.Capacity()-blocks {
			t.Errorf("%v: free %d, want %d", f, re.FreeBlocks(), re.Capacity()-blocks)
		}
		d, err := Read(im.Bytes())
		if err != nil || len(d.Entries) != len(sizes) || !bytes.Equal(d.Entries[8].Data, want["file8"]) {
			t.Errorf("%v: Read: %v", f, err)
		}
	}
}

func TestWriterAllFormats(t *testing.T) {
	for _, f := range allFormats {
		for _, ei := range []bool{false, true} {
			w, err := New(Options{Name: "w", ID: "01", Format: f, ErrorInfo: ei})
			if err != nil {
				t.Fatal(err)
			}
			big := randBytes(9000, 7)
			if err := w.Add("big", PRG, big); err != nil {
				t.Fatal(err)
			}
			if err := w.Add("s", SEQ, []byte("hi")); err != nil {
				t.Fatal(err)
			}
			if err := w.Add("s", SEQ, nil); !errors.Is(err, ErrDuplicate) {
				t.Errorf("duplicate: %v", err)
			}
			img, err := w.Image()
			if err != nil {
				t.Fatal(err)
			}
			d, err := Read(img)
			if err != nil || d.Format != f || len(d.Entries) != 2 || !bytes.Equal(d.Entries[0].Data, big) {
				t.Fatalf("%v: %v", f, err)
			}
			if w.Capacity() != d.FreeBlocks+d.Entries[0].Blocks+d.Entries[1].Blocks {
				t.Errorf("%v: capacity %d", f, w.Capacity())
			}
		}
	}
	if _, err := New(Options{Name: "w", Format: D71, Tracks: 35}); !errors.Is(err, ErrBadTracks) {
		t.Errorf("d71 35: %v", err)
	}
}

func TestFileInterleaveOnD71AndD81(t *testing.T) {
	im := mustCreate(t, D71, Options{Name: "x"})
	mustAdd(t, im, "a", PRG, make([]byte, 254*5))
	ents, _ := im.Entries()
	t0, s0 := ents[0].Track, ents[0].Sector
	if t0 != 17 || s0 != 0 {
		t.Errorf("d71 first block at %d/%d", t0, s0)
	}
	var secs []int
	_ = im.walk(t0, s0, func(tt, s int) bool { secs = append(secs, s); return true })
	if fmt.Sprint(secs) != "[0 10 20 8 18]" {
		t.Errorf("d71 chain %v", secs)
	}
	im = mustCreate(t, D81, Options{Name: "x"})
	mustAdd(t, im, "a", PRG, make([]byte, 254*3))
	ents, _ = im.Entries()
	if ents[0].Track != 39 || ents[0].Sector != 0 {
		t.Errorf("d81 first block at %d/%d", ents[0].Track, ents[0].Sector)
	}
}

func TestD71UsesSecondSide(t *testing.T) {
	im := mustCreate(t, D71, Options{Name: "x"})
	side0 := 0
	for tr := 1; tr <= 35; tr++ {
		if tr != 18 {
			side0 += im.SectorsOn(tr)
		}
	}
	mustAdd(t, im, "big", PRG, make([]byte, (side0+50)*254-10))
	noProblems(t, im)
	used36 := 0
	for tr := 36; tr <= 70; tr++ {
		used36 += im.SectorsOn(tr) - im.freeIn(tr)
	}
	// Track 53 is never counted as used by files, but is allocated as a whole.
	if used36-im.SectorsOn(53) < 50 {
		t.Errorf("only %d blocks on the second side", used36-im.SectorsOn(53))
	}
	if im.FreeBlocks() != 1328-side0-50 {
		t.Errorf("free %d", im.FreeBlocks())
	}
}

func TestDeleteFreesBlocks(t *testing.T) {
	for _, f := range allFormats {
		im := mustCreate(t, f, Options{Name: "x"})
		free0 := im.FreeBlocks()
		mustAdd(t, im, "a", PRG, randBytes(3000, 1))
		mustAdd(t, im, "b", SEQ, randBytes(1000, 2))
		mustAdd(t, im, "c", USR, randBytes(100, 3))
		if err := im.Delete(1); err != nil {
			t.Fatal(err)
		}
		ents, _ := im.Entries()
		if len(ents) != 2 || ents[0].ASCIIName() != "a" || ents[1].ASCIIName() != "c" {
			t.Fatalf("%v: entries %v", f, ents)
		}
		noProblems(t, im)
		if im.FreeBlocks() != free0-ents[0].Blocks-ents[1].Blocks {
			t.Errorf("%v: free %d", f, im.FreeBlocks())
		}
		// The freed slot is used again, in directory order.
		i := mustAdd(t, im, "d", PRG, []byte{1})
		if i != 1 {
			t.Errorf("%v: new entry at %d", f, i)
		}
		for i := len(ents) + 1; i > 0; i-- {
			if err := im.Delete(0); err != nil {
				t.Fatal(err)
			}
		}
		if im.FreeBlocks() != free0 {
			t.Errorf("%v: free %d after deleting all, want %d", f, im.FreeBlocks(), free0)
		}
		if err := im.Delete(0); !errors.Is(err, ErrNoEntry) {
			t.Errorf("delete missing: %v", err)
		}
	}
}

func names(im *Image) string {
	ents, _ := im.Entries()
	var s []string
	for _, e := range ents {
		s = append(s, e.ASCIIName())
	}
	return strings.Join(s, ",")
}

func TestMoveRenameSeparator(t *testing.T) {
	for _, f := range allFormats {
		im := mustCreate(t, f, Options{Name: "x"})
		for _, n := range []string{"a", "b", "c", "d"} {
			mustAdd(t, im, n, PRG, []byte(n))
		}
		if err := im.Move(3, 0); err != nil {
			t.Fatal(err)
		}
		if got := names(im); got != "d,a,b,c" {
			t.Errorf("%v: after move %s", f, got)
		}
		if err := im.Move(0, 2); err != nil {
			t.Fatal(err)
		}
		if got := names(im); got != "a,b,d,c" {
			t.Errorf("%v: after move %s", f, got)
		}
		sep, _ := ParseName("{$c0}{$c0}{$c0}{$c0}")
		i, err := im.AddSeparator(sep)
		if err != nil || i != 4 {
			t.Fatalf("separator: %d %v", i, err)
		}
		if err := im.Move(i, 1); err != nil {
			t.Fatal(err)
		}
		ents, _ := im.Entries()
		if !ents[1].IsSeparator() || ents[1].Blocks != 0 || !bytes.Equal(ents[1].Name, sep) {
			t.Errorf("%v: separator %+v", f, ents[1])
		}
		if _, err := im.ReadFile(1); err != nil {
			t.Errorf("separator read: %v", err)
		}
		// Content follows the entry through the moves.
		for i, e := range ents {
			if e.IsSeparator() {
				continue
			}
			got, err := im.ReadFile(i)
			if err != nil || string(got) != e.ASCIIName() {
				t.Errorf("%v: %s holds %q (%v)", f, e.ASCIIName(), got, err)
			}
		}
		// Rename.
		nn, _ := ParseName("New Name")
		if err := im.Rename(0, nn); err != nil {
			t.Fatal(err)
		}
		if err := im.Rename(2, nn); !errors.Is(err, ErrDuplicate) {
			t.Errorf("rename to a used name: %v", err)
		}
		if err := im.Rename(0, nil); !errors.Is(err, ErrEmptyName) {
			t.Errorf("rename to nothing: %v", err)
		}
		if err := im.Rename(0, make([]byte, 17)); !errors.Is(err, ErrNameLength) {
			t.Errorf("rename to a long name: %v", err)
		}
		if err := im.SetType(0, SEQ); err != nil {
			t.Fatal(err)
		}
		if err := im.SetLocked(0, true); err != nil {
			t.Fatal(err)
		}
		ents, _ = im.Entries()
		if ents[0].Type != SEQ || !ents[0].Locked || !ents[0].Closed {
			t.Errorf("%v: entry %+v", f, ents[0])
		}
		if err := im.Move(0, 99); !errors.Is(err, ErrNoEntry) {
			t.Errorf("move out of range: %v", err)
		}
		noProblems(t, im)
		// Disk name and ID.
		if err := im.SetName([]byte("HELLO")); err != nil || string(im.Name()) != "HELLO" {
			t.Errorf("set name: %v %q", err, im.Name())
		}
		if err := im.SetID([]byte("Q9")); err != nil || string(im.ID()) != "Q9" {
			t.Errorf("set id: %v %q", err, im.ID())
		}
	}
}

func TestDirectoryGrows(t *testing.T) {
	for _, f := range allFormats {
		im := mustCreate(t, f, Options{Name: "x"})
		max := im.MaxDirEntries()
		n := 0
		var err error
		for ; n < max+5; n++ {
			nm, _ := FileName(fmt.Sprintf("f%d", n))
			if _, err = im.AddFile(nm, PRG, nil); err != nil {
				break
			}
		}
		if n != max || !errors.Is(err, ErrDirFull) {
			t.Errorf("%v: stopped at %d with %v, want %d and a full directory", f, n, err, max)
		}
		ents, err := im.Entries()
		if err != nil || len(ents) != max {
			t.Errorf("%v: %d entries, %v", f, len(ents), err)
		}
		noProblems(t, im)
		if err := im.Delete(5); err != nil {
			t.Fatal(err)
		}
		mustAdd(t, im, "again", PRG, nil)
	}
}

func TestDiskFull(t *testing.T) {
	for _, f := range allFormats {
		im := mustCreate(t, f, Options{Name: "x"})
		cap := im.Capacity()
		mustAdd(t, im, "fill", PRG, make([]byte, (cap-1)*254))
		if im.FreeBlocks() != 1 {
			t.Fatalf("%v: free %d", f, im.FreeBlocks())
		}
		n, _ := FileName("two")
		if _, err := im.AddFile(n, PRG, make([]byte, 255)); !errors.Is(err, ErrDiskFull) {
			t.Errorf("%v: %v", f, err)
		}
		before := append([]byte(nil), im.Bytes()...)
		mustAdd(t, im, "one", PRG, []byte{1})
		if im.FreeBlocks() != 0 {
			t.Errorf("%v: free %d", f, im.FreeBlocks())
		}
		noProblems(t, im)
		if _, err := im.AddFile(n, PRG, nil); !errors.Is(err, ErrDiskFull) {
			t.Errorf("%v: full disk: %v", f, err)
		}
		_ = before
	}
}

func TestFailedAddLeavesImageAlone(t *testing.T) {
	im := mustCreate(t, D71, Options{Name: "x"})
	mustAdd(t, im, "a", PRG, randBytes(1000, 1))
	before := append([]byte(nil), im.Bytes()...)
	n, _ := FileName("big")
	if _, err := im.AddFile(n, PRG, make([]byte, 400*1024)); !errors.Is(err, ErrDiskFull) {
		t.Fatal(err)
	}
	if _, err := im.AddFile(n, REL, nil); err == nil {
		t.Error("REL accepted")
	}
	a, _ := FileName("a")
	if _, err := im.AddFile(a, PRG, nil); !errors.Is(err, ErrDuplicate) {
		t.Errorf("duplicate: %v", err)
	}
	if !bytes.Equal(before, im.Bytes()) {
		t.Error("a refused file changed the image")
	}
}

func TestUsageAndBAMView(t *testing.T) {
	for _, f := range allFormats {
		im := mustCreate(t, f, Options{Name: "x"})
		mustAdd(t, im, "a", PRG, make([]byte, 1000))
		mustAdd(t, im, "b", PRG, make([]byte, 600))
		bam := im.BAM()
		use := im.Usage()
		if len(bam) != im.Tracks() || len(use) != im.Tracks() {
			t.Fatalf("%v: %d tracks in view", f, len(bam))
		}
		counts := map[int]int{}
		free := 0
		for i, tr := range bam {
			if tr.Track != i+1 || len(tr.Used) != im.SectorsOn(tr.Track) {
				t.Fatalf("track %+v", tr)
			}
			for s, used := range tr.Used {
				o := use[i][s]
				counts[o]++
				if used != (o != OwnerNone) {
					t.Errorf("%v: %d/%d used=%v owner=%d", f, tr.Track, s, used, o)
				}
			}
			if !tr.Reserve {
				free += tr.Free
			}
		}
		if counts[1] != 4 || counts[2] != 3 || counts[OwnerOrphan] != 0 {
			t.Errorf("%v: owners %v", f, counts)
		}
		if free != im.FreeBlocks() {
			t.Errorf("%v: view free %d, image %d", f, free, im.FreeBlocks())
		}
	}
}

func TestHostNames(t *testing.T) {
	cases := []struct {
		pet  string
		typ  FileType
		want string
	}{
		{"hello", PRG, "hello.prg"},
		{"a/b:c", SEQ, "a_b_c.seq"},
		{"{$c1}x", USR, "A" + "x.usr"},
		{"con", PRG, "_con.prg"},
		{"  ", PRG, "_.prg"},
		{"{$c0}{$c0}", DEL, "__.del"},
	}
	for _, c := range cases {
		var b []byte
		if c.pet == "  " {
			b = []byte{0x20, 0x20}
		} else {
			var err error
			if b, err = ParseName(c.pet); err != nil {
				t.Fatal(err)
			}
		}
		if got := HostName(b, c.typ); got != c.want {
			t.Errorf("HostName(%q) = %q, want %q", c.pet, got, c.want)
		}
	}
	for host, want := range map[string]struct {
		name string
		typ  FileType
	}{
		"game.prg":                 {"game", PRG},
		`C:\dir\Data.SEQ`:          {"Data", SEQ},
		"/x/some long file name.x": {"some long file n", PRG},
		"a?b.bin":                  {"a_b", PRG},
		"noext":                    {"noext", PRG},
	} {
		n, typ := FromHostName(host)
		if ASCII(n) != want.name || typ != want.typ {
			t.Errorf("FromHostName(%q) = %q %v, want %q %v", host, ASCII(n), typ, want.name, want.typ)
		}
	}
}

func TestParseFormatName(t *testing.T) {
	for _, s := range []string{"hello", "Hello World", "a{$c0}b", "{$a0}x", "x{$22}y", "1234567890123456"} {
		b, err := ParseName(s)
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		if back := FormatName(b); back != strings.ToLower(back) && false {
			t.Error(back)
		}
		b2, err := ParseName(FormatName(b))
		if err != nil || !bytes.Equal(b, b2) {
			t.Errorf("%q: %v -> %q -> %v (%v)", s, b, FormatName(b), b2, err)
		}
	}
	for _, s := range []string{"", "{$zz}", "{$1", "a\"b", "12345678901234567", "é", "{$100}", "{"} {
		if _, err := ParseName(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

// ---- damaged images ----

func buildSample(t testing.TB, f Format) *Image {
	im := mustCreate(t, f, Options{Name: "sample", ID: "s1"})
	for i := 0; i < 20; i++ {
		mustAdd(t, im, fmt.Sprintf("file %d", i), PRG, randBytes(300*i+1, int64(i)))
	}
	return im
}

func TestDamagedChains(t *testing.T) {
	for _, f := range allFormats {
		im := buildSample(t, f)
		ents, _ := im.Entries()
		e := ents[3]
		corrupt := func(mut func(img *Image)) *Image {
			c, err := Open(append([]byte(nil), im.Bytes()...))
			if err != nil {
				t.Fatal(err)
			}
			mut(c)
			return c
		}
		// A loop: the second sector links to the first.
		c := corrupt(func(c *Image) {
			s := c.sector(e.Track, e.Sector)
			nt, ns := int(s[0]), int(s[1])
			n := c.sector(nt, ns)
			n[0], n[1] = byte(e.Track), byte(e.Sector)
		})
		if _, err := c.ReadFile(3); !errors.Is(err, ErrDamaged) {
			t.Errorf("%v: loop: %v", f, err)
		}
		// Out of range links.
		for _, bad := range [][2]byte{{0xFF, 1}, {1, 0xFF}, {0, 0}} {
			c = corrupt(func(c *Image) {
				s := c.sector(e.Track, e.Sector)
				s[0], s[1] = bad[0], bad[1]
			})
			if bad[0] == 0 {
				c.sector(e.Track, e.Sector)[1] = 0 // an end with a zero length
			}
			if _, err := c.ReadFile(3); !errors.Is(err, ErrDamaged) {
				t.Errorf("%v: link %v: %v", f, bad, err)
			}
		}
		// A cross-linked chain is found by Check, and reading it still ends.
		c = corrupt(func(c *Image) {
			o := ents[4]
			s := c.sector(e.Track, e.Sector)
			s[0], s[1] = byte(o.Track), byte(o.Sector)
		})
		if len(c.Check()) == 0 {
			t.Errorf("%v: cross link not found", f)
		}
		if _, err := c.ReadFile(3); err != nil {
			t.Errorf("%v: cross-linked file: %v", f, err)
		}
		// A directory loop and a directory that leaves the disk.
		dt, ds := c.dirStart()
		c = corrupt(func(c *Image) {
			s := c.sector(dt, ds)
			s[0], s[1] = byte(dt), byte(ds)
		})
		if _, err := c.Entries(); !errors.Is(err, ErrDamaged) {
			t.Errorf("%v: directory loop: %v", f, err)
		}
		if _, err := c.AddFile([]byte("x"), PRG, nil); err == nil {
			t.Errorf("%v: added to a looping directory", f)
		}
		c = corrupt(func(c *Image) {
			s := c.sector(dt, ds)
			s[0], s[1] = 99, 99
		})
		ents2, err := c.Entries()
		if !errors.Is(err, ErrDamaged) || len(ents2) == 0 {
			t.Errorf("%v: bad directory link: %d entries, %v", f, len(ents2), err)
		}
		// Deleting from a damaged chain never frees the directory.
		c = corrupt(func(c *Image) {
			s := c.sector(e.Track, e.Sector)
			s[0], s[1] = byte(dt), byte(ds)
		})
		_ = c.Delete(3)
		if c.isFree(dt, ds) {
			t.Errorf("%v: delete freed the directory", f)
		}
	}
	for _, size := range []int{0, 1, 1000, Size35 - 1, Size35 + 1, SizeD81 + 1} {
		if _, err := Open(make([]byte, size)); !errors.Is(err, ErrBadImage) {
			t.Errorf("size %d: %v", size, err)
		}
	}
}

func TestRandomDamageNeverPanics(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for _, f := range allFormats {
		base := buildSample(t, f).Bytes()
		for n := 0; n < 150; n++ {
			img := append([]byte(nil), base...)
			for k := rng.Intn(60) + 1; k > 0; k-- {
				img[rng.Intn(len(img))] = byte(rng.Intn(256))
			}
			exercise(img)
		}
	}
}

// exercise runs every operation on an image; it must neither panic nor hang.
func exercise(img []byte) {
	v, err := Load("x", img)
	if err != nil {
		return
	}
	ents, _ := v.Entries()
	for i := range ents {
		_, _ = v.Export(i)
	}
	im, ok := v.(*Image)
	if !ok {
		return
	}
	_ = im.BAM()
	_ = im.Usage()
	_ = im.Check()
	_ = im.FreeBlocks()
	for i, e := range ents {
		if e.Type == CBM && i < 4 {
			if p, err := im.Partition(i); err == nil {
				pe, _ := p.Entries()
				for j := range pe {
					_, _ = p.ReadFile(j)
				}
				_ = p.BAM()
				_ = p.Usage()
			}
		}
	}
	_, _ = im.AddFile([]byte("new"), PRG, make([]byte, 700))
	_, _ = im.AddSeparator([]byte("----"))
	_ = im.Move(0, 1)
	_ = im.Rename(0, []byte("r"))
	_ = im.Delete(0)
	_ = im.Delete(1)
	_, _ = Read(im.Bytes())
}

func FuzzImage(f *testing.F) {
	for i, fm := range allFormats {
		im := buildSample(f, fm)
		_ = im
		f.Add(byte(i), []byte{})
		f.Add(byte(i), []byte{0, 0, 1, 0x12, 1, 0, 0, 0x12})
		f.Add(byte(i), []byte{9, 9, 9, 9, 0xFF, 0xFF, 0, 0xFF})
	}
	var bases [3][]byte
	for i, fm := range allFormats {
		bases[i] = buildSample(f, fm).Bytes()
	}
	f.Fuzz(func(t *testing.T, sel byte, patches []byte) {
		base := bases[int(sel)%3]
		img := append([]byte(nil), base...)
		for i := 0; i+3 < len(patches) && i < 4*200; i += 4 {
			// 3 bytes of position (an index into the first 64K, where the
			// BAM and the directory are, or anywhere) and a value.
			pos := (int(patches[i]) | int(patches[i+1])<<8 | int(patches[i+2])<<16) % len(img)
			if patches[i+2]&0x80 != 0 {
				pos = pos % 4096 // keep half of the patches near the start
			}
			img[pos] = patches[i+3]
		}
		exercise(img)
	})
}

func FuzzOpen(f *testing.F) {
	f.Add("a.d64", []byte{})
	f.Add("a.t64", t64Sample())
	f.Add("a.tap", tapSample())
	f.Add("a.d71", make([]byte, SizeD71))
	f.Add("a.d81", make([]byte, SizeD81))
	f.Add("a.d64", make([]byte, Size35))
	f.Fuzz(func(t *testing.T, name string, data []byte) {
		exercise(data)
		if v, err := Load(name, data); err == nil {
			ents, _ := v.Entries()
			for i := range ents {
				_, _ = v.Export(i)
			}
		}
	})
}

func TestD81Partition(t *testing.T) {
	im := mustCreate(t, D81, Options{Name: "parts"})
	mustAdd(t, im, "before", PRG, []byte{1, 2, 3})
	// A partition of three tracks (70-72): its own header at 70/0, BAM at
	// 70/1 and 70/2, directory at 70/3, one file on track 71.
	h := im.sector(70, 0)
	h[0], h[1], h[2] = 70, 3, 'D'
	padName(h[4:20], []byte("SUB"))
	for k := 1; k <= 2; k++ {
		b := im.sector(70, k)
		b[2], b[3] = 'D', 0xBB
		if k == 2 {
			b[1] = 0xFF
		} else {
			b[0], b[1] = 70, 2
		}
	}
	d := im.sector(70, 3)
	d[0], d[1] = 0, 0xFF
	d[2], d[3], d[4] = 0x82, 71, 0
	padName(d[5:21], []byte("INSIDE"))
	d[30] = 1
	f := im.sector(71, 0)
	f[0], f[1] = 0, 4
	copy(f[2:], "abc")
	// The entry in the main directory.
	sl, err := im.freeSlot()
	if err != nil {
		t.Fatal(err)
	}
	im.fillSlot(sl, 0x85, []byte("PART"), 70, 0, 120)
	ents, _ := im.Entries()
	if len(ents) != 2 || ents[1].Type != CBM {
		t.Fatalf("entries %+v", ents)
	}
	p, err := im.Partition(1)
	if err != nil {
		t.Fatal(err)
	}
	if !p.ReadOnly() || string(p.Name()) != "SUB" {
		t.Errorf("partition view: %v %q", p.ReadOnly(), p.Name())
	}
	pe, err := p.Entries()
	if err != nil || len(pe) != 1 || string(pe[0].Name) != "INSIDE" {
		t.Fatalf("partition entries %+v %v", pe, err)
	}
	if got, err := p.ReadFile(0); err != nil || string(got) != "abc" {
		t.Errorf("partition file %q %v", got, err)
	}
	if got := len(p.BAM()); got != 3 {
		t.Errorf("partition BAM has %d tracks", got)
	}
	_ = p.Usage()
	if _, err := p.AddFile([]byte("x"), PRG, nil); !errors.Is(err, ErrReadOnly) {
		t.Errorf("write to a partition: %v", err)
	}
	if err := im.Delete(1); !errors.Is(err, ErrPartition) {
		t.Errorf("delete a partition: %v", err)
	}
	if _, err := im.ReadFile(1); !errors.Is(err, ErrPartition) {
		t.Errorf("read a partition: %v", err)
	}
	if _, err := im.Partition(0); err == nil {
		t.Error("a file is no partition")
	}
	// A partition inside itself does not recurse forever.
	d[2], d[3], d[4], d[30] = 0x85, 70, 0, 120
	cur := p
	for i := 0; i < 20; i++ {
		var err error
		if cur, err = cur.Partition(0); err != nil {
			if i < maxDirDepth-1 {
				t.Fatalf("level %d: %v", i, err)
			}
			return
		}
	}
	t.Error("nested partitions without a limit")
}
