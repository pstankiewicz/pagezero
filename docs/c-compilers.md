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
- oscar64: the command line, message format and `.dbj` layout were read from
  the compiler's source (`oscar64.cpp`, `Errors.cpp`, `Compiler.cpp`,
  `Linker.cpp`, release 1.32) and its manual, not run. The test fixture is
  written by hand after that source. oscar64 writes file names without
  escaping, so a Windows `.dbj` is not valid JSON; the reader accepts raw
  backslashes. `-o=` paths are limited to 200 bytes in oscar64, so paths are
  given relative to the first source's folder. Not used: the `origins` list
  (inlined code) and the type table.
- llvm-mos: the driver name (`mos-c64-clang`), the clang and lld message
  formats and the ELF file kept next to the PRG (`<out>.prg.elf`, the loader
  also tries `<out>.elf`) are from the llvm-mos SDK documentation, not run.
  The DWARF reader is tested on ELF files that `debuginfo/elftest` builds in
  the layout clang documents (DWARF 5, address size 2). Not used: location
  lists and discontiguous functions. Of the locals only a frame offset
  (`DW_OP_fbreg`) or a fixed address (`DW_OP_addr`) is decoded; other
  location expressions leave the local without a position.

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

The build path of llvm-mos and oscar64 (command lines, artifacts, message
mapping, debug loading) is tested with the test binary standing in for the
compiler (`internal/build/fakec_test.go`).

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
- Caveats: the host clang parses cc65 and oscar64 code, so a few
  compiler-specific constructs can show false errors; the cc65, oscar64 and
  llvm-mos flag sets were not checked against those compilers' headers on a
  machine that has them. Only the generic path was run against a real clangd
  (`PAGEZERO_CLANGD_TESTS=1 go test ./internal/lsp -run RealClangd`).
