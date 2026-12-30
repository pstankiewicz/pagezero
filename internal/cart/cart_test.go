package cart

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// pattern makes n bytes that differ from place to place.
func pattern(n, seed int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + seed + i>>13)
	}
	return b
}

func codeOf(t *testing.T, err error) Code {
	t.Helper()
	var ce *Error
	if !errors.As(err, &ce) {
		t.Fatalf("not a cart.Error: %v", err)
	}
	return ce.Code
}

// built places data at addr of each bank and returns the finished cartridge.
func built(t *testing.T, kind Kind, name string, banks map[int][]byte, addr int) *Cartridge {
	t.Helper()
	b, err := NewBuilder(kind, name)
	if err != nil {
		t.Fatal(err)
	}
	for bank, d := range banks {
		if err := b.Place(bank, "", addr, d, "x"); err != nil {
			t.Fatalf("bank %d: %v", bank, err)
		}
	}
	c, err := b.Cartridge()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRoundTripAllKinds(t *testing.T) {
	type tc struct {
		name  string
		build func(t *testing.T) *Cartridge
		chips int
	}
	ef := func(t *testing.T) *Cartridge {
		b, _ := NewBuilder(KindEasyFlash, "ef")
		if err := b.Place(0, "", 0x8000, pattern(16384, 1), "boot"); err != nil {
			t.Fatal(err)
		}
		if err := b.Place(1, "romh", 0xE000, pattern(100, 2), "hi"); err != nil {
			t.Fatal(err)
		}
		c, err := b.Cartridge()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	ultimax := func(t *testing.T) *Cartridge {
		b, _ := NewBuilder(KindUltimax, "u")
		_ = b.Place(0, "", 0x8000, pattern(100, 1), "lo")
		_ = b.Place(0, "romh", 0xFFF0, pattern(16, 1), "vec")
		c, err := b.Cartridge()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	cases := []tc{
		{"8k", func(t *testing.T) *Cartridge {
			return built(t, Kind8K, "a", map[int][]byte{0: pattern(8192, 1)}, 0x8000)
		}, 1},
		{"8k short", func(t *testing.T) *Cartridge { return built(t, Kind8K, "a", map[int][]byte{0: pattern(10, 1)}, 0x8000) }, 1},
		{"16k", func(t *testing.T) *Cartridge {
			return built(t, Kind16K, "", map[int][]byte{0: pattern(16384, 2)}, 0x8000)
		}, 1},
		{"ultimax", ultimax, 2},
		{"magic desk", func(t *testing.T) *Cartridge {
			return built(t, KindMagicDesk, "md", map[int][]byte{0: pattern(5, 1), 2: pattern(8192, 3)}, 0x8000)
		}, 4},
		{"ocean", func(t *testing.T) *Cartridge {
			return built(t, KindOcean, "o", map[int][]byte{0: pattern(5, 1), 20: pattern(8, 3)}, 0x8000)
		}, 32},
		{"easyflash", ef, 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cr := c.build(t)
			if len(cr.Chips) != c.chips {
				t.Fatalf("%d chips, want %d", len(cr.Chips), c.chips)
			}
			raw, err := Write(cr)
			if err != nil {
				t.Fatal(err)
			}
			back, err := Read(raw)
			if err != nil {
				t.Fatalf("read back: %v", err)
			}
			raw2, err := Write(back)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(raw, raw2) {
				t.Fatal("write, read, write changed the bytes")
			}
			if back.Hardware != cr.Hardware || back.Exrom != cr.Exrom || back.Game != cr.Game || back.Name != cr.Name {
				t.Fatalf("header: %+v vs %+v", back, cr)
			}
		})
	}
}

func TestHeaderBytes(t *testing.T) {
	c := built(t, Kind8K, "TEST8", map[int][]byte{0: pattern(8192, 1)}, 0x8000)
	raw, _ := Write(c)
	if len(raw) != 0x40+0x10+0x2000 {
		t.Fatalf("size %d", len(raw))
	}
	want := []byte("C64 CARTRIDGE   \x00\x00\x00\x40\x01\x00\x00\x00\x00\x01")
	if !bytes.Equal(raw[:26], want) {
		t.Fatalf("header % x", raw[:26])
	}
	if !bytes.Equal(raw[0x20:0x25], []byte("TEST8")) || raw[0x25] != 0 {
		t.Fatalf("name % x", raw[0x20:0x40])
	}
	chip := raw[0x40:0x50]
	if !bytes.Equal(chip, []byte("CHIP\x00\x00\x20\x10\x00\x00\x00\x00\x80\x00\x20\x00")) {
		t.Fatalf("chip header % x", chip)
	}
}

func TestPadding(t *testing.T) {
	c := built(t, Kind8K, "p", map[int][]byte{0: {1, 2, 3}}, 0x8100)
	d := c.Chips[0].Data
	if len(d) != 8192 || d[0] != 0xFF || d[0x100] != 1 || d[0x102] != 3 || d[0x103] != 0xFF {
		t.Fatal("padding or placement is wrong")
	}
}

func TestPlaceErrors(t *testing.T) {
	check := func(kind Kind, bank int, chip string, addr, n int, want Code) {
		t.Helper()
		b, err := NewBuilder(kind, "x")
		if err != nil {
			t.Fatal(err)
		}
		err = b.Place(bank, chip, addr, make([]byte, n), "x")
		if err == nil {
			t.Fatalf("%s bank %d %s $%04X %d bytes: accepted", kind, bank, chip, addr, n)
		}
		if got := codeOf(t, err); got != want {
			t.Fatalf("%s bank %d $%04X: %v, want %s", kind, bank, addr, err, want)
		}
	}
	check(Kind8K, 0, "", 0x8000, 8193, CodeOutside)
	check(Kind8K, 0, "", 0x7FFF, 1, CodeOutside)
	check(Kind8K, 0, "", 0xA000, 1, CodeOutside)
	check(Kind8K, 1, "", 0x8000, 1, CodeBank)
	check(Kind8K, 0, "romh", 0x8000, 1, CodeOutside)
	check(Kind16K, 0, "", 0x8000, 16385, CodeOutside)
	check(Kind16K, 0, "", 0xBFFF, 2, CodeOutside)
	check(KindUltimax, 0, "", 0x9FFF, 2, CodeOutside) // ROML does not run on into $A000
	check(KindUltimax, 0, "", 0xA000, 1, CodeOutside)
	check(KindUltimax, 0, "", 0xE000, 8193, CodeOutside)
	check(KindMagicDesk, 64, "", 0x8000, 1, CodeBank)
	check(KindMagicDesk, 0, "", 0x8000, 8193, CodeOutside) // one 8K chip per bank
	check(KindOcean, -1, "", 0x8000, 1, CodeBank)
	check(KindEasyFlash, 64, "", 0x8000, 1, CodeBank)
	check(KindEasyFlash, 0, "", 0xC000, 1, CodeOutside)
	check(KindEasyFlash, 0, "", 0x8000, 16385, CodeOutside)
	check(KindEasyFlash, 0, "", 0xE000, 8193, CodeOutside)
	check(KindEasyFlash, 0, "roml", 0xA000, 1, CodeOutside)

	b, _ := NewBuilder(Kind16K, "x")
	if err := b.Place(0, "", 0x8000, make([]byte, 100), "a"); err != nil {
		t.Fatal(err)
	}
	if err := b.Place(0, "", 0x8063, make([]byte, 2), "b"); err == nil || codeOf(t, err) != CodeOverlap {
		t.Fatalf("overlap: %v", err)
	}
	// The failed call changed nothing: the byte after the first input is free.
	if err := b.Place(0, "", 0x8064, []byte{9}, "c"); err != nil {
		t.Fatal(err)
	}
	// Different banks may use the same addresses.
	m, _ := NewBuilder(KindMagicDesk, "x")
	if err := m.Place(0, "", 0x8000, []byte{1}, "a"); err != nil {
		t.Fatal(err)
	}
	if err := m.Place(1, "", 0x8000, []byte{1}, "b"); err != nil {
		t.Fatal(err)
	}
	if len(m.Placements()) != 2 {
		t.Fatal("placements")
	}
}

func TestEasyFlashNeedsBoot(t *testing.T) {
	b, _ := NewBuilder(KindEasyFlash, "x")
	_ = b.Place(0, "", 0x8000, []byte{1}, "a")
	if _, err := b.Cartridge(); err == nil || codeOf(t, err) != CodeNoBoot {
		t.Fatalf("got %v", err)
	}
	b, _ = NewBuilder(KindEasyFlash, "x")
	_ = b.Place(1, "romh", 0xA000, []byte{1}, "a")
	if _, err := b.Cartridge(); err == nil || codeOf(t, err) != CodeNoBoot {
		t.Fatalf("bank 1 only: %v", err)
	}
	b, _ = NewBuilder(KindEasyFlash, "x")
	_ = b.Place(0, "", 0xE000, []byte{1}, "a") // the Ultimax alias is the same chip
	if _, err := b.Cartridge(); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyAndNames(t *testing.T) {
	b, _ := NewBuilder(Kind8K, "x")
	if _, err := b.Cartridge(); err == nil || codeOf(t, err) != CodeNoChips {
		t.Fatalf("empty: %v", err)
	}
	if _, err := NewBuilder(Kind8K, strings.Repeat("a", 33)); err == nil || codeOf(t, err) != CodeName {
		t.Fatalf("long name: %v", err)
	}
	if _, err := NewBuilder(Kind8K, "café"); err == nil {
		t.Fatal("non-ASCII name")
	}
	if _, err := NewBuilder(Kind8K, strings.Repeat("a", 32)); err != nil {
		t.Fatal(err)
	}
	if _, err := NewBuilder("tape", "x"); err == nil || codeOf(t, err) != CodeUnknownTyp {
		t.Fatalf("kind: %v", err)
	}
}

func TestReadRejects(t *testing.T) {
	good, _ := Write(built(t, Kind8K, "x", map[int][]byte{0: {1}}, 0x8000))
	mut := func(f func(b []byte)) []byte {
		b := append([]byte(nil), good...)
		f(b)
		return b
	}
	cases := []struct {
		name string
		data []byte
		want Code
	}{
		{"empty", nil, CodeSignature},
		{"text", []byte("hello hello hello hello hello hello hello hello hello hello hello hello"), CodeSignature},
		{"cut header", good[:0x30], CodeTruncated},
		{"cut chip", good[:len(good)-1], CodeTruncated},
		{"cut chip header", good[:0x45], CodeTruncated},
		{"header length", mut(func(b []byte) { b[0x13] = 0x10 }), CodeHeader},
		{"header length huge", mut(func(b []byte) { b[0x10] = 0xFF }), CodeHeader},
		{"version", mut(func(b []byte) { b[0x14] = 2 }), CodeHeader},
		{"hardware", mut(func(b []byte) { b[0x17] = 99 }), CodeHardware},
		{"mode", mut(func(b []byte) { b[0x18] = 1 }), CodeMode},
		{"name control", mut(func(b []byte) { b[0x20] = 7 }), CodeName},
		{"chip length", mut(func(b []byte) { b[0x47] = 0x11 }), CodeChip},
		{"chip size", mut(func(b []byte) { b[0x4F] = 0x10 }), CodeChip},
		{"chip address", mut(func(b []byte) { b[0x4C] = 0xA0 }), CodeSize},
		{"chip type RAM", mut(func(b []byte) { b[0x49] = 1 }), CodeChip},
		{"bank", mut(func(b []byte) { b[0x4B] = 1 }), CodeBank},
		{"trailing", append(append([]byte(nil), good...), 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16), CodeTrailing},
		{"no chips", good[:0x40], CodeNoChips},
		{"too big", make([]byte, MaxFileSize+1), CodeTooBig},
	}
	for _, c := range cases {
		_, err := Read(c.data)
		if err == nil {
			t.Errorf("%s: accepted", c.name)
			continue
		}
		if got := codeOf(t, err); got != c.want {
			t.Errorf("%s: %v (%s), want %s", c.name, err, got, c.want)
		}
	}
	if _, err := Read(good); err != nil {
		t.Fatal(err)
	}
}

func TestReadChipLimits(t *testing.T) {
	// Many tiny chip packets: capped, never a slow path.
	raw, _ := Write(built(t, Kind8K, "x", map[int][]byte{0: {1}}, 0x8000))
	head := raw[:0x40]
	for i := 0; i < MaxChips+1; i++ {
		head = append(head, "CHIP\x00\x00\x00\x10\x00\x00\x00\x00\x80\x00\x00\x00"...)
	}
	if _, err := Read(head); err == nil {
		t.Fatal("accepted")
	}
}

func TestValidateLayouts(t *testing.T) {
	chip := func(bank, addr, n int) Chip {
		return Chip{Bank: uint16(bank), Addr: uint16(addr), Data: make([]byte, n)}
	}
	bad := []struct {
		name string
		c    Cartridge
		want Code
	}{
		{"16k chips overlap", Cartridge{Exrom: 0, Game: 0, Chips: []Chip{chip(0, 0x8000, 0x4000), chip(0, 0xA000, 0x2000)}}, CodeDuplicate},
		{"normal bank 1", Cartridge{Exrom: 0, Game: 1, Chips: []Chip{chip(1, 0x8000, 0x2000)}}, CodeBank},
		{"8k wrong addr", Cartridge{Exrom: 0, Game: 1, Chips: []Chip{chip(0, 0xA000, 0x2000)}}, CodeSize},
		{"ultimax at a000", Cartridge{Exrom: 1, Game: 0, Chips: []Chip{chip(0, 0xA000, 0x2000)}}, CodeAddress},
		{"ultimax e000 f000", Cartridge{Exrom: 1, Game: 0, Chips: []Chip{chip(0, 0xE000, 0x2000), chip(0, 0xF000, 0x1000)}}, CodeDuplicate},
		{"both lines high", Cartridge{Exrom: 1, Game: 1, Chips: []Chip{chip(0, 0x8000, 0x2000)}}, CodeMode},
		{"md 3 banks", Cartridge{Hardware: MagicDesk, Exrom: 0, Game: 1, Chips: []Chip{chip(0, 0x8000, 0x2000), chip(1, 0x8000, 0x2000), chip(2, 0x8000, 0x2000)}}, CodeBankCount},
		{"md gap", Cartridge{Hardware: MagicDesk, Exrom: 0, Game: 1, Chips: []Chip{chip(0, 0x8000, 0x2000), chip(2, 0x8000, 0x2000)}}, CodeMissing},
		{"md dup", Cartridge{Hardware: MagicDesk, Exrom: 0, Game: 1, Chips: []Chip{chip(0, 0x8000, 0x2000), chip(0, 0x8000, 0x2000)}}, CodeDuplicate},
		{"md short chip", Cartridge{Hardware: MagicDesk, Exrom: 0, Game: 1, Chips: []Chip{chip(0, 0x8000, 0x1000)}}, CodeSize},
		{"ocean 2 banks", Cartridge{Hardware: Ocean, Chips: []Chip{chip(0, 0x8000, 0x2000), chip(1, 0x8000, 0x2000)}}, CodeBankCount},
		{"ef bank 64", Cartridge{Hardware: EasyFlash, Exrom: 1, Chips: []Chip{chip(64, 0x8000, 0x2000)}}, CodeBank},
		{"ef dup", Cartridge{Hardware: EasyFlash, Exrom: 1, Chips: []Chip{chip(0, 0xA000, 0x2000), chip(0, 0xE000, 0x2000)}}, CodeDuplicate},
		{"ef addr", Cartridge{Hardware: EasyFlash, Exrom: 1, Chips: []Chip{chip(0, 0x9000, 0x2000)}}, CodeAddress},
		{"ef mode", Cartridge{Hardware: EasyFlash, Exrom: 0, Game: 1, Chips: []Chip{chip(0, 0x8000, 0x2000)}}, CodeMode},
	}
	for _, b := range bad {
		err := b.c.Validate()
		if err == nil {
			t.Errorf("%s: accepted", b.name)
		} else if got := codeOf(t, err); got != b.want {
			t.Errorf("%s: %v, want %s", b.name, err, got)
		}
	}
	// Ocean 32 banks: banks 16 to 31 at $A000, as cartconv writes them.
	var o Cartridge
	o.Hardware = Ocean
	for i := 0; i < 32; i++ {
		a := 0x8000
		if i >= 16 {
			a = 0xA000
		}
		o.Chips = append(o.Chips, chip(i, a, 0x2000))
	}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	o.Chips[20].Addr = 0x8000
	if err := o.Validate(); err == nil {
		t.Fatal("ocean 256K with a bank at the wrong address")
	}
}

func FuzzRead(f *testing.F) {
	raw, _ := Write(&Cartridge{Hardware: Generic, Exrom: 0, Game: 1, Name: "x", Chips: []Chip{{Addr: 0x8000, Data: make([]byte, 0x2000)}}})
	f.Add(raw)
	f.Add(raw[:0x50])
	f.Add([]byte("C64 CARTRIDGE   "))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := Read(data)
		if err != nil {
			return
		}
		out, err := Write(c)
		if err != nil {
			t.Fatalf("read accepted what write refuses: %v", err)
		}
		if len(out) > MaxFileSize {
			t.Fatal("too big")
		}
	})
}

// TestAgainstCartconv writes the same data with VICE's cartconv and with us
// and compares the files byte for byte. Opt in with PAGEZERO_VICE_TESTS=1;
// cartconv must be installed.
func TestAgainstCartconv(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to compare with cartconv")
	}
	exe, err := exec.LookPath("cartconv")
	if err != nil {
		t.Skip("cartconv is not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command(exe, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("cartconv %v: %v\n%s", args, err, out)
		}
		return out
	}
	type tc struct {
		name  string
		kind  Kind
		ctype string
		size  int
	}
	cases := []tc{
		{"8k", Kind8K, "normal", 8192},
		{"16k", Kind16K, "normal", 16384},
		{"ultimax 8k", KindUltimax, "ulti", 8192},
		{"ultimax 16k", KindUltimax, "ulti", 16384},
		{"magic desk 32k", KindMagicDesk, "md", 32768},
		{"magic desk 128k", KindMagicDesk, "md", 131072},
		{"magic desk 512k", KindMagicDesk, "md", 524288},
		{"ocean 128k", KindOcean, "ocean", 131072},
		{"ocean 256k", KindOcean, "ocean", 262144},
		{"ocean 512k", KindOcean, "ocean", 524288},
		{"easyflash", KindEasyFlash, "easy", 1 << 20},
		{"dinamic", KindDinamic, "din", 131072},
		{"funplay", KindFunplay, "fp", 131072},
		{"gmod2", KindGMod2, "gmod2", 524288},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bin := pattern(c.size, len(c.name))
			in := filepath.Join(dir, "in.bin")
			if err := os.WriteFile(in, bin, 0o644); err != nil {
				t.Fatal(err)
			}
			ref := filepath.Join(dir, "ref.crt")
			run("-q", "-t", c.ctype, "-i", in, "-o", ref, "-n", "PZ TEST")
			want, err := os.ReadFile(ref)
			if err != nil {
				t.Fatal(err)
			}

			b, err := NewBuilder(c.kind, "PZ TEST")
			if err != nil {
				t.Fatal(err)
			}
			switch c.kind {
			case Kind8K, Kind16K:
				err = b.Place(0, "", 0x8000, bin, "all")
			case KindUltimax:
				if len(bin) == 8192 {
					err = b.Place(0, "", 0xE000, bin, "all")
				} else if err = b.Place(0, "", 0x8000, bin[:8192], "lo"); err == nil {
					err = b.Place(0, "", 0xE000, bin[8192:], "hi")
				}
			case KindEasyFlash:
				for bank := 0; bank < 64 && err == nil; bank++ {
					err = b.Place(bank, "", 0x8000, bin[bank*16384:(bank+1)*16384], "bank")
				}
			default:
				for bank := 0; bank < len(bin)/8192 && err == nil; bank++ {
					addr := 0x8000
					if c.kind == KindOcean && len(bin) == 262144 && bank >= 16 {
						addr = 0xA000
					}
					err = b.Place(bank, "", addr, bin[bank*8192:(bank+1)*8192], "bank")
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			cr, err := b.Cartridge()
			if err != nil {
				t.Fatal(err)
			}
			got, err := Write(cr)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("differs from cartconv: %d bytes against %d", len(got), len(want))
			}
			// We read cartconv's file, and cartconv accepts ours.
			if _, err := Read(want); err != nil {
				t.Fatalf("we cannot read cartconv's file: %v", err)
			}
			ours := filepath.Join(dir, "ours.crt")
			if err := os.WriteFile(ours, got, 0o644); err != nil {
				t.Fatal(err)
			}
			run("-c", ours)
		})
	}
}

