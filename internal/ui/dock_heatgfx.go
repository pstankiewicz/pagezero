package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"pagezero/internal/c64/memgfx"
	"pagezero/internal/heat"
	"pagezero/internal/ide"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// heatGfxUI is the state of the heat map and memory graphics tabs.
type heatGfxUI struct {
	heatMode  heat.Mode
	heatFade  bool
	heatReset bool // clear the counts at the next fetch
	heatImg   image.Image
	heatOp    paint.ImageOp

	// The exact write count (opt-in): the range and whether it is on. It is
	// not saved with the workspace: it slows the emulation, so it starts off.
	xwOn  bool
	xwSet bool
	xwLo  uint16
	xwHi  uint16
	xwErr string

	heatHelp bool // the help text under the controls is open

	gfx       ide.GfxRequest
	gfxImg    image.Image
	gfxOp     paint.ImageOp
	gfxInit   bool
	screenAt  bool
	screenAdr uint16
}

// export is the part of the tabs' state that is saved with the workspace.
func (g *heatGfxUI) export() ide.DebugViewState {
	v := ide.DebugViewState{HeatMode: int(g.heatMode), HeatFade: g.heatFade}
	if g.gfxInit {
		o := g.gfx.Opts
		v.GfxMode, v.Cols, v.Rows = int(o.Mode), o.Cols, o.Rows
		v.FG, v.BG, v.MC1, v.MC2 = int(o.FG), int(o.BG), int(o.MC1), int(o.MC2)
		v.Addr, v.ScreenAt, v.ScreenAddr = int(g.gfx.Addr), g.screenAt, int(g.screenAdr)
	}
	return v
}

// apply sets the state saved with the workspace. A view saved before the
// Graphics tab was opened (Cols 0) leaves its settings at the defaults.
func (g *heatGfxUI) apply(v ide.DebugViewState) {
	g.heatMode, g.heatFade = heat.Mode(v.HeatMode), v.HeatFade
	if v.Cols == 0 {
		return
	}
	g.initGfx()
	o := &g.gfx.Opts
	o.Mode, o.Cols, o.Rows = memgfx.Mode(v.GfxMode), v.Cols, v.Rows
	o.FG, o.BG, o.MC1, o.MC2 = uint8(v.FG), uint8(v.BG), uint8(v.MC1), uint8(v.MC2)
	g.gfx.Addr, g.screenAt, g.screenAdr = uint16(v.Addr), v.ScreenAt, uint16(v.ScreenAddr)
}

func (g *heatGfxUI) initGfx() {
	if g.gfxInit {
		return
	}
	g.gfxInit = true
	g.gfx = ide.GfxRequest{Addr: 0x2000, Opts: memgfx.Options{Mode: memgfx.Chars, Cols: 16, Rows: 8, FG: 1, BG: 0, MC1: 11, MC2: 12}}
	g.screenAdr = 0x0400
}

// gfxRowBytes is how many bytes one row of the picture takes.
func (g *heatGfxUI) gfxRowBytes() int {
	o := g.gfx.Opts
	switch o.Mode {
	case memgfx.Sprites, memgfx.SpritesMulti:
		return max(o.Cols, 1) * 64
	case memgfx.Bitmap, memgfx.BitmapMulti:
		return 320
	}
	return max(o.Cols, 1) * 8
}

// requestHeatGfx adds what the heat map and graphics tabs need.
func (s *state) requestHeatGfx(r *ide.Request) {
	d := s.dbg
	g := &d.hg
	switch d.tab {
	case tabHeat:
		r.Want |= ide.WantHeat
		r.Heat = ide.HeatRequest{Mode: g.heatMode, Fade: g.heatFade, Reset: g.heatReset}
		g.heatReset = false
	case tabGfx:
		g.initGfx()
		r.Want |= ide.WantMemGfx
		r.Gfx = g.gfx
		r.Gfx.ScreenAt, r.Gfx.ScreenAddr = g.screenAt, g.screenAdr
	}
}

// takeHeatGfx keeps the images of a finished fetch as textures.
func (d *debugUI) takeHeatGfx(snap *ide.Snapshot) {
	g := &d.hg
	if snap.Heat != nil && image.Image(snap.Heat) != g.heatImg {
		g.heatImg, g.heatOp = snap.Heat, paint.NewImageOp(snap.Heat)
		g.heatOp.Filter = paint.FilterNearest
	}
	if snap.Gfx != nil && image.Image(snap.Gfx) != g.gfxImg {
		g.gfxImg, g.gfxOp = snap.Gfx, paint.NewImageOp(snap.Gfx)
		g.gfxOp.Filter = paint.FilterNearest
	}
}

