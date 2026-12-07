# Changelog

All notable changes to PageZero are listed here, newest first. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project uses [Semantic Versioning](https://semver.org/).

Releasing: `go run ./tools/release -changelog` prints a draft of the commits
since the last tag; edit it into the matching section below. The section of
the released version becomes the GitHub release notes. See `docs/release.md`.

## [Unreleased]

## [1.0.0] - unreleased

First stable release: a standalone IDE for the Commodore 64 in one native
program for macOS, Windows and Linux. It builds on 0.3.0 (foundation,
debugger and graphics) with the language, SID and hardware work of phases F3
and F4. A user manual (`docs/manual.md`, `MANUAL.md` in every package) is new.

### Added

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

**Editor: font, PETSCII and formatting**

- A built-in C64-style pixel font (`View > Use C64-Style Font`), drawn from
  glyphs of our own, never from the Commodore ROM; loaded only when used.
- PETSCII in strings: `{clr}`, `{red}`, `{cbm-a}` and similar escapes (and, in
  the upper case set, the letters) of BASIC, structured BASIC and 64tass
  strings are shown as C64 characters; the cursor treats an escape as one
  character. A C64 keyboard mode (Ctrl+1..8 colours, Alt and Alt+Shift
  graphics) and a palette of every PETSCII code type them in the form each
  language reads.
- `Edit > Format Document` (Alt+Shift+F): assembler column alignment with
  configurable columns, an indenting structured BASIC formatter and a
  minimal BASIC V2 tidy. All are idempotent and never change meaning.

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

**Vim mode (F5)**

- An optional Vim mode, PageZero's own implementation without a Neovim
  process. Turn it on with `[editor] vim`, `Edit > Vim Mode` or `:set vim`.
  It costs no start-up time while it is off.
- Supported Vim features:
  - normal, insert, replace, visual (character, line, block), command-line and
    operator-pending modes, shown in the status bar and by the caret shape;
  - motions, operators, counts, text objects and dot repeat;
  - registers, with `"+` and `"*` as the clipboard;
  - marks, the jump and change lists, macros, and undo in the editor's
    history.
- Search and substitute:
  - `/ ? n N * #`, `:s` and `:%s` with `g c i` and more, `:g` and `:v`;
  - Vim patterns run on the RE2 engine in linear time, and a message names
    what RE2 cannot do.
  - `:g`, `:s`, `:normal`, macros and dot repeat scale linearly with the
    file.
- Ex commands of the IDE: `:w :q :e :sp :vs :bn :ls`, `:build`, `:run`,
  `:debug`, `:renumber`, `:dis $c000`, and every palette command as `:name`.
- C64 items:
  - `il`/`al` (a BASIC line);
  - `ib`/`ab` (a data block);
  - `]l`/`[l` (labels);
  - `gd` and `K`;
  - `Ctrl-A`/`Ctrl-X` on `$hex` and `%bin` numbers.
- On Windows and Linux, Vim takes Ctrl+letter, and Ctrl+Shift+letter runs the
  IDE command of Ctrl+letter (Ctrl+Shift+C copy, Ctrl+Shift+V paste,
  Ctrl+Shift+W close tab ...). This works in both keymaps. A Ctrl+Shift key
  that is bound already keeps its command, and keymap.toml always wins.
- Relative line numbers next to the cycles column, and `hjkl` in the graphics
  editors and the memory view.
- Works with multiple carets, folding, split groups, the find bar and the
  completion popup.
- Configuration:
  - `vim.toml` (next to `settings.toml`, or `~/.config/pagezero/vim.toml`)
    with `set`, the map commands and a leader;
  - an optional `.vimrc` subset (options and mappings only);
  - its problems are reported in English or Polish.
- Hundreds of key-to-buffer test cases, and fuzz tests of the key and ex
  parsers.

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

- Colodore palette now matches VICE 3.10.
- A caret set before the first layout scrolls into view.
- The emulator slot is freed before the process is reported as exited.
- Paths without a drive letter are rejected in tool output mapping on
  Windows.
- Debugger: robust text-monitor reads, clock errors are reported, and a
  short VICE display image is tolerated.
