# Changelog

All notable changes to PageZero are listed here, newest first. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project uses [Semantic Versioning](https://semver.org/).

Releasing: `go run ./tools/release -changelog` prints a draft of the commits
since the last tag; edit it into the matching section below. The section of
the released version becomes the GitHub release notes. See `docs/release.md`.

## [Unreleased]

### Added

- SID playback core (no user interface yet): PSID/RSID files (versions 1 to 4)
  run on a built-in 6502 and C64 model and sound through reSIDfp (6581 and
  8580) and the system audio output, with subtunes, PAL/NTSC, voice muting,
  a loop of a fragment and a register snapshot per frame.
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

- Colodore palette now matches VICE 3.10.
- A caret set before the first layout scrolls into view.
- The emulator slot is freed before the process is reported as exited.
- Paths without a drive letter are rejected in tool output mapping on
  Windows.
- Debugger: robust text-monitor reads, clock errors are reported, and a
  short VICE display image is tolerated.
