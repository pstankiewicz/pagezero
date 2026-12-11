package gfxed

import (
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"

	"pagezero/internal/gfx"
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
	n := len(ss.Animations())
	a.cur = min(max(a.cur, 0), max(n-1, 0))
	if n == 0 {
		a.playing = false
		a.frame = 0
		return
	}
	a.frame = min(max(a.frame, 0), len(ss.Animations()[a.cur].Frames)-1)
}

// current returns the selected animation.
func (a *animState) current(ss *gfx.SpriteSet) (gfx.Animation, bool) {
	as := ss.Animations()
	if a.cur < 0 || a.cur >= len(as) {
		return gfx.Animation{}, false
	}
	return as[a.cur], true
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

// layoutSpriteSide draws the preview (with the expand flags applied) and the
// list of sprites.
func (e *Editor) layoutSpriteSide(gtx layout.Context, th *material.Theme, r image.Rectangle) {
	fill(gtx, r, colPanel())
	// Preview.
	show := e.playSprite(gtx.Now)
	pv := e.expandedPreview(show)
	pz := 2
	box := image.Rect(r.Min.X+4, r.Min.Y+4, r.Max.X-4, r.Min.Y+4+42*pz+4)
	fill(gtx, box, e.rgb(0))
	drawImage(gtx, pv, box.Min.Add(image.Pt(2, 2)), float32(pz), float32(pz))
	text(gtx, th, e.tr.T("gfx_preview")+" "+itoa(show), image.Pt(box.Max.X-gtx.Dp(110), box.Min.Y+2), colDim(), 11)

	// List.
	cw, chh := 24*2+6, 21*2+6
	top := box.Max.Y + 6
	lr := image.Rect(r.Min.X+4, top, r.Max.X-4, r.Max.Y)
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
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			i := (row+e.spriteScroll)*cols + col
			if i >= e.ss.Len() {
				return
			}
			cell := image.Rect(lr.Min.X+col*cw, lr.Min.Y+row*chh, lr.Min.X+(col+1)*cw-2, lr.Min.Y+(row+1)*chh-2)
			if i == e.curSprite {
				fill(gtx, cell, colOn())
			} else {
				fill(gtx, cell, colButton())
			}
			drawImage(gtx, e.thumb(i), cell.Min.Add(image.Pt(2, 2)), 2, 2)
			text(gtx, th, itoa(i), cell.Min.Add(image.Pt(3, 1)), colText(), 10)
		}
	}
}

// layoutTimeline draws the animation timeline: the animation, its speed and
// frames, and the play button.
func (e *Editor) layoutTimeline(gtx layout.Context, th *material.Theme, r image.Rectangle) {
	fill(gtx, r, colPanel())
	rowH := e.layout.rowH
	y := r.Min.Y + 2
	tr := e.tr
	ss := e.ss
	anims := ss.Animations()
	e.anim.clamp(ss)
	an, has := e.anim.current(ss)

	name := tr.T("gfx_anim_none")
	if has {
		name = an.Name
		if name == "" {
			name = tr.T("gfx_anim") + " " + itoa(e.anim.cur+1)
		}
		name += " (" + itoa(e.anim.cur+1) + "/" + itoa(len(anims)) + ")"
	}
	setAnim := func(f func(a *gfx.Animation)) {
		if !has {
			return
		}
		a := an
		f(&a)
		i := e.anim.cur
		e.assign(func() error { return ss.SetAnimation(i, a) })
		e.anim.clamp(ss)
	}
	e.row(gtx, th, 4, y, rowH-2, []item{
		{id: "ap", label: "<", w: 26, act: func() { e.anim.cur--; e.anim.frame = 0; e.anim.clamp(ss) }},
		{id: "alabel", label: name, w: 170},
		{id: "an", label: ">", w: 26, act: func() { e.anim.cur++; e.anim.frame = 0; e.anim.clamp(ss) }},
		{id: "anew", label: tr.T("gfx_anim_new"), act: func() {
			a := gfx.Animation{Name: tr.T("gfx_anim") + " " + itoa(len(anims)+1), Frames: []int{e.curSprite}, Speed: 4}
			e.assign(func() error { return ss.AddAnimation(a) })
			e.anim.cur = len(ss.Animations()) - 1
			e.anim.frame = 0
		}},
		{id: "adel", label: tr.T("gfx_anim_delete"), act: func() {
			if has {
				i := e.anim.cur
				e.SetPlaying(false, gtx.Now)
				e.assign(func() error { return ss.RemoveAnimation(i) })
				e.anim.clamp(ss)
			}
		}},
		{id: "app", label: tr.T("gfx_anim_pingpong"), on: has && an.PingPong, act: func() { setAnim(func(a *gfx.Animation) { a.PingPong = !a.PingPong }) }},
	})
	y += rowH
	speed := 0
	if has {
		speed = an.Speed
	}
	e.row(gtx, th, 4, y, rowH-2, []item{
		{id: "asl", label: "−", w: 26, act: func() { setAnim(func(a *gfx.Animation) { a.Speed = max(a.Speed-1, 1) }) }},
		{id: "aspeed", label: tr.T("gfx_anim_speed") + " " + itoa(speed), w: 130},
		{id: "asr", label: "+", w: 26, act: func() { setAnim(func(a *gfx.Animation) { a.Speed = min(a.Speed+1, 255) }) }},
		{id: "aplay", label: playLabel(e), on: e.anim.playing, w: 80, act: func() { e.SetPlaying(!e.anim.playing, gtx.Now) }},
		{id: "afadd", label: tr.T("gfx_frame_add"), act: func() {
			cur := e.curSprite
			setAnim(func(a *gfx.Animation) { a.Frames = append(a.Frames, cur) })
		}},
		{id: "afdel", label: tr.T("gfx_frame_remove"), act: func() {
			f := e.anim.frame
			setAnim(func(a *gfx.Animation) {
				if len(a.Frames) > 1 && f < len(a.Frames) {
					a.Frames = append(a.Frames[:f:f], a.Frames[f+1:]...)
				}
			})
		}},
	})
	y += rowH

	// The frames strip.
	if has {
		cw := 24*2 + 6
		strip := image.Rect(4, y, r.Max.X-4, r.Max.Y)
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
		for i, f := range an.Frames {
			cell := image.Rect(strip.Min.X+i*cw, strip.Min.Y, strip.Min.X+(i+1)*cw-2, strip.Max.Y)
			if cell.Max.X > strip.Max.X {
				break
			}
			if i == e.anim.frame {
				fill(gtx, cell, colOn())
			} else {
				fill(gtx, cell, colButton())
			}
			drawImage(gtx, e.thumb(f), cell.Min.Add(image.Pt(2, 2)), 2, 2)
			text(gtx, th, itoa(f), cell.Min.Add(image.Pt(3, 1)), colText(), 10)
		}
	}

	// Frames are asked for only while the preview plays.
	if at := e.wakeAt(gtx.Now); !at.IsZero() {
		e.Wakeups++
		gtx.Execute(op.InvalidateCmd{At: at})
	}
}

func playLabel(e *Editor) string {
	if e.anim.playing {
		return e.tr.T("gfx_anim_stop")
	}
	return e.tr.T("gfx_anim_play")
}
