# Audit 27, area B: re-check of audit 26 B and a sweep of dialogs, Settings, tool dialogs and the graphics editors (f27-int)

Status: complete (see Not checked).

Method: branch f43-audit-b from f27-int (3ee18fa4). Throwaway probes (deleted before the commit) in the test harness with a temp project and settings folder. Dialogs (Settings, Examples, Tools, Routines, New Project, the eight tool dialogs: table, gradient, text, scroller, calculator, sprite pointers, animation table, multiplexer) at 420 and 600 px wide, 700 px high, EN and PL, with a text-clip spy (looked at about 12 shots), and at 600x480 and 600x600 (looked at table, scroller, text, Examples, New Project). Effects editor at 600 and 1280 px, EN and PL, dark and light (looked at 600 PL light and 1280 EN dark). A sweep of about 150 commands (menu, palette and tool commands, no build, run, debug, git or emulator): run the command, press Escape, type a letter, check it reaches the editor. Settings search with real Space key plus text events. Reading of the graphics editor key and focus code. Tests run: `go test ./internal/ui -run 'Unsaved|SFX|SaveAll|FindBarNarrow'` and `./internal/theme`: green.

## Key findings (read first)

Totals: BUG 0, PROBLEM 1, PROPOSAL 5.

1. Audit 26 B: B26-P1 FIXED, B26-P2 FIXED, B26-P3 FIXED, B26-N1 FIXED. Menu Save All names Untitled: FIXED. Regressed: none.
2. B27-P1 PROBLEM: a Settings search with a space in it flips the selected setting.
3. B27-N1 PROPOSAL: pixels cannot be drawn from the keyboard in the graphics editors.
4. B27-N2 PROPOSAL: several graphics editor controls have no key and no command (mouse only).
5. B27-N3 PROPOSAL: in a window under about 560 px high the hint toast covers the buttons of the tool dialogs, and the table preview is gone.
6. B27-N4 PROPOSAL: the long label of the Gradient dialog is cut at 600 px and loses its hint.
7. B27-N5 PROPOSAL: the full Effects footer does not mention undo.
8. The command sweep, Escape and focus return, the dialog layouts at 600 px, the Effects editor and the themes showed no other failure.

## Re-check of audit 26

- B26-P1 (unsaved sound effects are not in the unsaved-work check): FIXED. One registry (`unsaved.go`, `unsavedItems`) now holds documents, graphics tabs, disk images, hex tabs and the effects bank (`sfxWork`); `TestUnsavedRegistry` fails for a new type with a dirty flag that is in neither list. `TestUnsavedSFXAsksAndSaveAllSaves` (quit asks "effects.sfx", Save all writes it), `TestUnsavedSFXDiscardWritesNothing` and `TestUnsavedSFXDroppedOnProjectClose` are green. Not regressed.
- B26-P2 (X deletes an effect, no undo): FIXED. N, D, X, rename and value changes are undo steps (limit 200); Cmd+Z and Cmd+Shift+Z work in the panel (`TestSFXUndoRedoKeys` green). Small note: after undoing every step the title still shows the star (dirty stays true); harmless, not counted.
- B26-P3 (graph caption unreadable on the bars): FIXED. The caption sits on a chip of the panel colour: readable at 1280 EN dark ("frequency") and 600 PL light ("częstotliwość"); `TestSFXGraphCaptionContrast` checks every theme at 4.5:1. The chip hides the first bar column behind it; acceptable.
- B26-N1 (the 600 px Effects footer hides N, D, X, [ ]): FIXED. At 600 px the short hint "N nowy  D kopia  X usuń  [ ] efekt  Z cofnij  S zapisz  G eksport" fits (PL light shot). At 1280 the full hint does not mention Z (undo); see B27-N5 below.
- Menu Save All with an untitled tab: FIXED (`TestSaveAllCmdUntitledAsksSaveAs`, `TestSaveAllCmdCancelStops` green: asks Save as, status "Saved: Untitled", Cancel stops).

## New items

### B27-P1 PROBLEM (S) A Settings search with a space flips the selected setting
Open Settings, type "inlay hints" (or any query with a space). Typing the first letter arms the dialog; the Space key then reaches `settingsActivate` (Space is a toggle key in the key filter) and, at the same time, the space is added to the query as text. Probe: query "inlay", one row selected, Space key press plus text event " ": the query became "inlay " and the row value changed from "on" to "off". The user sees the filter work and does not notice that a setting changed. Caveat: driven with both a key event and a text event queued, as a real keyboard on macOS, Windows and Linux sends them; not tried on a real window. ux-principles 4.1, 6.1. Fix: while the query is not empty, Space is text only (Enter and the arrows still act); with an empty query Space toggles as today. Add a test with both events.

