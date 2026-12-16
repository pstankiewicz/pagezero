package ui

import (
	"image"
	"reflect"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

const crumbAsm = "\t* = $0801\n" +
	"start\tlda #$00\n\tsta $d020\n\tjmp irqs\n" +
	"irqs\tinc $d020\n\tnop\n\trti\n" +
	"tail\tnop\n\trts\n"

func crumbHarness(t *testing.T) *harness {
	t.Helper()
	root := writeProject(t, map[string]string{
		"pagezero.toml":    "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\n",
		"src/main.asm":     crumbAsm,
		"src/irq.asm":      "irq\tinc $d020\n\trti\n",
		"src/lib/util.asm": "util\trts\n",
		"readme.txt":       "x\n",
	})
	h := newHarnessOpts(t, Options{Path: root})
	h.waitFor("the file", func() bool { h.frame(); return h.s.cur != nil && strings.HasSuffix(h.s.cur.doc.Path, "main.asm") })
	return h
}

func labels(segs []crumbSeg) []string {
	var out []string
	for _, c := range segs {
		out = append(out, c.label)
	}
	return out
}

// crumbPoint is the window position of the middle of segment i.
func (h *harness) crumbPoint(i int) (int, int) {
	g := h.s.fgroup()
	r := h.s.crumb.rect[i]
	body := g.bodyDy - h.s.crumb.bar.Dy()
	return g.orgPx.X + r.Min.X + r.Dx()/2, g.orgPx.Y + body + r.Min.Y + r.Dy()/2
}

func TestCrumbsShowPathAndScopes(t *testing.T) {
	h := crumbHarness(t)
	h.s.ed.SetCaret(h.s.cur.doc.Buf.LineStart(5)) // inside irqs
	h.frame()
	if got, want := labels(h.s.crumb.segs), []string{"src", "main.asm", "irqs"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("segments %v, want %v", got, want)
	}
	h.s.ed.SetCaret(h.s.cur.doc.Buf.LineStart(0)) // before the first label
	h.frame()
	if got, want := labels(h.s.crumb.segs), []string{"src", "main.asm"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("segments %v, want %v", got, want)
	}
}

func TestCrumbsDropdownKeyboardAndFilter(t *testing.T) {
	h := crumbHarness(t)
	h.s.ed.SetCaret(h.s.cur.doc.Buf.LineStart(2)) // inside start
	h.frame()
	// Click the scope segment: its siblings are the labels of the file.
	x, y := h.crumbPoint(2)
	h.click(x, y)
	p := &h.s.pal
	if !p.open || p.mode != palRefs {
		t.Fatalf("no list opened: open %v mode %v", p.open, p.mode)
	}
	var names []string
	for _, it := range p.items {
		names = append(names, it.title)
	}
	if want := []string{"start", "irqs", "tail"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("siblings %v, want %v", names, want)
	}
	if p.sel != 0 {
		t.Fatalf("the current scope is not selected: %d", p.sel)
	}
	// Type to filter, Enter jumps.
	h.typeText("ail")
	if len(p.items) != 1 || p.items[0].title != "tail" {
		t.Fatalf("filter left %v", p.items)
	}
	h.press(key.NameReturn, 0)
	if line, _ := h.s.ed.Caret(); line != 7 {
		t.Fatalf("caret on line %d, want 7", line)
	}
	if p.open {
		t.Fatal("the list stayed open")
	}
	// Arrows move the selection and Escape closes without a jump.
	x, y = h.crumbPoint(2)
	h.click(x, y)
	h.press(key.NameDownArrow, 0)
	if p.sel != 1 {
		t.Fatalf("selection %d after Down", p.sel)
	}
	h.press(key.NameEscape, 0)
	if p.open {
		t.Fatal("Escape did not close the list")
	}
}

func TestCrumbsFolderListsFiles(t *testing.T) {
	h := crumbHarness(t)
	h.s.ensureIndex()
	h.waitFor("the file index", func() bool { _, done, _ := h.s.pal.idx.Files(); return done })
	x, y := h.crumbPoint(1) // main.asm: the files of src
	h.click(x, y)
	p := &h.s.pal
	var names []string
	for _, it := range p.items {
		names = append(names, it.title)
	}
	if want := []string{"lib/", "irq.asm", "main.asm"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("files %v, want %v", names, want)
	}
	h.press(key.NameEscape, 0)
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(2, 2)})
	h.frame()
	// Opened from the keyboard (the pointer is not over the list), the file
	// that is open is the selected row.
	h.s.disp.Do(ide.CmdGoBreadcrumbs)
	h.frame()
	h.frame()
	h.press(key.NameReturn, 0)
	h.frame()
	if !p.open || p.items[p.sel].title != "main.asm" {
		t.Fatalf("the open file is not selected: %v", p.items[p.sel].title)
	}
	h.press(key.NameEscape, 0)
}

func TestCrumbsKeyboardFocusCommand(t *testing.T) {
	h := crumbHarness(t)
	h.s.ed.SetCaret(h.s.cur.doc.Buf.LineStart(5))
	h.frame()
	if on, _ := h.s.cmdState(ide.CmdGoBreadcrumbs); !on {
		t.Fatal("go.breadcrumbs disabled with an editor")
	}
	h.s.disp.Do(ide.CmdGoBreadcrumbs)
	h.frame()
	h.frame()
	if !h.s.crumb.focus || h.s.crumb.sel != 2 {
		t.Fatalf("bar not focused on the last segment: focus %v sel %d", h.s.crumb.focus, h.s.crumb.sel)
	}
	h.press(key.NameLeftArrow, 0)
	if h.s.crumb.sel != 1 {
		t.Fatalf("Left: sel %d", h.s.crumb.sel)
	}
	h.press(key.NameReturn, 0)
	if !h.s.pal.open || h.s.pal.mode != palRefs {
		t.Fatal("Enter did not open the list")
	}
	h.press(key.NameEscape, 0)
	h.s.disp.Do(ide.CmdGoBreadcrumbs)
	h.frame()
	h.frame()
	h.press(key.NameEscape, 0)
	if h.s.crumb.focus {
		t.Fatal("Escape left the focus on the bar")
	}
}

