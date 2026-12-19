# Audit 44, area A (files, editing, build/run/debug, git data safety)

Tree: f28-int = main = 1.5.0 at 4cbd3776 (branch f62-audit-a), read-only for product code. Paths are repo-relative. macOS only. The GUI was not launched and no real VICE was used.

## Scope and method

A fresh broad sweep after the release, not a regression check. Audits 40 to 43 named `editor`, `search`, `ide`, `ui`, `project`, `fsutil`, `mcp`, `gfx` and `i18n` many times and `build`, `debugger`, `gitrepo`, `templates` a few times. They never named these packages, so this sweep read them first:

- `internal/foreignproj` (import of C64 Studio and other foreign projects)
- `internal/prgimport` (PRG to project)
- `internal/pzpack` (pack and unpack, zip entries)
- `internal/localhist` (local history store)
- `internal/portable` (portability check and quick fixes) and its caller `internal/ui/project_pack.go`
- `internal/sdcopy` (copy to a card)
- `internal/extools` (tool download and unpack)
- `internal/ui/tomlfollow.go` (side files that follow a rename) and `internal/project/rename.go`
- child process output capture (`ide/clangd.go`, `extools/check.go`, `build`, `vice`, `opencbm`)

Probes were temporary tests (`internal/foreignproj/zz_probe44_test.go`, `internal/localhist/zz_probe44_test.go`, `internal/ui/zz_probe44_test.go`, `internal/project/zz_probe44_test.go`, `internal/prgimport/zz_probe44_test.go`), all deleted afterwards.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 5, PROPOSAL 3.
- No path was found where a normal save, build, run, debug or git flow loses text.
- PROBLEM 1 (S): a foreign project that has a folder symlink makes Import copy files from outside the project into the new project.
- PROBLEM 2 (S): the portability quick fix (single and Fix All) bypasses the write guard: it writes files that have unsaved edits open, keeps nothing in the local history, and cannot be undone.
- PROBLEM 3 (S): `RenamePathsIn` follows a folder symlink and rewrites a file outside the project; a refused or failed rewrite of a side file is swallowed without a word.
- PROBLEM 4 (S): a damaged or unreadable local history `index.json` makes the next save delete every older version of that file.
- PROBLEM 5 (XS): the portability fix writer keeps its own temp-and-rename code (hard link broken, no fsync, odd leftover name).
- PROPOSAL 1 to 3: partial project left behind by a failed foreign import; local history key is case-sensitive on a case-insensitive disk; foreign project names miss the Windows device-name check.

## PROBLEM 1: foreign project import follows folder symlinks out of the project (S)

`internal/foreignproj/foreignproj.go:162` (`resolve`), used by `addFile` (`:409`) and copied by `Write` (`:367-374`).

`resolve` joins the relative path to the foreign project folder and calls `os.Lstat` on the result. `Lstat` does not follow the last element only; a symlink in an earlier element is followed. `SafeRel` checks the text (no `..`, no drive), so the text passes, and `Write` then reads the file with `readCapped` and writes it into the new project.

Scenario: a downloaded C64 Studio project (a git clone keeps symlinks) holds `lib -> /Users/me/Documents` and the project file lists `lib/notes.txt` (or `.asm`, `.bas`). Import copies that file into the new project folder. The user sees a normal import; the later "Export project" or a git push of the new project publishes a file from outside. The code comment of `resolve` says "symlinks are not followed out of it", which holds only for the last element.

Proof (probe): foreign root with `lib` as a symlink to a folder that holds `secret.txt`; `addFile(root, "", "", "lib/secret.txt")` returned `ok=true`, no warning; `Write` then produced `<dest>/lib/secret.txt` with the text "SECRET".

Fix: `EvalSymlinks` on the file and on the root and require the result inside the root (or `Lstat` every element). Size S. Test: one folder-symlink case per converter entry (`addFile`).

## PROBLEM 2: portability quick fix bypasses the write guard (S)

