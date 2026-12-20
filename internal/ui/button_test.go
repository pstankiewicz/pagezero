package ui

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"pagezero/internal/ide"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
)

// btnRig draws only what draw draws, in a router of its own, with the
// state of a window (its keymap, its texts).
type btnRig struct {
	t      *testing.T
	s      *state
	router input.Router
	ops    op.Ops
	now    time.Time
	draw   func(gtx layout.Context)
}

func newBtnRig(t *testing.T, draw func(gtx layout.Context)) *btnRig {
	h := newHarness(t, "", nil)
	return &btnRig{t: t, s: h.s, draw: draw, now: time.Now()}
}

func (r *btnRig) frame() {
	r.ops.Reset()
	gtx := layout.Context{
		Ops:         &r.ops,
		Constraints: layout.Exact(image.Pt(400, 200)),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Now:         r.now,
		Source:      r.router.Source(),
	}
	r.draw(gtx)
	r.router.Frame(&r.ops)
}

func (r *btnRig) pointer(kind pointer.Kind, p image.Point) {
	ev := pointer.Event{Kind: kind, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))}
	if kind == pointer.Press {
		ev.Buttons = pointer.ButtonPrimary
	}
	r.router.Queue(ev)
}

// A button acts on a press inside its rectangle and not outside it, shows
// hover and press, and a disabled one never acts.
func TestButtonStatesAndHitArea(t *testing.T) {
	var st btnState
	clicks := 0
	spec := btnSpec{label: "Build", cmd: ide.CmdBuild}
	box := image.Rect(20, 10, 120, 38)
	rig := newBtnRig(t, nil)
	rig.draw = func(gtx layout.Context) {
		if rig.s.btn(gtx, &st, box, spec) {
			clicks++
		}
	}
	rig.frame()
	for _, p := range []image.Point{{19, 20}, {120, 20}, {60, 9}, {60, 38}} {
		rig.pointer(pointer.Move, p)
		rig.pointer(pointer.Press, p)
		rig.pointer(pointer.Release, p)
		rig.frame()
	}
	if clicks != 0 || st.hover {
		t.Fatalf("a press outside clicked (%d) or hovered (%v)", clicks, st.hover)
	}
	for _, p := range []image.Point{{20, 10}, {119, 37}, {70, 24}} {
		rig.pointer(pointer.Move, p)
		rig.frame()
		if !st.hover {
			t.Fatalf("no hover at %v", p)
		}
		rig.pointer(pointer.Press, p)
		rig.frame()
		if !st.pressed {
			t.Fatalf("not pressed at %v", p)
		}
		rig.pointer(pointer.Release, p)
		rig.frame()
		if st.pressed {
			t.Fatal("still pressed after the release")
		}
	}
	if clicks != 3 {
		t.Fatalf("%d clicks, want 3", clicks)
	}
	rig.pointer(pointer.Move, image.Pt(300, 150))
	rig.frame()
	if st.hover {
		t.Fatal("hover after the pointer left")
	}
	spec.off = true
	rig.pointer(pointer.Move, image.Pt(70, 24))
	rig.pointer(pointer.Press, image.Pt(70, 24))
	rig.frame()
	if clicks != 3 {
		t.Fatal("a disabled button acted")
	}
}

