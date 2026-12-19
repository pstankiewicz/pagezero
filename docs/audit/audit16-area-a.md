# Audit 16, area A (re-check of audit 15 area A; editor area with the 1.5 panels and the settings snapshot)

Tree: f27-int e28ede00 (branch f32-audit-a), read-only. Paths repo-relative. Probes were temporary tests, deleted afterwards.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 1. The re-check found 4 audit-15 items Fixed, 1 partly Fixed (the test harness), none Regressed.
- PROBLEM 1 (S): bookmarks do not follow a file rename. `renamePath` (`internal/ui/tabs.go:726`) moves open documents, graphics tabs, disk models and hex tabs, but never the bookmark list (`ide.Bookmarks` has no move method). Probe: bookmark on `lib/util.asm:2`, rename to `tools.asm` through the explorer path (`ide.Rename` + `renamePath`); the list still says `lib/util.asm:2`, and "next bookmark" from another file answers "Cannot open .../lib/util.asm: the file is missing". The bookmark is kept in the session file too, so it stays dead. A folder rename does the same. The user has to delete and set the bookmarks again. Fix: after `renamePath` rewrite the keys of the bookmarks under `from` (same `moved` rule, keys are project-relative with `/`); keep Undo of the move (`explorer_move.go:77`) in step. Test: toggle, rename file and folder, expect `Has(new, line)` and a working jump.
- PROBLEM 2 (S): the UI test harness can still leave a settings write alive at TempDir cleanup, so `go test ./internal/ui -run Settings` fails now and then ("TempDir RemoveAll cleanup: directory not empty", `TestSettingsClickOnlySelectsDoubleClickActs`). `harness.frame` (`internal/ui/ui_test.go:67`) registers the flush cleanup only at the first frame after a write was queued; this test double-clicks a row (a write) and ends with no frame after it, so nothing is registered. 10, 12 and 5 failures in 30 runs each (three batches). The verify gate is unreliable (ux-principles 9.1). Fix: register the flush in `newHarness`/`newHarnessOpts`/`memProject` after the TempDir exists (it is cheap when `wlast` is nil), or register it from `saveSetting` when `testing` hooks are set; or run one `h.frame()` plus `settingsFlush` at the end of that test.
- PROPOSAL 1 (S): on a language switch an open ask dialog is reworded by matching the whole text, so user data that equals an English message is translated too. A macro named `One` (equals `gfx_tm_m_one`) opens "New name of One"; after the switch to Polish it reads "Nowa nazwa makra Jeden". Other names (`Zebra`) stay. Only the open dialog label is affected and only for names that equal a UI word; the macro itself keeps its name. Fix idea: reword templates with the user value kept out of the recursive reword in `internal/i18n/reword.go:44-46` for placeholders that carry names.

## Re-check of audit 15 area A

Command: `go test ./internal/ui -run 'Settings|UIThread|Tools' -count=5`. First run: 2 of the 5 repetitions failed, both with the harness cleanup error above in `TestSettingsClickOnlySelectsDoubleClickActs`; every other test passed in every repetition. A second run with `-v` counted 255 PASS lines (tests and subtests over 5 repetitions). A 3 x 30 run of that one test: 27 of 90 failed (see PROBLEM 2).

- PROBLEM 1 (dialog differs from file after two failed writes): Fixed. `settingsWrite` (`settings_dialog.go:218`) reverts to `st.disk`, the file's value, not a copy. `TestSettingsDialogEqualsFileAfterTwoFailedWrites` (`settings_writer_test.go:14`) passes.
- PROBLEM 2 (write lost at window close): Fixed. `DestroyEvent` calls `s.settingsFlush(time.Second)` (`ui.go:558`); `TestSettingsFlushWaitsForPendingWrite` passes.
- PROPOSAL 1 (writer panic leaves `pend` above zero): Fixed. `safeWrite` (`settings_writer.go:62`) turns a panic into an error, the result closure runs, `pend` is balanced. `TestSaveSettingRecoversWritePanic` passes.
- PROPOSAL 2 (Windows rename onto a locked settings.toml): Fixed. `renameRetry` (`internal/settings/edit.go:204`); `TestRenameRetryOnlyWhenBusy` passes. Windows not run.
- Harness waits (`settleBg`, flush before TempDir cleanup): Partly fixed. The flush exists but is registered too late for a test that ends right after a write; see PROBLEM 2 above.

Totals of the re-check: 4 Fixed, 1 partly Fixed (Not fixed for the case above), 0 Regressed.

## New items (editor area, 1.5 panels, settings snapshot)

PROBLEM 1 and 2, PROPOSAL 1: see Key findings. Probed through the harness (1100x640) and found working:

- Polish switch with panels open: local history panel (two versions), bookmarks panel with one bookmark, the macro manage list and a rename ask open together; after `setUILanguage("pl")` the ask is "Nowa nazwa makra Zebra", the Save ask is "Nazwa makra"; the texts that stay English are file names, the diff header, "C64 · VICE" and "6502 assembly" (not messages). Switching back to English works. No panic.
- Snippet with tab stops: body `lda #${1:0}\nsta $0400,x\n$d020 ${2:two}\n$0`. After insert the text is `lda #0 / sta $0400,x / $d020 two`; `$0400` and `$d020` are text, not stops. Typing `7`, Tab, `Z`, Tab changes the two stops and ends the mode at `$0` (active false). One Undo reverts the last typed stop, the snippet text stays. Fine.
- Local history restore: existing `TestLocalHistoryRestoreIsOneUndoableEdit` passes (one undo, "Restore" version kept, toast shown).
- Macro record, play, play N times, save, run, manage, rename, delete: existing tests pass; the probe of the manage list plus rename dialog in both languages found no failure.

## Checked, no issue

- Settings snapshot: the dialog, `saveSetting` ordering and the 5 s reload read the same file view; no stale row found beyond what is listed.
- Bookmark move with edits (`shiftBookmarks`) keeps working; only the rename path is missing.

## Not checked

- Macro playback with many steps under load, history restore with real big files, undo of a folder move together with bookmarks (depends on the fix).
- Windows and Linux runs, real screen readers, a real Cmd+Q, the real file explorer rename gesture (the probe called the same two functions it calls).