`internal/ui/project_pack.go:182` (`portFixSelected`) and `:193` (`portFixAll`) call `portable.ApplyFix` and `portable.FixAll` (`internal/portable/portable.go:416`, `:493`). Every other app write of a file that may be open goes through `guardedWrite` (`internal/ui/guardwrite.go`) so that: a tab with unsaved edits refuses the write, the old text goes to the local history, and a clean tab is reloaded. `TestNoUnguardedWriters` only counts direct `os.*` calls in package `ui`, so a call into `portable` is not seen.

What is lost: the unsaved edits are not lost, but (a) the file on disk changes under a dirty tab and the user gets a "changed outside" conflict at the next save, and (b) the "Fix all" for the line-ending problem rewrites every affected source file (CRLF to LF) with no copy in the local history, so there is no way to take it back. Local history is the only undo for a disk rewrite.

Proof (probe in `internal/ui`, project opened with `main.asm` that has a fixable absolute include): put "MY UNSAVED WORK" into the open buffer, run `portFixAll()`. Result: status "Fixed 1 problems.", disk text rewritten (`!source "inc.asm"`), buffer still "MY UNSAVED WORK" with `modified=true`, local history versions for the file: 0.

Fix: wrap the call in `guardedWrite` for each affected path (refuse and name the dirty file; keep history first; reload after), and extend `TestNoUnguardedWriters` or add a test so that package calls that write project files are listed too. Size S.

## PROBLEM 3: side files that follow a rename: link followed, errors swallowed (S)

`internal/ui/tomlfollow.go:121` and `internal/project/rename.go:229` (`RenamePathsIn`).

1. The function checks `Lstat` of the final name only. A folder symlink inside the project (`tests -> /elsewhere`) is followed and the file outside is rewritten. Proof: `tests` linked to a folder outside the root holding `t.toml` with `snapshot = "old.sav"`; `RenamePathsIn(root, "tests/t.toml", ["snapshot"], "old.sav", "new.sav")` returned `n=1, err=nil` and the outside file now says `new.sav`. Same class of escape as `ResolveLink` guards elsewhere (`guardedWriteFile` refuses a link that leaves the project).
2. The caller discards the error: `if n, err := project.RenamePathsIn(...); err == nil && n > 0`. A side file that is a symlink gets `"vars.toml is not a regular file"` (proved) and the user sees nothing: the rename of a data file succeeded, `vars.toml` still names the old path, and the next build or game test fails far from the cause.
3. The rewrite is done without the local history (no `histKeepFile`), unlike `guardedWrite`. A read-only side file is also rewritten silently (proved: mode 0444, `n=1`), the same class as the known Replace findings but a different writer.

Fix: refuse links that leave the root; collect the failed names and put them in the follow status next to the existing "left alone" warning; keep the old text in the local history. Size S. Test: link, read-only and failure cases.

## PROBLEM 4: a damaged local history index makes the next save wipe the file's older versions (S)

`internal/localhist/localhist.go:409` (`loadIndexLocked`), `:381` (`dropUnreferenced`), `:337` (`write`).

`loadIndexLocked` returns an empty index when `index.json` is damaged, too big (over 1 MB) or has another `V`. `write` then adds one version and calls `dropUnreferenced`, which deletes every `.v` blob that the (new, one entry) index does not name. The index is written atomically, so a damaged one needs a rare event (a full disk while writing the temp in older builds, a copy of the settings folder made mid-write, a newer app version that bumped `indexVersion` and a downgrade). The effect is the whole history of that file gone at the next save, without a message, although every blob was intact on disk.

Proof (probe): three saves of one file (3 versions), replace `index.json` with `{`, save a fourth text: folder has one blob and a new index, `Versions` returns 1.

Fix: when the index exists but cannot be read, do not run `dropUnreferenced` (or move the folder aside as `index.json.bad` and keep the blobs). Size XS to S.

## PROBLEM 5: portability fix writer is a private copy of the safe writer (XS)

