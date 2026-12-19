# Audit 19, area B: re-check of audit 18 and the 600 px sweep of the unchecked panels (f27-int)

Status: complete (see Not checked).

Method: branch f35-audit-b from f27-int (7d75becc). Built throwaway probes (deleted before the commit) at 600x760, EN and PL, light and dark, with `textClipSpy` armed, and took shots, which were looked at: status tooltip, Examples, Local history with 3 versions, text screen and tile/map editors with data, Insert Snippet with 62 user snippets, Manage Macros with 40 macros, X-ray and Flow with data, Music panel with a tune, Open Settings / Open Tools toasts. The existing f34 tests were run (green). Only docs/audit/audit19-area-b.md is added.

## Key findings (read first)

Totals: BUG 0, PROBLEM 3, PROPOSAL 3.

1. Audit 18 B: all nine layout items FIXED; B18-P5 (raw keys) PARTLY fixed, one raw key left. Regressed: none.
2. B19-P1: the Ultimate address and password cannot be set from the UI at all; the only way is to edit settings.toml by hand.
3. B19-P2: a toast action ("Open Settings") opens a second dialog over an open one.
4. B19-P3: the Tools window cuts the long MEGA65 ROM explanation with an ellipsis and shows a raw key.
5. Snippets with many entries, Manage Macros with entries, X-ray, Flow, Music: no overlap or wrong state.

## Re-check of audit 18

- B18-P1 tooltip of a cut status message: FIXED. EN and PL shots at 600: the tooltip wraps into two lines inside the window.
- B18-P2 Examples Topic dropdown: FIXED. The Topic dropdown wraps to a second row inside the dialog (EN, PL, light, dark).
- B18-P3 Examples README and Run note: FIXED. The README wraps by measured width; the Run note is whole, above the buttons (EN dark, PL light). `textClipSpy` reports no prose.
- B18-P4 text screen hint: FIXED. PL dark shot with no font: "Brak zestawu znaków: wybierz czcionkę albo otwórz zestaw znaków." wraps in three lines.
- B18-P5 raw keys in messages: PARTLY. `status_mega65_openroms`, `ultimate_err_password` and `ultimate_err_no_address` are plain and have an Open Settings/Open Tools toast. Not fixed: `ultimate_err_timeout` still says "(ultimate.timeout_seconds)" (see B19-N1).
- B18-N1 local history list: FIXED. PL shot: "Zapis 2,6 KB" and every row whole.
- B18-N2 tile/map captions: FIXED. "Znak $0003 z 12, użyty 1x / 450 B, zn. 9/12, kaf. 1/6" wraps under the preview.
- B18-N3 Profile long name: FIXED (test `TestProfileLongNameEndsWithEllipsis`, name ends with an ellipsis; not looked at in a shot).
- B18-N4 action buttons: FIXED. Toast actions open Settings at the "Settings file" row (shot) and Tools at the MEGA65 ROM entry (shot, selected row).
- One modal at a time: PARTLY. `runCommand` is refused while a dialog is open (test), but a toast action is not (B19-P2).
- Regressed: none.

## New items

### B19-P1 PROBLEM (M) The Ultimate address and password have no place in the UI
Settings has no Ultimate row. The toolbar target selector and Build > Ultimate offer the Ultimate, but its address (`ultimate.host`) and password exist only in settings.toml. "No Ultimate address is set" gives an "Open Settings" toast that selects the row "Settings file: Open settings.toml in the editor"; the user must then edit TOML by hand, and write the password in plain text (it moves to the keychain afterwards). ux-principles 1.1 (a feature is not done when it only exists in a file), 2.5, 3.3 (the obvious next step). The TeensyROM port and 1541 drive number do have rows. Fix: add "Ultimate address" and "Ultimate password" rows (the password stored straight to the keychain, never shown) beside "Test TeensyROM connection", plus a "Test Ultimate connection" row.

### B19-P2 PROBLEM (S) A toast action opens Settings or Tools over an open dialog
With Examples open, the toast "Open Settings" action opened Settings on top of it: both dialogs are open (shot: Settings over the Examples dialog, the toast button drawn above the dialog). The action was called directly in the probe; the toast is drawn over the dialog, so a click reaches it. ux-principles 3.3 and 6.2 (one dialog at a time, focus returns). Fix: the toast actions close the open dialog first (or the toast is held while a dialog is open).

### B19-P3 PROBLEM (S) Tools window: long explanation cut and a raw key at 600 px
For MEGA65 ROM the description ends "...which run C64-mode programs only: BASIC 65 programs and…" with an ellipsis; the part that says a real ROM is needed is lost. The line above it reads "Key in the settings file: images.mega65_rom". ux-principles 5.3 (text wraps) and 2.5. Fix: scroll or wrap the full description; hide the key line or say "Set in this window".

### B19-N1 PROPOSAL `ultimate_err_timeout` shows "ultimate.timeout_seconds"
en.toml:980, PL too. Say "check the network and the address in Settings".

### B19-N2 PROPOSAL Music panel hint row is cut at 600 px
"Wolne miejsce zaczyna się od strony $08: naciśnij R, aby przenieść programem sid…" ends with an ellipsis; the tool name is lost. Allowed for a monospaced row, but a wrapped hint would keep the instruction.

### B19-N3 PROPOSAL Pickers show 12 rows with no sign of more
Insert Snippet with 62 snippets and Manage Macros with 40 show 12 rows and no scroll bar or count. Scrolling not tried.

## Checked, no issue

At 600x760, EN and PL, light and dark, with `textClipSpy` and shots:
- Insert Snippet with 62 user snippets and one broken (rows end with an ellipsis, allowed; the status bar shows 1 problem), Manage Macros with 40 macros (PL "2 kroki"), X-ray with a selected cycle (PL dark and light), Flow with a selected node and the timeline lane (PL dark and light; "1 procedura jest poza widokiem" hint), Music tunes and effects tabs (PL dark and light), text screen and tile/map editors with data in dark.

## Not checked

- Dark theme for the whole dock panel set by `textClipSpy` (only the panels above were run in dark; the debug docks, Problems, Bookmarks, Git were not run again in dark).
- Scrolling of the long Insert Snippet and Manage Macros lists; the hover tooltip on a settings row; Profile long name in a shot; X-ray in EN.
- 420 px and 200 % scale; real Tab traversal, screen readers, Windows and Linux rendering.
