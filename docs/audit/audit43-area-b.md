# Audit 43, area B: UI and interaction (f27-int)

Status: in progress (report written early; see the end for what is final). Branch f59-audit-b from f27-int (0d7bab03, audit 42 fixes merged). Read-only audit; probes were temporary headless-rig tests (zz_audit43_test.go in internal/ui and internal/editor/view), deleted before the final commit.

## Key findings (read first)

Totals: BUG 0, PROBLEM 2, PROPOSAL 2. All audit 42 B items are Fixed. No flaky test in the first runs (see the flake section).

1. B43-P1 PROBLEM (S): the completion popup stays open and keeps taking keys when the editor is scrolled (mouse wheel) until the caret is off screen. The popup is then not drawn, but Down/Up/Enter/Tab still act on it: Enter inserts an item nobody can see.
2. B43-P2 PROBLEM (S): the hover help box (and the info-column tooltip) is not fitted to the pane: it goes above the line only if all its rows fit, else below the line, with no check against the pane bottom and no cap on rows (up to 40). In a low pane, a long hover is cut and there is no way to scroll it. Same shape as B42-P1 (completion) and the palette cap.
3. B43-R1 PROPOSAL (S): the completion popup rows cannot be clicked, and the wheel over the popup scrolls the editor, not the list. A click on a row closes the popup and moves the caret to the text under the popup.
4. B43-R2 PROPOSAL (XS): a text question (rename, go to address, go to BASIC line) lays the field after the one-line label with no minimum; a very long symbol name (about 75 characters or more) at 640 px leaves no field. Computed, not seen in a real name length; only noted.

## Audit 42 B re-check

- Completion popup in a low pane: Fixed. completionBox takes the larger side and caps rows by the room, completionRows is used for the scroll, drawCompletion keeps the selection inside the drawn rows. Probe and test TestCompletionPopupFitsALowPane (panes 150 and 200 px, caret on lines 0, 2, 5, keys Down, PageDown, Up, PageUp, 20 x Down): selection always inside the drawn rows, box inside the pane. Escape closes. Mouse: see P1 and R1. Tiny panes (20 and 40 px, one line high) force one row that lies below the pane; unreachable with the 640x480 minimum (the editor is always more than 3 lines).
- Git test races: Fixed. `go test ./internal/ui -race -count=20 -run 'TestGitSubmodulesRowAsksBeforeUpdating$|TestGitPanelDeleteGreyForCurrentAndRemote$'` passed (41 s, 20 of 20 each).
- Fit test of the disk boxes: Fixed (the break on "disk" is gone from dialogfit_test.go; the test file in the f58 merge changed 13 lines; the test passes in the full run, see below).

## Items

### B43-P1 PROBLEM (S) Completion popup stays active after a wheel scroll hides the caret
Repro (editor view harness, 800x200, 80 lines): caret on line 2, ShowCompletion with 15 items, wheel 30 lines down. Result: top 30, CompletionOpen true, caret not visible (screenPos not found), so drawCompletion draws nothing. Then Down and Enter: the text changed (an item was inserted at the caret, which is off screen).
Evidence: probe test; input.go Scroll case does not touch e.cmp (only Press and the keys do); view.go draws the popup only when the caret is visible.
Suggested fix: close the popup (e.cmp = nil) when the caret is not on screen at draw time, or in the Scroll case when the caret leaves the visible rows. Size S with a test in view.

