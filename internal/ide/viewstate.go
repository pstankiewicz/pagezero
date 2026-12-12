package ide

import (
	"pagezero/internal/c64/memgfx"
	"pagezero/internal/heat"
)

// DebugViewState is what the Heat map and Graphics tabs remember between
// sessions of the workspace: the heat view and the picture settings.
type DebugViewState struct {
	HeatMode   int  `json:"heat_mode,omitempty"`
	HeatFade   bool `json:"heat_fade,omitempty"`
	GfxMode    int  `json:"gfx_mode,omitempty"`
	Cols       int  `json:"cols,omitempty"`
	Rows       int  `json:"rows,omitempty"`
	FG         int  `json:"fg,omitempty"`
	BG         int  `json:"bg,omitempty"`
	MC1        int  `json:"mc1,omitempty"`
	MC2        int  `json:"mc2,omitempty"`
	Addr       int  `json:"addr,omitempty"`
	ScreenAt   bool `json:"screen_at,omitempty"`
	ScreenAddr int  `json:"screen_addr,omitempty"`
	// Panels is the panel each group of the dock showed last, by the
	// panel's stable name, in the order of the groups ("" for none).
	Panels []string `json:"panels,omitempty"`
}

// The limits of the saved panel names.
const (
	maxViewPanels    = 16
	maxViewPanelName = 32
)

// cleanDebugView clamps a saved view to valid values (a damaged file never
// gives an out-of-range mode, colour or address). nil stays nil.
func cleanDebugView(v *DebugViewState) *DebugViewState {
	if v == nil {
		return nil
	}
	c := *v
	c.HeatMode = min(max(c.HeatMode, 0), int(heat.NumModes)-1)
	c.GfxMode = min(max(c.GfxMode, 0), int(memgfx.NumModes)-1)
	c.Cols = min(max(c.Cols, 0), 32)
	c.Rows = min(max(c.Rows, 0), 32)
	for _, p := range []*int{&c.FG, &c.BG, &c.MC1, &c.MC2} {
		*p = min(max(*p, 0), 15)
	}
	c.Addr = min(max(c.Addr, 0), 0xFFFF)
	c.ScreenAddr = min(max(c.ScreenAddr, 0), 0xFFFF)
	// A damaged file never gives many or long names.
	if len(c.Panels) > maxViewPanels {
		c.Panels = c.Panels[:maxViewPanels]
	}
	c.Panels = append([]string(nil), c.Panels...)
	for i, n := range c.Panels {
		if len(n) > maxViewPanelName {
			c.Panels[i] = ""
		}
	}
	return &c
}
