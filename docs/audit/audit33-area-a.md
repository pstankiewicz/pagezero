# Audit 33, area A (files, editing, build/run/debug; focus: SYS start and emulator reuse with watch Release)

Tree: f27-int (HEAD d029a53b, branch f49-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/ide/zz_probe33{a,b,c}_test.go`), all deleted afterwards. Real VICE x64sc (Homebrew, `-sounddev dummy`, `PAGEZERO_VICE_TESTS=1`) ran in the foreground; `ps` shows no x64sc left. Probe projects had several targets (BASIC, ACME stub program, zpasm `*=$c000`, zpasm `*=$a000`) in one project, because the emulator is reused only within one project.

## Key findings (read first)

- Totals: BUG 2, PROBLEM 1, PROPOSAL 2. No data loss found. Re-check of audit 32 area A: 5 of 5 Fixed, 0 Not fixed, 0 Regressed.
- BUG 1 (S): after a debug session, the next plain Run keeps `Status.Debug.Active = true`. The status line then shows the debug text for a program that is not under the debugger, until the user presses Stop.
- BUG 2 (S): Restart Program in a debug session whose program is started by SYS ignores Stop. The job stays busy for about 9 s (Run, Build and Restart answer "A build is already running."), and when it ends the status flips from "Stopped" to Running with no emulator.
- PROBLEM 1 (XS): during that restart wait the status line says "Building <name>..." and never the new "Waiting for the program to load into VICE...".
- Emulator reuse with the watch Release works in real VICE: BASIC after BASIC, BASIC after a BASIC run time error (error reported again), machine after machine, machine after a machine fault (fresh emulator, old one gone, one VICE process at every step), Stop at 0 to 1.5 s into any reused run (no orphan, next Run works).
- A fresh launch never leaves two VICE windows: the faulted emulator is stopped first (`endSession`), the PID list showed one process after each step.

## Re-check of audit 32 area A

- PROBLEM 1 (load address under ROM or in I/O never started, wrong message): Fixed. `sysTargetOf` refuses `$0000-$0333`, `$A000-$BFFF`, `$D000-$FFFF` (`sysUnsafe`, whole 8-byte head checked). Real VICE, `*=$a000` plain Run: after 1.3 s `SysStarted=false NoStart=true SysUnder=true`, no 15 s wait, no sentinel write. Text `status_sys_under` names the address and suggests $C000. Debug the same way: fine.
- PROBLEM 2 (debug start with an unseen program ended in a raw "context deadline exceeded"): Fixed. The first debug start polls with the job context, no 15 s cap; the refused address no longer waits at all. `restartDebug` uses its own budget. (But see BUG 2 for what that changed in Restart.)
- PROPOSAL 1 (say what the wait is): Fixed in part. `SysWaiting` and `status_sys_waiting` exist and show in the plain run and in the first debug start. In Restart Program of a debug session the text is not shown (PROBLEM 1). The poll no longer holds `c.mon` (`lockedSysIO`).
- PROPOSAL 2 (binary copy larger than the whole limit dropped): Fixed. `TestAddSafeCopyLargerThanWholeLimitSurvives` (MaxMB 1, 1.5 MB copy). The newest binary copy of each file is protected in both prune loops; the days limit still ages them out, so the soft limit is bounded in time.
- PROPOSAL 3 (tests for I/O sentinel): Fixed. `TestSysTargetOf` has a000, d000, e000, a head crossing $A000, $0001, $0300, $0334, $9FF0, $CFFC.
- Local tests green: `go test ./internal/localhist ./internal/debugger`, `go test ./internal/ide -run 'SysTarget|SysStart|Sys|Release|Fault|Reuse'`.

## BUG 1: the debug status stays on after a debug session is replaced by a plain run (S)

Repro: Run (any program), Debug (F6), then Run (F5) again.
Evidence (real VICE, one controller): after "Debug" the status has `Debug.Active=true`. The next Run launches a fresh emulator (a debug emulator is never reused: `reusable()` returns nil when `l.dbg != nil`), `endSession` closes the debug session without publishing, and the new run's publish only sets `Debug` when `l.dbg != nil` (`internal/ide/controller.go:1284-1291`). Probe log: "run after debug ... debug=true", and `debug=true` stays through every later plain run (sys c000, BASIC, sys c000 again) until Stop (`controller.go:662` clears it) or exit.
What the user sees: `describe` (`internal/ui/commands.go:455`) takes the debug branch for `KindRunning` + `Debug.Active`: the status line shows the debug description (and for a SYS program the `status_debug_started_sys` text) for a plain run. `statusbar.go:326` and `debug.go:232` also read it. The real debug session is nil (`ctl.Debug()` is fine), so the debug panels and the status disagree. Not data loss.
Not new in f48 (the path is old), but the reuse work makes Debug then Run a normal flow.
Fix: in the `KindRunning` publish set `st.Debug = DebugStatus{}` when `l.dbg == nil` (and in the `KindLaunching` publish at `controller.go:991`). Test: fake debug session, Debug then Run, expect `!Status().Debug.Active`. Size XS.

## BUG 2: Stop does not cancel Restart Program of a debug session that waits for a SYS start (S)

Repro: Debug a program with no BASIC SYS line (`*=$c000`, the INC example), wait for "Started at $C000". Restart Program (Run > Restart), and press Stop about 1.5 s later.
Evidence (real VICE): at +1.5 s `kind=Building busy=true SysWaiting=true`; after Stop `kind=Stopped busy=true running=false` for 8 s more (every second polled); at +9 s `kind=Running busy=false running=false SysStarted=false NoStart=true` and it stays. The emulator process is gone from the first second (`ps` empty).
Cause: `rebuildDebug` gets a cancellable `ctx` from `Restart`, but `restartDebug` (`internal/ide/vicecomfort.go:239-254`) creates its own `callTimeout` context for the autostart and passes `context.Background()` to `sysStart`. Stop cancels the job context only, so the poll runs its whole `sysLoadWait` (10 s) against a dead session (read errors are ignored), then the job publishes `KindRunning` although the session is gone (`rebuildDebug` ends with `st.Kind = KindRunning`; the `gone` check comes before the restart).
What the user sees: Stop answered "Stopped", then 9 s of "A build is already running." for Run, Debug and Restart, then a status "Running in VICE, but ..." for an emulator that is not there. A dead end for 9 s plus a wrong message.
Fix: pass the job `ctx` into `restartDebug` (derive the autostart's `callTimeout` from it; give `sysStart` the job context), and after `restartDebug` check `c.sess != l` or `ctx.Err() != nil` and return `KindCancelled` instead of `KindRunning`. Test: fake debug session whose reads block, Restart, Stop, expect not busy within 1 s and no `KindRunning`. Size S.

## PROBLEM 1: no "waiting" text during Restart Program in a debug session (XS)

Evidence: during the restart wait the status is `Kind=Building`, `SysWaiting=true` (probe log, "restart in progress"). `describe` shows `status_sys_waiting` only for `KindLaunching` and for `KindRunning` with an active debug session, so the user reads "Building main..." for up to 10 s while the program loads.
Fix: in `restartDebug`'s wait callback (or `sysWaiting`) also switch the kind to `KindRunning`, or let `describe` prefer `SysWaiting` for `KindBuilding`. Size XS, one test in `internal/ui/sysstart_status_test.go`.

## PROPOSAL 1: a fault flag that outlives the faulted emulator keeps forcing fresh launches (XS)

`lastRunFaulted` is `faultGen != 0 && faultGen == runGen`. `runGen` grows only when a watch is installed (`startMachineWatch`, BASIC watch). After a machine fault, a run that is not watched (a `.d64`/`.crt` target, a loader, a MEGA65/X16 run) starts a fresh emulator that cannot be faulted, but `runGen` does not move, so the flag stays true and the next run of such a target is again "not reusable" until a watched run happens. Result: a new VICE window for every run of a disk target after one fault (slower, the window can jump). Code reading only, not run in VICE. Fix: clear `faultGen` when a run launches a fresh emulator (or when `endSession` runs). Size XS.

## PROPOSAL 2: the Release fallback is silent (XS)

When `releaseWatch` times out (15 s `callTimeout`), the run falls back to a fresh emulator. Meanwhile the status is "Starting VICE..." for up to 15 s and the old window disappears afterwards. It is correct, only slow, and I could not make a healthy VICE fail to release (`TestRunLaunchesWhenTheOldWatchCannotBeReleased` covers the fallback with a fake). A short "Restarting VICE: the old one did not let go" in the status would explain the wait. Low value; only if the owner sees it in practice.

## Checked, no fault

Emulator reuse (real VICE, one controller, one project with BASIC, ACME and zpasm targets):
- BASIC, BASIC again: reused (no launch), 1.1 s.
- BASIC run time error (`10 next`): reported (`Runtime` len 1), also on a second run in the reused emulator; a good BASIC run after it clears the list and reuses.
- Machine run, machine fault (jam): reused for the first run, error reported (len 1); the next run launched a fresh emulator (new PID, old PID gone) in 2.2 s; same after a BASIC run in between (fresh by design).
- BASIC to machine and machine to BASIC always start a fresh emulator: the launch signature differs (`InjectPRG`, `JamMonitor`). The Release path is therefore used only for BASIC to BASIC and machine to machine. By design, not a fault, but "machine run after a BASIC error" never reuses.
- Debug after Run, Run after Debug: always fresh (debug emulators are not reusable, plain ones are not reused for Debug). One VICE process throughout. See BUG 1 for the status leftover.
- SYS program (`*=$c000`): plain Run 4.7 to 6 s from a fresh launch (including SYS), reused with `SysStarted=true`; BASIC run after it, SYS run again, Debug of it: all `SysStarted=true`. Load under ROM: `NoStart+SysUnder`, plain and debug, no wait.
- Stop at 0, 30, 150, 400, 900 and 1500 ms into a reused BASIC or machine run, 12 times: always `Stopped` (or `Cancelled` when still building, 30 ms), idle within 1.6 s, no x64sc left, the next Run starts. Stop after the debug session: process gone in 1 s.
- Kill: every x64sc was started by the probes through the controller; `ps` was empty after each test.

Files and editing: the diff since audit 32 touches `internal/localhist` (kept newest binary copy, reviewed above), the run/debug code (above) and UI status/palette/git panel code. Nothing in the editor save paths, outside-change handling, quit/close prompts, Build/Run saving, undo save points or vim write/quit changed.

## Not checked
Windows and Linux; the bench; Restart Program when the debug SYS program really never loads (needs a fake that blocks reads); Release timeout against real VICE; editor save paths, outside changes, quit/close with unsaved work, Build/Run saving, undo save points and vim write/quit (unchanged since audit 32, nothing re-run in this pass).