### B43-P2 PROBLEM (S) Hover help is not fitted to the pane
Where: internal/editor/view/hover.go, drawHover. y = anchor.Y - hgt (above the line); only if y < 0 it goes to anchor.Y + lineH. Rows are capped at 40 (maxHoverRows), not by the pane. The box is clipped by the pane.
Numbers (code derived, lineH 20, pad 6, hgt = rows*20+6): an 8-row help (166 px) in a 250 px pane (what 640x480 leaves with a bottom panel open: 480 - menu 24 - tabs - status bar - panel) is cut for lines 3 to 8 (it does not fit above, and below it ends past 250). A 20-row help (406 px) never fits in a pane under 400 px: only the first (pane - line bottom)/20 rows show, and the hover has no scroll or keyboard way to see the rest. Hover text of 8 or more rows appears for documentation of routines and the memory documentation hover (memdoc.go), so it is reachable.
Not run as a pixel probe (drawHover has no test seam); the formula is the code. Suggested fix: pick the side with more room, cap rows to room/lineH (at least 3) and end the list with an ellipsis line (or take the same helper as completionBox). Size S.

### B43-R1 PROPOSAL (S) Completion rows are not clickable
Probe: popup open (15 items), click on popup row 2: popup closed, caret moved to 13 (the text under the popup), nothing inserted. Mouse users cannot pick an item and the click edits the cursor position. The wheel over the popup scrolls the editor (and then P1). Suggested: pointer area over the popup box: Press picks the row, Scroll moves c.top/sel. Size S. Not required by the spec; keyboard works.

### B43-R2 PROPOSAL (XS) Text question has no minimum field width
gfx.go layoutAsk: for a text question without buttons the field starts after the one-line label and is min(x+420, width-8) wide. Measured with the real label widths at 640 px: rename of a 4-char name: field 405 px EN, 389 PL; 21 chars: 305 and 289; 43 chars: 185 and 170; go to address: 331 and 327; go to BASIC line 420. The field is negative width only for a name of about 75 or more characters. Suggestion (low priority): when the field would be under about 120 px, wrap the label like the button case does. Size XS.

## Fresh sweep (640x480)

- Tooltips (button.go tooltip): width capped at tipMaxDp and the area; moved left near the right edge; vertical placement is below the control unless the caller sets above. Status bar, the toast close buttons, SID controls and the filter button use above. Dock buttons (dockbtn.go) and the Settings row tips use below; they are not at the window bottom. No clamp at the bottom, but no control that uses below sits there. OK. The memory map and Vars/X-ray tooltips were not probed.
- Hover (editor): horizontal clamp is right (x <= textW - w); vertical: P2.
- Signature help: there is no signature help feature in the code (grep), nothing to check.
- Menus at 640x480, EN and PL (probe walks every top menu, the End key, and every submenu with the Right key): every popup lies at x >= 0 and y >= 24, every row inside the window horizontally, none text cut (textClipSpy empty). The tallest menus (Edit 40 rows, Git 48, Tools 42, File 33) show 16 to 18 rows and scroll (layoutPopup scroll), and End reaches the last row inside the window. Submenus go left of the parent when there is no room; PL "View > Panels" opens at x 0. In PL at 640 the Music and Help titles are in the overflow menu; the overflow menu (2 titles) and its submenus (13 and 11 rows) are inside the window. OK.
- Context menus at the corners (630,470), (0,470), (630,30), (320,240), (320,479), (639,479), EN and PL, with the 20-row View items and a submenu: the box is moved up to y 22 and left to fit; rows inside the window; submenus inside. OK.
- Find bar: TestFindBarNarrowNoCut (420, 600 and 800 px, EN and PL, find/replace/files, searched or not) passes; no cut text, no overlap, inside the window. 640 lies between two widths tested; the logic is the same wrap.
- Go to Line and the palette: capped (audit 41/42). Go to address and Go to BASIC line are text questions (R2). Rename name prompt is the same strip (R2); the rename confirm is a modal list (TestRenameRowsCapped, the dialog fit test family).

## Flaky tests (internal/ui, -race -count=3)

Pending; see the end of the file.

## Not checked

- Real pixels, real mouse wheel and a real window; OS-enforced minimum size.
- The completion popup next to the minimap and with word wrap on at the pane edge.
- Memory map, Vars and X-ray panel tooltips at the window edge; the Settings row tooltip.
- Hover with the real language server and memory documentation content.
