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

The build path of llvm-mos and oscar64 (command lines, artifacts, message
mapping, debug loading) is tested with the test binary standing in for the
compiler (`internal/build/fakec_test.go`).