// Every state of every variant has its own look; text stays readable.
func TestButtonLooks(t *testing.T) {
	defer theme.Use(nil)
	for _, th := range theme.All() {
		theme.Use(th)
		for _, v := range []kit.Variant{kit.Secondary, kit.Primary, kit.Ghost, kit.Toggle} {
			normal, _, _ := kit.Colors(kit.Look{Variant: v})
			hover, fg, _ := kit.Colors(kit.Look{Variant: v, Hover: true})
			pressed, _, _ := kit.Colors(kit.Look{Variant: v, Pressed: true})
			offBg, offFg, _ := kit.Colors(kit.Look{Variant: v, Disabled: true})
			_, normalFg, _ := kit.Colors(kit.Look{Variant: v})
			if hover == normal || pressed == hover {
				t.Errorf("%s variant %d: hover %v, pressed %v, normal %v", th.ID, v, hover, pressed, normal)
			}
			// The disabled label keeps kit.DisabledMin against its fill (a
			// ghost has none, so against every surface it sits on) and
			// still differs from the enabled label.
			offBgs := []color.NRGBA{theme.Over(offBg, th.Base)}
			if offBg.A == 0 {
				offBgs = []color.NRGBA{th.Base, th.Chrome, th.Raised, th.Overlay}
			}
			for _, b := range offBgs {
				if r := theme.Contrast(offFg, b); r < kit.DisabledMin {
					t.Errorf("%s variant %d: disabled label contrast %.2f on %v", th.ID, v, r, b)
				}
			}
			if offFg == normalFg {
				t.Errorf("%s variant %d: disabled label %v equals the enabled one", th.ID, v, offFg)
			}
			bg := hover
			if bg.A == 0 {
				bg = th.Base
			}
			if r := theme.Contrast(fg, theme.Over(bg, th.Base)); r < theme.AABody {
				t.Errorf("%s variant %d: label contrast %.2f on hover", th.ID, v, r)
			}
		}
		on, onFg, _ := kit.Colors(kit.Look{Variant: kit.Toggle, On: true})
		off, _, _ := kit.Colors(kit.Look{Variant: kit.Toggle})
		if on != th.AccentFill || onFg != th.OnAccent || on == off {
			t.Errorf("%s: toggle on %v/%v", th.ID, on, onFg)
		}
	}
}

// An icon button is square and an icon with a label is wider than the
// label alone.
func TestButtonWidths(t *testing.T) {
	rig := newBtnRig(t, nil)
	var w1, w2, w3 int
	rig.draw = func(gtx layout.Context) {
		w1 = rig.s.btnW(gtx, btnSpec{icon: icons.X, size: kit.Small})
		w2 = rig.s.btnW(gtx, btnSpec{label: "Step Over", size: kit.Small})
		w3 = rig.s.btnW(gtx, btnSpec{label: "Step Over", icon: icons.RedoDot, size: kit.Small})
	}
	rig.frame()
	if w1 != 22 || w3 <= w2 {
		t.Fatalf("icon %d, label %d, both %d", w1, w2, w3)
	}
}

// The tooltip waits for the pointer to rest, asking for one frame when the
// wait ends (not one per tick), then names the command and shows its key
// in the active keymap.
func TestTooltipShowsTheBinding(t *testing.T) {
	var st btnState
	box := image.Rect(20, 10, 120, 38)
	rig := newBtnRig(t, nil)
	rig.draw = func(gtx layout.Context) {
		rig.s.btn(gtx, &st, box, btnSpec{icon: icons.Play, cmd: ide.CmdBuild, variant: kit.Ghost})
	}
	var tips [][2]string
	tipSpy = func(name, keys string) { tips = append(tips, [2]string{name, keys}) }
	defer func() { tipSpy = nil }()
	rig.frame()
	rig.pointer(pointer.Move, image.Pt(50, 20))
	rig.frame()
	if len(tips) != 0 {
		t.Fatal("the tooltip showed at once")
	}
	at, ok := rig.router.WakeupTime()
	if !ok || at.Sub(rig.now) != tipDelay {
		t.Fatalf("wakeup %v %v, want one frame after %v", at, ok, tipDelay)
	}
	rig.now = rig.now.Add(tipDelay)
	rig.frame()
	if len(tips) != 1 {
		t.Fatalf("tooltips %v", tips)
	}
	want := rig.s.keymap.Shortcut(ide.CmdBuild)
	if want == "" || tips[0][1] != want || tips[0][0] != rig.s.cmdTitle(ide.CmdBuild) {
		t.Fatalf("tooltip %q, want %q with %q", tips[0], rig.s.cmdTitle(ide.CmdBuild), want)
	}
	if _, ok := rig.router.WakeupTime(); ok {
		t.Fatal("a shown tooltip asks for more frames")
	}
	// The debug toolbar's tooltip text uses the same key.
	if tip := rig.s.debugBarTip(dbgItem{cmd: ide.CmdStepOver, label: "x", enabled: true}); !strings.HasSuffix(tip, rig.s.shortcut(ide.CmdStepOver)) {
		t.Fatalf("debug bar tip %q", tip)
	}
}

