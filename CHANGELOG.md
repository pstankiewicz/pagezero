# Changelog

All notable changes to PageZero are listed here, newest first. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project uses [Semantic Versioning](https://semver.org/).

Releasing: `go run ./tools/release -changelog` prints a draft of the commits
since the last tag; edit it into the matching section below. The section of
the released version becomes the GitHub release notes. See `docs/release.md`.

## [Unreleased]

### Added

- F1 opens a reference page for BASIC V2 keywords (token, abbreviation,
  example, common errors), every 6502 opcode including undocumented ones
  (modes, bytes, cycles, flags, pitfalls), the directives of ACME, 64tass,
  KickAssembler, ca65 and DASM, and the basics of oscar64 and Prog8, in English
  and Polish. **Insert example** pastes the example at the caret in the dialect
  of the file.
- A hint strip under the editor with the next step (project, code, build, run,
  debug) and hints after the first build error, a run time error, a raster
  interrupt without acknowledge and a slow loop; each can be hidden or hidden
  for good, and `[guide] enabled` (Help > Show Hints) turns it off.
- Interactive tutorials in a side panel (BASIC: hello, colours, loops, sprite;
  assembler: border flash, raster bar, sprite, debugger). Goals are checked
  automatically, including a memory value read from the running VICE; the
  project is made in a new or empty folder.
- Help pages for the words of Simons' BASIC and TSB (also `$`, `%` and `@`);
  F1 on `* =` opens the origin page; hovering a directive shows its page.
- DASM directives in completion.
- Opt-in tests against the real tools (`PAGEZERO_REAL_TOOLS=1`: every help
  example is assembled or compiled) and against a real VICE
  (`PAGEZERO_VICE_TESTS=1`: BASIC abbreviations, both tutorials end to end,
  reads during the boot).

## [1.0.0] - unreleased

First stable release: a standalone IDE for the Commodore 64 in one native
program for macOS, Windows and Linux. It builds on 0.3.0 (foundation,
debugger and graphics) with the language, SID and hardware work of phases F3
and F4. A user manual (`docs/manual.md`, `MANUAL.md` in every package) is new.

### Added

**BASIC 3.5 and 7.0 as dialects**

- `#dialect basic35` (C16/Plus/4) and `#dialect basic7` (C128): own token
  tables with the two byte `$CE` and `$FE` tokens of 7.0, abbreviations in ROM
  order (in 7.0 `pO` is POT), tokenizer and detokenizer, the load addresses
  `$1001` and `$1C01`, colours, hover, completion and F1 pages in English and
  Polish. Checked against xplus4 and x128 and against petcat. They are syntax
  for porting: a build writes the program, Run says a C64 does not run it.
  The target key `basic_start` (`0x4001` for a 7.0 program saved after GRAPHIC)
  sets the first line address; structured BASIC refuses these dialects. In a
  plain V2 program the lint names the machine of such a word and hints at the
  V2 way (SCNCLR has a quick fix).

**BASIC assistant**

- Checks BASIC, the dialects and structured BASIC while typing: name
  collisions, keywords in names, FOR/NEXT, GOSUB/RETURN and program flow,
  DIM and arrays, DEF FN, jump targets, values out of range, READ against
  DATA, type mismatch. Each finding has a reason and, where it can, a quick
  fix (Mod+. or the gutter lightbulb, one undo step).
- Builds list the same findings as warnings or info, once with the live
  ones, grouped in the Problems panel; choosing one explains it with the
  keyword help and the memory cell's documentation.
- Run time errors of every BASIC run are caught through the VICE monitor
  and shown at the source line with the reason, the variables and a fix
  that can run the program again. `[debug] basic_error_stop` keeps VICE
  stopped at the error.

**Machine code assistant**

- Checks assembler (ACME, KickAssembler, ca65, DASM, 64tass) and C while
  typing: branches out of range, zero page and absolute mistakes, 16-bit
  immediates, missing `#`, writes to read-only registers and ROM,
  subroutines without `rts`, stack imbalance, duplicate and undefined labels,
  unreachable code, interrupt handlers without save, acknowledge or `rti`,
  self-modifying code, segments over BASIC, I/O and the KERNAL, undocumented
  opcodes; and in C pointers to I/O without `volatile`, large locals and
  `int` loop counters. Quick fixes where the fix is clear; grouped in the
  Problems panel.
- Run time errors of every plain assembler or C run are caught through the
  VICE monitor: JAM, BRK, stack overflow and underflow, jumps and returns
  into unloaded memory, and execution in I/O space. They are shown at the
  source line with the registers and the stack, and a fix that can run the
  program again. Stack errors show the instruction that caused them and jumps
  into nowhere the instruction that jumped (VICE CPU history).
- Assembler targets are checked as a whole (names and CPU directives of all
  files); builds list the findings too.
**Navigation**

- Go to Address (`$c000`, any notation of the memory documentation, a label)
  jumps to the source line that produced the address; Go to BASIC Line. The
  debugger and memory view address prompts share the same resolver (they now
  read `%` binary numbers, `&H` and expressions too).
- Go to Symbol in Project (Ctrl+T): labels, constants, macros, functions, BASIC
  line numbers, C functions and Prog8 blocks and subs, built lazily in the
  background and updated on save.
- Go to definition, find references and completion across the project for
  assembler, structured BASIC, C and Prog8, following includes inside the
  project folder.
- Inlay hints (label addresses, constant values, data sizes, BASIC short names,
  POKE colours), toggled in the View menu.
- Gutter address columns for KickAssembler, ca65 and DASM targets and for C and
  Prog8 files, from the address map of the last build; a DASM listing and symbol
  loader.

**Languages (F3)**

- Built-in 6502 assembler zpasm (ACME and 64tass syntax): `.prg` and `.bin`
  output, VICE labels, a debug file, illegal opcodes.
- C with cc65, oscar64 and llvm-mos, and Prog8 with prog8c; KickAssembler and
  prog8c checked with the real tools. Breakpoints and stepping by source line,
  C globals in the Variables tab.
- clangd for C completion, hover and live diagnostics, a cc65 check on save,
  and an index of the cc65 headers.
- Trusted folders (`[trust] folders`, File > Trust Project Folder): compilers
  that run project code start without asking only there.
- 6502 panel for assembler, BASIC, structured BASIC, C and Prog8: cycles, bytes,
  raster budget, compiler comparison, optimisation level, cc65 runtime help.
- Git change markers in the gutter and Compare with HEAD.
- IDE shell: explorer, menu bar, tabs, 2 by 2 split, command palette, quick
  open, session restore, VS Code and JetBrains keymaps, multiple carets,
  column selection, folding and a minimap.
- Parity with the C64 Studio plugin: its ported tests pass.

**Completeness (F4)**

- SID: reSIDfp emulation (6581, 8580) of PSID and RSID files with several
  chips, BASIC tunes, MUS files and stereo; a player panel with subtunes,
  seek, loop, PAL and NTSC, per-voice scope and decoded registers; an HVSC
  browser (search, STIL, Songlengths); a SID keyboard.
- Music in the project: `[[music]]` tunes, include lines and raster player
  code for ACME, 64tass, KickAssembler, ca65, cc65 and Prog8, relocation with
  sidreloc, external trackers (GoatTracker, SID-Wizard, CheeseCutter), a sound
  effects editor with exports for assembler, C and BASIC, and `sid_chips` for
  extra SID chips in VICE.
- Profiler (VICE `prof`, with a sampling fallback), heat map in the gutter,
  raster timeline and the music player's time in raster lines.
- Documentation of every memory cell: context menu, F1, hover and a help
  panel, in English and Polish.
- Simons' BASIC, TSB and TSBneo, and the MOSpeed BASIC compiler.
- Ultimate 64 and 1541 Ultimate II+ as a run target.
- Built-in `.crt` writer and reader (8K, 16K, Ultimax, Magic Desk, EasyFlash,
  Ocean).

**Programmer's tools**

- Table generator (sine, cosine, expression, linear tables; 8 and 16 bit,
  signed or not, `_lo`/`_hi` split), raster bar and colour gradient designer,
  text to PETSCII and screen code converter with scroller options, and a
  programmer's calculator (8/16 bit, signed view, VIC bank, `$D018`, CIA
  timer, SID note registers), and a scroller text tool with a scrolling preview
  in a ROM or charset-tab font. Results go into the code at the caret in the
  syntax of the file (ACME, 64tass, KickAssembler, ca65, DASM, C, BASIC).
