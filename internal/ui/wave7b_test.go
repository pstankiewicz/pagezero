package ui

import (
	"context"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
)

func TestMemoryAddressFieldAcceptsHexDecimalAndLabels(t *testing.T) {
	r := memRig(t)
	for text, want := range map[string]uint16{"$c000": 0xC000, "49152": 0xC000, "0x0400": 0x0400} {
		r.s.dbg.memAddr = 0
		if !r.s.gotoMemAddr(text) || r.s.dbg.memAddr != want {
			t.Errorf("%q: address %04x, want %04x", text, r.s.dbg.memAddr, want)
		}
	}
	r.s.dbg.memAddr = 0x0800
	if r.s.gotoMemAddr("no such label") || r.s.dbg.note == "" || r.s.dbg.memAddr != 0x0800 {
		t.Errorf("a bad address moved the view or said nothing: %04x %q", r.s.dbg.memAddr, r.s.dbg.note)
	}
	// The field follows the view, and the header row is drawn.
	r.s.askMemAddr()
	r.frame()
	r.frame()
	if r.s.dbg.addr.rect.Empty() {
		t.Error("the address field was not laid out")
	}
}

func TestMemoryPageAndHomeEndKeys(t *testing.T) {
	r := memRig(t)
	d := r.s.dbg
	page := d.memPageBytes()
	if page != d.memRows()*16 || d.memRows() != d.rows()-memHeaderRows {
		t.Fatalf("page %d rows %d/%d", page, d.memRows(), d.rows())
	}
	d.memAddr = 0x0800
	d.memNav(key.NamePageDown)
	if int(d.memAddr) != 0x0800+page {
		t.Errorf("Page Down: %04x", d.memAddr)
	}
	d.memNav(key.NamePageUp)
	d.memNav(key.NamePageUp)
	if int(d.memAddr) != 0x0800-page {
		t.Errorf("Page Up: %04x", d.memAddr)
	}
	d.memNav(key.NameHome)
	d.memNav(key.NamePageUp) // stays at the start
	if d.memAddr != 0 {
		t.Errorf("Home: %04x", d.memAddr)
	}
	d.memNav(key.NameEnd)
	if int(d.memAddr) != 0x10000-page {
		t.Errorf("End: %04x", d.memAddr)
	}
	d.memNav(key.NamePageDown) // stays inside the 64 KB
	if d.memAddr != 0xFFF0 {
		t.Errorf("Page Down at the end: %04x", d.memAddr)
	}
	if d.memNav(key.NameSpace) {
		t.Error("Space is not a navigation key")
	}
	// With the editing cursor the same keys move the cursor.
	d.memAddr = 0x0800
	r.s.memClick(0x0805, false)
	r.s.memKey(key.NamePageDown, false)
	if int(d.me.addr) != 0x0805+page {
		t.Errorf("cursor after Page Down %04x", d.me.addr)
	}
	r.s.memKey(key.NameHome, false)
	if d.me.addr&15 != 0 {
		t.Errorf("cursor after Home %04x", d.me.addr)
	}
	r.s.memKey(key.NameEnd, false)
	if d.me.addr&15 != 15 {
		t.Errorf("cursor after End %04x", d.me.addr)
	}
}

func TestLivePreviewAndAutoApplyToggles(t *testing.T) {
	h := errorHelpRig(t)
	s := h.s
	t.Cleanup(s.flushSettings)
	if s.userSettings().Debug.LivePreview || s.autoApplyOn() {
		t.Fatal("both are on by default")
	}
	for _, c := range []ide.Command{ide.CmdLivePreview, ide.CmdApplyOnSave} {
		if on, why := s.cmdState(c); !on {
			t.Fatalf("%s is off: %s", c, why)
		}
	}
	s.disp.Do(ide.CmdLivePreview)
	if !s.userSettings().Debug.LivePreview || !s.itemChecked(menuItem{cmd: ide.CmdLivePreview}) {
		t.Error("Live Preview did not turn on")
	}
	if _, ok := s.autoApplySeg(); ok {
		t.Error("the chip shows with auto-apply off")
	}
	s.disp.Do(ide.CmdApplyOnSave)
	if !s.userSettings().Run.HotReloadOnSave || !s.itemChecked(menuItem{cmd: ide.CmdApplyOnSave}) {
		t.Error("Apply on Save did not turn on")
	}
	if g, ok := s.autoApplySeg(); !ok || g.text == "" || g.tip == "" {
		t.Errorf("no chip with auto-apply on: %+v %v", g, ok)
	}
	s.disp.Do(ide.CmdApplyOnSave)
	s.disp.Do(ide.CmdLivePreview)
	if s.userSettings().Run.HotReloadOnSave || s.userSettings().Debug.LivePreview {
		t.Error("the toggles did not turn off")
	}
	if _, ok := s.autoApplySeg(); ok {
		t.Error("the chip stays with auto-apply off")
	}
}

func TestDebugMenuHasTheToggles(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	var items []menuItem
	for _, top := range r.s.menu.tops {
		if top.title == r.s.tr.T("menu_debug") {
			items = top.items()
		}
	}
	have := menuCmds(items)
	for _, c := range []ide.Command{ide.CmdLivePreview, ide.CmdApplyOnSave, ide.CmdUndoLastStep} {
		if !have[c] {
			t.Errorf("%s is not in the Debug menu", c)
		}
	}
}

