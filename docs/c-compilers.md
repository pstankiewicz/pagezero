# C compilers

PageZero builds C with cc65, llvm-mos or oscar64. A target mixes C and
assembly sources where the compiler allows it, and the build gives a `.prg`,
the generated assembly, and a map between C lines and addresses that the
debugger uses for breakpoints.

## Settings and project

Programs come from the user's settings (`settings.toml`) or from `PATH`,
never from `pagezero.toml`:

```toml
[tools]
cc65 = "/opt/cc65/bin/cc65"          # also needs ca65 and ld65 (tools.ca65, tools.ld65) and the data directory (tools.cc65_home)
llvm_mos = "/opt/llvm-mos/bin/mos-c64-clang"
oscar64 = "/opt/oscar64/bin/oscar64"
default_compiler = "cc65"            # used when a target says compiler = "auto"
```

A project names a compiler by ID and asks for an optimisation level; it can
not pass flags:

```toml
[[targets]]
name = "game"
language = "c"                       # or auto, with a .c entry source
compiler = "cc65"                    # auto, cc65, oscar64, llvm-mos
optimize = "speed"                   # default, none, size, speed
include_dirs = ["inc"]               # project folders
sources = ["src/main.c", "src/irq.s"]

[profiles.debug]
defines = { DEBUG = 1 }              # -D for every compiler and for ca65
```

`auto` takes `tools.default_compiler`, else the first installed of cc65,
llvm-mos, oscar64. A lone `.c` file opened without a project builds as a
one-target project. The debug profile asks for debug information, release
does not.

## What each compiler runs

| | cc65 | llvm-mos | oscar64 |
| --- | --- | --- | --- |
| Steps | `cc65` per C file, `ca65` per generated and per assembly file, `ld65 -t c64` with `c64.lib` | one `mos-c64-clang` run on all sources, then `-S` per C file | one `oscar64` run on all sources |
| Assembly sources | yes, assembled by ca65 and linked in the order listed | yes, clang assembles `.s` | no (use inline assembly) |
| C++ | no | yes, `mos-c64-clang++` next to the C driver | yes (`.cpp`) |
| Generated assembly | `<out>.gen/<name>.s` | `<out>.gen/<name>.s` | `<out>.asm` (whole program, with source line references under `-g`) |
| Debug information | `<out>.dbg` (`ld65 --dbgfile`), `<out>.lbl` | `<out>.prg.elf` with DWARF | `<out>.dbj` (`-g`), `<out>.lbl`, `<out>.map` |
| Messages | `file(line): Error: text` | `file:line:col: error: text`, `ld.lld: error: ...` with `>>> referenced by file:line` | `file(line, col) : error 3002: text` |

`<out>` is the output path without `.prg`, for example `build/game`.

## What the debug information gives

`debuginfo.Info` is the same for every compiler: C lines to address ranges and
back (`AddrsOf`, `LineAt`, `LineRanges` for the whole table), functions,
global variables, and parameters and locals (`Locals`, `LocalsOf`), plus
labels. The generated assembly stays out of the line map, so a breakpoint on
a C line resolves to the code of that line.

## Verified and assumed

- cc65 (2.19 here): every step above was run for real, with C and assembly
  sources together. Messages, the debug file (C lines, functions, globals,
  locals from `csym` records), and a breakpoint on a C line stopping in
  x64sc (`PAGEZERO_VICE_TESTS=1 go test ./internal/ide -run RealDebugC`) are
  tested against the real tools.
- oscar64 1.32.273 and llvm-mos SDK 23.4.0: run for real, see "Verified with
  the real C compilers" below. What follows was first read from the sources
  and is kept as the description of the formats.
- oscar64: the command line, message format and `.dbj` layout were read from
  the compiler's source (`oscar64.cpp`, `Errors.cpp`, `Compiler.cpp`,
  `Linker.cpp`, release 1.32) and its manual. oscar64 writes file names without
  escaping, so a Windows `.dbj` is not valid JSON; the reader accepts raw
  backslashes. `-o=` paths are limited to 200 bytes in oscar64, so paths are
  given relative to the first source's folder. Not used: the `origins` list
  (inlined code) and the type table.
