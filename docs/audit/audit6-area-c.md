# Audit 6, area C (graphics, SID/music, disk/tape, Git, tools, Lua, machine selector, palette, Recycle Bin undo)

Worktree audit6, detached at main f4ae10ac. Read-only. Method: code reading with file:line; diff 5e75941a..f4ae10ac read for the area.
Tests run: `go test ./internal/ui/... ./internal/project ./internal/gitrepo ./internal/tools ./internal/ide ./internal/i18n ./internal/music`
(all green; one run overlapped with a second copy of itself and showed a TempDir cleanup failure in TestViceBarAndResume, which then
passed alone and 15 times in a row: not a real failure). `GOOS=windows go vet ./internal/ide`: clean. Overlay tests (nothing written
to the repo): commands without a palette category: 0 of 304; duplicate (key, modifiers) in VS Code and JetBrains, Windows/Linux and
Mac (104/121 and 99/119 bindings): none. Screenshots from existing tests (disk, git changes, stash, tags looked at).
VICE not needed. Nothing run on Windows: every Windows item is by reading and marked "unverified".

## Key findings (read first)

- All 8 proposals and 8 new problems of audit 5 area C are now Fixed or Mostly fixed. Both audit 5 BUGs (set-aware Replace) are Fixed
  with tests (setreplace_test.go). Left from audit 5: Disk Import "Browse" still cannot start in a folder (upstream limit; a project
  path question now precedes it), multiplexer and animation run only in real VICE for ACME, Create from... and Calculator window
  (both on purpose).
- BUG-1 (new, Windows, by reading, data loss): `trash()` in internal/ide/trash_windows.go:151-153 passes `FOF_NOCONFIRMATION`. With that flag
  the shell deletes for good, with no question, a file too big for the Recycle Bin and any file on a drive whose bin is switched off,
  and still returns 0. The user was asked only "Move to trash?". After that `findRecycle` finds nothing and the toast still offers
  Undo (trash_windows.go:55-57), which can only answer "no longer in the Recycle Bin". Fix: add `FOF_WANTNUKEWARNING` (0x4000) so the
  shell refuses instead of nuking, map it to ErrNoTrash (the existing "delete for good?" modal appears), and return a nil undo when the
  entry is not found. Effort S.
- PROBLEM (new, Windows): every failure of `SHFileOperationW` becomes `ErrNoTrash` (trash_windows.go:147-153), so a file locked by
  VICE or an antivirus gets the modal "no trash available, delete permanently?". The permanent delete then fails with another error.
  Fix: only too-long paths and the "cannot recycle" codes are ErrNoTrash; return the real code (translated "in use") otherwise. Effort S.
- PROBLEM (new, Windows, unverified): `findRecycle` lists `<vol>\$Recycle.Bin` (trash_windows.go:63-79). On Windows a standard user
  may be refused the listing of that root; then the undo is always "not found" and the feature silently never works. It also reads up
  to 50 000 `$I` files on the UI thread, once per delete. Fix: go straight to `<vol>\$Recycle.Bin\<own SID>` (`os/user.Current().Uid`
  is the SID on Windows) and read only entries whose `DirEntry.Info().ModTime()` is within the last 10 s. Effort S-M.
- PROBLEM (new): "raw English OS text" is fixed for `error_save` but not for its siblings. `error_open` (about 25 uses), `error_settings`
  (about 15), `sfx_save_failed` (6, music_sfx.go:332-409), `gfx_import_failed`, `gfx_data_error`, `status_pack_*` still print Go's
  "open /x: permission denied" inside a Polish sentence. The raw-error test counts only `.Error()`, not `"Err": err`. Effort M (mechanical:
  `s.osErrText(err)`; add a test that counts `"Err": err}` per file).
- PROBLEM (new): the new TOML line and column are shown only in a status line (machine, drive code, settings), with no way out. The
  text says "the file has a mistake in line 4, column 6" and the user has to find the file. Loading a project with a broken
  pagezero.toml still shows the English text of the TOML library and the line only (project.go:455-458 keeps `Col` but prjmsg shows the
  raw arg). Fix: a toast action "Open pagezero.toml" that opens at line:col; translate the syntax message. Effort M.

## Re-check of audit 5 area C

### BUGs
- BUG-1 "Use name-2" breaks tile/charset base names: Fixed. outfile.go:84-106 `freeSetBase` numbers the stem so every file keeps
  its suffix; gfx_tiles_export.go:78-92 stores the chosen base as `Out`; gfx_export.go:151-165 passes `base+".bin"`.
  Test setreplace_test.go.
- BUG-2 set guard looks at one file: Fixed. `setExists` (outfile.go:72-81) checks `tileSetSuffixes()` (4 parts + both `.inc`), the
  message names the first existing file (`modal_replace_set_msg`).