// drawPicture draws the image in the area, scaled to fit and not blurred,
// and returns the rectangle it covers (in the painter's coordinates).
func (s *state) drawPicture(pp *dockPainter, area image.Rectangle, img image.Image, o paint.ImageOp) image.Rectangle {
	b := img.Bounds()
	if b.Empty() || area.Empty() {
		return image.Rectangle{}
	}
	scale := min(area.Dx()/b.Dx(), area.Dy()/b.Dy())
	size := image.Pt(b.Dx()*max(scale, 1), b.Dy()*max(scale, 1))
	if scale < 1 { // smaller than the picture: let Gio shrink it
		f := float64(area.Dx()) / float64(b.Dx())
		if g := float64(area.Dy()) / float64(b.Dy()); g < f {
			f = g
		}
		size = image.Pt(int(float64(b.Dx())*f), int(float64(b.Dy())*f))
		o.Filter = paint.FilterLinear // nearest would drop whole rows of a heat map
	}
	rect := image.Rectangle{Min: area.Min, Max: area.Min.Add(size)}
	g := pp.gtx
	g.Constraints = layout.Exact(size)
	func() {
		defer op.Offset(pp.org.Add(area.Min)).Push(g.Ops).Pop()
		widget.Image{Src: o, Fit: widget.Fill, Position: layout.NW}.Layout(g)
	}()
	return rect
}

// ---- heat map ----

func (s *state) layoutHeat(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	g := &d.hg
	side := min(r.Dy(), r.Dx()/2)
	if snap.Heat != nil {
		rect := s.drawPicture(pp, image.Rect(0, 0, side, side), g.heatImg, g.heatOp)
		pp.zone(rect, func() {
			if a, ok := heatAddr(rect, d.mouse.Sub(pp.org)); ok {
				d.memAddr, d.memMoved = a, true
				d.tab = tabMemory
			}
		})
		if a, ok := heatAddr(rect, d.mouse.Sub(pp.org)); ok {
			c := s.ctl.Debug().HeatAt(a)
			at := s.tr.TF("dbg_heat_at", map[string]any{"Addr": fmt.Sprintf("$%04X", a), "R": c.Read, "W": c.Write, "X": c.Exec, "E": c.Exact, "C": c.Changed})
			if c.InExactWrites {
				at += s.tr.TF("dbg_heat_at_xw", map[string]any{"N": c.ExactWrite})
			}
			pp.cols(side, 4, 2, at, tok().Text)
		}
	}
	x := side/d.cw + 2
	mode := s.heatModeName(g.heatMode)
	segR := image.Rect(x*d.cw, 1, r.Dx()-d.cw, d.rowH-1)
	if segR.Dx() > 0 {
		s.heatSegments(pp, segR, int(g.heatMode))
	}
	pp.cols(0, 1, x, s.tr.TF("dbg_heat_mode", map[string]any{"Mode": mode}), tok().Text)
	totalText := s.tr.TF("dbg_heat_total", map[string]any{"N": snap.HeatTotal})
	switch g.heatMode {
	case heat.ModeExactExecs:
		totalText = s.tr.TF("dbg_heat_total_exact", map[string]any{"N": snap.HeatTotal})
	case heat.ModeChanges:
		totalText = s.tr.TF("dbg_heat_total_changes", map[string]any{"N": snap.HeatTotal})
	case heat.ModeExactWrites:
		totalText = s.tr.TF("dbg_heat_total_exactw", map[string]any{"N": snap.HeatTotal, "Range": g.xwRangeText(s)})
	}
	pp.cols(0, 2, x, totalText, tok().TextSecondary)
	// The exact writes switch is a toggle that shows its state; the range is
	// a button that asks for it.
	s.drawDockBtn(pp, image.Pt(x*d.cw, 4*d.rowH), dockBtn{label: s.tr.T("dbg_heat_xw"), icon: icons.CircleDot, enabled: true, on: g.xwOn,
		tip: s.tr.T("dbg_heat_xw_tip"), act: func() { s.toggleExactWrites() }})
	s.drawDockBtn(pp, image.Pt(x*d.cw, 5*d.rowH), dockBtn{label: s.tr.TF("dbg_heat_xw_range", map[string]any{"Range": g.xwRangeText(s)}), icon: icons.Pencil, enabled: true,
		tip: s.tr.T("dbg_heat_xw_range_tip"), act: func() { s.askExactRange(false) }})
	if snap.XWLost {
		pp.cols(0, 6, x, s.tr.T("dbg_heat_xw_lost"), tok().Error)
	} else if msg, ok := snap.Errs[ide.WantHeat]; ok {
		key := snap.ErrKeys[ide.WantHeat]
		s.errCols(pp, 0, 6, x, s.tr.TF("dbg_read_error", map[string]any{"Err": s.toolErrSentence(key, msg)}), tok().Error, s.toolErrTip(key, msg))
	} else if g.xwErr != "" {
		pp.cols(0, 6, x, g.xwErr, tok().Error)
	}
	s.drawDockBtn(pp, image.Pt(x*d.cw, 7*d.rowH), dockBtn{label: s.tr.T("dbg_heat_help_btn"), icon: icons.CircleHelp, enabled: true, on: g.heatHelp, tip: s.tr.T("dbg_heat_help_tip"),
		act: func() { g.heatHelp = !g.heatHelp }})
	if g.heatHelp {
		for i, k := range []string{s.tr.T("dbg_heat_help1"), s.tr.T("dbg_heat_help2"), s.tr.T("dbg_heat_help3"), s.tr.T("dbg_heat_help4"), s.tr.T("dbg_heat_xw_help1"), s.tr.T("dbg_heat_xw_help2")} {
			pp.cols(0, 8+i, x, k, tok().TextSecondary)
		}
	}
}

