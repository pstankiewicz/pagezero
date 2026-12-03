package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
)

// writeICO encodes imgs (square images, each at most 256 px) as a Windows
// .ico file with PNG-compressed entries (supported since Windows Vista).
//
// File layout, all integers little-endian:
//
//	ICONDIR (6 bytes)
//	  uint16 reserved   = 0
//	  uint16 type       = 1 (icon; 2 would be cursor)
//	  uint16 count      = number of images
//	ICONDIRENTRY x count (16 bytes each)
//	  uint8  width      (0 means 256)
//	  uint8  height     (0 means 256)
//	  uint8  colorCount = 0 (no palette)
//	  uint8  reserved   = 0
//	  uint16 planes     = 1
//	  uint16 bitCount   = 32
//	  uint32 bytesInRes = size of the image data
//	  uint32 offset     = offset of the image data from file start
//	image data x count: each a complete PNG file
func writeICO(imgs []*image.NRGBA) ([]byte, error) {
	var data [][]byte
	for _, im := range imgs {
		var b bytes.Buffer
		if err := png.Encode(&b, im); err != nil {
			return nil, err
		}
		data = append(data, b.Bytes())
	}

	var out bytes.Buffer
	le := binary.LittleEndian
	put := func(v any) { _ = binary.Write(&out, le, v) }
	put(uint16(0))
	put(uint16(1))
	put(uint16(len(imgs)))

	offset := 6 + 16*len(imgs)
	for i, im := range imgs {
		w, h := im.Bounds().Dx(), im.Bounds().Dy()
		put(uint8(w & 0xFF)) // 256 wraps to 0
		put(uint8(h & 0xFF))
		put(uint8(0))
		put(uint8(0))
		put(uint16(1))
		put(uint16(32))
		put(uint32(len(data[i])))
		put(uint32(offset))
		offset += len(data[i])
	}
	for _, d := range data {
		out.Write(d)
	}
	return out.Bytes(), nil
}
