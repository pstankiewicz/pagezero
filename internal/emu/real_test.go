package emu

import (
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/c64emu"
	"pagezero/internal/vicii"
)

// These tests boot the real KERNAL and BASIC of the local VICE installation
// and skip without it. The comparison with VICE's own screen is opt in
// (PAGEZERO_VICE_TESTS=1).

// asm is a tiny assembler of the programs below: it collects bytes from
// $080D, behind a BASIC line 10 SYS2061, so that RUN starts them (VICE's
// autostart types RUN whatever the load address).
type asm struct {
	b []byte
}

func (a *asm) pc() uint16      { return 0x080D + uint16(len(a.b)) }
func (a *asm) op(b ...byte)    { a.b = append(a.b, b...) }
func (a *asm) ldaI(v byte)     { a.op(0xA9, v) }
func (a *asm) sta(addr uint16) { a.op(0x8D, byte(addr), byte(addr>>8)) }
func (a *asm) jsr(addr uint16) { a.op(0x20, byte(addr), byte(addr>>8)) }
func (a *asm) jmp(addr uint16) { a.op(0x4C, byte(addr), byte(addr>>8)) }

// waitLine waits until $D012 equals line (lines below 256).
func (a *asm) waitLine(line byte) {
	a.ldaI(line)
	at := a.pc()
	a.op(0xCD, 0x12, 0xD0) // CMP $D012
	a.op(0xD0, byte(int(at)-int(a.pc())-2))
}

func (a *asm) prg() []byte {
	stub := []byte{0x01, 0x08, 0x0B, 0x08, 0x0A, 0x00, 0x9E, '2', '0', '6', '1', 0x00, 0x00, 0x00}
	return append(stub, a.b...)
}

// prologue: no interrupts (no cursor blink), a clear screen.
func prologue() *asm {
	a := &asm{}
	a.op(0x78)    // SEI
	a.jsr(0xE544) // clear the screen
	a.ldaI(2)     // red border
	a.sta(0xD020) //
	a.ldaI(6)     // blue background
	a.sta(0xD021) //
	return a
}

func textProgram() []byte {
	a := prologue()
	for i, c := range []byte{8, 5, 12, 12, 15} { // HELLO in screen codes
		a.ldaI(c)
		a.sta(0x0400 + uint16(i))
		a.ldaI(1)
		a.sta(0xD800 + uint16(i))
	}
	a.ldaI(0x01) // A on the last row, yellow
	a.sta(0x0400 + 24*40 + 39)
	a.ldaI(7)
	a.sta(0xD800 + 24*40 + 39)
	a.jmp(a.pc())
	return a.prg()
}

func rasterProgram() []byte {
	a := prologue()
	loop := a.pc()
	a.waitLine(0x80)
	a.ldaI(7)
	a.sta(0xD020)
	a.sta(0xD021)
	a.waitLine(0x90)
	a.ldaI(2)
	a.sta(0xD020)
	a.ldaI(6)
	a.sta(0xD021)
	a.jmp(loop)
	return a.prg()
}

func spriteProgram() []byte {
	a := prologue()
	// Sprite data at $0340 (block 13): a solid block with a hole.
	for i := uint16(0); i < 63; i++ {
		v := byte(0xFF)
		if i >= 30 && i < 33 {
			v = 0x0F
		}
		a.ldaI(v)
		a.sta(0x0340 + i)
	}
	a.ldaI(13)
	a.sta(0x07F8)
	a.ldaI(100)
	a.sta(0xD000)
	a.ldaI(120)
	a.sta(0xD001)
	a.ldaI(7)
	a.sta(0xD027)
	a.ldaI(1)
	a.sta(0xD017) // Y expanded
	a.sta(0xD015)
	a.jmp(a.pc())
	return a.prg()
}

// runProgram autostarts prg on a fresh machine and returns the frame after
// it has run a while.
func runProgram(t *testing.T, roms *c64emu.ROMSet, prg []byte) []byte {
	t.Helper()
	v := newVideo(vicii.PAL)
	m, err := c64emu.New(c64emu.Config{ROMs: roms, Video: v})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Autostart(prg, c64emu.StartAuto, 0); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 400; i++ {
		if r := m.RunFrame(); r != c64emu.StopNone {
			t.Fatalf("stopped: %v", r)
		}
	}
	if pc := m.Registers().PC; pc < 0x080D || pc > 0x0A00 {
		t.Fatalf("the program does not run: PC $%04X", pc)
	}
	return append([]byte(nil), v.r.Frame()...)
}

// Window position in the frame: 32 pixels of border left, 36 rows above.
const winX, winY = 32, 36

func TestRealSessionAutostartPixels(t *testing.T) {
	roms := realROMs(t)
	s, err := NewSession(Config{ROMs: roms}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetWarp(true)
	s.Do(func(m *c64emu.Machine) {
		if err := m.Autostart(textProgram(), c64emu.StartAuto, 0); err != nil {
			t.Error(err)
		}
	})
	px := make([]byte, Width*Height)
	at := func(x, y int) byte { return px[y*Width+x] }
	waitFor(t, "the program's screen", 20*time.Second, func() bool {
		s.Frame(px)
		return at(0, 0) == 2 && at(winX+1, winY) == 1
	})
	// H: row 0 of the glyph is %01100110.
	for x, want := range []byte{6, 1, 1, 6, 6, 1, 1, 6} {
		if got := at(winX+x, winY); got != want {
			t.Errorf("H pixel %d: colour %d, want %d", x, got, want)
		}
	}
	if at(Width-1, Height-1) != 2 || at(Width/2, winY+100) != 6 {
		t.Errorf("border %d, background %d", at(Width-1, Height-1), at(Width/2, winY+100))
	}
	// The last cell holds a yellow A.
	found := false
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if at(winX+39*8+x, winY+24*8+y) == 7 {
				found = true
			}
		}
	}
	if !found {
		t.Error("no yellow pixel in the last cell")
	}
}

