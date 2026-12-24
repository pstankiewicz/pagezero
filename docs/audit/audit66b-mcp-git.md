# Audit 66B: MCP screen, keys, READY, listing and game tests; Git leftovers; line commands

Branch `f169-audit66b` from `f28-int` (`653a6b0f`, "Merge f168-movelines").
Read-only audit. Probes were temporary tests (`zz_probe66b_test.go` in
`internal/mcp`, `internal/gitrepo` and `internal/editor/view`, and
`zz_probe66b_real_test.go` in `internal/mcp`, which ran against a real x64sc
with `-sounddev dummy` through the existing `realRig`). Each probe ran alone
with `-run`, and all were deleted before this commit. No GUI was started,
`tools/verify` was not run, and the full `./internal/ui` suite was not run.
Every VICE the probes started was ended by the rig (no x64sc was left
running).

Classes: B = bug (data loss, a wrong result, a crash), P = problem (a UX
rule break, a misleading message, a gap that will bite), R = remark.

Totals: 2 B, 4 P, 6 R.

## Bugs

### R66B-B1: `listing` turns a RETURN inside a string into a separate BASIC line, with a made-up line number

`internal/lang/basic/detokenize.go:157` (`appendListed`: `case b == '\r':
return append(out, '\n')`), `internal/mcp/listing.go:51-70`
(`parseListing` splits the text at every `\n`).

The detokeniser follows petcat here: a `$0D` byte inside a line, which a
string may hold (`print "a{return}b"`, a common way to print two lines with
one PRINT), is written as a real line break. `parseListing` then splits at
that break. The tail of the line becomes a line of its own. If the tail
starts with digits, those digits become its line number. If it does not, the
tail is dropped without a word. Probe: `10 print "ab{return}20 cd"` tokenized
as the build does it, then `DetokenizeAuto` and `parseListing`, gives:

- `{Number:10 Text:print "ab ListLength:12}`
- `{Number:20 Text:cd" ListLength:6}`: line 20 does not exist in the program.

The listing, the LIST lengths and `over_screen_line` are wrong for that line.
An agent that uses the listing to find a line (the tool exists for that) is
pointed at a line that is not there. `stale` also fires (see P3), because the
compiler's text has `{return}`.

Fix: keep petcat's output for the CLI and the editor, but give the listing
tool a mode in which a `$0D` inside quotes is written as `{return}` (it is a
control code inside quotes) and outside quotes as `{$0d}`. For example, add
`DetokenizeOpts{CRAsName bool}`, or let `appendListed` take a flag. Another
way is to detokenise line by line from the PRG, so no line can be split.
Regression test: a PRG with `$0D` inside a string gives exactly one listing
line with the right length.

### R66B-B2: `screen` with `png` on a VIC-20 writes the picture in the C64's colours

`internal/mcp/screen.go:353-372` (`writeScreenshot` always builds the
palette from `screen.Pepto`).

VICE's display grab gives palette indices. On xvic those are VIC-I colours,
and from index 8 on they are not the VIC-II's: 9 light orange, 10 pink,
11 light cyan, 12 light purple, 13 light green, 14 light blue and 15 light
yellow come out as brown, light red, dark grey, grey, light green, light blue
and light grey. A VIC-20 screen with a light cyan or a pink background, for
example, gets the wrong colours in the PNG, so the agent "sees" another
picture. The IDE knows this: `internal/ui/animcapture.go:106-108`
(`animMachine`) does not offer the animation capture on the VIC-20 for this
very reason. The tool description and manual section 3.5 promise "a picture
of the display" for both machines.

Fix: pick the palette by machine (a VIC-20 table next to `screen.Pepto`, with
the VIC-I colours VICE uses), or refuse `png` on the VIC-20 with a message
until there is a table. Test: `writeScreenshot` for `vic20` uses index 11 as
light cyan, not dark grey.

## Problems

### R66B-P1: the stop at READY can never be turned off: every later `wait_stop` and every later run settles at READY

