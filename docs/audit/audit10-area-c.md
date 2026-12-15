# Audit 10, area C (graphics, SID/music, disk/tape, Git, tools, Lua, machine selector, TOML errors, Undo Delete, Recycle Bin/trash, raw error guard)

Worktree, branch f22-audit-c at main e7364920 (after the audit 9 fixes). Read-only (git status clean before the report).
Diff a5124977..e7364920 (34 files) read for the area.
Tests run, all green: `go test ./internal/ui/... ./internal/ide ./internal/project ./internal/gitrepo ./internal/tools ./internal/i18n ./internal/music ./internal/gfx/...`.
`GOOS=windows go vet ./internal/ide ./internal/ui` clean. Screenshot tests run with PZ_SHOTS into a temp dir (own window, synthetic data, EN and PL);
looked at c64-en/pl-900-tiles, pagezero-dark-pl-900-import, pagezero-dark-pl-git, pagezero-dark-pl-tools, pagezero-dark-en-confirm-delete-800,
pagezero-dark-pl-confirm-unsaved-800. VICE not started. A throw-away test (removed again) ran `project.Parse` and `tomlFieldLine` on a real validation error.
Windows items are by reading only: "unverified".

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 7.

- All PROBLEM and PROPOSAL items of audit 9 area C are Fixed, except PROPOSAL-5 (Polish Git terms, Partly). No regression found.
- PROBLEM-1 (both OS): after Ctrl/Cmd-clicking a row OFF a multiple selection, Delete takes only that row. `expSelectToggle` (explorer_disk.go:332-346)
  removes the row from `e.multi` but sets `e.sel = n`; the row is still drawn selected (explorer.go:1184 `rw.n == e.sel || e.multi[rw.n]`), the Delete
  key reads `e.sel`, and `expDeleteTargets` (explorer.go:531) sees `!e.multi[n]` and returns `[n]`. So with rows A, B, C, D selected and a Ctrl-click
  on D, the user sees four highlighted rows, but Delete asks about D alone, the row they just deselected. The modal names D, so nothing is lost silently,
  but it is the wrong file. Fix (S): after the toggle-off, move `e.sel` and `e.anchor` to a row that is still in `e.multi` (and clear `e.multi` when one row is left).
- PROBLEM-2 (both OS, PL and EN): the new "jump to the key" of a validation error does not work for unknown keys inside `[[targets]]`, the most common typo.
  The toml library reports undecoded keys without array indices (`targets.bogus`), while `tomlFieldLine` (tomlguard.go:168-260) stores array tables as
  `targets[0].bogus`. The walk-up at the end (tomlguard.go:245-256) then asks for `targets`, which is not stored either, so the result is 0 and the file opens at line 1
  (verified with a real `project.Parse`: `targets.bogus` gives line 0, `build.foo` gives 8). Fix (S): also store each key under its index-less name
  (`targets.bogus`, first line wins, or a list of lines), so the lookup finds it. While there, build the map once per error and resolve every issue from it;
  today `tomlErrPos` (tomlguard.go:140-150) rescans the whole file (up to 1 MiB) for each unresolved issue, on the UI thread, and every unknown key is an issue.
- PROBLEM-3 (both OS): a partly failed multi delete reports success in the toast and the failure only in the status bar. `expDeleteNodes` (explorer.go:629-631)
  overwrites `s.status` with the first error after `trashToast` showed "Deleted 2 items" with Undo; which items stayed, and how many, is not said. Fix (S): when
  `firstErr != nil` and some items went, make the toast text "Deleted 2 of 3 items; X: reason" (or add a second error toast naming the first failed item).
- Windows (by reading): delete no longer silently shows "Deleted X" without Undo, see PROPOSAL-2 of audit 9.

## Re-check of audit 9 area C

- PROBLEM-1 Delete ignores the multi-selection: Fixed, with the exception of PROBLEM-1 above. `expDelete` (explorer.go:518) goes through `expDeleteTargets`
  (explorer.go:529-559): the multi-selection when the row is in it, without the root, disk image entries and items inside another selected folder (prefix test on
  `PathKey`, linear in the pairs but bounded by the visible rows). One modal with the count and up to six names plus "…" (explorer.go:696-707), the dirty check over every
  path with dedupe (explorer.go:662-672), one grouped Undo entry (`groupUndo`, explorer.go:734-753). Partial failures: moved items are closed and reloaded, `ErrNoTrash` items get one
  "delete permanently?" modal, other errors go to the status bar (see PROBLEM-3). Tests f21c_delete_test.go, all pass.
