package vice

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/cart"
	"pagezero/internal/vice/binmon"
)

// bootCode8K is the 8K-mode start of tinyCart: vectors, CBM80, and a loop
// that copies marker to $0400 and spins.
func bootCode8K() []byte {
	code := []byte{
		0x09, 0x80, 0x09, 0x80, 0xC3, 0xC2, 0xCD, 0x38, 0x30,
		0x78, 0xA2, 0x00, 0xBD, 0x1A, 0x80, 0x9D, 0x00, 0x04, 0xE8, 0xE0, 0x05, 0xD0, 0xF5,
		0x4C, 0x17, 0x80,
	}
	return append(code, marker...)
}

// waitMarker runs a cartridge image in VICE and waits until $0400 holds want.
func waitMarker(t *testing.T, raw []byte, want []byte) {
	t.Helper()
	cfg := realConfig(t)
	path := filepath.Join(t.TempDir(), "t.crt")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Launch(context.Background(), cfg, Program{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	deadline := time.Now().Add(40 * time.Second)
	var got []byte
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		got, err = s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0400, End: uint16(0x0400 + len(want) - 1)})
		cancel()
		if err := s.Client().Resume(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err == nil && bytes.Equal(got, want) {
			return
		}
		<-time.After(50 * time.Millisecond)
	}
	t.Fatalf("$0400 never held % x: % x (last error %v)", want, got, err)
}

// TestRealVICECartTypes starts the new hardware types: the image is built with
// the builder, VICE attaches it, and the code of bank 0 writes a marker.
func TestRealVICECartTypes(t *testing.T) {
	for _, k := range []cart.Kind{cart.KindDinamic, cart.KindFunplay, cart.KindGMod2} {
		t.Run(string(k), func(t *testing.T) {
			b, err := cart.NewBuilder(k, "PZ TEST")
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Place(0, "", 0x8000, bootCode8K(), "boot"); err != nil {
				t.Fatal(err)
			}
			c, err := b.Cartridge()
			if err != nil {
				t.Fatal(err)
			}
			raw, err := cart.Write(c)
			if err != nil {
				t.Fatal(err)
			}
			waitMarker(t, raw, marker)
		})
	}
}

// TestRealVICEEasyFlashEAPI boots an EasyFlash image with a synthetic EAPI
// stand-in. The boot code in ROMH of bank 0 (Ultimax mode, reset vector at
// $FFFC) copies the first four bytes it sees at $F800, where the Ultimax view
// shows the EAPI at $B800 of ROMH, to $0400.
func TestRealVICEEasyFlashEAPI(t *testing.T) {
	boot := []byte{
		0x78,       // $E000 sei
		0xA2, 0x00, // ldx #0
		0xBD, 0x00, 0xF8, // $E003 lda $F800,x
		0x9D, 0x00, 0x04, // sta $0400,x
		0xE8,       // inx
		0xE0, 0x04, // cpx #4
		0xD0, 0xF5, // bne $E003
		0x4C, 0x0E, 0xE0, // $E00E jmp $E00E
	}
	image := make([]byte, cart.EAPISize)
	copy(image, "eapi")
	b, err := cart.NewBuilder(cart.KindEasyFlash, "PZ EAPI")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.PlaceEAPI(image); err != nil {
		t.Fatal(err)
	}
	if err := b.Place(0, "romh", 0xE000, boot, "boot"); err != nil {
		t.Fatal(err)
	}
	if err := b.Place(0, "romh", 0xFFFA, []byte{0x00, 0xE0, 0x00, 0xE0, 0x00, 0xE0}, "vectors"); err != nil {
		t.Fatal(err)
	}
	c, err := b.Cartridge()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := cart.Write(c)
	if err != nil {
		t.Fatal(err)
	}
	waitMarker(t, raw, []byte("eapi"))
}
