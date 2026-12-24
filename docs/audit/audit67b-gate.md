# Audit 67B: release gate for 1.9.0, debugger and tools half

Regression-only audit on `f28-int` at "Merge f174-musicflake" (3521a495).
Only what changed since v1.8.0 in the debugger and tools half was read:
the built-in emulator debugger, disk-image autostart, the symbolic keyboard
and the C= key, the VICE debugger fixes of 65D and 66A (step out after a
skipped IRQ, step from a breakpoint, drive checkpoint parking, the drive 9
target, Run Back and drive code), memory Undo and Restart, variable cells,
symbols scroll, the picture import scan, the new MCP tools and fix 66B
(READY stop per run, listing with $0D and `stale`, `game_test` limit, the
VIC-20 png refusal, the build prefix check), the `#pack` directive and the
VICE-tool fixes of 65B and 65C (binmon byte cap, TeensyROM names).

The audit was read-only. Probe tests were written in `internal/debugger`,
run against the fake monitor and a real x64sc (VICE 3.10, `-sounddev dummy`,
monitors on 127.0.0.1, every VICE stopped by its test; `pgrep x64sc` was
empty after each run) and deleted again. Only this report is committed.

Classes: B = bug (wrong behaviour, crash, leak, security), P = rule break
that users see (UX principles, i18n), R = robustness, polish or docs.

Totals: 2 B, 0 P, 2 R.

## Method

- `git log --merges v1.8.0..HEAD` and the diffs of the merges in this half:
  f143/f145 (emulator debugger), f146 (disk images, SID model), f147
  (symbolic keys), f150 (NTSC), f151 (Alt is C=), f156 (fix 64A), f160 and
  f162 (fix 65B, 65C), f165 (fix 65D), f166 (MCP tools, `#pack`), f170
  (fix 66A), f171 (fix 66B).
- `go test -race -count=1 -p 1` of `internal/emu`, `internal/debugger` and
  `internal/mcp` (GOMAXPROCS=2): no race. The only failure was the B1 probe.
- Real VICE probes (deleted) for the step-from-a-breakpoint fix and for the
  drive checkpoint parking, the fake monitor for the parking paths.
- Read, no finding: `stepStalled` and `onlyStartHitsLocked` for one-instruction
  steps (opInto, opLine first step, opDrive "z"/"n"); `parkDriveCPs` and
  `unparkDriveCPs` against user deletes and disables while parked; `Rebind`
  clearing `parked`; Run Back excluding drive points (`userCheckpointNums`,
  `scanRanges`) and refusing drive lines (`ErrRewindDriveLine`, translated in
  `dock_rewind.go`); the drive 9 fallback in `setDebugTarget`; step out after
  a skipped interrupt (`outNativeWait`, the temp at the interrupted PC with an
  SP condition; a real VICE step out from a breakpointed RTS returned to the
  caller); the built-in debugger's start-PC skip (`skipPC`/`skipOnce`, so B2
  does not apply there); the KERNAL trap after the exec hook (6 cycles, LOAD
  watchpoint via `stopReq`); `resetMachine` and `onReset`; the symbolic key
  table (all 64 matrix positions checked against the C64 matrix); the tap
  queue (64 chords, reset on machine reset); AltGr suppression only on press
  (releases still reach `emuLetGo`, no stuck C=); `memTouchesIO` and the new
  undo texts (EN and PL present); `Restarts` making the memory undo stale; the
  symbols scroll to the current symbol and `dockCell` tooltips; the picture
  scan's `scanDone`; `wait_for_screen` (polls through `Server.wait`, a ticker,
  no busy loop); `disarmReady`/`armReady` ownership; `listingStale` tokenising
  with the same options as `internal/build/builtin/sbasic.go`;
  `DetokenizeListing` for $0D; `gameTestLimit`; `pngMachineRefusal`;
  `hasBuildPrefix`; `#pack` parsing and its EN/PL message; binmon
  `maxMultiBytes`; TeensyROM `RemotePath` hashing.

## Findings

### R67B-B1: drive breakpoints stay disabled after Reset, Restart Program or Load Snapshot from a drive stop

- Where: `internal/debugger/run.go:399` (`Autostart`), `:451`
  (`startInjected`), `:496` (`Reset`), `:568` (`LoadSnapshot`). Only
  `resumeWith` (`run.go:16-24`) and `releaseFunc` (`session.go:540`) call
  `unparkDriveCPs`; when the session is Stopped, `hold`
  (`session.go:461-465`) returns a no-op release, so these four commands
  resume the machine with the parked checkpoints still disabled in VICE.
