# Audit 23, area A (re-check of audit 22 area A; outside changes to open files, editing core)

Tree: f27-int (branch f39-audit-a), read-only. Paths repo-relative. Probes were temporary tests in `internal/ui` (`zz_probe_test.go`, `zz2_probe_test.go`), deleted afterwards. Main code: `internal/ui/extdisk.go` (`reloadDoc`), `internal/ui/guardwrite.go`, `internal/ui/tomlguard.go`, `internal/ui/dialogs.go` (`saveDoc`), `internal/editor/document/document.go` (`Save`).

## Key findings (read first)

- Totals of this audit: BUG 1, PROBLEM 2, PROPOSAL 4. Re-check of audit 22 area A: 8 Fixed, 1 Not fixed (PROPOSAL 3, mixed endings), 0 Regressed.
- BUG 1 (M): Save replaces a symlink with a regular file. `Document.Save` writes a temp file in the folder and renames it over `d.Path`. Probe: `inc.asm` is a symlink to `real.asm`; the tab shows the target text; edit and Save: `inc.asm` is now a regular file with the new text, the link is gone, `real.asm` is unchanged. No warning. The edit is not lost, but it no longer reaches the file the link pointed to (a shared include, a file in another project). Fix: `filepath.EvalSymlinks` the path before the temp file and rename, so the target is replaced.
- PROBLEM 1 (S): an outside reload of a clean tab drops all extra cursors and selections. `reloadDoc` ends with `od.ed.SetCaret(...)`, which collapses to one caret, although `ReplaceSpans` just before it keeps every caret and the comment promises that "the cursors stay where they are". Probe: three carets, outside write, focus: one caret left (`[{6 6}]`); a selection becomes a bare caret. Effect: a git pull in the background ends a multi-cursor session or a selection on a tab with no edits. Fix: keep the `ReplaceSpans` carets; clamp only when the text got shorter.
- PROBLEM 2 (S): the failure text when the folder is read-only (or not writable) says "Cannot save inc.asm: access to the file is denied". The file is not the problem (the temp file in the folder cannot be created). Probe: folder mode 0555: status as quoted, tab stays modified, nothing lost. The text does not tell the user to look at the folder or what to do. Same wording for a read-only file is never shown, see PROPOSAL 2.
- PROPOSAL 1: Undo after an outside reload. The reload is one undo step (`ReplaceSpans`, `undoable` true); Undo brings the old text back and the tab becomes modified. Then Save writes it with no question, because the reload stamped the new stat: the outside change is replaced silently (its text is in local history as "Changed outside"). Probe: clean tab, outside write, focus, Undo, Save: disk holds the old text, no modal. This is a deliberate choice (the user pressed Undo), but nothing on screen says that Undo reverts a disk change. A status line on the first Undo after a reload would do.
- PROPOSAL 2: a file with the read-only attribute (0444) is saved over without a word: `Save` keeps the mode and renames a temp file over it. Probe: tab edit, Save: status "Saved", disk has the new text, mode still `-r--r--r--`. Vim's `:w` refuses here; a one-line question ("The file is read-only. Save anyway?") would match what the attribute says. Not a data loss; speculative about intent.
- PROPOSAL 3: `TestNoUnguardedWriters` is per function, not per call site (key `file:func`). Probe: a direct `os.WriteFile` added in `sfxSave` (allowlisted "inside guardedWrite") passes the test. The reasons "inside guardedWrite" (binExport, sfxSave, rtWrite) and "runs behind guardWriteBefore/After" (writeMacros) are not checked. A new function in any file is caught; a second write in an allowlisted function is not. Fix: allow by `file:func:count`, or put the guarded closure in its own named function and allow that one only.
- PROPOSAL 4 (open from audit 22, PROPOSAL 3): a mixed-ending file is saved with the dominant ending and nothing says so. Probe: `a\nb\r\nc\n`, edit, Save: `Za\nb\nc\n` on disk (also after an outside reload and after `:e!`). Same as on open; unchanged.

## Re-check of audit 22 area A

Commands: `go test ./internal/ui -run 'TestExt|TestNoUnguarded|TestGuard|TestSaveAllThen|TestVimW|TestReload' -count=1`: ok.

