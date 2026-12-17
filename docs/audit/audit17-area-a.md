# Audit 17, area A (re-check of audit 16 area A; what a rename touches)

Tree: f27-int facf2bce (branch f33-audit-a), read-only. Paths repo-relative. Probes were temporary tests, deleted afterwards.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 2, PROPOSAL 0. The re-check found all 6 audit-16 items and follow-ups Fixed, 0 Not fixed, 0 Regressed.
- PROBLEM 1 (S): renaming the main build file leaves `pagezero.toml` pointing at the old name and says nothing. `renamePath` (`internal/ui/tabs.go:726`) follows tabs, bookmarks, breakpoints and local history, but not `[[targets]] sources`. Probe (bmProject, `main.asm` is the only source): rename `main.asm` to `start.asm` the way the explorer does (`ide.Rename` + `renamePath` + `expReload`). Nothing is said at rename time (no toast, empty status). The target still lists `main.asm`. Build then fails with `Cannot build: The source "main.asm" is not a file.` The message names the broken file but gives no next step (ux-principles 2.5) and nothing links it to the rename the user did a minute ago. Music entries get this treatment already (`project.SetMusicFile`, `internal/ui/music.go:838`), so the pattern exists. Fix: when a renamed or moved path (or a folder above it) is named in a target's `sources`, offer a toast "Update pagezero.toml" (or do the same text edit as `SetMusicFile`, with Undo through the move toast); at least say in the build error "Renamed? Edit sources in pagezero.toml".
- PROBLEM 2 (S): the Git panel does not refresh after a rename in the explorer. `gitDirty()` is called only on window focus, on save, on trust change and from the panel's own buttons; `renamePath`, `expCommitEdit`, `expMoveMany` do not call it. Probe (git repo, panel open and clean, `main.asm` open): rename `main.asm` to `start.asm`, run frames for 1 s. The panel still shows no changes (`Untracked []`, `Unstaged []`). After the Refresh button: `Untracked [start.asm]`, `Unstaged [main.asm]`. So the user sees "nothing changed" next to an explorer where the file has a new name, until they click Refresh or switch windows. Create, delete and move go through the same code and were not probed separately (same missing call by reading). Fix: `s.gitDirty()` in `renamePath` and after create/delete in the explorer (cheap, a no-op while the panel is hidden).

## Re-check of audit 16 area A

Commands (quoted counts):

- `go test ./internal/ui -run TestSettingsClickOnlySelectsDoubleClickActs -count=40`: ok, 0 FAIL in 40 runs (audit 16: 10, 12, 5 failures in 30).
- `go test ./internal/ui -run 'Vim|LocalHist|Marks|Bookmark' -skip Soak -count=5 -v`: 200 `--- PASS` lines (top level), 0 FAIL.
- `go test ./internal/ui -run 'TestUserNamesAreNotTranslated|TestSettingsFlush|TestLocalHistory|TestBookmarksFollow' -count=3`: ok.

Items:

- PROBLEM 1 (bookmarks do not follow a rename): Fixed. `moveMarks` (`internal/ui/tabs.go:1143`) is called from `renamePath`; `Bookmarks.MoveFiles` and `Breakpoints.MoveFiles` handle file and folder. Covered by `TestBookmarksFollowFileRename`, `...FolderRename`, `...MoveAndUndoMove` (all pass); next-bookmark jump works after the rename; the session export has the new path.
- Breakpoints follow the same moves (file, folder, undo of move): Fixed (same tests, `Breakpoints.Get` at the new key).
- Local history follows file and folder rename, move and undo of move: Fixed (`TestLocalHistoryFollowsFileRename`, `...FolderRenameAndUndoMove`, `...MoveTakenKeepsOldAndSaysSo` pass; the work runs off the UI thread).
- Drag and drop: `expMoveMany` and `undoMove` both call `renamePath` (`explorer_move.go:38,77`). Fixed.
- PROBLEM 2 (harness flush): Fixed, see the 40-run count above.
- PROPOSAL 1 (user names reworded on a language switch): Fixed. `TestUserNamesAreNotTranslatedOnLanguageSwitch` passes: macro `One` stays "Nowa nazwa makra One".
- Local history flushed on window close (follow-up): Fixed. `2a19a824` drains it at close and before test cleanup; local history tests pass.

Totals of the re-check: 6 Fixed, 0 Not fixed, 0 Regressed.

## New items (what a rename touches)

PROBLEM 1 and 2: see Key findings. Probed and found working (demo project and bmProject at 1100x640):

- Open tab with unsaved edits, rename, Undo: the document path and name follow, `Modified` stays true, Undo restores the text, Save writes the new file and the old name does not come back.
- Session: after rename, `snapshot()` lists the new path. After `saveSession` and a fresh window with the same config: restored document, bookmark and breakpoint are all at the new name.
- Rename that differs only in case (`src/irq.asm` to `IRQ.asm`, macOS): `ide.Rename` accepts it; the document, bookmark (`src/IRQ.asm`) and breakpoint follow.
- Project-wide search results: after renaming a folder with a hit in it, the list is stale for about the re-run delay (a click then says "Cannot open src/lib/util.asm: the file is missing"), then it refreshes on its own to `src/lib2/util.asm`. A click inside that short window is the only failure; not reported.
- Problems list: after a rename, its rows get the new file name (`start.asm:4:2`) and stay right after an edit.
- Graphics, disk and hex tabs: `TestRenameFollowedByEveryTabKind` passes.

## Checked, no issue

- Case-only rename keeps all keys right (see above).
- Local history store: no second entry for a case-only rename in the passing tests; not probed on a real case-insensitive volume beyond the macOS run above.

## Not checked

- Inline values, routines, flow and vars panels during an active debug session after a rename (they take their files from the last build; by reading, the stale name is the main-file problem above, not a separate one).
- Git change markers in the gutter of a renamed open document (`od.git` after rename); create, delete and move for the Git panel (by reading only).
- Windows and Linux, a real explorer rename gesture (probes call `ide.Rename` + `renamePath` + `expReload`, the same as `expCommitEdit`), restart after rename with a project that has a loader or music entries pointing at the file.