- llvm-mos: the driver name (`mos-c64-clang`), the clang and lld message
  formats and the ELF file kept next to the PRG (`<out>.prg.elf`, the loader
  also tries `<out>.elf`) are from the llvm-mos SDK documentation.
  The DWARF reader is tested on ELF files that `debuginfo/elftest` builds in
  the layout clang documents (DWARF 5, address size 2), and on the real files
  of the SDK (`internal/debuginfo/testdata/llvm_real`, address size 4). Not used: location
  lists and discontiguous functions. Of the locals only a frame offset
  (`DW_OP_fbreg`) or a fixed address (`DW_OP_addr`) is decoded; other
  location expressions leave the local without a position.

## Verified with the real C compilers (oscar64 and llvm-mos)

Run for real on macOS arm64 (2026-12-05): **oscar64 1.32.273** (tag `v1.32.273`,
commit 9408778, built from source with the system clang and `make -C make`) and
**llvm-mos SDK 23.4.0** (`llvm-mos-macos.tar.xz` from the GitHub release, SHA-256
`089afeff...f8b7c` matches the published digest; clang 24.0.0git), with VICE
x64sc and clangd 21. Opt-in tests (nothing of the compilers is committed):

```sh
export PAGEZERO_C_TOOLS=1 PAGEZERO_OSCAR64=/path/oscar64 PAGEZERO_LLVM_MOS=/path/mos-c64-clang
go test ./internal/build -run RealC -v                                          # build, debug info, line to code
PATH=/path/oscar-bin:/path/llvm-mos/bin:$PATH PAGEZERO_PREVIEW_TOOLS=1 go test ./internal/preview -run Real -v
PAGEZERO_CLANGD_TESTS=1 go test ./internal/lsp -run RealClangdWithOscar64 -v    # flags, diagnostics, completion
PAGEZERO_VICE_TESTS=1 go test ./internal/ide -run RealDebugC -v                 # breakpoint, step over/into/out
```

What matched the assumptions: the command lines, the artifacts (`.prg`, `.asm`,
`.lbl`, `.map`, `.dbj` of oscar64; `<out>.prg` and `<out>.prg.elf` of
llvm-mos), the oscar64 message format (`file(line, col) : error 3005: text`,
always with the absolute path, also `info 1003: Called from here`), the clang
messages (relative paths), the `.dbj` layout and the DWARF 5 line table.

What was wrong and is fixed:

- llvm-mos globals are `DW_OP_addrx` (an index into `.debug_addr`, with
  `DW_AT_addr_base`), not `DW_OP_addr`, so no global of a C program was found.
  The unit header has address size 4, not 2.
- lld names a place as `link.c:4 (/abs/dir/src/link.c:4)`: the first part is the
  base name only. The parenthesised full path is used now.
