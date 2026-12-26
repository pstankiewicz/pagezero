# Audit 71: release gate for 1.10.2 (regression only)

Branch `f201-audit71`, from `f28-int` at `340f0aba` (Merge f199-mcpfb44).
Scope: `git diff v1.10.1..HEAD`:

- the BASIC target default (`internal/mcp/basictarget.go`; `listing`,
  `basic_cost`, `profile`, and `run`'s `other_targets`);
- `write_memory` (`internal/ide/debugread.go` `PokeMemory`,
  `internal/mcp/debug.go` `toolWriteMemory`, `parseHexBytes`);
- the profiler's long-line skipping and error wrapping
  (`internal/profiler/textprof.go`, `profile.go`);
- `answer_keys`' `settleAfterAnswer` (`internal/mcp/answer.go`);
- `rom_routine` and `basic_line` in stop reports (`stateJSON`,
  `heapROMStop`), and `Debug.MachineID`;
- `basic_heap` (`internal/mcp/basicheap.go`).

This is a regression-only check against 1.10.1, not a fresh sweep. It also
looks at why `TestStoppedEmulatorRefusesWaiting` is flaky.

Totals: 1 bug (B), 2 problems (P), 5 remarks (R). The flaky test has a
test-side cause (R71-R1).

How the probes worked: temporary tests, all deleted afterwards.

- MCP: the `newRig`/`liveRig` fake (`idetest.Session`), and real VICE
  (`PAGEZERO_VICE_TESTS=1`, `-sounddev dummy`).
- The same fake probes were run on HEAD and on `v1.10.1`, in a scratch
  worktree that has since been removed.
- `analyzeBasicHeap` was also driven directly with random and hostile
  memory images.

No PageZero GUI was started. The owner's own `pagezero mcp` process and its
VICE were not touched. Every VICE process and test binary that this audit
started has ended (checked with `ps`).

## Bugs

### R71-B1: `answer_keys` says the screen "kept changing for 3s" when the program stopped right after the last key

`internal/mcp/answer.go:226-235`, with `settleAfterAnswer` at `:274-284`.

`settleAfterAnswer` returns false in three cases:

- `answerSettle` ran out;
- another stop came (a stop newer than `lastSeq` that is not one of the
  two hooks);
- an interrupt came (`stop` or `pause`), or the screen read failed.

The caller treats every false the same way. It writes "the program did not
wait for input again and the screen kept changing for 3s. Use
wait_for_screen to see the result". It also keeps `reason: "max_answers"`
and leaves out `state`. So a program that stops after the last key is
described as one that is still busy, and the stop it hit is not reported.
That stop can be a user breakpoint, the READY stop of `run {stop_at_ready:
true}`, or a BASIC error. The advice is wrong too: `wait_for_screen` on a
stopped emulator refuses unless the text is already there.

Reproduction:

- Real VICE: the program is `10 get a$: if a$="" goto 10` / `20 print "got
  ";a$` / `30 end`. Call `run {stop_at_ready: true}`, then `answer_keys
  {keys: ["v"], max_answers: 1}`.
  - HEAD: the answer came after 50 ms with `reason: max_answers`, no
    `state`, and the "kept changing for 3s" message. The screen already
    showed `GOT V` / READY. `wait_stop` then answered at once with `reason:
    "BASIC ready"`, `pc: $A480`, `basic_line: 30`.
- Fake (`liveRig`): after the GETIN answer is fed and continued, the
  program stops at a breakpoint at `$0812`.
  - HEAD: 30 ms, `max_answers`, no `state`, and the same false message.
  - v1.10.1: 30 ms, `max_answers`, no message.

Why it is a regression: 1.10.1 said nothing wrong. HEAD adds a statement
that is false in exactly the "program ends after the last answer" case. That
is the common way to test a BASIC program that reads keys. The CHANGELOG
says it "else says the screen may be from before the last key".

Fix: have `settleAfterAnswer` return why it ended (settled, timeout, stop,
interrupt, read error).

- On a stop that is not a hook: set `reason: "stopped"` and add `state:
  stateJSON(d)`, as the main loop does.
- On an interrupt: set `reason: "interrupted"`.
- Write the "kept changing" note only on the timeout.

## Problems

### R71-P1: VICE `profile` with `basic_lines: true` and no `target` maps samples to a target that is not running

`internal/mcp/profile.go:257` (`openBasicIf(ctx, target, false, wish)` in
`profileVICE`).

The VICE profile measures the program that `run` started. `run` without a
target still starts the first target. `profileVICE` now takes the first
BASIC target as soon as `basic_lines` is true. In a project whose first
target is assembler and whose second is BASIC (the `asmFirst` layout of the
new tests), `run` then `profile {emulator: "vice", basic_lines: true}`:

- samples CURLIN of the running assembler program;
- maps the samples onto the BASIC target's lines. After a `SYS` stub,
  CURLIN is the stub's line, so the samples all land on one BASIC line of a
  program that does not run.

Reproduction (fake): with `asmFirst()`, `run` answers `target: mapdraw`.
Then `profile {emulator: "vice", action: "start", basic_lines: true}`:

- HEAD: `basic_lines: true`, so the BASIC line sampler is armed with
  `main`'s static data.
- v1.10.1: `basic_lines: false`, because the assembler target has no BASIC
  lines.

Why it is a problem: 1.10.1 gave no BASIC lines in this case, and HEAD gives
wrong ones. The reverse case (`run {target: "main"}`, then a profile with no
target) got better, so the right fix is the running target, not the old
default.

Fix: in `profileVICE`, with no `target`, use the target that the current
session runs. For example, store `ws.Target()` in `runState` at `run`.
Fall back to `openBasicIf` only when no run is known.

### R71-P2: `basic_line` is added to stop reports of machine-code programs

`internal/mcp/basicheap.go:360` (`if inROM || d.Basic()`).

For a program that is not BASIC, any stop with the PC in `$A000-$BFFF` or
`$E000-$FFFF` (with that ROM banked in) reads `$39/$3A` and reports it as
`basic_line`. Such stops are common: the KERNAL IRQ handler at `$EA31`, a
KERNAL call, or a `pause` that lands in an interrupt. In an assembler program,
`$39/$3A` is either the stale CURLIN of the `SYS` stub's line or the
program's own zero-page data, because many programs use BASIC's zero page
freely.

Fake probe: the assembler project (`tomlOne`), `$01 = $37`, `$39/$3A = 10,
0`, and a stop at `$EA31`. `wait_stop` gave `basic_line: 10`, and
`rom_routine: "$EA31 $EA31"` (see R71-R3). v1.10.1 gave neither field.

Why it is a problem: the manual (3.5) says `basic_line` is given "when BASIC
runs". Here it is given for a program that has no BASIC lines, and the
number looks like a real line.

Fix: give `basic_line` only when `d.Basic()` is true (in RAM or in ROM).
Keep `rom_routine` for every program.

## Remarks

### R71-R1: why `TestStoppedEmulatorRefusesWaiting` is flaky (test race, present in 1.10.1 too)

`internal/mcp/live_test.go:774-776`, and `internal/mcp/screen.go:690`
together with `:715-735`.

`idetest.Session.StopAt` only queues a stop event. `ide.Debug` takes the
event in its own `events` goroutine. The test sends `wait_for_screen` at
once. `wait_for_screen` checks `stoppedRefusal()` once, before its loop. If
that check runs before the event has been handled, the state is still
running. The loop then never checks again and waits the full
`timeout_seconds: 60` for the text "x". The rig's `read` gives up after 20
s, which is the "no answer" at 22 s that the agents saw.

Evidence:

- Without load: `-count=20` passes, and so does `-race -count=20` while the
  whole `internal/mcp` race suite runs beside it.
- Under heavy load (two `-race -test.parallel 16` runs of the whole package
  beside it, `-test.cpu 1`, `-count=60`): at least 4 failures, all
  `live_test.go:776: no answer` after about 22 s.
- A probe that calls `StopAt` and reads `d.Status().Stopped()` right after
  saw the stop not yet visible in 300 of 300 tries. The window is always
  there; usually the JSON-RPC round trip is longer than the event hop.
- The same first step, with a wait for `d.Status().Stopped()` after
  `StopAt`, passed 60 of 60 under the same load.

The test is unchanged since v1.10.1, so this is not a regression of this
diff. Test fix: after each `StopAt` in this test, wait until
`r.srv.controller().Debug().Status().Stopped()`.

Product side: a stop that comes after `wait_for_screen` has started
(probe: a stop 100 ms into a 3 s wait) is not noticed. The tool waits out
its timeout and answers `found: false`, without the stopped message. This
was the same in 1.10.1. Checking `stoppedRefusal` again in the loop would
end such a wait early. That is the owner's call, as a follow-up.

### R71-R2: hex digits are joined across spaces, so single-digit bytes are read wrongly without an error

`internal/mcp/debug.go:515-541` (`parseHexBytes`).

Spaces are dropped before the digits are paired. So `"1 2 3 4"` becomes
`12 34`, two bytes, and gives `length: 2`, `matches: true` (fake probe).
`"4 0 0a"` becomes `40 0a`. Only an odd digit count is refused. An agent
that writes byte lists the way `PRINT` or `DATA` do (`"1 2 3 4"`) gets a
different write and no error. The answer's `length` is the only hint.

The feature is new, so nothing regresses, but the write is silently wrong.

Fix: when the text has spaces, read each space-separated group as one or two
digits (one byte), and refuse groups longer than two. Or refuse groups of
one digit.

Also:

- `\n`, `\r` and `,` are refused, so a pasted hex dump over several lines
  fails. This is safe.
- The length cap (`3*4096` characters before parsing) refuses 4096 bytes
  written with two spaces between them, with the message "at most 4096
  bytes".
- `write_memory` has `destructiveHint: false`. It overwrites the program's
  memory; `stop` and `write_file` are the tools marked destructive.

### R71-R3: `rom_routine` doubles the address for unnamed ROM code, and ignores cartridge banking and failed reads

`internal/mcp/basicheap.go:345-358`.

- For ROM code without a memdoc name, `ROMRoutine` returns the address
  itself as the name. `heapROMStop` then prints `"$EA31 $EA31"` (fake probe
  at `$EA31`). It should print the address once.
- The banking check reads only `$01`. A cartridge with ROMH at `$A000`
  (16K) or at `$E000` (Ultimax), from a `.crt` target, gets a BASIC or KERNAL
  routine name for its own code. Its `$39/$3A` is reported as `basic_line`
  too.
- When the read of `$01` fails, the code assumes ROM (the error is
  ignored).

These cases are rare. Projects with a cartridge target are the realistic
ones.

### R71-R4: every stop report now costs up to two monitor reads that the tool cannot cancel

`internal/mcp/debug.go:154` (`heapROMStop` in `stateJSON`), which uses
`ide.Debug.ReadMemory` (`internal/ide/debugread.go:41`:
`context.Background()` with `callTimeout`, 15 s).

On a healthy VICE this is cheap. A stop at `$EA31` made 2 reads in the
fake. On VICE, the first read fills the page-0 cache and the second is served
from it. In 1.10.1, though, `pause`, `step` and `wait_stop` answered from the
cached status alone. Now a slow monitor holds up those answers: with a fake
monitor that answered after 1 s, `pause` on a stopped program took 1 s. A
wedged monitor would hold them up to 30 s, and the tool's context does not
cut that short. `stateJSON` reads only when the status snapshot says stopped.
`ide.Debug.ReadMemory` checks again. A running program is therefore not
read, except in the narrow case where it resumes between the two checks; the
session then halts it for the one read.

Suggestion: use a short timeout (for example 1 s) for these two optional
reads, and leave the fields out when the reads time out.

### R71-R5: target errors for MOSpeed targets, and `other_targets` is uncapped

- `internal/mcp/basictarget.go:17` with `:82`: a project with a single
  MOSpeed-compiled BASIC target gets "This call needs a BASIC or structured
  BASIC target; the project has none. Targets: main (basic)". That message
  contradicts itself.
  - The specific 1.10.1 message for this case is now dead code
    (`internal/mcp/basiccost.go:117`, "compiles BASIC to machine code with
    MOSpeed").
  - `listing` of a MOSpeed target worked in 1.10.1, though it listed only
    the `SYS` stub. It is now refused.
  - Fix: name MOSpeed in the refusal when the target is BASIC but MOSpeed.
- `internal/mcp/debug.go:263`: `other_targets` lists every other target with
  no cap, while `targetList` stops at 12. This is harmless for real
  projects.

## Checked and found fine

- `run`'s target choice: `run` still uses `openWith` (first target). The new
  fields are added only when no `target` is given and the project has more
  than one target. A single-target project gets the same answer as in
  1.10.1, and `TestRunNamesTheTargetItStarted` passes.
- `openBasic` and `openBasicIf`:
  - With a BASIC first target, or with a named BASIC target, they return
    the same workspace as `openWith`.
  - `targetIsBasic`'s extension list (`.bas`, `.sbs`, `.tsb`, `.sbas`)
    matches `build.languageOf`.
  - A named target that does not exist still gets `openWith`'s error.
  - `profile` without a span and without `basic_lines` is unchanged on both
    emulators.
- `PokeMemory`:
  - It refuses before any monitor call when the length is 0 or over 4096,
    when the range ends past `$FFFF` (`$FFFF` with 1 byte is accepted, with 2
    it is refused in the tool and in `ide`), when there is no session, and
    when a drive is the target.
  - It takes `opMu` once, through `Session.WithHalted`. Inside, only
    `heldCPU.Write` and `heldCPU.Read` run, and neither takes `opMu` or
    `Debug.mu`. `Debug.mu` is taken only after `WithHalted` has returned, so
    there is no deadlock.
  - A stopped program stays stopped: `hold` gives a no-op release (fake: 0
    `Continue` calls, state still `stopped` afterwards). A running one goes
    on (`TestRealWriteMemory` passes on real VICE).
  - The page cache of the written pages and of other banks is updated or
    dropped. The rewind timeline gets its new point (`h.wrote`). The
    built-in emulator clears its pages after `WithHalted`.
  - The VICE read back is a memory get without side effects.
- `parseHexBytes` is linear. Its length is checked before the loop and
  again after it. Non-ASCII bytes are refused with a quoted byte.
- Profiler:
  - `splitLines` stays linear. Every byte is scanned once. The whole answer
    is still capped at 4 MiB, and a line over 64 KiB is still an error.
    Skipped lines do not count towards `maxTextLines`, but there can be at
    most 4 MiB / 401 of them.
  - An answer made only of long lines still fails ("no table"), so garbage
    is not accepted silently. Only long lines inside a table are skipped, and
    a real VICE row is far shorter than 400 bytes.
  - `ErrBadText` and `ErrUnsupported` are still wrapped with `%w`. No
    caller matches the old "function %04x" text.
- `settleAfterAnswer`:
  - It runs only for `max_answers`, with every key fed.
  - A program that waits again ends it at once (`TestAnswerKeysWaitsForLastKey`).
  - A program that has ended (`!Active` or `Exited`) counts as settled.
  - The wait is bounded by `answerSettle` (3 s). A screen read happens at
    most every 50 ms.
  - The hook `Continue` that follows still applies only to a hook stop.
  - The added delay for a program at a quiet READY is at most
    `answerQuiet` (0.4 s).
  - The interrupt and stop cases end the wait at once. Only their wording
    is wrong (R71-B1).
- Stop reports:
  - Only machine `c64` gets the fields. Every other machine returns before
    any read (`MachineID`).
  - `$01 = $35` at `$EA31` gave no `rom_routine` and no `basic_line`.
  - `$01 & 3 != 3` hides BASIC, and `$01 & 2 == 0` hides the KERNAL.
  - CURLIN with a high byte of `$FF` (direct mode) gives no `basic_line`.
  - A stop in RAM of an assembler program gives neither field.
  - On real VICE, `wait_stop` at READY gave `rom_routine: "MAIN $A480"`.
    `settleReady`'s `basic_line` (30) overrides the stop report's.
  - Drive targets cannot be selected from MCP, so the drive-PC case of
    `heapROMStop` is not reachable.
- `basic_heap`:
  - Every loop moves forward: variables by 7 bytes, arrays by `size`, which
    is checked to be at least `5+2*dims` and at least 7, and string elements
    by 3 bytes up to the checked size.
  - `elems*d` is at most 65,536 times 65,535 before it is compared with
    65,536, so it fits an `int` and cannot overflow.
  - Memory is read in at most 16 pages of 4 KiB, and each page is read once.
  - Probe with 3,000 random memory images (pointers mostly ordered): no
    error and no hang, at most 3 reads and 0.4 ms each.
  - Probe with a chain of 3,865 one-element string arrays: 2 ms. All
    problems were counted, and 20 were listed.
  - It refuses non-C64 machines, and it reads only while stopped (`ReadMemory`).
- Tests:
  - `go test ./internal/mcp ./internal/ide ./internal/profiler` passes.
  - `go test -race` passes for `./internal/profiler` and for the answer,
    write, heap, BASIC target, ROM, poke and stop tests in `./internal/mcp`
    and `./internal/ide`.
  - `PAGEZERO_VICE_TESTS=1 go test -run 'TestRealWriteMemory'
    ./internal/mcp` passes.