`internal/portable/portable.go:464` (`writeAtomic`). Used by `ApplyFix`, which rewrites source files. It writes `.pz-fix-*.tmp` then `Chmod` and `Rename`: a hard link of the file is broken (the other name keeps the old text), a link is replaced only if the caller passed a regular file (it did `Lstat`, so links are refused, fine), there is no `Sync`, extended attributes and owner are dropped, and the temp name does not match `fsutil.IsLeftoverName` or the template `.gitignore` (`.*.pagezero-*`), so a crash leaves a file that Find in Files and git show. Same family as audit 43 PROBLEM 2/3, in a writer that audit missed. Fix: use `fsutil.WriteAtomic`. Size XS. Combine with PROBLEM 2.

## PROPOSAL 1: failed foreign import leaves a half project (XS)

`internal/foreignproj/foreignproj.go:329` (`Write`) creates the folder and writes files one by one; on a write error it returns and leaves what was written (no `pagezero.toml`). `prgimport.Write` cleans up (`undo`), this one does not. A second try picks `name_2` because the folder is not empty, so the user gets two folders. Suggest the same undo list. By reading.

## PROPOSAL 2: local history key is case-sensitive on a case-insensitive disk (XS)

`internal/localhist/localhist.go:122` (`Key`, `normPath`) lower-cases only Windows paths. On macOS (and Windows with a lower-case rename of the project folder on Linux-style paths) a file opened as `Main.asm` after a case-only rename gets a new key and its old versions are not offered. Data is kept but unreachable until the rename is done through the app (`Move`). By reading, not proved on a real case-insensitive volume.

## PROPOSAL 3: Windows device names in foreign project names (XS)

`internal/foreignproj/foreignproj.go:122` (`SafeRel`) checks drive letters, dots and control characters but not device names (`CON`, `NUL`, `AUX`, `COM1`), which `project.CheckRelPath` and `sdcopy` do. A foreign project that comes from a zip made on another system may list `aux.asm`; on Windows `Lstat` of the source refuses it, so the damage is a missing file and a warning only. Use `project.CheckRelPath` rules. By reading.

## Checked and clean

- `pzpack.Import` (`internal/pzpack/pack.go:235`): entry names go through `CleanName`; links, special files, encrypted entries, duplicates, folder/file clashes, size and ratio caps, hash check while writing, `O_EXCL`, cleanup on failure. No finding.
- `extools` download and unpack (`internal/extools/download.go`): `safeName`, `mkdirInside` (refuses links on the way), `O_EXCL`, budget, SHA-256 before use, replaces an install only when it has the marker. The old install is removed before the rename; a failing rename leaves no tool, which a new install repairs (noted, not a finding).
- `sdcopy.Copy` and `ValidFolder`: Windows device names, drive and share forms, atomic temp with `Sync`, size cap. No finding.
- `prgimport` (`Write`, `TargetDir`, `Convert`): path check through `project.CheckRelPath` and `Inside`, `O_EXCL`, undo list. Probe timing of `Convert` on 65 000-byte inputs (random, NOPs, JSRs, branches, quotes, zeros): 0.5 ms to 26 ms. No quadratic scanner found.
- Child process output: `clangd.go` `limitWriter` (4 KB), `extools.capWriter`, `cappedWriter`, `opencbm` `limitWriter`, `vice` `reap_ps` (16 MB cap). All capped.
- `localhist` apart from PROBLEM 4: index entries validated (hash, size, time), blobs checked against their SHA-256 at read, atomic writes with `Sync`, `Clear` and `Move` only touch valid key folders.

## Not checked

Windows and Linux runs (only `SafeRel` and path rules read for Windows); a real kill during a write; real VICE and real external tools; a case-insensitive volume for PROPOSAL 2; the GUI path of the foreign import dialog (`internal/ui/import_foreign.go`) beyond reading its call; `internal/disk` and `internal/cart` image parsers (large, parse-only, covered by earlier audit areas in part); `internal/snapshot`, `internal/scripts` sandbox, `internal/tutorial`, `internal/snippet` file readers (only grep for writers: none write user files); `internal/gitrepo` and `internal/gitdiff` output parsing (covered by audits 40 to 43); timing of `Convert` on real programs; GUI pixels; the bench.
