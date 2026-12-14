# Audit 5, area B: build, run, debug (main 5e75941a)

Method: read code and diffs since the audit 4 base (8d9a26c9) in internal/ui, internal/ide, keymap; ran `go test ./internal/ide ./internal/i18n` (green) and `go test ./internal/ui -run 'Snapshot|Snap|Hint|Recording|Toolbar|DebugBar|Watch|AsmTest|T65|Menu|Machine|Apply|Reload|Live'` (green). Ran screenshot tests into audit5/shots-b/ (dock, snapshots-tab, profiler-after-session, vic-en-640, Mac Debug menu) and looked at them. Ran a throwaway keymap listing via `go test -overlay` (nothing written to the repo). No VICE started. "unverified" = read only.

## Key findings (read first)

1. Audit 4 area B: 22 findings re-checked. Fixed 14, Partly 3, Not fixed 4, Regressed 0, Closed as decided 1 (cartridge defaults). Snapshot time column BUG-1 is Fixed (snapshots-tab.png shows `2026-12-14 06:33`).
2. No BUG confirmed by a test. Two BUGs found by code reading (both small): the 6502 test icons come back stale after a single-test run (asmtests.go:149-153), and the snapshot "older build" stamp reads the file on disk now, not the build the emulator runs (ide/snapshot.go:72-98), so Build-only during a session gives a false warning and a false "no warning".
3. Refused-Apply wording is wrong for 7 of 10 reasons: reloadFix (vice.go:322-332) falls to "The layout changed: Restart Program runs the new build." for BASIC, packed, not-a-plain-PRG, load address, size, segments. Example: "Changes not applied: a BASIC program. The layout changed: ...". The modal strip (apply_ask_refused) shows no fix at all.
4. Watch change is correct and tested (debug.go:336-352, dock_empty.go:109-114, test debug_test.go:410). Gap: Memory and Screen tabs are the live tabs but show the plain "Running. The panels fill in when the program stops." with no hint and no button; only Watch got the "Turn on live values" button, and that button uses a Play icon (looks like Continue).
5. Mac keys: Pause, Apply, Snapshots, Step Frame, Restart all have Cmd+Alt+Shift keys now (keymap.go:268-277), no collisions (test keymap_nofn_test.go passes, and my listing agrees). Still Fn-only on Mac: Toggle Breakpoint (F9) and Run to Cursor (Cmd+F10), both seen in the Mac Debug menu screenshot.
6. Keys missing in every preset: Toggle Debug Dock, Run on Ultimate, Record Game Test, Live Preview, Run to Raster, Sound toggle. JetBrains on Windows/Linux also lacks Pause and Step Frame.
7. Debug menu is now 26 rows, one Continue row in the VS Code preset (menu_debug.png), Panels without the "Debug Panel:" prefix. Build menu now has two adjacent rows for the same thing: "Machine and Target Menu" (command) and "Machine" (submenu).
8. Profiler/VIC looks not fixed: "3940000 cycles counted. from the last debug session" (lowercase after a period), "hot" touches the right edge, VIC hint still cut with an ellipsis at 640 px, dock buttons are still boxed text.
9. Run/Debug/Build/Restart blocked while recording is done in toolbar, menu, palette and startJobNet (commands.go:263, menu.go:152). Two direct `ctl.Start` calls bypass it (encwin.go:618, gfx_new.go:248).
10. i18n: en and pl keys match (test green); new fix-round strings have Polish. Raw English still enters translated lines at drive_debug.go:76,88 and gametests.go:324,335 (`err.Error()`); "snapshot(s)" is the only awkward plural.
11. Idle CPU: no new polling. Live reads only run with live preview on, a running session and a live tab visible (dock.go:604). Known and bounded: 5 s window poll (vicecomfort.go:96), heat "Changes" layer reads RAM at 4 Hz while that layer is chosen and shown (heatgfx.go:42), and it ignores live_preview.
12. Top fixes: reloadFix wording (S), stale test icons (S), snapshot stamp taken at session start (S), live-off hint on Memory/Screen plus Eye icon (S), Cmd keys for Toggle Breakpoint and Run to Cursor (S).

