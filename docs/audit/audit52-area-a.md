# Audit 52, area A: emulator sessions (1.5.0)

Branch f87-audit-a from f28-int (ef101cbf). Read-only audit; product code unchanged. Probes were temporary tests (zz_probe52a_*_test.go in internal/vice and internal/ide), deleted before this commit. Model: docs/audit/audit51-area-a.md. The GUI was not started. Fakes: the test binary acting as VICE (internal/vice/fake_test.go) and the controller rig of internal/ide. Real VICE (x64sc from Homebrew, `-sounddev dummy`, PAGEZERO_VICE_TESTS=1) was used for three probes. The run is partial (see "Not checked").

Method: read internal/vice (session, config, reap, tail, proc_*), internal/vice/binmon/client.go and protocol.go (ReadMessage), internal/xmega65 (xmega65, transport, session start/loop/Close, proc_*), internal/x16emu (process wrapper), internal/cart (Read), internal/opencbm (Write, cancel), and the controller paths of internal/ide (Start, Stop, Shutdown, run launch loop, watch, endSession, mega65run, snapshot temp files). Probes: Shutdown while a Launch is in flight (fake VICE, and controller rig); text of every start-up error (fake VICE modes silent, die, nobind); slot busy while a VICE ignores quit; real VICE killed from outside, its monitor connection dropped with VICE alive, and VICE stopped with SIGSTOP. `go test -race` on internal/vice/..., xmega65, machine, cart, opencbm and the whole of internal/ide passes.

## Totals

BUG 0, PROBLEM 4, PROPOSAL 1.

## Findings

### A52-P1 PROBLEM (S) Quitting the IDE while VICE is still starting leaves the emulator running (macOS)
internal/vice/session.go:127 (`Shutdown`) looks only at the stored slot (`Active`); a session being launched is `reserved` but not in the slot until `Launch` returns (session.go:87-110, up to StartTimeout, 30 s by default). internal/ide/controller.go:689-712 (`Controller.Shutdown`) cancels the job and returns at once; it does not wait for the launch goroutine, which kills the half-started VICE only after its Dial notices the cancel. main.go:131 runs `vice.Shutdown` (first) and `ctl.Shutdown` (second, ui.go:557) and then the process ends.
Probe 1 (vice, fake VICE mode silent): `Launch` in a goroutine; once the process exists `Shutdown()` returns `nil` after 458 ns with `Active() == nil`, and `ps` still shows the VICE (`-netplayserver pz-...`) alive. It ends only when the launch context is cancelled. Probe 2 (ide rig): a launch that needs 300 ms to tear down after cancel; `Controller.Shutdown()` returned while it was still running.
Scenario: the user starts a run and quits (or presses Cmd+Q, or a SIGTERM comes) while the emulator window is opening. On macOS and the BSDs nothing ties VICE to the IDE, so it stays as a window with the monitor port open. The next PageZero start reaps it (`ReapOrphans`), so the damage is a stray emulator until then.
Fix: keep the process of a launch in a registry from `cmd.Start` on, and let `vice.Shutdown` kill it (and wait for it); or let `Controller.Shutdown` wait (bounded, say 5 s) for the run goroutine.

### A52-P2 PROBLEM (S) Start-up failures of VICE show raw English technical text, and a timeout is reported as if VICE had crashed
internal/vice/session.go:268-276 (`explain`) and internal/ide/controller.go:1112, 1149 (`c.crashed(err, err.Error())`) feed `err.Error()` to the status line through `status_vice_failed` (`firstLine`, internal/ui/commands.go:512-518, 693). Probe (fake VICE, StartTimeout 1.5 s), the first line the user would see in the Polish UI after "VICE zgłosił błąd:":
- VICE never opens its monitor: `vice: starting the emulator: binmon: connecting to 127.0.0.1:56430: context deadline exceeded (last error: dial tcp4 127.0.0.1:56430: i/o timeout) (emulator exited: signal: killed)`. "emulator exited: signal: killed" is PageZero's own kill after the timeout, but reads as a crash of VICE; no word about the timeout or its cause.
- VICE exits at start (exit 3, prints "cannot open ROM"): first line is `vice: starting the emulator: binmon: connecting to ...: emulator exited (last error: dial tcp4 ... connection refused) (emulator exited: exit status 3)`; the real reason is on the later lines (only in Problems).
- The port taken three times: `vice: the monitor port was taken by another process in each of 3 attempts: ...`.
Also a run started while the old VICE still ends gives `vice: an emulator session is already running` (see A52-P4). None of these strings goes through i18n.
Fix: in the controller map the known cases (`context.DeadlineExceeded` after start, `ErrAlreadyRunning`, port taken, early exit) to translated texts, and put the last line the emulator printed (or its exit code) first, not the dial detail. Keep the raw error in Problems.

### A52-P3 PROBLEM (S) A lost monitor connection with VICE alive leaves the IDE showing "Running", and Stop then waits the whole StopTimeout
internal/vice/session.go (the `Session` has no watch on `Client().Done()`) and internal/ide/controller.go:1606 (`watch` waits only for `Exited`). `binmon.Client` closes its connection on any protocol error or failed write (client.go:62-65, 283-290); VICE itself keeps running when its client leaves.
Probe 3 (real x64sc): `s.Client().Close()`; 500 ms later `Exited()` is still open, `Active()` is the session. `Stop()` returned `vice: emulator did not quit in time and was killed` after 3.04 s (the Quit goes to a closed client, so VICE is never asked). The MEGA65 path already handles the same case (`stopOnLost`, mega65run.go:225); the VICE path has no counterpart.
Scenario: one malformed frame, a firewall resetting the connection, or a bug in the client: the toolbar says the emulator runs, every debugger or monitor action fails with `binmon: connection closed: ...`, and the only way out is Stop, which blocks the session slot for 3 s (the next Run in that time hits A52-P4).
Fix: have the controller select on `Client().Done()` as well as `Exited()`: show a translated "lost the connection to VICE" status and stop the emulator at once (kill, no wait for a Quit that cannot be sent). In `Stop`, skip the wait when `Client().Done()` is closed.

