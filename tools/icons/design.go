package main

import (
	"image"
	"image/color"
	"math"
)

// The "256-byte grid" design: a 16x16 grid of cells (the 6502 zero page,
// $00-$FF) on a rounded C64-blue tile, with a pixel-font "0" lit across it
// and the first cell ($00) lit yellow.
//
// All geometry lives in a 1024x1024 design space. The reference geometry on
// a 130x130 tile (cell 6, gap 1, pitch 7, grid origin 9) is snapped to whole
// pixels here so that every cell is exactly the same size:
//
//	pitch 55, cell 49, gap 6, grid origin 75 (75 + 16*55 - 6 + 75 = 1024)
//
// The tile corner radius is 26/130*1024 = 205.
const (
	designSize = 1024
	gridOrigin = 75
	cellPitch  = 55
	cellSize   = 49
	gridCells  = 16
	tileRadius = 205
)

// Pepto palette colours used by the design.
var (
	colBackground = color.NRGBA{0x35, 0x28, 0x79, 0xFF} // tile and grid gaps
	colUnlit      = color.NRGBA{0x46, 0x3A, 0x8F, 0xFF}
	colLit        = color.NRGBA{0xA4, 0x9B, 0xEA, 0xFF}
	colCellZero   = color.NRGBA{0xB8, 0xC7, 0x6F, 0xFF}
)

// glyphZero is the 5x7 pixel-font "0"; '#' is lit.
var glyphZero = [7]string{
	".###.",
	"#...#",
	"#..##",
	"#.#.#",
	"##..#",
	"#...#",
	".###.",
}

// Glyph placement on the cell grid: each glyph pixel is 2x2 cells.
const (
	glyphCol   = 3
	glyphRow   = 1
	glyphScale = 2
)

// rect is an axis-aligned rectangle in design space.
type rect struct {
	x, y, w, h float64
	c          color.NRGBA
}

// scene is a rounded-rect tile plus a list of rects drawn over it.
type scene struct {
	tileRadius float64
	tile       color.NRGBA
	rects      []rect
}

// cellRect returns the design-space rect of grid cell (col,row).
func cellRect(col, row int, c color.NRGBA) rect {
	return rect{
		x: float64(gridOrigin + col*cellPitch),
		y: float64(gridOrigin + row*cellPitch),
		w: cellSize, h: cellSize, c: c,
	}
}

// glyphLit reports whether grid cell (col,row) is lit by the "0" glyph.
func glyphLit(col, row int) bool {
	gx, gy := col-glyphCol, row-glyphRow
	if gx < 0 || gy < 0 {
		return false
	}
	gx /= glyphScale
	gy /= glyphScale
	if gy >= len(glyphZero) || gx >= len(glyphZero[0]) {
		return false
	}
	return glyphZero[gy][gx] == '#'
}

// fullScene is the complete design: all 256 cells.
func fullScene() scene {
	s := scene{tileRadius: tileRadius, tile: colBackground}
	for row := 0; row < gridCells; row++ {
		for col := 0; col < gridCells; col++ {
			c := colUnlit
			switch {
			case col == 0 && row == 0:
				c = colCellZero
			case glyphLit(col, row):
				c = colLit
			}
			s.rects = append(s.rects, cellRect(col, row, c))
		}
	}
	return s
}

// Simplified variant geometry: a coarse 16x16 unit lattice of 64 design
// units with no gaps and no unlit cells.
const simpleUnit = designSize / 16

// simplifiedBelow is the size rule: below this pixel size the 256-cell grid
// (1 px gaps would be sub-pixel, unlit cells would turn to mush) is replaced
// by the simplified variant.
const simplifiedBelow = 32

// useSimplified is the rule deciding which variant a pixel size gets:
// 16 and 24 px use the simplified scene, 32 px and up the full grid.
func useSimplified(size int) bool { return size < simplifiedBelow }

