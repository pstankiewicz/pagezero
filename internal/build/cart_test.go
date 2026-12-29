package build

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/cart"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// Cartridge targets: the .crt image is written by the built-in writer, the
// programs by zpasm, so nothing external is needed.

const cartRom8 = `        * = $8000
        !word cold, cold
        !byte $c3, $c2, $cd, $38, $30
cold    sei
        lda #1
        sta $0400
spin    jmp spin
`

func cartOpts() Options {
	return Options{Settings: settings.Default(), Programs: &toolchain.Programs{}}
}

func buildCartTarget(t *testing.T, p *project.Project, name string) *Result {
	t.Helper()
	res, err := Build(context.Background(), p, name, cartOpts())
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestBuildCart8K(t *testing.T) {
	p := newProject(t, `
[[targets]]
name = "rom"
assembler = "zpasm"
output = "build/rom.prg"
sources = ["src/rom.asm"]

[[targets]]
name = "cart"
output = "build/game.crt"
cart_name = "TEST"
chips = [{ target = "rom" }]
`, map[string]string{"src/rom.asm": cartRom8})
	res := buildCartTarget(t, p, "cart")
	if !res.OK || res.Language != project.LangCart || res.Tool != "cart" || filepath.Base(res.Output) != "game.crt" {
		t.Fatalf("result: %+v", res)
	}
	if res.Size != 0x40+0x10+0x2000 || res.Banks != 1 || res.Cart == nil || res.Cart.Kind != cart.Kind8K {
		t.Fatalf("size %d banks %d cart %+v", res.Size, res.Banks, res.Cart)
	}
	// The debug information of the program, at the addresses it sits at:
	// the line of "cold" (sei, $8009) is line 4 of src/rom.asm.
	if res.Debug == nil {
		t.Fatal("no debug info")
	}
	if l, ok := res.Debug.LineAt(0x8009); !ok || l.File != "src/rom.asm" || l.Line != 4 {
		t.Fatalf("LineAt($8009) = %+v %v", l, ok)
	}
	if rs := res.Debug.AddrsOf("src/rom.asm", 4); len(rs) != 1 || rs[0].Start != 0x8009 {
		t.Fatalf("AddrsOf = %+v", rs)
	}
	raw, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cart.Read(raw)
	if err != nil {
		t.Fatal(err)
	}
	if c.Hardware != cart.Generic || c.Exrom != 0 || c.Game != 1 || c.Name != "TEST" || len(c.Chips) != 1 {
		t.Fatalf("cartridge: %+v", c)
	}
	d := c.Chips[0].Data
	wantHead := []byte{0x09, 0x80, 0x09, 0x80, 0xc3, 0xc2, 0xcd, 0x38, 0x30, // vectors and CBM80
		0x78, 0xa9, 1, 0x8d, 0x00, 0x04, 0x4c, 0x0f, 0x80} // sei; lda #1; sta $0400; jmp $800f
	if !bytes.Equal(d[:len(wantHead)], wantHead) {
		t.Fatalf("ROM starts % x\nwant        % x", d[:len(wantHead)], wantHead)
	}
	for i, b := range d[len(wantHead):] {
		if b != 0xFF {
			t.Fatalf("byte %d after the program is $%02X, not the fill", i, b)
		}
	}
	if len(res.Cart.Placements) != 1 || res.Cart.Placements[0].Start != 0x8000 || res.Cart.Placements[0].End != 0x8000+len(wantHead) || res.Cart.Placements[0].Name != "rom" {
		t.Fatalf("placements: %+v", res.Cart.Placements)
	}
	// No temporary file is left behind.
	entries, _ := os.ReadDir(filepath.Dir(res.Output))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("leftover %s", e.Name())
		}
	}
}

