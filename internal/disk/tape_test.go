package disk

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"testing"
)

// ---- .t64 ----

type t64File struct {
	name       string
	start, end int
	data       []byte
}

// buildT64 writes a .t64 the way a tool does; max and used are the counts in
// the header.
func buildT64(max, used int, files []t64File, kind byte) []byte {
	if max < len(files) {
		max = len(files)
	}
	table := t64Header + t64Entry*max
	hdr := make([]byte, table)
	copy(hdr, "C64S tape image file")
	binary.LittleEndian.PutUint16(hdr[0x20:], 0x0100)
	binary.LittleEndian.PutUint16(hdr[0x22:], uint16(max))
	binary.LittleEndian.PutUint16(hdr[0x24:], uint16(used))
	for i := 0x28; i < 0x40; i++ {
		hdr[i] = 0x20
	}
	copy(hdr[0x28:], "TEST TAPE")
	var body []byte
	for i, f := range files {
		e := hdr[t64Header+i*t64Entry:]
		e[0], e[1] = kind, 0x82
		binary.LittleEndian.PutUint16(e[2:], uint16(f.start))
		binary.LittleEndian.PutUint16(e[4:], uint16(f.end))
		binary.LittleEndian.PutUint32(e[8:], uint32(table+len(body)))
		for k := 16; k < 32; k++ {
			e[k] = 0x20
		}
		copy(e[16:], f.name)
		body = append(body, f.data...)
	}
	return append(hdr, body...)
}

func t64Sample() []byte {
	return buildT64(4, 2, []t64File{
		{"HELLO", 0x0801, 0x0801 + 10, randBytes(10, 1)},
		{"WORLD", 0xC000, 0xC000 + 300, randBytes(300, 2)},
	}, 1)
}

func TestT64(t *testing.T) {
	a, b := randBytes(10, 1), randBytes(300, 2)
	v, err := Load("x.t64", t64Sample())
	if err != nil {
		t.Fatal(err)
	}
	if v.Kind() != "t64" || !v.Writable() || string(v.Title()) != "TEST TAPE" {
		t.Errorf("%s %v %q", v.Kind(), v.Writable(), v.Title())
	}
	ents, err := v.Entries()
	if err != nil || len(ents) != 2 {
		t.Fatalf("%v %v", ents, err)
	}
	if string(ents[0].Name) != "HELLO" || ents[0].Size != 10 || ents[1].Size != 300 || ents[1].Blocks != 2 || ents[0].Type != PRG {
		t.Errorf("entries %+v", ents)
	}
	got, err := v.Export(1)
	if err != nil || !bytes.Equal(got, append([]byte{0x00, 0xC0}, b...)) {
		t.Errorf("export: %v", err)
	}
	got, _ = v.Export(0)
	if !bytes.Equal(got, append([]byte{0x01, 0x08}, a...)) {
		t.Error("export 0")
	}
	if _, err := v.Export(2); err == nil {
		t.Error("export out of range")
	}
}

