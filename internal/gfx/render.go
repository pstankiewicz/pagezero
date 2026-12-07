package gfx

// Indexed reference renders of what the VIC-II shows. They are what the
// displayers of internal/gfx/display are checked against in a real VICE:
// 320x200 pictures of colour indexes 0-15, row after row.

// Picture size of the 320x200 area.
const (
	PicW = 320
	PicH = 200
)

// RenderBitmap is the picture of a hires or multicolour bitmap (multicolour
// pixels doubled to 320 wide).
func RenderBitmap(b *Bitmap) []uint8 {
	out := make([]uint8, PicW*PicH)
	w, _ := b.Size()
	d := PicW / w
	for y := 0; y < PicH; y++ {
		for x := 0; x < PicW; x++ {
			out[y*PicW+x] = uint8(b.At(x/d, y))
		}
	}
	return out
}

// RenderText is the picture of a text screen shown with the characters of
// cs. The mode of the screen decides: standard text, multicolour text (a
// colour 8-15 makes the cell multicolour) or ECM (the top two bits of the
// screen byte pick the background, the character is the low 6 bits).
func RenderText(s *TextScreen, cs *Charset) []uint8 {
	out := make([]uint8, PicW*PicH)
	mode := s.Mode()
	for cy := 0; cy < Rows; cy++ {
		for cx := 0; cx < Cols; cx++ {
			code := int(s.parts[PartScreen][cy*Cols+cx])
			col := s.parts[PartColour][cy*Cols+cx] & 15
			glyph := code
			var pen [4]uint8
			multi := false
			switch {
			case mode == TextECM:
				glyph = code & 63
				pen[0], pen[1] = s.Background(code>>6), col
			case mode == TextMulticolour && col >= 8:
				multi = true
				pen = [4]uint8{s.Background(0), s.Background(1), s.Background(2), col & 7}
			default:
				pen[0], pen[1] = s.Background(0), col
			}
			g := cs.Glyph(glyph)
			for y := 0; y < 8; y++ {
				row := out[(cy*8+y)*PicW+cx*8:]
				if multi {
					for x := 0; x < 4; x++ {
						v := pen[g[y]>>(6-2*x)&3]
						row[2*x], row[2*x+1] = v, v
					}
					continue
				}
				for x := 0; x < 8; x++ {
					row[x] = pen[g[y]>>(7-x)&1]
				}
			}
		}
	}
	return out
}

// Sprite coordinates: the VIC-II position of the top left pixel of a sprite
// is (X, Y). Picture pixel (0, 0) of the 40x25 display (XSCROLL 0, YSCROLL 3)
// is at X=SpriteOriginX, Y=SpriteOriginY.
const (
	SpriteOriginX = 24
	SpriteOriginY = 50
	MaxSpriteX    = 511
	MaxSpriteY    = 255
	HWSprites     = 8
)

// SpritePlacement puts sprite Sprite of a set at a VIC-II position. Its
// multicolour mode, expansion and colour come from the set. A sprite that
// is followed by a hires overlay sprite (see Sprite.IsOverlay) is shown
// with it: the overlay takes a hardware sprite of its own at the same
// position, in front of the base, as the VIC-II needs it. A placement of an
// overlay sprite itself shows it as a plain sprite.
type SpritePlacement struct {
	Sprite int
	X, Y   int
}

// HWSprite is a hardware sprite: what the displayer writes to the VIC-II
// registers of one of the 8 sprites. Sprite 0 is in front.
type HWSprite struct {
	Sprite           int
	X, Y             int
	Colour           uint8
	Multi            bool
	ExpandX, ExpandY bool
}

// hardware expands the placements to hardware sprites, overlays in front of
// their base. The placements must be valid.
func (s *SpriteSet) hardware(pl []SpritePlacement) []HWSprite {
	var out []HWSprite
	for _, p := range pl {
		sp := s.Sprite(p.Sprite)
		if sp == nil {
			continue
		}
		if ov := s.Sprite(p.Sprite + 1); ov != nil && ov.IsOverlay() && !sp.IsOverlay() {
			out = append(out, HWSprite{Sprite: p.Sprite + 1, X: p.X, Y: p.Y, Colour: ov.Colour(),
				ExpandX: sp.ExpandX(), ExpandY: sp.ExpandY()})
		}
		out = append(out, HWSprite{Sprite: p.Sprite, X: p.X, Y: p.Y, Colour: sp.Colour(), Multi: sp.Multi(),
			ExpandX: sp.ExpandX(), ExpandY: sp.ExpandY()})
	}
	return out
}

// HardwareSprites returns the hardware sprites that show the placements,
// or ErrRange when a placement is not valid or they need more than 8.
func (s *SpriteSet) HardwareSprites(pl []SpritePlacement) ([]HWSprite, error) {
	if len(pl) > HWSprites*2 {
		return nil, ErrRange
	}
	for _, p := range pl {
		if p.Sprite < 0 || p.Sprite >= s.Len() || p.X < 0 || p.X > MaxSpriteX || p.Y < 0 || p.Y > MaxSpriteY {
			return nil, ErrRange
		}
	}
	hw := s.hardware(pl)
	if len(hw) > HWSprites {
		return nil, ErrRange
	}
	return hw, nil
}

// CheckPlacements reports whether the placements can be shown.
func (s *SpriteSet) CheckPlacements(pl []SpritePlacement) error {
	_, err := s.HardwareSprites(pl)
	return err
}

// RenderSprites is the picture of the sprites over a plain background: the
// part of the 320x200 area they cover, as the hardware shows it: overlays in
// front of their base, the first hardware sprite in front of the others
// (priority register 0).
func RenderSprites(s *SpriteSet, pl []SpritePlacement, bg uint8) []uint8 {
	out := make([]uint8, PicW*PicH)
	for i := range out {
		out[i] = bg & 15
	}
	_, mc1, mc2 := s.Colours()
	hw := s.hardware(pl)
	for n := len(hw) - 1; n >= 0; n-- { // the last is drawn first
		h := hw[n]
		sp := s.Sprite(h.Sprite)
		sx, sy := 1, 1
		if h.ExpandX {
			sx = 2
		}
		if h.ExpandY {
			sy = 2
		}
		for y := 0; y < SpriteH*sy; y++ {
			py := h.Y - SpriteOriginY + y
			if py < 0 || py >= PicH {
				continue
			}
			for x := 0; x < SpriteW*sx; x++ {
				px := h.X - SpriteOriginX + x
				if px < 0 || px >= PicW {
					continue
				}
				bx, by := x/sx, y/sy
				c := -1
				if h.Multi {
					switch sp.At(bx/2, by) {
					case 1:
						c = int(mc1)
					case 2:
						c = int(h.Colour)
					case 3:
						c = int(mc2)
					}
				} else if sp.At(bx, by) == 1 {
					c = int(h.Colour)
				}
				if c >= 0 {
					out[py*PicW+px] = uint8(c) & 15
				}
			}
		}
	}
	return out
}