- PROBLEM-2 raw decoder text in the import dialog: Fixed. Sentinels `ErrFormat`, `ErrTooBig`, `ErrEmpty` (convert/decode.go:38-47) are wrapped with `%w`; `importErrText`
  (gfx_import.go:281-293) gives translated texts (`gfx_import_err_format`, `_big` with the limits, `_empty`, en.toml:247-249, pl.toml:247-249) and otherwise `osErrText`. It is the only
  `convert.Decode` caller (gfx_import.go:267). Tests f21c_import_err_test.go and decode_test.go.
- PROBLEM-3 Undo Delete reopens only text tabs: Fixed. `openPathsUnder` (explorer.go:862-880) walks `s.groups()` tabs by `t.path()`, deduplicated; `undoDelete` (explorer.go:840-849)
  restores text with unsaved edits through `openFile` and reopens everything else with `s.openPath`. Residual: only a note, tab order and cursor position are not restored (not a finding).
- PROPOSAL-1 default button with lost changes: Fixed. `def: !lost` on "Move to the trash" and `def: lost` on Cancel (explorer.go:687, 696).
- PROPOSAL-2 Windows "Deleted X, no Undo": Fixed. `trashToast` (explorer.go:898-903) shows `explorer_deleted_no_undo` as toast and status when `undo == nil` (en.toml:529, pl.toml:529).
  Unverified on Windows. See PROPOSAL-6 for the mixed multi case.
- PROPOSAL-3 Undo Delete list names the folder: Fixed. `undoDeleteLabel` (explorer_undolist.go:19-27) gives "main.asm (src/lib)". See PROPOSAL-3 for multi deletes.
- PROPOSAL-4 tile usage line and live hint at 900 px: Fixed. `usageSummaryLevel` (tiles.go:585-607) picks the first of three wordings that fits (tiles.go:464-469), the live hint is clipped with `textW`
  (tiles.go:1536). In c64-en-900-tiles and c64-pl-900-tiles both counts are visible (PL uses the short form "zn. 84/84, kaf. 77/77"); the live hint fits in both languages.
- PROPOSAL-5 Polish Git terms: Partly. Stash is now one term ("Usuń stash…", "Stash", "Odłóż zmiany (stash)…", pl.toml:2788, 2887-2928); merge is "Scal" everywhere (pl.toml:2835, 2883, 2894, 2904-2907);
  `TestPolishGitTermsAreConsistent` (polish_test.go:224) pins "schowek", "wyślij" and "merge" as errors. Not decided away: the push and pull buttons, see PROPOSAL-1 below. "Amend" is an owner decision.
- PROPOSAL-6 ASCII "..." in UI strings: Fixed for the locale files. `TestNoAsciiEllipsis` (i18n_test.go:257) forbids a leading or trailing "..." (BASIC keywords and `mem[...]` are exempt).
  One Go literal is left, PROPOSAL-5 below.
- PROPOSAL-7 trash on another file system: Fixed, with notes. `trashFailed` (trash_unix.go:104-121) sends EXDEV to `trashInVolume` (trash_unix.go:158-196) and returns EACCES/EPERM as the permission error instead of
  `ErrNoTrash`; `mountPoint` (trash_unix.go:124-148) walks up while the device id is the same (bounded to 4096 steps). macOS: `<top>/.Trashes/<uid>`, Linux: `<top>/.Trash-<uid>/{files,info}` with the
  `Path=` of the info file relative to the mount and percent-escaped. `mkOwnDir` and `ownDir` (trash_unix.go:199-216) use `Mkdir` (no link followed) and then `Lstat` for "directory, no symlink, owned by me".
  Failures to create the folder give `ErrNoTrash` (the "delete permanently?" question), which is the right fallback on exFAT or NTFS mounts that report another owner. Tests trash_unix_test.go all pass.
  By reading, no bug: a failed info write or rename removes the info file, `uniqueIn` avoids clashes, undo renames back and removes the info file. Edge, not reported: if a parent component of the project path is a
  symlink to another volume, `mountPoint` stops at the link and the trash folder lands inside the project folder tree of that volume.
- PROPOSAL-8 validation errors open at line 1: Partly. `tomlErrPos` (tomlguard.go:129-152) now takes the file text, and `tomlFieldLine` jumps to key, table header or the nearest parent. It handles `[table]`,
  `[[array]]` with indices, nested tables below an array element, dotted keys, quoted key parts, CRLF, comments and `"""` / `'''` multi-line strings (test f21c_toml_test.go covers them) and is one pass (map per line, no regex).
  Known limits stay as documented in the comment (no inline tables, multi-line arrays whose lines start with `[`). The real gap is PROBLEM-2 above.

## New PROBLEMs

- PROBLEM-1 Delete after Ctrl/Cmd-deselect takes only the deselected row: see Key findings. explorer_disk.go:332-346, explorer.go:531, explorer.go:1184. Effort S.
- PROBLEM-2 TOML key jump misses unknown keys in array tables and rescans per issue: see Key findings. tomlguard.go:168-260, :140-150. Effort S.
- PROBLEM-3 Partly failed multi delete says "Deleted N items" and hides the failure in the status bar: see Key findings. explorer.go:629-631, :885-910. Effort S.

