package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/coverage"
	"pagezero/internal/debuginfo"
	"pagezero/internal/editor/view"
	"pagezero/internal/ide"
	"pagezero/internal/profiler"
)

func TestCoverageCommandsNeedASession(t *testing.T) {
	r := newDebugRig(t)
	for _, c := range []ide.Command{ide.CmdCoverageStart, ide.CmdCoverageStop, ide.CmdCoverageClear} {
		if r.s.cmdEnabled(c) {
			t.Errorf("%s is enabled without a session", c)
		}
		if r.s.cmdTitle(c) == "" || strings.HasPrefix(r.s.cmdTitle(c), "cmd_") {
			t.Errorf("%s has no title", c)
		}
		if len(ide.DefaultKeymap().Keys(c)) != 0 {
			t.Errorf("%s has a default key", c)
		}
	}
	if !r.s.cmdEnabled(ide.CmdViewCoverage) || !r.s.itemChecked(menuItem{cmd: ide.CmdViewCoverage}) {
		t.Error("View > Show Code Coverage is off or disabled")
	}
	r.s.disp.Do(ide.CmdCoverageStart)
	if r.s.status != r.s.tutKeys(r.s.tr.T("status_profile_no_session")) {
		t.Fatalf("%q", r.s.status)
	}
	if r.s.ed.Coverage == nil {
		t.Fatal("the editor has no coverage hook")
	}
}

// coverageInfo is a build with two code lines in a.bas (a name that the rig's
// document has) and a data line.
func coverageInfo() *debuginfo.Info {
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj"})
	b.AddLine(debuginfo.Line{File: "a.bas", Line: 1, Start: 0xC000, End: 0xC003})
	b.AddLine(debuginfo.Line{File: "a.bas", Line: 2, Start: 0xC003, End: 0xC006})
	b.AddLine(debuginfo.Line{File: "a.bas", Line: 4, Start: 0xC010, End: 0xC012, Data: true})
	return b.Info()
}

