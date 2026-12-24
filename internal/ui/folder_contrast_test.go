package ui

import (
	"testing"

	"pagezero/internal/theme"
)

// A dimmed folder (hidden, build output) keeps 3:1 against the explorer's
// background in every theme (graphics need 3:1, V60A-R8).
func TestDimFolderContrast(t *testing.T) {
	old := theme.Active()
	defer theme.Use(old)
	for _, th := range theme.All() {
		theme.Use(th)
		if c := theme.Contrast(folderColor(true), th.Chrome); c < 3 {
			t.Errorf("%s: dimmed folder contrast %.2f", th.ID, c)
		}
	}
}
