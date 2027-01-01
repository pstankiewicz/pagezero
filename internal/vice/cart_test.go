package vice

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"pagezero/internal/cart"
	"pagezero/internal/vice/binmon"
)

func TestArgsCart(t *testing.T) {
	c := Config{ConfirmOnExit: true, SoundDevice: "dummy"}
	got := c.args(4711, 0, Program{Path: "/my games/a.crt", Kind: KindCart})
	want := []string{
		"-binarymonitor", "-binarymonitoraddress", "ip4://127.0.0.1:4711",
		"-sounddev", "dummy",
		"-model", "c64", "+warp", "-raminitrandomchance", "0", "+autostart-warp",
	}
	want = append(want, cartWriteOffArgs...)
	want = append(want, "-cartcrt", "/my games/a.crt")
	if !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if slices.Contains(got, "-autostart") {
		t.Fatal("a cartridge is not autostarted")
	}
}

func TestProgramResolveCart(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "Game.CRT")
	got, err := (Program{Path: p}).resolve()
	if err != nil || got.Kind != KindCart {
		t.Fatalf("%+v %v", got, err)
	}
}

// marker is what the test cartridge writes to the screen: "HELLO" in screen codes.
var marker = []byte{0x08, 0x05, 0x0C, 0x0C, 0x0F}

// tinyCart is an 8K cartridge: the cold start vector, the CBM80 signature and
// a loop that copies the marker to $0400 and then spins.
func tinyCart(t *testing.T) []byte {
	t.Helper()
	code := []byte{
		0x09, 0x80, 0x09, 0x80, 0xC3, 0xC2, 0xCD, 0x38, 0x30, // vectors, CBM80
		0x78,       // $8009 sei
		0xA2, 0x00, // ldx #0
		0xBD, 0x1A, 0x80, // $800C lda $801A,x
		0x9D, 0x00, 0x04, // sta $0400,x
		0xE8,       // inx
		0xE0, 0x05, // cpx #5
		0xD0, 0xF5, // bne $800C
		0x4C, 0x17, 0x80, // $8017 jmp $8017
	}
	code = append(code, marker...) // $801A
	b, err := cart.NewBuilder(cart.Kind8K, "TINY")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Place(0, "", 0x8000, code, "tiny"); err != nil {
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
	return raw
}

// TestRealVICECartridge boots a tiny 8K cartridge in VICE (-cartcrt) and
// checks through the binary monitor that it wrote its marker to screen memory.
func TestRealVICECartridge(t *testing.T) {
	cfg := realConfig(t)
	path := filepath.Join(t.TempDir(), "tiny.crt")
	if err := os.WriteFile(path, tinyCart(t), 0o600); err != nil {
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
		got, err = s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0400, End: 0x0404})
		cancel()
		// A monitor command stops the emulation; it runs again after Resume.
		if err := s.Client().Resume(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err == nil && bytes.Equal(got, marker) {
			return
		}
		<-time.After(50 * time.Millisecond)
	}
	t.Fatalf("screen memory never held the marker: % x (last error %v)", got, err)
}
