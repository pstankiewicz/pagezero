package templates_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"pagezero/internal/build"
	"pagezero/internal/build/builtin"
	"pagezero/internal/cart"
	"pagezero/internal/toolchain"
)

// buildCart builds the "cart" target of a template with the built-in tools
// only, and reads the image back.
func buildCart(t *testing.T, id string) (*build.Result, *cart.Cartridge) {
	t.Helper()
	p := create(t, id)
	res, err := build.Build(context.Background(), p, "cart",
		build.Options{Compilers: builtin.Compilers(), Programs: &toolchain.Programs{}})
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	if !res.OK || len(res.Diagnostics) != 0 {
		t.Fatalf("%s: build failed: %+v", id, res.Diagnostics)
	}
	raw, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cart.Read(raw)
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return res, c
}

// screen turns lower case letters and spaces into screen codes, like !scr.
func screen(s string) []byte {
	out := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'a' && c <= 'z' {
			out[i] = c - 'a' + 1
		} else {
			out[i] = c
		}
	}
	return out
}

func TestCart8KTemplate(t *testing.T) {
	res, c := buildCart(t, "cart-8k")
	if c.Hardware != cart.Generic || c.Exrom != 0 || c.Game != 1 || len(c.Chips) != 1 || c.Name != "cart" {
		t.Fatalf("cartridge: %+v", c)
	}
	if res.Size != 0x40+0x10+0x2000 || res.Banks != 1 {
		t.Fatalf("size %d banks %d", res.Size, res.Banks)
	}
	ch := c.Chips[0]
	if ch.Addr != 0x8000 || len(ch.Data) != 0x2000 {
		t.Fatalf("chip: $%04X, %d bytes", ch.Addr, len(ch.Data))
	}
	// Cold start vector at $8009, the same for warm start (jmp cold is later), CBM80.
	if ch.Data[0] != 0x09 || ch.Data[1] != 0x80 || !bytes.Equal(ch.Data[4:9], []byte{0xC3, 0xC2, 0xCD, 0x38, 0x30}) {
		t.Fatalf("start of ROM: % x", ch.Data[:12])
	}
	if ch.Data[9] != 0x78 { // sei
		t.Fatalf("cold start is $%02X, not sei", ch.Data[9])
	}
	i := bytes.Index(ch.Data, screen("hello from a cartridge"))
	if i < 0 {
		t.Fatal("the message is not in the ROM")
	}
	if ch.Data[i+22] != 0 {
		t.Fatal("the message is not zero terminated")
	}
	// The rest of the ROM is the fill.
	for _, b := range ch.Data[i+23:] {
		if b != 0xFF {
			t.Fatalf("data after the program is $%02X", b)
		}
	}
	// The warm start vector points at a jmp to the cold start.
	warm := int(ch.Data[2]) | int(ch.Data[3])<<8
	if warm < 0x8000 || ch.Data[warm-0x8000] != 0x4C || ch.Data[warm-0x8000+1] != 0x09 || ch.Data[warm-0x8000+2] != 0x80 {
		t.Fatalf("warm start $%04X: % x", warm, ch.Data[warm-0x8000:warm-0x8000+3])
	}
}

func TestCartEasyFlashTemplate(t *testing.T) {
	res, c := buildCart(t, "cart-easyflash")
	if c.Hardware != cart.EasyFlash || c.Exrom != 1 || c.Game != 0 || len(c.Chips) != 4 || res.Banks != 2 {
		t.Fatalf("cartridge: hw %d exrom %d game %d, %d chips, banks %d", c.Hardware, c.Exrom, c.Game, len(c.Chips), res.Banks)
	}
	type key struct{ bank, addr uint16 }
	chips := map[key]cart.Chip{}
	for _, ch := range c.Chips {
		if ch.Type != cart.Flash || len(ch.Data) != 0x2000 {
			t.Fatalf("chip %+v", ch.Addr)
		}
		chips[key{ch.Bank, ch.Addr}] = ch
	}
	lo0, hi0 := chips[key{0, 0x8000}].Data, chips[key{0, 0xA000}].Data
	lo1, hi1 := chips[key{1, 0x8000}].Data, chips[key{1, 0xA000}].Data
	if lo0 == nil || hi0 == nil || lo1 == nil || hi1 == nil {
		t.Fatalf("chips: %v", chips)
	}
	// Bank 0 ROML: a cold start vector, the CBM80 signature, the message.
	if lo0[0] != 0x09 || lo0[1] != 0x80 || !bytes.Equal(lo0[4:9], []byte{0xC3, 0xC2, 0xCD, 0x38, 0x30}) {
		t.Fatalf("bank 0 ROML: % x", lo0[:10])
	}
	if !bytes.Contains(lo0, screen("hello from easyflash")) {
		t.Fatal("message is missing")
	}
	// Bank 0 ROMH: the boot code at $E000 (sei, ldx #$ff, txs, cld) and the
	// vectors at the end: NMI and IRQ to the rti, reset to $E000.
	if !bytes.Equal(hi0[:5], []byte{0x78, 0xA2, 0xFF, 0x9A, 0xD8}) {
		t.Fatalf("boot code: % x", hi0[:8])
	}
	vec := hi0[0x1FFA:]
	if len(vec) != 6 || vec[2] != 0x00 || vec[3] != 0xE0 || vec[0] != vec[4] || vec[1] != vec[5] || vec[1] != 0xE0 {
		t.Fatalf("vectors % x", vec)
	}
	if nmi := (int(vec[0]) | int(vec[1])<<8) - 0xE000; nmi < 0 || nmi >= 0x2000 || hi0[nmi] != 0x40 {
		t.Fatalf("the NMI vector does not point at an rti")
	}
	// The jmp ($fffc) of the stub is in the boot code.
	if !bytes.Contains(hi0, []byte{0x6C, 0xFC, 0xFF}) {
		t.Fatal("the boot code does not end in jmp ($fffc)")
	}
	// Bank 1: the data file, then the fill.
	if string(lo1[:11]) != "BANK 1 DATA" || lo1[11] != 0xFF {
		t.Fatalf("bank 1 ROML: % x", lo1[:14])
	}
	for _, b := range hi1 {
		if b != 0xFF {
			t.Fatal("bank 1 ROMH is not erased")
		}
	}
}
