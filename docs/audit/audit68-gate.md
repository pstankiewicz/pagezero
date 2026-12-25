# Audit 68: release gate for 1.10.0 (regression only)

Branch `f183-audit68`, from `f28-int` at `cd1eb394` (Merge f182-refusedflake).
Scope: `git diff v1.9.0..HEAD`. MCP: game tests for pure BASIC programs
(`Driver.BootBasic`, `entry = "basic"`), the screen PNG drawn from memory when
stopped, PETSCII graphics as Unicode (`graphics: "shade"`), the
`wait_for_screen` start gate, and `wait_stop` `until_ready` (already at READY,
disarm on timeout). Structured BASIC (`internal/lang/sbasic`): constant IF
folding and dropped blocks, const expressions, constant folding in
expressions, `then N` instead of `then goto N`, negated comparisons in loop
and IF tests, removal of jump-over gotos and goto-to-end, and the
use-before-set change in subs. Also the docs, i18n and one test fix. This is
a regression-only check, not a fresh sweep.

Totals: 4 bugs (B), 3 problems (P), 6 remarks (R).

How the probes worked: temporary tests, all deleted. The same structured
BASIC sources were compiled by v1.9.0 (a scratch worktree, since removed) and
by HEAD. Both listings were then run on the built-in emulator
(`internal/c64emu`), which runs the real KERNAL and BASIC ROMs of the local
VICE install, so every float, string and AND/OR/NOT result below comes from
the C64 ROM. MCP probes used the `liveRig` fake. `PAGEZERO_VICE_TESTS=1 go
test ./internal/gametest -run TestReal` passed (5 tests, VICE with `-sounddev
dummy`). No PageZero GUI was started.

## Bugs

### R68-B1: a constant IF on strings compares the source text, not PETSCII, so the wrong branch is kept

`internal/lang/sbasic/fold.go:171` (`folder.cmp`: `v.s < w.s` on the raw
source text after `unquote`). Used by `foldCond` (`:37`) for block IF,
ELSEIF and one-line IF, and by `foldConst` for `const`.

The folder compares the strings as they are written in the source, byte by
byte in ASCII. The C64 compares PETSCII bytes, and `basic.textByte` maps
lower case to $41-$5A, capitals to $C1-$DA, `{red}` to $1C, and both `\` and
`|` to $5C. So the order, and sometimes equality, differs:

- `const a$ = "a"` then `if a$ < "B" then print "r1" else print "r0"`: in
  1.9.0 the C64 printed `R1`. Now the listing is `10 print"r0"`.
- `if "{red}" < "a" then ...`: 1.9.0 printed `R1`. Now the listing is `print"r0"`.
- `if "\" = "|" then ...`: 1.9.0 printed `R1`. Now the listing is `print"r0"`.
- The ROM gives `"Ab" < "aB"` as 0. Go gives true.

Each case was compiled by both versions and run on the ROM. This is a
regression because 1.9.0 emitted the test and the C64 evaluated it.
Brace aliases (`{rvs on}` and `{rvon}`, `{028}`) break equality in the same
way.

Fix: compare the PETSCII bytes. Run both strings through the converter that
the tokenizer uses (`textByte` plus the `{...}` codes). Or fold only `=` and
`<>` on strings with no `{` and no letters of mixed case, and leave the rest
as a test.

### R68-B2: a constant IF with fractions or big numbers is decided in float64, and AND/OR/NOT truncate where the C64 floors

`internal/lang/sbasic/fold.go:279` (non-strict `ParseFloat`, no `whole`
check in `foldCond`). Also `fold.go:106` (`word16`: `math.Trunc`).

`foldCond` runs with `strict` false, so it folds any number in float64. The
C64 computes with 5-byte floats (a 32-bit mantissa), and its integer
conversion for AND, OR and NOT (AYINT) floors negative values. Results on the
ROM, against what the fold now emits:

- `if 0.1+0.2 = 0.3 then print "r1" else print "r0"`: ROM `R1`, now `print"r0"`.
- `if 0.7+0.1 = 0.8 then print "r1"`, as a one-line IF: ROM `R1`, now the line is dropped.
- `if not -1.5 then ...`: ROM `NOT -1.5` = 1 (true), now `print"r0"`.
- `const half = -0.5` then `if half and 1 then ...`: ROM `-0.5 AND 1` = 1 (true), now `print"r0"`.
- Not run on the ROM: `if 1e10+1 = 1e10` is false in float64, but the C64's
  mantissa rounds the sum, so it is true there.

