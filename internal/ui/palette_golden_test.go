package ui

import (
	"strings"
	"testing"

	"pagezero/internal/ide"
)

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
			"close": "Close Tab", "build": "Build", "git": "Commit…",
			// B38-P2, re-judged: with no project Build and Run is disabled,
			// so ">run" lists Run Tests (enabled) first; the cases with a
			// project are in TestPaletteMainCommandsGolden. ">debug" lists
			// Start Debugging / Continue (it was Debug to Cursor, which
			// only runs from a code tab).
			"run": "Run Tests", "debug": "Start Debugging / Continue",
			// B38-P2, re-judged and kept: a title start ranks first, and
			// Edit Data at Cursor is the one enabled title start of
			// ">edit"; Edit Snippets and Cut follow.
			"file": "New File", "edit": "Edit Data at Cursor in Graphics Editor",
			"find": "Find", "fin": "Find", "new": "New File", "undo": "Undo", "redo": "Redo",
			"cut": "Cut", "stop": "Stop", "step": "Step Over", "quit": "Exit", "exit": "Exit",
			"settings": "Settings…", "format": "Format Document", "pre": "Previous Tab",
			"rec": "Record Game Test", "next": "Find Next", "go": "Go to File…", "help": "Help: Examples…",
			"import": "Import Picture…", "theme": "Theme: C64",
		}},
		{true, map[string]string{
			"zaznacz": "Zaznacz wszystko", "zaz": "Zaznacz wszystko", "zap": "Zapisz", "zapisz": "Zapisz",
			"z": "Zapisz", "rep": "Zamień", "kon": "Kontynuuj", "dost": "Dostosuj skróty klawiszowe…",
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

// palRigProject is palRig with a project open and the debug session on or off.
func palRigProject(t *testing.T, pl, proj, dbg bool) *harness {
	t.Helper()
	var h *harness
	if proj {
		h = newHarnessOpts(t, Options{Path: demoProject(t)})
		h.waitTree()
	} else {
		h = newHarness(t, "", nil)
	}
	if pl {
		h.s.runCommand(ide.CmdViewLanguagePl)
		h.frame()
		h.s.pal.cmdsReady = false
	}
	h.s.dbgStatus.Active = dbg
	return h
}

// B38-P2, P3, P4, R1: the main commands first, the Find commands by "search",
// no lift of a one-letter word, a Polish title start before an English one.
func TestPaletteMainCommandsGolden(t *testing.T) {
	type c struct {
		pl, proj, dbg bool
		q, want       string
		in            string // a title that must be among the first four rows
	}
	for _, k := range []c{
		{false, true, false, "run", "Build and Run", "Run Tests"},
		{false, true, true, "run", "Build and Run", "Run to Cursor"},
		{false, true, false, "debug", "Start Debugging / Continue", "Debug to Cursor"},
		{false, true, true, "debug", "Start Debugging / Continue", "Debug Panel: Registers"},
		{false, true, true, "deb", "Start Debugging / Continue", "Debug Panel: Registers"},
		{false, true, false, "search", "Find", "Find in Files"},
		{false, false, false, "search", "Find", "Find Next"},
		{false, true, true, "con", "Continue", "Continue Git Operation"},
		{true, true, false, "run", "Zbuduj i uruchom", "Uruchom testy"},
		{true, true, false, "uruchom", "Zbuduj i uruchom", "Uruchom testy"},
		{true, true, true, "debug", "Uruchom debugowanie / Kontynuuj", "Kontynuuj"},
		{true, false, false, "szukaj", "Znajdź", "Znajdź w plikach"},
		{true, false, false, "w", "Wbudowany emulator", "Wytnij"},
		{true, false, false, "spr", "Sprawdź wydajność 6502", "Sprawdź Ultimate (reset i uruchomienie)"},
		{true, false, false, "pas", "Paski rastra / gradient kolorów…", "Wklej"},
		{true, false, false, "i", "Idź do pliku…", "Idź do linii…"},
		{true, false, false, "rep", "Zamień", "Zamień w plikach"},
	} {
		h := palRigProject(t, k.pl, k.proj, k.dbg)
		rows := palRowsOf(h, k.q)
		if len(rows) == 0 || rows[0].title != k.want {
			t.Errorf("pl=%v proj=%v dbg=%v >%s: %v, want %q first", k.pl, k.proj, k.dbg, k.q, rowTitles(rows[:min(len(rows), 4)]), k.want)
			continue
		}
		if !strings.Contains("\x00"+strings.Join(rowTitles(rows[:min(len(rows), 4)]), "\x00")+"\x00", "\x00"+k.in+"\x00") {
			t.Errorf("pl=%v proj=%v dbg=%v >%s: %v, want %q in the first four", k.pl, k.proj, k.dbg, k.q, rowTitles(rows[:min(len(rows), 4)]), k.in)
		}
	}
}

// B38-P2: for the first three letters and every word of every title, a row
// whose title starts with the pattern and can run is not below an enabled row
// that does not start with it, and a disabled title start is not above an
// enabled one. The documented exceptions are the lifts: the main commands
// (Build and Run, Start Debugging) and a whole File or Edit word (">next"
// lists Find Next before Next Step).
func TestPaletteTitleStartsNotBelowLooseRows(t *testing.T) {
	for _, pl := range []bool{false, true} {
		for _, proj := range []bool{false, true} {
			h := palRigProject(t, pl, proj, false)
			h.s.palLoadCommands()
			core := map[ide.Command]bool{}
			for i, c := range h.s.pal.cmds {
				core[c] = h.s.pal.core[i]
			}
			seen := map[string]bool{}
			var qs []string
			for _, title := range h.s.pal.titles {
				for _, w := range strings.Fields(strings.ToLower(title)) {
					w = strings.TrimFunc(w, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r > 127 || r >= '0' && r <= '9') })
					r := []rune(w)
					for _, q := range []string{w, string(r[:min(3, len(r))])} {
						if len([]rune(q)) >= 2 && !seen[q] {
							seen[q] = true
							qs = append(qs, q)
						}
					}
				}
			}
			for _, q := range qs {
				rows := palRowsOf(h, q)
				start := func(r palItem) bool { return strings.HasPrefix(strings.ToLower(r.title), q) }
				for j, r := range rows {
					if !start(r) || !r.enabled {
						continue
					}
					for _, e := range rows[:j] {
						if e.cmd == ide.CmdRun || e.cmd == ide.CmdDebug || core[e.cmd] {
							continue
						}
						if e.enabled && !start(e) || !e.enabled && start(e) {
							t.Errorf("pl=%v proj=%v >%s: %q (enabled title start) is below %q", pl, proj, q, r.title, e.title)
							break
						}
					}
					break
				}
			}
		}
	}
}

