# Audit 22, area A (re-check of audit 21 area A; outside changes to open files, line endings)

Tree: f27-int (branch f38-audit-a), read-only. Paths repo-relative. Probes were temporary tests in `internal/ui` (`zz_probe_test.go`), deleted afterwards. Main code: `internal/ui/extdisk.go`, `internal/ui/tomlguard.go`.

## Key findings (read first)

- Totals of this audit: BUG 1, PROBLEM 1, PROPOSAL 3. Re-check of audit 21 area A: 6 Fixed, 0 Not fixed, 0 Regressed (audit 21 had 1 BUG, 1 PROBLEM, 3 PROPOSAL: all five are now handled, see below).
- BUG 1 (S): `docReloaded` (`internal/ui/tomlguard.go`) and `vimReload` (`:e!`, `internal/ui/vim.go`) replace the text but never call `SetEOL`; `extReload` does. When the line ending of a file changed, the buffer keeps the old one and the next Save writes it back silently. Probes (clean tab, outside write, reload, type a character, save, read the disk):
  - LF file, outside write CRLF, `:e!` or `docReloaded`: disk after Save is LF (the outside CRLF is undone).
  - CRLF file, outside write LF, `docReloaded`: disk after Save is CRLF.
  - Lone-CR file, outside write CR, `docReloaded`: Save writes LF.
  - The focus path (`extReload`) is right in all four probes (CRLF to CRLF, LF to CRLF, CRLF to LF, mixed to dominant). Status says nothing about the ending change in either path.
  - Reach: `:e!` is deliberate "take the disk"; the app callers of `docReloaded` write LF (outfile, tile export, toml edits), so with a CRLF tab the next Save turns the file back to CRLF, which keeps the user's style. The `:e!` case and any future caller that writes CRLF are the real harm: the user reloads to get the disk and Save rewrites every line. Fix: `vimReload` and `docReloaded` read through `buffer.New(data)` and call `SetEOL(nt.EOL())` before `MarkSaved` (as `extReload` does), or call `extReload`.
- PROBLEM 1 (S): writers that bypass `confirmReplace`/`writeBlocked`/`docReloaded`. Probe `:w! b.asm` from tab A while `b.asm` is open: with b clean, the next focus says "b.asm changed outside the editor and was reloaded." (the app wrote it itself); with b dirty, the disk file is replaced with no refusal (`writeBlocked` refuses for every export that goes through `withOutPath`), the toast then asks Reload or Keep mine. The text in b is kept, but the old disk text of b is not put in local history before it is replaced. Same by code read: `vimWrite` (`internal/ui/vim.go`), SFX export (`internal/ui/music_sfx.go`, `os.WriteFile(abs...)`), disassembly export (`binExport` in `internal/ui/binview.go`, after the OS save dialog), and `macros.toml` writes (`writeMacros`, `internal/ui/macro.go`) if the file is open in a tab. Fix: call `writeBlocked` before and `docReloaded` after, as `confirmReplace` does.

- PROPOSAL 1: after the "File changed on disk" or "File is gone" question is answered, continue the flow of F5/Build, Run, Apply changes and Vim `:wq`/`:wqall`/`:x` too. Quit, close tab and Save All (`askUnsaved`, `closeTab`) do continue now (`extResume`, probed); `startJobNet` (`internal/ui/commands.go`), `applyChanges`, `vice.go` and the Vim commands call `saveAll`/`saveDoc` outside `extResume`. After Overwrite the user presses F5 again; nothing is lost.
- PROPOSAL 2: `extStamp` reads the file (up to 1 MB) on the UI thread when the mtime looks coarse, on every own save of such a file; negligible on APFS/NTFS (nanosecond mtimes never trigger it), at most 1 MB per save on FAT shares. Do it off the thread, or hash the bytes just written (they are in memory).
- PROPOSAL 3: a mixed-line-ending file loses the "mixed" mark after an outside reload (`SetEOL` sets `mixed` false) and is saved with the dominant ending; the same happens on a normal open (nothing in the UI reads `Buffer.Mixed()`), so it is not a regression. A one-time notice at open and at reload would make the normalisation visible.

## Re-check of audit 21 area A

Commands: `go test -race ./internal/ui -run 'TestExt|TestRename' -count=1` (see the end of this section).

