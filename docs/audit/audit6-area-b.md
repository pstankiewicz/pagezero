# Audit 6, area B: build, run, debug (main f4ae10ac)

Method: read the code and the diff 5e75941a..f4ae10ac in internal/ui, internal/ide, internal/problems and the locales. Ran `go test ./internal/ide ./internal/i18n` and `go test ./internal/ui -run 'Snapshot|Snap|Hint|Recording|Toolbar|DebugBar|Watch|AsmTest|T65|Menu|Machine|Apply|Reload|Live|VIC|Vic|Heat|Profile|Coverage|OneShot|Debug|Problems|Tests|Keymap|Key'` (all green). Ran the screenshot tests with PZ_SHOTS (synthetic data, own window only) and looked at profiler-after-session, snapshots-tab and the dark/light, EN/PL dock shots. Wrote three throwaway tests, run through `go test -overlay` (nothing written to the repo): a key listing for all four presets, a VIC lines shot at 640/900/1280 px in EN and PL, and a refused-Apply strip shot at 640/900/1280 px in EN and PL. No VICE started. "Not checked" = not finished in the time available.

## Key findings (read first)

1. Audit 5 area B: all 2 BUGs and 13 new problems (N1..N13) are fixed or closed, except the VIC lines tab, which is only partly fixed (see 6). Fixed in code and tests: stale test icons (BUG-A), snapshot stamp (BUG-B), reload fix wording, live-off hints, Eye icon, Build > Machine single row, keys, recording guard, Debug to Here note, file-edit errors with line and column.
2. NEW BUG (M): the question strip of a refused Apply Changes is too long now that it carries the fix text. Its label is one line and the buttons are placed after it, so "Apply anyway" and "Cancel" are cut off at 1280 px, and at 900 px all buttons (including "Restart Program") are gone. Only Escape and Enter work, and nothing says so. Screenshots confirm it in EN and PL. The same layout flaw hits any long strip text (snapshot "older build" question). Fix: wrap the label on its own rows (like the hint under the field, `askHintLayout`) and put the buttons on a row below, or shorten the text (the reason is already in the status line).
3. NEW PROBLEM (S): the Problems "Tests only" toggle with no test results shows "No problems" while the header still says "Errors: 3". Contradictory. Say "No test results" when the filter is on.
4. Keys: all items asked for in audit 5 now have keys in all four presets (Ctrl+J dock, Alt+Shift+Q Ultimate, Alt+Shift+W record, Alt+Shift+V live preview, Alt+Shift+K raster, Alt+Shift+E sound, JetBrains Pause Alt+Shift+D, Step Frame Alt+Shift+L; on a Mac the same with Cmd+Alt+Shift, plus Cmd+Alt+Shift+B and T for breakpoint and Run to Cursor). The keymap collision test passes and my listing agrees. Open: several Windows/Linux keys are F-keys with Alt that GNOME, KDE and Xfce take for themselves (Alt+F5..F11), see P-5.
5. Polish consistency: "migawka" vs "snapshot" in the same feature, "Podgląd" is both the Watch tab and the profiler Snapshot button, "kompilacji" vs "wersji programu" in two stale texts, raw English error text in Problems rows of game tests.
6. VIC lines at 640 px: the icon buttons are done, and the no-capture hint wraps. The hover line and the idle hover hint are still cut with an ellipsis, and in PL the status text pushes the Copy icon onto a second row.
7. Idle CPU: no new polling found. The heat Changes layer now obeys the live preview setting (dock_heatgfx.go:448-450).

Totals: BUG 1, PROBLEM 12, PROPOSAL 6. Audit 5 re-check: Fixed 25, Partly 2, Not fixed 1, Regressed 0.

## Re-check of audit 5 area B

BUGs:
- BUG-A stale test icons after single-test run: Fixed (ui/asmtests.go:154-199 `setTestMarks(only)` keeps old stamps of other documents; test exists in the merge, tests green).
- BUG-B snapshot stamp: Fixed (ide/controller.go `live.stamp`, set in `run` and in `reload`; ide/snapshot.go:73-98 reads `l.stamp`).

