package gfxed

import (
	"fmt"
	"image"
	"pagezero/internal/i18n"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/motion"
)

// formerActions are the buttons of the graphics editors before the tool
// palette, the properties panel and the steppers (the ids they had), and
// the controls that do the same now. Every one must still be on the screen.
// A label that only showed a value (Fit 18, Sprite 0/4, Speed 4) is the
// value of a stepper or a text now and is not listed.
var formerActions = []struct {
	kind  string
	old   string
	now   string // the id of the control that does it now
	notes string
}{
	// Shared by all kinds: tools, history, transforms, clipboard, view.
	{"all", "tool0..tool7", "tool0 tool1 tool2 tool3 tool4 tool5 tool6 tool7", "tool palette"},
	{"all", "undo redo", "undo redo", "top bar, icons"},
	{"all", "fliph flipv rot", "fliph flipv rot", "tool palette, icons"},
	{"all", "shl shr shu shd", "shl shr shu shd", "tool palette, arrows"},
	{"all", "swap clear copy paste", "swap clear copy paste", "top bar, icons"},
	{"all", "pal0..pal15", "pal0 pal1 pal2 pal3 pal4 pal5 pal6 pal7 pal8 pal9 pal10 pal11 pal12 pal13 pal14 pal15", "swatches"},
	{"all", "tgt0", "tgt0", "colour slots"},
	{"all", "gchar gpix", "gchar gpix", "top bar, toggles"},
	{"all", "zout zin zfit", "zout zin zfit", "top bar"},
	{"all", "pal (palette)", "pal", "top bar"},
	{"bitmap", "graster", "graster", "top bar; only where raster lines are drawn"},
	{"screen", "graster", "graster", "top bar"},
	{"charset", "cmc", "cmc", "properties"},
	{"charset", "live", "live", "properties: Live in VICE"},
	{"screen", "mstd mmc mecm", "mstd mmc mecm", "segmented"},
	{"screen", "font", "font", "properties"},
	{"sprites", "smc sx sy sov smux", "smc sx sy sov smux", "properties, toggles"},
	{"sprites", "sadd sdel", "sadd sdel", "properties, icons"},
	{"sprites", "ap an anew adel app", "ap an anew adel app", "animation bar"},
	{"sprites", "asl asr (speed)", "asl asr aspeed", "stepper"},
	{"sprites", "aplay afadd afdel", "aplay afadd afdel", "animation bar"},
	{"sprites", "(new) previous/next frame", "afp afn", "animation bar"},
	{"bitmap", "live", "live", "properties"},
	{"tiles", "tmh tmm tme tcg tct tcc tver", "tmh tmm tme tcg tct tcc tver", "segmented"},
	{"tiles", "tcp tcn tca tcd", "tcp tcn tca tcd", "char stepper"},
	{"tiles", "ttp ttn tta ttd", "ttp ttn tta ttd", "tile stepper"},
	{"tiles", "tmwd tmwi tmhd tmhi tmfill", "tmwd tmwi tmhd tmhi tmfill", "map size steppers"},
	{"tiles", "tszd tszi ttzd ttzi tmzd tmzi", "tszd tszi ttzd ttzi tmzd tmzi", "zoom steppers"},
	{"tiles", "tmtp tmtr tmtf tmts", "tmtp tmtr tmtf tmts", "tool palette, map section"},
	{"tiles", "tmcp tmps tmf40 tmf38", "tmcp tmps tmf40 tmf38", "tile bar"},
	{"tiles", "ttcp ttps ttdup ttfh ttfv ttrot ttrotl ttch topt", "ttcp ttps ttdup ttfh ttfv ttrot ttrotl ttch topt", "tile bar"},
	{"tiles", "ttagd ttagi tmatd tmati", "ttagd ttagi tmatd tmati", "steppers"},
	{"tiles", "live livecol", "live livecol", "live row"},
	{"mux", "mpal mntsc mbad madd mdel myd10 myd1 myi1 myi10", "mpal mntsc mbad madd mdel myd10 myd1 myi1 myi10", "multiplexer bar"},
	{"mux", "mys (cycled)", "mysd mysi", "stepper"},
	{"ifli", "fva fvb fvm fvf fedv fbug", "fva fvb fvm fvf fedv fbug", "properties"},
}

