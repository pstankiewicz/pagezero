package ui

import (
	"image"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"pagezero/internal/extools"
	"strings"
	"testing"

	"pagezero/internal/i18n"
	"pagezero/internal/settings"
)

// Every row of the settings dialog has a translated label: a raw message ID
// or tool ID such as vice_vic20 is never shown for the VICE rows.
func TestSettingsRowLabelsTranslated(t *testing.T) {
	for _, lang := range []string{"en", "pl"} {
		tr, err := i18n.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		s := newState(Options{Tr: tr}, func() {})
		s.openSettings()
		for _, r := range s.setd.rows {
			got := s.settingsLabel(r)
			if got == "" || strings.HasPrefix(got, "settings_") || strings.HasPrefix(got, "vice_") || got == "vice" {
				t.Errorf("%s: row %d/%q shows %q", lang, r.kind, r.id, got)
			}
		}
		// Rows that name a program keep its own name, the VICE rows name the
		// machine; the X16 and MEGA65 rows name x16emu and xmega65, which
		// are not VICE.
		for _, k := range settings.ToolKeys {
			if k.ID == "vice_x16" || k.ID == "vice_mega65" {
				if got := s.settingsLabel(setRow{kind: setTool, id: k.ID}); !strings.HasPrefix(got, "x16emu (") && !strings.HasPrefix(got, "xmega65 (") {
					t.Errorf("%s: %s label %q", lang, k.ID, got)
				}
				continue
			}
			if strings.HasPrefix(k.ID, "vice") {
				got := s.settingsLabel(setRow{kind: setTool, id: k.ID})
				if !strings.HasPrefix(got, "VICE (") {
					t.Errorf("%s: %s label %q", lang, k.ID, got)
				}
			}
		}
	}
}

// The Tools window has the rows of the external programs; the settings
// dialog lists none of them twice. It keeps a row that opens the window and
// the one program the window has no row for, so every setting stays
// reachable.
func TestSettingsToolRowsLiveInTheToolsWindow(t *testing.T) {
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	s := newState(Options{Tr: tr}, func() {})
	s.openSettings()
	link := -1
	for i, r := range s.setd.rows {
		if r.kind == setToolsLink {
			link = i
		}
		if r.kind == setTool && !settingsOwnsTool(r.id) {
			t.Errorf("row %q is also in the Tools window", r.id)
		}
	}
	if link < 0 {
		t.Fatal("no row opens the Tools window")
	}
	if len(s.setd.rows) > setVisible {
		t.Errorf("%d rows: the dialog needs to scroll", len(s.setd.rows))
	}
	// Every program of the list is in the Tools window or has a row here.
	inWindow := map[string]bool{}
	for _, tl := range extools.All() {
		inWindow[string(tl.Setting)] = true
	}
	for _, k := range settings.ToolKeys {
		key := "tools." + k.ID
		switch {
		case strings.HasPrefix(k.ID, "vice_"):
			key = "vice." + strings.TrimPrefix(k.ID, "vice_")
		case k.ID == "vice":
			key = "vice.c64"
		case k.ID == "kickass_jar":
			key = "tools.kickass_jar"
		}
		if !inWindow[key] && !settingsOwnsTool(k.ID) {
			t.Errorf("%s (%s) is neither in the Tools window nor in the settings", k.ID, key)
		}
	}
	// Choosing the row (or Enter on it) closes the dialog and opens the window.
	s.settingsSelect(link)
	s.settingsSave()
	if s.setd.open || !s.xt.open {
		t.Errorf("settings open %v, tools open %v", s.setd.open, s.xt.open)
	}
}

// The wheel scrolls the rows of the dialog when there are more than fit.
func TestSettingsDialogWheelScrolls(t *testing.T) {
	h := newHarness(t, "", nil)
	h.size = image.Pt(1000, 700)
	s := h.s
	s.openSettings()
	for i := 0; i < 10; i++ {
		s.setd.rows = append(s.setd.rows, setRow{kind: setTool, id: "cl65"})
		s.setd.hits = append(s.setd.hits, new(hit))
		s.setd.detect = append(s.setd.detect, new(hit))
	}
	h.frame()
	h.frame()
	h.router.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(500, 150)})
	h.frame()
	h.router.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(500, 150), Scroll: f32.Pt(0, 80)})
	h.frame()
	h.frame()
	if s.setd.top == 0 {
		t.Fatal("the wheel did not scroll the settings")
	}
}
