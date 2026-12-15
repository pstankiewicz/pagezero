# Audit 8, area C (graphics, SID/music, disk/tape, Git, tools, Lua, machine selector, TOML errors, Undo Delete, Recycle Bin, raw error guard)

Worktree audit8, detached at main deae5e10. Read-only (git status clean). Diff f459ce6f..deae5e10 (54 files) read for the area.
Tests run, all green: `go test ./internal/ui/... ./internal/ide ./internal/project ./internal/gitrepo ./internal/tools ./internal/i18n ./internal/music`.
`GOOS=windows go vet ./internal/ide ./internal/ui` clean. Screenshot tests run with PZ_SHOTS (own window, synthetic data, EN and PL);
looked at c64-en/pl-900-tiles, disk-3-polish, pagezero-dark-pl-git. VICE not started. Windows items are by reading only: "unverified".

## Key findings (read first)

Totals: BUG 1, PROBLEM 6, PROPOSAL 2.

- BUG-1 (data loss, both OS): the unsaved-edits fix of audit 7 PROBLEM-3 covers text documents only. `dirtyPathsUnder`
  (internal/ui/explorer.go, loops over `s.docs`) never sees graphics (.spr/.chr/.kla/.ctm), disk image and hex tabs. Deleting such a file
  with unsaved changes closes the tab (`closePath`, tabs.go:693-713, `dropTab`) with no warning and no way back; Undo Delete cannot
  restore it (`unsaved` holds text docs only). `tab.modified()` (tabs.go:34) already knows all kinds. Fix: build the dirty list from
  `s.groups()` tabs using `t.path()` + `t.modified()`; for non-text tabs the modal says "will be lost" (no Undo restore) or,
  better, offers Save first. Test: modify a .spr tab, expDelete, expect the extra line. Effort S-M.
- PROBLEM-1 (Windows, unverified, UI freeze): `findRecycleAnyDrive` (internal/ide/trash_windows.go, new in 7111a881) loops A..Z and
  reads the bin folder of every drive, synchronously on the click handler. It runs whenever the first two lookups find nothing, which
  is the normal case after the user answers Yes to the shell nuke warning, or for a drive with the bin off. A disconnected mapped network drive
  or a sleeping card reader can block `os.ReadDir` for seconds. Fix: only try fixed drives (`GetDriveTypeW == DRIVE_FIXED`) and only when
  `filepath.VolumeName(abs)` is a subst drive (QueryDosDevice returns `\??\X:\...`), or run the lookup in a goroutine. Effort S-M.
- PROBLEM-2 (both OS): the import-picture dialog shows raw OS text. internal/ui/gfx_import.go:266-270 stores the error of `os.Open`
  (and `resolveUserPath` at :258) in `d.loadErr`; :1001 draws `d.loadErr.Error()`. On Windows or a Polish system that is e.g.
  "open C:\x.png: The system cannot find the file specified." or English "permission denied" in a Polish dialog. The raw error guard
  allows it as "the text of the image decoder", but the decoder is not the source here. Fix: `errors.Is(err, fs.ErrNotExist/ErrPermission)`
  -> `s.osErrText(err)`, keep decoder text only for `convert.Decode` errors. Same shape in music.go:791 (`reason := r.err.Error()`)
  and music.go:1134 (`musicErrShort` fallback): a failed export write shows the OS text. Effort S.
- PROBLEM-3 (900 px, EN and PL): Tile/map editor, "Used: chars 84/84, tiles 77/77, bytes: N" line under the character sheet is clipped
  by the next panel (shots c64-en-900-tiles, c64-pl-900-tiles: "In use: 84/84 chars, 77/77 tiles, 130" cut at the edge; the bytes figure
  is the useful part). internal/ui/gfxed/tiles.go:462-464 draws with no max width. Fix: pass the sheet width as a clip and shorten
  (drop "bytes" label to "B"), or wrap to two lines. Effort S. Add the 900 px shot to a size check.
- Audit 7 items: all Fixed or Partly (see table below). Partly: PROBLEM-3 (BUG-1 above).

## Re-check of audit 7 area C

- PROBLEM-1 Windows nuke dialog + double question: Fixed in code. `shellTrashError` (recyclebin.go:48-55): code 0 with Aborted, and `shOpCancelled`,
  return new `ErrCancelled`; `expDelete` returns silently (explorer.go:525-527). `ErrNoTrash` only for too-deep/invalid/name-too-long/unknown.
  Test in recyclebin_test.go. Unverified on Windows whether the dialog shows with FOF_SILENT and null HWND; checklist item 4 in
  docs/windows-trash-checklist.md covers it. After Yes the status says "Deleted X" (no hint that it is permanent): PROPOSAL-1.
