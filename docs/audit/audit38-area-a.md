# Audit 38, area A (files, editing, build/run/debug, git data safety)

Tree: f27-int (branch f54-audit-a), read-only. Paths repo-relative. macOS only, git 2.55. Probes were temporary tests (`internal/gitrepo/zz_probe38_test.go`, `internal/ui/zz_probe38_test.go`, `internal/debugger/zz_probe38_test.go`, `internal/debugger/zz_probe38b_test.go`), all deleted afterwards. Git probes ran headless against real temporary repositories with an isolated git config. The Rewind timeline and the memory write path were probed against a real x64sc (`PAGEZERO_VICE_TESTS=1`, `-sounddev dummy`, foreground, the test's own cleanup stopped VICE; `pgrep x64sc` showed nothing left). The UI parts ran in the headless harness. The GUI was not launched.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 4, PROPOSAL 2. One of the problems loses work (PROBLEM 1).
- Audit 37 area A re-check: 5 of 5 items Fixed (Rewind selection by point ID; stash clash pre-check; honest refusal note; Discard no-copy note over 2 MB; submodule question text), 0 Not fixed, 0 Regressed. The pre-check has gaps, see PROBLEM 3.
- PROBLEM 1 (S): Abort of a merge, rebase or cherry-pick throws away what the user did since the operation began (hand-resolved and even staged conflict files) with no copy and a question that does not say so ("Give up the merge and go back to the state before it?"). Discard keeps a copy; Abort does not.
- PROBLEM 2 (S): a stash Apply or Pop that conflicts (clean tree, tracked file changed on both sides) is reported as "Git refused to apply the stash. These files are in the way: both modified:   main.asm ... Move or delete the files". Git did not refuse: it merged and wrote conflict markers. The "file" is a status line of git's own output. The advice (move or delete the file) is wrong and can cost work.
- PROBLEM 3 (S): the stash clash pre-check misses some cases, and then git half-applies the stash again: a file where the stash needs a folder (raw git text, no next step), a clash past the 5000th name, and a clash past the first 256 KB of names.
- PROBLEM 4 (S): the memory editor has no undo, and Edit > Undo while it is active undoes the source text instead. A memory edit also replaces the stop point of the same position in the Rewind list, so Rewind cannot return to the state right before the byte was changed; "Undo Last Step" goes one instruction further back.
- PROPOSAL 1 (S): the PETSCII and screen-code columns of the memory tab are drawn as one string at the true glyph advance, but the click cells and the cursor cell use the rounded cell width. At some scales the cursor glyph overlaps its neighbour and the right part of far glyphs hits the next cell.
- PROPOSAL 2 (XS): the Abort question prints the raw English operation name ("merge", "cherry-pick") in the Polish text too.
- Save, build, run, debug flows: nothing under those code paths changed since audit 36 (the diff from the audit 36 report to this tree touches only git, Rewind, palette, memory editor, keymap labels, locales and docs); no new data-loss path found there.

## Re-check of audit 37 area A

- Rewind selection by point ID: Fixed. Code (`rewindKeepSelection`) maps the clicked row to an ID from the rows drawn last frame, finds the row of that ID each frame, clears it when the ID is gone. `TestRewindSelectionFollowsThePointID` passes (new point keeps point 7 selected, Enter restores 7, a pruned point clears). A new debug session creates a new dock (`s.dbg = newDebugUI()`), so a stale ID cannot match a new timeline. Real x64sc: 5 steps, then Rewind to the third point and one step: the list became ids 1, 2, 3, 60 (the old ids 4 and up are gone, 60 is new, none reused); Continue, 600 ms, Pause added ids 61 to 67 (periodic points and the pause stop). IDs are monotonic and never reused, which is what the ID selection needs.
- Stash clash pre-check: Fixed for the common case. Real temporary repos: untracked clash (file) is refused before git starts, `main.asm` untouched, stash kept (existing test `TestStashApplyPopRefuseBeforeGitOnUntrackedClash`, passes; apply and pop). Probed beyond that:
  - dangling symlink where the stash has a file: detected (`Lstat`).
  - folder where the stash has a file: detected.
  - names that would escape the repository: git's own `mktree` accepts an entry named `..` and one named `.git` (it refuses `../x` with a slash). `StashClashes` skips `..` by `filepath.IsLocal`; `.git` is reported as a clash (harmless, it exists). It only calls `Lstat` and never writes. No escape.
  - gaps: see PROBLEM 3.
- Honest refusal note: Fixed. `git_err_stash_files_*` now says "Git may already have applied the tracked changes of the stash (the Changes list shows them); the stash is kept. Move or delete the files, undo those changes, then Apply again." But see PROBLEM 2: the same text is shown for a plain merge conflict, where it is wrong.
- Discard no-copy note over 2 MB: Fixed. `TestGitDiscardQuestionSaysNoCopyOfBigFile` passes: "The file is over 2 MB, so no copy of it is kept in the local history." appears for a 2 MB + 1 file and not for a small one.
- Submodule question text: Fixed. `git_mod_ask_message` now says "Git refuses a submodule with uncommitted changes; local commits on a detached HEAD stay only in its reflog."
- Also still holding (audit 36/37 items): Discard keeps a binary copy (`TestGitDiscardKeepsBinaryCopy` passes), stash Pop question and refusal (`TestStashPopQuestionAndRefusal` passes).

## PROBLEM 1: Abort throws away the work done since the operation began, with no copy and no word of it (S)

Repro: make two branches that change `main.asm` on the same line. Merge one into the other (conflict). Edit `main.asm` by hand, resolve, even `git add` it. Git panel, Abort (button or "Abort Merge or Rebase"), confirm.
Evidence (real temporary repo, UI harness): the question is title "Abort", text "Give up the merge and go back to the state before it?", default Cancel. After Abort the disk shows `mainline\n` again; the hand-resolved text ("resolved by hand, a lot of work") is gone. Local history has 0 versions for the file (`histStore().Versions` = 0). `gitrepo` probes: merge, rebase and cherry-pick Abort all behave the same (an untracked file next to it survives). With rebase, the commits already replayed before the conflict also leave the branch (they stay in the reflog only). Continue works for all three (probed; no editor opens; log shows the expected commit).
Impact: all work in the conflicted files since the operation began is lost; a staged file survives only as a dangling git object. Discard asks and keeps a copy for the same kind of loss, Abort neither names the loss nor keeps a copy (ux-principles 4.1, 4.5). If the file was saved from the editor, the editor's local history may hold the version; a hand edit made elsewhere does not. The question is explicit that it goes "back to the state before it", so this is not a bug, but the loss is easy to underestimate.
Fix: before running `Abort`, for every file in `Status.Conflicted`, `Staged` and `Changed`, keep a local-history copy (the same helper the Discard path uses, `histKeepFileMode`), and make the question name the count: "Give up the merge? {{N}} files with your changes are reset; a copy of each is kept in the local history." Size S.

## PROBLEM 2: a stash Apply or Pop that conflicts says "Git refused ... files are in the way: both modified: main.asm" (S)

Repro: `main.asm` changed and stashed with `-u`; commit a different change to `main.asm`; clean tree. Stash tab, Apply (or Pop).
Evidence (real repo, UI harness): no question (tree is clean), then the red note "Git refused to apply the stash. These files are in the way: both modified:   main.asm. Git may already have applied the tracked changes of the stash (the Changes list shows them); the stash is kept. Move or delete the files, undo those changes, then Apply again." Disk: `main.asm` holds conflict markers (`<<<<<<< Updated upstream` ... `>>>>>>> Stashed changes`), status shows one conflicted file, the stash is kept (Pop keeps it too). `stashRefusal` takes the indented lines of git's stderr (here the `both modified:   main.asm` line of git's status block) for a list of files.
Impact: git did not refuse; it merged and left markers. The note names a made-up "file", says to move or delete the file, and says nothing of conflict markers or of how to finish (resolve in the editor, stage; the stash stays until dropped). A user following it deletes or moves a file that holds both sides. No data is lost by itself (stash kept, committed version in git).
Fix: in `stashRefusal` accept only names git prints in the "already exists, no checkout" / "would be overwritten" form, and recognise the `CONFLICT (` lines: show a separate note "The stash was applied with conflicts in N files. Resolve them in the Changes list, then drop the stash when done." The same applies to Pop ("the stash is kept"). Size S.

