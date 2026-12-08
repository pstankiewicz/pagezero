package cart

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// expectChips checks a written image byte by byte: the 64-byte header and, for
// every chip, the 16-byte packet header and the data.
func expectChips(t *testing.T, raw []byte, hw uint16, exrom, game byte, name string, chips []Chip) {
	t.Helper()
	if string(raw[:16]) != "C64 CARTRIDGE   " {
		t.Fatalf("signature %q", raw[:16])
	}
	if binary.BigEndian.Uint32(raw[0x10:]) != 0x40 || binary.BigEndian.Uint16(raw[0x14:]) != 0x0100 {
		t.Fatal("header length or version")
	}
	if got := binary.BigEndian.Uint16(raw[0x16:]); got != hw {
		t.Fatalf("hardware %d, want %d", got, hw)
	}
	if raw[0x18] != exrom || raw[0x19] != game {
		t.Fatalf("lines %d/%d, want %d/%d", raw[0x18], raw[0x19], exrom, game)
	}
	if !bytes.Equal(raw[0x1A:0x20], make([]byte, 6)) {
		t.Fatal("reserved bytes of the header are not zero")
	}
	want := make([]byte, 32)
	copy(want, name)
	if !bytes.Equal(raw[0x20:0x40], want) {
		t.Fatalf("name %q", raw[0x20:0x40])
	}
	pos := 0x40
	for i, ch := range chips {
		if string(raw[pos:pos+4]) != "CHIP" {
			t.Fatalf("chip %d: no CHIP", i)
		}
		if got := binary.BigEndian.Uint32(raw[pos+4:]); got != uint32(16+len(ch.Data)) {
			t.Fatalf("chip %d: packet length %d", i, got)
		}
		if got := binary.BigEndian.Uint16(raw[pos+8:]); got != uint16(ch.Type) {
			t.Fatalf("chip %d: type %d, want %d", i, got, ch.Type)
		}
		if got := binary.BigEndian.Uint16(raw[pos+10:]); got != ch.Bank {
			t.Fatalf("chip %d: bank %d, want %d", i, got, ch.Bank)
		}
		if got := binary.BigEndian.Uint16(raw[pos+12:]); got != ch.Addr {
			t.Fatalf("chip %d: address $%04X, want $%04X", i, got, ch.Addr)
		}
		if got := binary.BigEndian.Uint16(raw[pos+14:]); int(got) != len(ch.Data) {
			t.Fatalf("chip %d: size %d", i, got)
		}
		if !bytes.Equal(raw[pos+16:pos+16+len(ch.Data)], ch.Data) {
			t.Fatalf("chip %d: data differs", i)
		}
		pos += 16 + len(ch.Data)
	}
	if pos != len(raw) {
		t.Fatalf("%d bytes after the last chip", len(raw)-pos)
	}
}

// fixedImage builds a cartridge of a fixed-size kind in which every third
// bank holds data and the rest stays erased.
func fixedImage(t *testing.T, kind Kind, banks int) (raw []byte, data [][]byte) {
	t.Helper()
	b, err := NewBuilder(kind, "SYNTH")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < banks; i++ {
		if i%3 != 0 {
			data = append(data, bytes.Repeat([]byte{Fill}, BankSize))
			continue
		}
		d := pattern(BankSize, i+1)
		data = append(data, d)
		if err := b.Place(i, "", 0x8000, d, "x"); err != nil {
			t.Fatal(err)
		}
	}
	c, err := b.Cartridge()
	if err != nil {
		t.Fatal(err)
	}
	raw, err = Write(c)
	if err != nil {
		t.Fatal(err)
	}
	return raw, data
}

func TestDinamicBytes(t *testing.T) {
	raw, data := fixedImage(t, KindDinamic, 16)
	var chips []Chip
	for i, d := range data {
		chips = append(chips, Chip{Type: ROM, Bank: uint16(i), Addr: 0x8000, Data: d})
	}
	expectChips(t, raw, 17, 0, 1, "SYNTH", chips)
	if _, err := Read(raw); err != nil {
		t.Fatal(err)
	}
}

