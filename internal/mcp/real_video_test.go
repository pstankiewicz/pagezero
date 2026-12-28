package mcp

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/c64/screen"
)

// topLeftProgram prints a reverse white space in the top left cell of the
// text screen, so the picture's first rows are known: 8 rows of white at
// x 0 to 7, then the blue background.
const topLeftProgram = "10 print chr$(147):print \"go\":poke 1024,160:poke 55296,1\n20 goto 20\n"

func readPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func sameColour(img image.Image, x, y int, idx int) bool {
	r1, g1, b1, _ := img.At(x, y).RGBA()
	r2, g2, b2, _ := screen.Pepto[idx].RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2
}

// A running program's picture starts on the first line of the 200 line
// display window (raster line 51) and ends on its last, on PAL and NTSC.
func TestRealRunningPictureRows(t *testing.T) {
	for _, video := range []string{"pal", "ntsc"} {
		t.Run(video, func(t *testing.T) {
			r := realRig(t, map[string]string{
				"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\n",
				"src/a.bas":     topLeftProgram,
			})
			run := r.ok("run", map[string]any{"video": video, "debug": false})
			if run["video"] != video {
				t.Fatalf("run %v", run)
			}
			r.ok("wait_for_screen", map[string]any{"text": "go", "timeout_seconds": 60, "stable_ms": 500})
			sc := r.ok("screen", map[string]any{"png": "build/s.png"})
			if sc["source"] != "vice" || sc["note"] != nil {
				t.Fatalf("screen %v", sc)
			}
			img := readPNG(t, filepath.Join(r.root, "build", "s.png"))
			if b := img.Bounds(); b.Dx() != 320 || b.Dy() != 200 {
				t.Fatalf("size %v", b)
			}
			// the white cell: rows 0 to 7; row 8 is the next text line, blue
			for y := 0; y < 8; y++ {
				if !sameColour(img, 2, y, 1) {
					t.Fatalf("%s: row %d is not white (the picture is shifted)", video, y)
				}
			}
			if !sameColour(img, 100, 8, 6) {
				t.Fatalf("%s: row 8 is not the background", video)
			}
			// the last row is the last text line, not the border
			if !sameColour(img, 160, 199, 6) || !sameColour(img, 160, 0, 6) {
				t.Fatalf("%s: first or last row is not the background", video)
			}
		})
	}
}

// A border write shows in the png with border true, which is 384x272 on
// PAL and 384x247 on NTSC; without it the picture stays 320x200.
func TestRealBorderPicture(t *testing.T) {
	for _, c := range []struct {
		model string
		w, h  int
	}{{"8565", 384, 272}, {"8562", 384, 247}, {"6567r56a", 384, 247}} {
		t.Run(c.model, func(t *testing.T) {
			r := realRig(t, map[string]string{
				"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.bas\"]\n",
				"src/a.bas":     "10 print chr$(147):print \"go\":poke 53280,2:poke 53281,6\n20 goto 20\n",
			})
			run := r.ok("run", map[string]any{"vicii_model": c.model, "debug": false})
			if run["vicii_model"] != c.model {
				t.Fatalf("run %v", run)
			}
			r.ok("wait_for_screen", map[string]any{"text": "go", "timeout_seconds": 60, "stable_ms": 500})
			r.ok("screen", map[string]any{"png": "build/b.png", "border": true})
			img := readPNG(t, filepath.Join(r.root, "build", "b.png"))
			if b := img.Bounds(); b.Dx() != c.w || b.Dy() != c.h {
				t.Fatalf("border size %v", b)
			}
			if !sameColour(img, 0, 0, 2) || !sameColour(img, c.w-1, c.h-1, 2) || !sameColour(img, c.w/2, c.h/2, 6) {
				t.Fatal("corners are not the red border around the blue display")
			}
			r.ok("screen", map[string]any{"png": "build/n.png"})
			if b := readPNG(t, filepath.Join(r.root, "build", "n.png")).Bounds(); b.Dx() != 320 || b.Dy() != 200 {
				t.Fatalf("plain size %v", b)
			}
		})
	}
}
