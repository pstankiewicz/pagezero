# Audit 11, area C (graphics, SID/music, disk/tape, Git, tools, Lua, machine selector, TOML errors, Undo Delete, Recycle Bin/trash, raw error guard)

Worktree, branch f23-audit-c at 3ed9a2fb (main after the audit 10 fixes). Read-only (git status clean before the report).
Diff e7364920..3ed9a2fb (25 files) read for the area, plus the surrounding code of the explorer click handling and `expDeleteNodes`.
Tests run, all green: `go test ./internal/ui/... ./internal/ide ./internal/project ./internal/gitrepo ./internal/tools ./internal/i18n ./internal/music ./internal/gfx/...`.
`GOOS=windows go vet ./internal/ide ./internal/ui` clean. Screenshot tests run with PZ_SHOTS into a temp dir outside the repo (own window, synthetic data, EN and PL);
looked at pagezero-dark-pl-git and pagezero-dark-pl-confirm-delete-800. VICE not started. Windows items are by reading only: "unverified".

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 0, PROPOSAL 5.

- All three PROBLEMs and all seven PROPOSALs of audit 10 area C are Fixed (two with a small residual, see PROPOSAL-3 and PROPOSAL-4 below). No regression found.
- The new code holds up under a close read: `expSelectToggle`, `tomlFieldLines`/`tomlLookup`, the partial delete toast, "always ask for 2+ items", the Undo Delete label,
  `plCount`, the pruning of `e.multi` and the Polish Git verbs all behave as intended (details in the re-check).
- The only finding with a runtime cost is PROPOSAL-1: `expDeleteTargets` is quadratic in the selection and is now also called when the context menu is built.
- Windows (by reading): "M without Undo" is counted correctly, but it is dropped from the toast when the delete also partly failed (PROPOSAL-2).

## Re-check of audit 10 area C

- PROBLEM-1 Delete after Ctrl/Cmd-deselect takes only the deselected row: Fixed. `expSelectToggle` (explorer_disk.go:332-367) now moves `e.sel` and `e.anchor` to the first row of `e.rows`
  that is still in `e.multi` (fallback: any member of the map), and clears `e.multi` when the last row goes off (`sel = anchor = n`, so the row stays the one selected row).
  Checked the click handler (explorer.go:1213-1232): `inMulti` is `len(e.multi) > 1 && e.multi[n]`, so a Ctrl-click on a row of a 2+ selection leaves `e.sel` alone and the toggle decides;
  with one member left (`len == 1`) the next Ctrl-click on another row adds it (multi is non-nil, so `prev` is not added twice), and a Ctrl-click on the last member clears multi.
  `expDeleteTargets` with `len(multi) < 2` returns `[sel]`, which is the remaining row. A stale anchor after a delete is handled by `expSelectRange` (explorer_disk.go:375, `indexOf(anchor) < 0`).
  Test TestSelectToggleOffMovesSelection (f22c_fix_test.go:15) passes. Edge, fine: `sel` jumps to the first selected row, which can be off screen (no scroll-follow on mouse clicks, same as before).
- PROBLEM-2 TOML key jump misses unknown keys in array tables, and a rescan per issue: Fixed. `tomlFieldLines` (tomlguard.go:199-287) stores every key and header both with indices and
  without (`put`, `tomlStripIndex`, first line wins); `tomlErrPos` builds the map once per error (tomlguard.go:143-151) and `tomlLookup` (tomlguard.go:289-310) walks up to the parent.
  Checked: `targets.bogus` finds the key in either element (first wins, and a key only in element 2 is found there); `targets[1].x` with a missing key falls to `targets[1]`, then `targets`;
  `[[targets]]` followed by `[targets.opts]` gets the right index per element; CRLF is trimmed per line; dotted keys and quoted parts go through `tomlSplitKey`; `"""`/`'''` values are skipped
  (a one-line `"""x"""` does not open a block). Linear: one pass over the text, `tomlStripIndex` is linear in the key, the walk-up is linear in the field length. The map is built only
  on the error path (callers commands.go:192 and tomlguard.go:104), once per error. Known limits unchanged and still documented (no inline tables, multi-line arrays whose lines start with `[`;
  a line inside a multi-line array that contains `=` adds a junk key, harmless because the first match wins and no field is named like it). Test TestTomlFieldLineIndexless passes.
