# Audit 41, area B: UI and interaction (f27-int)

Status: complete for the listed scope (see Not checked). Branch f57-audit-b from f27-int (92e5c1ca, audit 40 fixes merged). Read-only audit; probes were temporary headless-rig tests (zz_audit41_test.go, zz_audit41b_test.go), deleted. The existing tests for the audit 40 fixes pass (TimelineKeys, ToolsAndSettingsAreCappedToTheWindow, ModalMessageScrollsByKeys, ModalBoxIsCappedToTheWindow, GitPanelStashNoteKeepsNextStep, GitPanelOverlongNoteKeepsEnd, GitPanelLongNoteWrapsNeverEllipsised).

## Key findings (read first)

Totals: BUG 0, PROBLEM 4, PROPOSAL 2. All audit 40 B items are Fixed except where noted below; no regression.

1. B41-P1 PROBLEM (XS): in a low Tools window, Shift+Tab from the first foot button lands on "Use this path", which is clipped out of the scrolled body. The focus is on an invisible button and Enter fires it unseen.
2. B41-P2 PROBLEM (S): the Table, Gradient, Text and Scroller tool dialogs are not capped to the window. At 600x300 they are 340 to 422 px tall and their buttons leave the window (Calc, Mux and New Project too below 270 px).
3. B41-P3 PROBLEM (S): a question with choice rows (Record Animation) is not capped. At 420x300 the box is 324 px (Record button cut by 8 px); at 420x240 both buttons are off screen; at 320x300 PL the box is 580 px.
4. B41-P4 PROBLEM (S): the command palette is 418 px tall regardless of the window; below about 460 px the last rows are off screen and the arrow keys select rows that cannot be seen (code reading, arithmetic; not run).
5. B41-R1 PROPOSAL (XS): the "more text" cue of a capped modal says "Press Down or PageDown", but with choice rows Down moves the choice row; only PageDown scrolls.
6. B41-R2 PROPOSAL (XS): below about 300 px height the toast still covers the bottom 21 to 28 px of the Tools and Settings boxes (Close button of Tools). Accepted trade-off in code; a window MinSize (the app sets none) would close P2 to P4 and R2 together.

## Audit 40 B re-check

- B40-P1 timeline selection: Fixed. timelineFor drops sel and top whenever the view is rebuilt (other frame, new capture generation, Clear sets tlView nil and zeroes sel). The chevron buttons, the Left/Right keys, a new capture and Clear are all covered by TestTimelineKeys (passes). Checked in code that the Up/Down/Enter path calls timelineFor first, so a key right after a frame change starts clean.
- B40-R3 Enter with nothing selected: Fixed. Enter selects the first visible row (top), the next Enter opens it. Covered by the test. Only small residue: nothing is said on screen, but the highlight is the feedback.
- B40-P2 Git note tail: Fixed. Probe: 8 stash-clash names of 20, 45 and 90 characters, widths 600, 480, 420 and 320, EN and PL, 72 combinations: the last line always ends with the next step and the "stash is kept" sentence (or the Polish equivalent), 5 or 6 rows, no ellipsis cut of a text (textClipSpy empty). Names are capped at 40 characters and the list at 180 by joinShown; the 6-row fallback keeps two start rows, "..." and the last three.
- B40-P3 Tools and Settings capped: Fixed for the box. Probe at 420x300, 480x260, 600x220, 420x360 (EN, PL): Tools boxes (20,4)-(400,280), (20,0)-(460,236), (20,0)-(580,196), Settings 167 to 249 px high; all inside the window, buttons in the box. Residue: P1 (keyboard) and R2 (toast).
- Tools keyboard: every control is on the ring (filter, path box, Use this path, foot buttons; 7 stops). Tab forward from the filter scrolls the path box into view (bodyTop 51 to 97 px). The foot buttons never scroll (always visible). The tool list rows are reached by Up/Down in the filter and scroll by the list's own top. Exception: P1. The detail lines (where to get the tool) have no stop and, when the body is cut, can be reached by the wheel only; they are plain text, so this is noted, not an item.
- B40-R1 modal keys: Fixed. Up/Down scroll when there are no choice rows, PageUp/PageDown always scroll; the cue shows while msgTop is under the maximum and hides at the end (TestModalMessageScrollsByKeys passes). With choice rows Up/Down move the choice rows as before (probe: Down moves osel, PageDown scrolls). Residue: R1 (cue text).
- B40-R2 CPU hint: Fixed. Short text 44 characters EN, 56 PL (66 characters fit at 600 px); the full sentence is a tooltip (dbg_mem_hint_tip, EN and PL). A side dock narrower than the window was not tried.
- Renamed Git commands (Continue/Abort Merge, Rebase, Pick or Revert): Fixed, no truncation. Widest title widths measured at 13 sp: EN 218 and 198 px, PL 229 and 219 px; the widest Git title in PL is Stage Hunk (274 px). The menu grows to the text and is capped at the window minus 8 px, so a title is cut only in a window under about 300 px.

