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

func TestSnapshotLineAt(t *testing.T) {
	src := "* = $c000\nstart:\n lda #1\n sta $d020\n !byte 1,2,3\n"
	p := newProject(t, "auto", []string{"main.asm"}, map[string]string{"main.asm": src})
	snap, _ := run(&Job{Project: p, Doc: "main.asm"}, 1, "")
	if snap == nil {
		t.Fatal("no snapshot")
	}
	for addr, line := range map[int]int{0xC000: 3, 0xC001: 3, 0xC002: 4, 0xC004: 4, 0xC005: 5, 0xC007: 5} {
		if f, l, ok := snap.LineAt(addr); !ok || f != "main.asm" || l != line {
			t.Errorf("LineAt(%#x) = %q %d %v, want main.asm %d", addr, f, l, ok, line)
		}
	}
	for _, addr := range []int{0xC008, 0x0800, -1, 0x10000} {
		if _, _, ok := snap.LineAt(addr); ok {
			t.Errorf("LineAt(%#x) found a line", addr)
		}
	}
	var none *Snapshot
	if _, _, ok := none.LineAt(0xC000); ok {
		t.Error("a nil snapshot has lines")
	}
}
