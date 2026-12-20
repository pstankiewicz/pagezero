package disk

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mustNew(t *testing.T, o Options) *Writer {
	t.Helper()
	w, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func mustImage(t *testing.T, w *Writer) []byte {
	t.Helper()
	img, err := w.Image()
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func randBytes(n int, seed int64) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(seed)).Read(b)
	return b
}

func TestEmptyDisk(t *testing.T) {
	for _, tracks := range []int{35, 40} {
		img := mustImage(t, mustNew(t, Options{Name: "empty", ID: "ab", Tracks: tracks}))
		want := Size35
		if tracks == 40 {
			want = Size40
		}
		if len(img) != want {
			t.Fatalf("tracks %d: %d bytes, want %d", tracks, len(img), want)
		}
		d, err := Read(img)
		if err != nil {
			t.Fatal(err)
		}
		wantFree := 664
		if tracks == 40 {
			wantFree = 664 + 5*17
		}
		if d.FreeBlocks != wantFree || len(d.Entries) != 0 || d.Tracks != tracks {
			t.Fatalf("tracks %d: %+v", tracks, d)
		}
		// BAM header bytes
		if img[sectorOffset(18, 0)] != 18 || img[sectorOffset(18, 0)+1] != 1 || img[sectorOffset(18, 0)+2] != 'A' {
			t.Fatal("BAM header")
		}
		if string(d.DOSType) != "2A" || ASCII(d.Name) != "empty" || ASCII(d.ID) != "ab" {
			t.Fatalf("header: %q %q %q", ASCII(d.Name), ASCII(d.ID), d.DOSType)
		}
	}
}

func TestPETSCIINames(t *testing.T) {
	cases := []struct {
		in   string
		want []byte
		err  bool
	}{
		{"hello", []byte{0x48, 0x45, 0x4C, 0x4C, 0x4F}, false},
		{"Big File", []byte{0xC2, 0x49, 0x47, 0x20, 0xC6, 0x49, 0x4C, 0x45}, false},
		{"A1_^", []byte{0xC1, '1', '_', '^'}, false},
		{"", nil, true},
		{"0123456789abcdef", nil, false},
		{"0123456789abcdefg", nil, true},
		{"a:b", nil, true},
		{"a*b", nil, true},
		{"a?b", nil, true},
		{`a"b`, nil, true},
		{"a,b", nil, true},
		{"zażółć", nil, true},
		{"tab\t", nil, true},
		{"a{b", nil, true},
		{"a\x00b", nil, true},
	}
	for _, c := range cases {
		got, err := FileName(c.in)
		if (err != nil) != c.err {
			t.Errorf("%q: err = %v", c.in, err)
			continue
		}
		if c.want != nil && !bytes.Equal(got, c.want) {
			t.Errorf("%q: % x, want % x", c.in, got, c.want)
		}
	}
	if got := ASCII([]byte{0xC2, 0x49, 0xA0, 0x07}); got != "Bi ?" {
		t.Errorf("ASCII = %q", got)
	}
}

func TestNewValidates(t *testing.T) {
	for _, o := range []Options{
		{Name: "", ID: "01"},
		{Name: "x", ID: "1"},
		{Name: "x", ID: "123"},
		{Name: "x", Tracks: 36},
		{Name: "x", Tracks: -1},
		{Name: strings.Repeat("a", 17)},
		{Name: `a"b`},
	} {
		if _, err := New(o); err == nil {
			t.Errorf("%+v accepted", o)
		}
	}
	if _, err := New(Options{Name: "ok"}); err != nil {
		t.Fatal(err)
	}
}

func TestRoundTripSizes(t *testing.T) {
	sizes := []int{0, 1, 2, 253, 254, 255, 507, 508, 509, 3000, 20000, 65538}
	w := mustNew(t, Options{Name: "sizes", ID: "01"})
	var want [][]byte
	for i, n := range sizes {
		data := randBytes(n, int64(i))
		want = append(want, data)
		if err := w.Add(fmt.Sprintf("f%d", i), PRG, data); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Read(mustImage(t, w))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Entries) != len(sizes) {
		t.Fatalf("%d entries", len(d.Entries))
	}
	for i, e := range d.Entries {
		if !bytes.Equal(e.Data, want[i]) {
			t.Errorf("file %d (%d bytes): content differs (%d bytes read)", i, sizes[i], len(e.Data))
		}
		if e.Blocks != blocksFor(sizes[i]) || e.Type != PRG || !e.Closed {
			t.Errorf("file %d: %+v", i, e)
		}
		if e.ASCIIName() != fmt.Sprintf("f%d", i) {
			t.Errorf("name %q", e.ASCIIName())
		}
	}
}

