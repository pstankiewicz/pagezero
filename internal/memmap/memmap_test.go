package memmap

import (
	"strings"
	"testing"

	"pagezero/internal/debuginfo"
	"pagezero/internal/machine"
)

func TestBanking(t *testing.T) {
	p := machine.C64
	tests := []struct {
		port byte
		want map[string]bool
	}{
		{0x37, map[string]bool{"basic": true, "io": true, "char": false, "kernal": true}},
		{0x36, map[string]bool{"basic": false, "io": true, "char": false, "kernal": true}},
		{0x35, map[string]bool{"basic": false, "io": true, "char": false, "kernal": false}},
		{0x34, map[string]bool{"basic": false, "io": false, "char": false, "kernal": false}},
		{0x33, map[string]bool{"basic": true, "io": false, "char": true, "kernal": true}},
		{0x32, map[string]bool{"basic": false, "io": false, "char": true, "kernal": true}},
		{0x31, map[string]bool{"basic": false, "io": false, "char": true, "kernal": false}},
		{0x30, map[string]bool{"basic": false, "io": false, "char": false, "kernal": false}},
	}
	for _, tt := range tests {
		for _, r := range Banking(p, tt.port) {
			if r.Visible != tt.want[r.ID] {
				t.Errorf("port %02X: %s visible = %v, want %v", tt.port, r.ID, r.Visible, tt.want[r.ID])
			}
		}
	}
}

func TestVICBank(t *testing.T) {
	p := machine.C64
	for reg, want := range map[byte]int{3: 0, 2: 1, 1: 2, 0: 3, 0xFF: 0, 0x14: 3} {
		if got := BankFromReg(p, reg); got != want {
			t.Errorf("BankFromReg(%d) = %d, want %d", reg, got, want)
		}
	}
	v := VICView(p, 2)
	if v.Start != 0x8000 || v.End != 0xC000 || !v.CharROM || v.CharStart != 0x9000 || v.CharEnd != 0xA000 {
		t.Errorf("bank 2 = %+v", v)
	}
	if v := VICView(p, 1); v.CharROM || v.Start != 0x4000 {
		t.Errorf("bank 1 = %+v", v)
	}
	if got := ScreenAt(p, 1, 0x28); got != 0x4000+2*0x400 {
		t.Errorf("ScreenAt = %04X", got)
	}
	if got := CharsetAt(p, 0, 0x14); got != 0x1000 {
		t.Errorf("CharsetAt = %04X", got)
	}
}

func TestCollisions(t *testing.T) {
	tests := []struct {
		name string
		segs [][2]uint32
		want [][3]uint32 // A, B, start (the end is checked in the first)
		hit  []bool
	}{
		{"none", [][2]uint32{{0x800, 0x900}, {0x900, 0xA00}}, nil, []bool{false, false}},
		{"overlap", [][2]uint32{{0x800, 0x900}, {0x880, 0xA00}}, [][3]uint32{{0, 1, 0x880}}, []bool{true, true}},
		{"inside", [][2]uint32{{0x800, 0x1000}, {0x900, 0x910}, {0x2000, 0x2100}}, [][3]uint32{{0, 1, 0x900}}, []bool{true, true, false}},
		{"three", [][2]uint32{{0x800, 0x1000}, {0x900, 0x910}, {0x908, 0x920}}, [][3]uint32{{0, 1, 0x900}, {0, 2, 0x908}, {1, 2, 0x908}}, []bool{true, true, true}},
		{"touching top", [][2]uint32{{0xFF00, 0x10000}, {0xFFFF, 0x10000}}, [][3]uint32{{0, 1, 0xFFFF}}, []bool{true, true}},
		{"empty ignored", [][2]uint32{{0x800, 0x800}, {0x700, 0x900}}, nil, []bool{false, false}},
	}
	for _, tt := range tests {
		var segs []Segment
		for _, r := range tt.segs {
			segs = append(segs, Segment{Name: "s", Start: r[0], End: r[1]})
		}
		m := finish(machine.C64, segs, 0x37, 0)
		if len(m.Collisions) != len(tt.want) {
			t.Errorf("%s: %d collisions %+v, want %d", tt.name, len(m.Collisions), m.Collisions, len(tt.want))
			continue
		}
		for i, w := range tt.want {
			c := m.Collisions[i]
			if uint32(c.A) != w[0] || uint32(c.B) != w[1] || c.Start != w[2] {
				t.Errorf("%s: collision %d = %+v, want %v", tt.name, i, c, w)
			}
		}
		for i, h := range tt.hit {
			if m.Segments[i].Collides != h {
				t.Errorf("%s: segment %d Collides = %v", tt.name, i, m.Segments[i].Collides)
			}
		}
	}
}

