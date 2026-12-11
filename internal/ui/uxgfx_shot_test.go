package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/sid"
	"pagezero/internal/sidplay"
	"pagezero/internal/ui/gfxed"
)

// TestUXGfxShots renders the graphics editors and the SID panel: the sprite
// editor (hires and multicolour, with an animation), the charset, bitmap and
// tile/map editors, the import dialog and the SID player playing and
// stopped. Themes come from PZ_SHOTS_THEMES (default: PageZero Dark,
// PageZero Light and C64), languages from PZ_SHOTS_LANGS (default: English
// and Polish), window widths from PZ_SHOTS_WIDTHS (default 1280 and 900).
// It runs only with PZ_SHOTS=<dir>. Everything shown is made up by the
// test.
func TestUXGfxShots(t *testing.T) {
	dir := showcaseDir(t)
	themes := []string{"pagezero-dark", "pagezero-light", "c64"}
	if v := os.Getenv("PZ_SHOTS_THEMES"); v != "" {
		themes = strings.Split(v, ",")
	}
	langs := []string{"en", "pl"}
	if v := os.Getenv("PZ_SHOTS_LANGS"); v != "" {
		langs = strings.Split(v, ",")
	}
	widths := []string{"1280", "900"}
	if v := os.Getenv("PZ_SHOTS_WIDTHS"); v != "" {
		widths = strings.Split(v, ",")
	}
	for _, th := range themes {
		for _, lang := range langs {
			t.Run(th+"-"+lang, func(t *testing.T) { uxGfxShots(t, dir, th, lang, widths) })
		}
	}
}

// uxHiresSprites is a set of hires sprites: a ship turning in four frames.
func uxHiresSprites() *gfx.SpriteSet {
	ss := gfx.NewSpriteSet(4)
	for i := 0; i < 4; i++ {
		sp := ss.Sprite(i)
		_ = sp.SetColour(uint8([]int{1, 7, 13, 3}[i]))
		for y := 0; y < 21; y++ {
			for x := 0; x < 24; x++ {
				dx, dy := x-12, (y-10)*(4+i)/4
				if dx*dx+dy*dy < 70 && (x+y+i)%5 != 0 {
					_ = sp.Set(x, y, 1)
				}
			}
		}
	}
	_ = ss.AddAnimation(gfx.Animation{Name: "turn", Frames: []int{0, 1, 2, 3}, Speed: 6})
	ss.ClearHistory()
	return ss
}

func uxCharset() *gfx.Charset {
	cs := gfx.NewCharset(false)
	for c := 0; c < 256; c++ {
		var g [8]byte
		for y := range g {
			g[y] = byte(c*37+y*29) ^ byte(0x81<<(y%3))
		}
		_ = cs.SetGlyph(c, g)
	}
	cs.ClearHistory()
	return cs
}

func uxBitmap() *gfx.Bitmap {
	bm := gfx.NewBitmap(true)
	_ = bm.SetBackground(0)
	for y := 0; y < 200; y++ {
		for x := 0; x < 160; x++ {
			v := 0
			switch {
			case y > 150:
				v = 1
			case (x-80)*(x-80)/4+(y-80)*(y-80) < 1600:
				v = 2
			case (x+y)%23 == 0:
				v = 3
			}
			_ = bm.Set(x, y, v)
		}
	}
	bm.ClearHistory()
	return bm
}

func uxGfxShots(t *testing.T, dir, th, lang string, widths []string) {
	r := newUXBarRig(t, lang)
	if !uxTheme(r.harness, th) {
		t.Skipf("no theme %q", th)
	}
	s := r.s
	s.setGuide(false, false)
	out := &uiOut{}
	s.sid.newOutput = func(int, int) (sidplay.Output, error) { return out, nil }
	s.sid.hv.cacheDir = t.TempDir()
	t.Cleanup(s.sidShutdown)
	r.settle(3)

	mk := func(name string, m any) *gfxed.Editor {
		ed, err := gfxed.NewEditor(s.tr, m)
		if err != nil {
			t.Fatal(err)
		}
		ed.Name = name
		return ed
	}
	hires := mk("turn.spr", uxHiresSprites())
	mcSet := showcaseSprites(t)
	_ = mcSet.AddAnimation(gfx.Animation{Name: "fly", Frames: []int{0, 1, 0, 3}, Speed: 4, PingPong: true})
	mcSet.ClearHistory()
	mc := mk("ship.spr", mcSet)
	mc.SetSprite(0)
	chars := mk("font.chr", uxCharset())
	chars.SetChar(0x21)
	bitmap := mk("title.kla", uxBitmap())
	tiles := mk("level.ctm", showcaseScene(t))

	pic := filepath.Join(t.TempDir(), "stripes.png")
	writeStripes(t, pic)
	root := filepath.Dir(s.doc.Path)
	tune := filepath.Join(root, "neon-skyline.sid")
	if err := os.WriteFile(tune, showcaseTune(), 0o644); err != nil {
		t.Fatal(err)
	}

	tabs := map[*gfxed.Editor]*gfxTab{}
	for _, ws := range widths {
		w := 1280
		if ws == "900" {
			w = 900
		}
		r.size = image.Pt(w, 760)
		name := func(v string) string { return th + "-" + lang + "-" + ws + "-" + v + ".png" }
		for _, v := range []struct {
			name string
			ed   *gfxed.Editor
		}{{"sprites-hires", hires}, {"sprites-mc", mc}, {"charset", chars}, {"bitmap", bitmap}, {"tiles", tiles}} {
			if tb := tabs[v.ed]; tb == nil {
				tabs[v.ed] = s.addGfx(v.ed)
			} else {
				s.showGfx(tb)
			}
			r.settle(4)
			r.shot(t, dir, name(v.name))
		}

		// The import dialog converting to a multicolour bitmap.
		s.startImport()
		d := s.gfx.imp
		d.target = 0
		s.loadImage(pic)
		r.waitFor("picture", func() bool { s.pollImport(d); return d.img != nil })
		s.runImport()
		r.waitFor("conversion", func() bool { s.pollImport(d); return d.res != nil && !d.busy })
		r.settle(3)
		r.shot(t, dir, name("import"))
		s.cancelImport()

		// The SID player, under the code.
		s.openPath(s.doc.Path)
		if _, err := sid.NewChip(sid.MOS6581); err == nil {
			s.openPath(tune)
			u := &s.sid
			if u.sess == nil {
				t.Logf("no session: visible %v note %q status %q", u.visible, u.note, s.status)
			}
			r.waitFor("tune", func() bool {
				return u.sess != nil && u.sess.Snapshot().Frame > 60
			})
			r.settle(4)
			r.shot(t, dir, name("sid-playing"))
			s.sidStop()
			r.settle(3)
			r.shot(t, dir, name("sid-stopped"))
			s.sidShutdown()
			s.sidHide()
			r.settle(2)
		}
	}
}
