# Audit 18, area A (re-check of audit 17 area A; what a rename touches)

Tree: f27-int 8e1815a3 (branch f34-audit-a), read-only. Paths repo-relative. Probes were temporary tests, deleted afterwards.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 1, PROPOSAL 2. The re-check found all 4 audit-17 items Fixed, 0 Not fixed, 0 Regressed.
- PROBLEM 1 (S): during a debug session, a rename of a source file breaks the stop display. The address map of the build (`s.ctl.DebugInfo()`) still names the file by its old project-relative name, and `showStop` (`internal/ui/debug.go:403`) passes that name to `showSource` / `setExec`, which resolve it on disk. Probe (bmProject, main.asm renamed to start.asm with `os.Rename` + `renamePath`, then `showSource("main.asm", 2)`): returns false, status `Cannot open main.asm: the file is missing`. In a real stop this falls into the `else` branch of `showStop`: the exec marker is cleared and the disassembly tab opens instead of the source. The message names the old file and gives no next step (ux-principles 2.5), and nothing says that a rebuild would fix it. Inline values, routines, flow and vars panels read the same map (`inlay.go:lineCell`, keyed by the new `relPath` after the rename), so they show nothing for the renamed file until the next build. Fix: keep a small old-to-new table of renames made while a session or map is live and translate `st.File` and the keys in `lineCell` through it, or at least say "Renamed since the build: build again" in the stop message. Not probed with a running VICE (see Not checked); the failure is in the part before VICE is involved, so the probe holds for a real stop.
- PROPOSAL 1: `vars.toml` `out` (base name of the generated include files) is a path but `RenamePaths` edits `pagezero.toml` only, so it does not follow a rename of its folder. Generated output, rarely renamed; the build writes the files again at the old place.
- PROPOSAL 2: a game test file (`internal/gametest/format.go`, `snapshot`, a .vsf of the project) names a project file and does not follow a rename. A test whose snapshot was renamed fails with a missing file; one line in the test result can tell.

## Re-check of audit 17 area A

Commands: `go test ./internal/ui -run 'TestRename|TestMoveSource|TestExplorerChangesRefresh' -count=1 -v`: all PASS (19 top-level, incl. `TestRenameMainSourceUpdatesProject`, `...MoveSourceUpdatesProjectAndUndoRestores`, `...FolderWithSourceUpdatesProject`, `...MusicLoaderAndDiskFilesUpdateProject`, `...KeepsTomlWithUnsavedTab`, `TestExplorerChangesRefreshGitPanel`, `TestRenameMarksOpenDocumentGitGutterStale`).

- PROBLEM 1 (pagezero.toml did not follow the main-file rename): Fixed. `renamePath` calls `tomlFollow` (`internal/ui/tomlfollow.go`), which runs `project.RenamePaths` off the UI thread, reloads the project, and says `Updated 1 path(s) in pagezero.toml: src/main.asm is now src/start.asm.` Probed in addition to the tests: sources, folder rename, move and undo of move, music file and song, loader part, disk file, cart chip path and eapi, tiles file (all rewritten); a clean open pagezero.toml tab shows the new text after the rename and stays unmodified; CRLF is kept (`\r\n` after the edit); a pagezero.toml tab with unsaved edits is left alone and the status says why.
- Build message next step: Fixed. `bld_source_file` now reads "The source "x" is not a file. If you renamed it, rename it back or fix sources in pagezero.toml."
- PROBLEM 2 (Git panel after explorer changes): Fixed. `expReload` (`explorer.go:273`) and `renamePath` call `gitDirty()`; the test covers create, rename, delete, move and undo of move.
- Gutter of a renamed open document: Fixed. `renamePath` sets `od.gitStale`; covered by the test above.

Totals of the re-check: 4 Fixed, 0 Not fixed, 0 Regressed.

## New items

PROBLEM 1 and PROPOSAL 1 and 2: see Key findings.

### `pathKeys` against the schema

`pathKeys` = sources, include_dirs, drive_code, output, eapi, path, file, song, out. Compared with every path-valued field in `internal/project` structs and the manual: `Target.Sources`, `Output`, `IncludeDirs`, `EAPI`, `Debug.DriveCode`, `CartInput.Path`, `DiskFile.Path`, `LoaderPart.File`, `Music.File`, `Music.Song`, `Tiles.File`, `Tiles.Out`. All are in `pathKeys`. The other string fields (name, language, compiler, assembler, start, loader, target, tracker, map, tiles, include, type, chip, cart_type, prog8c, dialect) are names, not paths; `Target` in a disk program and cart input names a target, not a file. No path key is missing in `pagezero.toml`. Profiles hold numeric defines only. The project has no assets, packers or hardware path keys (packers and hardware are in settings, not in the project, and by design never name programs).

### Prefix and case probes (`project.RenamePaths`, temp test, valid multi-target toml)

- `main.asm` vs `main.asm.bak`: renaming `src/main.asm` rewrote 5 entries (sources, eapi, chip path, disk file, loader part) and left `src/main.asm.bak` in sources and in the disk files untouched. Same for `drive.asm.bak` and tiles `out = "src/main.ctm.x"` when `src/main.ctm` is renamed. Right.
- `lib` vs `lib2`: renaming `lib` to `inc` rewrote 2 entries (`lib/a.asm` and the include dir `lib`), `lib2/a.asm` and `lib2` stay. Right.
- Folder rename `src` to `code`: 13 entries across all path keys. Right.
- Windows backslashes: a pagezero.toml with `'src\main.asm'` does not load (`sources[4]: backslashes are not allowed; separate folders with "/"`, "Cannot load the project ... (see Problems)"), so there is no project to follow and the rename of the file says nothing about it. `renameInText` leaves strings with a backslash alone by design; renaming such a path edits nothing (probe: 0 changes). Consistent, not reported.
- Case-only rename on macOS (UI probe, `src/main.asm` to `src/Main.asm`): sources become `src/Main.asm`, status "Updated 1 path(s) ..."; the project reloads.
- A rename that makes the file invalid for its field (`music/a.sid` to `a.txt`): nothing is written, status `pagezero.toml could not be updated for the new name: music[0].file: the tune must be a .sid file. Fix the paths in it by hand.` Clear, with a next step.

## Checked, no issue

- Key set versus schema, prefix, folder, CRLF, open clean tab, dirty tab, case-only rename (above).
- Undo of a move restores the toml (test passes).

## Not checked

- A live VICE session. I read the code paths (`showStop`, `setExec`, `lineCell`, `Breakpoints.MoveFiles`) and probed `showSource` with the old name; I did not start VICE. Breakpoints already set in VICE are by address and are not affected by the rename; whether a breakpoint toggled on the renamed file during the session resolves to an address (it needs the stale map) was not probed.
- Windows and Linux; a real explorer rename gesture (probes call the same functions `expCommitEdit` does).
- `vars.toml` and game test files beyond reading the structs.
