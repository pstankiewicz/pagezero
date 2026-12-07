package gfx

import "testing"

// The cycle numbers below are the ones measured in VICE by
// internal/gfx/display/mux_probe_test.go; that test also checks the whole
// analysis against VICE.

func analyse(t *testing.T, sp []MuxSprite, opt MuxOptions) *MuxResult {
	t.Helper()
	r, err := MultiplexAnalyse(sp, opt)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// span returns the first and last line with n sprites, or -1.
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
			if l.Left != want || l.DMA != 0 || l.Fetched != 0 {
				t.Fatalf("%s line %d: %+v, want left %d", sys, i, l, want)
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

func TestMuxStallCycles(t *testing.T) {
	// One sprite holds the CPU 5 cycles; neighbours overlap (2k+3), sprites
	// with one between them touch (9), with two between them do not (10).
	for _, tc := range []struct {
		sys   MuxSystem
		slots []int
		want  int
	}{
		{MuxPAL, []int{1}, 5},
		{MuxPAL, []int{8}, 5},
		{MuxPAL, []int{1, 2}, 7},
		{MuxPAL, []int{1, 3}, 9},
		{MuxPAL, []int{1, 4}, 10},
		{MuxNTSC, []int{3, 4, 5}, 9},
		{MuxPAL, []int{1, 2, 3, 4, 5, 6, 7, 8}, 19},
		{MuxNTSC, []int{1, 2, 3, 4, 5, 6, 7, 8}, 19},
	} {
		var sp []MuxSprite
		for _, s := range tc.slots {
			sp = append(sp, MuxSprite{Y: 100, Slot: s})
		}
		r := analyse(t, sp, MuxOptions{System: tc.sys, NoBadLines: true})
		if got := r.Lines[100].DMA; got != tc.want {
			t.Errorf("%s slots %v: %d cycles, want %d", tc.sys, tc.slots, got, tc.want)
		}
		if got := r.Lines[100].Left; got != tc.sys.Cycles()-tc.want {
			t.Errorf("%s slots %v: %d left", tc.sys, tc.slots, got)
		}
	}
}

func TestMuxEightAndNine(t *testing.T) {
	var sp []MuxSprite
	for i := 0; i < 8; i++ {
		sp = append(sp, MuxSprite{Y: 100})
	}
	r := analyse(t, sp, MuxOptions{YScroll: 3})
	// Shown on lines 101-121, fetched in the cycles of lines 100-120.
	if f, l := span(r, 8); f != 101 || l != 121 {
		t.Errorf("8 sprites on lines %d-%d, want 101-121", f, l)
	}
	if len(r.Over) != 0 || r.Max != 8 {
		t.Errorf("8 sprites overload: %v max %d", r.Over, r.Max)
	}
	if got := r.Lines[100]; got.Fetched != 8 || got.DMA != 19 || got.Left != 63-19 {
		t.Errorf("line 100: %+v", got)
	}
	if got := r.Lines[121]; got.Fetched != 0 || got.Left != 63 {
		t.Errorf("line 121: %+v", got)
	}
	// 107 is a bad line: 43 + 19 cycles, one is left.
	if got := r.Lines[107]; !got.BadLine || got.Left != 1 {
		t.Errorf("line 107: %+v", got)
	}
	if r.MinLeft != 1 || r.MinLeftLine != 107 {
		t.Errorf("min left %d at %d", r.MinLeft, r.MinLeftLine)
	}
	// A ninth sprite 10 lines lower: 9 on lines 111-121.
	sp = append(sp, MuxSprite{Y: 110})
	r = analyse(t, sp, MuxOptions{YScroll: 3})
	if len(r.Over) != 1 || r.Over[0] != (MuxRange{First: 111, Last: 121, Max: 9}) {
		t.Fatalf("over: %+v", r.Over)
	}
	if r.Max != 9 || r.Lines[115].Sprites != 9 || r.Lines[115].Fetched != 8 {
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

func TestMuxManySprites(t *testing.T) {
	var sp []MuxSprite
	for i := 0; i < 20; i++ {
		sp = append(sp, MuxSprite{Y: 60})
	}
	r := analyse(t, sp, MuxOptions{YScroll: 3})
	for _, l := range r.Lines {
		if l.Left < 0 || l.DMA > 19 || l.Fetched > 8 {
			t.Fatalf("%+v", l)
		}
	}
	if r.Max != 20 || len(r.Over) != 1 {
		t.Errorf("max %d over %v", r.Max, r.Over)
	}
}

func TestMuxAutoSlots(t *testing.T) {
	// Sprites without a slot are dealt out in the order of Y: the first
	// is hardware sprite 0, the ninth is 0 again.
	got := muxSlots([]MuxSprite{{Y: 30}, {Y: 10}, {Y: 20}, {Y: 10, Slot: 6}, {Y: 10}})
	if got[3] != 5 {
		t.Errorf("explicit slot: %v", got)
	}
	// Order of Y, then of the list: ranks 0.. are Y10 (idx 1), Y10 (3), Y10 (4), Y20 (2), Y30 (0).
	if got[1] != 0 || got[4] != 2 || got[2] != 3 || got[0] != 4 {
		t.Errorf("slots %v", got)
	}
	var sp []MuxSprite
	for i := 0; i < 10; i++ {
		sp = append(sp, MuxSprite{Y: i})
	}
	s := muxSlots(sp)
	if s[0] != 0 || s[7] != 7 || s[8] != 0 || s[9] != 1 {
		t.Errorf("rotation %v", s)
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
	if f, l := span(r, 1); f != 0 || l != 262 {
		t.Errorf("NTSC Y250: first %d last %d", f, l)
	}
	for i := 9; i < 251; i++ {
		if r.Lines[i].Sprites != 0 {
			t.Fatalf("line %d has a sprite", i)
		}
	}
	for _, i := range []int{0, 8, 251, 262} {
		if r.Lines[i].Sprites != 1 {
			t.Errorf("line %d has %d sprites", i, r.Lines[i].Sprites)
		}
	}
	// The fetch for line 0 is in the cycles of the last line.
	if got := r.Lines[262]; got.Fetched != 1 || got.DMA != 5 {
		t.Errorf("last line: %+v", got)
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
	// NTSC Y 3: the run started at line 259 is still going at line 3, so
	// the match there does nothing (as measured in VICE): lines 260-262 and
	// 0-17 show the sprite, lines 18-259 do not.
	r = analyse(t, []MuxSprite{{Y: 3}}, MuxOptions{System: MuxNTSC})
	n = 0
	for i, l := range r.Lines {
		n += l.Sprites
		if l.Sprites == 1 != (i <= 17 || i >= 260) {
			t.Errorf("line %d: %d sprites", i, l.Sprites)
		}
	}
	if n != 21 {
		t.Errorf("NTSC Y3: %d lines", n)
	}
}

func TestMuxBadLineWithSprites(t *testing.T) {
	// The fetch of 3 sprites (slots 0-2: 9 cycles) and the bad line add up.
	sp := []MuxSprite{{Y: 50}, {Y: 50}, {Y: 50}}
	r := analyse(t, sp, MuxOptions{YScroll: 3})
	l := r.Lines[51]
	if !l.BadLine || l.DMA != 9 || l.Left != 63-43-9 {
		t.Errorf("%+v", l)
	}
	n := analyse(t, sp, MuxOptions{System: MuxNTSC, YScroll: 3}).Lines[51]
	if n.Left != 65-43-9 {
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
	for _, s := range []MuxSprite{{Y: -1}, {Y: 256}, {Slot: 9}, {Slot: -1}} {
		if _, err := MultiplexAnalyse([]MuxSprite{s}, MuxOptions{}); err == nil {
			t.Errorf("%+v accepted", s)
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
	want := []MuxSprite{{Y: 10}, {Y: 20, ExpandY: true}, {Y: 30, ExpandY: true}}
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