- PROBLEM-3 Partly failed multi delete says "Deleted N items": Fixed. `expDeleteNodes` counts failures (`failed`, `firstFail`, explorer.go:611-627) and passes a `trashNote` to `trashToast`
  (explorer.go:663-666). With `failed > 0` the toast is a warning "Deleted 2 items; 1 failed, first: Alpha.bas (reason)" (explorer.go:940-943, en.toml:531, pl.toml:531); the status bar still
  gets the error. Items that need the permanent-delete question are not counted as failed and get their own modal afterwards, which is right. The toast wraps, so a long reason is readable.
  Test TestPartialDeleteToast passes. Residual: PROPOSAL-2 and PROPOSAL-5.
- PROPOSAL-1 Polish Git buttons: Fixed for the verbs. `git_btn_push` is "Wypchnij", `git_btn_commit_push` "Zatwierdź i wypchnij" (pl.toml:2779, 2781), the rebase message says "następne wypchnięcie"
  (pl.toml, git_rebase_message), and `polish_test.go` forbids a leading or trailing "push" on both buttons. The noun stays in "Push odrzucony" and "force push" as decided. Both buttons fit in
  pagezero-dark-pl-git (1280 px): "Fetch Pull Wypchnij Odśwież" and "Zatwierdź wszystko / Zatwierdź i wypchnij / Amend: wył." do not clip. Residual: PROPOSAL-4.
- PROPOSAL-2 "Don't ask again" skipped the question for a selection: Fixed. explorer.go:716 `... && len(dirty) == 0 && len(nodes) == 1`. Test TestNoAskStillAsksForSelection passes.
  The modal for 2+ items still offers "Don't ask again" when there is nothing dirty; pressing it deletes and sets the flag, which then only applies to single files. Fine.
- PROPOSAL-3 Undo Delete label of a multi delete: Fixed. `undoDeleteLabel` returns the bare name when `len(e.dirs) > 1` (explorer_undolist.go:20); one folder still gives "3 items (src)".
- PROPOSAL-4 "Delete 3 items" in the context menu: Fixed for the normal menu. `deleteMenuLabel` (explorer.go:562-568) uses `expDeleteTargets`, so the label shows the real count (after the
  root, disk entry and inside-folder filters), and the menu item at explorer.go:1024 uses it. Residual: the disk image container menu still says "Delete", PROPOSAL-3 below.
- PROPOSAL-5 ASCII "..." in the Git unsaved list: Fixed (gitpanel.go:801 is "…").
- PROPOSAL-6 Windows "3 items, 1 without Undo": Fixed, unverified on Windows. `noUndo: len(ok) - len(undos)` (explorer.go:663) and `explorer_deleted_some_no_undo` (en.toml:530, pl.toml:530) are used when
  `undo != nil` (explorer.go:937). When nothing has an Undo, the existing "Deleted X, no Undo" is used. Residual: PROPOSAL-2.
- PROPOSAL-7 stale `e.multi` after a delete: Fixed. explorer.go:652-657 removes the deleted nodes from `e.multi` and sets it to nil when empty (only the nodes that really went, so rows left
  after a partial failure stay selected, which is right).
- New items from the audit 10 fixes in this area: `plCount` (explorer.go:584-595) is right for 1, 2-4, 5-21, 22-24, 102, 112, 111 and 0 (forms 0 / 1 / 2); `deleteLabel` uses
  "elementy" for form 1 and "elementów" otherwise ("3 elementy", "5 elementów", "12 elementów", "22 elementy", "112 elementów"); the single-item case returns the name before the plural is asked.
  English has the same text for both forms. `TestPlCount` passes. The modal text is now "Przenieść 3 elementy do kosza?" plus the names (old key `explorer_delete_confirm_many` is gone from both locales).
- Dock "why is this off" reasons (dockbtn.go:129-164, profile.go, vicline.go, coverage.go): all six keys exist in EN and PL (`prof_off_nosession`, `prof_busy`, `cov_off_sampling`, `cov_off_nodata`,
  `off_nothing_running`, `tl_off_nodata`, `vic_off_nodata`); Record, Capture and Clear carry the reason as tip, and the visible info line shows it when no other text is there. Tests pass.

## New problems

None found. Nothing in area C is a BUG or a PROBLEM in this audit.

