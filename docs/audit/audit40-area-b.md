# Audit 40, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f56-audit-b from f27-int (7a311589, audit 39 fixes merged). Read-only audit; probes were temporary headless-rig tests (zz_audit40_test.go), deleted. Existing tests for the audit 39 fixes were run and pass (HVSC click, TimelineKeys, ModalBoxIsCappedToTheWindow, GitPanel narrow and long note, Undo owner, memedit, toast).

## Key findings (read first)

Totals: BUG 0, PROBLEM 3, PROPOSAL 3.

1. B40-P1 PROBLEM (XS): the Raster timeline row selection is never reset. A mouse frame step, a new capture or a new stop leaves the highlight on row N of a different frame, and Enter then opens that unrelated routine.
2. B40-P2 PROBLEM (XS): a long Git note over 6 wrapped rows silently loses its last lines, which can be the next step. Realistic stash clash text (8 names of 45 characters) loses "Nothing was changed and the stash is kept"; 8 longer names lose "Move or delete these files, then Apply again".
3. B40-P3 PROBLEM (S): the Tools and Settings boxes are not capped to the window (the question box now is). Below about 350 px height the Tools box (335 px fixed) leaves the window, and its buttons with it. The toast covers the Tools box bottom below about 360 px (the audit 38 guarantee stops at 400).
4. B40-R1 PROPOSAL (XS): the capped modal message scrolls by wheel only; no Up/Down/PageUp/PageDown, no scroll cue.
5. B40-R2 PROPOSAL (XS): the CPU view hint ("CPU view: a write in a ROM area patches the ROM; the RAM under it is not shown.") is cut by an ellipsis in a 600 px dock (66 of 79 characters in EN); no tooltip.
6. B40-R3 PROPOSAL (XS): Enter on the Raster timeline with no selected row does nothing and says nothing.
7. Audit 39 B re-check: HVSC click Fixed; Undo owner Fixed (by test); timeline keys Fixed (see P1, R3); memory message expiry Fixed; X-ray rule Fixed (doc); stash note wrapping Fixed with P2 residue; modal cap Fixed with P3/R1 residue; memory questions Fixed; CPU hint Fixed with R2.

## Audit 39 B re-check

- B39-B1 HVSC click: Fixed. The list control is registered before the rows, so a row wins. TestSIDHVSCClickSelectsTheRowAndDoubleClickPlays uses real pointer events: one click selects row 2 and plays nothing, the second click plays, focus stays on the list so keys keep working. Empty list space has no action now.
- B39-P1 Edit Undo owner: Fixed. trackUndoFocus resets the owner to code when another tab becomes current, and when a hex (bt) or disk (dt) tab has the keyboard. Covered by audit38fix tests (pass). Not live-clicked through the menu.
- B39-P2 timeline keys: Fixed in main: Up/Down select a routine row, Enter opens it, Left/Right step the frame (merged is the wrap point), tooltips of the step buttons name the keys (tl_frame_prev_tip contains "Left"). The selected row is filled with Selection and the painter lifts the text (pp.lit, OnSelection); the fill is on the Selection allow-list and passes the lift guard; the numeric contrast of OnSelection in all themes is covered by existing tests, not re-measured here. Residue: P1, R3.
- B39-P3 memory message expiry: Fixed. memSay sets msgAt, a timer wakes the UI after memMsgFor (6 s) plus 50 ms, dockStatus drops the message after that; stale() clears it when the machine moves on. Existing test passes.
- B39-P4 X-ray rule: Fixed. ux-principles 6.3 now says "a click selects a cell, Enter or a double click opens its source", in line with code and manual.
- Stash note wrapping: wrapped by measured width, up to 6 rows (gitNoteMaxRows); no ellipsis at 600 px in EN and PL for 8 names of 20 characters (5 rows). Residue: P2.
- Modal box cap: the box is capped to the window minus 12 px each side; the message scrolls in its area with the wheel; buttons stay in the box. Probe: a 3-button question (Apply, Write, Cancel) with a long message, EN and PL, at 320x300, 420x400, 500x240, 600x200, 600x480: every button inside the box and the window, box inside the window. Only 900x150 left the window (box 152 px; floor of two message rows), not a realistic size. Focus ring: the button Enter takes (m.sel) is drawn focused; Tab and arrows move it. Residue: R1.
- New memory questions (Rewind discard, write cannot be undone): buttons "Write" and "Cancel"; Cancel is def and cancel, so it is the default and has the ring; Escape cancels. Text wraps by measured width (material label, inner width). Plural forms right in EN and PL ("later Rewind point/points"; PL three forms). Fine at 320 px wide.
- CPU view hint: drawn on the address row after the field; replaced by the error note when d.note is set (no overlap, one slot). Narrow: see R2. With a note, the note is cut the same way (Error colour); notes are short.

## Items