func TestT64BrokenHeaders(t *testing.T) {
	a, b := randBytes(40, 1), randBytes(100, 2)
	files := []t64File{{"A", 0x0801, 0x0801 + 40, a}, {"B", 0x1000, 0x1000 + 100, b}}
	prg := func(addr int, d []byte) []byte { return append([]byte{byte(addr), byte(addr >> 8)}, d...) }
	check := func(label string, img []byte, want ...[]byte) {
		t.Helper()
		v, err := OpenT64(img)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		ents, _ := v.Entries()
		if len(ents) != len(want) {
			t.Fatalf("%s: %d entries, want %d", label, len(ents), len(want))
		}
		for i, w := range want {
			got, err := v.Export(i)
			if err != nil || !bytes.Equal(got, w) {
				t.Errorf("%s: entry %d: %d bytes (%v), want %d", label, i, len(got), err, len(w))
			}
		}
	}
	check("good", buildT64(2, 2, files, 1), prg(0x0801, a), prg(0x1000, b))
	check("used count 0", buildT64(2, 0, files, 1), prg(0x0801, a), prg(0x1000, b))
	check("entry count 0", buildT64(0, 0, files, 1), prg(0x0801, a), prg(0x1000, b))
	check("table bigger than the files", buildT64(8, 2, files, 1), prg(0x0801, a), prg(0x1000, b))
	// A wrong end address: the data runs to the next file, or the end.
	bad := []t64File{{"A", 0x0801, 0xC3C6, a}, {"B", 0x1000, 0x0900, b}}
	check("end address wrong", buildT64(2, 2, bad, 1), prg(0x0801, a), prg(0x1000, b))
	// Data cut off at the end of the file.
	img := buildT64(2, 2, files, 1)
	check("cut off", img[:len(img)-30], prg(0x0801, a), prg(0x1000, b[:70]))
	// Offsets outside the file: listed, not exportable.
	img = buildT64(2, 2, files, 1)
	binary.LittleEndian.PutUint32(img[t64Header+t64Entry+8:], 0xFFFFFF)
	v, err := OpenT64(img)
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := v.Entries()
	if len(ents) != 2 || ents[1].Note != NoteOutside {
		t.Errorf("entries %+v", ents)
	}
	if _, err := v.Export(1); err == nil {
		t.Error("exported data outside the file")
	}
	// A snapshot is listed but not exported.
	v, _ = OpenT64(buildT64(2, 2, files, 3))
	ents, _ = v.Entries()
	if ents[0].Note != NoteSnapshot {
		t.Errorf("snapshot %+v", ents[0])
	}
	if _, err := OpenT64([]byte("nope")); err == nil {
		t.Error("garbage accepted")
	}
	if _, err := OpenT64(append([]byte("C64"), make([]byte, 10)...)); err == nil {
		t.Error("short header accepted")
	}
}

// ---- .tap ----

const (
	pS = 0x30
	pM = 0x42
	pL = 0x56
)

// tapEncoder writes KERNAL tape pulses.
type tapEncoder struct{ p []byte }

func (e *tapEncoder) pair(a, b byte) { e.p = append(e.p, a, b) }

func (e *tapEncoder) bytev(v byte) {
	e.pair(pL, pM)
	ones := 0
	for i := 0; i < 8; i++ {
		if v>>i&1 == 1 {
			e.pair(pM, pS)
			ones++
		} else {
			e.pair(pS, pM)
		}
	}
	if ones%2 == 0 { // odd parity
		e.pair(pM, pS)
	} else {
		e.pair(pS, pM)
	}
}

// block writes a leader, the countdown, the payload and the checksum.
func (e *tapEncoder) block(payload []byte, rep bool, badSum bool) {
	for i := 0; i < 300; i++ {
		e.p = append(e.p, pS)
	}
	first := byte(0x89)
	if rep {
		first = 0x09
	}
	for i := 0; i < 9; i++ {
		e.bytev(first - byte(i))
	}
	var x byte
	for _, b := range payload {
		e.bytev(b)
		x ^= b
	}
	if badSum {
		x ^= 0xFF
	}
	e.bytev(x)
	e.pair(pL, pS)
	for i := 0; i < 10; i++ {
		e.p = append(e.p, pS)
	}
}

func (e *tapEncoder) twice(payload []byte, badOrig bool) {
	e.block(payload, false, badOrig)
	e.block(payload, true, false)
}

func (e *tapEncoder) pause() { e.p = append(e.p, 0, 0xFF, 0xFF, 0x00) }

func header(typ byte, start, end int, name string) []byte {
	h := bytes.Repeat([]byte{0x20}, 192)
	h[0] = typ
	h[1], h[2], h[3], h[4] = byte(start), byte(start>>8), byte(end), byte(end>>8)
	copy(h[5:21], name)
	for i := len(name); i < 16; i++ {
		h[5+i] = 0x20
	}
	return h
}

func (e *tapEncoder) prg(name string, start int, data []byte, badOrig bool) {
	e.twice(header(1, start, start+len(data), name), false)
	e.pause()
	e.twice(data, badOrig)
	e.pause()
}

