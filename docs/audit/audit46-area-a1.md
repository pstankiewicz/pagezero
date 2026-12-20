# Audit 46, area A1 (debugger, VICE binary monitor client, DAP server)

Tree: f28-int at 7f575a76 (branch f70-audit-a1), read-only for product code. Paths are repo-relative. macOS only. The GUI was not launched and no real VICE was used. The sweep stopped at its turn budget, so the "Not checked" list is long.

## Scope and method

Read in full or in the parts that touch outside data, locking, goroutines or reconnects:

- `internal/vice/binmon`: `client.go`, `protocol.go`, `commands.go` (all parsers), `condition.go`
- `internal/dapserver`: `server.go`, `framing.go`, `session.go`, `breakpoints.go`, `inspect.go`
- `internal/debugger`: `session.go`, `stop.go` (stop decision, first 140 lines), `points.go` (add, install, reinstall), `run.go` (`Rebind`), `historymon.go`, `inspect.go` (memory cache), `basicvar.go` (table read), `rewind.go` and `rewindvice.go` (ticker, close, temp files)

Probes (temporary, deleted before the commit):

- `internal/vice/binmon/zz_probe46_parsers_test.go`: one fuzz target feeding the same bytes to `ParseCheckpoint`, `ParseRegisters`, `ParseRegistersAvailable`, `ParseBanks`, `ParseDisplay`, `ParseVersion`, `ParseMemory`, `ParseResourceInt`, `ParseResourceString`, `ParseCheckpointList`, `DecodeEvent` (six event types) and `ValidateCondition`. 30 s, about 3.3 million executions, no crash, no hang.
- `internal/dapserver/zz_probe46_dap_test.go`: `FuzzProbe46Frame` ran `readMessage` on raw streams (15 s, no crash). `FuzzProbe46Handle` drove `Server.handle` with a fuzzed command and argument text, followed by 15 other commands (launch, setBreakpoints, setInstructionBreakpoints, stackTrace, variables, setVariable, evaluate, readMemory, writeMemory, disassemble, next, pause, continue, scopes), with the server initialized but not launched. Two runs of 20 to 30 s, about 65,000 executions each, no panic, no crash. This only exercises the argument decoding and the checks before the "launch first" refusals; handlers that need a live session were not reached.
- Note: both DAP fuzz runs took 75 to 95 s of wall time for a 15 to 20 s budget (shutdown and minimising was slow, with one 0/sec stall). Not investigated; probably the fuzz engine and not the code.

`binmon.ReadMessage` and the history parsers already have fuzz targets in the tree (`protocol_test.go:131`, `history_test.go:165`, `history_test.go:219`, `debugger/history_fuzz_test.go`); the probes above cover what those do not.

## Key findings (read first)

- Totals: BUG 0, PROBLEM 5, PROPOSAL 4.
- PROBLEM 1 (M): the binmon client drops events when its 256-slot buffer is full, state events included, and no code reads the drop counter. A lost `stopped` or `resumed` event leaves the debugger sure the CPU runs for ever.
- PROBLEM 2 (S): `Rebind` marks the old binding as detached before it knows the new bind works. A failed `Rebind` leaves a session that never reports the end of its connection.
- PROBLEM 3 (S): a `Rebind` that fails at the hold step leaves the old checkpoint numbers in `cps` and the points marked installed, so numbers from the new VICE collide with stale owners.
- PROBLEM 4 (S): the rewind timeline makes `pagezero-rewind-*` folders in the temp folder (cap 64 MB by default, up to 1 GB) and nothing sweeps them after a crash or a kill.
- PROBLEM 5 (S): `Server.lineBase` is written by `initialize` on the request goroutine and read by the monitor goroutine, with no lock.
- Parsing of monitor and DAP input is defensive: every length is capped, every list is counted and bounded, address arithmetic is checked, no quadratic scan found in the parsers. Listeners and dialers are on 127.0.0.1 only. No finding there.

## PROBLEM 1: binmon events are dropped silently, state events too (M)

`internal/vice/binmon/client.go:68-72` (`readLoop`), `:97` (`Dropped`); consumer `internal/debugger/session.go:520` (`loop`).

The reader puts each event in a 256-slot channel and, when the channel is full, counts it and goes on. `Dropped()` is never called outside tests (`grep -rn "\.Dropped()"` finds nothing in non-test code). The consumer, `Session.loop`, handles an event in line: `onStopped` reads registers, the call stack, the cycle counter from the text monitor (up to 4 s, `historymon.go:101` `historyTimeout`) and the line table before it takes the next event. Meanwhile VICE keeps writing. The drive code says outright that a drive catching up with the computer while the monitor is open "can pass [a checkpoint] thousands of times" (`historymon.go:215`), and each pass is a checkpoint event on the binary monitor.

