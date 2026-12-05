package music

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"pagezero/internal/machine"
	"pagezero/internal/memmap"
)

// sidSpec describes a synthetic tune.
type sidSpec struct {
	magic      string
	version    int
	load       uint16 // 0: the load address is in front of the data
	init, play uint16
	songs      int
	speed      uint32
	flags      uint16
	data       []byte
	title      string
	author     string
	startPage  byte
	pageLen    byte
}

func (s sidSpec) bytes() []byte {
	if s.magic == "" {
		s.magic = "PSID"
	}
	if s.version == 0 {
		s.version = 2
	}
	if s.songs == 0 {
		s.songs = 1
	}
	hdr := 0x7C
	b := make([]byte, hdr)
	copy(b, s.magic)
	put16 := func(o int, v uint16) { b[o], b[o+1] = byte(v>>8), byte(v) }
	put16(4, uint16(s.version))
	put16(6, uint16(hdr))
	put16(8, s.load)
	put16(10, s.init)
	put16(12, s.play)
	put16(14, uint16(s.songs))
	put16(16, 1)
	b[0x12], b[0x13], b[0x14], b[0x15] = byte(s.speed>>24), byte(s.speed>>16), byte(s.speed>>8), byte(s.speed)
	copy(b[0x16:0x36], s.title)
	copy(b[0x36:0x56], s.author)
	copy(b[0x56:0x76], "2026 test")
	put16(0x76, s.flags)
	b[0x78], b[0x79] = s.startPage, s.pageLen
	if s.load == 0 {
		// the data starts with the load address, little endian
		return append(b, s.data...)
	}
	return append(b, s.data...)
}

// tuneCode is a tune that does real work: init clears $D404 and stores the
// song number, play bumps a counter and writes the frequency.
//
//	init: sta $0340 ; rts
//	play: inc $0341 ; lda $0341 ; sta $d401 ; rts
func tuneCode(load uint16) (data []byte, init, play uint16) {
	code := []byte{
		0x8D, 0x40, 0x03, 0x60, // init at +0
		0xEE, 0x41, 0x03, 0xAD, 0x41, 0x03, 0x8D, 0x01, 0xD4, 0x60, // play at +4
	}
	// pad so the tune is more than a page
	code = append(code, bytes.Repeat([]byte{0xEA}, 300)...)
	return code, load, load + 4
}

func goodTune() sidSpec {
	data, i, p := tuneCode(0x1000)
	return sidSpec{load: 0x1000, init: i, play: p, songs: 3, data: data, title: "Test Tune", author: "Someone"}
}

func TestAnalyze(t *testing.T) {
	spec := goodTune()
	in, err := Analyze("music/test.sid", spec.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if in.Load != 0x1000 || in.End != 0x1000+uint32(len(spec.data)) || in.Init != 0x1000 || in.Play != 0x1004 {
		t.Errorf("%+v", in)
	}
	if in.Skip != 0x7C || in.Size != len(spec.data) || in.Songs != 3 || in.Name != "test.sid" {
		t.Errorf("%+v", in)
	}
	if in.Pages() != 2 {
		t.Errorf("pages %d", in.Pages())
	}
	seg := in.Segment()
	if seg.Kind != memmap.KindMusic || !seg.Tune || seg.Init != 0x1000 || seg.Play != 0x1004 {
		t.Errorf("segment %+v", seg)
	}
}

func TestAnalyzeEmbeddedLoadAddress(t *testing.T) {
	spec := goodTune()
	spec.load = 0
	spec.data = append([]byte{0x00, 0x20}, spec.data...) // $2000, little endian
	spec.init, spec.play = 0x2000, 0x2004
	b := spec.bytes()
	in, err := Analyze(`music\x.sid`, b)
	if err != nil {
		t.Fatal(err)
	}
	if in.Load != 0x2000 || in.Skip != 0x7C+2 || in.Size != len(spec.data)-2 || in.Name != "x.sid" {
		t.Errorf("%+v", in)
	}
	if !bytes.Equal(b[in.Skip:in.Skip+in.Size], spec.data[2:]) {
		t.Error("skip and size do not select the program")
	}
}

func TestAnalyzeRejects(t *testing.T) {
	if _, err := Analyze("a.sid", nil); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty: %v", err)
	}
	if _, err := Analyze("a.sid", []byte("MThd not a sid file at all")); !errors.Is(err, ErrNotSID) {
		t.Errorf("garbage: %v", err)
	}
	if _, err := Analyze("a.sid", bytes.Repeat([]byte{1}, MaxFile+1)); !errors.Is(err, ErrTooBig) {
		t.Errorf("big: %v", err)
	}
	bad := goodTune().bytes()
	bad[6], bad[7] = 0xFF, 0xFF
	if _, err := Analyze("a.sid", bad); !errors.Is(err, ErrBadSID) {
		t.Errorf("bad offset: %v", err)
	}
	mus := goodTune()
	mus.flags = 1
	if _, err := Analyze("a.sid", mus.bytes()); !errors.Is(err, ErrMUS) {
		t.Errorf("mus: %v", err)
	}
	bas := goodTune()
	bas.magic, bas.flags, bas.load, bas.play, bas.init = "RSID", 2, 0x0801, 0, 0x0810
	if _, err := Analyze("a.sid", bas.bytes()); !errors.Is(err, ErrBASIC) {
		t.Errorf("basic: %v", err)
	}
}

