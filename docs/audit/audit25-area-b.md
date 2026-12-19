# Audit 25, area B: re-check of audit 24 B (find bar ring, empty-list buttons) and a regression sweep after four rounds (f27-int)

Status: complete (see Not checked).

Method: branch f41-audit-b from f27-int. Throwaway probes (deleted before the commit) in the test harness with real key events (Tab, Shift+Tab, Return, Escape, Ctrl/Cmd+S, typed text), a temp settings folder, EN and PL, light (pagezero-light) and dark (pagezero-dark), 600x700 (700x700 for the first-run flow). Shots looked at (find bar with replace in 4 theme/language combinations, Tools, Examples and Routines with no match in 4 combinations, first-run welcome, Examples, after Run with and without VICE in EN and PL, combined save question in EN and PL, command palette, quick open, Problems, Settings before and after a live language and theme change, Git panel at 600 px on the Changes and Tags tabs in EN and PL).

## Key findings (read first)

Totals: BUG 0, PROBLEM 1, PROPOSAL 0.

1. Audit 24 B: B24-P1 FIXED, B24-P2 FIXED, B24-P3 FIXED. Regressed: none.
2. B25-P1 PROBLEM: the find bar at 600 px in Polish cuts the "Zachowaj wielkość" button at the window edge before the first search.
3. The regression sweep (first-run flow, palette, quick open, Problems, Git panel, Settings live change, combined save question, focus after Escape, toasts) found no other failure.

## Re-check of audit 24

- B24-P1 (find bar has no keyboard path to the replace field, the file filter or Replace in Files): FIXED. Find in Files with Replace (`openFind(true, true)`), 600x700, EN and PL, light and dark: Tab walks find, Aa, W, .*, Find, Close, file filter, replace field, then the last button, and wraps to find; Shift+Tab goes back. The find, filter and replace fields hold the keyboard (typed "QQ" landed only in the replace field, the find field kept "rts"); the buttons take the ring (Enter presses them). Replace in Files by keyboard: search, Tab to the replace field, typed "cli", Tab to Replace All, Enter: the question appears (EN and PL); Enter on its default replaced the text in the open file ("start       sei" became "start       cli") and the status said "Replaced 1 match in 1 file" / "Zamieniono 1 trafienie w 1 pliku". Tab then Enter on the question reached Cancel and changed nothing (right). Escape closes the bar. The result list preview shows the old replacement for 250 ms after typing (the re-search delay), then follows.
- B24-P2 (Tools with a filter that matches nothing): FIXED. "zzzqq" in the filter: no text overprinted, the detail pane is empty, Install, Locate and Open Homepage are gone, only Check Again stays (shots EN light, PL dark). Tab ring: filter and Check Again only (2 stops).
- B24-P3 (Examples with no match): FIXED. "zzzqq": "No example matches." / "Żaden przykład nie pasuje.", the right pane is empty, Show source, Open as Project and Run are drawn dimmed (shot PL light), and the ring has 5 stops (search, Machine, Language, Topic, Close). Wraps after 5 Tabs.
- Routines (same rule): with no match, Show code, Add as File and Insert at Cursor are dimmed, the zero page field is gone, ring has 3 stops (search, Syntax, Close).
- Escape: closes find bar, Examples, Tools and Routines after Tab walks.

## New items

### B25-P1 PROBLEM (S) Find bar in Polish at 600 px: "Zachowaj wielkość" is cut at the window edge
Open Find in Files with Replace (Ctrl+Shift+H or the menu) in Polish at 600 px and do not search yet. The replace row shows "Zamień wszystko…" and "Zachowaj wiel" with the rest of the label outside the window (shots, light and dark). The button is a Tab stop and works, but its label cannot be read. After a search the row lays out narrower (the count text takes room) and the label fits, so the width is computed differently without results. English ("Keep case") fits. ux-principles 2 (Polish UI is first class), 5.1. Fix: size the fields in the no-results state the same way as with results, or let the row wrap.

## Fresh sweep for regressions (focus owner restore, dialog ring, toasts clear of dialogs, settings writer)

- First run, empty HOME (no folder, fresh config dir), EN dark and PL light: the welcome page shows New Project, Open Folder, Open File, Try an Example, Tutorial, with the primary button ringed and "No project" in the status bar. Try an Example lists 27 examples; Run on "raster-bar" builds in a temp folder. Without VICE: status says the emulator is not set up with the Tools path, a banner "The VICE emulator was not found" with "Install or Locate…" appears, nothing is launched, the example is open in an editor tab. With VICE: "Building main…", then "Running in VICE" / "Działa w VICE", the toolbar adds Stop and Reload. No failure.
- Command palette (Cmd+Shift+P path) and quick open: open ringed in the field, list, footer hint, Escape closes; typed text goes to the field. No failure. (The harness text event inserted at position 0 of the palette field, so "fol>" is a harness artefact, not reported.)
- Problems panel: "No problems", counts, Tests only; toast does not cover it. No failure.
- Settings, live change: Language and Theme changed while the dialog is open: dialog texts, menu bar and status bar switch at once, no stale text, in EN to PL and PL to EN with a theme change to Nord. The writer wrote `[ui] language` and `theme` to the temp settings file once per change; Escape closes the dialog.
- Git panel at 600 px (Changes and Tags tabs, EN and PL, light and dark): tabs, buttons and the commit message area do not overlap or cut a label.
- Combined save question (read-only file with an Undo past a reload: two reasons): one question "Save main.asm?" / "Zapisać main.asm?" with both lines, default on Cancel, ring on the buttons, Escape closes, EN and PL, light and dark. No failure.
- Toasts: the hint toast stays below Examples, Tools, Routines and Settings, never over the dialog buttons, at 600x700.
- Focus after Escape from Tools, Examples, Settings and the question: typed text goes to the editor again.

## Checked, no issue

- Ring outline visible in light and dark at 600x700 on dialog buttons and on the Language filter of Examples.
- Polish labels fit in Examples, Tools, Routines and the Git panel at 600 px.

## Not checked

- Git commit message field with the "Save N files before commit?" question (needs a real commit flow in the harness).
- Windows and Linux key names, screen readers, 200 % scale, 420 px width.
- A real VICE run (the launch is faked); the real first-run on an empty HOME of the packaged app (the harness uses a temp config folder).
- Table, gradient and calculator dialogs by hand; Settings Tab walk.
