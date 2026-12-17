# Audit 19, area A (re-check of audit 18 area A; rename during debugging, editor core)

Tree: f27-int 7d75becc (branch f35-audit-a), read-only. Paths repo-relative. Probes were temporary tests, deleted afterwards.

## Re-check of audit 18 area A

Commands: `go test ./internal/ui -run 'TestRename|TestStopInFile' -count=1 -v`: 24 top-level PASS. Probes in addition to the tests are named below.

- PROBLEM 1 (address map and the stop display after a rename): Fixed. `renamePath` calls `debugFollow`, which calls `Controller.RenameDebugFile` (session map and last-build map) and `infoOverride.RenameFile`. `Info.RenameFile` keeps the old names in `orig` for stamps and bumps `Generation`, which the inline-value cache includes. Probe with a real VICE (see Live session): stop, rename, continue, stop shows `start.asm:5`.
- Message "Rebuild to update the debug info": Fixed. `status_stop_file_gone` = "Cannot open {{.Name}}: the file is gone. Rebuild to update the debug info." (`TestStopInFileThatIsGoneSaysRebuild`).
- Breakpoint addresses after the rename: Fixed (`AddrsOf("start.asm", 2)` resolves, the old name does not; live session below).
- Routines, flow and vars panels: partly. Vars panel: not affected (it reads `vars.toml`, not the address map). The routine generator (`routineswin.go`) does not read the map. Flow panel: Not fixed, see New items PROBLEM 1. Memory map panel: same cause, code read only, see PROBLEM 1.
- PROPOSAL 1 (`vars.toml` `out` follows a rename): Fixed (`sideFilesFollow`, `TestRenameFolderUpdatesVarsOutAndGameTestSnapshot`).
- PROPOSAL 2 (game test `snapshot` follows a rename): Fixed (same test; `tests/other.gametest.toml` with another path is left alone).
- Status for skipped dirty side files: Fixed in the simple case (`side_follow_dirty`, test passes); Regressed in a common case, see New items PROBLEM 2.
- Warning on a rename of `tests/` or `vars.toml`: Fixed (`side_follow_moved`, test passes).
- A dirty tab of a renamed file saves to the new path: Fixed (`TestRenamedTabWithUnsavedEditsSavesToNewPath`; the old folder is not recreated).

Totals of the re-check: 7 Fixed, 1 Not fixed (flow/memory map panels), 0 Regressed (1 Fixed with a hole, see PROBLEM 2).