Audit 4 items listed in audit 5:
- Task 8 refused Apply wording and strip: Fixed (ui/vice.go:326-341 per-reason fix; strip has Fix, vice.go:79; Enter restarts). But see new BUG N6-1: the strip is now unusable at normal widths.
- Task 27 Tests filter in Problems: Fixed with a defect (new P-2). Stale icons: Fixed.
- Task 33 cartridge defaults: unchanged, closed by decision.
- N9 registers collapse per panel: Fixed (ui/dock_regs.go:179-203, `dockRegsTab`, saved in session as DockRegsTabs).
- N13 profiler Reset memory: closed, unchanged.
- Profiler total line lowercase after period: Fixed (profile.go:593-599 `joinNote`; screenshot shows "3940000 cycles counted, from the last debug session"). Coverage uses the same helper (coverage.go:198-200).
- Heat/profiler legend "hot" at the edge: Fixed (profile.go:374, two columns of margin; screenshot ok).
- VIC lines at 640 px: Partly fixed (icon buttons with tooltips, vicline.go:194 and 340-358; no-capture hint wraps, vicline.go:211-215). Not fixed: hover hint and hover line (see P-3), PL wrap of the button row (P-3).
- Mac Fn-free keys (Toggle Breakpoint, Run to Cursor): Fixed (ide/keymap.go:319-321; listing: breakpoint "Cmd+Alt+Shift+B F9", Run to Cursor "Cmd+Alt+Shift+T Cmd+F10").

New problems of audit 5:
- N1 reloadFix wording: Fixed (separate texts for BASIC, packed, image; layout only for label/load/size/segments; test TestReloadFixSaysWhatToChange).
- N2 strip lacks the fix: Fixed in text, regressed in layout (BUG N6-1).
- N3 Memory/Screen live-off hint and button: Fixed (ui/dock_empty.go:109-126; also Heat Changes).
- N4 Play icon on the live button: Fixed (icons.Eye).
- N5 duplicate Machine rows in Build menu: Fixed (menu.go:446-449, one submenu; the command is its first row). Small oddity in P-9.
- N6 missing keys: Fixed (see Key 4).
- N7 Mac Fn keys: Fixed.
- N8 recording guard gaps: Fixed (`recordingBlocks`, commands.go:267; used in startJobNet, restartProgram, encRunStep, runProgramEntry; test TestRecordingBlocksOtherStarts). `startsJob` (menu.go:1357) still has no RunToCursor/ApplyChanges, but those need a session, which cannot exist while recording owns the emulator. Fine.
- N9 Debug to Here no-code message: Fixed (`oneShotNote`, commands.go:84-88 and 116-118; test debug_test.go:514).
- N10 one ask strip replaces another: unchanged (mention only, S).
- N11 file-edit error without place: Fixed (machine_sel.go:135-153, "at line/col").
- N12 raw English in translated lines: Fixed for drive_debug.go, gametests.go:324/335, commands.go:81 (all `s.errText`). Not fixed: Problems rows of game tests (P-6).
- N13 "snapshot(s)" and coverage separator: Fixed ("Snapshots: 4." in EN; `joinNote` for the separator).

Audit 4 status list items 1-22: unchanged from audit 5 except the ones above. Item 22 (Alt+Shift+digit vs Windows input-language switch): not checked.

## New items

BUG N6-1 (M). Refused Apply strip loses its buttons. See Key 2. Evidence: ui/gfx.go:671-686 (`lbl(a.label, x)` is MaxLines 1 and buttons start at x after it), ui/vice.go:79 (label now has Why + Fix, about 130 characters). Screenshots: strip at 1280 px EN shows "Apply any" cut and no Cancel; at 900 px EN and PL no buttons at all. Fix: lay out the label with `askHintLayout` over the full width (wrapped), buttons on a row below; add a test that every button rect lies inside the strip at 640, 900 and 1280 px. Same fix covers snap_ask_old_build and other long questions.

