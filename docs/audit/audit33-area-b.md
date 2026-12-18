# Audit 33, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f49-audit-b from f27-int (d029a53b).

Method: throwaway tests in the ui headless harness (deleted before the commit), screenshots at 200 % scale (800x630 and 1280x800 dp, dark theme, English), code reading.

## Key findings (read first)

Totals: BUG 0, PROBLEM 4, PROPOSAL 1.

1. B33-P1 PROBLEM: palette ranking lets scattered letters beat an exact word match (">vic": "Command Palette" 28 above "Toggle VICE Sound" 27; ">ram": "Rename Symbol" 19 above "RAM Expansion" 26 because the exact rows are disabled and the band is 16 wide).
2. B33-P2 PROBLEM: palMinScore 9 is too low for 3-letter queries that match nothing: PL ">dap" lists 38 rows of scattered letters, EN ">lsp" lists "Undo Last Step".
3. B33-P3 PROBLEM: menu bar dropdowns (F10, Alt, top menu by key) lose the previous focus: after Escape the keyboard is in the editor, not in the Problems panel or list that had it (closeMenus drops `prev` when `!m.ctx`; openTopMenu and focusMenuBar never record it).
4. B33-P4 PROBLEM: on the Git Branches, History, Tags, Stash and Submodules tabs Tab and Shift+Tab are consumed by the list and do nothing (focus stays in the list; Escape is the only way out).
5. B33-R1 PROPOSAL: the Problems panel has no context menu and no copy (right click only focuses; no Ctrl+C filter). Offer Copy message, Quick fix, Explain, Open.
6. 200 % scale (main window, palette, help panel, find bar, settings, toasts, Problems, Git panel, history panel at 800 dp and 1280 dp wide): no clipping, overlap or overflow seen. Windows/Linux key names: no Ctrl+Alt binding and no duplicate shown key in any preset (vscode, jetbrains), by code.
7. Audit 32 B re-check: all FIXED, none regressed (the five f48b tests pass).

## Items

### B33-P1 PROBLEM (M) Exact word matches rank below scattered letters
Repro: palette, ">vic" (EN). Row 1 "Command Palette..." (28, match text "View Command Palette": v, i, c scattered), row 2 "Toggle VICE Sound" (27). ">ram": enabled "Rename Symbol" (19) and "Programmer's Calculator" (18) come before the exact "RAM Expansion: none" (26, disabled, same score band of 16). ">rom": "Record Macro" (18) before "Send to TeensyROM" (27, disabled). Cause: `ide.Fuzzy` scoring does not make a whole-word or word-prefix hit dominate, and `palBand` = 16 puts 18 and 27 in one band, then enabled first. Fix: add a bonus (or a band) for a contiguous or word-start match, and make the band narrower than the gap between a loose and an exact match. Test: ">vic" first row is a VICE command; ">ram" lists RAM Expansion before Rename Symbol.

### B33-P2 PROBLEM (S) palMinScore lets noise through
It hides nothing legitimate: all 1806 EN and 1932 PL queries made of the first 3 letters or the whole of each title word found their command (0 missing). Acronyms of 3 or more words found 226 of 238 (EN) and 237 of 259 (PL); misses are long or odd ("pzl" for "Profiluj (zeruje liczniki)", "udk"). But the threshold is too weak at the other end: PL ">dap" lists 38 rows, ">wav" lists "Wlacz/wylacz dzwiek VICE" (11), EN ">lsp" lists 3 rows, so a query with no real match shows wrong rows instead of "no match". Fix: for 3 to 4 letters require a contiguous or word-start match, or raise the minimum to about 15. Test: ">lsp" and PL ">dap" have no rows; ">sid", ">prg", ">irq", ">fli" keep theirs.

