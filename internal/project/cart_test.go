package project

import (
	"strings"
	"testing"
)

func TestParseCartTarget(t *testing.T) {
	const src = `
[[targets]]
name = "rom"
sources = ["rom.asm"]

[[targets]]
name = "cart"
output = "build/game.crt"
cart_type = "easyflash"
cart_name = "my game"
chips = [
  { target = "rom" },
  { bank = 1, chip = "romh", path = "data/x.bin" },
  { bank = 63, path = "data/y.bin", address = 0x8100 },
]

[[targets]]
name = "a_cart_with_a_very_long_name_that_has_over_32_chars"
language = "cart"
chips = [{ path = "a.bin" }]
`
	p, err := parse([]byte(src), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	c := p.Targets[1]
	if c.Language != LangCart || c.CartType != "easyflash" || c.CartName != "my game" || len(c.Chips) != 3 || len(c.Sources) != 0 {
		t.Fatalf("cart: %+v", c)
	}
	if c.Chips[2].Address != 0x8100 || c.Chips[2].Bank != 63 {
		t.Fatalf("inputs: %+v", c.Chips)
	}
	l := p.Targets[2]
	// The target name is longer than 32 bytes, so the default cartridge name is used.
	if l.Output != "build/a_cart_with_a_very_long_name_that_has_over_32_chars.crt" || l.CartType != "8k" || l.CartName != "PageZero" {
		t.Fatalf("long: %+v", l)
	}
}

func TestCartTargetErrors(t *testing.T) {
	const head = `
[[targets]]
name = "rom"
sources = ["rom.asm"]
[[targets]]
name = "d"
output = "build/d.d64"
programs = [{ target = "rom" }]
`
	cases := []struct {
		name, body, want, key string
	}{
		{"type", "cart_type = \"tape\"\nchips = [{ target = \"rom\" }]", "unknown cartridge type", "crt_cfg_type"},
		{"name", "cart_name = \"caf\\u00e9\"\nchips = [{ target = \"rom\" }]", "invalid cartridge name", "crt_cfg_name"},
		{"no chips", ``, "needs at least one", "crt_cfg_no_input"},
		{"both", `chips = [{ target = "rom", path = "a.bin" }]`, "exactly one of target and path", "crt_cfg_input"},
		{"neither", `chips = [{ bank = 0 }]`, "exactly one of target and path", "crt_cfg_input"},
		{"bank", `chips = [{ target = "rom", bank = 1 }]`, "bank 1 does not exist", "crt_cfg_bank"},
		{"bank negative", "cart_type = \"ocean\"\nchips = [{ target = \"rom\", bank = -1 }]", "bank -1", "crt_cfg_bank"},
		{"bank 16 dinamic", "cart_type = \"dinamic\"\nchips = [{ target = \"rom\", bank = 16 }]", "bank 16", "crt_cfg_bank"},
		{"bank 64 gmod2", "cart_type = \"gmod2\"\nchips = [{ target = \"rom\", bank = 64 }]", "bank 64", "crt_cfg_bank"},
		{"chip romh funplay", "cart_type = \"funplay\"\nchips = [{ target = \"rom\", chip = \"romh\" }]", "no chip", "crt_cfg_chip"},
		{"bank 64", "cart_type = \"easyflash\"\nchips = [{ target = \"rom\", bank = 64 }]", "bank 64", "crt_cfg_bank"},
		{"chip", `chips = [{ target = "rom", chip = "romh" }]`, `no chip "romh"`, "crt_cfg_chip"},
		{"chip unknown", "cart_type = \"16k\"\nchips = [{ target = \"rom\", chip = \"chip3\" }]", `no chip "chip3"`, "crt_cfg_chip"},
		{"address", `chips = [{ target = "rom", address = 70000 }]`, "outside 0-65535", "crt_cfg_address"},
		{"unknown target", `chips = [{ target = "nope" }]`, `no target "nope"`, "crt_cfg_target"},
		{"disk target", `chips = [{ target = "d" }]`, "disk or a cartridge", "crt_cfg_target"},
		{"self", `chips = [{ target = "cart" }]`, "disk or a cartridge", "crt_cfg_target"},
		{"outside", `chips = [{ path = "../x.bin" }]`, "..", ""},
		{"absolute", `chips = [{ path = "/etc/passwd" }]`, "absolute", ""},
		{"backslash", `chips = [{ path = 'data\x.bin' }]`, "backslash", ""},
		{"drive", `chips = [{ path = "C:/x.bin" }]`, "", ""},
		{"eapi other type", "eapi = \"e.bin\"\nchips = [{ target = \"rom\" }]", "easyflash", "crt_cfg_eapi"},
		{"eapi outside", "cart_type = \"easyflash\"\neapi = \"../e.bin\"\nchips = [{ target = \"rom\" }]", "..", ""},
		{"eapi absolute", "cart_type = \"easyflash\"\neapi = \"/e.bin\"\nchips = [{ target = \"rom\" }]", "absolute", ""},
		{"eapi backslash", "cart_type = \"easyflash\"\neapi = 'a\\e.bin'\nchips = [{ target = \"rom\" }]", "backslash", ""},
		{"offset negative", `chips = [{ path = "a.bin", offset = -1 }]`, "must not be negative", "crt_cfg_range"},
		{"length negative", `chips = [{ path = "a.bin", length = -5 }]`, "must not be negative", "crt_cfg_range"},
		{"length too big", `chips = [{ path = "a.bin", length = 8193 }]`, "more than a chip", "crt_cfg_range"},
		{"length too big ef romh", "cart_type = \"easyflash\"\nchips = [{ path = \"a.bin\", chip = \"romh\", length = 8193 }]", "more than a chip", "crt_cfg_range"},
		{"spread address", `chips = [{ path = "a.bin", spread = true, address = 0x8000 }]`, "leave address out", "crt_cfg_spread"},
		{"sources", "sources = [\"a.asm\"]\nchips = [{ target = \"rom\" }]", "no sources", "crt_cfg_sources"},
		{"output", "output = \"build/x.prg\"\nchips = [{ target = \"rom\" }]", "writes a .crt file", ""},
		{"assembler", "assembler = \"acme\"\nchips = [{ target = \"rom\" }]", "assembler cannot be set", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := head + "[[targets]]\nname = \"cart\"\nlanguage = \"cart\"\n" + c.body + "\n"
			_, err := parse([]byte(src), t.TempDir(), false)
			if err == nil {
				t.Fatal("accepted")
			}
			ve, ok := err.(*ValidationError)
			if !ok {
				t.Fatal(err)
			}
			found := false
			for _, is := range ve.Issues {
				if strings.Contains(is.Message, c.want) && (c.key == "" || is.Key == c.key) {
					found = true
				}
			}
			if !found {
				t.Fatalf("no issue with %q and key %q in:\n%v", c.want, c.key, err)
			}
		})
	}
}

