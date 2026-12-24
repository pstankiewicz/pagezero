package ide

import (
	"fmt"
	"slices"
	"testing"

	"pagezero/internal/editor/buffer"
)

// Bookmarks and breakpoints dropped by an edit come back from ShiftDropped
// with everything set on them, and PutBack (an undo) restores them as they
// were, under the file's current name.
func TestShiftDroppedAndPutBackKeepEverything(t *testing.T) {
	var bm Bookmarks
	var bp Breakpoints
	bm.Set("a.asm", 2, "loop")
	bp.Toggle("a.asm", 2)
	bp.Update("a.asm", 2, func(b *Breakpoint) {
		b.Condition, b.Ignore, b.Log, b.Disabled = "a == $10", 3, "x={x}", true
	})
	want, _ := bp.Get("a.asm", 2)
	var gotBm []Bookmark
	var gotBp []Breakpoint
	b := wholeLineBuf(func(e buffer.Edit) {
		gotBm = append(gotBm, bm.ShiftDropped("a.asm", e)...)
		gotBp = append(gotBp, bp.ShiftDropped("a.asm", e)...)
	})
	b.Edit(b.LineStart(1), b.LineStart(2), nil, buffer.Other)
	if bm.Len() != 0 || bp.Len() != 0 || len(gotBm) != 1 || len(gotBp) != 1 {
		t.Fatalf("dropped %v %v, left %d %d", gotBm, gotBp, bm.Len(), bp.Len())
	}
	if n := bm.Add(gotBm); n != 1 {
		t.Fatal("bookmark not put back")
	}
	if n := bp.PutBack("b.asm", gotBp); n != 1 {
		t.Fatal("breakpoint not put back")
	}
	if g, ok := bm.Get("a.asm", 2); !ok || g.Name != "loop" {
		t.Fatalf("bookmark %+v", g)
	}
	g, ok := bp.Get("b.asm", 2)
	want.File = "b.asm"
	if !ok || g != want {
		t.Fatalf("breakpoint %+v, want %+v", g, want)
	}
	// A second put back finds the line taken, and an id in use gets a new one.
	if n := bp.PutBack("b.asm", gotBp); n != 0 {
		t.Fatal("put back twice")
	}
	gotBp[0].Line = 4
	bp.PutBack("b.asm", gotBp)
	if g, _ := bp.Get("b.asm", 4); g.ID == want.ID || g.ID == 0 {
		t.Fatalf("id %d reused", g.ID)
	}
}

// Moved lines take their marks along; the lines they went past move the
// other way.
func TestShiftedLineFollowsAMove(t *testing.T) {
	var bm Bookmarks
	var bp Breakpoints
	for _, l := range []int{1, 2, 3, 4, 5} {
		bm.Set("a.asm", l, fmt.Sprint("l", l))
	}
	bp.Toggle("a.asm", 2)
	bp.Update("a.asm", 2, func(b *Breakpoint) { b.Condition = "x == 1" })
	b := wholeLineBuf(func(e buffer.Edit) { bm.Shift("a.asm", e); bp.Shift("a.asm", e) })
	if err := b.MoveLines(1, 2, 3); err != nil { // l2, l3 below l4, l5
		t.Fatal(err)
	}
	if got := string(b.Bytes()); got != "l1\nl4\nl5\nl2\nl3\n" {
		t.Fatalf("text %q", got)
	}
	for l, name := range []string{"", "l1", "l4", "l5", "l2", "l3"} {
		if g, ok := bm.Get("a.asm", l); l > 0 && (!ok || g.Name != name) {
			t.Fatalf("line %d: %+v, want %s", l, g, name)
		}
	}
	if g, ok := bp.Get("a.asm", 4); !ok || g.Condition != "x == 1" || bp.Len() != 1 {
		t.Fatalf("breakpoints %v", bp.List())
	}
	b.Undo()
	if g, _ := bm.Get("a.asm", 2); g.Name != "l2" {
		t.Fatalf("after undo line 2 is %+v", g)
	}
	if got := bpLines(&bp); !slices.Equal(got, []int{2}) {
		t.Fatalf("breakpoints after undo %v", got)
	}
}

// A breakpoint moved with its line in a live debug session keeps its id, so
// the session is not touched until the program is rebuilt; the hot reload
// then removes the old point and sets it on the new line, with its
// condition.
func TestMovedBreakpointFollowsInALiveSession(t *testing.T) {
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	r.ctl.Breakpoints.Update("main.asm", 3, func(b *Breakpoint) { b.Condition = "a == $01" })
	r.ctl.BreakpointsChanged()
	r.wait("sync", func(st Status) bool { return !st.Busy })
	before, _ := r.ctl.Breakpoints.Get("main.asm", 3)
	b := buffer.New([]byte(fmt.Sprintf(asmSrc, 1)))
	b.SetOnEdit(func(e buffer.Edit) { r.ctl.Breakpoints.Shift("main.asm", e) })
	if err := b.MoveLines(2, 2, 1); err != nil { // sta $d020 above lda #1
		t.Fatal(err)
	}
	after, ok := r.ctl.Breakpoints.Get("main.asm", 2)
	if !ok || after.ID != before.ID || after.Condition != "a == $01" {
		t.Fatalf("breakpoint %+v, was %+v", after, before)
	}
	removes, adds := fake.Count("RemovePoint"), fake.Count("AddBreakpoint")
	r.ctl.BreakpointsChanged()
	r.wait("sync", func(st Status) bool { return !st.Busy })
	if fake.Count("RemovePoint") != removes || fake.Count("AddBreakpoint") != adds {
		t.Fatalf("the move alone touched the session: %q", fake.Calls())
	}
	writeSrc(t, r, string(b.Bytes()))
	seq := r.ctl.Status().Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	r.wait("reload", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if fake.Count("RemovePoint") != removes+1 || fake.Count(`AddBreakpoint main.asm:2 basic=false cond="a == $01"`) != 1 {
		t.Fatalf("the point did not follow the line: %q", fake.Calls())
	}
}
