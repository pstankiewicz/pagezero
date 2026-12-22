package foreignproj

import "strings"

// Conversion of the C64 Studio charset (.charsetproject) and sprite
// (.spriteproject) files to raw binaries, which the built-in editors of
// PageZero open (.bin: 8 bytes per character, 64 bytes per sprite). Only
// the version 2 layout is read (Common/Formats/CharsetProject.cs and
// SpriteProject.cs). Colours, names, categories, layers and animations are
// not carried over. Anything unexpected makes the converter refuse, and the
// file is then copied as it is.

const (
	chCharsetProject = 0x1340
	chCharsetChar    = 0x1342
	chSpriteProject  = 0x13E0
	chSpriteSprite   = 0x13E2

	maxEditorItems = 4096
)

// subChunks walks the chunks inside the chunk of the given type of a
// version 2 editor file.
func subChunks(data []byte, outer uint16, each func(t uint16, d []byte) bool) bool {
	r := &reader{b: data}
	if r.u32() != 2 {
		return false
	}
	found := false
	for n := 0; n < maxChunks; n++ {
		t, d, ok := r.chunk()
		if !ok {
			break
		}
		if t != outer {
			return false
		}
		found = true
		sr := &reader{b: d}
		for m := 0; m < maxChunks; m++ {
			st, sd, ok := sr.chunk()
			if !ok {
				break
			}
			if !each(st, sd) {
				return false
			}
		}
	}
	return found
}

// convertCharset returns the characters of a C64 Studio charset project as
// raw bytes (8 per character).
func convertCharset(data []byte) ([]byte, bool) {
	var out []byte
	count := 0
	ok := subChunks(data, chCharsetProject, func(t uint16, d []byte) bool {
		if t != chCharsetChar {
			return true
		}
		r := &reader{b: d}
		r.u32() // mode
		r.u32() // colour
		r.u32() // category
		n := r.i32()
		if r.bad || n != 8 || r.pos+n > len(d) || count >= maxEditorItems {
			return false
		}
		out = append(out, d[r.pos:r.pos+n]...)
		count++
		return true
	})
	return out, ok && count > 0
}

// convertSprites returns the sprites of a C64 Studio sprite project as raw
// bytes (64 per sprite; the 63 data bytes plus a zero).
func convertSprites(data []byte) ([]byte, bool) {
	var out []byte
	count := 0
	ok := subChunks(data, chSpriteProject, func(t uint16, d []byte) bool {
		if t != chSpriteSprite {
			return true
		}
		r := &reader{b: d}
		for i := 0; i < 5; i++ {
			r.u32() // mode, tile mode, colour, width, height
		}
		n := r.i32()
		if r.bad || (n != 63 && n != 64) || r.pos+n > len(d) || count >= maxEditorItems {
			return false
		}
		blk := make([]byte, 64)
		copy(blk, d[r.pos:r.pos+n])
		out = append(out, blk...)
		count++
		return true
	})
	return out, ok && count > 0
}

// convertEditorFile converts the file just added to res (index i), when it
// is a charset or sprite project the converters understand.
func (res *Result) convertEditorFile(i, typ int) {
	f := &res.Files[i]
	var conv func([]byte) ([]byte, bool)
	var what Msg
	switch typ {
	case etCharset:
		conv, what = convertCharset, msg("import_what_chars", "characters")
	case etSprite:
		conv, what = convertSprites, msg("import_what_sprites", "sprites")
	default:
		return
	}
	data, err := readCapped(f.Src, MaxSourceFile)
	if err != nil {
		return
	}
	out, ok := conv(data)
	if !ok {
		return
	}
	old := f.Dst
	if dot := strings.LastIndexByte(old, '.'); dot > strings.LastIndexByte(old, '/') {
		old = old[:dot]
	}
	f.Dst = old + ".bin"
	f.Data = out
	f.Kind = "binary"
	f.Note = ""
	res.Converted = append(res.Converted, res.say(msg("import_n_editor_converted", "%s: %s of the C64 Studio project as raw bytes (colours, names and layers are dropped); the built-in editors open it", f.Dst, what)))
}
