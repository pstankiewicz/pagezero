package tools

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx/source"
)

var updateSprites = flag.Bool("update-sprites", false, "rewrite the golden files of the sprite generators")

func golden(t *testing.T, name, got string) {
	t.Helper()
	p := filepath.Join("testdata", "sprites", name+".golden")
	if *updateSprites {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run with -update-sprites)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from its golden file:\n%s", name, got)
	}
}

var spriteDialects = Dialects()

func TestSpritePointersGolden(t *testing.T) {
	ptr := []byte{0x80, 0x81, 0x82}
	for _, d := range spriteDialects {
		for _, m := range []struct {
			name string
			mode PointerMode
		}{{"table", PointersTable}, {"immediate", PointersImmediate}, {"loop", PointersLoop}} {
			out, err := SpritePointers(SpritePointerSpec{Dialect: d, Name: "hero", Pointers: ptr, Mode: m.mode, Screen: 0x0400, First: 0})
			if err != nil {
				t.Fatalf("%s %s: %v", d, m.name, err)
			}
			golden(t, "pointers_"+string(d)+"_"+m.name, out)
		}
	}
}

func TestSpritePointersLimits(t *testing.T) {
	base := SpritePointerSpec{Dialect: source.ACME, Name: "p", Pointers: []byte{1, 2}, Screen: 0x0400}
	if _, err := SpritePointers(SpritePointerSpec{Dialect: source.ACME, Screen: 0x400}); err != ErrNoPointers {
		t.Fatalf("no sprites: %v", err)
	}
	bad := base
	bad.Screen = 0x0401
	if _, err := SpritePointers(bad); err != ErrScreen {
		t.Fatalf("screen: %v", err)
	}
	bad = base
	bad.First = 8
	if _, err := SpritePointers(bad); err != ErrFirstSprite {
		t.Fatalf("first: %v", err)
	}
	// More pointers than hardware sprites: the immediate code stops at 8.
	many := base
	many.Pointers = make([]byte, 12)
	many.Mode = PointersImmediate
	out, _ := SpritePointers(many)
	if n := strings.Count(out, "sta "); n != 8 {
		t.Fatalf("%d stores for 12 pointers", n)
	}
	// Another screen moves the pointers.
	many.Screen, many.Pointers = 0x0800, []byte{5}
	out, _ = SpritePointers(many)
	if !strings.Contains(out, "sta $0BF8") {
		t.Fatalf("pointer address: %s", out)
	}
}

func TestAnimTableGolden(t *testing.T) {
	for _, d := range spriteDialects {
		for _, loop := range []bool{true, false} {
			out, err := AnimTable(AnimSpec{Dialect: d, Name: "walk", Frames: []byte{0x80, 0x81, 0x82, 0x81}, Delay: 4, Loop: loop})
			if err != nil {
				t.Fatalf("%s: %v", d, err)
			}
			n := "loop"
			if !loop {
				n = "once"
			}
			golden(t, "anim_"+string(d)+"_"+n, out)
		}
	}
	if _, err := AnimTable(AnimSpec{Dialect: source.ACME, Delay: 4}); err != ErrNoPointers {
		t.Fatalf("no frames: %v", err)
	}
	if _, err := AnimTable(AnimSpec{Dialect: source.ACME, Frames: []byte{1}, Delay: 0}); err == nil {
		t.Fatal("zero delay")
	}
}

func TestMuxSkeletonGolden(t *testing.T) {
	for _, d := range []source.Dialect{source.ACME, source.Tass64, source.KickAss, source.CA65, source.DASM} {
		out, err := MuxSkeleton(MuxSpec{Dialect: d, Count: 16, Screen: 0x0400})
		if err != nil {
			t.Fatalf("%s: %v", d, err)
		}
		golden(t, "mux_"+string(d), out)
	}
	if _, err := MuxSkeleton(MuxSpec{Dialect: source.C, Count: 16, Screen: 0x400}); err != ErrNeedsAsm {
		t.Fatalf("C: %v", err)
	}
	if _, err := MuxSkeleton(MuxSpec{Dialect: source.BASIC, Count: 16, Screen: 0x400}); err != ErrNeedsAsm {
		t.Fatalf("BASIC: %v", err)
	}
	for _, n := range []int{8, 65} {
		if _, err := MuxSkeleton(MuxSpec{Dialect: source.ACME, Count: n, Screen: 0x400}); err != ErrMuxCount {
			t.Fatalf("%d sprites: %v", n, err)
		}
	}
	if _, err := MuxSkeleton(MuxSpec{Dialect: source.ACME, Count: 16, Screen: 0x401}); err != ErrScreen {
		t.Fatalf("screen: %v", err)
	}
}

