package gfx

import (
	"fmt"
	"strconv"
)

// Sprite geometry and limits.
const (
	SpriteW     = 24
	SpriteH     = 21
	SpriteBytes = 63  // pixel bytes of a sprite
	SpriteBlock = 64  // 63 bytes plus the padding byte
	MaxSprites  = 256 // 8-bit pointers in one 16 KB bank
)

// SpriteSet is a list of sprites with shared colours and animations. A
// sprite is 63 bytes of pixels in a 64-byte block (the 64th byte is kept as
// is). Per sprite: hires or multicolour, X/Y expand, its own colour, and a
// flag marking it as the hires overlay of the sprite before it (which must be
// multicolour). Shared: background (display only), multicolour 1 ($D025)
// and 2 ($D026).
//
// Sprite values (the Canvas of a Sprite): hires 0 transparent, 1 the sprite
// colour; multicolour 0 transparent, 1 multicolour 1 (bits 01), 2 the sprite
// colour (10), 3 multicolour 2 (11).
type SpriteSet struct {
	Core
	anims []Animation

	// Origin is opaque data a file reader keeps so that its writer can
	// restore what the model cannot express.
	Origin any
}

const (
	ssBg = iota
	ssMC1
	ssMC2
	ssHead
)

const (
	flagMulti = 1 << iota
	flagExpX
	flagExpY
	flagOverlay
)

// Animation is a play list of sprite indexes. Speed is the number of PAL
// frames (1/50 s) each frame is shown. PingPong plays forward then back
// without repeating the end frames.
type Animation struct {
	Name     string
	Frames   []int
	PingPong bool
	Speed    int
}

// Sequence is the frames of one cycle: Frames, or for ping-pong Frames then
// the frames back without the first and last.
func (a Animation) Sequence() []int {
	out := append([]int(nil), a.Frames...)
	if a.PingPong {
		for i := len(a.Frames) - 2; i >= 1; i-- {
			out = append(out, a.Frames[i])
		}
	}
	return out
}

// FrameAt is the sprite index shown at PAL frame tick (counting from 0),
// looping. It returns -1 for an empty animation.
func (a Animation) FrameAt(tick int) int {
	seq := a.Sequence()
	if len(seq) == 0 || tick < 0 {
		return -1
	}
	sp := a.Speed
	if sp < 1 {
		sp = 1
	}
	return seq[(tick/sp)%len(seq)]
}

// NewSpriteSet returns n empty hires sprites (1..256), colour 1 (white),
// multicolour colours 2 (red) and 7 (yellow)... the usual editor defaults.
func NewSpriteSet(n int) *SpriteSet {
	if n < 1 {
		n = 1
	}
	if n > MaxSprites {
		n = MaxSprites
	}
	s := &SpriteSet{}
	s.init(PartData)
	s.parts[PartData] = make([]byte, n*SpriteBlock)
	s.parts[PartMeta] = make([]byte, ssHead+2*n)
	s.parts[PartMeta][ssBg], s.parts[PartMeta][ssMC1], s.parts[PartMeta][ssMC2] = 6, 2, 7
	for i := 0; i < n; i++ {
		s.parts[PartMeta][ssHead+2*i+1] = 1
	}
	return s
}

// NewSpriteSetFrom makes a set from 64-byte blocks (1..256 of them).
func NewSpriteSetFrom(data []byte) (*SpriteSet, error) {
	if len(data) == 0 || len(data)%SpriteBlock != 0 || len(data)/SpriteBlock > MaxSprites {
		return nil, fmt.Errorf("gfx: sprite data must be 1..%d blocks of %d bytes, got %d bytes",
			MaxSprites, SpriteBlock, len(data))
	}
	s := NewSpriteSet(len(data) / SpriteBlock)
	copy(s.parts[PartData], data)
	s.markAll(PartData)
	s.ClearChanges()
	return s, nil
}

// Len is the number of sprites.
func (s *SpriteSet) Len() int { return len(s.parts[PartData]) / SpriteBlock }

