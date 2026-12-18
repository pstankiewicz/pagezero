# Audit 30, area A (files and editing: saving, outside changes, unsaved work, undo)

Tree: f27-int (base 9c422d30, branch f46-audit-a), read-only. Paths repo-relative. Probes were a temporary test file `internal/ui/zz_probe30a_test.go` (deleted afterwards). The audit ran out of turns: items marked "code reading" were not run as tests. Windows and Linux were not run.

## Key findings (read first)

- Totals of this audit: BUG 2, PROBLEM 4, PROPOSAL 3. Re-check of audit 29 area A: 6 of 6 Fixed, 0 Not fixed, 0 Regressed.
- BUG 1 (S, probed): `:qa!` freezes the window. `vimDropAll` (`internal/ui/vim.go:439`) drops tabs in a loop `for len(g.tabs) > 0`, and `dropTab` -> `afterTabsChanged` (`internal/ui/tabs.go:653`) adds a new Untitled tab whenever the last tab goes. The loop never ends and allocates documents without bound. All unsaved text is lost with no history copy (`:q!` keeps one, `:qa!` does not).
- BUG 2 (S, code reading): a `!binary` range tab with a waiting write (read-only or outside-change question cancelled, or a failed write) is not seen as modified by `tab.modified()` (`internal/ui/tabs.go:43` requires `gt.bin == nil`). `needsSave`, so close tab, `:q` and the tab mark ignore it; the edit is dropped silently. `gfxWork.Dirty` (`unsaved.go:98`) does count it, so quit and Save All are right. Not reproduced in a test (my probe did not reach the question; the existing test `TestGfxBinaryRangeAsksReadOnlyAndKeepsHistory` does).
- PROBLEM 1 (XS, probed): `:wq!` / `:x!` on a read-only file still asks the read-only question; `:w!` does not. `wq` branch never calls `forceReadOnly`.
- PROBLEM 2 (XS, probed): Reload from Disk (File menu, `filereload.go:65,100`) and `:e!` (`vim.go:535`) say "X changed outside the editor and was reloaded." although the user asked and the file may not have changed. For a dirty graphics, hex or disk tab the status does not say the edits were dropped (the modal said "cannot be recovered").
- PROBLEM 3 (S, probed): Save As (`dialogs.go:238`), `:w! name`, `:saveas! name` and every Replace over an existing binary file leave no history copy: `guardWriteBefore`, `guardSaveAsBefore` and `binWrite` call `histKeepFile` without the safety mode, and the store refuses content with a NUL. Probe: Save As over `x.bin` gave an empty history. The earlier fixes covered only outside changes and `!binary` saves.
- PROBLEM 4 (XS, code reading): Effects bank `sfxUndo` sets `dirty = true` even when Undo returns to the saved bank (`music_sfx.go:113`); quit and Save All ask for a bank that equals the file. The text, hex and graphics editors track the save point.
- PROPOSAL 1 (S): binary copies share the 200 MB store with text history; one 2 MB `!binary` file saved about 100 times can push out the text history of all other files (global prune drops the oldest version overall). Consider a separate cap or fewer binary versions. Per file the store is bounded (50 versions, 2 MB each).
- PROPOSAL 2 (XS): `Add` returns false when the 64 MB write queue is full, and the questions that say "keeps a copy" cannot tell. Rare.
- PROPOSAL 3 (XS): mixed line endings (`a\r\nb\nc\r\nd\n`) are normalised to one style on save; the status says only "Saved" in the probe (a mixed notice may show as a toast; not checked). Say so in the status.

## Re-check of audit 29 area A

