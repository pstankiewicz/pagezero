package sid

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func panString(p []Pan) string {
	parts := make([]string, len(p))
	for i, x := range p {
		parts[i] = map[Pan]string{PanLeft: "L", PanCentre: "C", PanRight: "R"}[x]
	}
	return strings.Join(parts, "-")
}

// Every placement of the tables of the document, for 1 to 15 SIDs, all
// layouts and modes.
func TestPanLayoutsMatchTheDocument(t *testing.T) {
	if len(v5PanTables) != 4*4*15 {
		t.Fatalf("%d table entries", len(v5PanTables))
	}
	for k, want := range v5PanTables {
		if got := panString(PanLayout(k[2], k[0], k[1])); got != want {
			t.Errorf("layout %d mode %d, %d SIDs: %s, want %s", k[0], k[1], k[2], got, want)
		}
	}
	if PanLayout(0, 0, 0) != nil || len(PanLayout(40, 0, 0)) != MaxSIDs {
		t.Error("counts outside 1..15")
	}
}

func v5File(count, cfg, start int, flags uint16) sidFile {
	f := okFile()
	f.version = 5
	f.second = byte(cfg<<4 | count)
	f.third = byte(start)
	f.flags = flags
	return f
}

func hexAddrs(a []uint16) string {
	parts := make([]string, len(a))
	for i, x := range a {
		parts[i] = fmt.Sprintf("%04X", x)
	}
	return strings.Join(parts, " ")
}

func TestV5AddressConfigurations(t *testing.T) {
	cases := []struct {
		cfg, start, count int
		want              string
	}{
		{0, 0, 5, "D420 D440 D460 D480"},
		{1, 0, 5, "D440 D480 D4C0 D500"},
		{2, 0, 5, "D480 D500 D580 D600"},
		{3, 0, 6, "D500 D600 D700 DE00 DF00"},
		{4, 0, 5, "D420 D480 D4A0 D500"},
		{5, 0, 5, "D420 D500 D520 D600"},
		{6, 0, 4, "D500 DE00 DF00"},
		{3, 0xE0, 3, "DE00 DF00"},
		{0, 0x60, 4, "D600 D620 D640"},
		// A start byte of an alternating configuration: the first step first.
		{4, 0x60, 4, "D600 D620 D680"},
		// An invalid start byte means the standard one.
		{0, 0x41, 3, "D420 D440"},
		{0, 0x81, 3, "D420 D440"},
		// A step past $D7E0 goes on at $DE00 plus the rest of the step (D7C0+80=D840).
		{2, 0x7C, 3, "D7C0 DE40"},
	}
	for _, c := range cases {
		got, ok := v5Addresses(c.count, c.cfg, byte(c.start))
		if !ok || hexAddrs(got) != c.want {
			t.Errorf("config %d start %02X, %d SIDs: %s %v, want %s", c.cfg, c.start, c.count, hexAddrs(got), ok, c.want)
		}
	}
	// The most SIDs of each configuration (the table of the document).
	for cfg, max := range []int{15, 15, 12, 6, 15, 12, 4} {
		if _, ok := v5Addresses(max, cfg, 0); !ok {
			t.Errorf("config %d: %d SIDs refused", cfg, max)
		}
		if max < 15 {
			if _, ok := v5Addresses(max+1, cfg, 0); ok {
				t.Errorf("config %d: %d SIDs accepted", cfg, max+1)
			}
		}
	}
}

func TestParseV5MultiSID(t *testing.T) {
	// 5 SIDs, config 1, models 8580 for all, panning L/C/R reversed.
	flags := uint16(2<<4 | 1<<6 | 1<<8)
	tune, err := Parse(v5File(5, 1, 0, flags).bytes())
	if err != nil {
		t.Fatal(err)
	}
	if tune.Version != 5 || tune.SIDCount() != 5 || hexAddrs(tune.ExtraSIDs) != "D440 D480 D4C0 D500" {
		t.Errorf("%d SIDs at %s", tune.SIDCount(), hexAddrs(tune.ExtraSIDs))
	}
	if tune.Models[0] != Model8580Only || tune.Models[1] != ModelUnknown || tune.PanLayout != 1 || tune.PanMode != 1 {
		t.Errorf("models %v layout %d mode %d: bits 6-9 are the panning in version 5", tune.Models, tune.PanLayout, tune.PanMode)
	}
	if got := panString(tune.Pans()); got != "R-C-L-R-C" {
		t.Errorf("panning %s", got)
	}
	// A version 4 file reads bits 6-9 as models and the standard panning.
	f := okFile()
	f.version, f.second, f.third, f.flags = 4, 0x42, 0x44, 1<<6|2<<8
	tune, err = Parse(f.bytes())
	if err != nil || tune.Models[1] != Model6581Only || tune.Models[2] != Model8580Only || panString(tune.Pans()) != "L-R-L" {
		t.Errorf("version 4: %+v %v", tune, err)
	}
	// One SID: the multi-SID fields must be 0; others are ignored with a warning.
	tune, err = Parse(v5File(0, 0, 0, 0).bytes())
	if err != nil || tune.SIDCount() != 1 || len(tune.Warnings) != 0 {
		t.Errorf("single SID: %+v %v", tune, err)
	}
	tune, err = Parse(v5File(1, 2, 0x60, 0).bytes())
	if err != nil || tune.SIDCount() != 1 || len(tune.Warnings) == 0 {
		t.Errorf("a count of 1 with fields: %+v %v", tune, err)
	}
	// 15 SIDs.
	tune, err = Parse(v5File(15, 0, 0, 0).bytes())
	if err != nil || tune.SIDCount() != 15 {
		t.Fatalf("15 SIDs: %v", err)
	}
}

