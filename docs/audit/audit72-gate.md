# Audit 72: release gate for 1.10.3 (regression only)

Branch `f209-audit72`, from `f28-int` at `ecd48cd0` (Merge f208-basicmem).
Scope: `git diff v1.10.2..HEAD`:

- MCP `run`: VICE with `-sounddev dummy` by default, `sound: true`,
  `Job.SoundDevice` in the reuse signature; the setting `[emulator]
  sound_device` and its settings dialog row (EN/PL);
- `vice_log` (caps, UTF-8, control characters, trust);
- `pagezero mcp -idle-timeout` (`internal/mcp/idle.go`);
- the LIST-over-80 check as a warning (BASIC and structured BASIC);
- the structured BASIC names fix (`mapNames` uses `isLabel(t.text)`) and
  `checkEmitted`;
- the BASIC memory estimate (`internal/lang/basic/memory.go`,
  `builtin.go`, `sbasic.go`, `pagezero build -json`, MCP `run`/`build`, the
  status line).

This is a regression-only check against 1.10.2, not a fresh sweep.

Totals: 2 bugs (B), 3 problems (P), 6 remarks (R).

How the probes worked: temporary tests, all deleted afterwards.

- Fake: the MCP `newRig` and the IDE controller rig (`internal/ide`).
- Real VICE: `PAGEZERO_VICE_TESTS=1`, the MCP `realRig` (`-sounddev
  dummy`). The pointers `$2B-$38` were read after `run {stop_at_ready:
  true}`. Some PRGs were also run straight in `x64sc -default -sounddev
  dummy -limitcycles ... -exitscreenshot`, and once with `-sounddev wav`
  into the scratch folder, to read the SID back.
- The same build probes ran on `v1.10.2`, in a scratch worktree that has
  since been removed.

No PageZero GUI was started. The owner's own `pagezero mcp` process and its
VICE were not touched. Every VICE process and test binary that this audit
started has ended (checked with `ps`).

## Bugs

### R72-B1: structured BASIC refuses to build valid programs with a variable that becomes `DS` or `DS$`

`internal/lang/sbasic/names.go:171` (`checkEmitted`), through
`basic.ReservedVarIn`, which falls back to `basic.ReservedVar`
(`internal/lang/basic/vars.go:199-204`). That function lists `DS` and
`DS$` as reserved for every dialect.