### Not fixed or partly fixed
- Disk Import start dir: Partly. diskcmd.go:400-429 `askImportPath`: with a project, a question takes a project path (starts at
  `assets/` when it exists) and a Browse button; no project: the chooser at once. The chooser itself still has no start folder.
  The path question takes one file; several files need Browse.
- Absolute typed path outside the project: Fixed for writes (gfx.go resolveOutPath returns `errOutsideProject` with a project open).
- Stash Drop label: Fixed (`git_btn_drop_stash`, `git_btn_delete_tag`, gitpanel_view.go:920,949).
- `CmdToolMux` enabled in a non-C64 project: Fixed (menu.go:345 `c64OnlyCommand`).
- Multiplexer and animation in a real tool: Unchanged (real_mux_test.go has only the ACME multiplexer).
- Create from... and Calculator window: on purpose (owner decision: the calculator stays a window).

### New problems of audit 5
- N1 Replace over an open tab: Fixed. `confirmReplace`/`confirmReplaceSet` call `writeBlocked` before and `docReloaded` after
  (outfile.go:38-52, tomlguard.go:46-78). Residual (low, by reading): the reload is one undo step, so Ctrl+Z in that tab brings back the
  old text as unsaved; a Save would then overwrite the export.
- N2 two policies for pagezero.toml: Fixed. machine_sel.go:104,119 and drivecode.go:62,78 use `tomlEditBlocked`/`tomlEdited`;
  `tb_machine_open` is gone from both locales.
- N3 OS error text: Mostly fixed. `osErrText` (errtext.go) is used by every `error_save`, `music_add_failed`, `music_chips_write_failed`,
  `gfx_tiles_failed`; `errEmptyPath`, `errNoFreeName`, `errOutsideProject` are translated. Remaining: see Key findings and N-A below.
- N4 `BinaryLine` DASM: Fixed (music/include.go:132, gfx_new.go:288 uses `curAssembler`).
- N5 one numbering style: Fixed (`numbered`, outfile.go:14; disk export, new disk/tape/graphics use it).
- N6 ellipsis and wording: Mostly fixed. Command titles: 0 ASCII "..." left (36 with "…"); `Show Branches/Tags/Stashes/History`;
  PL replace is `Zamień` everywhere. Left: 10 Git panel button labels still use ASCII "..." (N-B below).
- N7 Alt+Shift on Windows is the input-language chord: Fixed as documentation (docs/manual.md around line 5450 explains it and how to
  change it). Whether the layout switch fires first is still unverified.
- N8 Disk Run needs a project: Fixed. disk_run.go:87-93 and gfx_new.go:236-262 start VICE for an image with no project, on a stand-in
  C64 project rooted at the image's folder (nothing is built; the Job carries `Program`). Unverified in a real window. Wording: N-C.

### Proposals
1. Set-aware Replace: done. 2. `docReloaded` for exports, machine, drive code: done. 3. Disk keys: done (Enter on a PRG runs it,
R Run disk, I Import, E Export, Mod+Y Redo; shown in the button tooltips; test disk_keys_test.go). 4. One error translator: done for
saves, not for opens and settings (see above). 5. Disabled disk buttons say why: done (`diskWhyOff`, hover tooltips, EN and PL keys).
6. Import pick list: done as a project path question. 7. Commit and Push: done (button gitpanel_view.go:685, Mod+Shift+Enter in the
message box :353-361, test gitpanel4_test.go). 8. Menu naming pass: done for commands.

## Windows Recycle Bin undo, review by reading

Files: internal/ide/recyclebin.go (parser, matcher; tested on every OS), internal/ide/trash_windows.go (shell call, scan, restore),
internal/ui/explorer.go:507-560 (toast), explorer_edit.go:328. What is sound:
- `parseRecycleInfo` never trusts a length: size window 24..64 KB, v1 fixed 520 bytes, v2 name length checked against the rest,
  NUL stops the path, lone surrogates become U+FFFD (the entry then simply does not match). `FILETIME` math cannot overflow for real dates.
- Matching is by exact original path (slashes alike, case ignored) and `Deleted >= start-5 s`, newest wins; the search runs right
  after the move, so the undo is bound to that deletion (a later delete of the same path is a different `$I` id). An entry of another
  user or an unreadable one is skipped, never guessed. No match gives `ErrNotInTrash`, never a wrong item.
- Restore: `Lstat(dst)` first (`ErrExists`), then `MoveFileW`, which itself fails when dst exists, so no replace even under a race.
  `$R` name is rebuilt from the `$I` name by prefix; `$I` is removed only after success. A restored path is the same absolute path
  the delete started from. UI maps `ErrExists`, `ErrNotInTrash`, access denied, missing parent ("no longer exists") to translated text.
- Network share or no drive letter: nil undo, no toast button. Path with a NUL: refused before the call.