func TestCoverageGutterSummaryAndLCOV(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	if r.s.relPath(r.s.cur) != "a.bas" {
		t.Skipf("the rig's document is %q", r.s.relPath(r.s.cur))
	}
	// A fake trace: only the instruction of line 1 ran.
	ds := ide.DebugStatus{Active: true, Coverage: ide.CoverageState{
		Instrs: []profiler.InstrStat{{Addr: 0xC000, Count: 3}}, Gen: 1}}
	r.s.coverageSync(ds, coverageInfo())
	k := &r.s.keep
	if k.cov == nil || k.cov.Percent() != 50 {
		t.Fatalf("report %+v", k.cov)
	}
	want := []view.CoverMark{view.CoverHit, view.CoverMiss, view.CoverNone, view.CoverNone}
	for line, w := range want {
		if got := r.s.coverAt(r.s.cur, line); got != w {
			t.Errorf("line %d: %v, want %v", line+1, got, w)
		}
	}
	// The file for CI is written, with the lines.
	data, err := os.ReadFile(filepath.Join(r.s.ws.Project.Root, "build", "coverage.info"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "SF:a.bas\nDA:1,3\nDA:2,0\nLF:2\nLH:1\nend_of_record") {
		t.Fatalf("lcov:\n%s", data)
	}
	if !strings.Contains(r.s.status, "50.0%") || !strings.Contains(r.s.status, "build/coverage.info") {
		t.Fatalf("status %q", r.s.status)
	}
	// View > Show Code Coverage hides the markers; a moved build too.
	r.s.disp.Do(ide.CmdViewCoverage)
	if r.s.coverAt(r.s.cur, 0) != view.CoverNone || r.s.itemChecked(menuItem{cmd: ide.CmdViewCoverage}) {
		t.Error("markers shown while hidden")
	}
	r.s.disp.Do(ide.CmdViewCoverage)
	k.covStale = true
	if r.s.coverAt(r.s.cur, 0) != view.CoverNone {
		t.Error("markers shown for an older build")
	}
	k.covStale = false

	// The tab lists the files; a click opens the first line that never ran.
	r.s.dbg.tab = tabCoverage
	r.frame()
	if len(r.s.dbg.zones) < 3 {
		t.Fatalf("%d zones", len(r.s.dbg.zones))
	}
	// Cleared in the session: the markers go.
	r.s.coverageSync(ide.DebugStatus{Active: true, Coverage: ide.CoverageState{Gen: 2}}, coverageInfo())
	if k.cov != nil || r.s.coverAt(r.s.cur, 0) != view.CoverNone {
		t.Error("result not dropped")
	}
}

func TestCoverageRunThroughTheSession(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.fake.Prof = &profiler.Profile{Instrs: []profiler.InstrStat{
		{Addr: 0x0801, Cycles: 9, Count: 3}, {Addr: 0x0803, Count: 0},
	}}
	if !r.s.cmdEnabled(ide.CmdCoverageStart) || r.s.cmdEnabled(ide.CmdCoverageStop) {
		t.Fatal("start must be enabled and stop not yet")
	}
	r.s.disp.Do(ide.CmdCoverageStart)
	r.waitFor("running", func() bool {
		return r.s.dbgStatus.Coverage.Mode == ide.CoverageRunning && !r.s.dbgStatus.Coverage.Busy
	})
	if !r.s.cmdEnabled(ide.CmdCoverageStop) || !r.s.cmdEnabled(ide.CmdCoverageClear) {
		t.Fatal("stop and clear must be enabled while running")
	}
	r.s.disp.Do(ide.CmdCoverageStop)
	r.waitFor("a result", func() bool { return r.s.dbgStatus.Coverage.Instrs != nil })
	c := r.s.dbgStatus.Coverage
	if c.Mode != ide.CoverageOff || len(c.Instrs) != 1 || c.Instrs[0].Addr != 0x0801 {
		t.Fatalf("%+v", c)
	}
	if r.fake.Count("CoverageCollect") != 1 {
		t.Fatalf("calls %v", r.fake.Calls())
	}
	r.frame()
	r.s.disp.Do(ide.CmdCoverageClear)
	r.waitFor("cleared", func() bool { return r.s.dbgStatus.Coverage.Instrs == nil })
	r.frame()
	if r.s.keep.cov != nil {
		t.Fatal("result kept")
	}
}

// With a result on screen the Coverage tab still warns that Start discards
// it: in the header note and as the Start button's tooltip.
func TestCoverageWarnsWithResult(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	r.s.keep.cov = coverage.Compute(coverageInfo(), []coverage.Ran{{Addr: 0x0801, Count: 1}}, coverage.Options{})
	r.s.dbg.tab = tabCoverage
	r.frame()
	r.frame()
	d := r.s.dbg
	if len(d.btnRects) == 0 {
		t.Fatal("no buttons drawn")
	}
	start := d.btnRects[0]
	d.mouse = start.Min.Add(image.Pt(3, 3))
	r.frame()
	if d.tipRect != start {
		t.Errorf("no tooltip on Start: tip %v, button %v", d.tipRect, start)
	}
}

func coverageDS() ide.DebugStatus {
	return ide.DebugStatus{Active: true, Coverage: ide.CoverageState{
		Instrs: []profiler.InstrStat{{Addr: 0xC000, Count: 3}}, Gen: 1}}
}

// R65C-B1: a coverage file that is a link out of the project is refused.
func TestCoverageFileThroughLinkOutIsRefused(t *testing.T) {
	for _, dirLink := range []bool{false, true} {
		r := newDebugRig(t)
		r.startDebugging()
		r.stopAt(1)
		root := r.s.ws.Project.Root
		outside := t.TempDir()
		victim := filepath.Join(outside, "victim.txt")
		must(t, os.WriteFile(victim, []byte("precious"), 0o644))
		if dirLink {
			_ = os.RemoveAll(filepath.Join(root, "build"))
			if err := os.Symlink(outside, filepath.Join(root, "build")); err != nil {
				t.Skip(err)
			}
			victim = filepath.Join(outside, "coverage.info")
			must(t, os.WriteFile(victim, []byte("precious"), 0o644))
		} else {
			must(t, os.MkdirAll(filepath.Join(root, "build"), 0o755))
			if err := os.Symlink(victim, filepath.Join(root, "build", "coverage.info")); err != nil {
				t.Skip(err)
			}
		}
		r.s.coverageSync(coverageDS(), coverageInfo())
		if got := mustRead(t, victim); string(got) != "precious" {
			t.Fatalf("dirLink=%v: file outside the project changed: %q", dirLink, got)
		}
		if r.s.status == "" || strings.Contains(r.s.status, "50.0%") {
			t.Errorf("dirLink=%v: status %q", dirLink, r.s.status)
		}
	}
}

// R65C-P3: a write error shows a translated reason, not Go text.
func TestCoverageWriteErrorIsTranslated(t *testing.T) {
	r := newDebugRig(t)
	r.startDebugging()
	r.stopAt(1)
	root := r.s.ws.Project.Root
	_ = os.RemoveAll(filepath.Join(root, "build"))
	must(t, os.WriteFile(filepath.Join(root, "build"), []byte("x"), 0o644))
	r.s.coverageSync(coverageDS(), coverageInfo())
	if strings.Contains(r.s.status, "open ") || strings.Contains(r.s.status, "mkdir") || strings.Contains(r.s.status, root) {
		t.Fatalf("raw error in status: %q", r.s.status)
	}
	if !strings.Contains(r.s.status, "50.0%") {
		t.Fatalf("status %q", r.s.status)
	}
}

// R65C-B1: a graphics output path under a folder that links out of the
// project is refused.
func TestResolveOutPathRefusesFolderLinkOut(t *testing.T) {
	r := newDebugRig(t)
	root := r.s.ws.Project.Root
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "build")); err != nil {
		t.Skip(err)
	}
	if _, err := r.s.resolveOutPath("build/x-view.prg"); err == nil {
		t.Fatal("path through a link out of the project accepted")
	}
}