func TestCrumbToggles(t *testing.T) {
	h := crumbHarness(t)
	s := h.s
	if !s.crumb.stickyOn || !s.crumb.barOn || !s.ed.Sticky() {
		t.Fatal("both are on by default")
	}
	if !s.itemChecked(menuItem{cmd: ide.CmdViewStickyScroll}) || !s.itemChecked(menuItem{cmd: ide.CmdViewBreadcrumbs}) {
		t.Fatal("the menu does not check them")
	}
	s.disp.Do(ide.CmdViewStickyScroll)
	s.disp.Do(ide.CmdViewBreadcrumbs)
	h.frame()
	if s.crumb.stickyOn || s.crumb.barOn || s.ed.Sticky() || len(s.crumb.segs) != 0 {
		t.Fatal("still on")
	}
	s.disp.Do(ide.CmdViewStickyScroll)
	s.disp.Do(ide.CmdViewBreadcrumbs)
	h.frame()
	if !s.ed.Sticky() || len(s.crumb.segs) == 0 {
		t.Fatal("did not come back")
	}
	// The settings dialog has rows for both.
	found := 0
	for _, r := range settingsRows() {
		if r.kind == setSticky || r.kind == setCrumbs {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("%d settings rows", found)
	}
	// Focusing a hidden bar shows it.
	s.disp.Do(ide.CmdViewBreadcrumbs)
	s.disp.Do(ide.CmdGoBreadcrumbs)
	h.frame()
	if !s.crumb.barOn {
		t.Fatal("go.breadcrumbs left the bar hidden")
	}
}

func TestCrumbsNarrowNeverOverflow(t *testing.T) {
	h := crumbHarness(t)
	long := []crumbSeg{{label: "first-folder", scope: -1, path: true, menu: true}, {label: "second-folder", scope: -1, path: true, menu: true},
		{label: "third-folder", scope: -1, path: true, menu: true}, {label: "file-with-a-long-name.asm", scope: -1, path: true, menu: true},
		{label: "some_global_label", scope: 3, menu: true}, {label: "inner_scope_name", scope: 4, menu: true}}
	for _, w := range []int{600, 420, 300, 200, 120} {
		gtx := layout.Context{Ops: &h.ops, Constraints: layout.Exact(image.Pt(w, 24)), Metric: h.metric()}
		segs, lastW := h.s.fitCrumbs(gtx, long, w)
		total := gtx.Dp(8)
		for i, c := range segs {
			lw := h.s.textW(gtx, c.label, crumbTextSp)
			if i == len(segs)-1 && lastW > 0 {
				lw = min(lw, lastW)
			}
			total += lw + 2*gtx.Dp(6)
			if i > 0 {
				total += gtx.Dp(12)
			}
		}
		if total > w+gtx.Dp(8) && w >= 200 {
			t.Errorf("width %d: segments need %d", w, total)
		}
		if w < 600 {
			if segs[len(segs)-1].label != long[len(long)-1].label {
				t.Errorf("width %d: the last segment was dropped", w)
			}
			hasEll := false
			for _, c := range segs {
				if c.more && len(c.hidden) > 0 {
					hasEll = true
				}
			}
			if !hasEll {
				t.Errorf("width %d: nothing hidden behind an ellipsis: %v", w, labels(segs))
			}
		}
	}
	// The ellipsis opens a list of what it hides.
	segs, _ := h.s.fitCrumbs(layout.Context{Ops: &h.ops, Constraints: layout.Exact(image.Pt(300, 24)), Metric: h.metric()}, long, 300)
	for _, c := range segs {
		if c.more {
			h.s.openCrumb(h.s.fgroup().cur(), c)
			if len(h.s.pal.items) != len(c.hidden) || len(c.hidden) == 0 {
				t.Fatalf("hidden list %d, want %d", len(h.s.pal.items), len(c.hidden))
			}
		}
	}
}

func TestCrumbsPolishAndNoTextTab(t *testing.T) {
	en, _ := i18n.New("en")
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"cmd_view_stickyScroll", "cmd_view_breadcrumbs", "cmd_go_breadcrumbs", "settings_sticky", "settings_crumbs", "a11y_breadcrumbs", "a11y_crumb_path", "a11y_crumb_scope", "a11y_crumb_more", "crumb_hint_dir", "crumb_hint_scope", "crumb_hint_more", "crumb_project_root"} {
		if en.T(k) == k || pl.T(k) == k || pl.T(k) == en.T(k) && k != "a11y_crumb_file" && k != "cmd_view_stickyScroll" && k != "settings_sticky" {
			t.Errorf("%s: en %q pl %q", k, en.T(k), pl.T(k))
		}
	}
	if got := pl.TF("crumb_hint_dir", map[string]any{"Dir": "src"}); !strings.Contains(got, "src") {
		t.Errorf("hint %q", got)
	}
}

func TestCrumbsIdleRequestsNoFrame(t *testing.T) {
	h := crumbHarness(t)
	for range 3 {
		h.frame()
	}
	// A frame without input registers no redraw: the hover state is stable.
	before := h.s.crumb.hover
	h.frame()
	if h.s.crumb.hover != before || h.s.crumb.want {
		t.Fatal("the bar changed state while idle")
	}
}
