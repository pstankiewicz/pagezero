package ui

import (
	"image"
	"testing"

	"gioui.org/io/semantic"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/gfxed"
)

// TestGfxEditorsClickablesAreNamed opens each of the five graphics editors
// and checks that every clickable node has a name and a role (audit 45
// B45-P4), at a small and a large window, in both languages.
func TestGfxEditorsClickablesAreNamed(t *testing.T) {
	mk := map[string]func(tr gfxed.Translator) (*gfxed.Editor, error){
		"hires sprites": func(tr gfxed.Translator) (*gfxed.Editor, error) {
			return gfxed.NewEditor(tr, gfx.NewSpriteSet(2))
		},
		"multicolour sprites": func(tr gfxed.Translator) (*gfxed.Editor, error) {
			ss := gfx.NewSpriteSet(2)
			if err := ss.Sprite(0).SetMulti(true); err != nil {
				return nil, err
			}
			return gfxed.NewEditor(tr, ss)
		},
		"charset": func(tr gfxed.Translator) (*gfxed.Editor, error) {
			return gfxed.NewEditor(tr, gfx.NewCharset(false))
		},
		"bitmap": func(tr gfxed.Translator) (*gfxed.Editor, error) {
			return gfxed.NewEditor(tr, gfx.NewBitmap(true))
		},
		"tiles": func(tr gfxed.Translator) (*gfxed.Editor, error) {
			return gfxed.NewTiles(tr, gfx.TileHires, 2, 2, 20, 13)
		},
	}
	for _, lang := range []string{"en", "pl"} {
		for name, make := range mk {
			for _, size := range []image.Point{{640, 480}, {1280, 760}} {
				h, _ := gfxExportWindow(t)
				h.size = size
				if lang == "pl" {
					h.s.setUILanguage("pl", false)
				}
				ed, err := make(h.s.tr)
				if err != nil {
					t.Fatal(err)
				}
				h.s.addGfx(ed)
				h.frame()
				h.frame()
				h.frame()
				if lang == "en" && name == "multicolour sprites" {
					if _, ok := h.find(semantic.Button, "Colour 6, blue"); !ok {
						t.Errorf("no swatch %q", "Colour 6, blue")
					}
					if _, ok := h.find(semantic.Button, "Sprite canvas, 24 by 21"); !ok {
						t.Errorf("no canvas name %q", "Sprite canvas, 24 by 21")
					}
				}
				if n := h.checkClickable(lang + " " + name); n < 10 {
					t.Errorf("%s %s %v: only %d clickable nodes", lang, name, size, n)
				}
			}
		}
	}
}
