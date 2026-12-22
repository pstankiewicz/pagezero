package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/semantic"

	"pagezero/internal/i18n"
)

// The main window cannot be smaller than 640x480 dp (windowMinWidthDp,
// windowMinHeightDp). Every dialog and popup must fit fully at exactly that
// size, in both languages, with and without a toast, and its buttons must
// lie inside its box (audit 41 B: P2, P3, P4, R2).
func TestDialogsFitTheMinimumWindow(t *testing.T) {
	if windowMinWidthDp != 640 || windowMinHeightDp != 480 {
		t.Fatalf("minimum window %dx%d", windowMinWidthDp, windowMinHeightDp)
	}
	type dlg struct {
		name string
		rig  func(t *testing.T) *harness
		open func(h *harness)
	}
	plain := func(t *testing.T) *harness { return ringHarness(t) }
	dlgs := []dlg{
		{"examples", plain, func(h *harness) { h.s.openExamples() }},
		{"routines", plain, func(h *harness) { h.s.openRoutines() }},
		{"newproject", plain, func(h *harness) { h.s.openNewProject() }},
		{"settings", plain, func(h *harness) { h.s.openSettings() }},
		{"tools", plain, func(h *harness) {
			h.s.openTools("")
			for i := 0; i < 12; i++ {
				h.s.xt.log.Write([]byte("a line of the log of a tool\n"))
			}
		}},
		{"table", plain, func(h *harness) { h.s.openTool("table") }},
		{"gradient", plain, func(h *harness) { h.s.openTool("gradient") }},
		{"text", plain, func(h *harness) { h.s.openTool("text") }},
		{"scroller", plain, func(h *harness) { h.s.openTool("scroller") }},
		{"calc", plain, func(h *harness) { h.s.openTool("calc") }},
		{"mux", plain, func(h *harness) { h.s.openTool("mux") }},
		{"record-animation", plain, func(h *harness) { h.s.showAnimQuestion() }},
		{"question", plain, func(h *harness) {
			long := ""
			for i := 0; i < 80; i++ {
				long += "a-long-stash-name-number-" + string(rune('a'+i%26)) + " "
			}
			h.s.showModal("Question", long, modalBtn{label: "OK", act: func() {}, def: true}, modalBtn{label: "Cancel", cancel: true})
		}},
		{"disk-form", relRigHarness, func(h *harness) { h.s.diskNewREL(h.s.disk.cur) }},
		// The REL file is made first, so the disk tab behind the box already
		// shows its buttons for a selected file when the shell map is taken.
		{"disk-records", func(t *testing.T) *harness {
			h := relRigHarness(t)
			h.s.diskNewREL(h.s.disk.cur)
			h.frame()
			h.s.disk.rel.form[0].SetText("REC")
			h.s.disk.rel.form[1].SetText("254")
			h.s.relFormCreate()
			h.s.closeRecords()
			h.frame()
			return h
		}, func(h *harness) { h.s.diskRecords(h.s.disk.rel.t) }},
	}
	for _, size := range []image.Point{{windowMinWidthDp, windowMinHeightDp}, {windowWidthDp, windowHeightDp}} {
		for _, lang := range []string{"en", "pl"} {
			for _, toast := range []bool{false, true} {
				for _, bar := range []bool{false, true} {
					for _, d := range dlgs {
						h := d.rig(t)
						forceViceBar(h, bar)
						tr, err := i18n.New(lang)
						if err != nil {
							t.Fatal(err)
						}
						h.s.tr = tr
						h.size = size
						if toast {
							h.s.notify(notice{kind: toastError, text: "Ultimate failed: nothing accepted the connection at this address. Check the device.", acts: []toastAct{{label: "Test connection", act: func() {}, primary: true}}})
						}
						h.frame()
						shell := map[string]bool{} // the buttons of the window under the dialog
						for _, n := range h.semNodes() {
							shell[n.Desc.Label+n.Desc.Bounds.String()] = true
						}
						d.open(h)
						for range 10 {
							h.frame()
						}
						name := d.name + " " + lang + " " + size.String()
						if bar {
							name += " vicebar"
						}
						if toast {
							name += " toast"
						}
						u := &h.s.toasts
						box := u.dlgUsed
						if box.Empty() {
							t.Errorf("%s: no box", name)
							continue
						}
						if !box.In(image.Rectangle{Max: size}) {
							t.Errorf("%s: box %v leaves the window", name, box)
						}
						if toast && !u.rect.Empty() && u.rect.Overlaps(box) {
							t.Errorf("%s: toast %v covers the box %v", name, u.rect, box)
						}
						// The Tools body scrolls when the box is low. The semantic
						// bounds of a row scrolled out of its viewport still lie in
						// the unclipped layout, below the box ("Use this path" at
						// 640x480 with a toast, seen under -race where the recheck
						// has finished by then). It is clipped away and not
						// drawn, so it is not an overflow.
						var vp, content image.Rectangle
						if x := &h.s.xt; d.name == "tools" && !x.bodyVP.Empty() {
							vp = x.bodyVP
							content = image.Rect(vp.Min.X, vp.Min.Y-x.bodyTop, vp.Max.X, vp.Min.Y-x.bodyTop+x.bodyFull)
						}
						for _, n := range h.semNodes() {
							b := n.Desc.Bounds
							if n.Desc.Class != semantic.Button || b.Empty() || !b.Overlaps(box) || b.In(box) {
								continue
							}
							foot := false
							for _, fb := range h.s.xt.footBtns {
								foot = foot || fb == b
							}
							if !foot && !vp.Empty() && b.In(content) && b.Min.Y >= vp.Max.Y {
								continue // scrolled out of the body viewport (not a foot button)
							}
							if shell[n.Desc.Label+b.String()] || b.Dx() >= box.Dx() || b.Dy() >= box.Dy() {
								continue // a panel under the box
							}
							t.Errorf("%s: button %q %v leaves the box %v", name, n.Desc.Label, b, box)
						}
					}
				}
			}
		}
	}
}

