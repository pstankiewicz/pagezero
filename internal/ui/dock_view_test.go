package ui

import (
	"testing"

	"pagezero/internal/c64/memgfx"
	"pagezero/internal/heat"
)

// The Heat map and Graphics settings survive a round trip through the saved
// view, and a view saved before the Graphics tab was opened keeps its
// defaults.
func TestHeatGfxViewRoundTrip(t *testing.T) {
	var a heatGfxUI
	a.heatMode, a.heatFade = heat.ModeReads, true
	a.initGfx()
	a.gfx.Opts.Mode, a.gfx.Opts.Cols, a.gfx.Opts.Rows = memgfx.SpritesMulti, 5, 3
	a.gfx.Opts.MC1, a.gfx.Addr = 7, 0x3000
	a.screenAt, a.screenAdr = true, 0x0C00
	v := a.export()

	var b heatGfxUI
	b.apply(v)
	if b.heatMode != heat.ModeReads || !b.heatFade {
		t.Errorf("heat: %v %v", b.heatMode, b.heatFade)
	}
	o := b.gfx.Opts
	if o.Mode != memgfx.SpritesMulti || o.Cols != 5 || o.Rows != 3 || o.MC1 != 7 || b.gfx.Addr != 0x3000 || !b.screenAt || b.screenAdr != 0x0C00 {
		t.Errorf("graphics: %+v addr %04x", o, b.gfx.Addr)
	}

	var c, d heatGfxUI
	c.heatFade = true
	d.apply(c.export())
	if !d.heatFade || d.gfxInit {
		t.Errorf("a view without graphics settings: fade %v init %v", d.heatFade, d.gfxInit)
	}
}
