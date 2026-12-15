// Package convert turns PNG, GIF and JPEG pictures into C64 graphics: hires
// and multicolour bitmaps, hires and multicolour sprites, and standard and
// multicolour text screens. Every target keeps the real VIC-II colour
// constraints, so the result can be shown on a C64 as it is.
//
// The package is pure Go (standard library decoders only) and has no
// dependency on the graphics models of the editor: results are plain C64
// byte layouts plus an error measure and a rendered preview.
//
// Colours are compared in CIELAB (see color.go). Conversions are
// deterministic and cancellable through the context.
package convert

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // register the GIF decoder
	_ "image/jpeg" // register the JPEG decoder
	_ "image/png"  // register the PNG decoder
	"io"
)

// Limits bound what Decode accepts. The dimensions are checked from the
// image header before any pixel is decoded, so a small file that claims a
// huge picture is rejected cheaply.
type Limits struct {
	MaxBytes  int64 // size of the encoded file
	MaxWidth  int
	MaxHeight int
	MaxPixels int64 // width * height
}

// DefaultLimits allow a 4096x4096 picture from a file of up to 32 MiB.
var DefaultLimits = Limits{MaxBytes: 32 << 20, MaxWidth: 4096, MaxHeight: 4096, MaxPixels: 4096 * 4096}

// Errors of Decode that a caller can tell apart (with errors.Is) to show its
// own, translated text. The wrapped text stays English.
var (
	// ErrFormat is a file that is not a readable PNG, GIF or JPEG picture.
	ErrFormat = errors.New("convert: unrecognised or damaged image")
	// ErrTooBig is a picture whose file or size exceeds the limits.
	ErrTooBig = errors.New("convert: image exceeds the limit")
	// ErrEmpty is a picture without pixels.
	ErrEmpty = errors.New("convert: empty image")
)

func (l Limits) valid() bool {
	return l.MaxBytes > 0 && l.MaxWidth > 0 && l.MaxHeight > 0 && l.MaxPixels > 0
}

// Decode reads a PNG, GIF (first frame) or JPEG picture and returns it with
// the name of its format. Anything outside lim is an error.
func Decode(r io.Reader, lim Limits) (image.Image, string, error) {
	if r == nil {
		return nil, "", errors.New("convert: nil reader")
	}
	if !lim.valid() {
		return nil, "", errors.New("convert: invalid limits")
	}
	data, err := io.ReadAll(io.LimitReader(r, lim.MaxBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("convert: read image: %w", err)
	}
	return DecodeBytes(data, lim)
}

// DecodeBytes is Decode for a picture that is already in memory.
func DecodeBytes(data []byte, lim Limits) (image.Image, string, error) {
	if !lim.valid() {
		return nil, "", errors.New("convert: invalid limits")
	}
	if int64(len(data)) > lim.MaxBytes {
		return nil, "", fmt.Errorf("%w: file larger than %d bytes", ErrTooBig, lim.MaxBytes)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrFormat, err)
	}
	if err := checkSize(cfg.Width, cfg.Height, lim); err != nil {
		return nil, "", err
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrFormat, err)
	}
	// A GIF frame may be bigger than its logical screen.
	b := img.Bounds()
	if err := checkSize(b.Dx(), b.Dy(), lim); err != nil {
		return nil, "", err
	}
	return img, format, nil
}

func checkSize(w, h int, lim Limits) error {
	if w <= 0 || h <= 0 {
		return fmt.Errorf("%w (%dx%d)", ErrEmpty, w, h)
	}
	if w > lim.MaxWidth || h > lim.MaxHeight || int64(w)*int64(h) > lim.MaxPixels {
		return fmt.Errorf("%w: %dx%d (%dx%d, %d pixels)", ErrTooBig, w, h, lim.MaxWidth, lim.MaxHeight, lim.MaxPixels)
	}
	return nil
}
