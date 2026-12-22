package ui

import (
	"image"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// The missing-VICE bar never cuts its text: in a narrow window the text
// wraps to more lines and the bar grows. This does not depend on whether the
// machine has VICE, because the test sets the bar's state itself.
func TestViceBarWrapsNarrow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := ringHarness(t)
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		h.s.tr = tr
		full := tr.T("vice_bar_text")
		for _, width := range []int{420, 600, 800, 1200} {
			h.size = image.Pt(width, 700)
			var clipped, drawn []string
			// A background VICE check may reset the flags between frames, so
			// the frame is repeated until the whole bar text is drawn.
			h.waitFor("the bar", func() bool {
				h.s.vb.started, h.s.vb.missing, h.s.vb.dismissed = true, true, false
				clipped, drawn = nil, nil
				textClipSpy = func(x string) { clipped = append(clipped, x) }
				textSpy = func(x string) {
					if strings.Contains(full, x) {
						drawn = append(drawn, x)
					}
				}
				h.frame()
				textClipSpy, textSpy = nil, nil
				// Other widgets may draw a letter of the text (a single "T"),
				// so wait for the whole bar text, not for any drawing.
				return strings.Contains(strings.Join(drawn, " "), full)
			})
			for _, c := range clipped {
				t.Errorf("%s %d: text does not fit: %q", lang, width, c)
			}
			if !strings.Contains(strings.Join(drawn, " "), full) {
				t.Errorf("%s %d: the whole text is not drawn: %q", lang, width, drawn)
			}
		}
	}
}
