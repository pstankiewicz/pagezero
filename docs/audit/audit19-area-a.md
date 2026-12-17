# Audit 19, area A (re-check of audit 18 area A; rename during debugging, editor core)

Tree: f27-int 7d75becc (branch f35-audit-a), read-only. Paths repo-relative. Probes were temporary tests, deleted afterwards.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 0. Re-check of audit 18 area A: 7 Fixed, 1 Not fixed (PROBLEM 1), 0 Regressed.
- PROBLEM 1 (S): the flow panel (and by code reading the memory map panel) keeps the old file name after a rename. The routine graph `s.flow.g` is rebuilt only on a build or a save (`flowPoll`, `flowSaved`), not on a rename, and its nodes hold `File = "main.asm"`. Probe (flow panel open, `main.asm` renamed to `start.asm` with `os.Rename` + `renamePath`, then `flowOpen` on both routines): the tab stays on `start.asm` and the status reads `Cannot open <abs path>/main.asm: the file is missing`. The message shows the old name, no next step (ux-principles 2.5), and does not say that a rebuild or a save fixes it. The memory map keeps `seg.File` of the build; `mm.built` is reset only when `pagezero.toml` changed (`reloadProject`), so a renamed include (not named in the toml) leaves the segments with the old name; `memmapOpen` then goes through `jump`, and `memmapDrag` fails with `error_open`. The memory map was read, not run. Fix: on a rename call `flowReload` when the panel is visible (else set `flow.dirty`), and set `mm.built = false`; or translate through `Info.RenameFile`.
- PROBLEM 2 (S): a rename of a folder that holds both a source of the project and a game test snapshot while the test file has unsaved edits: `sideFilesFollow` sets the status `side_follow_dirty` at once, then `tomlFollow` finishes in the background and sets `Updated 2 paths in pagezero.toml: src is now code.`, which replaces it. Probe (src renamed to code, `tests/play.gametest.toml` with an unsaved tab, `vars.toml` out in src): the status after 30 frames is only the toml message. The warning that the dirty test file still names the old path is lost; the test fails later with a missing snapshot. The existing test passes because its rename touches no toml path. Fix: join the messages (one status naming both) or show the dirty warning as a toast with "Show".
- PROBLEM 3 (S): Replace in Files after a rename of an open file. The result list is not refreshed by a rename, so the renamed file is still listed under its old path. Probe (search `start`, `irq.asm` open with an unsaved edit renamed to `irq2.asm`, Replace All): the file is not replaced (buffer and disk keep `start`), and the status says `Replaced 4 matches in 2 files; 1 files were left alone (binary, too large, mixed line endings or outside the project)`. The real reason (the file was renamed since the search) is not given, and the count word is wrong for 1 ("1 files"; the text is not a plural template). The confirm dialog before it counted the dead entry. Fix: search again when the explorer reports a rename, or name "renamed or deleted since the search" as a reason and use the plural helper.

## Re-check of audit 18 area A

Commands: `go test ./internal/ui -run 'TestRename|TestStopInFile' -count=1 -v`: 24 top-level PASS. Probes in addition to the tests are named below.

- PROBLEM 1 (address map and the stop display after a rename): Fixed. `renamePath` calls `debugFollow`, which calls `Controller.RenameDebugFile` (session map and last-build map) and `infoOverride.RenameFile`. `Info.RenameFile` keeps the old names in `orig` for stamps and bumps `Generation`, which the inline-value cache includes. Probe with a real VICE (see Live session): stop, rename, continue, stop shows `start.asm:5`.
- Message "Rebuild to update the debug info": Fixed. `status_stop_file_gone` = "Cannot open {{.Name}}: the file is gone. Rebuild to update the debug info." (`TestStopInFileThatIsGoneSaysRebuild`).
- Breakpoint addresses after the rename: Fixed (`AddrsOf("start.asm", 2)` resolves, the old name does not; live session below).
- Routines, flow and vars panels: partly. Vars panel: not affected (it reads `vars.toml`, not the address map). The routine generator (`routineswin.go`) does not read the map. Flow panel: Not fixed, see Key findings PROBLEM 1. Memory map panel: same cause, code read only, see PROBLEM 1.
- PROPOSAL 1 (`vars.toml` `out` follows a rename): Fixed (`sideFilesFollow`, `TestRenameFolderUpdatesVarsOutAndGameTestSnapshot`).
- PROPOSAL 2 (game test `snapshot` follows a rename): Fixed (same test; `tests/other.gametest.toml` with another path is left alone).
- Status for skipped dirty side files: Fixed in the simple case (`side_follow_dirty`, test passes); Regressed in a common case, see Key findings PROBLEM 2.
- Warning on a rename of `tests/` or `vars.toml`: Fixed (`side_follow_moved`, test passes).
- A dirty tab of a renamed file saves to the new path: Fixed (`TestRenamedTabWithUnsavedEditsSavesToNewPath`; the old folder is not recreated).

Totals of the re-check: 7 Fixed, 1 Not fixed (flow/memory map panels), 0 Regressed. Two of the Fixed items have a hole, see Key findings PROBLEM 2 and 3.

## Live session (real VICE)

Temporary test in `internal/ide` (`newRealDebug`, `PAGEZERO_VICE_TESTS=1`, `HOME` set to a temp folder, `x64sc` with `-sounddev dummy`, stopped by the controller; `pgrep x64sc` showed none afterwards). It builds a loop program (`main.asm`, line 5 `loop`), toggles a breakpoint at `main.asm:5`, starts a debug session and waits for the stop. It then renames `main.asm` to `start.asm` on disk and calls what `renamePath` calls (`RenameDebugFile`, `Breakpoints.MoveFiles`).
- First stop: `main.asm:5` by breakpoint.
- After the rename the breakpoint list holds `start.asm:5`, resolved. Continue: the stop is reported as `start.asm:5` (HasLine true, PC $080f). The UI shows source and marker from that name (`TestRenameFollowsStopsOfTheBuild` covers `showStop`; the real session confirms the names come back renamed).
- A new breakpoint toggled in `start.asm:6` is accepted, resolved, and the next continue stops there (`start.asm:6`, reason breakpoint, PC $0810).
Result: passes. I used a hand-written loop source, not a project template, and the UI layer (`showStop`) was not driven with the live session, only the controller; the UI half is the existing test.

## Editor core (probes, no failure)

One temporary UI test with a project, a file opened in two groups (split right), then:
- Typing before a rename, rename, typing after: one buffer with both edits; undo twice and redo twice walk back and forward through both edits across the rename; the text is exact each time.
- Multi-cursor (select all occurrences, type, undo): all three cursors edit, one undo restores them.
- Save after the rename: writes the new path only; the old file is not recreated.
- Both split views (two groups) show the new path and name `inc.asm`, and both show the same modified state.
- Find/replace in files with a renamed file open: PROBLEM 3 above, nothing else wrong (the other file is replaced and the undo bulk toast exists).

## Checked, no issue

- `Info.RenameFile` prefix rules (file vs folder), stamps by the new name, generation in the inline cache: the tests pass and the code reads right.
- Tab titles and `relProj` after rename, Git gutter stale flag, bookmarks and breakpoints keys (live above).
- Vars panel and the routine generator do not read the address map, so a rename does not affect them.

## Not checked

- The memory map panel and xray/coverage/profile panels after a rename were read, not run (PROBLEM 1 says what applies).
- A UI-driven live session (the gestures); Windows and Linux; Polish strings of the new messages.
