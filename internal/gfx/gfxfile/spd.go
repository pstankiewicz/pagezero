package gfxfile

import (
	"fmt"

	"pagezero/internal/gfx"
)

// SpritePad .spd files.
//
// Supported: the "version 1" file with the "SPD" header, as described by
// soci in the CSDb forum thread "Details of the SpritePad SPD format" (2017):
//
//	0   3  "SPD"
//	3   1  version (1)
//	4   1  number of sprites - 1
//	5   1  number of animations - 1
//	6   1  background colour
//	7   1  multicolour 1
//	8   1  multicolour 2
//	9   64 * sprites: 63 bytes of pixels, then a flag byte:
//	       bits 0-3 sprite colour, bit 4 overlay, bit 7 multicolour
//	... 4 arrays of one byte per animation: first sprite, last sprite,
//	       timer, flags (bit 4 ping-pong, bit 5 overlay, bit 7 valid)
//
// and the headerless old file (SpritePad 1.x): background, multicolour 1 and
// 2, then the sprite records, no animations. The thread's description is
// partial: bits 5-6 of the sprite flag byte and the meaning of the overlay
// bits are not documented there. Here bit 4 of sprite i means "sprite i+1 is
// the hires overlay of sprite i" (the SpritePad help says a sprite "has" an
// overlay), unverified; bits 5-6 are dropped. An animation is stored as a
// first/last sprite pair, so only runs of consecutive ascending sprites
// can be written. Nothing was checked against a real .spd file.
const spdHeader = 9

var spdMagic = [3]byte{'S', 'P', 'D'}

// ReadSPD reads a SpritePad file (version 1 with header, or headerless).
func ReadSPD(b []byte) (*gfx.SpriteSet, error) {
	if len(b) > MaxInput {
		return nil, bad("SpritePad", "file too large")
	}
	if len(b) >= 3 && [3]byte(b[:3]) == spdMagic {
		return readSPDv(b)
	}
	// headerless: 3 colour bytes + n * 64
	if len(b) < 3+gfx.SpriteBlock || (len(b)-3)%gfx.SpriteBlock != 0 || (len(b)-3)/gfx.SpriteBlock > gfx.MaxSprites {
		return nil, bad("SpritePad", "not an SPD file (length %d)", len(b))
	}
	if b[0] > 15 || b[1] > 15 || b[2] > 15 {
		return nil, bad("SpritePad", "not an SPD file (colour bytes)")
	}
	s, err := buildSPD(b[3:], b[0], b[1], b[2], 0, nil)
	if err == nil {
		fl := spdFlags(b[3:])
		s.Origin = &spdOrigin{headerless: true, cols: [3]byte{b[0], b[1], b[2]}, flags: fl, ghost: spdGhosts(s, fl)}
	}
	return s, err
}

// spdOrigin is what ReadSPD keeps so that WriteSPD can restore the bytes the
// model cannot express: upper nibbles of the colour bytes, unused flag bits,
// animation entries marked invalid, and the headerless form.
type spdOrigin struct {
	headerless bool
	cols       [3]byte
	flags      []byte    // the flag byte of each sprite record
	na         int       // animation entries in the file (0 for headerless)
	anim       [4][]byte // start, end, timer, flags: na bytes each
	valid      []int     // entry index of each animation the model got
	ghost      []bool    // overlay bit set in the file but refused by the model's rules
}

// spdGhosts finds the overlay bits the model could not take.
func spdGhosts(s *gfx.SpriteSet, flags []byte) []bool {
	g := make([]bool, len(flags))
	for i := range flags {
		g[i] = flags[i]&0x10 != 0 && (i+1 >= s.Len() || !s.Sprite(i+1).IsOverlay())
	}
	return g
}

func spdFlags(recs []byte) []byte {
	var f []byte
	for i := gfx.SpriteBytes; i < len(recs); i += gfx.SpriteBlock {
		f = append(f, recs[i])
	}
	return f
}

func readSPDv(b []byte) (*gfx.SpriteSet, error) {
	if len(b) < spdHeader {
		return nil, bad("SpritePad", "header cut short")
	}
	if b[3] != 1 {
		return nil, bad("SpritePad", "unsupported version %d (only 1)", b[3])
	}
	n, na := int(b[4])+1, int(b[5])+1
	need := spdHeader + n*gfx.SpriteBlock + 4*na
	if len(b) != need {
		return nil, bad("SpritePad", "length is %d bytes, %d sprites and %d animations need %d", len(b), n, na, need)
	}
	recs := b[spdHeader : spdHeader+n*gfx.SpriteBlock]
	tail := b[spdHeader+n*gfx.SpriteBlock:]
	s, err := buildSPD(recs, b[6], b[7], b[8], na, tail)
	if err != nil {
		return nil, err
	}
	fl := spdFlags(recs)
	o := &spdOrigin{cols: [3]byte{b[6], b[7], b[8]}, flags: fl, na: na, ghost: spdGhosts(s, fl)}
	for k := 0; k < 4; k++ {
		o.anim[k] = append([]byte{}, tail[k*na:(k+1)*na]...)
	}
	for a := 0; a < na; a++ {
		if tail[3*na+a]&0x80 != 0 {
			o.valid = append(o.valid, a)
		}
	}
	s.Origin = o
	return s, nil
}