// Sprite returns a handle to sprite i, or nil.
func (s *SpriteSet) Sprite(i int) *Sprite {
	if i < 0 || i >= s.Len() {
		return nil
	}
	return &Sprite{s: s, i: i}
}

// Colours returns background (display only), multicolour 1 and 2.
func (s *SpriteSet) Colours() (bg, mc1, mc2 uint8) {
	m := s.parts[PartMeta]
	return m[ssBg], m[ssMC1], m[ssMC2]
}

// SetColours sets the shared colours (0-15).
func (s *SpriteSet) SetColours(bg, mc1, mc2 uint8) error {
	if bg > 15 || mc1 > 15 || mc2 > 15 {
		return ErrRange
	}
	s.Begin()
	s.poke(PartMeta, ssBg, bg)
	s.poke(PartMeta, ssMC1, mc1)
	s.poke(PartMeta, ssMC2, mc2)
	s.End()
	return nil
}

type spriteState struct {
	data, meta []byte
	anims      []Animation
}

func (s *SpriteSet) snapshot() spriteState {
	st := spriteState{data: append([]byte(nil), s.parts[PartData]...),
		meta: append([]byte(nil), s.parts[PartMeta]...)}
	for _, a := range s.anims {
		a.Frames = append([]int(nil), a.Frames...)
		st.anims = append(st.anims, a)
	}
	return st
}

func (s *SpriteSet) restore(st spriteState) {
	s.parts[PartData] = append([]byte(nil), st.data...)
	s.parts[PartMeta] = append([]byte(nil), st.meta...)
	s.anims = nil
	for _, a := range st.anims {
		a.Frames = append([]int(nil), a.Frames...)
		s.anims = append(s.anims, a)
	}
	s.markAll(PartData)
}

func (s *SpriteSet) structural(op func()) {
	before := s.snapshot()
	op()
	after := s.snapshot()
	s.do(func() { s.restore(after) }, func() { s.restore(before) })
}

// Add inserts an empty hires sprite at index at (0..Len), shifting the rest
// and the animation frames.
func (s *SpriteSet) Add(at int) error {
	if at < 0 || at > s.Len() {
		return ErrRange
	}
	if s.Len() >= MaxSprites {
		return constraint("gfx_rule_set_max", fmt.Sprintf("a set holds at most %d sprites", MaxSprites), strconv.Itoa(MaxSprites))
	}
	s.structural(func() {
		d := s.parts[PartData]
		nd := make([]byte, 0, len(d)+SpriteBlock)
		nd = append(nd, d[:at*SpriteBlock]...)
		nd = append(nd, make([]byte, SpriteBlock)...)
		nd = append(nd, d[at*SpriteBlock:]...)
		m := s.parts[PartMeta]
		nm := make([]byte, 0, len(m)+2)
		nm = append(nm, m[:ssHead+2*at]...)
		nm = append(nm, 0, 1)
		nm = append(nm, m[ssHead+2*at:]...)
		s.parts[PartData], s.parts[PartMeta] = nd, nm
		for i := range s.anims {
			for j, f := range s.anims[i].Frames {
				if f >= at {
					s.anims[i].Frames[j]++
				}
			}
		}
		s.normalise()
		s.markAll(PartData)
	})
	return nil
}

// Remove deletes sprite i (the last one cannot be removed). Animation frames
// that pointed at it are dropped, later ones shift; an animation left with no
// frames is removed.
func (s *SpriteSet) Remove(i int) error {
	if i < 0 || i >= s.Len() {
		return ErrRange
	}
	if s.Len() == 1 {
		return constraint("gfx_rule_set_min", "a set needs at least one sprite", "")
	}
	s.structural(func() {
		d := s.parts[PartData]
		s.parts[PartData] = append(append([]byte(nil), d[:i*SpriteBlock]...), d[(i+1)*SpriteBlock:]...)
		m := s.parts[PartMeta]
		s.parts[PartMeta] = append(append([]byte(nil), m[:ssHead+2*i]...), m[ssHead+2*i+2:]...)
		var as []Animation
		for _, a := range s.anims {
			var fr []int
			for _, f := range a.Frames {
				switch {
				case f == i:
				case f > i:
					fr = append(fr, f-1)
				default:
					fr = append(fr, f)
				}
			}
			if len(fr) > 0 {
				a.Frames = fr
				as = append(as, a)
			}
		}
		s.anims = as
		s.normalise()
		s.markAll(PartData)
	})
	return nil
}

