# PageZero

[![Release](https://img.shields.io/github/v/release/pstankiewicz/pagezero)](https://github.com/pstankiewicz/pagezero/releases/latest)
[![Licence: GPL-3.0-or-later](https://img.shields.io/badge/licence-GPL--3.0--or--later-blue)](LICENSE)

**A lightweight, standalone IDE for the Commodore 64 (and the VIC-20,
Plus/4, C128, Commander X16 and MEGA65). Everything for the C64. Nothing else.**

One native program for macOS, Windows and Linux: edit, build, run and debug
C64 programs in BASIC, 6502 assembly, C or Prog8, draw graphics, play SID
music, and step through your code in VICE. Written in Go with the
[Gio](https://gioui.org) GUI toolkit. No Electron, no telemetry, no accounts.

![PageZero stopped at a breakpoint in an interrupt handler, with registers and the I/O chips](docs/images/debugger.png)

*PageZero debugging a small demo project through VICE. All screenshots show
synthetic data.*

## Contents

[Compared](#pagezero-and-other-c64-tools) · [Features](#features) · [New in 1.5](#new-in-15) · [Gallery](#gallery) · [Download](#download) · [Install and first run](#install-and-first-run) ·
[Requirements](#requirements) · [Documentation](#documentation) ·
[Building from source](#building-from-source) · [Status](#status) · [Licence](#licence)

## PageZero and other C64 tools

✅ yes · ◐ partly · ❌ not found in the tool's documentation

| | **PageZero** | C64 Studio | CBM prg Studio | VS64 (VS Code) | Retro Debugger | TRSE | C64 Dev Machine |
| --- | :-: | :-: | :-: | :-: | :-: | :-: | :-: |
| Native on macOS, Windows and Linux (also arm64) | ✅ | ❌ | ❌ | ✅ | ✅ | ✅ | ✅ |
| Free and open source | ✅ | ✅ | ◐ | ✅ | ✅ | ✅ | ❌ |
| Six assemblers, three C compilers, Prog8 and BASIC dialects in one IDE | ✅ | ◐ | ◐ | ◐ | ❌ | ❌ | ❌ |
| Source-level debugger in VICE | ✅ | ✅ | ◐ | ✅ | ◐ | ◐ | ❌ |
| Step back (reverse debugging) | ✅ | ❌ | ❌ | ❌ | ◐ | ❌ | ❌ |
| Profiler and raster timeline | ✅ | ❌ | ❌ | ❌ | ◐ | ❌ | ❌ |
| Live cycles and bytes of every line, without a build | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ◐ |
| Every one of the 65536 memory cells explained on hover | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| 6502 unit tests without an emulator | ✅ | ❌ | ❌ | ◐ | ❌ | ❌ | ❌ |
| Code coverage in the gutter | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Game tests from recorded joystick and keys | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Debugging 1541 drive code | ✅ | ❌ | ❌ | ❌ | ✅ | ❌ | ❌ |
| Sprite, character, bitmap and map editors | ✅ | ✅ | ✅ | ❌ | ◐ | ✅ | ✅ |
| FLI and NUFLI editors | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| SID player, HVSC browser and tracker integration | ✅ | ❌ | ◐ | ❌ | ❌ | ◐ | ◐ |
| D64, D71, D81, tapes and cartridges | ✅ | ✅ | ◐ | ❌ | ◐ | ◐ | ◐ |
| Ultimate 64 and 1541 Ultimate II+ | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ✅ |
| Built-in Git panel | ✅ | ❌ | ✅ | ✅ | ❌ | ❌ | ❌ |
| Vim mode, VS Code and JetBrains keymaps | ✅ | ❌ | ❌ | ✅ | ❌ | ❌ | ❌ |
| VIC-20, Plus/4, C128, Commander X16 and MEGA65 | ✅ | ◐ | ◐ | ◐ | ❌ | ◐ | ❌ |
| Encyclopedia of C64 techniques with runnable code | ✅ | ❌ | ❌ | ❌ | ❌ | ◐ | ◐ |
| Tutorials that check the running machine | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ◐ |
| Screen reader support | ✅ | ❌ | ❌ | ✅ | ❌ | ❌ | ❌ |
| Imports C64 Studio and CBM prg Studio projects | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ❌ |
| Built-in emulator (no VICE needed) | ❌ | ❌ | ◐ | ❌ | ✅ | ✅ | ✅ |

The other tools' columns come from their web pages and manuals as of
December 2026, not from running them; a ❌ means we did not find the feature
there, not that it is proven missing. Corrections are welcome: open an issue.
Sources and details: [`docs/competition.md`](docs/competition.md).

## Features

| Area | What you get |
| --- | --- |
| **Editor** | Syntax colouring, multiple cursors, folding, minimap, split views, command palette, C64 font and PETSCII input, a 6502 preview with cycle counts, a memory map |
| **Vim mode** | Optional modal editing: motions, operators, registers, macros, `:` commands |
| **Scripts and tests** | Lua scripts that add editor commands (sandboxed); 6502 unit tests without VICE |
| **Languages and assemblers** | VIC-20 projects (`xvic`, RAM expansions); BASIC V2, structured BASIC, Simons' BASIC and TSB; a built-in 6502 assembler (zpasm); ACME, 64tass, KickAssembler, ca65 and DASM; C with cc65, oscar64 and llvm-mos; Prog8 |
| **Debugger and VICE** | Source-level debugging over VICE's binary monitor: breakpoints, stepping, registers, memory, call stack, variables, watches, history; a profiler and a raster timeline |
| **Graphics** | Sprite, character, bitmap, FLI and NUFLI, tile/map (CharPad) and screen editors; a sprite multiplexer; exports as programs, C or bytes |
| **Music and SID** | A SID player with a built-in engine, an HVSC browser, a SID keyboard, tracker integration, a sound effects editor, SID register view while debugging |
| **Disks and cartridges** | `.d64`, `.d71`, `.d81` images, tapes, `.crt` cartridges, a `.prg` inspector; Ultimate 64 and 1541 Ultimate II+ support |
| **Projects and Git** | `pagezero.toml` projects with targets and templates, incremental builds, packers (exomizer, TSCrunch, dali), `.pzproj` export, a Git panel (status, stage, commit, branches, history) |
| **Assistants and tutorials** | A BASIC assistant, a machine code assistant, built-in help pages and step-by-step tutorials |
| **Localisation** | English and Polish interface; the language follows the system or `-lang` |

The full list, with every menu and setting, is in the [user manual](docs/manual.md).

## New in 1.5

- Use PageZero from a terminal, a Makefile or CI: `pagezero build`, `test` and `run` ([section 3.4](docs/manual.md#34-command-line)).
- Let an AI agent work on your project over MCP ([3.5](docs/manual.md#35-ai-agents-mcp)), and get hover, go to definition and diagnostics in VS Code, Neovim, Zed or Helix through a language server ([3.6](docs/manual.md#36-other-editors-language-server)) and a debug adapter ([3.7](docs/manual.md#37-debugging-from-other-editors-dap)).
- In the editor: bookmarks ([9.3](docs/manual.md#93-bookmarks)), local history of every file ([9.4](docs/manual.md#94-local-history)), keyboard macros ([9.5](docs/manual.md#95-keyboard-macros)), snippets with tab stops, and sticky scroll with breadcrumbs.
- Frame X-ray shows one frame cycle by cycle ([12.3](docs/manual.md#123-the-frame-x-ray)); the Flow view draws the call graph ([12.2](docs/manual.md#122-the-flow-view)); Record Animation saves a GIF of the running program ([11.2](docs/manual.md#112-record-animation)); inline values appear next to the code at a breakpoint.
- A 6502 scratchpad to try instructions at once ([10.2](docs/manual.md#102-the-6502-scratchpad)) and ten ready routines for games ([7.8c](docs/manual.md#78c-game-routines-help--game-routines)).
- Builds: a zero page and memory allocator ([8.13](docs/manual.md#813-variables-the-zero-page-and-memory-allocator-varstoml)), more packers and a packer comparison ([8.5](docs/manual.md#85-packing-a-program-exomizer-and-others)), and Spindle trackmo builds ([8.14](docs/manual.md#814-irq-loaders-and-trackmo-builds-spindle)).
- Send a program to a TeensyROM, copy it to an SD card or write a disk to a real 1541 ([17.1](docs/manual.md#171-teensyrom-sd-cards-and-a-real-1541)).
- The graphics editors can be used from the keyboard: a pixel cursor and Space to draw, Tab through the buttons, a cursor on the tile map ([14.7](docs/manual.md#147-keyboard)).
- Saving is safer, and the same in every editor (text, picture, hex, disk image, sound effects): links and read-only files ask first, a file that changed outside is not overwritten silently, a file that is not text opens read-only, and File > Reload from Disk takes the file again ([9.6](docs/manual.md#96-changes-made-outside-the-editor)).
- The Git diff shows changed sprites, characters and bitmaps as pictures.

The full list is in the [changelog](CHANGELOG.md).

## Gallery

| | |
| --- | --- |
| ![Editor with the 6502 preview](docs/images/editor.png)<br>**Editor**: address, cycles and bytes in the gutter, a minimap, a 6502 preview with cycle counts. | ![Raster timeline](docs/images/timeline.png)<br>**Raster timeline**: which routine uses which raster lines, named after your labels. |
| ![Sprite editor](docs/images/sprites.png)<br>**Sprite editor**: multicolour sprites, animation, a multiplexer planner. | ![Tile and map editor](docs/images/tilemap.png)<br>**Tile and map editor** (CharPad projects): characters, tiles and a map. |
| ![SID player](docs/images/sid-player.png)<br>**SID player**: a built-in SID engine with registers and oscilloscopes. | ![Git panel](docs/images/git.png)<br>**Git panel**: changes, branches, history, tags, stash. |
| ![Tutorial in Polish](docs/images/tutorial-pl.png)<br>**Tutorials** in the side panel, here in the Polish interface. | |

## Download

Get the latest packages from the
[Releases page](https://github.com/pstankiewicz/pagezero/releases/latest).
Every release has a `SHA256SUMS` file.

| System | Package |
| --- | --- |
| macOS 13+ (Apple silicon and Intel) | `pagezero-X.Y.Z-macos-universal.dmg` |
| Windows 10+ (amd64, arm64) | `pagezero-X.Y.Z-windows-<arch>.zip` (unzip and run) or `pagezero-X.Y.Z-windows-<arch>-setup.exe` (per-user installer, no administrator rights) |
| Linux (amd64, arm64) | `pagezero-X.Y.Z-linux-<arch>.tar.gz`, `pagezero_X.Y.Z_<arch>.deb` (Debian, Ubuntu) or an AppImage (`pagezero-X.Y.Z-linux-x86_64.AppImage`, `pagezero-X.Y.Z-linux-aarch64.AppImage`) |

## Install and first run

The builds are not signed with a certificate the systems trust, so macOS and
Windows warn on the first start. That is expected.

- **macOS** (ad-hoc signed, not notarized): drag `PageZero.app` to
  Applications and double-click it once. On macOS 15 Sequoia and later open
  System Settings > Privacy & Security, click **Open Anyway** and confirm.
  Or in Terminal: `xattr -dr com.apple.quarantine /Applications/PageZero.app`.
  On macOS 13 and 14, right-click > Open works too. Repeat after each update.
- **Windows**: SmartScreen shows "Windows protected your PC". Click **More
  info**, then **Run anyway**.
- **Linux**: `tar xzf` and run `./pagezero`, or
  `sudo apt install ./pagezero_X.Y.Z_amd64.deb`, or `chmod +x` the AppImage
  and run it (with no FUSE, run it with `--appimage-extract-and-run`).

Then install VICE (below) and follow
[A first session](docs/manual.md#4-a-first-session) in the manual. Step by
step instructions for every system are in
[Installing and starting](docs/manual.md#3-installing-and-starting); the
manual is also inside every package as `MANUAL.md`.

## Requirements

- **VICE** 3.10 or later (`x64sc`), installed separately, for running and
  debugging. PageZero ships no emulator and no ROMs; it uses the ROMs of your
  VICE installation. See [VICE and the ROMs](docs/manual.md#5-vice-and-the-roms).
- **Optional tools**, only for the languages that need them: ACME, 64tass,
  KickAssembler (Java), ca65, DASM, cc65, oscar64, llvm-mos, Prog8 (Java). BASIC
  V2, structured BASIC, the built-in assembler, disk images and the graphics
  editors need nothing else. See
  [Languages and tools](docs/manual.md#7-languages-and-tools).
- A screen of at least 640x480; the window cannot be made smaller.
- Linux needs working X11 or Wayland with OpenGL ES / EGL or Vulkan drivers,
  and ALSA or PulseAudio for sound.

## Documentation

| Document | For |
| --- | --- |
| [User manual](docs/manual.md) | Installing, using and configuring PageZero |
| [Specification, English](docs/spec-en.md) | The design: goals, architecture, features, roadmap |
| [Specyfikacja, po polsku](docs/spec-pl.md) | The original specification, in Polish |
| [Changelog](CHANGELOG.md) | What changed in each version |
| [Release and packaging](docs/release.md) | How the packages are built and published |
| [Third-party notices](THIRD_PARTY_NOTICES.md) | Licences of the code and data PageZero includes |
| [Handover notes](docs/HANDOVER.md) | Developer notes: state of the code, decisions, what is left |

More reference documents for developers are in [`docs/`](docs/): the
[BASIC dialects](docs/basic-dialects.md), [C compilers](docs/c-compilers.md),
[SID engine](docs/sid.md), [music tools](docs/music.md),
[profiler](docs/profiler.md), [cartridges](docs/cartridges.md),
[Ultimate support](docs/ultimate.md), [zpasm](docs/zpasm.md) and the
[1.0 audit](docs/audit-1.0.md).

## Building from source

You need Go (the version in [`go.mod`](go.mod)) and a C and C++ compiler,
because the SID engine and the audio output are built with cgo. On macOS
install the Xcode command line tools. On Linux install `gcc`, `g++`,
`pkg-config` and the Wayland, X11, EGL/GLES, Vulkan and ALSA development
packages (the list is in [`.github/workflows/ci.yml`](.github/workflows/ci.yml); that workflow runs only when started by hand, see below).
For Windows packages see [Release and packaging](docs/release.md).

```sh
go build -o dist/pagezero ./cmd/pagezero
dist/pagezero game.bas                    # open a file or a project folder
go test ./...                             # or: go run ./tools/verify
go run ./tools/bench -bin dist/pagezero   # the lightness budgets
```

The budgets: cold start under 400 ms, RAM under 75 MB without a project (120 MB
with a 50-file project), no CPU when idle, a binary under 40 MB. Tests that
need VICE are opt-in (`PAGEZERO_VICE_TESTS=1`). Packages are built locally with
`go run ./tools/release`. Everything is verified locally: there is no CI on
push. `.github/workflows/ci.yml` can be started by hand (`workflow_dispatch`)
and builds and tests on Linux, Windows and macOS runners.

## Status

Version **1.6.0** (2026-12-22); see the
[changelog](CHANGELOG.md). 1.6 is a reliability release after twelve broad
audits of 1.5: git staging keeps files byte for byte, special files never hang
the window, undo has memory limits in every editor, VICE and other emulator
sessions end cleanly, large or unusual source files stay fast, the agent
interface refuses risky writes, and more messages are translated. 1.5 opened
the IDE to other tools and added new ways to look at your code: a command line
and an agent interface, bookmarks, snippets, macros and local history, Frame
X-ray, Flow and Record Animation for debugging, more packers, Spindle trackmo
builds, a zero page allocator, and sending programs to real hardware. See
[New in 1.5](#new-in-15).
Not done yet: Apple notarization and
Windows code signing. The Windows Recycle Bin undo, the volume trash on a second drive, the Linux Ctrl+Alt keys and the
Ctrl+Tab switcher on Windows and Linux were not tried on real systems. The manual's last section,
[What was and was not verified](docs/manual.md#25-what-was-and-was-not-verified),
says which parts were tried on real systems and tools.

PageZero is the successor of the C64 Studio plugin for the Untitled 3000
editor. C64 ROM images are never part of this repository or any release.

## Licence

PageZero is free software: you can redistribute it and/or modify it under the
terms of the GNU General Public License as published by the Free Software
Foundation, either version 3 of the License, or (at your option) any later
version (GPL-3.0-or-later). See [`LICENSE`](LICENSE) and
[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).