func TestParseV5Rejects(t *testing.T) {
	cases := map[string][]byte{
		"more SIDs than the configuration has addresses": v5File(5, 6, 0, 0).bytes(),
		"reserved address configuration":                 v5File(2, 7, 0, 0).bytes(),
		"a SID in the FM OPL range":                      v5File(6, 3, 0, 1<<11).bytes(),
		"embedded lengths missing":                       v5File(0, 0, 0, 1<<10).bytes()[:headerSizeV2+4],
	}
	for name, b := range cases {
		if _, err := Parse(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// FM OPL is fine when no SID is in $DF00-$DFFF.
	tune, err := Parse(v5File(3, 3, 0, 1<<11).bytes())
	if err != nil || !tune.FMOPL {
		t.Errorf("FM OPL with SIDs elsewhere: %v", err)
	}
	// Reserved flag bits only warn.
	tune, err = Parse(v5File(0, 0, 0, 1<<14).bytes())
	if err != nil || len(tune.Warnings) == 0 {
		t.Errorf("reserved bits: %+v %v", tune, err)
	}
}

func TestV5Strings(t *testing.T) {
	area := func(parts ...string) []byte {
		b := make([]byte, 96)
		copy(b, strings.Join(parts, ""))
		return b
	}
	cases := []struct {
		name         string
		area         []byte
		n, a, r      string
		viaFixedArea bool
	}{
		{"variable", area("Name\x00Author\x00Released\x00"), "Name", "Author", "Released", false},
		{"padding between", area("Name\x00\x00\x00Author\x00\x00Released"), "Name", "Author", "Released", false},
		{"released fills the area", func() []byte {
			b := area("N\x00A\x00")
			for i := 4; i < 96; i++ {
				b[i] = 'x'
			}
			return b
		}(), "N", "A", strings.Repeat("x", 92), false},
		{"long name", area(strings.Repeat("n", 40) + "\x00Author\x00Released\x00"), strings.Repeat("n", 40), "Author", "Released", false},
		{"Windows-1252", area("Caf\xE9 \x80\x00Au\x93th\x94\x00R\x00"), "Café €", "Au“th”", "R", false},
	}
	for _, c := range cases {
		n, a, r := v5Strings(c.area)
		if n != c.n || a != c.a || r != c.r {
			t.Errorf("%s: %q %q %q, want %q %q %q", c.name, n, a, r, c.n, c.a, c.r)
		}
	}
	// The fallback of the document: three 32-byte fields, the first without a NUL.
	fixed := make([]byte, 96)
	copy(fixed, "TitleThatIsExactly32OfCharacters")
	copy(fixed[32:], "Author")
	copy(fixed[64:], "Released")
	n, a, r := v5Strings(fixed)
	if n != "TitleThatIsExactly32OfCharacters" || a != "Author" || r != "Released" {
		t.Errorf("fallback: %q %q %q", n, a, r)
	}
	// Through the parser.
	f := v5File(0, 0, 0, 0)
	f.rawHeader = func(h []byte) {
		for i := 0x16; i < 0x76; i++ {
			h[i] = 0
		}
		copy(h[0x16:], "A long title that does not fit in 32 bytes at all\x00Someone\x00\x00In 2026")
	}
	tune, err := Parse(f.bytes())
	if err != nil || tune.Title != "A long title that does not fit in 32 bytes at all" || tune.Author != "Someone" || tune.Released != "In 2026" {
		t.Errorf("parsed %q %q %q %v", tune.Title, tune.Author, tune.Released, err)
	}
}

func TestV5EmbeddedSongLengths(t *testing.T) {
	f := v5File(0, 0, 0, 1<<10)
	f.songs = 2
	f.data = []byte{0x60, 0x60, 0x60, 0x60}
	table := []byte{0x02, 0x44, 0x05, 0x54, 0x00, 0x59, 0x00, 0x01}
	b := append(f.bytes(), table...)
	tune, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(tune.Data) != 4 {
		t.Errorf("the payload has %d bytes: the table was not cut off", len(tune.Data))
	}
	want := []time.Duration{2*time.Minute + 44*time.Second + 554*time.Millisecond, 59*time.Second + time.Millisecond}
	if len(tune.SongLengths) != 2 || tune.SongLengths[0] != want[0] || tune.SongLengths[1] != want[1] {
		t.Errorf("lengths %v, want %v", tune.SongLengths, want)
	}
	// Invalid BCD: the table is still cut off, and ignored with a warning.
	bad := append(f.bytes(), 0x0A, 0x44, 0x05, 0x54, 0x00, 0x59, 0x00, 0x01)
	tune, err = Parse(bad)
	if err != nil || len(tune.Data) != 4 || tune.SongLengths != nil || len(tune.Warnings) == 0 {
		t.Errorf("invalid table: %+v %v", tune, err)
	}
	// Seconds past 59 and a milliseconds word with the top digit set.
	for _, e := range [][]byte{{0x00, 0x60, 0x00, 0x00}, {0x00, 0x10, 0x10, 0x00}} {
		tune, err = Parse(append(f.bytes(), append(append([]byte(nil), e...), table[4:]...)...))
		if err != nil || tune.SongLengths != nil {
			t.Errorf("entry %v accepted", e)
		}
	}
}

// All the chips of a v5 tune run, each at its address, with the panning of the
// header.
func TestEngineRunsAllFifteenSIDs(t *testing.T) {
	f := v5File(15, 0, 0, 0)
	// init: write the chip number + 1 to register 0 of every chip.
	var code []byte
	addrs := append([]uint16{0xD400}, func() []uint16 { a, _ := v5Addresses(15, 0, 0); return a }()...)
	for i, a := range addrs {
		code = cat(code, lda(byte(i+1)), sta(a))
	}
	f.load, f.init, f.play, f.data = 0x1000, 0x1000, 0, cat(code, rts())
	factory, chips := fakeFactory()
	e := scopeEngine(t, f, Config{NewChip: factory, Channels: 2})
	e.Start(1)
	runFrames(t, e, 2)
	if len(*chips) != 15 {
		t.Fatalf("%d chips", len(*chips))
	}
	for i, c := range *chips {
		w := c.writesTo(0)
		if len(w) != 1 || w[0].Val != byte(i+1) {
			t.Errorf("chip %d got %+v", i, w)
		}
	}
	// The last chip can be muted and scoped.
	e.SetVoiceMute(14, 1, true)
	if !e.VoiceMuted(14, 1) || !(*chips)[14].mute[1] {
		t.Error("mute of chip 14")
	}
	if err := e.SetScope(ScopeAll); err != nil || e.ScopeMask() != ScopeAll {
		t.Errorf("scope mask %x: %v", e.ScopeMask(), err)
	}
	runFrames(t, e, 1)
	if len(e.Scope().SIDs) != 15 || len(e.Scope().SIDs[14][0]) < 900 {
		t.Error("scope of chip 14")
	}
	// Default panning of the header: the standard layout alternates.
	for i := 0; i < 15; i++ {
		want := []Pan{PanLeft, PanRight}[i%2]
		if e.PanOf(i) != want {
			t.Errorf("chip %d is %v, want %v", i, e.PanOf(i), want)
		}
	}
	if e.SetPan(14, PanCentre) != nil || e.PanOf(14) != PanCentre {
		t.Error("SetPan of chip 14")
	}
}

func TestEngineUsesTheHeaderPanning(t *testing.T) {
	// Three SIDs, L/C/R layout, direct: L-C-R. The chips make 1000, 2000, 4000.
	f := v5File(3, 0, 0, 1<<6)
	f.load, f.init, f.data = 0x1000, 0x1000, cat(rts())
	e := scopeEngine(t, f, Config{Channels: 2, NewChip: levelFactory(1000, 2000, 4000)})
	e.Start(1)
	out, err := e.RunFrame()
	if err != nil {
		t.Fatal(err)
	}
	c := int16(2000 * 23170 >> 15)
	if !isLR(out, 1000+c, 4000+c) {
		t.Errorf("%v, want %d %d", out[:4], 1000+c, 4000+c)
	}
	// Fully centered (layout 3): the same as mono, at full level.
	f = v5File(3, 0, 0, 3<<6)
	f.load, f.init, f.data = 0x1000, 0x1000, cat(rts())
	e = scopeEngine(t, f, Config{Channels: 2, NewChip: levelFactory(1000, 2000, 4000)})
	e.Start(1)
	out, _ = e.RunFrame()
	if !isLR(out, 7000, 7000) {
		t.Errorf("fully centered: %v", out[:4])
	}
}