func chromeHarness(t *testing.T, kind string, size image.Point) *harness {
	t.Helper()
	var m any
	switch kind {
	case "charset":
		m = gfx.NewCharset(false)
	case "screen":
		m = gfx.NewTextScreen(gfx.TextStandard)
	case "sprites", "mux":
		ss := gfx.NewSpriteSet(3)
		_ = ss.AddAnimation(gfx.Animation{Name: "a", Frames: []int{0, 1, 2}, Speed: 4})
		ss.ClearHistory()
		m = ss
	case "bitmap":
		m = gfx.NewBitmap(true)
	case "tiles":
		tm, err := gfx.NewTileMap(gfx.TileMulti, 2, 2, 8, 6)
		if err != nil {
			t.Fatal(err)
		}
		m = tm
	case "ifli":
		m = gfx.NewFLI(gfx.IFLI)
	}
	h := newHarness(t, m)
	if kind == "mux" {
		h.ed.SetMuxOpen(true)
	}
	h.size = size
	h.settle()
	return h
}

func kindsOf(kind string) []string {
	if kind == "all" {
		return []string{"charset", "screen", "sprites", "bitmap", "tiles", "ifli"}
	}
	return []string{kind}
}

func TestEveryFormerActionIsReachable(t *testing.T) {
	for _, size := range []image.Point{{1100, 700}, {640, 560}} {
		hs := map[string]*harness{}
		for _, a := range formerActions {
			for _, k := range kindsOf(a.kind) {
				h := hs[k]
				if h == nil {
					h = chromeHarness(t, k, size)
					hs[k] = h
				}
				for _, id := range strings.Fields(a.now) {
					r, ok := h.ed.rects[id]
					if !ok && k == "tiles" && h.ed.tiles.barsNat > 0 {
						// The bars of a tile/map project scroll when the map needs the room.
						h.ed.tiles.barsScroll = 1 << 20
						h.settle()
						r, ok = h.ed.rects[id]
						h.ed.tiles.barsScroll = 0
						h.settle()
					}
					if !ok {
						t.Errorf("%v %s: %s (was %s) is not on the screen", size, k, id, a.old)
						continue
					}
					if r.Min.X < 0 || r.Max.X > size.X || r.Empty() {
						t.Errorf("%v %s: %s is at %v, outside the editor", size, k, id, r)
					}
				}
			}
		}
	}
}

// TestChromeHasNoOverlaps lays every kind out wide and narrow: no two
// controls overlap.
func TestChromeHasNoOverlaps(t *testing.T) {
	for _, size := range []image.Point{{1100, 700}, {640, 560}, {520, 480}} {
		for _, k := range []string{"charset", "screen", "sprites", "mux", "bitmap", "tiles", "ifli"} {
			h := chromeHarness(t, k, size)
			ids := make([]string, 0, len(h.ed.rects))
			for id := range h.ed.rects {
				ids = append(ids, id)
			}
			for i, a := range ids {
				for _, b := range ids[i+1:] {
					ra, rb := h.ed.rects[a], h.ed.rects[b]
					if !ra.Intersect(rb).Empty() {
						t.Errorf("%v %s: %s %v overlaps %s %v", size, k, a, ra, b, rb)
					}
				}
			}
		}
	}
}