- Hex editor tab for any file (load address of `.prg` shown, undo, go to
  address, find, a picture view of the bytes as characters, sprites or bitmap,
  files over 8 MB read-only) and a `.prg` disassembly view with
  code/data marks, exported as source that assembles to the same bytes.
- 6502 performance lint in the Problems panel: page crossing in branches and
  indexed loads in loops and raster code, slow addressing modes, `JSR`+`RTS`
  and routines worth inlining, with cycle counts, and unused labels; projects of
  KickAssembler, ca65 and DASM are checked from the last build.

**Find and replace**

- Find bar in the editor (Mod+F): match case, whole word, regular expression
  (Go RE2, linear time), in selection, match count ("3 of 17"), highlight of
  all matches on screen and in the minimap, next and previous (Enter, F3),
  select all matches as carets, replace and replace all (one undo step) with
  `$1` groups, preserve-case replace, and whole word checked with Unicode
  letters for plain text and regular expressions alike. The find keys work from
  the find bar and the results list and close open popups first.
- Find in files (Mod+Shift+F) with a results list grouped by file, a file name
  filter (`*.asm, !build/**`), and replace in files with a preview and a
  confirmation. It stays inside the project
  folder, skips binary and large files and links, and keeps CRLF.

**Debugging, editing and graphics fixes**

