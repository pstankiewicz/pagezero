// Package fontglyph holds the few symbol glyphs the Go fonts lack: the macOS
// modifier and key symbols that the menus show as shortcuts.
//
// glyphs.ttf is a subset of JetBrains Mono Regular v2.304 (SIL OFL 1.1, see
// OFL.txt), made with fonttools 4.69.1 from JetBrainsMono-2.304.zip (sha256
// 6f6376c6ed2960ea8a963cd7387ec9d76e3f629125bc33d1fdcd7eb7012f7bbf, from
// https://github.com/JetBrains/JetBrainsMono/releases/tag/v2.304):
//
//	pyftsubset fonts/ttf/JetBrainsMono-Regular.ttf \
//	  --unicodes=U+2190-2193,U+2196,U+2198,U+21DE,U+21DF,U+21E5,U+21E7,U+2303,U+2318,U+232B,U+2325,U+2326,U+238B,U+23CE \
//	  --layout-features= --no-hinting --desubroutinize --name-IDs='*' \
//	  --notdef-outline --output-file=glyphs.ttf
package fontglyph

import (
	_ "embed"

	"gioui.org/font"
	"gioui.org/font/opentype"
)

//go:embed glyphs.ttf
var ttf []byte

// Faces returns the symbol font for the shaper's collection. Put it after the
// text fonts: the shaper falls back to it only for runes they lack.
func Faces() []font.FontFace {
	faces, err := opentype.ParseCollection(ttf)
	if err != nil {
		panic(err) // the font is embedded; this cannot fail at run time
	}
	return faces
}