func buildSPD(recs []byte, bg, mc1, mc2 byte, na int, anim []byte) (*gfx.SpriteSet, error) {
	n := len(recs) / gfx.SpriteBlock
	data := make([]byte, 0, len(recs))
	flags := make([]byte, n)
	for i := 0; i < n; i++ {
		rec := recs[i*gfx.SpriteBlock : (i+1)*gfx.SpriteBlock]
		data = append(data, rec[:gfx.SpriteBytes]...)
		data = append(data, 0)
		flags[i] = rec[gfx.SpriteBytes]
	}
	s, err := gfx.NewSpriteSetFrom(data)
	if err != nil {
		return nil, bad("SpritePad", "%v", err)
	}
	if err := s.SetColours(bg&15, mc1&15, mc2&15); err != nil {
		return nil, err
	}
	for i := 0; i < n; i++ {
		sp := s.Sprite(i)
		sp.SetColour(flags[i] & 15)
		if flags[i]&0x80 != 0 {
			_ = sp.SetMulti(true)
		}
	}
	for i := 0; i+1 < n; i++ {
		if flags[i]&0x10 != 0 {
			_ = s.Sprite(i + 1).SetOverlay(true) // ignored if the rules forbid it
		}
	}
	for a := 0; a < na; a++ {
		start, end, timer, fl := int(anim[a]), int(anim[na+a]), int(anim[2*na+a]), anim[3*na+a]
		if fl&0x80 == 0 {
			continue
		}
		if start >= n || end >= n || end < start {
			return nil, bad("SpritePad", "animation %d runs from %d to %d", a, start, end)
		}
		if timer < 1 {
			timer = 1
		}
		var fr []int
		for f := start; f <= end; f++ {
			fr = append(fr, f)
		}
		if err := s.AddAnimation(gfx.Animation{Name: fmt.Sprintf("anim %d", a+1), Frames: fr,
			PingPong: fl&0x10 != 0, Speed: timer}); err != nil {
			return nil, err
		}
	}
	s.ClearHistory()
	s.ClearChanges()
	return s, nil
}

// WriteSPD writes a SpritePad file with the version 1 header. For a set read
// from a file, every field the model still agrees with is written back byte
// for byte (see spdOrigin); the rest is generated. It fails for an animation
// whose frames are not a run of consecutive sprites.
func WriteSPD(s *gfx.SpriteSet) ([]byte, error) {
	anims := s.Animations()
	if len(anims) > 256 {
		return nil, bad("SpritePad", "too many animations")
	}
	for i, a := range anims {
		for k := 1; k < len(a.Frames); k++ {
			if a.Frames[k] != a.Frames[k-1]+1 {
				return nil, bad("SpritePad", "animation %d is not a run of consecutive sprites", i+1)
			}
		}
	}
	o, _ := s.Origin.(*spdOrigin)
	bg, mc1, mc2 := s.Colours()
	cols := [3]byte{bg, mc1, mc2}
	if o != nil {
		for i := range cols {
			if o.cols[i]&15 == cols[i] {
				cols[i] = o.cols[i]
			}
		}
	}
	var recs []byte
	for i := 0; i < s.Len(); i++ {
		sp := s.Sprite(i)
		f := sp.Colour()
		if sp.Multi() {
			f |= 0x80
		}
		if i+1 < s.Len() && s.Sprite(i+1).IsOverlay() {
			f |= 0x10
		}
		if o != nil && i < len(o.flags) {
			f |= o.flags[i] & 0x60 // keep the unused bits 5-6
			if o.ghost[i] && f&0x10 == 0 {
				f |= 0x10 // an overlay bit the model refused stays as it was
			}
		}
		recs = append(recs, sp.Bytes()...)
		recs = append(recs, f)
	}
	entry := func(a gfx.Animation) [4]byte {
		fl := byte(0x80)
		if a.PingPong {
			fl |= 0x10
		}
		return [4]byte{byte(a.Frames[0]), byte(a.Frames[len(a.Frames)-1]), byte(a.Speed), fl}
	}
	var ent [][4]byte
	if o != nil && !o.headerless && len(o.valid) == len(anims) {
		// the file's entries in their order; a valid one is kept unless the
		// model's animation differs from it
		ent = make([][4]byte, o.na)
		for a := 0; a < o.na; a++ {
			ent[a] = [4]byte{o.anim[0][a], o.anim[1][a], o.anim[2][a], o.anim[3][a]}
		}
		for k, a := range o.valid {
			g, e := entry(anims[k]), ent[a]
			speed := e[2]
			if speed < 1 {
				speed = 1
			}
			if e[0] == g[0] && e[1] == g[1] && speed == g[2] && e[3]&0x90 == g[3]&0x90 {
				continue
			}
			ent[a] = g
		}
	} else {
		for _, a := range anims {
			ent = append(ent, entry(a))
		}
		if len(ent) == 0 {
			ent = append(ent, [4]byte{}) // the header cannot say "no animations"
		}
	}
	if o != nil && o.headerless && len(anims) == 0 {
		return append([]byte{cols[0], cols[1], cols[2]}, recs...), nil
	}
	out := []byte{'S', 'P', 'D', 1, byte(s.Len() - 1), byte(len(ent) - 1), cols[0], cols[1], cols[2]}
	out = append(out, recs...)
	for k := 0; k < 4; k++ {
		for _, e := range ent {
			out = append(out, e[k])
		}
	}
	return out, nil
}