Totals: BUG 2 (both probable by code reading), Not/partly fixed 7, New problems 13, Proposals 8.

## BUGs

- BUG-A (probable, code reading): stale 6502 test icons return after a single-test run. `setTestMarks` (ui/asmtests.go:149-153) re-stamps `markVer` of every open assembler document with the current buffer version, but after `mergeTestProbs` the marks still hold old rows for other files. Steps: run all tests; edit file A above a `@test` (icon correctly goes back to the triangle); run one test in file B. File A's version is re-stamped, so its old pass/fail icons show again on lines that may have moved. Fix: stamp only the documents whose rows were just produced (all docs for a full run, only the file of `only` for a single run), keep the other stamps. Effort S. Test: edit A, single-run in B, assert A shows MarkTest.
- BUG-B (probable, code reading): snapshot build stamp is wrong when Build-only runs during a session. `Controller.BuildStamp` and `SaveSnapshot` hash `l.res.Output` at call time (ide/snapshot.go:72-98), the file on disk now. Its comment says "the program the running emulator was started from". Build (toolbar button in the debug bar, kept by design) rewrites the same file, so: (a) restore of a snapshot taken before the Build warns "older build" although the emulator still runs that code; (b) a snapshot taken after the Build is stamped with the new file but holds the old program's memory, so after Restart the restore passes without a warning. Fix: compute the stamp once when the session starts (store in `live`) and use it for both save and compare. Effort S.

Not BUGs but wrong text: see N1 (reloadFix).

## Not fixed or partly fixed (audit 4 items)

- Task 8 Partly: status line now says what to change (vice.go:322-332, en.toml:2669-2672) but wording is wrong for most reasons (N1) and the modal strip shows only "Not applied: {Why}." (en.toml:2674) without the fix. Fix: show Fix in the strip, add cases for BASIC/image/packed/load/size/segments. S.
- Task 27 Partly: run-all from any file works (asmtests.go:89-121) and stale icons clear (but BUG-A); still no Tests filter in Problems. S-M.
- Task 33 Closed as decided: cartridge defaults not done on purpose (CHANGELOG). BASIC still opens on Variables (debug.go:260).
- N9 Not fixed (cosmetic): registers collapse state is global (dock.go:590, toggleRegsColumn). Owner list also keeps "registers collapse per panel". S.
- N13 Close: nothing to remember.
- Profiler total line: Not fixed (profile.go:290 + en.toml:1476, 1536). Fix: put a period-free join: "3940000 cycles counted, from the last debug session" or capitalise prof_prior in both locales. S. Same word is used after coverage totals (coverage.go:200).
- Heat legend "hot" touching the right edge: Not fixed (profiler-after-session.png). S.
- VIC lines tab at 640 px: hint still cut ("... or a row for the re..."), buttons still boxed text (vic-en-640.png). Wrap the hint like the breakpoint hint, use real buttons. S-M.
- Mac Fn-free keys: five of seven done (see Key 5); Toggle Breakpoint and Run to Cursor left. S.

## New problems (introduced or left by the audit 4 fix round and the Watch change)

N1 (wording, S). `reloadFix` default branch says "The layout changed: Restart Program runs the new build." for ReloadBASIC, ReloadPacked, ReloadImage, ReloadLoadAddress, ReloadSize, ReloadSegments (vice.go:322-332 against the cases in reloadWhy, vice.go:293-319). Only LabelMoved/Load/Size/Segments are "layout"; BASIC and packed are not. Fix: add `reload_fix_basic` ("Restart Program, or Run again"), `reload_fix_packed`, `reload_fix_image`, and make `reload_fix_layout` the default only for load/size/segments/label. Also the first sentence reads "Changes not applied: a BASIC program." which has no verb; rephrase why-texts as "Apply Changes cannot patch a BASIC program." S.

N2 (modal lacks fix, S). `askApplyRefused` (vice.go:75-87) and the status line say different things; the strip shows only the reason. For a PC-inside-code refusal the useful answer ("Continue, then apply again") is only in the status line behind the strip. Fix: append `reloadFix` to apply_ask_refused. S.

