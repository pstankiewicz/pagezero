# Audit 34, area A (files, editing, build/run/debug)

Tree: f27-int (branch f50-audit-a), read-only. Paths repo-relative. macOS only. Probes were temporary tests (`internal/ide/zz_probe34{a,b,c,d}_test.go`, `internal/ui/zz_probe34{e,f}_test.go`), deleted afterwards. Real VICE x64sc (Homebrew, `-sounddev dummy`, `PAGEZERO_VICE_TESTS=1`) ran in the foreground, every PID was recorded and checked with `ps` at the end (all gone).

## Key findings (read first)

- Totals: BUG 1, PROBLEM 2, PROPOSAL 0. No data loss found.
- BUG 1 (XS): Restart Program (menu, key, debug bar) does not save the open editors. Run, Debug, Apply Changes and Compare Packers all go through `saveAllThen`; `restartProgram` (`internal/ui/vice.go:88`) calls `ctl.Restart()` directly. An unsaved edit is not built, the old program starts again, the tab stays dirty and nothing says so. The manual (Build > Restart Program: "builds your current sources first") promises the edit.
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

## BUG 1: Restart Program ignores unsaved edits (XS)

Repro: Debug a program (headless rig `newDebugRig`, fake debugger), insert a line in the open tab, run `restartProgram`.
Evidence: afterwards `dirty=true`, the file on disk unchanged, status "Debugging: running.", no question, no save. With no session the same command falls back to `startJob(jobRun)`, which does save, so the behaviour differs by state.
Fix: in `restartProgram`, before `ctl.Restart()`, call `s.saveAllThen(s.restartProgram)` and return when it reports false (as `applyChanges` does). Test: the rig above, edit then restart, expect a clean tab and the new text on disk. Size XS.

## Checked, no fault (headless probes)

- Save round trips (BOM, CRLF, no final newline, Latin-1, bare CR, UTF-8, empty file) keep the bytes. Mixed line endings are normalised on save (majority style); the existing mixed-ending notice covers it. A file with a NUL byte opens as not-text (read-only).
- Undo save points: text buffer, hex document and disk model all mark "unreachable" when new edits cut the saved state off the undo list; graphics uses a step id. Code reading only.
- Save As and write paths (text Save As, vim `:w name`, `:saveas`, hex/disk/graphics Save As, history Save As and Restore) go through `guardedWrite` / `guardSaveAsBefore` or `confirmReplace`: dirty target tabs refuse, the replaced file goes to the local history. Code reading, no fault.
- Quit, close window, close tab, Save All, Build/Run saving: one registry (`unsavedItems`: text, graphics, hex, disk, effects) feeds all of them; existing tests cover the flows. Code reading plus existing tests.
- Vim `:w :wq :x :qa! :wall :wqall`: read, no fault. `:qa!` drops dirty hex, graphics and disk tabs with no history copy (only text goes to the history); that is the explicit bang, noted only.
- Real VICE timelines (BASIC and `*=$c000`, run and debug, Stop, Stop then Run at once): no orphan process, no dead end, reuse and fresh launches as designed.

## Not checked

Windows and Linux; the bench; outside-change handling for the effects bank and disk tabs and quit with a running emulator were read, not run; local history Restore/Save As were read, not run (binary Restore needs a store with a binary version); Release timeout against a real VICE; Restart when the program really never loads (real VICE).