P-1 (PROBLEM, S). Redundant wording in the Apply refusal. "the change at $0820 is in data, a segment the program writes to. Keep the changed code out of data the program writes to, or Restart Program." says the same twice; "in data" reads like the segment name. Fix: "Move the change out of that segment, or Restart Program." Also the PC case: "the CPU is at $0810 ... Continue until the CPU leaves $0810" repeats the address; drop the second.

P-2 (PROBLEM, S). Problems "Tests only" (ui/panel.go, problems.go `SetFilter`). (a) With the filter on and no test rows the panel says "No problems" under "Errors: N" (problems_empty). Fix: "No test results" when filtered. (b) It is a text checkbox "[ ] Tests only" reachable by mouse only: no key, no palette command, no tooltip. Fix: a command "Problems: Tests Only" in the palette and the View menu. (c) The filter stays on after a new build that has errors but no tests, hiding the build errors; consider turning it off when a build ends with errors. Test exists only for the mouse toggle.

P-3 (PROBLEM, S-M). VIC lines tab at 640 px (screenshots vic-en-640, vic-pl-640). The hover hint "Move the pointer over the strip or a row for the re..." and the hover line "Line 100: $D011=... border ... background ..." are one line and cut (vicline.go:312 `pp.text(x0, 5*rowH, ...)`); only the no-capture hint wraps. In PL the info text "4 zapisów do rejestrów, 3 zatrzymań, 40 ms" is long enough that the Copy icon wraps to a second row at the left. Fix: wrap the hover text with `wrapCols` over two rows (shorten the table), or shorten vic_info in a narrow dock ("4 writes, 3 stops, 40 ms"). Also vic_none says "Press Capture" (EN) and "Naciśnij Nagraj" (PL) but the button label is "Capture frame" / "Nagraj ramkę", and in a narrow dock it is a camera icon without text. Fix: "Press the camera button (Capture frame)". Also PL header "Ob Tł" and hover "ramka" for the same thing (border) and EN flags "bad" vs PL "badline" are inconsistent.

P-4 (PROBLEM, S). Polish naming. (a) The same feature is "migawka" (snap_ask_delete, snap_ask_old_build, menu_debug_snapshots = "Migawki") and "snapshot" (tab "Snapshoty", statuses, commands). The accepted-loanword decision points to "snapshot" everywhere. (b) The profiler button prof_btn_snapshot is "Podgląd" in PL, which is also the name of the Watch tab (screenshot narrow-watch-420 shows the tab "Podgląd"); EN calls it "Snapshot" while its command is "Show Profile So Far". Fix: label both "Show so far" / "Pokaż dotychczasowy". (c) cov_stale says "ze starszej kompilacji", prof_stale says "ze starszej wersji programu" for the same condition; pick one.

P-5 (PROBLEM, S, unverified). Linux window managers take Alt+F5 (restore), Alt+F6/F7 (switch/move window), Alt+F8 (resize), Alt+F9/F10/F11 (minimize/maximize/fullscreen) on GNOME, KDE and Xfce, so Apply Changes (Alt+F5), Snapshot Save/Restore (Alt+F6, Alt+F7, JetBrains Alt+Shift+F6), JetBrains Run to Cursor (Alt+F9) and Step Back (Alt+F11) probably never reach the app there. Windows is fine. Not tested on Linux. Fix: add an Alt+Shift+letter key as first key for these on Linux (like the Mac ones), or document it.

P-6 (PROBLEM, S). Game test error rows keep raw OS text: gametests.go:117, 152, 164, 176, 189 pass `err.Error()` as the argument of `gt_err`, so a Polish Problems panel shows English OS text. The rawerr test does not see the packed argument. Fix: `s.errText(err)` at each place.

P-7 (PROBLEM, S). Run Tests naming and messages. The command "Run 6502 Tests" / "Clear 6502 Test Results" (en.toml:3448-3449) also runs and clears game tests (asmtests.go:61-64). In a project with game tests but no assembler file, `runAsmTests` sets "Open an assembler file of the program first." (t65_not_asm) while the game tests run in the background. Fix: rename to "Run Tests" / "Clear Test Results", and skip the 6502 message when game tests exist. (The message about the "PRG target" in gt_build_first and t65_build_first also uses an unexplained term.)