1.9.0 emitted all of these as runtime tests (`if(0.1+0.2=0.3)=0 then 30`,
and so on), so the C64 decided them.

Fix: in `foldCond`, fold only whole numbers below 2^31, as `foldConst` does
(`strict`). Anything else stays a runtime test. If folding fractions is
wanted, floor in `word16` (`math.Floor`), but the float equality cases still
need the C64's arithmetic.

### R68-B3: DATA inside a dropped constant-false IF is removed, so READ gets other values

`internal/lang/sbasic/compile.go:436` (`deadLine` skips every line of a dropped
branch) and `:548` (`constIf`: a false one-line IF drops the whole line).

On the C64, DATA is found by READ wherever it is, whether or not the IF
around it runs. In 1.9.0, `const d = 0 / if d then / data 1,2 / end if /
data 3 / read a / print a` compiled to `10 if(0)=0 then 30`, `20 data 1,2`,
`30 data 3:read a:print"r";a`, and the ROM printed `R 1`. Now the listing is
`10 data 3:read a:print"r";a` and the ROM prints `R 3`. The same happens on
one line: `if d then print: data 7` (READ finds a DATA after a colon) is
dropped, so `R 7` becomes `R 3`.

The manual's new text says that dropped code "is not compiled at all". It
does not say that DATA in it disappears, and nothing warns about it.

