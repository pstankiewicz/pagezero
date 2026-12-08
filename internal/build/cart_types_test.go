package build

import (
	"bytes"
	"os"
	"testing"

	"pagezero/internal/cart"
)

// eapiBytes is a synthetic 768-byte stand-in for an EAPI image.
func eapiBytes() string {
	d := bytes.Repeat([]byte{0x60}, cart.EAPISize)
	copy(d, "eapi")
	return string(d)
}

func TestBuildCartEAPI(t *testing.T) {
	boot := string(bytes.Repeat([]byte{0xEA}, 8))
	p := newProject(t, `
[[targets]]
name = "cart"
language = "cart"
cart_type = "easyflash"
eapi = "lib/eapi.bin"
chips = [{ path = "boot.bin", chip = "romh", address = 0xFFF8 }]
`, map[string]string{"lib/eapi.bin": eapiBytes(), "boot.bin": boot})
	res := buildCartTarget(t, p, "cart")
	if !res.OK {
		t.Fatalf("%+v", res.Diagnostics)
	}
	raw, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cart.Read(raw)
	if err != nil {
		t.Fatal(err)
	}
	var romh []byte
	for _, ch := range c.Chips {
		if ch.Bank == 0 && ch.Addr == 0xA000 {
			romh = ch.Data
		}
	}
	if !bytes.Equal(romh[0x1800:0x1800+cart.EAPISize], []byte(eapiBytes())) {
		t.Fatal("EAPI is not at $B800")
	}
	if !bytes.Equal(romh[0x1FF8:], []byte(boot)) {
		t.Fatal("boot bytes")
	}
	found := false
	for _, pl := range res.Cart.Placements {
		found = found || pl.Name == "EAPI" && pl.Start == 0xB800 && pl.End == 0xB800+cart.EAPISize
	}
	if !found {
		t.Fatalf("placements %+v", res.Cart.Placements)
	}
}

func TestBuildCartEAPIErrors(t *testing.T) {
	bad := []byte(eapiBytes())
	bad[1] = 'X'
	cases := []struct {
		name  string
		files map[string]string
		at    string
		key   string
	}{
		{"signature", map[string]string{"e.bin": string(bad)}, "0xFFF8", "crt_bad_eapi"},
		{"size", map[string]string{"e.bin": "eapi"}, "0xFFF8", "crt_bad_eapi"},
		{"missing", map[string]string{}, "0xFFF8", KeyCartRead},
		{"overlap", map[string]string{"e.bin": eapiBytes()}, "0xB900", "crt_overlap"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.files["x.bin"] = "abc"
			p := newProject(t, "[[targets]]\nname = \"cart\"\nlanguage = \"cart\"\ncart_type = \"easyflash\"\neapi = \"e.bin\"\n"+
				"chips = [{ path = \"x.bin\", chip = \"romh\", address = "+c.at+" }]\n", c.files)
			res := buildCartTarget(t, p, "cart")
			if res.OK {
				t.Fatal("built")
			}
			found := false
			for _, d := range res.Diagnostics {
				found = found || d.Key == c.key
			}
			if !found {
				t.Fatalf("no diagnostic with key %s in %+v", c.key, res.Diagnostics)
			}
		})
	}
}

func TestBuildCartNewTypes(t *testing.T) {
	for _, c := range []struct {
		kind  string
		hw    cart.Hardware
		chips int
	}{
		{"dinamic", cart.Dinamic, 16},
		{"funplay", cart.Funplay, 16},
		{"gmod2", cart.GMod2, 64},
	} {
		t.Run(c.kind, func(t *testing.T) {
			p := newProject(t, "[[targets]]\nname = \"cart\"\nlanguage = \"cart\"\ncart_type = \""+c.kind+"\"\nchips = [{ path = \"a.bin\" }, { path = \"b.bin\", bank = 5 }]\n",
				map[string]string{"a.bin": "abc", "b.bin": "xyz"})
			res := buildCartTarget(t, p, "cart")
			if !res.OK {
				t.Fatalf("%+v", res.Diagnostics)
			}
			raw, err := os.ReadFile(res.Output)
			if err != nil {
				t.Fatal(err)
			}
			cr, err := cart.Read(raw)
			if err != nil {
				t.Fatal(err)
			}
			if cr.Hardware != c.hw || len(cr.Chips) != c.chips || len(raw) != 0x40+c.chips*0x2010 {
				t.Fatalf("hw %d chips %d size %d", cr.Hardware, len(cr.Chips), len(raw))
			}
		})
	}
}
