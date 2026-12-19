# Audit 43, area A (files, editing, build/run/debug, git data safety)

Tree: f27-int (branch f59-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/search/zz_probe43_test.go`, `internal/search/zz_probe43b_test.go`, `internal/gfx/source/zz_probe43_test.go`, `internal/mcp/zz_probe43_test.go`, `internal/project/zz_probe43_test.go`), all deleted afterwards. The GUI was not launched; no real VICE was used.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 3, PROPOSAL 3.
- Audit 42 area A re-check: PROBLEM 1 (Replace in Files and Rename Symbol break hard links) is Fixed in both writers. Leftover temp names after a crash: named nowhere in the UI, and not harmless (PROBLEM 1 below). 0 Regressed.
- No data-loss path found in save, build, run, debug or git flows. Every path that writes an existing user file keeps the old file until the new one is complete; the only way found to lose text is PROBLEM 1 (Replace in Files can rewrite an interrupted-save backup), which needs a crash first.
- PROBLEM 1 (S): the hidden temp and backup files of `document.WriteAtomic` (`.name.pagezero-NNN`, `.name.pagezero-bak-NNN`) are found by Find in Files and rewritten by Replace in Files, and the template `.gitignore` does not ignore them.
- PROBLEM 2 (S): other writers still break hard links and (project file, MCP) replace a symlink with a regular file: `source.WriteBinary` (binary range editor), `project.editFile`, `project.RenamePathsIn`, MCP `write_file`.
- PROBLEM 3 (S): same writers drop the owner and extended attributes; project-file edits do not call fsync. Merged into the size of PROBLEM 2's fix; listed apart because the symptom differs (see below).
- PROPOSAL 1 (S): Replace in Files overwrites read-only files without a word.
- PROPOSAL 2 (S): a multi-file export (tile/map set) is not all-or-nothing.
- PROPOSAL 3 (XS): `macros.toml.bak` is written with `os.WriteFile`, not atomically.

## Re-check of audit 42 area A

All checks ran as probes (real temp folders) on top of the existing tests; existing tests also pass (`go test ./internal/editor/document ./internal/search`; `go test ./internal/ide -run 'RewriteFile|WriteKeepMode|Rename|Bulk'`).

- PROBLEM 1 (Replace in Files and Rename Symbol break hard links): Fixed. `search.writeAtomic` (`internal/search/files.go:504`) and `ide.writeKeepMode` (`internal/ide/symrename.go:210`) now call `document.WriteAtomic`. Probe over `search.ReplaceInFiles` with three files that each have a second hard link:
  - Hard link shared: `a.txt`/`b.txt` both "bar\n" after the replace. Fixed.
  - Long names: a 244-byte file name with a hard link replaced and both names read the new text, no hidden leftovers in the folder. Fixed.
  - Read-only: `ro.txt` (0444, hard link `ro2.txt`) replaced, both names new text, mode still `-r--r--r--`. Fixed. (The silent overwrite itself is PROPOSAL 1.)
  - Symlink kept: Replace in Files skips links on purpose (`ErrNotRegular`); the shared writer keeps a link (`TestWriteAtomicKeepsSymlink`, `TestWriteKeepModeKeepsSymlinkAndMode` pass). Fixed.
  - Bulk Undo: `RestoreFile` on the hard-linked `a.txt` put "foo\n" back in `a.txt` and `b.txt`, and the checksum guard (`ErrChangedSince`) is unchanged. The UI path (`replaceInFiles`, `finishReplaceInFiles` in `internal/ui/findfiles.go`) records every file through `snapshotRaw` and `addFile`, so Undo still restores all files. Fixed.
  - In-place backup: when a write goes in place, `rewriteInPlace` keeps `.name.pagezero-bak-NNN` and removes it on success; on success no leftover was seen in the probe folder. On a failed write it restores the old bytes. Fixed.
  - Rename Symbol on a closed hard-linked file: `TestRewriteFileKeepsHardLink` passes (the same `WriteAtomic`). Fixed.
- Leftover temp names after a crash: not fixed, see PROBLEM 1. `WriteAtomic` temp files are `.name.pagezero-NNN` (`tempPattern`, `internal/editor/document/backup.go`). Only the `-bak-` form is found at file open and project open (`BackupsOf`, `IsBackupName`); the plain temp is named nowhere. A temp holds a full copy of the new text and the target is intact, so it is clutter, not loss, but it is not harmless (below).

## PROBLEM 1: crash leftovers are not ignored and are treated as project files (S)

Repro: leave `.a.asm.pagezero-123456` (a temp after a kill) and `.a.asm.pagezero-bak-123` (an interrupted in-place save) next to `a.asm`.
Evidence (probes):
- `search.Start` (Find in Files) with the pattern `foo`: found `".a.asm.pagezero-123456 .a.asm.pagezero-bak-123 .hidden.asm a.asm"`. Hidden files are searched, so every match shows twice more. Replace in Files lists the same files, so Replace rewrites the temp and, worse, the `-bak-` file, which is the user's only copy of the old text after an interrupted in-place save. The "Open Backup" toast then opens a text that Replace already changed.
- `git check-ignore` with the template `.gitignore` (`internal/templates/templates.go:134`, pattern `.pagezero-*`): `.pagezero-abc.tmp` is ignored; `.a.asm.pagezero-123456` and `.a.asm.pagezero-bak-123` are not, and `git status` shows them as untracked. The pattern matches the older `.pagezero-*.tmp` names of the other writers, not the `.name.pagezero-*` names `WriteAtomic`, `zpasm` and `builtin` use. A "stage all" in the git panel would commit a backup copy.
- Both need a crash (kill -9, power loss, or a failed restore) in a window of milliseconds, so the chance is low; the effect on the backup is the reason this is a PROBLEM and not a PROPOSAL.
Fix: add `.*.pagezero-*` to the template `.gitignore`; make the file search skip names that `document.IsBackupName` accepts and names with the `.pagezero-` temp form (`.X.pagezero-<digits>`), at least for Replace; optionally name leftover temps in the same toast as the backups. Size S (search, template, tests).

## PROBLEM 2: four writers still rename over the name (S)

None of them loses text; the symptom is a silently diverged hard link or a link replaced by a file.

- `source.WriteBinary` (`internal/gfx/source/binary.go:343`, own `writeAtomic` at `:354`), used by the binary range editor tab (`binRangeSave`, `internal/ui/gfx_src.go`). Probe: file `a.bin` with hard link `b.bin`; after the save `b.bin` still has the old bytes ([1 2 3 4]). A symlink is followed (`EvalSymlinks`) and kept (probe: link still a link). Mode is kept; owner is not. Temp is `.pagezero-*.tmp` (so the template `.gitignore` covers it).
- `project.editFile` (`internal/project/music.go:226`): used for edits of `pagezero.toml` made by dialogs (music entries, drive code and the like). Probe: `pagezero.toml` as a symlink to `real.toml`; after `editFile` the link is a regular file, `real.toml` is unchanged (the edit went to the new file). Text safe, but the project file is now detached from the file the user keeps elsewhere.
- `project.RenamePathsIn` (`internal/project/rename.go:229`): `Lstat` requires a regular file, so a symlink is refused (fine); a hard link is broken like above.
- MCP `write_file` (`internal/mcp/files.go:326`, own `writeAtomic`): `projectPath` does not resolve links. Probe: a symlink `c.txt` to `a.txt`, `writeAtomic(abs)` replaced the link by a regular file; `a.txt` still "old". The tool says "The replaced content is not kept", an agent decides what to write; the agent's text is in the new file.
Fix: send all four through `document.WriteAtomic` (the shared helper is in `internal/editor/document`; `internal/mcp` and `internal/project` may import it, check the import direction first because `project` is a low layer: if it is, move `WriteAtomic` to `internal/fsutil` and keep a thin wrapper in `document`). Size S to M (the layering decides). Tests: one hard-link and one symlink test per writer.

## PROBLEM 3: owner, extended attributes and fsync in the same writers (S)

Same writers as PROBLEM 2: no `chown` handling (`WriteAtomic` falls back to in-place when it cannot keep the owner; these do not), extended attributes (Finder tags, quarantine) are not copied, and `project.editFile`, `RenamePathsIn`, `macros` do not call `Sync` before the rename, so after a power loss the project file can be empty on some file systems (ext4 delayed allocation; APFS normally fine). `fsutil.CreateTemp` keeps mode. Not tested (no second user, no power loss). Fix: with PROBLEM 2's fix the first two come free; add `f.Sync()` before `Close` in `editFile`, `RenamePathsIn` and `writeMacros`. Size XS after PROBLEM 2.

## PROPOSAL 1: Replace in Files overwrites read-only files silently (S)

Probe: `ro.txt` (0444) replaced, mode kept, outcome "replaced 1", no question. Save asks before overwriting a read-only file (`saveAsks`); the bulk replace does not, and the confirmation (`findfiles_confirm`) names matches, files and open files only. The data is safe (bulk Undo and local history), but the user marked the file read-only on purpose. Suggest: skip read-only files and count them in the "skipped" part of `findfiles_done_skipped`, or name the count in the confirmation. Size S, with EN and PL strings.

## PROPOSAL 2: tile/map set export is not all-or-nothing (S)

`gfxed.tiles.go:365` writes each file of a set (`base+suffix`) through `WriteFileAtomic` in turn. Each file is whole, but a failure on the third leaves a mixed set (new first two, old rest). `confirmReplaceSet` asks first and the local history keeps the replaced files (`guardedWriteSet`). Suggest: write all temp files first, then rename, or say which files were written when it fails. Size S. Low value; record only.

## PROPOSAL 3: `macros.toml.bak` is not written atomically (XS)

`writeMacros` (`internal/ui/macro.go:716`) writes `path+".bak"` with `os.WriteFile` (truncate then write), error ignored. A failure in the middle leaves a short `.bak` while `macros.toml` is then replaced by the new text. The old text could be lost only if both fail. Application data, not project data. Suggest: write the `.bak` through the same temp and rename. Size XS.

## Sweep of writers of user files

For each: atomic (no truncated file on failure), hard link, symlink, mode.

- `document.WriteAtomic` (editor Save, Save As, `guardedWriteFile`, gfx/sprite/charset/map/screen editors through `gfxed.WriteFileAtomic`, disk and tape image Save through `diskModel.save`, exports of the gfx editors, `binview` export, vars/routines/sfx/coverage guard users): atomic; hard link kept (in place with a copy that is restored on failure); symlink kept; mode kept; owner kept or falls back to in place.
- `search.writeAtomic`, `ide.writeKeepMode` (Replace in Files, per-match replace, bulk Undo, Rename Symbol on closed files): same helper, same behaviour. Fixed since audit 42.
- Local History Restore: text version is one undoable buffer edit (no disk write); binary version goes through `guardedWriteFile` after `histKeepFileMode`. Fine.
- Git discard (file, hunk, all): git restores the file; before that `histKeepFileMode(ActionDiscard)` keeps the file in the local history (`gitpanel.go:618`, `gitpanel2.go:415`). Git itself breaks a hard link and does not follow a symlink; not our code.
- `source.WriteBinary`: atomic, mode kept, symlink kept, hard link broken, owner lost. PROBLEM 2.
- `project.editFile`, `project.RenamePathsIn`: atomic, mode kept (`fsutil.CreateTemp`), no fsync; symlink replaced (editFile) or refused (RenamePathsIn); hard link broken. PROBLEM 2 and 3.
- MCP `write_file`: atomic, mode kept, fsync yes; symlink replaced; hard link broken. PROBLEM 2.
- `writeMacros`: atomic for the main file (mode kept, no fsync); `.bak` not atomic. PROPOSAL 3.
- Generated, not user-edited files: `varalloc` generated file (chmod 0644 always, atomic), `tilegen` outputs (atomic), `lsp` `compile_commands.json` (atomic), `build/disk.go`, `tape.go`, `cart.go` and other build outputs (atomic, mode 0644, they replace the previous build output on purpose), `coverage.go` `build/coverage.info` (plain `os.WriteFile` under `guardedWrite`; a generated report, no harm), `prgimport` and `foreignproj` (new files, `O_EXCL` for the first; `foreignproj` uses plain `os.WriteFile` into a folder it just made).
- New-file writers with `O_CREATE|O_EXCL` (templates, examples, tutorial, exports to a free name, `writeNew`, disk exports): never overwrite; on a write error the file is removed.
- App data (settings, session, localhist index, snapshot index, hvsc cache, extools download): atomic temp then rename; not user project files.
- Project file edits by the app go only through `editFile`; the project file never names a program (unchanged).

## Fresh sweep, save/build/run/debug/git

- Build: `saveAllThen` runs before the build; a refused save stops it. `project.go:740` refuses an output that overwrites a source (`prj_output_overwrites`). Reading and the existing tests only.
- Run and Debug do not write project files; the disk image for "run from disk" goes to a temp folder (`disk_run.go:57`, `0600`).
- Save pipeline, Git commit with unsaved files, discard, pull/switch/abort and the dirty-tab check: no change since audit 42; no new finding.
- Backup toast: unchanged (bounded scan, regular files only).

## Not checked

Windows and Linux; a real kill -9 during a save, a power loss (fsync claims are from reading); a real VICE Run, Debug or Restart through the app; Rename Symbol through the UI on hard-linked files (only the writer test); `music/tracker.go` export over an existing `.sid` (it renames a temp over `out`; not read for a confirmation question); `sdcopy`, `portable` and `pzpack` writers (not user project files); MCP `write_file` through the real tool entry; whether the file explorer or the symbol index also show `.name.pagezero-*` leftovers beyond the Find in Files probe; GUI pixels; the bench.