func TestCollisionsAreCapped(t *testing.T) {
	var segs []Segment
	for i := 0; i < 600; i++ {
		segs = append(segs, Segment{Start: 0x1000, End: 0x2000})
	}
	m := finish(machine.C64, segs, 0x37, 0)
	if len(m.Collisions) != MaxCollisions || !m.Truncated {
		t.Errorf("collisions = %d, truncated = %v", len(m.Collisions), m.Truncated)
	}
}

func TestUnderROMAndVIC(t *testing.T) {
	mk := func() []Segment {
		return []Segment{
			{Name: "code", Kind: KindCode, Start: 0xA000, End: 0xA100},
			{Name: "tune", Kind: KindMusic, Start: 0xD000, End: 0xD400},
			{Name: "screen", Kind: KindScreen, Start: 0x4400, End: 0x47E8},
			{Name: "font", Kind: KindCharset, Start: 0x0800, End: 0x1000},
		}
	}
	m := finish(machine.C64, mk(), 0x37, 0)
	by := map[string]Segment{}
	for _, s := range m.Segments {
		by[s.Name] = s
	}
	if got := by["code"].UnderROM; len(got) != 1 || got[0] != "basic" {
		t.Errorf("code under %v", got)
	}
	if got := by["tune"].UnderROM; len(got) != 1 || got[0] != "io" {
		t.Errorf("tune under %v", got)
	}
	if !by["screen"].OutsideVIC || by["font"].OutsideVIC || by["tune"].OutsideVIC {
		t.Errorf("OutsideVIC: screen=%v font=%v tune=%v", by["screen"].OutsideVIC, by["font"].OutsideVIC, by["tune"].OutsideVIC)
	}
	m = finish(machine.C64, mk(), 0x34, 1)
	for _, s := range m.Segments {
		if len(s.UnderROM) != 0 {
			t.Errorf("%s under %v with all RAM", s.Name, s.UnderROM)
		}
		if s.Name == "screen" && s.OutsideVIC {
			t.Error("screen is inside bank 1")
		}
	}
}

func infoOf(t *testing.T, lines []debuginfo.Line, syms []debuginfo.Symbol) *debuginfo.Info {
	t.Helper()
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	for _, l := range lines {
		if !b.AddLine(l) {
			t.Fatalf("line %+v dropped", l)
		}
	}
	for _, s := range syms {
		b.AddSymbol(s)
	}
	return b.Info()
}

const acmeSrc = `* = $c000
start
        lda #0
        sta $d020
        rts
sprite0
        !byte $00,$7e,$00
        !byte $01,$ff,$80
        !fill 0
        rts
`

func TestBuildFromLinesCarvesData(t *testing.T) {
	// Lines: 3-5 code $c000-$c007, 7-8 data $c007-$c00d, 10 code $c00d.
	in := infoOf(t, []debuginfo.Line{
		{File: "main.asm", Line: 3, Start: 0xC000, End: 0xC002},
		{File: "main.asm", Line: 4, Start: 0xC002, End: 0xC005},
		{File: "main.asm", Line: 5, Start: 0xC005, End: 0xC006},
		{File: "main.asm", Line: 7, Start: 0xC006, End: 0xC009},
		{File: "main.asm", Line: 8, Start: 0xC009, End: 0xC00C},
		{File: "main.asm", Line: 10, Start: 0xC00C, End: 0xC00D},
	}, []debuginfo.Symbol{{Name: "start", Addr: 0xC000}, {Name: "sprite0", Addr: 0xC006}})
	m := Build(Input{Machine: machine.C64, Info: in, Sources: []SourceFile{{Path: "main.asm", Text: acmeSrc}}})
	if len(m.Segments) != 3 {
		t.Fatalf("segments = %+v", m.Segments)
	}
	want := []struct {
		name  string
		kind  Kind
		s, e  uint32
		line  int
		eline int
	}{
		{"start", KindCode, 0xC000, 0xC006, 3, 5},
		{"sprite0", KindGraphics, 0xC006, 0xC00C, 7, 8},
		{"start", KindCode, 0xC00C, 0xC00D, 10, 10},
	}
	for i, w := range want {
		g := m.Segments[i]
		if g.Name != w.name || g.Kind != w.kind || g.Start != w.s || g.End != w.e || g.Line != w.line || g.EndLine != w.eline || g.File != "main.asm" {
			t.Errorf("segment %d = %+v, want %+v", i, g, w)
		}
	}
	if len(m.Collisions) != 0 {
		t.Errorf("collisions %+v", m.Collisions)
	}
}

