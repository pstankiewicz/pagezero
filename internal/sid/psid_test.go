package sid

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sidFile builds a .sid file for the tests. Every tune in the tests is made
// here from a few bytes of 6502 code: no real tune is ever stored.
type sidFile struct {
	magic      string // "PSID" or "RSID"
	version    int
	offset     int // 0: the standard one
	load       uint16
	init, play uint16
	songs      int
	start      int
	speed      uint32
	flags      uint16
	startPage  byte
	pageLen    byte
	second     byte
	third      byte
	title      string
	author     string
	released   string
	data       []byte
	loadInData bool // header load address 0, the address in the first data bytes
	rawHeader  func(h []byte)
}

func (f sidFile) bytes() []byte {
	if f.magic == "" {
		f.magic = "PSID"
	}
	if f.version == 0 {
		f.version = 2
	}
	if f.songs == 0 {
		f.songs = 1
	}
	if f.start == 0 {
		f.start = 1
	}
	size := headerSizeV2
	if f.version == 1 {
		size = headerSizeV1
	}
	h := make([]byte, size)
	copy(h, f.magic)
	binary.BigEndian.PutUint16(h[4:], uint16(f.version))
	off := f.offset
	if off == 0 {
		off = size
	}
	binary.BigEndian.PutUint16(h[6:], uint16(off))
	load := f.load
	if f.loadInData {
		load = 0
	}
	binary.BigEndian.PutUint16(h[8:], load)
	binary.BigEndian.PutUint16(h[0x0A:], f.init)
	binary.BigEndian.PutUint16(h[0x0C:], f.play)
	binary.BigEndian.PutUint16(h[0x0E:], uint16(f.songs))
	binary.BigEndian.PutUint16(h[0x10:], uint16(f.start))
	binary.BigEndian.PutUint32(h[0x12:], f.speed)
	copy(h[0x16:0x36], f.title)
	copy(h[0x36:0x56], f.author)
	copy(h[0x56:0x76], f.released)
	if f.version >= 2 {
		binary.BigEndian.PutUint16(h[0x76:], f.flags)
		h[0x78], h[0x79], h[0x7A], h[0x7B] = f.startPage, f.pageLen, f.second, f.third
	}
	if f.rawHeader != nil {
		f.rawHeader(h)
	}
	out := append([]byte(nil), h...)
	for len(out) < off {
		out = append(out, 0)
	}
	if f.loadInData {
		out = append(out, byte(f.load), byte(f.load>>8))
	}
	return append(out, f.data...)
}

func okFile() sidFile {
	return sidFile{load: 0x1000, init: 0x1000, play: 0x1003, data: []byte{0x60, 0x60, 0x60, 0x60}, title: "Title", author: "Author", released: "2026 Nobody"}
}

