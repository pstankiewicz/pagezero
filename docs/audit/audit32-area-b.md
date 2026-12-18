# Audit 32, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f48-audit-b from f27-int (de8abdf8).

Method: throwaway tests in the ui headless harness (deleted before the final commit), code reading.

## Key findings (read first)

Totals: BUG 2, PROBLEM 4, PROPOSAL 0.

1. B32-B1 BUG: Ctrl+. with the keyboard in the Problems panel offers the fixes of the caret line, not of the selected row.
2. B32-B2 BUG: after the quick fix menu closes (applied or Escape), the keyboard is in the editor, not in the panel. Enter or Down then act on the document (Enter inserts a newline).
3. B32-P1 PROBLEM: Git panel message box is a keyboard trap (Tab, Shift+Tab, Escape do nothing).
4. B32-P2 PROBLEM: Git "Amend" toggle is mouse only (no command, no key).
5. B32-P3 PROBLEM: after the last toast closes, focus goes to the editor, not to the panel that had it.
6. B32-P4 PROBLEM: in the Polish palette, English titles are fuzzy-matched loosely: "run" lists "Szukanie: wyrazenie regularne" (score 8) and "Pomoc: procedury do gier" (score -8).
7. Audit 31 B re-check: B31-P1 FIXED (history note wraps), B31-P2 FIXED (bars mark uses TextSecondary), B31-N1 FIXED (score bands), B31-N2 FIXED (help buttons on the ring, origin note), B31-N3 FIXED (keywords below titles, English words in PL). Regressed: none. The six tests of f47b_test.go pass.
8. Checked, fine: git list keys (Space, Delete asks with Cancel default, Esc), focus return after modal to git list and explorer (delete, F2), toast keyboard, Edit undo state follows the document.

## Items

### B32-B1 BUG (S) Quick fix from the Problems panel fixes the wrong problem
Repro: `10 poke 1024,300` / `20 print` / `30 poke 1025,400`. Open Problems (two rows). Focus the panel, Down, Down (row 2, line 3, value 400 selected; the caret stays on line 1). Press Ctrl+. The menu says "Use 44 (the low byte)" and "Explain: POKE value 300 ...", i.e. the fix of line 1. Evidence: probe test; panel.go `filters()` takes `.` with the shortcut modifier but `update` has no case for it; the key falls through to the global `quickFix` (assist.go `quickFix`), which reads the caret line. `fixReq` is declared and read in `afterPanel` but nothing sets it, and `portFixSelected` only knows portability issues. Arrow keys in the panel never move the caret (only Enter or a click does). Applying the item changes a line the user did not select. Fix: in the panel handler, on Ctrl+. jump to the selected problem first (as Enter does, without stealing focus) or open the quick fix for the selected row's file and line; keep the portability fix path. Test: two problems, select row 2, Ctrl+. offers the fix for line 3.

### B32-B2 BUG (S) Focus does not return to the Problems panel after the quick fix menu
Repro: same rig. Panel focused, Ctrl+. (menu opens), Escape or pick an item. `Source().Focused(&panel)` is false afterwards; focus is in the editor. Press Enter: the document gets a newline (text "10 poke 1024,300\n\n20 print..."), Down moves the editor caret. Evidence: `closeMenus` calls `refocus`, which goes to the editor. ux-principles 6.2 (focus returns where it was). Fix: remember the focused tag when a context menu opens and restore it on close (the same for the popup menus opened from other panels). Test: panel focused, Ctrl+., Escape, panel still focused.

### B32-P1 PROBLEM (S) Git message box traps the keyboard
Repro: Git panel, Changes tab, Tab (focus moves to the message box). Tab, Shift+Tab, Escape: focus stays in the box (probe: msg focused after each). Only the mouse leaves it. ux-principles 6.1, 6.2. Fix: Escape returns to the list (or editor), Tab goes on to the next stop. Test: Tab twice, then focus is not in the box.

### B32-P2 PROBLEM (S) Amend is mouse only
gitpanel_view.go builds Commit, Commit and push, Amend as zones; Commit has git.commit and Ctrl+Enter, Amend has no command (no `git.amend` in ide/commands). ux-principles 1.1, 6.1. Fix: add a command `git.toggleAmend` (palette, Git menu).

### B32-P3 PROBLEM (S) Focus after toasts goes to the editor
Repro: Problems panel focused, Focus Notifications, Escape until the stack is empty: focus is in the editor, Down moves the editor caret. Same pattern as B32-B2: `refocus` knows only the editor. Fix: remember the previous focus tag (shared helper with B32-B2).

### B32-P4 PROBLEM (S) Polish palette: loose English matches
Probe PL ">run": rows "Uruchom testy" (10), "Szukanie: wyrazenie regularne" (8, English "Find: regular expression" contains r-u-n as a subsequence), "Pomoc: procedury do gier" (-8, negative score). ">build" lists "Eksportuj utwor trackera i zbuduj" (16) before "Zbuduj" (29) because both are in one band and the first is enabled. Titles in the window language ("zapisz", "otworz", "cofnij", "pomoc") are fine. Fix: drop alt (English) matches below a minimum score, or allow the English title only as a prefix or word match. Test: ">run" in PL has no regex row.

## Not checked

- Dialog Tab rings: only the existing tests (TestEveryDialogButtonIsInTheRing) were relied on, not rerun.
- 200 % scale outside the tile/map editor.
- Themes on new controls (history note, help panel focus ring); only the bars mark code was read.
- Windows/Linux key names in tooltips and menus (by code).
- Right click and mouse paths in the Problems panel beyond reading the code (right click does nothing in the panel).
- Real missing-start build was probed (one row, quick fix menu offers "Add *= $c000 at the top" from the editor); the fix was not applied from the panel.
- Edit menu undo state: only the git message box case (Ctrl+Z there undoes the box text while the menu shows the document's undo state; harmless).
