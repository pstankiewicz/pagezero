# Audit 34, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f50-audit-b from f27-int (eb8049b5).

Method: throwaway tests in the ui headless harness (deleted before the commit), pointer probes, 200 % screenshots (1600x1260 px = 800x630 dp, Polish, PageZero Light and Solarized Light, viewed), token contrast probes over all 7 themes, code reading for the click sweep.

## Key findings (read first)

Totals: BUG 0, PROBLEM 2, PROPOSAL 2.

1. B34-P1 PROBLEM: coloured text on the selected-row fill is below 4.5:1 in every theme (Problems severity word, git status letters, history). Worst: pagezero-dark Error on selection 2.77.
2. B34-P2 PROBLEM: the shortcut text in the highlighted menu row (TextSecondary on Selection) is 3.08 in pagezero-dark, 4.05 gruvbox-dark, 4.10 c64.
3. B34-R1 PROPOSAL: single click acts in Find in Files results, References, Variables and the debug dock lists (call stack, disassembly, history, profile, coverage). ux-principles 6.3 says click selects, double click or Enter acts.
4. B34-R2 PROPOSAL: Git panel rows only select on click and have no double click action; Enter acts (code read, not probed by pointer).
5. Audit 33 B re-check: all FIXED, none regressed (details below).
6. 200 % scale, Polish, both light themes: no clipping, overlap or overflow seen in main window, palette, help panel, find bar, settings, toasts, Problems (with context menu), local history (binary note wraps).

## Audit 33 B re-check

- Palette ranking (B33-P1): FIXED. EN ">vic" first row "Toggle VICE Sound"; PL ">vic" first row "Maszyna: Commodore VIC-20" (a VIC word match, acceptable), then VICE rows. ">ram" lists RAM Expansion rows first, ">rom" lists TeensyROM rows first (EN and PL).
- Palette noise (B33-P2): FIXED. EN ">lsp" 0 rows, ">dap" 0 rows, PL ">dap" 0 rows (was 38). ">sid" 9 rows, ">prg" 6 (PL 7), ">irq" 1, ">fli" 4, ">hex" 1, ">bp" 3 (PL 4) keep their rows, EN and PL. ">d64" gives 0 rows in EN and PL and ">crt" gives 0 in PL (3 loose acronym rows in EN): same as before the fix (no command title or keyword contains them), so not a regression. See B34-R3 below.
- Menu bar focus return (B33-P3): FIXED. F10 bar then Escape returns to the Problems panel; mouse click on top menus 0 to 2 then Escape returns to the panel; item run: View > Show Toolbar and Build > Rebuild Target leave focus in the panel, items that open dialogs or act on the editor (File > New Project, Edit > Copy, Go > Go to Symbol) move it to the editor, which is right for them. Alt tap path is the same function (focusMenuBar) but altKeys is disabled on darwin, so it was not run.
- Git tabs Tab leaves (B33-P4): FIXED by the f49b test (TestGitTabsLetTabLeave, passes in the suite; not re-probed by hand).
- Problems panel pointer paths (B33-R1): FIXED. Click selects without moving the caret; click row 0 then row 1 does not count as double; double click on the same row jumps (line 3); a third click does not re-jump; Enter on a selected row jumps; right click selects the row and opens "Go to / Quick Fix / Copy Message / Copy All" (Quick Fix only when a fix exists); mouse click on Copy All gives status "Problems copied" and returns focus to the panel; mouse click on Go to jumps; right click in the empty area below the rows opens nothing; Cmd+C status "Message copied". Clipboard text itself not read back.

## Items

### B34-P1 PROBLEM (S) Coloured text on the selection fill is under 4.5:1 in every theme
Repro (token probe over theme.All()): the Problems panel draws the severity word with Editor.Kinds[Error], [Label], [Keyword] on Editor.Selection (panel.go, rows loop); the git panel draws status letters (gitCodeColour: Error, Symbol, Changed) and Symbol/OK/Info on tok().Selection. Selection equals Editor.Selection. Measured Error on selection: pagezero-dark 2.77, gruvbox-dark 3.09, c64 3.47, nord 3.91, pagezero-light 3.99, solarized-dark 4.26, solarized-light 4.47. Info/Keyword on selection: pagezero-dark 3.01, c64 3.29, pagezero-light 3.76. Git letters D and U: pagezero-dark 2.77, M 3.59. On the plain background every pair passes (4.94 and up). The word itself ("error", "warning") is also shown, so it is not colour-only, but ux-principles 5.2 asks for contrast on every used pair in every theme. Fix: for the selected row draw the tint through `ensure(colour, AABody, ..., selection)` (the helper in theme) or fall back to the plain text colour. Test: contrast of each row colour against the fill it is drawn on, all themes, at least 4.5 (3 for bold single letters if the owner accepts it).

