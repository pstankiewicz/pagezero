package ui

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"pagezero/internal/disk"
)

// renameRig opens a graphics, a disk and a hex tab of files in a sub folder.
func renameRig(t *testing.T) (*harness, string) {
	t.Helper()
	root := writeProject(t, map[string]string{"a.asm": "nop\n", "sub/data.bin": "XYZ"})
	sub := filepath.Join(root, "sub")
	tilesFile(t, sub)
	makeImage(t, filepath.Join(sub, "game.d64"), disk.D64, map[string][]byte{"alpha": {1}}, []string{"alpha"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.openGfxFile(filepath.Join(sub, "level.ctm"))
	if h.s.curGfx() == nil {
		t.Fatalf("no graphics tab: %q", h.s.status)
	}
	if !h.s.openPath(filepath.Join(sub, "game.d64")) {
		t.Fatalf("no disk tab: %q", h.s.status)
	}
	if !h.s.openBin(filepath.Join(sub, "data.bin"), false) {
		t.Fatalf("no hex tab: %q", h.s.status)
	}
	h.frame()
	return h, root
}

// tabPaths lists the file of each tab that has one, by kind.
func tabPaths(s *state) map[string]string {
	out := map[string]string{}
	for _, g := range s.groups() {
		for _, tb := range g.tabs {
			switch {
			case tb.gt != nil:
				out["gfx"] = tb.path()
			case tb.dt != nil:
				out["disk"] = tb.path()
			case tb.bt != nil:
				out["hex"] = tb.path()
			}
		}
	}
	return out
}

func TestRenameFollowedByEveryTabKind(t *testing.T) {
	h, root := renameRig(t)
	s := h.s
	sub, moved := filepath.Join(root, "sub"), filepath.Join(root, "moved")
	// A file is renamed.
	to := filepath.Join(sub, "level2.ctm")
	if err := os.Rename(filepath.Join(sub, "level.ctm"), to); err != nil {
		t.Fatal(err)
	}
	s.renamePath(filepath.Join(sub, "level.ctm"), to)
	for _, g := range s.groups() {
		for _, tb := range g.tabs {
			if tb.gt != nil && (tb.path() != to || s.tabTitle(tb) != "level2.ctm") {
				t.Fatalf("graphics tab: %q title %q", tb.path(), s.tabTitle(tb))
			}
		}
	}
	// The parent folder is renamed: all three follow.
	if err := os.Rename(sub, moved); err != nil {
		t.Fatal(err)
	}
	s.renamePath(sub, moved)
	got := tabPaths(s)
	want := map[string]string{
		"gfx":  filepath.Join(moved, "level2.ctm"),
		"disk": filepath.Join(moved, "game.d64"),
		"hex":  filepath.Join(moved, "data.bin"),
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s tab path %q, want %q", k, got[k], w)
		}
	}
	// Saving the image writes the new place, not the old one.
	d := s.disk.models[0].views[0]
	d.sel = 0
	s.diskMove(d, 1)
	s.saveAll()
	if _, err := os.Stat(filepath.Join(sub, "game.d64")); err == nil {
		t.Error("the image was written to the old place")
	}
	// The session keeps the new paths.
	seen := map[string]bool{}
	for _, r := range s.snapshot().Rows {
		for _, g := range r.Groups {
			for _, ts := range g.Tabs {
				seen[ts.Path] = true
			}
		}
	}
	for k, w := range want {
		if !seen[w] {
			t.Errorf("session lacks the %s tab at %q: %v", k, w, seen)
		}
	}
}

func TestDeleteClosesEveryTabKind(t *testing.T) {
	h, root := renameRig(t)
	s := h.s
	sub := filepath.Join(root, "sub")
	// One file at a time, then the folder with the rest.
	s.finishDelete(&node{path: filepath.Join(sub, "data.bin"), name: "data.bin"}, nil, false)
	if _, ok := tabPaths(s)["hex"]; ok {
		t.Error("the hex tab stayed")
	}
	s.finishDelete(&node{path: filepath.Join(sub, "level.ctm"), name: "level.ctm"}, nil, false)
	if _, ok := tabPaths(s)["gfx"]; ok {
		t.Error("the graphics tab stayed")
	}
	s.finishDelete(&node{path: sub, name: "sub"}, nil, false)
	if _, ok := tabPaths(s)["disk"]; ok || len(s.disk.models) != 0 {
		t.Errorf("the disk tab stayed: %d images", len(s.disk.models))
	}
}

// A horizontal swipe goes on to the view behind an area that does not scroll
// sideways (as the editor or a canvas under a passing area); areaX takes all
// of it.
func TestAreaTakesHorizontalScrollOnlyWhenAsked(t *testing.T) {
	for _, horiz := range []bool{false, true} {
		var r input.Router
		var ops op.Ops
		var outer, inner hit
		gotOuter, gotInner := 0, 0
		frame := func() {
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(100, 100)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Source: r.Source()}
			for {
				ev, ok := gtx.Event(pointer.Filter{Target: &outer, Kinds: pointer.Scroll,
					ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
				if !ok {
					break
				}
				if _, ok := ev.(pointer.Event); ok {
					gotOuter++
				}
			}
			cl := clip.Rect{Max: image.Pt(100, 100)}.Push(gtx.Ops)
			event.Op(gtx.Ops, &outer)
			cl.Pop()
			pass := pointer.PassOp{}.Push(gtx.Ops) // the view behind gets what is left
			var evs []pointer.Event
			if horiz {
				evs = areaX(gtx, &inner, image.Rect(0, 0, 100, 100), pointer.Scroll, pointer.CursorDefault)
			} else {
				evs = area(gtx, &inner, image.Rect(0, 0, 100, 100), pointer.Scroll, pointer.CursorDefault)
			}
			pass.Pop()
			gotInner += len(evs)
			r.Frame(&ops)
		}
		frame()
		r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(50, 50)})
		frame()
		r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(50, 50), Scroll: f32.Pt(40, 0)})
		frame()
		frame()
		if horiz && (gotInner != 1 || gotOuter != 0) {
			t.Errorf("areaX: inner %d outer %d", gotInner, gotOuter)
		}
		if !horiz && (gotInner != 1 || gotOuter != 1) {
			t.Errorf("area: inner %d outer %d", gotInner, gotOuter)
		}
	}
}