func TestFunplayBytes(t *testing.T) {
	raw, data := fixedImage(t, KindFunplay, 16)
	// The packets carry the register values: 0, 8, 16 ... 56, then 1, 9 ... 57.
	order := []uint16{0, 8, 16, 24, 32, 40, 48, 56, 1, 9, 17, 25, 33, 41, 49, 57}
	var chips []Chip
	for i, d := range data {
		if FunplayBank(i) != order[i] {
			t.Fatalf("FunplayBank(%d) = %d, want %d", i, FunplayBank(i), order[i])
		}
		chips = append(chips, Chip{Type: ROM, Bank: order[i], Addr: 0x8000, Data: d})
	}
	expectChips(t, raw, 7, 0, 1, "SYNTH", chips)
	if _, err := Read(raw); err != nil {
		t.Fatal(err)
	}
}

func TestGMod2Bytes(t *testing.T) {
	raw, data := fixedImage(t, KindGMod2, 64)
	var chips []Chip
	for i, d := range data {
		chips = append(chips, Chip{Type: Flash, Bank: uint16(i), Addr: 0x8000, Data: d})
	}
	expectChips(t, raw, 60, 0, 1, "SYNTH", chips)
	if _, err := Read(raw); err != nil {
		t.Fatal(err)
	}
}

func TestMagicDeskOceanBytes(t *testing.T) {
	b, _ := NewBuilder(KindMagicDesk, "MD")
	d0, d1 := pattern(BankSize, 1), pattern(BankSize, 2)
	_ = b.Place(0, "", 0x8000, d0, "a")
	_ = b.Place(1, "", 0x8000, d1, "b")
	c, err := b.Cartridge()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := Write(c)
	expectChips(t, raw, 19, 0, 1, "MD", []Chip{
		{Bank: 0, Addr: 0x8000, Data: d0}, {Bank: 1, Addr: 0x8000, Data: d1}})

	o, _ := NewBuilder(KindOcean, "OC")
	_ = o.Place(0, "", 0x8000, d0, "a")
	c, err = o.Cartridge()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = Write(c)
	fill := bytes.Repeat([]byte{Fill}, BankSize)
	chips := []Chip{{Bank: 0, Addr: 0x8000, Data: d0}}
	for i := 1; i < 16; i++ {
		chips = append(chips, Chip{Bank: uint16(i), Addr: 0x8000, Data: fill})
	}
	expectChips(t, raw, 5, 0, 0, "OC", chips)
}

func TestFixedTypeErrors(t *testing.T) {
	for _, k := range []Kind{KindDinamic, KindFunplay} {
		b, _ := NewBuilder(k, "x")
		if err := b.Place(16, "", 0x8000, []byte{1}, "a"); err == nil || codeOf(t, err) != CodeBank {
			t.Errorf("%s bank 16: %v", k, err)
		}
		if err := b.Place(0, "", 0xA000, []byte{1}, "a"); err == nil || codeOf(t, err) != CodeOutside {
			t.Errorf("%s $A000: %v", k, err)
		}
	}
	g, _ := NewBuilder(KindGMod2, "x")
	if err := g.Place(64, "", 0x8000, []byte{1}, "a"); err == nil || codeOf(t, err) != CodeBank {
		t.Errorf("gmod2 bank 64: %v", err)
	}
	if err := g.Place(0, "", 0x8000, make([]byte, BankSize+1), "a"); err == nil || codeOf(t, err) != CodeOutside {
		t.Errorf("gmod2 over 8K: %v", err)
	}
	// Validation of images that were not made here.
	chip := func(bank, n int) Chip { return Chip{Bank: uint16(bank), Addr: 0x8000, Data: make([]byte, n)} }
	var fp []Chip
	for i := 0; i < 16; i++ {
		fp = append(fp, chip(int(FunplayBank(i)), BankSize))
	}
	good := Cartridge{Hardware: Funplay, Exrom: 0, Game: 1, Chips: fp}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		f    func(c *Cartridge)
		want Code
	}{
		"fewer":      {func(c *Cartridge) { c.Chips = c.Chips[:15] }, CodeBankCount},
		"sequential": {func(c *Cartridge) { c.Chips[1].Bank = 1; c.Chips[8].Bank = 2 }, CodeBank},
		"duplicate":  {func(c *Cartridge) { c.Chips[1].Bank = 0 }, CodeDuplicate},
		"mode":       {func(c *Cartridge) { c.Game = 0 }, CodeMode},
		"short":      {func(c *Cartridge) { c.Chips[3].Data = make([]byte, 100) }, CodeSize},
		"address":    {func(c *Cartridge) { c.Chips[3].Addr = 0xA000 }, CodeAddress},
	}
	for name, tc := range cases {
		c := good
		c.Chips = append([]Chip(nil), fp...)
		tc.f(&c)
		if err := c.Validate(); err == nil || codeOf(t, err) != tc.want {
			t.Errorf("funplay %s: %v, want %s", name, err, tc.want)
		}
	}
	var din []Chip
	for i := 0; i < 8; i++ {
		din = append(din, chip(i, BankSize))
	}
	for _, h := range []Hardware{Dinamic, GMod2} {
		c := Cartridge{Hardware: h, Exrom: 0, Game: 1, Chips: din}
		if err := c.Validate(); err == nil || codeOf(t, err) != CodeBankCount {
			t.Errorf("%d with 8 banks: %v", h, err)
		}
	}
}