// The generated assembler goes through the real assemblers (skipped when a
// tool is not installed).
func TestGeneratedSpriteCodeAssembles(t *testing.T) {
	find := func(name string) string {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
		for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return filepath.Join(dir, name)
			}
		}
		return ""
	}
	gen := func(d source.Dialect) string {
		var b strings.Builder
		for _, m := range []PointerMode{PointersImmediate, PointersLoop} {
			s, _ := SpritePointers(SpritePointerSpec{Dialect: d, Name: "p" + string(rune('a'+int(m))), Pointers: []byte{0x80, 0x81}, Mode: m, Screen: 0x400})
			b.WriteString(s)
			b.WriteString("\n")
		}
		a, _ := AnimTable(AnimSpec{Dialect: d, Name: "walk", Frames: []byte{0x80, 0x81}, Delay: 3, Loop: true})
		b.WriteString(a + "\n")
		mx, err := MuxSkeleton(MuxSpec{Dialect: d, Count: 12, Screen: 0x400})
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString(mx)
		return b.String()
	}
	run := func(dir, tool string, args ...string) {
		t.Helper()
		cmd := exec.Command(tool, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", tool, err, out)
		}
	}
	write := func(dir, name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var sizes []int
	for _, d := range []source.Dialect{source.ACME, source.Tass64, source.CA65} {
		dir := t.TempDir()
		out := filepath.Join(dir, "out.bin")
		switch d {
		case source.ACME:
			tool := find("acme")
			if tool == "" {
				continue
			}
			run(dir, tool, "-f", "plain", "-o", out, write(dir, "in.asm", "* = $2000\n"+gen(d)))
		case source.Tass64:
			tool := find("64tass")
			if tool == "" {
				continue
			}
			run(dir, tool, "--nostart", "-o", out, write(dir, "in.asm", "* = $2000\n"+gen(d)))
		case source.CA65:
			cc, ld := find("ca65"), find("ld65")
			if cc == "" || ld == "" {
				continue
			}
			src := write(dir, "in.s", ".segment \"CODE\"\n"+gen(d))
			cfg := write(dir, "link.cfg", "MEMORY { RAM: start = $2000, size = $10000, file = %O; }\nSEGMENTS { CODE: load = RAM, type = ro; }\n")
			run(dir, cc, "-o", filepath.Join(dir, "in.o"), src)
			run(dir, ld, "-C", cfg, "-o", out, filepath.Join(dir, "in.o"))
		}
		b, err := os.ReadFile(out)
		if err != nil || len(b) < 100 {
			t.Fatalf("%s: %d bytes, %v", d, len(b), err)
		}
		if !bytes.Contains(b, []byte{0xA9, 0x80, 0x8D, 0xF8, 0x07}) {
			t.Errorf("%s: the immediate pointer code is not in the output", d)
		}
		sizes = append(sizes, len(b))
	}
	if len(sizes) == 0 {
		t.Skip("no assembler (acme, 64tass, ca65+ld65) on PATH")
	}
	for _, n := range sizes[1:] {
		if n != sizes[0] {
			t.Errorf("the assemblers disagree on the size: %v", sizes)
		}
	}
}

// The multiplexer sets the X high bit of each hardware sprite in $D010 and
// treats a raster line of 256 or more ($D011 bit 7) as past every start line.
func TestMuxSkeletonXHighBitAndLateRaster(t *testing.T) {
	for _, d := range []source.Dialect{source.ACME, source.Tass64, source.KickAss, source.CA65, source.DASM} {
		out, err := MuxSkeleton(MuxSpec{Dialect: d, Count: 16, Screen: 0x400})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"spr_xh", "mux_mask", "sta $d010", "bit $d011", "bmi mux_irq_put"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: no %q", d, want)
			}
		}
	}
}
