# Audit 7, area C (graphics, SID/music, disk/tape, Git, tools, Lua, machine selector, TOML errors, undo delete, Recycle Bin, raw error guard)

Worktree audit7, detached at main f459ce6f. Read-only. Diff f4ae10ac..f459ce6f (45 commits) read for the area.
Tests run: `go test ./internal/ui/... ./internal/ide ./internal/project ./internal/gitrepo ./internal/tools ./internal/i18n ./internal/music`
all green. `GOOS=windows go vet ./internal/ide ./internal/ui` clean. Screenshot tests run with PZ_SHOTS (own window, synthetic data);
looked at disk-1-tab-and-explorer, git-changes, c64-pl-900-bitmap. VICE not started. Nothing run on Windows: every Windows item is by
reading and marked "unverified". Repo stayed clean (git status empty).

## Key findings (read first)

- All items of audit 6 area C are Fixed except two small leftovers (labels capitalisation, Fetch/Pull key hints) and one that moved
  (Windows nuke warning, see next point). Audit 6 BUG-1 (Windows silent permanent delete) is Fixed in code, but the fix has an
  unverified side effect (PROBLEM-1).
- PROBLEM-1 (Windows, unverified): `trash()` now passes `FOF_WANTNUKEWARNING` together with `FOF_SILENT|FOF_NOERRORUI`
  (internal/ide/trash_windows.go:151-155). Microsoft docs: the flag "partially overrides FOF_NOCONFIRMATION", i.e. the shell shows its
  own system dialog. That dialog is the OS one (not PageZero's modal), and if the user answers No the call returns 0 with
  `Aborted` set, which `shellTrashError` maps to `ErrNoTrash` (internal/ide/recyclebin.go:43-45). Result: user says No in the system
  dialog, then PageZero asks "Delete permanently?" again. Not data loss (the second question defaults to Cancel), but a double question.
  Whether the shell really shows the dialog with a null HWND and FOF_SILENT is unverified. Fix: map "aborted" to a new
  `ErrCancelled` that the UI treats as "do nothing, no message"; keep `ErrNoTrash` for the codes that mean "cannot recycle". Test with a
  real Windows run (file > bin size). Effort S.
- PROBLEM-2 (both OS, data): Edit > Undo Delete forgets the entry even when the undo fails for a recoverable reason.
  internal/ui/explorer.go:569-577 `undoDelete` removes the entry from `trashStack` before calling `e.undo()`. If the name is taken again
  (`ErrExists`: the user created a new file of the same name) the status says "already exists", the item is still in the trash, and Undo
  Delete is gone, so the user cannot rename the clash and retry. Fix: keep the entry on `ErrExists` (and on access denied); drop it only
  on success and `ErrNotInTrash`. Effort S.
- PROBLEM-3 (both OS, data, low): deleting a file whose tab has unsaved changes closes the tab with no question
  (internal/ui/tabs.go:693 `closePath` drops tabs; `expDelete` explorer.go:520-545 only asks "Move to trash?"). Undo Delete reopens the
  tab from the restored disk file, so the unsaved edits are gone for good. Fix: when `openPathsUnder` has a dirty doc, add the line
  "N open file(s) have unsaved changes that will be lost" to the confirm text (also in the no-ask path: force the question). Effort S-M.
- PROBLEM-4: raw error guard (internal/ui/rawerr_test.go) is much better than in audit 6 (it now counts `"Err": err`-style bare values
  per file, with a scanner test) but has gaps, see "Raw error guard" below. Effort S-M.
- Windows Recycle Bin: the audit 6 risks W1-W7 are all addressed in code (nuke flag, own-SID folder + recent-file scan, junction
  fallback, 32-bit compile guard, Windows disk-full codes `errno_windows.go:10`). Remaining by reading: PROBLEM-1, W8 below.

## Re-check of audit 6 area C

Audit 6 Key findings and new items:
- BUG-1 (FOF_NOCONFIRMATION nukes silently, false Undo): Fixed with caveat. `fofWantNukeWarning` added (trash_windows.go:34,155); when the item
  is not found after the move, `trashUndo` returns a nil undo, no Undo button (trash_windows.go:66-68). Test
  `TestDeleteOfLockedFileDoesNotOfferPermanentDelete` (trash_undo_test.go:98). Caveat: PROBLEM-1.
- W2 every shell failure is ErrNoTrash: Fixed. `shellTrashError` (recyclebin.go:41-55): only cancel, too deep, invalid files, name too long,
  unknown map to `ErrNoTrash`; access denied and sharing/lock violation map to `ErrInUse` ("fileerr_in_use" in both locales). Test
  `TestShellTrashError`. Residual: unknown codes become the English text "shell file operation failed (code 0x..)" (recyclebin.go:54); check that
  `fileErrText` hides it (low, see W9).
- W3 root listing denied, 50 000 file reads: Fixed. `ownRecycleDir` uses the token SID (trash_windows.go:75-82), `recentRecycleFiles` filters by
  mod time and caps at 64 (recyclebin.go:57-85). Test `TestRecentRecycleFiles`.
- W4 junction / subst / 8.3 name: Fixed. `EvalSymlinks` fallback on the parent folder (trash_windows.go:54-64). Unverified: `subst` drives that
  EvalSymlinks does not resolve.
- W5 32-bit layout: Fixed as a compile-time guard (trash_windows.go:17-19). Check: `GOOS=windows GOARCH=386 go vet ./internal/ide` fails
  only in other packages (internal/lang/asm/parse.go:494 `1<<40` overflow, internal/vice/binmon/history.go:277), so 386 is not buildable
  anyway; fine.
- W6 closed tab does not return, one toast slot: Fixed. `trashStack` (10 entries, explorer.go:536-545), `reopen` list,
  Edit > Undo Delete with the name in the title (cmdtitles.go:132-135, menu.go:275). Tests `TestTrashUndoReopensClosedTab`,
  `TestUndoDeleteCommandBringsBackTheLastTwo`. Residual: PROBLEM-2, PROBLEM-3.
- W7 Windows disk-full codes: Fixed (`errno_windows.go:10`, used by errtext.go `errnoDiskFull`).
- TestRecycleBinUndoWindows still only with PAGEZERO_TEST_RECYCLE=1 (trash_windows_test.go:14), never run here. Still not covered: file too
  large, bin disabled, two deletes of the same name, folder.
- N-A raw OS text in `error_open`, `error_settings`, `sfx_*`, `gfx_import_failed`, `status_pack_*`: Fixed. `osErrText` is used by all
  `error_settings` (17 sites, grep) and `error_open` (checked commands.go:206, gotoaddr.go:60). Raw `"Err": err` count in non-test
  files: 6, all allowed strings from tools. One more: `gametests.go:368` `fmt.Sprint(err)` is allowed in the guard list as "fixed on its branch";
  verify it is not an OS error (it shows in `gt_cannot`).
- N-B Git labels: Mostly fixed. All Git buttons now use "…" (grep: Clone, Trust folder, New branch, Delete, Delete Tag, Drop Stash, Merge,
  New tag, Stash, Rebase, Cherry-pick, Revert). "Stash" now "Stash now" vs "Stash…" (`git_btn_stash_quick`). Left: capitals still mixed
  ("New tag…" vs "Delete Tag…" vs "Drop Stash…", "New branch…"). Effort S (sentence case everywhere: "Delete tag…", "Drop stash…").
- N-C `disk_run_no_project`: Fixed, new text "Run disk starts VICE for the C64; this project is for another machine." (en.toml:2082, pl.toml:2083).
- N-D TOML syntax: Fixed for the refusals. `tomlFailed` (tomlguard.go:98-120) shows a toast with "Open pagezero.toml" that opens at line:col
  (TOML parse position or validation issue), used by machine selector and drive code (machine_sel.go:113,116; drivecode.go:72,75).
  Load errors go to the Problems panel as rows with Line/Col (commands.go:216-226) and `prj_syntax_at` / `prj_syntax_plain` translate the
  message (prjmsg.go, prjmsg_test.go). Residual: the toast has no action when no project is open (`s.ws.Project == nil`), fine; see P-1.
- N-E Amend then Push: Fixed (gitpanel.go:400, 890; test `TestAmendedPushRefusalSaysForcePush`).
- N-F docReloaded undoable: Fixed (`buf.ClearHistory()` tomlguard.go:72; test `TestDocReloadedIsNotUndoable`).
- P1 toast "Open pagezero.toml": Fixed (see N-D). `settings_dialog` does not write pagezero.toml, so no case missing.
- P2 disk key legend: Fixed. Line "Keys: Enter run, R run disk, I import, E export, F2 rename, Del delete" under the header
  (en.toml:2046; seen in shot disk-1).
- P3 Import several paths: Fixed (diskcmd.go:421 splits the typed path on commas; `askImportPath`). Not checked: a path that
  itself contains a comma (rare; Windows paths may), see N-3.
- P4 global Fetch/Pull keys: Fixed (keymap.go:220-221, 517-518; Mac Cmd+Alt+`,` / `;`, others Alt+Shift). Residual: P-2.
- Audit 6 leftovers outside the list: Disk Import "Browse" still has no start folder (upstream chooser limit, unchanged);
  multiplexer/animation only in ACME tests (unchanged); calculator stays a window (owner decision).

## Raw error guard (internal/ui/rawerr_test.go)

It now has two checks: `.Error()` count per file (`rawErrorUses`) and `"Err": <bare value>` count per file (`rawErrorArgs`, with a scanner
test). It does NOT catch every raw error path. Gaps by reading (none produced a user-visible hit today; grep found no live example):
- G1 Only the key `"Err"` is scanned. A different key (`"Reason": err`, `"Msg": err`, `"Detail": err`) passes. Grep found none now. Fix:
  scan every `map[string]any{... : <bare ident named err/e/*.Err>}` or ban any ident named `err` inside a `TF(` call. S.
- G2 `fmt.Sprintf("...%v", err)` / `%s` / `%w` and `err.Error` without parens are not scanned (grep: 0 live uses; `xtools.go:572` logs only).
  Fix: count `, err)` inside Sprintf/Errorf/`status =` lines. S.
- G3 The count is a per-file number, so swapping a checked use for a new raw one in the same file stays green; two edits that cancel out
  pass. Fix: key the allowlist by file plus the trimmed line text. S.
- G4 Errors from `s.tr.T(...)` text of external tools are indistinguishable by this scanner (`"Err": firstLine(err)` is accepted by
  design: `firstLine` of a tool message is English). Accepted.
- G5 Bare values via a variable (`msg := err.Error()` is counted by the first test, but `msg := fmt.Sprint(err)` is not, only
  when placed directly in `"Err":`). S together with G2.
- G6 The allowlist entry `gametests.go: 1 // fmt.Sprint(err)` and the "track B" group (`dock_*.go` etc.) say "fixed on its branch"
  but are already merged to main; the comment is stale and the entries now protect nothing about the claim. Re-check the five dock
  files and `gametests.go:368`, then remove the entries or write the real reason. S.
- Real raw English leak left by reading: `shellTrashError` default text (W9). Not covered by any guard because it is built in internal/ide.

## New items (since audit 6)

BUG
- none confirmed. (PROBLEM-1 could become a BUG on Windows if the shell dialog shows in English with an Abort loop; unverified.)

PROBLEM
- PROBLEM-1 system nuke dialog plus double question (Windows, unverified). S. See Key findings.
- PROBLEM-2 `undoDelete` forgets the entry on `ErrExists`. S. See Key findings.
- PROBLEM-3 deleting a dirty tab loses unsaved edits without warning. S-M.
- W8 (Windows, unverified, low): `trashUndo` matches the entry by exact original path after `EvalSymlinks` on the parent only. A path in a
  folder with different case is fine (case-insensitive), but a path under a `subst` drive that EvalSymlinks leaves unresolved still fails
  to match and shows no Undo (safe: no wrong item). Fix: also try matching by base name and parent folder name when exactly one candidate
  is within the 5 s window. S.
- W9 (low): unknown shell code gives English "shell file operation failed (code 0x..)" (recyclebin.go:54). If `fileErrText` has no case for
  it, the status shows that English text in a Polish sentence. Fix: wrap a sentinel `ErrTrashFailed` translated by `fileErrText`
  ("could not move to the Recycle Bin, code 0x.."). S.
- N-1 Git label capitals still mixed ("New tag…", "Delete Tag…", "Drop Stash…", "New branch…"). S.
- N-2 Disk toolbar at 1280 px with the explorer open is full: "Lock" ends at x=1272 in shot disk-1 (17 buttons). In Polish and with
  the tape/partition buttons this will clip or wrap; no Polish disk shot exists. Fix: add a PL disk shot to `TestDiskScreenshots`, and let
  the toolbar wrap to a second row or move rare buttons (ID, Type, Lock) into an overflow menu when it does not fit. M.
- N-3 Disk Import path question splits on commas, but Windows and macOS file names may contain commas; no quoting rule is shown in the
  question text. Fix: accept a quoted path `"a,b.prg"` and say "separate with commas, quote names with commas". S.

PROPOSAL
- P-1 Toast "Open pagezero.toml" also when the project has no valid pagezero.toml (broken file at open): today that case lists problem rows
  but the status line gives no one-click open. Effort S: add the same action to the "project failed to load" toast.
- P-2 Fetch and Pull buttons in the Git panel header show no key hint in their tooltips (gitpanel code uses no `CmdGitFetch` for tooltips;
  the keys exist). Add the real binding via the same helper that the disk buttons use. S.
- P-3 Undo Delete: show how many entries remain and offer a submenu "Undo Delete > name" for the last 10 (stack exists). M.
- P-4 Windows: add a manual test checklist to docs (file larger than the bin limit, drive with bin off, locked file, two deletes of the
  same name, folder, junction project) because TestRecycleBinUndoWindows is opt-in and covers only the easy case. S.

## Checked and fine
- Disk tab: legend, buttons with reasons, multi-path import, run without project (disk_run.go). Git panel: Diverged banner, Commit and Push,
  Amend label, Fetch/Pull/Push/Refresh in one row at 1280 (shot git-changes). Graphics editor PL (shot c64-pl-900-bitmap): labels fit, no
  English text seen. Machine selector refusals and TOML guard `tomlEditBlocked` unchanged and tested.
- Keys: Fetch/Pull bindings do not clash in the existing duplicate-binding tests (go test green).
- Recycle Bin parser: length checks, NUL stop, surrogate handling unchanged from audit 6; matcher still never guesses.
- Bounds in `recentRecycleFiles` (64 candidates, 64 KB per $I file, insertion sort on a short list).
