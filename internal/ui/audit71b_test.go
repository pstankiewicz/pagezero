package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
)

// dockHasKeys reports whether the dock holds the keyboard.
func (r *debugRig) dockHasKeys() bool { return r.router.Source().Focused(&r.s.dbg.tag) }

// editorGetsKeys types a letter and says whether it reached the editor.
func (r *debugRig) editorGetsKeys() bool {
	before := r.text()
	r.typeText("Q")
	return r.text() != before
}

// Every Debug > Panels command, group and panel, moves the keyboard into the
// dock; Escape gives it back (ux-principles 6.2, B46-P1, B46-P2).
func TestPanelCommandsTakeTheKeyboardAndEscapeGivesItBack(t *testing.T) {
	r := newDockRig(t, image.Pt(1200, 800))
	cmds := append(append([]ide.Command{}, ide.GroupCommands[:]...), ide.PanelCommands...)
	for _, c := range cmds {
		r.s.dbg.hidden = false
		r.s.runCommand(c)
		for range 4 {
			r.frame()
		}
		if !r.dockHasKeys() {
			t.Errorf("%s did not move the keyboard into the dock", c)
			continue
		}
		if r.editorGetsKeys() {
			t.Errorf("%s: typing reached the editor", c)
		}
		r.press(key.NameEscape, 0)
		r.frame()
		if r.dockHasKeys() || !r.editorGetsKeys() {
			t.Errorf("%s: Escape did not give the keyboard back", c)
		}
	}
}

func TestTabLeavesTheDock(t *testing.T) {
	r := newDockRig(t, image.Pt(1200, 800))
	for _, mods := range []key.Modifiers{0, key.ModShift} {
		r.s.runCommand(ide.CmdPanelStack)
		for range 4 {
			r.frame()
		}
		if !r.dockHasKeys() {
			t.Fatal("the dock has no keyboard")
		}
		r.press(key.NameTab, mods)
		r.frame()
		if r.dockHasKeys() || !r.editorGetsKeys() {
			t.Fatalf("Tab with %v did not leave the dock", mods)
		}
	}
}

func TestFocusCommandsMoveBetweenDockAndEditor(t *testing.T) {
	r := newDockRig(t, image.Pt(1200, 800))
	if !r.s.cmdEnabled(ide.CmdFocusDock) || !r.s.cmdEnabled(ide.CmdFocusEditor) {
		t.Fatal("the focus commands are off with a session")
	}
	r.s.runCommand(ide.CmdFocusDock)
	for range 4 {
		r.frame()
	}
	if !r.dockHasKeys() {
		t.Fatal("Focus Debugger Dock did not take the keyboard")
	}
	r.s.runCommand(ide.CmdFocusEditor)
	for range 3 {
		r.frame()
	}
	if r.dockHasKeys() || !r.editorGetsKeys() {
		t.Fatal("Focus Editor did not give the keyboard back")
	}
	// With the dock hidden, Focus Debugger Dock shows it.
	r.s.dbg.hidden = true
	r.s.runCommand(ide.CmdFocusDock)
	for range 4 {
		r.frame()
	}
	if r.s.dbg.hidden || !r.dockHasKeys() {
		t.Fatal("Focus Debugger Dock did not show the hidden dock")
	}
}

// A request for the keyboard does not outlive a hidden dock, and one that is
// never granted ends after a few frames: no endless invalidate.
func TestDockFocusRequestEnds(t *testing.T) {
	r := newDockRig(t, image.Pt(1200, 800))
	d := r.s.dbg
	d.hidden, d.focusReq = true, true
	r.frame()
	if d.focusReq || d.focusTries != 0 {
		t.Fatalf("a hidden dock keeps the request: %v %d", d.focusReq, d.focusTries)
	}
	d.hidden, d.focusTries = false, focusTriesMax // a request that has been asking for long
	d.focusReq = true
	r.frame()
	r.frame()
	if d.focusReq {
		t.Fatal("the request did not end")
	}
}

