# Audit 43 regression check, areas A and C

Scope: `git diff 86ab2816 410aaced` (merge of f59-fix-ac). Regression-only: the safe
writer moved to `internal/fsutil` (WriteAtomic, ResolveLink, PrepareAtomic/PendingWrite,
WriteSet), `fsutil.IsLeftoverName` in the walkers, `.*.pagezero-*` in the template
`.gitignore`, Replace in Files skipping read-only files, and the writers moved onto
WriteAtomic (source.WriteBinary, project.editFile, RenamePathsIn, MCP write_file,
writeMacros and its `.bak`, tile set export through WriteSet).

Checked: `go build ./...`; tests of fsutil, document, gfx/..., i18n, ide, mcp, project,
pzpack, search, templates, tilegen, ui/gfxed, and ui (Macro, NoUnguarded, FindFiles,
Replace): all pass. `GOOS=windows go vet` on fsutil, document, search, project, mcp:
clean. Embedded `en.toml.z` and `pl.toml.z` decompress to exactly the current
`en.toml` and `pl.toml`; the new "read-only" wording is in en and pl, all three plural
forms.

Probes (temporary `zz_regr_*_test.go`, deleted):
- WriteSet with 2 good files and a third in a missing folder: error, both old files
  keep their bytes, folder has no leftover temp. Success run: no leftover. A
  hard-linked target in a set: both names show the new text.
- MCP path to a project link that points outside the root: refused by `Resolve`
  ("leads outside the project folder through a symbolic link"), so following links in
  WriteAtomic does not let write_file escape. A link inside the project: link kept,
  target rewritten. A dangling link: refused before writing.
- Reading the code of Commit, PrepareAtomic, rewriteInPlace, WriteSet: every error path
  removes its temp file; success leaves none; a failed in-place write restores the old
  bytes.
- Walkers: IsLeftoverName is used by search, explorer (ListDir), Quick Open and the
  symbol index (both through `scanFiles`), MCP list_files and pzpack. `.pagezero-sha256`
  (extools marker) is excluded on purpose. No legitimate PageZero dotfile matches.

## Findings

### PROBLEM 1: "Replace file" on a read-only file does nothing and says "Replaced 0 matches"

`internal/ui/findfiles.go:578-600` (`replaceFileHits`) calls `search.ReplaceInFiles`
for a file that is not open. `ReplaceInFiles` now passes `skipReadOnly=true`
(`internal/search/files.go:439`), so the per-file button the user clicked on a
read-only file returns `ErrReadOnly`. The UI ignores `Skipped` for this path and shows
`findfiles_file_done` with `n = 0`: "Replaced 0 matches in x.asm". Nothing is lost, but the
user picked this file on purpose (the code comment on `replaceFilePick` says a
replacement the user picked is not skipped, and `ReplaceHit` honours that), and the
status gives no reason. The CHANGELOG and manual only describe the bulk Replace All as
skipping read-only files. Either let the per-file button write (pass `false`) or say
"read-only, left alone" in the status. Proved by reading: `replaceFileHits` has no
branch for `outs[0].Skipped != nil`.

### PROPOSAL 1: stale comment on WriteBinary

`internal/gfx/source/binary.go:309-312` still says "temporary file, then rename"; it
now also keeps hard links, the owner and symlinks (the inline comment says so). Comment
only.

## Out of scope, noted for after 1.5.0

- `gfxed.WriteFileAtomic` (binview, export_prg, pointers, disk tab) still replaces a
  symlink or hard link by a file, unlike the writers moved in this diff.
- Rename Symbol writes read-only files (Replace in Files now skips them).
- `WriteSet` is not a transaction when a rename fails after all temp files were written;
  the doc comment says so, and the CHANGELOG wording ("a failure leaves the old set
  whole") is accurate only for failures while writing the temp files.

## Gate verdict

FAIL: no data loss and no BUG, but one PROBLEM (silent no-op of the per-file Replace on a read-only file).
