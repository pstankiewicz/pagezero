package theme

import (
	"image/color"
	"strconv"
)

// Pair is a foreground drawn on a background somewhere in the window, with
// the contrast it needs: AABody for text, AAUI for icons, rings and the
// marks of a control.
type Pair struct {
	Name   string
	FG, BG color.NRGBA
	Min    float64
}

// UsedPairs lists the token pairs the window draws text and icons with,
// beyond the plain "text on a surface" ones (TestContrast checks those):
// controls under the pointer and held down, selected rows and segments,
// primary and danger buttons in every state, badges, the selection marks
// of the tab rows, the register cards' tint of changed values, and the
// icons of toasts and the status bar. Disabled text is not listed: WCAG
// does not ask contrast of what cannot be used.
func UsedPairs(t *Theme) []Pair {
	var ps []Pair
	add := func(name string, fg, bg color.NRGBA, min float64) {
		ps = append(ps, Pair{name, fg, Over(bg, color.NRGBA{A: 0xff}), min})
	}
	away := func(c color.NRGBA) color.NRGBA {
		if Luminance(c) > 0.4 {
			return color.NRGBA{A: 0xff}
		}
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	}
	// Buttons, rows, tabs and menu items under the pointer or held down
	// (package kit, menus, tab strips, the dock's rows).
	for _, bg := range []struct {
		n string
		c color.NRGBA
	}{{"Hover", t.Hover}, {"Pressed", t.Pressed}, {"Selection", t.Selection}} {
		add("Text/"+bg.n, t.Text, bg.c, AABody)
		add("Accent icon/"+bg.n, t.Accent, bg.c, AAUI)
		add("Focus/"+bg.n, t.Focus, bg.c, AAUI)
	}
	add("TextSecondary/Pressed", t.TextSecondary, t.Pressed, AABody)
	// Primary buttons, toggles that are on, selected segments, check marks:
	// at rest, under the pointer and held down (kit.Colors).
	add("OnAccent/AccentFill", t.OnAccent, t.AccentFill, AABody)
	add("OnAccent/AccentFill hover", t.OnAccent, Mix(t.AccentFill, away(t.OnAccent), 0.12), AABody)
	add("OnAccent/AccentFill pressed", t.OnAccent, Mix(t.AccentFill, away(t.OnAccent), 0.24), AABody)
	// Danger buttons: black or white on the Error fill (kit.OnFill).
	add("OnFill/Error", onFill(t.Error), t.Error, AABody)
	// Badges: the count on the Pressed fill (dock groups, panel tabs).
	add("Text/badge", t.Text, t.Pressed, AABody)
	// Register cards: a changed value on its tint (ChangedTint).
	add("Changed/Changed tint", t.Changed, ChangedTint(t), AABody)
	// The selection marks of the tab rows (dock groups: Accent on Chrome)
	// and of the focused editor tab (Focus on Chrome and Raised).
	add("Accent mark/Chrome", t.Accent, t.Chrome, AAUI)
	add("Focus mark/Raised", t.Focus, t.Raised, AAUI)
	// The status bar in a debug session: secondary text and icons.
	add("TextSecondary/StatusDebug", t.TextSecondary, t.StatusDebug, AABody)
	// Toast and status icons on the cards and the bar.
	for _, fg := range []struct {
		n string
		c color.NRGBA
	}{{"Error", t.Error}, {"Warning", t.Warning}, {"OK", t.OK}, {"Info", t.Info}, {"Accent", t.Accent}} {
		add(fg.n+" icon/Overlay", fg.c, t.Overlay, AAUI)
		add(fg.n+" icon/Chrome", fg.c, t.Chrome, AAUI)
		add(fg.n+" icon/Hover", fg.c, t.Hover, AAUI)
	}
	// Check boxes: the box's edge on the field and the Focus edge under
	// the pointer.
	add("TextSecondary check edge/Base", t.TextSecondary, t.Base, AAUI)
	add("TextSecondary check edge/Overlay", t.TextSecondary, t.Overlay, AAUI)
	// Text in the editor's selection and the gutter's current line.
	add("Plain/Selection", t.Editor.Kinds[0], t.Editor.Selection, AABody)
	// The Frame X-ray: each owner's cell on the Base of the grid, and the ink
	// of the marks drawn over every kind of cell (xray.go).
	owners := XrayOwners(t)
	for i, c := range owners {
		add("X-ray owner "+strconv.Itoa(i)+"/Base", c, t.Base, AAUI)
		add("X-ray mark ink/owner "+strconv.Itoa(i), XrayInk(t, c), c, AAUI)
	}
	// The Flow graph's edges on its canvas: plain, vector and selected.
	add("Flow edge/Base", FlowEdge(t), t.Base, AAUI)
	add("Flow vector edge/Base", t.Hue.Orange, t.Base, AAUI)
	add("Flow selected edge/Base", t.Accent, t.Base, AAUI)
	return ps
}

// onFill is black or white, whichever reads better on c (kit.OnFill).
func onFill(c color.NRGBA) color.NRGBA {
	black, white := color.NRGBA{A: 0xff}, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if Contrast(c, black) >= Contrast(c, white) {
		return black
	}
	return white
}

// ChangedTint is the fill under a value that changed since the last stop
// (the register cards): the Overlay tinted a little towards the theme's
// orange. The theme keeps Changed at AA on it (build).
func ChangedTint(t *Theme) color.NRGBA { return Mix(t.Overlay, t.Hue.Orange, 0.12) }
