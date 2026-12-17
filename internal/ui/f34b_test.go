package ui

import (
	"image"
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/ultimate"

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
				if w := h.s.textW(gtx, d, shellTextSp); w > h.size.X-16 {
					t.Errorf("%s: tooltip line %q is %d px", lang, d, w)
				}
			}
		}
		if lines < 2 {
			t.Errorf("%s: tooltip did not wrap (%d lines)", lang, lines)
		}
	}
}

// The Examples window at 600 px: the filters stay inside the dialog, and the
// README and the Run note wrap instead of ending with an ellipsis
// (B18-P2, B18-P3).
func TestExamplesNarrowFiltersAndProseWrap(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := langHarness(t, lang)
		h.s.openExamples()
		h.frame()
		w := &h.s.exw
		if len(w.shown) == 0 {
			t.Fatal("no examples")
		}
		var clipped []string
		textClipSpy = func(x string) { clipped = append(clipped, x) }
		h.frame()
		h.frame()
		textClipSpy = nil
		for i, a := range w.ddAnchor {
			if a.Max.X > h.size.X-2*16 || a.Min.X < 16 {
				t.Errorf("%s: filter %d at %v leaves the dialog", lang, i, a)
			}
		}
		note := h.s.tr.T("examples_temp_note")
		for _, c := range clipped {
			if c == note || strings.HasPrefix(c, "- ") || strings.HasPrefix(c, "A ") {
				t.Errorf("%s: prose cut: %q", lang, c)
			}
		}
	}
}

// Messages about a missing setting say it in plain words, name no config
// key, and their toast opens the Settings row or Tools entry (B18-P5, N4).
func TestMissingSettingMessagesHaveActions(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := langHarness(t, lang)
		s := h.s
		for _, k := range []string{"status_mega65_openroms", "ultimate_err_password", "ultimate_err_no_address"} {
			if m := s.tr.T(k); strings.Contains(m, "images.") || strings.Contains(m, "ultimate.") {
				t.Errorf("%s: %s shows a raw key: %q", lang, k, m)
			}
		}
		last := func() *toast { return s.toasts.list[len(s.toasts.list)-1] }
		for _, c := range []struct {
			name string
			st   ide.Status
			want string
		}{
			{"no ultimate", ide.Status{Kind: ide.KindNoUltimate}, "settings"},
			{"bad password", ide.Status{Kind: ide.KindUltimateFailed, Err: ultimate.ErrUnauth}, "settings"},
			{"no address", ide.Status{Kind: ide.KindUltimateFailed, Err: ultimate.ErrNoAddress}, "settings"},
			{"open roms", ide.Status{Kind: ide.KindC64Only, C64Only: ide.C64OnlyOpenROMs}, "tools"},
			{"no dialect", ide.Status{Kind: ide.KindNoDialect, DialectName: "BASIC 65"}, "tools"},
		} {
			s.toasts.list = nil
			s.setd.open, s.xt.open = false, false
			s.buildToast(c.st)
			if len(s.toasts.list) == 0 || len(last().acts) == 0 {
				t.Errorf("%s %s: no toast action", lang, c.name)
				continue
			}
			last().acts[0].act()
			if c.want == "settings" {
				if !s.setd.open || s.setd.rows[s.setd.sel].kind != setOpenFile {
					t.Errorf("%s %s: Settings not open at the settings file row", lang, c.name)
				}
			} else if !s.xt.open {
				t.Errorf("%s %s: Tools not open", lang, c.name)
			}
		}
	}
}

// A command run while a dialog is open is refused, so a second dialog
// cannot open over the first (audit 18 B).
func TestRunCommandRefusedWhileDialogOpen(t *testing.T) {
	h := langHarness(t, "en")
	s := h.s
	s.openExamples()
	h.frame()
	s.runCommand(ide.CmdSettingsOpen)
	if s.setd.open {
		t.Fatal("Settings opened over the Examples window")
	}
	s.closeExamples()
	s.runCommand(ide.CmdSettingsOpen)
	if !s.setd.open {
		t.Fatal("Settings did not open with no dialog")
	}
}