func (e *tapEncoder) seq(name string, data []byte) {
	e.twice(header(4, 0x0334, 0x03F4, name), false)
	e.pause()
	for i := 0; i < len(data); i += 191 {
		blk := make([]byte, 192)
		blk[0] = 2
		copy(blk[1:], data[i:min(i+191, len(data))])
		e.twice(blk, false)
	}
	e.twice(header(5, 0, 0, ""), false)
	e.pause()
}

// file wraps the pulses in a .tap header of a version. Version 2 turns every
// pulse into two half waves.
func (e *tapEncoder) file(version int) []byte {
	body := e.p
	if version == 2 {
		var hw []byte
		for _, v := range e.p {
			if v == 0 {
				hw = append(hw, 0)
				continue
			}
			hw = append(hw, v/2, v-v/2)
		}
		body = hw
	}
	h := make([]byte, 20)
	copy(h, "C64-TAPE-RAW")
	h[12] = byte(version)
	binary.LittleEndian.PutUint32(h[16:], uint32(len(body)))
	return append(h, body...)
}

func tapSample() []byte {
	var e tapEncoder
	e.prg("HELLO", 0x0801, randBytes(500, 1), false)
	return e.file(1)
}

func TestTapStandardFiles(t *testing.T) {
	prgA, prgB := randBytes(500, 1), randBytes(60, 2)
	seqData := randBytes(400, 3)
	for _, ver := range []int{0, 1, 2} {
		var e tapEncoder
		e.p = append(e.p, bytes.Repeat([]byte{0x80}, 50)...) // lead-in noise
		e.prg("HELLO", 0x0801, prgA, false)
		e.seq("DATA", seqData)
		e.prg("SECOND", 0xC000, prgB, true) // the first copy has a bad checksum
		img := e.file(ver)
		if ver == 0 {
			// version 0 has no long pulses; the pause bytes of the encoder
			// are 3-byte values, so use the plain overflow byte instead
			img = bytes.ReplaceAll(img, []byte{0, 0xFF, 0xFF, 0x00}, []byte{0})
			binary.LittleEndian.PutUint32(img[16:], uint32(len(img)-20))
		}
		v, err := Load("t.tap", img)
		if err != nil {
			t.Fatalf("v%d: %v", ver, err)
		}
		ents, _ := v.Entries()
		if len(ents) != 3 {
			t.Fatalf("v%d: %d entries: %+v", ver, len(ents), ents)
		}
		if string(ents[0].Name) != "HELLO" || ents[0].Type != PRG || ents[0].Size != 500 || ents[0].Damaged {
			t.Errorf("v%d: %+v", ver, ents[0])
		}
		if ents[1].Type != SEQ || string(ents[1].Name) != "DATA" || ents[1].Size != 3*191 {
			t.Errorf("v%d: %+v", ver, ents[1])
		}
		if string(ents[2].Name) != "SECOND" || ents[2].Damaged {
			t.Errorf("v%d: the repeat copy should have saved it: %+v", ver, ents[2])
		}
		got, err := v.Export(0)
		if err != nil || !bytes.Equal(got, append([]byte{0x01, 0x08}, prgA...)) {
			t.Errorf("v%d: export 0: %v", ver, err)
		}
		got, _ = v.Export(1)
		if !bytes.Equal(got[:400], seqData) {
			t.Errorf("v%d: sequential data differs", ver)
		}
		got, _ = v.Export(2)
		if !bytes.Equal(got, append([]byte{0x00, 0xC0}, prgB...)) {
			t.Errorf("v%d: export 2", ver)
		}
		if ents[2].At <= ents[0].At {
			t.Errorf("v%d: positions %d %d", ver, ents[0].At, ents[2].At)
		}
		if v.Kind() != "tap" || v.Writable() {
			t.Error("kind")
		}
	}
}

