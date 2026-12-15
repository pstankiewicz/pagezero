# Audit 7, area B: build, run, debug (main f459ce6f)

Method: read the diff f4ae10ac..f459ce6f in internal/ui, internal/ide, internal/problems and the locales; ran `go test ./internal/ide ./internal/i18n ./internal/problems` and the targeted `go test ./internal/ui -run '...'` (Ask, Problems, Snapshot, VIC, Toolbar, DebugBar, Watch, AsmTest, Apply, Reload, Live, Heat, Profile, Coverage, Debug, Tests, Key, GameTest, RawErr): all green. Throwaway tests run with `go test -overlay` (nothing written in the repo): key listing for Linux (both presets, linuxDesktopKeys on), Vim Alt alternates listing, screenshots of the refused-Apply strip (900 and 640 px, EN and PL, plus a queued second question) and the VIC lines tab at 640 px (EN and PL). Images are in scratchpad/audit7/b/ (strip-*.png, strip2-queued-*.png, vic-*-640.png); key listings keys.txt, vim.txt. No VICE started. Not checked: see the end.

## Key findings (read first)

1. Audit 6 area B is almost entirely fixed. The big BUG (refused-Apply strip lost its buttons) is Fixed: the label wraps over the full width and the buttons go on rows below (ui/gfx.go:778-806 `askButtonsLayout`, test TestAskStripButtonsStayInside). Screenshots at 900 and 640 px, EN and PL, show all three buttons inside the strip. Questions now queue (gfx.go:566-572, `maxAskQueue`).
2. Audit 6 totals re-check: BUG 1 Fixed. PROBLEM P-1..P-12: Fixed 9, Partly 2 (P-3 PL copy icon, P-12 not re-verified), Not fixed 1 (P-5 partly addressed by new Linux keys, see 3). PROPOSAL PR-1..PR-6: 4 done, 1 open (PR-5), 1 open by decision (PR-4).
3. Linux Alt+Shift keys (ide/keymap.go:52-86 `linuxWMKeys`): good idea, correct list for Alt+F5/F6/F7 (Apply, Snapshot Save/Restore), JetBrains Run to Cursor (Alt+F9) and Step Back (Alt+F11). They are put first so menus show them. Collisions with other keys: none. Vim Alt alternates are not disturbed (vim.txt identical with and without the Linux keys). Still open on Linux: Alt+F10 is "Focus Menu Bar" in both presets (GNOME and Xfce take Alt+F10 for maximise), and JetBrains Alt+F7 "Find Usages" (go.references) has no alternate (WMs take Alt+F7 for move). See N-1, N-2.
4. New small BUG-ish: the same question can be queued twice (pressing Apply Changes twice while a strip is open gives the same strip again after Cancel). N-3.
5. VIC lines at 640 px: hover hint now wraps over two rows (vicline.go:268-333), table moves down by one row; EN fine. PL: the Copy icon still wraps to a second row at the left (vic-pl-640.png). N-5.
6. Everything else of the audit 6 list that was cheap is done: "No test results", Tests-only command in the palette and View > Panels, test badge in the header, filter turns off after a failed build, Run Tests naming, no stale "not asm" message when game tests exist, Run to Cursor status, status text re-worded on a language switch, game test error text localised, Polish naming unified, toolbar enabled in a folder without project.

Totals new: BUG 0, PROBLEM 6, PROPOSAL 4.

## Re-check of audit 6 area B

BUG N6-1 refused Apply strip loses buttons: Fixed (ui/gfx.go:778-806; screenshots strip-en-900, strip-pl-900, strip-pl-640 show Restart Program / Apply anyway / Cancel inside; heights computed by the same function that draws).

P-1 redundant Apply wording: Fixed (en.toml reload_fix_data "Move the change out of that segment, or Restart Program."; reload_fix_pc without the repeated address). One new wrinkle in N-4.