func TestRealRendererPrograms(t *testing.T) {
	roms := realROMs(t)
	// The raster bar: yellow from line $80 to $90, in the border too.
	f := runProgram(t, roms, rasterProgram())
	row := 0x88 - 15 // frame row of raster line $88
	if f[row*Width+2] != 7 || f[row*Width+Width/2] != 7 {
		t.Errorf("raster bar row: %d %d", f[row*Width+2], f[row*Width+Width/2])
	}
	if f[(0x70-15)*Width+2] != 2 || f[(0xA0-15)*Width+Width/2] != 6 {
		t.Error("the bar is too tall")
	}
	// The sprite: X 100 is frame pixel 100-24+32; Y 120 shows from raster
	// line 121. It is 24 pixels wide and 42 tall (Y expanded).
	f = runProgram(t, roms, spriteProgram())
	minX, minY, maxX, maxY := Width, Height, -1, -1
	for y := 0; y < Height; y++ {
		for x := 0; x < Width; x++ {
			if f[y*Width+x] == 7 {
				minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
			}
		}
	}
	if minX != 100-24+winX || minY != 121-15 || maxX-minX != 23 || maxY-minY != 41 {
		t.Errorf("sprite at (%d,%d)-(%d,%d)", minX, minY, maxX, maxY)
	}
	// Row 10 (frame rows 20 and 21, Y expanded) has $0F in its first byte.
	if minY >= 0 && (f[(minY+20)*Width+minX] == 7 || f[(minY+20)*Width+minX+7] != 7) {
		t.Error("the sprite's hole is missing")
	}
}

// viceShot runs prg in x64sc and returns its screenshot as colour numbers
// of the screenshot's own colours (VICE's palette is not Pepto's; the
// comparison learns which of its colours is which of ours).
func viceShot(t *testing.T, prg []byte) (ids []byte, w, h int) {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to compare with a real VICE")
	}
	exe, err := exec.LookPath("x64sc")
	if err != nil {
		t.Skip("x64sc is not on PATH")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "p.prg")
	shot := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(path, prg, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-default", "-sounddev", "dummy", "-warp", "-autostartprgmode", "1",
		"-autostart", path, "-limitcycles", "8000000", "-exitscreenshot", shot)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	out, _ := cmd.CombinedOutput()
	f, err := os.Open(shot)
	if err != nil {
		t.Fatalf("no screenshot: %v\n%s", err, out)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	w, h = b.Dx(), b.Dy()
	ids = make([]byte, w*h)
	seen := map[[3]uint32]byte{}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			k := [3]uint32{r, g, bl}
			id, ok := seen[k]
			if !ok {
				if len(seen) >= 255 {
					t.Fatal("too many colours in the screenshot")
				}
				id = byte(len(seen))
				seen[k] = id
			}
			ids[y*w+x] = id
		}
	}
	return ids, w, h
}

// TestVICECompareScreens compares the renderer's frame of three programs
// with VICE's screenshot. The two pictures may be offset a few pixels (the
// visible area). For each offset every VICE colour is matched with the
// colour of ours it most often meets; the best offset must match all but
// 1 % of the pixels (the renderer's documented simplifications), and no two
// VICE colours may stand for the same colour of ours.
func TestVICECompareScreens(t *testing.T) {
	roms := realROMs(t)
	for _, c := range []struct {
		name string
		prg  []byte
	}{{"text", textProgram()}, {"raster", rasterProgram()}, {"sprite", spriteProgram()}} {
		t.Run(c.name, func(t *testing.T) {
			ref, w, h := viceShot(t, c.prg)
			got := runProgram(t, roms, c.prg)
			best, bdx, bdy := -1, 0, 0
			var bestMap [256]int
			for dy := -6; dy <= 6; dy++ {
				for dx := -12; dx <= 12; dx++ {
					var n [256][16]int
					out := 0
					for y := 8; y < Height-8; y++ {
						for x := 16; x < Width-16; x++ {
							vx, vy := x+dx, y+dy
							if vx < 0 || vy < 0 || vx >= w || vy >= h {
								out++
								continue
							}
							n[ref[vy*w+vx]][got[y*Width+x]&15]++
						}
					}
					bad := out
					var mp [256]int
					for id := range n {
						top := 0
						for k, v := range n[id] {
							if v > n[id][top] {
								top = k
							}
						}
						mp[id] = top
						for k, v := range n[id] {
							if k != top {
								bad += v
							}
						}
					}
					if best < 0 || bad < best {
						best, bdx, bdy, bestMap = bad, dx, dy, mp
					}
				}
			}
			total := (Height - 16) * (Width - 32)
			t.Logf("VICE %dx%d, offset (%d,%d), %d of %d pixels differ", w, h, bdx, bdy, best, total)
			if best*100 > total {
				t.Errorf("%d of %d pixels differ from VICE", best, total)
			}
			// VICE paints a few stray pixels in colours of their own where a
			// colour register changes mid-line (their count and place vary from
			// run to run with the raster phase). They count as differing pixels
			// above but are no colour of the picture, so only colours covering
			// at least 0.1 % of it take part in the one-to-one check.
			var count [256]int
			for _, v := range ref {
				count[v]++
			}
			used := map[int]int{}
			for id := 0; id < 256; id++ {
				if count[id]*1000 < w*h {
					continue
				}
				if o, ok := used[bestMap[id]]; ok {
					t.Errorf("VICE colours %d and %d both match our colour %d", o, id, bestMap[id])
				}
				used[bestMap[id]] = id
			}
		})
	}
}
