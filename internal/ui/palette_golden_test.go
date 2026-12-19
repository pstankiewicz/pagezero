package ui

import "testing"

// B37-P1: the top row of the palette for the queries named in audits 33 to
// 37. A title that is or starts with the pattern always ranks first, the File
// and Edit word lift and the menu browsing only order what comes after. When a
// ranking change moves one of these rows, decide on purpose and update it.
func TestPaletteTopRowGolden(t *testing.T) {
	for _, c := range []struct {
		pl   bool
		want map[string]string
	}{
		{false, map[string]string{
			"select": "Select All", "sel": "Select All", "sav": "Save", "save": "Save",
			"rep": "Replace", "replace": "Replace", "ren": "Rename Symbol", "rename": "Rename Symbol",
			"con": "Continue", "o": "Open File…", "open": "Open File…", "word": "Word Wrap",
			"wor": "Word Wrap", "fol": "Fold", "abo": "About PageZero", "dis": "Dismiss Notifications",
			"tab": "Table Generator…", "all": "Select All", "copy": "Copy", "paste": "Paste",
			"close": "Close Tab", "run": "Run Tests", "build": "Build", "git": "Commit…",
			"file": "New File", "edit": "Edit Data at Cursor in Graphics Editor", "debug": "Debug to Cursor",
			"find": "Find", "fin": "Find", "new": "New File", "undo": "Undo", "redo": "Redo",
			"cut": "Cut", "stop": "Stop", "step": "Step Over", "quit": "Exit", "exit": "Exit",
			"settings": "Settings…", "format": "Format Document", "pre": "Previous Tab",
			"rec": "Record Game Test", "next": "Find Next", "go": "Go to File…", "help": "Help: Examples…",
			"import": "Import Picture…", "theme": "Theme: C64",
		}},
		{true, map[string]string{
			"zaznacz": "Zaznacz wszystko", "zaz": "Zaznacz wszystko", "zap": "Zapisz", "zapisz": "Zapisz",
			"z": "Zapisz", "rep": "Zamień", "kon": "Kontynuuj", "plik": "Plik skrótów klawiszowych",
			"otw": "Otwórz plik…", "zam": "Zamień", "nowy": "Nowy plik", "znajd": "Znajdź",
			"cof": "Cofnij", "wklej": "Wklej", "kopiuj": "Kopiuj", "wytnij": "Wytnij",
			"uruchom": "Uruchom testy", "ust": "Ustawienia…", "wyjd": "Zakończ", "zakoncz": "Zakończ",
		}},
	} {
		h := palRig(t, c.pl)
		for q, want := range c.want {
			rows := palRowsOf(h, q)
			if len(rows) == 0 || rows[0].title != want {
				t.Errorf("pl=%v >%s: top row %v, want %q", c.pl, q, rowTitles(rows[:min(len(rows), 4)]), want)
			}
		}
	}
}

// A lifted row never goes above a title start, so ">con" lists Continue before
// Show Context Menu even though Continue is disabled outside a debug session.
// (">rec" and ">next" are in TestPaletteCategoryBrowsing.)
func TestPaletteLiftBehindTitleStart(t *testing.T) {
	h := palRig(t, false)
	rows := palRowsOf(h, "con")
	if len(rows) == 0 || rows[0].title != "Continue" {
		t.Fatalf(">con: %v", rowTitles(rows[:min(len(rows), 4)]))
	}
}