func TestAnalyzeSpeedAndChips(t *testing.T) {
	spec := goodTune()
	spec.speed = 1 // song 1 is timed by CIA
	in, err := Analyze("a.sid", spec.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !in.CIA {
		t.Error("CIA speed not seen")
	}
	if len(in.SIDs) != 1 || in.SIDs[0] != 0xD400 {
		t.Errorf("sids %v", in.SIDs)
	}
}

func TestRelPath(t *testing.T) {
	cases := []struct{ from, file, want string }{
		{"main.asm", "music/a.sid", "music/a.sid"},
		{"src/main.asm", "music/a.sid", "../music/a.sid"},
		{"src/deep/x.asm", "src/music/a.sid", "../music/a.sid"},
		{"src/main.asm", "src/a.sid", "a.sid"},
		{`src\main.asm`, `music\a.sid`, "../music/a.sid"},
	}
	for _, c := range cases {
		if got := RelPath(c.from, c.file); got != c.want {
			t.Errorf("RelPath(%q, %q) = %q, want %q", c.from, c.file, got, c.want)
		}
	}
}

func TestSafeRel(t *testing.T) {
	for _, p := range []string{"a.sid", "music/a b.sid", "../m/ä.sid"} {
		if !SafeRel(p) {
			t.Errorf("%q should be safe", p)
		}
	}
	for _, p := range []string{"", `a"b.sid`, "a\nb.sid", `a\b.sid`, "a'b.sid", strings.Repeat("x", 600)} {
		if SafeRel(p) {
			t.Errorf("%q should not be safe", p)
		}
	}
}

func TestDialectFor(t *testing.T) {
	for in, want := range map[string]Dialect{
		"": ACME, "auto": ACME, "zpasm": ACME, "zpasm-acme": ACME, "acme": ACME,
		"zpasm-64tass": Tass64, "64tass": Tass64, "kickass": KickAss, "ca65": CA65,
	} {
		if got, ok := DialectFor(in); !ok || got != want {
			t.Errorf("DialectFor(%q) = %q, %v", in, got, ok)
		}
	}
	if _, ok := DialectFor("dasm"); ok {
		t.Error("dasm cannot skip a header and is not covered")
	}
}

func TestConflicts(t *testing.T) {
	in, _ := Analyze("a.sid", goodTune().bytes()) // $1000 to $1136
	p := machine.Default()
	others := []memmap.Segment{
		{Name: "program", Kind: memmap.KindCode, Start: 0x0801, End: 0x1010},
		{Name: "sprites", Kind: memmap.KindGraphics, Start: 0x2000, End: 0x2040},
		{Name: "a.sid", Kind: memmap.KindMusic, Start: in.Load, End: in.End}, // itself
	}
	got := in.Conflicts(others, p)
	if len(got) != 1 || got[0].With != "program" || got[0].Start != 0x1000 || got[0].End != 0x1010 {
		t.Fatalf("%+v", got)
	}
	// Low memory: the stack and the zero page are reserved.
	low := *in
	low.Load, low.End = 0x00F0, 0x0210
	got = low.Conflicts(nil, p)
	ids := map[string]bool{}
	for _, c := range got {
		if !c.Reserved {
			t.Errorf("%+v", c)
		}
		ids[c.With] = true
	}
	if !ids["zeropage"] || !ids["stack"] || !ids["system"] {
		t.Errorf("%v", ids)
	}
}

func TestUnderROM(t *testing.T) {
	in, _ := Analyze("a.sid", goodTune().bytes())
	p := machine.Default()
	if r := in.UnderROM(p); len(r) != 0 {
		t.Errorf("%v", r)
	}
	hi := *in
	hi.Load, hi.End = 0xA000, 0xA200
	if r := hi.UnderROM(p); len(r) != 1 || r[0] != "basic" {
		t.Errorf("%v", r)
	}
	io := *in
	io.Load, io.End = 0xD000, 0xD100
	if r := io.UnderROM(p); len(r) != 1 || r[0] != "io" {
		t.Errorf("%v", r)
	}
}

func TestFreePage(t *testing.T) {
	in, _ := Analyze("a.sid", goodTune().bytes()) // two pages
	p := machine.Default()
	others := []memmap.Segment{{Name: "program", Kind: memmap.KindCode, Start: 0x0801, End: 0x1200}}
	page, ok := in.FreePage(others, p)
	if !ok || page != 0x12 {
		t.Fatalf("page $%02X ok=%v", page, ok)
	}
	// Everything busy: no page.
	all := []memmap.Segment{{Name: "all", Start: 0x0400, End: 0x10000}}
	if _, ok := in.FreePage(all, p); ok {
		t.Error("found a page in full memory")
	}
	// The tune's own entry does not block its own relocation.
	own := []memmap.Segment{in.Segment()}
	if page, ok := in.FreePage(own, p); !ok || page != 0x08 {
		t.Errorf("own: $%02X %v", page, ok)
	}
}