### B33-P3 PROBLEM (S) Menu bar dropdowns return focus to the editor
Repro: Problems panel focused (or git list, explorer), F10 or `openTopMenu(i, true)`, Escape: `Focused(&panel)` is false; Enter on an item also leaves the panel. B32 fixed context menus only. ux-principles 6.2. Judgement: Escape should restore, so this is a PROBLEM; when an item is run the command may move focus itself, so restore only on Escape or when the command moves nothing. Fix: in `focusMenuBar` and `openTopMenu` set `m.prev = s.focusNow` (as `openContext` does) and keep it in `closeMenus` for Escape. Test: panel focused, F10, Escape, panel still focused.

### B33-P4 PROBLEM (S) Tab and Shift+Tab are swallowed on non-Changes git tabs
Repro: Git panel, Branches (or any tab but Changes), Tab, Shift+Tab: list stays focused (probe on tabs 1 to 4). gitpanel_view.go filters Tab and Shift+Tab for the list; only the Changes tab sends them to the ring (message box, Amend); History's Tab calls `gitHistTab`. Escape works. ux-principles 6.1. Fix: let Tab leave the list to the next stop (editor) when the tab has no ring.

### B33-R1 PROPOSAL (S) Problems panel: context menu and copy
Right click only focuses the panel (panel.go handles ButtonPrimary only); no Ctrl+C. A user cannot copy an error text for a bug report or a search. A click on a row jumps at once (single click acts; ux-principles 6.3 says click selects, double click acts; kept as is because VS Code does the same, owner may decide). Fix: right click menu (Copy message, Quick fix, Explain), Ctrl+C on the selected row.

## Audit 32 B items re-check

- Panel quick fix uses the selected row (B32-B1): FIXED. Row on line 3 offers "Use 144 (the low byte)", not line 1.
- Focus return after the quick fix menu (B32-B2): FIXED. Escape returns to the panel; Enter does not change the document.
- Focus after the last toast (B32-P3): FIXED. Panel focused, Up moves the selection.
- Git message box ring and Escape (B32-P1): FIXED for Changes (Tab, Shift+Tab, Escape, Amend stop). Other tabs: see B33-P4.
- Amend command (B32-P2, git.toggleAmend): FIXED (command toggles, title in EN and PL).
- PL palette ">run" and ">build" (B32-P4): FIXED (no regex row, no negative score, "Zbuduj" first). Side effect: see B33-P1, P2.
- palMinScore: does not hide a legitimate short or exact match in EN or PL (numbers in B33-P2). Regressed: none.

## Other checks (fine)

- Missing-start fix from the panel: asm file with no `*=`, caret on line 3, panel row selected, Ctrl+. offers "Add *= $c000 at the top"; applying it (Down, Enter) inserts it at the top, the row disappears, the panel keeps the focus. The quick fix menu opens with no row selected (sel -1): Enter alone does nothing until Down (same menu in the editor; minor, not counted).
- Undo with the Find bar or palette focused: Ctrl+Z undoes the field text and leaves the document alone (correct). The Edit menu still shows the document's undo state and its Undo would act on the document (harmless, as in B32).
- Key names by code: `FormatKey` writes Ctrl, Alt, Shift, Meta on Windows and Linux and glyphs on macOS; locale strings hold only the C64 CTRL/Alt hints (petscii_keys_on) and the vim notice (separate mac text); the routines hint uses Alt or Ctrl by `optionTypesOS`. No Ctrl+Alt binding (AltGr on Windows) and no duplicate shown key in vscode or jetbrains presets, mac or not.
- Dialog Tab rings: TestEveryDialogButtonIsInTheRing passes (rerun).

## Not checked

- 200 % scale: only dark theme, English, 800x630 dp and 1280x800 dp (not exactly 800x600); Polish and light themes not rendered; 1280 dp shots of the git and history panels were rendered but not viewed.
- Themes on new controls (history note, help focus ring, Amend stop, bars mark) in all themes: not done beyond reading code (shared tokens); no per-theme contrast probe was written.
- Windows and Linux tooltips and menus were checked through `FormatKey` and code, not by running with another GOOS.
- Problems panel mouse paths (click row, double click, right click) read from code only; no pointer probe.