// simplifiedScene keeps only what reads at 16-24 px: the tile, the "0" with
// each glyph pixel a solid 2x2-unit block (no inner gaps) at the same
// lattice position as in the full design, and the yellow $00 marker as one
// 2x2-unit block inset from the rounded corner. The unlit cells and grid
// gaps are dropped, and the corner radius is a little smaller (3 units).
func simplifiedScene() scene {
	u := float64(simpleUnit)
	s := scene{tileRadius: 3 * u, tile: colBackground}
	for gy, line := range glyphZero {
		for gx := 0; gx < len(line); gx++ {
			if line[gx] != '#' {
				continue
			}
			s.rects = append(s.rects, rect{
				x: float64(glyphCol+gx*glyphScale) * u,
				y: float64(glyphRow+gy*glyphScale) * u,
				w: glyphScale * u, h: glyphScale * u, c: colLit,
			})
		}
	}
	s.rects = append(s.rects, rect{x: u, y: u, w: 2 * u, h: 2 * u, c: colCellZero})
	return s
}

// sceneFor returns the scene to draw at the given pixel size.
func sceneFor(size int) scene {
	if useSimplified(size) {
		return simplifiedScene()
	}
	return fullScene()
}

// render rasterises the design at size x size pixels.
func render(size int) *image.NRGBA {
	return renderScene(sceneFor(size), size)
}

// renderScene draws s into a size x size image. Rect edges use exact area
// coverage; the rounded tile uses 8x8 supersampling in the corner pixels.
func renderScene(s scene, size int) *image.NRGBA {
	k := float64(size) / designSize
	// Premultiplied float accumulation buffer: r, g, b, a per pixel.
	buf := make([]float64, size*size*4)

	over := func(px, py int, c color.NRGBA, cov float64) {
		if cov <= 0 {
			return
		}
		a := cov * float64(c.A) / 255
		i := (py*size + px) * 4
		inv := 1 - a
		buf[i+0] = float64(c.R)/255*a + buf[i+0]*inv
		buf[i+1] = float64(c.G)/255*a + buf[i+1]*inv
		buf[i+2] = float64(c.B)/255*a + buf[i+2]*inv
		buf[i+3] = a + buf[i+3]*inv
	}

	r := s.tileRadius * k
	fs := float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			over(px, py, s.tile, roundedCoverage(float64(px), float64(py), fs, r))
		}
	}

	for _, rc := range s.rects {
		x0, y0 := rc.x*k, rc.y*k
		x1, y1 := (rc.x+rc.w)*k, (rc.y+rc.h)*k
		for py := int(math.Floor(y0)); py < int(math.Ceil(y1)) && py < size; py++ {
			cy := overlap(float64(py), float64(py+1), y0, y1)
			for px := int(math.Floor(x0)); px < int(math.Ceil(x1)) && px < size; px++ {
				over(px, py, rc.c, cy*overlap(float64(px), float64(px+1), x0, x1))
			}
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < size*size; i++ {
		a := buf[i*4+3]
		if a <= 0 {
			continue
		}
		img.Pix[i*4+0] = to8(buf[i*4+0] / a)
		img.Pix[i*4+1] = to8(buf[i*4+1] / a)
		img.Pix[i*4+2] = to8(buf[i*4+2] / a)
		img.Pix[i*4+3] = to8(a)
	}
	return img
}

func to8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v*255 + 0.5)
}

// overlap is the length of [a0,a1] intersected with [b0,b1].
func overlap(a0, a1, b0, b1 float64) float64 {
	return math.Max(0, math.Min(a1, b1)-math.Max(a0, b0))
}

// roundedCoverage is the coverage of pixel (px,py) by a size x size square
// with corner radius r. Pixels outside the corner squares are fully covered.
func roundedCoverage(px, py, size, r float64) float64 {
	inCornerX := px < r || px+1 > size-r
	inCornerY := py < r || py+1 > size-r
	if !inCornerX || !inCornerY {
		return 1
	}
	const n = 8
	hit := 0
	for sy := 0; sy < n; sy++ {
		for sx := 0; sx < n; sx++ {
			x := px + (float64(sx)+0.5)/n
			y := py + (float64(sy)+0.5)/n
			// Distance from the nearest corner circle centre.
			cx := math.Min(math.Max(x, r), size-r)
			cy := math.Min(math.Max(y, r), size-r)
			if (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r {
				hit++
			}
		}
	}
	return float64(hit) / (n * n)
}
