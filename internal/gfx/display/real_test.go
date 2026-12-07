package display

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/c64/screen"
	"pagezero/internal/gfx"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// The displayer tests run the programs in a real VICE (x64sc) and compare
// what its screen shows with the picture the editor shows:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/gfx/display/ -run Real -v
//
// Sound is the dummy device. The pictures are synthetic.

func realConfig(t *testing.T) vice.Config {
	t.Helper()
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	return vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
}

// screenshot is what VICE shows: the 8-bit VIC colour indices of the frame
// and where the 320x200 picture area starts in it.
type screenshot struct {
	w, h   int
	px     []byte
	x0, y0 int // top left of the 320x200 area
}

// at returns the colour at (x, y) of the 320x200 area.
func (s *screenshot) at(x, y int) int { return int(s.px[(s.y0+y)*s.w+s.x0+x]) }

// border returns the colour of the border pixel left of the picture.
func (s *screenshot) border() int { return int(s.px[(s.y0+100)*s.w+s.x0-8]) }

// runPRG runs a program in VICE for a while and grabs the screen n times,
// a few frames apart.
func runPRG(t *testing.T, cfg vice.Config, prg []byte, n int) []*screenshot {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "display.prg")
	if err := os.WriteFile(path, prg, 0o600); err != nil {
		t.Fatal(err)
	}
	if d := os.Getenv("PZ_SAVEPRG"); d != "" {
		_ = os.WriteFile(d, prg, 0o600)
	}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	time.Sleep(time.Duration(envInt("PZ_WAIT", 6)) * time.Second)
	var out []*screenshot
	if os.Getenv("PZ_MEM") != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		b, err := s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0x0801, End: 0x0830})
		cancel()
		fmt.Printf("mem 0801: % x err %v\n", b, err)
		ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
		b, err = s.Client().MemoryGet(ctx, binmon.MemoryRange{Space: binmon.MemMain, Start: 0xd000, End: 0xd02e})
		cancel()
		fmt.Printf("vic: % x err %v\n", b, err)
	}
	for i := 0; i < n; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		d, err := s.Client().DisplayGet(ctx, true)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		sc := &screenshot{w: int(d.DebugWidth), h: int(d.DebugHeight), px: d.Pixels}
		sc.x0 = int(d.InnerX) + (int(d.InnerWidth)-320)/2
		sc.y0 = int(d.InnerY) + (int(d.InnerHeight)-200)/2
		out = append(out, sc)
		time.Sleep(700 * time.Millisecond)
	}
	return out
}

func TestRealExplore(t *testing.T) {
	cfg := realConfig(t)
	prg, err := explorePRG()
	if err != nil {
		t.Fatal(err)
	}
	shots := runPRG(t, cfg, prg, 3)
	m := syntheticFLI(gfx.FLIMode(envInt("PZ_MODE", 0)))
	for i, s := range shots {
		if p := os.Getenv("PZ_PNG"); p != "" && i == 0 {
			if err := s.savePNG(p, m.Render(0)); err != nil {
				t.Fatal(err)
			}
		}
		for f := 0; f < m.Frames(); f++ {
			tot, per, first := s.mismatches(m.Render(f))
			fmt.Printf("shot %d frame %d: border %d mismatches %d first row %d cols %v\n", i, f, s.border(), tot, first, per)
		}
	}
}

// mismatches compares the 320x200 area with the expected colours (320*200
// indexes) and returns how many pixels differ, and per column of cells.
func (s *screenshot) mismatches(want []uint8) (total int, perCell [40]int, firstRow int) {
	firstRow = -1
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			if s.at(x, y) != int(want[y*320+x]) {
				total++
				perCell[x/8]++
				if firstRow < 0 {
					firstRow = y
				}
			}
		}
	}
	return
}

// savePNG writes the 320x200 area and a margin (for looking at in experiments).
func (s *screenshot) savePNG(path string, expected []uint8) error {
	img := image.NewNRGBA(image.Rect(0, 0, 640, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			img.SetNRGBA(x, y, screen.Pepto[s.at(x, y)&15])
			if expected != nil {
				img.SetNRGBA(320+x, y, screen.Pepto[expected[y*320+x]&15])
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}