// normalise clears overlay flags that no longer have a multicolour base or
// are not hires themselves.
func (s *SpriteSet) normalise() {
	for i := 0; i < s.Len(); i++ {
		f := s.parts[PartMeta][ssHead+2*i]
		if f&flagOverlay == 0 {
			continue
		}
		if i == 0 || f&flagMulti != 0 || s.parts[PartMeta][ssHead+2*(i-1)]&flagMulti == 0 {
			s.parts[PartMeta][ssHead+2*i] &^= flagOverlay
		}
	}
}

// Animations returns a copy of the animations.
func (s *SpriteSet) Animations() []Animation {
	var out []Animation
	for _, a := range s.anims {
		a.Frames = append([]int(nil), a.Frames...)
		out = append(out, a)
	}
	return out
}

// NumAnimations is the number of animations.
func (s *SpriteSet) NumAnimations() int { return len(s.anims) }

// AnimationAt returns animation i without copying it, for views that draw it
// every frame: its Frames are the set's own and must not be changed. ok is
// false when there is no animation i.
func (s *SpriteSet) AnimationAt(i int) (a Animation, ok bool) {
	if i < 0 || i >= len(s.anims) {
		return Animation{}, false
	}
	return s.anims[i], true
}

func (s *SpriteSet) checkAnim(a Animation) error {
	if len(a.Frames) == 0 || len(a.Frames) > 256 || a.Speed < 1 || a.Speed > 255 || len(a.Name) > 64 {
		return ErrRange
	}
	for _, f := range a.Frames {
		if f < 0 || f >= s.Len() {
			return ErrRange
		}
	}
	return nil
}

// AddAnimation appends an animation (frames in range, speed 1-255).
func (s *SpriteSet) AddAnimation(a Animation) error {
	if err := s.checkAnim(a); err != nil {
		return err
	}
	a.Frames = append([]int(nil), a.Frames...)
	s.structural(func() { s.anims = append(s.anims, a) })
	return nil
}

// SetAnimation replaces animation i.
func (s *SpriteSet) SetAnimation(i int, a Animation) error {
	if i < 0 || i >= len(s.anims) {
		return ErrRange
	}
	if err := s.checkAnim(a); err != nil {
		return err
	}
	a.Frames = append([]int(nil), a.Frames...)
	s.structural(func() { s.anims[i] = a })
	return nil
}

// RemoveAnimation deletes animation i.
func (s *SpriteSet) RemoveAnimation(i int) error {
	if i < 0 || i >= len(s.anims) {
		return ErrRange
	}
	s.structural(func() { s.anims = append(s.anims[:i:i], s.anims[i+1:]...) })
	return nil
}

// PointerTable returns the sprite pointer bytes for the sprites in order,
// when the blocks are stored from addr on: pointer = (address mod 16384)/64.
// addr must be a multiple of 64 and all blocks must lie in one VIC bank.
func (s *SpriteSet) PointerTable(addr int) ([]byte, error) {
	return s.pointers(addr, nil)
}

// AnimationPointers is the pointer list of one animation's frames in
// playing order (Sequence).
func (s *SpriteSet) AnimationPointers(a Animation, addr int) ([]byte, error) {
	if err := s.checkAnim(a); err != nil {
		return nil, err
	}
	return s.pointers(addr, a.Sequence())
}