func TestPlaceSpread(t *testing.T) {
	data := make([]byte, 2*BankSize+100)
	for i := range data {
		data[i] = byte(i%250) + 1
	}
	b, _ := NewBuilder(KindEasyFlash, "x")
	if err := b.PlaceSpread(1, "", data, "game"); err != nil {
		t.Fatal(err)
	}
	pl := b.Placements()
	if len(pl) != 3 || pl[0].Bank != 1 || pl[2].Bank != 3 || pl[2].Start != 0x8000 || pl[2].End != 0x8000+100 || pl[1].End != 0xA000 {
		t.Fatalf("placements: %+v", pl)
	}
	for i := 0; i < 3; i++ {
		got := b.buf(1+i, 0).data
		want := data[i*BankSize : min(len(data), (i+1)*BankSize)]
		if !bytes.Equal(got[:len(want)], want) {
			t.Fatalf("bank %d differs", 1+i)
		}
	}
	if b.buf(3, 0).data[100] != Fill {
		t.Error("rest of the last bank is not the fill")
	}
	// romh spread; an exact multiple takes whole banks and no more.
	b, _ = NewBuilder(KindEasyFlash, "x")
	if err := b.PlaceSpread(0, "romh", make([]byte, 2*BankSize), "h"); err != nil {
		t.Fatal(err)
	}
	if pl := b.Placements(); len(pl) != 2 || pl[1].Bank != 1 || pl[1].Start != 0xA000 {
		t.Fatalf("romh: %+v", pl)
	}
	// Empty data places nothing.
	if err := b.PlaceSpread(5, "", nil, "e"); err != nil || len(b.Placements()) != 2 {
		t.Fatalf("empty: %v", err)
	}
}

