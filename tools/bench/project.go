package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
)

// projectFileCount is the size of the synthetic project: the spec's
// "50-file project".
const projectFileCount = 50

// generateProject writes a synthetic 50-file project into dir: a project
// file, assembly, BASIC and C sources and headers of realistic sizes (2 to
// 40 KB, about 400 KB of text together), a README and notes, and a few
// graphics assets (Koala bitmaps, charsets, a sprite set). It returns the
// number of files written. The content is deterministic.
func generateProject(dir string) (int, error) {
	n := 0
	put := func(rel string, data []byte) error {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		n++
		return os.WriteFile(p, data, 0o644)
	}

	toml := "name = \"bench\"\nmachine = \"c64\"\n\n[[targets]]\nname = \"main\"\nlanguage = \"asm\"\nsources = [\"src/main.asm\"]\n"
	if err := put("pagezero.toml", []byte(toml)); err != nil {
		return n, err
	}
	// Sizes in KB cycle through a spread from small to large files.
	sizes := []int{2, 4, 8, 3, 16, 6, 40, 5, 12, 24}
	kinds := []struct {
		dir, ext string
		count    int
		gen      func(size int) []byte
	}{
		{"src", ".asm", 20, generateSource},
		{"src", ".bas", 8, generateBASIC},
		{"src", ".c", 8, generateC},
		{"inc", ".h", 4, generateC},
	}
	i := 0
	for _, k := range kinds {
		for j := 0; j < k.count; j++ {
			name := fmt.Sprintf("%s/mod%02d%s", k.dir, j, k.ext)
			if k.dir == "src" && k.ext == ".asm" && j == 0 {
				name = "src/main.asm"
			}
			size := sizes[i%len(sizes)] << 10
			i++
			if err := put(name, k.gen(size)); err != nil {
				return n, err
			}
		}
	}
	if err := put("README.md", generateText(3<<10)); err != nil {
		return n, err
	}
	if err := put("docs/notes.txt", generateText(6<<10)); err != nil {
		return n, err
	}

	assets, err := generateAssets()
	if err != nil {
		return n, err
	}
	for _, name := range []string{"gfx/title.koa", "gfx/level.koa", "gfx/font.64c", "gfx/small.64c", "gfx/sprites.spd"} {
		if err := put(name, assets[name]); err != nil {
			return n, err
		}
	}
	// Fill up to the full count with small assembly includes.
	for j := 0; n < projectFileCount; j++ {
		if err := put(fmt.Sprintf("inc/data%02d.inc", j), generateSource(1<<10)); err != nil {
			return n, err
		}
	}
	return n, nil
}

// generateBASIC returns about size bytes of numbered C64 BASIC.
func generateBASIC(size int) []byte {
	var b bytes.Buffer
	for i, ln := 0, 10; b.Len() < size; i, ln = i+1, ln+10 {
		switch i % 6 {
		case 0:
			fmt.Fprintf(&b, "%d REM *** SECTION %d ***\n", ln, i)
		case 1:
			fmt.Fprintf(&b, "%d FOR I=0 TO 39:POKE 1024+I+%d,I AND 255:NEXT I\n", ln, i%25*40)
		case 2:
			fmt.Fprintf(&b, "%d PRINT \"SCORE: \";S%%:IF S%%>%d THEN GOSUB %d\n", ln, i, ln+60)
		case 3:
			fmt.Fprintf(&b, "%d POKE 53280,%d:POKE 53281,%d\n", ln, i%16, (i+3)%16)
		case 4:
			fmt.Fprintf(&b, "%d A$=CHR$(%d)+MID$(B$,%d,2):X=INT(RND(1)*%d)\n", ln, 65+i%26, i%9+1, i%100+2)
		default:
			fmt.Fprintf(&b, "%d GET K$:IF K$=\"\" THEN %d\n", ln, ln)
		}
	}
	return b.Bytes()
}

// generateC returns about size bytes of plausible cc65-style C.
func generateC(size int) []byte {
	var b bytes.Buffer
	b.WriteString("#include <c64.h>\n#include <stdint.h>\n#include <string.h>\n\n")
	for i := 0; b.Len() < size; i++ {
		switch i % 4 {
		case 0:
			fmt.Fprintf(&b, "#define TILE_%d 0x%02x /* tile index */\n\n", i, i%256)
		case 1:
			fmt.Fprintf(&b, "static uint8_t table_%d[] = { %d, %d, %d, %d };\n\n", i, i%256, (i*3)%256, (i*7)%256, (i*11)%256)
		default:
			fmt.Fprintf(&b, "// update entry %d\nstatic void update_%d(uint8_t x, uint8_t y)\n{\n    uint8_t i;\n    for (i = 0; i < %d; ++i) {\n        if (table_%d[i & 3] > x) {\n            VIC.bordercolor = y + i;\n        }\n    }\n}\n\n", i, i, i%40+2, i-i%4+1)
		}
	}
	return b.Bytes()
}

// generateText returns about size bytes of prose-like text.
func generateText(size int) []byte {
	var b bytes.Buffer
	for i := 0; b.Len() < size; i++ {
		fmt.Fprintf(&b, "Line %d: the raster interrupt at line $%02x sets the border colour and plays the next frame of the tune.\n", i, i%256)
	}
	return b.Bytes()
}

// generateAssets returns the graphics files of the project by path.
func generateAssets() (map[string][]byte, error) {
	fill := func(n int, seed byte) []byte {
		out := make([]byte, n)
		x := uint32(seed) + 1
		for i := range out {
			x = x*1664525 + 1013904223
			out[i] = byte(x >> 24)
		}
		return out
	}
	koala := func(seed byte) []byte {
		return append([]byte{0x00, 0x60}, fill(gfxfile.KoalaLen-2, seed)...)
	}
	charset := func(seed byte) []byte {
		return append([]byte{0x00, 0x20}, fill(gfx.CharsetBytes, seed)...)
	}
	set := gfx.NewSpriteSet(32)
	spd, err := gfxfile.WriteSPD(set)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		"gfx/title.koa":   koala(1),
		"gfx/level.koa":   koala(2),
		"gfx/font.64c":    charset(3),
		"gfx/small.64c":   charset(4),
		"gfx/sprites.spd": spd,
	}, nil
}
