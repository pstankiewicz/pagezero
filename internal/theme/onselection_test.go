package theme

import (
	"image/color"
	"testing"

	"pagezero/internal/syntax"
)

// TestOnSelectionContrast checks every semantic colour drawn on a selected
// row reaches AA body contrast in every theme.
func TestOnSelectionContrast(t *testing.T) {
	for _, th := range All() {
		cols := map[string]color.NRGBA{
			"Error": th.Error, "Warning": th.Warning, "OK": th.OK, "Info": th.Info,
			"Symbol": th.Symbol, "Changed": th.Changed, "Accent": th.Accent,
			"TextSecondary": th.TextSecondary, "Text": th.Text,
			"Keyword": th.Editor.Kinds[syntax.Keyword], "Label": th.Editor.Kinds[syntax.Label],
			"KindError": th.Editor.Kinds[syntax.Error], "Plain": th.Editor.Kinds[syntax.Plain],
		}
		for name, c := range cols {
			got := th.OnSelection(c)
			if r := Contrast(got, th.Selection); r < AABody {
				t.Errorf("%s: %s on selection = %.2f, want >= %.1f", th.ID, name, r, AABody)
			}
		}
	}
}
