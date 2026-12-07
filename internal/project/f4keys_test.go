package project

import "testing"

// TestF4KeysTogether checks that the keys of the F4 branches (cart, dialect,
// mospeed_options, disk, prog8) are accepted in one project file.
func TestF4KeysTogether(t *testing.T) {
	const src = `
name = "all"

[[targets]]
name = "rom"
sources = ["rom.asm"]

[[targets]]
name = "cart"
output = "build/game.crt"
cart_type = "easyflash"
cart_name = "all"
chips = [{ target = "rom" }]

[[targets]]
name = "simons"
language = "basic"
dialect = "simons"
sources = ["main.sbs"]

[[targets]]
name = "fast"
language = "basic"
compiler = "mospeed"
mospeed_options = ["nlangopt=false"]
sources = ["fast.bas"]

[[targets]]
name = "p8"
language = "prog8"
sources = ["main.p8"]

[[targets]]
name = "d"
output = "build/d.d64"
disk_name = "ALL"
programs = [{ target = "rom" }]
`
	p, err := parse([]byte(src), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Targets) != 6 || p.Targets[1].Language != LangCart || p.Targets[2].Dialect != "simons" || p.Targets[3].Compiler != "mospeed" || p.Targets[5].Language != LangDisk {
		t.Fatalf("targets: %+v", p.Targets)
	}
}