- BUG 1 (Vim `:saveas` did not track): Fixed. `vimSaveAs` calls `afterSaveAs` (`internal/ui/dialogs.go`), which calls `extTrack` and `histTrack`; `TestExtEveryWriterTracks` has a "vim saveas" case.
- PROBLEM 1 (false "changed outside" after the app's own writes): Fixed. `docReloaded` and `vimReload` end with `extTrack`; `extApply` adopts the stat without a word when `extSameText` (touch or equal rewrite; `TestExtEqualRewriteIsSilent`). `TestExtEveryWriterTracks` walks 8 writers (save, Save All, git save, Save As dialog, vim saveas, vim reload, docReloaded, outside reload).
  - Writers the test does not walk, read in code: formatter (edits the buffer only; the save is the plain save), snippet insertion (buffer only), graphics link save (`gfx.go:408` calls `extTrack`), hex editor `saveBin` and disk-image tab `disktab.go:577` (not text files, not watched), project and settings dialogs (every `project.Set*`/`AddMusic`/`AddDiskFile` caller in `internal/ui` runs `tomlEditBlocked` first and `tomlEdited` after; checked music.go, music_chips.go, packcmp.go, drivecode.go, machine_sel.go, disk_target.go, gfx_tiles_export.go), rename follow of `pagezero.toml` and other tomls (`tomlfollow.go`: `tomlEdited` and `docReloaded` in the UI callback; a tab that went dirty meanwhile keeps its text and gets the outside toast). Misses: see PROBLEM 1 above.
- PROPOSAL 3 of audit 21 (compare bytes when the stat differs; hash for coarse mtime): Fixed. `extSameText`, `coarseSig` (mtime with 0 ns on an even second, size up to 1 MB), per-document hash; a focus check reads a hashed file again each time, off the UI thread, at most 1 MB per file; nothing is hashed on APFS/NTFS/ext4 (ns mtimes). Cost on a share with 50 such files: up to 50 MB read per focus, on `s.bg`; not probed on a real share.
- PROPOSAL 1 of audit 21 (rename): Fixed. `extFindMoved` looks in the same folder (first 500 entries, same size, same hash). Probe (clean and dirty tab, outside `os.Rename`, focus): toast has "Follow to new.asm"; the click moves the tab (`renamePath`), clears the gone mark, keeps the dirty text, status "The tab now follows new.asm."; a second focus says nothing about the file. A rename whose content also changed, or a file that was never hashed (no `hDisk` and a fine-grained mtime) is still reported as deleted (wording says "deleted or renamed").
- PROPOSAL 2 of audit 21 (continue after the question): Fixed for quit, close tab and Save All (`extResume`, `askUnsaved`, `closeTab`). Probe: three dirty files, all changed on disk, quit via "Unsaved changes", Save All, Overwrite three times: one question per file, then the quit runs once, `unsavedNames()` empty, the disk holds the user's text in all three. Not for Build/Run/Vim: PROPOSAL 1 above.
- Equal-content rewrite silent: Fixed (above). Own save never flagged on LF and CRLF files: unchanged.

## CRLF (task 2)

Probes as in BUG 1. Summary: the outside-change path (`extApply` to `extReload`) sets the line ending from the file, preserves CRLF on save, and follows LF to CRLF and CRLF to LF changes; mixed files become their dominant ending (as on open). The reload helpers `docReloaded` and `vimReload` do not.

## Fresh checks (task 3)

- Save All with several files each changed on disk: works. One question per file, in order; Overwrite saves the user's text and continues; Reload (lose my edits) continues too (code: `after()` in both buttons); Cancel stops and keeps everything. No state is left half done (probe above).
- External change while a build runs: no failure found. `extCheckAll` does not depend on the job, `startJobNet` saves first (the question comes before the build starts, so a build never starts from a stale-versus-newer mix); a clean tab that reloads during a build changes the buffer, not the build's inputs, which were read from disk at start. Not probed with a live build (needs a toolchain).
- History panel after "Changed outside" entries: works. Probe (clean tab outside write; dirty tab outside write then "Reload (lose my edits)"): versions are save, outside, outside, discard (the discarded text "mine\ntheirs\n" is kept); the panel lists them, a Down press and Restore on a Save entry and on an Outside entry puts that text in the editor as one undoable edit, the buffer is modified, the disk is not written.

## Checked, no issue

- A dirty tab with an outside change shows one toast per distinct disk state (`ext.seen`); Keep mine and Reload both stamp the new state.
- Rename follow of `pagezero.toml` while its tab is open: clean tab reloads via `tomlEdited`; dirty tab makes the follow refuse with `toml_follow_dirty`.
- Stale results (document moved on or closed during the background check) are dropped in `extApply`.

## Not checked

- Real network and FAT shares (coarse-mtime path only through the existing tests); Windows and Linux; Polish text on screen.
- External change during a live build and during a running emulator session.
- SFX export and disassembly export with the target open (code read only; `:w!` was probed and stands for the class).
- Stale git diff tabs after an outside change.