Risks found (all unverified on Windows):
- W1 BUG: see Key findings (FOF_NOCONFIRMATION nukes silently; false Undo button). Effort S.
- W2 PROBLEM: every shell failure is "no trash" (locked file offers permanent delete). Effort S.
- W3 PROBLEM: root listing may be denied to a standard user, plus up to 50 000 file reads on the UI thread. Effort S-M.
  A bin with more than 50 000 entries can also miss the newest one: `maxRecycleScan` cuts in directory order, not by age.
- W4 PROBLEM (low): the project reached through a junction, a `subst` drive or a short 8.3 name is recorded by the shell under its
  resolved path, so the exact-path match fails and Undo says "no longer in the Recycle Bin" although the item is there. Fix:
  compare after `filepath.EvalSymlinks` on the parent folder, and fall back to the item name plus parent folder. Effort S.
- W5 PROBLEM (low): `SHFILEOPSTRUCTW` is declared with Go alignment; this equals the Windows 64-bit layout. A windows/386 build
  would need the packed layout (Flags at offset 16, Aborted at 18). Only if a 32-bit build is ever shipped. Effort S.
- W6 PROBLEM (low, both OS): Undo puts the file back but the tab that `finishDelete` closed stays closed, and the toast is one
  slot (key "trash"): a second delete replaces the first toast, so the first Undo is gone (the item is still in the trash).
  Fix: remember the closed tab path list in the undo and reopen; keep the last N undos in the Edit menu as "Undo Delete". Effort M.
- W7 PROBLEM (low): `osErrText` tests `syscall.ENOSPC`/`EROFS`, which are invented values on Windows; a full disk
  (ERROR_DISK_FULL 112, ERROR_HANDLE_DISK_FULL 39) or a write-protected disk shows the generic "could not write". Fix: add the Windows codes
  under a build tag. Effort S.
- The test TestRecycleBinUndoWindows runs only with PAGEZERO_TEST_RECYCLE=1; it was never run. It does not cover: file too large,
  bin disabled, two deletes of the same name, a folder.

## New items

BUG
- BUG-1 W1 above. S.

PROBLEM
- N-A Raw OS text in `error_open`, `error_settings`, `sfx_save_failed`/`sfx_export_failed`, `gfx_import_failed`, `gfx_data_error`,
  `status_pack_*`, `tut_error`. Where: grep `"Err": err}` (about 100 hits). Fix: one helper (`osErrText` already exists) and a test that
  counts the pattern per file like rawerr_test.go does. M.
- N-B Git panel labels: 10 buttons use ASCII "..." (`git_btn_clone`, `_trust`, `_new_branch`, `_delete_branch`, `_merge`, `_new_tag`,
  `_stash_new`, `_rebase`, `_pick`, `_revert`) while the new ones use "…" (`git_btn_delete_tag`, `git_btn_drop_stash`); capitals differ
  too ("New tag…" vs "Delete Tag…"). The panel also has "Stash" and "Stash…" side by side with no tooltip saying one is instant. S.
- N-C `disk_run_no_project` is stale: it now fires only for a project of another machine, but says "Run needs a C64 project (or no
  project at all)." Fix: "Run disk starts VICE for the C64; this project is for another machine." S.
- N-D TOML syntax errors: see Key findings (status only, English library text on load, column unused on load). M.
- N-E Commit and Push after Amend: the push of an amended, already pushed commit is refused by the remote ("behind"); the status shows
  the generic push error. Fix: when Amend is on and the commit is ahead and behind, say "the amended commit needs a force push; not done here". S. (by reading,
  not run)
- N-F `docReloaded` is undoable (N1 residual). S: after the reload clear the undo stack of that buffer (or mark it as a barrier).

PROPOSAL
- P1 Toast action "Open pagezero.toml at line:col" for every refused edit (machine, drive code, settings, load). M. Saves one search of the project tree.
- P2 Disk tab: `Del`/`F2` are in the tooltips for Delete/Rename only when on; add a one-line key legend under the header of the disk
  tab ("Enter run, R run disk, I import, E export") for people who never hover. S.
- P3 Disk Import: allow several project paths in the question (space or comma separated), so Browse is not needed for a batch. S.
- P4 Git: global keys for Fetch and Pull (panel buttons only today). S.

## Checked and fine
- Palette: all 304 commands have a category; new commands (fold comments, tab order next/prev) too. Footer hint with the open-to-the-side key exists.
- Keys: no duplicate in either preset on either OS; disk tab keys are plain letters, matched only without modifiers (Ctrl+R etc. still reach the global map).
- Machine selector: the Machine command is the first row of the Build > Machine submenu; refusals (`tb_machine_unsafe`, `tb_machine_failed`)
  name the next step ("Edit pagezero.toml by hand").
- Git: Drop Stash and Delete Tag ask first (default Cancel); Diverged banner shows with Merge and Rebase (shot git-changes);
  Commit and Push button sits next to Commit.
- Disk toolbar fits 1280 px in one row (shot disk-1); disabled buttons show a reason.
