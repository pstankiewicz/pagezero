# Audit 42, area B: UI and interaction (f27-int)

Status: complete for the listed scope (see Not checked). Branch f58-audit-b from f27-int (ffa539e0, audit 41 fixes merged). Read-only audit; probes were temporary headless-rig tests (zz_audit42*_test.go in internal/ui and internal/editor/view), deleted. The tests of the audit 41 fixes pass (TestDialogsFitTheMinimumWindow, TestPaletteIsCappedToTheWindow, TestModalWithChoiceRowsCueAndFit, TestToolsShiftTabScrollsUsePathIntoView, TestToolsAndSettingsAreCappedToTheWindow, TestOpenFileNamesItsBackup, the TestDisk* group).

## Key findings (read first)

Totals: BUG 0, PROBLEM 2, PROPOSAL 2. All audit 41 B items are Fixed; no regression.

1. B42-P1 PROBLEM (S): the completion popup is clipped by a low editor pane. It is always 8 rows high and goes below the caret line, or above it only when all 8 rows fit above. In a pane about 200 px high (editor with a bottom panel open) with the caret on line 6, only 4 of 8 rows show; the selection can be moved onto rows that are cut off.
2. B42-P2 PROBLEM (XS, test only): the flaky TestGitSubmodulesRowAsksBeforeUpdating is a test race, not a UI race. The test treats "git worker idle" as "refresh applied" and then sets gp.mods by hand; the pending refresh result is applied one frame later and overwrites gp.mods with an empty list. Fails about 1 in 5 under -race, never seen in 20 plain runs.
3. B42-R1 PROPOSAL (XS): TestDialogsFitTheMinimumWindow skips the "buttons inside the box" check for the two disk boxes (a break on names starting with "disk"). Not a product gap: a probe shows the disk form and record editor buttons are inside the box at 640x480. It is a coverage gap in the test.
4. B42-R2 PROPOSAL (XS): the Delete Backup question and the toast keyboard path work, but a non-compact toast cannot be focused while a dialog is open ("close the dialog first"). Only noted; see item.

## Audit 41 B re-check

- Minimum window 640x480: Fixed. windowMinWidthDp/HeightDp = 640/480 and app.MinSize are set; the test pins both constants. TestDialogsFitTheMinimumWindow covers 15 dialogs x 2 sizes (640x480, default) x EN/PL x with/without an error toast with an action: box inside the window, toast does not overlap the box, every button that overlaps the box lies inside it. What it does not check: the disk boxes' buttons (skipped on purpose because the disk tab behind has its own toolbar buttons), and the sprite tool dialogs (not in the list). Both probed below: fine.
- Disk boxes (probe, 640x480, EN and PL): the new-REL form box is (90,32)-(550,245), Create and Cancel at y 201-229 inside it. The record editor (record length 254, hex dump shortened) is (20,7)-(620,321), Previous, Next, Write and Close at y 277-305 inside it. The only buttons outside the box are the disk toolbar behind it (so the skip is justified, but a better test would compare against the buttons present before the box opened, as the shell map already does for the other dialogs). Fixed.
- Sprite pointers and Animation table dialogs (opened through a sprite tab in the rig, 640x480, EN and PL, with and without toast): boxes (16,1)-(624,337), (16,8)-(624,316) (grow by about 16 px with a toast), all inside the window; no toast overlap; no dialog button outside the box. Fixed.
- Tools Shift+Tab scroll: Fixed (TestToolsShiftTabScrollsUsePathIntoView passes EN and PL at 420x300).
- Tool dialog buttons wrap, PL Calc: Fixed. Calc and Mux are in the fit test in PL, buttons in the box at 640x480.
- Palette 3 to 12 rows: Fixed. Probe 640x480 gives 12 rows, box (30,40)-(610,418); 640x200 gives 3 rows, box (30,40)-(610,184). Key sequence End, Up, Up, PageUp, PageDown x2, Home, Up, Down, Up: the selection always lies in the drawn rows, the box stays in the window. At 640x120 (below the minimum, not reachable) the box is 184 px, past the window; irrelevant with MinSize.
- PageDown cue with choice rows: Fixed (modal_more_opts, no "Down" alone; test passes EN and PL).
- Disk record editor shortened hex dump: Fixed (see disk boxes).
- Backup toast (probe, 640x480): the toast is sticky; Focus Notifications starts on "Open Backup" (the non-danger primary, fsel 2), Tab moves to "Delete Backup", Enter opens the question "Delete backup?" whose first button is Cancel and default; Enter in it cancels and keeps the file; Escape in the focused toast closes it. Fixed.

