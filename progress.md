# Progress: audit 3 plan

See task_plan.md.

- 2026-12-13: plan written, f15-int cut from main 4ae0c48f. Wave 4 started.
- 2026-12-13: wave 4 merged (5f5efc85), full verify+bench green (start 367 ms, RAM 58.5/104.7 MB). Open from wave 4: music tracker/exporter and packer messages still say "in the settings"; start screen buttons show no key hints; TestExplorerMultiSelectAndDrag flaky once. Wave 5 started.
- 2026-12-13: wave 5 tracks B and C merged into f15-int (f417d311), not yet verified with bench. Track A (f15-w5-a, all 13 items done, own verify green) conflicted with B/C on merge; its agent was merging f15-int into f15-w5-a when work was PAUSED by the owner. Resume: check f15-w5-a for the merge commit (or WIP), finish conflicts (settings_dialog.go needs both Wrap long lines and raise-on-stop rows; toast_test, keymap_moved_test, en/pl toml), verify, merge into f15-int, full verify with bench, push, then wave 6.
- Pause update: f15-w5-a now has merge commit 2095884b (f15-int merged in, conflicts resolved, ide tests pass, ui tests NOT run). Next: verify f15-w5-a, merge into f15-int, full verify with bench.
- Verify of f15-w5-a (2095884b) after the merge: green (5662 tests, race 1461). Next: merge f15-w5-a into f15-int (should be clean), full verify with bench, push, wave 6.
- 2026-12-13: wave 5 merged (c84fa65b), full verify+bench green (start 338 ms, RAM 59.6/105 MB). Wave 6 started.
- Wave 6 A merged. Note for audit 4: Examples window dropdown keys Alt+M/L/T are window-local; on a Mac Alt+letter is a dead-key/char, check they work or use Cmd.
- Wave 6 B merged. Notes for audit 4: VICE condition/log errors shown in English inside a translated message (rawerr allowlist debug_editor.go); Watch tab live by default even with live_preview off; check dock context menu position by eye; no key for Debug to Cursor.
- 2026-12-13: wave 6 merged, full verify+bench green (start 184 ms, RAM 52.8/108.4 MB). Wave 7 started.
- Wave 7 B merged. Notes: Settings rows for live_preview/hot_reload_on_save must refresh s.sbar.autoApplyRead and s.dbg.liveHz (tell track A when it merges); Undo Last Step has no key; snapshot restore-after-rebuild warning not done.
- Wave 7 C merged (6dd81a34). Notes: multiplexer template only assembled, not run (raster < 256, no X high bit); soak test load-sensitive again.
- 2026-12-13: wave 7 merged (ba7bc270), full verify+bench green (start 193 ms, RAM 53/104.9 MB). Wave 8 started.
- Wave 8 merged (abb782ac). Left from wave 8 (for wave 9 / audit 4): next/previous reference commands; F1 panel open state remembered; Cmd+/ alternative for F1 on Mac; explorer drag-and-drop move; cartridge defaults (agent: nothing proposed); History diff has no horizontal scroll. Soak TestSoakProjectOpenEditClose fails under parallel verify load (3rd time): wave 9 should harden it.
- 2026-12-13: wave 8 full verify+bench green (start 379 ms; A/B rerun w7 vs w8 equal 350-370 ms, noise from xmega65 at 100% CPU of another session). Wave 9 started.
- Wave 9 merged (f8abdef7). Open after wave 9: conflict and reference commands have no keys; theme preview only in the menu; scoped rename refuses names defined in several scopes; @test icon stale after edits above it; Variables panel not live; C locals hover and multiplexer untested in real tools; explorer reload after undo may lag.
- 2026-12-13: wave 9 full verify+bench green (5789 tests, start 312 ms, RAM 60.9/104.8 MB). All planned waves done. Audit 4 started.
- 2026-12-13: audit 4 done (docs/audit/audit4-area-*.md): A 27 done/6 partly, B 29/4, C 33/5, nothing not done or regressed; 7 small bugs. Fix round f15-fix4-a/b/c started.
- 2026-12-13: audit 4 fix round merged (fc60b884). Open: disk Import start dir (gioui x/explorer has no option), fold tooltip, Ctrl+Tab recent switcher, trash no-ask reset in Settings, registers collapse per panel, Watch tab 5 Hz while running (owner question), BASIC rename (L).
- 2026-12-14: audit 5 fix round merged into f16-int (tracks A, B, C, BASIC rename, N11 TOML position). Full verify+bench green (start 369 ms; main measured 380 ms on the same machine minutes later, so machine state, not a regression; RAM 60.5/104.9 MB, binary 25.8 MB). Not done: X16/BASIC65 rename, Windows Recycle Bin undo, Fold All Comments key, calculator as a panel (needs a decision on its place). Checked only by tests: VIC narrow icon buttons, disk tab keys, Commit and Push, Import strip. Flaky once under load: TestDebugToHereNoCodeMessageSurvives, TestViceBarAndResume.
- 2026-12-15: audit 5 leftovers merged in f17-int (X16/BASIC 65 rename, Windows Recycle Bin undo untested on real Windows, Fold All Comments Ctrl+K Ctrl+8). Calculator stays a window (owner). Full verify+bench green (5898 tests, start 272 ms, RAM 54.9/103.0 MB). Audit 6 next.