P-8 (PROBLEM, S, read only). Toolbar Run/Debug/Build are disabled in a folder without pagezero.toml (toolbar.go:62 `idle` needs `ws.Project != nil`), while the menu, palette and keys allow them and offer to make the file (menu.go:157-159 `folderWithoutProject`, noproject.go). Two answers for one command. Not checked in a running window. Fix: use `s.cmdEnabled(CmdRun)` in the toolbar, or show the reason as tooltip.

P-9 (PROBLEM, S, cosmetic). Build > Machine submenu starts with "Machine and Target Menu" (cmd_machine_menu), a submenu named "Machine" whose first row opens another menu: reads oddly. Fix: title the row "Open Machine Selector" (PL "Otwórz selektor maszyny") or keep it in the palette only.

P-10 (PROBLEM, S). Run to Cursor does nothing silently when the shown file is outside the project or has no path (`runToCursor`, debug.go:108-118 returns without a message; the menu gate is only "session", menu.go:186-190). The toolbar button is disabled in that case, the key and menu are not. Fix: status text `status_bp_no_file`, or gate like CmdDebugToCursor.

P-11 (PROBLEM, S). Stale status after a language switch: the status line text is a stored string, so after switching to PL the line shows "Zatrzymano pod $A7D8  Reason: breakpoint ..." (half translated, seen in vic-pl-640). Minor; fix by re-describing the status on language change.

P-12 (PROBLEM, S). Snapshots tab: "restore" and "delete" touch the right edge of the dock (snapshots-tab.png, text ends at the border). Add the same right margin as the heat legend. Profiler buttons (Profile, Reset, Snapshot, Clear, Copy CSV) are still boxed text without icons, and they are disabled after a session with no reason shown (no tooltip text checked).

## Proposals

- PR-1 (S). Ask strips in general: wrap the label, never let buttons leave the strip (generic fix of BUG N6-1), and let a second question queue instead of replacing the first (N10).
- PR-2 (S). Command and key for "Problems: Tests Only" (see P-2) and a Tests-only badge in the Problems header counts ("Tests: 5 passed, 1 failed") so the filter is not needed to see the result.
- PR-3 (S). Debug menu and toolbar show the new keys; check that the Help > Keymap sheet lists the six new default keys (not checked).
- PR-4 (S). Coverage and Profiler also have no keys (Start/Stop/Clear); only the palette. Low value, listed for completeness.
- PR-5 (S). Watch tab at 420 px shows "Add expression" twice (header button and centre button of the empty state, c64-pl-narrow-watch-420.png). Hide the header button when the empty state is shown.
- PR-6 (S). Mac: Cmd+Alt+Shift+V (Live Preview) is the AppKit "Paste and Match Style" chord in apps with an Edit menu. Gio has none, so it works today; unverified. Mention in the keymap comments.

## Not checked

- Any run with VICE (live preview behaviour, real Apply refusal, true snapshot restore with the new stamp): code reading and tests only.
- Windows and Linux real key delivery (P-5, Alt+Shift+digit vs input-language switch).
- Vim mode interaction with Ctrl+J and the new Alt+Shift letters.
- Heat/Memory/Screen tab screenshots in live-off state (read the code and strings only).
- Help > Keymap sheet content, tooltips of the debug bar for the new keys.
- Full `go run ./tools/verify` (not run; the targeted tests above are green).

Checked and fine in this round: snapshot columns and time, delete confirm, Restart default on Enter (the strip takes focus, so Enter cannot restart by accident while typing), Debug menu single Continue row, Cmd+Alt+Shift keys without collision in the test, status after Debug to Here, Watch and Heat live gates, recording guard on every start, i18n key parity (test green), no untranslated values in the PL locale for the area apart from accepted loanwords.