## Items

### B42-P1 PROBLEM (S) Completion popup is clipped by its editor pane
Where: internal/editor/view/lsp.go, drawCompletion. n = min(items, popupRows = 8); y is below the caret line; it moves above only if y+h > pane height AND row*lineH-h >= 0. When it fits neither side, it stays below and the pane clip cuts it. c.top is scrolled with popupRows, not with the rows really visible, so Down moves the selection into the cut-off rows.
Evidence (probe replicating the geometry with the real editor, lineH 20, 15 items, pane 640 wide): pane 400 px: 8 of 8 rows always. Pane 200 px: caret on line 3 shows 7 of 8, caret on line 6 shows 4 of 8 (above needs 160 px, only 100 available). Pane 150 px: lines 1, 3, 6 show 6, 4, 1 rows. Pane 100 px: 4, 2 rows. A pane that low is what a bottom panel (Build output, Problems, Memory) leaves in a 480 px window; the unclipped case is the normal one, so it is rare but real (the user sees the list stop mid-way and the keys select what cannot be seen; Enter then inserts an unseen item). Fix: take the larger of the room below and above, set n = min(items, popupRows, room/lineH, at least 1 to 3), use n for the c.top scroll. Size S (a test in view). Same shape as the palette cap fixed in audit 41.
Not seen: whether the popup is also clipped horizontally; x is clamped to textW - w, so no.

### B42-P2 PROBLEM (XS, test only) TestGitSubmodulesRowAsksBeforeUpdating is racy
Repro: `go test ./internal/ui -run 'TestGitSubmodulesRowAsksBeforeUpdating$' -count=20` passed 20 of 20 (30 s); with `-race -count=10` it failed 2 of 10 ("f52b_test.go:94: no row zone 0"); a probe copy with -race -count=25 failed 4 of 25.
Cause (proved by the probe): the test calls gp.setTab(gitTabModules) (sets dirty), then h.gitReady(frame; gitIdle). gitIdle only asks the git worker whether a job runs (gp.w.Busy()). The refresh for the new tab is started on a frame, runs on the worker, and its Done callback (gitApplyRefresh, which assigns gp.mods = d.mods and counts gp.refreshes) is delivered on a later frame. Between "job finished" and "result delivered" gitIdle is already true. In the failing runs the probe saw refreshes=1 at idle and 2 after the next two frames, and mods 0: the test had set gp.mods by hand, then the late result replaced it with the real (empty) list, so no row zone was drawn. In the passing runs refreshes was already 2 at idle.
Verdict: test race, not a UI race. In the app the rows come only from the applied result and are drawn in the same frame as the application (zones are built when drawn), so a user cannot click a row that is not drawn; before the result arrives the tab shows the empty state, which is expected. Fix for the test (not done): wait for gp.refreshes to grow after setTab (as h.refresh does, which waits for refreshes > n and idle) before setting gp.mods. The same pattern (set a gp field by hand after only gitIdle) may exist in sibling tests; grep for gitIdle() after setTab.

### B42-R1 PROPOSAL (XS) Fit test skips the buttons of the disk boxes
dialogfit_test.go: `if strings.HasPrefix(d.name, "disk") { break }`. The reason is real (the disk tab's toolbar buttons overlap the box), but the shell map built before opening already excludes buttons of the window under the dialog; the skip is not needed for the same reason as for the others. Probe shows the product is fine. Suggest removing the break and relying on the shell map; if still noisy, compare label plus bounds as the other dialogs do. Size XS.

### B42-R2 PROPOSAL (XS) Toast buttons cannot take the keyboard while a dialog is open
focusToasts says "close the dialog first" unless the toast is compact. By design (a dialog holds the keyboard) and the toast actions work with the mouse. The backup toast shows at once when a file is opened, so a user who opens a file while a dialog is open must close it first. No data risk. Only noted. Size: none.

## Fresh sweep: popups over the window edge at 640x480

- Dialogs and boxes: covered by the fit test plus the probes above (sprite tools, disk boxes): none leaves the window.
- Palette: capped and tested.
- Menus: layoutPopup caps at the window minus 8 px (audit 41); not re-probed.
- Completion popup: B42-P1.
- Hover and signature popups, tooltips, the Find bar and the rename box were not probed.

## Not checked

- Real pixels and the real mouse wheel; the real OS enforcement of MinSize (code and constants only).
- The real editor pane height at 640x480 with each bottom panel open (P1 uses pane heights of 100 to 400 px).
- Hover, signature help, tooltips, Find, Go to Line, rename popups.
- Other tests that use the same hand-set gp fields as P2.