P-2 Problems Tests only: Fixed.
- (a) "No test results" when filtered (ui/panel.go:281-286, problems_empty_tests in EN and PL).
- (b) command "Problems: Tests Only" (ide.CmdProblemsTestsOnly, in View > Panels menu.go:427, listed in keymap.toml comment; still no default key, acceptable).
- (c) filter turns off after a failed build (ui/commands.go:104).
- Header badge "Tests: N passed, M failed" (panel.go `problemCounts`, test TestProblemsHeaderCountsTests).

P-3 VIC lines at 640 px: Partly fixed. Fixed: hover hint and hover line wrap over two rows (vicline.go:268-333, `vicHoverCols`), vic_info shortened ("writes"), vic_none points at the camera button. Not fixed: in PL (vic-pl-640.png) the Copy icon wraps under the Capture icon and the info text sits oddly to the right of the Clear icons (N-5). Header "Ob Tł" / "bad" vs "badline" not re-examined.

P-4 Polish naming: Fixed. snap_ask_* now say "snapshot" (pl.toml:2685-2687), menu "Snapshoty", profiler button "Pokaż dotychczasowy" (pl.toml:1494, EN "Show so far"), cov_stale and prof_stale both "ze starszej kompilacji".

P-5 Linux WM keys: Partly fixed (see Key finding 3, N-1, N-2). Alt+Shift+letter on Linux may still meet the XKB option grp:alt_shift_toggle (keyboard layout switch with Alt+Shift, common among Polish and Russian users on X11/Xfce) and IBus/Fcitx input-method chords; not verifiable here (N-6).

P-6 game test raw OS errors: Fixed (ui/gametests.go:117 `s.osErrText`; job gets `errText` copy bound to the language at start, lines 156-193).

P-7 Run Tests naming/message: Fixed (en.toml cmd_test_run "Run Tests", cmd_test_clear "Clear Test Results"; PL "Uruchom testy" / "Wyczyść wyniki testów"; asmtests.go:78-85 skips the not-asm message when game tests exist). The wording "PRG target" in gt_build_first / t65_build_first: not re-checked.

P-8 toolbar disabled in folder without pagezero.toml: Fixed (toolbar.go:65 `|| s.folderWithoutProject()`).

P-9 "Machine and Target Menu": Fixed ("Open Machine Selector" / "Otwórz selektor maszyny").

P-10 Run to Cursor silent: Fixed (debug.go:115 sets `status_bp_no_file`). Wording problem in N-7.

P-11 stale status after language switch: Fixed (test TestDebugStatusFollowsLanguage; screenshot shows "Zatrzymano pod $0804  Powód: breakpoint src/main.asm:3.", only the accepted loanword "breakpoint").

P-12 Snapshots tab right edge: Fixed in code (vice.go:456 two columns of margin). Profiler buttons without icons / disabled reason: Not re-checked.

Proposals: PR-1 Fixed (wrap + queue). PR-2 Fixed (command and badge). PR-3 Help keymap sheet: not checked. PR-4 Coverage/Profiler keys: open by decision, no change. PR-5 Watch tab "Add expression" twice at 420 px: not re-checked (code dock_groups.go:199 still has a header action; assume open). PR-6 Mac Cmd+Alt+Shift+V: Fixed (comment in keymap.go dockKeys).

## New items

N-1 (PROBLEM, S). Linux: "Focus Menu Bar" is Alt+F10 in both presets (ide/keymap.go:204 and :482; JetBrains uses plain F10 at :558). GNOME (toggle maximise), Xfce (maximise) and some KDE setups take Alt+F10, so the key probably never arrives. Fix: add to `linuxWMKeys` an Alt+Shift+letter first key for CmdViewMenu (for example Alt+Shift+B is free; check against keys.txt), or accept F10-alone on Linux. Unverified on a real desktop.

N-2 (PROBLEM, S). Linux JetBrains: Alt+F7 is "Go to References" (go.references) and WMs take Alt+F7 (move window). Not in `linuxWMKeys`. Fix: add a second key (Alt+Shift+F7 is taken by Step Back in that preset, so pick Alt+Shift+G or keep the JetBrains default Ctrl+Alt+F7 if it is free) or document. Also Alt+F6 Snapshot Save is covered by Alt+Shift+H, fine.