`internal/mcp/ready.go:44-70` (`armReady` sets `s.readyAt` and a breakpoint
at `$A84B`), `:77-83` (`settleReady` acts whenever `readyAt.end != 0`),
`internal/mcp/debug.go:494` (`wait_stop` calls `settleReady` whether
`until_ready` was asked for or not). Nothing clears `readyAt` or removes the
breakpoint: not `stop`, not a new `run` without `stop_at_ready`, not
`wait_stop` without `until_ready`.

Real VICE probe: `run {stop_at_ready: true}` of `10 print "hi" / 20 print
1/0`, then `wait_stop`, gives `reason: BASIC ready, ended: error, pc $A480`
as documented. Then `stop` and `run {}` (no `stop_at_ready`) and `wait_stop`
give the same `reason: BASIC ready, pc $A480`. They should give the plain
BASIC error stop (`reason` BASIC error at the error handler). A program's
`END` also keeps stopping at the `$A84B` breakpoint in every later run. The
manual and the tool texts present the feature as asked for per call ("`run`
with `stop_at_ready` true, or `wait_stop` with `until_ready` true"), so an
agent cannot get the old behaviour back except by `clear_breakpoint`
`$A84B`, which it has no way to know about. `armReady` also replaces the
condition of a breakpoint the agent set at `$A84B` itself, without a word
(`ready.go:63-65`).

Fix: make the stop at READY per run. Remember in `run` whether it was asked
for. On `run` without `stop_at_ready`, and on `stop`, remove the breakpoint
`armReady` added (only if it added it; keep a breakpoint the agent had there
and put its condition back) and zero `readyAt`. In `wait_stop`, settle only
when `until_ready` is true or the current run was started with
`stop_at_ready`. Test with the fake rig: `run stop_at_ready`, `stop`, `run`,
and an END stop then comes back as a plain breakpoint stop, not as `BASIC
ready`.

### R66B-P2: `stop_at_ready` and `until_ready` promise the VIC-20, but a VIC-20 BASIC program cannot be run under the debugger

`internal/mcp/debug.go:126` and `:452` (tool texts: "BASIC V2 programs on
the C64 and VIC-20"), `internal/mcp/ready.go:19-35` (`$C84B`/`$C480` hooks),
`docs/manual.md` section 3.5 ("stops a BASIC V2 program on the C64 or the
VIC-20"), against `internal/ide/controller.go:952-967`. For any machine that
is not a C64, `Debug` together with a BASIC result gives `KindC64Only` /
`C64OnlyBasicDebug`, and `internal/ide/vic20_test.go:58` asserts it.
`stop_at_ready` needs `debug` (`debug.go:136-138`), so on a VIC-20 project
`run {stop_at_ready: true}` always ends with `started: false` and the
message "BASIC programs are debugged on the C64 only". `wait_stop
{until_ready}` always gives "There is no debug session". Even if the
controller allowed it, the run time error half could not work on the VIC-20:
the debugger's BASIC error hook is the C64's `$A437`
(`internal/debugger/points.go:125`, used by `basic.go:182`), which is not
BASIC ROM on a VIC-20.

Fix: either drop the VIC-20 from the tool texts, the manual and
`readyHooksFor` (simplest; `stop_at_ready` then says "C64 only"), or make it
work. That means a VIC-20 BASIC debug path in the controller, with the
`$C437` error hook and the `$C7D8` line hook picked by machine in the
debugger. That is a larger change and needs the owner's decision.

### R66B-P3: `listing` says `stale` ("the sources changed since the build") for sources that did not change

`internal/mcp/listing.go:218` compares the compiler's text with the
detokenised PRG text, as strings. The two spell the same bytes in different
ways, so the comparison fails on unchanged sources. Probe (compile, tokenize
as the build does, detokenise, compare as the tool does):

- `print "{white}hi{clr}"`: the compiler keeps `{white}`, the PRG lists as
  `{wht}`.
- `print "{CLR}"`: upper case name against `{clr}`.
- `a=1:rem {rvon}`: the tokenizer stores `[rvon]` text in a REM, which lists
  as `[rvon]`.
- any `{return}` inside a string (see B1).

`{white}` and capitalised names are common in real programs. The agent gets
a false warning that the line map may not match, and may rebuild in a loop.

Fix: compare bytes, not text. Tokenize `res.Text` with the target's load
address and dialect (as the build does) and compare the result with the PRG
bytes. Or compare the `LineInfo` numbers and lengths. Test: the four sources
above give no `stale`.

### R66B-P4: a cancelled or timed-out Clone leaves a half-made folder, and the next Clone refuses it ("the folder exists already")

`internal/gitrepo/ops.go:288-309` (`Clone`), `internal/gitrepo/proc_unix.go:15-24`
(cancel = `SIGKILL` to the process group). The Windows path kills the
process too.

`git clone` removes its half-made target folder in its own signal and exit
handlers, so it does this on SIGINT/SIGTERM or on a normal failure, but not
on SIGKILL. When the user cancels the clone in the Git progress, or
`CloneTimeout` passes, the process group gets SIGKILL and
`<parent>/<name>/.git` stays behind with a partial repository. Clone again
into the same parent gives "the folder exists already" (`ops.go:301-303`).
The user has to find and delete the folder by hand. That breaks
ux-principles 4 ("safe by default"), and the message does not say that the
folder is the remains of the cancelled clone.

Fix: `Clone` already knows that `dest` did not exist before (the `Lstat` at
`ops.go:301`). When `Run` returns an error and `dest` now exists, remove it
(`os.RemoveAll(dest)`, after checking with `Lstat` that it is a folder and
not a link). Test: a clone of a `file://` repository with a context
cancelled at once leaves no `dest`.

## Remarks

### R66B-R1: `type` can lose one key in a two-instruction window of the KERNAL's buffer shift

`internal/mcp/keys.go:99-123` (`feedKeys`). The KERNAL's GETIN (`LP2` at
`$E5B4` on the C64) shifts the buffer down in a loop that compares with `$C6`
and then does `DEC $C6`. If the monitor halts the CPU after the loop's last
`CPX $C6` and before `DEC $C6`, `feedKeys` writes the new keys from
`$0277+$C6` (one slot too far: the shift has already freed slot `$C6-1`) and
sets `$C6` to `n+k`. The `DEC` then leaves a stale byte in slot `n-1` and
drops the last new key. The window is two instructions per key read, so this
is rare. Fix: read PC in the halted callback (`heldCPU.PC`; the plain-run
`monHalted` has none) and retry in the next round when PC is inside
the C64 routine (and the VIC-20's copy of it), or feed only when `$C6 == 0`.

### R66B-R2: VIC-20 reversed ROM character sets are reported as RAM

`internal/mcp/screen.go:100-110`. `$9005` low nibble 1 and 3 are the ROM's
reversed sets at `$8400` and `$8C00`, but the code reports them as `ram
$8400` and `ram $8C00`. Nibble 3, the lower case set, is also read with the
upper case glyphs. Fix: `case 1:` gives `rom upper (reversed)`, `case 3:`
gives `rom lower (reversed)` with `lower = true`.

### R66B-R3: `png` accepts `BUILD/x.png` on a case-sensitive file system

`internal/mcp/screen.go:339` checks the prefix in lower case. On Linux,
`BUILD/` is another folder than `build/`, so the picture lands outside the
build folder the manual names (still inside the project, so this is no
escape). Fix: compare case-sensitively where `project.FoldCase()` is false.

### R66B-R4: Clone does not trim the typed address

`internal/ui/gitpanel.go:1280-1285`. A pasted address with a trailing space
or newline is refused with "the address has a space…", although Rename and
New branch trim their input (R64B-R1). Fix: `url = strings.TrimSpace(url)`
before `ValidURL`.

### R66B-R5: Rename to the same name does nothing and says nothing

`internal/ui/gitpanel_ops.go:22-24` returns without a status. This is
ux-principles 3.1 (feedback for every action). Fix: a status line ("The
name did not change"), or treat it as Cancel and say so.

### R66B-R6: game_test has no time limit of its own

`internal/mcp/gametests.go:150-160` runs up to 200 files one after another,
and only the call's context stops it, unlike `wait_stop`, `type` and
`wait_for_screen`, which take a timeout. An agent whose client sends no
cancel waits for all files. Fix: an overall deadline (for example 10
minutes), with the rows done so far and `timed_out: true`.

## Checked and found right

- READY detection on the C64 against a real x64sc: END, the run time error
  (`?DIVISION BY ZERO ERROR`, `basic_line` 20, `ready` true at `$A480`), and
  the existing real test's END at line 40. The `@cpu:$3a != $ff` condition,
  and `settleReady`'s wait bounded at 10 s.
- `screen`: the C64 layout from `$DD00`/`$D018` (ROM character set only in
  banks 0 and 2 at `$1000`/`$1800`), the VIC-20 address math (`$9005` bits
  4-7, `$9002` bit 7, inverted A13), the colour RAM at `$9400`/`$9600`, and
  the screen code to glyph table (upper and lower sets, shifted space).
- `type`: `{}`, unknown names, `{$100}`, `{60000 down}` and `{999 x}` are
  refused before anything is allocated (`ParseControlCode` caps the repeat).
  The 1024-byte and 512-key caps hold. The `$0277`/`$C6`/`$0289` addresses
  are the same on the VIC-20.
- Concurrency: tools run one at a time behind `s.sem`, and only `stop` and
  `pause` run beside them. They bump `intr`, which `type`, `wait_for_screen`,
  `run` and `wait_stop` check. `WithHalted` after a `stop` gives
  `ErrNoSession` or a monitor error, never a hang (`callTimeout`). No
  goroutine is started by the new tools. Checkpoints come only from the
  breakpoint list (P1 aside) and from `RunToAddr`'s temporary checkpoint.
- Paths: `png`, the game test files, their `snapshot` and the PRG go through
  `projectPath` (`project.Resolve` resolves links), and `png` also through
  `checkWritableReal`.
- Detokeniser: quotes, REM, `$FF` (pi), `$CC`-`$FE` and tokens inside
  quotes. Links are not followed, so a cyclic or corrupt chain cannot loop,
  and a truncated PRG gives the lines so far plus a warning.
- `#pack`: `#pack`, `#pack off`, `#pack on ' comment`, `#pack off:x` and
  the restore of the includer's setting at the end of an included file.
- Line staging: a random probe (80 repositories) staged and unstaged random
  line ranges with `PatchRange` and `ApplyPatch`, and compared the index with
  an independent model of the picked lines. Every case was exact.
- Branch rename, branch from a branch, remote or tag (full refs), check out
  a tag (`switch --detach refs/tags/…`, confirmation with Cancel as the
  default), and their English and Polish texts.
- Move Line Up/Down and Duplicate Line Up/Down: a random probe (3000 cases,
  1-7 lines with and without a final newline, 1-3 carets or selections). Move
  keeps the lines as a permutation, Duplicate only adds lines, every
  selection stays in range, and one Undo restores the text and the
  selections exactly. Selections that end at column 0 of the next line move
  with their block.
- `markStash` holds its document weakly, and a closed document
  (`unEdit == nil`) gets nothing back.

## Not covered

- The Git menus at 600 dp and at 200 % scale were not measured (no GUI). Only
  the strings were read. The existing `gitpanel_narrow_test.go` was not run.
- Clone and Init from the UI end to end, the submodule add and remove UI
  flows, and `removeModuleDir` with nested submodule names (`a` and `a/b`)
  were read but not probed.
- Undo of markers after a document is closed and reopened with the same
  buffer (does a reopened document get its stashes back?), and the size
  accounting of `markStash` under the undo limit.
- `#pack` together with PROC, FUNCTION and `asm` blocks, and the line map it
  gives in `listing`.
- `game_test` against a real VICE beyond the existing real test (snapshots,
  many files, cancel in the middle).
- The detokeniser for BASIC 3.5 and 7.0 and for the dialects in `listing`.