func TestColourSlotThenSwatch(t *testing.T) {
	h := newHarness(t, gfx.NewSpriteSet(2))
	ss := h.ed.Model().(*gfx.SpriteSet)
	h.button("smc") // multicolour: slots MC1, sprite colour, MC2, background
	h.button("tgt2")
	if h.ed.target != 2 || h.ed.ink != 3 {
		t.Fatalf("slot 2: target %d ink %d, want 2 and pen 3", h.ed.target, h.ed.ink)
	}
	h.button("pal5")
	if _, _, mc2 := ss.Colours(); mc2 != 5 {
		t.Fatalf("multicolour 2 is %d, want 5", mc2)
	}
	// The slot shows its new colour and the swatch is marked.
	if c := h.ed.cSlots[2]; c.colour != 5 || !c.on {
		t.Fatalf("slot after the swatch: %+v", c)
	}
	h.button("tgt1")
	h.button("pal9")
	if ss.Sprite(0).Colour() != 9 {
		t.Fatalf("sprite colour %d, want 9", ss.Sprite(0).Colour())
	}
	// A bitmap's paper is the swatch's secondary click.
	b := newHarness(t, gfx.NewBitmap(false))
	p, _ := b.ed.itemPoint("pal7")
	b.pointer(pointer.Press, p, pointer.ButtonSecondary)
	b.pointer(pointer.Release, p, 0)
	if b.ed.paper != 7 {
		t.Fatalf("paper %d, want 7", b.ed.paper)
	}
}

func TestToolPaletteHitAreas(t *testing.T) {
	h := newHarness(t, gfx.NewCharset(false))
	for tl := Tool(0); tl < numTools; tl++ {
		r := h.ed.rects[toolIDs[tl]]
		if r.Dx() < 24 || r.Dy() < 24 {
			t.Fatalf("tool %d is %v, smaller than 24 dp", tl, r)
		}
		// A click near the corner of the area selects the tool.
		h.click(r.Min.Add(image.Pt(2, 2)))
		if h.ed.tool != tl {
			t.Fatalf("click on tool %d gave %d", tl, h.ed.tool)
		}
		for i := Tool(0); i < numTools; i++ {
			c := h.ed.cTools[i]
			if c.on != (i == tl) {
				t.Fatalf("tool %d selected, %d drawn on=%v", tl, i, c.on)
			}
		}
	}
	// The filled shapes draw their icon filled.
	if !h.ed.cTools[ToolRectFill].fill || !h.ed.cTools[ToolEllipseFill].fill || h.ed.cTools[ToolRect].fill {
		t.Fatal("filled tools are not marked")
	}
}

func TestTogglesShowTheirState(t *testing.T) {
	h := newHarness(t, gfx.NewBitmap(false))
	find := func(id string) ctl {
		for _, c := range h.ed.cBar {
			if c.id == id {
				return c
			}
		}
		t.Fatalf("no %s", id)
		return ctl{}
	}
	for _, id := range []string{"gchar", "gpix", "graster"} {
		before := find(id).on
		h.button(id)
		if c := find(id); c.on == before || !c.tog {
			t.Fatalf("%s: on %v after a click, was %v", id, c.on, before)
		}
	}
	if !h.ed.gridChar || !h.ed.gridPixel || !h.ed.gridRaster {
		t.Fatal("grids not on")
	}
	// Zoom: in, out, fit.
	h.button("zin")
	z := h.ed.Zoom()
	if h.ed.zoom == 0 || find("zfit").on {
		t.Fatal("zoom in left fit on")
	}
	h.button("zout")
	if h.ed.Zoom() != z-1 {
		t.Fatalf("zoom out: %d, want %d", h.ed.Zoom(), z-1)
	}
	h.button("zfit")
	if h.ed.zoom != 0 || !find("zfit").on {
		t.Fatal("fit not on")
	}
	h.button("pal")
	if h.ed.palIdx != 1 {
		t.Fatalf("palette %d", h.ed.palIdx)
	}
}

