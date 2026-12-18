# Audit 28, area B: re-check of audit 27 B, keyboard drawing and Tab ring, sweep of import page, tool dialogs, toasts (f27-int)

Status: complete (see Not checked).

Method: branch f44-audit-b from f27-int (0dee6ee4). Throwaway probes (deleted before the commit) in the gfxed and ui test harnesses. Graphics editors (charset hires and multi, sprites, bitmap hires and multi, AFLI, IFLI, NUFLI, text screen, tile/map): Tab walk, Space, Escape, Cmd+Z mid stroke, Enter on every ring stop. Toasts of four kinds over three tool dialogs at 420, 600, 800 and 600x700. Import page with a loaded picture (keys, 420x600 and 600x480, EN and PL, shots looked at). Encyclopedia at 420x600 and 600x480, EN and PL (shots). Settings at 420, 600, 800 px and at 200 % scale (600x400 dp), text clip spy. Status bar cursor text at 420 and 600 PL/EN (shot). Code read: kbd.go, ring.go, layout.go key loop, toast.go, shell.go canStep/editStep.

## Key findings (read first)

Totals: BUG 1, PROBLEM 4, PROPOSAL 3.

1. Audit 27 B: B27-P1 FIXED, B27-N1 FIXED (defects B28-B1, B28-N1), B27-N2 FIXED (defects B28-P2, B28-P3, B28-N2), B27-N3 PARTLY FIXED (plain notes wait; toasts with actions, warnings and errors still cover the dialog, B28-P1), B27-N4 FIXED for the tool dialogs, B27-N5 not re-checked. Regressed: none.
2. B28-B1 BUG: Escape during a keyboard or mouse stroke is swallowed, so a Space-held shape cannot be cancelled and commits on release.
3. B28-P1 PROBLEM: at 480 px high error, warning and action toasts still sit over the tool dialog buttons.
4. B28-P2 PROBLEM: Tab to a ring stop below the fold of the properties panel shows no focus and does not scroll (Live button, tile tools at 600 px).
5. B28-P3 PROBLEM: Enter on the Multicolour toggle of a charset leaves the ring on a stop that no longer exists: no focus, no cursor, keys dead until Shift+Tab.
6. B28-P4 PROBLEM: the Import picture page (after a picture is loaded) has no keyboard at all: no Tab, no Enter, and Escape does nothing (the list stage handles Escape).
7. B28-N1 PROPOSAL: the tile/map map cannot be edited from the keyboard.
8. B28-N2 PROPOSAL: the ring has 46 to 79 stops, so Tab out of the editor takes about 50 presses.
9. B28-N3 PROPOSAL: Settings label "Address and cycles in the gutter (hidden when the window is narrow)" is cut in EN at every width up to 800 px.

## Re-check of audit 27

- B27-P1 (Space in Settings search): FIXED. `TestSettingsSearchSpaceIsText` is in; Space with a query is text only.
- B27-N1 (no keyboard drawing): FIXED. Arrows, Shift+arrows, Home/End/PgUp/PgDn move a pixel cursor; Space draws on charset, sprites, bitmap, text screen, NUFLI and the tile character canvas (undo depth 0 to 1); AFLI and IFLI refuse with the bug-column message, as the mouse does. One Space stroke is one undo step; key repeat of Space adds no step; Cmd+Z mid stroke is ignored; a mouse stroke during Space adds no step. The status bar shows "Pixel 0,0  cell 0,0" (PL "Piksel 0,0  komórka 0,0") and fits at 420 px. The cursor is two rings outside the pixel; the theme contrast test is in. Defects: B28-B1, B28-N1.
- B27-N2 (controls with no key): FIXED. Tab reaches every control; no keyboard trap in any of 10 editor kinds (forward and back, both ends leave the editor). Seven `gfx.*` commands exist, gated by `cmdState`, in the Tools menu. Defects: B28-P2, B28-P3, B28-N2.
- B27-N3 (toast over tool dialog buttons at 480 px): PARTLY FIXED. A hint or plain info note now waits (`hidden`). Toasts with an action, warning or error stay: B28-P1.
- B27-N4 (cut labels): FIXED in the eight tool dialogs at 600 px (`TestToolDialogLabelsNotCutAt600` green). A similar cut remains in Settings: B28-N3.

## New items

### B28-B1 BUG (S) Escape during a stroke is swallowed
Focus the canvas, pick the Line tool (L), hold Space, press Right, press Escape, release Space. Expected (kbd.go `kbdCancel`: "a shape is dropped"): nothing drawn. Actual: `drawing` stays true after Escape and the release commits the line (glyph c0 00 ..., undo depth 1). Cause: `plainKey` (keys.go) returns true for every key while `e.drawing`, so the Escape case in `handleKeys` is never reached. The same holds for mouse strokes. ux-principles 6.1 (Escape cancels). Fix: handle Escape before `plainKey`, or let it through while drawing. Add a test.