// heatSegments draws the segmented control of the heat map's layers in r (the
// painter's coordinates) with the layer sel lit; a click on a part picks it.
func (s *state) heatSegments(pp *dockPainter, r image.Rectangle, sel int) {
	d := s.dbg
	labels := s.heatSegLabels()
	n := len(labels)
	parts := make([]image.Rectangle, n)
	looks := make([]kit.Segment, n)
	for i := range labels {
		p := image.Rect(r.Min.X+r.Dx()*i/n, r.Min.Y, r.Min.X+r.Dx()*(i+1)/n, r.Max.Y)
		parts[i] = p
		hover := d.mouse.In(p.Add(pp.org))
		looks[i] = kit.Segment{Selected: i == sel, Hover: hover}
		d.btnRects = append(d.btnRects, p.Add(pp.org))
		i := i
		pp.zoneS(p, func() { d.hg.heatMode = heat.Mode(i); s.refreshDebug() },
			sem{role: roleButton, label: s.heatModeName(heat.Mode(i)), selected: i == sel})
	}
	fgs := kit.PaintSegments(pp.gtx.Ops, pp.gtx, r.Add(pp.org), offsetAll(parts, pp.org), looks, nil)
	for i, l := range labels {
		p := parts[i]
		tw := s.monoW(pp.gtx, l, pp.size)
		pp.text(p.Min.X+max((p.Dx()-tw)/2, 0), p.Min.Y-1, p.Dx(), l, fgs[i])
	}
}

func offsetAll(rs []image.Rectangle, o image.Point) []image.Rectangle {
	out := make([]image.Rectangle, len(rs))
	for i, r := range rs {
		out[i] = r.Add(o)
	}
	return out
}

// heatSegLabels are the short names of the heat map's layers, in the order of
// heat.Mode.
func (s *state) heatSegLabels() []string {
	return []string{
		s.tr.T("dbg_heat_seg_all"), s.tr.T("dbg_heat_seg_writes"), s.tr.T("dbg_heat_seg_reads"), s.tr.T("dbg_heat_seg_execs"),
		s.tr.T("dbg_heat_seg_exact"), s.tr.T("dbg_heat_seg_changes"), s.tr.T("dbg_heat_seg_exactw"),
	}
}

// xwRangeText shows the exact write range, or that none is set.
func (g *heatGfxUI) xwRangeText(s *state) string {
	if !g.xwSet {
		return s.tr.T("dbg_heat_xw_unset")
	}
	return fmt.Sprintf("$%04X-$%04X", g.xwLo, g.xwHi)
}

// toggleExactWrites switches the exact write count; with no range yet it asks
// for one first.
func (s *state) toggleExactWrites() {
	g := &s.dbg.hg
	if g.xwOn {
		g.xwOn = false
		return
	}
	if !g.xwSet {
		s.askExactRange(true)
		return
	}
	g.xwOn, g.xwErr = true, ""
	g.heatMode = heat.ModeExactWrites
	s.refreshDebug()
}

