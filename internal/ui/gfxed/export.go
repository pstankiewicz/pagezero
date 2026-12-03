package gfxed

import (
	"bytes"
	"errors"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/gfxfile"
)

// ExportPNG writes the picture of the asset as a PNG (each pixel doubled),
// in the palette the editor shows. A text screen needs a character set: the
// one selected for it.
func (e *Editor) ExportPNG(path string) error {
	opts := gfxfile.PNGOptions{Palette: e.pal, Scale: 2}
	if e.Kind == KindScreen {
		data := e.fontData()
		if data == nil {
			return errors.New(e.tr.T("gfx_no_font"))
		}
		cs, err := gfx.NewCharsetFrom(append([]byte(nil), data[:gfx.CharsetBytes]...), false)
		if err != nil {
			return err
		}
		opts.Charset = cs
	}
	var buf bytes.Buffer
	if err := gfxfile.WritePNG(&buf, e.model(), opts); err != nil {
		return err
	}
	return WriteFileAtomic(path, buf.Bytes())
}
