package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/vim"
	"pagezero/internal/ide"
	"pagezero/internal/snapshot"
)

// seedSnapshots puts snapshots with fixed old times into the project's store,
// as a past session would have left them (newest last).
func seedSnapshots(t *testing.T, root string, names ...string) {
	t.Helper()
	st, err := snapshot.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range names {
		tm := time.Date(2026, 1, 1+i, 12, 0, 0, 0, time.UTC)
		st.SetClock(func() time.Time { return tm })
		p, err := st.Begin(name, "note of "+name, "main")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.Path, []byte("VICE Snapshot File\x1a"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Commit(p); err != nil {
			t.Fatal(err)
		}
	}
}

func (r *debugRig) snapshots() []snapshot.Entry {
	r.t.Helper()
	st := r.s.snapStore()
	if st == nil {
		r.t.Fatal("no snapshot store")
	}
	l, err := st.List()
	if err != nil {
		r.t.Fatal(err)
	}
	return l
}

// snapZones returns the clickable zones of the Snapshots tab after the tab
// strip: the save button, then four per row (name, note, restore, delete).
func (r *debugRig) snapZones() []zone {
	r.t.Helper()
	r.frame()
	r.frame()
	// The panel's action (Save snapshot) first, then the rows of the body;
	// the chrome's zones run through clickZone.
	d := r.s.dbg
	var zs []zone
	for _, z := range d.zones {
		if z.kind == zAction {
			zs = append(zs, zone{r: z.r, act: func() { r.s.clickZone(z) }})
		}
	}
	for _, z := range d.zones {
		if z.r.Min.Y >= d.bodyTop() && z.kind == zFunc {
			zs = append(zs, z)
		}
	}
	return zs
}

// submitSnapshotName answers the name field the save command opens.
func (r *debugRig) submitSnapshotName(text string) {
	r.t.Helper()
	a := r.s.gfx.ask
	if a == nil || a.submit == nil {
		r.t.Fatal("the save did not open the name field")
	}
	r.s.closeAsk()
	a.submit(text)
}

func TestSnapshotKeysSaveAndRestore(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	if !r.s.cmdEnabled(ide.CmdSnapshotSave) || !r.s.cmdEnabled(ide.CmdApplyChanges) || !r.s.cmdEnabled(ide.CmdSnapshotList) {
		t.Fatal("the commands are off with a running program")
	}
	// Restoring with nothing saved says so.
	r.press(key.NameF7, key.ModAlt)
	if !strings.Contains(r.s.status, "no snapshot") {
		t.Fatalf("status %q", r.s.status)
	}
	// A late state event of the running session that says the same as before
	// (a new Seq, the same text) must not wipe the message.
	r.s.seq = 0
	r.s.poll()
	if !strings.Contains(r.s.status, "no snapshot") {
		t.Fatalf("a late state event wiped the status: %q", r.s.status)
	}
	r.press(key.NameF6, key.ModAlt)
	r.submitSnapshotName("")
	r.waitFor("saved", func() bool { return strings.HasPrefix(r.s.status, "Snapshot saved") })
	if l := r.snapshots(); len(l) != 1 || r.fake.Count("SaveSnapshot") != 1 {
		t.Fatalf("list %+v calls %q", l, r.fake.Calls())
	}
	r.press(key.NameF7, key.ModAlt)
	r.waitFor("restored", func() bool { return strings.HasPrefix(r.s.status, "Snapshot restored") })
	if r.fake.Count("LoadSnapshot") != 1 {
		t.Fatalf("calls %q", r.fake.Calls())
	}
}

func TestApplyChangesKeyAndMenu(t *testing.T) {
	r := newDebugRig(t)
	if r.s.cmdEnabled(ide.CmdApplyChanges) || r.s.cmdEnabled(ide.CmdApplyChangesJump) || r.s.cmdEnabled(ide.CmdSnapshotSave) {
		t.Fatal("enabled without a program")
	}
	r.startDebugging()
	// Apply Changes is in the Build menu, the snapshots in the Debug menu.
	in := func(menu string) map[ide.Command]bool {
		found := map[ide.Command]bool{}
		for _, top := range r.s.menu.tops {
			if top.title != r.s.tr.T(menu) {
				continue
			}
			for c := range menuCmds(top.items()) {
				found[c] = true
			}
		}
		return found
	}
	build, debug := in("menu_build"), in("menu_debug")
	// Apply Changes is in the top group of the Debug menu as well.
	if !build[ide.CmdApplyChanges] || !debug[ide.CmdApplyChanges] {
		t.Errorf("Apply Changes is not in the Build and the Debug menu")
	}
	if !build[ide.CmdApplyChangesJump] || debug[ide.CmdApplyChangesJump] {
		t.Errorf("Apply Changes and Jump is not (only) in the Build menu")
	}
	for _, c := range []ide.Command{ide.CmdSnapshotSave, ide.CmdSnapshotRestore, ide.CmdSnapshotList} {
		if !debug[c] {
			t.Errorf("%s is not in the Debug menu", c)
		}
	}
	if r.s.cmdTitle(ide.CmdApplyChangesJump) != "Apply Changes and Jump to…" {
		t.Errorf("title %q", r.s.cmdTitle(ide.CmdApplyChangesJump))
	}
	// A BASIC program cannot be patched: Alt+F5 refuses, nothing restarts.
	r.press(key.NameF5, key.ModAlt)
	r.waitFor("refused", func() bool { return strings.HasPrefix(r.s.status, "Changes not applied") })
	if !strings.Contains(r.s.status, "BASIC") || r.s.ctl.Status().Kind != ide.KindReloadRefused {
		t.Fatalf("status %q", r.s.status)
	}
	// The old Hot Reload ID still works from the Vim command line.
	r.s.closeAsk()
	seq := r.s.ctl.Status().Seq
	r.s.vimCommand(r.s.fgroup(), r.s.fgroup().cur(), vim.Command{Name: "debug.hotReload", Palette: true})
	r.waitFor("alias", func() bool {
		st := r.s.ctl.Status()
		return st.Seq > seq && st.Kind == ide.KindReloadRefused && !st.Busy
	})
	// Apply Changes and Jump asks for the address in the strip.
	r.s.closeAsk()
	r.s.disp.Do(ide.CmdApplyChangesJump)
	if a := r.s.gfx.ask; a == nil || !a.hasText || a.label != r.s.tr.T("apply_prompt_jump") {
		t.Fatalf("strip %+v", a)
	}
}

// Apply Changes is in the Build menu; on a BASIC program it is refused, the
// program is not restarted, and the strip offers Restart Program (no "apply
// anyway": only the data rules can be overridden). The Problems panel keeps
// an entry.
func TestApplyChangesRefusalOffersRestart(t *testing.T) {
	r := newDebugRig(t)
	if r.s.cmdEnabled(ide.CmdApplyChanges) {
		t.Fatal("enabled without a program")
	}
	r.s.applyChanges(ide.ReloadOptions{})
	if !strings.Contains(r.s.status, "needs a running program") {
		t.Fatalf("status %q", r.s.status)
	}
	r.startDebugging()
	inBuild := false
	for _, top := range r.s.menu.tops {
		if top.title != r.s.tr.T("menu_build") {
			continue
		}
		for _, it := range top.items() {
			inBuild = inBuild || it.cmd == ide.CmdApplyChanges
		}
	}
	if !inBuild || !r.s.cmdEnabled(ide.CmdApplyChanges) || r.s.cmdTitle(ide.CmdApplyChanges) != "Apply Changes to Running Program" {
		t.Fatal("Apply Changes is not in the Build menu or is off")
	}
	r.s.disp.Do(ide.CmdApplyChanges)
	r.waitFor("refused", func() bool { return strings.HasPrefix(r.s.status, "Changes not applied") })
	if !strings.Contains(r.s.status, "BASIC") || r.s.ctl.Status().Kind != ide.KindReloadRefused {
		t.Fatalf("status %q", r.s.status)
	}
	a := r.s.gfx.ask
	if a == nil || len(a.buttons) != 2 || a.buttons[0].label != "Restart Program" || a.buttons[1].label != "Cancel" {
		t.Fatalf("strip %+v", a)
	}
	found := false
	for _, p := range r.s.ctl.Status().Diagnostics {
		if p.Key == "hot_patch_refused" {
			found = true
			if msg, ok := r.s.diagMessage(p.Key, strings.Split(p.Arg, "\x1f")); !ok || !strings.Contains(msg, "BASIC") {
				t.Fatalf("problem text %q", msg)
			}
		}
	}
	if !found {
		t.Fatal("no Problems entry")
	}
}

func TestSnapshotsTabListRenameNoteRestoreDelete(t *testing.T) {
	r := newDebugRig(t)
	seedSnapshots(t, r.s.ws.Project.Root, "first", "second", "third")
	r.startDebugging()
	r.s.disp.Do(ide.CmdSnapshotList)
	r.frame()
	if r.s.dbg.tab != tabSnapshots {
		t.Fatalf("tab %d", r.s.dbg.tab)
	}
	if got := r.s.snapshotList(); len(got) != 3 || got[0].Name != "third" {
		t.Fatalf("list %+v", got)
	}
	// Four zones per row after the save button: name, note, restore, delete.
	zs := r.snapZones()
	if len(zs) != 1+3*4 {
		t.Fatalf("%d zones", len(zs))
	}

	// Rename the middle row ("second") through its prompt.
	zs[1+4].act()
	if !r.s.dbg.prompt.active || r.s.dbg.prompt.ed.Text() != "second" {
		t.Fatalf("prompt %+v %q", r.s.dbg.prompt.active, r.s.dbg.prompt.ed.Text())
	}
	r.s.dbg.prompt.commit("renamed\nsnapshot")
	r.s.dbg.prompt.active = false
	r.snapZones()
	if l := r.snapshots(); l[1].Name != "renamed snapshot" {
		t.Fatalf("list %+v", l)
	}
	if got := r.s.snapshotList(); got[1].Name != "renamed snapshot" {
		t.Fatalf("the tab shows %+v", got)
	}

	// Its note.
	zs = r.snapZones()
	zs[1+4+1].act()
	if r.s.dbg.prompt.ed.Text() != "note of second" {
		t.Fatalf("note prompt %q", r.s.dbg.prompt.ed.Text())
	}
	r.s.dbg.prompt.commit("the bug is near")
	r.s.dbg.prompt.active = false
	if l := r.snapshots(); l[1].Note != "the bug is near" {
		t.Fatalf("list %+v", l)
	}

	// Restore the oldest row.
	zs = r.snapZones()
	oldest := r.snapshots()[2]
	zs[1+8+2].act()
	r.waitFor("restore", func() bool { return strings.HasPrefix(r.s.status, "Snapshot restored: first") })
	if r.fake.Count("LoadSnapshot "+oldest.ID) != 1 {
		t.Fatalf("calls %q", r.fake.Calls())
	}

	// Delete the first row.
	zs = r.snapZones()
	gone := r.snapshots()[0].ID
	zs[1+0+3].act()
	a := r.s.gfx.ask
	if a == nil || len(a.buttons) != 2 || len(r.snapshots()) != 3 {
		t.Fatalf("delete did not ask first: %+v", a)
	}
	a.buttons[1].act() // Cancel keeps it
	if len(r.snapshots()) != 3 {
		t.Fatal("cancel deleted the snapshot")
	}
	zs[1+0+3].act()
	r.s.gfx.ask.buttons[0].act()
	r.snapZones()
	l := r.snapshots()
	if len(l) != 2 || l[0].ID == gone || len(r.s.snapshotList()) != 2 {
		t.Fatalf("list %+v", l)
	}

	// The save button saves one more.
	zs = r.snapZones()
	zs[0].act()
	r.submitSnapshotName("")
	r.waitFor("saved", func() bool { return strings.HasPrefix(r.s.status, "Snapshot saved") })
	r.snapZones()
	if len(r.snapshots()) != 3 || len(r.s.snapshotList()) != 3 {
		t.Fatalf("list %+v", r.snapshots())
	}
}

// ---- the live preview ----

func (r *debugRig) reads() int { return r.fake.Count("ReadMemory") }

// runFrames draws frames for d.
func (r *debugRig) runFrames(d time.Duration) {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		r.frame()
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLivePreviewReadsOnlyWhileRunningVisibleAndSelected(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	d := r.s.dbg
	d.tab = tabMemory
	d.hidden = false

	// Off in the settings (the default): nothing is read while it runs.
	r.runFrames(300 * time.Millisecond)
	if n := r.reads(); n != 0 {
		t.Fatalf("%d reads with the preview off", n)
	}

	d.liveHz = 20
	// Another tab than Memory and Screen: nothing.
	d.tab = tabStack
	r.runFrames(300 * time.Millisecond)
	if n := r.reads(); n != 0 {
		t.Fatalf("%d reads on the stack tab", n)
	}
	// The dock hidden: nothing.
	d.tab, d.hidden = tabMemory, true
	r.runFrames(300 * time.Millisecond)
	if n := r.reads(); n != 0 {
		t.Fatalf("%d reads with the dock hidden", n)
	}

	// Running, shown and selected: it reads, and the tab shows the snapshot.
	d.hidden = false
	r.waitFor("a live read", func() bool { return r.reads() > 0 && d.have && d.liveSnap })
	if !d.snap.Live || len(d.snap.Mem.Data) == 0 {
		t.Fatalf("snapshot %+v", d.snap)
	}
	// It keeps reading, but no faster than the rate: 20 a second is 50 ms.
	n0 := r.reads()
	r.runFrames(400 * time.Millisecond)
	if got := r.reads() - n0; got < 2 || got > 10 {
		t.Fatalf("%d reads in 400 ms at 20 a second", got)
	}

	// The Screen tab reads too.
	d.tab = tabScreen
	n0 = r.fake.Count("ReadMemory io d000")
	r.waitFor("a screen read", func() bool { return r.fake.Count("ReadMemory io d000") > n0 })

	// Stopped: the live reads end (the normal refresh takes over).
	d.tab = tabMemory
	r.stopAt(2)
	if d.liveSnap {
		t.Fatal("a live snapshot is still shown for a stopped program")
	}
	n0 = r.reads()
	r.runFrames(300 * time.Millisecond)
	if got := r.reads() - n0; got > 1 {
		t.Fatalf("%d reads while stopped", got)
	}
}

func TestSnapshotTimeColumnFitsItsText(t *testing.T) {
	for _, cols := range []int{60, 100, 200} {
		c := snapColumns(cols)
		if c.wTime <= len([]rune(snapTimeLayout)) {
			t.Fatalf("time column %d is not wider than its text", c.wTime)
		}
		if c.cName < c.wTime || c.cNote < c.cName+c.wName {
			t.Fatalf("columns overlap: %+v", c)
		}
	}
	r := newDebugRig(t)
	seedSnapshots(t, r.s.ws.Project.Root, "first")
	r.startDebugging()
	r.s.disp.Do(ide.CmdSnapshotList)
	seen := map[string]bool{}
	textSpy = func(s string) { seen[s] = true }
	defer func() { textSpy = nil }()
	r.frame()
	r.frame()
	if want := r.s.snapshotList()[0].Time().Format(snapTimeLayout); !seen[want] {
		t.Fatalf("the full time is not drawn: %v", seen)
	}
}

func TestReloadFixSaysWhatToChange(t *testing.T) {
	r := newDebugRig(t)
	for reason, want := range map[ide.ReloadReason]string{
		ide.ReloadPC:          "leaves that code",
		ide.ReloadIRQ:         "leaves that code",
		ide.ReloadWritable:    "out of that segment",
		ide.ReloadRuntimeData: "out of that segment",
		ide.ReloadBASIC:       "edited BASIC",
		ide.ReloadPacked:      "new build",
		ide.ReloadNoImage:     "new image",
		ide.ReloadLabelMoved:  "layout changed",
		ide.ReloadLoadAddress: "layout changed",
		ide.ReloadSize:        "layout changed",
		ide.ReloadSegments:    "layout changed",
	} {
		got := r.s.reloadFix(ide.ReloadInfo{Reason: reason, At: 0x801})
		if !strings.Contains(got, want) || !strings.Contains(got, "Restart Program") {
			t.Errorf("reason %v: %q lacks %q", reason, got, want)
		}
	}
	// Only the layout reasons talk about a layout.
	for _, reason := range []ide.ReloadReason{ide.ReloadBASIC, ide.ReloadPacked, ide.ReloadNoImage} {
		if got := r.s.reloadFix(ide.ReloadInfo{Reason: reason}); strings.Contains(got, "layout") {
			t.Errorf("reason %v blames the layout: %q", reason, got)
		}
	}
}

// The question strip of a refused Apply shows the reason and the fix, and
// Enter takes the first button, Restart.
func TestApplyRefusedStripShowsFixAndEnterRestarts(t *testing.T) {
	r := newDebugRig(t)
	r.s.askApplyRefused(ide.ReloadInfo{Reason: ide.ReloadBASIC})
	a := r.s.gfx.ask
	if a == nil || !strings.Contains(a.label, "BASIC program") || !strings.Contains(a.label, "edited BASIC") {
		t.Fatalf("strip %+v", a)
	}
	if !a.enterDefault || a.buttons[0].label != r.s.tr.T("apply_btn_restart") {
		t.Fatalf("Enter does not restart: %+v", a)
	}
}

// Restoring a snapshot taken with another build asks first; one of the same
// build, or with no stamp, does not.
func TestRestoreSnapshotOfOlderBuildAsks(t *testing.T) {
	r := newDebugRig(t)
	seedSnapshots(t, r.s.ws.Project.Root, "old")
	root := r.s.ws.Project.Root
	bs, _ := snapshot.Open(root)
	bs.SetClock(func() time.Time { return time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC) })
	p, err := bs.Begin("built", "", "main")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.Path, []byte("VICE Snapshot File\x1a"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.Entry.Build = "old"
	if _, err := bs.Commit(p); err != nil {
		t.Fatal(err)
	}
	r.startDebugging()
	var plain, e snapshot.Entry
	for _, x := range r.snapshots() {
		if x.Build == "" {
			plain = x
		} else {
			e = x
		}
	}
	r.s.buildStamp = func() string { return "new" }
	// No stamp (an older version's file): restores at once.
	r.s.restoreSnapshot(plain.ID)
	if r.s.gfx.ask != nil {
		t.Fatal("asked for a snapshot without a build stamp")
	}
	r.s.restoreSnapshot(e.ID)
	a := r.s.gfx.ask
	if a == nil || len(a.buttons) != 2 || !strings.Contains(a.label, "older build") {
		t.Fatalf("no warning: %+v", a)
	}
	a.buttons[1].act()
	r.s.buildStamp = func() string { return "old" }
	r.s.gfx.ask = nil
	r.s.restoreSnapshot(e.ID)
	if r.s.gfx.ask != nil {
		t.Fatal("asked for a snapshot of the same build")
	}
}

func TestSnapshotOldBuildAskText(t *testing.T) {
	r := newDebugRig(t)
	got := r.s.tr.TF("snap_ask_old_build", map[string]any{"Name": "x"})
	if !strings.Contains(got, "older build") {
		t.Fatalf("%q", got)
	}
}

// The Build menu has one Machine row (the submenu), not a command row and a
// submenu row for the same thing.
func TestBuildMenuHasOneMachineRow(t *testing.T) {
	r := newDebugRig(t)
	machine := 0
	for _, top := range r.s.menu.tops {
		if top.title != r.s.tr.T("menu_build") {
			continue
		}
		for _, it := range top.items() {
			if it.cmd == ide.CmdMachineMenu {
				t.Error("the command row is still in the Build menu")
			}
			if it.sub != nil && it.label == r.s.tr.T("tb_machine_menu") {
				machine++
			}
		}
	}
	if machine != 1 {
		t.Fatalf("%d Machine submenu rows", machine)
	}
}

// Restart Program saves the open editors first, like Run, Debug and Apply
// Changes, so the new source is what gets built.
func TestRestartProgramSavesOpenEditors(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	od := r.curOD()
	if od == nil {
		t.Fatal("no open document")
	}
	_, err := od.doc.Buf.Edit(0, 0, []byte("5 rem restart\n"), buffer.Other)
	must(t, err)
	if !od.doc.Buf.Modified() {
		t.Fatal("tab not dirty")
	}
	r.s.restartProgram()
	if od.doc.Buf.Modified() {
		t.Fatal("tab still dirty after Restart Program")
	}
	if b, _ := os.ReadFile(od.doc.Path); !strings.HasPrefix(string(b), "5 rem restart\n") {
		t.Fatalf("disk %q", b)
	}
}

// The selector's Machine row shows the current machine before its arrow.
func TestSelectorMachineRowShowsCurrentMachine(t *testing.T) {
	r := newDebugRig(t)
	if !r.s.canEditMachine() {
		t.Skip("the rig's project cannot edit its machine")
	}
	for _, it := range r.s.machineMenuItems() {
		if it.sub != nil && it.label == r.s.tr.T("tb_machine_menu") {
			if it.value == "" || it.value != r.s.machineProfile().Name {
				t.Fatalf("value %q, want %q", it.value, r.s.machineProfile().Name)
			}
			return
		}
	}
	t.Fatal("no Machine row")
}