// B41-P4: the command palette stays inside a low window and the selected row
// is always one of the rows drawn.
func TestPaletteIsCappedToTheWindow(t *testing.T) {
	for _, size := range []image.Point{{640, 480}, {640, 300}, {640, 200}} {
		h := ringHarness(t)
		h.size = size
		h.s.openPalette(palCommands)
		for range 4 {
			h.frame()
		}
		p := &h.s.pal
		if len(p.items) < 20 {
			t.Fatalf("only %d commands", len(p.items))
		}
		if p.boxed.Max.Y > size.Y || p.boxed.Min.Y < 0 {
			t.Errorf("%v: palette box %v leaves the window", size, p.boxed)
		}
		for range 30 {
			h.press(key.NameDownArrow, 0)
			h.frame()
			if p.sel < p.top || p.sel >= p.top+p.vis {
				t.Fatalf("%v: selection %d outside rows %d..%d", size, p.sel, p.top, p.top+p.vis)
			}
			if p.boxed.Max.Y > size.Y {
				t.Fatalf("%v: palette box %v leaves the window", size, p.boxed)
			}
		}
	}
}

// B41-P3, B41-R1: a question with choice rows and a long message fits the
// minimum window, its buttons stay in the box, only PageDown scrolls the
// message (Up and Down move the choice rows), and the cue says so.
func TestModalWithChoiceRowsCueAndFit(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := flowHarness(t, lang)
		h.size = image.Pt(windowMinWidthDp, windowMinHeightDp)
		long := ""
		for i := 0; i < 80; i++ {
			long += "a-long-stash-name-number-" + string(rune('a'+i%26)) + " "
		}
		opts := []*modalOpt{
			{label: "Length", choices: []string{"1 s", "2 s", "5 s", "10 s"}},
			{label: "Rate", choices: []string{"10", "25", "50"}},
			{label: "Format", choices: []string{"GIF", "PNG sequence"}},
			{label: "Border", choices: []string{"None", "Small", "Full"}},
		}
		h.s.showModalOpts("Record", long, opts, modalBtn{label: "Record", act: func() {}, def: true}, modalBtn{label: "Cancel", cancel: true})
		for range 3 {
			h.frame()
		}
		box := h.s.toasts.dlgUsed
		if box.Empty() || !box.In(image.Rectangle{Max: h.size}) {
			t.Fatalf("%s: box %v in a window of %v", lang, box, h.size)
		}
		m := h.s.modal
		h.press(key.NameDownArrow, 0)
		h.frame()
		if m.msgTop != 0 || m.osel != 1 {
			t.Errorf("%s: Down: msgTop %d, osel %d", lang, m.msgTop, m.osel)
		}
		h.press(key.NamePageDown, 0)
		h.frame()
		if m.msgTop <= 0 {
			t.Errorf("%s: PageDown did not scroll", lang)
		}
		cue := h.s.tr.T("modal_more_opts")
		if strings.Contains(cue, "Down") || strings.Contains(cue, "Dół") {
			if !strings.Contains(cue, "PageDown") || strings.Contains(strings.ReplaceAll(cue, "PageDown", ""), "Down") || strings.Contains(cue, "Dół") {
				t.Errorf("%s: cue %q names a key that does not scroll", lang, cue)
			}
		}
		if cue == h.s.tr.T("modal_more") {
			t.Errorf("%s: the cue is the same with choice rows", lang)
		}
	}
}