func TestBuildMediaCollision(t *testing.T) {
	in := infoOf(t, []debuginfo.Line{{File: "main.asm", Line: 3, Start: 0x1000, End: 0x1100}}, nil)
	sid := make([]byte, 0x7C+0x400)
	copy(sid, "PSID")
	sid[7] = 0x7C
	sid[8], sid[9] = 0x10, 0x80 // load $1080
	seg, err := SIDRange(`music\tune.sid`, sid)
	if err != nil {
		t.Fatal(err)
	}
	if seg.Name != "tune.sid" || seg.Start != 0x1080 || seg.End != 0x1480 || seg.Kind != KindMusic {
		t.Fatalf("SIDRange = %+v", seg)
	}
	m := Build(Input{Machine: machine.C64, Info: in, Media: []Segment{seg}})
	if len(m.Collisions) != 1 || m.Collisions[0].Start != 0x1080 || m.Collisions[0].End != 0x1100 {
		t.Errorf("collisions %+v", m.Collisions)
	}
	// A tune fully inside the program replaces that part: no collision.
	inside := Segment{Name: "tune.sid", Kind: KindMusic, Start: 0x1010, End: 0x1020}
	m = Build(Input{Machine: machine.C64, Info: in, Media: []Segment{inside}})
	if len(m.Collisions) != 0 || len(m.Segments) != 3 {
		t.Errorf("inside: %+v %+v", m.Segments, m.Collisions)
	}
}

func TestSIDRangeRejects(t *testing.T) {
	if _, err := SIDRange("x.sid", []byte("hello")); err == nil {
		t.Error("short file accepted")
	}
	b := make([]byte, 0x80)
	copy(b, "PSID")
	b[7] = 0x7C
	b[8], b[9] = 0xFF, 0xF0 // $FFF0 + 4 bytes does not fit...
	b = append(b, make([]byte, 0x40)...)
	if _, err := SIDRange("x.sid", b); err == nil {
		t.Error("tune past the top accepted")
	}
	b[8], b[9] = 0, 0 // load address in the data
	b[0x7C], b[0x7D] = 0x00, 0x10
	s, err := SIDRange("x.sid", b)
	if err != nil || s.Start != 0x1000 || s.Size() != uint32(len(b)-0x7C-2) {
		t.Errorf("embedded load address: %+v %v", s, err)
	}
}

func TestBuildProgramFallbackAndPointers(t *testing.T) {
	m := Build(Input{Machine: machine.C64, LoadAddress: 0x700, Size: 0x100, HasD018: true, D018: 0x14, HasPort: true, Port: 0x35})
	if len(m.Segments) != 2 || m.Segments[0].Start != 0x400 || m.Segments[0].Kind != KindScreen || m.Segments[1].Name != "program" {
		t.Fatalf("segments %+v", m.Segments)
	}
	if m.Port != 0x35 {
		t.Errorf("port %02X", m.Port)
	}
	// The screen at $0400-$07E7 and the program at $0700 collide.
	if len(m.Collisions) != 1 {
		t.Errorf("collisions %+v", m.Collisions)
	}
	// $D018 = $14: charset at $1000 is the ROM font in bank 0: not drawn.
	for _, s := range m.Segments {
		if s.Kind == KindCharset {
			t.Errorf("ROM charset drawn: %+v", s)
		}
	}
}