N-3 (PROBLEM, S). The ask queue does not dedupe (ui/gfx.go:566-572). Pressing Apply Changes or a refused action twice, or two stale-snapshot questions with the same label, queues two identical strips; the user answers the same question again. Fix: skip a new question whose label equals the shown one or any queued one. Also: the queue shows no sign that another question waits (PROPOSAL N-8). Also `ask` with a text field silently drops the queue (`s.gfx.askQueue = nil`, line 572): intended, but a queued "Restart?" question vanishes without the user answering; low risk.

N-4 (PROBLEM, S, unverified). `reload_why_writable` prints "in the segment {{.Name}}, which the program writes to"; if the segment has no name (ReloadInfo.Detail empty, ide/hotreload.go:314 `sg.Name`) the text reads "in the segment , which the program writes to" (seen in strip-en-900.png where my synthetic info had no Detail). Fix: when the name is empty use "in a segment the program writes to" (second key `reload_why_writable_anon`).

N-5 (PROBLEM, S). VIC lines tab in a 640 px PL window: Copy icon wraps to its own row and the info text starts mid-row (vic-pl-640.png); in EN the info wraps under the icons and looks fine. Fix: in a narrow dock put the info text on its own row below all five icons in PL too, or shorten the PL info ("4 zapisy, 3 stopy, 40 ms").

N-6 (PROBLEM, S, unverified). Alt+Shift+letter as the Linux default: on X11 with the XKB option `grp:alt_shift_toggle` (set by many Polish users) the layout switches on the Alt+Shift press, so the letter arrives in the other layout and the key may not match. Also IBus/Fcitx use Alt+Shift variants in some setups. Fix: check on a real Linux box; if it bites, mention it in the keymap documentation next to the Linux keys and the keymap.toml comment (users can rebind).

N-7 (PROBLEM, S). `status_bp_no_file` ("A breakpoint needs a saved file inside a project.") is now also shown by Run to Cursor (debug.go:115). Wording says "breakpoint". Fix: new text `status_cursor_no_file` "Run to Cursor needs a saved file inside a project." (PL too).

N-8 (PROPOSAL, S). The question strip with a queue shows no count. Add " (1 of 2)" or a small "+1" suffix to the label while the queue is not empty, so Escape (which shows the next question at once) is not surprising. Also Enter on a second queued strip starts the default action (Restart Program) immediately after the first answer; consider ignoring Enter for 300 ms after promotion from the queue so a double-tap on Enter does not restart the program.

N-9 (PROPOSAL, S). "Tests only" is a mouse text checkbox in the Problems header plus a command without a default key. Add a tooltip with the command name and the key if the user binds one, so the command is discoverable from the panel. Low value.

N-10 (PROPOSAL, S). Strip at 640 px takes about 130 px of a 700 px window (strip-pl-640.png leaves 10 editor lines). Acceptable; if shortened, the reason could go to the status line only and the strip keep "Fix" text, as audit 6 suggested. Not needed now.

## Checked and fine in this round
- Strip layout: stacked rows, buttons inside, EN and PL at 900 and 640 px; queued question screenshot shows the first question unchanged.
- Linux key set: no collisions inside either preset (listing keys.txt; test TestKeymap*NoFn green); Vim Alt alternates unchanged: Alt+B/F/G/J/N/P/T and Alt+Shift+Z (VS Code), Alt+A/F/G/N/R/T, Alt+Shift+J and Alt+Shift+Z (JetBrains); none collide with the new Alt+Shift+U/H/R/T/I.
- Toolbar, debug bar and VIC icon buttons with tips in the screenshots; menu bar at 640 px overflows into "..." cleanly.
- i18n key parity and rawerr tests green.

## Not checked
- Any run with VICE (live preview, real Apply refusal with real segment names, snapshot restore).
- Real key delivery on GNOME, KDE, Xfce, Windows (all conclusions from known default shortcuts; unverified here).
- Help > Keymap sheet content; Watch tab at 420 px; Profiler and Coverage panels (no change in the diff); Heat/Memory/Screen live-off states.
- Full `go run ./tools/verify`.
