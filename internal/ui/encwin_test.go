package ui

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/encyclopedia"
	"pagezero/internal/ide"
)

const synthEntry = `id: synth-a
order: 1
title.en: Synthetic raster entry
title.pl: Syntetyczne hasło o rastrze
summary.en: A made-up entry that links to [[synth-b]].
summary.pl: Zmyślone hasło z linkiem do [[synth-b]].
tags: raster
machine: c64
addresses: $d012
== idea.en
The idea, with ` + "`$d012`" + ` in code.
== idea.pl
Idea.
== steps.en
### 1. One
@code 01
== steps.pl
@code 01
== pitfalls.en
- One pitfall.
== pitfalls.pl
- Pułapka.
== evolution
evo: 01 test=x cycles=10
en: First
pl: Pierwsza
=== steps/01/src/main.asm
        * = $c000
        rts
`

const synthEntryB = `id: synth-b
order: 2
title.en: Second entry
title.pl: Drugie hasło
summary.en: Another one.
summary.pl: Kolejne.
tags: maths
machine: c64
== idea.en
Text.
== idea.pl
Tekst.
== steps.en
@code 01
== steps.pl
@code 01
== pitfalls.en
None.
== pitfalls.pl
Brak.
=== steps/01/src/main.asm
        * = $c000
        rts
`

func synthCatalogue(t *testing.T) *encyclopedia.Catalogue {
	t.Helper()
	var es []*encyclopedia.Entry
	for _, src := range []string{synthEntry, synthEntryB} {
		e, err := encyclopedia.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		es = append(es, e)
	}
	return encyclopedia.NewCatalogue(es, nil)
}

// The window renders a synthetic entry, searches, follows a link and goes
// back, and nothing of the real encyclopedia is loaded on the way.
func TestEncyclopediaWindowSynthetic(t *testing.T) {
	loads := encyclopedia.Loads()
	h := newHarness(t, "", nil)
	s := h.s
	s.enc.cat = synthCatalogue(t)
	s.runCommand(ide.CmdHelpEncyclopedia)
	h.frame()
	w := &s.enc
	if !w.open || len(w.shown) != 2 || w.cur != "synth-a" {
		t.Fatalf("open %v shown %d cur %q", w.open, len(w.shown), w.cur)
	}
	if len(w.rows) < 10 {
		t.Fatalf("%d rows laid out", len(w.rows))
	}
	kinds := map[encRowKind]bool{}
	for _, r := range w.rows {
		kinds[r.kind] = true
	}
	for _, k := range []encRowKind{encHead, encBar, encCode, encTable} {
		if !kinds[k] {
			t.Errorf("no row of kind %d", k)
		}
	}
	w.search.SetText("maths")
	w.refilter()
	if len(w.shown) != 1 || w.shown[0].ID != "synth-b" {
		t.Fatalf("search: %d", len(w.shown))
	}
	w.follow("synth-b")
	h.frame()
	if w.cur != "synth-b" || len(w.back) != 1 {
		t.Fatalf("follow: %q %v", w.cur, w.back)
	}
	w.goBack()
	if w.cur != "synth-a" {
		t.Fatalf("back: %q", w.cur)
	}
	w.top = 1 << 20
	h.frame()
	if w.top > len(w.rows) {
		t.Errorf("scroll not clamped: %d of %d", w.top, len(w.rows))
	}
	w.search.SetText("zzzz-no-such-entry")
	w.refilter()
	h.frame()
	if len(w.shown) != 0 || !w.paneEmpty {
		t.Fatalf("no result: shown %d, empty pane %v", len(w.shown), w.paneEmpty)
	}
	w.search.SetText("maths")
	w.refilter()
	h.frame()
	if w.paneEmpty {
		t.Fatal("the entry pane still shows the empty state")
	}
	if encyclopedia.Loads() != loads {
		t.Error("the embedded encyclopedia was loaded for a synthetic catalogue")
	}
}

func TestWrapSpans(t *testing.T) {
	sp := encyclopedia.Spans("one two three [[x]] `four` five", func(string) string { return "Link Title" })
	runes := func(t string, code bool) int { return len([]rune(t)) }
	lines := wrapSpans(sp, 12, 0, "• ", runes)
	if len(lines) < 3 {
		t.Fatalf("%d lines", len(lines))
	}
	for _, l := range lines {
		end := 0
		for _, sg := range l {
			end = sg.col + len([]rune(sg.text))
		}
		if end > 12 {
			t.Errorf("line over 12 columns: %+v", l)
		}
	}
}

func TestEncTargetNeverReusesAFullFolder(t *testing.T) {
	d := t.TempDir()
	if got := encTarget(d, "x", "01"); got != d {
		t.Errorf("empty folder: %q", got)
	}
	if err := os.WriteFile(filepath.Join(d, "f"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := encTarget(d, "x", "01"); got != filepath.Join(d, "pagezero-x-01") {
		t.Errorf("full folder: %q", got)
	}
}

func TestEncListOffsetFollowsSelectionOnlyWhenMoved(t *testing.T) {
	w := &encWin{}
	for i := 0; i < 30; i++ {
		w.shown = append(w.shown, nil)
	}
	if got := w.fitList(9); got != 0 {
		t.Fatalf("first %d", got)
	}
	w.listTop = 12 // the wheel
	if got := w.fitList(9); got != 12 {
		t.Fatalf("wheel offset lost: %d", got)
	}
	w.listTop = 100
	if got := w.fitList(9); got != 21 {
		t.Fatalf("not clamped: %d", got)
	}
	w.listTop = -5
	if got := w.fitList(9); got != 0 {
		t.Fatalf("not clamped low: %d", got)
	}
	w.sel = 15 // keys moved the selection below the view
	if got := w.fitList(9); got != 7 {
		t.Fatalf("selection not kept visible: %d", got)
	}
	w.sel = 2 // and above it
	if got := w.fitList(9); got != 2 {
		t.Fatalf("selection above: %d", got)
	}
}