// askExactRange asks for the range of the exact write count; turnOn switches
// the count on when the range is good.
func (s *state) askExactRange(turnOn bool) {
	g := &s.dbg.hg
	initial := ""
	if g.xwSet {
		initial = fmt.Sprintf("$%04X-$%04X", g.xwLo, g.xwHi)
	}
	s.dbg.ask(s.tr.TF("dbg_prompt_xw_range", map[string]any{"Max": ide.MaxExactWriteBytes}), initial, func(t string) {
		lo, hi, err := ide.ParseWriteRange(s.debugInfo(), t)
		if err != nil {
			g.xwErr = s.errText(err)
			return
		}
		g.xwErr, g.xwSet, g.xwLo, g.xwHi = "", true, lo, hi
		if turnOn {
			g.xwOn = true
			g.heatMode = heat.ModeExactWrites
		}
		s.refreshDebug()
	})
}

// heatAddr maps a point over the heat picture to the address under it.
func heatAddr(rect image.Rectangle, p image.Point) (uint16, bool) {
	if !p.In(rect) || rect.Dx() == 0 || rect.Dy() == 0 {
		return 0, false
	}
	x := (p.X - rect.Min.X) * 256 / rect.Dx()
	y := (p.Y - rect.Min.Y) * 256 / rect.Dy()
	return uint16(min(y, 255)<<8 | min(x, 255)), true
}

// ---- memory as graphics ----

func (s *state) heatModeName(m heat.Mode) string {
	switch m {
	case heat.ModeWrites:
		return s.tr.T("dbg_heat_writes")
	case heat.ModeReads:
		return s.tr.T("dbg_heat_reads")
	case heat.ModeExecs:
		return s.tr.T("dbg_heat_execs")
	case heat.ModeExactExecs:
		return s.tr.T("dbg_heat_exact")
	case heat.ModeChanges:
		return s.tr.T("dbg_heat_changes")
	case heat.ModeExactWrites:
		return s.tr.T("dbg_heat_exactw")
	}
	return s.tr.T("dbg_heat_all")
}

// memGfxModeName is the translated name of a mode of the dock's Graphics tab.
func (s *state) memGfxModeName(m memgfx.Mode) string {
	switch m {
	case memgfx.CharsMulti:
		return s.tr.T("dbg_gfx_chars_mc")
	case memgfx.Sprites:
		return s.tr.T("dbg_gfx_sprites")
	case memgfx.SpritesMulti:
		return s.tr.T("dbg_gfx_sprites_mc")
	case memgfx.Bitmap:
		return s.tr.T("dbg_gfx_bitmap")
	case memgfx.BitmapMulti:
		return s.tr.T("dbg_gfx_bitmap_mc")
	}
	return s.tr.T("dbg_gfx_chars")
}

