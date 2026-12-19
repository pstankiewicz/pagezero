# Audit 37, area A (files, editing, build/run/debug, git data safety)

Tree: f27-int (branch f53-audit-a), read-only. Paths repo-relative. macOS only, git 2.55. Probes were temporary tests (`internal/gitrepo/zz_probe37_test.go`, `internal/ui/zz_probe37_test.go`, `internal/debugger/zz_probe37_test.go`), all deleted afterwards. Git probes ran headless against real temporary repositories with an isolated git config. The Rewind timeline was probed against a real x64sc (`PAGEZERO_VICE_TESTS=1`, `-sounddev dummy`, foreground, the test's own cleanup stopped VICE; no x64sc left behind) and against the fake session of the UI harness. The GUI was not launched.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 2, PROPOSAL 2. No file data loss found.
- Audit 36 area A re-check: 8 of 8 items Fixed (stash patch with untracked files, also the legacy path; Discard keeps a copy of binary files, tracked and untracked; Apply/Pop re-read the status; the question mentions untracked files; Pop has its own title and text; refusal names files, bounded; next step named; Cancel changes nothing), 0 Not fixed, 0 Regressed. Audit 36 PROPOSAL 2 is only half fixed, see PROBLEM 2.
- PROBLEM 1 (S): the Rewind list selection is an index into a newest-first list and is not reset on a new stop. After a new stop (step, or Pause after Continue) the highlight stays on the same row number but now marks a different, newer point. Enter or a double click restores that other point, not the one the user clicked. The next step then drops the recorded future of the point that was restored.
- PROBLEM 2 (S): a refused stash Apply or Pop with clashing untracked files has already applied the tracked part of the stash. The message says "Git refused to apply the stash ... The stash is kept", so the user believes nothing happened. The next Pop is then blocked by `main.asm`, which the first Apply changed.
- PROPOSAL 1 (XS): Discard keeps no copy of a file over 2 MB (`localhist.MaxFileBytes`); the question still says "cannot be undone", which is then true.
- PROPOSAL 2 (XS): the submodule update question could say that a local commit on a detached HEAD of a submodule is left only in the reflog.
- Save, build, run, debug flows: unchanged since audit 36 (no change under those code paths in `git diff` of the f52 merges), nothing new found.

## Re-check of audit 36 area A, on real temporary repositories

- Stash patch shows untracked files: Fixed. `ShowStash` now uses `--include-untracked`, and falls back to `showStashLegacy` (tracked part, then `<stash>^3`). Probed both by direct call on three stashes: untracked only, tracked plus a binary plus a file with a space in its name, an empty untracked file. Both paths show every file (the binary shows "Binary files /dev/null and b/b.spr differ"). Oddity, not counted: the legacy path prints two `--stat` blocks (tracked, then untracked) instead of one.
- Discard keeps a binary copy: Fixed. Probe with a tracked `t.d64` (changed, binary), an untracked `u.spr` (bytes `a\0b\1`) and an untracked text file: each had 1 local history version after the discard, and Cancel before it left all three files in place. The question text is unchanged ("cannot be undone"), now understated, which is the safe direction.
- Apply/Pop refresh the status before asking: Fixed. Probe with a status on screen that was stale (clean) and a tree dirtied outside: the question appeared. `gp.st` is updated from the fresh read.
- The question mentions untracked files: Fixed. 13 untracked files in the stash gave "The stash also holds 13 untracked files; git may put them back even when it then refuses."
- Pop has its own text: Fixed. Title "Pop stash onto changes", text says it deletes the stash and that the stash stays when git refuses; button "Pop".
- Refusal names blocking files, bounded, with the next step: Fixed. 13 clashing files gave "These files are in the way: u00.asm, ... u07.asm, .... Move or delete them (or commit your changes), then Apply again. The stash is kept." Eight names then ", ...". A non-ASCII name (`zażółć ą.asm`) was shown readable (git's quoted form is decoded).
- Nothing changes on Cancel: Fixed. Apply and Pop, Cancel: files unchanged, stash kept, no note.

## PROBLEM 1: the Rewind selection can move to another point; Enter restores that one (S)

Repro: stopped debug session with Rewind points. Click row 2 of the Rewind tab (selects, restores nothing). Step once with F10, or Continue and Pause. Press Enter (or double click the highlighted row).
Evidence:
- Real x64sc: after 4 `StepInto` calls the timeline went from 53 to 57 entries; each stop adds one point (ids 54 to 57, kind stop) at the newest end. While the machine runs, periodic points arrive about every 100 ms in the probe (ids 59 to 64); Pause adds one more (id 65). So the newest-first row numbers of every older point increase with each stop.
- `layoutRewind` draws the list newest first and `listRow(top+i, ...)` highlights `d.sel[tabRewind] == idx+1`; the selection is a row index (`dockRowClick`, `listKey`). `freshStop` (the reset on a new stop, B35-R2) is called for the Stack and Coverage tabs only; Rewind never calls it (`grep freshStop`: `coverage.go`, `dock_panels.go`).
- UI probe with the fake session (`undoFake`, entries 7, 8): click row 1 (id 7), a new stop adds id 9, Enter. Selected index stayed 1; `RewindTo` was called with id 8, not 7.
- The restored point is the one under the highlight at that moment, so what is restored matches the pixels; but the click selected another point, and nothing says the list moved under the selection.
Impact: a restore replaces the machine state. After the restore, the next step or edit truncates the recorded future (`truncateAfter` in `rwStepRecord`; real probe: after one step post-restore the list was 3 entries instead of 57). A wrong point therefore also costs the recorded run after it, if the user does not notice. The double click is safe in practice (both clicks within about 0.5 s, and the machine is stopped, so no new point arrives between them); a restore while the machine runs is refused.
Fix: keep the selected point's `ID` (not the row) in `d.sel`-like state for the Rewind tab, find its row each frame, and clear the selection when the ID is gone (truncated or evicted). Add a test with the `undoFake` flow above. Size S. Arguably the cheapest alternative: reset the selection on a new stop like the other tabs (XS), which also fixes it for stops but not for periodic points arriving while running.

## PROBLEM 2: a refused stash Apply or Pop is half applied, and the message says nothing happened (S)

Repro: stash with `-u` (tracked `main.asm`, untracked files). Recreate untracked files of the same names. Apply, confirm.
Evidence: the note says "Git refused to apply the stash. These files are in the way: ... The stash is kept." Disk after it: the clashing untracked files keep the user's text, but `main.asm` has the stash's text (the tracked part was applied before git gave up on the untracked files). The stash is still listed. A second try (Pop) lists `main.asm` among the files in the way, which the user never changed. The question before the action warns only about untracked files being put back.
Impact: no file is lost (the tracked file was clean, the stash is kept), but the user is told the opposite of what happened and the retry advice ("move or delete them") will not be enough. This is the remaining half of audit 36 PROPOSAL 2.
Fix: in the refusal text (`git_err_stash_files_*`) and in the dirty question say that tracked changes of the stash may already be applied and that `git status` shows what is left; or, better, run `git stash apply` for stashes with untracked files only when none of the untracked names exists (one `git ls-tree -r --name-only <stash>^3` plus a stat per name, bounded) and refuse before git touches anything. Size S for the text, M for the pre-check.

## PROPOSAL 1: Discard keeps no copy of a file over 2 MB (XS)

`histKeepFileMode` returns when `fi.Size() > localhist.MaxFileBytes` (2 MiB). A large disk or cartridge image discarded from the Changes list is gone; the question says "This cannot be undone", so it is honest. Say so in the question for such a file ("no copy is kept, the file is over 2 MB") or raise the limit for the safety mode. Not counted as a problem.

## PROPOSAL 2: submodule update and local commits (XS)

Question: Enter and double click on a Submodules row ask (count, default Cancel, checked in `TestGitSubmodulesRowAsksBeforeUpdating`). The buttons "Update" and "Update all levels" and the command `git.submodulesUpdate` act at once; they are explicit named actions, so no question is needed, and the toolbar buttons were never questions. Judgement: acceptable.
Real git probe (plain git, same command as `SubmoduleUpdate`: `submodule update --init --recursive`): a submodule with a dirty file and an unpublished commit on a branch is refused ("Please commit your changes or stash them"), nothing lost. A clean submodule on a detached HEAD with a local commit is moved to the recorded commit; the local commit is no longer on any branch and survives only in the reflog (HEAD@{1}). This is git's normal behaviour and the same as a manual checkout. Optional: add a sentence "Local commits on a detached HEAD in a submodule stay only in its reflog" to `git_mod_ask_message`. Not counted.

## Fresh sweep, no fault

- Hunk discard, Discard (file and untracked) ask with Cancel as the default; `git clean` runs with `--untracked-files=all` rows, so one row is one file, never a whole untracked folder (checked `status.go`).
- Submodule remove asks (Cancel default). Merge, Rebase, Branch delete, Tag delete, Stash drop ask (as in audit 36). Abort of a merge, rebase or cherry-pick goes through `gitpanel.go:945` and was not re-probed.
- Save All before Build, Run and Debug, atomic save, Reload and Overwrite questions: no code change since audit 36 (the f52 merges touched only git panel, Rewind rows, palette, selection colours, the memory editor, locales and docs).
- Memory editor (`dock_memedit.go`) changed in f52; it writes to the machine, not to files. Not probed.

## Not checked

Windows and Linux; the bench; the GUI pixels; a real VICE Run, Debug, Restart and Stop through the app (only the debugger session and Rewind timeline were run against x64sc, via `internal/debugger`); `git stash apply` that conflicts on a clean tree; Abort of merge, rebase, cherry-pick on real repos; pull and push against a real remote; a clone of a missing submodule over the network.