Scenario: a program is debugged with a breakpoint in drive code or a watchpoint on a busy address. A stop is handled slowly (the text monitor read takes its 4 s timeout). More than 256 checkpoint events queue up behind it. The `stopped` or `resumed` event that follows is among the dropped ones. `Session.state` stays `Running` (or `Stopped`) while VICE is the other, the UI shows a running program that is halted in the monitor, every "pause" gets a ping that VICE answers while the CPU is held, and `hold` ends in "VICE does not stop" after 20 tries. Nothing tells the user the cause.

Fix: keep the drop of unimportant events (checkpoint info), but never drop a stop, resume or jam. For example, a second small channel for state events, or when `dropped` rises after a successful put, make `loop` re-read the truth with a ping and a registers read at the next quiet moment and say so in an `EventError` ("events were lost; state re-read"). At least read `Dropped()` in `loop` and report it. Test: a fake monitor that sends 300 checkpoint events and then a stopped event while the consumer is blocked. Size M.

## PROBLEM 2: a failed Rebind detaches the old binding for good (S)

`internal/debugger/run.go:568` (`s.b.detach.Store(true)`), `:571` (return after a failed `bind`).

`Rebind` sets `detach` on the current binding before it tries to bind the new client. If `bind` fails (new VICE slow, `ctx` timeout, wrong monitor), the function returns the error with `s.b` still the old binding and its `detach` flag true. `loop` checks `detach` when its connection ends (`session.go:567`) and then leaves without setting `Exited` or emitting `EventExited`.

Scenario: the launcher restarts the emulator, calls `Rebind` on the new client, and the new VICE answers too slowly, so `bind` times out. The old VICE is still alive (restart is "kill and start"; a race is enough). Later the old connection ends. The session never turns `Exited`, no event comes, and callers wait for ever on `WaitStopped` or see a state that never changes.

Fix: set `detach` only after `bind` succeeds (together with `s.b = nb`), or clear it on the error path. Test: `Rebind` with a client whose `RegistersAvailable` times out, then close the old client and expect `Exited`. Size S.

## PROBLEM 3: Rebind that fails at the hold step leaves stale checkpoint bookkeeping (S)

`internal/debugger/run.go:581-593`, `internal/debugger/points.go:571` (`reinstallAll`).

`Rebind` replaces `s.b` and resets state under the lock (`:573-584`), starts the loop, and only then calls `s.hold(ctx)`. If `hold` fails (`"debugger: VICE does not stop"`, or a context end), `Rebind` returns the error and `reinstallAll` never runs. `reinstallAll` is what clears `s.cps` and the `nums`/`installed` of each point. So after the failed call:

- `s.cps` still maps the old VICE's checkpoint numbers to points;
- each point still has `installed = true` and old `nums`;
- the new VICE has none of them.

Scenario: the user restarts the program, the debug session rebinds, VICE is slow to stop and `hold` gives up. The IDE shows the breakpoints as set. None is set. A new checkpoint that gets number 1 in the new VICE is read as the owner of old point 3 (or, with `addPoint`, `s.cps[n]` is overwritten). `RemovePoint` deletes number 1 in the new VICE, which may belong to another point. The user sees breakpoints that never hit and no message except the one `Rebind` error.

Fix: do the `cps`/`nums`/`installed` reset in the same locked block that swaps `s.b` (before `hold`), and report in the returned error that points are not installed; let a later `Reinstall` or a second `Rebind` set them. Test: fake client whose `Ping` fails after bind. Size S.

## PROBLEM 4: rewind temporary folders are never swept (S)

`internal/debugger/rewind.go:138` (`os.MkdirTemp(t.parent, "pagezero-rewind-")`), removed only in `timeline.close` (`:275`) from `Session.Close` through `rwClose` (`rewindvice.go:391`).

A crash, a force quit, a kill of the IDE or a power cut leaves `pagezero-rewind-*` with `.vsf` snapshots in the temp folder. The cap is 64 MB per session by default and the setting allows up to 1 GB (`MaxRewindBytes`). No code removes old folders at start (the only grep hit for the prefix is the creator). On macOS the temp folder is not cleared at login, only after about three days of no access, so a few crashed sessions cost real disk. The 4096-entry cap and the byte cap bound one live session only.

Fix: at the first rewind use in a process, remove `pagezero-rewind-*` folders in `Dir` older than a day (checking that the folder holds only `rw??????.vsf` files, and not following links). Same idea as the "Run example" leftover noted in audit 45 (PROPOSAL 2). Size S.

## PROBLEM 5: DAP lineBase is shared between goroutines without a lock (S)