func TestPlaceSpreadErrors(t *testing.T) {
	b, _ := NewBuilder(KindMagicDesk, "x")
	// Past the last bank (64 banks): nothing is placed.
	if err := b.PlaceSpread(62, "", make([]byte, 2*BankSize+1), "a"); err == nil || codeOf(t, err) != CodeBank {
		t.Fatalf("past the end: %v", err)
	}
	if len(b.Placements()) != 0 || len(b.chips) != 0 {
		t.Fatal("a failed spread changed the builder")
	}
	if err := b.PlaceSpread(62, "", make([]byte, 2*BankSize), "a"); err != nil {
		t.Fatalf("exactly to the last bank: %v", err)
	}
	if err := b.PlaceSpread(64, "", []byte{1}, "a"); err == nil || codeOf(t, err) != CodeBank {
		t.Fatalf("bank 64: %v", err)
	}
	if err := b.PlaceSpread(0, "romh", []byte{1}, "a"); err == nil || codeOf(t, err) != CodeOutside {
		t.Fatalf("romh: %v", err)
	}
	// Overlap in the second bank leaves the first untouched.
	b, _ = NewBuilder(KindMagicDesk, "x")
	if err := b.Place(1, "", 0x8010, []byte{9}, "other"); err != nil {
		t.Fatal(err)
	}
	if err := b.PlaceSpread(0, "", make([]byte, BankSize+0x20), "s"); err == nil || codeOf(t, err) != CodeOverlap {
		t.Fatalf("overlap: %v", err)
	}
	if len(b.Placements()) != 1 || b.chips[chipKey{0, 0}] != nil {
		t.Fatal("a failed spread changed the builder")
	}
	// A piece that stops short of the other input is fine.
	if err := b.PlaceSpread(0, "", make([]byte, BankSize+0x10), "s"); err != nil {
		t.Fatalf("no overlap: %v", err)
	}
}

func TestCapacity(t *testing.T) {
	for _, c := range []struct {
		k    Kind
		chip string
		want int
	}{
		{Kind8K, "", BankSize}, {Kind16K, "roml", 2 * BankSize}, {Kind16K, "romh", BankSize},
		{KindEasyFlash, "", 2 * BankSize}, {KindMagicDesk, "roml", BankSize}, {KindMagicDesk, "romh", 0}, {"nope", "", 0},
	} {
		if got := Capacity(c.k, c.chip); got != c.want {
			t.Errorf("Capacity(%s, %q) = %d, want %d", c.k, c.chip, got, c.want)
		}
	}
}
