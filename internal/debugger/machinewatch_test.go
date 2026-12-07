package debugger

import "testing"

func TestUnloaded(t *testing.T) {
	got := unloaded([][2]uint16{{0x0801, 0x0900}, {0xC000, 0xC0FF}})
	want := []mcpRange{{0x0000, 0x0072}, {0x008C, 0x01FF}, {0x0200, 0x0800}, {0x0901, 0x9FFF}, {0xC100, 0xCFFF}}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%v, want %v", got, want)
		}
	}
	if g := unloaded(nil); len(g) != len(watchedRAM) {
		t.Fatalf("%v", g)
	}
	// everything loaded: nothing to watch there
	for _, r := range unloaded([][2]uint16{{0, 0xFFFF}}) {
		t.Fatalf("%v is still watched", r)
	}
}
