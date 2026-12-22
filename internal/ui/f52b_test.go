package ui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/debugger"
	"pagezero/internal/gitrepo"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

// B36-R1: a click on a Rewind point selects it; a double click or Enter
// restores the machine.
func TestRewindRowsSelectOnClickRestoreOnDoubleClickOrEnter(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         basicSrc,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	uf := undoFake{Session: fake, to: make(chan uint64, 8), info: &debugger.RewindInfo{
		Entries: []debugger.RewindEntry{{ID: 7, K: 100, Kind: debugger.RewindStop}, {ID: 8, K: 900, Kind: debugger.RewindStop}},
		Current: 8, CurrentK: 900, HasCurrent: true,
	}}
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return uf, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.plainBasicDock = true
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabRewind)
	r.frame()
	d := r.s.dbg
	var second zone // newest first: row 1 is point 7
	for _, z := range d.zones {
		if z.kind == zRow && z.arg == 1 {
			second = z
		}
	}
	if second.act == nil {
		t.Fatal("no row zone on the Rewind tab")
	}
	got := func() []uint64 {
		var ids []uint64
		for {
			select {
			case id := <-uf.to:
				ids = append(ids, id)
			case <-time.After(200 * time.Millisecond):
				return ids
			}
		}
	}
	now := time.Now()
	d.clickAt = now
	r.s.clickZone(second)
	if ids := got(); len(ids) != 0 || d.sel[tabRewind] != 2 {
		t.Fatalf("a single click: restored %v, sel %d", ids, d.sel[tabRewind])
	}
	d.clickAt = now.Add(100 * time.Millisecond)
	r.s.clickZone(second)
	if ids := got(); len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("a double click restored %v, want [7]", ids)
	}
	d.listKey(key.NameReturn)
	if ids := got(); len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("Enter restored %v, want [7]", ids)
	}
}

// B36-R2: Enter and a double click on a Submodules row ask before the update
// (it may clone over the network); the default is Cancel and the question
// names the number of submodules.
func TestGitSubmodulesRowAsksBeforeUpdating(t *testing.T) {
	gitEnvUI(t)
	root := gitProject(t)
	h, cfg := gitWindow(t, root)
	s := h.s
	h.showGit(cfg, root)
	gp := &s.gp
	n := gp.refreshes
	gp.setTab(gitTabModules)
	// Idle is not enough: the refresh result is applied a frame after the
	// worker finishes, and it would overwrite the list set below.
	h.gitReady(func() bool { h.frame(); return gp.refreshes > n && h.gitIdle() }, "the refresh of the tab")
	gp.mods = []gitrepo.Submodule{{Path: "lib/a", Hash: "0123456789"}, {Path: "lib/b", Hash: "0123456789"}}
	h.frame()
	h.frame()
	now := time.Now()
	at := rowZoneAt(t, s, 0)
	s.gitPress(at, now)
	if s.modal != nil {
		t.Fatal("a single click asked")
	}
	s.gitPress(at, now.Add(50*time.Millisecond))
	h.frame()
	if s.modal == nil || !strings.Contains(s.modal.msg, "2 submodules") {
		t.Fatalf("a double click: modal %+v", s.modal)
	}
	for _, b := range s.modal.btns {
		if b.def != b.cancel {
			t.Errorf("button %q: default %v, cancel %v", b.label, b.def, b.cancel)
		}
	}
	s.cancelModal()
	h.frame()
	s.gitActivate()
	if s.modal == nil {
		t.Fatal("Enter did not ask")
	}
}

// B36-R3: a pattern that names a menu lists the commands of that menu right
// after the titles that start with it; ">rec" and ">next" keep the File and
// Edit commands in the first four rows.
func TestPaletteCategoryBrowsing(t *testing.T) {
	for _, c := range []struct {
		pl    bool
		query string
		menu  func(palItem) bool
	}{
		{false, "git", nil}, {false, "file", nil}, {false, "edit", nil}, {false, "debug", nil}, {true, "plik", nil},
	} {
		h := palRig(t, c.pl)
		rows := palRowsOf(h, c.query)
		p := &h.s.pal
		n := 0
		for _, r := range rows[:min(len(rows), 8)] {
			i := -1
			for k, cmd := range p.cmds {
				if cmd == r.cmd {
					i = k
				}
			}
			if strings.HasPrefix(strings.ToLower(r.title), c.query) || i >= 0 && strings.HasPrefix(strings.ToLower(p.menus[i]), c.query) {
				n++
			}
		}
		if n < 8 {
			t.Errorf("pl=%v >%s: only %d of the first 8 rows are title starts or in the menu: %v", c.pl, c.query, n, rowTitles(rows[:min(len(rows), 8)]))
		}
	}
	for _, c := range []struct{ query, want string }{{"rec", "Open Recent…"}, {"next", "Find Next"}} {
		h := palRig(t, false)
		rows := palRowsOf(h, c.query)
		found := false
		for _, r := range rows[:min(len(rows), 4)] {
			found = found || r.title == c.want
		}
		if !found {
			t.Errorf(">%s: %q not in the first four: %v", c.query, c.want, rowTitles(rows[:min(len(rows), 6)]))
		}
	}
}

// A new Rewind point never moves the selection to another point: Enter
// restores the point that was clicked, and a pruned point clears the selection.
func TestRewindSelectionFollowsThePointID(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.bas\"]\n",
		"a.bas":         basicSrc,
	})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	uf := undoFake{Session: fake, to: make(chan uint64, 8), info: &debugger.RewindInfo{
		Entries: []debugger.RewindEntry{{ID: 7, K: 100, Kind: debugger.RewindStop}, {ID: 8, K: 900, Kind: debugger.RewindStop}},
		Current: 8, CurrentK: 900, HasCurrent: true,
	}}
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return uf, nil }
	h := newHarness(t, filepath.Join(root, "a.bas"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.plainBasicDock = true
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	r.stopAt(1)
	r.s.selectTab(tabRewind)
	r.frame()
	d := r.s.dbg
	var second zone // newest first: row 1 is point 7
	for _, z := range d.zones {
		if z.kind == zRow && z.arg == 1 {
			second = z
		}
	}
	d.clickAt = time.Now()
	r.s.clickZone(second)
	if d.sel[tabRewind] != 2 {
		t.Fatalf("sel %d after the click, want 2", d.sel[tabRewind])
	}
	uf.info.Entries = append(uf.info.Entries, debugger.RewindEntry{ID: 9, K: 950, Kind: debugger.RewindPeriodic})
	r.frame()
	r.frame()
	if d.sel[tabRewind] != 3 {
		t.Fatalf("sel %d after a new point, want 3 (point 7)", d.sel[tabRewind])
	}
	d.listKey(key.NameReturn)
	select {
	case id := <-uf.to:
		if id != 7 {
			t.Fatalf("Enter restored %d, want 7", id)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Enter restored nothing")
	}
	uf.info.Entries = uf.info.Entries[1:] // point 7 is pruned
	r.frame()
	r.frame()
	if d.sel[tabRewind] != 0 || d.rwSelID != 0 {
		t.Fatalf("sel %d, id %d after the point was pruned, want none", d.sel[tabRewind], d.rwSelID)
	}
}
