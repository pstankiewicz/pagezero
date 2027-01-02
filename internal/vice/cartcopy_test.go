package vice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pagezero/internal/cart"
)

func TestArgsCartWriteOff(t *testing.T) {
	for _, p := range []Program{{}, {Path: "/x/a.crt", Kind: KindCart}, {Path: "/x/a.prg", Kind: KindPRG}} {
		got := (Config{}).args(1, 0, p)
		if p.Kind != KindCart {
			if slices.Contains(got, "+easyflashcrtwrite") {
				t.Fatalf("%v: write-off without a cartridge: %q", p, got)
			}
			continue
		}
		for _, o := range []string{"+easyflashcrtwrite", "+megabytercrtwrite", "+gmod2flashwrite", "+gmod3flashwrite"} {
			if !slices.Contains(got, o) {
				t.Fatalf("%v: no %s in %q", p, o, got)
			}
		}
		if p.Kind == KindCart && got[len(got)-2] != "-cartcrt" {
			t.Fatalf("cartridge not last: %q", got)
		}
	}
	ext := (Config{Cartridge: Cartridge{Path: "/x/s.crt"}}).args(1, 0, Program{})
	if !slices.Contains(ext, "+easyflashcrtwrite") {
		t.Fatalf("extension cartridge: %q", ext)
	}
}

func TestCartCopies(t *testing.T) {
	dir := t.TempDir()
	crt := filepath.Join(dir, "game.crt")
	ext := filepath.Join(dir, "ext.crt")
	for _, f := range []string{crt, ext} {
		if err := os.WriteFile(f, []byte("C64 CARTRIDGE data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, prog, dirs, err := cartCopies(Config{Cartridge: Cartridge{Path: ext}}, Program{Path: crt, Kind: KindCart})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, d := range dirs {
			os.RemoveAll(d)
		}
	}()
	if len(dirs) != 2 || prog.Path == crt || cfg.Cartridge.Path == ext {
		t.Fatalf("not copied: %q %q %q", dirs, prog.Path, cfg.Cartridge.Path)
	}
	if filepath.Base(prog.Path) != "game.crt" {
		t.Fatalf("name: %q", prog.Path)
	}
	if b, err := os.ReadFile(prog.Path); err != nil || string(b) != "C64 CARTRIDGE data" {
		t.Fatalf("content: %q %v", b, err)
	}
	// a PRG is not copied
	_, p2, d2, err := cartCopies(Config{}, Program{Path: "/x/a.prg", Kind: KindPRG})
	if err != nil || len(d2) != 0 || p2.Path != "/x/a.prg" {
		t.Fatalf("prg: %v %q %v", d2, p2.Path, err)
	}
	// a missing cartridge program is an error
	if _, _, _, err := cartCopies(Config{}, Program{Path: filepath.Join(dir, "no.crt"), Kind: KindCart}); err == nil {
		t.Fatal("missing file accepted")
	}
}

// TestRealVICECartridgeUntouched runs an EasyFlash image and stops VICE: the
// file must be the same bytes afterwards (VICE rewrites such an image when it
// ends unless told not to, and PageZero runs a copy).
func TestRealVICECartridgeUntouched(t *testing.T) {
	cfg := realConfig(t)
	b, err := cart.NewBuilder(cart.KindEasyFlash, "KEEPME")
	if err != nil {
		t.Fatal(err)
	}
	code := bytes.Repeat([]byte{0xEA}, 64)
	for bank := 0; bank < 4; bank++ {
		if err := b.Place(bank, "roml", 0x8000, append([]byte{byte(bank)}, code...), "bank"); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Place(0, "romh", 0xA000, code, "boot"); err != nil {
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
	path := filepath.Join(t.TempDir(), "ef.crt")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	before := sha256.Sum256(raw)
	s, err := Launch(context.Background(), cfg, Program{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Stop(); err != nil {
		t.Logf("stop: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(after) != before {
		t.Fatalf("the image changed: %d bytes before, %d after", len(raw), len(after))
	}
}