- BUG 1 (dirty text tab, file turns binary, Keep mine then Save): Fixed. `extApply` uses `ext_dirty_binary_toast`, Keep mine leaves the stat out of step, Save asks "File on disk is now binary" and keeps a binary copy (`extdisk.go:327`, `extBlocksSave`). Tests `TestDirtyTabFileTurnsBinary*` pass in the tree.
- BUG 2 (graphics save point after Undo and a new edit): Fixed. `Editor.Modified` compares `StepID` (`gfxed/editor.go:359`, `gfx/core.go:346`); ClearHistory keeps the identity.
- PROBLEM 1 (`:e!` on a dirty tab whose file is binary): Fixed. `vimReload` keeps the buffer (`vim.go:513`); probe test `TestVimReloadKeepsDiscardedEdits` is in the tree.
- PROBLEM 2 (graphics tab cannot reload): Fixed. Message names the old picture (`TestGfxTabCannotReloadSaysSo`).
- PROBLEM 3 (`:e!` on Untitled): Fixed (`vim.go:500`).
- PROPOSAL 1 (`:w link`): Fixed with `sameFile`; `:wq` on a symlink spelling was not run.

## BUG

### BUG 1: `:qa!` hangs the window and drops text without a copy (S)

Repro: open any file, edit it, run `:qa!` in Vim mode. Evidence: probe test hung; goroutine dump shows `vimDropAll` -> `dropTab` -> `afterTabsChanged` -> `add` -> `newEditor` forever. Fix: drop the tabs with a counted loop over a copy of the tab list, then let `afterTabsChanged` add one Untitled tab; call `keepDiscarded(s.unsavedDirty())` first. Add a test (`:qa!` returns, one Untitled tab, history holds the text). Not on the list of tested vim commands (`guardwrite_test.go` only has `:wqall`).

### BUG 2: closing a `!binary` range tab with a waiting write asks nothing (S)

Repro: `!binary "spr.bin",64` with `spr.bin` read-only, edit the sprite, Cancel the read-only question, close the tab. Evidence: code reading, `tab.modified()` ignores `gt.bin`, `needsSave` uses it, `gfxWork.Dirty` and `gfx.go:55` do not. Fix: make `tab.modified()` return `t.gt.ed.Modified()` for `bin != nil`. Test next to the audit 28 range test: Cancel, then `closeTab` must ask.

## PROBLEM

### PROBLEM 1: `:wq!` does not skip the read-only question (XS)
Repro: read-only file, edit, `:wq!`; a modal appears. Fix: call `s.forceReadOnly(od, c.Bang)` in the `wq` branch. After the answer the tab closes (probe: `:wq` and `:x` answer then close, status "Saved").

### PROBLEM 2: reload statuses say "changed outside the editor" (XS)
Repro: File > Reload from Disk on an unchanged file, or a dirty graphics tab. Fix: new key `status_reloaded_disk` ("Reloaded X from disk.") for user-started reloads, and for dirty non-text tabs "Reloaded X; your unsaved edits were dropped."

### PROBLEM 3: binary files replaced by Save As, `:w!`, `:saveas!` and Replace are not kept (S)
Fix: use `histKeepFileMode(..., true)` in `guardWriteBefore`, `guardWriteSet`, `guardSaveAsBefore` and `binWrite`; the text of the confirm questions should then promise the copy. Test: Save As over a file with a NUL leaves a Binary version.

### PROBLEM 4: Effects bank stays dirty after Undo to the saved bank (XS)
Fix: store the saved snapshot text and compare in `sfxUndo`/`sfxChanged`.

## Checked without fault
- Mixed and CRLF files keep a consistent style on save (probe: mixed file written as one style, see PROPOSAL 3); lone CR round-trips by design (`buffer.go`).
- `:wq` / `:x` on a read-only file: answer saves and closes. Quit, close tab, Save All use one registry (`unsavedItems`); Don't Save keeps text for text tabs.
- Hex save point (`hex.go` push/trim/undo) and text buffer save point read correctly.
- History growth per file and in total is bounded (`localhist.go` limits).

## Not checked
Windows runs, symlink save under Windows, disk image Save As, Effects Save with an open text tab, Build with a dirty tab and an outside change (code reading only: `saveAllThen`).
