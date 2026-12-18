# Audit 26, area B: re-check of audit 25 B (find bar) and a sweep of the graphics and music editors (f27-int)

Status: complete (see Not checked).

Method: branch f42-audit-b from f27-int. Throwaway probes (deleted before the commit) in the test harness, temp project and settings folder. Find bar: 420, 600 and 800 px wide, 500 px high, EN and PL, dark theme, with and without Replace, with and without Files, before and after a search (48 shots; I looked at the narrowest and the widest critical ones: 420 PL and EN, 600 PL, with Files and Replace, before and after a search). Editors: sprite, charset, bitmap (multicolour), tile/map, AFLI editors, opened as new assets, 600x700 and 1280x700, light and dark, EN and PL (80 shots; looked at sprite, charset, tile/map, bitmap and AFLI at 600 PL light, tile/map and sprite at 1280, 600 PL sprite with the Save as strip). Music panel (Tunes and Effects tabs) at 600 and 1280, light and dark, EN and PL (looked at 600 PL light and 1280 EN dark). Real key events and clicks: click on the canvas, Cmd+Z, Cmd+Shift+Z, Save (Save as strip, Enter), Escape, and in the Effects editor N, X, Shift+Right, Cmd+Z, Escape.

## Key findings (read first)

Totals: BUG 0, PROBLEM 3, PROPOSAL 1.

1. Audit 25 B25-P1: FIXED. Regressed: none.
2. B26-P1 PROBLEM: unsaved sound effects are not part of the unsaved-work check (quit, close project, switch project ask nothing).
3. B26-P2 PROBLEM: X deletes an effect with no question and no undo; Cmd+Z does nothing in the Effects editor.
4. B26-P3 PROBLEM: the graph label ("frequency") is drawn on the blue bars and cannot be read.
5. The graphics editors showed no clipping, overlap or undo failure (see below).

## Re-check of audit 25

- B25-P1 (find bar in Polish at 600 px cuts "Zachowaj wielkość" before the first search): FIXED. 420, 600 and 800 px, EN and PL, with and without Files and Replace, before and after a search: no label is cut, nothing leaves the window, buttons wrap to another row (shots PL 420 Files+Replace before search: "Zamień wszystko…" and "Zachowaj wielkość" side by side on their own row, the status line below; after search the count and the result list). The layout is the same before and after the search, except the count row, which is reserved. The status text ("Wpisz wzorzec i naciśnij Enter, aby przeszukać projekt.", "1 of 1") is readable at 420. Tab order: the ring stops are registered in draw order, which is the reading order after wrapping (find, options, buttons, filter, replace, Replace buttons); `TestFindBarNarrowNoCut` is green and covers the same 24 combinations per language. Result: FIXED, not regressed.

## New items

### B26-P1 PROBLEM (S) Unsaved sound effects are lost without a question on quit, close or project switch
Music, Toggle Sound Effects Editor, change a value or press N: the title shows "Effects (2) *". `unsavedNames()` (tabs.go) lists documents, graphics editors and disk images only, so `askUnsaved` returns an empty list and quit, close project and project switch run at once. Probe: after N, `dirty=true`, `unsavedNames()=[]`. Escape on the panel keeps the edits in memory (reopening shows them with the star), so the loss happens only on leaving the project or the app. ux-principles 4.5 (closing, quitting and switching projects ask). Fix: add the effects bank to `unsavedNames` and to the save-all path (`saveAll`, `saveQuestion`) when `sfx.dirty`.

### B26-P2 PROBLEM (S) X deletes an effect without a question and Cmd+Z does nothing in the Effects editor
In the Effects editor, X removes the selected effect at once (3 effects became 2, shown with `dirty`); N, D and every value change are also not undoable (Cmd+Z left the count at 2). The footer shows "X delete" next to the other keys. The bank is only in memory until S, so a wrong key press loses an effect that took time to tune, with no way back. ux-principles 4.1 (prefer Undo over a question; destructive steps are undoable or ask). Fix: an undo stack for the bank (like the graphics editors) or at least a question or a "Deleted effect3" toast with Undo.

### B26-P3 PROBLEM (S) Effects graph label is unreadable on the first graph
In the Effects tab the first graph (frequency) has its caption drawn over the bars: grey "frequency" on blue (EN dark 1280, PL light 600 "częstotliwość"): the text is nearly invisible, while "pulse width" and "filter cutoff" have their captions on the plain background below the bars. ux-principles 5.2 (text contrast on every used pair, light and dark). Fix: draw the caption above the bars like the other two, or use the on-colour text token on the bar colour.

### B26-N1 PROPOSAL At 600 px the Effects footer hides the keys N, D, X and [ ]
The footer hint row ends with an ellipsis after "G eksport …" (PL) so "N new", "D copy", "X delete" and "[ ]" are not visible; the keys work. Wrapping the hint to a second row or a shorter hint at narrow width would keep them discoverable. ux-principles 1.1, 5.3.

## Graphics and music editors: checked, no issue

- Sprite, charset, bitmap, tile/map and AFLI editors at 600x700 and 1280x700, light and dark, EN and PL: tool strip, tabs, colour list, labels and the unit buttons do not overlap or clip; Polish labels fit ("Wielokolorowy", "Dopasuj 13", "Sprite'y", "Widok edytora 197–199", "Kolumny błędu"); focus ring visible on the colour swatch and the selected button.
- Click on the canvas draws and marks the tab as modified; Cmd+Z reverts it (Modified false), Cmd+Shift+Z redoes it (Modified true); Save on an unsaved asset opens the "Save as" strip with a suggested path, Enter saves and the status says "Saved".
- The 600 px tile/map editor leaves about 130 px of height for the map and the tool strip at 700 px high (property block takes 420 px). Width is fine since audit 18 (A17-N1); the height is the same accepted proposal, not re-counted.
- Sprite editor at 600x700: the animation bar and its hint fit; the preview panel scrolls.
- The hint toast stays clear of the Save as strip and the Effects panel buttons. It does cover the animation bar of the sprite editor until dismissed (transient, the toast has its own close button).
- Music panel, Tunes tab: the tune line, the collision text and the buttons fit at 600 PL, light and dark. Escape closes the Effects panel and the editor window focus returns to the text editor.

## Not checked

- SID tracker started from the Tunes tab (the external GoatTracker launch is faked); the SID player panel and an open .sid file in the editor tabs.
- NUFLI, IFLI and text screen editors; the multiplexer panel and animation recording; the Colours dialog and the tile import dialogs.
- Keyboard-only drawing in the graphics editors (arrow keys, Tab through the property block); a Tab walk through the tile/map property rows.
- Light theme shots of the find bar (dark only for the 48 find shots; the colours are shared with the audit 25 light shots); 200 % scale; Windows and Linux key names.
- Escape with a dialog over an editor (Save as strip plus toast at once) was tried in the sprite editor only.
