# PageZero

[![Release](https://img.shields.io/github/v/release/pstankiewicz/pagezero)](https://github.com/pstankiewicz/pagezero/releases/latest)
[![Licence: GPL-3.0-or-later](https://img.shields.io/badge/licence-GPL--3.0--or--later-blue)](LICENSE)

**A lightweight, standalone IDE for the Commodore 64 (and the VIC-20,
Plus/4, C128, Commander X16 and MEGA65). Everything for the C64. Nothing else.**

One native program for macOS, Windows and Linux: edit, build, run and debug
C64 programs in BASIC, 6502 assembly, C or Prog8, draw graphics, play SID
music, and step through your code in VICE. Written in Go with the
[Gio](https://gioui.org) GUI toolkit. No Electron, no telemetry, no accounts.

**Built for AI agents too.** `pagezero mcp` is a built-in MCP server: an agent
such as Claude Code edits, builds, tests, runs and debugs your project in VICE,
reads the C64 screen, types keys into the running program and replays game
tests, all on your machine with no network listener
([manual 3.5](docs/manual.md#35-ai-agents-mcp)).

![PageZero stopped at a breakpoint in an interrupt handler, with registers and the I/O chips](docs/images/debugger.png)

*PageZero debugging a small demo project through VICE. All screenshots show
synthetic data.*

## Contents

[Compared](#pagezero-and-other-c64-tools) · [Features](#features) · [New in 1.10](#new-in-110) · [New in 1.9](#new-in-19) · [New in 1.8](#new-in-18) · [New in 1.7](#new-in-17) · [Gallery](#gallery) · [Download](#download) · [Install and first run](#install-and-first-run) ·
[Requirements](#requirements) · [Documentation](#documentation) ·
[Building from source](#building-from-source) · [Status](#status) · [Licence](#licence)

## PageZero and other C64 tools

✅ yes · ◐ partly · ❌ not found in the tool's documentation

| | **PageZero** | C64 Studio | CBM prg Studio | VS64 (VS Code) | Retro Debugger | TRSE | C64 Dev Machine |
| --- | :-: | :-: | :-: | :-: | :-: | :-: | :-: |
| Native on macOS, Windows and Linux (also arm64) | ✅ | ❌ | ❌ | ✅ | ✅ | ✅ | ✅ |
| Built-in C64 emulator in the editor window (no VICE needed to run) | ✅ | ❌ | ◐ | ❌ | ✅ | ✅ | ✅ |
| Free and open source | ✅ | ✅ | ◐ | ✅ | ✅ | ✅ | ❌ |
| MCP server for AI agents: build, test, run, debug, read the screen | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ | ◐ |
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
| **AI agents (MCP)** | `pagezero mcp`: an agent reads and writes the project, builds, runs unit and game tests, runs and debugs in VICE, reads the screen and types keys; standard input and output only, no network listener |
| **Assistants and tutorials** | A BASIC assistant, a machine code assistant, built-in help pages and step-by-step tutorials |
| **Localisation** | English and Polish interface; the language follows the system or `-lang` |

The full list, with every menu and setting, is in the [user manual](docs/manual.md).

## New in 1.10

- BASIC line cost in the editor gutter, with no build: the address, LIST length and bytes of each BASIC line, for BASIC, dialect and structured BASIC files.
- BASIC line profile (Debug > Profiler > Profile BASIC Lines): exact on the built-in emulator (every cycle counted for the line being run, ROM routines included), sampled under the VICE debugger. Heat in the gutter, a sortable BASIC Profile panel, and a profile per SUB, PROC and FUNCTION.
- More for AI agents over MCP: `basic_cost` (static cost and profile of every BASIC line), `profile`, `answer_keys` for BASIC GET and INPUT, `warp`, `ti` (set the jiffy clock), a short warnings summary, and the screen as a PNG drawn from memory with PETSCII graphics as Unicode.
- `pagezero -version` shows the commit and its date.
- Game tests also start pure BASIC programs.
- Structured BASIC: constant `if` conditions emit no test, `const` takes constant expressions, `var const` declares a constant that stays a variable, constant arithmetic is folded, shorter code, and fewer false warnings.

- 1.10.1: MCP `run` never leaves VICE stopped after `warp` or `ti` and keeps your breakpoints; answers from a stopped emulator are clear; profiles carry file names and SUB spans.
- 1.10.2: MCP `write_memory` and `basic_heap`; stops show the ROM routine and BASIC line; BASIC-only calls pick the BASIC target; long VICE monitor lines work in profiles; `answer_keys` waits for the last key.
- 1.10.3: structured BASIC no longer writes a long variable name next to a SUB of the same name; the BASIC memory estimate shows at build; a LIST line over 80 characters is a warning; MCP gets `vice_log`, a sound device setting with `sound`, and an idle timeout.
- 1.10.4: MCP `run` takes `preload` and targets a `preload` key; a target `needs` other targets; loops whose back-jump scans many lines get an info and show in `basic_cost`; asm tests get `ram[...]`; profiles count BASIC variable lookups; structured BASIC folds constant AND/OR. Game tests take `max_frames` and `[[screenshot]]`; MCP keeps the emulator when monitor answers are slow, says why an emulator ended, and a paused `screen` png is the real frame.
- 1.10.5: MCP `export_listing` and a slimmer `listing`; `defines` and `profile` on `build`, `run`, `listing` and `export_listing` for release builds in one call; `run` takes `boot` (`attach`) and `type_after_boot`; data-only preload items; implicit consts from defines in structured BASIC; `read_memory` to a file; MCP `type_in_check`; the game test joystick no longer changes the RAM under the CIA; the undefined-name warning no longer fires for names in included files.
- 1.10.6: MCP `screen` takes `border` (the picture with the VICE border); `run` and `game_test` take `vicii_model`, and a new `[emulator] vicii_model` setting.
- 1.10.7: cartridge chips take `offset`, `length` and `spread`, and a chip file made by another target is built first; `disk8` and `drive8` for `run`, `game_test` and target keys; game tests for cartridges; MCP-started VICE ignores the host keyboard (`host_keys`) and `run` reports BREAK at start; `read_memory` and `registers` on a running program say to pause first.
- 1.10.8: cartridge runs in VICE attach a private copy with write-back off, so the built `.crt` never changes; MCP `drive` and the game test `drive8 = "off"`/`"on"` step; a VICE with drive 8 switched off is not reused by `run`.
- 1.10.9: disk targets take `interleave` (1-16 on d64/d71, 1-39 on d81), also per `programs` and `files` entry; game tests count all failed assertions and list the first 256 (was 16).

The full list is in the [changelog](CHANGELOG.md).

## New in 1.9

- AI agents get more eyes and hands over the MCP server: `screen` and `wait_for_screen` read the text screen, `type` types keys into the running program, `listing` returns the BASIC listing, and `game_test` replays game tests in VICE.
- `#pack off` and `#pack on` in structured BASIC control line packing.
- Move Line Up and Down and Duplicate Line in the editor; bookmarks, breakpoints and folds follow moved lines and undo.
- The window opens at the size and place it had when closed.
- New Git panel operations: rename a branch, new branch from here, check out a tag, and right-click menus on branches, tags and stashes.
- Debug in the built-in emulator, and several debugger fixes.

The full list is in the [changelog](CHANGELOG.md).

## New in 1.8

- A visual review of the whole interface: many panels, toolbars and dialogs now use the same buttons, icons, tooltips and spacing, and text no longer gets cut off in narrow panels.
- One Variables tab in the debugger, with Locals, Globals and All; All also holds your Watch rows and refreshes them live while the program runs.
- Bottom panels collapse to a strip when the editor would get too small, instead of the oldest panel being closed; click the strip to open it again. Find in Files, References, Bookmarks and Local History share one tabbed area.
- New Project has a filter field and marks the recommended template; Enter creates the project once a name is typed. Settings has a row of category buttons.
- The View menu has Language and Focus submenus, and Debug Panels and Options work without a debug session.
- Polish wording: tabs are "karta" and code bookmarks are "zakładka". On macOS, Open Folder is Cmd+Shift+K.
- Memory fixes: closing a document frees what the assistant kept for it, so long sessions stay small.

The full list is in the [changelog](CHANGELOG.md).

## New in 1.7

- A built-in C64 emulator ([section 5.1](docs/manual.md#51-the-built-in-emulator)): Build and Run in Built-in Emulator runs the program in a panel under the editor, with sound, keyboard and joystick, without starting VICE. The project folder or a D64, D71 or D81 image is drive 8, and SAVE writes back to it. It is fast and less exact than VICE, which stays the choice for debugging, fast loaders and cartridges. The C64 ROMs come from your VICE install or from files you choose.
- Keys go where you expect: a focused panel (the C64 screen, the hex view, the graphics editors, the file tree) keeps the keys it uses, F12 or Back to editor gives the keyboard back, and dialogs block the editor's shortcuts.
- Lists scroll with the mouse wheel over their rows, scroll bars can be dragged, panes can be resized from the keyboard, and Git, local history, Bookmarks and References rows have right-click menus.
- Clearer colours: code stays readable on a selection in every theme, and disabled text is easier to read.
- Git: stage or unstage only some lines of a new or deleted file.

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

Version **1.10.9** (2027-01-02); see the
[changelog](CHANGELOG.md). 1.10.9 adds the disk target `interleave` key and reports all failed game test assertions (the first 256 listed). 1.10.8 runs cartridges from a private copy so the built `.crt` never changes, and adds the MCP `drive` tool and the game test `drive8` step. 1.10.7 adds cartridge chip `offset`, `length` and `spread`, `disk8` and `drive8`, game tests for cartridges and `host_keys`, and fixes MCP `run` taking host keys and the misleading answer of `read_memory` and `registers` on a running program. 1.10.6 adds the MCP `screen` `border` option and a VIC-II model choice (`vicii_model`) for `run` and `game_test` and in the settings. 1.10.5 adds MCP `export_listing`, a slimmer `listing`, `defines` and `profile` for one-call release builds, `boot` and `type_after_boot` for `run`, data-only preload items, implicit consts from defines in structured BASIC, `read_memory` to a file and `type_in_check`, and fixes the game test joystick (the RAM under the CIA is no longer changed) and undefined-name warnings for included files. 1.10.4 adds target `needs`, `preload` for runs, a loop back-jump cost info, `ram[...]` in asm tests, longer game tests with screenshots, and fixes MCP sessions lost under load. 1.10.3 adds a BASIC memory estimate at build, a LIST line-length warning, and MCP `vice_log`, `sound` and an idle timeout. 1.10.2 adds MCP `write_memory` and `basic_heap` and fixes several MCP stop, profile and key issues. 1.10.1 fixes MCP `run` with `warp` and `ti`. 1.10 shows the cost of every BASIC line in the
editor and profiles BASIC programs (exactly on the built-in emulator), gives
agents `basic_cost`, `profile` and `answer_keys`, and makes structured BASIC
fold constants and produce shorter code. 1.9 gives AI agents screen, typing and listing
tools, adds Move Line and Duplicate Line, a `#pack` directive for structured
BASIC, a window that remembers its size and place, more Git operations and
debugger fixes. 1.8 is a visual review of 1.7: consistent buttons,
icons and tooltips, one Variables tab, bottom panels that collapse instead of
closing, a New Project filter and tidier menus. 1.7 adds a built-in C64 emulator next to VICE: run
a program in a panel under the editor, with sound, keyboard, joystick and a
virtual drive 8, without starting VICE. It also sends keys to the focused
panel, scrolls every list with the wheel, and keeps code colours readable on
selections. 1.6 is a reliability release after twelve broad
audits of 1.5: git staging keeps files byte for byte, special files never hang
the window, undo has memory limits in every editor, VICE and other emulator
sessions end cleanly, large or unusual source files stay fast, the agent
interface refuses risky writes, and more messages are translated. 1.5 opened
the IDE to other tools and added new ways to look at your code: a command line
and an agent interface, bookmarks, snippets, macros and local history, Frame
X-ray, Flow and Record Animation for debugging, more packers, Spindle trackmo
builds, a zero page allocator, and sending programs to real hardware. See
[New in 1.10](#new-in-110).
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
