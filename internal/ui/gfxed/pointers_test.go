package gfxed

import (
	"bytes"
	"testing"

	"pagezero/internal/gfx"
)

func TestAnimationPointersFollowThePlayingOrder(t *testing.T) {
	ed, err := NewEditor(tr(t), gfx.NewSpriteSet(4))
	if err != nil {
		t.Fatal(err)
	}
	if ed.SpriteCount() != 4 || len(ed.Animations()) != 0 {
		t.Fatalf("%d sprites, %d animations", ed.SpriteCount(), len(ed.Animations()))
	}
	if err := ed.ss.AddAnimation(gfx.Animation{Name: "walk", Frames: []int{0, 1, 2}, PingPong: true, Speed: 3}); err != nil {
		t.Fatal(err)
	}
	got, err := ed.AnimationPointers(0, 0x2000)
	if err != nil || !bytes.Equal(got, []byte{0x80, 0x81, 0x82, 0x81}) {
		t.Fatalf("%x %v", got, err)
	}
	if _, err := ed.AnimationPointers(0, 0x2001); err == nil {
		t.Fatal("misaligned address accepted")
	}
	if _, err := ed.AnimationPointers(5, 0x2000); err == nil {
		t.Fatal("missing animation accepted")
	}
}