Fix: keep DATA statements from dropped lines. Emit them as their own items,
in order, so the READ order is unchanged. Or report an error ("DATA inside
an IF block that its constant condition removes") like the one for labels
and subs.

### R68-B4: `if <constant true> then <line number>` gives no error and emits a bare number as a statement

`internal/lang/sbasic/compile.go:573` (`constIf` passes the tokens after
THEN to `c.stmts`).

The `sb_no_numbers` check for a number after THEN is in `statements`, in the
`then` case. `constIf` removes the THEN before it calls `stmts`, so a number
there is not caught. Probe: `if 1 then 100 / print "r"`. In 1.9.0 this was
error `sb_no_numbers`. Now there is no error and the listing is
`10 100:print"r"`, which is a ?SYNTAX ERROR when it runs. The false form
(`if 0 then 100`) now passes silently too.

Fix: in `constIf`, report `sb_no_numbers` when `rest[0].kind == kNum` (on
both the true and the false path), as `statements` does after THEN.

## Problems

### R68-P1: RESTORE to a label right before a sub, proc or function now points past the routine's body

`internal/lang/sbasic/compile.go:862` (`jumpOver` aliases the pending labels
to the routine's end label). `number.go` gives the alias the same line as
its target.

Before 1.10, a label waiting before `sub` landed on the jump-over `goto`
line. A RESTORE to that label therefore started the DATA search at the
routine's body. Now the label is an alias of the end of the routine.

Probe: `restore tbl / read a / print a / end / tbl: / sub foo / data 5 / end
sub / data 9`. In 1.9.0 the listing was `poke 65,32:poke 66,8` (line 20,
`goto 40`) and the ROM printed `R 5`. Now the listing is `poke 65,42` (line
30) and the ROM prints `R 9`. For GOTO, GOSUB and ON targets the alias gives
the same result (checked on the ROM: ON GOSUB to labels in front of a sub
and a proc behaved the same). Only RESTORE (kAddr) reads the line itself.

Fix: do not alias a user label that is a RESTORE target (one that appears
in a kAddr). For those, keep the jump-over line, or put the label on the
routine's first line.

### R68-P2: `wait_for_screen` never matches for a C64 machine code program at $0801 that uses $2D/$2E

`internal/mcp/screen.go:249` (`ok := end > emptyProg && (running || key[0] == 0)`).

The gate opens only when a read sees VARTAB ($2D/$2E) above $0803. A SYS
stub program that uses $2D/$2E as its own zero page leaves VARTAB at or
below $0803 a moment after RUN. This is common, because BASIC's zero page
is free once BASIC is not used. The gate is read about five times a second,
so it almost never catches the moment between RUN leaving the buffer and the
program's first write. Then `found` stays false for the whole wait.

Probe (liveRig): `$2D/$2E = 0`, CURLIN = line 10 (`$3A = 0`), `$C6 = 0`. The
answer to `wait_for_screen "ready."` was `found false`, `started false`, with
the "had not started" message. In 1.9.0 it matched.

Fix: also open the gate when BASIC is running a line (`running`) and the
keyboard buffer is empty, without the VARTAB check. Or open it on the first
read after RUN has left the buffer. Or end the gate after a fixed number of
frames once the BASIC banner is gone.

### R68-P3: a `wait_stop` `until_ready` that times out also removes the stop that `run` `stop_at_ready` armed

`internal/mcp/debug.go:530` (`disarmReady` on every `until_ready` timeout).

The new comment says the stop "belongs to this wait". But if the run armed
it, it belongs to the run. Probe (liveRig): `run {stop_at_ready: true}`,
then `wait_stop {until_ready: true, timeout_seconds: 1}` times out. Before
the wait the breakpoint at $A84B is armed. After it, it is gone. A later
`wait_stop` without `until_ready` no longer stops at READY. The tool
description still says "(or after run with stop_at_ready)", so an agent has
no reason to arm it again. In 1.9.0 the run's stop stayed armed.

Fix: remember who armed the stop. Disarm on timeout only when this wait
armed it (`armReady` added the breakpoint and the run did not ask for
`stop_at_ready`).

## Remarks

### R68-R1: `list 10-20` in a program becomes `list-10`

`internal/lang/sbasic/fold.go:462` (`foldStart`: any keyword followed by a
number starts a fold). `foldRuns` folds the number range of LIST as
arithmetic, so the range 10 to 20 turns into "up to line 10". LIST inside a
program is rare, but this is a change in what the program does. Dialect
commands that take a `from-to` line range have the same risk. Fix: never fold
after `list` (and after any dialect word that takes a line range).

### R68-R2: CHANGELOG sections of [Unreleased] are out of order

The three Structured BASIC feature bullets (constant IF, const expressions,
folding) are under `### Documentation`, but they are additions. A second
`### Fixed` heading comes after `### Changed`. The section becomes the
GitHub release notes. Every bullet is within 400 characters.

### R68-R3: the `sb_const_expr` message always says "this part does not" give a whole number

`internal/i18n/locales/en.toml:2827` (and pl.toml, messages.go). The error
points at the token that is not constant: a variable, `^` or a function.
The text ends with "every step must give a whole number (this part does
not)", which is wrong for those causes. Probe: `const c = 2 ^ 3`.

### R68-R4: the default screen text changed from `▒` to Unicode look-alikes

This is intended and documented (manual 3.5, CHANGELOG, `graphics:
"shade"`). But an agent's saved prompt that waits for `▒▒` with
`wait_for_screen` no longer matches unless it adds `graphics: "shade"`.
Mention it in the release notes as a change of output.

### R68-R5: `atReadyNow` can say `already_ready` before or outside a BASIC run

`internal/mcp/ready.go:144`. The test is "VARTAB > $0803, buffer empty,
CURLIN high byte $FF". It also holds:

- in the gap of a disk (D64) autostart, between LOAD's READY and VICE typing RUN;
- for a machine code program started from direct mode, or one that writes $FF to $3A.

Before, such a wait ran until its timeout. Now it returns `already_ready`
at once. `until_ready` is for BASIC programs and the gap is short, so this
is low risk.

### R68-R6: STOP or END before a routine with a label waiting: CONT now runs into the routine's body

`internal/lang/sbasic/compile.go:847` (`jumpOver` with pending labels).
`endsInJump` counts `stop` and `end` as jumps, but CONT continues after
both. Without a pending label this was already so in 1.9.0 (`fallsOut`).
With a pending label, 1.9.0 still wrote the jump-over line, and now it does
not. After CONT, the program runs the routine's body and stops with
?RETURN WITHOUT GOSUB. This only matters while debugging.

## Checked and found fine

- Negated tests (`negated`, compile.go:937):
  - A single top-level comparison is flipped. A plain expression gets `=0`
    without parentheses, which is right, because arithmetic, `^`, unary
    minus and function calls bind tighter than `=` (`if-x^2=0`,
    `if x-1=0`, `peek(1)=0`).
  - AND, OR, NOT and chained comparisons keep `(c)=0`, so `a=2=-1` is kept
    as a chain. String comparisons are flipped.
  - Checked on the ROM: DO/LOOP UNTIL with OR, WHILE with AND,
    REPEAT/UNTIL on `len(k$)`, WHILE NOT, IF on `a-2`, `a*0+1`, a chained
    `=`, `peek(1) and 1` and `a$<"b"`. 1.9.0 and HEAD print the same.
  - The only keyword with `(` in its text that could upset the depth count
    is `tab(`/`spc(`/Simons' `at(`. These are PRINT-only, so they never
    appear in a condition.
- `foldRuns` (fold.go:404):
  - It folds only whole numbers below 2^31 with exact division. It folds
    only constant starts and products after `+`/`-` that follow a value.
    It never folds next to `^` (`2-3^2`, `x+3*2^2`, `y^2*3` and `2*-3`
    stay), never folds `y-2-1`, and never folds with a negative term after
    `+`/`-`.
  - Checked: `(2-3)^2` gives `(-1)^2`, and `not 1+2` gives `not 3` (NOT is
    below `+` in BASIC V2). Hex and `%` literals are folded as decimals.
    DATA and REM are kRaw and never touched. Folds after `print`, `,` and
    `;` are right.
  - Checked on the ROM: 10 expressions, including `t(2*3)`, `x-2*3+1`,
    `x/2*3`, `-2^2+1`, `1+2=3` and `5-2-1+x`, print the same in 1.9.0 and
    HEAD.
  - Checked on the ROM that whole-number arithmetic up to 2^31 is exact:
    `2147483646/3`, `123456789*17`, `46340*46340`, `1e9*2` and a
    10-digit subtraction.
- `const` expressions (strict mode): whole steps only, exact division, `^`
  and variables are refused, a negative product works (`-2*3` gives
  `print-6`), and strings are joined. String comparison in a const is the
  same problem as R68-B1.
- Constant IF structure:
  - Checked: true/false with else, ELSEIF chains (constant, then
    non-constant, then constant again), `else if`, IF blocks nested in a
    dropped branch (counted by `deadIfs`), labels on `end if` inside a
    dropped branch, the `sb_label_dropped` and `sb_def_dropped` errors,
    `asm` units skipped while dead, and pending labels before a dropped
    block landing on the next line.
  - The one-line form also covers `if c goto l` and `then label`.
- `then N` (`shortenThenGoto`) only touches `then goto <kRef>`, and is
  standard BASIC V2. The 80-character packing measures after it (`number`
  calls `settleLabels` before grouping). Lines only get shorter.
- Jump-over removal and goto-to-end (`jumpOver`, `settleLabels`):
  - Aliases resolve through chains of routines.
  - ON GOTO and GOSUB targets and RUN targets resolve to the aliased line
    (checked on the ROM with ON GOSUB to labels in front of a sub and a
    proc).
  - A 2-token `goto` to the end of the program becomes `end` only for
    generated end labels. A user label at the end still gets its END line.
    A `then <ref>` to the end keeps the END line.
  - Exit from a FOR inside a CALLed sub to a label at the end behaves the
    same on the ROM.
- Use-before-set in subs: only fewer warnings. PROC and FUNCTION locals and
  results are excluded from the skip set.
- Game tests:
  - `Boot` (SYS) is the same as before, except for an extra write of $0801
    to $2B, which is already its value on the C64.
  - Game tests are C64 only (`ErrGameTestMachine`), so the VIC-20 is not
    affected.
  - `startOf` falls back to BASIC only for $0801 programs whose first line
    is not a SYS. 1.9.0 refused those, so no old test changes path.
  - `RUN\r` is uppercase ASCII, which is the right PETSCII.
  - The VICE gametest suite passes.
- MCP screen glyphs:
  - Lower case letters ($41-$5A in the lower case set) are handled before
    the graphics table.
  - Spot-checked the $40-$7F mapping against the character ROM. `$60` is
    still a space.
  - `screenHas` lower-cases strings, which leaves the box and block runes
    unchanged.
  - `reverse` is per cell.
- MCP PNG from memory: VIC registers and I/O are read through the
  debugger's peek (no side effects on $D019/$D01E). Only the VIC's 16 KiB
  bank is read. It falls back to VICE's frame when the program is not
  stopped.
- i18n: `sb_const_expr`, `sb_label_dropped` and `sb_def_dropped` are in
  en.toml, pl.toml, `messages.go` and `diagmsg.go`. `go test
  ./internal/i18n` passes. The Polish follows the loanword rule.
- `go test ./internal/lang/sbasic ./internal/gametest ./internal/mcp
  ./internal/i18n` passes.
