package gfxed

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/gfx"
)

// ExportPointers writes the sprite pointer table of a sprite set whose blocks
// are stored from addr on (a multiple of 64, all in one VIC bank): the
// pointer of a sprite is its address within the bank divided by 64.
//
// The file type picks the form: ".bin" is the raw bytes, ".c" and ".h" a C
// array, anything else assembler lines of ".byte" values.
func (e *Editor) ExportPointers(addr int, path string) error {
	if e.Kind != KindSprites || e.ss == nil {
		return errors.New(e.tr.T("gfx_pointers_not_sprites"))
	}
	ptr, err := e.ss.PointerTable(addr)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, formatPointers(ptr, path))
}

// formatPointers renders pointer bytes for the file name's type.
func formatPointers(ptr []byte, path string) []byte {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".bin" {
		return append([]byte(nil), ptr...)
	}
	var b strings.Builder
	if ext == ".c" || ext == ".h" {
		b.WriteString("const unsigned char sprite_pointers[" + strconv.Itoa(len(ptr)) + "] = {\n")
	} else {
		b.WriteString("sprite_pointers:\n")
	}
	for i := 0; i < len(ptr); i += 8 {
		end := min(i+8, len(ptr))
		if ext == ".c" || ext == ".h" {
			b.WriteString("    ")
		} else {
			b.WriteString("    .byte ")
		}
		for k := i; k < end; k++ {
			if k > i {
				b.WriteString(", ")
			}
			hex := strings.ToUpper(strconv.FormatInt(int64(ptr[k])+0x100, 16)[1:])
			if ext == ".c" || ext == ".h" {
				b.WriteString("0x" + hex)
			} else {
				b.WriteString("$" + hex)
			}
		}
		if (ext == ".c" || ext == ".h") && end < len(ptr) {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	if ext == ".c" || ext == ".h" {
		b.WriteString("};\n")
	}
	return []byte(b.String())
}

// SpriteCount is the number of sprites of a sprite set, 0 for any other
// editor.
func (e *Editor) SpriteCount() int {
	if e.Kind != KindSprites || e.ss == nil {
		return 0
	}
	return e.ss.Len()
}

// PointerBytes is the pointer table of the sprites when the blocks are
// stored from addr on (see ExportPointers).
func (e *Editor) PointerBytes(addr int) ([]byte, error) {
	if e.Kind != KindSprites || e.ss == nil {
		return nil, errors.New(e.tr.T("gfx_pointers_not_sprites"))
	}
	return e.ss.PointerTable(addr)
}

// Animations are the animations of a sprite set.
func (e *Editor) Animations() []gfx.Animation {
	if e.Kind != KindSprites || e.ss == nil {
		return nil
	}
	return e.ss.Animations()
}

// CurrentAnimation is the index of the animation the bar shows.
func (e *Editor) CurrentAnimation() int { return e.anim.cur }

// AnimationPointers is the pointer list of animation i in playing order.
func (e *Editor) AnimationPointers(i, addr int) ([]byte, error) {
	a, ok := e.ss.AnimationAt(i)
	if !ok {
		return nil, gfx.ErrRange
	}
	return e.ss.AnimationPointers(a, addr)
}