func TestAnimationControls(t *testing.T) {
	h := newHarness(t, gfx.NewSpriteSet(3))
	ss := h.ed.Model().(*gfx.SpriteSet)
	h.button("anew")
	if ss.NumAnimations() != 1 {
		t.Fatalf("%d animations", ss.NumAnimations())
	}
	h.ed.SetSprite(2)
	h.settle()
	h.button("afadd")
	h.ed.SetSprite(1)
	h.settle()
	h.button("afadd")
	an, _ := ss.AnimationAt(0)
	if len(an.Frames) != 3 || an.Frames[1] != 2 || an.Frames[2] != 1 {
		t.Fatalf("frames %v", an.Frames)
	}
	h.button("afn")
	h.button("afn")
	if h.ed.anim.frame != 2 || h.ed.CurrentSprite() != 1 {
		t.Fatalf("next frame: frame %d sprite %d", h.ed.anim.frame, h.ed.CurrentSprite())
	}
	h.button("afn") // wraps
	if h.ed.anim.frame != 0 || h.ed.CurrentSprite() != 0 {
		t.Fatalf("wrap: frame %d sprite %d", h.ed.anim.frame, h.ed.CurrentSprite())
	}
	h.button("afp")
	if h.ed.anim.frame != 2 {
		t.Fatalf("previous frame wraps to %d", h.ed.anim.frame)
	}
	h.button("asr")
	h.button("asr")
	h.button("asl")
	if an, _ := ss.AnimationAt(0); an.Speed != 5 {
		t.Fatalf("speed %d, want 5", an.Speed)
	}
	// The wheel over the speed steps it too.
	r := h.ed.rects["aspeed"]
	h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: floatPt(r.Min.Add(r.Size().Div(2))), Scroll: floatPt(image.Pt(0, -1))})
	h.settle()
	if an, _ := ss.AnimationAt(0); an.Speed != 6 {
		t.Fatalf("speed after the wheel %d, want 6", an.Speed)
	}
	h.button("app")
	if an, _ := ss.AnimationAt(0); !an.PingPong {
		t.Fatal("ping-pong not on")
	}
	h.button("aplay")
	if !h.ed.Playing() {
		t.Fatal("not playing")
	}
	h.button("aplay")
	if h.ed.Playing() {
		t.Fatal("still playing")
	}
	h.button("afdel")
	if an, _ := ss.AnimationAt(0); len(an.Frames) != 2 {
		t.Fatalf("frames after remove %v", an.Frames)
	}
	h.button("adel")
	if ss.NumAnimations() != 0 {
		t.Fatal("animation not deleted")
	}
	// Without an animation its controls are off and do nothing.
	h.button("asr")
	if h.ed.Status() != "" && strings.Contains(h.ed.Status(), "panic") {
		t.Fatal(h.ed.Status())
	}
}

func TestTooltipNamesAndKeys(t *testing.T) {
	h := newHarness(t, gfx.NewCharset(false))
	h.ed.KeyText = func(n key.Name, m key.Modifiers) string {
		s := ""
		if m.Contain(key.ModShortcut) {
			s = "Mod+"
		}
		if m.Contain(key.ModShift) {
			s += "Shift+"
		}
		return s + string(n)
	}
	var name, keys string
	TipSpy = func(n, k string) { name, keys = n, k }
	defer func() { TipSpy = nil }()
	for _, c := range []struct{ id, name, keys string }{
		{"tool0", h.ed.tr.T("gfx_tool_pencil"), "B"},
		{"undo", h.ed.tr.T("gfx_undo"), "Mod+Z"},
		{"redo", h.ed.tr.T("gfx_redo"), "Mod+Shift+Z"},
	} {
		name, keys = "", ""
		p, _ := h.ed.itemPoint(c.id)
		h.pointer(pointer.Move, p, 0)
		if name != "" {
			t.Fatalf("%s: tooltip before the delay", c.id)
		}
		h.now = h.now.Add(tipDelay + time.Millisecond)
		h.settle()
		if name != c.name || keys != c.keys {
			t.Fatalf("%s: tooltip %q %q, want %q %q", c.id, name, keys, c.name, c.keys)
		}
		h.pointer(pointer.Move, image.Pt(h.size.X/2, h.size.Y-4), 0)
	}
}