- What: stop at a drive breakpoint (the session parks the drive's
  checkpoints with "disable n"), then Restart Program
  (`ide/vicecomfort.go:255` `restartDebug` calls `Autostart`), Build and Run
  into the same VICE (`ide/controller.go:1439-1443`), Reset or Load
  Snapshot. The program runs, but every drive breakpoint is off: the drive
  code passes them silently until some later stop of the computer is resumed
  through `resumeWith`. The manual (`docs/manual.md:5998-5999`, "enables them
  again when the program resumes") and the CHANGELOG line of fix 66A promise
  otherwise.
- Reproduced (fake monitor): drive breakpoint at drive `$0500`, hit, stop;
  `s.Reset(ctx, false)`: state is running, the text monitor got
  `[disable 1]` and never `enable 1`.
- Fix: call `s.unparkDriveCPs(cctx)` in the four commands after `halted`
  succeeded and before the resuming VICE command (or a small helper
  `unparkBeforeResume` they share). Do not put it in `halted` itself: the
  non-resuming users of `halted` (snapshot save, point edits) must keep the
  checkpoints parked while the stop lasts. Regression test: the probe above
  (`AddBreakpoint` on `MemDrive8`, `f.hit`, `Reset`, expect `enable n` in
  `fakeDrive.commands()`), and the same for `Autostart` and `LoadSnapshot`.

### R67B-B2: Continue, Step Over a JSR and Step Out from a breakpoint a step arrived at do not move

- Where: `internal/debugger/stop.go:339-355` (`stepStalled` knows opInto,
  opLine and opDrive only); `run.go:89` (`Continue`, `operation{kind:
  opRun}` without `pc0`), `run.go:212-240` (`StepOver` over a JSR: opOver
  without `pc0`), `run.go:255` (`StepOut`), and the run-to commands
  (`run.go:299`, `:314`).
- What: the fix of R66A-B1 covers one-instruction steps only, but the VICE
  behaviour it works around (an exec checkpoint at the PC a previous step
  arrived at fires again before any instruction runs) hits every resuming
  command. After a step lands on a breakpoint, Continue, Step Over a JSR and
  Step Out stop again at the same PC with reason "breakpoint", nothing runs,
  the hit count goes up, an ignore count is consumed and a logpoint there
  prints twice. The CHANGELOG says "a step from a breakpoint moves on"; a
  user steps onto a breakpointed line and presses Continue (F5), which is the
  most common case.
- Reproduced (real x64sc, `loopPRG` of `real_test.go`, breakpoint at
  `addrCall` $080F): stop there, Step Over to $0812, Step Into to $0815,
  Step Into to $080F (reason step, X=1). Then:
  - Continue: stop at $080F, reason breakpoint, X=1 (no loop ran), hits 2.
  - Step Over (the JSR): stop at $080F, reason breakpoint, X=1, hits 2.
  - With breakpoints at $080F and $081B: stop at $080F, Step Into twice to
    $081B (reason step), Step Out: stop at $081B, reason breakpoint, X=1.
- Fix: record `pc0`/`pcSet` (and `space`) for every operation that resumes
  from a stop (opRun, opOver, opOutNative, opRunTo, the line run phases),
  and extend `stepStalled` to them: a stop at `pc0` whose hits are only user
  exec hits at `pc0` (`onlyStartHitsLocked`) is not counted and the
  operation's own command is sent once more (`Resume`,
  `ExecuteUntilReturn`, the temp checkpoint of Step Over stays). The
  `restepped` flag already bounds it to one re-issue, so a genuine `JMP *`
  loop on a breakpoint costs one extra pass at most. Regression tests: the
  three real probes above (expect X=2 and reason breakpoint at $080F for
  Continue, reason step at $0812 for Step Over, reason step at $0812 for
  Step Out) and fake-monitor twins of `TestStepFromABreakpointMovesOn` for
  Continue and Step Over.

### R67B-R1: TestRealDriveTightLoopBreakpoint is flaky

- Where: `internal/debugger/real_drive_tight_test.go:51-70`.
- What: the test checks `s.State() == Stopped` once, before the wait loop.
  The `RegistersSet` on the drive halts the computer; when that stop
  ("other" at $EA0A) is published after the check, the loop's
  `WaitStopped` returns the same computer stop twenty times without ever
  continuing, and the test fails with `stop &{Seq:1 Reason:other PC:59914
  ...}`. 1 of 4 runs failed (`-count=4`), and 2 of 3 runs of a copy.
- Fix: inside the loop, when the stop has no drive, call `s.Continue(ctx)`
  before waiting again (and wait for a new `Seq`).

### R67B-R2: a panicking picture scan leaves the import dialog "looking" forever

- Where: `internal/ui/gfx_import.go:217-224`.
- What: the scan goroutine has `defer func() { _ = recover() }()`, and since
  fix 65D only `scanDone` ends the scanning state. A panic in
  `scanPictures` now leaves "Looking for pictures in the project…" up for the life of the
  dialog (before 65D the next poll ended it, wrongly, at once). Found by
  reading; `scanPictures` has no known panic, so this is robustness only.
- Fix: set `d.scanDone = true` in the deferred function (under `d.mu`) so a
  failed walk ends as an empty result, then `s.wake()`.