### B27-N1 PROPOSAL (M) Pixels cannot be drawn from the keyboard
In the sprite, charset, bitmap and AFLI editors the only way to put a pixel, line or fill on the canvas is the pointer; the keys select tools (B L R O F S M), colour slots (1-8), flip, zoom, grid, previous/next sprite and undo, and the arrow keys move only in the tile map. ux-principles 6.1 says everything a mouse can do, the keyboard can do. Fix: a drawing cursor (arrows move it, Space or Enter draws with the current tool, Shift+arrows extend a line or a rectangle). Needs an owner decision (a feature, not a defect), hence a proposal.

### B27-N2 PROPOSAL (S) Graphics editor controls with no key and no command
Colour choice for a slot (the 16 swatches), the shift buttons (left, right, up, down), the mode segments (hires/multicolour), the expand flags and similar toggles are mouse only: the tooltips show no key, the palette has no `gfx.*` command for them (`gfx.*` commands are new, import, export, tabs), and the controls take no keyboard focus (no Tab ring in `gfxed`). ux-principles 1.1 (every feature is a command) and 6.1. Fix: commands in the palette ("Graphics: Shift Left", "Graphics: Next Colour", "Graphics: Multicolour") and keys for the most used ones.

### B27-N3 PROPOSAL (S) Short windows: the hint toast covers the tool dialog buttons
At 600x480 the hint toast ("Write some code in the editor...") covers the Copy and Close buttons of the Text, Scroller and Table dialogs, and the Table dialog drops its preview (10 fields leave no room). At 600x600 and 700 everything is clear. The window has no minimum height, so a user can reach this. The toast avoids the dialog box only when there is room. ux-principles 5.3. Fix: place toasts above or beside the dialog, or hide the hint toast while a dialog is open; let the dialog body scroll.

### B27-N4 PROPOSAL (S) Gradient dialog: the first label is cut and loses its hint
At 600 px (EN and PL) the field label "Colours (0-15, names, a-b ramps, presets)" / "Kolory (0-15, nazwy, rampy a-b, presety)" ends with an ellipsis after "a-b ramps" because the label column is 190 dp wide; the part that teaches the input format is the part that is lost. Same for "New file (empty = insert at the cursor)" in the Multiplexer dialog (EN and PL at 600) and, at 420 only, some Settings and Examples rows (420 is below the 600 dp the rules name). ux-principles 5.3 allows an ellipsis for long rows, but here it hides instructions. Fix: put the part in brackets in a hint line under the field, or let the label wrap.

### B27-N5 PROPOSAL (S) The full Effects footer does not mention undo
The footer at 1280 px lists "Up/Down field, Left/Right change, Space play, S save, G export, N new, D copy, X delete, [ ] effect, Tab tunes" but not Cmd+Z / Cmd+Shift+Z, so the new undo is not discoverable (only the 600 px short hint has "Z undo"). ux-principles 1.1. Fix: add "Cmd+Z undo" to `music_hint_sfx`; the short hint can keep "Z".

## Checked, no issue

- Command sweep (about 150 commands without build, run, debug, git or emulator): after the command and Escape, typed text reaches the editor again. Bottom panels (bookmarks, flow, local history, variables map) need three frames before the editor has the keyboard again in the harness (typing in the first two frames is lost); a person cannot type that fast, not reported. Music Add and SID chips ask a strip first; the first Escape closes the strip and the second closes the panel (as in other panels).
- Dialogs at 600x700, EN and PL: Settings, Examples, Tools, Routines, New Project and the eight tool dialogs show no overlap, no cut button and no cut Polish label other than B27-N4. The Examples README preview stays English in the Polish UI by design (titles and summaries are translated, the spec says so).
- Themes: `go test ./internal/theme` (every used pair in every shipped theme) is green; the Effects shots in dark and light are readable.

## Not checked

- NUFLI, IFLI and text screen editors, the Colours dialog and the tile import dialogs (not opened in this audit).
- Encyclopedia at narrow widths; the macOS native menu with a real mouse; Windows and Linux key names; 200 % scale.
- The Settings Space finding was driven with synthetic key and text events, not on a real window.
- Light theme shots of the tool dialogs (dark only; colours come from the shared tokens).