func TestCartFieldsOnOtherTargets(t *testing.T) {
	_, err := parse([]byte("[[targets]]\nname = \"m\"\nsources = [\"a.asm\"]\ncart_type = \"8k\"\n"), t.TempDir(), false)
	if err == nil || !strings.Contains(err.Error(), "apply to language") {
		t.Fatalf("got %v", err)
	}
	_, err = parse([]byte("[[targets]]\nname = \"m\"\nsources = [\"a.asm\"]\neapi = \"e.bin\"\n"), t.TempDir(), false)
	if err == nil || !strings.Contains(err.Error(), "apply to language") {
		t.Fatalf("eapi on a program: %v", err)
	}
	// An output that ends in .crt makes the target a cartridge.
	p, err := parse([]byte("[[targets]]\nname = \"m\"\noutput = \"o.CRT\"\nchips = [{ path = \"a.bin\" }]\n"), t.TempDir(), false)
	if err != nil || p.Targets[0].Language != LangCart {
		t.Fatalf("%v %+v", err, p)
	}
}

func TestCartLimit(t *testing.T) {
	var b strings.Builder
	b.WriteString("[[targets]]\nname = \"c\"\nlanguage = \"cart\"\nchips = [")
	for i := 0; i <= MaxCartInputs; i++ {
		b.WriteString("{ path = \"a.bin\" },")
	}
	b.WriteString("]\n")
	if _, err := parse([]byte(b.String()), t.TempDir(), false); err == nil || !strings.Contains(err.Error(), "too many chips") {
		t.Fatalf("got %v", err)
	}
}

// B47-P1: Forth, Logo, COMAL and Pascal targets write a .d64, so a disk, a
// tape or a cartridge cannot take them as programs.
func TestDiskWritingTargetsAreNotPrograms(t *testing.T) {
	for _, lang := range []string{"forth", "logo", "comal", "pascal"} {
		for _, kind := range []string{"disk", "cart"} {
			t.Run(lang+" in "+kind, func(t *testing.T) {
				cont := "output = \"build/d.d64\"\nprograms = [{ target = \"x\" }]\n"
				key := "prj_loader_not_prg"
				if kind == "cart" {
					cont = "chips = [{ target = \"x\" }]\n"
					key = "crt_cfg_target"
				}
				src := "[[targets]]\nname = \"x\"\nlanguage = \"" + lang + "\"\nsources = [\"a.src\"]\n" +
					"[[targets]]\nname = \"c\"\nlanguage = \"" + kind + "\"\n" + cont
				_, err := parse([]byte(src), t.TempDir(), false)
				ve, ok := err.(*ValidationError)
				if !ok {
					t.Fatalf("err = %v", err)
				}
				found := false
				for _, is := range ve.Issues {
					found = found || is.Key == key
				}
				if !found {
					t.Fatalf("no %s issue in:\n%v", key, err)
				}
			})
		}
	}
}

func TestCartSliceKeys(t *testing.T) {
	const src = `
[[targets]]
name = "cart"
language = "cart"
cart_type = "easyflash"
chips = [
  { bank = 1, path = "g.bin", offset = 8192, length = 16384 },
  { bank = 3, path = "g.bin", spread = true },
  { bank = 3, path = "g.bin", spread = true, length = 51187, chip = "romh" },
  { path = "g.bin", length = 16384 },
]
`
	p, err := parse([]byte(src), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	c := p.Targets[0].Chips
	if c[0].Offset != 8192 || c[0].Length != 16384 || c[0].Spread || !c[1].Spread || !c[2].Spread || c[2].Length != 51187 {
		t.Fatalf("chips: %+v", c)
	}
}