`internal/dapserver/server.go:251-253` (write in `initialize`); reads in `internal/dapserver/breakpoints.go:190` (`breakpointBody`, called from `reportBreakpoints` and `reportRefusals` in the monitor goroutine, `session.go:262-297`) and `internal/dapserver/inspect.go:94,95,575`.

`initialize` is an ordinary request and a client may send it again (some do, after a restart request or when they reconnect to a running adapter). It writes `s.lineBase` on the request goroutine while the monitor goroutine, started by `configurationDone`, reads it to build `breakpoint` events. Go's race detector flags this; a torn read is not possible on an int, but the events then carry lines from the old and the new base mixed, and a build with `-race` fails if a test ever does it. `s.initialized` is only used on the request goroutine. Two other fields have the same shape but are safe: `ses.stopOnEntry` is touched only by the monitor goroutine, `ses.started` only by the request goroutine.

Fix: refuse a second `initialize` after `launch` ("initialize was already done"), or make `lineBase` an `atomic.Int32`. Size S. By reading; not run.

## PROPOSAL 1: the DAP monitor goroutine has no recover (S)

`internal/dapserver/session.go:196-199` (`go func() { ... s.monitor(...) }`), `monitor` at `:241`.

`handle` recovers from a panic in a handler (`server.go:155-159`) and answers with an error. The monitor goroutine, which does the same kind of work (reads breakpoint store, session, debug status, builds events), has no `recover`. A panic there (a nil `ses.ws`, a bad index in a future change) ends the whole `pagezero dap` process with a Go stack on stderr and the editor sees the adapter die mid-session, with the emulator left to `Shutdown` by nobody. Fix: `defer` a recover that logs through `s.logf`, sends `output` to stderr and `terminated`, and then `ctl.Shutdown`. Size S.

## PROPOSAL 2: CallMulti allocates a 4096-message channel for every call (XS)

`internal/vice/binmon/client.go:155` (`make(chan Message, maxMulti)`).

`Message` is 32 bytes, so each checkpoint-list call allocates about 128 KB, whatever the answer holds (normally a handful of messages). The debugger asks for the list when it checks checkpoints; with the `BreakpointsChanged` paths and rewind ticks this adds up to garbage but not to a leak (the channel dies with the call). Start with capacity 16 and let `deliver` grow by a bounded counter instead, or use a small buffered channel and a slice guarded by the waiter. Size XS.

## PROPOSAL 3: Session.Close leaves the event loop running until the connection closes (S)

`internal/debugger/session.go:337-366` (`Close`), `:520` (`loop` reads `b.c.Events()`).

By design ("the emulator keeps running and the connection stays open (they belong to the launcher)"). `Close` sets `detach` but the loop only ends when the client's `Events()` channel closes, that is when the connection closes. Until then the goroutine runs and calls `onStopped` and `onResumed` for a closed session; both return early (state is `Exited`), so there is no VICE traffic. The cost is one goroutine per session while the launcher keeps the client; if a caller opens sessions on one long-lived client without closing it (the DAP server does not), goroutines pile up. A short comment on the contract ("the launcher must close the client") or a `done` case in `loop` would make it safe. Size S. Not proved.

## PROPOSAL 4: stopwatchAt rescans its whole buffer on every read (XS)

`internal/debugger/historymon.go:197-216`.

Per 8 KB read the code runs `bytes.Index`, `bytes.Contains` and `textAnswered` over the buffer, which can hold up to 64 KB. With the `staleMax` of 64 MB that is at worst thousands of rescans of 64 KB (still bounded by the 4 s deadline, so no hang). Keep the offset where the search last ended (less than the length of the marker back) and scan only the new bytes. Size XS.

## Checked and clean

