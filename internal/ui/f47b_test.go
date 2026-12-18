package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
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

func palRowsOf(h *harness, q string) []palItem {
	palFound(h, q)
	return append([]palItem(nil), h.s.pal.items...)
}

func rowIndex(rows []palItem, c ide.Command) int {
	for i, r := range rows {
		if r.cmd == c {
			return i
		}
	}
	return -1
}

// B31-N1: a loose match of an enabled command does not rank above much
// better matches of disabled ones.
func TestPaletteLooseEnabledBelowGoodDisabled(t *testing.T) {
	h := newHarness(t, "", nil)
	h.s.runCommand(ide.CmdViewLanguagePl)
	h.frame()
	h.s.pal.cmdsReady = false
	rows := palRowsOf(h, "pamięć")
	if len(rows) < 3 {
		t.Fatalf("%d rows", len(rows))
	}
	for i, r := range rows {
		if i > 0 && r.score/palBand > rows[i-1].score/palBand {
			t.Errorf("row %d (%d) is in a better band than row %d (%d)", i, r.score, i-1, rows[i-1].score)
		}
	}
	// The first rows are the good matches, enabled or not.
	if first := rows[0]; first.score < 40 {
		t.Errorf("first row %q has a loose score %d", first.title, first.score)
	}
}

// B31-N1, English: enabled first still holds inside a band.
func TestPaletteEnabledFirstInsideBand(t *testing.T) {
	h := newHarness(t, "", nil)
	rows := palRowsOf(h, "memory")
	for i := 1; i < len(rows); i++ {
		a, b := rows[i-1], rows[i]
		if a.score/palBand == b.score/palBand && !a.enabled && b.enabled {
			t.Errorf("disabled %q before enabled %q in one band", a.title, b.title)
		}
	}
}

// B31-N3: a keyword ranks below title matches, and English words work in the
// Polish UI.
func TestPaletteKeywordsRankBelowTitles(t *testing.T) {
	for _, lang := range []ide.Command{"", ide.CmdViewLanguagePl} {
		h := newHarness(t, "", nil)
		if lang != "" {
			h.s.runCommand(lang)
			h.frame()
			h.s.pal.cmdsReady = false
		}
		rows := palRowsOf(h, "close")
		ex := rowIndex(rows, ide.CmdFileExit)
		if ex < 0 {
			t.Fatalf("%q: close does not find Exit", lang)
		}
		for i, r := range rows[:ex] {
			if r.score < rows[ex].score {
				t.Errorf("%q: row %d %q below Exit", lang, i, r.title)
			}
		}
		if len(rows) > 0 && rows[0].cmd == ide.CmdFileExit {
			t.Errorf("%q: Exit is the first row for close", lang)
		}
		for _, q := range []string{"settings", "leave", "quit", "preferences"} {
			if len(palRowsOf(h, q)) == 0 {
				t.Errorf("%q: %q finds nothing", lang, q)
			}
		}
	}
}

// B31-N2: the buttons of the help panel are stops of the keyboard: Tab
// reaches them, Enter or Space press them.
func TestHelpPanelButtonsByKeyboard(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": " inc $d020\n"}, "main.asm")
	h.at("inc")
	h.press(key.NameF1, 0)
	hp := &h.s.help
	if hp.example == "" || hp.encQuery == "" {
		t.Fatalf("page has no buttons: %q %q", hp.example, hp.encQuery)
	}
	example := hp.example
	hp.focusReq = true
	h.frame()
	h.frame()
	// Tab: Encyclopedia first (reading order), then Insert example.
	h.press(key.NameTab, 0)
	h.press(key.NameTab, 0)
	before := h.s.doc.Buf.Len()
	h.press(key.NameSpace, 0)
	if h.s.doc.Buf.Len() <= before {
		t.Fatalf("Space on Insert example inserted nothing (status %q)", h.s.status)
	}
	// The last line of the example itself, so a new example does not break
	// this test.
	lines := strings.Split(strings.TrimSpace(example), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" || !strings.Contains(string(h.s.doc.Buf.Bytes()), last) {
		t.Errorf("last example line %q not inserted: %q", last, h.s.doc.Buf.Bytes())
	}
}

// B31-N2: Insert says when it left the origin line out.
func TestInsertExampleSaysOriginLeftOut(t *testing.T) {
	for lang, want := range map[string]string{"en": "left out", "pl": "Pominięto"} {
		h := memProject(t, lang, map[string]string{"main.asm": "* = $0801\n inc $d020\n"}, "main.asm")
		h.at("inc")
		h.press(key.NameF1, 0)
		h.s.insertHelpExample()
		if !strings.Contains(h.s.status, want) {
			t.Errorf("%s: status %q", lang, h.s.status)
		}
		h2 := memProject(t, lang, map[string]string{"main.asm": " inc $d020\n"}, "main.asm")
		h2.at("inc")
		h2.press(key.NameF1, 0)
		h2.s.insertHelpExample()
		if strings.Contains(h2.s.status, want) {
			t.Errorf("%s: status %q without a cut", lang, h2.s.status)
		}
	}
}
