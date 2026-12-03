package convert

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
)

// Fit says how the source is placed in the target.
type Fit int

const (
	// FitContain scales the whole source to fit inside the target, keeping
	// its aspect ratio; the rest is filled with the matte colour.
	FitContain Fit = iota
	// FitCover scales the source to cover the target and crops the overflow
	// around the centre.
	FitCover
	// FitStretch scales each axis separately and ignores the aspect ratio.
	FitStretch
)

// Filter is the resampling filter.
type Filter int

const (
	// FilterBox averages the covered source area of each target pixel.
	FilterBox Filter = iota
	// FilterNearest takes the source pixel under the centre of the target
	// pixel.
	FilterNearest
)

// ScaleOptions control how a source picture is brought to the target size.
type ScaleOptions struct {
	Fit    Fit
	Filter Filter
	// Crop is a rectangle of the source (in its own coordinates) to use
	// instead of the whole picture. The zero value means the whole picture.
	Crop image.Rectangle
	// Matte is the colour of the area FitContain leaves empty, and the
	// colour transparent pixels are flattened onto in the bitmap and text
	// targets. The zero value is transparent: black for bitmaps and text,
	// "no pixel" for sprites.
	Matte color.NRGBA
}

const maxTarget = 4096

// Scale resamples src to dstW x dstH logical pixels. dispW is the width of
// the same picture in square display pixels: for multicolour graphics the
// logical width is half of it (a 2:1 pixel aspect), so the aspect of the
// source is kept on the real screen. For hires targets dispW equals dstW.
// The box filter averages in sRGB, weighting by alpha.
func Scale(src image.Image, dstW, dstH, dispW int, o ScaleOptions) (*image.NRGBA, error) {
	if src == nil {
		return nil, errors.New("convert: nil image")
	}
	if dstW <= 0 || dstH <= 0 || dispW <= 0 || dstW > maxTarget || dstH > maxTarget || dispW > maxTarget {
		return nil, fmt.Errorf("convert: invalid target size %dx%d (display width %d)", dstW, dstH, dispW)
	}
	if o.Fit < FitContain || o.Fit > FitStretch || o.Filter < FilterBox || o.Filter > FilterNearest {
		return nil, errors.New("convert: invalid scale options")
	}
	b := src.Bounds()
	crop := b
	if !o.Crop.Empty() {
		crop = o.Crop.Intersect(b)
		if crop.Empty() {
			return nil, errors.New("convert: crop rectangle is outside the image")
		}
	}
	if crop.Empty() {
		return nil, errors.New("convert: empty image")
	}
	if crop.Dx() > 1<<15 || crop.Dy() > 1<<15 {
		return nil, errors.New("convert: image too large")
	}
	var px *image.NRGBA
	if n, ok := src.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) && crop == n.Rect {
		px = n
	} else {
		px = image.NewNRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(px, px.Rect, src, crop.Min, draw.Src)
	}
	sw, sh := float64(crop.Dx()), float64(crop.Dy())
	fx := float64(dstW) / float64(dispW) // logical pixels per display pixel
	dW, dH := float64(dispW), float64(dstH)

	// The target rectangle that receives the picture and the part of the
	// source that is drawn into it.
	px0, py0, pw, ph := 0, 0, dstW, dstH
	rx, ry, rw, rh := 0.0, 0.0, sw, sh
	switch o.Fit {
	case FitContain:
		s := math.Min(dW/sw, dH/sh)
		pw = clampInt(int(math.Round(sw*s*fx)), 1, dstW)
		ph = clampInt(int(math.Round(sh*s)), 1, dstH)
		px0, py0 = (dstW-pw)/2, (dstH-ph)/2
	case FitCover:
		s := math.Max(dW/sw, dH/sh)
		rw, rh = math.Min(sw, dW/s), math.Min(sh, dH/s)
		rx, ry = (sw-rw)/2, (sh-rh)/2
	}

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	if o.Matte != (color.NRGBA{}) {
		for i := 0; i < len(dst.Pix); i += 4 {
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = o.Matte.R, o.Matte.G, o.Matte.B, o.Matte.A
		}
	}
	stepX, stepY := rw/float64(pw), rh/float64(ph)
	for y := 0; y < ph; y++ {
		v0 := ry + float64(y)*stepY
		v1 := v0 + stepY
		for x := 0; x < pw; x++ {
			u0 := rx + float64(x)*stepX
			u1 := u0 + stepX
			var c color.NRGBA
			if o.Filter == FilterNearest {
				c = px.NRGBAAt(clampInt(int((u0+u1)/2), 0, px.Rect.Dx()-1), clampInt(int((v0+v1)/2), 0, px.Rect.Dy()-1))
			} else {
				c = boxAverage(px, u0, u1, v0, v1)
			}
			at := dst.PixOffset(px0+x, py0+y)
			dst.Pix[at], dst.Pix[at+1], dst.Pix[at+2], dst.Pix[at+3] = c.R, c.G, c.B, c.A
		}
	}
	return dst, nil
}

// boxAverage is the area average of the source rectangle [u0,u1) x [v0,v1)
// in pixel units, with partial coverage of the edge pixels and premultiplied
// alpha weighting.
func boxAverage(px *image.NRGBA, u0, u1, v0, v1 float64) color.NRGBA {
	w, h := px.Rect.Dx(), px.Rect.Dy()
	x0, x1 := clampInt(int(math.Floor(u0)), 0, w-1), clampInt(int(math.Ceil(u1))-1, 0, w-1)
	y0, y1 := clampInt(int(math.Floor(v0)), 0, h-1), clampInt(int(math.Ceil(v1))-1, 0, h-1)
	var sr, sg, sb, sa, sw float64
	for y := y0; y <= y1; y++ {
		wy := math.Min(float64(y+1), v1) - math.Max(float64(y), v0)
		if wy <= 0 {
			wy = 1e-9
		}
		row := px.Pix[y*px.Stride:]
		for x := x0; x <= x1; x++ {
			wx := math.Min(float64(x+1), u1) - math.Max(float64(x), u0)
			if wx <= 0 {
				wx = 1e-9
			}
			wt := wx * wy
			a := float64(row[x*4+3]) / 255
			sw += wt
			sa += wt * a
			sr += wt * a * float64(row[x*4])
			sg += wt * a * float64(row[x*4+1])
			sb += wt * a * float64(row[x*4+2])
		}
	}
	if sa <= 0 || sw <= 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		R: uint8(sr/sa + 0.5), G: uint8(sg/sa + 0.5), B: uint8(sb/sa + 0.5),
		A: uint8(sa/sw*255 + 0.5),
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
