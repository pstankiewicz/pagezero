package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// center is the middle of the first button with this label, in the window.
func (h *harness) centerOf(label string) (image.Point, bool) {
	for _, n := range h.semNodes() {
		if n.Desc.Class == roleButton && n.Desc.Label == label {
			b := n.Desc.Bounds
			return b.Min.Add(b.Size().Div(2)), true
		}
	}
	return image.Point{}, false
}

func (h *harness) hoverAtPoint(p image.Point) {
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
	h.frame()
	h.frame()
}

// The Tunes tab has real buttons with tooltips that name the key, and a click
// on a button does what its key does.
func TestMusicTunesButtonsHaveTooltipsWithKeys(t *testing.T) {
	h := musicRig(t, map[string]string{"music/title.sid": string(tunePSID(0x1000, 0x500))})
	h.s.toggleMusic(musicTabTunes)
	h.frame()
	h.frame()
	var tips [][2]string
	tipSpy = func(name, keys string) { tips = append(tips, [2]string{name, keys}) }
	old := tipDelay
	tipDelay = 0
	defer func() { tipSpy, tipDelay = nil, old }()
	for _, c := range []struct{ label, tip, key string }{
		{"Add", "Add a .sid tune to the project", "A"},
		{"Relocate", "Relocate the selected tune with sidreloc", "R"},
		{"SID chips", "Set the extra SID chips VICE gets", "V"},
	} {
		p, ok := h.centerOf(c.label)
		if !ok {
			t.Fatalf("no button %q", c.label)
		}
		tips = nil
		h.hoverAtPoint(p)
		found := false
		for _, tp := range tips {
			found = found || tp == [2]string{c.tip, c.key}
		}
		if !found {
			t.Errorf("%s: tooltips %v, want %q with key %s", c.label, tips, c.tip, c.key)
		}
	}
	p, _ := h.centerOf("SID chips")
	h.click(p.X, p.Y)
	if !h.s.mus.prompt.active {
		t.Error("a click on SID chips did not open the prompt")
	}
}

// The effect fields have - and + buttons, a click on a row selects it, and the
// last effect cannot be deleted (the tooltip says why).
func TestMusicEffectsFieldsHaveSteppers(t *testing.T) {
	h := musicRig(t, map[string]string{"music/effects.sfx": ""})
	h.s.toggleMusic(musicTabSFX)
	h.frame()
	h.frame()
	f := &h.s.mus.sfx
	if f.bank == nil {
		t.Fatal("no bank")
	}
	e := &f.bank.Effects[0]
	e.Voice = 1
	h.s.sfxChanged()
	h.frame()
	p, ok := h.centerOf("Increase (Shift: by 10)")
	if !ok {
		t.Fatal("no increase button")
	}
	h.click(p.X, p.Y)
	if h.s.sfxCur().Voice != 2 {
		t.Errorf("voice %d after +, want 2", h.s.sfxCur().Voice)
	}
	p, _ = h.centerOf("Decrease (Shift: by 10)")
	h.click(p.X, p.Y)
	if h.s.sfxCur().Voice != 1 {
		t.Errorf("voice %d after -, want 1", h.s.sfxCur().Voice)
	}
	if _, ok := h.centerOf("The last effect cannot be deleted"); !ok {
		t.Error("the delete button does not say why it is off")
	}
	for _, l := range []string{"Play the effect", "Save the effects file", "Add a new effect", "Copy the selected effect"} {
		if _, ok := h.centerOf(l); !ok {
			t.Errorf("no toolbar button %q", l)
		}
	}
	// Add through the button, as N does.
	p, _ = h.centerOf("Add a new effect")
	h.click(p.X, p.Y)
	if len(f.bank.Effects) != 2 || f.sel != 1 {
		t.Errorf("%d effects, selected %d after New", len(f.bank.Effects), f.sel)
	}
	if _, ok := h.centerOf("Delete the selected effect"); !ok {
		t.Error("with two effects the delete button is on")
	}
}