// The Snapshots tab is a list: Up and Down select, Enter restores, F2 and
// Shift+F2 open the prompts, Delete asks first (B46-P4).
func TestSnapshotsTabKeyboard(t *testing.T) {
	r := newDebugRig(t)
	seedSnapshots(t, r.s.ws.Project.Root, "first", "second", "third")
	r.startDebugging()
	r.frame()
	for _, c := range []ide.Command{ide.CmdSnapshotRename, ide.CmdSnapshotNote, ide.CmdSnapshotDelete} {
		r.s.disp.Do(ide.CmdSnapshotList)
		r.frame()
		if r.s.cmdEnabled(c) {
			t.Fatalf("%s is on with no row selected", c)
		}
		if why := r.s.cmdDisabledReason(c); why == "" || strings.Contains(why, "palette") {
			t.Fatalf("%s: reason %q", c, why)
		}
	}
	for range 4 {
		r.frame()
	}
	if !r.dockHasKeys() {
		t.Fatal("the Snapshots tab did not take the keyboard")
	}
	r.press(key.NameDownArrow, 0) // newest first: "third"
	r.press(key.NameDownArrow, 0) // "second"
	if r.s.dbg.sel[tabSnapshots] != 2 {
		t.Fatalf("selected %d", r.s.dbg.sel[tabSnapshots])
	}
	if !r.s.cmdEnabled(ide.CmdSnapshotRename) {
		t.Fatal("rename is off with a row selected")
	}
	r.press(key.NameF2, 0)
	if p := r.s.dbg.prompt; !p.active || p.ed.Text() != "second" {
		t.Fatalf("F2: prompt %v %q", p.active, p.ed.Text())
	}
	r.s.dbg.prompt.active = false
	r.s.dbg.focusReq = true // the prompt held the keyboard
	r.frame()
	r.frame()
	r.press(key.NameF2, key.ModShift)
	if p := r.s.dbg.prompt; !p.active || p.ed.Text() != "note of second" {
		t.Fatalf("Shift+F2: prompt %v %q", p.active, p.ed.Text())
	}
	r.s.dbg.prompt.active = false
	r.s.dbg.focusReq = true
	r.frame()
	r.press(key.NameDeleteForward, 0)
	if r.s.gfx.ask == nil {
		t.Fatal("Delete did not ask")
	}
	if n := len(r.snapshots()); n != 3 {
		t.Fatalf("Delete deleted without asking: %d left", n)
	}
	r.s.closeAsk()
	r.frame()
	// The commands do the same through the palette.
	r.s.runCommand(ide.CmdSnapshotDelete)
	if r.s.gfx.ask == nil {
		t.Fatal("the delete command did not ask")
	}
	r.s.closeAsk()
	r.s.dbg.focusReq = true
	r.frame()
	r.frame()
	r.press(key.NameReturn, 0)
	r.waitFor("restored", func() bool { return strings.HasPrefix(r.s.status, "Snapshot restored") })
	if !strings.Contains(r.s.status, "second") || r.fake.Count("LoadSnapshot") != 1 {
		t.Fatalf("status %q calls %q", r.s.status, r.fake.Calls())
	}
}

// The graphics editor messages say what happened and what to do, and keep the
// raw error after the explanation (ux-principles 2.5, 2.6; B46-P6).
func TestGfxMessagesSayWhatToDo(t *testing.T) {
	steps := map[string][]string{
		"en": {"try again", "Use a number", "Put the cursor", "try again"},
		"pl": {"spróbuj ponownie", "Wpisz liczbę", "Ustaw kursor", "spróbuj ponownie"},
	}
	for lang, want := range steps {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for i, id := range []string{"gfx_live_error", "gfx_addr_error", "gfx_no_data", "gfx_import_failed"} {
			m := tr.TF(id, map[string]any{"Err": "RAWERR"})
			if !strings.Contains(m, want[i]) {
				t.Errorf("%s %s: %q has no next step %q", lang, id, m, want[i])
			}
			if k := strings.Index(m, "RAWERR"); k >= 0 && k < len(m)/2 {
				t.Errorf("%s %s: the raw error comes first: %q", lang, id, m)
			}
		}
	}
}