- BUG 1 (EOL lost on `docReloaded`/`vimReload`): Fixed. `reloadDoc` is the only reload path (`extApply`, `extBlocksSave`, `reloadFromDisk`, the vim reload all call it) and does `SetLineEndings(nt.EOL(), nt.Mixed())`. Probe, four cases, each through the focus path and through `:e!`: LF to CRLF, CRLF to LF, LF to lone CR, mixed. After an edit and Save the disk has the ending of the disk file in every case; mixed becomes the dominant ending (PROPOSAL 4).
- PROBLEM 1 (writers that bypass the guard): Fixed. `guardedWrite`, `guardedWriteFile`, `guardedWriteSet` exist; `vimWrite` (`vim.go:547`), SFX export, `vars.go`, `outfile.go`, `routineswin.go`, `binview.go`, `coverage.go` use them. Probe `:w! a.asm` from another tab: with a.asm dirty the status says "a.asm is open with unsaved changes: save or close it first, then try again." and the disk file is unchanged; with a.asm clean the file is written, the tab shows the new text, the old disk text goes to local history (`histKeepFile`, `ActionReplace`), and the next focus raises no toast.
- `TestNoUnguardedWriters` allowlist: Fixed in intent, with the gap in PROPOSAL 3 (per function, not per call site). A new function that writes is caught; stale entries fail.
- PROPOSAL 1 (continue after the question): Fixed. `saveAllThen` is used by `startJobNet` (Build/Run), `applyChanges`, `setDriveCodeFile`, `setMachine`, `comparePackers`, `usePacker`, `projectExport`, `saveAllCmd`, `:wqall`; `:wq`/`:x` (also with a file name) go through `extResume`. Tests `TestSaveAllThenContinuesAfterOverwrite`, `TestVimWqContinuesAfterOverwrite`, `TestVimWqallContinuesAfterOverwrite`, `TestSaveAllCmdContinuesAfterOverwrite` pass: Overwrite continues the flow once, Reload (lose my edits) continues, Cancel stops it. Windows `:wq` runs the same `vimCommand` code (no platform branch); not run on Windows.
- PROPOSAL 2 (`extStamp` read on the UI thread): Fixed. `extStamp` reads and hashes in `s.bg`, drops the hash when the stat changed meanwhile or the document moved on; `TestExtStampHashesInBackground` checks that nothing is hashed synchronously.
- Equal touch with the local history off: Fixed. `od.hDisk` is kept with the history off; `TestExtTouchSilentWithHistoryOff` passes, no toast.
- Save as new, Reload and Cancel in the "changed on disk" modal: Fixed as above; Overwrite saves the user's text, Reload keeps the old buffer text in history as "discard" (`histKeepBuffer`).
- Silent reload of a clean tab: Fixed. A clean tab reloads with the status "changed outside the editor and was reloaded."; the old text is in history.
- PROPOSAL 3 (mixed ending notice): Not fixed (PROPOSAL 4 above).

## Fresh checks (editing core)

- Undo and redo across `reloadDoc`: one step (`ReplaceSpans`); see PROPOSAL 1. The text and the modified mark are right after Undo; redo not probed separately.
- Multi-cursor and selections across a reload: PROBLEM 1.
- File over 1 MB changed outside (1.4 MB, 200000 lines): clean tab reloads (`extCheckAll` reads up to `document.MaxSize`, 64 MB; no hash needed since the stat differs or is fine-grained). Dirty tab with a 1.4 MB file: the toast appears. A file over 64 MB changed outside is skipped without any message (`now.size > document.MaxSize` then `continue`); the tab keeps its text and a later Save asks (stat differs). `docReloaded` after an app write skips a file over `maxReload` (1 MB) and the next focus reloads it through `extApply`; sane.
- File replaced by a directory outside: `statSig` treats a non-regular file as missing; the tab is marked "deleted or renamed outside the editor. The tab keeps your text; Save asks before it writes the file again."; Save then asks, Overwrite fails with "Cannot save inc.asm: the file exists already", the tab stays modified, nothing lost. Plain, but the user is not told that a folder has the name now (not reported).
- File replaced by a symlink to a regular file outside: followed (`os.Stat`), reloaded as a normal change; Save breaks the link (BUG 1).
- Read-only file: PROPOSAL 2. Read-only folder: PROBLEM 2; the tab stays modified, no temp file is left (`defer` removes it).
- Local history restore after an outside change: checked in audit 22 and not touched since (restore is one undoable edit, disk not written).

## Checked, no issue

- Own saves, `:w!`, `:saveas`, Save All and the guarded writers never raise "changed outside" on LF or CRLF files (existing `TestExtEveryWriterTracks` passes).
- Dirty tab with an outside change: one toast per distinct disk state; Keep mine and Reload both stamp the new state.
- Disk-full or permission error in `Save` removes the temp file and leaves the tab modified.

## Not checked

- Windows and Linux runs; real network and FAT shares; Polish text on screen.
- External change during a live build or an emulator session.
- Redo after a reload; history-restore after an outside change (not re-probed this round).
- Stale git diff tabs after an outside change.
