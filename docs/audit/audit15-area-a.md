# Audit 15, area A (re-check of audit 14 area A; settings snapshot and background writer; editor regression)

Tree: f27-int 98c98e3b (branch f31-audit-a), read-only. Paths repo-relative.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 2. The re-check found all 3 audit-14 items Fixed, none Regressed. The editor regression pass found no failure.
- PROBLEM 1 (S): two failed writes in a row leave the settings dialog showing a value the file does not have. `settingsWrite` (`internal/ui/settings_dialog.go:218-238`) captures `old := st.set` before the patch and the revert closure puts `old` back. Revert closures run in order, each with the copy from before its own toggle, so after N failed toggles the dialog shows the state before toggle N. Probe (settings path made a directory so every write fails; Sound row, file value true): one toggle reverts right, two toggles show `false` (dialog) while the file and the snapshot say `true`; three show `true` by luck. The error note is shown, but the row lies. Fix: in the failure branch of `done`, set `st.set = s.userSettings()` after the reload that `saveSetting` already starts (`hwInvalidate`), or simply let the revert read the snapshot instead of a captured copy. Test: two toggles with a failing path, then `st.set` equals the file.
- PROBLEM 2 (S): a settings write that is queued or running when the window closes is lost. The `app.DestroyEvent` branch (`internal/ui/ui.go:557-566`) runs `saveSession` and cleanups but never waits for `s.hw.wlast` (`internal/ui/settings_writer.go:35-36`); the write runs on a goroutine from `s.bg`, and `main` returns after `Run`, which ends the process. Rename is atomic, so the file is never corrupt, but a toggle made just before Cmd+Q can be dropped (the dialog says "Saved", the file keeps the old value). A write takes milliseconds, so the window is small; found by reading, not reproduced. Fix: on `DestroyEvent` wait on `h.wlast` (when not nil) with a timeout of about 1 second. Test: queue a slow write function through `saveSetting`, run the destroy path, expect the write to have finished.
- PROPOSAL 1 (S): `saveSetting` leaves `h.pend` above zero for good when the write function panics. `s.bg` recovers (`internal/ui/project_pack.go:31-35`) and posts a status, but the result closure that does `h.pend--` never runs (`settings_writer.go:46-49`). `fin` is closed by the `defer`, so later writes still run, but `snapshotSet` (`:69`) and the reload (`hardware.go:84`) skip the file for the rest of the session: an edit by hand is no longer seen. Fix: `defer`-recover inside the write goroutine and turn a panic into an error. Cost: a few lines.
- PROPOSAL 2 (S): on Windows `os.Rename` onto an open settings.toml fails when another program holds it without share-delete (antivirus, a sync client, an editor with the file open). `editSettingsText` (`internal/settings/edit.go:204`) reports it at once; the revert and the status line then show "Cannot save". A retry of 3 times with 20 ms waits would hide the short locks. Found by reading; Windows not run.

## Re-check of audit 14

Tests run, all ok: `go test ./internal/ui -run 'UIThreadReadsNoSettings|SemanticTree|FindPlural|Plural|Settings|Idle'`.

- PROBLEM 1 (settings dialog reads and parses the file on the UI thread): Fixed. `settingsReload` (`settings_dialog.go:199`) runs on a goroutine, only on open; `settingsSelect` no longer reloads; toggles patch the dialog copy and the snapshot. `TestUIThreadReadsNoSettings` now covers the dialog (ten Down presses, toggles, 0 reads).
- PROBLEM 2 (semantic tree without root): Fixed. `dropFrame` (`internal/ui/filedrop.go:73-77`) puts the handler in a window-sized clip. `TestSemanticTreeHasOneRootInsideTheWindow` (`semantics_test.go:169`) checks one parentless node, node 0, and bounds inside the window for the others. The unbounded labels (audit-14 "Also seen") are covered by that bounds check.
- PROBLEM 3 ("Replaced 1 matches"): Fixed. `find_replaced_one/_few/_many` and `findfiles_matches_*` exist in en and pl; `findplural_test.go` checks 1, 2 and 5.

Totals of the re-check: 3 Fixed, 0 Not fixed, 0 Regressed.

## New items (settings snapshot and writer)

PROBLEM 1 and 2, PROPOSAL 1 and 2: see Key findings. Probed with a temporary test (not committed), project harness with a temp config dir:

- Quick successive toggles: 7 calls of `toggleLivePreview` in one go; the UI value, the file and the snapshot agree after the writes end (writes are chained through `wlast`, `was` is read from the patched snapshot). No lost write.
- Stale UI after a failed write, toolbar and menu paths (`setVideo`, patch-only, revert nil): the status line shows the error and the snapshot goes back to the file value through the reload; the video flag reads `false` again. Fine. The dialog path is PROBLEM 1.
- Hand edit while the app runs: file replaced, `onFocus` then the flag followed within frames (`languageRecheck` signature, off the UI thread, `snapshotSet`). A queued write of our own wins over the file (`pend > 0`), as designed. The 5 s reload in `hwRefresh` wakes the window only when what is shown changed (audit-14 follow-up `435e82ad`).
- Two instances: each keeps its own snapshot. A write re-reads the file under the writer, so a key set by the other instance survives (`editSettingsText` changes one line). The other instance sees the change at its next 5 s reload or focus. No conflict found.
- Windows replace semantics: by reading only, see PROPOSAL 2. Temp file is created in the target folder, so the rename stays on one volume.

## Editor regression pass (harness, 1100x640)

Run through `memProject`: typing, undo, redo, Find with the seeded word, bookmark toggle, fold all and unfold all, scratchpad, bookmarks and local history panels open, a full cycle of all themes, split right, next tab, Vim mode on and off, macro record and stop ("Macro recorded: 1 step."), snippet picker open and Escape. All worked, no panic. Existing tests `Undo|Find|Fold|Vim|Tab|Split|Theme|Language|Snippet|Bookmark|History|Macro|Scratch|Replace|Typing` in `internal/ui` and `internal/editor/...` pass.

## Checked, no issue

- Concurrency of the snapshot: `saveSetting` takes `h.mu` for patch and counters; the subscription callback ignores a notification when a later write is queued (`pend <= 1`), so it does not undo a newer patch.
- Dialog row for live preview and apply on save uses the snapshot after the toggle (`settings_dialog.go:473-478`), consistent.

## Not checked

- Language switch to Polish and back, history restore, macro playback and manage dialogs, snippet insert: not repeated in this pass beyond the existing tests.
- After opening three panels typing needs one more focus step in the harness (first attempt typed into the Find bar later); by design per audit 14, not retraced.
- Windows and Linux runs, real screen readers, a real Cmd+Q.