### B28-P1 PROBLEM (S) Action, warning and error toasts cover the tool dialog buttons at 480 px
At 600x480 (also 420 and 800) with the Table, Scroller or Text dialog open, a toast with an action ("Open Tools"), a warning or an error is placed at about y 274-444 while the dialog ends at y 378-422: it overlaps the dialog box including its Copy and Close buttons (27 of 27 combinations overlap, `hidden` false). Only plain notes wait. At 600x700 there is no overlap. ux-principles 5.3. Fix: place these toasts above the dialog or shrink them to one line while a full-height dialog is open. Not a BUG: Escape and the keyboard still reach the dialog.

### B28-P2 PROBLEM (S) Tab to a control below the fold shows no focus
The properties panel scrolls only with the mouse wheel (`propScroll`). At a window height of 600 px or less the Live button (sprites, charset, text screen) is below the fold; at 600x480 eight tile/map stops (shift buttons, map tools) are not drawn at all. Tab reaches them: the ring is on a hidden control and `propScroll` stays 0. ux-principles 6.2 (focus visible). Fix: when the ring moves, scroll the panel so the stop is in view.

### B28-P3 PROBLEM (S) Ring index goes stale when the control list shrinks
Charset in multicolour: Tab to the Multicolour toggle (`cmc`, stop 47 of 49) and press Enter. The list shrinks to 47 stops, `ring` stays 47: no focus drawn, pixel cursor hidden (`ring >= 0`), Space and arrows do nothing, and the toggle cannot be pressed back. Only Shift+Tab recovers. Found by pressing Enter on every stop of seven editor kinds; only this stop shows it. ux-principles 6.2. Fix: clamp `e.ring` to `len(ringList)-1` when the list is rebuilt in `Layout`.

### B28-P4 PROBLEM (M) Import picture page has no keyboard
Tools > Import Picture, choose a picture: the page with Convert to, Palette, Dither, Fit, Background, Apply and Cancel is mouse only. Probe: Tab x3, Enter, Escape: the page stays, nothing applied. In the list stage (before a picture is loaded) Escape closes it (`layoutImportList`), so the later stage is inconsistent. Buttons use `pressArea` (pointer only). ux-principles 6.1 (Enter confirms, Escape cancels, Tab moves). Fix: Escape cancels; a Tab ring over the button rows with Enter/Space; Enter applies. The layout is fine at 420x600 and 600x480, EN and PL (no cut text, rows wrap; the preview shrinks to about 90 px at 480 high).

### B28-N1 PROPOSAL (M) The tile/map map cannot be edited from the keyboard
After the map is clicked, arrows scroll the map and `[ ] , .` pick tile and character, but nothing places a tile (Space does nothing, `canvasKeys` is false). Without a click the keyboard draws only on the character canvas. ux-principles 6.1; this is the largest remaining gap. Fix: a map cursor (arrows, Space paints with the map tool, Shift+arrows select).

### B28-N2 PROPOSAL (M) 46 to 79 Tab stops per editor
Sprites 54, charset 47, text screen 49, tile/map 79; the 16 swatches and 8 tools are each a stop. Leaving forward takes about 50 Tab presses (Shift+Tab from the canvas leaves at once). Not a trap, so not counted as a problem. Fix: one stop per group with arrows inside (swatches, tools, shift buttons), or a key that jumps out.

### B28-N3 PROPOSAL (S) Settings label cut in English
"Address and cycles in the gutter (hidden when the window is narrow)" ends with an ellipsis at 600 and 800 px and at 200 % scale (PL fits from 600 px). The bracketed hint is lost. Fix: a shorter label with the bracket as a hint line.

## Checked, no issue

- Pixel cursor and status text at 420 and 600 px, EN and PL (shot): fit, no overlap. The cursor hides when the ring leaves the canvas.
- Edit > Undo and Redo: `canStep` and `editStep` cover text, hex, disk, graphics and Effects; keyboard strokes are normal undo steps.
- Encyclopedia at 420x600 and 600x480, EN and PL (shots): list titles end with an ellipsis, the reading pane is readable, no overlap.
- Settings at 200 % scale (600x400 dp): layout fits, Close visible, only B28-N3 cut.
- A mouse click on the canvas resets the ring to the canvas.

## Not checked

- B27-N5 (Effects footer undo hint), light-theme shots, Windows and Linux key names, a real window (all keys were synthetic events), the macOS native menu, the multiplexer panel, import options beyond the page layout.
