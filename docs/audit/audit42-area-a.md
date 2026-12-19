# Audit 42, area A (files, editing, build/run/debug, git data safety)

Tree: f27-int (branch f58-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/editor/document/zz_probe42_test.go`, `internal/search/zz_probe42_test.go`), both deleted afterwards. The GUI was not launched; no real VICE was used.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 1, PROPOSAL 0 (one remark under the sweep).
- Audit 41 area A re-check: 4 of 4 items Fixed (memCanStep, doOrdered test, long file names, interrupted-save backup toast), 0 Not fixed, 0 Regressed.
- Backup toast: no way found to delete or open anything outside the backup set (see "Backup safety probes").
- Renamed commands "Continue/Abort Git Operation": found by merge, rebase, cherry, pick, revert, conflict in EN and PL; shown in the Git menu and the palette; manual and CHANGELOG say the same name. Fine.
- No data-loss path found in save, build, run, debug or git flows.
- PROBLEM 1 (S): Replace in Files (and, by reading, Rename Symbol on closed files) silently breaks a hard link; Save keeps it (fixed in audit 40/41), these two writers do not.

## Re-check of audit 41 area A

- PROPOSAL 1, Undo while a write waits for its read: Fixed. `memCanStep` (`internal/ui/dock_memedit.go:246`) now includes `!e.reading`; `memUndo` returns early on `e.reading`. Tests at `dock_memedit_test.go:247-256` pass.
- PROPOSAL 4, `doOrdered` test: Fixed. `internal/ide/debug_ordered_test.go` exists; `go test ./internal/ide -run 'Ordered'` passes.
- PROPOSAL 3, long file names: Fixed. `tempBase` (`internal/editor/document/backup.go`) keeps names up to 200 bytes and cuts longer ones on a UTF-8 boundary plus `~` and a hash of the whole name (two long names with a common start keep separate backups). `TestWriteAtomicLongName` (250-byte name: plain save, hard-link in-place save, no leftovers) and `TestTempBaseShortensOnRuneBoundary` pass. Error text: `errnoNameTooLong` maps ENAMETOOLONG (and Windows 206) to `fileerr_name_long` in `osErrText`; test `TestOsErrTextNameTooLong` passes. A name that is itself over the limit still fails at the OS and now says "The name is too long."
- PROPOSAL 2, interrupted-save backup: Fixed for the named case. `.name.pagezero-bak-NNN` is found on file open (`noteFileBackups`, `tabs.go:1100`) and on project open (`noteFolderBackups`, `commands.go:156`). Toast is sticky with Open Backup (primary) and Delete Backup (danger). Delete asks first with Cancel as default.
  - Bounded: `scanBackups` reads at most `MaxBackupScan` = 4096 entries, 256 at a time, one folder, no recursion.
  - Open Backup opens the one backup shown (`found[0]`), a regular file.
  - Never names another file's backup: `BackupsOf` matches only the exact prefix `.<tempBase(name)>.pagezero-bak-` followed by digits only; a backup of `a.pagezero-bak-5` does not match `a`. The folder note names the owner of the first backup and counts the rest ("and N more").
  - Backup in a subfolder: `BackupsOf` uses the folder of the resolved target, so it is found when its file opens (project open scans only the root).
  - Crafted names (probe, real temp folder): a symlink `.x.pagezero-bak-11` to a file outside is not listed (the scan takes only `IsRegular` dir entries; a symlink is not). A folder `.d.pagezero-bak-12` is not listed. `.z.pagezero-bak-1a` and `.x.pagezero-bak-..` are not listed (digits only). A file name cannot contain `/`, so `.x.pagezero-bak-../../y` cannot exist as one entry. Delete uses `os.Remove` on the full path of an entry that was a regular file; if it is swapped for a symlink before the click, only the link is removed. Result: nothing outside the folder can be deleted or opened through the toast.
  - Remark, not an item: a file opened through a symlink that points outside the project gets its backups from the target's folder (`BackupsOf` resolves the link), so Open and Delete can act on a file next to the outside target. The user opened that target on purpose and the Delete question names the backup; no change suggested.

## PROBLEM 1: Replace in Files and Rename Symbol break hard links (S)

Repro: `a.txt` ("foo") with a second hard link `b.txt`; Replace in Files `foo` with `bar` over `a.txt`.
Evidence (probe, `search.ReplaceInFiles`): the outcome says 1 replaced, `a.txt` = "bar", `b.txt` still "foo". The two names are now two files. Save (`document.WriteAtomic`) keeps the inode and both names show the new text (audit 40/41 fix, `TestWriteAtomicKeepsHardLink`). `search.writeAtomic` (`internal/search/files.go`, temp `.pagezero-replace-*` then `os.Rename`) and `ide.writeKeepMode` (`internal/ide/symrename.go:209`, used by `RewriteFile` for Rename Symbol on closed files; by reading, not probed) both rename over the name. They also drop a foreign owner (no chown) and extended attributes; mode is kept.
Impact: no text is lost (the other name keeps the old text, and bulk Undo restores the file), but a user who hard-linked a file (rare) gets silent divergence and no message. Replace in Files skips symlinks on purpose, so only hard links are affected.
Fix: either send both writers through `document.WriteAtomic` (it already does the in-place path for links and owners and the long-name handling), or skip files with more than one link and report them as skipped. Size S (with tests for both writers).

## Fresh sweep

- Save pipeline: `saveAsks` (link out of project, read-only, Undo past a reload) and `extBlocksSave` (file newer on disk, file gone, binary on disk) ask before every overwrite; Cancel is the default; the answer resumes the flow. Save All (`saveAll`, `saveAllThen`, `saveAllNamed`) stops at the first question or error and resumes through `s.ext.then`. Reading only, existing tests cover it.
- Build and Run: `saveAllThen` runs before the build, so a build reads saved files; a failed or refused save stops the build.
- Git: Commit with unsaved files asks (Save and commit default, Commit unsaved, Cancel). Discard names the file, keeps a local-history copy (`histKeepFileMode`) and says when the file is too big to copy. Pull, Switch and Abort touch the disk; open clean tabs follow and a dirty tab hits the "newer on disk" question at the next save, so a buffer is never overwritten silently.
- Rename Symbol and Replace in Files in open buffers are one undo step; on closed files they are undoable through the bulk-undo store (`beginBulk`, `addFile`).
- File Rename and Move never overwrite (`ErrNameTaken`, `ErrExists`); there is a theoretical race between the existence check and `os.Rename` on a non-case-insensitive file system (a file created in the same millisecond); not worth a change.
- Remark: a crash in the middle of a Replace in Files or Rename Symbol leaves `.pagezero-replace-*` or `.pagezero-rename-*` (nothing names or sweeps them); the target is intact, so only clutter. The interrupted-save backup toast does not cover them. Hidden, tiny window; no item.
- Palette words (English tested by `TestPaletteGitOperationWords`, passes in both locales): `merge rebase cherry pick revert conflict` come from `kw_git_op` in EN and PL (PL adds `scal scalanie merge`); `abort` and `continue` match the English title in Polish too. Menu: `cmds(ide.CmdGitContinue, ide.CmdGitAbort)` in the Git menu (`internal/ui/menu.go:559`); disabled reason in `cmdreason.go:82`.
- Git panel buttons still say "Continue" and "Abort" (`git_btn_continue`, `git_btn_abort`): short words next to the operation banner; consistent.

## Not checked

Windows and Linux; a real VICE Run, Debug and Restart through the app; a real Rewind with writes; a crash (kill -9) during an in-place save; Rename Symbol on a hard-linked file (read from code only); pull and push against a real remote; Polish palette search by hand (only the existing test); the bench; GUI pixels.