N3 (live-off discoverability, S). Only the Watch tab explains that live values are off and offers the button (dock_empty.go:109-114). Memory and Screen, the tabs the setting is named for, say "Running. The panels fill in when the program stops." and nothing about Debug > Options > Live Preview (dock_panels.go:169-171). Fix: use the same hint and button for tabMemory and tabScreen when `liveRate()==0`. S.

N4 (icon, S). The "Turn on live values" button uses `icons.Play` (dock_empty.go:112), the same glyph as Continue; next to the Pause button of other tabs it reads as "run". Use `icons.Eye` (already on the hint). S.

N5 (Build menu duplicate, S). Build menu now lists the command row "Machine and Target Menu" and the submenu "Machine" one after the other (menu.go:446, en.toml:3898, 3916). Two rows for one thing, one opens the menu from the keyboard, the other hovers a submenu. Fix: show the key on the submenu row (or keep the command in the palette only). S.

N6 (keys, S). No default key for Toggle Debug Dock, Run on Ultimate, Record Game Test, Live Preview, Run to Raster, Sound toggle (listing run on all four presets); JetBrains Win/Linux also no Pause or Step Frame. Cheapest valuable one: Toggle Debug Dock = Ctrl+J (VS Code) / Cmd+J on a Mac (J is free: Ctrl+Shift+J is Go to BASIC line, Cmd+Alt+J on a Mac). S.

N7 (Mac Fn keys, S). Toggle Breakpoint is F9 and Run to Cursor Cmd+F10 on a Mac in the VS Code preset (menu_debug.png shows "F9" and "⌘F10"). Add a first Cmd+Alt key (free ones: Cmd+Alt+; or Cmd+Alt+Y is calculator, so use ";" after checking with the collision test). S.

N8 (recording guard gaps, S). `startJobNet` guards recording, but `ctl.Start` is also called directly at encwin.go:618 (encoder test run) and gfx_new.go:248 (run a graphics program), which would start a second VICE next to the recorder. Fix: guard in both, or move the guard into one wrapper. S. Related: `startsJob` (menu.go:1351) lacks CmdRunToCursor; check that cold Run to Cursor is not offered while recording (unverified).

N9 (Debug to Here no-code message, unverified, S). The new message is set in `followOneShot` from `pollDebug`, which runs before `s.status = s.describe(st)` in poll (commands.go:78 vs 114). On the same poll where the session turns Active the Seq changes, so `describe` probably overwrites it before it is seen. There is no test for `status_debug_to_nocode`. The fake rig cannot produce an unresolved line in BASIC (Resolved is true when lines are nil, breakpoints.go:432). Fix: show it as a toast or set it after describe; add an assembler-line test. S.

N10 (snapshot delete/restore strips, S). Both questions use the one ask strip (gfx.go:574) so a second question replaces the first silently (for example an open apply-refused strip). Low risk; mention only. Also `snapshotEntry` lists the folder from disk on each click (vice.go:221), fine.

N11 (file-edit error text, S). `fileEditErr` (machine_sel.go:124-134) maps everything else to "the file could not be read or written, or it has a mistake", so a TOML mistake in pagezero.toml gives no line or place. Fix: append the parse position when the error has one, or point at Problems/the file. S.

N12 (raw English in translated lines, S). drive_debug.go:76 and :88 (`dbg_target_failed`, `err.Error()`), gametests.go:324 and :335 (`gt_cannot`, `err.Error()`), commands.go:81 (`gfx_live_error`). Use `s.errText(err)` as elsewhere. The rawerr test does not see `TF(... "Err": err.Error())`. S.

N13 (cosmetic text, S). "4 snapshot(s)." (en.toml:2653) while Polish says "Snapshotów: 4"; use "Snapshots: 4". Coverage total with a stale suffix reads "... (x of y) from an older build: the code moved ..." without a separator (en.toml:1523-1524). S.

Checked and fine (the fix round): snapshot columns (snapshots-tab.png), delete confirm and restore-anyway strip, breakpoint hint on lines under the field plus empty condition (debug_editor.go:249-252), Debug menu single Continue row and Panels names, Run/Debug/Build/Restart reasons while recording (toolbar.go:62-80, cmdreason.go:10), Cmd+Alt+Shift keys without collision, Restart keys (Ctrl+Shift+F5 VS Code, Ctrl+F5 JetBrains, Cmd+Alt+Shift+. on a Mac), translated file-edit errors for machine, drive code and video, Watch live-preview hint and button with immediate effect (test passes).