- binmon framing (`protocol.go`): start byte, API version and body length (cap 1 MiB) checked before the body is read; the body is read with `io.ReadAll` over a `LimitReader`, so a peer that announces a large body and stalls costs nothing; a short body is `io.ErrUnexpectedEOF`. Encode caps the body too.
- binmon parsers (`commands.go`): `items` bounds the item count (1024) and checks each size against the remaining bytes; register and bank names must be printable ASCII; flags must be 0 or 1; ranges ascending; `ParseDisplay` checks declared length, depth (multiple of 8, at most 32), the frame size by multiplication in `int` (u16 times u16 times 32 cannot overflow 64-bit) and the visible area; `ParseMemory` demands the exact length; `ParseCheckpointList` demands the announced total. Fuzzed: no crash.
- binmon `Client`: write mutex and deadline on every call (`Call` and `CallMulti` always have a deadline); a failed write closes the connection (no half frame); `Close` waits for the reader; the pending map entry is removed on timeout; ids skip 0 and `EventID` (a wrap after 4 billion calls could clash with a call still pending; not reachable). `Dial` accepts `127.0.0.1:port` only (IPv4 literal, port not 0, `tcp4`), stops on `ctx` or `Abort`.
- `TextMonitor` (`historymon.go`): address checked by `binmon.CheckAddr`; one mutex serialises the commands; every read has a deadline and a byte cap (`historyReadMax`, `stopwatchMax`, `staleMax`, `hangUpMax`); a failure drops the connection; a cancelled context ends a read at once (`AfterFunc`). The late `AfterFunc` that may write a past deadline after the reset is harmless: the next `run` sets a new deadline.
- DAP framing (`framing.go`): header line cap 1024, `Content-Length` must be a non-negative `int`, body cap 1 MiB with a skip of up to 64 MiB and a hard end above that, `errTooBig` answered. The body buffer is allocated at its announced size up front (up to 1 MiB); unlike binmon it does not grow with the data, which is fine for a 1 MiB cap. Writes go through one mutex; a closed pipe ends the server through its input.
- DAP request handling: arguments must be an object; panics in handlers are recovered; commands before `initialize` are refused with "send initialize first"; unknown commands are named (clipped to 60 characters). Breakpoint lines are range-checked after the base shift (an `int64` line plus the base cannot pass the check by wrapping), at most 1000 per request, hit conditions capped at 2^20, log messages at 200 characters, conditions through `ValidateCondition`; `parseRef` checks `address + offset` against 0..0xFFFF (a wrap goes negative and is refused); `readMemory`, `writeMemory` and `disassemble` cap counts (`MaxMemory`, 512 instructions); base64 length checked before decoding; the backwards scan of `disassemble` is bounded (about 1,500 iterations of at most 1,500 bytes).
- DAP launch: the project path goes through `mcp.Root`, must hold `pagezero.toml`, and the folder must be trusted; the error text tells the user to choose File > Trust Project Folder. Source paths from the client go through `project.Rel` and `CheckRelPath` (a path outside the project is refused with the reason). No listener: stdio only.
- Shutdown paths: `Serve` returns on end of input, on `disconnect` and on a cancelled context; `Close` stops the monitor goroutine and waits for it, then shuts the controller down; `endProgram` waits at most 10 s; `terminated` fires once (`sync.Once`). The input reader goroutine can stay blocked in `Read` after `Serve` returns, which for a process on stdio ends with the process.
- debugger locking: `opMu` serialises operations that talk to VICE, `mu` guards the state, `hold` and `releaseFunc` re-check state under the lock; `pump` queue is bounded (4096) and `abort` ends its goroutine; `rwTicker` ends on `done`; `pendingHits` is capped at 1024; the page cache holds at most one entry per bank and page; `Rebind` resets the cache. `Session.Close` sets state and flags before it closes sources and does not hold `mu` during VICE calls.
- Sockets: every dialer in these packages (`binmon.Dial`, `TextMonitor.with`) is `tcp4` on `127.0.0.1` through `CheckAddr`; there is no `net.Listen` in `internal/debugger` or `internal/dapserver`.
- Error text: binmon errors name the command, the code and its meaning ("VICE refused command 0x12: invalid parameter"); DAP errors name the next step in most paths (launch first, send initialize first, trust the folder, pause it first). One weak spot: `"debugger: VICE does not stop"` (`session.go:466`) says nothing about what to do; adding "check that VICE is still running, then restart the debug session" would help.

## Not checked

- `internal/debugger`: `linestep.go`, `rewindplay.go`, `rewindvice.go` (all but the ticker and close), `writecount.go`, `basicwatch.go`, `machinewatch.go`, `measure.go`, `profile.go`, `drive.go`, `basic.go` (read for stack arithmetic only), the rest of `stop.go` (after line 140), `run.go` apart from `Rebind` and the snapshot calls, `inspect.go` apart from the cache and `bankID`, `types.go`, `history.go`, `log.go` and `drivemon.go` (read by audit 45).
- `internal/dapserver` against a live session: handlers that need an emulator were only reached for their refusals; `variables`, `stackTrace` and `evaluate` with real data were not driven.
- `ide.Controller` and `ide.Debug` (the layer under the DAP server), `ide.ParseAddr`, `cli.Open`, and the Windows build of these paths.
- Races by running: no `go test -race` over the debugger tests was run for this report; all race findings are from reading the locking.
- Behaviour under a real VICE (event rates, drive checkpoint floods): PROBLEM 1 rests on the comments in `historymon.go` and `drive.go`, not on a measurement.
- The soak and leak tests (`leak_main_test.go`) were not re-run.
