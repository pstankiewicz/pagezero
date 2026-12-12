package ide

import (
	"reflect"
	"strings"
	"testing"

	"pagezero/internal/heat"
)

func TestCleanDebugView(t *testing.T) {
	if cleanDebugView(nil) != nil {
		t.Error("nil became a view")
	}
	got := cleanDebugView(&DebugViewState{HeatMode: 99, GfxMode: -4, Cols: 500, Rows: -1, FG: 40, BG: -2, MC1: 16, MC2: 15, Addr: 0x12345, ScreenAddr: -7})
	want := DebugViewState{HeatMode: int(heat.NumModes) - 1, GfxMode: 0, Cols: 32, Rows: 0, FG: 15, BG: 0, MC1: 15, MC2: 15, Addr: 0xFFFF, ScreenAddr: 0}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("got %+v, want %+v", *got, want)
	}
	ok := DebugViewState{HeatMode: 2, HeatFade: true, GfxMode: 3, Cols: 8, Rows: 4, FG: 1, MC1: 11, MC2: 12, Addr: 0x2000, ScreenAt: true, ScreenAddr: 0x0400}
	if g := cleanDebugView(&ok); !reflect.DeepEqual(*g, ok) {
		t.Errorf("a valid view changed: %+v", *g)
	}
}

// The saved panel names of the dock's groups are capped in number and
// length, and the input is not changed.
func TestCleanDebugViewPanels(t *testing.T) {
	long := strings.Repeat("x", 100)
	in := &DebugViewState{Panels: append([]string{"stack", long}, make([]string, 40)...)}
	got := cleanDebugView(in)
	if len(got.Panels) != maxViewPanels || got.Panels[0] != "stack" || got.Panels[1] != "" {
		t.Errorf("panels %q", got.Panels)
	}
	if in.Panels[1] != long {
		t.Error("the input was changed")
	}
}