## PROBLEM 3: the stash clash pre-check has gaps; git then half-applies again (S)

Repro and evidence (real repos, UI harness or `gitrepo`):
- A file where the stash needs a folder (stash holds `a/b.txt`, the tree has a file `a`): `StashClashes` returns nothing (`Lstat("a/b.txt")` gives ENOTDIR). The question is the dirty one or none; after Apply `main.asm` holds the stash text (tracked part applied) and the note is git's raw text "fatal: cannot create directory at 'a': File exists / error: could not restore untracked files from stash": English only, no file list, no next step, nothing about the half apply.
- More than 5000 untracked names (`maxStashClashChecks`): a stash with 5200 files and a clash at name 5150 is not detected; `main.asm` ends half applied (git then names the file, so the refusal note shows it).
- Long names: `ls-tree` is read with a 256 KB limit and the result is used even when `Truncated`. With 100-character names only the first 2341 of 3500 names are seen; a clash at 3400 is not detected (same half apply). The last name read may be cut in the middle.
Impact: in these cases the old half-applied state returns, with no loss of files (the stash is kept, the tracked file was clean or the user confirmed a question), but with a poor message in the first case.
Fix: treat ENOTDIR and "a parent is not a folder" as a clash (check each parent of the name with `Lstat`, size XS); when the name list is truncated or longer than the check limit, say so and ask instead of starting silently ("The stash holds more than N untracked files; they were not all checked"), and drop a cut last name (S).