## PROPOSALs

- PROPOSAL-1 Polish Git buttons still say "Push" and "Pull" while the menu says "Wypchnij (push)" and "Ściągnij (pull)" and the tag button "Wypchnij tagi" (pl.toml:2759-2760, 2775-2778, 2886, 2896).
  Seen in pagezero-dark-pl-git: "Fetch  Pull  Push" next to "Zatwierdź i push". The owner decision is "wypchnij" for push, so the buttons "Push" (pl.toml:2776), "Zatwierdź i push" (pl.toml:2778) and the messages
  "Push odrzucony" (pl.toml:2832), "następny push" (pl.toml:2950) are the loose ends. Suggest "Wypchnij" and "Zatwierdź i wypchnij"; keep "Pull" and "Fetch" only if the owner wants them as loanwords (then say so in a test). Effort S.
- PROPOSAL-2 "Don't ask again" now skips the question for a multi-selection too: `s.sess.TrashNoAsk && len(dirty) == 0` (explorer.go:675). A habit built on single files turns a mis-click selection of 30 rows into an immediate delete,
  without Undo on Windows. Ask when `len(nodes) > 1` regardless of the flag. Effort S.
- PROPOSAL-3 The Undo Delete list label of a multi delete uses the folder of the first item only: "3 items (src)" when the items came from `src` and `assets` (explorer.go:893 `dir: filepath.Dir(nodes[0].path)`,
  explorer_undolist.go:19-27). Use the folder only when `len(e.dirs) == 1`. Effort S.
- PROPOSAL-4 The explorer context menu says "Delete" on a row inside a multi-selection (explorer.go:966, explorer_disk.go:453, 477) although Delete now takes all of them, while Rename and Duplicate in the same menu take only that row.
  Label it "Delete 3 items" (`explorer_items`) when `len(e.multi) > 1 && e.multi[n]`. Effort S.
- PROPOSAL-5 One ASCII "..." is left in a visible string: gitpanel.go:801 (`names = append(names, "...")` in the unsaved files list of the Git question). Use "…". Effort S.
- PROPOSAL-6 Windows only, by reading: when some items of a multi delete go to the Recycle Bin without an Undo function (not found in the bin) and others have one, `groupUndo` is built from the ones that have it
  (explorer.go:599-606, 619-622). The toast says "Deleted 3 items" with Undo, and Undo restores 2 of them silently. Count the items without Undo and say "Deleted 3 items, 1 without Undo". Effort S.
- PROPOSAL-7 `e.multi` keeps the deleted nodes after a delete (explorer.go:573-660 never clears it; only `e.sel` is dropped by `expApply`, explorer.go:221-223). Harmless for behaviour, but the stale selection counts for
  `len(e.multi) > 1` in the next click handling (explorer.go:1149) and keeps dead nodes alive until the next plain click. Set `e.multi = nil` after a successful delete. Effort S.

## Checked and fine

- Delete modal for several items: title, count, up to six names and "…" (explorer.go:696-707), danger path only through "Move to the trash"; with lost changes Cancel is the default (shot pagezero-dark-pl-confirm-unsaved-800 is the older single-file shot; the delete text wraps at 800 px in EN, pagezero-dark-en-confirm-delete-800).
- Polish count wording: "Przenieść do kosza elementy: 3?", "Usunięto elementy: 3", "Usunięto elementy: 3 na stałe" (pl.toml:527-534) read acceptably; the Windows no-Undo wording "bez możliwości cofnięcia" is the accepted one.
- `undoRetryable` and `groupUndo`: a retryable error (name taken, access denied, in use) wins over other errors and the entry is kept; successful items are not undone twice (`done[]`).
- Volume trash safety: no symlink is followed when the folder is created, ownership is checked, and `.Trashes` itself is only created with 0755 when missing, never taken over. `GOOS=windows go vet` is clean (trash_unix.go is not built for Windows).
- Picture import errors: a text file, a damaged PNG and a 0-byte file all show `gfx_import_err_format`; the dialog and the loading state are unchanged (pagezero-dark-pl-900-import).
- Tile/map editor: the usage fit loop measures at most three strings per frame; no allocation beyond the format calls.
- Machine selector, Tools dialog (pagezero-dark-pl-tools: scan note, key line, path field and buttons fit at 1280), Lua scripts, Git panel confirmations, disk tab, SID player: no code change since audit 9 in these files and no new finding.
- Raw error guard: rawerr_test.go passes; the new sites go through `osErrText`, `fileErrText` or keyed texts.