## Proposals (ranked, with step savings)

1. Live Preview in context: Memory, Screen and Watch tabs, when off and running, show "Live values are off" with an Eye button that turns it on. Today: user finds Debug > Options > Live Preview (3 clicks, needs to know it exists); after: 1 click. S.
2. Toggle Breakpoint and Run to Cursor without Fn on a Mac, plus Ctrl/Cmd+J for the debug dock. Saves one Fn chord per use, a menu trip (2-3 steps) for the dock. S.
3. Refused Apply: one honest line plus a Restart button that is the default (Enter). Saves a read-and-decide step; makes the BASIC case correct. S.
4. Snapshot stamp fixed at session start (BUG-B), so warnings can be trusted; then Restore warns only for real differences. S.
5. Keep test results through single-test runs (BUG-A); optionally a Tests filter in Problems (saves scrolling past build errors). S-M.
6. Build > Machine: merge the command and the submenu rows (1 row fewer, one name). S.
7. VIC lines tab at narrow widths: wrapped hint and real buttons (the same fix pattern as the breakpoint hint). S-M.
8. Heat "Changes" layer: add a one-line note that it pauses VICE 4 times a second (same reason the owner made Watch obey live preview), or let it follow the live preview setting. S.

## Status list: audit 4 area B findings

1. BUG-1 snapshot time column cut: Fixed (ui/vice.go:`snapColumns`, snapshots-tab.png).
2. Task 8 refusal says why but not what to change: Partly (text exists, wrong for most reasons, modal lacks it: N1, N2).
3. Task 19 stale-build warning and delete confirm: Fixed in UI (vice.go:195-206, 477-487); stamp source wrong (BUG-B).
4. Task 27 run all / stale icons / Problems filter: Partly (run-all and icon reset done; BUG-A; no filter).
5. Task 33 BASIC defaults / cartridge defaults: Partly (cartridge closed by decision).
6. N7 hint cut at narrow widths and empty condition: Fixed (gfx.go:603-614, debug_editor.go:249).
7. N9 registers collapse global: Not fixed.
8. N13 profiler Reset memory: Close.
9. Mac keys without Fn: Fixed for Pause, Apply, Snapshots, Step Frame, Restart (keymap.go:268-277); Toggle Breakpoint and Run to Cursor remain (N7).
10. VIC lines hint and boxed buttons at 640 px: Not fixed.
11. Panels submenu "Debug Panel:" prefix: Fixed (menu.go:631-639).
12. Two Continue rows: Fixed (menu.go:454-460). Toolbar still uses CmdDebug for the Continue button tooltip when Continue has no key (debugbar.go:86-90), consistent.
13. Menu says Start/Stop Code Coverage, Start Profiler vs tabs Record/Profile: Fixed (CHANGELOG, en.toml).
14. Raw OS error texts (machine_sel x2, drivecode): Fixed (`fileEditErr`); others remain (N12).
15. Run/Debug/Build enabled while recording: Fixed with gaps (N8).
16. Debug to Here on a line without code gives no message: Fixed in code, unverified in effect (N9).
17. Watch tab 5 Hz while running with live_preview off: Fixed (owner decision, debug.go:336-352).
18. Profiler total line lowercase after period: Not fixed.
19. Heat legend "hot" at the edge: Not fixed.
20. commands.go comment "without a build": Fixed (ide/commands.go:110-114).
21. Condition checker texts in English for rare forms: unchanged, allowlisted.
22. Alt+Shift+digit vs Windows input-language switch: unchanged, unverified.

Earlier audits: audit 2 tasks 1-33 and audit 3 N1-N13, P1-P13 statuses are as in audit4-area-b.md, with the changes above (task 8, 19, 27 improved; 33 closed). Keymap: no collisions in vscode/jetbrains, Win/Linux/Mac (test keymap_nofn_test.go passes; my listing of command keys found none double).
