package ui

import (
	"image"
	"strings"
	"testing"

	"pagezero/internal/i18n"
)

// The note of a binary version wraps instead of ending with an ellipsis, at
// 420, 600 and 800 px, in both languages (B31-P1).
func TestHistoryBinaryNoteWraps(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		for _, sz := range []image.Point{{420, 600}, {600, 480}, {800, 600}} {
			h, _, _ := binHistRig(t, "a\x00b\xff\xfe\r\n\x01")
			tr, err := i18n.New(lang)
			if err != nil {
				t.Fatal(err)
			}
			h.s.tr = tr
			h.size = sz
			var clipped, seen []string
			textClipSpy = func(x string) { clipped = append(clipped, x) }
			textSpy = func(x string) { seen = append(seen, x) }
			h.frame()
			h.frame()
			textClipSpy, textSpy = nil, nil
			note := tr.T("lh_binary")
			for _, c := range clipped {
				if strings.Contains(note, c) {
					t.Errorf("%s %v: note cut: %q", lang, sz, c)
				}
			}
			var drawn int
			for _, x := range seen {
				if x != "" && strings.Contains(note, x) {
					drawn += len(strings.Fields(x))
				}
			}
			if drawn < len(strings.Fields(note)) {
				t.Errorf("%s %v: only %d of %d words drawn", lang, sz, drawn, len(strings.Fields(note)))
			}
		}
	}
}