func TestParseV2(t *testing.T) {
	f := okFile()
	f.songs, f.start, f.speed = 3, 2, 0b101
	f.flags = 2<<2 | 1<<4 | 2<<6 // NTSC, 6581, 8580 for the second chip
	tune, err := Parse(f.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if tune.Format != FormatPSID || tune.Version != 2 || tune.LoadAddr != 0x1000 || tune.InitAddr != 0x1000 || tune.PlayAddr != 0x1003 {
		t.Errorf("addresses: %+v", tune)
	}
	if tune.Songs != 3 || tune.StartSong != 2 {
		t.Errorf("songs %d start %d", tune.Songs, tune.StartSong)
	}
	if tune.Title != "Title" || tune.Author != "Author" || tune.Released != "2026 Nobody" {
		t.Errorf("strings %q %q %q", tune.Title, tune.Author, tune.Released)
	}
	if tune.Clock != ClockOnlyNTSC || tune.Models[0] != Model6581Only || tune.Models[1] != Model8580Only || tune.Models[2] != ModelUnknown {
		t.Errorf("clock %d models %v", tune.Clock, tune.Models)
	}
	if !bytes.Equal(tune.Data, f.data) || tune.SIDCount() != 1 {
		t.Errorf("data %v sids %d", tune.Data, tune.SIDCount())
	}
	if first, last := tune.Pages(); first != 0x10 || last != 0x10 {
		t.Errorf("pages %02X..%02X", first, last)
	}
	if len(tune.Warnings) != 0 {
		t.Errorf("warnings %v", tune.Warnings)
	}
}

func TestParseV1(t *testing.T) {
	f := okFile()
	f.version = 1
	tune, err := Parse(f.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if tune.Version != 1 || tune.Clock != ClockUnknown || tune.Models[0] != ModelUnknown || tune.LoadAddr != 0x1000 {
		t.Errorf("%+v", tune)
	}
}

func TestParseLoadAddressInData(t *testing.T) {
	f := okFile()
	f.loadInData = true
	f.load = 0xC000
	f.init, f.play = 0, 0
	tune, err := Parse(f.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if tune.LoadAddr != 0xC000 || tune.InitAddr != 0xC000 || len(tune.Data) != 4 {
		t.Errorf("load $%04X init $%04X data %d bytes", tune.LoadAddr, tune.InitAddr, len(tune.Data))
	}
}

func TestParseSIDAddresses(t *testing.T) {
	f := okFile()
	f.version = 4
	f.second, f.third = 0x42, 0xE0
	tune, err := Parse(f.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(tune.ExtraSIDs) != 2 || tune.ExtraSIDs[0] != 0xD420 || tune.ExtraSIDs[1] != 0xDE00 || tune.SIDCount() != 3 {
		t.Errorf("extra SIDs %04X", tune.ExtraSIDs)
	}

	// In a version 3 file only the second address counts; version 2 has none.
	f.version = 3
	tune, _ = Parse(f.bytes())
	if len(tune.ExtraSIDs) != 1 {
		t.Errorf("v3: %04X", tune.ExtraSIDs)
	}
	f.version = 2
	tune, _ = Parse(f.bytes())
	if len(tune.ExtraSIDs) != 0 {
		t.Errorf("v2: %04X", tune.ExtraSIDs)
	}

	// Invalid bytes are ignored with a warning.
	for _, v := range []byte{0x41, 0x43, 0x40, 0x80, 0xDF, 0xFF, 0x00} {
		f.version = 4
		f.second, f.third = v, 0
		tune, err = Parse(f.bytes())
		if err != nil {
			t.Fatal(err)
		}
		if len(tune.ExtraSIDs) != 0 {
			t.Errorf("address byte $%02X accepted: %04X", v, tune.ExtraSIDs)
		}
		if v != 0 && len(tune.Warnings) == 0 {
			t.Errorf("address byte $%02X: no warning", v)
		}
	}
	// The same address twice counts once.
	f.second, f.third = 0x42, 0x42
	tune, _ = Parse(f.bytes())
	if len(tune.ExtraSIDs) != 1 || len(tune.Warnings) != 1 {
		t.Errorf("duplicate: %04X %v", tune.ExtraSIDs, tune.Warnings)
	}
}

func TestSongSpeed(t *testing.T) {
	tune := &Tune{SpeedBits: 0b0101}
	want := []Speed{SpeedCIA, SpeedVBI, SpeedCIA, SpeedVBI}
	for i, w := range want {
		if got := tune.SongSpeed(i + 1); got != w {
			t.Errorf("song %d: %v, want %v", i+1, got, w)
		}
	}
	// Songs past the 32nd use the last bit.
	tune = &Tune{SpeedBits: 1 << 31}
	if tune.SongSpeed(32) != SpeedCIA || tune.SongSpeed(200) != SpeedCIA || tune.SongSpeed(31) != SpeedVBI {
		t.Error("speed of songs past 32")
	}
	if tune.SongSpeed(0) != SpeedVBI {
		t.Error("song 0")
	}
	// With the PlaySID flag, or in a version 1 file, the 32 bits repeat.
	for _, tune := range []*Tune{{SpeedBits: 1 << 31, PlaySID: true, Version: 2}, {SpeedBits: 1 << 31, Version: 1}} {
		if tune.SongSpeed(32) != SpeedCIA || tune.SongSpeed(64) != SpeedCIA || tune.SongSpeed(33) != SpeedVBI || tune.SongSpeed(65) != SpeedVBI {
			t.Errorf("repeating speed bits: %+v", tune)
		}
	}
}

func TestParseStartSongAndStrings(t *testing.T) {
	f := okFile()
	f.songs, f.start = 2, 9
	f.title = "Caf\xe9 \x01Tune\x7f"
	tune, err := Parse(f.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if tune.StartSong != 1 || len(tune.Warnings) != 1 {
		t.Errorf("start %d warnings %v", tune.StartSong, tune.Warnings)
	}
	if tune.Title != "Café Tune" {
		t.Errorf("title %q", tune.Title)
	}
	// A 32-byte title with no terminator.
	f = okFile()
	f.title = strings.Repeat("x", 32)
	tune, _ = Parse(f.bytes())
	if tune.Title != strings.Repeat("x", 32) {
		t.Errorf("title %q", tune.Title)
	}
}

func TestParseRSID(t *testing.T) {
	f := okFile()
	f.magic = "RSID"
	f.load, f.init, f.play = 0x2000, 0x2000, 0
	tune, err := Parse(f.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if tune.Format != FormatRSID || tune.PlayAddr != 0 {
		t.Errorf("%+v", tune)
	}
	// A play address in an RSID file is ignored with a warning.
	f.play = 0x2003
	tune, err = Parse(f.bytes())
	if err != nil || tune.PlayAddr != 0 || len(tune.Warnings) != 1 {
		t.Errorf("play address: %v %+v", err, tune)
	}
}

func TestParseRejects(t *testing.T) {
	type tc struct {
		name string
		f    func() []byte
		is   error
	}
	cases := []tc{
		{"empty", func() []byte { return nil }, ErrNotSID},
		{"text", func() []byte { return []byte("hello world, this is not a SID file at all") }, ErrNotSID},
		{"bad magic", func() []byte { b := okFile().bytes(); b[0] = 'X'; return b }, ErrNotSID},
		{"short header", func() []byte { return okFile().bytes()[:0x50] }, ErrMalformed},
		{"short v2 header", func() []byte { return okFile().bytes()[:0x78] }, ErrMalformed},
		{"version 0", func() []byte { f := okFile(); f.rawHeader = func(h []byte) { h[5] = 0 }; return f.bytes() }, ErrMalformed},
		{"version 6", func() []byte { f := okFile(); f.rawHeader = func(h []byte) { h[5] = 6 }; return f.bytes() }, ErrMalformed},
		{"RSID v1", func() []byte { f := okFile(); f.version = 1; f.magic = "RSID"; return f.bytes() }, ErrMalformed},
		{"offset below the header", func() []byte { f := okFile(); f.rawHeader = func(h []byte) { h[7] = 0x20 }; return f.bytes() }, ErrMalformed},
		{"offset past the file", func() []byte {
			f := okFile()
			f.rawHeader = func(h []byte) { h[6], h[7] = 0xFF, 0xFF }
			return f.bytes()
		}, ErrMalformed},
		{"no data", func() []byte { f := okFile(); f.data = nil; return f.bytes() }, ErrMalformed},
		{"no songs", func() []byte {
			f := okFile()
			f.rawHeader = func(h []byte) { h[0x0E], h[0x0F] = 0, 0 }
			return f.bytes()
		}, ErrMalformed},
		{"too many songs", func() []byte {
			f := okFile()
			f.rawHeader = func(h []byte) { h[0x0E], h[0x0F] = 0x01, 0x01 }
			return f.bytes()
		}, ErrMalformed},
		{"data past $FFFF", func() []byte { f := okFile(); f.load = 0xFFFE; return f.bytes() }, ErrMalformed},
		{"load address missing", func() []byte { f := okFile(); f.loadInData = true; f.data = nil; return f.bytes()[:headerSizeV2+1] }, ErrMalformed},
		{"data over 64K", func() []byte { f := okFile(); f.load = 0x0200; f.data = make([]byte, 0x10001); return f.bytes() }, ErrMalformed},
		{"file over the cap", func() []byte { return make([]byte, MaxFileSize+1) }, ErrMalformed},
		{"RSID MUS", func() []byte {
			f := okFile()
			f.magic = "RSID"
			f.load, f.init, f.play = 0x0900, 0x0900, 0
			f.flags = 1
			return f.bytes()
		}, ErrMalformed},
		{"RSID low load", func() []byte {
			f := okFile()
			f.magic = "RSID"
			f.load, f.init, f.play = 0x0400, 0x0400, 0
			return f.bytes()
		}, ErrMalformed},
		{"RSID low init", func() []byte {
			f := okFile()
			f.magic = "RSID"
			f.load, f.init, f.play = 0x2000, 0x0100, 0
			return f.bytes()
		}, ErrMalformed},
	}
	for _, c := range cases {
		b := c.f()
		// The cap case must not need a valid magic.
		if c.name == "file over the cap" {
			copy(b, "PSID")
		}
		tune, err := Parse(b)
		if err == nil {
			t.Errorf("%s: accepted: %+v", c.name, tune)
			continue
		}
		if !errors.Is(err, c.is) {
			t.Errorf("%s: error %v, want %v", c.name, err, c.is)
		}
	}
}

// Parse must survive arbitrary bytes: no panic, no huge allocation.
func TestParseSurvivesGarbage(t *testing.T) {
	seed := uint32(7)
	next := func() byte {
		seed = seed*1664525 + 1013904223
		return byte(seed >> 24)
	}
	base := okFile().bytes()
	for i := 0; i < 3000; i++ {
		b := append([]byte(nil), base...)
		for j := 0; j < 1+i%8; j++ {
			b[int(next())%len(b)] = next()
		}
		if i%7 == 0 {
			b = b[:int(next())%len(b)]
		}
		if tune, err := Parse(b); err == nil {
			// An accepted file is internally consistent.
			if tune.EndAddr() > 0x10000 || len(tune.Data) == 0 || tune.StartSong < 1 || tune.StartSong > tune.Songs || tune.InitAddr == 0 {
				t.Fatalf("inconsistent tune: %+v", tune)
			}
		}
	}
}

func TestParseFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.sid")
	if err := os.WriteFile(path, okFile().bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	tune, err := ParseFile(path)
	if err != nil || tune.Title != "Title" {
		t.Fatalf("%v %+v", err, tune)
	}
	big := filepath.Join(dir, "big.sid")
	b := make([]byte, MaxFileSize+100)
	copy(b, "PSID")
	if err := os.WriteFile(big, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(big); !errors.Is(err, ErrMalformed) {
		t.Errorf("a file over the cap: %v", err)
	}
	if _, err := ParseFile(filepath.Join(dir, "missing.sid")); err == nil {
		t.Error("a missing file was read")
	}
}