func TestTapUnknownAndDamage(t *testing.T) {
	var e tapEncoder
	e.prg("ONE", 0x0801, randBytes(100, 1), false)
	rng := rand.New(rand.NewSource(1))
	// A turbo block: thousands of pulses of other lengths.
	for i := 0; i < 5000; i++ {
		e.p = append(e.p, byte(0x14+rng.Intn(10)))
	}
	e.pause()
	e.prg("TWO", 0x0801, randBytes(100, 2), false)
	v, err := OpenTAP(e.file(1))
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := v.Entries()
	if len(ents) != 3 || ents[1].Note != NoteUnknown || ents[1].Size < 4000 || string(ents[2].Name) != "TWO" {
		t.Fatalf("entries %+v", ents)
	}
	if _, err := v.Export(1); err == nil {
		t.Error("exported an unknown block")
	}
	// Both copies bad: listed as damaged.
	var d tapEncoder
	d.twice(header(1, 0x0801, 0x0801+20, "BAD"), false)
	d.block(randBytes(20, 5), false, true)
	d.block(randBytes(20, 5), true, true)
	v, _ = OpenTAP(d.file(1))
	ents, _ = v.Entries()
	if len(ents) != 1 || !ents[0].Damaged {
		t.Errorf("entries %+v", ents)
	}
	// Truncated data length in the header and a cut file.
	img := tapSample()
	binary.LittleEndian.PutUint32(img[16:], 0xFFFFFFF0)
	if _, err := OpenTAP(img); err != nil {
		t.Errorf("long length: %v", err)
	}
	if v, err = OpenTAP(img[:len(img)/2]); err != nil {
		t.Errorf("cut: %v", err)
	}
	if _, err := OpenTAP([]byte("C64-TAPE-RAW")); err == nil {
		t.Error("short file accepted")
	}
	img = tapSample()
	img[12] = 9
	if _, err := OpenTAP(img); err == nil {
		t.Error("version 9 accepted")
	}
	// An empty tape and pure noise are fine.
	if v, err = OpenTAP([]byte("C64-TAPE-RAW\x01\x00\x00\x00\x00\x00\x00\x00")); err != nil {
		t.Error(err)
	}
	if ents, _ := v.Entries(); len(ents) != 0 {
		t.Errorf("%v", ents)
	}
}

func TestTapRandomNeverPanics(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	base := tapSample()
	for n := 0; n < 100; n++ {
		img := append([]byte(nil), base...)
		for k := rng.Intn(40); k > 0; k-- {
			img[20+rng.Intn(len(img)-20)] = byte(rng.Intn(256))
		}
		if v, err := OpenTAP(img); err == nil {
			ents, _ := v.Entries()
			for i := range ents {
				_, _ = v.Export(i)
			}
		}
	}
	// Linear: a large tape of leader pulses.
	big := make([]byte, 20+4<<20)
	copy(big, "C64-TAPE-RAW")
	big[12] = 1
	binary.LittleEndian.PutUint32(big[16:], uint32(len(big)-20))
	for i := 20; i < len(big); i++ {
		big[i] = pS
	}
	if _, err := OpenTAP(big); err != nil {
		t.Error(err)
	}
}

func FuzzTap(f *testing.F) {
	f.Add(tapSample())
	var e tapEncoder
	e.seq("S", randBytes(300, 1))
	f.Add(e.file(2))
	f.Add([]byte("C64-TAPE-RAW\x00\x00\x00\x00\x10\x00\x00\x00abcdefghijklmnop"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if v, err := OpenTAP(data); err == nil {
			ents, _ := v.Entries()
			for i := range ents {
				_, _ = v.Export(i)
			}
		}
	})
}

func FuzzT64(f *testing.F) {
	f.Add(t64Sample())
	f.Add(buildT64(0, 0, []t64File{{"A", 1, 0xFFFF, []byte{1, 2, 3}}}, 1))
	f.Fuzz(func(t *testing.T, data []byte) {
		if v, err := OpenT64(data); err == nil {
			ents, _ := v.Entries()
			for i := range ents {
				_, _ = v.Export(i)
			}
		}
	})
}