// An idle window with buttons asks for no frames: after the pointer moved
// over a button and the tooltip showed, nothing more is due.
func TestNoIdleFrames(t *testing.T) {
	h := newHarness(t, "", nil)
	h.size = image.Pt(1000, 700)
	h.frame()
	h.frame()
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("a frame is due in an idle window")
	}
	// A theme switch draws once and is done.
	h.s.applyTheme("nord", false)
	defer theme.Use(nil)
	h.frame()
	h.frame()
	if _, ok := h.router.WakeupTime(); ok {
		t.Fatal("a frame is due after a theme switch")
	}
}

// Menu titles start in the same column whether their setting is on or
// off: the check mark has a column of its own.
func TestMenuCheckColumn(t *testing.T) {
	h := newMenuHarness(t)
	h.s.setMinimap(true, false)
	h.s.setAsmInfo(false, false)
	xs := map[string]int{}
	textPosSpy = func(txt string, p image.Point) { xs[txt] = p.X }
	defer func() { textPosSpy = nil }()
	h.s.openTopMenu(3, false) // View
	p := h.s.menu.pop
	for i, it := range p.items {
		if it.label == h.s.tr.T("menu_view_editor") {
			h.s.activateItem(p, i, false) // the Editor submenu
		}
	}
	h.frame()
	on, off := h.s.cmdTitle(ide.CmdViewMinimap), h.s.cmdTitle(ide.CmdViewAsmInfo)
	xOn, ok1 := xs[on]
	xOff, ok2 := xs[off]
	if !ok1 || !ok2 || xOn != xOff {
		t.Fatalf("checked %q at %d (%v), unchecked %q at %d (%v)", on, xOn, ok1, off, xOff, ok2)
	}
	if !h.s.itemChecked(menuItem{cmd: ide.CmdViewMinimap}) || h.s.itemChecked(menuItem{cmd: ide.CmdViewAsmInfo}) {
		t.Fatal("check states")
	}
	// The mark's box ends before the titles start.
	r := image.Rect(100, 0, 300, 24)
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2}}
	if b := menuCheckBox(gtx, r); b.Min.X < r.Min.X || b.Max.X > r.Min.X+gtx.Dp(menuCheckDp) {
		t.Fatalf("check box %v", b)
	}
}

// A theme switch is live: the chrome, the open editors and the setting.
func TestThemeSwitchIsLive(t *testing.T) {
	defer theme.Use(nil)
	h := newHarness(t, "", nil)
	h.s.openPath("") // nothing
	h.frame()
	ed := h.s.ed
	h.s.disp.Do(ide.CmdThemeSolarizedLight)
	h.frame()
	sl := theme.ByID("solarized-light")
	if tok() != sl || h.s.th.Palette.Fg != sl.Text {
		t.Fatalf("active %q", tok().ID)
	}
	if ed != nil && ed.Style.Background != sl.Editor.Background {
		t.Fatal("the open editor kept its colours")
	}
	if !h.s.itemChecked(menuItem{cmd: ide.CmdThemeSolarizedLight}) || h.s.itemChecked(menuItem{cmd: ide.CmdThemeNord}) {
		t.Fatal("the menu does not mark the active theme")
	}
	if got := h.s.cmdTitle(ide.CmdThemeNord); got != "Theme: Nord" {
		t.Fatalf("title %q", got)
	}
	for _, tc := range ide.ThemeCommands {
		if theme.ByID(tc.ThemeID) == nil {
			t.Errorf("%s names no theme", tc.Cmd)
		}
	}
	if len(ide.ThemeCommands) != len(theme.All()) {
		t.Fatal("a theme has no command")
	}
}

// The View menu groups panels, split and editor toggles in submenus, so its
// top level fits a window 800 px high.
func TestViewMenuTopLevelIsShort(t *testing.T) {
	h := newMenuHarness(t)
	items := h.s.menu.tops[3].items()
	if len(items) > 20 {
		t.Errorf("%d rows in the View menu", len(items))
	}
}