- Breakpoints are saved in the session with their conditions, ignore counts
  and log messages, and come back when the project is opened again.
- Debug menu: Step One Frame (F7), Run to Raster Line..., and Stop on BRK, IRQ
  and NMI.
- A click on the address of a row in the 6502 panel sets the breakpoint on that
  instruction address, not on the source line.
- Tools menu: Export Sprite Pointers writes the pointer table of a sprite set
  (`.bin`, a C array or assembler lines).
- Syntax colouring for C (`.c`, `.h`): keywords with the cc65, oscar64 and
  llvm-mos extensions, preprocessor lines, strings and characters with escapes,
  numbers and comments.
- Messages of the BASIC and structured BASIC builds, address and watchpoint
  errors, graphics rules and the opcode titles of the hover are translated
  (Polish added); the Prog8 file chip uses `.p8`.

**Earlier work now in this release**

- Built-in `.d64` disk images (no c1541): a `pagezero.toml` target with
  `output = "build/game.d64"` lists the targets and data files to put on the
  disk (35 or 40 tracks, disk name and ID, PRG/SEQ/USR/DEL files).
- New Project dialog with templates (BASIC game, structured BASIC with
  machine code, assembly raster IRQ, C with cc65, oscar64 or llvm-mos, Prog8,
  intro with music and a logo).
- 6502 panel (View menu): the machine code, bytes and cycles of an assembler,
  BASIC or `.sbas` file, with selection sums and the PAL/NTSC raster budget.
- Memory map panel (View menu): segments, collisions, ROM banking and VIC
  banks, with zoom, click to jump and drag to move.
- C completion and diagnostics from clangd (optional, `[tools] clangd`,
  `[lsp]`).
- Assembler gutter: address, 6502 cycles (`4`, `4+`) and byte count of each
  line, updated while typing from the unsaved buffers, with no build. View
  menu: "Show Assembler Info in Gutter" (`[editor] asm_info`, on by default).

