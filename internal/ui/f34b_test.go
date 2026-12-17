package ui

import (
	"image"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// langHarness is a quiet harness at 600x760 in the given language.
func langHarness(t *testing.T, lang string) *harness {
	t.Helper()
	h := quietHarness(t)
	tr, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}
	h.s.tr = tr
	h.size = image.Pt(600, 760)
	return h
}

// A long tooltip wraps inside the window and every line fits (B18-P1).
func TestTooltipWrapsInsideWindow(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := langHarness(t, lang)
		long := strings.Repeat("Zakładka dodana w src/main.asm:1, lista jest w Widok > Panele. ", 3)
		long = strings.TrimSpace(long)
		h.s.status = long
		h.s.sbar.hover = "msg"
		h.frame()
		var drawn []string
		textSpy = func(x string) { drawn = append(drawn, x) }
		h.frame()
		textSpy = nil
		gtx := h.gtxNow()
		lines := 0
		for _, d := range drawn {
			if d == long {
				continue
			}
			if strings.Contains(long, d) && len(d) > 20 {
				lines++
				if w := h.s.textW(gtx, d, shellTextSp); w > 480*2 || w > h.size.X {
					t.Errorf("%s: tooltip line %q is %d px", lang, d, w)
				}
			}
		}
		if lines < 2 {
			t.Errorf("%s: tooltip did not wrap (%d lines)", lang, lines)
		}
	}
}