- oscar64 lists a function that was inlined everywhere with the range 0 to its
  size (`-O1` is the default level of PageZero's builds); it was taken for code
  at address 0. Functions the linker did not place (not in `memory`) are
  skipped now.
- oscar64 `lines` gives the inlined callee's line to the code of the call, so
  the line of the call had no code and a breakpoint on it did not resolve. The
  `origins` list is read now, below `lines` (priority 1), for the lines that
  `lines` does not have.
- clangd, oscar64: its headers use `VicMode` and `div_t` without the `enum` or
  `struct` tag, an error in C, so the files are given to clangd as C++
  (`-x c++ -std=gnu++17`, headers as `c++-header`).
- clangd, llvm-mos: `--query-driver` gives the include folders but not the
  macros; the SDK's headers stop at `This module may only be used when
  compiling for the C64!`. `-D__C64__=1 -D__mos6502__=1 -D__mos__=1` are added.
- The real preview test assumed the static function stays a function; llvm-mos
  inlines it, so the test accepts rows in `main`.

Facts to know:

- oscar64 `-o=name` without `.prg` gives `nameprg`, `namelbl` (the extension is
  replaced); PageZero always passes `.prg`.
- oscar64 locals at `-O0` are fixed addresses (`enter`/`leave` give the scope,
  class `static`); parameters are zero page registers (class `param`).
- llvm-mos locals are `DW_OP_fbreg` from the frame base `DW_OP_regx RS0`, the
  software stack pointer. `RS0` is DWARF register `0x30000` and lives in the
  zero-page pair `__rc0`/`__rc1` (`$02/$03`; the address is taken from the ELF
  symbol `__rc0`). The loader records it as `Local.FrameReg`, and the variables
  pane reads the register at the stop and shows the local at `RS0 + offset`
  (`internal/ide/inspect.go`). Verified in x64sc at `-O0` and `-O2`: a
  `volatile` local counts up from hit to hit (parameters: see below). A
  variable the compiler keeps in a register has no location in `-O2` code and
  no row; before the prologue of a function has run the value is the caller's.
- oscar64 stack locals and parameters (recursive functions, large frames): the
  debug file gives `base`, the zero-page pair that holds the software stack
  pointer (`$23` on the C64; `$25`, the frame pointer, in a function with a
  large frame), and the offset from it. The loader keeps both
  (`Local.FrameReg`, `Local.Offset`) and the first address of the function's
  first source line as `Function.Body` (the end of the prologue). A value is
  shown from `Body` on and not after the first write of the pointer behind it
  up to the next `RTS` (the epilogue); the function's code is read in full
  (`internal/ide/oscarframe.go`), and when it has data bytes or a write with
  no return after it nothing is shown. Checked in x64sc with a recursive
  function at every level (`TestRealOscar64StackLocals`, SP and FP frames).
- oscar64 parameters: the debug file names a zero-page cell for every
  parameter (`P0` = `$0D` and up), but the compiler does not always pass them
  there: a lone byte or word parameter can come in A (and X) with its cell never
  written, an unused parameter is left out of the file or has an untouched cell,
  and in non-leaf functions a call can reuse the cells. oscar64 documents no
  rule, so the function's code in memory tells (`internal/ide/cparams.go`): for
  the cells and the registers A, X and Y it finds what the code touches first
  (read or write, in address order), what it writes anywhere, and whether it
  calls anything. A value is shown only when: at the function's first
  instruction the code reads every byte of the parameter's cells before writing
  it (the caller stored it); further in, the code also never writes those cells
  and calls nothing; or the parameter is the only one whose cells are not read
  and the code reads exactly A (one byte) or A and X (two bytes) first, at the
  first instruction only (shown as `A` or `A,X` instead of an address). Anything
  else is a row "not available (passed in register)" (EN and PL). The rule is
  conservative: a parameter that is fine but cannot be proved is not shown.
  Checked against the real compiler by a generated program of 22 functions
  (`TestRealParams*`: char, int, long, pointer and struct parameters in
  different positions, used and unused, leaf and non-leaf, each called with
  known distinct values, stopped at every statement). Locals of main at `-O0`
  are fixed addresses and show when the stop is in their function.
- llvm-mos parameters and locals (`internal/debuginfo/dwarfloc.go`). At `-O0`
  they are `DW_OP_fbreg` slots (above). Optimized code (`-O2`, `-O3`) describes
  them with DWARF 5 location lists (`.debug_loclists`, `DW_FORM_loclistx`; a
  DWARF 4 `.debug_loc` is read too), single register locations, and
  `DW_AT_const_value` for parameters the compiler folded to a constant. The
  decoder understands `DW_OP_reg0..2` (the CPU registers A, X, Y),
  `DW_OP_regx` of the imaginary registers (`0x2000n` is RCn, `0x3000n` RSn =
  RC2n/RC2n+1, at the zero-page addresses of the ELF symbols `__rcN`),
  `fbreg`, `addr`, `addrx`, constants with `stack_value`, `implicit_value` and
  `piece`; a piece with no location is optimized out. Entry values,
  arithmetic, dereferences, bit pieces and other registers make that range "not
  available": never a guess. The Variables pane evaluates the range that covers
  the stop's address: registers from the CPU, imaginary registers and memory
  from the machine. A variable with a location list but no covering range, or
  with bytes that have no location (llvm-mos locates only the low byte of an
  `unsigned` that is known to fit), shows "not available" (EN and PL).
  Real findings that shaped the rules: a register value in a function that calls
  anything is only right at the first instruction (the lists keep a value in Y
  or in RC4 across a call that clobbers it), and a single whole-function register
  location likewise. At `-O0` the arguments are stored into their stack slots
  by the function's own code, a 4-byte one byte by byte after the line table's
  `prologue_end`, and the location lists do not say when that is done. So the
  code is read (`Debug.frameReadiness`): the frame register (`RS0`) is set up
  after its first write, and the arguments are in their slots after as many
  `STA (zp),Y` stores as the parameters have bytes, counted from the start up
  to the first branch, call or return. A frame-relative local is shown from the
  first address, a parameter from the second; before that, or when the stores
  cannot be counted (a struct argument stored after a branch), the row says
  "not available". The DWARF size of a pointer is the unit's address size (4), the 6502's
  is 2: pointers are sized 2. Checked by `TestRealParamsLLVMMOS` (constant and
  volatile-read arguments, `-O0`, `-O2`, `-O3`): no wrong value; at `-O2`/`-O3`
  the constants all show and the register values show in functions that do not
  call.
- Variables of the runtime and of library headers (oscar64's `spentry` from
  `crt.h`, anything declared in an SDK unit) are left out of the globals: an
  oscar64 variable whose first reference is a file outside the project, a DWARF
  variable of a compilation unit outside it.
- Optimized builds (checked in x64sc: oscar64 `-O1` and `-O3`, llvm-mos `-O2`
  and `-O3`; a project can not ask for oscar64 `-O2`): the compilers inline the
  small function into its caller. A breakpoint on a line of the inlined body is
  set at the inlined copy and hit on every pass, a step over moves to another
  line of the file. What cannot be resolved: a step *into* or *out of* an
  inlined call (there is no call), the line of an inlined call itself when the
  compiler gives it no code of its own (oscar64 gives it the callee's line;
  its `origins` list fills in the call line), locals the compiler moved into
  registers, and lines whose code was removed or merged (a breakpoint on one
  stays unresolved).
- The SDK ships its own `clangd` and `clang`; the user's clangd is used.
- Fixtures of real output: `internal/toolchain/testdata/{oscar64,llvm}_real.out`,
  `internal/debuginfo/testdata/{oscar64,llvm}_real/` (`.dbj` or `.elf`, and the
  `.prg`, built from a synthetic program at `-O0` and `-O1` or `-O2`, folders
  rewritten to `/work/proj`), with always-on tests including Windows paths and
  CRLF (`internal/debuginfo/c_real_test.go`).

## Verified with the Java tools (KickAssembler and Prog8)

Run for real on macOS arm64 with Temurin 21.0.13.1, **KickAssembler 5.25**
(theweb.dk), **prog8c 12.3.5** (github.com/irmen/prog8 release `v12.3.5`) and
64tass 1.60.3243. Opt-in tests (the jars are never committed):

```sh
export JAVA_HOME=/path/to/jdk PAGEZERO_KICKASS_JAR=/path/KickAss.jar PAGEZERO_PROG8C=/path/prog8c-12.3.5-all.jar
go test ./internal/build -run RealJava -v                                   # build, debug info, messages
PAGEZERO_PREVIEW_TOOLS=1 go test ./internal/preview -run TestRealProg8 -v   # the 6502 rows of a .p8 buffer
PAGEZERO_VICE_TESTS=1 go test ./internal/ide -run RealDebugJava -v          # breakpoint and step in x64sc
```

KickAssembler:

- With an absolute `-o` and `-odir` set to the same folder the program is
  written to `-o`, the debug dump next to it as `<program stem>.dbg`, and the
  VICE symbols as `<first source stem>.vs` in `-odir`. A relative `-o` leaves
  files in the working directory; the plan used to assume the dump was named
  after the source.
- The dump (`-debugdump`) has `<Sources values=...>` (the first entry is the
  virtual `KickAss.jar:/include/autoinclude.asm`, dropped), one `<Segment
  name="Default">` holding `<Block name="Basic|Code|Data|...">` rows
  `$start,$end,file,line1,col1,line2,col2` (end inclusive, 1-based), and
  `<Labels>`, `<Breakpoints>`, `<Watchpoints>` sections. Each block is a
  segment in PageZero. File names are canonical paths (`/private/var/...` for
  `/var/...` on macOS); the debug resolver accepts the real project folder
  too.
- `-vicesymbols` writes `al C:818 .loop` (hex without leading zeros).
- Messages go to stdout. One error: a block `Error: text` / `at line N, column
  M in <file relative to the main source's folder>`. Several errors: first
  `Got N errors and M warnings while executing:` and up to five lines `
  (<absolute file> L:C) Error: text`, then `...`, then the block of the first
  error. Errors without a position exist (`Inputfile ... doesn't exist`,
  segment overlap). Real warnings were not seen in 5.25 (`.warning` is not a
  directive there), so the `Warning:` shapes remain a guess.
- Fixtures: `internal/toolchain/testdata/kick_real_*.out`,
  `internal/debuginfo/testdata/real/kick*`.

Prog8:

- `-target c64 -out <dir> -asmlist` writes `<module>.asm`, `<module>.prg`,
  `<module>.list` and `<module>.vice-mon-list` into `<dir>`, as assumed.
  prog8c runs 64tass from `PATH` itself.
- Messages: `ERROR`/`WARN `/`INFO ` + colour codes + `file:///abs/x.p8:L:C:
  text`; errors on stderr, warnings and infos on stdout, ending with
  `There are N errors, ...`. As assumed.
- The `; source: <file>:<line>   <text>` comments are as assumed, with two
  corrections: the path is relative to prog8c's working directory when the
  source is below it (and `../..` from the real directory when it is reached
  through a symbolic link, so PageZero now passes the source by base name and
  runs prog8c in its folder), and library code is named
  `library:/prog8lib/c64/syslib.p8` (ignored).
- Fixtures: `internal/debuginfo/testdata/prog8_real/` (assembly, the listing
  with line numbers, labels, program) and the message test in
  `internal/toolchain/prog8_real_test.go`.
- Line mapping was checked against the program bytes, the preview rows
  (`LDA #$05`, `STA $d020` for `@($d020) = 5`) and a breakpoint plus step in
  x64sc.

The build path of llvm-mos and oscar64 is also tested with the test binary
standing in for the compiler (`internal/build/fakec_test.go`).

## Completion and diagnostics (clangd)

C files get completion and live diagnostics from clangd, through a small LSP
client (`internal/lsp`, standard library only). It is optional: it works when
clangd is set in the settings or found in `PATH`, and is otherwise absent.

```toml
[tools]
clangd = "/usr/bin/clangd"       # optional; default: clangd in PATH

[lsp]
disabled = false                 # true turns it off
idle_seconds = 60                # stop clangd this long after the last C file closed
flags_in_project = false         # true: also write compile_flags.txt into the project (never overwritten)
check_on_save = true             # compile a saved .c file with cc65 (see below); user setting only
```

- Nothing runs until a `.c` or `.h` file is open: no process, no goroutine,
  no timer. clangd starts on the first one and stops when none has been open
  for `idle_seconds`. A project file cannot name the program.
- The compile flags follow the compiler of the target that lists the file
  (`compiler`, else `tools.default_compiler`, else the first installed): the
  headers of cc65 (`tools.cc65_home`), oscar64 (`include/` next to the
  program), the target's `include_dirs` and the default profile's defines.
  llvm-mos gives clangd its own driver and `--query-driver`. The flags go to
  clangd over the protocol and into `compile_commands.json` in the user's
  cache folder (`<UserCacheDir>/pagezero/clangd`), not into the project.
- A `.clangd` file of the project (or of a folder above it) can add compiler
  flags, so clangd reads configuration files only in a trusted folder (see
  `[trust] folders` in the settings, File > Trust Project Folder). In any
  other folder it starts with `--enable-config=false`, which also turns the
  user's own `config.yaml` off. The project's `compile_commands.json` and
  `compile_flags.txt` are never used: clangd is given PageZero's database
  folder with `--compile-commands-dir` (an empty folder of PageZero's when
  there is no user cache). When the trust of the folder changes, clangd is
  stopped and started again with the arguments for the new state. Checked
  against a real clangd (21.0.0): `PAGEZERO_CLANGD_TESTS=1 go test
  ./internal/lsp -run RealClangdHostile`.
- Diagnostics appear as wavy underlines and in the Problems list next to the
  build's messages (tool `clangd`). Ctrl+Space, or typing two letters of a
  word, `.` or `->`, opens the completion popup (Up/Down, Tab or Enter to
  take, Esc to close).
- Hover: resting the pointer on a word of a C file shows clangd's answer in a
  small popup above the word (below it at the top of the window). Any key,
  click or scroll closes it, as does moving the pointer off the word or
  editing the text.
- Header index (`internal/cheaders`): when the file is built with cc65, its
  headers (`<cc65_home>/include`: the C64's own `c64.h`, `_vic2.h`, `_sid.h`,
  `_6526.h`, `cbm.h`, then the target-independent library) are read once in
  the background into an index of prototypes (with the comment cc65 puts under
  them), macros and their values, and the layout of the register structs, so
  `VIC.bordercolor` is known to be `$D020`. Hover and completion use it when
  clangd is absent, not ready, failed, or has nothing to say: a function or
  macro shows its prototype or `#define`, its value (`$06 · 6`, the colour
  name for `COLOR_*`), the comment and the header; a number or an address
  macro adds what the C64 keeps at that address; `VIC.` completes the
  members of the register block with their addresses, and a word of two
  letters or more completes the library's names. The scan is one linear pass
  with caps (300 headers, 1 MB each, 20000 entries, 400 completions); a failed
  read (cc65 not installed yet) is tried again 30 s later when a C file is
  shown. Nothing of cc65's is copied into PageZero.
- Check on save: saving a `.c` file that the build would compile with cc65
  runs `cc65` on it alone, into a temporary folder (nothing is written next to
  the file, and it neither assembles nor links), 300 ms after the last save.
  The messages in that file become wavy lines (the whole line: cc65 gives no
  column) and problems of tool `cc65`, replaced by the next check. When cc65
  or its data directory is not found, the reason is said once in the status
  line. Files of oscar64 and llvm-mos targets are not checked this way; clangd
  covers them. `lsp.check_on_save = false` turns it off. It is read from the
  user settings only: a project file cannot turn it on, as it runs a program.
- The cc65 flags given to clangd are the predefined macros of cc65
  (`__CC65__` from `cc65 --version`, `__C64__`, `__CBM__`, the `__CC65_STD_*`
  levels), its keywords defined away (`__fastcall__`, `asm`, ...), `-nostdinc`
  with cc65's `include` as the system folder and `-ferror-limit=0`.
- A clangd that crashes, hangs, or sends a malformed or oversized message is
  killed and started again with a growing delay; after five failures in a row
  it stays off until the next time a C file is opened. The status bar and the
  message line say what happened.
- Caveats: the host clang parses cc65, oscar64 and llvm-mos code, so a few
  compiler-specific constructs can show false errors. The three flag sets were
  checked against a real clangd with each compiler's headers (no false error on
  a program using them, an error found, `vic.` and `VIC.` complete their
  members): `PAGEZERO_CLANGD_TESTS=1 go test ./internal/lsp -run RealClangd`.