func TestBuildCartDefaultsAndRawFiles(t *testing.T) {
	// A .crt output makes it a cartridge; raw files go to the start of their chip.
	p := newProject(t, `
[[targets]]
name = "k"
output = "build/k.CRT"
cart_type = "16k"
chips = [
  { path = "data/lo.bin" },
  { chip = "romh", path = "data/hi.bin" },
  { path = "data/mid.bin", address = 0x9000 },
  { path = "data/p.prg" },
]
`, map[string]string{
		"data/lo.bin":  "LO",
		"data/hi.bin":  "HI",
		"data/mid.bin": "MID",
		"data/p.prg":   "\x00\xB0PRG", // load address $B000
	})
	res := buildCartTarget(t, p, "k")
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	c, err := cart.Read(mustRead(t, res.Output))
	if err != nil {
		t.Fatal(err)
	}
	if c.Exrom != 0 || c.Game != 0 || c.Name != "k" || len(c.Chips) != 1 || len(c.Chips[0].Data) != 0x4000 {
		t.Fatalf("cartridge: %+v", c)
	}
	d := c.Chips[0].Data
	at := func(off int, s string) {
		t.Helper()
		if string(d[off:off+len(s)]) != s {
			t.Errorf("offset $%04X: %q, want %q", off, d[off:off+len(s)], s)
		}
	}
	at(0, "LO")
	at(0x2000, "HI")
	at(0x1000, "MID")
	at(0x3000, "PRG")
	if d[2] != 0xFF || d[0x2002] != 0xFF {
		t.Error("fill")
	}
}

func TestBuildCartEasyFlashTwoBanks(t *testing.T) {
	p := newProject(t, `
[[targets]]
name = "boot"
assembler = "zpasm"
output = "build/boot.prg"
sources = ["src/boot.asm"]

[[targets]]
name = "ef"
language = "cart"
cart_type = "easyflash"
chips = [
  { target = "boot" },
  { bank = 1, path = "data/b1.bin" },
  { bank = 1, chip = "romh", path = "data/b1h.bin" },
]
`, map[string]string{
		"src/boot.asm": "        * = $e000\n        !byte 1,2,3\n        * = $fffa\n        !word $e000,$e000,$e000\n",
		"data/b1.bin":  "bank1-lo",
		"data/b1h.bin": "bank1-hi",
	})
	res := buildCartTarget(t, p, "ef")
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	c, err := cart.Read(mustRead(t, res.Output))
	if err != nil {
		t.Fatal(err)
	}
	if c.Hardware != cart.EasyFlash || c.Exrom != 1 || c.Game != 0 || len(c.Chips) != 4 || res.Banks != 2 {
		t.Fatalf("cartridge: %+v banks %d", c, res.Banks)
	}
	chip := func(bank uint16, addr uint16) cart.Chip {
		for _, ch := range c.Chips {
			if ch.Bank == bank && ch.Addr == addr {
				return ch
			}
		}
		t.Fatalf("no chip bank %d $%04X", bank, addr)
		return cart.Chip{}
	}
	hi0 := chip(0, 0xA000)
	if hi0.Type != cart.Flash || !bytes.Equal(hi0.Data[:3], []byte{1, 2, 3}) {
		t.Fatalf("bank 0 ROMH: type %d % x", hi0.Type, hi0.Data[:4])
	}
	// The vectors at $FFFA are the last six bytes of the chip.
	if !bytes.Equal(hi0.Data[0x1FFA:], []byte{0, 0xe0, 0, 0xe0, 0, 0xe0}) {
		t.Fatalf("vectors % x", hi0.Data[0x1FFA:])
	}
	if string(chip(1, 0x8000).Data[:8]) != "bank1-lo" || string(chip(1, 0xA000).Data[:8]) != "bank1-hi" {
		t.Fatal("bank 1")
	}
	if chip(0, 0x8000).Data[0] != 0xFF {
		t.Fatal("bank 0 ROML is not erased")
	}
}

func diagKeys(res *Result) []string {
	var out []string
	for _, d := range res.Diagnostics {
		out = append(out, d.Key+"|"+d.Arg)
	}
	return out
}

