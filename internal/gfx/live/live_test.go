package live

import (
	"testing"

	"pagezero/internal/gfx"
)

func TestWritesMapPartsToAddresses(t *testing.T) {
	m := NewMap(0x2000, true)
	got := m.Writes([]gfx.Patch{
		{Part: gfx.PartData, Addr: 3, Bytes: []byte{1, 2}},
		{Part: gfx.PartScreen, Addr: 0x10, Bytes: []byte{9}},
		{Part: gfx.PartColour, Addr: 1, Bytes: []byte{5}},
		{Part: gfx.PartMeta, Addr: 0, Bytes: []byte{7}},
	})
	want := []Write{{0x2003, []byte{1, 2}}, {0x0410, []byte{9}}, {0xD801, []byte{5}}}
	if len(got) != len(want) {
		t.Fatalf("%d writes, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Addr != want[i].Addr || string(got[i].Data) != string(want[i].Data) {
			t.Errorf("write %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestTextScreenMainPartIsScreenRAM(t *testing.T) {
	m := NewMap(0x0800, false)
	if m.Data != Unset || m.Screen != 0x0800 {
		t.Fatalf("map %+v", m)
	}
	if w := m.Writes([]gfx.Patch{{Part: gfx.PartData, Bytes: []byte{1}}}); len(w) != 0 {
		t.Fatalf("a part without an address was written: %v", w)
	}
}

func TestWritesDropWhatRunsPastMemory(t *testing.T) {
	m := NewMap(0xFFFF, true)
	if w := m.Writes([]gfx.Patch{{Part: gfx.PartData, Bytes: []byte{1, 2}}}); len(w) != 0 {
		t.Fatalf("write past $FFFF kept: %v", w)
	}
	if w := m.Writes([]gfx.Patch{{Part: gfx.PartData, Bytes: []byte{1}}}); len(w) != 1 || w[0].Addr != 0xFFFF {
		t.Fatalf("last byte dropped: %v", w)
	}
}
