# Audit 39, area A (files, editing, build/run/debug, git data safety)

Tree: f27-int (branch f55-audit-a), read-only. Paths repo-relative. macOS only, git 2.55. Probes were temporary tests (`internal/ui/zz_probe39_test.go`, `internal/ui/zz_probe39b_test.go`, `internal/debugger/zz_probe39_test.go`), all deleted afterwards. Git probes ran in the UI harness against real temporary repositories with an isolated git config. The memory editor ran in the headless harness with the fake session. The Rewind timeline and memory writes were probed against a real x64sc (`PAGEZERO_VICE_TESTS=1`, `-sounddev dummy`, foreground, the test's own cleanup stopped VICE; `pgrep x64sc` showed nothing left). The GUI was not launched. The existing tests for the audit 38 fixes pass (`TestGitAbort*`, `TestStash*`, `TestMemEdit*`, `TestMemPETSCII*`, `TestEditUndo*`, `internal/gitrepo`).

## Key findings (read first)

- Totals: BUG 0, PROBLEM 4, PROPOSAL 4.
- Audit 38 area A re-check: all items Fixed, 0 Not fixed, 0 Regressed (details below). The fixes leave four gaps, listed as PROBLEM 1 to 4.
- PROBLEM 1 (S): the Abort question says "their copies are kept in the local history" also when local history is off, and for a file over 2 MB. No copy is made then. Discard has the 2 MB note; Abort does not, and nobody looks at the "history off" case.
- PROBLEM 2 (M): a memory write while the machine stands at an older Rewind point deletes every later point (real x64sc: 32 points became 3 after one poke). Memory Undo puts the byte back but not the points. The point of the same moment is replaced as well.
- PROBLEM 3 (S): a memory write that is not undoable (more than 256 bytes, or not entirely inside the bytes the Memory tab shows) makes no undo step, says nothing and leaves the Redo steps, so a later Redo writes a stale value over it. The pre-edit Rewind point is replaced too, so such a write cannot be taken back at all.
- PROBLEM 4 (S): rebase Abort drops the commits already replayed, with the conflict resolutions made in them. The question counts only the files of the current stop. The resolution stays in the reflog only.
- PROPOSAL 1 (S): Undo of a write in the I/O area ($D000 to $DFFF) is not exact: it writes back what the panel read, and CIA/VIC registers do not read back what they hold.
- PROPOSAL 2 (S): the memory undo stack stays after a Rewind restore (from the code; not probed).
- PROPOSAL 3 (XS): two writes to one address before the panel refreshes record the same old byte; Undo then skips a step.
- PROPOSAL 4 (XS): the Memory tab edits the CPU view only. A write in a ROM area patches the ROM (real x64sc), the RAM underneath cannot be edited, and nothing says so.
- Item 2 verdict (replaced stop point): for an ordinary write (up to 256 bytes, inside the shown bytes, same session, 64 steps) memory Undo returns the exact earlier state, because only memory changes. What cannot be got back: the later Rewind points (PROBLEM 2), writes that are not undoable (PROBLEM 3), and exact I/O register state (PROPOSAL 1).
- Save, build, run and debug flows: no new data-loss path found. Nothing in those paths changed since audit 38 beyond the git, memory editor and palette fixes.

## Re-check of audit 38 area A

- Abort keeps copies: Fixed for merge, cherry-pick and rebase (existing test `TestGitAbortKeepsCopiesAndNamesTheLoss`, text and binary; passes). The question names the count ("2 files with resolved or staged changes will be reset; their copies are kept in the local history", 1 file in the singular). Operation names go through i18n (`git_op_*`; Polish "scalanie"). The cap works: a merge with 521 changed files asked "521 files ... Copies are kept of the first 500 only." and 499 files of the 520 added ones got a copy (the conflicted `main.asm` comes first, then the staged ones, so the hand work is within the cap). See PROBLEM 1 and 4 for what the question does not say.
- Rebase with two replayed commits: probed, see PROBLEM 4. The files of the current stop do get copies.
- Stash conflict note: Fixed. A tracked file changed on both sides gives "The stash was applied with conflicts in 1 file: main.asm. They hold conflict markers. Resolve them in the Conflicts group ...; the stash is kept, drop it when you are done." For Apply and Pop, index 0 and index 1 (stash list kept, disk holds the markers of the right entry "older").
- Clash pre-check: Fixed. Index 1 with an untracked clash: refused before git starts, "Nothing was changed and the stash is kept", file untouched. File where the stash needs a folder (`a` file, stash holds `a/b/c.txt`), index 1: refused, names `a`, tracked file untouched. More than the read limit of names: asks first, Cancel is the default (`TestStashTooLargeToCheckAsks`). The raw git refusal "cannot create directory" is localised (`TestStashRefusalCannotCreateDirectory`).
- Memory editor undo and redo: Fixed. In-place typing and Type bytes (`askMemByte`) both go through `memPut`. The stack holds 64 steps (`TestMemEditUndoStackIsBounded`) and 256 bytes per step. The status names the bytes ("$0802 is back to $A9."). Cmd+Z (Ctrl+Z elsewhere; `ModShortcut`) is a key filter on the cursor's own focus tag, so it fires only while the memory cursor has the keys; a blur leaves the editing. Edit > Undo and Redo follow the focus (`undoTarget`) and are off with nothing to undo or while the machine runs. The source text is not touched (`TestMemEditUndoRedo`). Gaps: PROBLEM 3, PROPOSAL 1 to 3.
- Edit > Undo by focus with the Effects panel up: Fixed (`TestEditUndoFollowsFocusWithEffectsUp` passes).
- PETSCII cells: Fixed. The glyphs of the PETSCII and screen-code columns are drawn one per cell at `x + k*cw` (`petCellX`), the same x the click zone and the cursor cell use. `TestMemPETSCII*` pass. The cell is at most 0.4 px narrower than the true advance, which the one cell of slack in `petPieceW` covers.

## PROBLEM 1: the Abort question promises copies that are not made (S)

Repro: a merge in conflict, Settings with local history off (or a hand-resolved file over 2 MB). Git panel, Abort.
Evidence (UI harness, real repo): with `lh.off = true` the question reads "Give up the merge and go back to the state before it? 2 files with resolved or staged changes will be reset; their copies are kept in the local history." With a staged file of 2 MB + 1 the text is the same. `histKeepFileMode` returns at once for `lh.off`, for a non-regular file and for a size over `localhist.MaxFileBytes`. Discard has `git_discard_nocopy` for the size; no path says it for "history off".
Impact: the user trusts the sentence and does not copy the resolved text away. It is the exact loss audit 38 PROBLEM 1 closed, for these two cases. The CHANGELOG already states the rule for the unsaved question: "says so only when it will be kept (history on, the file has a path, not too big or binary)". Abort should follow it (ux-principles 4.1, 4.5).
Fix: build the Abort text from the same test: count the files that will get a copy; when history is off say "Local history is off, so no copy is kept"; for files over the size limit name them or add the `git_discard_nocopy` sentence. Size S, plus both locales.

## PROBLEM 2: a memory write at an older Rewind point deletes all later points (M)

Repro: debug session with Rewind on, 5 steps (32 points in the list), Rewind to the third point (the list is still 32 long), type a byte in the Memory tab (or Type bytes).
Evidence (real x64sc, `Session.WriteMemory` as the panel calls it): before the write 32 points (ids 1 to 32); after one write at the restored position: 3 points, ids 1, 2 and a new one (the old id 3 is replaced; ids 4 to 32 are gone). Cause: `rwModified` calls `truncateAfter(k)` and then records the new point (`internal/debugger/rewindvice.go:292`, `rewind.go:257`). `rwBeforeRun` already drops the future when the machine runs on; the write itself does not change the recorded future.
Impact: a poke made only to look at something (or a typo) ends the whole recorded run after this point. Memory Undo writes the byte back but cannot bring the points back. The pre-edit point is replaced by the post-edit one, so "go back to exactly here" is gone as well, until Undo writes the byte and a new point is taken. Not a file loss; the timeline is the debugger's own work and rebuilding it needs a rerun, which for a program that depends on timing may not repeat.
Fix: do not truncate in `rwModified`; keep the replaced point when it holds a different state (record the edit as an added point at the same K, or mark the pre-edit one and keep it) and let `rwBeforeRun` drop the future when the program runs. Size M (timeline keys are by K; two points may share one).

## PROBLEM 3: writes that cannot be undone say nothing and leave stale Redo steps (S)

Repro: Memory tab shows 160 bytes. Type bytes starting two bytes before the end of the shown bytes, four bytes. Or Type bytes with more than 256 values. First Undo one earlier edit so that Redo has a step.
Evidence (UI harness): `memPut` makes a step only when `len(data) <= memStepMax` and `memBytes` finds all the old bytes in the snapshot. The probe: after the Undo, undo 0 redo 1; a 4-byte write across the end of the shown bytes and a 300-byte write both left undo 0, redo 1, no status text. The writes did reach the machine (`WriteMemory` is called either way).
Impact: no way back for these writes (the Rewind point is replaced as in PROBLEM 2, so there is no state to restore either), no word that Undo does not cover them, and the next Redo writes the stale step over the new bytes if the ranges overlap. Type bytes is the likely way to write a block, so this is the way the larger edits go.
Fix: read the old bytes from the machine at write time (`ReadMemory` of the exact range, one extra call) instead of the shown snapshot, so a step exists whenever the range fits; for a range above the limit, say "Not undoable: N bytes" in the status and drop the Redo steps either way (`e.redo = nil` outside the `if`). Size S.

## PROBLEM 4: rebase Abort drops replayed commits and their conflict resolutions without saying so (S)

Repro: rebase `side` (two commits) onto `main`; both commits conflict. Resolve the first by hand, add, Continue (git opens no editor; the UI runs it). The second conflicts. Resolve it. Git panel, Abort.
Evidence (UI harness, real repo): the question reads "Give up the rebase and go back to the state before it? 1 file with resolved or staged changes will be reset; their copies are kept in the local history." The copy of the second file's resolution is in the local history. The first resolution ("RESOLVED ONE by hand") is gone: after the abort `main.asm` is `side1`, the original commit, and the replayed commit that held the resolution is not in `git log --all`; it lives in the reflog only. Merge and cherry-pick have no such state (a single result).
Impact: hand work done in an earlier step of a long rebase is lost, silently, behind a count that looks complete. Recoverable by an expert from the reflog, not by the user. Less likely than PROBLEM 1 of audit 38 (a rebase of several conflicting commits), but the same class.
Fix: for `rebase`, the question names the replayed commits ("2 commits are already rebased; they will be dropped"), the count read from `.git/rebase-merge/msgnum` and `end` (or `git rev-list --count ORIG_HEAD..HEAD` style), and the abort keeps a copy of the files changed by those commits as the local history kept for the current ones (`git diff --name-only <onto>..HEAD`). Size S for the text, M with the copies. A cheaper form: only the text, with the reflog hint.

## PROPOSAL 1: Undo of an I/O write is not exact (S)

Real x64sc (`BankCPU`, as the panel reads and writes): wrote $33 to $D400, $D404, $D418, $D019, $DC04, $D021: the panel reads $33 back. $D01A reads $F3, $DC0D (CIA interrupt mask) reads $00. The undo step keeps what the panel read, so Undo of a write to $DC0D writes $00, which does not restore the mask; the same for registers with side effects ($D019 acknowledge). Writes in RAM and ROM areas are exact (a write to $E000 patched the ROM, Undo restored the 4 original bytes, the RAM underneath stayed `ffff0000`). Fix: for $D000 to $DFFF, make no step and say "Undo does not cover the I/O area", or ask the machine for the register state it can give. Size S.

## PROPOSAL 2: the memory undo stack survives a Rewind restore (S)

From the code, not probed: `memEdit.undo` is dropped only with the debug dock (a new session makes a new dock; confirmed in `pollDebug`). A Rewind restore or Step Back inside the session moves the machine to another state, and Cmd+Z then writes old bytes of a state that no longer exists. Fix: clear both stacks on a restore (and say so), or on the stop that follows one. Size S.

## PROPOSAL 3: two writes to one address before the panel refreshes (XS)

`memPut` takes the old bytes from the last snapshot. Probe: writes of $AA then $BB to $0810 in a row recorded old bytes $00 and $00; Undo goes from $BB to $00 and skips $AA. Only a fast double write at one address does this; the panel refreshes within a frame or two. Fix: keep the new bytes of the pending step as the old bytes of the next one for the same range. Size XS.

## PROPOSAL 4: the Memory tab edits the CPU view only (XS)

Both the panel and the write use `BankCPU` ("what the CPU sees"). A write to a ROM area ($A000, $E000) patches the ROM in VICE (real x64sc: cpu view `aabbccdd`, RAM `ffff0000` unchanged), so RAM under ROM cannot be poked from the IDE, and the patched ROM stays until reset. The shown value does change, so the user sees what happened, but nothing says "ROM". Drive memory is read only and says why. Fix: a status after a write into $A000 to $BFFF or $E000 to $FFFF ("Patched the ROM; the RAM underneath is not changed"), or a bank choice later. Size XS for the note.

## Fresh sweep, no fault

- Abort with an open editor tab, Continue after resolve, Abort with nothing under way: unchanged since audit 38.
- Stash conflicts with Pop keep the stash (git behaviour) and the note says so.
- Discard and Discard of an untracked file keep a copy (`histKeepFileMode`, text and binary), ask first, Cancel is the default; the 2 MB note is there. Hunk discard keeps a copy too (`gitpanel2.go:392`).
- Status is read with `--untracked-files=all`, so Discard of an untracked row names one file, not a folder.
- Memory write goes to `BankCPU` for the panel, the controller queue and the DAP server alike; the panel and the write agree on which bytes they mean.

## Not checked

Windows and Linux; the bench; GUI pixels; a real VICE Run, Debug, Restart and Stop through the app (only the debugger session was real); the Reload question for an open tab after an Abort or a conflicted stash; pull and push against a real remote; Rewind in other machines (C128, MEGA65, X16); memory writes in the drive CPU view and banks of those machines; the gfx live push (`pushMemory`) against Rewind; save of files in odd modes (read-only, symlinks) since audit 36.