### B34-P2 PROBLEM (S) Menu shortcut text on the highlighted row
menu.go draws the shortcut with TextSecondary (line ~1423) on the Selection fill of the hot row: pagezero-dark 3.08, gruvbox-dark 4.05, c64 4.10 (others pass). Fix: use Text, or a secondary colour ensured against Selection, on the hot row. Same probe also shows TextSecondary on Editor.Selection under 4.5 in those themes (the unfocused dimmed list fill in pagezero-dark: 4.33).

### B34-R1 PROPOSAL (M) Lists that act on a single click
Judged against ux-principles 6.3 (read from code; single pointer probes only for Problems):
- File explorer (explorer.go, Press then expActivate): opens the file or toggles the folder on one click. Intentional convention (VS Code style preview); keep, but state it in the principles.
- Command palette rows, start screen recent projects, tutorial cards, Routines window rows: click runs or opens. Intentional (menu or card-like, not a selectable list); keep.
- Find in Files results (findfiles.go: Press sets sel and jumpToHit): single click jumps. Same as VS Code search; keep by convention or move to double click.
- References panel (refspanel.go: Press sets sel and activated): single click jumps. Inconsistent with Problems (now double click) and Bookmarks, Local history, Disk entries (double click). Candidate to align.
- Variables panel (vars_panel.go: Press sets sel and jump): single click jumps. Candidate to align.
- Debug dock rows (dock_panels.go, dock_history.go, profile.go, coverage.go via pp.zone: showSource or gotoDisasm on one click; call stack, disassembly lines, history, profile and coverage rows): single click acts. Disassembly and memory views are more like a viewer than a list; call stack, history, profile and coverage rows are lists. Candidate to align.
- Already select-on-click, act on double click or Enter: Problems, Bookmarks, Local history, Disk image entries.
Suggested fix: one shared row helper with double click detection (bookmarks, localhist and panel each have their own copy of lastRow/lastClick) and use it in References, Variables and the debug lists; keep Find in Files and the explorer as documented exceptions. Size M because of the debug docks and their tests.

### B34-R2 PROPOSAL (S) Git panel rows have no double click
Changes, Branches, History, Tags, Stash and Submodules rows select on click (gitpanel_view.go zone(... gp.sel = idx)); the action is Enter or a button. A mouse user gets no double click shortcut (for example double click on a Changes row to open its diff, on a branch to check it out). Not probed by pointer. Fix: double click acts as Enter.

### B34-R3 PROPOSAL (S) Palette ">d64" and ">crt" find nothing
No command title or keyword contains "d64" or "crt", so a C64 user typing them gets nothing (as before audit 33). Add English keywords (like kw_file_exit) to the disk and cartridge commands (New Disk Image, Write Disk to 1541, cartridge build/send). Not counted in the totals.

## Contrast and theme probes (all 7 themes)

New controls, token level: history note (TextSecondary on Base and Editor.Background), help panel focus ring and Amend stop (Focus on Base, Chrome, Raised, Overlay, Editor.Background, 3:1), Problems context menu (Text on Overlay, 4.5), menu hot row (Text on Selection): all pass in all 7 themes. Failures are only those in B34-P1 and B34-P2. Non-text note: solarized-light Border on Base is 1.44 (under the 1.5 I probed with, a divider only; not counted).

## 200 % screenshots (Polish, 800x630 dp)

Viewed: PageZero Light main, palette ">vic", help panel, find bar, settings, toasts; both themes Problems with the context menu; Solarized Light local history with the binary note. No clipping, overlap or overflow. Observations only: the palette disabled-reason column sits close to the title in "Panel debugera: linie VIC" (about 50 px gap at 200 %, no overlap). The Problems context menu opens on top of the clicked row and hides its severity and file columns (normal for a context menu). Solarized Light variants of main, palette, help, find, settings, toasts, Problems and PageZero Light history were rendered but not viewed.

## Not checked

- Alt tap path (altKeys is off on darwin; same focusMenuBar as F10).
- Git panel and git History tab at 200 % in Polish or light themes (the git rig was not rendered in this audit; only the contrast numbers exist); git list double click by pointer.
- Solarized Light screenshots other than Problems and history; 1280 dp wide shots; English at 200 %.
- Windows and Linux key names and tooltips by running with another GOOS.
- Single click behaviour of References, Variables, Find in Files and debug dock rows by pointer probe (code read only).
- Clipboard content of Copy Message and Copy All (only status text).
- Pixel-level contrast of rendered rows (token level only).