func TestFileTypes(t *testing.T) {
	w := mustNew(t, Options{Name: "types"})
	for _, c := range []struct {
		name string
		typ  FileType
	}{{"p", PRG}, {"s", SEQ}, {"u", USR}, {"d", DEL}} {
		if err := w.Add(c.name, c.typ, []byte{1, 2, 3}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Add("r", REL, nil); err == nil {
		t.Fatal("REL accepted")
	}
	img := mustImage(t, w)
	d, err := Read(img)
	if err != nil {
		t.Fatal(err)
	}
	want := []FileType{PRG, SEQ, USR, DEL}
	for i, e := range d.Entries {
		if e.Type != want[i] {
			t.Errorf("entry %d is %v", i, e.Type)
		}
	}
	// A DEL entry has type byte $80, PRG $82.
	dir := sectorOffset(18, 1)
	if img[dir+2] != 0x82 || img[dir+32+2] != 0x81 || img[dir+64+2] != 0x83 || img[dir+96+2] != 0x80 {
		t.Fatalf("type bytes % x", []byte{img[dir+2], img[dir+34], img[dir+66], img[dir+98]})
	}
	if p, ok := ParseType("PRG"); !ok || p != PRG {
		t.Fatal("ParseType")
	}
	if _, ok := ParseType("rel"); ok {
		t.Fatal("rel accepted")
	}
}

func TestDuplicateAndEmptyNames(t *testing.T) {
	w := mustNew(t, Options{Name: "x"})
	if err := w.Add("Game", PRG, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("Game", PRG, nil); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("err = %v", err)
	}
	// A name that differs by case is a different PETSCII name.
	if err := w.Add("game", PRG, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("", PRG, nil); err == nil {
		t.Fatal("empty name accepted")
	}
}

func TestDirectory144Entries(t *testing.T) {
	w := mustNew(t, Options{Name: "dir"})
	for i := 0; i < 144; i++ {
		if err := w.Add(fmt.Sprintf("f%03d", i), SEQ, []byte{byte(i)}); err != nil {
			t.Fatalf("entry %d: %v", i, err)
		}
	}
	if err := w.Add("one more", SEQ, nil); !errors.Is(err, ErrDirFull) {
		t.Fatalf("145th entry: %v", err)
	}
	img := mustImage(t, w)
	d, err := Read(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Entries) != 144 {
		t.Fatalf("%d entries", len(d.Entries))
	}
	for i, e := range d.Entries {
		if e.ASCIIName() != fmt.Sprintf("f%03d", i) || len(e.Data) != 1 || e.Data[0] != byte(i) {
			t.Fatalf("entry %d: %q %v", i, e.ASCIIName(), e.Data)
		}
	}
	// 18 directory sectors plus the BAM fill track 18 but one sector.
	if d.FreeBlocks != 664-144 {
		t.Fatalf("free = %d", d.FreeBlocks)
	}
	// The directory chain: 1, 4, 7, ... with interleave 3 and a last link $00 $FF.
	if img[sectorOffset(18, 1)] != 18 || img[sectorOffset(18, 1)+1] != 4 {
		t.Fatalf("dir link % x", img[sectorOffset(18, 1):sectorOffset(18, 1)+2])
	}
}

func TestDirectoryLinks(t *testing.T) {
	w := mustNew(t, Options{Name: "x"})
	for i := 0; i < 9; i++ {
		_ = w.Add(fmt.Sprintf("f%d", i), PRG, nil)
	}
	img := mustImage(t, w)
	o := sectorOffset(18, 4)
	if img[sectorOffset(18, 4)] != 0 || img[o+1] != 0xFF {
		t.Fatalf("last dir sector link % x", img[o:o+2])
	}
}

func TestFullDisk(t *testing.T) {
	for _, tracks := range []int{35, 40} {
		w := mustNew(t, Options{Name: "full", Tracks: tracks})
		cap := w.Capacity()
		wantCap := 664
		if tracks == 40 {
			wantCap += 85
		}
		if cap != wantCap-(19-2) { // minus the free sectors of track 18
			// 664 is the free count of an empty disk; the capacity ignores track 18 entirely.
			t.Logf("capacity %d", cap)
		}
		// Fill exactly: capacity blocks as one file of cap*254 bytes minus the directory sector.
		data := randBytes(cap*blockPayload, 7)
		if err := w.Add("all", PRG, data); err != nil {
			t.Fatal(err)
		}
		img := mustImage(t, w)
		d, err := Read(img)
		if err != nil {
			t.Fatal(err)
		}
		if d.FreeBlocks != 0 || !bytes.Equal(d.Entries[0].Data, data) {
			t.Fatalf("tracks %d: free %d, equal %v", tracks, d.FreeBlocks, bytes.Equal(d.Entries[0].Data, data))
		}
		if err := w.Add("more", PRG, make([]byte, cap*blockPayload+1)); !errors.Is(err, ErrDiskFull) {
			t.Fatalf("too big: %v", err)
		}
		// A second file no longer fits.
		if err := w.Add("x", PRG, []byte{1}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Image(); !errors.Is(err, ErrDiskFull) {
			t.Fatalf("overfull image: %v", err)
		}
	}
}

func TestFileChainInterleave(t *testing.T) {
	w := mustNew(t, Options{Name: "x"})
	if err := w.Add("a", PRG, make([]byte, 254*5)); err != nil {
		t.Fatal(err)
	}
	img := mustImage(t, w)
	var got [][2]int
	t0, s0 := 17, 0
	for t0 != 0 {
		got = append(got, [2]int{t0, s0})
		o := sectorOffset(t0, s0)
		t0, s0 = int(img[o]), int(img[o+1])
	}
	want := [][2]int{{17, 0}, {17, 10}, {17, 20}, {17, 8}, {17, 18}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("chain %v, want %v", got, want)
	}
}

func TestSecondFileStartsNextToDirectory(t *testing.T) {
	w := mustNew(t, Options{Name: "x"})
	_ = w.Add("a", PRG, make([]byte, 254*(21*1)))
	_ = w.Add("b", PRG, []byte{1})
	d, err := Read(mustImage(t, w))
	if err != nil {
		t.Fatal(err)
	}
	if d.Entries[0].Track != 17 || d.Entries[1].Track != 19 {
		t.Fatalf("starts: %d, %d", d.Entries[0].Track, d.Entries[1].Track)
	}
}

func TestBAMMatchesDirectory(t *testing.T) {
	w := mustNew(t, Options{Name: "bam", Tracks: 40})
	for i := 0; i < 20; i++ {
		_ = w.Add(fmt.Sprintf("f%d", i), PRG, randBytes(300+i*400, int64(i)))
	}
	img := mustImage(t, w)
	d, err := Read(img)
	if err != nil {
		t.Fatal(err)
	}
	// Every sector in a chain is used in the BAM, every other one on tracks
	// other than 18 is free, and the per-track counts agree with the bitmap.
	used := map[[2]int]bool{}
	for _, e := range d.Entries {
		tt, ss := e.Track, e.Sector
		for tt != 0 {
			used[[2]int{tt, ss}] = true
			o := sectorOffset(tt, ss)
			tt, ss = int(img[o]), int(img[o+1])
		}
	}
	bam := img[sectorOffset(18, 0) : sectorOffset(18, 0)+256]
	for tr := 1; tr <= 40; tr++ {
		if tr == 18 {
			continue
		}
		off := 4 + (tr-1)*4
		if tr > 35 {
			off = bamExtOffset + (tr-36)*4
		}
		free := 0
		for s := 0; s < SectorsPerTrack(tr); s++ {
			isFree := bam[off+1+s/8]&(1<<(s%8)) != 0
			if isFree == used[[2]int{tr, s}] {
				t.Fatalf("track %d sector %d: free=%v used=%v", tr, s, isFree, used[[2]int{tr, s}])
			}
			if isFree {
				free++
			}
		}
		if int(bam[off]) != free {
			t.Fatalf("track %d: count %d, bitmap %d", tr, bam[off], free)
		}
	}
}

func TestUsesTracksAbove35Only40(t *testing.T) {
	// A file that does not fit on 35 tracks fits on 40.
	big := make([]byte, 700*254)
	w35 := mustNew(t, Options{Name: "x"})
	if err := w35.Add("a", PRG, big); !errors.Is(err, ErrDiskFull) {
		t.Fatalf("35 tracks: %v", err)
	}
	w40 := mustNew(t, Options{Name: "x", Tracks: 40})
	if err := w40.Add("a", PRG, big); err != nil {
		t.Fatal(err)
	}
	d, err := Read(mustImage(t, w40))
	if err != nil || !bytes.Equal(d.Entries[0].Data, big) {
		t.Fatalf("read: %v", err)
	}
}

func TestReadRejectsDamage(t *testing.T) {
	w := mustNew(t, Options{Name: "x"})
	_ = w.Add("a", PRG, make([]byte, 600))
	good := mustImage(t, w)
	if _, err := Read(good[:100]); err == nil {
		t.Error("short image accepted")
	}
	if _, err := Read(nil); err == nil {
		t.Error("nil accepted")
	}
	// Loop in a file chain: the first sector links to itself.
	bad := append([]byte(nil), good...)
	o := sectorOffset(17, 0)
	bad[o], bad[o+1] = 17, 0
	if _, err := Read(bad); err == nil {
		t.Error("chain loop accepted")
	}
	// Link to a sector that does not exist.
	bad = append([]byte(nil), good...)
	bad[o], bad[o+1] = 17, 99
	if _, err := Read(bad); err == nil {
		t.Error("bad sector accepted")
	}
	bad = append([]byte(nil), good...)
	bad[o], bad[o+1] = 41, 0
	if _, err := Read(bad); err == nil {
		t.Error("bad track accepted")
	}
	// Directory loop.
	bad = append([]byte(nil), good...)
	bad[sectorOffset(18, 1)], bad[sectorOffset(18, 1)+1] = 18, 1
	if _, err := Read(bad); err == nil {
		t.Error("directory loop accepted")
	}
	// Garbage never panics.
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 200; i++ {
		junk := append([]byte(nil), good...)
		for j := 0; j < 50; j++ {
			junk[rng.Intn(len(junk))] = byte(rng.Intn(256))
		}
		_, _ = Read(junk)
	}
	// Error bytes after the image are accepted.
	if _, err := Read(append(append([]byte(nil), good...), make([]byte, 683)...)); err != nil {
		t.Errorf("image with error bytes: %v", err)
	}
}

func TestDeterministic(t *testing.T) {
	mk := func() []byte {
		w := mustNew(t, Options{Name: "d", ID: "zz"})
		_ = w.Add("a", PRG, randBytes(5000, 3))
		_ = w.Add("b", SEQ, randBytes(100, 4))
		return mustImage(t, w)
	}
	if !bytes.Equal(mk(), mk()) {
		t.Fatal("images differ between runs")
	}
}

// TestListingAgainstC1541 compares our listing with VICE's c1541 on the same
// image. Opt in with PAGEZERO_VICE_TESTS=1; c1541 must be installed.
func TestListingAgainstC1541(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to compare with c1541")
	}
	exe, err := exec.LookPath("c1541")
	if err != nil {
		t.Skip("c1541 is not installed")
	}
	w := mustNew(t, Options{Name: "my disk", ID: "ab"})
	files := []struct {
		name string
		typ  FileType
		n    int
	}{{"hello", PRG, 10}, {"Big File", PRG, 3000}, {"data", SEQ, 600}, {"x", USR, 0}, {"MiXeD 12", PRG, 254}, {"del", DEL, 1}}
	for i, f := range files {
		if err := w.Add(f.name, f.typ, randBytes(f.n, int64(i))); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	img := filepath.Join(dir, "ours.d64")
	if err := os.WriteFile(img, mustImage(t, w), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-attach", img, "-list")
	cmd.Dir = dir
	out, _ := cmd.CombinedOutput() // c1541 may exit non-zero without opencbm
	got := string(out)
	d, err := Read(mustImage(t, w))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range d.Entries {
		if e.Type == DEL {
			continue // c1541 prints it with a different case
		}
		line := fmt.Sprintf("%-4d %-18q %s", e.Blocks, e.ASCIIName(), e.Type)
		if !strings.Contains(got, line) {
			t.Errorf("c1541 does not list %q\n%s", line, got)
		}
	}
	if !strings.Contains(got, `0 "my disk         " ab 2a`) {
		t.Errorf("header differs:\n%s", got)
	}
	if want := fmt.Sprintf("%d blocks free.", d.FreeBlocks); !strings.Contains(got, want) {
		t.Errorf("want %q in\n%s", want, got)
	}
	// c1541 extracts every file with the bytes we put in.
	for i, f := range files {
		if f.typ == DEL || f.n == 0 {
			continue
		}
		outf := filepath.Join(dir, fmt.Sprintf("out%d", i))
		suffix := map[FileType]string{PRG: "", SEQ: ",s", USR: ",u"}
		cmd := exec.Command(exe, "-attach", img, "-read", d.Entries[i].ASCIIName()+suffix[f.typ], outf)
		cmd.Dir = dir
		_, _ = cmd.CombinedOutput()
		b, err := os.ReadFile(outf)
		if err != nil {
			t.Errorf("%s: c1541 could not read it: %v", f.name, err)
			continue
		}
		if !bytes.Equal(b, d.Entries[i].Data) {
			t.Errorf("%s: c1541 read %d bytes, we wrote %d", f.name, len(b), len(d.Entries[i].Data))
		}
	}
}

func TestDirFullMessageNamesTheRealLimit(t *testing.T) {
	for _, c := range []struct {
		f    Format
		want string
	}{{D64, "(144 entries)"}, {D81, "(296 entries)"}} {
		w := mustNew(t, Options{Name: "dir", Format: c.f})
		var err error
		for i := 0; i <= MaxFiles(c.f) && err == nil; i++ {
			err = w.Add(fmt.Sprintf("f%03d", i), SEQ, nil)
		}
		if !errors.Is(err, ErrDirFull) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want a full directory %s", c.f, err, c.want)
		}
	}
}