On the C64 (BASIC V2, and Simons' BASIC and TSB on top of it) `DS` and
`DS$` are ordinary variables. Only BASIC 3.5, 7.0 (and 4.0) reserve them.
The name mapper (`usableIn`) allows `ds`, but `checkEmitted` then reports
`sb_emit_reserved` as an error.

Reproduction (fake MCP `build`, C64 project, `.sbas` target):

- `ds = 1` / `print ds`: error "variable ds would be written as DS, a
  reserved variable (TI, TI$, ST); this is a compiler fault".
- `ds$ = "a"`: the same.
- `distance = 1` / `dist = 2` / `print distance; dist`: `distance` gets
  `di`, so `dist` gets `ds`, and the build fails. Any long name that starts
  with `d` hits this once `di` is taken.
- v1.10.2: all three build, `ok: true`.
- Real VICE: `10 ds=5:ds$="x"` / `20 print "ds";ds;ds$` prints `DS 5 X`,
  so the old output was correct.
- A brute force over every code the mapper allows: in V2, Simons' and TSB
  only `DS`/`DS$` disagree. For BASIC 65 the mapper also allows `EL`, `ER`
  and `DT$`, which `checkEmitted` rightly refuses (see R72-R5).

Why it is a regression: programs that built and ran correctly in 1.10.2
now fail. The message calls it a "compiler fault", and the reserved list it
prints (TI, TI$, ST) does not even contain the name. The user cannot get
around it except by renaming variables.

Fix: make `ReservedVarIn` (or a V2-specific check) treat `DS`/`DS$` as
reserved only in BASIC 3.5/7.0/65. Keep the mapper and `checkEmitted` on
the same rule: `usableIn` should refuse exactly what `checkEmitted`
refuses, per dialect. The same root makes the memory estimate skip `DS`
(R72-R3).

### R72-B2: `bas_mem_over` fails the build of programs that fit: arrays DIMmed in different branches or after CLR are all added up

`internal/lang/basic/memory.go:337-342` (`Certain`), with
`internal/build/builtin/builtin.go:220` (an error stops the build, and no
PRG is written).

`Certain` treats a negative estimate as sure when the top is known, no name
is DIMmed twice and the implicit arrays are left out. But the scan adds
every DIM in the text, with no regard to control flow or `CLR`. So two big
arrays that never exist at the same time count as one need.

Reproduction:

- `10 dim a(7000)` / `20 a(7000)=1:print "a ok"` / `30 clr` / `40 dim
  b(7000)` / `50 b(7000)=2:print "b ok";fre(0)` / `60 end`
  - HEAD, MCP `build`: `ok: false`, `bas_mem_over` "needs about 31206
    bytes more", `free: -31206`.
  - v1.10.2: `ok: true`.
  - Real VICE (the same PRG): `A OK`, `B OK 3806`, READY.
- `10 m=2` / `20 if m=1 then dim a(7000)` / `30 if m=2 then dim b(7000)` /
  `40 b(7000)=1:print "ok";fre(0)`
  - HEAD: `certain: true`, so the build fails.
  - Real VICE: `OK 3806`.

Why it is a regression: the builtin.go comment itself says the C64 takes
these programs in and checks "never stop a build". 1.10.2 built and ran
them. There is no switch to turn the error off.

Fix (pick one):

- Treat distinct DIMmed names like `Redim`: when the program has `CLR`, or
  more than one constant DIM above some size, the result is only a
  warning.
- Or make only "the program text alone is over the limit" an error, and
  keep everything else as `bas_mem_low` with the numbers.

## Problems

### R72-P1: MCP `run` with the default dummy sound device changes how programs run: the SID's random numbers stop

`internal/mcp/debug.go:254`.

With `-sounddev dummy`, VICE does not clock the SID. A program that reads
voice 3's oscillator (`$D41B`), the standard C64 random number source (it
is even in PageZero's `random-numbers` example), gets a constant.

Reproduction: `10 poke 54287,255:poke 54290,128` / `20 for i=1 to 8:print
peek(54299);:next`.

- `-sounddev dummy`: `254 254 254 254 254 254 254 254`.
- `-sounddev wav`: `168 207 243 201 65 173 169 191`.

Why it matters: in 1.10.2 an agent's `run` behaved like the IDE's run.
Now, by default, a game that uses SID noise behaves differently: always the
same "random" layout, or it hangs in a "repeat until the value changes"
loop. Nothing in the run result says so. The `sound` description warns
only about "a test that reads SID registers back".

Needs the owner's decision. The options:

- keep dummy and widen the note (any program that reads `$D41B`/`$D41C`);
- default to dummy only when `vice_log`/a launch failure shows the SID
  engine problem;
- use a device that clocks the SID without audio (`-sounddev wav` into a
  temp file grows on disk; not checked further).

The owner's 2026-12-16 exception for tests points at the same limitation.

### R72-P2: `vice_log` shows the previous emulator's log when the last start failed after launch

`internal/ide/controller.go:1400`. `lastOut` is set only once the run has
fully succeeded. Every failure after `Launch` returned a session stops that
session and leaves `lastOut` on the old one. That covers a debugger attach,
a loader wait, a `StartEntry` or a `StartProgram` on reuse, and a
cancellation.

Reproduction (IDE rig, sessions with fixed output):

- First run, output "first emulator", then stop.
- Second run with `Debug: true` and a failing attach. The second session's
  output is "Cannot initialize SID engine".
- `EmulatorOutput()` returns `"first emulator\n"`, `ok: true`.

Why it matters: `vice_log` says it is "of the last emulator this server
started, also after it ended". A failed start is the main case it exists
for, and there it shows another VICE's text. The `SID engine` hint also
follows the wrong log.

Fix: set `c.lastOut = sess` right after `Launch` succeeds (under `c.mu`).

### R72-P3: the new settings row does not say when it takes effect

`internal/ui/settings_dialog.go:1014-1020`. `settingsEmulatorRow` lists
the VICE rows that take effect at the next VICE start (audit 49, C49-P3).
`setSoundDev` is not in it, so after a toggle the note says only "Saved".
The row's own description says "Applies when VICE starts next", and a
running VICE keeps its device. The other VICE rows (`setSound`, `setWarp`
...) get `settings_saved_restart`/`_next`.

Fix: add `setSoundDev` to the list.

## Remarks

- R72-R1: the idle close can race a call that arrives at the deadline
  (`internal/mcp/idle.go:38-46`). `pending` is read, then the slot is taken.
  A call that arrives between the two waits for the slot and runs after
  `closeIdle`, which finds no emulator. It is never mid-call, because the
  slot is held. Recheck `pending`/`lastCall` after taking the slot. Also,
  `watchIdle` is not waited for by `Serve` (`protocol.go:191`), so a
  `closeIdle` may overlap `s.Close()` at shutdown. That is harmless (both
  stop the same controller).
- R72-R2: the default idle timeout is 30 minutes. An MCP client that
  leaves VICE open for the human to play or watch loses it after 30 minutes
  without a call. This is intended, but it is a change in behaviour for
  every existing MCP setup (CHANGELOG mentions it).
- R72-R3: the memory estimate leaves out `DS`/`DS$` (the same root as
  R72-B1). Real VICE: `10 ds=1:ds$="x"`: estimate 0 bytes of variables,
  real 14.
- R72-R4: POKE 55/56: the last one in the text wins
  (`memory.go:326-331`). A program that lowers the top at the start and
  restores it at its end (`999 poke 56,160:clr:end`) is estimated against
  the default top. That under-counts: no false error, but a missed warning.
  The other order can over-count. The status line can also show a negative
  "about -N bytes ... free" when the estimate is negative but not
  `Certain` (`internal/ui/commands.go:453`).
- R72-R5: for BASIC 65 the mapper still makes `EL`, `ER`, `DT$`
  (`usableIn` does not refuse them). `checkEmitted` now turns that into a
  build error ("compiler fault"). In 1.10.2 the build passed, with a
  program the ROM reads wrongly. For BASIC 3.5/7.0 the mapper also makes
  `ER`/`EL`, which those ROMs reserve, and neither check catches it. These
  are older mapper gaps, now partly visible.
- R72-R6: `pagezero build -json` and MCP `build` omit `basic_memory` when
  the build is up to date (nothing compiled). This is consistent with the
  status line (`!r.Skipped`), but a client may expect the numbers every
  time.

## Checked and fine

- The IDE's own VICE launch: with default settings `cfg.SoundDevice` is
  empty, so there is no `-sounddev` (IDE rig), and `Mute` follows `sound`
  as before. `sound_device = "none"` gives `dummy`.
  `launchSig` includes `SoundDevice` (it is in the formatted config), so a
  reused emulator with the other device is replaced. The reuse path still
  sets `Sound` through the monitor.
- MCP `run`: `dummy` by default, empty with `sound: true`, and the setting
  `none` wins over `sound: true` (existing tests pass). `game_test`,
  traces and real tests already passed `dummy`.
- The settings: `Validate` refuses other values, matching case-insensitively.
  `SetEmulatorSoundDevice` writes only `default`/`none`. The dialog row has
  a label, a description and values, waits for loading, and toggles both
  ways. The EN and PL strings exist. The `internal/ui` tests for settings,
  i18n and diagnostics pass. The GUI was not started.
- `vice_log`:
  - It is refused when the folder is not trusted.
  - `lines` must be 1-200.
  - The byte cap cuts on a rune start; invalid UTF-8 becomes `?`.
  - Control characters other than newline and tab become `?`; CR is
    dropped.
  - `Session.Output` is the existing bounded tail.
- `-idle-timeout`:
  - A missing, non-numeric, negative or too-large value gives the usage
    exit with nothing on stdout.
  - `0` turns it off.
  - The timer is reset on every call's start and end.
  - A long call (`pending > 0`) or a held slot defers the close.
  - Only this server's controller is stopped, as `stop` does, plus the
    profile.
  - `run` works after an idle close. The `-race` runs of the idle, sound
    and vice_log tests pass.
- LIST over 80 as a warning: the only change is the severity
  (`tokenize.go:214`, `number.go:352`). The duplicate filter in
  `sbasic.go` still applies. No code path fails a build on warnings.
- `mapNames` with `isLabel(t.text)`:
  - `title$`/`title%`/`dim title$()` next to `sub title` are shortened
    (`tt$`).
  - Labels, `goto`/`gosub` targets, procs, functions (including
    `name$()`), `def fn`, `var const`, `const`, and names in DATA/REM and
    strings all compile with no `sb_emit_*` in V2, Simons', TSB and X16.
  - Two-letter keywords (`fn`, `to`, `if`, `or`, `go`, `on`) are refused by
    the mapper before `checkEmitted`.
- The memory estimate against real VICE: program, variables, arrays and
  free (`FRETOP-STREND`) matched to the byte in these cases:
  - an empty program;
  - DIM of float, integer and string arrays with simple variables;
  - implicit arrays;
  - DEF FN;
  - READ/DATA;
  - `poke 56,48:poke 55,0:clr` (limit 10239).
  Names in code that never runs, and names after a syntax error, count as
  over (by design).
- Non-C64 targets and BASIC 3.5/7.0/65 or extension dialects get no
  estimate (`IsC64` and `IsV2`; the C64 is the only profile with that ID).
  `basic_start` gives `limit = top - load`. A program over the top was
  already refused by the tokenizer in 1.10.2, so there is no duplicate
  error. Structured BASIC estimates the emitted text, at the machine's
  BASIC start, as its PRG uses.
- The test packages `internal/mcp` (focused, `-race`), `settings`,
  `lang/basic`, `lang/sbasic`, `build/...` and `ui` (settings, i18n,
  diagnostics) pass.