func (s *SpriteSet) pointers(addr int, idx []int) ([]byte, error) {
	if addr < 0 || addr%SpriteBlock != 0 || addr+s.Len()*SpriteBlock > 0x10000 ||
		addr/0x4000 != (addr+s.Len()*SpriteBlock-1)/0x4000 {
		return nil, constraint("gfx_rule_align", "sprite blocks must be 64-aligned and inside one 16 KB VIC bank", "")
	}
	if idx == nil {
		for i := 0; i < s.Len(); i++ {
			idx = append(idx, i)
		}
	}
	out := make([]byte, len(idx))
	for k, i := range idx {
		out[k] = byte((addr%0x4000 + i*SpriteBlock) / SpriteBlock)
	}
	return out, nil
}

// Sprite is a handle to one sprite of a set; it is a Canvas.
type Sprite struct {
	s *SpriteSet
	i int
}

// Index is the position in the set.
func (p *Sprite) Index() int { return p.i }

func (p *Sprite) flags() byte { return p.s.parts[PartMeta][ssHead+2*p.i] }

func (p *Sprite) setFlag(f byte, on bool) {
	v := p.flags() &^ f
	if on {
		v |= f
	}
	p.s.poke(PartMeta, ssHead+2*p.i, v)
}

// Multi reports multicolour mode.
func (p *Sprite) Multi() bool { return p.flags()&flagMulti != 0 }

// SetMulti switches hires/multicolour (the bytes stay). A sprite that is an
// overlay must stay hires; a sprite with an overlay must stay multicolour.
func (p *Sprite) SetMulti(m bool) error {
	if m && p.IsOverlay() {
		return constraint("gfx_rule_overlay_hires", "an overlay sprite must be hires", "")
	}
	if !m && p.i+1 < p.s.Len() && p.s.Sprite(p.i+1).IsOverlay() {
		return constraint("gfx_rule_overlay_multi", "a sprite with a hires overlay must be multicolour", "")
	}
	p.setFlag(flagMulti, m)
	return nil
}

// ExpandX and ExpandY report the double width / height flags.
func (p *Sprite) ExpandX() bool { return p.flags()&flagExpX != 0 }
func (p *Sprite) ExpandY() bool { return p.flags()&flagExpY != 0 }

// SetExpand sets the double width and height flags.
func (p *Sprite) SetExpand(x, y bool) {
	p.s.Begin()
	p.setFlag(flagExpX, x)
	p.setFlag(flagExpY, y)
	p.s.End()
}

// Colour is the sprite's own colour.
func (p *Sprite) Colour() uint8 { return p.s.parts[PartMeta][ssHead+2*p.i+1] }

// SetColour sets the sprite's own colour (0-15).
func (p *Sprite) SetColour(c uint8) error {
	if c > 15 {
		return ErrRange
	}
	p.s.poke(PartMeta, ssHead+2*p.i+1, c)
	return nil
}

// IsOverlay reports that this hires sprite is drawn over the previous one.
func (p *Sprite) IsOverlay() bool { return p.flags()&flagOverlay != 0 }

// SetOverlay marks this sprite as the hires overlay of the previous
// multicolour sprite.
func (p *Sprite) SetOverlay(on bool) error {
	if on {
		if p.i == 0 {
			return constraint("gfx_rule_overlay_first", "the first sprite has nothing to overlay", "")
		}
		if p.Multi() {
			return constraint("gfx_rule_overlay_hires", "an overlay sprite must be hires", "")
		}
		if !p.s.Sprite(p.i - 1).Multi() {
			return constraint("gfx_rule_overlay_on", "an overlay goes on a multicolour sprite", "")
		}
	}
	p.setFlag(flagOverlay, on)
	return nil
}

// Bytes returns the 63 pixel bytes.
func (p *Sprite) Bytes() []byte {
	return append([]byte(nil), p.s.parts[PartData][p.i*SpriteBlock:p.i*SpriteBlock+SpriteBytes]...)
}

