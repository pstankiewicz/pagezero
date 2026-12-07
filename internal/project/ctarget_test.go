package project

import "testing"

func TestParseCTarget(t *testing.T) {
	const src = `
[[targets]]
name = "game"
language = "c"
compiler = "oscar64"
optimize = "speed"
include_dirs = ["inc", "lib/inc"]
sources = ["src/main.c", "src/irq.s"]

[[targets]]
name = "auto"
sources = ["main.c"]
`
	p, err := parse([]byte(src), t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	g := p.Targets[0]
	if g.Language != LangC || g.Compiler != "oscar64" || g.Optimize != "speed" || len(g.IncludeDirs) != 2 {
		t.Fatalf("target 0: %+v", g)
	}
	if a := p.Targets[1]; a.Compiler != "auto" || a.Optimize != "default" || a.Assembler != "auto" {
		t.Fatalf("target 1 defaults: %+v", a)
	}
}
