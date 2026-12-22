// Package theme holds the design tokens of the window: the spacing scale,
// the corner radii, and the colour themes the user picks from (Settings,
// the command palette). A theme covers the chrome of the window, the
// editor's syntax colours and the panels (debugger, SID scope, memory
// views).
//
// The active theme is one pointer: switching swaps it, and a frame reads
// its colours through Active without allocating. The UI goroutine switches
// it; other goroutines may read it.
package theme

import (
	"image/color"
	"sync/atomic"

	"gioui.org/unit"

	"pagezero/internal/editor/view"
)

// The spacing scale, in dp. Layouts use these steps instead of their own
// numbers, so the window keeps one rhythm.
const (
	Space1 unit.Dp = 4
	Space2 unit.Dp = 8
	Space3 unit.Dp = 12
	Space4 unit.Dp = 16
)

// Corner radii, in dp: small marks (check boxes, badges), buttons and
// fields, cards (dialogs, menus, tooltips, panels that float).
const (
	RadiusSmall  unit.Dp = 3
	RadiusButton unit.Dp = 6
	RadiusCard   unit.Dp = 8
)

// FocusRing is the width of the ring of the control that has the keyboard,
// in dp.
const FocusRing unit.Dp = 2

// Hues are the categorical colours of a theme, for charts, maps and graphs
// (the memory map, the SID scope, the profiler) and for marks that need a
// colour of their own. Every hue reads on the theme's Base surface.
type Hues struct {
	Red, Orange, Yellow, Green, Cyan, Blue, Purple, Grey color.NRGBA
}

// Theme is one complete set of colours.
type Theme struct {
	// ID is the name in the settings file ([ui] theme); NameKey the i18n
	// key of its display name.
	ID, NameKey string
	// Dark is set for a theme with light text on dark surfaces.
	Dark bool

	// Surfaces, from the bottom up. Base is the editor and the panels,
	// Chrome the bars around them (menu bar, status bar, explorer), Raised
	// toolbars, idle tabs and buttons, Overlay what floats (menus, dialogs,
	// tooltips). Hover and Pressed are the fill of a control under the
	// pointer and held down. Border separates surfaces; Scrim dims the
	// window behind a dialog.
	Base, Chrome, Raised, Overlay color.NRGBA
	Hover, Pressed, Border, Scrim color.NRGBA

	// Text levels: body text, secondary text (hints, values, captions) and
	// text of something that cannot be used now.
	Text, TextSecondary, TextDisabled color.NRGBA

	// Accent marks what matters (headings, links, active marks) as text or
	// icon; AccentFill is the fill of primary buttons and toggles that are
	// on, OnAccent the text on it. Focus is the ring of the control that
	// has the keyboard; Selection the fill of a selected row.
	Accent, AccentFill, OnAccent, Focus, Selection color.NRGBA

	// PCRow is the fill of the row the program counter is on (the
	// disassembly); it differs from Selection, which marks the keyboard row.
	PCRow color.NRGBA

	// StatusDebug is the fill of the status bar while a debug session is
	// active: Chrome tinted a little towards the theme's orange, with Text,
	// TextSecondary and the semantic colours still readable on it (see
	// build).
	StatusDebug color.NRGBA

	// Semantic colours, for text and icons.
	Error, Warning, OK, Info color.NRGBA
	// Changed marks values that changed since the last stop (debugger);
	// Symbol the names of the program (labels, symbols).
	Changed, Symbol color.NRGBA

	Hue Hues

	// Editor is the editor's style: background, gutter, marks and syntax.
	Editor view.Style
}

var active atomic.Pointer[Theme]

func init() { active.Store(Default()) }

// Active returns the theme in use. It never returns nil.
func Active() *Theme { return active.Load() }

// Use makes t the theme in use (nil: the default) and reports whether it
// changed.
func Use(t *Theme) bool {
	if t == nil {
		t = Default()
	}
	return active.Swap(t) != t
}

// SystemID is the value of the theme setting that follows the light or dark
// look of the system; it is no theme of its own. An empty setting means the
// same.
const SystemID = "system"

// Default returns the default theme, PageZero Dark.
func Default() *Theme { return all[0] }

// All returns the themes in the order the settings list them. The slice is
// shared: do not change it.
func All() []*Theme { return all }

// ByID returns the theme with the ID, or nil.
func ByID(id string) *Theme {
	for _, t := range all {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// Resolve returns the theme named by a setting: the default for an empty or
// unknown ID.
func Resolve(id string) *Theme {
	if t := ByID(id); t != nil {
		return t
	}
	return Default()
}