func (s *state) layoutGfx(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	g := &d.hg
	g.initGfx()
	// the settings need about 30 columns; the picture takes the rest, but at
	// least two fifths
	side := max(min(r.Dx()*3/5, r.Dx()-30*d.cw), r.Dx()*2/5)
	if snap.Gfx != nil {
		// the settings go right of the picture, not of the space kept for it
		if rect := s.drawPicture(pp, image.Rect(0, 0, side, r.Dy()), g.gfxImg, g.gfxOp); !rect.Empty() {
			side = rect.Max.X
		}
	}
	x := side/d.cw + 2
	o := &g.gfx.Opts
	// the settings are buttons: the tooltip says whether a click cycles the
	// value or asks for one
	line := func(row int, text, tip string, act func()) {
		s.drawDockBtn(pp, image.Pt(x*d.cw, row*d.rowH), dockBtn{label: text, enabled: true, act: act, tip: tip})
	}
	next, typed := s.tr.T("dbg_gfx_tip_next"), s.tr.T("dbg_gfx_tip_type")
	line(0, s.tr.TF("dbg_gfx_mode", map[string]any{"Mode": s.memGfxModeName(o.Mode)}), next, func() {
		o.Mode = s.machineProfile().NextGfxMode(o.Mode) // the modes of the machine, in order
		o.Cols, o.Rows = 0, 0
		if o.Mode == memgfx.Chars || o.Mode == memgfx.CharsMulti {
			o.Cols, o.Rows = 16, 8
		} else if o.Mode == memgfx.Sprites || o.Mode == memgfx.SpritesMulti {
			o.Cols, o.Rows = 8, 2
		}
		s.refreshDebug()
	})
	line(1, s.tr.TF("dbg_gfx_addr", map[string]any{"Addr": fmt.Sprintf("$%04X", g.gfx.Addr)}), typed, func() {
		s.dbg.ask(s.tr.T("dbg_prompt_addr"), fmt.Sprintf("$%04X", g.gfx.Addr), func(t string) {
			v, err := ide.ParseAddr(s.debugInfo(), t)
			if err != nil {
				s.dbg.note = s.errText(err)
				return
			}
			s.dbg.note, g.gfx.Addr, d.memMoved = "", v, true
		})
	})
	if o.Mode != memgfx.Bitmap && o.Mode != memgfx.BitmapMulti {
		line(2, s.tr.TF("dbg_gfx_size", map[string]any{"Cols": o.Cols, "Rows": o.Rows}), typed, func() {
			s.dbg.ask(s.tr.T("dbg_prompt_gfx_size"), fmt.Sprintf("%d %d", o.Cols, o.Rows), func(t string) {
				var c, rw int
				if n, _ := fmt.Sscanf(strings.TrimSpace(t), "%d %d", &c, &rw); n != 2 || c < 1 || rw < 1 {
					s.dbg.note = s.tr.TF("dbg_err_value", map[string]any{"Text": strings.TrimSpace(t)})
					return
				}
				s.dbg.note, o.Cols, o.Rows, d.memMoved = "", c, rw, true
			})
		})
	}
	cycle := func(c *uint8) func() { return func() { *c = (*c + 1) & 15; d.memMoved = true } }
	line(3, s.tr.TF("dbg_gfx_bg", map[string]any{"N": o.BG}), next, cycle(&o.BG))
	line(4, s.tr.TF("dbg_gfx_fg", map[string]any{"N": o.FG}), next, cycle(&o.FG))
	line(5, s.tr.TF("dbg_gfx_mc1", map[string]any{"N": o.MC1}), next, cycle(&o.MC1))
	line(6, s.tr.TF("dbg_gfx_mc2", map[string]any{"N": o.MC2}), next, cycle(&o.MC2))
	if o.Mode == memgfx.Bitmap || o.Mode == memgfx.BitmapMulti {
		state := s.tr.T("dbg_off")
		if g.screenAt {
			state = fmt.Sprintf("$%04X", g.screenAdr)
		}
		line(7, s.tr.TF("dbg_gfx_screen", map[string]any{"State": state}), typed, func() {
			s.dbg.ask(s.tr.T("dbg_prompt_gfx_screen"), fmt.Sprintf("$%04X", g.screenAdr), func(t string) {
				t = strings.TrimSpace(t)
				if t == "" || t == "-" {
					g.screenAt, d.memMoved = false, true
					return
				}
				v, err := ide.ParseAddr(s.debugInfo(), t)
				if err != nil {
					s.dbg.note = s.errText(err)
					return
				}
				s.dbg.note, g.screenAt, g.screenAdr, d.memMoved = "", true, v, true
			})
		})
	}
	pp.cols(0, 8, x, s.tr.T("dbg_gfx_help1"), tok().TextSecondary)
	pp.cols(0, 9, x, s.tr.T("dbg_gfx_help2"), tok().TextSecondary)
}

// scrollGfx moves the address by whole picture rows.
func (d *debugUI) scrollGfx(n int) {
	g := &d.hg
	g.initGfx()
	a := int(g.gfx.Addr) + n*g.gfxRowBytes()
	g.gfx.Addr = uint16(max(min(a, 0xFFFF), 0))
	d.memMoved = true
}

// scrollGfxEnd goes to the last page of the address space: $10000 minus the
// bytes of one picture, in whole picture rows.
func (d *debugUI) scrollGfxEnd() {
	g := &d.hg
	g.initGfx()
	rb := g.gfxRowBytes()
	page := max(g.gfx.Opts.Rows, 1) * rb
	g.gfx.Addr = 0
	d.scrollGfx(max(0x10000-page, 0) / rb)
}

// updateChangeWatch runs the poller of the heat map's changes layer only while
// that layer is on screen and the program runs: nothing is read otherwise.
func (s *state) updateChangeWatch(ds ide.DebugStatus) {
	dbg := s.ctl.Debug()
	if dbg == nil || s.dbg == nil {
		return
	}
	d := s.dbg
	shown := ds.Active && !d.hidden && !d.retained && d.tab == tabHeat
	// The changes layer reads RAM while the program runs, so like the live
	// tabs it reads only with the live preview on.
	dbg.WatchChanges(shown && !ds.Stopped() && d.hg.heatMode == heat.ModeChanges && s.liveRate() > 0)
	// The exact write watchpoints exist only while the layer is on and its tab
	// is shown (they slow the emulation); they go at once otherwise.
	g := &d.hg
	if err := dbg.WatchWrites(shown && g.xwOn && g.xwSet, g.xwLo, g.xwHi); err != nil {
		g.xwOn, g.xwErr = false, s.errText(err)
	}
}