## PROPOSALs

- PROPOSAL-1 `expDeleteTargets` is quadratic in the selection (explorer.go:545-559): for each of k selected rows it runs `ide.PathKey(o.path)` (a `filepath.Clean` plus `ToLower` with an allocation)
  for each of the other k rows. It was already on the Delete path; `deleteMenuLabel` (explorer.go:563) now also runs it every time the context menu opens on a selected row. A Shift-range
  over a large expanded folder (a few thousand rows) means millions of `Clean`/`ToLower` calls on the UI thread (estimated, not measured: some hundreds of ms to seconds). The project rule is
  "keep everything linear". Fix (S): compute `PathKey` once per node into a `map[string]bool` of selected keys, then for each node walk up its `parent` chain (or trim path elements) and test the
  map; that is linear in rows times depth.
- PROPOSAL-2 Windows only, by reading: when a delete both partly failed and had items without Undo, the toast shows only the "failed" text. `trashToast` (explorer.go:937-943) lets `note.failed > 0`
  overwrite the `explorer_deleted_some_no_undo` / `explorer_deleted_no_undo` text, and the `s.status = text` of the no-Undo branch (explorer.go:958-961) is overwritten by the error anyway. The user
  sees "Deleted 2 items; 1 failed ..." and no Undo button, without being told why. Fix (S): append the no-Undo note to the partial text, or add `NoUndo` to `explorer_deleted_partial`
  ("..., 2 without Undo"). Rare combination, so cosmetic.
- PROPOSAL-3 The context menu of a disk image file (`n.cont`, explorer_disk.go:474) still says "Delete" although `expDelete` takes the whole multiple selection when that image is in it
  (`expDeleteTargets` keeps image files; only their entries are dropped). Use `s.deleteMenuLabel(n)` there as in explorer.go:1024. Effort S. (The entry menu at explorer_disk.go:498 is fine: entries
  are never part of a multi delete.)
- PROPOSAL-4 Polish Git row reads "Fetch  Pull  Wypchnij" (pagezero-dark-pl-git): the neighbouring buttons are loanwords and the push button is the verb, while the menu says "Ściągnij (pull)"
  (pl.toml:2762, 2778). Not an owner decision issue (only the push verb was decided). Either say so in the glossary test and keep "Pull"/"Fetch", or use "Ściągnij" for the button so the pair
  matches ("Ściągnij  Wypchnij"). Effort S. Optional.
- PROPOSAL-5 A delete that fails completely (no item went, e.g. access denied or file in use) only writes to the status bar (explorer.go:674-676, bottom left, small, replaced by the next event),
  while a partial failure now gets a warning toast. Make the all-failed case use the same warning toast ("Could not delete X: reason" or the partial text with 0 deleted) so the
  two cases look alike and the error is not missed. Effort S.

## Checked and fine

- Delete modal for several items: count in the title text, up to six names plus "…", Cancel is the default only when changes would be lost for good (explorer.go:726-735); shot
  pagezero-dark-pl-confirm-delete-800 shows "Przenieść main.asm do kosza?" with the unsaved-file warning wrapped within the 800 px dialog, "Przenieś do kosza" as the default button.
- `trashNote` and `groupUndo`: the Undo entry is made only from items that have an undo function; `done[]` still protects against double undo; the entry name comes from the items that went
  (`names`), so the label and the Undo status ("Restored 2 items") match what was deleted, not what was selected.
- Ctrl/Cmd-click on the only selected row keeps it selected (multi is cleared, `sel` stays); a plain click clears `multi` and the anchor (explorer.go:1229).
- Polish Git glossary: "Scal", "Wypchnij", "Wypchnij tagi", "Ściągnij (pull)", "Odłóż zmiany (stash)", "Rebase", "Amend" are consistent with the owner decisions; remaining "Push"/"Pull" are nouns in sentences.
- Volume trash, picture import errors, tile/map editor, Tools dialog, Lua scripts, machine selector, disk tab, SID player: no code change since audit 10 in these files and no new finding.
- Raw error guard: rawerr_test.go passes; the new sites use `fileErrText` and keyed texts (`explorer_deleted_partial` gets `s.fileErrText(firstErr)`).
- Windows vet clean; no Windows-only code was changed except what is shared (explorer.go, trash toast).
