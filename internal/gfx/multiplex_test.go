package gfx

import "testing"

func analyse(t *testing.T, sp []MuxSprite, opt MuxOptions) *MuxResult {
	t.Helper()
	r, err := MultiplexAnalyse(sp, opt)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// lines returns the first and last line with n sprites, or -1.
func span(r *MuxResult, n int) (first, last int) {
	first, last = -1, -1
	for i, l := range r.Lines {
		if l.Sprites == n {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	return
}

func TestMuxEmpty(t *testing.T) {
	for _, sys := range []MuxSystem{MuxPAL, MuxNTSC} {
		r := analyse(t, nil, MuxOptions{System: sys, YScroll: 3})
		if len(r.Lines) != sys.Lines() || r.Max != 0 || len(r.Over) != 0 {
			t.Fatalf("%s: %d lines, max %d", sys, len(r.Lines), r.Max)
		}
		bad := 0
		for i, l := range r.Lines {
			want := sys.Cycles()
			if l.BadLine {
				bad++
				want -= BadLineCycles
				if i < 48 || i > 247 || i&7 != 3 {
					t.Errorf("%s: line %d is a bad line", sys, i)
				}
			}
			if l.Left != want || l.DMA != 0 {
				t.Fatalf("%s line %d: left %d dma %d, want left %d", sys, i, l.Left, l.DMA, want)
			}
		}
		if bad != 25 {
			t.Errorf("%s: %d bad lines", sys, bad)
		}
		if r.MinLeft != sys.Cycles()-BadLineCycles || r.MinLeftLine != 51 {
			t.Errorf("%s: min left %d at %d", sys, r.MinLeft, r.MinLeftLine)
		}
	}
	if r := analyse(t, nil, MuxOptions{YScroll: 3, NoBadLines: true}); r.MinLeft != 63 {
		t.Errorf("no bad lines: min left %d", r.MinLeft)
	}
	if PALCycles := MuxPAL.Cycles() - BadLineCycles; PALCycles != 23 {
		t.Errorf("a PAL bad line leaves %d cycles, want 23", PALCycles)
	}
}

func TestMuxBadLineYScroll(t *testing.T) {
	for ys := 0; ys < 8; ys++ {
		r := analyse(t, nil, MuxOptions{YScroll: ys})
		n, first, last := 0, -1, -1
		for i, l := range r.Lines {
			if l.BadLine {
				n++
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		if n != 25 || first != 48+ys || last != 240+ys {
			t.Errorf("yscroll %d: %d bad lines from %d to %d", ys, n, first, last)
		}
	}
}

func TestMuxEightAndNine(t *testing.T) {
	var sp []MuxSprite
	for i := 0; i < 8; i++ {
		sp = append(sp, MuxSprite{Y: 100})
	}
	r := analyse(t, sp, MuxOptions{YScroll: 3})
	if f, l := span(r, 8); f != 101 || l != 121 {
		t.Errorf("8 sprites on lines %d-%d, want 101-121", f, l)
	}
	if len(r.Over) != 0 || r.Max != 8 {
		t.Errorf("8 sprites overload: %v max %d", r.Over, r.Max)
	}
	if got := r.Lines[102]; got.DMA != 16 || got.Left != 63-16 {
		t.Errorf("line 102: %+v", got)
	}
	// 107 is 107&7 == 3: a bad line with 8 sprites.
	if got := r.Lines[107]; !got.BadLine || got.Left != 63-40-16 {
		t.Errorf("line 107: %+v", got)
	}
	if r.MinLeft != 7 || r.MinLeftLine != 107 {
		t.Errorf("min left %d at %d", r.MinLeft, r.MinLeftLine)
	}
	// A ninth sprite 10 lines lower: 9 on lines 111-121.
	sp = append(sp, MuxSprite{Y: 110})
	r = analyse(t, sp, MuxOptions{YScroll: 3})
	if len(r.Over) != 1 || r.Over[0] != (MuxRange{First: 111, Last: 121, Max: 9}) {
		t.Fatalf("over: %+v", r.Over)
	}
	if r.Max != 9 || r.Lines[115].Sprites != 9 || r.Lines[115].DMA != 16 {
		t.Errorf("9 sprites: %+v", r.Lines[115])
	}
	// Two separate runs: 8 sprites at Y 190 and a ninth at Y 200 (lines 201-211).
	sp = append(sp, MuxSprite{Y: 200})
	for i := 0; i < 8; i++ {
		sp = append(sp, MuxSprite{Y: 190})
	}
	r = analyse(t, sp, MuxOptions{YScroll: 3})
	if len(r.Over) != 2 || r.Over[1].First != 201 || r.Over[1].Last != 211 {
		t.Errorf("over: %+v", r.Over)
	}
}

func TestMuxStarvedLine(t *testing.T) {
	// A system where the DMA could take everything cannot happen with 8
	// sprites, but Left never goes below 0.
	var sp []MuxSprite
	for i := 0; i < 20; i++ {
		sp = append(sp, MuxSprite{Y: 60})
	}
	r := analyse(t, sp, MuxOptions{YScroll: 3})
	for _, l := range r.Lines {
		if l.Left < 0 || l.DMA > 16 {
			t.Fatalf("%+v", l)
		}
	}
	if r.Max != 20 || len(r.Over) != 1 {
		t.Errorf("max %d over %v", r.Max, r.Over)
	}
}

func TestMuxExpandedHeight(t *testing.T) {
	r := analyse(t, []MuxSprite{{Y: 60, ExpandY: true}, {Y: 60}}, MuxOptions{})
	if f, l := span(r, 2); f != 61 || l != 81 {
		t.Errorf("both: %d-%d", f, l)
	}
	if f, l := span(r, 1); f != 82 || l != 102 {
		t.Errorf("expanded alone: %d-%d", f, l)
	}
}

func TestMuxYWrap(t *testing.T) {
	// Y 255 expanded runs to line 297 on PAL (the frame has 312 lines).
	r := analyse(t, []MuxSprite{{Y: 255, ExpandY: true}}, MuxOptions{})
	if f, l := span(r, 1); f != 256 || l != 297 {
		t.Errorf("PAL Y255: %d-%d", f, l)
	}
	// On NTSC the frame ends at line 262: the sprite goes on at line 0.
	r = analyse(t, []MuxSprite{{Y: 250}}, MuxOptions{System: MuxNTSC})
	if got := r.Lines[262].Sprites; got != 1 {
		t.Errorf("NTSC line 262: %d", got)
	}
	if f, l := span(r, 1); f != 0 || l != 262 {
		t.Errorf("NTSC Y250: first %d last %d", f, l)
	}
	for i := 9; i < 251; i++ {
		if r.Lines[i].Sprites != 0 {
			t.Fatalf("line %d has a sprite", i)
		}
	}
	for _, i := range []int{0, 8, 251} {
		if r.Lines[i].Sprites != 1 {
			t.Errorf("line %d has %d sprites", i, r.Lines[i].Sprites)
		}
	}
	// A low Y is compared with the low 8 bits of the raster: Y 10 shows
	// again from line 267 on PAL.
	r = analyse(t, []MuxSprite{{Y: 10}}, MuxOptions{})
	n := 0
	for i, l := range r.Lines {
		if l.Sprites == 1 {
			n++
			if !(i >= 11 && i <= 31 || i >= 267 && i <= 287) {
				t.Errorf("line %d", i)
			}
		}
	}
	if n != 42 {
		t.Errorf("%d lines with the sprite, want 42", n)
	}
	// Y 56 does not come again on PAL (312 lines): 56+256 = 312.
	r = analyse(t, []MuxSprite{{Y: 56}}, MuxOptions{})
	n = 0
	for _, l := range r.Lines {
		n += l.Sprites
	}
	if n != 21 {
		t.Errorf("Y56: %d lines", n)
	}
	// A run that restarts while it still shows counts the line once:
	// NTSC Y 3 runs 4-24, comes again at 259 and wraps over 0-20.
	r = analyse(t, []MuxSprite{{Y: 3}}, MuxOptions{System: MuxNTSC})
	if r.Max != 1 {
		t.Errorf("a sprite counted twice on a line: max %d", r.Max)
	}
}

func TestMuxBadLineWithSprites(t *testing.T) {
	// The sprite DMA and the bad line add up.
	sp := []MuxSprite{{Y: 40}, {Y: 40}, {Y: 40}}
	r := analyse(t, sp, MuxOptions{YScroll: 3})
	l := r.Lines[51]
	if !l.BadLine || l.DMA != 6 || l.Left != 63-40-6 {
		t.Errorf("%+v", l)
	}
	n := analyse(t, sp, MuxOptions{System: MuxNTSC, YScroll: 3}).Lines[51]
	if n.Left != 65-40-6 {
		t.Errorf("NTSC %+v", n)
	}
}

func TestMuxLimits(t *testing.T) {
	if _, err := MultiplexAnalyse(make([]MuxSprite, MaxMuxSprites+1), MuxOptions{}); err == nil {
		t.Error("too many sprites accepted")
	}
	if _, err := MultiplexAnalyse(make([]MuxSprite, MaxMuxSprites), MuxOptions{}); err != nil {
		t.Error(err)
	}
	for _, s := range []MuxSprite{{Y: -1}, {Y: 256}} {
		if _, err := MultiplexAnalyse([]MuxSprite{s}, MuxOptions{}); err == nil {
			t.Errorf("Y %d accepted", s.Y)
		}
	}
	for _, o := range []MuxOptions{{YScroll: 8}, {YScroll: -1}, {System: 2}} {
		if _, err := MultiplexAnalyse(nil, o); err == nil {
			t.Errorf("%+v accepted", o)
		}
	}
}

func TestMuxSpritesFromSet(t *testing.T) {
	set := NewSpriteSet(2)
	set.Sprite(1).SetExpand(false, true)
	got, err := set.MuxSprites([]SpritePlacement{{0, 0, 10}, {1, 0, 20}, {1, 100, 30}})
	if err != nil {
		t.Fatal(err)
	}
	want := []MuxSprite{{10, false}, {20, true}, {30, true}}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if _, err := set.MuxSprites([]SpritePlacement{{5, 0, 0}}); err == nil {
		t.Error("unknown sprite accepted")
	}
	if _, err := set.MuxSprites([]SpritePlacement{{0, 0, 300}}); err == nil {
		t.Error("Y 300 accepted")
	}
}

func BenchmarkMultiplexAnalyse(b *testing.B) {
	sp := make([]MuxSprite, MaxMuxSprites)
	for i := range sp {
		sp[i] = MuxSprite{Y: i * 7 % 256, ExpandY: i%3 == 0}
	}
	for i := 0; i < b.N; i++ {
		if _, err := MultiplexAnalyse(sp, MuxOptions{YScroll: 3}); err != nil {
			b.Fatal(err)
		}
	}
}