func TestMapAt(t *testing.T) {
	m := finish(machine.C64, []Segment{{Start: 0x800, End: 0x900}, {Start: 0x880, End: 0x8A0}}, 0x37, 0)
	for addr, want := range map[uint32]int{0x7FF: -1, 0x800: 0, 0x87F: 0, 0x880: 1, 0x8A0: 0, 0x900: -1} {
		if got := m.At(addr); got != want {
			t.Errorf("At(%04X) = %d, want %d", addr, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	for _, tt := range []struct {
		name string
		n    int
		want Kind
	}{
		{"music_data", 100, KindMusic}, {"screen1", 1000, KindScreen}, {"font", 10, KindCharset},
		{"sprites", 64, KindGraphics}, {"table", 2048, KindCharset}, {"table", 8000, KindGraphics},
		{"table", 17, KindData}, {"", 1000, KindScreen},
	} {
		if got := classifyBlock(tt.name, tt.n); got != tt.want {
			t.Errorf("classifyBlock(%q, %d) = %v, want %v", tt.name, tt.n, got.ID(), tt.want.ID())
		}
	}
}

func TestFindOrigin(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		first, last int
		start       uint32
		err         error
		line        int
		value       uint32
		numText     string
	}{
		{"acme", "* = $c000\nlda #0\nrts\n", 2, 3, 0xC000, nil, 1, 0xC000, "$c000"},
		{"acme tight", "*=$0801\nlda #0\n", 2, 2, 0x801, nil, 1, 0x801, "$0801"},
		{"64tass org", "  .org 4096\nrts\n", 2, 2, 4096, nil, 1, 4096, "4096"},
		{"bang org", "!org $1000 ; here\nrts\n", 2, 2, 0x1000, nil, 1, 0x1000, "$1000"},
		{"pc", ".pc = $2000\nrts\n", 2, 2, 0x2000, nil, 1, 0x2000, "$2000"},
		{"crlf", "* = $c000\r\nlda #0\r\nrts\r\n", 2, 3, 0xC000, nil, 1, 0xC000, "$c000"},
		{"crlf tabs", "\t*\t=\t$C000\t; x\r\nrts\r\n", 2, 2, 0xC000, nil, 1, 0xC000, "$C000"},
		{"binary", "* = %1100000000000000\nrts\n", 2, 2, 0xC000, nil, 1, 0xC000, "%1100000000000000"},
		{"0x", "* = 0xC000\nrts\n", 2, 2, 0xC000, nil, 1, 0xC000, "0xC000"},
		{"nearest wins", "* = $1000\nrts\n* = $2000\nrts\n", 4, 4, 0x2000, nil, 3, 0x2000, "$2000"},
		{"expression", "* = base+2\nrts\n", 2, 2, 0x1002, ErrExpression, 0, 0, ""},
		{"relative", "* = * + 4\nrts\n", 2, 2, 0x1004, ErrExpression, 0, 0, ""},
		{"trailing", "* = $c000, overlay\nrts\n", 2, 2, 0xC000, ErrExpression, 0, 0, ""},
		{"none", "lda #0\nrts\n", 2, 2, 0x1000, ErrNoOrigin, 0, 0, ""},
		{"several", "* = $1000\nrts\n* = $2000\nrts\n", 2, 4, 0x1000, ErrSeveralOrigins, 0, 0, ""},
		{"mismatch", "* = $1000\nnop\nrts\n", 3, 3, 0x1001, ErrMismatch, 0, 0, ""},
		{"comment only", "; * = $1000\nrts\n", 2, 2, 0x1000, ErrNoOrigin, 0, 0, ""},
		{"compare is not origin", "x == 3\nrts\n", 2, 2, 0, ErrNoOrigin, 0, 0, ""},
		{"too big", "* = $12345\nrts\n", 2, 2, 0, ErrExpression, 0, 0, ""},
		{"no line", "* = $1000\n", 0, 0, 0x1000, ErrNoSource, 0, 0, ""},
	}
	for _, tt := range tests {
		o, err := FindOrigin(tt.text, tt.first, tt.last, tt.start)
		if err != tt.err {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.err)
			continue
		}
		if err != nil {
			continue
		}
		if o.Line != tt.line || o.Value != tt.value || tt.text[o.Off:o.Off+o.Len] != tt.numText {
			t.Errorf("%s: origin %+v (%q)", tt.name, o, tt.text[o.Off:o.Off+o.Len])
		}
	}
}

func TestDragEdit(t *testing.T) {
	tests := []struct {
		name string
		text string
		to   uint32
		want string
	}{
		{"hex keeps width", "* = $c000\r\nlda #0\r\nrts\r\n", 0x0801, "* = $0801\r\nlda #0\r\nrts\r\n"},
		{"hex upper", "* = $C000\nlda #0\nrts\n", 0x1000, "* = $1000\nlda #0\nrts\n"},
		{"hex upper letters", "*=$C000 ; main\nlda #0\nrts\n", 0xABCD, "*=$ABCD ; main\nlda #0\nrts\n"},
		{"hex lower letters", "* = $c000\nlda #0\nrts\n", 0xABCD, "* = $abcd\nlda #0\nrts\n"},
		{"decimal", "!org 49152\nlda #0\nrts\n", 2049, "!org 2049\nlda #0\nrts\n"},
		{"decimal crlf", ".org 49152\r\nlda #0\r\nrts\r\n", 4096, ".org 4096\r\nlda #0\r\nrts\r\n"},
		{"0x", "* = 0xc000\nlda #0\nrts\n", 0x0900, "* = 0x0900\nlda #0\nrts\n"},
		{"grows", "* = $801\nlda #0\nrts\n", 0xC000, "* = $c000\nlda #0\nrts\n"},
		{"binary", "* = %0000100000000000\nlda #0\nrts\n", 0x4000, "* = %0100000000000000\nlda #0\nrts\n"},
	}
	for _, tt := range tests {
		seg := Segment{File: "a.asm", Line: 2, EndLine: 3, Start: oldStart(t, tt.text), End: oldStart(t, tt.text) + 3}
		e, err := DragEdit(tt.text, seg, tt.to, 0x10000)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		got := tt.text[:e.Off] + e.Text + tt.text[e.Off+e.Len:]
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func oldStart(t *testing.T, text string) uint32 {
	t.Helper()
	line := text[:strings.IndexAny(text, "\r\n")]
	o, ok := parseOriginNumberIn(line)
	if !ok {
		t.Fatalf("no number in %q", line)
	}
	return o
}

func parseOriginNumberIn(line string) (uint32, bool) {
	k, o := scanOrigin(line)
	return o.Value, k == plainOrigin
}

func TestDragRefusals(t *testing.T) {
	text := "* = $c000\nlda #0\nrts\n"
	seg := Segment{File: "a.asm", Line: 2, EndLine: 3, Start: 0xC000, End: 0xC003}
	if _, err := DragEdit(text, seg, 0xFFFE, 0x10000); err != ErrOutOfRange {
		t.Errorf("past the top: %v", err)
	}
	if _, err := DragEdit(text, seg, 0xFFFD, 0x10000); err != nil {
		t.Errorf("exactly to the top: %v", err)
	}
	s2 := seg
	s2.EndLine = 0
	if _, err := DragEdit(text, s2, 0x1000, 0x10000); err != ErrNoSource {
		t.Errorf("unknown extent: %v", err)
	}
	s3 := seg
	s3.File = ""
	if _, err := DragEdit(text, s3, 0x1000, 0x10000); err != ErrNoSource {
		t.Errorf("no file: %v", err)
	}
	s4 := seg
	s4.Start, s4.End = 0xC001, 0xC004
	if _, err := DragEdit(text, s4, 0x1000, 0x10000); err != ErrMismatch {
		t.Errorf("mismatch: %v", err)
	}
}

func TestFindOriginIsLinear(t *testing.T) {
	text := strings.Repeat("lda #0 ; * = $1000\n", 200000) + "rts\n"
	text = "* = $1000\n" + text
	if _, err := FindOrigin(text, 200001, 200001, 0x1000); err != nil {
		t.Fatal(err)
	}
}

func TestScanSourcesIsBounded(t *testing.T) {
	in := infoOf(t, []debuginfo.Line{{File: "a.asm", Line: 1, Start: 0x1000, End: 0x1001}}, nil)
	text := strings.Repeat("byte_label:\n", 100000)
	got := scanSources(in, []SourceFile{{Path: "a.asm", Text: text}}, 0x10000)
	if len(got) != 0 {
		t.Errorf("segments %+v", got)
	}
}