func TestPreviousStop(t *testing.T) {
	e := func(id, k uint64, kind debugger.RewindKind) debugger.RewindEntry {
		return debugger.RewindEntry{ID: id, K: k, Kind: kind}
	}
	info := debugger.RewindInfo{
		Entries: []debugger.RewindEntry{e(1, 10, debugger.RewindStop), e(2, 20, debugger.RewindPeriodic), e(3, 30, debugger.RewindStop), e(4, 40, debugger.RewindStop)},
		Current: 4, CurrentK: 40, HasCurrent: true,
	}
	if id, ok := ide.PreviousStop(info); !ok || id != 3 {
		t.Errorf("from the newest stop: %d %v", id, ok)
	}
	info.CurrentK = 30
	if id, ok := ide.PreviousStop(info); !ok || id != 1 {
		t.Errorf("periodic entries must be skipped: %d %v", id, ok)
	}
	info.CurrentK = 10
	if _, ok := ide.PreviousStop(info); ok {
		t.Error("nothing is before the first stop")
	}
	info.HasCurrent = false // position not recorded: the newest entry stands for it
	if id, ok := ide.PreviousStop(info); !ok || id != 3 {
		t.Errorf("no current point: %d %v", id, ok)
	}
	if _, ok := ide.PreviousStop(debugger.RewindInfo{}); ok {
		t.Error("an empty timeline has no previous stop")
	}
}

// undoFake records the timeline's RewindTo calls.
type undoFake struct {
	*idetest.Session
	info *debugger.RewindInfo
	to   chan uint64
}

func (undoFake) RewindEnabled() bool                     { return true }
func (f undoFake) Rewind() debugger.RewindInfo           { return *f.info }
func (undoFake) StepBack(context.Context, bool) error    { return nil }
func (undoFake) StepBackOver(context.Context) error      { return nil }
func (undoFake) RunBack(context.Context, []uint16) error { return nil }
func (f undoFake) RewindTo(_ context.Context, id uint64) error {
	f.to <- id
	return nil
}

func TestUndoLastStepGoesToThePreviousStop(t *testing.T) {
	root := writeProject(t, map[string]string{"pagezero.toml": uiDriveToml, "src/main.asm": uiDriveMain, "src/drive.asm": uiDriveSrc})
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	uf := undoFake{Session: fake, to: make(chan uint64, 4), info: &debugger.RewindInfo{
		Entries: []debugger.RewindEntry{{ID: 7, K: 100, Kind: debugger.RewindStop}, {ID: 8, K: 900, Kind: debugger.RewindStop}},
		Current: 8, CurrentK: 900, HasCurrent: true,
	}}
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return uf, nil }
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	fake.StopAt(0x0803, debugger.ReasonBreakpoint, "src/main.asm", 3)
	r.waitFor("stop", func() bool { return r.s.dbgStatus.Stopped() })
	if it, ok := barItem(r.s, "undoStep"); !ok || !it.enabled {
		t.Fatalf("the Undo Step button: present %v", ok)
	}
	r.s.disp.Do(ide.CmdUndoLastStep)
	select {
	case id := <-uf.to:
		if id != 7 {
			t.Fatalf("went to point %d, want 7", id)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("RewindTo was not called")
	}
	// Nothing earlier: the status says so.
	uf.info.CurrentK = 100
	r.s.undoLastStep()
	if !strings.Contains(r.s.status, "Nothing to undo") {
		t.Errorf("status %q", r.s.status)
	}
}

func TestSnapshotSaveAsksForAPrefilledName(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.s.disp.Do(ide.CmdSnapshotSave)
	a := r.s.gfx.ask
	if a == nil || !a.hasText {
		t.Fatal("no name field")
	}
	if got := a.ed.Text(); !strings.HasPrefix(got, "Snapshot 1") {
		t.Errorf("prefill %q", got)
	}
	if r.fake.Count("SaveSnapshot") != 0 {
		t.Fatal("saved before Enter")
	}
	a.submit("before the boss")
	r.waitFor("saved", func() bool { return len(r.snapshots()) == 1 })
	if l := r.snapshots(); len(l) != 1 || l[0].Name != "before the boss" {
		t.Fatalf("list %+v", l)
	}
	// The next default counts on.
	if got := r.s.snapshotDefaultName(); !strings.HasPrefix(got, "Snapshot 2") {
		t.Errorf("second default %q", got)
	}
}

func TestSnapshotRowsEllipsizeAndShowTheFullTextInATooltip(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	st := r.s.snapStore()
	long := strings.Repeat("raster bar flickers after the second wave ", 3)
	r.s.saveSnapshot("n")
	r.waitFor("saved", func() bool { return len(r.snapshots()) == 1 })
	if err := st.SetNote(r.snapshots()[0].ID, long); err != nil {
		t.Fatal(err)
	}
	r.s.snapDirty = true
	r.s.selectTab(tabSnapshots)
	var tips []string
	tipSpy = func(name, _ string) { tips = append(tips, name) }
	defer func() { tipSpy = nil }()
	var texts []string
	textSpy = func(s string) { texts = append(texts, s) }
	defer func() { textSpy = nil }()
	r.size = image.Pt(1400, 700)
	r.frame()
	// Hover the note cell: find its zone (the second zone after the save button's).
	d := r.s.dbg
	var note image.Rectangle
	for _, z := range d.zones {
		if z.r.Min.Y >= d.rowH && z.r.Dx() > 40*d.cw {
			note = z.r
		}
	}
	if note.Empty() {
		t.Fatal("no note cell")
	}
	d.mouse = note.Min.Add(image.Pt(2, 2))
	r.frame()
	d.tipSince = d.tipSince.Add(-tipDelay * 2)
	r.frame()
	found := false
	for _, tip := range tips {
		if strings.HasPrefix(tip, "raster bar flickers") {
			found = true
		}
	}
	if !found {
		t.Errorf("no tooltip with the note: %q", tips)
	}
}