- PROBLEM-2 `undoDelete` forgets entry on ErrExists: Fixed. `undoRetryable` (explorer.go:643) keeps the entry for ErrExists, fs.ErrExist,
  ErrPermission, ErrInUse. Test trash_fix_test.go.
- PROBLEM-3 delete with unsaved tab: Partly fixed. Text docs: modal line `explorer_delete_unsaved`, no "don't ask" button, force-ask even with TrashNoAsk,
  text restored on Undo (still modified). Not covered: graphics, disk, hex tabs (BUG-1).
- PROBLEM-4 raw error guard: Fixed as designed. rawerr_test.go now keys the allowlist per site text (G3), any message key (G1), Sprint/Error (G2/G5).
  Stale "fixed on its branch" notes gone (G6). Residual: allowlist entries for gfx_import.go:1001 and music.go:791/1134 are too broad (PROBLEM-2).
- W8 subst drive match: Fixed (pickRecycleByName, exactly-one rule, tested) but see PROBLEM-1 for its cost.
- W9 English "shell file operation failed": Fixed. `ErrTrashFailed` -> `fileerr_trash_failed` in EN and PL (explorer_edit.go:332).
- N-1 Git label capitals: Fixed (en.toml 2777-2780, 2887: "New branch…", "Delete tag…", "Drop stash…", "New tag…").
- N-2 Disk toolbar in Polish: Fixed. Toolbar wraps to a second row (shot disk-3-polish: ID…, Typ, Blokada on row 2); test added. Weakness: PROBLEM-4.
- N-3 comma in import path: Fixed (`splitImportPaths`, double quotes; prompt text says so, en.toml:2050; test diskcmd_split_test.go).
- P-1 toast "Open pagezero.toml" on project load failure: Fixed (commands.go:184-200, same position logic via `tomlErrPos`).
- P-2 Fetch/Pull/Push key hints: Fixed (gitpanel_view.go:431-497, own hover state). Not checked by a test for the tip text itself.
- P-3 Undo Delete submenu: Fixed (explorer_undolist.go, menu.go:412, test).
- P-4 Windows checklist: Fixed (docs/windows-trash-checklist.md, 10 items, matches the code by reading).

## New PROBLEMs

- PROBLEM-4 (test quality) disk_shot_test.go (new block) sets `h.s.tr = pl` directly. The shot "disk-3-polish" has the English menu bar
  (File, Edit, ...) and English status words beside Polish buttons, so it does not show the real Polish layout and can hide clipping in
  the menu bar. Use `s.applyLanguage(pl)` (language.go:18). Effort S.
- PROBLEM-5 (PL) `explorer_delete_unsaved` uses "{{.Count}} otwartych plików ma niezapisane zmiany": wrong for 1 ("1 otwartych plików") and 2-4.
  Rephrase without the count next to the noun ("Otwarte pliki z niezapisanymi zmianami: {{.Count}} (np. X)") or add plural forms. Also the
  text promises "Undo Delete brings them back" although there is no Undo on a network share, after the shell nuke warning, or for non-text tabs. Effort S.
- PROBLEM-6 (low) `askIsShownOrQueued` (gfx.go ~599) dedupes chooser questions by label only. Two different questions with the same label and
  different callbacks (different file) are silently dropped. Compare label plus a caller key, or only dedupe commands that pass one. Effort S.

## PROPOSALs

- PROPOSAL-1 After the shell nuke warning is answered Yes (Windows) and in any case with no Undo, the status should say it was deleted for good
  ("Deleted X permanently") instead of the generic `explorer_deleted`. Needs `trashUndo` to return a flag. S.
- PROPOSAL-2 `applyWorkspace` toast (commands.go:184-200) always offers "Open pagezero.toml", also for load errors that are not about the file
  (unreadable folder): the click shows only an `error_open` status. Offer it only for ParseError / ValidationError. S (low, not reproduced).

## Checked and fine

- Machine selector and drive code TOML refusals (`tomlFailed`, `tomlErrPos`): unchanged behaviour, positions from toml.ParseError or validation issue.
- Disk tab PL toolbar wraps; Git panel PL (pagezero-dark-pl-git): labels fit at 1280, Fetch/Pull/Push/Odśwież in one row, loanwords as agreed.
- Undo Delete stack, submenu, text restore: code and tests consistent; `Bytes()` copies, so the saved text is safe after the doc is freed.
- Windows by reading: ErrCancelled is only returned from the trash path; no other caller of `MoveToTrashUndo` besides `expDelete`.
- Lua, external tools: diff only removed the per-row "checking" text; no new finding.
