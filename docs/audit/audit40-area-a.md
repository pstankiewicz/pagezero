# Audit 40, area A (files, editing, build/run/debug, git data safety)

Tree: f27-int (branch f56-audit-a), read-only. Paths repo-relative. macOS only, git 2.55. Probes were temporary tests (`internal/ui/zz_probe40_test.go`, `internal/debugger/zz_probe40_test.go`), all deleted afterwards. The memory editor ran in the headless harness with the fake session (`ReadGate` to hold a read). The Rewind timeline was probed against a real x64sc (`PAGEZERO_VICE_TESTS=1`, `-sounddev dummy`, foreground, the test's own cleanup stopped VICE; `pgrep x64sc` showed nothing left). Git probes used real temporary repositories with an isolated git config. The GUI was not launched. The existing tests for the audit 39 fixes pass (`TestMem*`, `TestGitAbort*`, `TestStash*`, `TestEditUndo*`; `go test ./internal/ui -run ...`).

## Key findings (read first)

- Totals: BUG 0, PROBLEM 0, PROPOSAL 3.
- Audit 39 area A re-check: all 12 items Fixed, 0 Not fixed, 0 Regressed (details below).
- Residual 1 (out-of-order old byte window): real but narrow. Judged PROPOSAL 1 (S): the write that needs a background read is sent after a later in-view write, so the final bytes can be the older write. Confirmed with a held read. Not a data-loss path (Undo stays consistent).
- Residual 2 (a failed Rewind keeps the memory steps): not a defect. The steps stay valid because a failed Rewind puts the machine back exactly (code comment in `rewindOp`), and the Running transition drops them anyway in the normal case. No change wanted.
- Save, build, run, debug and git flows: no data-loss path found. Save of read-only and symlinked files, Reload after Abort: all safe (below). Two small observations are PROPOSAL 2 and 3.

## Re-check of audit 39 area A

- Write at an older Rewind point asks: Fixed. The question names the count ("This write discards the 2 later Rewind points. Writing the past drops the future, like running does."), buttons Write / Cancel, Cancel is the default and writes nothing (`TestMemWriteAtOlderRewindPointAsks`). Real x64sc check: 8 steps gave 35 points, Rewind to point 3 left 32 later points, one `WriteMemory` left 3 points. The count in the question (K greater than the current K) equals the points that go (32), plus the current point, which is replaced by the post-edit state.
- No question without later points: Fixed (`TestMemWriteAtNewestRewindPointDoesNotAsk`; real x64sc: write at the newest point, no later points, list length unchanged). Also no question when `RewindInfo` has no current point (`rewindLater` returns 0).
- Write of up to 4096 bytes is undoable, also outside the shown bytes (background `ReadMemory` for the old bytes): Fixed (`TestMemWriteOutsideShownBytesIsUndoable`; `memStepMax = ide.MaxReadMemory = 4096`). Above 4096 it asks, Cancel default, Write sends it and makes no step (`TestMemWriteTooLargeToUndoAsks`).
- A new write clears Redo: Fixed in `memSend` for the direct, the background and the over-limit path (the last one via `e.redo = nil` before the `if`). One small gap inside the read window is part of PROPOSAL 1.
- Two quick writes to one address: Fixed. Probe and `TestMemTwoQuickWritesKeepBothSteps`: old bytes are `00` then `AA`, Undo goes through both (`e.pend` is laid over the snapshot; it is cleared when a snapshot of the current generation arrives, and a stale snapshot is refused by the `Gen` check).
- Undo dropped on Rewind restore, new stop, resume: Fixed. `stale()` runs on a new stop (new `Seq`) and on every transition out of Stopped, which a Rewind restore goes through (`TestMemUndoDroppedOnRewindRestore`).
- I/O note: Fixed (`TestMemUndoIONoteForRegisters`). The note is added for any step touching $D000 to $DFFF, not for RAM.
- CPU view hint: Fixed (`dbg_mem_hint`, localised, `TestMemHeaderHintIsLocalised`).
- Message expiry wakes without input: Fixed (`TestMemMessageWakesWindowAtExpiry`; one `time.AfterFunc`, replaced on each message, stopped in `stale()`).
- Rebase Abort names the replayed commits: Fixed. Real repository, two conflicting commits, resolved by hand in both: the question at the second stop reads "The 1 already replayed commit will be dropped; conflict resolutions made in them stay only in the reflog." (`TestGitAbortRebaseNamesReplayedCommits`). The first stop has no such sentence. I ran the same scenario with `git rebase --apply` (the `rebase-apply` state, `next` file): the count is 1 as well. The count reads `msgnum` or `next` minus one, bounded to 1<<20.
- Abort copies wording with history off or a file over 2 MB: Fixed (`TestGitAbortQuestionHistoryOffPromisesNoCopies`; passes).

## Residuals, judged

### Out-of-order old byte window (PROPOSAL 1, S)

Repro (headless harness, fake session, `ReadGate` held): memory shows N bytes. `memPut(end, {91,92,93,94})` starts at the last shown byte and runs out of view, so it waits for a background read. Before the read returns, `memPut(end, {A1,A2})` (in view) is sent at once.
Evidence: the call log is `WriteMemory 089e a1 a2` then `WriteMemory 089e 91 92 93 94`. The user typed A1 A2 last, the machine ends with 91 92. The undo steps are `[old 00 00 new a1 a2]`, `[old a1 a2 00 00 new 91..94]`, which restore the original state in two Undos, so no byte is lost. While the read is pending, `e.redo` is not yet cleared, so a Redo in that window writes a stale step; `memSend` clears it afterwards.
Judgement: needs a Type bytes write out of view plus an overlapping write within the latency of one read (milliseconds; 4096 bytes at most). The panel shows the real byte afterwards, so the user can see it. Not a BUG or PROBLEM. Fix if wanted: keep one in-flight flag; a write that arrives while a background read is pending queues behind it (or takes the pending write's bytes as its old bytes), and Redo/Undo are off until it lands (`memCanStep`). Size S.

### A failed Rewind keeps the memory steps (no finding)

`rewindOp` puts the machine back exactly on failure and keeps the old stop, so the memory steps describe the state the machine is in. The Rewind call also moves the session through Running, and the poll drops the steps on that transition (`stale()` in the not-stopped branch) unless the poll misses the short Running phase; then the steps stay, and they are valid. A failed real Rewind was not forced (no cheap way to make one fail); judged from the code.

## PROPOSAL 2: a write at the newest Rewind point replaces the pre-edit point silently (XS)

Real x64sc: after a Rewind to the newest point, one write kept the list at 3 points but changed the current id (36 to 37, same K): the pre-edit point is replaced by the post-edit one, with no question because nothing later is lost. Memory Undo writes the byte back, so the state is recoverable, but "Rewind to exactly here" now means "here, after the edit". Fix, if wanted: one sentence in the manual or the Rewind tab hint. Size XS. (Known since audit 39 PROBLEM 2; the ask fixed the data loss, this is what is left.)

## PROPOSAL 3: Save by rename breaks hard links and drops owner and extended attributes (XS, from code)

`document.WriteAtomic` writes a temporary file and renames it over the target, after resolving a symlink. Permissions are kept; a second hard link to the file keeps the old text, and owner, group and extended attributes of the original are not copied. Not probed on disk (the code is explicit). Symlinks are kept and their target written (checked by `saveAsks` and `ResolveLink`; a broken link is refused with "save_broken_link"); a read-only file or a link leaving the project asks first. Fix, if wanted: when `st.Nlink > 1` write in place or say so in the question. Size XS to S. Rare in a C64 project; mentioned because the audit asked for odd file modes.

## Fresh sweep, no fault

- Save of read-only files: `ReadOnlyFile` plus `saveAsks` ask first (one combined question with the link and undo reasons); read-only folder gives `error_save_folder` with a Save As toast (`saveFailed`). The temporary file is removed on every failure path (`defer` in `WriteAtomic`).
- Save of symlinked files: the link stays, the target is written; a link leaving the project asks; a broken link is refused with the link target named.
- Reload after Abort (real merge conflict, `main.asm` open in a tab): a clean tab reloads on its own ("main.asm changed outside the editor and was reloaded.", buffer is the HEAD text, not modified); the disk change is kept in local history as an outside change. A tab with an unsaved edit keeps its text, stays modified and gets the sticky "changed outside" toast (Reload as the danger action, Keep mine as the primary one). Nothing is overwritten without a question.
- Conflicted stash: the same disk-change path applies (no git-specific code), and the stash note from audit 38 is unchanged.
- Rebase Abort when the replayed commits had no conflict: the question still warns about "conflict resolutions" in them. Harmless over-warning; the originals stay on the original branch. Not counted.
- Build, run and debug flows: unchanged since audit 39 apart from the memory editor files listed above; no new path writes user files.

## Not checked

Windows and Linux; the bench; GUI pixels; a real VICE Run, Debug, Restart and Stop through the app (only the debugger session was real); a forced failure of a real Rewind; pull and push against a real remote; hard link and ownership behaviour on disk (PROPOSAL 3 is from code); Rewind and memory writes on other machines (C128, MEGA65, X16); the gfx live push against Rewind; a Reload question after a conflicted stash pop with an open tab (same code path as the Abort probe, not run separately).