// TestChromeAllocatesNothing builds the controls of every part of every
// kind again and again: once the slices have grown, nothing is allocated.
func TestChromeAllocatesNothing(t *testing.T) {
	for _, k := range []string{"charset", "screen", "sprites", "bitmap", "tiles", "ifli", "mux"} {
		h := chromeHarness(t, k, image.Pt(1100, 700))
		e := h.ed
		build := func() {
			e.cBar = e.topBar(e.cBar[:0])
			e.cTools = e.toolPalette(e.cTools[:0])
			e.cSlots = e.slotCtls(e.cSlots[:0])
			e.cSlots = e.swatchCtls(e.cSlots, true)
			e.cKind, _ = e.kindCtls(e.cKind[:0])
			switch e.Kind {
			case KindSprites:
				e.cAnim = e.animCtls(e.cAnim[:0])
				e.cMux = e.muxCtls(e.cMux[:0])
			case KindTiles:
				e.cTile = e.tileCtls(e.cTile[:0])
			}
		}
		build()
		if n := testing.AllocsPerRun(50, build); n != 0 {
			t.Errorf("%s: %.1f allocations per build of the controls", k, n)
		}
	}
}

// TestIdleChromeAsksForNoFrames draws every kind with the pointer away: no
// frame is asked for.
func TestIdleChromeAsksForNoFrames(t *testing.T) {
	for _, k := range []string{"charset", "screen", "sprites", "mux", "bitmap", "tiles", "ifli"} {
		h := chromeHarness(t, k, image.Pt(1100, 700))
		// The text fields lay their text out once after a resize.
		for i := 0; i < 3; i++ {
			h.settle()
		}
		h.router.WakeupTime() // reported until it is read
		h.settle()
		for i := 0; i < 4; i++ {
			h.frame()
			if at, ok := h.router.WakeupTime(); ok {
				t.Errorf("%s: frame %d asks for another at %v while idle", k, i, at)
			}
		}
	}
}

// In the editor of a 900 px window (about 650 px wide) the sprite
// properties keep two toggles to a row, also with the longer Polish
// labels, and no control overlaps another.
func TestSpritePropsFitTwoPerRow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := chromeHarness(t, "sprites", image.Pt(655, 520))
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.ed.tr = tr
		h.settle()
		sov, smux, sx, sy := h.ed.rects["sov"], h.ed.rects["smux"], h.ed.rects["sx"], h.ed.rects["sy"]
		if sov.Empty() || smux.Empty() || sov.Min.Y != smux.Min.Y {
			t.Errorf("%s: overlay %v and multiplexer %v are not on one row", lang, sov, smux)
		}
		if sx.Min.Y != sy.Min.Y {
			t.Errorf("%s: X2 %v and Y2 %v are not on one row", lang, sx, sy)
		}
		for id, r := range h.ed.rects {
			for id2, r2 := range h.ed.rects {
				if id < id2 && !r.Intersect(r2).Empty() {
					t.Errorf("%s: %s %v overlaps %s %v", lang, id, r, id2, r2)
				}
			}
		}
	}
}

// The hover of a control fades: while it runs a frame is due, and once it
// has ended the editor is idle again. With Reduce motion it jumps at once.
func TestHoverFadesAndEndsIdle(t *testing.T) {
	defer motion.SetReduced(false)
	for _, reduced := range []bool{false, true} {
		motion.SetReduced(reduced)
		h := chromeHarness(t, "sprites", image.Pt(1100, 700))
		h.settle()
		p, ok := h.ed.itemPoint("undo")
		if !ok {
			t.Fatal("no undo control")
		}
		h.pointer(pointer.Move, p, 0)
		h.router.WakeupTime() // reported until it is read
		h.frame()
		_, due := h.router.WakeupTime()
		if !reduced && !due {
			t.Error("no frame asked for while the hover fades in")
		}
		if v := h.ed.hoverV["undo"]; v == nil || v.Running(h.now) == reduced {
			t.Errorf("reduced=%v: the fade's running state is wrong", reduced)
		}
		h.now = h.now.Add(motion.Duration + tipDelay + time.Millisecond)
		h.settle()
		h.settle()
		h.router.WakeupTime()
		h.frame()
		if at, ok := h.router.WakeupTime(); ok {
			t.Errorf("reduced=%v: still a frame due at %v after the fade", reduced, at)
		}
	}
}

