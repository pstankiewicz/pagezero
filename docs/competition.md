# PageZero and other C64 development tools

This note compares PageZero with the other tools a Commodore 64 developer
can pick today. The statements about PageZero are checked against
`docs/manual.md`. The statements about the other tools come from research
notes (their web pages, wikis and manuals) and have not been checked by
running the tools; each one is marked "(reported)" because it is not
verified from the tool's own documentation by this project. Versions and
dates are those of the notes and will age.

## Tools compared

- **C64 Studio** (Georg Rottensteiner). A Windows .NET IDE, version 8.4 of
  June 2026, still developed (reported). It has an assembler that reads ACME
  syntax and others, BASIC V2 and more dialects (ZX81 BASIC arrived in 8.1,
  and MEGA65 BASIC V10), editors for charsets, sprites, graphic screens and
  maps, media editors for tapes and disks (it writes both), a debugger over
  the VICE remote monitor with step in, over and out, a registers and memory
  view, GIF export of sprite animations and high-DPI support (all reported).
  It has the longest history and the biggest community of the group
  (reported).

- **CBM prg Studio** (Arthur Jordison). A Windows tool on .NET 4.6, version
  4.10.0 (reported). It has a BASIC and a 6502, 6510 and 65816 assembler, a
  disassembler, a built-in machine code debugger with breakpoints, stepping,
  watches and memory, a sprite and character editor, a screen designer, a SID
  tool, a memory viewer and Git integration. It targets the C64, VIC-20,
  C16, Plus/4, PET, MEGA65 and SuperCPU, and it supports custom BASIC tokens
  (all reported).

- **VS64** (rolandshacks). An extension for Visual Studio Code. It builds
  with ACME and KickAssembler, debugs in VICE, and a fork adds LLVM-MOS C
  (reported). Its strength is the whole VS Code ecosystem: other editors'
  extensions, themes, remote development and so on.

- **Retro Debugger** (slajerek; formerly C64 65XE Debugger). A debugger, not
  an editor (reported). It embeds a VICE engine and shows a "VIC Display"
  X-ray of the CPU and VIC state for every cycle of a frame, a memory map,
  editing of the VIC state and the memory map of the 1541 drive; it also
  handles Atari and NES (all reported).

- **TRSE** (leuat). A Qt/C++ IDE, version 0.17 of November 2023, with a
  browser version (reported). It centres on a Pascal-like language that
  compiles for many 8-bit machines, with a built-in emulator, an image and
  sprite editor and more than 40 tutorial and sample projects (over 250
  files, all reported).

- **8bitworkshop.** A browser IDE with a cycle-accurate WebAssembly emulator
  and a simple debugger. Its C64 support is without the original BASIC (it
  uses MEGA65 open ROMs) (reported).

- **C64 Dev Machine** (Polytricity). A node-based tool for Windows and
  macOS (Linux builds reported) sold on itch.io, with a free LITE version.
  Programs are built from nodes and macros that are real 6502 code; it has
  sprite, bitmap, charset, map and HUD editors, a music maker, PRG and D64
  export, sending to a C64 Ultimate and an MCP connection for AI agents. It
  bundles VICE for testing and describes no debugger (all reported).