// eapiImage is a synthetic stand-in: 768 bytes that start with the signature.
func eapiImage() []byte {
	d := pattern(EAPISize, 9)
	copy(d, "eapi")
	return d
}

func TestEAPI(t *testing.T) {
	img := eapiImage()
	prg := append([]byte{0x00, 0xC0}, img...)
	for name, in := range map[string][]byte{"raw": img, "prg": prg} {
		b, _ := NewBuilder(KindEasyFlash, "EF")
		if err := b.PlaceEAPI(in); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		boot := bytes.Repeat([]byte{0xEA}, 16)
		if err := b.Place(0, "romh", 0xFFF0, boot, "boot"); err != nil {
			t.Fatal(err)
		}
		c, err := b.Cartridge()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		raw, err := Write(c)
		if err != nil {
			t.Fatal(err)
		}
		rom := bytes.Repeat([]byte{Fill}, BankSize)
		copy(rom[0x1800:], img)
		copy(rom[0x1FF0:], boot)
		expectChips(t, raw, 32, 1, 0, "EF", []Chip{
			{Type: Flash, Bank: 0, Addr: 0x8000, Data: bytes.Repeat([]byte{Fill}, BankSize)},
			{Type: Flash, Bank: 0, Addr: 0xA000, Data: rom},
		})
		if got := raw[0x40+16+BankSize+16+0x1800:][:4]; string(got) != "eapi" {
			t.Fatalf("signature in the image: %q", got)
		}
	}
}

func TestEAPIPetscii(t *testing.T) {
	img := eapiImage()
	copy(img, []byte{0x45, 0x41, 0x50, 0x49})
	if _, err := ParseEAPI(img); err != nil {
		t.Fatal(err)
	}
	b, _ := NewBuilder(KindEasyFlash, "x")
	if err := b.PlaceEAPI(append([]byte{0x00, 0xC0}, img...)); err != nil {
		t.Fatal(err)
	}
	copy(img, []byte{0x45, 0x41, 0x50, 0x4A})
	if _, err := ParseEAPI(img); err == nil {
		t.Fatal("accepted")
	}
}

func TestEAPIRejects(t *testing.T) {
	img := eapiImage()
	badSig := append([]byte(nil), img...)
	badSig[0] = 'E'
	cases := map[string][]byte{
		"empty":     nil,
		"short":     img[:767],
		"long":      append(append([]byte(nil), img...), 0, 0, 0),
		"signature": badSig,
		"load addr": append([]byte{0x00, 0x08}, img...),
		"prg sig":   append([]byte{0x00, 0xC0}, badSig...),
	}
	for name, in := range cases {
		if _, err := ParseEAPI(in); err == nil || codeOf(t, err) != CodeEAPI {
			t.Errorf("%s: %v", name, err)
		}
	}
	b, _ := NewBuilder(Kind16K, "x")
	if err := b.PlaceEAPI(img); err == nil || codeOf(t, err) != CodeEAPI {
		t.Errorf("16k: %v", err)
	}
	e, _ := NewBuilder(KindEasyFlash, "x")
	_ = e.Place(0, "romh", 0xB900, []byte{1}, "x")
	if err := e.PlaceEAPI(img); err == nil || codeOf(t, err) != CodeOverlap {
		t.Errorf("overlap: %v", err)
	}
}