// The "Show" switches of the FLI editor keep the full width of their labels
// in a narrow window, in Polish too: the second wraps below the first
// instead of both being squeezed and cut (A17-P1).
func TestFLIShowSwitchesAreNotCut(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, w := range []int{600} {
			h := chromeHarness(t, "ifli", image.Pt(w, 760))
			tr, err := i18n.New(lang)
			if err != nil {
				t.Fatal(err)
			}
			h.ed.tr = tr
			h.settle()
			gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
			for id, key := range map[string]string{"fedv": "gfx_fli_editor_view", "fbug": "gfx_fli_bug"} {
				r := h.ed.rects[id]
				if need := h.ed.textW(gtx, h.th, tr.T(key), ctlSp); r.Dx() < need {
					t.Errorf("%s %d: %s is %d px wide, its label needs %d", lang, w, id, r.Dx(), need)
				}
			}
		}
	}
}

// At 600 px the FLI, NUFLI and text screen pictures fit the canvas at Fit
// (A17-N5).
func TestFitFitsThePictureNarrow(t *testing.T) {
	for _, k := range []string{"ifli", "screen"} {
		h := chromeHarness(t, k, image.Pt(600, 760))
		pw, _ := h.ed.canvasPixels()
		if c := h.ed.layout.canvas; c.Dx() < pw {
			t.Errorf("%s: canvas %d px wide, picture %d", k, c.Dx(), pw)
		}
	}
}

// At 600x760 the map of the tile/map editor gets at least half of the body's
// width, so it stays usable (A17-N1).
func TestTileMapUsableNarrow(t *testing.T) {
	h := chromeHarness(t, "tiles", image.Pt(600, 760))
	m := h.ed.tiles.mapR
	if m.Dx() < 230 || m.Dy() < 200 {
		t.Errorf("map area is %dx%d px", m.Dx(), m.Dy())
	}
}

// B30-P1: at small windows the bars of the tile/map editor scroll and the
// map keeps a usable height.
func TestTileMapKeepsHeightSmallWindows(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, size := range []image.Point{{600, 480}, {800, 480}, {420, 600}} {
			t.Run(fmt.Sprintf("%s %v", lang, size), func(t *testing.T) {
				h := chromeHarness(t, "tiles", size)
				if lang == "pl" {
					tr, err := i18n.New(lang)
					if err != nil {
						t.Fatal(err)
					}
					h.ed.tr = tr
					h.settle()
				}
				m := h.ed.tiles.mapR
				want := min(size.Y*40/100, 160)
				if size.X >= 600 && m.Dy() < want {
					t.Errorf("map is %dx%d px, want height >= %d", m.Dx(), m.Dy(), want)
				}
				if size.X < 600 {
					t.Logf("map is %dx%d px", m.Dx(), m.Dy())
				}
			})
		}
	}
}

// The keyboard reaches the live row under the scrolling bars: the ring
// scrolls the bars to it (B30-P1).
func TestTileBarsScrollToTheRing(t *testing.T) {
	h := chromeHarness(t, "tiles", image.Pt(600, 480))
	if h.ed.tiles.barsNat <= 0 {
		t.Fatal("bars not measured")
	}
	last := -1
	for i, c := range h.ed.ringList {
		if c.grp == grpTileLive {
			last = i
		}
	}
	if last < 0 {
		t.Fatal("no live stop")
	}
	h.ed.setRing(last)
	h.settle()
	h.settle()
	if h.ed.tiles.barsScroll == 0 {
		t.Error("bars did not scroll")
	}
	if r, v := h.ed.ringAt, h.ed.ringClip; v.Empty() || r.Intersect(v) != r {
		t.Errorf("stop at %v outside the bars view %v", r, v)
	}
}
