package gfxed

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget/material"

	"pagezero/internal/gfx"
	"pagezero/internal/theme"
	"pagezero/internal/ui/kit"
)

// palFrame is the length of a PAL video frame, the unit of animation speed.
const palFrame = 20 * time.Millisecond

// animState is the animation timeline: which animation and frame are
// selected, and whether the preview plays. While it does not play it asks
// for nothing: no timer, no frames.
type animState struct {
	cur     int
	frame   int
	playing bool
	start   time.Time
}

func (a *animState) clamp(ss *gfx.SpriteSet) {
	n := ss.NumAnimations()
	a.cur = min(max(a.cur, 0), max(n-1, 0))
	if n == 0 {
		a.playing = false
		a.frame = 0
		return
	}
	an, _ := ss.AnimationAt(a.cur)
	a.frame = min(max(a.frame, 0), len(an.Frames)-1)
}

// current returns the selected animation.
func (a *animState) current(ss *gfx.SpriteSet) (gfx.Animation, bool) {
	return ss.AnimationAt(a.cur)
}

// next is when the playing animation changes frame next; zero when it does
// not play.
func (a *animState) next(now time.Time, e *Editor) time.Time {
	if !a.playing {
		return time.Time{}
	}
	an, ok := a.current(e.ss)
	if !ok {
		return time.Time{}
	}
	step := time.Duration(max(an.Speed, 1)) * palFrame
	n := now.Sub(a.start)/step + 1
	return a.start.Add(n * step)
}

// Playing reports whether the animation preview plays.
func (e *Editor) Playing() bool { return e.anim.playing }

// SetPlaying starts or stops the animation preview at time now.
func (e *Editor) SetPlaying(on bool, now time.Time) {
	if on {
		if _, ok := e.anim.current(e.ss); !ok {
			return
		}
		e.anim.start = now
	}
	e.anim.playing = on
	e.rev++
}

// playSprite is the sprite the preview shows at time now.
func (e *Editor) playSprite(now time.Time) int {
	if !e.anim.playing {
		return e.curSprite
	}
	an, ok := e.anim.current(e.ss)
	if !ok {
		return e.curSprite
	}
	tick := int(now.Sub(e.anim.start) / palFrame)
	if f := an.FrameAt(tick); f >= 0 && f < e.ss.Len() {
		return f
	}
	return e.curSprite
}

// layoutSpritePreview draws the preview of the sprite (with the expand flags
// applied, the animation's frame while it plays) from the top left of r. It
// returns the bottom.
func (e *Editor) layoutSpritePreview(gtx layout.Context, th *material.Theme, r image.Rectangle) int {
	show := e.playSprite(gtx.Now)
	pv := e.expandedPreview(show)
	pz := 2
	box := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+42*pz+4)
	fill(gtx, box, e.rgb(0))
	func() {
		defer clip.Rect(box).Push(gtx.Ops).Pop()
		drawImage(gtx, pv, box.Min.Add(image.Pt(2, 2)), float32(pz), float32(pz))
	}()
	c := label(e.tr.T("gfx_sprite"))
	c.num = show
	lw := e.labelW(gtx, th, &c)
	e.drawLabel(gtx, th, &c, box.Max.X-lw-gtx.Dp(6), box.Min.Y+gtx.Dp(2), gtx.Dp(16), box.Max.X, kit.OnFill(e.rgb(0)))
	return box.Max.Y
}

