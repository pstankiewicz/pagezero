package ui

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"

	"pagezero/internal/c64/memgfx"
	"pagezero/internal/debugger"
	"pagezero/internal/heat"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

// TestDebugInspectionScreenshots renders the Heat map, Graphics, Watch and
// Locals tabs (and the tab strip at a narrow width) with synthetic data. It
// runs only with PZ_SHOTS=<dir>, because it needs a GPU context.
func TestDebugInspectionScreenshots(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         shotBasic,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.size = image.Pt(1280, 800)
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	r.fake.StopAt(0x0812, debugger.ReasonBreakpoint, "a.bas", 6)
	r.waitFor("stop", func() bool { return r.s.dbgStatus.Stopped() })
	r.frame()
	s := r.s
	d := s.dbg
	if !d.have {
		r.waitFor("snapshot", func() bool { r.frame(); return d.have })
	}

	// Synthetic snapshot: no machine behind it.
	for _, e := range []string{"b($d020)", "w($fb)", "$0400, scr8", "nosuch + 1"} {
		if err := s.ctl.Watches.Add(e); err != nil {
			t.Fatal(err)
		}
	}
	snap := &d.snap
	snap.Watches = []ide.WatchRow{
		{Expr: "b($d020)", Value: "$0E"},
		{Expr: "w($fb)", Value: "$CFFC", Changed: true},
		{Expr: "$0400, scr8", Value: "20 20 08 05 0C 0C 0F 20"},
		{Expr: "nosuch + 1", Err: "unknown symbol", ErrKey: "watchx_unknown", ErrArg: "nosuch"},
	}
	snap.Locals = []ide.CVarRow{
		{Name: "a", Func: "f", Addr: 0xCFF9, Data: []byte{0xE8, 0x03}, Local: true},
		{Name: "b", Func: "f", Addr: 0xCFF8, Data: []byte{7}, Local: true},
		{Name: "c", Func: "f", Addr: 0xCFF4, Data: []byte{0x70, 0x11, 0x01, 0x00}, Local: true},
		{Name: "x", Func: "f", Addr: 0xCFF2, Data: []byte{0xEB, 0x03}, Local: true},
		{Name: "rv", Func: "f", Addr: 0x001B, Data: []byte{7}, Local: true},
		{Name: "z", Func: "f", Local: true, Unavailable: true, Gone: true},
	}
	heatImg := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			a := y<<8 | x
			var c color.NRGBA
			switch {
			case a >= 0x0800 && a < 0x0900:
				c = color.NRGBA{40, 60, uint8(120 + x/2), 255} // the code that ran
			case a >= 0x0100 && a < 0x0200:
				c = color.NRGBA{uint8(80 + x/2), 20, 20, 255} // the stack
			case a >= 0x0400 && a < 0x0800 && x < 200:
				c = color.NRGBA{uint8(200 - y*8), 40, 20, 255}
			case a >= 0xD000 && a < 0xD030:
				c = color.NRGBA{200, 200, 40, 255}
			default:
				c = color.NRGBA{12, 12, 14, 255}
			}
			heatImg.SetNRGBA(x, y, c)
		}
	}
	snap.Heat, snap.HeatTotal = heatImg, 8192
	mem := make([]byte, 2048)
	for i := range mem {
		mem[i] = byte((i*37 + i/8*91) ^ 0x5A)
		if i%8 == 0 || i%8 == 7 {
			mem[i] = 0x3C
		}
	}
	d.hg.initGfx()
	snap.Gfx = memgfx.Render(mem, d.hg.gfx.Opts)
	d.takeHeatGfx(snap)

	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	shot := func(name string) {
		h.frame()
		h.frame()
		if err := w.Frame(&h.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: w.Size()})
		if err := w.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		tab  dockTab
		name string
	}{{tabHeat, "heat-tab.png"}, {tabGfx, "graphics-tab.png"}, {tabWatch, "watch-tab.png"}, {tabLocals, "locals-tab.png"}} {
		d.tab = c.tab
		shot(c.name)
	}
	// The whole-run layers of the heat map, labelled.
	d.tab = tabHeat
	for _, m := range []heat.Mode{heat.ModeExactExecs, heat.ModeChanges} {
		d.hg.heatMode = m
		shot(map[heat.Mode]string{heat.ModeExactExecs: "heat-exact.png", heat.ModeChanges: "heat-changes.png"}[m])
	}
	// The strip at a narrow width: the tabs scroll, the longest mode name must
	// still fit the settings column.
	d.hg.gfx.Opts.Mode, d.hg.gfx.Opts.Cols, d.hg.gfx.Opts.Rows = memgfx.SpritesMulti, 8, 2
	h.size = image.Pt(700, 800)
	w2, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w2.Release()
	w = w2
	d.tab = tabGfx
	shot("tabs-narrow.png")
}
