# Audit 41, area A (files, editing, build/run/debug, git data safety)

Tree: f27-int (branch f57-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/ide/zz_probe41_test.go`, `internal/editor/document/zz_probe41_test.go`, `internal/ui/zz_probe41_test.go`), all deleted afterwards. Headless harness with the fake session; `WriteAtomic` probed on real temporary files. The GUI was not launched; no real VICE was used.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 0, PROPOSAL 4.
- Audit 40 area A re-check: 7 items Fixed, 1 Fixed with a narrow rest (PROPOSAL 1), 1 partly fixed (PROPOSAL 3), 0 Regressed.
- No data-loss path found in save, build, run, debug or git flows.
- The renamed commands "Continue/Abort Merge, Rebase, Pick or Revert" are still found by the old words "merge", "rebase", "abort", "continue", "pick", "revert" (English locale, probed).
- PROPOSAL 1 (XS): Undo pressed while a write waits for its background read undoes the older step, not the pending write.
- PROPOSAL 2 (XS): a crash in the middle of an in-place save leaves a hidden backup that nobody names (the failure case without a crash is handled).
- PROPOSAL 3 (XS): file names over about 230 bytes cannot be saved (temp name too long) and the error blames the folder.
- PROPOSAL 4 (XS): `doOrdered` has no unit test of its own in `internal/ide`; the probe below passed, so only a regression guard is missing.

## Re-check of audit 40 area A

- Memory writes in order behind a pending read: Fixed. `TestMemWritesWaitBehindAPendingRead` passes. A write out of view sets `e.reading`; later writes queue in `e.queue` and run in order after the read lands. Redo is cleared at write time for a write of up to 4096 bytes.
- `Debug.doOrdered` (`internal/ide/debug.go`): Fixed, no fault found. Probe with `-race`: 300 `WriteMemory` calls from one goroutine reached the fake session in call order (address ascending); the goroutine count went back to the base value (4 before, 4 after), so the worker ends when the queue is empty (`wactive` is reset under `wmu` in the same critical section that sees the empty queue, so no write can be stranded). A failing session gives the status error "write $2001: boom" and the next write still goes out. A panic in a queued call is recovered per call. Each call has its own `callTimeout` (15 s) context. `go test ./internal/ide -race -run TestZZProbe41` passed. Remark: a hung session makes the queue drain at 15 s per call; the writes are still in order, and the panels re-read after each (`gen++`). Not worth a change.
- Redo cleared at write time, Cancel of a large write keeps Redo: Fixed. `memCommit` clears Redo only when `len(data) <= memStepMax`; for a larger write `memSend` clears it after the user confirms. Cancel at the Rewind question or at the "cannot be undone" question returns before any clear. One tiny edge: a small queued write dropped by `memEditBlock` (the machine ran meanwhile) has already cleared Redo; the same block disables Redo anyway, so nothing is lost.
- Manual sentence on the newest-point replace: Fixed. `docs/manual.md` line 5265 says a memory edit at the newest Rewind point replaces that point.
- `WriteAtomic` in-place path for hard links and owner: Fixed (probe on real files). A file with a second hard link: save keeps the inode, the other name shows the new text. A failing `fill` leaves the old text on the file. A read-only hard-linked file stays 0444 and the other link gets the new text. A symlink to a read-only file stays a symlink and the target is written. The existing tests (`TestWriteAtomicKeepsHardLink`, `...HardLinkKeepsOldTextWhenFillFails`, `TestRewriteInPlaceRestoresOnFailure`) cover the same.
- Backup name: Fixed. `os.CreateTemp` with the pattern `.<base>.pagezero-bak-*` creates the file with O_EXCL in the target's own folder (random suffix, retried on collision), and the base name has no separator, so it cannot collide with an existing file or leave the folder. The backup is removed on success and on a restored failure. When even the restore fails, the error names the file ("the old text is kept in ...").
- Windows (by reading): `fileLinks` uses `GetFileInformationByHandle` with access 0 and full sharing, so a file open elsewhere is still counted; `keepOwner` does nothing (no chown on Windows) so only hard links trigger the in-place path. A read-only target is made writable for the rename or write and the attribute is put back by `defer`. Not run.
- Remaining from audit 40 PROPOSAL 3: extended attributes (Finder tags, quarantine flag) are still dropped on the plain rename path of a single-link file; the doc comment says so. Judged acceptable, no new item.

## PROPOSAL 1: Undo while a write waits for its read undoes the older step (XS)

Repro (harness, fake session): one write in view (step A), then `ReadGate` held, `memPut` of an out-of-view range (pending write B), then `memUndo(false)`, then release the gate.
Evidence: `memCanStep(false)` is true while B waits; the calls are `WriteMemory 0800 11` (A), `WriteMemory 0800 00` (undo of A), `WriteMemory 089e 91 92 93 94` (B). The user pressed Undo after typing B and got A undone; B lands afterwards and clears Redo (so Redo of A is gone). State stays consistent (B is undoable, A's old byte is back) and the window is one read (milliseconds). No data loss.
Fix: `memCanStep` false while `e.reading` (the audit 40 suggestion, only half applied). Size XS.

## PROPOSAL 2: a crash during an in-place save leaves an unnamed hidden backup (XS)

`rewriteInPlace` (only for hard-linked or foreign-owner files) truncates the target and writes it; if the process dies in between, the target is truncated or partial and `.<name>.pagezero-bak-XXXX` holds the old bytes. The rename path leaves `.<name>.pagezero-XXXX` instead (target intact). Nothing sweeps these files and no start-up note names them (`grep` finds no cleanup). The editor's local history keeps copies, which limits the harm; the rare path (hard links) and a crash inside a few milliseconds make this small.
Fix, if wanted: on opening a folder, offer to restore or delete files that match `.*.pagezero-bak-*`. Size S (XS if only documented in the manual).

## PROPOSAL 3: a file name over about 230 bytes cannot be saved (XS)

Repro: `WriteAtomic` of an existing file with a 250-character name: "open .../.aaaa....asm.pagezero-2091909069: file name too long". The temp name adds a dot and 17+ characters, so names above 255 minus that overflow. The error is a `TempError`, which the UI reports as a folder problem (`error_save_folder`), not a file name problem. The user can still Save As with a shorter name. Rare. Fix: cut the base inside the temp pattern to about 100 bytes. Size XS.

## PROPOSAL 4: no unit test for `doOrdered` in `internal/ide` (XS)

The ordering is tested only through the UI test `TestMemWritesWaitBehindAPendingRead`. A small test (300 writes in order, error surfaces, goroutine ends) is the same as my probe. Size XS.

## Fresh sweep, no fault

- Palette words: with `>` and the English locale, "merge" finds Merge Branch, the two conflict commands, Abort and Continue; "rebase" finds Rebase Current and both; "abort" finds Abort; "continue" finds Continue, Continue Merge..., Start Debugging / Continue; "pick" and "revert" find both new commands; "git abort" and "abort rebase" work. "cherry" and "cherry-pick" find nothing (there is no palette command for cherry-pick, it is a History button only; not a regression). Not checked: the Polish locale (the label is Polish, so the English old words "merge" and "abort" do not match there; "scal" and "przerwij" were not run in Polish).
- Abort (merge, rebase, pick, revert): the question lists files, local-history copies and replayed commits (rebase only). Pick and revert take one commit (`CherryPick`, `Revert` of `internal/gitrepo/pick.go`), so there are no earlier replayed commits to drop. Continue refuses while conflicts remain (`git_continue_conflicts`).
- Commit with unsaved files: asks first (Save and commit, Commit unsaved, Cancel); the default is Save.
- Save, Save As, save of read-only and symlinked files: unchanged from audit 40, no new write path.

## Not checked

Windows and Linux (Windows `WriteAtomic` is from reading only); a real VICE Run, Debug and Restart through the app; a real Rewind with writes; Polish palette search; pull and push against a real remote; a crash (kill -9) during an in-place save (PROPOSAL 2 is from code); the bench; GUI pixels.