## PROBLEM 4: the memory editor has no undo; Edit > Undo undoes the source text (S)

Repro: stopped session, Memory tab, click a byte, type two hex digits (written at once to the machine). Press Cmd+Z, or use Edit > Undo, or step Undo Last Step.
Evidence (UI harness with the fake session and real x64sc):
- Cmd+Z with the memory cursor on: nothing happens, no status (the byte stays; the source text is untouched).
- Edit > Undo (menu, palette): the item is enabled (`canStep` is true when the source tab has undo history) and `editStep` undoes the typed source text; the memory cursor ends (the editor takes the focus). The user meant the byte.
- Real x64sc: stopped at a stop point (ids 1 to 4, K 5089485 ... 5089495). Writing a byte replaces the stop point of the same K (id 4 becomes id 5, a second write id 6); the pre-edit state is no longer in the list. "Undo Last Step" (`PreviousStop`: stops with K strictly before the current one) picks id 3, the stop before the last instruction, and so undoes one step plus the edit.
Impact: a mistyped byte (two keystrokes at the cursor, no confirm, the byte after it is the next target) cannot be taken back except by undoing one instruction too. The machine state is not a file, so this is not file loss. It breaks ux-principles 4.1 (prefer Undo) and 3.1 (an Undo that touches something else).
Fix: keep the old bytes of each memory write in a short stack (e.g. 64 entries) in `memEdit`; Cmd+Z (and Edit > Undo while the cursor is on, and `canStep` for it) writes the old byte back; a toast or the status names the byte ("$0802 back to $A9"). For Rewind: keep the pre-edit point (record the edit as an additional point instead of replacing the stop of the same K). Size S for the stack, M for the Rewind change.

## PROPOSAL 1: PETSCII column glyphs and click cells drift apart at some scales (S)

Evidence: `dock_memedit.go` draws the PETSCII text of a row as one string (or three pieces around the cursor cell), so glyph k sits at `k * advance`, while the click zone and the Selection cell are at `k * cw` with `cw` rounded (`measure`). Measured with the shaper (100 glyphs of the mono font) at 12 sp:
- scale 1.00: advance 7.204, cw 7, glyph 15 drawn 3.1 px right of its cell
- scale 1.10: 7.797 vs 8, -3.0 px
- scale 1.33: 9.610 vs 10, -5.9 px (the centre of glyphs 13 to 15 lies in the neighbour's cell)
- scale 1.75: 12.610 vs 13, -5.9 px
- scale 2.00: 14.407 vs 14, +6.1 px (the usual Retina scale)
- scale 3.00: 21.610 vs 22, -5.9 px
- scales 1.25 and 2.50: exact.
With the cursor in the column, the left piece ends at the true advance and the cursor glyph starts at `cur * cw`; at scale 2.0 and cursor 15 the neighbour glyph (14) is drawn 6 px into the cursor cell. This is arithmetic from the measured advance, not a pixel capture (the GUI was not launched). `TestMemPETSCIIPiecesNeverTruncate` checks only ellipsis, not position.
Fix: draw the PETSCII and screen-code columns per glyph at `x + k*cw` (as the hex cells are drawn), or set the cell grid from the true advance. Size S. Not counted as a problem because clicks on a glyph centre still hit the right cell at all scales except 1.33.

## PROPOSAL 2: Abort names the operation in English in the Polish UI (XS)

`git_abort_message` prints `{{.Op}}` raw ("merge", "rebase", "cherry-pick", "revert"). Polish keeps rebase and commit as loanwords, so it may be fine; a mapped word is clearer. Size XS.

## Fresh sweep, no fault

- Abort with nothing under way: merge, rebase, cherry-pick, revert give git's own message; an unknown name gives "nothing to abort". Abort asks (Cancel default) and Cancel changes nothing.
- Continue: merge, rebase and cherry-pick finish with the resolved text, no editor opens, status clean (the UI refuses Continue while a file is still conflicted).
- Abort with an unsaved open editor tab on the conflicted file: the tab keeps its unsaved text ("UNSAVED " + conflict markers) and the disk shows the aborted version; no automatic overwrite either way within 1.5 s of frames. Whether the external-change question appears at the next focus was not driven (see Not checked).
- Stash Apply and Pop on a clean tree with a tracked conflict leave the stash entry (git behaviour).
- Memory editor: two nibbles write one byte and advance, Escape drops a half byte, Enter writes a half byte, arrows, Tab, running machine and drive memory are read only (existing tests pass); PETSCII column writes the code that draws the typed character.

## Not checked

Windows and Linux; the bench; GUI pixels (PETSCII drift is arithmetic); a real VICE Run, Debug, Restart and Stop through the app; whether an external change (after Abort or a conflicted stash) raises the Reload question for an open tab on the next window focus; pull and push against a real remote; submodule clone over the network; rebase abort with more than one replayed commit and the reflog text; stash entries other than index 0; memory edits in banks other than the main one.
