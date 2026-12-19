# Audit 30, area B: re-check of audit 29 B, sweep of debugger panels, tile/map layout, palette, history panel, native menu (f27-int)

Status: partial (see Not checked).

Method: branch f46-audit-b from f27-int (9c422d30). Throwaway probes (deleted before the commit) in the ui and gfxed harnesses: native menu rows against palette titles in EN; palette queries in EN and PL; all 21 debugger dock panels at 420x600, 600x480, 800x600 in EN and PL with the text clip spy; chrome rectangles (overlap, outside the window, canvas size) of nine editor kinds (NUFLI, IFLI, AFLI, bitmap hires and multi, sprites, tiles, charset, text screen) at the same sizes in EN and PL; tile/map map-area size at six sizes; command reasons for Undo, Redo and friends; code read of the Problems panel, Import page keys and the local history panel.

## Key findings (read first)

Totals: BUG 0, PROBLEM 2, PROPOSAL 3.

1. Audit 29 B: B29-P1 FIXED, B29-N1 FIXED, B29-N2 FIXED, B29-N3 FIXED. Regressed: none.
2. B30-P1 PROBLEM: the tile/map editor at 600x480 leaves the map 16 px high (14 in Polish); the bars above it take 422 of 480 px.
3. B30-P2 PROBLEM: a binary version in local history cannot be recovered from the UI at all.
4. B30-N1 PROPOSAL: the command palette does not match "quit" or "preferences" on macOS.
5. B30-N2 PROPOSAL: the command palette does not ignore Polish diacritics ("przelacz" finds nothing).
6. B30-N3 PROPOSAL: the two stepper schemes (grouped and standalone) are not explained anywhere in the UI.
7. Debugger dock, NUFLI/IFLI chrome, native menu titles, Undo/Redo reasons: no failure.

## Re-check of audit 29

- B29-P1 (multiplexer panel mouse only): FIXED. The list and the graph are ring stops with arrows, Home, End, Enter. `TestMuxListAndGraphFromTheKeyboard` passes.
- B29-N1 (Import page 44 flat stops, Enter does not apply): FIXED. Grouped ring (a row per group), Enter with the ring on no button applies. `TestImportPageKeyboard` and `TestImportPageEnterApplies` pass.
- B29-N2 (picture list mouse only): FIXED. Down from the path field hands the keyboard to the list, and the text "Choose a picture of the project (Down in the path field), or type a path below." makes it discoverable. `TestImportListKeyboard` passes.
- B29-N3 (tile/map 29 groups): FIXED. Steppers share groups (`join`, `softGap`): Up and Down move between controls, Left and Right change the value. Tests in `fix44b_test.go` pass.

## New items

### B30-P1 PROBLEM (M) Tile/map editor: the map has no room at 480 px high
Repro: open a tile/map editor, window 600x480. Probe of `tiles.mapR`: 223x16 px (EN), 223x14 (PL). At 600x600 PL 223x106; at 800x480 256x115. The top bar and the tile bars (`layoutTileBars`) are drawn flat from the top and wrap to several rows, so the body starts at y=442 (EN) or 458 (PL) of 480. The other kinds keep a canvas of 313 to 320 px wide and 319 to 441 px high at 600x480. A map of one or two rows is not usable; the keyboard cursor and Space paint a cell that is hardly visible. ux-principles 5.3 (layouts work from 600 dp) and 6.2. Fix: let the bars scroll or collapse (second bar behind a "more" button) when the body would get under about 200 px, or give the body a minimum and scroll the bars with the ring scroll that already exists. Test: map at least 200 px high at 600x480 EN and PL.

### B30-P2 PROBLEM (M) Binary versions in local history cannot be recovered from the UI
Repro: the file turns binary (outside change or `Overwrite`); the panel lists the safety copy. It shows "This version is a copy of a file that was not text. It cannot be shown, compared or restored here."; `Restore`, `Compare with Current` and `Copy` are off (`historyReason`, localhist.go). The manual (section on binary safety copies) says the same. No "Save copy as", no "Reveal" and no other command takes the bytes out, so the copy that ux-principles 4.5 promises is there cannot be used without digging in the store folder. Fix: add "Save Version As..." (writes the bytes to a path the user picks, never over the project file without a question) for every version, binary or text; add it to the manual. Test: the command is on for a binary version and writes the exact bytes.

### B30-N1 PROPOSAL (S) Palette: "quit" and "preferences" find nothing
Palette ">quit" gives 0 rows, ">preferences" 0 rows (EN). The command is titled "Exit" and "Settings...", while the macOS native menu says "Quit PageZero" and a Mac user thinks "Preferences". ">exit" and ">settings" work. Fix: a small synonym list matched next to the title (quit, preferences, full screen).

### B30-N2 PROPOSAL (S) Palette: Polish letters must be typed exactly
PL palette: "przełącz" 11 rows, "przelacz" 0; "pamięć" 2, "pamiec" 1 unrelated row. Typing without diacritics is common. Fix: fold diacritics (ą ć ę ł ń ó ś ź ż) in the matcher for query and titles.

### B30-N3 PROPOSAL (S) Two stepper schemes, no hint
A standalone stepper takes all four arrows (Up and Right add, Down and Left subtract); a stepper inside a group takes Left and Right only, Up and Down leave it. This is consistent inside each group and tested, but a user who learned "Up adds" on one stepper moves the focus on the next. Judged acceptable: the group edge is visible (the focus ring moves). Fix: one line in the manual keyboard section and in the tooltip of a grouped stepper ("Left and Right change the value").

## Checked, no issue

- Native menu (EN): application menu, Window and Help roles, each command once, key equivalents unique, row titles equal `cmdTitle` except the intended ones (Quit PageZero, "Group: CPU" and panel names in the Panels submenu, by design in `itemTitle`).
- Debugger dock, 21 panels, 420x600, 600x480, 800x600: no cut text at 600 and 800 px. At 420 px only the status line "Reason: breakpoint a.bas:6." is cut (below the 600 dp spec). The Polish pass of the probe is not valid (the status text is built at the stop, in English); not counted.
- Chrome of NUFLI, IFLI, AFLI, bitmap, sprites, charset, text screen at 420x600, 600x480, 800x600, EN and PL: no overlap, no control outside the window, canvas not smaller than 150x100 (tiles aside, B30-P1).
- Undo, Redo, Undo Bulk, Undo Delete, Bookmarks, Local History: each disabled item has a specific reason ("nothing to undo", "nothing to redo", ...). Reload from Disk is on for a file tab.
- Problems panel, code read: Up, Down, PageUp, PageDown, Home, End, Enter, Escape, Cmd+. ; Escape closes and returns the focus to the editor; the header and counts shorten with an ellipsis; the "tests only" toggle has a command. The panel is a capped panel, so a small window closes or squeezes it with a status message.
- Git panel at 600 px, EN and PL: covered by `TestGitPanelNarrowNoOverlapNoCut` (passes by the existing test; not re-probed).

## Not checked

Problems panel with real rows in a probe (clip, 480 px high), Git panel keyboard, Settings and tool dialogs again (audit 29 swept them), all themes shots, 200 % scale, Windows and Linux key names, a real window and the macOS native menu (no app launched), toast placement beside dialogs (audit 29 verified), Focus Notifications.
