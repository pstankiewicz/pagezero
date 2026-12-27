package mcp

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/animcap"
	"pagezero/internal/c64/screen"
	"pagezero/internal/vice/binmon"
)

// fakeDisplay is a grab of a frame of the given height, the window (inner
// area) 320x200 at the usual place, every pixel colour idx.
func fakeDisplay(frameH int, idx byte) binmon.Display {
	const fw = 403
	px := make([]byte, fw*frameH)
	for i := range px {
		px[i] = idx
	}
	return binmon.Display{
		DebugWidth: fw, DebugHeight: uint16(frameH),
		InnerX: 32, InnerY: 51, InnerWidth: 320, InnerHeight: 200,
		BitsPerPixel: 8, Pixels: px,
	}
}

// A stopped program's picture (VICE's frame, or the memory fallback) has the
// size of the running one: the visible 320x200 area.
func TestPausedAndRunningPictureSameSize(t *testing.T) {
	for _, h := range []int{312, 263} {
		pix, w, hh, err := animcap.Picture(fakeDisplay(h, 2), true, nil)
		if err != nil || w != 320 || hh != 200 || len(pix) != 320*200 {
			t.Fatalf("vice frame %d: %v %dx%d", h, err, w, hh)
		}
	}
	full := make([]byte, screen.Width*screen.Height)
	for i := range full {
		full[i] = 3
	}
	pix, w, h, ok := cropMemory(full, screen.Width, screen.Height)
	if !ok || w != 320 || h != 200 || len(pix) != 320*200 || pix[0] != 3 {
		t.Fatalf("memory crop %v %dx%d", ok, w, h)
	}
	if _, _, _, ok := cropMemory(full[:100], screen.Width, screen.Height); ok {
		t.Fatal("short memory picture accepted")
	}
	if _, _, _, ok := cropMemory(full, 10, 10); ok {
		t.Fatal("wrong size accepted")
	}
}

// A multicolour bitmap on top and text below a raster split: a program that
// is stopped gives the same picture as a running one, both halves of it.
const rasterSplitGame = `* = $0801
!byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
        sei
        lda #$35
        sta $01
        lda #<$2000
        sta $fb
        lda #>$2000
        sta $fc
        ldy #0
fill    lda #$ff
        sta ($fb),y
        iny
        bne fill
        inc $fc
        lda $fc
        cmp #$40
        bne fill
        ldx #0
sc      lda #$11
        sta $0400,x
        sta $0500,x
        sta $0600,x
        sta $06e8,x
        lda #2
        sta $d800,x
        sta $d900,x
        sta $da00,x
        sta $dae8,x
        inx
        bne sc
        lda #$7f
        sta $dc0d
        sta $dd0d
        lda $dc0d
        lda $dd0d
        lda #1
        sta $d01a
        lda #<irq1
        sta $fffe
        lda #>irq1
        sta $ffff
        lda #40
        sta $d012
        lda #$1b
        sta $d011
        lda #$ff
        sta $d019
        cli
loop    jmp loop
irq1    pha
        lda #$3b
        sta $d011
        lda #$18
        sta $d016
        lda #$18
        sta $d018
        lda #150
        sta $d012
        lda #<irq2
        sta $fffe
        lda #>irq2
        sta $ffff
        lda #$ff
        sta $d019
        pla
        rti
irq2    pha
        lda #$1b
        sta $d011
        lda #$08
        sta $d016
        lda #$14
        sta $d018
        lda #40
        sta $d012
        lda #<irq1
        sta $fffe
        lda #>irq1
        sta $ffff
        lda #$ff
        sta $d019
        pla
        rti
`

func TestRealPausedRasterSplitPicture(t *testing.T) {
	r := realRig(t, map[string]string{
		"pagezero.toml": realToml,
		"src/a.bas":     "10 end\n",
		"src/game.asm":  rasterSplitGame,
	})
	if run := r.ok("run", map[string]any{"target": "game"}); run["started"] != true {
		t.Fatalf("run %v", run)
	}
	time.Sleep(3 * time.Second)
	r.ok("screen", map[string]any{"png": "build/run.png"})
	r.ok("pause", nil)
	sc := r.ok("screen", map[string]any{"png": "build/paused.png"})
	if sc["source"] != "vice" || sc["note"] == nil {
		t.Fatalf("paused screen %v", sc)
	}
	for _, name := range []string{"run.png", "paused.png"} {
		img := readPNG(t, filepath.Join(r.root, "build", name))
		if b := img.Bounds(); b.Dx() != 320 || b.Dy() != 200 {
			t.Fatalf("%s size %v", name, b)
		}
		if n := countColour(img, image.Rect(0, 0, 320, 80), 2); n < 320*80/2 {
			t.Fatalf("%s: only %d red pixels in the bitmap part", name, n)
		}
		if n := countColour(img, image.Rect(0, 130, 320, 200), 0); n == 320*70 {
			t.Fatalf("%s: the text part is empty", name)
		}
	}
}

func countColour(img image.Image, r image.Rectangle, idx int) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if sameColour(img, x, y, idx) {
				n++
			}
		}
	}
	return n
}
