# Audit 31, area B: re-check of audit 30 B, palette ranking, history panel, help page, tile/map bars (f27-int)

Status: partial (see Not checked). Branch f47-audit-b from f27-int (dcd54c6e).

Method: throwaway probes (deleted before the commit) in the ui and gfxed harnesses: palette queries in EN and PL with the ranking scores; tile/map editor at 600x480, 420x600, 800x480 (1x) and 1200x960, 840x1200 (2x), EN and PL, with a full Tab walk checking that every stop is inside the window or the bars view; border contrast per theme; history panel with a binary version at 420x600, 600x480, 800x600 EN and PL (clip spy, shots looked at); F1 page of `inc` at 600x480 and 420x600 EN and PL (shots looked at, scrolled to the end); code read of Insert example, Problems merge and quick fix.

## Key findings (read first)

Totals: BUG 0, PROBLEM 2, PROPOSAL 3.

1. Audit 30 B: B30-P1 FIXED, B30-P2 FIXED (Save As and Restore work; the explaining text is cut, B31-P1), B30-N1 FIXED, B30-N2 FIXED, B30-N3 FIXED (tooltips by code). Regressed: none.
2. B31-P1 PROBLEM: in the history panel the sentence that explains a binary version (and tells about Restore and Save As) is one line with an ellipsis, at 420, 600 and 800 px.
3. B31-P2 PROBLEM: the scroll mark of the tile/map bars is drawn in the border colour, 3 dp wide: contrast 1.3 to 1.9 against the surfaces in all seven themes. Other scroll marks use TextSecondary.
4. B31-N1 PROPOSAL: the palette puts a weak enabled match above disabled exact matches.
5. B31-N2 PROPOSAL: the help panel's Insert example and Encyclopedia buttons are mouse only inside the panel (the command exists in the Help menu and palette).
6. B31-N3 PROPOSAL: the keywords of Exit are "quit close leave"; ">close" lists Exit above "Close Editor Group". English keywords are not found in the Polish UI (">settings", ">close" give nothing).

## Re-check of audit 30

- B30-P1 (tile/map map had no room at 480 px): FIXED. Map is 223x222 at 600x480 (EN and PL), 256x222 at 800x480, 133x222 at 420x600, 361x475 at 1200x960 (2x). Tab walk over 80 stops in all ten cases: no stop outside the window or the bars view. Bars scroll with wheel and ring.
- B30-P2 (binary version not recoverable): FIXED. Save As and Restore are on for a binary version, Compare and Copy off with a reason ("this version is a copy of a file that is not text", PL too). Restore asks first (Cancel is the default) and keeps the current file first. Command is in File > Local History and in the palette. Tests pass by name `TestHistorySaveBinaryVersionAs`, `TestHistoryRestoreBinaryVersion` (not rerun).
- B30-N1 (quit, preferences): FIXED in EN (">quit", ">preferences", ">options", ">config" find one row).
- B30-N2 (Polish folding): FIXED. "przelacz" and "przełącz" give the same 11 rows; "pamiec" equals "pamięć" with exact words ranked first by score.
- B30-N3 (stepper hint): FIXED by code (`gfx_step_tip`, `gfx_step_tip_group` on the arrow buttons, only when enabled).

## New items

### B31-P1 PROBLEM (S) History panel: the explanation of a binary version is cut
Repro: a binary safety copy selected in Local History. The right area shows "This version is a copy of a file that was not text..." on one line with an ellipsis at 420, 600 and 800 px. The full text ("It cannot be shown, compared or copied. Restore puts it back as the file, and Save As writes it to a file.") is the only place that tells the user what the version can do, and it is never visible; no tooltip. localhist.go line 1080 draws the note with `label` (one line). ux-principles 5.3 (text wraps by measured width) and 3.5. Fix: wrap the note in the diff area (prose rows) or give it a tooltip. Test: no ellipsis on the note at 600x480 EN and PL.

### B31-P2 PROBLEM (S) Tile/map bars: the scroll mark is nearly invisible
Evidence: `layoutTileBars` fills the mark with `colBorder()`; Border against Base is 1.56 (dark), 1.52 (light), 1.44 (Solarized light), 1.90 (C64); against Chrome 1.27 to 2.21. The palette, encyclopedia and settings marks use `TextSecondary` with rounded ends. The user cannot see that the bars scroll at 600x480 (nat 386 px, view about 198 px). ux-principles 5.1, 5.2. Fix: use the shared mark (TextSecondary, rounded). Test: contrast of the mark at least 3 in every theme.

### B31-N1 PROPOSAL (S) Palette: weak enabled rows come before disabled exact rows
PL ">pamięć": scores 53, 52, 51, 51 for the memory rows, 31 for "Pomoc: wstaw przykład w miejscu kursora". The disabled debugger rows (no session) go below the enabled row with 31, so a loose subsequence hit is second. By design (enabled first) but surprising once folding makes more rows match. Fix: keep the enabled-first split only inside a score band, or drop matches under a minimum score.

### B31-N2 PROPOSAL (S) Help panel buttons mouse only
The panel has focus and handles arrows, Home, End and Escape, but Insert example and Encyclopedia fire only on a pointer press (helppanel.go update). Keyboard path exists (Help menu command, palette), so ux-principles 6.1 is met through the command; a hint in the panel or Enter on the panel would make it discoverable. Rendering of the page itself is clear: the example block starts with `* = $c000`, then the code; the example sits below the table and is out of sight in the 10-row panel until scrolled (shot at 600x480). Insert drops the origin line silently when the file has one above the caret; the status says only "Example inserted at the cursor."

### B31-N3 PROPOSAL (S) Palette keywords
"close" is a keyword of Exit and puts it 4th (before Close Editor Group). English keywords exist only in en.toml; in PL, ">settings", ">close", ">leave" give 0 rows (">quit", ">exit", ">options" work because Polish keywords include them). Fix: drop "close" from Exit, add English words to the Polish keywords.

## Checked, no issue

- Help page of `inc` (EN and PL, 420 and 600): origin line in the example, Insert example and Encyclopedia buttons laid out, no cut text. Insert into a file with an origin above the caret strips the second origin (`TestInsertOpcodeExampleOrigin`).
- History panel layout at 420x600, 600x480, 800x600 EN and PL: no clipped label (apart from B31-P1), icon buttons fit.
- Problems merge by code: one entry for a missing start address (the assembler's error; the assistant's warning with the quick fix is hidden from the list). The fix stays reachable with the quick fix command at the caret line (same line as the error); not probed with real rows.

## Not checked (turn limit)

Git panel keyboard, Problems panel with real rows and Ctrl+. by keyboard and mouse from the panel, all themes on new controls except border contrast, Windows and Linux key names in menus and tooltips, toasts beside dialogs, file and symbol search folding (only the shared matcher was probed), dialog Tab rings and focus return, 200% scale outside the tile/map editor, Edit undo state.