// The two Git commands are titled "Git Operation"; the operations they act on
// are found by their words in both languages.
func TestPaletteGitOperationWords(t *testing.T) {
	for _, pl := range []bool{false, true} {
		h := palRigProject(t, pl, true, false)
		for _, q := range []string{"merge", "rebase", "cherry", "pick", "revert", "abort", "continue"} {
			rows := palRowsOf(h, q)
			okC, okA := rowIndex(rows, ide.CmdGitContinue) >= 0, rowIndex(rows, ide.CmdGitAbort) >= 0
			wantC, wantA := q != "abort", q != "continue"
			if pl && (q == "abort" || q == "continue") {
				continue // English words find the English title in Polish too; checked below
			}
			if (wantC && !okC) || (wantA && !okA) {
				t.Errorf("pl=%v >%s: continue found %v, abort found %v: %v", pl, q, okC, okA, rowTitles(rows[:min(len(rows), 6)]))
			}
		}
		if pl {
			for _, q := range []string{"scal", "przerwij", "kontynuuj", "abort", "continue"} {
				rows := palRowsOf(h, q)
				if rowIndex(rows, ide.CmdGitContinue) < 0 && rowIndex(rows, ide.CmdGitAbort) < 0 {
					t.Errorf("pl >%s finds neither Git command: %v", q, rowTitles(rows[:min(len(rows), 6)]))
				}
			}
		}
	}
}