### B40-P1 PROBLEM (XS) Timeline selection survives frame changes and new captures
Repro: Raster timeline with a capture, Down to select row 3, click the frame next (chevron) button or capture again, press Enter. Evidence (code, profile.go): d.sel[tabTimeline] is set by the row click and the arrows, and reset only by Left/Right keys (lines 621, 624). The chevron buttons call d.tlStep directly, freshStop resets other tabs only via selSeq of list tabs, and a new capture or Clear leaves it. The highlight then marks row 3 of the other frame's routine list, and Enter calls showRoutine on it. No data loss, but a wrong jump with a highlighted row that looks intentional. Fix: reset sel and top in tlStep, in timelineClear and when the capture generation (s.keep.tlGen) changes. Size XS. Not run live; from code reading plus the TestTimelineKeys flow.

### B40-P2 PROBLEM (XS) Git note longer than 6 rows loses its tail
Repro: Git window at 600 px, stash Apply that clashes with 8 untracked files with names of 45 characters. Evidence (probe with git_stash_clash_apply, EN and PL): 8 names of 20 characters give 5 lines (fits); of 45 give 7 lines, 6 shown, the last words dropped without an ellipsis ("... then Apply again. Nothing" is the last visible line); of 90 give 11 lines and the last visible line is a file name, so "Move or delete these files, then Apply again" is not shown. Same in PL. The text in the toast/status has no copy. This is the case the wrap was made for. Fix: put the file names last, or cap the names by width (joinShown by length), or make the last visible line end with an ellipsis and a tooltip with the whole note; keep the next step in the first lines. Size XS.

### B40-P3 PROBLEM (S) Tools and Settings boxes not capped to the window; toast below 360 px
Repro: window 420x300 or 480x260, open Tools (or Settings at 600x220). Evidence (probe, EN and PL): Tools box is (20,0)-(400,335) in a 300 px window, so its bottom, with the buttons, is off screen; Settings box is 232 to 249 px high. At 420x360 the box fits (335) but the error toast (28,306)-(408,334) covers its bottom 29 px; same at 420x300 for Settings (3 px). The audit 38 test stops at 400 px, and the app sets no MinSize, so the user can shrink the window. The question box (modal) is safe at all tested sizes. Fix: cap the Tools and Settings box height like the modal (scroll the body, keep the buttons in the box), or set a window MinSize near 600x420 (check the 600 dp rule in 5.3 also names a height). Size S.

### B40-R1 PROPOSAL (XS) Capped modal message: no key scroll, no cue
When the message is taller than the capped area it scrolls by the wheel only (msgAr takes pointer.Scroll). Up, Down, PageUp, PageDown are not read by the modal (Up/Down only move the choice rows), and nothing shows that more text is below. ux-principles 6.1: the keyboard must do what the mouse does. Rare case (needs a very long message or a window under 300 px). Suggest Up/Down (when no opts), PageUp/PageDown scroll msgTop and a "more" mark at the bottom of the area. Size XS.

### B40-R2 PROPOSAL (XS) CPU view hint truncated in a 600 px dock
Probe: cw 7 px; characters available after label and address field: 66 at 600 px, 95 at 800 px; hint 79 characters EN, 78 PL. At 600 px the end "is not shown." is cut with an ellipsis (the point "a write in a ROM area patches the ROM" stays). No tooltip. Dock narrower than the window (a side dock) was not tried and cuts earlier. Fix: shorten the text ("CPU view: writes to ROM areas patch the ROM; RAM under it is hidden.") or add a tooltip with the full line. Size XS.

### B40-R3 PROPOSAL (XS) Enter on timeline with nothing selected
timelineKey returns true for Enter and does nothing when sel is 0, so the key is eaten silently (ux-principles 3.1). Suggest select the first row on Enter or say "Select a routine with Up or Down". Size XS.

## Fresh sweep results (no defect)

- Toast clearance, EN and PL, error toast with action, over the question box (Write/Cancel, 3 lines) at 420x360, 420x300, 600x300, 480x260, 600x220: no overlap and the toast inside the window every time. Over Settings and Tools: clear at 420x360 for Settings and at 400 and above in every case (audit 38 test); failures below that are B40-P3.
- Dialog buttons: question box buttons stay inside the box and window down to 320x300 with three buttons, EN and PL.
- No dialog row of choice buttons overflows (modalOptLines wraps; existing test passes).

## Not checked

- Real pixels, Windows and Linux key labels, real mouse wheel in the capped modal (read from code, TestModalBoxIsCappedToTheWindow only checks the box).
- Edit > Undo through the real menu with a hex or disk tab, and Effects (relied on the existing tests).
- Numeric contrast of the timeline selected row in each theme (relied on the OnSelection lift and the guard test).
- Memory message expiry in a live session (relied on code and the existing test); stale error note (d.note) is cleared only by a click or Escape, not by time (not probed).
- CPU hint in a dock narrower than the window.
- Other dialogs (Table, Text, Rascal tools) below 400 px height; only the toast sweep above was run on them in audit 27.