- **Stand-alone MCP servers** such as C64 Bridge (Ultimate 64 over its REST
  API) and vice-mcp (VICE's monitor) let an AI agent drive a C64 or VICE, but
  they are not IDEs: no project, build or editor (reported). Of the IDEs
  compared here only C64 Dev Machine has an MCP connection, for editing its
  node projects (reported); PageZero's `pagezero mcp` covers files, builds,
  unit and game tests, the debugger and the screen (manual 3.5).

- **Relaunch64.** A Java editor whose last release was in 2016 (reported).

- **PageZero.** A native IDE written in Go with the Gio toolkit for macOS,
  Windows and Linux, on amd64 and arm64. It runs programs in VICE, which it
  does not ship. It has the built-in assembler zpasm, the built-in BASIC
  tooling, a debugger over the VICE binary monitor, and the other items
  listed in the next section.

## Where PageZero is ahead

Every item below is described in the PageZero manual; the section of the
manual is given in brackets. "Ahead" means that the item was not found in the
notes about the other tools, not that it is proven absent from them.

- Native builds for macOS, Windows and Linux, including arm64, and a light
  program: startup under 300 ms and a memory budget of tens of megabytes
  (sections 1 and 3).
- Documentation of all 65536 memory cells in English and Polish, with the
  meaning of every bit and the eight `$01` configurations, reached from a
  number in any notation, a label, a C header member, a Prog8 name or the
  argument of a BASIC PEEK or POKE (section 13).
- A live gutter with address, cycles and bytes of every assembler line,
  without a build (section 10).
- The 6502 panel for assembler, BASIC, C, Prog8 and MOSpeed, with sums of a
  selection, a raster budget with a badline toggle, and a comparison of C
  compilers (section 10).
- Six assemblers (zpasm, ACME, 64tass, KickAssembler, ca65, DASM), three C
  compilers (cc65, oscar64, llvm-mos), Prog8, MOSpeed and BASIC dialects such
  as Simons' BASIC and TSB (section 7).
- 6502 unit tests that run on a built-in core without VICE (section 10.1).
- A profiler on VICE's exact counters, a raster timeline, and an exact write
  heat map from watchpoints (sections 11 and 12).
- FLI and NUFLI editors, CharPad tile and map projects, a sprite
  multiplexer, and graphics editors that write back into the source (section
  14).
- A SID panel, an HVSC browser, trackers and a sound effects editor
  (section 15).
- Disk images D64, D71 and D81, reading of T64 and TAP, cartridges including
  EAPI, a `.prg` inspector, and the Ultimate 64 and 1541 Ultimate II+
  (sections 16 and 17).
- A full Git panel, Lua user scripts, a Vim mode, and VS Code and JetBrains
  keymaps (sections 9, 9.1, 14c).
- Tutorials that read the running machine to check a step, in English and
  Polish (section 7.8).
- Polish and English interface, screen reader accessibility and trusted
  folders (sections 18 and 20).
- VIC-20 projects (section 8.8).
- Switching: `file.importProject` imports C64 Studio solutions and projects
  (`.s64`, `.c64`) and CBM prg Studio projects (`.cbmprj`), including BASIC
  macros and charset and sprite projects, and writes an `IMPORT.md` report;
  CBM prg Studio assembler sources still need porting by hand.

- Writing tapes: a disk target with the output `.t64` or `.tap` builds a tape
  (since 1.3).
- Frame X-ray (cycle-by-cycle view of one frame, section 12.3), the Flow
  view, Record Animation, bookmarks, snippets, macros and local history (1.5).
- A command line (`pagezero build`, `test`, `run`), an MCP server for AI
  agents, an LSP server and a DAP server (1.5, sections 3.4 to 3.7).

- A built-in, searchable C64 encyclopedia in English and Polish whose every
  code block is a runnable project and whose cycle tables are checked
  against the code by the tests (7.8b).

## Where others are ahead

- Emulator accuracy without VICE. Since 1.7 PageZero has its own built-in C64
  emulator (section 5.1), but it is deliberately fast and less exact: no true
  1541, no cartridges or tapes yet. Retro Debugger and 8bitworkshop carry
  cycle-exact emulators of their own (reported); PageZero relies on VICE for
  that.
- Retro Debugger shows the VIC cycle by cycle on the running machine
  (reported). PageZero's Frame X-ray (1.5, section 12.3) shows one frame
  cycle by cycle, but from a recording of a frame, not live.
- C64 Studio has a longer history and a larger community (reported).
- More machines. CBM prg Studio and C64 Studio reach PET and in one case the
  65816 (reported); PageZero runs the C64, VIC-20, Plus/4, C128, Commander X16
  and MEGA65 (since 1.3), but not the PET or the 65816.
- TRSE has a far larger sample library and a high-level language (reported).
  PageZero has 27 examples in a browsable window (`Help > Examples...`), each
  opening as a real project; the library is small, not large.
- VS64 has the whole VS Code ecosystem (reported).
- Browser IDEs need no installation (reported).
- Signed and notarized builds: the macOS build of PageZero is signed ad hoc
  only.

## What the tutorials showcase

PageZero has ten tutorials in the Help menu. The first three teach coding;
the other seven teach the IDE and use features that were not found in the
other tools' notes. All need only VICE and the built-in tools.

- Your first project: a sprite, a tune, the debugger and a package.
- BASIC and assembler: the basics of both, with the debugger.
- Every memory cell explained: help, hover and the context menu on `$D020`,
  a decimal number in BASIC, a label and the `$01` port.
- Cycles and the raster budget: the live gutter, the 6502 panel, sums of a
  selection and a delay loop that fits one raster line.
- Characters and a screen: the character editor on a file included in the
  program, the VIC registers read from the running machine, the memory map
  with its VIC banks, and the Graphics tab of the debugger.
- 6502 unit tests: write a routine and a test, see a test fail and make it
  pass.
- Ship it: a `.d64` written by the build, the disk image browser, the `.prg`
  inspector, and a project package.
- Debugger detective: a program with a bug, found with breakpoints,
  stepping, a watch, the memory view, the exact write heat map and data
  marks; the goal reads a byte of the running machine.
- Profiler and raster timeline: find the slow routine, fix it, measure again.

## Sources

- C64 Studio: https://endurion.itch.io/c64studio ,
  https://www.c64-wiki.com/wiki/C64_Studio ,
  https://github.com/GeorgRottensteiner/C64Studio ,
  https://www.generationamiga.com/2026/06/17/c64-studio-8-4-strengthens-retro-programming-for-commodore-64-developers/ ,
  https://theoasisbbs.com/c64-studio-8-1-expands-commodore-64-development-tools-with-new-features-and-fixes
- CBM prg Studio: https://ajordison.co.uk ,
  https://www.c64-wiki.com/wiki/CBM_prg_Studio
- VS64: https://marketplace.visualstudio.com/items?itemName=rosc.vs64 ,
  https://github.com/antob/vs64
- Retro Debugger: https://sourceforge.net/projects/c64-debugger/ ,
  https://files.commodore.software/reference-material/manuals/commodore-64-manuals/software-manuals/c64-debugger-manual-v0.64.56.pdf
- TRSE: https://github.com/leuat/TRSE ,
  https://docs.retrogamecoders.com/trse/
- 8bitworkshop: https://8bitworkshop.com/docs/docs/ide.html
- C64 Dev Machine: https://polytricity.itch.io/the-c64-dev-machine
- Relaunch64: https://www.c64-wiki.com/wiki/Relaunch64
- PageZero: `docs/manual.md` and `docs/spec-en.md` in this repository.