### A52-P4 PROBLEM (S) Run right after Stop of a hung VICE fails with the raw "already running" error
internal/ide/controller.go:1134-1145 retries `Launch` on `ErrAlreadyRunning` 20 times, 50 ms apart (about 1 s). `Stop` of a VICE that does not answer holds the slot for `StopTimeout` (3 s by default, session.go:420-440; plus up to 5 s in `kill`).
Probe 4 (fake VICE mode ignorequit, default StopTimeout, Stop running in the background): a retry loop like the controller's ended after 1.31 s with `vice: an emulator session is already running`; the slot was free after about 3 s. Real VICE stopped with SIGSTOP (probe 5) shows the same 3.06 s Stop and `ErrKilled`.
Scenario: VICE hangs (a program that locks it up, a monitor stuck in a stopped state); the user presses Stop, fixes the code and runs again within three seconds: the run fails with an English internal message. A second run attempt works.
Fix: make the wait for the slot as long as the stop can take (StopTimeout plus the kill wait, say 9 s), or wait on the old session's `Exited()` in the controller instead of polling; and translate the message (A52-P2).

### A52-R1 PROPOSAL (S) xmega65 and x16emu are not tied to the IDE's life on Windows and macOS; on Windows Xemu's monitor port stays open on all interfaces
internal/xmega65/proc_windows.go:7 and internal/x16emu/proc_windows.go:7 (`prepare` does nothing; VICE gets a job object, vice/proc_windows.go) and internal/xmega65/proc_nolinux.go (no parent-death signal on macOS). `ReapOrphans` knows only VICE names (reap.go:29). internal/xmega65/transport.go states that "xmega65 is closed when debugging ends", which holds for a normal exit and the signal handlers, not for a hard kill or crash of the IDE.
Scenario (read, not run: no Windows host, no Xemu installed): the IDE dies during a MEGA65 debug session; Xemu keeps running and keeps its `-uartmon :port` bound on every network interface until the user closes it. This matters because the owner's exception of 2026-12-10 for the all-interface port rests on that the session ends with the IDE.
Fix: put xmega65 and x16emu in the same Windows job object as VICE (kill on close) and extend `ReapOrphans` to their program names with a nonce-like marker, or at least add the case to docs/mega65-debug.md.

## Checked and found sound

- binmon client: reads are length-capped (`MaxBody`, `ReadMessage` grows with the data), the reader never blocks on a slow event consumer (`queueEvent`, `compactEvents`), pending calls end on hang-up (`Call`, `CallMulti`), every call gets a deadline, address is 127.0.0.1 only (`CheckAddr`, tcp4 dial). A killed VICE (probe 6, real VICE): `Exited` closed within the wait, `ExitErr` is `signal: killed`, the slot was free, `Stop` returned in 4 microseconds and a new `Launch` worked.
- Launch: the monitor identity check (nonce read back before anything is changed), retry on a taken port, cancel during start-up (kills and waits, up to 5 s), bind failure detection, one session at a time (`reserve`), `Stop` is once-only and safe from several goroutines. No leaked goroutine in the vice leak-checked tests; `-race` clean.
- ROM handling: VICE gets no ROM path from PageZero (`vicerom` reads only from the user's VICE folder; checked in audit 51); `cart.Read` validates every length (file size, chip count, `total == chipHeader+size`), copies data and has a fuzzer.
- xmega65 transport: Unix socket in a 0700 `pzm65-*` folder removed by `Cleanup`, path length checked, Windows port picked per session, client connects to 127.0.0.1 only; the monitor session closes Xemu when the connection is lost (`stopOnLost`).
- opencbm `Write`: SIGINT on cancel then a kill after WaitDelay, output capped, scanner buffered, no hang on a long line.
- Temporary files in these packages: only the MEGA65 socket folder and the snapshot file for long paths (`shortSnapshotFile`, removed in a `defer`).

## Not checked

- No Xemu, x16emu, Ultimate or Windows host: A52-R1 and the Windows job-object and port behaviour are from reading. The MEGA65 socket folder cleanup at exit (the goroutine `<-sess.Exited(); tr.Cleanup()` in mega65run.go:151 is not awaited by `Stop` or `Shutdown`, so a quick exit could leave a `pzm65-*` folder) was probed with a script as xmega65, but the run stopped before the transport was created, so it is unproven.
- `moveFile` and `copyFile` (snapshot.go) when the rename fails on another volume: a failed copy can leave a partial file at the destination; not probed.
- `binmon.AutostartBody` refuses a path over 255 bytes with a raw English error (`binmon: autostart path is N bytes, want 1..255`); the autostart through the monitor (reuse, entry start) is reached by a deep project path. Read only; the launch itself uses `-autostart` and has no such limit.
- `tail.Write` in vice (session output) lowercases the whole 8 KiB buffer for every write to look for bind markers; cost under a chatty VICE was not measured.
- internal/machine and internal/c64 were read for structure only (data tables, no I/O); no probe.
- A real x64sc was used on macOS only; `-autostart` with a comma or colon in a path, VICE's own behaviour on a client that leaves, and Windows paths in `-8`/`-9` were not tested.
- The GUI texts of the emulator errors were checked in the locale files and status code, not on screen.