// SetBytes replaces the 63 pixel bytes.
func (p *Sprite) SetBytes(b []byte) error {
	if len(b) != SpriteBytes {
		return ErrRange
	}
	p.s.Begin()
	for k, v := range b {
		p.s.poke(PartData, p.i*SpriteBlock+k, v)
	}
	p.s.End()
	return nil
}

// Render returns the 24x21 colours (0-15, -1 transparent) of the sprite
// with its overlay on top if the next sprite is one. Expansion is not
// applied.
func (p *Sprite) Render() []int8 {
	out := make([]int8, SpriteW*SpriteH)
	for i := range out {
		out[i] = -1
	}
	_, mc1, mc2 := p.s.Colours()
	draw := func(sp *Sprite, over bool) {
		for y := 0; y < SpriteH; y++ {
			for x := 0; x < SpriteW; x++ {
				var c int8 = -1
				if sp.Multi() {
					switch sp.At(x/2, y) {
					case 1:
						c = int8(mc1)
					case 2:
						c = int8(sp.Colour())
					case 3:
						c = int8(mc2)
					}
				} else if sp.At(x, y) == 1 {
					c = int8(sp.Colour())
				}
				if c >= 0 {
					out[y*SpriteW+x] = c
				}
			}
		}
	}
	draw(p, false)
	if p.i+1 < p.s.Len() && p.s.Sprite(p.i+1).IsOverlay() {
		draw(p.s.Sprite(p.i+1), true)
	}
	return out
}

// RenderExpanded is Render with the X/Y expand flags applied (pixels
// doubled); it returns the pixels and their size.
func (p *Sprite) RenderExpanded() (pix []int8, w, h int) {
	base := p.Render()
	w, h = SpriteW, SpriteH
	sx, sy := 1, 1
	if p.ExpandX() {
		sx, w = 2, w*2
	}
	if p.ExpandY() {
		sy, h = 2, h*2
	}
	pix = make([]int8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			pix[y*w+x] = base[(y/sy)*SpriteW+x/sx]
		}
	}
	return pix, w, h
}

// Canvas interface.

func (p *Sprite) Kind() string {
	if p.Multi() {
		return "sprite-mc"
	}
	return "sprite-hires"
}

func (p *Sprite) Size() (int, int) {
	if p.Multi() {
		return SpriteW / 2, SpriteH
	}
	return SpriteW, SpriteH
}

func (p *Sprite) PixelW() int {
	if p.Multi() {
		return 2
	}
	return 1
}

func (p *Sprite) Begin() { p.s.Begin() }
func (p *Sprite) End()   { p.s.End() }
func (p *Sprite) Abort() { p.s.Abort() }

func (p *Sprite) At(x, y int) int {
	if !inGrid(p, x, y) {
		return -1
	}
	if p.Multi() {
		return int(p.s.peek(PartData, p.i*SpriteBlock+y*3+x/4)>>(6-2*(x%4))) & 3
	}
	return int(p.s.peek(PartData, p.i*SpriteBlock+y*3+x/8)>>(7-x%8)) & 1
}

func (p *Sprite) Check(x, y, v int) error {
	max := 1
	if p.Multi() {
		max = 3
	}
	if !inGrid(p, x, y) || v < 0 || v > max {
		return ErrRange
	}
	return nil
}

func (p *Sprite) Set(x, y, v int) error {
	if err := p.Check(x, y, v); err != nil {
		return err
	}
	if p.Multi() {
		off, sh := p.i*SpriteBlock+y*3+x/4, 6-2*(x%4)
		b := p.s.peek(PartData, off)
		p.s.poke(PartData, off, b&^(3<<sh)|byte(v)<<sh)
		return nil
	}
	off, sh := p.i*SpriteBlock+y*3+x/8, 7-x%8
	b := p.s.peek(PartData, off)
	p.s.poke(PartData, off, b&^(1<<sh)|byte(v)<<sh)
	return nil
}

func (p *Sprite) Write(x, y, w, h int, vals []int) error { return writeEach(p, x, y, w, h, vals) }
