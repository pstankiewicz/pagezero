# Audit 77: regression check of the three merges after 1.10.5

Branch `f28-int` at `902759f1`, main checkout, read only.
Scope: `git diff 0c80f552..902759f1` (`0c80f552` is "Merge f248-v1105:
version 1.10.5"; 34 files, about 1540 lines added). The merges of
`git log --first-parent 0c80f552..902759f1`:

- f250-datapreload: preload items that are only data, `{address, bytes}`, in
  the target `preload` key (`project.PreloadItem`,
  `internal/project/preload.go`) and in MCP `run` `preload`
  (`internal/mcp/preload.go`); `preload.FromData`/`ParseBytes`;
  `ide.PreloadSpec.Data`;
- f249-sbdefines: a profile or call define with no `const` becomes an
  implicit numeric const in structured BASIC (`implicitConsts`,
  `checkImplicit`, `sb_define_clash`, `internal/lang/sbasic/compile.go`);
- f251-typein: MCP `read_memory` `path` (a `.bin` under `build/`,
  `buildArgPath`) and the new MCP tool `type_in_check`
  (`internal/mcp/typein.go`).

This is a regression-only check, not a fresh sweep. Findings not reproduced
are marked PLAUSIBLE.

Verdict: **not ready: two blockers (B1, B2) and five should-fix bugs.**
`type_in_check` gives wrong answers on its main use: the target's own
listing types every shifted letter (PETSCII $C1-$DA, the graphics of
upper case mode and the capitals of lower case mode) as the unshifted key,
so each such line is reported as a mismatch although a person types it right
(B1, reproduced on a real VICE). Structured BASIC implicit consts silently
replace SUB parameters, DEF FN names and parameters, undimensioned array
reads and `INPUT#` targets, so a profile define can change what a program
does with no message (B2, reproduced). The should-fix bugs:
`type_in_check` refuses the whole check for 53 PETSCII codes that the
target's own listing contains (P1), an 80-character line is reported as
`missing` instead of `too_long` (P2, real VICE), dialect targets are typed as
BASIC V2 (P3); a profile define now breaks the build of a structured BASIC
target that uses the name as a variable, which built in 1.10.5 (P4);
`read_memory` keeps `readOnly: true` while it now writes files (P5). Fifteen
remarks. Targeted tests pass, VICE was left running by none of the probes.

How the probes worked: an exported copy of `902759f1` (`git archive`) in a
scratch folder, with temporary tests there; nothing in the repository was
changed except this file. No GUI. Real VICE (Homebrew `x64sc` on PATH, not
the one in /Applications) only through `realRig` (`-sounddev dummy`) for
`type_in_check`: `TestRealTypeInCheck` and three scratch probes; `pgrep`
after each run found no `x64sc` left.

Tests run (`-count=1`, main checkout): `internal/preload`,
`internal/project`, `internal/lang/sbasic`, `internal/basiccost`,
`internal/preview`, `internal/i18n`,
`-race internal/mcp -run 'Preload|TypeIn|ReadMemory|Define|Untrusted|ParseBasic|ParseType|ParseLine|Compare'`,
`-race internal/ide -run Preload`,
`internal/ui -run 'Prj|Preload|Diag|Locale|I18n|Message|Key'`: all ok.
`PAGEZERO_VICE_TESTS=1` `TestRealTypeInCheck` (scratch copy): ok. `go vet`
(host and `GOOS=windows`) of `internal/mcp`, `internal/project`,
`internal/preload`, `internal/ide` (and host `internal/lang/sbasic`): clean.
`gofmt -l internal/`: clean.

## Checks that passed

- `project.Target.Preload` is `[]PreloadItem` now. Every user was checked:
  `ide.PreloadSpecs` (the only reader of the field outside `project`), the
  project check in `parse` (target items still go through the old
  unknown-target and not-a-PRG checks, data items through
  `checkPreloadItem`), and the tests. The field is never written back to TOML
  (`ide/workspace.go` and `ide/defaultproject.go` encode their own small
  structs) and not exposed through `project_info`. Old projects with a list
  of strings load unchanged (`TestPreloadKey`); `UnmarshalTOML` never fails,
  so a wrong entry is a keyed problem, not a syntax error, and BurntSushi
  does not report the table keys as unknown.
- Data items follow the rules of the other blocks: `FromData` refuses
  address outside 0..65535, past $FFFF and the I/O area, `Check` counts them
  in the 8 blocks and the 128 KiB and checks overlaps with the program and
  other blocks; `ParseBytes` is one pass, caps at 4096 bytes before it
  appends, clips the bad token in the message, takes tabs and CRLF.
  `ResolvePreload` refuses an item with two kinds. The MCP side refuses
  address without bytes and the other way round; `attach_preload` refuses
  data items like the rest. EN and PL strings for every new key, with
  `preloadMessage` and `prjMessage` cases.
- `read_memory` `path`: `buildArgPath` (inside the project, `build/` prefix,
  `.bin`, `checkWritableReal`) before the read, then `writeProjectText`
  (`checkWritable`, links, `pagezero.toml`, folder, `overwrite`,
  `MkdirAll` and `projectPath` again, `writeAtomic`). The test covers
  `..`, other folders, `.git`, other extensions. The tool runs only with a
  trusted folder (`s.session()` calls `s.trust()`).
- Implicit consts, the parts that work: names are folded to lower case in
  `Compile` before `implicitConsts`, so `DEBUG` and `debug` are one name; an
  override wins over a profile define; a declared `const` is replaced as
  before; an unused profile define leaves nothing behind and an unused
  override is `sb_define_unknown`; plain assignment, `LET`, after
  `THEN`/`ELSE`/`:`, `FOR`, `NEXT`, `DIM`, `READ`, `INPUT`, `GET`, `GET#`,
  `LOCAL`, labels, SUB/PROC/FUNCTION names and PROC/FUNCTION parameters are
  reported (probed 27 forms). `basiccost.Source` and the preview get the
  profile defines (tests added in the merge), and the MCP `listing` second
  compile gets `defs` and `over`. Neither the preview nor the IDE cost gutter
  memoises by source only, so there is no cache key that misses the defines.
- `type_in_check` lifecycle: refused without a trusted folder (in
  `TestUntrustedRefusesEverythingElse`) and while the controller is busy or
  VICE runs; one VICE through `GameTestEnv` (so the tests' `-sounddev dummy`
  launcher applies, sound off otherwise with `+sound`); `defer sess.Stop()`
  right after a good launch covers every error, timeout, cancel and a
  recovered panic. Probed on a real VICE: a normal check, a 10 s timeout with
  the emulator stuck in a running program: the answer is the timeout message
  and no `x64sc` is left. The keyboard buffer is written while the CPU is
  held (every monitor command stops it until `Resume`): count, size, bytes at
  `$0277+n`, new count, then resume, so no key is lost or doubled; `$0289`
  out of range falls back to 10. `parseBasicLines` checks links forward and
  inside the data, the closing zero, rising numbers and a line cap; the
  memory read is capped below $A000 and read in 4 KiB parts with the length
  checked. `file` goes through `projectPath` (backslashes, `..`, links) and
  `ReadCapped` (1 MiB); CRLF is fine.
- CLAUDE.md: no regex, no listener (VICE's monitor port is the existing
  127.0.0.1 one), no ROM data; the new UI strings are in `en.toml` and
  `pl.toml` and the `.z` files changed with them.

## Blockers

### R77-B1: `type_in_check` types shifted letters as unshifted, so the target's own listing reports false mismatches

`internal/mcp/typein.go:328` (the own listing is `prginfo.ExportText`,
petcat style: an upper case ASCII letter is a shifted PETSCII letter) and
`:356` (`petsciiKeys`, the key syntax of `type`, `internal/mcp/keys.go:76-81`:
"letters of either case are the unshifted letter keys").

The detokenizer writes PETSCII $C1-$DA as `A`-`Z` and $41-$5A as `a`-`z`;
`petsciiKeys` turns both into $41-$5A. Scenario: any type-in with PETSCII
graphics typed with SHIFT in upper case mode, or with capitals in lower case
mode, for example `30 print "Hello"` (stored `c8 45 4c 4c 4f`). The tool
types `48 45 4c 4c 4f`, BASIC stores that, and the answer is
`mismatch_count: 1`, `ok: false` for a line a person types correctly.

Reproduced on a real VICE (scratch `realRig`, `src/a.bas` with
`30 print "Hello"`): `mismatches: [{line: 30, expected: 992022c8454c4c4f22,
got: 99202248454c4c4f22}]`. Over all 255 PETSCII codes inside quotes, the 26
shifted letters come back as the wrong key.

The `file` route has the same hole: the manual and the tool description
suggest `export_listing` with `case upper`, which upper-cases shifted and
unshifted letters alike, so the shift is lost before typing.

Fix: do not reuse the `type` key syntax for listings. For the target's own
listing, make the keys from the PRG bytes directly (the LIST form in
PETSCII: tokens expanded to their keyword bytes, every other byte as it is),
so nothing goes through text. For `file`, read the text with the BASIC
source rules the tokenizer already has for `.bas` (lower case unshifted,
upper case shifted, `{CBM-x}`, `{SHIFT-x}`, `~`, `\`); this changes what a
`case upper` file means, see "Needs the owner's decision". Test: a line with
a shifted letter and one with a CBM graphic in the real-VICE test, and a
unit test that the keys of the own listing equal the stored bytes for all
codes 1-255 except `"` and $0D.

### R77-B2: an implicit const silently replaces SUB parameters, DEF FN names and parameters, array reads and INPUT# targets

`internal/lang/sbasic/compile.go:444-517` (`checkImplicit` knows only the
statement heads `dim`, `read`, `input`, `get`, `local`, `next`, `for` and an
assignment at the start of a statement), `internal/lang/sbasic/proc.go:80-84`
(`checkLocals` skips SUB parameters).

The manual (3.5, line 670; 8.1, line 3340) and the CHANGELOG promise an
error when the program uses the name as a variable or an array. These uses
compile without any problem and give a different program (scratch copy,
`Defines {"x": 7}`):

- `sub show(x)` / `print x` / `show(5)` gives `20 print 7:return` and
  `30 x=5:gosub 20`: the SUB prints 7, not 5;
- `def fn f(x) = x * 2` gives `def fn f(7)=14` and `def fn x(y) = ...`
  gives `def fn 7(y)=...` (?SYNTAX ERROR at run time);
- `print x(1)` (an array used without DIM, legal BASIC) gives `print 7(1)`;
- `input#1, x` gives `input#1,7` (the head is the keyword `input#`, not
  `input`).

Scenario: a project whose profiles carry defines for its assembler part,
`[profiles.release] defines = { LEVEL = 3 }`, and a structured BASIC target
with `sub start(level)`. Until 1.10.5 the define was ignored there; now the
release build prints 3 for every call with no message. The same holds for an
MCP call `defines`.

The SUB parameter case also exists for an explicit `const` (older), but a
user wrote both names then; with implicit consts a define from a shared
profile reaches names the author of the BASIC program never chose.

Fix: decide "used as a variable" from what the compiler already knows
instead of a second statement scanner: the `assigned` set of
`names.go:assignStatement` (which knows `input#`), every SUB, PROC and
FUNCTION parameter, DEF FN names and parameters, and any name followed by
`(` (an array). Make any of these a clash, and keep the implicit const only
for names that are read and never bound. Test: the four forms above, each
with `Defines` and with `Overrides`.

## Should fix

### R77-P1: `type_in_check` refuses the whole check for 53 PETSCII codes its own listing contains

`internal/mcp/typein.go:356-359` (one line that `petsciiKeys` cannot read
fails the call), `internal/mcp/keys.go:79-89`, `:63-66`; `:330`
(`parseTypeText` of a listing with a $0D in a string).

The export writes names that `petsciiKeys` does not know: every
`{CBM-x}` graphic ($A1-$BF, $DC, $DF), `{SHIFT-POUND}`, `{SHIFT-@}`,
`{SHIFT-*}`, `{SHIFT-+}`, `{SHIFT--}`, `{CTRL-x}` for 15 control codes,
`\` for the pound sign $5C and `~` for pi ($FF, also the pi token outside
quotes). Probed: `10 a=~*2` (pi) gives "Line 10 cannot be typed: the
character '~' at 6 has no C64 key", a CBM graphic gives "{CBM-T}: unknown
control code". So a program with one pound sign, one pi or one C= graphic
cannot be checked at all. A $0D inside a string is written as a real line
break and the call fails with "text line 2 does not start with a BASIC line
number".

Fix: part of the B1 fix (keys from the PRG bytes, or the `.bas` text rules).
Until then, a line that cannot be typed should be reported in its own list
(`not_typed` with the reason) instead of failing the call. Test: one line
each with `~`, `\` and `{CBM-T}`.

### R77-P2: an 80-character line is not entered, and is reported as `missing` instead of `too_long`

`internal/mcp/typein.go:30` (`typeInLogicalLine = 80`) and `:360`
(`len(k) > typeInLogicalLine`); manual line 930 ("lines of more than 80
characters"), CHANGELOG ("over 80 characters"), the tool description.

When the 80th character is typed, the screen editor moves the cursor to the
next screen line, which is a new logical line, and RETURN enters that empty
line. Reproduced on a real VICE with `10 print "xxx..."` of exactly 80
characters: `missing: [10]`, `too_long_count: 0`; a 79-character line
enters. A person typing the listing meets the same wall, so the line is a
real problem, but the tool files it under the wrong name and the docs give
the wrong limit.

Fix: `len(k) >= typeInLogicalLine` (79 is the most that enters with RETURN
at the end), and "80 characters or more" in the manual, CHANGELOG and
description. Test: 79 and 80 characters in the real-VICE test.

### R77-P3: `type_in_check` types a BASIC extension program as BASIC V2 into a plain C64

`internal/mcp/typein.go:297-329` (only `IsC64` is checked;
`info.Listings[0]` is the V2 listing).

A C64 target with `dialect = "simons"`, `"tsb"` or `"tsbneo"` passes the
check. The tool types the V2 rendering of the extension tokens into a C64
without the extension, so every line with an extension keyword is a
mismatch (or a key error from P1). By code reading. Fix: refuse a target
whose dialect is not BASIC V2 ("type_in_check types into a plain C64; this
target is Simon's BASIC"), or later start the extension first. Test: a
`dialect = "simons"` target is refused.

### R77-P4: a profile define now breaks a structured BASIC target that uses the name as a variable

`internal/lang/sbasic/compile.go:444-517` (`checkImplicit` reports
`sb_define_clash` for `Defines` as well as `Overrides`); manual 8.1 (line
3335-3341).

Profiles apply to every target of the project, and their defines are mostly
for assembler and C. Until 1.10.5 a profile define with no `const` was
ignored in structured BASIC. Now a structured BASIC target that assigns a
variable, loops, has a label or a procedure of the same name fails to build.
Scenario: `[profiles.debug] defines = { DEBUG = 1 }` for the assembler
target and, in the BASIC menu program, `debug = 0` or `proc debug()`: after
the update the BASIC target no longer builds, and the only way out is to
rename the variable or split the profiles. Confirmed by the merge's own test
(`TestDefineClashes`, the `Defines` half).

Fix (needs the owner's decision): for profile `Defines`, a clash leaves the
name alone (no implicit const, at most a warning "the define X is not used
here: the program has a variable X"); keep the error for call `Overrides`,
which name the target. With B2 fixed this keeps the old behaviour for every
program that binds the name.

### R77-P5: `read_memory` is still marked read only although it now writes files

`internal/mcp/debug.go:590` (`readOnly: true`).

With `path` the tool creates a file under `build/` and, with `overwrite`,
replaces one. `screen` got `readOnly: false` for its `png` for this reason.
A client that approves read-only tools without asking lets an agent write
and replace files without a prompt. Fix: `readOnly: false` (and not
destructive), as `screen`. Test: the annotation in the tool list test.

## Remarks

- R77-R1: the LSP server (`internal/lspserver/diag.go:166`), the hover and
  completion analysis (`internal/langedit/basic.go:102`) and the code
  assistant (`internal/lang/sbasic/assist.go:85`, called from
  `internal/ui/assist.go:165`) compile without defines. With implicit consts
  a program built with `if debug then` shows "debug is read before it gets a
  value" in an external editor and the assistant treats `debug` as a
  variable, while the build and the preview do not. Fix: pass the default
  profile's defines where a project is known.
- R77-R2: a typed line that holds $0D or $8D (`{return}`, `{sret}`, from a
  `file` or a $0D in a string) is cut there and the rest runs in direct mode.
  Probed: a `file` line `20 print {return}run` runs the program typed so
  far, the end marker never comes, and the answer is "ran out of time ... Pick
  fewer lines", which points the wrong way; a tail of `poke828,1` would end
  the wait early and give a short report. Fix: report such lines as not
  typed (with P1's list) instead of typing them.
- R77-R3: `stop` does not end a running `type_in_check` (it does not look at
  `s.intr`, unlike `wait_stop`, `type` and `basic_cost`), so a 600 s check
  can only be cancelled by the client. A controller session that is stopped
  at a breakpoint shows as `Running`, so it is refused at once; another
  emulator in the process slot is found only after 5 s of retries. Fix:
  watch `s.intr` in `typeInto`'s waits.
- R77-R4: a `file` with the same line number twice types both (BASIC keeps
  the last) and counts the line twice in `lines_checked` and in `matched`
  or `mismatch_count`. Fix: keep the last text per number, or report the
  repeat.
- R77-R5: empty lists are JSON `null` (`missing`, `too_long`,
  `not_in_build`, `extra`, `mismatches`; `internal/mcp/typein.go:400-410`),
  while the manual calls them lists. Fix: make them `[]`.
- R77-R6: a `file` saved with a UTF-8 byte order mark (Windows Notepad)
  fails on its first line ("does not start with a BASIC line number").
  Fix: drop a leading `EF BB BF` in `parseTypeText`.
- R77-R7: a data block is named `"bytes at $CF2D"` (`internal/preload/preload.go:165`),
  and that English text is an argument of the localized `preload_past`,
  `preload_io`, `preload_overlap` and `preload_overlap_main` messages, so
  the Polish UI says "Preload bytes at $CF00 (...) nachodzi na ...". Fix: name
  the block by its address only, or give data blocks their own keys.
- R77-R8: MCP `preload` `address` is a JSON integer only
  (`internal/mcp/preload.go:18`), while every other address argument
  (`read_memory`, `write_memory`, breakpoints) also takes `"$CF2D"`; and
  `bytes` refuses `"4632"`, which `write_memory` takes as one group. Fix:
  use the `addr` type, and say in the schema that each byte is separate.
- R77-R9: a TOML address beyond int32 is stored as -1, so the problem says
  "The preload address -1 is outside 0 to 65535"
  (`internal/project/preload.go:37-40`). Fix: keep the int64 for the
  message.
- R77-R10: the CHANGELOG line of `type_in_check` leaves out `not_in_build`
  and says "over 80 characters" (see P2); the description says the listing
  file uses "forward slashes", while backslashes work.
- R77-R11: `read_memory` with `path` opens the workspace (`s.open("")`,
  `internal/mcp/debug.go:620`) only to learn the project root, so it fails
  while `pagezero.toml` has a problem even though the session runs. Fix: use
  the server's project root.
- R77-R12: a data item may write anywhere below $D000 and above $DFFF,
  including $0001 (the processor port: the banking changes before RUN),
  $C6/$0277 (the keyboard buffer that `startPreloaded` uses to type `RUN`)
  and $2D/$2E (the pointer the load check reads). This held for PRG files
  before, but one line in `pagezero.toml` now does it. Fix (later): refuse
  $0000-$0001 and warn for $0002-$03FF, or document it.
- R77-R13: there is no test of `type_in_check` without a real VICE: the
  refusal while a program runs, the C64-only and non-BASIC refusals, the
  cleanup on a monitor error and on the timeout (a fake `binmon` client
  would do). The real-VICE test covers neither shifted letters (B1) nor the
  80-character edge (P2).
- R77-R14: PLAUSIBLE. When the MCP input ends during a check, `Serve`
  cancels the calls and waits `cancelWait` (2 s), but `Stop` may take up to
  `StopTimeout` (10 s); if the process exits first, the check's VICE outlives
  it until `ReapOrphans` at the next launch. The same holds for `game_test`.
- R77-R15: one cause, two errors: `var const x = 1` with a define `x` gives
  `sb_const_again` and `sb_define_clash`; `local x` gives `sb_local_clash`
  and `sb_define_clash`. Fix: skip the second when the first is reported.

Outside the scope, seen while probing: a UTF-8 `£` in a `.bas` source is
stored as the two bytes `c2 a3` (the export then shows `B{CBM-T}`). This is
older than these merges and was not changed here.

## Needs the owner's decision

- B1, `file` convention: either a listing file follows the `.bas` source
  rules (lower case is unshifted, upper case is shifted, as `export_listing`
  writes by default), and then a `case upper` file means shifted letters;
  or a file with no lower case letter outside `{...}` is read as "upper
  case is unshifted" and any other file by the source rules. The first is
  simpler and matches the build; the second keeps today's documented
  `case upper` route.
- P4: whether a profile define that clashes with a BASIC variable is ignored
  (with a warning) or stays a build error.

## Order of work

1. R77-B1 with R77-P1 (keys from the PRG bytes, file rules), then R77-P2
   and R77-P3, with the real-VICE test extended.
2. R77-B2 (clashes from the compiler's own binding data), then R77-P4 after
   the owner's decision.
3. R77-P5.
4. Remarks when convenient; R77-R2, R77-R1 and R77-R3 first.
