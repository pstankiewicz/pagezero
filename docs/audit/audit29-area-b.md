# Audit 29, area B: re-check of audit 28 B, sweep of dialogs, themes, Reload from Disk, mux panel, import page (f27-int)

Status: complete (see Not checked).

Method: branch f45-audit-b from f27-int (72b14092). Throwaway probes (deleted before the commit) in the ui and gfxed harnesses. Tab walk, Enter on every stop and Escape-in-stroke in 10 editor kinds (charset hires/multi, sprites, bitmap hires/multi, AFLI, IFLI, NUFLI, text screen, tile/map) at 420x600, 600x480, 800x600. 17 dialogs and tool windows at 420x600, 600x480, 800x600, EN and PL, with the text clip spy. Shots (looked at) of table PL and mux in the light theme, scroller in Solarized light, calculator in C64, Examples in Nord, Settings PL. Encyclopedia plus an error toast at 600x480. A sweep of every command in three states for the generic "not available now" reason. Reload from Disk on a deleted file. Import page: list stage, typed path, Tab ring, Enter. Mux panel ring and keys.

## Key findings (read first)

Totals: BUG 0, PROBLEM 1, PROPOSAL 3.

1. Audit 28 B: B28-B1 FIXED, B28-P1 FIXED, B28-P2 FIXED, B28-P3 FIXED, B28-N1 FIXED, B28-N3 FIXED, B28-P4 PARTLY FIXED (ring and Escape exist; see B29-N1, B29-N2), B28-N2 PARTLY FIXED (10 to 14 Tab presses, tile/map still 29; B29-N3). Regressed: none.
2. B29-P1 PROBLEM: in the sprite multiplexer panel a placement and a raster line can be selected only with the mouse.
3. B29-N1 PROPOSAL: the Import picture page has 44 linear Tab stops and Enter does not apply.
4. B29-N2 PROPOSAL: the picture list of the Import window is mouse only (typing a path works).
5. B29-N3 PROPOSAL: tile/map still takes 29 Tab presses to leave (9 steppers are one group each).
6. Light and other themes, narrow dialogs, toast placement, Reload from Disk reasons and the command sweep showed no other failure.

## Re-check of audit 28

- B28-B1 (Escape swallowed in a stroke): FIXED. In all 10 kinds, L, Space, End, Escape leaves `drawing` false; tests `TestEscapeCancelsAShapeMadeWithSpace`, `...Pencil...`, `...MouseShape` and the map rectangle test exist.
- B28-P1 (toasts over tool dialog buttons at 480 px): FIXED. Compact one-line toast beside the dialog; `TestToastKindsClearOfToolDialogsAt480` and keyboard access test are in. Encyclopedia is a bottom panel; toasts stay above it (shot).
- B28-P2 (Tab to a stop below the fold): FIXED. `TestRingScrollsPanelsToTheFocus` covers sprites, charset, screen, tiles at 600 and 800 x 480. I also walked the mux panel at 420x600, 600x480, 800x600: all 63 stops visible.
- B28-P3 (stale ring after Enter): FIXED. Enter on every stop of 10 kinds, then Escape: ring valid and Escape returns to the canvas every time.
- B28-P4 (Import page keyboard): PARTLY FIXED. Tab, Enter, Space and Escape work after a picture is loaded. Open points: B29-N1, B29-N2.
- B28-N1 (map keyboard): FIXED (map is a stop, arrows, Space, Delete, Shift+arrows, Escape drops a rectangle; tests in `fix44b_test.go`).
- B28-N2 (46 to 79 stops): PARTLY FIXED. Tab presses to leave: charset 12, sprites 14, bitmap 11, AFLI/IFLI 11, NUFLI 10, text screen 12, tile/map 29. Judged: fine for the first nine; tile/map is B29-N3.
- B28-N3 (Settings label cut): FIXED (`TestSettingsLabelsWrapNotCut`; shot PL 420 shows the long label wrapping).

## New items

### B29-P1 PROBLEM (M) Multiplexer panel: placements and raster lines are mouse only
Sprites, open the multiplexer panel, Tab to Add (`madd`), Enter three times: 3 placements, the last selected. Up or Down arrow: selection stays. The list and the graph handle only pointer events (mux.go, `MuxSelect`, `MuxSelectLine` called only from pointer Press). So a placement other than the newest cannot be selected, and a line cannot be inspected, from the keyboard. ux-principles 6.1. Fix: make the list and the graph ring stops with arrows (Up/Down on the list, Left/Right on the graph). Ring and layout are otherwise fine at 420, 600, 800 px.

### B29-N1 PROPOSAL (M) Import picture page: 44 flat stops, Enter does not apply
After a picture loads, the ring has 44 stops with no groups (each swatch and option is a stop). Enter at open acts on the first option (a no-op). Apply is reached with Shift+Tab (wraps to Cancel, then Apply). ux-principles 6.1 says Enter confirms. Fix: roving groups per row as in the editors, and Enter outside a button (or Cmd+Enter) applies.

### B29-N2 PROPOSAL (S) Import window list is mouse only
The list stage ("Choose a picture of the project, or type a path below") draws the found pictures with no ring; only Escape is handled. Typing a path and Enter works (probe: image loads). Fix: Down/Up and Enter over the list.

### B29-N3 PROPOSAL (S) Tile/map ring still 29 groups
Groups of the tile/map editor at 600x480: 29, of which 9 are steppers (each its own group so arrows change the value) plus about 10 single-button groups. Not a trap. Fix: one "tile fields" group where Up/Down moves between steppers and Left/Right changes the value.

## Checked, no issue

- 17 dialogs and tool windows, EN and PL, 420, 600, 800 px: the only cut texts are list titles, preview code rows and one-line notes at 420 px (below the 600 dp spec width); Escape closes each. A tool command in a non-sprite tab shows a status message; its menu entry is gated by cmdState.
- Themes: light (PageZero light, Solarized light), C64 and Nord shots of table, scroller, calculator, Examples, mux: readable, focus ring visible, toast readable.
- Reload from Disk: enabled on file tabs, hex, graphics, disk; disabled on Untitled with "Nothing to reload: this tab has no file on disk." (EN, PL); a deleted file gives "Cannot open irq.asm: the file is missing". All commands disabled in three states carry a specific reason (0 of 161 to 166 with the generic text).
- Settings at 420 px PL: values can be cut ("jak w systemie (włą…") below 600 dp; not counted.

## Not checked

Debugger panels at narrow widths, Problems panel, git panel layouts, NUFLI/IFLI chrome shots, Windows and Linux key names, a real window and the macOS native menu, Settings at 200 % scale (covered by audit 28 and its test).