func TestBuildCartErrors(t *testing.T) {
	cases := []struct {
		name  string
		toml  string
		files map[string]string
		key   string
		arg   string
	}{
		{"overlap", `cart_type = "16k"
chips = [{ path = "a.bin" }, { path = "b.bin", address = 0x8001 }]`, map[string]string{"a.bin": "abc", "b.bin": "x"}, "crt_overlap", "b.bin: bank 0, $8001"},
		{"outside", `cart_type = "8k"
chips = [{ path = "a.bin", address = 0xC000 }]`, map[string]string{"a.bin": "abc"}, "crt_outside", "a.bin: $C000"},
		{"too big", `cart_type = "8k"
chips = [{ path = "a.bin" }]`, map[string]string{"a.bin": strings.Repeat("x", 8193)}, "crt_outside", "a.bin: $8000, 8193 bytes"},
		{"short prg", `chips = [{ path = "a.prg" }]`, map[string]string{"a.prg": "x"}, KeyCartShort, "a.prg"},
		{"missing file", `chips = [{ path = "nope.bin" }]`, map[string]string{}, KeyCartRead, "nope.bin: "},
		{"no boot", `cart_type = "easyflash"
chips = [{ path = "a.bin" }]`, map[string]string{"a.bin": "abc"}, "crt_no_boot", "cart"},
		{"wrong chip", `cart_type = "16k"
chips = [{ chip = "romh", path = "a.bin", address = 0x8000 }]`, map[string]string{"a.bin": "abc"}, "crt_outside", "a.bin: $8000 is not in romh"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := newProject(t, "[[targets]]\nname = \"cart\"\nlanguage = \"cart\"\n"+c.toml+"\n", c.files)
			// The last good image must survive a failed build (B47-R1).
			if err := os.MkdirAll(filepath.Join(p.Root, "build"), 0o755); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(p.Root, "build", "cart.crt")
			if err := os.WriteFile(out, []byte("old"), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err := Build(context.Background(), p, "cart", cartOpts())
			if err != nil {
				t.Fatal(err)
			}
			if res.OK || !res.HasErrors() {
				t.Fatalf("built: %+v", res)
			}
			found := false
			for _, d := range res.Diagnostics {
				if d.Key == c.key && strings.HasPrefix(d.Arg, c.arg) && d.Message != "" {
					found = true
				}
			}
			if !found {
				t.Fatalf("want key %q arg %q, got %v", c.key, c.arg, diagKeys(res))
			}
			if b, err := os.ReadFile(out); err != nil || string(b) != "old" {
				t.Fatalf("the old image was not kept: %q, %v", b, err)
			}
		})
	}
}

func TestBuildCartProgramFailure(t *testing.T) {
	p := newProject(t, `
[[targets]]
name = "rom"
assembler = "zpasm"
sources = ["rom.asm"]
[[targets]]
name = "cart"
language = "cart"
chips = [{ target = "rom" }]
`, map[string]string{"rom.asm": "        * = $8000\n        bogus_opcode #1\n"})
	res := buildCartTarget(t, p, "cart")
	if res.OK || !res.HasErrors() {
		t.Fatalf("%+v", res)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "cart.crt")); err == nil {
		t.Fatal("an image was written")
	}
}

func TestBuildCartOneProgramTwice(t *testing.T) {
	p := newProject(t, `
[[targets]]
name = "rom"
assembler = "zpasm"
sources = ["rom.asm"]
[[targets]]
name = "cart"
language = "cart"
cart_type = "magic-desk"
chips = [{ target = "rom" }, { target = "rom", bank = 1 }, { target = "rom", bank = 2, address = 0x8100 }]
`, map[string]string{"rom.asm": "        * = $8000\n        !byte 7,8,9\n"})
	res := buildCartTarget(t, p, "cart")
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	c, err := cart.Read(mustRead(t, res.Output))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Chips) != 4 || c.Hardware != cart.MagicDesk || res.Banks != 3 {
		t.Fatalf("%d chips, banks %d", len(c.Chips), res.Banks)
	}
	if !bytes.Equal(c.Chips[1].Data[:3], []byte{7, 8, 9}) || !bytes.Equal(c.Chips[2].Data[0x100:0x103], []byte{7, 8, 9}) || c.Chips[3].Data[0] != 0xFF {
		t.Fatal("bank contents")
	}
}

func TestBuildCartSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	const toml = "[[targets]]\nname = \"cart\"\nlanguage = \"cart\"\nchips = [{ path = \"data/a.bin\" }]\n"
	t.Run("output", func(t *testing.T) {
		p := newProject(t, toml, map[string]string{"data/a.bin": "x", "precious.txt": "keep"})
		if err := os.MkdirAll(filepath.Join(p.Root, "build"), 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(p.Root, "precious.txt")
		if err := os.Symlink(target, filepath.Join(p.Root, "build", "cart.crt")); err != nil {
			t.Fatal(err)
		}
		_, err := Build(context.Background(), p, "cart", cartOpts())
		if err == nil || !strings.Contains(err.Error(), "cart.crt is a symbolic link") {
			t.Fatalf("err = %v", err)
		}
		if b, _ := os.ReadFile(target); string(b) != "keep" {
			t.Fatalf("written through: %q", b)
		}
	})
	t.Run("input escape", func(t *testing.T) {
		p := newProject(t, toml, map[string]string{"data/a.bin": "x"})
		secret := filepath.Join(t.TempDir(), "secret")
		if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(p.Root, "data", "a.bin")
		_ = os.Remove(link)
		if err := os.Symlink(secret, link); err != nil {
			t.Fatal(err)
		}
		if _, err := Build(context.Background(), p, "cart", cartOpts()); err == nil || !strings.Contains(err.Error(), "outside the project folder") {
			t.Fatalf("err = %v", err)
		}
		if _, err := os.Stat(filepath.Join(p.Root, "build", "cart.crt")); err == nil {
			t.Fatal("an image was written")
		}
	})
	t.Run("output folder escape", func(t *testing.T) {
		p := newProject(t, toml, map[string]string{"data/a.bin": "x"})
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(p.Root, "build")); err != nil {
			t.Fatal(err)
		}
		if _, err := Build(context.Background(), p, "cart", cartOpts()); err == nil || !strings.Contains(err.Error(), "outside the project folder") {
			t.Fatalf("err = %v", err)
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Fatalf("wrote outside the project: %v", entries)
		}
	})
}

// B47-R1: a failed cartridge build keeps the last good image.
func TestBuildCartFailureKeepsOldImage(t *testing.T) {
	p := newProject(t, `
[[targets]]
name = "rom"
assembler = "zpasm"
sources = ["rom.asm"]
[[targets]]
name = "cart"
language = "cart"
chips = [{ target = "rom" }]
`, map[string]string{"rom.asm": "        * = $8000\n        bogus_opcode #1\n", "build/cart.crt": "OLD"})
	res := buildCartTarget(t, p, "cart")
	if res.OK {
		t.Fatalf("%+v", res)
	}
	b, err := os.ReadFile(filepath.Join(p.Root, "build", "cart.crt"))
	if err != nil || string(b) != "OLD" {
		t.Fatalf("old image lost: %q, %v", b, err)
	}
}

func TestBuildCartSliceAndSpread(t *testing.T) {
	game := make([]byte, 0x2000*2+500)
	for i := range game {
		game[i] = byte(i%251) + 1
	}
	prg := append([]byte{0x00, 0x40}, game...) // load address $4000
	p := newProject(t, `
[[targets]]
name = "cart"
output = "build/game.crt"
cart_type = "magic-desk"
chips = [
  { bank = 0, path = "data/boot.bin" },
  { bank = 1, path = "data/game.prg", spread = true },
  { bank = 5, path = "data/game.prg", offset = 100, length = 50, address = 0x8200 },
]
`, map[string]string{"data/boot.bin": "BOOT", "data/game.prg": string(prg)})
	res := buildCartTarget(t, p, "cart")
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	c, err := cart.Read(mustRead(t, res.Output))
	if err != nil {
		t.Fatal(err)
	}
	bank := func(n int) []byte {
		for _, ch := range c.Chips {
			if int(ch.Bank) == n {
				return ch.Data
			}
		}
		t.Fatalf("no bank %d", n)
		return nil
	}
	if string(bank(0)[:4]) != "BOOT" {
		t.Error("bank 0")
	}
	// The PRG's load address is skipped; the pieces start at $8000.
	if !bytes.Equal(bank(1), game[:0x2000]) || !bytes.Equal(bank(2), game[0x2000:0x4000]) {
		t.Error("banks 1 and 2")
	}
	if !bytes.Equal(bank(3)[:500], game[0x4000:]) || bank(3)[500] != 0xFF {
		t.Error("bank 3 is the partial last piece with the fill after it")
	}
	if !bytes.Equal(bank(5)[0x200:0x232], game[100:150]) || bank(5)[0x231+1] != 0xFF || bank(5)[0x1FF] != 0xFF {
		t.Error("bank 5 piece")
	}
}