## Items

### B41-P1 PROBLEM (XS) Tools: Shift+Tab onto "Use this path" is not scrolled into view
Repro: Tools at 420x300 (or any window where the body scrolls, room 1), press Shift+Tab. Focus goes to the last foot button; four more Shift+Tab go up to the first foot button, one more to "Use this path". Evidence (probe, EN and PL, 420x300, 480x260, 600x220): at ring stop 2 bodyTop is 0, the button is at (283,194)-(384,220) while the foot buttons start at y 169, so it lies under the foot and is clipped by the body clip; nothing is drawn, the ring is invisible, Enter runs xtUsePath. One more Shift+Tab (the path box, stop 1) scrolls (bodyTop 51). The cause: the scroll-into-view only looks at the filter and the path field (gtx.Focused of the two editors), not at the Use button, which is a ring button. ux-principles 6.1 (the focus is always visible). Fix: treat ring stop of pathUse like the path field (same row), or scroll to the row for any stop in the body. Size XS. Narrow in reach (needs a window under about 330 px tall).

### B41-P2 PROBLEM (S) Tool dialogs (Table, Gradient, Text, Scroller) are not capped to the window
Repro: Tools menu, Table, in a 600x300 window. Evidence (probe, EN and PL, 420x300 and 600x300, boxes in a 300 px window): table (16,0)-(*,406), gradient 340, text 378 (EN) and 392 (PL), scroller 422. Calc (270) and Mux (268) fit at 300 but not at 200 (238 and 252). Only the output lines are capped (nOut), the fixed fields and the buttons are not. New Project is a fixed 268 px box (32 to 300): fits at 300, leaves the window at 200. Insert and Close leave the window; Escape still closes, Enter inserts. The question box, Tools and Settings are capped now, so these are the odd ones. Fix: one shared cap (as the Tools box did: scroll the body, keep the buttons) or a window MinSize of about 640x420. Size S for a shared cap, XS for MinSize.

### B41-P3 PROBLEM (S) A question with choice rows is not capped
Repro: Record Animation (the question with Length, Rate, Format, Border rows) in a 420x300 window. Evidence (probe): box (20,0)-(400,324) EN, 356 PL; Record at y 280-308 in a 300 px window (8 px cut). At 420x240 the buttons are at y 280 and below, off screen, for both languages. At 320x300 the box is 484 px EN and 580 px PL (rows wrap into more lines). The message area is capped (floor two rows) but the choice rows are not counted. TestModalOptsWrapInsideBox only checks width. Fix: count the opts rows in the cap, or scroll them. Size S.

### B41-P4 PROBLEM (S) Command palette is not capped to the window height
Evidence (code, not run): box height = 36 + 12 rows x 26 + 4 + hint row 26 = 418 px at the top margin 40 px, no window term (palette.go, layoutPalette). In a window under 460 px the bottom rows (and the "more" count) are off screen, and Down moves the selection into them. Rare; low windows only. Fix: palRows from the window height (at least 3). Size XS.

### B41-R1 PROPOSAL (XS) "More text below" cue names Down where Down does not scroll
modal_more = "More text below. Press Down or PageDown." (PL the same). With choice rows (opts) Up/Down move the choice rows, so the cue is wrong there; PageDown works. Suggest "Press PageDown" (or scroll with Down once the last choice row is reached). Size XS.

### B41-R2 PROPOSAL (XS) Toast over the bottom of Tools and Settings in very low windows
Probe with an error toast and an action: 480x260 and 600x220, EN and PL: overlap 21 to 28 px with the box (the Tools foot with Close; Settings buttons). At 300 px and 360 px there is no overlap. The code says this is accepted ("the toast may cover the box edge"). Keyboard is not affected (Tab, Escape). A window MinSize would remove it. Size XS.

## Fresh sweep: modal-like boxes in internal/ui

Probed at 420x300 and 600x300 (and 420x200), EN and PL: Examples, Routines (capped, 130 px at 300, 30 px at 200: tiny but inside), New Project (fixed 268), Settings, Tools (capped), tool dialogs Table, Gradient, Text, Scroller, Calc, Mux (P2). Sprite pointers and Animation table opened no box in the rig (they need a document), so they are unchecked. Question box (modal): capped message, uncapped choice rows (P3). Palette: code only (P4). Disk record editor (disk_rel_ui.go) and the disk form (disk_rel_form.go) are fixed-height boxes (about 190 to 460 px by record size) with no window cap: read in code, not probed.

## Not checked

- Real pixels; the real mouse wheel in the capped Tools body and modal.
- Sprite pointers and Animation table tool dialogs, the disk record and disk form boxes (need a disk tab), Find, Go to Line, rename and completion popups (not box dialogs; no cap code read).
- Palette height live (P4 is from the code and the constants).
- CPU hint in a dock narrower than the window; the Git panel below 320 px.
- Whether the app can really be sized below 420x300 on each OS (no MinSize is set in the app code; the OS or window manager may have its own floor).