// layoutSpriteList draws the sprites as thumbnails in r; the wheel scrolls
// it and a click selects a sprite.
func (e *Editor) layoutSpriteList(gtx layout.Context, th *material.Theme, lr image.Rectangle) {
	cw, chh := 24*2+6, 21*2+6
	e.layout.list = lr
	cols := max(1, lr.Dx()/cw)
	rows := max(1, lr.Dy()/chh)
	total := (e.ss.Len() + cols - 1) / cols
	e.spriteScroll = min(max(e.spriteScroll, 0), max(total-rows, 0))
	st := op.Offset(lr.Min).Push(gtx.Ops)
	evs := e.area(gtx, "list", lr.Size(), true)
	st.Pop()
	for _, ev := range evs {
		switch ev.Kind {
		case pointer.Scroll:
			if ev.Scroll.Y > 0 {
				e.spriteScroll++
			} else if ev.Scroll.Y < 0 {
				e.spriteScroll--
			}
			e.spriteScroll = min(max(e.spriteScroll, 0), max(total-rows, 0))
		case pointer.Press:
			p := ev.Position.Round()
			i := (p.Y/chh+e.spriteScroll)*cols + p.X/cw
			if p.X/cw < cols && i >= 0 && i < e.ss.Len() {
				e.SetSprite(i)
				gtx.Execute(key.FocusCmd{Tag: e})
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	t := theme.Active()
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			i := (row+e.spriteScroll)*cols + col
			if i >= e.ss.Len() {
				return
			}
			cell := image.Rect(lr.Min.X+col*cw, lr.Min.Y+row*chh, lr.Min.X+(col+1)*cw-2, lr.Min.Y+(row+1)*chh-2)
			e.thumbCell(gtx, th, cell, i, i == e.curSprite, t.Border)
		}
	}
}

// thumbCell draws the thumbnail of sprite i in cell: on the sprites'
// background, framed in the accent when selected.
func (e *Editor) thumbCell(gtx layout.Context, th *material.Theme, cell image.Rectangle, i int, sel bool, edge color.NRGBA) {
	rad := gtx.Dp(3)
	if sel {
		kit.FillRRect(gtx.Ops, cell, rad, theme.Active().Focus)
	} else {
		kit.FillRRect(gtx.Ops, cell, rad, edge)
	}
	bg, _, _ := e.ss.Colours()
	in := cell.Inset(max(gtx.Dp(2), 2))
	fill(gtx, in, e.rgb(int(bg)))
	drawImage(gtx, e.thumb(i), in.Min.Add(image.Pt(1, 1)), 2, 2)
	text(gtx, th, numText(i), in.Min.Add(image.Pt(2, 0)), kit.OnFill(e.rgb(int(bg))), 10)
}

// layoutTimeline draws the animation bar: the animation, its frames and
// playback, its speed and frames, and the strip of its frames.
func (e *Editor) layoutTimeline(gtx layout.Context, th *material.Theme, r image.Rectangle) {
	fill(gtx, image.Rect(r.Min.X, r.Min.Y+1, r.Max.X, r.Max.Y), colPanel())
	pad := gtx.Dp(6)
	ss := e.ss
	e.grp = grpAnim
	y := e.flow(gtx, th, image.Rect(r.Min.X+pad, r.Min.Y+pad, r.Max.X-pad, r.Max.Y), ctlH(gtx), e.cAnim) + pad
	an, has := ss.AnimationAt(e.anim.cur)

	// The frames strip.
	if has {
		cw := 24*2 + 6
		strip := image.Rect(r.Min.X+pad, y, r.Max.X-pad, r.Max.Y-gtx.Dp(2))
		st := op.Offset(strip.Min).Push(gtx.Ops)
		evs := e.area(gtx, "frames", strip.Size(), false)
		st.Pop()
		for _, ev := range evs {
			if ev.Kind != pointer.Press {
				continue
			}
			i := ev.Position.Round().X / cw
			if i >= 0 && i < len(an.Frames) {
				e.anim.frame = i
				e.SetSprite(an.Frames[i])
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		edge := theme.Active().Border
		for i, f := range an.Frames {
			cell := image.Rect(strip.Min.X+i*cw, strip.Min.Y, strip.Min.X+(i+1)*cw-2, strip.Min.Y+21*2+6)
			if cell.Max.X > strip.Max.X {
				break
			}
			e.thumbCell(gtx, th, cell, f, i == e.anim.frame, edge)
		}
	} else {
		text(gtx, th, e.tr.T("gfx_anim_hint"), image.Pt(r.Min.X+pad, y+gtx.Dp(4)), colDim(), ctlSp)
	}

	// Frames are asked for only while the preview plays.
	if at := e.wakeAt(gtx.Now); !at.IsZero() {
		e.Wakeups++
		gtx.Execute(op.InvalidateCmd{At: at})
	}
}
