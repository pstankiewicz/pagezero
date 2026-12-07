package gutter

import "testing"

func TestSnapshotSymbols(t *testing.T) {
	src := "border = $d020\n* = $c000\nstart:\n lda #1\n sta border\n.loc: rts\n"
	p := newProject(t, "auto", []string{"main.asm"}, map[string]string{"main.asm": src})
	snap, _ := run(&Job{Project: p, Doc: "main.asm"}, 1, "")
	if snap == nil {
		t.Fatal("no snapshot")
	}
	if s, ok := snap.Symbol("border"); !ok || s.Value != 0xD020 || s.Label {
		t.Errorf("border: %+v %v", s, ok)
	}
	if s, ok := snap.Symbol("start"); !ok || s.Value != 0xC000 || !s.Label {
		t.Errorf("start: %+v %v", s, ok)
	}
	if _, ok := snap.Symbol("nothing"); ok {
		t.Error("an unknown name was found")
	}
	var none *Snapshot
	if _, ok := none.Symbol("start"); ok {
		t.Error("a nil snapshot has symbols")
	}
}
