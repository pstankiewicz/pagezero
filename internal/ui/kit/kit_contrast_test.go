package kit

import (
	"image/color"
	"testing"

	"pagezero/internal/theme"
)

// Every button state keeps the label readable in every theme: AA for the
// states a user acts on, 3:1 for a disabled label (audit 44, R1, R2).
func TestButtonContrast(t *testing.T) {
	defer theme.Use(nil)
	for _, th := range theme.All() {
		theme.Use(th)
		for _, v := range []Variant{Secondary, Primary, Danger, Ghost, Toggle} {
			for _, on := range []bool{false, true} {
				for _, st := range []struct {
					name           string
					hover, pressed bool
					disabled       bool
				}{{"rest", false, false, false}, {"hover", true, false, false}, {"pressed", false, true, false}, {"disabled", false, false, true}} {
					bg, fg, _ := Colors(Look{Variant: v, On: on, Hover: st.hover, Pressed: st.pressed, Disabled: st.disabled})
					bgs := []color.NRGBA{bg}
					min := theme.AABody
					if bg.A == 0 { // a ghost button rests on the surfaces
						bgs = []color.NRGBA{th.Base, th.Chrome, th.Raised, th.Overlay}
					}
					if st.disabled {
						min = DisabledMin
					}
					for _, b := range bgs {
						if r := theme.Contrast(fg, b); r < min {
							t.Errorf("%s variant %d on=%v %s: label contrast %.2f < %.1f", th.ID, v, on, st.name, r, min)
						}
					}
				}
			}
		}
		// Secondary text on the pressed fill.
		if r := theme.Contrast(th.TextSecondary, th.Pressed); r < theme.AABody {
			t.Errorf("%s: TextSecondary on Pressed %.2f", th.ID, r)
		}
	}
}