## cc65 stack locals

cc65 pushes each local on its software stack (`sp`) as it is declared, and the
`csym` records give an offset from the frame (the `sp` after the callee pushed
the argument it takes in registers): `x offs=-2`, the first stack argument
`offs=4`. The type table of the debug file is empty, so sizes come from other
places:

- a local reaches up to the next higher offset (the topmost ends at 0);
- the argument cc65 passes in A/X (and sreg) is the last one; it has no offset
  in the file and is pushed first by the function itself: it is at offset 0 and
  its size is how far that push moved `sp`;
- the highest stack argument has nothing above it; the function's own return
  pops all its locals and arguments, so a second run of the code to the return
  gives the net bytes of stack arguments, and the highest one is that total
  less the arguments below it;
- a register variable (`sc=reg`, `-Or`) is in the zero-page register bank (the
  label `regbank` of the link's label file) at its offset; the variables are
  placed down from the top of the 6-byte bank, so one reaches up to the next.

At a stop `sp` is lower than the frame by what the function has pushed so far,
and the pushes are made by library helpers (`pusha`, `pushax`, `decsp4`,
`subysp` ...) whose names the debug file lacks. `internal/ide/cc65frame.go`
therefore runs the function's code from its start to the stop on the 6502 core
against a copy of memory with a known `sp`. At a branch inside the function both
ways are followed; the frame is used only when every way that reaches the stop
moved `sp` by the same amount (so a push after a branch or in a nested block is
counted, and a stop that the ways disagree on shows "not available"). The
address of `sp` is the label `sp` of the label file (`$02` on the C64 when the
file has none).

Checked against cc65 2.19 and x64sc by `TestRealCC65Locals` and
`TestRealCC65LocalsMore` (a `long` register argument, `int` highest argument, a
stop in a nested block, a register variable at `-Or`). What cannot be done:
the variables of a nested block are not in cc65's debug file at all (only the
function level is listed), so they have no row; cc65 accepts declarations only
at the start of a block (C89), so there are no "later" function-level locals.