## [0.3.0] - unreleased

First packaged release: an IDE for C64 development with an editor, a
project and build system, BASIC V2 and structured BASIC, external
assemblers, VICE integration, a debugger and graphics editors.

### Added

**Foundation (F0)**

- Gio-based window and code editor: piece-table buffer with undo, large-file
  handling, line-ending preservation, incremental syntax highlighting for
  BASIC V2 and 6502 assembly, open and save.
- Projects and builds: project files with several targets, a machine
  profile, user settings, and a Problems panel fed from tool output.
- BASIC V2 support: a tokenizer and detokenizer that match `petcat`,
  control-code table, line renumbering and diagnostics.
- Structured BASIC (`.sbas`): a compiler from a labelled, line-number-free
  dialect to BASIC V2.
- External assemblers: ACME, 64tass, ld65 and KickAssembler, run as
  configured tools with their output mapped to source locations.
- VICE launch: build and run in VICE from the IDE, video standard and warp
  options, VICE stopped when the IDE exits.
- Performance budgets: a harness that checks startup, memory, idle CPU, 1 MB
  open time and key-to-frame latency.
- English and Polish interface texts.

**Debugger (F1)**

- Debug session on VICE's binary monitor: breakpoints, stepping, run to
  cursor, registers, memory and BASIC variables.
- Breakpoint gutter and a stop-line marker in the editor, and a debug dock
  with a C64 screen view, memory map and I/O register descriptions
  (VIC-II, SID, CIA, processor port).
- Execution history read from VICE's text monitor, a cycle stopwatch and
  cycle measurement of a function between its entry and its RTS, with
  conversion to raster lines and frames.
- One debug-information format with loaders for ACME, 64tass, ld65,
  KickAssembler, VICE labels and BASIC line tables.
- 6502 opcode table and disassembler, PETSCII and screen-code tables.

**Graphics (F2)**

- Graphics editors for characters, sprites and bitmaps, opened as tabs,
  with drawing tools, clipboard, transforms and undo, and VIC-II colour
  limits for each mode.
- File formats: raw, 64c, Koala, Art Studio, OCP, Petmate, SpritePad, PNG
  export.
- Picture import: conversion to hires and multicolour bitmaps, sprites,
  and text modes with Lab colour matching.
- Edit in source: find byte directives, C arrays and BASIC DATA at the
  caret, edit them graphically and write them back with minimal changes,
  including binary references.
- Live edit: changes reach a running program in VICE; character ROM lookup.
- VICE default and Colodore palettes.

**Packaging and logo**

- PageZero logo, monochrome and wordmark variants, and a generated icon set.
- `pagezero -version`.
- `tools/release`: builds a universal macOS DMG, Windows zips and NSIS
  installers, Linux tarballs and `.deb` packages (and AppImages), with
  third-party licence notices and `SHA256SUMS`, all on a local machine.
- `tools/release -changelog` and `-publish` for GitHub releases without CI.

### Changed

- The window title and size are set together, and title changes apply only
  while the window is focused.

### Fixed

- BASIC tokenizer: an abbreviation takes the first keyword of the ROM
  table, so `pO` is POKE (it was POS) and `pR` is PRINT#, and `?` is stored
  as PRINT. Checked against a real VICE for every abbreviation.
- Reading a byte of a program that only runs (no debugger) left the emulated
  CPU stopped; a read during the start kept the program from starting. The
  read now resumes the machine.
- The hint strip and the tutorial and help panels wrapped text one character
  too wide (the width of a character was rounded down); the strip now
  wraps to a second line instead of cutting the text.
- Colodore palette now matches VICE 3.10.
- A caret set before the first layout scrolls into view.
- The emulator slot is freed before the process is reported as exited.
- Paths without a drive letter are rejected in tool output mapping on
  Windows.
- Debugger: robust text-monitor reads, clock errors are reported, and a
  short VICE display image is tolerated.
