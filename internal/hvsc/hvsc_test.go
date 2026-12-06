package hvsc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/sid"
)

// fakeSID builds a synthetic PSID v2 file: header with the three texts, the
// load address in front of the data, and a few bytes of data. No real tune
// is ever used in the tests.
func fakeSID(title, author, released string, songs int) []byte {
	h := make([]byte, 0x7C)
	copy(h, "PSID")
	h[5] = 2
	h[7] = 0x7C
	h[0x0E], h[0x0F] = byte(songs>>8), byte(songs)
	h[0x0A], h[0x0B] = 0x10, 0x00 // init $1000
	h[0x0C], h[0x0D] = 0x10, 0x03 // play $1003
	h[0x11] = byte(1)             // start song
	put := func(off int, s string) {
		b := latin1(s)
		copy(h[off:off+32], b)
	}
	put(0x16, title)
	put(0x36, author)
	put(0x56, released)
	body := []byte{0x00, 0x10, 0x60, 0x00, 0x00, 0x60}
	return append(h, body...)
}

// latin1 encodes a string as ISO 8859-1, replacing what does not fit.
func latin1(s string) []byte {
	var out []byte
	for _, r := range s {
		if r < 256 {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}

func writeFile(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeTree builds a small collection: DOCUMENTS and MUSICIANS with a few
// tunes, a .mus file, a non-tune and a broken .sid.
func fakeTree(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "C64Music")
	writeFile(t, root, "DOCUMENTS/STIL.txt", []byte("# header\n"))
	writeFile(t, root, "MUSICIANS/H/Hubbard_Rob/Commando.sid", fakeSID("Commando", "Rob Hubbard", "1985 Elite", 3))
	writeFile(t, root, "MUSICIANS/H/Hubbard_Rob/Monty.SID", fakeSID("Monty on the Run", "Rob Hubbard", "1985 Gremlin", 1))
	writeFile(t, root, "MUSICIANS/L/Lukasz_Zielinski/Zolta.sid", fakeSID("Zólta lódz", "Lukasz Zielinski", "2020 Test", 2))
	writeFile(t, root, "MUSICIANS/M/Muller_Hans/Etude.sid", fakeSID("Étude", "Hans Müller", "1990", 1))
	writeFile(t, root, "GAMES/A-F/Demo.mus", []byte{1, 2, 3})
	writeFile(t, root, "GAMES/A-F/readme.txt", []byte("not a tune"))
	writeFile(t, root, "GAMES/A-F/Broken.sid", []byte("junk"))
	return root
}

func TestFold(t *testing.T) {
	cases := map[string]string{
		"Łukasz Zieliński": "lukasz zielinski",
		"Müller":           "muller",
		"ÉTUDE à la crème": "etude a la creme",
		"Straße":           "strasse",
		"Ærø Øl":           "aero ol",
		"Žluťoučký":        "zlutouck" + "y",
		"HUBBARD_Rob":      "hubbard_rob",
		"日本":               "日本",
		"a\xffb":           "a\xffb",
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
	// Every table entry in the two ranges maps letters to ASCII or nothing.
	for r := rune(0xC0); r <= 0x17F; r++ {
		if m, ok := foldMap(r); ok {
			for _, c := range []byte(m) {
				if c < 'a' || c > 'z' {
					t.Errorf("U+%04X maps to %q", r, m)
				}
			}
		}
	}
	for _, r := range "ŁłŃńŚśŹźŻżĄąĘęĆćÓóĐđŠšŽžČčŘřĚě" {
		if m, ok := foldMap(r); !ok || m == "" {
			t.Errorf("%c has no mapping", r)
		}
	}
}

func TestFoldIsLinear(t *testing.T) {
	long := strings.Repeat("Łukasz Müller ", 200000)
	start := time.Now()
	_ = Fold(long)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Fold of %d bytes took %v", len(long), d)
	}
}

func TestParseLength(t *testing.T) {
	ok := map[string]time.Duration{
		"3:25":        3*time.Minute + 25*time.Second,
		"0:09.480":    9*time.Second + 480*time.Millisecond,
		"12:05.5":     12*time.Minute + 5*time.Second + 500*time.Millisecond,
		"1:2":         time.Minute + 2*time.Second,
		"4:01(G)":     4*time.Minute + time.Second,
		"10:00.25(B)": 10*time.Minute + 250*time.Millisecond,
	}
	for in, want := range ok {
		if got, good := ParseLength(in); !good || got != want {
			t.Errorf("ParseLength(%q) = %v %v, want %v", in, got, good, want)
		}
	}
	for _, in := range []string{"", ":", "3", "3:", "3:60", "a:10", "3:25x", "3:25.", "3:25.1234", "-1:00", "9999999:00", "99999:00"} {
		if _, good := ParseLength(in); good {
			t.Errorf("ParseLength(%q) accepted", in)
		}
	}
}

const md5Sample = "[Database]\r\n" +
	"; /DEMOS/0-9/Test.sid\r\n" +
	"0123456789abcdef0123456789ABCDEF=3:25 1:09.250 0:10(G)\r\n" +
	"; /DEMOS/0-9/Other.sid\n" +
	"ffffffffffffffffffffffffffffffff=0:30\n" +
	"not a line\n" +
	"0123456789abcdef0123456789abcdeg=1:00\n" + // not hex
	"00000000000000000000000000000000=\n" + // no lengths
	"11111111111111111111111111111111=2:00 bad 3:00\n"

func TestParseSonglengths(t *testing.T) {
	l, err := ParseSonglengths(strings.NewReader(md5Sample))
	if err != nil {
		t.Fatal(err)
	}
	if l.Len() != 3 {
		t.Fatalf("entries %d", l.Len())
	}
	h := [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef}
	d, ok := l.Lookup(h)
	if !ok || len(d) != 3 || d[0] != 205*time.Second || d[1] != 69250*time.Millisecond || d[2] != 10*time.Second {
		t.Fatalf("lookup %v %v", d, ok)
	}
	// Parsing stops at the first bad length of a line, keeping the good ones.
	var h2 [16]byte
	for i := range h2 {
		h2[i] = 0x11
	}
	if d, ok := l.Lookup(h2); !ok || len(d) != 1 || d[0] != 2*time.Minute {
		t.Fatalf("partial line %v %v", d, ok)
	}
	if _, ok := l.Lookup([16]byte{}); ok {
		t.Error("an entry without lengths")
	}
	var nilL *Lengths
	if _, ok := nilL.Lookup(h); ok || nilL.Len() != 0 {
		t.Error("nil database")
	}
}

func TestSonglengthsHostileInput(t *testing.T) {
	// One enormous line, many lines with the entry limit, NUL bytes.
	big := strings.Repeat("x", 10<<20) + "\n" + md5Sample
	l, err := ParseSonglengths(strings.NewReader(big))
	if err != nil || l.Len() != 3 {
		t.Fatalf("long line: %v, %d entries", err, l.Len())
	}
	var sb strings.Builder
	sb.WriteString("0123456789abcdef0123456789abcdef=" + strings.Repeat("1:00 ", 5000) + "\n")
	l, _ = ParseSonglengths(strings.NewReader(sb.String()))
	for _, d := range l.byHash {
		if len(d) != maxSongsPerEntry {
			t.Errorf("songs per entry %d", len(d))
		}
	}
	if _, err := ParseSonglengths(strings.NewReader("\x00\x00\x00\n=\n==\n")); err != nil {
		t.Error(err)
	}
}

func TestLookupTuneByBothHashes(t *testing.T) {
	file := fakeSID("Hash", "Me", "2024", 2)
	tune, err := sid.Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	whole, classic := Hashes(file, tune)
	if whole == classic {
		t.Fatal("the two hashes are equal")
	}
	hex := func(h [16]byte) string {
		const digits = "0123456789abcdef"
		b := make([]byte, 32)
		for i, c := range h {
			b[2*i], b[2*i+1] = digits[c>>4], digits[c&15]
		}
		return string(b)
	}
	for name, h := range map[string][16]byte{"whole": whole, "classic": classic} {
		l, _ := ParseSonglengths(strings.NewReader(hex(h) + "=1:00 2:00.500\n"))
		d, ok := l.LookupTune(file, tune)
		if !ok || len(d) != 2 || d[1] != 2*time.Minute+500*time.Millisecond {
			t.Errorf("%s: %v %v", name, d, ok)
		}
	}
	// The classic hash follows the speed bits and an NTSC-only clock.
	tune.SpeedBits = 1
	_, c2 := Hashes(file, tune)
	if c2 == classic {
		t.Error("speed does not change the classic hash")
	}
	tune.Clock = sid.ClockOnlyNTSC
	_, c3 := Hashes(file, tune)
	if c3 == c2 {
		t.Error("NTSC does not change the classic hash")
	}
}

const stilSample = "#\n# STIL header\n#\n\n" +
	"/DEMOS/0-9/\r\n" +
	"COMMENT: Directory comment\r\n" +
	"\r\n" +
	"/GAMES/A-F/Demo.sid\n" +
	"COMMENT: Whole file comment that goes\n" +
	"         over two lines.\n" +
	"(#2)\n" +
	"    TITLE: ignored: four spaces\n" +
	"COMMENT: Subtune two.\n" +
	"  AUTHOR: Somebody\n" +
	" ARTIST: Someone Else\n" +
	"TITLE: Original Title\n" +
	"\n" +
	"(#3)\n" +
	"NAME: Third\n" +
	"(#x)\n" +
	"(#999)\n" +
	"COMMENT: lost\n" +
	"/games/a-f/demo.sid\n" +
	"COMMENT: Added to the first.\n"

func TestParseSTIL(t *testing.T) {
	s, err := ParseSTIL(strings.NewReader(stilSample))
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() != 2 {
		t.Fatalf("entries %d", s.Len())
	}
	if d := s.Lookup("/DEMOS/0-9/"); d == nil || len(d.For(1)) != 1 || d.For(1)[0].Text != "Directory comment" {
		t.Fatalf("directory entry %+v", d)
	}
	e := s.Lookup("GAMES\\A-F\\DEMO.SID")
	if e == nil {
		t.Fatal("no entry (case and slashes must not matter)")
	}
	whole := e.For(1)
	if len(whole) != 2 || whole[0].Text != "Whole file comment that goes over two lines." || whole[1].Text != "Added to the first." {
		t.Fatalf("whole file items %+v", whole)
	}
	two := e.For(2)
	var fields []string
	for _, it := range two {
		fields = append(fields, it.Field+"="+it.Text)
	}
	got := strings.Join(fields, "|")
	want := "COMMENT=Whole file comment that goes over two lines.|" +
		"COMMENT=Subtune two.|AUTHOR=Somebody|ARTIST=Someone Else|TITLE=Original Title|COMMENT=Added to the first."
	if got != want {
		t.Fatalf("subtune 2:\n got %s\nwant %s", got, want)
	}
	if three := e.For(3); len(three) != 3 || three[1].Field != FieldName {
		t.Fatalf("subtune 3 %+v", three)
	}
	var nilE *STILEntry
	if nilE.For(1) != nil || (*STIL)(nil).Lookup("x") != nil {
		t.Error("nil handling")
	}
}

func TestSTILHostileInput(t *testing.T) {
	// A very long line is cut, a huge number of entries stops at the cap,
	// binary garbage and a missing newline do not fail.
	long := "/A/B.sid\nCOMMENT: " + strings.Repeat("y", 1<<20) + "\n"
	s, err := ParseSTIL(strings.NewReader(long))
	if err != nil {
		t.Fatal(err)
	}
	if items := s.Lookup("/A/B.sid").For(1); len(items) != 1 || len(items[0].Text) > maxLineLen {
		t.Fatalf("long line kept: %d items", len(items))
	}
	var sb strings.Builder
	sb.WriteString("/A/B.sid\n")
	for i := 0; i < 1000; i++ {
		sb.WriteString("COMMENT: c\n")
		sb.WriteString("(#2)\n")
	}
	s, _ = ParseSTIL(strings.NewReader(sb.String()))
	if n := len(s.Lookup("/A/B.sid").Sections); n > maxSTILSections {
		t.Errorf("sections %d", n)
	}
	if _, err := ParseSTIL(bytes.NewReader([]byte("\x00\xff\xfe/\n(#\n(#)\nCOMMENT:"))); err != nil {
		t.Error(err)
	}
}

func TestBuildAndSearch(t *testing.T) {
	root := fakeTree(t)
	var last int
	ix, err := Build(context.Background(), root, Options{}, func(n int) { last = n })
	if err != nil {
		t.Fatal(err)
	}
	if ix.Len() != 5 || last != 5 {
		t.Fatalf("tunes %d (progress %d)", ix.Len(), last)
	}
	if ix.Skipped != 1 {
		t.Errorf("skipped %d, want the one broken file", ix.Skipped)
	}
	// Order: files of a folder first, then subfolders, in name order.
	var paths []string
	for i := 0; i < ix.Len(); i++ {
		paths = append(paths, ix.PathAt(i))
	}
	want := []string{
		"GAMES/A-F/Demo.mus",
		"MUSICIANS/H/Hubbard_Rob/Commando.sid", "MUSICIANS/H/Hubbard_Rob/Monty.SID",
		"MUSICIANS/L/Lukasz_Zielinski/Zolta.sid", "MUSICIANS/M/Muller_Hans/Etude.sid",
	}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Fatalf("paths %v", paths)
	}
	e := ix.At(1)
	if e.Title != "Commando" || e.Author != "Rob Hubbard" || e.Released != "1985 Elite" || e.Songs != 3 {
		t.Errorf("entry %+v", e)
	}
	if ix.At(0).Title != "Demo" || ix.At(0).Songs != 1 {
		t.Errorf("mus entry %+v", ix.At(0))
	}
	search := func(q string) []string {
		idx, _ := ix.Search(q, 0)
		var out []string
		for _, i := range idx {
			out = append(out, filepath.Base(ix.PathAt(i)))
		}
		return out
	}
	cases := map[string]string{
		"hubbard":          "Commando.sid,Monty.SID",
		"HUBBARD monty":    "Monty.SID",
		"rob   hubbard":    "Commando.sid,Monty.SID",
		"lukasz":           "Zolta.sid",
		"ŁUKASZ zielinski": "Zolta.sid",
		"zolta lodz":       "Zolta.sid",
		"muller":           "Etude.sid",
		"etude":            "Etude.sid",
		"Étude":            "Etude.sid",
		"1985":             "Commando.sid,Monty.SID",
		"musicians/m":      "Etude.sid",
		"nothing":          "",
	}
	for q, want := range cases {
		if got := strings.Join(search(q), ","); got != want {
			t.Errorf("search %q = %q, want %q", q, got, want)
		}
	}
	if all, more := ix.Search("", 0); len(all) != 5 || more {
		t.Errorf("empty query: %d %v", len(all), more)
	}
	if some, more := ix.Search("", 2); len(some) != 2 || !more {
		t.Errorf("max: %d %v", len(some), more)
	}
	// Too many words and a very long word are cut, not an error.
	ix.Search(strings.Repeat("a ", 100), 0)
	ix.Search(strings.Repeat("a", 100000), 0)
	if p, err := ix.FilePath(1); err != nil || !strings.HasSuffix(filepath.ToSlash(p), "Hubbard_Rob/Commando.sid") {
		t.Errorf("FilePath %q %v", p, err)
	}
	var nilIx *Index
	if nilIx.Len() != 0 {
		t.Error("nil index")
	}
	if r, _ := nilIx.Search("x", 0); r != nil {
		t.Error("nil search")
	}
}

func TestBuildCaps(t *testing.T) {
	root := fakeTree(t)
	ix, err := Build(context.Background(), root, Options{MaxFiles: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ix.Len() != 2 || !ix.Truncated {
		t.Errorf("files %d truncated %v", ix.Len(), ix.Truncated)
	}
	ix, err = Build(context.Background(), root, Options{MaxDepth: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ix.Len() != 0 {
		t.Errorf("depth 1 found %d tunes", ix.Len())
	}
	if _, err := Build(context.Background(), filepath.Join(root, "nope"), Options{}, nil); err == nil {
		t.Error("missing root")
	}
	if _, err := Build(context.Background(), filepath.Join(root, "DOCUMENTS", "STIL.txt"), Options{}, nil); err == nil {
		t.Error("file as root")
	}
}

func TestBuildCancel(t *testing.T) {
	root := fakeTree(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Build(ctx, root, Options{}, nil); err != context.Canceled {
		t.Fatalf("err %v", err)
	}
	// Cancelled from the progress callback, while walking.
	for i := 0; i < 1200; i++ {
		writeFile(t, root, "BULK/f"+strings.Repeat("0", 4)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676))+".sid", fakeSID("t", "a", "r", 1))
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	_, err := Build(ctx, root, Options{}, func(n int) {
		if n >= 500 {
			cancel()
		}
	})
	if err != context.Canceled {
		t.Fatalf("cancel while walking: %v", err)
	}
}

func TestBuildSkipsSymlinks(t *testing.T) {
	root := fakeTree(t)
	outside := t.TempDir()
	writeFile(t, outside, "Secret.sid", fakeSID("Secret", "Outside", "x", 1))
	if err := os.Symlink(outside, filepath.Join(root, "LINK")); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "Secret.sid"), filepath.Join(root, "MUSICIANS", "Link.sid")); err != nil {
		t.Skip(err)
	}
	ix, err := Build(context.Background(), root, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ix.Len() != 5 {
		t.Fatalf("a symbolic link was followed: %d tunes", ix.Len())
	}
}

func TestJoinRootRefusesEscapes(t *testing.T) {
	root := filepath.Join(os.TempDir(), "hv")
	for _, bad := range []string{"", "/etc/passwd", "../x.sid", "a/../../x.sid", "a//b.sid", "a\\b.sid", "C:/x.sid", "C:x.sid", "./a.sid", "a/./b.sid", "a\x00b"} {
		if _, err := JoinRoot(root, bad); err == nil {
			t.Errorf("JoinRoot accepted %q", bad)
		}
	}
	p, err := JoinRoot(root, "GAMES/A-F/x.sid")
	if err != nil || !strings.HasPrefix(p, root) {
		t.Errorf("%q %v", p, err)
	}
}

func TestResolveRoot(t *testing.T) {
	parent := t.TempDir()
	if err := os.MkdirAll(filepath.Join(parent, "C64Music", "DOCUMENTS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r, err := ResolveRoot(parent); err != nil || filepath.Base(r) != "C64Music" {
		t.Errorf("parent of C64Music: %q %v", r, err)
	}
	if r, err := ResolveRoot(filepath.Join(parent, "C64Music")); err != nil || filepath.Base(r) != "C64Music" {
		t.Errorf("C64Music: %q %v", r, err)
	}
	plain := t.TempDir()
	if r, err := ResolveRoot(plain); err != nil || r != plain && filepath.Base(r) != filepath.Base(plain) {
		t.Errorf("plain: %q %v", r, err)
	}
	if _, err := ResolveRoot(""); err == nil {
		t.Error("empty")
	}
	if _, err := ResolveRoot(filepath.Join(parent, "none")); err == nil {
		t.Error("missing")
	}
}

func TestCacheRoundTripAndInvalidation(t *testing.T) {
	root := fakeTree(t)
	cache := t.TempDir()
	o := Options{CacheDir: cache}
	ix, cached, err := Load(context.Background(), root, o, nil)
	if err != nil || cached || ix.Len() != 5 {
		t.Fatalf("first load: %v cached=%v n=%d", err, cached, ix.Len())
	}
	file := CacheFile(cache, root)
	if _, err := os.Stat(file); err != nil {
		t.Fatal("cache not written")
	}
	ix2, cached, err := Load(context.Background(), root, o, nil)
	if err != nil || !cached || ix2.Len() != 5 {
		t.Fatalf("second load: %v cached=%v", err, cached)
	}
	if ix2.At(3) != ix.At(3) || ix2.Skipped != ix.Skipped {
		t.Errorf("cached entry differs: %+v vs %+v", ix2.At(3), ix.At(3))
	}
	// A new tune changes its folder's time: the cache is not valid.
	future := time.Now().Add(time.Hour)
	writeFile(t, root, "MUSICIANS/H/Hubbard_Rob/New.sid", fakeSID("New", "Rob Hubbard", "2024", 1))
	if err := os.Chtimes(filepath.Join(root, "MUSICIANS", "H", "Hubbard_Rob"), future, future); err != nil {
		t.Fatal(err)
	}
	ix3, cached, err := Load(context.Background(), root, o, nil)
	if err != nil || cached || ix3.Len() != 6 {
		t.Fatalf("after change: %v cached=%v n=%d", err, cached, ix3.Len())
	}
	// And the rebuilt index is the cache now.
	if _, cached, _ = Load(context.Background(), root, o, nil); !cached {
		t.Error("the rebuilt index was not cached")
	}
	// Another root has another file.
	if CacheFile(cache, root) == CacheFile(cache, root+"x") {
		t.Error("cache name does not depend on the root")
	}
}

func TestCacheCorruptionIsIgnored(t *testing.T) {
	root := fakeTree(t)
	cache := t.TempDir()
	o := Options{CacheDir: cache}
	if _, _, err := Load(context.Background(), root, o, nil); err != nil {
		t.Fatal(err)
	}
	file := CacheFile(cache, root)
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	// Every prefix, and a flipped byte at a spread of places, must be
	// rejected or accepted without a panic; a truncated file is never valid.
	for n := 0; n < len(good); n += 7 {
		if err := os.WriteFile(file, good[:n], 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readCache(file, root, o); err == nil {
			t.Fatalf("a cache cut at %d bytes was accepted", n)
		}
	}
	for i := 0; i < len(good); i += 5 {
		bad := append([]byte(nil), good...)
		bad[i] ^= 0xFF
		if err := os.WriteFile(file, bad, 0o600); err != nil {
			t.Fatal(err)
		}
		_, _ = readCache(file, root, o) // must not panic
	}
	// Huge counts are refused without allocating.
	bad := append([]byte(nil), good...)
	for i := len(cacheMagic) + 4 + len(root) + 1 + 4; i < len(cacheMagic)+4+len(root)+1+8; i++ {
		bad[i] = 0xFF
	}
	_ = os.WriteFile(file, bad, 0o600)
	if _, err := readCache(file, root, o); err == nil {
		t.Error("a cache with a huge directory count was accepted")
	}
	// Load falls back to a build and rewrites the file.
	if err := os.WriteFile(file, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	ix, cached, err := Load(context.Background(), root, o, nil)
	if err != nil || cached || ix.Len() != 5 {
		t.Fatalf("fallback: %v cached=%v n=%d", err, cached, ix.Len())
	}
}

func FuzzParseSTIL(f *testing.F) {
	f.Add([]byte(stilSample))
	f.Add([]byte("/A.sid\n(#1)\nCOMMENT: x\n   y\n(#2)\n"))
	f.Add([]byte("(#\n/\n\x00"))
	f.Fuzz(func(t *testing.T, b []byte) {
		s, err := ParseSTIL(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if e := s.Lookup("/A.sid"); e != nil {
			for n := 0; n < 4; n++ {
				e.For(n)
			}
		}
	})
}

func FuzzParseSonglengths(f *testing.F) {
	f.Add([]byte(md5Sample))
	f.Add([]byte("0123456789abcdef0123456789abcdef=1:00.5 2:00(G)\n"))
	f.Add([]byte("=\n[\n;\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		l, err := ParseSonglengths(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		for h, d := range l.byHash {
			if len(d) == 0 || len(d) > maxSongsPerEntry {
				t.Fatalf("entry %x has %d songs", h, len(d))
			}
		}
	})
}

func FuzzParseLength(f *testing.F) {
	for _, s := range []string{"3:25", "0:09.480", "4:01(G)", "", "99:99"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if d, ok := ParseLength(s); ok && (d < 0 || d > maxSongLength) {
			t.Fatalf("%q -> %v", s, d)
		}
	})
}

func FuzzFoldAndSearch(f *testing.F) {
	f.Add("Łukasz Müller", "luk")
	f.Add("\xff\xfe", "a b c")
	f.Fuzz(func(t *testing.T, text, query string) {
		a := Fold(text)
		if string(AppendFoldBytes(nil, []byte(text))) != a {
			t.Fatal("string and byte folds differ")
		}
		if Fold(a) != a {
			// Folding twice may change only text that is not valid UTF-8
			// or has uppercase that came from a mapping; both are fine, but it
			// must not grow.
			if len(Fold(a)) > len(a) {
				t.Fatalf("fold grows: %q", a)
			}
		}
		ix := &Index{}
		ix.off = []uint32{0}
		ix.arena = append(ix.arena, text...)
		ix.arena = append(ix.arena, 0, 0, 0, 0)
		ix.off = append(ix.off, uint32(len(ix.arena)))
		ix.songs = []uint16{1}
		ix.Search(query, 10)
	})
}