func TestBuildCartSliceErrors(t *testing.T) {
	for name, in := range map[string]string{
		"offset past": `{ path = "d.bin", offset = 11 }`,
		"length past": `{ path = "d.bin", offset = 4, length = 7 }`,
		"spread end":  `{ bank = 62, path = "d.bin", spread = true, length = 10 }, { bank = 62, path = "d.bin", length = 3 }`,
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t, "[[targets]]\nname = \"c\"\noutput = \"build/c.crt\"\ncart_type = \"magic-desk\"\nchips = ["+in+"]\n",
				map[string]string{"d.bin": "0123456789"})
			res := buildCartTarget(t, p, "c")
			if name == "spread end" {
				if res.OK || len(res.Diagnostics) == 0 || res.Diagnostics[0].Key != string(cart.CodeOverlap) {
					t.Fatalf("overlap: %+v", res.Diagnostics)
				}
				return
			}
			if res.OK || len(res.Diagnostics) == 0 || res.Diagnostics[0].Key != KeyCartRange {
				t.Fatalf("%+v", res.Diagnostics)
			}
		})
	}
	// Past the last bank.
	p := newProject(t, "[[targets]]\nname = \"c\"\noutput = \"build/c.crt\"\ncart_type = \"magic-desk\"\nchips = [{ bank = 63, path = \"d.bin\", spread = true }]\n",
		map[string]string{"d.bin": strings.Repeat("x", 8193)})
	if res := buildCartTarget(t, p, "c"); res.OK || res.Diagnostics[0].Key != string(cart.CodeBank) {
		t.Fatalf("past end: %+v", res.Diagnostics)
	}
}

// A file input that another target writes is built before the cartridge: the
// cartridge never takes an old copy.
func TestBuildCartBuildsProducerOfFile(t *testing.T) {
	p := newProject(t, `
[[targets]]
name = "rom"
assembler = "zpasm"
output = "build/rom.prg"
sources = ["src/rom.asm"]

[[targets]]
name = "cart"
output = "build/game.crt"
chips = [{ path = "build/rom.prg" }]
`, map[string]string{"src/rom.asm": cartRom8})
	if _, err := os.Stat(filepath.Join(p.Root, "build", "rom.prg")); err == nil {
		t.Fatal("rom.prg exists before the build")
	}
	res := buildCartTarget(t, p, "cart")
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	c, err := cart.Read(mustRead(t, res.Output))
	if err != nil || c.Chips[0].Data[0] != 0x09 {
		t.Fatalf("image: %v", err)
	}
	// Change the source: the next cartridge build takes the new bytes.
	src := filepath.Join(p.Root, "src", "rom.asm")
	if err := os.WriteFile(src, []byte(strings.Replace(cartRom8, "lda #1", "lda #2", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	res = buildCartTarget(t, p, "cart")
	c, _ = cart.Read(mustRead(t, res.Output))
	if !res.OK || c.Chips[0].Data[11] != 2 {
		t.Fatalf("stale piece: %+v % x", res.Diagnostics, c.Chips[0].Data[:16])
	}
	// A failing producer stops the cartridge build and says which target.
	if err := os.WriteFile(src, []byte("        bogus\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res = buildCartTarget(t, p, "cart")
	if res.OK || res.Diagnostics[len(res.Diagnostics)-1].Key != "bld_needs_failed" {
		t.Fatalf("failing producer: %+v", res.Diagnostics)
	}
}

// Cartridges whose file inputs lead back to themselves are refused, not
// built forever.
func TestBuildCartInputCycle(t *testing.T) {
	for name, toml := range map[string]string{
		"A-B": `
[[targets]]
name = "a"
output = "build/a.crt"
chips = [{ path = "build/b.crt" }]
[[targets]]
name = "b"
output = "build/b.crt"
chips = [{ path = "build/a.crt" }]
`,
		"A-B-C": `
[[targets]]
name = "a"
output = "build/a.crt"
chips = [{ path = "build/b.crt" }]
[[targets]]
name = "b"
output = "build/b.crt"
chips = [{ path = "build/c.crt" }]
[[targets]]
name = "c"
output = "build/c.crt"
chips = [{ path = "build/a.crt" }]
`,
		"through needs": `
[[targets]]
name = "a"
output = "build/a.crt"
chips = [{ path = "build/b.crt" }]
[[targets]]
name = "b"
output = "build/b.crt"
needs = ["a"]
chips = [{ path = "x.bin" }]
`,
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t, toml, map[string]string{"x.bin": "x"})
			_, err := Build(context.Background(), p, "a", cartOpts())
			if err == nil || !strings.Contains(err.Error(), "cycle") {
				t.Fatalf("got %v", err)
			}
		})
	}
}
