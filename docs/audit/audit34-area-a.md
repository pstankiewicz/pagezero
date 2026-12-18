# Audit 34, area A (files, editing, build/run/debug)

Tree: f27-int (branch f50-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/ide/zz_probe34{a,b,c,d}_test.go`), deleted afterwards. Real VICE x64sc (Homebrew, `-sounddev dummy`, `PAGEZERO_VICE_TESTS=1`) ran in the foreground, every PID was recorded and checked with `ps` at the end (all gone).

## Key findings (read first)

- Totals: BUG 0, PROBLEM 2, PROPOSAL 0 (work in progress, see the end of the file for what was not checked). No data loss found.
- Re-check of audit 33 area A: 5 of 5 Fixed, 0 Not fixed, 0 Regressed.
- PROBLEM 1 (XS): when VICE exits or crashes on its own while Restart Program of a debug session waits for the SYS load, the final status is "Cancelled" and the crash text is lost. The fix of audit 33 BUG 2 made `rebuildDebug` return `KindCancelled` whenever the session is gone, also when nobody pressed Stop.
- PROBLEM 2 (XS): `Controller.Stop` publishes `KindStopped` and clears `Status.Debug` from a goroutine after the old emulator has ended, without checking that the controller has moved on. Stop followed at once by Run/Debug, with a slow old VICE (stop timeout up to 10 s), ends with a "Stopped" status and no debug status while the new emulator runs. With a healthy VICE the stale publish lands in "Starting VICE" within 60 ms and is overwritten, so it is invisible.

## Re-check of audit 33 area A (real VICE, one project with BASIC, `*=$c000`, JAM at `$c000`, `*=$a000` targets)

- BUG 1 (debug status stays after a plain run): Fixed. Debug of BASIC, then Run: `debugActive=false`, new PID. `st.Debug` is reset in the Launching publish and in the Running publish. Test `TestRunAfterDebugClearsTheDebugStatus`.
- BUG 2 (Stop during Restart SYS wait): Fixed. Debug `*=$c000`, Restart, Stop at +1.5 s: idle after 20 ms (was about 9 s), Run is accepted at once, no `KindRunning` afterwards, the process is gone. The job ctx now reaches `sysStart`.
- PROBLEM 1 (waiting text on Restart): Fixed. During the restart wait the status is `Kind=Running`, `SysWaiting=true`, `Busy=true`; `describe` shows `status_sys_waiting` (EN and PL strings present).
- PROPOSAL 1 (fault flag outlives the emulator): Fixed. `takeFault` clears the flag in every run. Real VICE: JAM at `$c000` (run time error shown, `Runtime=1`), the same again (fresh PID, error again), the INC program after it (fresh PID, runs, `SysStarted=true`), BASIC after that (fresh PID by design), `*=$a000` (`NoStart+SysUnder`, no wait).
- PROPOSAL 2 (release fallback is silent): Fixed in code (`ReleaseFailed`, `status_release_failed` EN and PL, `TestReleaseFallbackIsSaidInTheStatus`). Not reproducible with a healthy real VICE, only with the fake.

## PROBLEM 1: a crash or exit during Restart Program of a debug session is reported as "Cancelled" (XS)

Repro (fake session, test `TestRestartDebugSysWaitShowsAndStopCancels` rig with `lazyLoad`): debug a `*=$c000` program, press Restart Program, and let the emulator end by itself while the wait runs (the user closes the VICE window, or VICE crashes).
Evidence: after the session ended the status was `Kind=Cancelled`, `Debug.Active=false`, `Err="boom"`. The exit watcher had published the exit or crash, and the job's own end publish (`internal/ide/vicecomfort.go`, `rebuildDebug`: `if ctx.Err() != nil || gone { st.Kind = KindCancelled }`) overwrote it.
What the user sees: "Cancelled" for something they did not cancel, and VICE's own output (the reason of a crash) is not shown.
Fix: separate the two cases. `ctx.Err() != nil` gives `KindCancelled`; `gone` with a live ctx returns `func(*Status){}` and leaves what the exit watcher published. Test: the same rig, assert the kind is not `KindCancelled`. Size XS.

## PROBLEM 2: a late "Stopped" overwrites the status of the next run (XS)

Repro (fake, `TestZZ34StopThenRun`, deleted): first emulator whose `Stop` takes 500 ms. Run, wait for Running, Stop, Run at once, wait for Running, wait 900 ms. The status is `KindStopped` while the second emulator runs.
Cause: `internal/ide/controller.go` `Stop()`, the goroutine `c.publish(func(st *Status) { st.Kind = KindStopped; st.Debug = DebugStatus{} }, false)` runs after `l.sess.Stop()` returns, whatever the controller does meanwhile. For a debug run it also clears `Debug` of the new session.
Real VICE: Stop to Stopped takes 30 to 80 ms, and a new launch needs at least 1.1 s, so the stale publish only flashes "Stopped" during "Starting VICE" (seen in the timelines of all four flows). It becomes visible only when the old VICE needs seconds to quit (the stop timeout is 10 s).
Fix: publish `KindStopped` only if `c.sess == nil && !c.busy` still holds and no newer run was started (a run generation counter, or compare `c.st.Seq`); otherwise skip it. Test: the fake above. Size XS.
