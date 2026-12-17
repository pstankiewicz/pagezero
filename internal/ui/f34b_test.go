package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/unit"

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
		for _, k := range []string{"status_mega65_openroms", "ultimate_err_password", "ultimate_err_no_address", "ultimate_err_timeout", "status_no_ultimate"} {
			if m := s.tr.T(k); strings.Contains(m, "images.") || strings.Contains(m, "ultimate.") {
				t.Errorf("%s: %s shows a raw key: %q", lang, k, m)
			}
		}
		last := func() *toast { return s.toasts.list[len(s.toasts.list)-1] }
		for _, c := range []struct {
			name string
			st   ide.Status
			want string
			row  int
		}{
			{"no ultimate", ide.Status{Kind: ide.KindNoUltimate}, "settings", setUltHost},
			{"bad password", ide.Status{Kind: ide.KindUltimateFailed, Err: ultimate.ErrUnauth}, "settings", setUltPassword},
			{"no address", ide.Status{Kind: ide.KindUltimateFailed, Err: ultimate.ErrNoAddress}, "settings", setUltHost},
			{"timeout", ide.Status{Kind: ide.KindUltimateFailed, Err: ultimate.ErrTimeout}, "settings", setUltTimeout},
			{"refused", ide.Status{Kind: ide.KindUltimateFailed, Err: ultimate.ErrRefused}, "settings", setUltHost},
			{"open roms", ide.Status{Kind: ide.KindC64Only, C64Only: ide.C64OnlyOpenROMs}, "tools", 0},
			{"no dialect", ide.Status{Kind: ide.KindNoDialect, DialectName: "BASIC 65"}, "tools", 0},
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
				if !s.setd.open || s.setd.rows[s.setd.sel].kind != c.row {
					t.Errorf("%s %s: Settings not open at row %d", lang, c.name, c.row)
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

// The MEGA65 ROM explanation in the Tools window wraps whole at 600 px, and
// no raw settings key is shown (B19-P3).
func TestToolsMega65ROMTextWrapsWithoutKey(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := langHarness(t, lang)
		s := h.s
		s.openTools("mega65_rom")
		h.frame()
		tl, ok := s.xt.selected()
		if !ok || tl.ID != "mega65_rom" {
			t.Fatalf("%s: selected %q", lang, tl.ID)
		}
		lines := s.xtDetails(tl)
		all := strings.Join(lines, " ")
		if strings.Contains(all, "images.") {
			t.Errorf("%s: raw key shown: %q", lang, all)
		}
		gtx := h.gtxNow()
		total := 0
		var shown strings.Builder
		for _, l := range lines {
			for _, w := range s.wrapW(gtx, l, unit.Sp(13), h.size.X-2*16-2*20, 8) {
				total++
				shown.WriteString(w + " ")
			}
		}
		if strings.Contains(shown.String(), "…") {
			t.Errorf("%s: explanation cut: %q", lang, shown.String())
		}
		var clipped []string
		textClipSpy = func(x string) { clipped = append(clipped, x) }
		h.frame()
		h.frame()
		textClipSpy = nil
		for _, c := range clipped {
			if strings.Contains(c, "Open-ROMs") {
				t.Errorf("%s: prose cut: %q", lang, c)
			}
		}
		_ = total
	}
}

// A long list in the palette (Insert Snippet, Manage Macros) says how many
// rows there are, and the keys scroll it (B19-N3).
func TestPaletteLongListShowsCountAndScrolls(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		h := langHarness(t, lang)
		s := h.s
		var items []palItem
		for i := 0; i < 62; i++ {
			items = append(items, palItem{title: "snip" + strings.Repeat("x", i%5), enabled: true, run: func() {}})
		}
		s.openRefs("hint", items)
		var drawn []string
		textPosSpy = func(txt string, _ image.Point) { drawn = append(drawn, txt) }
		h.frame()
		textPosSpy = nil
		want := s.tr.TF("palette_count", map[string]any{"From": 1, "To": palRows, "Total": 62})
		found := false
		for _, d := range drawn {
			found = found || d == want
		}
		if !found {
			t.Errorf("%s: count %q not drawn", lang, want)
		}
		for i := 0; i < 20; i++ {
			h.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
			h.frame()
		}
		if s.pal.sel != 20 || s.pal.top <= 0 {
			t.Errorf("%s: sel %d top %d after 20 Down", lang, s.pal.sel, s.pal.top)
		}
	}
}
