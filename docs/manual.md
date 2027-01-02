# PageZero user manual

Version 1.10.9. PageZero is a standalone IDE for the Commodore 64: an editor,
BASIC, assembler, C and Prog8 builds, a debugger on top of the VICE emulator,
graphics editors, a SID player, music tools and more, in one native program.
The program contains no C64 ROM and no emulator; it uses your own VICE.

This manual is shipped in every package (as `MANUAL.md`) and is also in the
source tree as `docs/manual.md`. Everything in it was taken from the code and
the documents in `docs/`. Where something was never tried on a real machine,
it says so (see [section 25](#25-what-was-and-was-not-verified)). Links to
other documents point to the project's GitHub repository, so they also work
from the copy inside a package.

New here? Read [3. Installing and starting](#3-installing-and-starting), then
[4. A first session](#4-a-first-session). The full design is in the
specification, in [English](https://github.com/pstankiewicz/pagezero/blob/main/docs/spec-en.md)
and in [Polish](https://github.com/pstankiewicz/pagezero/blob/main/docs/spec-pl.md).

Contents:

1. [System requirements](#1-system-requirements)
2. [The packages](#2-the-packages)
3. [Installing and starting](#3-installing-and-starting)
    - 3.1 [macOS](#31-macos)
    - 3.2 [Windows](#32-windows)
    - 3.3 [Linux](#33-linux)
    - 3.4 [Command line](#34-command-line)
    - 3.5 [AI agents (MCP)](#35-ai-agents-mcp)
    - 3.6 [Other editors (language server)](#36-other-editors-language-server)
    - 3.7 [Debugging from other editors (DAP)](#37-debugging-from-other-editors-dap)
    - 3.8 [Version history](#38-version-history)
4. [A first session](#4-a-first-session)
5. [VICE and the ROMs](#5-vice-and-the-roms)
    - 5.1 [The built-in emulator](#51-the-built-in-emulator)
6. [Settings](#6-settings)
    - 6.1 [The settings dialog (`File > Settings`)](#61-the-settings-dialog-file--settings)
    - 6.2 [Themes](#62-themes)
7. [Languages and tools](#7-languages-and-tools)
    - 7.1 [Assemblers](#71-assemblers)
    - 7.2 [C](#72-c)
    - 7.3 [Prog8 and MOSpeed (Java)](#73-prog8-and-mospeed-java)
    - 7.3a [Turbo Rascal (TRSE)](#73a-turbo-rascal-trse)
    - 7.4 [BASIC dialects](#74-basic-dialects)
    - 7.5 [Other external programs](#75-other-external-programs)
    - 7.6 [The BASIC assistant](#76-the-basic-assistant)
    - 7.7 [The machine code assistant](#77-the-machine-code-assistant)
    - 7.8 [Help pages, hints and tutorials](#78-help-pages-hints-and-tutorials)
    - 7.8a [The example library (`Help > Examples...`)](#78a-the-example-library-help--examples)
    - 7.8b [Encyclopedia](#78b-encyclopedia)
    - 7.8c [Game routines (`Help > Game Routines...`)](#78c-game-routines-help--game-routines)
    - 7.9 [Tools and emulators](#79-tools-and-emulators)
    - 7.10 [durexForth and languages that run inside the C64](#710-durexforth-and-languages-that-run-inside-the-c64)
        - [Commodore 64 Logo](#commodore-64-logo)
    - 7.11 [COMAL 80](#711-comal-80)
    - 7.12 [Pascal (Oxford Pascal and Pascal 64)](#712-pascal-oxford-pascal-and-pascal-64)
8. [Projects (`pagezero.toml`)](#8-projects-pagezerotoml)
    - 8.1 [Top level](#81-top-level)
    - 8.2 [Targets](#82-targets)
    - 8.3 [Templates](#83-templates)
    - 8.4 [Building](#84-building)
    - 8.5 [Packing a program (exomizer and others)](#85-packing-a-program-exomizer-and-others)
        - [Compare Packers](#compare-packers)
    - 8.6 [Incremental build](#86-incremental-build)
    - 8.7 [One file for a project (`.pzproj`) and portability](#87-one-file-for-a-project-pzproj-and-portability)
    - 8.8 [VIC-20 projects](#88-vic-20-projects)
    - 8.9 [Plus/4 and C128 projects](#89-plus4-and-c128-projects)
    - 8.10 [Commander X16 projects](#810-commander-x16-projects)
    - 8.11 [MEGA65 projects](#811-mega65-projects)
        - [Debugging on the MEGA65](#debugging-on-the-mega65)
    - 8.12 [Moving from C64 Studio or CBM prg Studio](#812-moving-from-c64-studio-or-cbm-prg-studio)
    - 8.13 [Variables: the zero page and memory allocator (`vars.toml`)](#813-variables-the-zero-page-and-memory-allocator-varstoml)
    - 8.14 [IRQ loaders and trackmo builds (Spindle)](#814-irq-loaders-and-trackmo-builds-spindle)
9. [The window and the editor](#9-the-window-and-the-editor)
    - 9.1 [The Git panel](#91-the-git-panel)
    - 9.2 [Snippets](#92-snippets)
    - 9.3 [Bookmarks](#93-bookmarks)
    - 9.4 [Local history](#94-local-history)
    - 9.5 [Keyboard macros](#95-keyboard-macros)
    - 9.6 [Changes made outside the editor](#96-changes-made-outside-the-editor)
10. [The 6502 panel, memory map and gutter](#10-the-6502-panel-memory-map-and-gutter)
    - 10.1 [6502 unit tests](#101-6502-unit-tests)
    - 10.1a [Game tests (recorded input)](#101a-game-tests-recorded-input)
    - 10.2 [The 6502 scratchpad](#102-the-6502-scratchpad)
    - 10.3 [Problems: Tests Only](#103-problems-tests-only)
11. [Debugger](#11-debugger)
    - 11.1 [Debugging drive code](#111-debugging-drive-code)
    - 11.2 [Record Animation](#112-record-animation)
    - 11.3 [VIC lines](#113-vic-lines)
12. [Profiler and raster timeline](#12-profiler-and-raster-timeline)
    - 12.0 [Small debug comforts](#120-small-debug-comforts)
    - 12.1 [Code coverage](#121-code-coverage)
    - 12.2 [The Flow view](#122-the-flow-view)
    - 12.3 [The Frame X-ray](#123-the-frame-x-ray)
    - 12.4 [BASIC line profile](#124-basic-line-profile)
13. [Documentation of every memory cell](#13-documentation-of-every-memory-cell)
14. [Graphics editors](#14-graphics-editors)
    - 14.1 [FLI pictures](#141-fli-pictures)
    - 14.2 [FLI and NUFLI in the editor](#142-fli-and-nufli-in-the-editor)
    - 14.3 [Tile/map projects (CharPad)](#143-tilemap-projects-charpad)
    - 14.4 [Sprite multiplexer](#144-sprite-multiplexer)
    - 14.5 [Exports as a program, as C and as bytes](#145-exports-as-a-program-as-c-and-as-bytes)
    - 14.6 [The same asset in two groups](#146-the-same-asset-in-two-groups)
    - 14.7 [Keyboard](#147-keyboard)
- 14b. [Programmer's tools](#14b-programmers-tools)
- 14c. [User scripts (Lua)](#14c-user-scripts-lua)
15. [Music and SID](#15-music-and-sid)
    - 15.1 [The SID panel (`View > SID`)](#151-the-sid-panel-view--sid)
    - 15.2 [HVSC browser](#152-hvsc-browser)
    - 15.3 [SID keyboard](#153-sid-keyboard)
    - 15.4 [Music tools and menu](#154-music-tools-and-menu)
    - 15.5 [Music in the project](#155-music-in-the-project)
    - 15.6 [Trackers](#156-trackers)
    - 15.7 [SID chips in a run](#157-sid-chips-in-a-run)
    - 15.8 [Sound effects editor](#158-sound-effects-editor)
    - 15.9 [SID registers while debugging](#159-sid-registers-while-debugging)
16. [Disk images and cartridges](#16-disk-images-and-cartridges)
    - 16.1 [Disk images (`.d64`, `.d71`, `.d81`) and tapes (`.t64`, `.tap`)](#161-disk-images-d64-d71-d81-and-tapes-t64-tap)
    - 16.2 [Cartridges (`.crt`)](#162-cartridges-crt)
    - 16.3 [The `.prg` inspector](#163-the-prg-inspector)
    - 16.4 [Open .prg as Project](#164-open-prg-as-project)
17. [Ultimate 64 and 1541 Ultimate II+](#17-ultimate-64-and-1541-ultimate-ii)
    - 17.1 [TeensyROM, SD cards and a real 1541](#171-teensyrom-sd-cards-and-a-real-1541)
18. [Trusted folders](#18-trusted-folders)
19. [Keyboard shortcuts](#19-keyboard-shortcuts)
20. [Language of the interface (English and Polish)](#20-language-of-the-interface-english-and-polish)
    - 20.1 [Accessibility (screen readers)](#201-accessibility-screen-readers)
21. [Where files live](#21-where-files-live)
22. [Troubleshooting](#22-troubleshooting)
23. [Uninstalling](#23-uninstalling)
24. [Not in this version](#24-not-in-this-version)
25. [What was and was not verified](#25-what-was-and-was-not-verified)

Quick links: [installing](#3-installing-and-starting) · [a first session](#4-a-first-session) · [shortcuts](#19-keyboard-shortcuts) · [troubleshooting](#22-troubleshooting)

## 1. System requirements

| System | Requirement |
| --- | --- |
| macOS | macOS 13 (Ventura) or later, Apple silicon (arm64) or Intel (amd64). The program draws with Metal. |
| Windows | 64-bit Windows, amd64 or arm64 (Windows 10 or later). The program draws with Direct3D 11. |
| Linux | amd64 or arm64. Debian 12 (glibc 2.36) is the oldest system the packages are built for. X11 or Wayland, and OpenGL ES / EGL or Vulkan drivers. For sound (the SID player) the system's ALSA or PulseAudio library (`libasound2` or `libpulse0` on Debian), which PageZero loads when it opens an audio output. |

You also need, for most work, the VICE emulator ([section 5](#5-vice-and-the-roms)). Other tools
(assemblers, C compilers, Java) are optional and depend on the language you
use ([section 7](#7-languages-and-tools)). BASIC V2, structured BASIC, the built-in assembler (zpasm),
disk images, cartridges and the graphics editors need nothing else besides
VICE for running.

Memory and speed goals of the program: it starts in under 400 ms, uses under
75 MB of RAM without a project (under 120 MB with a 50-file project) and uses
no CPU when idle.

## 2. The packages

A release has these files, with `X.Y.Z` the version and a `SHA256SUMS` file
that lists their checksums:

| File | What it is |
| --- | --- |
| `pagezero-X.Y.Z-macos-universal.dmg` | macOS disk image with `PageZero.app` (arm64 and x86_64 in one app), a link to `Applications`, a `README.txt`, this manual and the licenses |
| `pagezero-X.Y.Z-windows-amd64.zip`, `pagezero-X.Y.Z-windows-arm64.zip` | Windows: a folder with `pagezero.exe`, README, manual, licenses. No installation needed. |
| `pagezero-X.Y.Z-windows-amd64-setup.exe`, `pagezero-X.Y.Z-windows-arm64-setup.exe` | Windows installer for the current user: no administrator rights, Start menu shortcut, uninstaller |
| `pagezero-X.Y.Z-linux-amd64.tar.gz`, `pagezero-X.Y.Z-linux-arm64.tar.gz` | Linux: the binary, a `.desktop` file, icons, README, manual, licenses |
| `pagezero_X.Y.Z_amd64.deb`, `pagezero_X.Y.Z_arm64.deb` | Debian and Ubuntu package: `/usr/bin/pagezero`, desktop entry, icons, documentation |
| `pagezero-X.Y.Z-linux-x86_64.AppImage`, `pagezero-X.Y.Z-linux-aarch64.AppImage` | Linux AppImage |

Every package has `LICENSE` (GPL-3.0-or-later), `THIRD_PARTY_NOTICES.md` and
`LICENSES-THIRD-PARTY.txt`. No package holds VICE, a ROM image or any
Commodore software.

To check a download, compare its checksum with the line in `SHA256SUMS`:

    shasum -a 256 pagezero-X.Y.Z-macos-universal.dmg      # macOS, Linux
    Get-FileHash pagezero-X.Y.Z-windows-amd64.zip         # Windows PowerShell

## 3. Installing and starting

The builds are not signed with a certificate that macOS or Windows trust
(PageZero has no Apple Developer ID and no Windows code-signing certificate),
so both systems warn on the first start. The warnings are expected. The steps
below get past them. Only do this with a package you got from the place you
trust and whose checksum matches.

The short version:

| System | Install | First start |
| --- | --- | --- |
| macOS | Drag `PageZero.app` from the `.dmg` to `Applications`. | Double-click it, then `System Settings` > `Privacy & Security` > `Open Anyway` ([3.1](#31-macos)). Or run `xattr -dr com.apple.quarantine /Applications/PageZero.app`. |
| Windows | Unzip the `.zip`, or run `setup.exe`. | SmartScreen: `More info` > `Run anyway` ([3.2](#32-windows)). |
| Linux | `tar xzf`, or `sudo apt install ./pagezero_X.Y.Z_amd64.deb`, or `chmod +x` the AppImage. | Run `pagezero` ([3.3](#33-linux)). |

Then install VICE ([section 5](#5-vice-and-the-roms)); PageZero ships no
emulator and no ROMs.

The window cannot be made smaller than 640 by 480 dp. Every dialog fits it,
and the command palette shows fewer rows in a low window.

### 3.1 macOS

1. Open the `.dmg` and drag `PageZero.app` to the `Applications` folder.
   Eject the disk image.
2. The app carries only an ad-hoc signature (`codesign -s -`) and is not
   notarized. Apple notarization and a Developer ID signature need a paid
   Apple Developer account, which this project does not have. The ad-hoc
   signature is enough for the app to run on Apple silicon, but Gatekeeper
   blocks the first start of anything downloaded that is not notarized.
   Choose the section for your macOS version.

**macOS 15 Sequoia and later (also 26):** right-click, Open no longer skips
Gatekeeper. Use System Settings.

1. In Finder open `Applications` and double-click `PageZero.app`. macOS shows
   a message that "PageZero" cannot be opened because Apple cannot check it.
   Click `Done` (or `OK`); do not move it to the Bin.
2. Open Apple menu > `System Settings` > `Privacy & Security`.
3. Scroll down to the `Security` section. It now says that "PageZero" was
   blocked to protect your Mac. Click `Open Anyway`.
4. Confirm with your password or Touch ID.
5. A last dialog asks again whether to open it. Click `Open Anyway` (or
   `Open`). PageZero starts.

From then on, PageZero opens normally with a double-click. The button in
`Privacy & Security` stays there for about an hour after the failed attempt,
so do step 2 soon after step 1. If it is gone, try to open the app again.

**Alternative for every macOS version, in Terminal:** remove the quarantine
mark that the download put on the app.

    xattr -dr com.apple.quarantine /Applications/PageZero.app

Then double-click the app. (`-d` removes the attribute, `-r` does it for every
file inside the app.) If you opened the app from the disk image or from
another folder, use that path instead.

**macOS 13 Ventura and 14 Sonoma:** in Finder, right-click (or Control-click)
`PageZero.app`, choose `Open`, then `Open` again in the dialog. This once-only
step makes macOS remember your choice. If it refuses, use the
`Privacy & Security` > `Open Anyway` way above (it exists in these versions
too) or the `xattr` command.

**How to check what you have.** These are only for a look; they do not change
anything:

    codesign -dv /Applications/PageZero.app
    spctl -a -vv /Applications/PageZero.app
    xattr /Applications/PageZero.app

- `codesign -dv` prints `Signature=adhoc` (and no `Authority` lines). That is
  the ad-hoc signature, as intended.
- `spctl -a -vv` prints `rejected`. That is expected for an ad-hoc signed,
  not notarized app, and it is the reason for the steps above. It does not
  mean the app is damaged. After you allowed the app it may still say
  `rejected`; what counts is that the app starts.
- `xattr` lists `com.apple.quarantine` while the app is still quarantined and
  nothing (or other attributes) after the steps above.

**After each update.** Every new download is quarantined again, so repeat the
steps for the new version: put the new `PageZero.app` in `Applications`
(replace the old one), then open it once, use `Open Anyway` (or the `xattr`
command). Your settings and projects are not touched by an update ([section 21](#21-where-files-live)).

If macOS says that the app is "damaged and can't be opened", the quarantine
mark is the cause; run the `xattr` command above.

If you got the app from somebody who signed and notarized it with their own
Developer ID, none of this is needed.

**Starting from the Terminal.** The program inside the app can be started
with options ([section 20](#20-language-of-the-interface-english-and-polish)):

    /Applications/PageZero.app/Contents/MacOS/pagezero -version
    /Applications/PageZero.app/Contents/MacOS/pagezero ~/projects/mygame

**Held keys.** A held letter repeats in PageZero, in Vim mode too (hold `j`
to move down). The press-and-hold accent popup of macOS (hold `l` for `ł`) is
off in PageZero; type accented letters with the Option keys of your keyboard
layout (for example Option+A for `ą` on the Polish layout) or with dead keys.

### 3.2 Windows

**The `.zip`:** unzip the folder anywhere (for example `C:\Tools\PageZero`) and
double-click `pagezero.exe`. There is nothing to install. To get a shortcut,
right-click `pagezero.exe` > `Show more options` > `Send to` > `Desktop`, or
pin it to the Start menu.

**The installer (`pagezero-X.Y.Z-windows-<arch>-setup.exe`):** run it. It
installs for the current user only, into
`%LOCALAPPDATA%\Programs\PageZero` (you can pick another folder), needs no
administrator rights, adds `PageZero` to the Start menu and an entry to
`Settings` > `Apps` for uninstalling. Start PageZero from the Start menu.

**SmartScreen.** Because the files are not signed with a certificate that
Windows trusts, Windows Defender SmartScreen may show "Windows protected your
PC" on the first start of the installer or of `pagezero.exe`. Click
`More info`, then `Run anyway`. If a file you downloaded is blocked, you can
also right-click it > `Properties` and tick `Unblock` before opening (for a
`.zip`, do this before unzipping). Use the amd64 package on Intel and AMD
computers and the arm64 package on Windows for ARM.

The program has no console window; messages are shown in the window (status
bar, Problems panel). Windows is not asked for any other permission.

### 3.3 Linux

**`.tar.gz`:** unpack it and run the binary.

    tar xzf pagezero-X.Y.Z-linux-amd64.tar.gz
    cd pagezero-X.Y.Z-linux-amd64
    ./pagezero

To add it to the application menu, copy `pagezero` to a folder on your `PATH`
(for example `~/.local/bin`), `pagezero.desktop` to
`~/.local/share/applications` and the contents of the `icons` folder to
`~/.local/share/icons/hicolor`.

**`.deb` (Debian, Ubuntu and relatives):**

    sudo apt install ./pagezero_X.Y.Z_amd64.deb

`apt` fetches the libraries the package needs. The package suggests `vice`
and recommends `libvulkan1`, `libgl1-mesa-dri` and `libasound2` or
`libpulse0`. Start `pagezero` from the application menu or a terminal. The
documentation is in `/usr/share/doc/pagezero/`.

**AppImage:** make it executable and run it.

    chmod +x pagezero-X.Y.Z-linux-x86_64.AppImage
    ./pagezero-X.Y.Z-linux-x86_64.AppImage

If your system has no FUSE, run it with `--appimage-extract-and-run`.

On every Linux package the program uses the graphics libraries of your system
(X11 or Wayland, OpenGL ES / EGL or Vulkan), so working graphics drivers are
needed.

### 3.4 Command line

PageZero builds, tests and runs a project without opening a window. This is
for Makefiles, scripts and a local check before a commit. The commands use the
same build, 6502 test and launch code as the IDE, so a result on the command
line is the result in the IDE.

    pagezero build [project-dir] [-target name] [-rebuild] [-json]
    pagezero test  [project-dir] [-target name] [-run pattern] [-json]
    pagezero run   [project-dir] [-target name]
    pagezero help [command]

`project-dir` is the folder that holds `pagezero.toml` (or the path of that
file); it defaults to the current folder. Flags and the folder may come in any
order. A folder that is called `build`, `test`, `run` or `help` opens in the
window as `pagezero ./build`. `pagezero -h` lists the commands too, and
`-version` and the other flags of the window mode work as before.

- `build` builds the target (the first one unless `-target` names another)
  the way `Build > Build` does, including the incremental build: when
  nothing changed it says "up to date". `-rebuild` builds again anyway.
  The program goes to the target's `output`, `build/<name>.prg` by default.
- `test` runs the 6502 unit tests ([section 10.1](#101-6502-unit-tests)) of
  the assembler sources of the project on the built-in 6502 core, without
  VICE. Without `-target` it takes every target that has an assembler source.
  A project that the built-in assembler cannot read (KickAssembler, ca65,
  DASM) is built first, and the tests run on that program, as in the IDE.
  `-run pattern` runs only the tests whose name contains the pattern (any case).
  Tests that call into the BASIC or KERNAL need the ROMs of your VICE
  ([section 5](#5-vice-and-the-roms)); without them such a test is a warning,
  not a failure. A project without tests is not an error: the command says
  "No tests found". The game tests of the IDE need VICE and are not run here
  (the MCP tool `game_test` runs them, [section 3.5](#35-ai-agents-mcp)).
- `run` builds, starts VICE for the project's machine the way `Build > Build
  and Run` does (a BASIC or machine code program is watched for run time
  errors by the same code) and waits until the emulator ends, because the
  emulator is a child of the command and ends with it. Close the emulator or
  press Ctrl+C. There is no debugger. Put `&` after the command in a shell to
  go on working. The emulator and its ROMs come from your settings, as in
  the IDE; if it is not set the command says so and asks you to open
  PageZero and choose Tools.

**Language.** The command line speaks the language of the app: the `language`
key in the `[ui]` table of `settings.toml` (for example `[ui]` then
`language = "pl"`; a `language` line outside `[ui]` is ignored), else the
system language (`LC_ALL`, `LC_MESSAGES` or `LANG`, and on macOS and Windows
the operating system's own setting), else English. The MCP tools always speak
English. `build`, `test` and `run` word their summaries, errors and next
steps in that language: Polish settings give Polish text. The same goes for
the help text of every command (`-h`, `help <command>`) and for the usage
errors (an unknown command or flag): one language per run, never a mix. The
messages of the compilers and tools themselves stay as they are, and so do
the words `error` and `warning` in a problem line (the line format is the
same in every language) and the JSON field names. See section 20 for the
settings.

**Output.** Messages of the tools come as one line each:

    src/main.asm:12:5: error: unknown opcode "ldaa"
    src/main.asm:30: warning: label "tmp" is never used
    pagezero.toml: error: targets.bogus: unknown key

The file is relative to the project and uses forward slashes on every system;
the line and the column are left out when the tool gave none. After the
problems comes one summary line (`main: built build/main.prg, 8 bytes (zpasm,
debug profile, loads at $0801).`, `main: build failed, errors: 2, warnings: 0.`,
`6502 tests: 1 passed, 1 failed, 0 need ROMs.`). Results go to the standard
output. Lines with severity `error`, the summary of a failed build (`main:
build failed, errors: 2, warnings: 0.`, so nothing of a failed build is on the
standard output), the reason a command could not start and
arguments that make no sense go to the standard error, so `pagezero build >
log` still shows the reason on the terminal; `-json` always goes to the
standard output. Messages follow the language described under Language
above. `pagezero <command> -h`, `pagezero <command> --help` and
`pagezero help <command>` print the same help on the standard output and exit
with 0, for every command including `mcp`, `lsp` and `dap`: the help is
answered before a server starts, so it never waits for input. A flag the
command (`build`, `test`, `run`, `mcp`, `lsp`, `dap`) does not know prints the
error line and the usage of that command on the standard error and exits with
2. `pagezero -h` and `--help` print the help of the window mode, with the
commands, on the standard output and exit with 0. The window mode prints the
error line and a hint to run `pagezero -h`. When the one folder or file you
give looks like a misspelt command (`pagezero bild`) and no file or folder of
that name exists, it prints `"bild" is not a command. Did you mean "build"?
Opening it as a file.` on the standard error, and the window still opens.
The text of a message is cut at 1000 characters and a command prints at most 1000
problems.

**Exit codes.**

- 0: the command did its work (the build succeeded, no test failed, the
  emulator ended normally).
- 1: the build or a test failed, a tool the build needs is missing (the message
  says to open PageZero and choose Tools), or the emulator ended with an error.
- 2: the command or the project cannot be used: wrong arguments, no
  `pagezero.toml`, a mistake in `pagezero.toml`, an unknown target, a settings
  file that cannot be read, or an untrusted folder (below).
- 130: ended with Ctrl+C or a termination signal.

**JSON.** With `-json` the command prints one JSON document on one line
instead of the text, and the exit code is the same. The fields of
`pagezero build -json`:

- `command` ("build"), `ok` (true when the build succeeded)
- `project` (absolute folder), `target`, `profile` ("debug" or "release"),
  `defines` (the overrides of the MCP `defines` argument, when given),
  `language` ("asm", "basic", ...), `tool` (the assembler or compiler)
- `output` (the program, relative to the project), `size` (bytes),
  `load_address` (a number; only for a successful build of a program)
- `up_to_date` (true when nothing was built because nothing changed)
- `duration_ms`, `errors`, `warnings` (counts)
- `error`: set when the build could not start at all (a missing tool, an
  untrusted folder); the text names the next step
- `problems`: a list (empty when there are none) of objects with `file`,
  `line`, `col` (left out when unknown), `severity` ("error", "warning" or
  "info"), `message` and `tool`

`pagezero test -json` has `command` ("test"), `ok`, `project`, `target`
(only when `-target` was given), `passed`, `failed`, `needs_rom` (counts),
`errors` (problems of severity error: directives that cannot be read, errors
of a build), `error`, `tests` and `problems`. Each entry of `tests` has
`name`, `file`, `line`, `col`, `status` ("pass", "fail", "error" when the
routine did not return, or "needs-rom"), `cycles` and `message` (the same text
the text mode prints). `problems` has the same objects as in the build
document. A project that cannot be loaded gives a document with `ok` false and
the problems of `pagezero.toml`, and exit code 2.


**Trusted folders.** The command line follows the rules of the IDE
([section 18](#18-trusted-folders)). A KickAssembler or TRSE build runs
programs named by the sources, so in a folder that is not trusted the command
stops with exit code 2 and says: open the folder in PageZero and choose
`File > Trust Project Folder`, then run the command again. The command line has
no flag to trust a folder, because trusting is saved in your settings and is
your decision to make in the window. ACME, 64tass, zpasm, cc65 and the other
builds that run no project code need no trust.

**Windows.** The Windows program is a window program, so a console does not
wait for it and the exit code is not passed on: in `cmd` use
`start /wait pagezero build`, and in PowerShell
`Start-Process -Wait -NoNewWindow pagezero -ArgumentList build` (or
`& pagezero build | Out-Host`). The output goes to the console that started
the program, or to a file or pipe when you redirect it. This part was not
tried on a real Windows system.

### 3.5 AI agents (MCP)

`pagezero mcp [project-dir]` serves one project to an AI agent over the Model
Context Protocol (MCP): the agent can read and write the project's files,
build, run the 6502 unit tests, run the program in VICE and look at it with the
debugger. It speaks JSON-RPC 2.0 on standard input and output (one message per
line, MCP revision 2025-06-18; 2025-03-26 and 2024-11-05 are accepted too).
There is no network listener. The server ends, and VICE with it, when the
agent closes the pipe, when the agent program ends, or on Ctrl+C. Standard
output carries the protocol only; messages for you go to standard error.

**VICE ends with the session.** The VICE that this server started is closed
when the client disconnects (the input ends, or the server gets Ctrl+C or a
termination signal), and after an idle time with no tool call. The idle time is
30 minutes; `pagezero mcp -idle-timeout 10 /path/to/project` sets it in
minutes, and `-idle-timeout 0` turns it off. A call in progress is never cut,
the server itself stays up, and the next `run` starts VICE again. A VICE you
started yourself is never touched. After a hard kill of the server (SIGKILL)
macOS cannot tie VICE to it; the next start reaps such an orphan.

**Register it in Claude Code:**

    claude mcp add pagezero -- /path/to/pagezero mcp /path/to/project

**Other MCP clients** take a JSON configuration with a command and arguments;
the usual shape is

    {
      "mcpServers": {
        "pagezero": {
          "command": "/path/to/pagezero",
          "args": ["mcp", "/path/to/project"]
        }
      }
    }

On Windows use the full path of `pagezero.exe` and double backslashes in JSON.
The project folder is the one that holds `pagezero.toml` (or the path of that
file); it defaults to the folder the client starts the program in.

**Trust.** The folder must be trusted, as for the command line
([section 18](#18-trusted-folders)). In a folder that is not trusted every tool
except `project_info`, `memory_doc` and `asm_info` (they read no project file
and run nothing) returns an error that says: open the folder in PageZero
and choose `File > Trust Project Folder`, then call the tool again. The server
never trusts a folder by itself, and the agent has no tool for it.

**VICE's monitor ports.** While PageZero runs VICE, its monitor ports (the binary
monitor and the text remote monitor) belong to PageZero. A second client, such as
`nc` on the remote monitor port, gets no answer and hangs. Agents use `screen`,
`read_memory`, `write_memory` and the other tools instead.

**Tools.**

- `project_info`: name, machine, targets, source languages, and whether the
  folder is trusted; `pagezero` has the build of the server (version, commit,
  commit date, `modified` for a tree with changes; also in the title of
  `serverInfo`). The same line is printed by `pagezero -version`, for example
  `pagezero 1.9.0 (commit 0123456789ab, 2026-12-24T23:19:00Z)`, so builds of
  one version can be told apart. A binary built outside a git checkout, or
  with `-buildvcs=false`, has no commit.
- `list_files`, `read_file`: the files of the project (at most 2000 entries; a
  read returns up to 256 KiB of text, binary files are refused).
- `write_file`: creates or replaces a text file (up to 512 KiB) atomically. A
  file that used CRLF keeps it. `pagezero.toml` is checked first and refused when
  it does not load, which includes every key that names a program or a command
  line, or when it adds a `prog8c` jar; a `pagezero.toml` in any folder (any
  letter case) is checked the same way. These are refused, with a message that
  says to write the file in PageZero: programs and scripts (`.exe`, `.sh`,
  `.bat`, `.jar`, `.lua`, `.py`, `.js` and similar), shortcuts and launchers
  (`.lnk`, `.url`, `.hta`, `.desktop`, `.appimage`), build and auto-run files
  (`Makefile`, `package.json`, `.gitattributes`, `.envrc` and similar), every
  file in the configuration folders of editors, CI and hooks (`.vscode`,
  `.idea`, `.github`, `.githooks`, `.husky`, `.devcontainer`, `.gitlab`,
  `.circleci`), and the `.git` folder. A symbolic link is followed first, so a
  link that leads to one of these, or leads nowhere, is refused too. The
  replaced text is not kept, so read the file first when it matters.
- `build` and `test`: the same code as `pagezero build` and `pagezero test`
  ([section 3.4](#34-command-line)); the result has the problems as a list with
  file, line, column, severity and message. Errors are always listed. A BASIC V2
  or structured BASIC build for the C64 (and `run`, when it built) also gives
  `basic_memory`: `{program, variables, arrays, free, limit, unknown,
  strings_counted: false}`, the estimate of the BASIC memory left, in bytes
  ([section 7](#7-languages-and-tools)); `unknown` names the arrays whose `DIM` sizes
  are not numbers, `top_assumed` and `top_moved` appear when the program
  pokes the top of BASIC. Under 2048 bytes free is a warning, below zero an
  error. The
  warnings of `build` and `run` come as counts by kind by default
  (`warning_counts`, and `warning_summary`: each kind with its severity,
  count and first place, at most 30 kinds, a kind being the text before the
  first colon with numbers written N). `warnings` is `summary` (default),
  `all` (every one in `problems`) or `none` (the counts only); `severity`
  (`info`, `warning`, `error`) is the lowest severity `all` lists. A build deletes the previous
  output file first, so a build with errors leaves no output (no PRG in
  `build/`) for other tools to pick up.
- Limits: a result over 512 KiB is cut as a whole (the structured copy is left
  out and the text says so), and `set_breakpoint` refuses more than 1024
  breakpoints.
- `memory_doc`: the documentation of an address (as the hover in the editor
  shows it). `asm_info`: assembles up to 16 KiB of 6502 code with the built-in
  assembler and reports bytes and cycles of every instruction. An error comes
  with its line and column; a local label starting with a digit (`@1`) gets a hint
  (the name must start with a letter or `_`).
- Which target. `pagezero.toml` has no default-target setting, so a call with
  no `target` takes the first target. `run` says so: with more than one target
  its answer has `other_targets` and a `target_note`, and `target` is the one
  that started (at most 20 others are listed, with `other_targets_count`).
  `profile` on VICE without `target` measures that target. A call that needs BASIC (`listing`, `export_listing`, `basic_cost`, and `profile`
  with a span or `basic_lines` true) takes the first BASIC or structured BASIC
  target instead. When the project has none, the error lists the targets with
  their languages; when the `target` you gave is not BASIC, it lists the BASIC
  targets and says which to pass (`pass target "main"`).
- `run` `boot: "attach"` is for testing a start from a fresh disk image
  without VICE's autostart: the target's output must be a disk image (`.d64`,
  `.d71` or `.d81`; VICE on the C64, no debugger). The image is attached to
  drive 8 as `x64sc -8 image` does, the machine boots to the BASIC prompt, and
  the call returns once `READY.` shows (the answer has `"autostart": "none"`).
  `type_after_boot` then types a start line at the prompt, read as the `type`
  tool reads its text (a newline is RETURN, `{stop}`, `{clr}` and `{$xx}`
  work; at most 1024 bytes and 512 keys), for example `LOAD"GAME",8`, RETURN,
  `RUN`, RETURN; the answer's `typed_keys` is the count. The call does not
  wait for the program: use `wait_for_screen` or `screen`. `type_after_boot`
  without `boot: "attach"`, `debug: true` with it, `preload` with it (nothing
  would write it) and an output that is not a disk image are errors, and so is
  a prompt that does not show within 30 seconds: nothing is typed then. The built-in emulator is not used by `run`.
  `disk8` and `drive8` give drive 8 beside the program, for a PRG, a disk or
  a cartridge target (an EasyFlash game that saves on a disk): `disk8` is the
  name of a disk target (built first) or a project-relative path (slashes or
  backslashes, never outside the project) to an existing `.d64`, `.d71`,
  `.d81` or `.g64`, attached read write; `drive8: "none"` starts without
  drive 8 (`-drive8type 0`). They cannot go together, and a program that is
  itself a disk image in drive 8 refuses another disk. Either one in the call
  replaces the target's `disk8` and `drive8` keys (the target keys table), which
  apply when the call gives neither. They are part of what a reused VICE must
  have been started with; VICE only. `game_test` takes the same arguments.
- `drive` (`drive8`: `"off"` or `"on"`): switches drive 8 of the running VICE
  off or back on while the program keeps running, to see what a program does
  when a load breaks off. Off, a KERNAL LOAD or OPEN on device 8 fails with
  DEVICE NOT PRESENT (error 5, carry set); on, the drive answers again with the
  same disk. It sets VICE's `Drive8TrueEmulation` resource and leaves the drive
  type and the disk alone (setting the type to 0 would detach the disk). It
  refuses when nothing runs, when the run has no drive 8 (`drive8: "none"`),
  when the drive is already in that state, and on the built-in emulator.
- `run` starts VICE without the host keyboard unless `host_keys` is true: an
  empty keymap and no keyboard joystick, so keys meant for another program
  (Escape is RUN/STOP) cannot reach the C64 while the VICE window has the
  focus. The `type` tool, the program's own start and `game_test` replays
  still work; the IDE's own Run keeps the keyboard. `host_keys` is part of the
  options a reused emulator must have been started with. A run whose program
  VICE autostarts itself (a disk image) is watched for a few seconds: when the
  screen shows `?BREAK  ERROR`, `BREAK` or `BREAK IN n` during the boot or the
  load, `run` is an error with `"started": false` and `"autostart": "break"`.
- `run` `preload` loads PRG files into RAM after the machine's reset and
  before the program starts: a list of `{target}` (that target is built, its
  `.prg` is used) or `{file}` (a project-relative `.prg` path; a path that
  leaves the project is refused), each loaded at its own load address, also
  under the ROMs. It is for a game whose machine code part is loaded by another
  program: run alone, the BASIC program finds the code at `$C200` already. An
  item can also be data only, `{address, bytes}`: `address` is a number or a
  string (`"$CF2D"`, `"0xCF2D"`, decimal) from 0 to 65535 and `bytes` is hex,
  two digits per byte, groups separated by spaces, as in `write_memory`
  (`"46 32"` or `"4632"`; at most 4096 bytes), for example
  `{"address": 53037, "bytes": "46 32"}` writes a two byte mark at `$CF2D`
  without a target. It follows the rules of the other items: it must not run
  past `$FFFF`, touch `$D000`-`$DFFF` or overlap the program or another item,
  and it must not write `$0000`-`$0001` (the processor port), `$2B`-`$2E` (the
  BASIC pointers), `$C6` or `$0277`-`$0280` (the keyboard buffer): the
  system needs them to load and start the program, and it counts as one of the 8 items. An item has exactly one of
  `target`, `file` and `address` with `bytes`. The
  targets named in the `preload` key of the target that runs ([section
  8.2](#82-targets)) are added without any argument, and that key is what
  `game_test`, `basic_cost` and `profile` (built-in emulator) use too, as they
  take no `preload` argument. The autostart's reset sets RAM to VICE's start
  pattern, so the bytes go in after it: under the debugger at BASIC's RUN (the
  program is loaded and has not started); in a plain run the autostart only
  loads, the bytes are written, and RUN is typed. So on VICE the program must
  start with BASIC's RUN (a BASIC program, a `SYS` line at `$0801`, or a disk
  whose first file is one); a `.prg` that loads elsewhere is refused. A game
  test writes them after its boot to the BASIC prompt; the built-in emulator
  writes them when the program is loaded. Errors name the item: an unknown
  target, the target itself, a target that does not build, a file that is not a
  `.prg`, a block that overlaps the program (when it is a `.prg`; a disk has
  no known range) or another block, that reaches `$D000` to `$DFFF` (I/O), or
  more than 8 blocks or 128 KiB. A restart under the debugger loads them
  again. Not for the Commander X16 or MEGA65.
- `pause`, `step` and the other stops report the BASIC program in memory when the
  session's own debug information does not describe it, as a disk run does
  (the session knows the `.d64`) or a loader that LOADs and RUNs a second program:
  the BASIC text at `$2B`/`$2C` up to `$2D`/`$2E` (a C64 program at `$0801`,
  up to 40000 bytes) is compared with the last build output of the project's BASIC
  targets (length first, then the bytes). When one is the same, the
  stop has `basic_target` (its name), `basic_line` (CURLIN) and `file` and
  `line` from that target's line table; the target is built again when its
  sources changed, then compared again, so a stale output never matches. The
  comparison is cached for the same text. Limit: breakpoints by `file` and
  `line` are still resolved against the session's own target only, so for the
  chained program stop it by running it as its own target, or use `address`.
- `run` builds and starts the program in VICE under the debugger (`debug`
  false: a plain run; VICE keeps its normal sound like the IDE, so the SID runs.
  With `sound` false VICE gets `-sounddev dummy`: it opens no audio device and
  cannot print "Cannot initialize SID engine", but the dummy device does not
  clock the SID, so SID random numbers (oscillator 3 at `$D41B`) and other SID
  reads (the envelope at `$D41C`) return constants.
  `video` (`"pal"` or `"ntsc"`) starts VICE in that standard instead of the
  IDE setting (Machine > Video); a running VICE with the other standard is
  replaced, and the answer's `video` says the standard used (the MCP `run`
  uses VICE only, not the built-in emulator). `vicii_model` (also on
  `game_test`) picks the VIC-II chip (`-VICIImodel`): `6569`, `6569r1`, `8565`
  (the C64C chip), `6572` (PAL-N), or the NTSC `6567`, `8562`, `6567r56a`;
  any other value is an error. An NTSC model has NTSC timing (263 lines of 65
  cycles, the 6567R56A 262 of 64, instead of PAL's 312 of 63) and sets `video`
  to `"ntsc"`; a `video` that disagrees with the chip is refused. Without it
  VICE uses its default chip for the standard (the setting
  `[emulator] vicii_model` gives a default). `profile` (`"debug"` or
  `"release"`, an unknown name is an error that lists the project's
  profiles) picks the build profile for `build`, `test`, `run`,
  `game_test`, `listing` and `export_listing`; without it a run under the debugger builds with debug and the
  others with the project's `default_profile`. The `run` answer has `profile`.
  `defines` (`build`, `run`, `listing` and `export_listing`, an object of name to whole number)
  gives numeric defines for that call only, on top of the profile's, so a
  release build is one call without editing the source:
  `{"profile": "release", "defines": {"debug": 0}}`. In structured BASIC a define
  replaces the numeric `const` of that name, or, when the program has no such
  `const`, acts as one (as if `const debug = 0` stood at the top of the
  program). A name the program does not use at all (a typo) or a string
  const is an error in the build's problems. A name the program binds (a
  variable, array, label, SUB, PROC or FUNCTION name, a parameter, a DEF FN
  name or parameter, an INPUT, GET or READ target) is never replaced by a
  define: in this call's `defines` that is an error (`sb_define_clash`). In assembler and C they are
  symbols (`-D`); other languages are refused. Names are letters, digits and
  `_` (at most 64 bytes), values are within -2147483648 to 2147483647, at most
  32 names. Structured BASIC ignores case in names, so `DEBUG` replaces
  `const debug`. Only the target asked for gets them, not the targets it needs
  (also not the targets a `preload` names).
  The answer's `profile` is the profile built and `defines` lists the
  overrides used. The output file is the target's usual one: the next build
  without `defines` writes it again, so copy a release output away first.
  `vice_log` gives the last 200 lines (32 KiB) VICE printed, also after it
  ended, so such messages are visible; the setting `[emulator] sound_device`
  does the same for the IDE; `warp` true takes the speed limit off through the
  monitor once the program is loaded, until a run with `warp` false or `stop`;
  the built-in emulator is not driven by MCP; `ti` sets the jiffy clock `TI`
  (0 to 5183999, or `"random"`) before the program starts, so that
  `rnd(-ti)` seeds differ between runs. Without it TI is as VICE has it
  after the reset, so runs repeat. Under the debugger on the C64 `run`
  stops the autostart at BASIC's RUN (`$A871`, with a condition that holds
  only for a RUN typed in direct mode), writes TI and lets it go on
  (`ti_applied: "before RUN"`); if RUN is not seen within 8 seconds, or
  without the debugger, TI is written right after the start and the answer
  says `late` or `after the start`. The value used is in `ti`). `run` always
  leaves the program running: its temporary checkpoint at RUN is taken out
  on every path, and `run` continues exactly once at its own RUN checkpoint.
  After that it lets go of a stop it did not ask for (the emulator halted
  at reset, or a stop typed in VICE's own monitor while `run` is settling)
  and of a stop at its own checkpoint; a breakpoint of yours (also one at
  `$A871`, when `run` has no `ti`), a BASIC error and the stop at READY of
  `stop_at_ready` keep the program stopped. `run` also waits up to 20 seconds for a
  C64 program that loads at $0801 to start (the same gate); if it did not
  and the cause is sure (the program never reached RAM, or RUN still waits in
  the keyboard buffer), the answer is an error with `started: false` and
  `autostart: "not started"` (call `stop` and `run` again); if the program is
  in RAM and RUN was taken but the start was not seen (a program that clears the
  zero page or overwrites its own start), the answer is no error: it has
  `autostart: "unconfirmed"` and a `warning`, and `type` is not refused. A
  debugger stopped at a breakpoint or an error (during the boot too) ends the
  wait at once: `run` returns `started: true` with the stop in `session`;
  `stop`, `pause`, `resume`, `registers`, `read_memory`
  (1 to 4096 bytes; `path`, a `.bin` file in the project's `build` folder as for `screen`'s `png`, writes the raw
  bytes there and returns the path, the length and a 16 byte hex preview instead of the hex and the dump;
  an existing file is replaced only with `overwrite`; the write checks are those of `write_file`), `write_memory` (`address` and `bytes` as hex; spaces separate
  groups of whole bytes, so `1 2` is refused, 1 to 4096 bytes; the CPU's view, so RAM under a ROM and the chips in
  the I/O area; it works on a running program, which is halted for the write
  and goes on, and on a stopped one, which stays stopped; the answer has the
  bytes read back; it needs `run` first and refuses a range past `$FFFF`; a
  game test file prepares memory with a `[[poke]]` step, see
  [section 10.1a](#101a-game-tests-recorded-input)), `set_breakpoint` and `clear_breakpoint` (an address or a
  file and a line; they may be set before `run`), `step` (into, over, out) and
  `wait_stop` (up to 30 seconds). One program runs at a time.
- Knowing when a BASIC program has finished: `run` with `stop_at_ready`
  true, or `wait_stop` with `until_ready` true, stops a BASIC V2 program on
  the C64 (other machines get a clear refusal: BASIC programs are debugged on
  the C64 only) when it ends (END, STOP, its last line, RUN/STOP, or
  a run time error) and lets BASIC go on to READY, so the screen shows
  `READY.` (and the error message). `wait_stop` then reports the reason
  `BASIC ready`, `ended` (`END`, `BREAK` or `error`), `basic_line` and the
  error text. It is a breakpoint on BASIC's common end of END and STOP
  ($A84B) with the condition `@cpu:$3a != $ff`, which holds only while a
  program runs, so a command typed at READY never stops there. The stop is
  per run: `stop`, or a `run` without `stop_at_ready`, removes it. A
  breakpoint of your own at $A84B is never changed (the call is refused). Arm it with `run` when the program may end quickly: one that
  ended before `until_ready` was called is not seen as a stop, but `wait_stop`
  with `until_ready` checks whether BASIC is at READY already (program loaded,
  RUN taken, direct mode) and then returns at once with `already_ready`
  true and nothing armed. This check is a guess from memory, so it has
  limits: during a disk (D64) autostart, in the gap between LOAD's READY and
  the typed RUN, and for a machine code program started from direct mode (or
  one that stores $FF at $3A), it can answer `already_ready` although the
  program has not run; for those, use `wait_for_screen` or arm the stop with
  `run` `stop_at_ready`. When it times out it removes the stop at READY if
  this wait armed it (`ready_stop_disarmed` true), so the END of a later RUN
  does not stop early; call it again to arm it. A stop that `run` armed with
  `stop_at_ready` stays armed (`ready_stop_disarmed` false). It needs the debugger
  and the BASIC ROM (not a `#dialect` program whose cartridge replaces it).
- `screen`: the text screen of the running program (it pauses the program
  for a moment, or reads a stopped one). On the C64 it is 40x25 from the
  screen the VIC shows now (the VIC bank in $DD00 and the screen base in
  $D018), not always $0400; on the VIC-20 the size and place come from the
  VIC. Letters follow the character set (`charset`: `rom upper`, `rom lower`
  (the VIC-20's reversed sets add `(reversed)`) or `ram $xxxx`), and `reverse` marks reverse
  cells with `#`. A change from 1.9.0: a PETSCII graphics character now
  shows as a Unicode look-alike by default (`graphics: "unicode"`), where
  1.9.0 showed `▒`; a saved prompt that waits for `▒▒` needs
  `graphics: "shade"`, which gives the 1.9.0 text. The look-alikes: the lines and corners as
  `─ │ ┌ ┐ └ ┘ ├ ┤ ┬ ┴ ┼` (rounded corners `╭ ╮ ╰ ╯`, heavy ones `┏ ┓ ┗ ┛`),
  the suits `♠ ♥ ♣ ♦`, `● ○ π ╱ ╲ ╳ ◤ ◥`, the blocks `▌ ▐ ▀ ▄ █ ▖ ▗ ▘ ▝ ▚`
  and the eighth blocks `▁ ▂ ▃ ▎ ▍ ▔ ▕` (`✓` at $7A in the lower case set).
  The look is the glyph in the character ROM, so a shifted line (one that
  sits above or below the middle) is shown as the plain line. Only the three
  dither patterns, and the lower case set's three at $5E, $5F and $69, stay
  `▒`. `graphics: "shade"` gives `▒` for every graphics character, as
  before (and `codes` always gives the exact codes). `colours` adds the colour RAM, `codes` the screen codes,
  and `png` writes a picture of the display to a `.png` file in the build
  folder (`build/...`; any other place is refused; C64 only, the VIC-20's
  colours have no table yet). The picture, of a running or of a stopped
  program (a breakpoint, `pause`, the stop at READY), is the last frame VICE
  drew, cut to the 320x200 display window (no border; with `border: true` the
  area VICE's own window shows, 384x272 on PAL and 384x247 on NTSC and the
  6567R56A, with the border: it finds what a raster interrupt writes to
  `$D020`): row 0 is raster line 51
  and row 199 the last text line, on PAL and NTSC. Raster splits show. The
  answer has `source` `vice`; for a stopped program it also has a `note` that
  lines around the raster line of the stop can be from the previous frame.
  Only when VICE's frame cannot be read, the picture is drawn from the memory
  the VIC reads now (screen RAM, colour RAM, the registers and the character
  set, from RAM or from the character ROM of your VICE), also 320x200; then
  `source` is `memory` and the `note` says that raster splits cannot be shown
  (take the picture while the program runs for those).
- `wait_for_screen`: waits (1 to 600 seconds) until a text shows on the
  screen, in any letter case, also when it wraps to the next row; it reads
  the screen about five times a second. The text is matched against the
  same text `screen` returns (so `graphics` applies: a frame is `─│`, or
  `▒▒` with `"shade"`). Right after `run` it matches only once the
  program has started, so the boot screen (uninitialised memory, then the
  BASIC banner with its own `READY.`) is never taken for the program's
  output: for a C64 program that loads at $0801 (a BASIC program or a SYS
  stub) the start is the autostart having loaded the program and typed RUN
  (a machine code program that uses $2D/$2E itself counts as started once
  its bytes are at $0801, RUN is taken and BASIC runs a line or the CPU is in
  the program);
  the answer has `started: false` and a message when that had not happened
  when the wait ended. Other programs are matched at once. With `stable_ms`
  (100 to 10000) the screen must also have stayed the same (its text codes,
  read every 200 ms) for that long before it counts as found; the `text` may
  then be left out, to wait for the screen to settle (`stable` in the answer).
  When the emulator is stopped (a breakpoint, a pause) `wait_for_screen`
  reads the screen once: the text is found as when it runs; if it is not
  there the answer is at once an error with the state and the program counter
  that says to call `resume`, instead of waiting for a screen that cannot change;
  a stop that comes during the wait ends it the same way.
  The blinking cursor does not count: its cell is compared without the reverse
  bit, so `stable_ms` matches at INPUT and READY.
  With `warp` true the emulator runs without its speed limit while waiting
  and the speed is put back at the end (unless `run` turned warp on).
- `type`: types keys into the running program through the KERNAL keyboard
  buffer (C64 and VIC-20), which is what BASIC, INPUT and GET read. Letters
  of either case are the plain letter keys (capitals on the default
  screen), a new line is RETURN, and `{name}` is a key by its petcat name:
  `{return}`, `{up}`, `{down}`, `{left}`, `{right}` (or `{rght}`), `{home}`,
  `{clr}`, `{del}`, `{inst}`, `{f1}` to `{f8}`, `{rvon}`, colours; `{$xx}`
  or `{147}` is any PETSCII code and `{3 down}` repeats one. At most 512
  keys; the buffer holds ten, so a longer text is fed as the program reads
  it (up to `timeout_seconds`), and the result says how many keys were
  typed and how many are left. A program that reads the keyboard matrix
  itself (most games) does not see these keys; use a game test for those.
  In rare cases (the monitor halts the CPU inside the KERNAL's buffer shift)
  one key of a long text can be lost; check the screen when it matters.
  With `wait: "read"` (C64, under the debugger) the call returns only when
  the program has taken the keys and is at a wait for a key again, within
  `timeout_seconds` (that many seconds in all); `waiting` says it was. It
  detects the wait as `answer_keys` does (the KERNAL's GETIN and input wait
  with the keyboard buffer empty), so a program that reads the keyboard
  matrix is never seen waiting. Right after `run`, `type` first waits (within
  `timeout_seconds`) until the program has started (the start gate of
  `wait_for_screen`) and refuses if it has not: keys typed on the boot screen
  would spoil the autostart's RUN. On a stopped program that has started,
  `type` puts up to ten keys into the buffer and says to call `resume` for the
  rest; `wait: "read"` is refused there.
  `{stop}` presses RUN/STOP, not a PETSCII 3. VICE's monitor has no key matrix
  input, so the tool stops the program at the KERNAL's STOP check (`$F6ED`,
  the target of the STOP vector at `$0328`), sets the STOP flag `$91` to
  `$7F` (what the keyboard scan sets while the key is down) and lets the
  program go on: BASIC breaks into direct mode with `BREAK IN`, where you can
  set variables by name. It works on the C64 under the debugger, on a running
  program, and combines with other keys (`{stop}{return}`). Without the
  debugger, or on the VIC-20, `{stop}` is refused (run with `debug: true`);
  up to 1.10.2 it put a PETSCII 3 into the buffer, which `{$03}` still does. `stop_pressed`
  counts the presses; when the program does not call STOP within 3 s (it reads
  the matrix itself, or has its own STOP vector) the key is not pressed and
  `message` says so.
- When the emulator is gone (it exited, crashed, or this server closed it after
  the idle time or with `stop`), the first call that needs it says so: the
  exit status or signal, who ended it, VICE's last output lines and the last
  pc a tool reported. `vice_log` has the whole tail.
- `set_breakpoint` on a `.sbas` line with no code in the last build (a `sub`
  line, a comment, a blank line) puts the breakpoint on the next line with
  code in the same SUB (`line` and `requested_line` say so, with a `warning`).
  It never refuses a line: any other line without code is set as given with a
  `warning`, and a file the last build did not contain (another target, a new
  file) or that changed since is not checked at all. Before the first build
  nothing is known: the breakpoint is kept, and `run` lists the ones without
  code as `unresolved_breakpoints`.
- `answer_keys`: answers every wait for a key of the running program with
  keys from a list (items in the notation of `type`, one for each wait,
  cycled; an INPUT needs `{return}`), until `until_text` shows on the screen,
  `max_answers` (default 100) waits were answered, or `timeout_seconds` (at
  most 120) passed. It needs the debugger on the C64: it puts two conditional
  breakpoints in, at the KERNAL's GETIN with the keyboard buffer empty
  (`$F142`, behind `$FFE4` and the vector at `$032A`; BASIC GET and any
  machine code that calls GETIN, also a polling loop, which is answered on
  every poll) and at the wait loop of the keyboard input line (`$E5D4`,
  INPUT, only while a program runs: the READY prompt is never answered). At
  each stop it first checks `until_text` and, if it is on the screen, ends
  with the program left waiting and that item not given; else it feeds the next item and lets the program go on, so every wait
  costs a stop: use it with `run` `warp`. A program that reads the keyboard
  matrix (most games) never waits there. The answer has the reason it ended
  (`until_text`, `max_answers`, `timeout`, `stopped` when something else
  stopped the program, `interrupted`), the counts and the screen (rows with
  text). Your own breakpoint at one of the two addresses makes it refuse.
  After the last answer it waits (up to 3 seconds) until the program waits for
  input again, so the screen shows the last key's result; a quiet screen is
  not taken as done, since a program can compute for a while without
  printing. If the program stopped meanwhile (a breakpoint, READY, an error)
  the reason is `stopped` with its `state`; if it did not wait for input
  again in time, `message` says the screen may be from before the last key
  ran. No key the tool fed is left unread when it returns: keys of the last
  answer that the program has not read (the time ran out, `until_text`
  showed, the program stopped or never asked again) are taken out of the
  keyboard buffer, except while the KERNAL is in the middle of taking a key
  from it (changing the buffer then could overwrite memory): then they stay
  and `buffer_left` shows them. `answers` counts only answers the program
  read in full, `unfed_keys` the keys of the last answer it did not get, and
  `buffer_left` is what is still in the keyboard buffer, in the notation of
  `type` (empty when nothing is). The hooks are out before the program is let go, and the
  tool returns only once the program runs again, so it is never left stopped
  at one of them (the same holds for `type` with `wait: "read"` or `{stop}`).
- `game_test`: builds the target and replays the game tests
  (`tests/*.gametest.toml`, [section 10.1a](#101a-game-tests-recorded-input))
  in VICE, with the same replay code, caps and rules as `Run 6502 Tests` in
  the IDE: passed and failed counts, and per file the frames, the
  assertions, `failed_asserts` (all failed ones), each failed one (frame, what, got, want; the first 256, with `failures_truncated` when cut), or the error.
  C64 programs only; call `stop` first, as the tests start VICE themselves.
  A test runs a PRG or a cartridge (a `.crt` target): the cartridge is
  attached and the machine reset, frame 0 is the stop right after the reset,
  and keys and joystick work as for a PRG; `entry` and `preload` do not apply to
  it. The target's `disk8` and `drive8` keys (or the same arguments of the call)
  put a disk in drive 8 or switch it off; every test file gets a fresh copy of
  the disk, so a program that writes to it leaves the project's image alone.
  An `[[input]]` step `drive8 = "off"` (or `"on"`) at a frame switches drive 8
  off or back on there, as the `drive` tool does (see docs/game-tests.md).
  Each file runs on the target it names with `target` (built once per target);
  a file without one runs on the target of the call, or the first. If the call
  names a target, a file that names another one is an error row. Assertions
  may name memory by a label of the build and compare with more than equality,
  `[[poke]]` steps write memory and `[[read]]` steps return bytes (section 10.1a); an unknown label, a bad
  combination or a value out of range is an error row naming the file, line and key.
  A BASIC program with no SYS line (`entry = "basic"` in the test, or
  nothing given) is loaded as `LOAD` does and started with `RUN`; see
  [game-tests.md](https://github.com/pstankiewicz/pagezero/blob/main/docs/game-tests.md).
- `listing`: builds a BASIC or structured BASIC target and returns the
  numbered BASIC listing read back from the built PRG (PageZero's own
  detokeniser, petcat's text: lower case keywords, `{control codes}`), with
  each line's LIST length (the number, a space and the text, a control code
  counting as one) and `over_screen_line` past the 80 characters of the C64's
  screen editor. For structured BASIC it adds `source_lines` (every `.sbas`
  line with the BASIC line it went into) and `variables` (every long name
  with its two-letter BASIC name; PROC and FUNCTION locals as
  `proc.name`), from the same compiler run as the build; `stale` says the
  sources changed after the build. A big program gives a big answer (about
  180 characters a line with the map), so `parts` (`lines`, `source_lines`,
  `variables`; default all) picks what comes back, `from_line` and `to_line`
  keep the BASIC line numbers in a range (also for `source_lines`;
  `total_lines` says how many the program has), and `path` writes the JSON to
  a project file and returns only a summary with the counts (the path must end
  in `.json`, so a source is never replaced; an existing file is replaced only
  with `overwrite`; the path is checked as for `write_file`). `stale` is
  reported only when the source map is computed (`source_lines` or `variables`
  in `parts`).
- `export_listing`: builds a BASIC or structured BASIC target and writes its
  BASIC listing to a project file, with the same text as `Build > Export PRG
  BASIC Listing as Source` (the code is shared), and returns the path, the
  dialect, the line and byte counts, not the text. `case` is `list` (default,
  the IDE's text) or `upper` (every letter outside `{control codes}` in upper
  case, for a printed type-in listing; shifted letters are not told apart, so
  it is for reading); `variables` adds the table of long names and their
  two-letter names after the listing (structured BASIC; the file can no longer
  be tokenized); `dialect` picks another dialect's listing (default BASIC V2).
  `path` defaults to the PRG's path with `.bas` (`name.<dialect>.bas`); the
  path must stay inside the project, and an existing file is replaced only
  with `overwrite`.
- `type_in_check`: checks that a type-in listing enters as the same program.
  It starts its own fresh C64 in VICE (no program, no sound, warp; a running
  program must be stopped first, and `stop` ends a check), types `NEW` and
  then each line of the listing and RETURN into the KERNAL keyboard buffer as
  PETSCII key codes (keywords as their full text), waits until BASIC has
  taken them, reads the program BASIC stored (`$2B` to `$2D`, every link, line
  number and length checked) and compares each typed line with the same line
  of the build's PRG, byte for byte. The listing is the target's own, made
  from the PRG's line bytes (a shifted letter or a graphic is typed with its
  SHIFT or C= code, so nothing is lost on the way through text), or `file`,
  a text file of the project (forward slashes or backslashes), one BASIC line
  a text line, read by the rules of a `.bas` source: a lower case letter is
  the unshifted letter, a capital the shifted one, `{control codes}` by petcat
  name (UTF-8 byte order mark and CRLF are fine). One exception: a file with
  no lower case letter outside `{codes}` is taken as an upper case print
  listing (such as `export_listing` with `case` `upper`) and its capitals are
  the unshifted letters. A trailing `Variables:` table is ignored; `lines`
  (`"10,20-50,100-"`) limits the lines checked. The answer has `lines_checked`,
  `matched`, `mismatches` (`line`, `expected` and `got` as hex of the bytes
  after the line number up to the closing 0, capped at 96 bytes), `missing`
  (typed lines BASIC did not store), `too_long` (lines of 80 characters or
  more with the line number: when the 80th key is typed the screen editor
  moves to the next line, so RETURN does not enter the line; reported, not
  typed), `untypeable` (`line` and `reason`: a RETURN code `$0D` or `$8D`, as
  `{return}` or `{sret}`, or a DEL code `$14` in the line; not typed, because
  RETURN would run the rest of the line in direct mode), `not_in_build` (a file
  line the build has no line for), `duplicate` (a file line number that comes
  twice: the last text is checked) and `extra` (stored but not typed), each
  with a `_count`, and `ok`. At most 2000 lines and 200000 keys;
  `timeout_seconds` (default 120, up to 600) bounds the whole check. Needs a
  BASIC V2 or structured BASIC target on the C64 (not Simon's BASIC, TSB or
  TSBneo) and VICE.
- `basic_cost`: builds a BASIC or structured BASIC target and returns the
  cost of every stored BASIC line: `bytes` in memory (the link, the line
  number, the tokenised text and the closing zero), `list_length` with
  `over_screen_line` past the 80 characters of the C64 screen editor, the
  keyword `tokens` and the `address`, plus the program's total (lines, bytes
  with the end marker, start and end address). For structured BASIC each
  line has `source`: the `.sbas` lines in it with what each adds; the first
  carries the 5-byte line header, the others start with their `:`, and the
  parts add up to the line. `file` keeps only the lines with code from one
  project file (an include), `max_lines` caps the list (default 300, at most
  2000). A line with a jump back (GOTO, GOSUB or THEN to a line at or below
  it, which BASIC V2 finds by searching from the first line of the program)
  has `back_jump` (`to_line`, `lines_scanned`, `cycles`, about 55 per line
  looked at), and `back_jumps` lists the dearest `top` of them with their
  source lines. `profile` adds a measured run:
  - `"builtin"` builds and runs the program headless on the built-in
    emulator (C64 only, the ROMs as for the emulator panel) for `seconds`
    of C64 time (default 10) or `frames`, and by default stops when the
    program ends at READY (`until_ready`); `type` puts up to 64 characters
    in the keyboard buffer once the program runs. Every CPU cycle is counted
    for the BASIC line in CURLIN (`$39`/`$3A`), ROM routines and interrupts
    included; a line's `count` is how often it started (a NEXT or RETURN
    that goes on in the middle of a line does not start it). Time at READY
    and in direct mode is reported as `direct`, not given to a line. This is
    exact (`approximate: false`).
  - `"vice"` samples CURLIN of the program running under the debugger (call
    `run` first) every 20 ms for `seconds` (default 5, at most 120): the
    result has `samples` and percent only, and `approximate: true`. A
    program that waits at READY keeps its last line in CURLIN, so those
    samples go to that line.

  `hot` lists the top lines by time (`top`, default 20, at most 500), with
  their `.bas` or `.sbas` line. For structured BASIC, `subs` sums the time
  per `sub`, `proc` and `function`: the BASIC lines of its own block, with
  `entries` (the starts of its first line: its calls, plus the turns of a
  loop that begins there). It is not inclusive: the time of a SUB it calls
  counts for that SUB, as `subs_note` says.

  `from` and `to` (with `profile: "builtin"`) time a span without changing
  the program: each is a BASIC line number (`"120"`) or a source line
  (`"src/main.sbas:12"`; a line with no code moves to the next one that has
  some). `span` says how often the run went from a start of the `from` line
  to the next start of the `to` line, with the min, average and max CPU
  cycles (interrupts included) and jiffies (the change of TI, `$A0`-`$A2`,
  as the program would read it), and `avg_seconds`. The same line for both
  times one pass to the next (a game loop). The resolution is the BASIC
  line: a source line packed into a line after other code is timed from the
  start of that line, and the note says so. `open` says the run passed
  `from` last without reaching `to`.
- `profile`: where the program spends its CPU time. A flat list of routines
  with `cycles`, `percent` and `calls`: the project's routines by name with
  file and line, ROM code by the name of its documented routine (`PTRGET
  $B08B`, `CHRGET $0073`, from the same tables as the memory documentation;
  code with no documented routine as its address page), and for a BASIC or
  structured BASIC target the time per BASIC line with its source line (the
  same counts as `basic_cost`; `basic_lines` turns them on or off).
  `emulator: "builtin"` (default) builds and runs the target headless on the
  built-in emulator with the same `seconds`, `frames`, `until_ready` and
  `type` as `basic_cost`: exact. `emulator: "vice"` measures the program
  running under the debugger with VICE's own profiler: `action: "measure"`
  (default) counts for `seconds` (default 5, at most 600), `"start"` resets
  the counts and returns at once, `"stop"` returns what was counted since
  the start. VICE counts every cycle of the routines; the BASIC lines are
  sampled and marked `approximate`. `top` bounds the lists (default 30, at
  most 500). Structured BASIC targets also get `subs` as in `basic_cost`,
  and `from` and `to` time a span on the built-in emulator the same way.

  BASIC V2 finds a simple variable by walking the variable table from its
  first entry (7 bytes each), so a variable made late costs more at every
  use. On the built-in emulator a BASIC target also gets `variables`: for
  each variable the `lookups` (searches by PTRGET), the `cycles` of those
  searches (exact; the search loop only, interrupt handlers left out), the `percent` of the BASIC cycles,
  `entries_per_lookup` and its place in the table (`position`, from 0), with
  the source name (`source_name`) when structured BASIC shortened it; the
  most expensive first, bounded by `top`. `suggested_order` has the
  variables by lookups (`order`), the estimated `saved_cycles` if they were
  made in that order (lookups times the places gained times about 30 cycles
  per entry passed; an estimate, so profile again), and `init_statements`,
  one assignment per variable (`name = 0` or `name$ = ""`). To apply it, put
  those statements at the very start of the program (numbered BASIC: line 10;
  structured BASIC: the top of the main file): BASIC makes a variable at its
  first use, so the first use decides its place. DEF FN entries are listed as
  `FNxx` and are in `order`, but not in `init_statements` (the DEF FN
  statement makes them, so run it early); arrays are not in this table. TI,
  TI$, ST and names that were only read are never made by BASIC: they have
  rows with a `note` (`position` -1) but are left out of `order` and
  `init_statements`. VICE does not count lookups
  (`variables_note` says so); use `emulator: "builtin"`.

  A `file:line` argument (`from`, `to`, and the `file` of `set_breakpoint` and
  `clear_breakpoint`) takes the path from the project root, a path from the
  folder of the target's source (`main.sbas:164` for `src/main.sbas`), or a
  file name only one file has. A name that fits several files (also the
  same name in the source folders of several targets) is an error that lists
  them; in a project with too many files to search the error says to give the
  path. For a span, a name that fits none says the path is from the project
  root and lists the target's files with code; for `set_breakpoint` it is a
  `warning` and the breakpoint is kept as given (`clear_breakpoint` with the
  same argument removes it, also after a file of that name appears). A span also lists the source lines
  (`from_source`, `to_source`: file, line and the first characters) that the
  BASIC line of each end holds, because several source lines may be packed
  into one BASIC line, and a span starts and ends at the start of a whole BASIC
  line. A span by SUB: `from_sub` and `to_sub` (a name, or `file:name`) take
  the entry of a SUB, PROC or FUNCTION (the start of its first BASIC line) in
  place of `from` and `to`, in any mix (`from_sub: "work"`, `to: "src/main.sbas:200"`).
  `sub` alone times one SUB from its entry to its exit: from the start of its
  first BASIC line to the start of its last one (the `END SUB` line), the calls
  it makes included. The entry is a start of that line that a GOSUB called,
  so a SUB whose first line is the head of a loop is measured per call, not
  per loop turn. A recursive SUB is timed per innermost call (every call
  restarts the span). With a BASIC ROM that is not the known one the entry
  cannot be told: every start of the line starts the span, and the answer
  says so. A SUB that fits in one BASIC line has no exit of its own
  and `sub` says so; read its cycles in `subs`.
- `basic_heap`: a read-only check of the stopped C64's BASIC V2 memory, on VICE
  and on the built-in emulator. It reads the pointers at `$2B`-`$38`, walks the
  variable table and the array table, and checks the string descriptors (a
  pointer must lie in the string area, `FRETOP` to `MEMSIZ`, or in the program
  text), the names, the array header sizes and that the chained array sizes
  add up to `STREND`. `variables.table` lists the simple variables in table
  order (`position`, `name`, `type`, `address`; at most 1000), the order that
  sets what a lookup costs (see `profile` for the lookups per variable). The
  answer has the pointers, counts and sizes by type,
  the string area in use, the free bytes, and the first 20 problems with
  addresses. It is meant for a program that hangs in BASIC's garbage collection.
  The answer also has a `stack` object for the 6502 stack (`$0100`-`$01FF`) of
  a paused program: `sp`, `used_bytes`, `free_bytes`, and for BASIC V2 the FOR
  and GOSUB frames (innermost first, each with its BASIC line, a FOR with its
  variable name and a negative step), found by tiling the bytes above SP up to
  `$01FB`; a frame that fails the checks is not listed. Under 16 free bytes a
  `note` says that a `?OUT OF MEMORY` comes from the stack, not the heap.
  `mark: true` fills the unused stack (`$0110` up to 8 bytes below SP) with
  `$55`; resume, and a later `basic_heap` has `stack.low_water` with the lowest
  stack pointer reached since. That is an estimate: a byte the program wrote
  with `$55` itself counts as untouched, and the mark stops at `$0110`.
  Every stop report (`pause`, `wait_stop`, `step`) of a C64 in a ROM routine
  also has `rom_routine` (`GARBAG $B526`; not for a cartridge target) and, when
  BASIC runs, `basic_line` (CURLIN, `$39`/`$3A`). Slow reads leave them out.

**After an upgrade, restart the MCP client.** A client may keep the tool
schemas it read from the old `pagezero` (some, Claude Code among them, still
show them after a reconnect, so new arguments such as `stop_at_ready` or
`graphics` are missing); a restart of the client reads them again. The
server itself always answers with the new tools.

Every path is relative to the project with forward slashes. Paths with `..`,
absolute paths, drive letters and symbolic links that lead out of the project
are refused. No tool runs a command or a script, and the agent cannot change
which emulator or tools are used: those come from your settings. Messages are
capped (1 MB per message; long results are cut).

**What was and was not verified.** The protocol, every tool, the path and trust
rules and the end of the emulator when the server ends are tested with a fake
emulator and debugger. The owner used it with Claude Code and a real VICE
(x64sc) on macOS: `project_info`, `build`, `test`, `write_file`, `run`,
`pause`, `read_memory` and `stop` work there. A VICE that stops reading its
monitor socket (its buffer is full, for example on a loaded machine) no longer
costs the connection when one write times out: the call fails and each later
call waits for its own deadline. Nothing ends such a session by itself except
`stop` (or the user's Stop in the IDE); this is tested with a fake socket only.

### 3.6 Other editors (language server)

`pagezero lsp` serves PageZero's language features to other editors over the
Language Server Protocol (LSP 3.17), on standard input and output. There is no
network listener. It reads the same code as the window does, so the answers
are the same ones.

- **Languages:** 6502 assembly (zpasm, ACME, 64tass, KickAssembler, ca65,
  DASM), BASIC V2 and its dialects, and structured BASIC.
- **Hover:** the documentation of an address (`$D020`, a name such as `EXTCOL`,
  a label that stands for an address), instruction help with the flags, bytes
  and cycles of each addressing mode, directives, BASIC keywords.
- **Go to definition, references, rename** (with prepare): labels, constants
  and macros across the files of a program, local and scoped labels within
  their routine, BASIC line numbers and variables. The refusals are those of
  Rename Symbol in the window, with their reasons.
- **Document symbols** (outline) and **workspace symbols**.
- **Completion:** mnemonics, directives, labels of the project, the KERNAL and
  I/O register names of the project's machine.
- **Diagnostics:** while you type (after 300 ms) from the built-in assembler
  for ACME and 64tass syntax (also for a project that says `zpasm`), and the
  BASIC checks for BASIC. A file of a KickAssembler, ca65 or DASM project gets
  no live diagnostics, because the built-in assembler would read it in the
  wrong syntax. When you save, the project is built and the problems of the
  build are shown in their files (see Trust below).
- **Inlay hints** with the cycles and bytes of each line, as the gutter shows
  them. Off by default; turn them on with `"inlayHints": true` in the
  initialization options.

**Project.** The folder the editor opens is the project when it holds
`pagezero.toml`. A file also finds the `pagezero.toml` above it. A file with no
project gets file-only features (the files in its folder count as its program).
Positions use UTF-16 as the protocol says; CRLF files and Windows paths
(`file:///C:/...`) work.

**Trust.** Analysis runs inside the server and starts nothing. A build on save
runs assemblers and compilers, so it needs a trusted folder, as `pagezero
build` and `pagezero mcp` do ([section 18](#18-trusted-folders)). In a folder
that is not trusted the server logs once: open the folder in PageZero and
choose `File > Trust Project Folder`. The server never trusts a folder.

**Options** (initializationOptions, all optional): `inlayHints` (default
false), `buildOnSave` (default true), `target` (the target to build on save;
default the first).

**VS Code.** There is no PageZero extension. Install the generic extension
"Generic LSP Client" (`llllvvuu.llllvvuu-glspc`, repository
`llllvvuu/vscode-glspc`) and set its options. Its setting names, taken from
its `package.json`, are `glspc.serverCommand`, `glspc.serverCommandArguments`,
`glspc.languageId` and `glspc.initializationOptions`:

    {
      "glspc.serverCommand": "/path/to/pagezero",
      "glspc.serverCommandArguments": ["lsp"],
      "glspc.languageId": "asm",
      "files.associations": { "*.asm": "asm", "*.tas": "asm", "*.a65": "asm", "*.inc": "asm" }
    }

The extension serves one language ID. For BASIC, install a second copy of it
as its README describes ("Multiple LSP Servers") with `"glspc.languageId":
"basic"` and `"files.associations": { "*.bas": "basic" }`. If the program is
not found, see its README on `PATH` (`glspc.environmentVariables`).

**Neovim** (0.10 or later, for `vim.fs.root`; `vim.lsp.start`):

    vim.filetype.add({ extension = { asm = "asm", tas = "asm", a65 = "asm", bas = "basic", sbas = "basic" } })
    vim.api.nvim_create_autocmd("FileType", {
      pattern = { "asm", "basic" },
      callback = function(args)
        vim.lsp.start({
          name = "pagezero",
          cmd = { "/path/to/pagezero", "lsp" },
          root_dir = vim.fs.root(args.buf, { "pagezero.toml" }) or vim.fs.dirname(vim.api.nvim_buf_get_name(args.buf)),
          init_options = { inlayHints = false },
        })
      end,
    })

With nvim-lspconfig, the same as a custom server: `configs.pagezero = {
default_config = { cmd = { "/path/to/pagezero", "lsp" }, filetypes = { "asm",
"basic" }, root_dir = lspconfig.util.root_pattern("pagezero.toml") } }`, then
`lspconfig.pagezero.setup({})`.

**Zed** (`settings.json`; Zed needs a language for the file type, which a
small extension or the built-in "Assembly" language gives):

    {
      "languages": { "Assembly": { "language_servers": ["pagezero"] } },
      "lsp": { "pagezero": { "binary": { "path": "/path/to/pagezero", "arguments": ["lsp"] } } }
    }

**Helix** (`languages.toml`):

    [language-server.pagezero]
    command = "/path/to/pagezero"
    args = ["lsp"]

    [[language]]
    name = "c64asm"
    scope = "source.c64asm"
    file-types = ["asm", "tas", "a65", "inc"]
    roots = ["pagezero.toml"]
    comment-token = ";"
    language-servers = ["pagezero"]

    [[language]]
    name = "c64basic"
    scope = "source.c64basic"
    file-types = ["bas", "sbas"]
    roots = ["pagezero.toml"]
    language-servers = ["pagezero"]

On Windows give the full path of `pagezero.exe` (in JSON and Lua, with double
backslashes or forward slashes). `.s` files belong to ca65 or GNU assembly in
many editors; map `*.s` to the same language only in projects that use ca65.

**What was and was not verified.** The protocol, every request, positions with
non-ASCII text and CRLF, Windows paths, the trust rule and the program itself
over pipes are tested. The Neovim snippet is run by a test in headless
Neovim (when `nvim` is installed). The VS Code setting names, the Zed
`lsp.<name>.binary` and `language_servers` settings and the Helix
`languages.toml` keys were checked against the official documentation of each
editor; the Zed and Helix snippets and the VS Code extension were not run
here.

### 3.7 Debugging from other editors (DAP)

`pagezero dap [project-dir]` is a Debug Adapter Protocol server on standard
input and output (no network). An editor that speaks DAP starts it, and then
builds the project, runs it in VICE under PageZero's debugger and shows
breakpoints, stepping, the call stack, registers, C locals, memory and the
disassembly. It uses the same code as the window and `pagezero mcp`, so
conditions, hit counts and logpoints behave as in the IDE. The project folder
must be trusted (`File > Trust Project Folder` in PageZero); an untrusted
folder is refused at `launch` with that instruction. VICE and its ROMs come
from PageZero's settings, and VICE always ends when the session ends (a
`disconnect`, a `terminate`, the end of the input or a signal).

The flow is the usual one: `initialize`, `launch`, the `initialized` event,
`setBreakpoints`, `configurationDone`. The build and the start happen at
`configurationDone`; build problems come as `output` events, and a build that
fails ends the session. Breakpoints are unverified until the build is done,
then a `breakpoint` event reports them.

`launch` arguments (all optional): `project` (the folder, default the one given
on the command line), `target` (default the first), `machine` (must match the
project's machine, a check only), `stopOnEntry` (pause right after the start)
and `noDebug` (run without the debugger).

What is supported:

- Breakpoints on source lines, with a condition (a VICE expression such as
  `A == $20`; with `&&` put each comparison in parentheses), a hit condition
  (`5`, `== 5`, `>= 5` or `> 5`) and a log message (the logpoint template of
  the IDE: `x={X:d} border={$d020}`; its output appears in the debug console).
  Instruction breakpoints take an address, `0x0801` or a label with an offset.
  A condition, hit condition or log message that cannot be used is not applied:
  the breakpoint stays unverified, is not set, and every `breakpoint` event
  repeats the reason, until the setting is fixed.
- `continue`, `next`, `stepIn`, `stepOut` and `pause`, by line or, with the
  `instruction` granularity, by instruction. A stop for BRK, a jammed CPU or a
  BASIC error is reported as an exception. BASIC programs step by line.
- `stackTrace` (the call stack of the IDE), the scopes Registers and (for C)
  Locals, `setVariable` for registers, `evaluate` (registers, labels, `$addr`,
  C locals; `expr,w` reads a word), `readMemory`, `writeMemory` (base64, at
  most 4096 bytes), `disassemble`. There is one thread, `6510`.
- Not supported: `attach`, step back (the IDE's reverse step needs a recorded
  timeline that a headless session does not have), watchpoints and
  `restart`.

Source paths are absolute in DAP; they are mapped to paths in the project, and
a path outside the project folder is refused. Messages are capped at 1 MB.

**Neovim (nvim-dap)** needs no extension:

```lua
local dap = require("dap")
dap.adapters.pagezero = {
  type = "executable",
  command = "/path/to/pagezero",
  args = { "dap" },
}
dap.configurations.asm = {
  { type = "pagezero", request = "launch", name = "PageZero: run in VICE",
    project = "${workspaceFolder}", stopOnEntry = false },
}
```

**Zed** (`.zed/debug.json`) and **Helix** (`languages.toml`) take a command
the same way: `command = "pagezero"`, `args = ["dap"]`, request `launch`. Check
the exact keys in their documentation, which changes.

**VS Code** cannot start an arbitrary debug adapter from `launch.json` alone:
it needs a small extension that registers a debugger type with a
`DebugAdapterExecutable` (`command: "pagezero"`, `args: ["dap", folder]`) and
declares the `launch` attributes above in its `package.json`. PageZero does not
ship one. Generic "DAP client" extensions from the marketplace that run a
command as the adapter work the same way.

**What was and was not verified.** The protocol, the breakpoint mapping, the
path and trust rules and the end of VICE on disconnect and on the end of the
input are tested with a fake debugger. One session was run against a real VICE
(break on a line, step, read registers, terminate). No real editor was tried:
the nvim-dap, Zed, Helix and VS Code settings above are not tested.


### 3.8 Version history

Which version brought what, for notes and specs written against an older
PageZero. The full list is in `CHANGELOG.md`.

- 1.0.0 (2026-12-07): the first stable release: the IDE (editor, build,
  run and debugger in VICE).
- 1.3.0 (2026-12-12): game tests (recorded input, `tests/*.gametest.toml`)
  in the IDE.
- 1.5.0 (2026-12-19): the command line, `pagezero build`, `pagezero test`
  and `pagezero run` ([section 3.4](#34-command-line)); the MCP server
  `pagezero mcp` ([section 3.5](#35-ai-agents-mcp)); `pagezero lsp` and
  `pagezero dap` ([sections 3.6](#36-other-editors-language-server) and
  [3.7](#37-debugging-from-other-editors-dap)).
- 1.7.0 (2026-12-22): the built-in emulator ([section 5.1](#51-the-built-in-emulator)).
- 1.9.0 (2026-12-24): the MCP tools `screen`, `wait_for_screen`,
  `type`, `game_test` and `listing`, `run` and `wait_stop` that stop when
  a BASIC program is back at READY, `#pack off` in structured BASIC, Move
  Line Up and Down and Duplicate Line in the editor, and the debugger on the
  built-in emulator.
- 1.10.0 (2026-12-25): BASIC line cost in the editor gutter and the BASIC
  line profile (exact on the built-in emulator), the MCP tools `basic_cost`,
  `profile` and `answer_keys`, `warp` and `ti` for `run`, game tests for pure
  BASIC programs, and constant folding, `var const` and constant `if` in
  structured BASIC.
- 1.10.1 (2026-12-25): MCP `run` never leaves VICE stopped after `warp` or
  `ti` and keeps your breakpoints, clear answers from a stopped emulator,
  and file names and SUB spans in profiles.
- 1.10.2 (2026-12-26): MCP `write_memory` and `basic_heap`, ROM routine and
  BASIC line in stops, BASIC-only calls pick the BASIC target, long VICE
  monitor lines in profiles, and `answer_keys` waits for the last key.
- 1.10.3 (2026-12-26): structured BASIC no longer writes a long variable name
  next to a SUB of the same name, the BASIC memory estimate at build, a LIST
  line over 80 characters is a warning, and MCP `vice_log`, the sound device
  setting with `sound`, and an idle timeout. Also `basic_heap` with a `stack`
  report and `mark`, `type` with `{stop}`, `run` with `video`, `profile` for
  build, test, run and game_test, `png` screens that say their `source`, game
  tests with labels, `ne`/`ge`/`le`/`between`, `size`, `[[poke]]` and `[[read]]`
  steps and `target` per file (and `type` reads letters of either case as the
  plain letter keys), the first-call reason when VICE is gone, and
  `answer_keys` that stops before an answer it should not give.
- 1.10.4 (2026-12-27): MCP `run` `preload` and the target `preload` key,
  the target `needs` key, an info on loops whose back-jump scans many lines
  and back-jumps in `basic_cost`, `ram[...]` in assembly tests, BASIC
  variable lookup cost in profiles, folding of constant AND/OR, game test
  `max_frames` and `[[screenshot]]`, and MCP fixes for sessions under load.
- 1.10.5 (2026-12-27): MCP `export_listing`, a slimmer `listing`, `defines`
  and `profile` for one-call release builds, `run` `boot` and
  `type_after_boot`, data-only preload items, implicit consts from defines in
  structured BASIC, `read_memory` to a file, `type_in_check`, a game test
  joystick that no longer changes the RAM under the CIA, and no undefined-name
  warning for names in included files.
- 1.10.6 (2026-12-28): MCP `screen` `border`, `vicii_model` for `run` and
  `game_test`, and the `[emulator] vicii_model` setting.
- 1.10.7 (2026-12-29): cartridge chip `offset`, `length` and `spread`, `disk8`
  and `drive8` for `run`, `game_test` and targets, game tests for cartridges,
  `host_keys`, and BREAK reported at the start of `run`.
- 1.10.8 (2027-01-01): a cartridge run in VICE attaches a private copy, so the
  built `.crt` never changes; MCP `drive` and the game test step
  `drive8 = "off"`/`"on"`; a VICE with drive 8 switched off is not reused.
- 1.10.9 (2027-01-02): disk targets take `interleave` (target and per `programs`/`files`
  entry); game tests count all failed assertions and list the first 256.


## 4. A first session

1. Install VICE ([section 5](#5-vice-and-the-roms)) and start PageZero.
2. `File > New Project...` (or the `Open Folder` button of the empty explorer
   for an existing folder; New Project is Ctrl+Shift+N (Cmd+Shift+N on a Mac,
   in the JetBrains keymap Alt+Shift+N and Cmd+Alt+N), and Open Folder is
   Alt+Shift+O (Cmd+Shift+K on a Mac) in both keymaps, because
   Ctrl+Shift+O is Go to Symbol in File in VS Code). The dialog lists templates ([section 8.3](#83-templates)). Choose
   `Assembly demo with a raster interrupt` (the dialog starts on it, marked
   "recommended") or `BASIC game`: both build with
   tools that are built into PageZero. Type a name and create it: the project
   folder goes into `PageZero Projects` in your home folder (made when the
   first project is created) unless you pick another folder with `Browse`.
   The dialog remembers the last template and folder.
3. `Build > Build` (Ctrl+Shift+B, Cmd+Shift+B on a Mac) assembles the program.
   Messages appear in the Problems panel (Ctrl+Shift+M).
   The `Tests only` toggle in the panel header lists only the 6502 and game
   test results, so a long build log does not hide them. With the keyboard in the
   panel, T turns the filter on and off (the tooltip of the toggle shows it).
4. `Build > Build and Run` (Ctrl+F5; Cmd+R on a Mac) starts VICE with the program.
5. `Debug > Start Debugging / Continue` (F5) starts it under the debugger:
   set breakpoints with F9 or a click in the gutter next to a line first.

   A machine code program that loads somewhere other than $0801 (for example
   `* = $c000`) has no BASIC `SYS` line, so VICE alone would not start it. Run and
   Debug start it for you by typing `SYS 49152` (its load address) once VICE has
   loaded it, and the status says so (it shows that it waits for the load, up to
   10 seconds; the wait ends at once if VICE exits or crashes meanwhile). This works for C64 machine code programs built to a `.prg`
   only. A program that loads under ROM or I/O (`$A000-$BFFF`, `$D000-$FFFF`) or
   in the zero page, stack or system area (below `$0334`) cannot be started with
   `SYS`: the status says so at once; move the program to RAM such as `$C000`.
   In other cases the status says what to type, or to add a BASIC `SYS` line, or
   to set the start address with the origin directive of your assembler before
   the first instruction (`* = $c000` in the built-in one). KickAssembler also
   has `BasicUpstart2`, which writes the `SYS` line for you.

With nothing open, the editor area shows a start screen: New Project, Open
Folder, Open File, Try an Example, Tutorial, and a list of your recent folders.
The buttons of New Project, Open Folder and Open File show their keys. Use the
mouse, or Up and Down and Enter. It shows no tab strip. Typing does nothing
there (Space then does not run the selected action until an arrow key or Enter); a recent folder on a drive or share that is not connected stays in the list and says it is not available; the screen goes as soon as a folder or file opens (`File > New File`
also opens an Untitled tab). The status bar stays quiet and no hint toast
shows over the screen or while a tutorial runs. The explorer beside it offers
`Open Folder` and `New Project` too.

A moment after start PageZero looks for VICE in the background. If none is
usable, a bar under the toolbar says so. When Homebrew (macOS) or winget
(Windows) is there, its button reads `Install VICE`: it opens the Tools window
on VICE and asks to confirm the install command ([section
7.9](#79-tools-and-emulators)). Without a package manager the button reads
`Install or Locate...` and only opens the Tools window on VICE. The cross hides
the bar. Both buttons also work from the keyboard (Tab to move to
one, Enter or Space to press it). If you pressed Run before VICE was set up,
the Run starts again by itself as soon as VICE is found (the Tools window
closes then, so you see the run); if you close the Tools window without VICE
found, that Run is cancelled and the status bar says so. The same holds for any
tool: a build that failed for want of an assembler, a compiler or Java starts
again after you install or locate it.

If VICE is not found, the status bar tells you which setting to make (it
reads "The VICE emulator is not set. Set vice.c64 in ..." with the path of
your settings file). [Section 5](#5-vice-and-the-roms) explains it.

Opening a single source file (`File > Open File`, or giving it on the command
line) also works: a `.bas`, `.sbs`, `.tsb`, `.sbas`, `.asm`, `.c` or `.p8` file
without a project is built as a one-file project that writes
`build/<name>.prg` in its folder.

## 5. VICE and the ROMs

PageZero runs and debugs programs in **VICE** (the `x64sc` emulator, the
accurate C64). It talks to VICE through VICE's binary monitor and text monitor
on `127.0.0.1` only (a free local port); nothing is open to the network.

**Version.** VICE 3.10 is the version PageZero was tested with. Debugging
needs a VICE with the binary monitor. The profiler ([section 12](#12-profiler-and-raster-timeline)) uses the
`prof` command of VICE 3.8 and later; the raster timeline and the
execution history need the CPU history command of VICE 3.10. Use 3.10 or later
for everything.

When PageZero has no folder to keep its settings in (a read-only user folder),
it cannot check for VICE and shows no bar; a Run that finds no VICE says so.

**Installing VICE.** `Tools > Tools and Emulators…` installs it for you
(Homebrew on macOS, winget or the official zip on Windows) or shows the
command for your Linux distribution; see [section 7.9](#79-tools-and-emulators). By hand:

- macOS: `brew install vice`, or the application bundles from the VICE website
  (vice-emu.sourceforge.io). For a bundle, give the program inside it, that
  is `.../x64sc.app/Contents/MacOS/x64sc`.
- Windows: download the "GTK3VICE" or "SDL2VICE" zip from the VICE website and
  unpack it, for example to `C:\Tools\GTK3VICE-3.10`. The program is
  `x64sc.exe`.
- Linux: `sudo apt install vice` (Debian, Ubuntu), or your distribution's
  package, or build it from source. The program is `x64sc`.

**How PageZero finds VICE.** It uses

1. the setting `vice.c64` in `settings.toml` ([section 6](#6-settings)), when set: an absolute
   path of the emulator program, or
2. the plain name `x64sc` (`x64sc.exe` on Windows) looked up in your `PATH`,
   and when that finds nothing, on macOS and Linux in the usual install
   folders: `/opt/homebrew/bin`, `/usr/local/bin`, `/opt/local/bin`, and on
   macOS the official VICE folders `/Applications/vice-*/bin`,
   `/Applications/vice-*/x64sc.app/Contents/MacOS` and
   `/Applications/VICE*.app/Contents/MacOS` (Linux also looks in
   `/home/linuxbrew/.linuxbrew/bin` and `/snap/bin`).

A program started from Finder or the Dock gets only a minimal `PATH`, but the
folders above are searched anyway, so Homebrew's `x64sc` is found. The same
holds for the other tools (`java`, `acme`, `64tass`, `cc65` and so on). No
login shell is started. If VICE or a tool is somewhere else, put its full path
into the settings:

```toml
[vice]
c64 = "/path/to/x64sc"
```

Windows example: `c64 = 'C:\Tools\GTK3VICE-3.10\bin\x64sc.exe'` (use single
quotes so that backslashes stay as they are). Check with `which x64sc`
(macOS, Linux) or `where x64sc` (Windows).

A VIC-20 project ([section 8.8](#88-vic-20-projects)) runs in VICE's `xvic`,
found the same way: the setting `vice.vic20`, else the plain name `xvic`
(`xvic.exe`) in `PATH` and the folders above. `xvic` comes with every VICE
install. Plus/4 and C128 projects ([section 8.9](#89-plus4-and-c128-projects))
use `xplus4` (setting `vice.plus4`) and `x128` (setting `vice.c128`) the
same way.

**ROMs.** PageZero ships no ROM. When a feature needs a ROM image, PageZero
reads it from the data directory of the same VICE installation, from the
folder `C64` there (`chargen`, `basic`, `kernal`). This is used for the
character set in the text screen editor and in the graphics import, for the
BASIC and KERNAL ROMs for tunes written in BASIC, and for glyphs in the C64
screen view. VICE itself finds its own ROMs when it runs a program. If a
feature says that the character ROM was not found, the setting `vice.c64`
points to a program whose data directory PageZero cannot find; the layouts it
knows are the Unix install (`bin` next to `share/vice`), a macOS application
bundle and the Windows zip.

**What PageZero starts VICE with.** `x64sc`, the binary monitor on
`127.0.0.1`, a `.prg` started by injection into RAM (no drive; also when
debugging; a disk image, and a program behind a BASIC extension loader, load
from the emulated drive), the video
standard of your settings (PAL or NTSC) and optionally warp speed until the
program starts. A project's extra SID chips ([section 15.7](#157-sid-chips-in-a-run)) and cartridges are
added. VICE is stopped when you close PageZero. If PageZero is killed hard on macOS, the next start ends the VICE it left behind (only one that PageZero started and whose PageZero is gone). A project file can never name
the emulator or its options.

**VICE's working folder.** VICE runs in the project folder (the folder of
`pagezero.toml`), or in your home folder when there is no project. What you
save from VICE's own menus under its default or a relative name (screenshots,
snapshots, recordings, new disk images) lands there. PageZero never deletes
anything in that folder, and starting VICE writes nothing to it.

Emulator settings ([section 6](#6-settings)): `[emulator] video = "pal"` or `"ntsc"`, and
`warp_until_start = true`.

**VICE comfort.**

- Closing the VICE window quits at once, without VICE's question (PageZero
  starts VICE with `+confirmonexit`). Set `[emulator] confirm_on_exit = true`
  to get the question back.
- Run reuses the VICE it started when it is still running and was started with
  the same options: the new program is loaded and started through the monitor
  instead of opening a second window. A different video standard, extension,
  SID setup or project, a cartridge, and the debugger always start a fresh
  VICE. So does a Run after a machine code run that stopped on a run time
  error, and a Run when the watch of the last run cannot let go of the
  emulator. Set `[emulator] reuse = false` to always start a new one.
- The position and size of the VICE window are remembered per machine in
  `vice-window.json` next to `settings.toml` (never in your own VICE
  configuration) and passed with `-windowxpos`, `-windowypos`, `-windowwidth`
  and `-windowheight`. They are read from VICE every few seconds and when it is
  stopped. Set `[emulator] remember_window = false` to switch it off.
- Build > Toggle VICE Sound (also in the palette) mutes or unmutes the running
  VICE and saves the choice as `[emulator] sound` (default `true`), which
  is also what the next VICE starts with.
- Build > Restart Program (Ctrl+Shift+F5 in the VS Code keymap, Ctrl+F5 in the
  JetBrains one, Cmd+Alt+Shift+. on a Mac) resets the
  machine and starts the program again. It saves the open files and builds
  first (nothing is rebuilt when no source changed), so an edit that Apply
  Changes refused is in the program that starts; a failed build keeps the running program. Under the
  debugger the same debug session goes on (breakpoints and watches stay).
  Without a running VICE it does a normal Run.
- While a program runs the toolbar also shows Restart and Apply Changes next
  to Stop, and the Debug menu starts with Stop, Restart Program and Apply
  Changes. A submenu whose items are all unavailable is greyed.
- Pressing F5 while a program already runs only says so in the status line
  (with the Pause key). The splitter above the debug panels shows a grip of
  three dots under the pointer.
- Build > Apply Changes to Running Program (Alt+F5; Ctrl+Alt+U on Linux, where the window managers take Alt+F5; also in the palette)
  writes your edits into the program that runs, without a reset; see
  [Apply Changes to Running Program](#11-debugger) in the debugger section.

### 5.1 The built-in emulator

PageZero has a C64 of its own beside VICE: fast to start and light, for a
quick Run and for trying things out, but less accurate than VICE. Open it with
`View > Panels > Built-in Emulator` or run the project in it with
`Build > Built-in Emulator > Build and Run in Built-in Emulator`
(Alt+Shift+- ; Cmd+Alt+- on a Mac; also in the command palette). That builds
the project like Run does, puts the folder of the built program in drive 8
and starts the program with RUN (a program at $0801) or SYS (any other load
address). When the project builds a disk image (D64, D71 or D81), the image is
drive 8 and the first PRG on it is the program that starts (an image with no
PRG is only mounted). To make Run itself use it, set `Settings > Emulator > Run starts
programs in` to `Built-in emulator` (`[emulator] run_target = "builtin"`);
Debug then uses it too, where it can (see "Debugging on the built-in
machine" below).

The ROMs. PageZero ships no ROM data. The built-in C64 reads the KERNAL,
BASIC and character ROMs from your VICE installation (the C64 VICE that Run
uses, or `x64sc` on the PATH), or from the files you choose in
`Settings > Emulator` (`KERNAL ROM file`, `BASIC ROM file`, `Character ROM
file`; Enter chooses a file, Left goes back to the ROM of VICE). Without
either, the panel says so and offers to open the settings. The ROMs are read
when the emulator starts, never when PageZero starts. When you choose or clear
a ROM file in the settings, the running machine ends: with the panel open it
starts again at once with the new ROMs, otherwise the next open of the panel
does. No restart of PageZero is needed.

PAL or NTSC. The built-in C64 is a PAL machine (6569 VIC-II, 63 cycles on 312
lines, 50.125 frames a second) or an NTSC one (6567R8, 65 cycles on 263
lines, 59.826 frames a second, the CIA clocks fed with 60 Hz, the SID clocked
at 1022727 Hz). The same video standard setting as for VICE chooses it:
`Settings > Run > Video standard`, the toolbar's machine menu or `[emulator]
video = "ntsc"`. A machine that is running keeps its chip until its next
reset: the Reset button, Build and Run or Debug in Built-in Emulator (a
program that runs is not cut off); a machine started later starts on the new
standard. The KERNAL sees the chip as on a real C64: `PEEK(678)` ($02A6) is 1
on PAL and 0 on NTSC. Run to Raster Line takes lines 0 to 311 on PAL and 0 to
262 on NTSC.

The panel. The screen is shown at the largest whole-number scale that fits,
with square pixels and the Pepto palette; it shows the 384 x 272 PAL picture
VICE shows by default, or 384 x 232 on NTSC. The toolbar has Run/Pause, Reset, Warp (as fast as
it goes, without sound), the joystick on the keys (off, port 2, port 1),
Mount Disk Image (D64, D71 or D81 as drive 8) and Mount Project Folder.
Close (or the command again) hides the panel and pauses the machine; nothing
runs while it is paused or hidden. Sound goes through reSIDfp (a 6581, or an 8580 when you choose it in
`Settings > Emulator > SID chip`) to the
system's output when `[emulator] sound` is on. A line under the screen
tells what to know about the machine: that there is no sound (the audio output
could not be opened), that the KERNAL has LOAD and SAVE code PageZero does not
know (drive 8 is off; choose another KERNAL), a ROM image that is not a known
one, and what drive 8 serves. When you open another project, a folder of the
old project is taken out of drive 8 (a disk image you chose stays) and the
status line says so.

The keyboard. The screen takes the keyboard only while it has the focus:
click it (opening the panel by a command focuses it too). While it has the
focus every key of the C64 goes to the C64 and no IDE command runs, F1 to F8
and Esc included (F5 is not Debug there, F1 is not Help). F12, the Back to
editor button of the panel or a click outside gives the keyboard back; F12
never reaches the C64 (Esc is RUN/STOP and Tab is CTRL there). The IDE keeps
its Cmd shortcuts on a Mac and its Ctrl shortcuts on Windows and Linux (Ctrl+S
saves even then). The C64's C= key is Ctrl on a Mac and Alt on Windows and
Linux (the left or the right one), because Ctrl is the IDE's shortcut key
there; Alt+1 to Alt+8 type the colours then, as C=+1 to C=+8 do on a C64. So on
Windows and Linux every Alt chord goes to the C64 while its screen has the
keyboard, Alt+Shift+- (Build and Run in Built-in Emulator) included. To use that
shortcut, press F12 first to leave the screen, or use the Build menu. AltGr (the right Alt of the Polish and German layouts; Windows reports it as Ctrl+Alt) is never C=, so the characters typed with it are typed as they are in the symbolic mapping; for the same reason Ctrl+Alt chords never reach the C64. The
keys are mapped by position, as on a US keyboard, unless Settings, Built-in
emulator, Keyboard mapping (`[emulator] keyboard = "symbolic"`) is Symbolic:
then the character a key types is the character the C64 gets (so the Polish and
German layouts work: `"` is C64 SHIFT+2, `:` and `@` are the C64 keys of those
characters, a letter with no C64 equivalent is ignored), and only the special
keys below are positional. A host Shift adds SHIFT to a special key (Shift+Home
is CLR). In the positional mapping:

- Letters, digits, Space, Return (RETURN), Backspace (DEL), Shift (SHIFT).
- The key right of 0 is +, the next one is -; `[` is @, `]` is *, `;` is :,
  `'` is ;, `\` is =, `` ` `` is the left arrow, `,` `.` `/` as they are.
- Esc is RUN/STOP, Tab is CTRL, Ctrl (Mac) or Alt (Windows, Linux) is C=, Home is CLR/HOME, End is £,
  Delete is the up arrow, Page Up is RESTORE.
- The cursor keys are CRSR (Left and Up with SHIFT); F1 to F8 as on the C64
  (F2, F4, F6, F8 are SHIFT with F1, F3, F5, F7).
- With the joystick on the keys, the cursor keys are the directions and
  Space is fire, on the port shown in the toolbar.

What it cannot run (use VICE for these): there is no true 1541. Drive 8 is a
virtual drive that serves LOAD, SAVE and the directory (`LOAD"$",8`) from a
folder or a disk image, so fast loaders, custom drive code and drive
commands do not work. `OPEN15,8,15:INPUT#15,A,B$,C,D` reads the drive's
status; any other device answers `?DEVICE NOT PRESENT ERROR`. A SAVE in a
folder replaces the file LOAD finds (`@0:NAME`; letter case does not matter)
and never follows a link. A SAVE to a disk image is written to the image
file at once; if that fails (the file is read-only or gone) the SAVE ends
with an error and the image is unchanged. A failed SAVE prints an error in
BASIC. No cartridges, tapes, REU or light pen
yet. The picture follows the
VIC-II timing model of the debugger; a few rare tricks (mid-cycle colour
changes, the sprite crunch, "late BA") are simplified.

Debugging on the built-in machine. `Build > Built-in Emulator > Debug in
Built-in Emulator` (also in the command palette; no key of its own) builds
the project with the debug profile like Debug, shows the panel, attaches the
debugger to the panel's machine, puts the breakpoints in, resets the machine
and starts the program (RUN or SYS, as Build and Run in Built-in Emulator
does). With the run target set to the built-in emulator, Debug (F5) does the
same for C64 projects, and still uses VICE for a program the built-in machine
cannot debug (BASIC, a BASIC extension, a tape or a cartridge), so F5
always works. The debug dock, the debug bar, the editor's breakpoints and
the status line are the same as with VICE, and so are:

- breakpoints on lines and addresses, with conditions in VICE's syntax
  (`(X == 5) && (@cpu:$d012 > $80)`: registers A X Y SP PC FL, RL for the
  raster line and CY for its cycle, `@cpu:`, `@ram:`, `@rom:`, `@io:`
  memory, a plain number is hexadecimal), ignore counts and logpoints;
- watchpoints on loads, stores and execution of a range, with conditions,
  stopping after the instruction that made the access (the instruction's
  own fetches are not loads); like in VICE they wait until the program
  reaches its start, so the KERNAL's start-up does not stop on them;
- Step Into, Step Over, Step Out, stepping by source lines (C and other
  languages with a line map), Run to Cursor, Run to Raster Line and Step
  Frame, Pause and Continue;
- stops at IRQ, NMI and BRK, and on a JAM;
- the registers (A, X, Y, SP, PC, the flags and the processor port $00 and
  $01 can be edited), memory in the CPU's view, the RAM below the ROMs, the
  ROMs and the I/O area, with changed bytes marked; the call stack; the
  cycle count between stops (exact, no text monitor needed) and Reset
  Stopwatch; Apply Changes and Restart Program.

A paused or stopped machine uses no CPU. Hiding the panel does not pause a
machine under the debugger; Stop ends the debug session and pauses the
machine. What only VICE has is off in such a session and says so ("Only
VICE has this"): rewind (Step Back and the Rewind tab), snapshots, the
profiler and coverage, the raster timeline and the VIC frame capture,
function timing, write counts, the execution history and drive debugging
(there is no 1541 CPU). BASIC debugging is not there either.

## 6. Settings

Settings are a TOML text file. `File > Settings` (on a Mac `PageZero >
Settings…`, Cmd+,; Ctrl+, on Windows and Linux) opens a dialog for the most
used ones (see 6.1); everything else you edit in the file with any text
editor (it can be opened inside PageZero with `File > Open File`). Restart
PageZero after you change the file (the debugger and profiler options are
read when a debug session starts). A few commands write to the file themselves: `File >
Trust Project Folder`, `View > Show Git Changes in Gutter`, `Edit > Vim Mode`
(and `:set vim`), `Music > Set SID Chips for VICE` (that one writes to the project file) and the HVSC folder
chooser.

Location of `settings.toml`:

| System | Path |
| --- | --- |
| macOS | `~/Library/Application Support/pagezero/settings.toml` |
| Windows | `%AppData%\pagezero\settings.toml` |
| Linux | `$XDG_CONFIG_HOME/pagezero/settings.toml`, usually `~/.config/pagezero/settings.toml` |

A missing file means the defaults. The file may be at most 1 MB. Unknown keys
are ignored (an older program can read a newer file); a wrong value (for
example `emulator.video = "secam"`) makes the whole file invalid. At start a
notification then names the file, the line and the problem, with **Open
Settings File**; until it is fixed the defaults are used, the Settings dialog
says the file cannot be read, and no change made in the window is written
into it.

A change made in the window (a toggle, a path, Trust Project Folder) edits
only its own line and keeps the rest of the file: comments, the order, a
UTF-8 BOM and CRLF line ends. Tables written as `[ editor ]`, `["editor"]`,
dotted keys (`editor.minimap = true`) or a one-line inline table
(`editor = { minimap = true }`) are edited in place. When a change would leave
a file that does not load, nothing is written and the message says why; edit
that key by hand.

**Programs come only from this file (or from your `PATH`), never from a
project.** A path must be absolute or a plain program name; a relative path
with a folder part is refused. On Windows `.exe` is added when missing, and
`.bat` and `.cmd` files are refused.

Full list of keys:

```toml
[ui]
language = ""                 # "en" or "pl"; empty means the system language (section 20)
theme = ""                    # the colour theme (section 6.2); empty means "system"
reduce_motion = "system"      # "on", "off" or "system" (section 6.2); empty means "system"

[vice]
c64 = "/path/to/x64sc"        # the emulator for the machine "c64"
vic20 = "/path/to/xvic"       # the emulator for the machine "vic20" (section 8.8)
plus4 = "/path/to/xplus4"     # the emulator for the machine "plus4" (section 8.9)
c128 = "/path/to/x128"        # the emulator for the machine "c128" (section 8.9)

[emulator]
video = "pal"                 # "pal" (default) or "ntsc", for VICE and the built-in emulator
warp_until_start = false      # run at full speed until the program has started
confirm_on_exit = false       # true: VICE asks before its window closes
sound = true                  # false: VICE starts muted (Toggle VICE Sound)
sound_device = "default"      # "none": VICE gets -sounddev dummy and opens no audio device
# vicii_model = "8565"        # VIC-II chip (-VICIImodel): 6569, 6569r1, 8565, 6572, 6567, 8562, 6567r56a; default: VICE's own
reuse = true                  # Run reuses the running VICE when the options match
remember_window = true        # reopen the VICE window where it was
run_target = "vice"           # "builtin": Run starts C64 programs in the built-in emulator
keyboard = "positional"       # "symbolic": the typed character is the C64's, whatever the layout
kernal_rom = ""               # ROM files of the built-in emulator; empty: from the VICE installation
basic_rom = ""
char_rom = ""
sid_model = "6581"            # the built-in emulator's SID: "6581" or "8580"

[run]
hot_reload_on_save = false    # true: saving a project file applies the change to the running program

[tools]                       # each empty value means "look it up in PATH by its name"
acme = ""
64tass = ""
kickass_jar = ""              # KickAss.jar, needs Java
java = ""                     # JAVA_HOME/bin/java, then "java" in PATH, when empty
ca65 = ""
ld65 = ""
cc65 = ""                     # the cc65 compiler proper
cc65_home = ""                # cc65 data directory (cfg, lib, asminc, include); empty: worked out from ca65
oscar64 = ""
llvm_mos = ""                 # mos-c64-clang; mos-c64-clang++ is taken from next to it
dasm = ""
prog8c = ""                   # path of the prog8c jar (needs Java), or of a launcher
mospeed_jar = ""              # absolute path of MOSpeed's basicv2.jar (needs Java)
sidreloc = ""                 # for relocating a tune
exomizer = ""                 # packs a program after the build, see section 8.5
clangd = ""                   # C completion and diagnostics (optional)
git = ""                      # the git program of the gutter markers and the Git panel
default_assembler = ""        # "auto" or an assembler ID, used when a source gives no hint
default_compiler = ""         # "auto", "cc65", "oscar64" or "llvm-mos"

[editor]
minimap = false
asm_info = true               # address, cycles and bytes in the gutter of assembler files (hidden while the text area is under 60 characters wide)
git_markers = true            # added, modified, deleted lines in the gutter
sticky_scroll = true          # the headers of the enclosing scopes stay at the top of the editor
breadcrumbs = true            # the path and scope bar above the text
pixel_font = false            # the built-in C64-style font
petscii_glyphs = true         # {clr} and friends in strings as C64 characters
petscii_charset = "lower"     # "lower" or "upper"
vim = false                   # the Vim mode, see "Vim mode" in section 9
inlay_hints = true            # hints after the lines: addresses, values, BASIC names
word_wrap = "text"            # new tabs wrap long lines: "text" (text and Markdown), "on", "off"
auto_number = true            # BASIC: Enter at the end of a numbered line starts the next number
auto_number_step = 10         # the distance of the automatic line numbers, 1 to 1000

[format]                      # Edit > Format Document
asm_mnemonic = 8              # columns, 0-based
asm_operand = 16
asm_comment = 32
basic_indent = 2
basic_keyword_case = "lower"  # "lower", "upper" or "keep"

[git]                         # the Git panel (section 9.1)
pull = "ff-only"              # "ff-only" (default), "rebase" or "merge"

[history]                     # the local history (section 9.4)
enabled = true                # false: keep no versions of saved files
max_versions = 50             # per file
max_days = 30                 # older versions are dropped
max_mb = 200                  # all files together; the oldest versions go first

[lsp]                         # clangd for C
disabled = false
idle_seconds = 60             # stop clangd this long after the last C file closed
flags_in_project = false      # also write compile_flags.txt into the project
check_on_save = true          # compile a saved C file with cc65 (trusted folders only)

[debug]
history_length = 64           # instructions of history shown at a stop; 0 = 64, at most 1024
measure_calls = 1             # calls "Measure Function" runs; 0 = 1, at most 1000
basic_error_stop = false      # keep VICE stopped at a BASIC run time error
error_help = true             # open the help panel when a program stops with an error
raise_on_stop = true          # bring the PageZero window to the front at a breakpoint stop

[profiler]
timeline_captures = 4         # reads for one raster timeline; 0 = 4, at most 16

[sid]
hvsc_path = ""                # your local copy of the High Voltage SID Collection

[ultimate]
host = ""                     # an Ultimate on the local network, see section 17
password = ""                 # stored as plain text
timeout_seconds = 10          # per request; 0 = 10, at most 120

[trust]
folders = []                  # folders you trust, see section 18

[dialects]                    # your own images of BASIC extensions, see section 7.4
simons = ""
tsb = ""
tsbneo = ""

[images]                      # your own images of languages planned for later, see section 7.9
comal80 = ""                  # also logo, oxford_pascal, pascal64, durexforth

[trackers.goattracker]        # also sidwizard and cheesecutter, see section 15.6
program = ""
exporter = ""
export_args = []

[packers.mypacker]            # a packer other than exomizer, see section 8.5
program = ""
args = ["{in}", "{out}"]
```

`keymap.toml` (same folder) changes keyboard shortcuts ([section 19](#19-keyboard-shortcuts)).
`vim.toml` (same folder, or `~/.config/pagezero/vim.toml`) configures the Vim
mode ("Vim mode" in [section 9](#9-the-window-and-the-editor)).

### 6.1 The settings dialog (`File > Settings`)

On a Mac the dialog is in the PageZero menu: `PageZero > Settings…` (Cmd+,).

The search field at the top takes typed text and filters the rows (Esc or Backspace clears it); the first Enter, Space, Left or Right after it opens only arms it, so a stray key cannot flip the selected row; Enter, Space or a double click changes a value (the line at the foot of the dialog says so; the line above it says what the selected row does). The list is as tall as the window allows.

Tab and Shift+Tab move through the rows and on to `Close`, so the dialog can be
used without the mouse.

The rows come in categories, each with a title:

- **Appearance**: the language, the colour theme and Reduce motion ("like the
  system", "yes", "no", see 6.2).
- **Editor**: "Wrap long lines" (`[editor] word_wrap`: plain text and Markdown
  only, every file, or no file; a tab's own Word Wrap still wins), Vim mode,
  inlay hints, the minimap, address and cycles in the gutter, Git change
  markers, the C64 pixel font, PETSCII glyphs in strings and automatic BASIC
  line numbers.
- **Run**: "Run target" (VICE or the built-in emulator, also a choice in the
  menu of the toolbar's machine chip), "Video standard" (PAL or NTSC, for VICE
  and the built-in emulator; VICE takes it when it starts next, a running
  built-in machine at its next reset or Run), "Run reuses the running VICE"
  and fast boot of the guest languages.
- **VICE**: warp at start, sound at
  start, remember the VICE window and "VICE asks before it quits".
- **Built-in emulator**: the KERNAL, BASIC and character ROM files, and the
  SID chip (6581 or 8580; a running machine switches at once).
- **Debugger**: "Help on run errors" (whether the help panel opens when a
  program stops with a run time error, on by default) and "Bring PageZero to
  the front at a breakpoint".
- **More**: the row "Ask before moving to Trash" (off after `Don't Ask Again` in the explorer), a **Tools and emulators** row and a **Settings file** row. The
  Tools row (click it or press Enter) closes the dialog and opens the Tools
  window (`Tools > Tools and Emulators…`), where every external program is
  found, checked, installed or located. The Settings file row closes the dialog
  and opens `settings.toml` in the editor (an empty file is made when there is
  none), for the options that have no row.

Every row has a one-line description: the line under the rows shows it for
the chosen row, and a tooltip shows it when the pointer rests on the row. The
**Emulator** options take effect when VICE starts next (or after you restart
a VICE that is running); the note after a change says which. When the settings
cannot be saved (the file is still loading, or there is no settings folder),
the note says that instead of doing nothing.

Use Up and Down to choose a row (they skip the titles), Enter or Space to
change it, and Left and Right to step through its values. The mouse wheel
scrolls the rows when there are more than fit; the dialog shrinks to the window
and still scrolls in the smallest window (see section 3); the buttons stay in
the box. A click on a row only selects it; a double click, Enter or Space
changes it. A thin bar at the right edge shows where the visible rows are when
there are more. Escape or the Close button closes the dialog.
Every change writes one line of the user settings file and leaves the rest of
the file (comments too) as it was. A project never gets any of this.

### 6.2 Themes

The colour theme covers the whole window: the menus, bars, panels and
dialogs, the editor's syntax colours, and the debugger, SID scope and memory
views. There are seven:

- **Follow system** (the default): PageZero Light when the system is set to
  a light look and PageZero Dark when it is set to a dark one. It is read on
  macOS, Windows and Linux (GNOME's colour scheme); where the system's look
  cannot be read, PageZero Dark is used. A change of the system's look is
  taken when the window gets the focus again.
- **PageZero Dark**,
- **PageZero Light**,
- **Solarized Dark** and **Solarized Light**,
- **Gruvbox Dark**,
- **Nord**,
- **C64**: the C64's blue screen with its light blue, and the rest of its
  palette lightened so it reads on the blue.

Pick one in `View > Appearance` (which also holds the
C64-style fonts; the language is the `View > Language` submenu), in the command palette (type "theme"), or with the Theme
row of the settings dialog. In `View > Appearance` the window shows the
theme of the row under the pointer or the arrow keys as a preview; Escape, or
moving off the theme rows, brings back the one you had, and a click or Enter
chooses. The window changes at once, without a
restart, and the choice is saved as `theme` in the `[ui]` table of the
settings file (`system`, `pagezero-dark`, `pagezero-light`,
`solarized-dark`, `solarized-light`, `gruvbox-dark`, `nord`, `c64`). An
empty value means `system`; a theme you chose before stays as it is. An edit of that line made
by hand is taken when the window gets the focus again; an unknown name means
PageZero Dark. Every theme keeps the text readable: body text has at least the
WCAG AA contrast (4.5:1) against every surface it is drawn on, so the
Solarized and Nord comments and secondary texts are a little brighter (or,
in Solarized Light, darker) than in the original palettes. The pictures in
the graphics editors keep the C64's own colours in every theme.

Buttons show a tooltip with their name and key (in the active keymap, with
the Mac's ⌘ ⌥ ⇧ ⌃ signs on a Mac) when the pointer rests on them for a
moment. Icon buttons without a label always have one.

**Motion.** A few things move for a moment (at most 120 ms, slowing down at
the end): the fill of a button fades in under the pointer and when pressed,
the mark of the shown tab (editor tabs, the debugger's groups and panels)
slides to the next one, menus and drop-down menus fade in, and
notifications slide in and fade out. When a transition has ended the window
draws nothing more: an idle window draws no frames.

**Reduce motion** (the settings dialog, or `reduce_motion` in the `[ui]`
table) turns all of that off: everything changes at once. "like the
system" (the default) follows the system's own setting where PageZero can
read it: macOS (System Settings > Accessibility > Display > Reduce motion)
and Windows (Settings > Accessibility > Visual effects > Animation effects
off) and Linux (GNOME's "enable-animations", or `gtk-enable-animations` in
`~/.config/gtk-3.0/settings.ini` or `gtk-4.0`; GNOME is asked once, in the
background). Elsewhere "like the system" keeps the transitions; choose "yes".
The dialog shows what the system asks for in brackets, and a change of the
system setting is taken when the window gets the focus again.

Every theme also keeps the other pairs of colours the window uses readable:
text under the pointer, on a pressed button, on a selected row, on primary
and danger buttons and on badges has at least 4.5:1, icons, focus rings and
selection marks at least 3:1.

## 7. Languages and tools

Every language has syntax colouring, diagnostics, a one-key build, and (where
the toolchain gives line information) source-level debugging and the 6502
panel. These need no installation: BASIC V2, structured BASIC, Simons' BASIC,
TSB, and the built-in assembler zpasm. Everything else needs the external tool
named in the table; set its path in `[tools]` or put it on your `PATH`, or
let `Tools > Tools and Emulators…` install or locate it
([section 7.9](#79-tools-and-emulators)).

| Language | Files | Tool | Built in |
| --- | --- | --- | --- |
| BASIC V2 | `.bas` (petcat-style text) | own tokenizer, byte for byte the same as `petcat` | yes |
| Structured BASIC | `.sbas` | own compiler to numbered BASIC V2 | yes |
| Simons' BASIC, TSB, TSBneo | `.sbs`, `.tsb`, or `#dialect` | own tokenizer | yes (needs your extension image to run) |
| BASIC 3.5, BASIC 7.0 | `#dialect basic35`, `#dialect basic7` | own tokenizer, for porting (not run on a C64) | yes |
| 6502 assembly | `.asm`, `.s`, `.a`, `.tas`, `.inc`, `.a65`, `.65s` | zpasm; or ACME, 64tass, KickAssembler, ca65/ld65, DASM | zpasm |
| C | `.c`, `.h` | cc65, oscar64, llvm-mos | no |
| Prog8 | `.p8` | prog8c (Java), which runs 64tass | no |
| Forth (durexForth) | `.fs`, `.fth`, `.4th` | none: runs inside VICE with the durexForth cartridge you supply ([section 7.10](#710-durexforth-and-languages-that-run-inside-the-c64)) | yes (builds a disk) |
| Logo (Commodore 64 Logo) | `.lgo`, `.logo` | none: runs inside VICE from the Language Disk you supply ([section 7.10](#710-durexforth-and-languages-that-run-inside-the-c64)) | yes (builds a disk) |
| COMAL (COMAL 80) | `.cml` | none: runs inside VICE from the COMAL 80 cartridge you supply ([section 7.11](#711-comal-80)) | yes (builds a disk) |
| Pascal (Oxford Pascal, Pascal 64) | `.pas` | none: Oxford Pascal runs inside VICE from the disk you supply, Pascal 64 is editor only ([section 7.12](#712-pascal-oxford-pascal-and-pascal-64)) | Oxford: yes (builds a disk) |
| BASIC to machine code | `.bas` | MOSpeed (Java), optional | no |

### 7.1 Assemblers

- **zpasm**, the built-in assembler, reads two dialects, ACME and 64tass. It
  gives `.prg` and raw `.bin` output, a VICE label file and a debug file, and
  includes illegal opcodes. It assembles while you type for the gutter (see
  [section 10](#10-the-6502-panel-memory-map-and-gutter)). Details and the list of unsupported directives are in
  [`docs/zpasm.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/zpasm.md) of the source tree. Unsupported things are reported as
  errors, never skipped.
- **ACME** (`tools.acme`), **64tass** (`tools.64tass`), **ca65 and ld65**
  (`tools.ca65`, `tools.ld65`), **DASM** (`tools.dasm`): install them with your
  package manager or from their project pages and set the paths.
- **KickAssembler** (`tools.kickass_jar`, the path of `KickAss.jar`, and Java,
  `tools.java`). A KickAssembler build runs Java plugins that a source may name,
  so it only builds in a trusted folder ([section 18](#18-trusted-folders)); elsewhere PageZero asks
  to trust the folder or cancel. Tested with KickAssembler 5.25.

Which assembler builds a target: the one the target names (`assembler = ...`);
otherwise the source decides (`!to` means ACME, `.cpu` means 64tass,
`BasicUpstart2` means KickAssembler, ca65 directives mean ca65, `processor`
means DASM; a `.s` file with no other sign is ca65's). For a source written
for ACME or 64tass, an installed ACME or 64tass is used and, if it is not
installed, zpasm builds it in that dialect. A source with no sign takes
`tools.default_assembler`, and zpasm when that is empty.

### 7.2 C

cc65, oscar64 and llvm-mos. The project names a compiler by ID, never a path.

```toml
[tools]
cc65 = "/opt/cc65/bin/cc65"     # also needs ca65 and ld65, and the data directory
cc65_home = "/opt/cc65/share/cc65"
oscar64 = "/opt/oscar64/bin/oscar64"
llvm_mos = "/opt/llvm-mos/bin/mos-c64-clang"
default_compiler = "cc65"       # used when a target says compiler = "auto"
```

`auto` takes `tools.default_compiler`, else the first installed of cc65,
llvm-mos, oscar64. cc65 needs `ca65` and `ld65` too (paths or `PATH`) and its
data directory (`cc65_home`, also worked out from the place of `ca65` or from
the environment variable `CC65_HOME`). A C target may mix C and assembly
sources where the compiler allows. The build gives the `.prg`, the generated
assembly and the C-line-to-address map that the debugger uses. See
[`docs/c-compilers.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/c-compilers.md) for the exact steps of each compiler and what was
tested (cc65 2.19, oscar64 1.32.273, llvm-mos SDK 23.4.0).

Optional **clangd** (`tools.clangd`, or `clangd` in `PATH`) gives C completion
(Ctrl+Space, or typing two letters, `.` or `->`), live diagnostics as wavy
underlines, and hover. Without clangd, hover and completion for cc65 code come
from an index of the cc65 headers. With cc65 the saved file is also checked by
cc65 (`lsp.check_on_save`), in trusted folders only.

When clangd stops, PageZero starts it again a few times. The status line says
in a few words why; the raw text and the end of clangd's error output are info
rows in the Problems panel. Its old underlines and problems are removed while
it is down. If it keeps failing, use **Restart C Language Server** (Tools menu,
command palette, or a click on "clangd: stopped" in the status bar).

### 7.3 Prog8 and MOSpeed (Java)

Java is needed only for KickAssembler, Prog8 and MOSpeed. Set `tools.java`
to the `java` program, or set `JAVA_HOME`, or have `java` in `PATH`. A Java
that does not answer `java -version` (the macOS stub that is not a real Java)
is refused. MOSpeed needs Java 11 or later.

- **Prog8**: set `tools.prog8c` to the path of the `prog8c` jar (for example
  `prog8c-12.3.5-all.jar`). prog8c runs `64tass` itself, so install 64tass
  and put it on your `PATH`. Target: `language = "prog8"`. A project can name
  a jar inside its own folder (`prog8c`) and a few safe prog8c switches
  (`prog8_args`).
- **MOSpeed** compiles BASIC V2 to machine code (Egon Olsen's BasicV2 project,
  tested with 1.0.7.3): set `tools.mospeed_jar` to `basicv2.jar`, and use
  `compiler = "mospeed"` in a BASIC target ([section 8.2](#82-targets)). The 6502 panel shows the
  generated assembly. Only a list of safe MOSpeed options is accepted;
  see [`docs/mospeed.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/mospeed.md).

### 7.3a Turbo Rascal (TRSE)

Turbo Rascal is the Pascal-like language of TRSE (Turbo Rascal SE, GPL-3.0,
<https://github.com/leuat/TRSE>). PageZero has no Rascal compiler of its own:
it colours, folds and checks `.ras` programs and `.tru` units, and builds
them by calling the TRSE command line.

- **Editor**: colouring (keywords and types in any case, `$hex` and `%binary`
  numbers, strings that may span lines such as the text of `asm("...")`,
  `//` and `/* */` comments, `@directives`), folding of procedures and
  `begin` ... `end` blocks, the symbol list and go to symbol (program or
  unit, procedures, functions, `var` and `const` names, `@use` files),
  completion of keywords, `@directives` and built-in methods, and F1 pages
  for the common statements, directives and C64 methods.
- **Check on save**: PageZero's own light check reports a string or `/*`
  comment that is never closed, `begin`, `case` or `record` without `end` (and
  `end` without a block), a missing `;` before a line that starts a
  statement or a procedure, and an unknown `@directive` (a warning). It is
  conservative: a file with `@else`, a fragment without `program` or `unit`,
  and `asm ... end;` blocks are not counted. It never starts TRSE.
- **Build**: `language = "trse"` (or a `.ras` main file with `language =
  "auto"`), one main source per target. Set `tools.trse` to the `trse`
  program (the Tools window finds it; it does not install it) or put it in
  `PATH`. TRSE need not have been started as a window: PageZero writes a
  minimal `trse.ini` (the built-in OrgAsm assembler) into `build/` and passes
  it. PageZero runs
  `trse -cli op=project settings=<trse.ini> project=<file.trse> input_file=<main.ras>` in the
  project folder, using the first `*.trse` file there, or a project file it
  writes into `build/` (C64 defaults, debug symbols on; the machine may be
  C64, VIC-20, Plus/4 or C128). TRSE writes the `.prg`, `.asm` and `.sym`
  next to the source; the program is moved to the target's output.
  TRSE errors (`Fatal error on line: N`, `Warning at line N`) become
  Problems with file and line (an error inside a unit is placed in
  `<unit>.tru`). TRSE has no version flag, so the Tools window only locates
  it. Verified with the TRSE nightly of December 2026 (macOS arm64, official
  release): the template builds to a `.prg`, runs in VICE 3.10 and shows its
  text; a syntax error and an unknown name are reported with the right file
  and line; the `.sym` labels load. The nightly's `.app` carries no `units/`
  folder: units of the TRSE tutorials folder must be copied into the project.
- **Trust**: TRSE can run programs a source names (`@execute`), so it is
  built only in a trusted folder; the question appears on the first build
  (File > Trust Project Folder).
- **Debugging**: Run starts the program in VICE. TRSE gives no source lines, so
  breakpoints on `.ras` lines are not available; the labels of the `.sym` file
  are loaded (names in the disassembly and the memory views).
- **Template**: New Project > Turbo Rascal hello (needs TRSE).

### 7.4 BASIC dialects

BASIC V2 is the default. Simons' BASIC, TSB (Tuned Simons' BASIC, 1986) and
TSBneo are BASIC V2 with extra words. The dialect is chosen in this order:
a `#dialect simons` (or `tsb`, `tsbneo`, `v2`) line before the first program
line, then the target's `dialect` key, then the file extension (`.sbs` is
Simons' BASIC, `.tsb` is TSB), then BASIC V2. Structured BASIC (`.sbas`)
accepts the same `#dialect` line. Hover, completion and lint know the
dialect's words, with help in English and Polish.

`#dialect basic35` (also `3.5`, `c16`, `plus4`) and `#dialect basic7` (also
`7.0`, `c128`) are for moving code to or from the C16/Plus/4 and the C128.
They do not extend BASIC V2: they are the BASIC of those machines, with its
own token table (BASIC 7.0 also has the two byte tokens `$CE n` and `$FE n`)
and its own abbreviations (in 7.0 `pO` is POT and POKE is `poK`; `?` is PRINT).
In a plain BASIC V2 program the same words are flagged, with the machine that
has them and a hint for the V2 way where there is one (SCNCLR has a quick fix).
The build writes the program with the load address of its machine ($1001 for
3.5, $1C01 for 7.0) and says so, but Run does not start it: a C64 does not
know these words, and PageZero has no run or debug path for the other
machines. Hover, completion, colours, F1 pages (token and abbreviation
included) and the assistant (line numbers, jump targets, values) work as for
the other dialects. Addresses are the exception: a `POKE 53280` in such a
program means the memory of a Plus/4 or a C128, which PageZero does not
document, so its hover shows the number only (no C64 register) and the
"Memory cell" entry is not offered.

Running such a program needs the extension itself, which PageZero does not
include. Put your own image in the settings (absolute paths):

```toml
[dialects]
simons = "/home/me/c64/simons-basic.crt"   # a .crt, or a raw 16 KiB image
tsb    = "/home/me/c64/tsb.crt"            # also a .prg loader or .d64 of the disk version
tsbneo = "/home/me/c64/tsbneo.crt"
```

On Run, VICE starts with the image attached and the program is put in memory.
If the setting is missing or the file is unusable, nothing starts and the
status bar names the key to set. This was not tried with a real Simons' BASIC
or TSB image ([section 25](#25-what-was-and-was-not-verified)).

**Structured BASIC procedures and functions.** A `.sbas` file can define
`proc name(a, b$)` … `end proc` and `function name(x)` … `return value` …
`end function` (a `$` at the end of a function's name returns a string).
Call them as `name(1, "x")` or `call name(1, "x")`; a function also works
inside any expression (`print fib(10) + 1`). Parameters and `local a, b$ =
"x"` variables belong to the procedure: each gets its own two-letter BASIC
name, which hover and the inlay hints show. All other names are global, as in
BASIC. The calls of a statement run before it, left to right, arguments
first; a call after THEN of a one-line IF runs only when the condition holds.
Recursion works: a call that can come back to its caller saves the caller's
parameters and locals on a small stack (`#stack()` in the listing), but the
C64 itself allows only about 20 nested calls (then ?OUT OF MEMORY ERROR).
New blocks: `repeat` … `until cond`, `select case value` with `case 1, 2`,
`case 3 to 9`, `case is > 9` and `case else` … `end select`, `end while` as
well as `wend`, and `exit repeat`, `exit proc`, `exit function`. The words
`proc`, `function`, `local`, `select`, `case` and `repeat` count only at the
start of a line, so older programs that use them as variable names compile
as before. In a Simons' BASIC or TSB program PROC, END PROC and LOCAL stay
the dialect's words. `include` must name a file inside the project folder.
The design, with the name mangling and the stack, is in
`docs/basic-dialects.md`; the structured BASIC template has an example,
`src/procs.sbas`, with its own build target.

**How structured BASIC fills its numbered lines.** The compiler packs the
statements of several source lines onto one numbered line, joined with `:`,
as long as the line stays within the 80 characters the C64's screen editor
takes when it is LISTed (a jump target is counted as five digits, whatever
its number). The rules:

- The statements written on one source line (`x = 1 : y = 2`) always stay
  together.
- A new numbered line starts at a label that is used (by `goto`, `gosub`,
  `then`, `on ... goto`, `run`, `restore` or a `call`), and wherever a block
  needs a jump target (the top of a loop, the line after an `if` block).
- Nothing is packed after a line with `if` (the rest of a BASIC line belongs
  to its THEN), nor after `goto`, `return`, `end`, `run`, `stop` or `rem`.
- `data` is packed like any other statement: `data 1,2,3,6`, `data 4,5,9`
  and `x = 1` on three source lines become
  `20 data 1,2,3,6:data 4,5,9:x=1`. READ takes the items in the same order,
  so the program does not change, only its listing. A `data` line with a
  label (for `restore label`) starts a new line. The DATA lines of an `asm`
  block each have a line of their own.
- A single statement longer than that gets a line of its own anyway, and an
  info note says its LIST length (it runs, but cannot be edited on the C64).

`#pack off` on a line of its own stops the packing: from there every source
line gets a numbered line of its own (several statements written on one
source line still share it). `#pack on` packs again. The setting holds to the
end of the file it is in: an `include`d file starts with the setting of the
file that includes it, and a `#pack` inside it does not change the includer.
A comment may follow (`#pack off ' one DATA per line`). Use it for type-in
listings with checksummed DATA, where one DATA statement per line is the norm:

    #pack off
    data 169,0,141,32,208,96
    data 162,0,189,0,4,157
    #pack on

A `#dialect` line must still come before every other line, `#pack` included.

**The cost of each BASIC line.** In BASIC, dialect and structured BASIC files
the gutter shows, next to the line number, the cost of the numbered line the
source line makes, with no build (see [section 10](#10-the-6502-panel-memory-map-and-gutter)):
the address of the BASIC line, the characters LIST shows for it (in the
warning colour past the 80 characters of the screen editor) and the bytes it
takes in memory (the 2-byte link, the 2-byte line number, the tokenised text
and the closing zero). In structured BASIC several source lines can share one
numbered line: the first one shows the address, the LIST length of the whole
line and its own bytes with the 5-byte header; the others show only the bytes
they add, as `+7` (their `:` included). The parts add up to the line, and the
tooltip says how many source lines share it. The BASIC line profile
([section 12](#12-profiler-and-raster-timeline)) measures the time of each
line. MCP agents read the same numbers with `basic_cost`
([section 3.5](#35-ai-agents-mcp)).

**BASIC memory estimate.** A build of a BASIC V2 or structured BASIC target
for the C64 estimates how much BASIC memory the program leaves, so that
`?OUT OF MEMORY` shows up at build time. Free memory is 38911 (the room from
`$0801` to the top of BASIC at `$A000`) minus the program (the PRG without its
2-byte load address), minus 7 bytes for every distinct simple variable (names
are told apart by their first two letters and the `$` or `%` suffix; `TI`,
`TI$` and `ST` take nothing; `DS` and `DS$` are ordinary here), minus the arrays. An array from a `DIM` with
number sizes takes 5 + 2 per dimension + elements * 5 (`%`: 2, `$`: 3); an
array used with no `DIM` is counted as 10 (11 elements) per dimension. A `DIM`
whose size is not a plain number (`DIM A(N)`, `DIM A(2*3)`) counts its header
only and its name goes in the `unknown` list. String data is not counted:
its size is only known when the program runs. The status line says about how
much is free and a warning appears under 2048 bytes free. It is an error (the
build fails, no program is written) only when it is sure: the program text
alone is over the limit, or the sum is negative with the top known, no array
`DIM`med twice, no `CLR` after a `DIM`, no `DIM` behind an `IF`, `GOTO`,
`GOSUB`, `ON`, `END`, `STOP`, `RUN` or `RETURN`, and the implicit arrays left
out. Any other negative sum (an unreadable top, a second `POKE` of 55 or 56,
arrays that may not exist together, or only the implicit arrays) is the
warning, worded as an estimate. `DS` and `DS$` count as variables on the C64. A program that sets
the top of BASIC with constants (`POKE 56,128` and `POKE 55,0`) is measured
against that top; a `POKE 55` or `56` with a value the build cannot read
gives an info that the estimate assumes the default top. Another start address
in the target (`basic_start`) moves the limit with it. Other machines and
dialects (Simons' BASIC, TSB, BASIC 3.5/7.0, X16, BASIC 65, MOSpeed) have no
estimate. The same numbers come in `pagezero build -json` and in the MCP
`build` and `run` answers as `basic_memory`
([section 3.5](#35-ai-agents-mcp)).

**Keeping debug code out of a release listing.** An `if` whose condition is a
constant costs nothing: the compiler decides it and emits no test. With
`const debug = 0` the block below leaves no trace in the numbered listing; with
`const debug = 1` the block stays and the `if` line goes:

    const debug = 0
    if debug then
      print "frame "; fr
    end if

The condition may use whole numbers, strings, consts, `+ - * /`, the
comparisons and `and`, `or`, `not` (bitwise on 16-bit values as in BASIC V2,
so `not 1` is -2, which counts as true). A number with a fraction or beyond
2 to the power 31, a value outside -32768 to 32767 for `and`, `or` and `not`,
and a division that is not exact are not folded: the C64 decides them. Strings
are compared as PETSCII (lower case before capitals, `\` equal to `|`), and a
string with a `{control code}` is folded only when both sides are the same
text; any other comparison stays a test. A false `if` drops its block and keeps
the `else`; a true one keeps the block and drops the `else`; `elseif`
conditions that are constants are folded the same way, and the first one that
is not goes back to a normal test. The one-line `if debug then print x` at
the start of a line works too (it is dropped, or kept as the plain
statement). A condition with a variable, a function call or `^` is a normal
test, unless a constant settles it whatever the rest is: `debug and key$ = "!"`
with `const debug = 0` is false (BASIC's `and` with 0 is always 0) and
`x > 1 or debug` with `const debug = 1` is true, so the block of the first is
dropped and the second loses its test. The rest of the condition is then never
run, so this holds only when the whole condition can never raise an error or
change anything. The operands of `and`, `or` and `not` must be comparisons or
whole constants within -32768 to 32767, wherever they stand in the condition
(a bare variable may hold 40000, and the C64 then stops with ?ILLEGAL
QUANTITY); a comparison takes two numbers or two strings; numbers are
constants, plain numeric variables, `ti`, `st`, `abs`, `int`, `sgn` and unary
minus; strings are constants and plain string variables. Arrays, arithmetic
(overflow, division by zero), `sqr`, the string functions, `rnd`, `peek`, `fn`
and `function` calls keep the test, and so does a constant that is not a whole
number or is outside the 16-bit range. A variable that only the dropped part
used is not created: that shows only in `fre` and the order of the variable
table, never in a value. This works in `if`, in the first
`elseif`s that are still folded, and in the one-line `if`. The dropped lines of a block are not compiled at all, so their mistakes
and warnings are not reported either. The text after `then` of a dropped
one-line `if` is checked (a label that does not exist, an `else` there) but
not emitted. `data` is the exception: it is kept and emitted in order, because
READ finds DATA wherever a statement starts, whatever the `if` decides (as in
BASIC V2). READ never sees a `data` right after `then`, so it is dropped with
its `if` (and in a true one-line `if` it is left out, not moved to the start
of a statement). A label inside a dropped block that other code jumps
to is an error ("label ... is inside an IF block that its constant condition
removes"), and a `sub`, `proc` or `function` defined there is an error too:
define those outside the block.

**Constant expressions.** A `const` may be an expression of numbers, strings
and earlier consts: `const cursor = screen_base + 40 + 6 * 40 + 5`. It can use
`+ - * /`, parentheses, comparisons, `and`, `or` and `not`, and strings can be
joined with `+`. Every step must give a whole number (within 2 to the power
31, and a division must be exact), so the compiler gets exactly what the C64
would; anything else (a variable, a function, `^`, `1/3`) is an error that
points at the part that is not constant. Constant arithmetic in normal
expressions is folded too: `peek(data_line + 1)` becomes `peek(64)` and
`map_a + 20 + o` becomes `49172+o`. Only a constant start of an expression
and constant products after `+` or `-` are folded, so the order of evaluation
(and every result) stays as BASIC V2 would compute it; `y + 1 + 2` is left
alone.

**Literals cost time, variables are faster: `var const`.** BASIC V2 parses
every number in the listing again each time the line runs, while a variable
is found by name. One `plot` call with literal addresses took 25 ms against
10 ms with variables in VICE, and a number such as `3.14159265` costs far more
than a variable. A plain `const` is a literal everywhere it is used, so the
readable form is the slow one in a hot loop. `var const NAME = value` takes
the same constant expressions, but the name stays a variable: the compiler
assigns it once at the start of the program (before all other code, in the
order of the declarations) and every use reads the variable.

    var const screen = 1024
    var const title$ = "frostline"
    poke screen + 1, 1

A string name needs a string value and a number name a number. Use plain
`const` where speed does not matter or where the value must fold (`if debug`,
`const` expressions); a `var const` is a variable at run time and does not
fold. It is an ordinary variable: `clr` erases it (it reads 0 or "" after
that, as does a `run` that starts past the first line), because the value is
assigned once at the start of the program, and the program can assign to it
without a warning.

**A FOR body runs at least once.** In BASIC V2 `for k = 1 to 0` runs its body
once, whatever the end value. When the end value is not a constant (`for k =
1 to died`) the compiler reports an information message at it, because the
loop needs a test before it when the value can be too small
(`if died > 0 then`). FOR itself is compiled as written.

**Loops that jump back search the program.** `DO ... LOOP`, `WHILE ... WEND`
and `REPEAT ... UNTIL` end in a GOTO to the loop's first line. BASIC V2 finds a
line below the running one by following the line links from the first line of
the program (the ROM's FNDLIN), about 55 cycles for each line looked at, on
every turn. `FOR ... NEXT` has no such search. When the loop starts 200 or more
BASIC lines into the program (11000 cycles, over half a PAL frame) the compiler
reports an information message at the `LOOP`, `WEND` or `UNTIL` with the number
of lines and the cycles. Use `FOR ... NEXT` when the count is known. When most
of the lines in front of the loop are `SUB`, `PROC` or `FUNCTION` bodies (the
loop is the main loop and the subroutines are written first), the message says
so and suggests writing them after the main loop, after `END`: the compiler
keeps them where they are written. The 55 cycles are counted from the ROM loop
($A617-$A63E: 55 when the line number's high byte is below the target's, 65
when equal), not measured. `basic_cost` (and the cost gutter's tooltip) gives the same figure
for every GOTO, GOSUB or THEN that jumps back.

**Names and keywords.** A name that is a BASIC keyword (`log$`, `step = 1`,
`for to = 1 to 3`) is an error at the name: "LOG is a BASIC keyword and cannot
be a variable name". Long names that only contain a keyword (`score`, `tofu`)
are fine, because every long name becomes a short BASIC name of its own.
A variable may share its name with a SUB, PROC or label (`title$` and
`sub title`); both are still shortened. As a last check on the listing, every
variable name the compiler writes must be at most two characters, must not be
a reserved variable (`TI`, `TI$`, `ST`; `DS` and `DS$` are ordinary on the C64
and reserved only on BASIC 3.5, 7.0 and 65) and must not contain a keyword; a
violation is an error that names the source variable, its file and line, and
the name written. Structured BASIC has no long-name output option.

**DIM and subroutines.** The "DIM after its use" warning follows the order
the program runs: a use inside a `sub`, `proc` or `function` body does not
count as before a DIM in the main code, since the body only runs when it is
called. A use in the main code before the DIM still warns.

**Shorter code.** `if c then exit do`, `exit for` and other jumps compile to
`if c then 120` (no `goto`). A loop that tests a single comparison (`loop until
key$ <> ""`) gets the opposite comparison (`if key$="" then 70`), strings and
numbers alike; a condition that is a plain number expression becomes `x=0`.
A condition with `and`, `or`, `not` or several comparisons keeps the `(...)=0`
form, because those operators work on the bits of -1 and 0 in BASIC V2. No
jump-over line is written before a `sub`, `proc` or `function` when the code
before it ends with `end`, `goto`, `return` or `run`; the jump over a routine
at the very end of the program is an `end`, and a chain of jump-overs
(`goto 190` to a line that is only `goto 320`) is cut to one jump. A label
that `restore` points to keeps its line (the jump-over), because `restore`
reads the line itself. After `stop` the jump-over line stays, since `cont`
continues after `stop`. After `end`, `goto`, `return` or `run` it is not
written, so `cont` after an `end` that is followed by a routine continues
into the routine's body (and ends with ?RETURN WITHOUT GOSUB); this matters
only while debugging.

### 7.5 Other external programs

All of these are listed, with their state, in `Tools > Tools and Emulators…`
([section 7.9](#79-tools-and-emulators)).

- `tools.sidreloc`: relocates a tune ([section 15.5](#155-music-in-the-project)).
- Trackers in `[trackers.*]` ([section 15.6](#156-trackers)) and their exporters.
- `tools.git`: the `git` program of the change markers in the gutter and the Git panel ([sections 9](#9-the-window-and-the-editor) and 9.1); `[git] pull` chooses how a pull joins the upstream.
- `tools.exomizer` and `[packers.*]`: packers ([section 8.5](#85-packing-a-program-exomizer-and-others)).

### 7.6 The BASIC assistant

In a BASIC, dialect or structured BASIC file the assistant checks the program
a moment after you stop typing. What it finds is underlined, listed in the
Problems panel and, when it can be fixed, marked with a lightbulb in the
gutter. Press **Mod+.** (Edit > Quick Fix; Alt+Enter in the JetBrains keymap)
or click the lightbulb for the fixes of the line; a fix is one undo step. The
menu also has "Explain: …", which shows in the help panel why it is a
problem, the fixes, the help of the keyword and, for an address, the
documentation of the memory cell.

It looks for: two variables that BASIC sees as one (only the first two
letters and the `$`/`%` count: `SCORE` and `SCREEN` are both `SC`), keywords
inside names (`FORT` is `FOR T`), NEXT without FOR or crossing loops, more
than 10 nested FORs, GOSUB recursion, RETURN without GOSUB and falling into a
subroutine, unreachable lines, arrays used past index 10 without DIM, DIM
twice or after the first use, FN without DEF FN, GOTO/GOSUB/THEN to a line
that does not exist, values out of range (POKE, PEEK, SYS, WAIT, CHR$,
integers, numbers beyond 1.7E+38, strings over 255 characters, division by
the constant 0), more READs than DATA items, and strings where numbers
belong. When it cannot be sure, the message says "may". In structured BASIC
it checks the compiled program and offers a fix only where the edit maps
back to your source safely.

A build lists the same findings as warnings or info; they never stop a build,
and a finding of an open file is listed once. In the Problems panel they are
tagged with their group, for example `[BASIC assistant: arrays]`, and
choosing one shows its explanation.

**Run time errors.** Every Run of a BASIC program (not Debug) is watched
through the VICE monitor. When BASIC stops with an error, the IDE opens the
file at the line, underlines it in red, and shows the error with the reason
and the values of the line's variables in the status bar and the help
panel, for example:

    ?BAD SUBSCRIPT ERROR IN 120: array A has 11 elements (0 to 10), the index was 15

Its Quick Fix menu has the proposed fixes and the same fix followed by a new
run ("…, then run again"). BREAK (STOP or RUN/STOP) and END are shown as
info. The mark goes away when you edit the file or run again. If you do not
want the help panel to open on every error, turn off "Help on run errors" in
`File > Settings` (or set `error_help = false` in `[debug]`): the line is
still opened, underlined and named in the status bar, and the explanation is
there when you press F1 or open the Quick Fix menu. The program
goes on to READY as usual; set `basic_error_stop = true` in `[debug]` to
keep the emulator stopped at the error instead. When Run starts a fresh VICE: see
[section 5](#5-vice-and-the-roms). In structured BASIC the
error is explained on the compiled listing and shown at your source line,
without fixes.

### 7.7 The machine code assistant

In an assembler or C file the assistant works like the BASIC one ([section 7.6](#76-the-basic-assistant)):
a moment after you stop typing it underlines what it finds, lists it in the
Problems panel under a group (`[Machine code assistant: flow]` and so on),
marks fixable lines with a lightbulb, and offers the fixes with **Mod+.**.
"Explain: ..." shows why it is a problem. The assembler is the one of the
target; without one it is guessed from the directives of the file.

Assembler: a branch out of range (the fix inverts the branch and adds a
`jmp`), pointers at `$FF` and `jmp ($xxFF)`, an absolute operand for a zero
page address, a 16-bit immediate (`lda #$1234`), a missing `#`, writes to
read-only registers, unused I/O addresses and ROM, a `jsr`ed subroutine with
no `rts` (a comment with `@fallthrough`, `falls through`, `fall through` or
`fallthrough` on its last code line, or on the comment lines just below it,
says the run-on into the next routine is meant and silences the warning:
`lda #1 ; @fallthrough`), stack imbalance, duplicate and undefined labels, unreachable code (not reported after a branch
or `jmp` to `*+n` or `*-n` that reaches the line, nor between consecutive `jmp`
lines of a jump table),
interrupt handlers that do not save the registers, do not acknowledge the
interrupt (`$D019`, `$DC0D`) or end with `rts`, self-modifying code that
writes to a bad address, segments over BASIC, I/O or the KERNAL, and
undocumented opcodes where the assembler does not take them, and a program with
no start address (the quick fix adds `* = $c000` at the top; the Problems
panel lists it once, as an error, always in the language of the interface;
the assembler's English line is never shown). A target is checked as a
whole: names the other files define (also the files it includes) and a CPU
directive in any of them count for every file, so an undefined label or an
undocumented opcode is reported in the file that uses it. If an include
cannot be found, only the file's own text is used. Includes are looked up
the way the assembler does when the build runs it in the folder of the entry
source: ACME and DASM relative to that folder, KickAssembler, 64tass and ca65
also relative to the including file. A build lists the same
findings as warnings or info; they never stop a build.

C: a pointer to `$D000-$DFFF` without `volatile`, large local arrays (fix:
`static`), and `int` loop counters with a bound under 256 that could be
`unsigned char` (info).

**Run time errors.** Every Run (not Debug) of an assembler or C program that
builds to a `.prg` is watched through the VICE monitor. The IDE stops at and
explains: a JAM/KIL opcode, an unexpected BRK, a stack overflow or underflow,
a jump or JSR into memory the program did not load, an RTS or RTI to such an
address, and execution in I/O space. The file opens at the line of the
program counter (a stack error shows the instruction that pushed or pulled, and a
jump into nowhere shows the instruction that jumped, from the CPU history
of VICE), the error is
underlined, and the help panel shows the cause, the registers, the flags and
the top of the stack. When a fix is known, for example a missing `rts`, the
Quick Fix menu offers it and the same fix followed by a new run. The mark goes
away when you edit the file or run again. After such an error the next Run
starts a fresh VICE instead of reusing the stopped one (the reuse rule is in
[section 5](#5-vice-and-the-roms)).

The watch depends on the default KERNAL vectors: a program that replaces the
BRK vector, or switches the KERNAL out, is not seen by the BRK check. Debug
runs are not watched; the debugger stops at the same places by itself.

### 7.8 Help pages, hints and tutorials

**Help pages with an example.** Press **F1** with the cursor on a BASIC keyword,
a 6502 mnemonic (also an undocumented one), an assembler directive or a word of
the oscar64 or Prog8 library. The help panel shows what it does, its syntax, the
common errors and an example. The panel follows the cursor while it is open:
move to another word and the page changes (a word without a page leaves it as it
is). F1 again closes the panel. For a BASIC keyword the page also has the token
value and the abbreviation (`pO` is P and Shift+O; it is the one the C64 itself
takes, so `pO` is POKE and `pR` is PRINT#); the words of Simons' BASIC and TSB
have pages in files of those dialects, also the `$`, `%` and `@` signs; for an
opcode a table of the addressing modes with the opcode byte, the size, the
cycles (with the page-crossing and branch extras) and the flags, and the
pitfalls, for example `JMP ($xxFF)`. Directives are looked up in the assembler
of the target (ACME, 64tass, KickAssembler, ca65 or DASM; the one the text looks
like when the target names none). The header of the panel has **Insert example**
(also Help > Insert Example at Cursor): it pastes the example at the cursor,
with the directives written for the assembler of the file. An opcode or
directive example starts with a start address line (`* = $c000`, in the syntax
of the assembler) so that it builds on its own in an empty file; the button
leaves that line out when the file has a start address above the cursor, and the
status says so. After inserting, the panel scrolls to the example. Tab reaches
Insert example and Encyclopedia while the panel has the keys; Enter or Space
presses one. On a memory address F1 still opens the memory cell, as in [section
13](#13-documentation-of-every-memory-cell). F1 on the `*` of `* = address`
opens the page of the origin directive, and hovering a directive shows its page.
DASM directives are offered in completion. The help panel remembers in the
session whether it was open. On a Mac, where F1 needs Fn, Cmd+/ does the same as
F1 in both keymaps.

**Hints.** A notification (see Notifications in [section 9](#9-the-window-and-the-editor))
names the next step: start a project, write code, build, run, try the
debugger. After events it says more: the first build with errors (jump to the
first problem), a run time error, a raster interrupt handler that does not
acknowledge `$D019`, and a slow loop flagged by the performance lint. **Don't
show again** hides a hint for good, the x hides it for now. A hint stays until
you close it. Help > Show Hints turns the hints off (setting `[guide] enabled
= false` in the user settings); Help > Show Hidden Hints Again brings the
hidden ones back. A hint never takes the keyboard focus. The hints of the
steps carry a button that does the step (New Project, Build, Run, Start
Debugging; Show Problems after a failed build). `Help > Next Step` (also in
the palette) shows the next step with its button at any time, even when the
hints are off or hidden.

The tutorial panel, the help panel, encyclopedia articles and the
descriptions of the examples are set in the window's proportional font with
room between the lines. Code stays monospaced: code blocks, the bit tables of
the memory cells, and inline code (`$d012` in an article) on a light
background.

**Tutorials.** Help > Tutorials opens a panel to the right of the editor with
ten tutorials, from the easiest: Your first project (below); BASIC (hello,
border colours, loops, a sprite); assembler (border flash, a raster bar
interrupt, a moving sprite, the debugger); Every memory cell explained
([section 13](#13-documentation-of-every-memory-cell): F1, hover and the
context menu on `$D020`, `53281` in a BASIC file, a label, the `$01`
configurations); Cycles and the raster budget (the live gutter, the 6502
panel, sums of a selection, the badline toggle, a delay loop that fits one
raster line, [section 10](#10-the-6502-panel-memory-map-and-gutter)); Characters
and a screen (a character drawn in the graphics editor, the VIC registers
read from the running machine, the memory map with the VIC banks, the Graphics
tab of the debugger); 6502 unit tests ([section 10.1](#101-6502-unit-tests):
a routine, a test, a failing test made to pass); Ship it (a `.d64` from the
build, the disk image browser, the `.prg` inspector, Export Project Package;
packing needs an external packer, see [section 8.5](#85-packing-a-program-exomizer-and-others),
so it is not part of it); Debugger detective (a program with a bug, found with
breakpoints, stepping, a watch, the memory view, the exact write heat map and
data marks; the step is done when the byte in the running machine is right,
[section 11](#11-debugger)); Profiler and raster timeline (find the slow
routine, fix it, measure again, [section 12](#12-profiler-and-raster-timeline)).
All need only VICE and the built-in tools. A step can wait, besides what is
listed below, for a view to be shown (the 6502 panel, the memory map, the
help panel, a disk image tab, the `.prg` inspector), for the help panel to
show a given memory cell, for a run of the 6502 tests to pass or to fail, and
for a profiler result or a raster timeline. If Edit > Auto Line Numbers
(BASIC) is on, Enter at the end of a numbered BASIC line writes the next
number and a step wants only the text after it; the steps work with it on and
off. Choosing
one starts it at once, with no question: it makes a small project in the one folder
`Tutorials/<id>` of `PageZero Projects` in your home folder, opens it, and the
status line shows the final path. A tutorial started again finds its folder
used: PageZero asks, and `Start over` empties that folder (only that one) and
starts again; Cancel leaves it. The small `Choose folder...` link at the right of each title in the list
asks for another place with the folder window instead (an empty folder is used
as it is, otherwise the subfolder is made in it). Where the home folder is not known, the folder window (or a
text field, with a temporary folder suggested) asks where the project goes; an
empty folder is then used as it is and in a folder that has files the tutorial
makes the subfolder. It never writes into a folder that has files and never
touches your projects. Each step says what to do and shows its goal with
a check mark that is set by itself when the goal is met: the text is in the
file (when a step asks you to type code, all of it must be there and the last
line must be finished with Enter, so the step does not move on while you are
still typing; case and spaces do not matter), a build succeeded, the program was run, the debugger started, the
program stopped at a breakpoint, or a byte of the running machine (read from
VICE about twice a second, only while such a step is open; the read lets the program go on) has the value
expected. **Next** moves on without the check, **Insert solution** types the
step's code for you (into `src/main.asm`, whatever tab is shown),
**Tutorials** goes back to the list. The tutorials are available in English
and Polish, and the comments they write into the project follow the language.
The keys named in the steps are not fixed text: they are taken from the active
keymap and the OS, so a step shows the key the menu shows (Cmd+R on a Mac,
Ctrl+F5 on Windows and Linux, other keys in the JetBrains keymap).

**Your first project** is the tutorial to start with. It needs only VICE and
takes about half an hour. It makes a project with the built-in assembler, a
tune (`src/music.asm`, original, under your project's licence) and an empty
sprite file (`src/sprite.bin`, 64 bytes), and walks through:

1. a first build;
2. switching sprite 0 on, then including the sprite file at `$2000` with
   `!binary` (a sprite address is a multiple of 64; the pointer at `$07F8`
   holds `$2000 / 64 = $80`);
3. drawing the sprite: the cursor on the `!binary` line and the key of Tools >
   Edit Data at Cursor in Graphics Editor (F4 on Windows and Linux) open the
   sprite editor on the file, and every change is saved to it at once; the step
   is done when the file has pixels in it;
4. building and running (the key shown in the Build menu), and a check that `$D015` is 1 in VICE;
5. the tune: `music_init` once, `music_play` once per frame from a raster
   interrupt (the step checks that the player's counter at `$C000` changes in
   the running machine). To use your own tune, drag a `.sid` file in or use
   Music > Add Tune to Project and Music > Insert Player Code at Cursor (15.4);
6. debugging: a breakpoint on the `jsr music_play` line, Debug (the key shown in the Debug menu), the stop
   in the interrupt, the I/O tab with the sprite registers `$D000`, `$D001`,
   `$D015`, `$D027`, and a step;
7. changing a pixel live: remove the breakpoint, continue, the Edit Data at
   Cursor key on the `!binary` line, **Live in VICE** with the address `sprite`,
   and click a pixel (the step is done when the first byte of the sprite in VICE
   changes);
8. File > Export Project Package (`.pzproj`).

### 7.8a The example library (`Help > Examples...`)

PageZero carries 27 small, commented, runnable projects, each teaching one
technique. `Help > Examples...` (or `Help: Examples...` in the palette) opens
the window.

- The list shows the title in the language of the interface. The search box
  looks in the title, the description and the id. Three drop-downs filter by
  machine, language and topic (Alt+M, Alt+L and Alt+T open them from the
  keyboard; Ctrl+M, Ctrl+L and Ctrl+T on a Mac, where Option with a letter types a character); "all" clears a filter. The filters and the selected example are
  remembered between sessions. Up and Down move in the list. A line at the
  bottom says that Run works on a temporary copy: use Open as Project... to
  keep your changes. Tab and Shift+Tab walk the list, the search box, the
  drop-downs and the buttons; Enter or Space presses the focused button, and
  Enter in the list opens the example as a project (`Open as Project...`).
- The right side starts with a screenshot of the example running (a small
  embedded picture of its own output, about 10 KB for all of them). An
  example without one (the X16 example, whose emulator has no screenshot
  option, two programs that show nothing useful, and the COMAL example) shows
  a framed placeholder with the machine name and "no preview" instead.
  Below it come the description and a preview of the README or, with
  the second button, of the main source. An example that needs a program or an
  image PageZero does not carry (cc65, TRSE, the durexForth cartridge, the
  COMAL 80 cartridge, the Logo Language Disk) says so; it is still listed and
  can be read and opened.
- **Open as Project...** asks for a folder in the native dialog and copies the
  example into it, then opens it as the project. A folder that is not empty
  gets a new subfolder `pagezero-example-<id>` (with `-2`, `-3`, ... when it
  exists); nothing is ever overwritten and no path leaves the folder.
- **Run** copies the example to a new temporary folder, opens it and starts
  the build and run, as `Build > Build and Run` does. It needs VICE (or the
  emulator of the machine) for the machines that run.

The examples: for the C64 in assembly, a raster bar, a stable raster (double
interrupt), a sprite moved by the joystick, a simple sprite multiplexer, a
smooth scroller, a custom character set, plotting in the hires bitmap, SID
sound effects, a music player with its own tune, the keyboard through the
KERNAL and through the CIA, loading a file from disk, random numbers from the
SID, multiplication and division, and 16 bit math macros in 64tass syntax;
in BASIC V2, PETSCII art, a sprite and sound; in structured BASIC,
procedures; in C (cc65), hello and a sprite; and one each for the Commander
X16 (VERA text), the Plus/4 (TED colours) and the VIC-20 (hello), and for
Turbo Rascal, durexForth, COMAL and Logo.

Every example that needs no external program builds with the built-in tools.
A test builds all of them, and checks that the assembly ones give the same
bytes with the real ACME or 64tass when those are installed. The sources are
embedded deflated (about 38 KB in the binary).

### 7.8b Encyclopedia

**Help > Encyclopedia** (also in the command palette) opens a built-in C64
encyclopedia of code, tricks and mechanisms, in English and Polish. Type in
the search box to find entries by words, tags, addresses (`$d012`, `d012`
or `53266`) or mnemonics (`lax`); Polish letters can be typed without
diacritics. The tag button narrows the list. The mouse wheel scrolls the list
(a thin scroll bar shows when there are more entries than rows); Up and Down
move in the list and keep the selection in view,
Page Up and Page Down scroll the entry, Escape closes the panel. A search
with no result clears the entry on the right, so no old entry stays under a
list that is empty. The
encyclopedia is a panel under the editor, not a window over it: the editor
stays usable, so a snippet can be read next to the code it goes into, and the
panel keeps its last entry while the program runs.

An entry has a short summary, the idea, a step-by-step walkthrough, an
evolution table, pitfalls, references and related entries. Links open the
linked entry; **Back** returns. Screenshots show the step running in VICE.

Every code block is the whole source of a step, and every step is a small
project that builds with the built-in assembler. Under each block:

- **Insert at cursor** puts the code at the cursor of the editor shown; the
  panel stays open.
- **Open step as project** asks for a folder (an empty folder is used as it
  is, a folder with files gets the subfolder `pagezero-<entry>-<step>`), writes
  the step there and opens it.
- **Run step** builds the step in a temporary folder and runs it in VICE. The
  open project is not changed.

The evolution table compares the steps: the cycles the routine takes (the
same number the step's `; @test` line checks with Run Tests), the
cycles of one pass of its loop as the gutter adds them up, and its size in
bytes. Entries about speed that the unit-test CPU cannot measure, such as a
disk loader, add a Bytes/s column measured in VICE. The numbers are checked
against the code (and the rates in VICE) by PageZero's own tests.

When **F1** shows a memory cell or a mnemonic that an entry is about, the
help page ends with "In the encyclopedia" and the entries' titles, and the
panel has an **Encyclopedia** button that opens the window searching for it.

The encyclopedia is read from the program the first time the window opens;
until then it uses no memory. The format of the entries is in
`docs/encyclopedia.md`.

### 7.8c Game routines (`Help > Game Routines...`)

`Help > Game Routines...` (command `help.routines`, also in the palette) opens
a library of ten ready routines for games, written for PageZero: joystick
read with fire edge detection (ports 2 and 1), the 1351 mouse (POT registers,
signed deltas, buttons), a keyboard matrix scan that sees every key at once,
a sprite position with the X high bit, sprite collisions (the VIC registers
and a bounding-box check), a raster IRQ setup with the KERNAL kept or
switched off, a smooth horizontal scroller (`$D016` plus a coarse shift), HUD
text with colour, random numbers (an 8 bit LFSR and the SID noise) and a BCD
score with its printing.

- The list on the left has a search box (title, summary, tags and id). Up and
  Down move in it. The right side shows, with **Show code**, **Show test**
  and **Show help** (Alt+V, Ctrl+V on a Mac), the help page, the source in
  the chosen syntax or the unit-test file. The help lists every entry point
  with its inputs, outputs, the registers it changes, its cycles and the zero
  page it uses. In a narrow window the list moves above the preview and the
  buttons wrap.
- On a Mac the hints of the window show Ctrl+F, Ctrl+D and Ctrl+V (Alt+F,
  Alt+D and Alt+V elsewhere) on purpose: Option types characters there, so
  these three keys use Ctrl.
- **Syntax** (Alt+D) is taken from the assembler of the target that builds
  the shown file: ACME and the built-in assembler give ACME, 64tass gives
  64tass, KickAssembler gives KickAssembler. A target with another assembler
  (ca65, DASM) has no routines; the window says so and shows ACME. The button
  cycles through the three syntaxes.
- **Zero page base** is a field (`$FB`, `0xFB`, `%11111011` or decimal)
  filled with the routine's default; Tab moves into it. Every zero page byte
  the routine uses is a constant named from that base, and the help lists the
  range. A base that does not leave room below `$100`, or below `$02`, is
  refused with the reason shown under the buttons.
- **Insert at Cursor** (Enter) puts the routine at the cursor of the shown
  file, with a comment header that names it, as one undo step, and closes the
  window. It is disabled, with the reason, when no editable file is shown.
- **Add as File to Project** (Alt+F) writes `lib/<name>.asm` and
  `lib/<name>_test.asm` into the project, opens the first and says where the
  files went. The paths cannot leave the project. When one of the files
  exists, a question names it and offers Overwrite or Cancel. The test file
  includes the routine from the folder it is in and holds the `@test` lines:
  run it with `Build > Run Tests` (section 10.1). ACME looks for an
  included file from its working directory, so with a real ACME build the
  test file is best run from the `lib` folder or assembled by PageZero.

The source of every routine is written once, in 64tass syntax, and written
out for the other syntaxes by a line converter (labels, constants and the
`.byte`, `.word` and `.fill` directives; KickAssembler also gets `//`
comments), so the three texts cannot drift apart. The tests assemble every
routine in the built-in assembler's ACME and 64tass modes and check that both
give the same bytes, run every unit test on the built-in core at the default
zero page and at other bases, and check that the cycle numbers of the help
are what the core counts. With ACME and 64tass installed they also compare
the bytes with the real assemblers. The KickAssembler text is checked by a
test that needs `PAGEZERO_KICKASS_JAR` and a Java and is skipped otherwise.

Real VICE (x64sc, `-sounddev dummy`, opt-in with `PAGEZERO_VICE_TESTS=1`
`go test ./internal/routines -run VICE`): each routine except the mouse runs
in a small demo program and the test reads the result from the machine. The
raster IRQ handler runs about 50 times a second and starts within three lines
of the set line (KERNAL on at line 100, KERNAL off at line 150, and line 260
through the carry); the scroller steps `$D016` through 6 to 0 and 7 and moves
the row of characters by two cells in 16 steps; the HUD text and its colours
land in screen and colour RAM; the LFSR gives the same bytes as the model and
`rnd_below` stays in range; joystick presses are seen once per press (the
state is written into CIA 1 as the game tests do); the sprite X high bit in
`$D010` is right across 255 and 256 and leaves other sprites' bits alone; the
collision latches show sprite-sprite and sprite-background hits; the BCD
score prints `001624` and leaves the decimal and interrupt flags as they were.
Two limits: the SID noise check uses VICE's silent `wav` device, because the
`dummy` device does not clock the SID, so voice 3 reads never change; and the
keyboard scan is checked by making port B an output so that `$DC01` reads
back what the test writes, which proves the loop and the key lookup but not
the wiring of real keys. Not verified: the 1351 mouse routine (VICE emulates
the mouse from the host mouse only, which a test cannot move; the unit tests
prove its arithmetic) and anything on a real C64. The text is embedded
deflated (about 15 KB for all ten).

### 7.9 Tools and emulators

`Tools > Tools and Emulators…` (also in the command palette) lists every
external program and data file PageZero can use (Tab and Shift+Tab walk its
buttons; Enter or Space presses the focused one): the VICE emulators (C64,
VIC-20, Plus/4, C128) and the C64 ROMs of your VICE, the assemblers, the C
compilers, Prog8, MOSpeed, the Java runtime, exomizer, TSCrunch, dali, ZX0,
clangd, git, sidreloc, Spindle (`spin`, [section
8.14](#814-irq-loaders-and-trackmo-builds-spindle)), the trackers and their
exporters, your HVSC folder, the images of the BASIC extensions (Simons' BASIC,
TSB, TSB Neo) and the images of the languages planned for later versions (COMAL
80, C64 Logo, Oxford Pascal, Pascal 64, durexForth). The X16's emulator is
listed as `x16emu (Commander X16)` (settings key `[vice] x16`, licence
BSD-2-Clause, release r49 or later); its version is read with `x16emu -version`,
which prints the release and exits without opening a window. Only Windows has a
download (the x64 zip of release r49 with its ROM beside the program); on macOS
and Linux, take the zip for your processor from the project's release page and
use Locate. When a run needs x16emu and it is not set, the status bar offers
**Install or Locate…** as for VICE.

The path box and Locate take a macOS `.app` bundle for a program: PageZero
saves the program inside it (the `CFBundleExecutable` of its `Info.plist`,
else `Contents/MacOS/<name>`). A leading `~` in the path box is the home
folder; `%NAME%` and `$HOME` are not expanded, and the message says so. When a
tool is **set, but not working**, the line under the list says why in your
language and what to do; the program's own text is in the tooltip.

In a low window the Tools window shrinks to fit: the log shortens first, then
the list, then the body scrolls (the wheel; a focused field scrolls into
view), and the buttons stay in the box.

The packers: **TSCrunch** (Apache-2.0) can be installed on Windows (the
pinned x64 release, checked by its SHA-256); its macOS and Linux releases are
one per processor, so there you download the release for your processor and
use Locate. **dali** (bitfire, BSD-3-Clause) and the reference **ZX0**
compressor (BSD-3-Clause) come as source only; build them and use Locate. The
settings keys are `tools.tscrunch`, `tools.dali` and `tools.zx0`. When a
build needs a packer that is missing, the message says so and offers Open
Tools.

Each row shows the state of the tool: **found** (with its version, when the
tool tells it), **missing**, **too old** (VICE before 3.10, Java before 11)
or **set, but not working** (the path in the settings is not there, is not a
program, or the program does not answer like the tool; the macOS `java`
stub is one). The checks run when the window opens and when you press
**Check Again**: PageZero runs each program once with its version option
(for example `x64sc --version`, `acme --version`, `java -version`), with a
time limit of 5 seconds (10 for Java), and reads at most 8 KB of its output.
Jars, images, trackers and other programs with a window are never started to
look at them: for those PageZero only checks that the file is there. Under
the list the window shows what the selected tool is for, its licence, the
settings key it uses and the path that was found.

The box at the top of the list filters it as you type (the name, the ID or the
program name, in any case); Up, Down, Page Up and Page Down move through the
filtered list while the cursor stays in the box. When a project is open, the
tools its targets need (the emulator of its machine, the assembler or compiler
of each target, Java for Kick Assembler and Prog8, exomizer for a packed
target, the language images) are listed first under **Required by this
project**; the rest follow under **Other tools**.

The buttons for the selected tool:

- **Install with Homebrew** (macOS) or **Install with winget** (Windows): a
  box shows the exact command (`brew install vice`, `winget install --id
  VICE-Team.VICE.GTK3 --exact --source winget --disable-interactivity
  --accept-source-agreements`) and the licence, and the command runs only
  when you press Install. It runs without a shell and without input, and its
  output appears in the log pane of the window (the last 2000 lines are
  kept). **Cancel Install** stops it. Afterwards PageZero looks for the
  program again; a Homebrew formula that stays out of `PATH` (`openjdk`,
  `llvm` for clangd) or a winget package whose folder is not yet in
  PageZero's `PATH` is found in the package manager's own folder and its
  path is saved in your settings. Some winget installers (Git, the Java
  runtime) show a Windows administrator prompt of their own.
- **Command (apt)**, **Command (dnf)**, **Command (scoop)**: PageZero does
  not run these. apt and dnf need administrator rights, and PageZero never
  runs `sudo` and never asks for a password; Scoop is a PowerShell script,
  and PageZero starts no shell. The box shows the command (for example
  `sudo apt install vice`) with **Copy Command**; run it in a terminal, then
  press Check Again. Debian and Ubuntu ship VICE without the Commodore ROMs,
  so VICE from apt cannot start a C64 until you add them.
- **Download *version***: for free tools with an official release that may be
  passed on (DASM, durexForth, the Prog8 jar, the MOSpeed jar, oscar64,
  VICE for Windows and x16emu for Windows). The box shows the address, the size, the SHA-256 the
  file must have, the folder it goes to and the licence. PageZero downloads
  with the system's `curl` (part of macOS, of Windows 10 and later and of
  almost every Linux; started with an argument list, never through a shell),
  only that https address (redirects only to https), at most 256 MB,
  checks the size and the SHA-256 before anything is unpacked, and unpacks
  zip or tar.gz archives into its own tools folder (see
  [section 21](#21-where-files-live)), refusing entries that would leave the
  folder and links. No administrator rights are needed. Then it sets the
  tool's key in your settings to the installed program. An install of the
  same release is reused; a folder PageZero did not make is never replaced.
- **Locate…**: a file dialog (a folder dialog for the HVSC); the path you
  pick is written to your `settings.toml` under the tool's key (only that
  line changes). This is the only way for commercial software (Simons' BASIC,
  TSB, COMAL 80, C64 Logo, Oxford Pascal, Pascal 64): PageZero has no
  install for it, use your own copy. Kick Assembler, llvm-mos, sidreloc,
  SID-Wizard and CheeseCutter have no install method either: get them from
  their homepage and locate them.
- The **path box** above the buttons: type or paste a path and press Enter or
  **Use this path**. The path must be a full path to an existing executable (a
  jar for Kick Assembler, MOSpeed and prog8c, a file for images, a folder for
  the HVSC; a bare program name is looked up in `PATH`); otherwise a note says
  what is wrong and nothing is saved. Only that tool's line of `settings.toml`
  changes. Escape in the box goes back to the filter.
- **Use This Path**: when a tool was found outside `PATH`, saves that path.
- **Open Homepage**: opens the tool's official page in your browser.
- **Check Again**: checks every tool again.

**macOS and quarantine.** A file downloaded by a browser carries the
"downloaded from the internet" mark (quarantine), and macOS refuses to start
a downloaded program that Apple has not notarized; most C64 tools are not.
PageZero marks what it downloads in the same way, so a download through
PageZero is not less protected than one through a browser. After installing
a program it asks whether to remove the mark from the files it has just put
in its tools folder; it never removes it without asking, and never from
anything else. Programs from Homebrew are not affected.

**When a tool is missing.** When a run or a build stops because VICE, an
assembler, a C compiler, Java, prog8c, MOSpeed, exomizer or a BASIC extension
image is not set up, the status bar message has an **Install or Locate…**
button at its right end. It opens this window on that tool. The build or run
that failed is remembered: after you install or locate that tool (by any
button or the path box), the window closes and the build or run starts again by
itself. If you close the window with the tool still missing, the job is
cancelled and the status bar says so.

**No network otherwise.** PageZero looks for updates of nothing and sends
nothing: the network is used only for an install you confirmed, and only for
the address shown in the box.

### 7.10 durexForth and languages that run inside the C64

durexForth (Forth for the C64, MIT licence) is the first language of a kind
PageZero does not compile: its interpreter runs inside the emulator. COMAL 80,
Logo and Pascal will follow the same pattern. The build only writes a disk;
the program is loaded and run by the interpreter in VICE.

**Setting up.** Download `durexforth-v5_0_0.crt` with
`Tools > Tools and Emulators…` (the entry durexForth), or set `images.durexforth`
in the settings file to your own copy. Without it, Run shows the "Install or
Locate…" message.

**A project.** Choose the template "durexForth hello", or write:

```toml
[[targets]]
name = "main"
language = "forth"            # also picked by .fs, .fth and .4th sources
sources = ["src/main.fs", "src/lib.fs"]   # the first is loaded; all go on the disk
start = "cycle"               # optional: a word to run after main is loaded
```

The output is `build/<name>.d64`. Only the C64 is supported; a Forth target in
a VIC-20, Plus/4 or C128 project is refused with a clear message.

**What the build does.** Every source goes on the disk as a PRG file named like
the source without its extension, in lower case (`src/Main.fs` becomes `main`;
two sources with the same name, or a name over 16 characters, are errors).
durexForth reads source files as PRG files: it skips the first two bytes (the
load address), then reads PETSCII text, one line to each carriage return. The
build writes the load address `$0801`, turns ASCII letters into the PETSCII
letters durexForth wants (a to z become `$41`-`$5A`, A to Z become `$C1`-`$DA`;
durexForth folds both to lower case when it looks a word up), line breaks (LF,
CRLF, CR) into one `$0D`, tabs into spaces, and the pound sign into `$5C`
(the same byte as the backslash comment). A character outside ASCII becomes `?`
with a warning. When `start` is set the build adds a file `pzstart` with
`include main` and the start word, so an error in main stops before the start
word runs.

**What Run does.** VICE starts with the cartridge (`-cartcrt`) and the disk on
unit 8 (`-8`, no autostart). PageZero reads the screen RAM through the
monitor until the banner "durexforth" shows (15 seconds at most), then types
`include MAIN` (or `include PZSTART`) and Return into the keyboard buffer. The
name is typed in capitals because VICE's keyboard buffer turns lower case
ASCII into shifted PETSCII letters and capitals into the unshifted letters
of the disk's names; typing `include main` by hand on the C64 works as usual.
Press RESTORE in the emulator to stop a program that never ends. Run does not
use the debugger, "Apply Changes" or the reuse of a running emulator for these
targets.

**Errors.** durexForth prints its errors (`?`, `62, file not found`...) on the
C64 screen. PageZero does not parse them: they are shown in the emulator
window only. The light checks below run before the build and while you type.

**Editor support.** Colouring (definitions, known words, assembler mnemonics,
numbers in the current base with the prefixes `$`, `%` and `#` and `'c'`, `\`
and `( )` comments also over several lines, strings of `s"`, `."`, `abort"`
and `.(`), folding of `: ... ;` and `code ... end-code`, the outline and Go to
Symbol for defined words, completion of the words of durexForth and of your
own, hover with the stack effect, F1 pages for the core words (English and
Polish), and these checks (warnings in the Problems panel, never blocking a
build): `:` without `;`, `if`/`else`/`then`, `do`/`loop`,
`begin`/`until`/`again`/`while`/`repeat` and `case`/`of`/`endof`/`endcase` that
do not match, control words outside a definition (durexForth allows them in
compile mode only), a `(` comment or a string that is not closed, and a word
that is not defined. The last one is a warning because words can come from a
file you include; modules of the cartridge's disk (`gfx`, `sprite`, `sid`...)
are not on your disk: durexForth's own `.d64` has them, and you can copy those
files into your project. The old `;code` is gone in durexForth 5: end a code
word with `rts,` and `end-code`.

#### Commodore 64 Logo

Commodore 64 Logo (Terrapin, 1983) runs inside the emulator the same way, but
its interpreter is the Language Disk, which is commercial: PageZero ships
nothing of it and never downloads it. Locate your own copy as a `.d64`
(`images.logo`, or `Tools > Tools and Emulators…`, the entry C64 Logo).
Without it, Run shows the "Install or Locate…" message.

```toml
[[targets]]
name = "main"
language = "logo"             # also picked by .lgo and .logo sources
sources = ["src/main.lgo"]
start = "spiral"              # optional: a command line typed after the sources are read
```

The output is `build/<name>.d64`, C64 only. Sources are text: procedures
`TO name :input ... END` and `MAKE` lines (what `SAVE` writes), `;` comments;
put what must run in a `STARTUP` variable or in `start`. The
template "Logo square and spiral" is a starting point.

**What the build writes.** The tutorial documents `SAVE "NAME` and
`READ "NAME` (files `NAME.LOGO`) but not the file. Checked with a real
Language Disk (see below): a file written by `SAVE` is a PRG file named
`NAME.LOGO` whose first two bytes are `$00 $20` and whose text is PETSCII with
one `$0D` to a line, the letters being the unshifted capitals `$41`-`$5A`.
PageZero writes your sources the same way (`src/main.lgo` becomes
`MAIN.LOGO`; lower case letters become capitals, tabs become spaces, line
breaks become `$0D`, a character outside ASCII becomes `?`), so `READ` takes
them as it takes its own files. A source name longer than 11 characters is a
build error (Logo adds `.LOGO` to a name of 16 at most).

**What Run does.** VICE starts with the Language Disk read only on unit 8 and
the built disk on unit 9 (`-drive9type 1541 -9`). PageZero waits for the
READY prompt, types `LOAD"LOGO",8` and `RUN`, waits for the banner
"WELCOME TO LOGO!" (about two minutes in VICE with the true drive; PageZero
waits up to four), then types `SETDISK 9`, `READ "MAIN` for every source in
the order of `sources`, and the `start` line if there is one. A variable
`STARTUP` made in a source (`MAKE "STARTUP [SPIRAL]`) runs when the file is
read, as in Logo itself. Errors Logo prints stay on the C64 screen.

**Fast boot.** While the interpreter of a guest language boots, VICE runs
at a 10000 percent speed limit (about 13 times real time on a laptop), and
PageZero sets it back to 100 percent through the monitor before your program
starts: for Logo after `READ` has finished and before the `start` line is
typed, for the others once the keys that load the program have been typed.
Measured with real copies: Logo takes 11 s to the point where the program is
read instead of 1 min 45 s, COMAL 80 2 s instead of 4 s. The boot is silent (the SID would only crackle at that speed): the sound
comes back together with the normal speed, unless `[emulator] sound` is off,
and then it stays off. Turn the fast boot off with
`[emulator] fast_guest_boot = false` or in the settings dialog. VICE 3.10 has no
warp resource for the monitor, so the speed limit stands in for it; turning
off the true drive emulation (`+drive8truedrive`) makes Logo's loader fail
and is not used.

**Verified.** The whole flow was run against a real Commodore 64 Logo
Language Disk (`logo.d64`, one PRG `logo` of 151 blocks) in VICE 3.10: the
`LOAD"LOGO",8` and `RUN` lines, the READY wait, the banner `welcome to logo!`,
`SETDISK 9` and `READ "MAIN` (Logo printed `SQUARE DEFINED`), a `STARTUP`
variable (it ran), comments after `;` (kept and printed back by `PO`), source
in lower case, and the typing speed of the keyboard feed all worked.
Test it with your own copy: `PAGEZERO_VICE_TESTS=1
PAGEZERO_LOGO=<disk.d64> go test ./internal/vice -run RealVICELogo`.

**Editor support.** Colouring (primitives, `TO` and `END`, procedure names,
`:variables`, `"words`, numbers, `;` comments), folding of `TO ... END`, the
outline and Go to Symbol for procedures and global `MAKE` variables,
completion and hover for the primitives (and their abbreviations) and your
procedures, F1 pages (English and Polish), and these checks (warnings and
errors in the Problems panel, never blocking a build): `TO` without `END`,
`END` without `TO`, `[` not closed on its line, `]` without `[`, and a word that is neither a primitive nor a procedure of the
file (a warning: it can come from a file you `READ`).

### 7.11 COMAL 80

COMAL 80 is the second language that runs inside the emulator (see 7.10 for the
pattern). It is the structured BASIC successor of the Danish schools: `PROC`,
`FUNC`, `IF`/`ELIF`/`ELSE`/`ENDIF`, `FOR`, `WHILE`, `REPEAT`/`UNTIL`, `LOOP`/
`EXIT`, `CASE`, `TRAP`/`HANDLER`, and packages (`USE turtle`, `USE graphics`,
`USE sprites`, `USE sound`, `USE system`, `USE font`, `USE paddles`,
`USE joysticks`, `USE lightpen`). PageZero supports the COMAL 80 cartridge for
the C64 (revision 2.01, the Commodore COMAL 80 of 1985).

**Setting up.** The cartridge is commercial software (copyright Commodore Data
A/S and UniComal ApS; its manual forbids copying it), so PageZero does not
download it: use `Tools > Tools and Emulators…` (the entry COMAL 80, Locate…) or
set `images.comal80` to your own cartridge image (`.crt`, or a raw ROM image
VICE accepts). Without it, Run shows the "Install or Locate…" message.
COMAL 0.14, the disk-loaded version, is not supported: it loads from a boot
disk and is not a cartridge, and its licence is not clearly free (the quick
guide says copyright 1984 COMAL Users Group U.S.A.).

**A project.** Choose the template "COMAL hello", or write:

```toml
[[targets]]
name = "main"
language = "comal"            # also picked by .cml sources
sources = ["src/main.cml", "src/lib.cml"]   # the first is entered and run; all go on the disk
```

The output is `build/<name>.d64`; C64 only. `.cml` is the extension of PageZero
for COMAL sources (`.lst` is not used: it is also what assemblers write).

**Line numbers.** COMAL's `ENTER` command reads a sequential file of numbered
lines, the file the `LIST "name"` command writes (line numbers 1 to 9999; the
interpreter's own `AUTO` and `RENUM` are not needed). You write the source
without line numbers, like Structured BASIC, and the build numbers it:
`0010`, `0020`, `0030` and so on for every line that is not blank (blank lines
are dropped; the step is 10, and shrinks to 5, 2 or 1 for a program of over
999 lines; over 9999 lines is an error pointing at the first line that does
not fit). A source whose first line already has a line number is passed on as
it is, with the numbers it has; a line without a number there gets the number
after the one before it. The leading blanks of a line are removed (COMAL
indents the listing by itself). The build keeps the map from the numbers back
to the source lines (`comal.Number`); an error the interpreter prints on the
screen names its line number, and you read the source line from the table:
with the plain step, number N is the line N/10 that is not blank. Other
sources of the target are numbered the same way, from 10 each, and are on
the disk for `MERGE`.

**What the build does.** Every source goes on the disk as a SEQ file named
like the source without its extension, in lower case. The text is ASCII,
lines end in `$0D`, a tab becomes a blank, and a character outside ASCII
becomes `?` with a warning. Case is kept as you wrote it.

**What Run does.** VICE starts with the cartridge and the disk on unit 8. When
the screen shows the banner "COMAL 80" (15 seconds at most), PageZero types
`enter "MAIN"` and Return, then `run` and Return. Errors the interpreter prints
are not parsed; the debugger does not run COMAL programs.

**Not verified.** These points come from the COMAL 80 manual and were not
tested against a real cartridge, because the cartridge cannot be downloaded:
that `ENTER` accepts upper and lower case keywords in the disk file as it does
at the keyboard, that the typed `run` survives the load that `enter` starts
(the keyboard buffer holds a few characters), and that the banner is matched
as "comal 80". The test `TestRealVICEComal` in `internal/vice` runs the whole
chain with your cartridge when you set `PAGEZERO_VICE_TESTS=1` and
`PAGEZERO_COMAL=/path/to/cartridge`.

**Editor support.** Colouring (structure words, other orders and package
procedures, operator words, numbers, strings, `//` comments and line numbers),
folding of every block (`PROC`, `FUNC`, `IF`, `FOR`, `WHILE`, `REPEAT`, `LOOP`,
`CASE`, `TRAP`; the one-line forms of `IF`, `FOR` and `WHILE` and an
`EXTERNAL` procedure are no blocks), the outline and Go to Symbol for `PROC`
and `FUNC`, completion of the words and of your own procedures, hover, F1 pages
(English and Polish), and these checks (warnings and errors in the Problems
panel, never blocking a build): a block that is not closed, a closer that does
not match, `ELIF`, `ELSE`, `WHEN`, `OTHERWISE` or `HANDLER` outside its block,
a second `ELSE`, `EXIT` outside `LOOP`, `RETURN` outside `FUNC`, a string that
is not closed, a character outside ASCII, and in numbered sources a line
number over 9999, out of order, or missing on some lines.

**Versions.** COMAL 0.14 (disk) has built-in graphics and sprites and no
`USE`, `IMPORT`, `EXTERNAL`, `TRAP`/`HANDLER`, `RETURN` or `EXIT` in its keyword
list; the 2.01 cartridge puts graphics (`graphics`, `turtle`), sprites,
sound, system, font and the control ports in packages that `USE` activates.

### 7.12 Pascal (Oxford Pascal and Pascal 64)

Pascal sources (`.pas`) have full editor support for two Pascal systems of the
C64 of 1984. One of them can be run from PageZero (Oxford Pascal, inside the
emulator, as in 7.10); the other is editor only (Pascal 64). Both manuals
are on archive.org; PageZero ships neither system.

**Target.**

```toml
[[targets]]
name = "main"
language = "pascal"           # also picked by .pas sources
dialect = "oxford"            # or "pascal64"; the default is oxford
sources = ["src/main.pas"]
```

The output is `build/<name>.d64`; C64 only.

**Oxford Pascal** (Limbic Systems UK, 1984) is a disk: `LOAD"*",8` and `RUN` start a system with a line editor
and a resident compiler that compiles to p-code. It follows Jensen and Wirth
with a few extensions: `$` hex constants, `PEEK`, `POKE`, `VDU`, sound
(`ENVEL`, `VOICE`, `VOLUME`), graphics (`BORDER`, `SCREEN`, `PEN`, `PAPER`,
`INK`, `HIRES`, `PLOT`, `WINDOW`), bit functions (`ANDB`, `SHL`, ...), the
clock, `_` in names, and string input. Comments are `(* *)`. Its compiler
has two modes: the resident one (editor, compiler and program in memory,
text files only) and a disk mode (`DISK`, `PUT`, `COMP`, `EX`, with
separate files, a linker and disk swaps). PageZero uses the resident mode.

*Setting up.* The disk is commercial software, so PageZero does not download
it: use `Tools > Tools and Emulators…` (the entry Oxford Pascal, Locate…) or set
`images.oxford_pascal` to your own `.d64`. Without it, Run shows the
"Install or Locate…" message.

*What Run does.* VICE starts with your disk read only on unit 8 and the
build disk on unit 9. PageZero types `LOAD"*",8` and `RUN`, waits for the
sign-on ("loading..." and then "ready."), and types the program into the
editor like the manual's first example: the first line with the number 10,
the other lines without (the editor prompts with the numbers), a blank line
to end the numbering, and `r`, which compiles and runs. The program output
stays on the screen. The build disk holds a SEQ text copy of the source for
reference only: the file format of Oxford Pascal's own `PUT` is not
documented, so nothing is loaded from the disk.

*What the build checks and refuses.* One source file only (the resident
compiler has no include). Blank lines and the blanks around a line are
dropped (a blank line would end the editor's numbering). A line over 80
characters including its number does not fit the C64 screen editor: the
problem list shows it as a warning (`warning_counts.warning` over MCP). The
characters `{ } | ~` and the backtick have no key on a C64 and are errors.
Letters are typed with their case swapped: the system starts in lower case
mode, and the keyboard feed of VICE types an upper case letter as the
unshifted key.

**Pascal 64** (Data Becker 1983 in Germany; Abacus Software 1984 in the US;
First Publishing in the UK) is a compiler that reads a BASIC program: you
write the Pascal text with the BASIC editor and its line numbers, `SAVE` it,
load the compiler from its disk, answer its questions (name, nesting depth),
swap disks, run a second program (`LOADER`) to load the result. The
distribution disk is copy protected, and the compiler is driven by
questions and disk swaps, which PageZero cannot do reliably, so a target with
`dialect = "pascal64"` is checked only: Build reports the findings and a
message that there is nothing to run. Sources may carry BASIC line numbers
(the editor colours them and checks that they rise); `REM` and `DATA` must not
appear in the text, and a number at the start of a line (a `CASE` label)
needs `;` in front, as the manual says. Extensions: `STRING` of any length,
`PEEK`, `POKE`, `SYS`, `GRAPHIC`, `PLOT`, `UNPLOT`, `SPRITE`, `INTERRUPT`,
`SEEK` (relative files), `EXIT`, `FILLCHAR`, `STR`, `INTEGER` and `REAL` as
statements (fast integer mode on and off), `"` strings.

**Editor support.** Colouring (reserved words, standard names, numbers with
`$`, strings, `{ }` and `(* *)` comments over several lines, line numbers),
folding (procedures and functions from their header to their `END`, `BEGIN`,
`CASE`, `RECORD`), the outline and Go to Symbol (program, procedures,
functions, and the types, constants and variables of the outer level),
completion and hover with the dialect of each word, F1 pages (English and
Polish) for standard Pascal and both dialects, and these checks (warnings and
errors in the Problems panel, never blocking a build): a `BEGIN`, `CASE`,
`RECORD` or `REPEAT` that is not closed, an `END` or `UNTIL` without or with
the wrong opener, a comment or string that is not closed, no `PROGRAM` line
(an Info: both dialects accept it), a character outside ASCII, line numbers
over 63999 or out of order, and for Oxford Pascal the `{ }` comment it does
not have and the characters that cannot be typed.

**Not verified.** The Oxford Pascal run was written from the manual and not
tried against a real disk (the disk cannot be downloaded). Open points: the
exact sign-on text ("loading..." and "ready." are matched), that the typed
`r` starts when the editor takes the lines at keyboard-feed speed, the case
swap above, and the longest line the editor accepts. The test
`TestRealVICEPascal` in `internal/vice` runs the whole chain with your disk
when you set `PAGEZERO_VICE_TESTS=1` and `PAGEZERO_PASCAL=/path/to/disk.d64`.
Free Pascal compilers for the C64 are a different thing (Mad Pascal and
Turbo Rascal SE are cross compilers); Turbo Rascal is supported through TRSE
(`.ras`, see 7.3a).

## 8. Projects (`pagezero.toml`)

A project is a folder with a `pagezero.toml` file. Commands that edit that
file for you (`Add to build target`, the tile export, adding music, the SID
chips) refuse while its tab has unsaved changes, and reload the tab when it is
open and saved. `Build > Machine > Open Machine Selector` (Alt+Shift+6, Cmd+Alt+6 on a
Mac) opens the toolbar selector's menu from the keyboard. Open the folder with
`File > Open Folder`. The file says what to build; it can never name a
program, an option string or a place outside the folder. Unknown keys are
errors, so a downloaded project cannot slip in an `exe` or `args` key; the
message says that programs are set in your user settings.

### 8.1 Top level

```toml
name = "demo"                 # default: the folder name
machine = "c64"               # "c64" (the default), "vic20" (section 8.8), "plus4" or "c128" (section 8.9)
expansion = "8k"              # VIC-20 only: none, 3k, 8k, 16k, 24k, 32k (default none)
default_profile = "debug"     # "debug" or "release"
sid_chips = [0xD420, 0xDE00]  # extra SID chips for VICE, addresses only (section 15.7)

[profiles.debug]
defines = { DEBUG = 1 }       # numeric symbols given to the assembler or compiler

[profiles.release]
```

The debug profile asks for debug information, release does not. The defines
of a profile are symbols for assembler and C; in structured BASIC each one
replaces the value of the numeric `const` of the same name, and a define with
no `const` in the program becomes one, exactly as if `const debug = 0` stood
at the top (names ignore case, as in the rest of structured BASIC, so
`DEBUG = 0` and `debug = 0` are the same). A define the program does not use
is ignored, so one profile can serve several targets; so is a define whose
name the program binds (a variable, array, label, SUB, PROC or FUNCTION name, a
parameter, a DEF FN name or parameter, an INPUT, GET or READ target): it is
skipped for that program with one warning, and the other targets still get
it. The `defines` of an MCP call name one target, so there the same clash is
an error (`sb_define_clash`). So
`[profiles.release]` with `defines = { debug = 0 }` builds `const debug = 1`,
or a bare `if debug then ...`, as 0 with no change to the source. A condition that
is a constant false drops its block, so the debug code is not in the release
program.

### 8.2 Targets

```toml
[[targets]]
name = "main"
output = "build/main.prg"     # default: build/<name>.prg
language = "auto"             # auto, asm, basic, sbasic, c, prog8, trse, forth, logo, disk, cart
assembler = "auto"            # auto, zpasm, zpasm-acme, zpasm-64tass, acme, 64tass, kickass, ca65, dasm
sources = ["src/main.asm"]    # entry source first; link order for ca65 and C

[[targets.segments]]          # a named address range, shown in the memory map
name = "code"
start = 0x0810
size = 0x2000                 # optional
```

A segment name may use letters, digits, `.`, `_` and `-` only (no spaces), at most
64 characters, and may not start with `.` or `-`; `"zero page"` is invalid, `zero_page` is fine.

Other keys of a target:

| Key | Used by | Meaning |
| --- | --- | --- |
| `compiler` | C targets; BASIC targets | C: `auto`, `cc65`, `oscar64`, `llvm-mos`. BASIC: `mospeed` |
| `optimize` | C | `default`, `none`, `size`, `speed` |
| `include_dirs` | C | project folders searched for headers |
| `disk8`, `drive8` | PRG and cartridge targets | `disk8 = "save"` (a disk target, built first) or `disk8 = "build/save.d64"` puts a disk in drive 8 of a run and of game tests, beside the program; `drive8 = "none"` starts without drive 8 |
| `needs` | any target | names of targets built first, e.g. `needs = ["drive"]`; see below |
| `prog8c`, `prog8_args` | Prog8 | a jar inside the project, a few safe switches |
| `basic_start` | BASIC | first line address, e.g. `0x4001` for BASIC 7.0 after GRAPHIC; default: the dialect's machine |
| `dialect` | BASIC | `v2`, `simons`, `tsb`, `tsbneo`, `basic35`, `basic7` |
| `mospeed_options` | BASIC with MOSpeed | for example `["nlangopt=true", "compactlevel=4"]` |
| `preload` | targets that run | names of targets (`.prg` output), or tables `{address = 0xCF2D, bytes = "46 32"}` (hex bytes written as they are, up to 4096, not into `$D000`-`$DFFF`, `$0000`-`$0001`, `$2B`-`$2E`, `$C6` or `$0277`-`$0280`), put into RAM after the reset and before the program starts, in a run, a game test, `basic_cost` and `profile` with the built-in emulator; see [section 3.5](#35-ai-agents-mcp) |
| `pack`, `pack_start`, `pack_options` | targets that write a `.prg` | pack the program after the build, [section 8.5](#85-packing-a-program-exomizer-and-others) |
| `disk_name`, `disk_id`, `tracks`, `interleave`, `programs`, `files`, `tape_ntsc` | disk and tape targets (the output `.d64`, `.d71`, `.d81`, `.t64` or `.tap`) | [section 16.1](#161-disk-images-d64-d71-d81-and-tapes-t64-tap) |
| `loader`, `parts`, `entry`, `resident_page`, `buffer_page`, `zero_page`, `squeeze` | disk targets with an IRQ loader | [section 8.14](#814-irq-loaders-and-trackmo-builds-spindle) |
| `cart_type`, `cart_name`, `chips` | cartridge targets | [section 16.2](#162-cartridges-crt) |

**`needs`.** `needs = ["drive"]` makes every build of the target (IDE Build
and Run, `pagezero build`, `pagezero test`, MCP `build`, `run`, `test` and
`game_test`) build the target `drive` first. A needed target may need others:
all are built in dependency order, each once per build, before the target
itself. Use it when a source includes a file another target writes, such as
`!binary "../build/drive.prg",,2`, so a changed drive source is rebuilt before
main and a fresh copy builds from nothing. An unknown name is an error that
lists the known targets; targets that need each other (or themselves) are an
error that names the cycle. If a needed target fails, the build stops and the
Problems panel names it. The `programs` of a disk are built the same way.

All paths are inside the project folder; `..`, absolute paths and links
that leave the folder are refused. Windows paths with backslashes and drive
letters are understood, and CRLF files are fine. Problems in `pagezero.toml`
are shown in the Problems panel in the language of the interface.

A music entry (`[[music]]`) lists a tune of the project ([section 15.5](#155-music-in-the-project)).

### 8.3 Templates

`File > New Project...` offers templates; each one creates a folder with a
`pagezero.toml` and sources. Templates that need no other program carry a
"built-in" badge in the list. The dialog shows the whole path of the folder it
will make. Tab leaves the name for the RAM expansion drop-down (VIC-20 only)
and then for Browse..., Shift+Tab goes back; Enter on Browse... opens the folder
chooser (Tab no longer opens it by itself).

The filter above the template list keeps the templates whose name, machine or
language holds the typed words. Enter in the filter moves to the name when the
name is empty; with a name already typed it creates the project from the
selected template, as Create does (the same checks and messages). With no
template matching, Enter does nothing.

| Template | Needs besides PageZero |
| --- | --- |
| BASIC game | nothing |
| Structured BASIC with machine code | nothing |
| Assembly demo with a raster interrupt | nothing |
| Simons' BASIC, TSB | your extension image to run (7.4) |
| C with cc65, oscar64 or llvm-mos | that compiler |
| Prog8 | prog8c and Java |
| Intro with music and a logo | nothing |
| Trackmo (multi-part demo) | Spindle's `spin` ([section 8.14](#814-irq-loaders-and-trackmo-builds-spindle)) |
| 8K cartridge, EasyFlash cartridge with two banks | nothing |
| VIC-20 machine code (hello), with a choice of RAM expansion | nothing (VICE's `xvic` to run) |
| Plus/4 BASIC 3.5 (bouncing ball), Plus/4 machine code (hello) | nothing (VICE's `xplus4` to run) |
| C128 BASIC 7.0 (bouncing ball), C128 machine code (hello) | nothing (VICE's `x128` to run) |
| Commander X16 BASIC (bouncing ball), Commander X16 machine code (VERA hello) | nothing (x16emu to run, [section 8.10](#810-commander-x16-projects)) |

The templates that need a compiler or Java were not built here with those
tools; the ones that need nothing build with the built-in tools.

### 8.4 Building

- `Build > Build` (Ctrl/Cmd+Shift+B) builds the target. Output goes into
  `build/` of the project.
- `Build > Build and Run` (Ctrl+F5; Cmd+R on a Mac) builds and starts VICE. If the program is
  an input of a cartridge target, the cartridge is built and run.
- `Build > Stop` (Shift+F5).
- Errors and warnings of all tools are collected in the Problems panel (`View >
  Toggle Problems`, Ctrl/Cmd+Shift+M); F8 and Shift+F8 go to the next and
  previous problem. A click selects an entry; a double click or Enter opens the
  file at that line. A right click offers Go to, Quick Fix, Copy Message and
  Copy All, and Ctrl/Cmd+C copies the selected message.
- `Build > Rebuild Target` builds the current target again even when nothing
  changed, and `Build > Rebuild All` builds every target of the project again
  ([section 8.6](#86-incremental-build)).

In a folder you opened that has no `pagezero.toml`, Build and Run offer to
create one: a single target that builds the main source file (`main.*`, or a
file named like the folder, or the only source file in the folder or its
`src` folder). After you agree, the file is written and the build or run
goes on. The file never names a program; with several source files and none
called `main`, PageZero asks you to name the main file `main.asm` (or
`main.bas`) or to write `pagezero.toml` yourself.

### 8.5 Packing a program (exomizer and others)

A target that writes a `.prg` can be packed after the build. The project
names only the packer; the program is in your settings.

```toml
[[targets]]
name = "main"
sources = ["src/main.asm"]
pack = "exomizer"             # exomizer, tscrunch, dali, or the ID of a packer in your settings
pack_start = 0x0810           # optional: where the packed program starts
pack_options = ["-q", "-p8"]  # optional, for exomizer, tscrunch and dali
```

- With `pack = "exomizer"` PageZero runs `exomizer sfx <start> [options] -o
  <out> <in>`. Without `pack_start` exomizer follows the `SYS` line of the
  program (`sfx sys`; `sfx basic` for a BASIC target). `pack_options` takes
  only `-q`, `-B`, `-n`, `-x1` to `-x3` and `-p1` to `-p32`: a project cannot pass
  anything that names a file. Set the program in `tools.exomizer` (or put
  `exomizer` in `PATH`).
- With `pack = "tscrunch"` PageZero runs `tscrunch [options] -x <start> <in>
  <out>` (TSCrunch 1.3.2: `-x` makes a self-extracting program; `-x2` in
  `pack_options` puts its decruncher on the stack instead of the zero page).
  `pack_options` takes only `-q`, `-b` (blank the screen while unpacking) and
  `-x2`.
- With `pack = "dali"` PageZero runs `dali [options] --sfx <start> -o <out>
  <in>` (dali 0.3.5, a ZX0 re-encoder with a C64 decruncher). `pack_options`
  takes only `--small`, `--effect` and `--cli`.
- TSCrunch and dali need the address the unpacked program starts at: give
  `pack_start`, or leave it out and PageZero reads the `SYS` line of the
  program. A BASIC target has neither, so use exomizer for it. The programs
  are set in `tools.tscrunch` and `tools.dali` (or in `PATH`); both are shown
  in the Tools window.
- ZX0 (the reference `zx0` compressor) writes raw data, not a program that
  runs, so `pack = "zx0"` is refused; it appears in the comparison below as
  "data only".
- Any other packer is set up in `settings.toml` and named by its ID:

  ```toml
  [packers.mypacker]
  program = "/opt/mypacker/mypacker"
  args = ["-s{start}", "{in}", "{out}"]
  ```

  `{in}` is the program to pack, `{out}` the file the packer must write, and
  `{start}` the `pack_start` as `0x0810` (the build says so when a packer
  needs it and the target has none). The arguments are passed as they are,
  without a shell. Use this also for exomizer switches that `pack_options`
  does not allow: give exomizer's own program and arguments.
- The packer writes a temporary file next to the output; only a sane PRG
  replaces the output. When the packer fails, the program stays unpacked and
  the build fails with the packer's `error:` lines in the Problems panel.
- The status bar shows the size before and after, for example `packed 4096 to
  1980 bytes (48%)`. When packing makes a program bigger (a very small
  program with a decruncher), the build warns.
- Debug information stays that of the unpacked program: the addresses are
  those after the packer has expanded it. Disk and cartridge targets are not
  packed; pack the programs that go on them.

#### Compare Packers

`Build > Compare Packers…` (also in the command palette) builds the current
target once, without its packer and in a folder of its own (the program you
have stays as it is), and packs it with every installed packer: exomizer,
TSCrunch, dali and ZX0. It runs in the background, with progress in the
status bar and a Cancel button. The box that follows lists, for each packer,
the packed size and its share of the original, and for the packers that make
a program that runs the time it takes to unpack, in cycles and in PAL frames
(19656 cycles). The time is measured on the built-in 6502 core: the packed
program runs from its `SYS` address until it reaches the start of the
original program; after 20 million cycles the row says it did not finish. The
core has 64 KB of RAM and no ROM, no interrupts and no VIC beyond a moving
raster line, so a decruncher that calls the KERNAL or waits for something
else is not measured right. When the memory at the start differs from the
original program, the row says so. ZX0 is "data only": its size is shown but
nothing runs. A packer that is not installed is greyed, and **Open Tools**
takes you to it. Options of the target (`pack_options`) apply to the packer
named in `pack`.

**Use this packer** (the smallest working program is preselected; Left and
Right choose another) writes `pack = "<id>"` into the target in
`pagezero.toml`, keeping the rest of the file, and the toast has **Undo**.
If the target has `pack_options` of another packer, the file is not changed
and the message says why. The command needs a machine-code target that
writes a `.prg`, so it is off for BASIC, disk and cartridge targets and for
languages that run inside the emulator; the menu and palette say why.

### 8.6 Incremental build

`Build` skips a target whose inputs did not change since its last successful
build, and the status bar says `main is up to date`. A target is rebuilt when
anything it depends on changed:

- its settings in `pagezero.toml` (every key of the target, the profile's
  `defines`, the machine) and the profile (debug and release are separate);
- the content of its sources and of every file of the project they name:
  `!source`, `.include`, `#include`, `!binary`, `.incbin`, Prog8 `%import`
  and the like, found by following the names in the text, also through
  include files and the `include_dirs` of the target. A name that points to
  no file is remembered, so a file created later rebuilds the target;
- the assembler, compiler or packer (name, size and modification time of its
  program), your `default_assembler` and `default_compiler`, and the program
  you run PageZero with, because the built-in assemblers are part of it.

Nothing else rebuilds a target: another target's files, a file nobody names,
or a change of the project name do not. A target is also rebuilt when its
output or a side file (labels, listing) is missing or was edited by hand.

`Build > Rebuild Target` and `Build > Rebuild All` ignore the cache and build again (the current target, or every target of the project). A disk or cartridge
image is always written (that is fast), but the programs on it are built
incrementally, so only the program that changed is built again. BASIC targets
are always built (the built-in compiler takes a moment). A failed build is
never remembered.

The cache is the file `.pagezero/build-cache.json` in the project folder.
PageZero puts a `.gitignore` with `*` into `.pagezero/`, so nothing in it
goes to git. Delete the folder at any time; the next build is a full one.

### 8.7 One file for a project (`.pzproj`) and portability

A project can be moved to another computer as a single file.

- `File > Export Project Package (.pzproj)` writes the project folder into one
  zip file. It leaves out `.git`, the `build/` folder and what `.gitignore`
  files name, never follows a link, and holds only relative names. The
  manifest `pzproj.json` lists the format version, the project name and the
  size and SHA-256 of every file. Before it writes, PageZero runs the
  portability check; if it finds errors it asks whether to export anyway.
- `File > Import Project Package (.pzproj)` asks for the package and for a
  folder, which must be empty (or not exist yet). Every entry is checked
  first: no absolute path, no `..`, no drive letter, no link or special file,
  backslashes in names become slashes, names that Windows cannot hold (and
  names with control characters, which include CR and LF) are refused, and
  there are limits on the number of entries (20000), on the size of a file
  (64 MB), of everything (512 MB) and on the compression ratio. The hashes
  are verified while the files are written. A package that fails leaves the
  folder empty. Then the project is opened.
- `File > Check Project Portability` shows in the Problems panel what would
  break on another computer or system: absolute paths, drive letters and UNC
  paths, home folders (`/Users/..`, `C:\Users\..`, `~`), paths of installed
  programs (programs belong to the settings, never to a project), paths that
  leave the project, names that differ only in letter case, names Windows
  refuses (`CON`, a trailing dot or space, `: * ? " < > |`), links, a program
  named in `pagezero.toml`, mixed line endings, CRLF in shell scripts and
  makefiles, and a missing `.gitattributes` when files have CRLF. Press **Ctrl+.
  (Cmd+. on macOS)** on the selected row of the panel (not the cursor line): a
  portability fix (a path written relative to the file, backslashes turned into
  slashes, line endings turned into LF) is applied at once; for another row the
  file opens at its line and the fixes are offered there. `File > Apply
  Portability Fixes` applies all portability fixes. A fix is made only when the
  text is still where the check found it. A file with unsaved edits in a tab is
refused (save or close it first), the old text of every rewritten file goes to
the local history, and the toast offers Undo.

A project in a Git repository needs none of this to travel; the check is for
finding what would break there too.

### 8.8 VIC-20 projects

A project with `machine = "vic20"` builds for the Commodore VIC-20 and runs
in VICE's `xvic` ([section 5](#5-vice-and-the-roms)). The RAM expansion of the
project, `expansion`, decides where BASIC, the screen and the colour RAM are,
as the VIC-20's KERNAL arranges them at power-on:

- `none` (the default): BASIC from `$1001` to `$1DFF`, screen at `$1E00`,
  colour RAM at `$9600`;
- `3k`: 3 KiB at `$0400`; BASIC from `$0401`, the screen stays at `$1E00`;
- `8k`, `16k`, `24k`: 8 KiB blocks from `$2000`; BASIC from `$1201` to
  `$3FFF`, `$5FFF` or `$7FFF`, screen at `$1000`, colour RAM at `$9400`;
- `32k`: as `24k`, plus 8 KiB of RAM at `$A000` that BASIC does not use.

PageZero starts `xvic` with the matching `-memory` option and the VIC-20
model of your video setting (`vic20pal` or `vic20ntsc`). A BASIC target is
tokenized for the BASIC start of the expansion. An assembler program sets its
own load address: the template `VIC-20 machine code (hello)`
([section 8.3](#83-templates)) asks for the expansion and writes the right
address, the `10 SYS` line and the screen and colour addresses into the
source. If you change `expansion` later, change those addresses too.

What works on a VIC-20 project: building (BASIC V2, structured BASIC, the
assemblers except ca65), running, debugging machine code (breakpoints,
stepping, watchpoints, memory, call stack, history, profiler, heat map with
its exact write count), the
memory map with the VIC-20's areas (character ROM, I/O, colour RAM, the
expansion's empty blocks marked "no RAM", BASIC and KERNAL ROMs), the I/O
panel and the hover with the VIC (6560/6561, `$9000-$900F`) and the two 6522
VIAs (`$9110` and `$9120`), bit by bit, and the timing of the VIC-20 (71
cycles and 312 lines PAL, 65 cycles and 261 lines NTSC).

What is for the C64 only and is off in a VIC-20 project: C and Prog8, MOSpeed,
ca65, packing, cartridges, Simons' BASIC and TSB, tunes, SID chips and tile
exports (`[[tiles]]`) (a `pagezero.toml` with them shows a problem), the SID
panel, the graphics editors and the picture import (also a graphics file
opened from the explorer or dropped: the status bar says why), the Ultimate
(Run and Check), the C64 screen, SID and graphics tabs of the debugger, the
run time watch of a plain run and debugging BASIC line by line (a BASIC
program runs, but `Debug` says that BASIC is debugged on the C64 only). 6502
tests run without the C64 ROMs, so a test that calls a ROM routine is
marked "needs the ROMs" or reports a jump into empty memory.

### 8.9 Plus/4 and C128 projects

A project with `machine = "plus4"` builds for the Commodore Plus/4 (also the
C16 and C116 with enough RAM) and runs in VICE's `xplus4`; one with
`machine = "c128"` builds for the Commodore 128 in C128 mode and runs in
`x128` ([section 5](#5-vice-and-the-roms)). The C128's C64 mode is a C64: a
project for it says `machine = "c64"`. Set the programs in `File > Settings` or in
`settings.toml` (`[vice] plus4 = ...`, `c128 = ...`); without them PageZero
looks for `xplus4` and `x128` where it looks for `x64sc`.

- **BASIC.** A `.bas` file of a Plus/4 project is BASIC 3.5, of a C128
  project BASIC 7.0, without a `#dialect` line: the editor, the checks, the
  help and the build all read it so. It is tokenized for `$1001` (Plus/4) or
  `$1C01` (C128; a target can set `basic_start = 0x4001` for a program saved
  after `GRAPHIC`). `dialect = "v2"` or `#dialect v2` takes plain BASIC V2,
  which both machines run. BASIC 7.0 in a Plus/4 project (or 3.5 in a C128
  one) keeps its own machine's load address; the build notes it and `Run`
  says which machine the program is for.
- **Machine code.** The program sets its own load address. The templates
  `Plus/4 machine code (hello)` and `C128 machine code (hello)`
  ([section 8.3](#83-templates)) start with a `10 SYS` line at `$1001`
  (`SYS 4109`) and `$1C01` (`SYS 7181`). On the C128, `SYS` calls the code
  with BASIC, the KERNAL and the I/O switched in (`$FF00 = $00`).
- **Run.** PageZero starts `xplus4` with `-model plus4` or `plus4ntsc`, and
  `x128` with `-model c128` or `ntsc` and `+go64` (so a C64-mode setting
  saved in VICE never starts the machine as a C64). A `.prg` is autostarted
  as on the C64.
- **Debug.** Machine code is debugged as on the C64: breakpoints, stepping,
  watchpoints, memory, call stack, history, profiler and heat map. The
  binary monitor's banks are those of the emulator: on the C128 the memory
  views read `cpu` (what the CPU sees now), `ram` (RAM bank 0) and `io`; on
  the Plus/4 `cpu`, `ram` and `io`.
- **Memory documentation.** F1 and the hover describe the machine's own
  cells, in English and Polish: on the Plus/4 the zero page cells, vectors
  and buffers that matter, the attribute and screen memory at `$0800` and
  `$0C00`, the BASIC 3.5 and KERNAL ROMs with the jump table (also `PRIMM`
  and `MONITOR`), the TED (`$FF00-$FF1F`, every bit), the ROM/RAM switch at
  `$FF3E`/`$FF3F`, the ACIA and the 6529 latches; on the C128 the zero page
  (`JSRFAR` parameters, `MODE`, the BASIC pointers of banks 0 and 1), the
  memory map of bank 0 (screen at `$0400`, BASIC stack, sprite shapes,
  function keys, free RAM at `$1300`), the BASIC 7.0, editor and KERNAL ROMs
  with the C128 jump table, the VIC-II with the VIC-IIe's `$D02F` and
  `$D030`, the SID, the MMU at `$D500` and `$FF00`, the VDC ports at
  `$D600`/`$D601` and the CIAs. Neither machine banks through `$01`: the
  documentation shows the power-on configuration and says how the TED or the
  MMU switches it.
- **Memory map, I/O panel, completion.** The memory map shows the
  machine's ROM and I/O areas in the power-on configuration (a program under
  a ROM is marked so) and has no `$01` to step. The I/O panel and the
  completion of register names (`TED_EXTCOL`, `MMU_CR`, `VDC_VDCADR`) use the
  machine's chips. The timing is the TED's (114 cycles, 312 lines PAL, 262
  NTSC; the cycles the TED takes on character rows are not counted) or the
  VIC-IIe's at 1 MHz (as the C64).

What is for the C64 only and is off in Plus/4 and C128 projects is the same
as for the VIC-20 ([section 8.8](#88-vic-20-projects)): C and Prog8, MOSpeed,
ca65, packing, cartridges, Simons' BASIC and TSB, tunes, SID chips and tile
exports, the SID panel and SID tools, the graphics editors and the picture
import, the Ultimate, the C64 screen, SID and graphics tabs of the debugger,
the run time watch of a plain run and debugging BASIC line by line. The
machine code assistant leaves out its checks that know the C64's memory map
(writes under its ROMs, its interrupt sources, segments over its ROMs).

### 8.10 Commander X16 projects

A project with `machine = "x16"` builds for the Commander X16 and runs in
the X16's own emulator, `x16emu` (not VICE; get it from the X16 community's
releases, version r49 or later; its ROM comes with it and is never part of
PageZero). Set the program in `File > Settings` (`x16emu (Commander X16)`) or
in `settings.toml` as `[vice] x16 = "..."`, the table that holds the
emulators; without it PageZero looks for `x16emu` in `PATH`, the Homebrew
folders and, on macOS, `/Applications/x16emu*`.

- **CPU.** The X16 has a 65C02. The built-in assembler takes the 65C02
  instructions (`BRA`, `STZ`, `PHX`, `TRB`, `TSB`, `RMB`/`SMB`, `BBR`/`BBS`,
  `WAI`, `STP`, `(zp)`, `JMP (abs,X)`, `INC`/`DEC` of A) without a `!cpu` line; ACME
  gets `--cpu 65c02`, 64tass `--m65c02`, and ca65 assembles and links with
  cc65's `cx16` target (`cx16-asm.cfg`, `cx16.lib`, the same `$0801` BASIC
  stub as on the C64). The 65C02 is used everywhere the instructions are
  read: the gutter's cycle counts and sizes (`BRA` 3, +1 across a page;
  `JMP (abs)` 6; `ASL abs,X` 6+), the cycle tip and hover tables of the
  editor, completion (`stz`, `bra`, `phx` ... are offered only in an X16
  project), the listing preview, Tools > Check 6502 Performance (a loop with
  `BRA` across a page is reported), the disassembly of a binary file and of
  a PRG in the program inspector (and the source it exports, with the CPU
  line of the assembler), and F1 pages for `STZ`, `BRA`, `PHX`, `PHY`, `PLX`,
  `PLY`, `TRB` and `TSB`, in English and Polish. The Rockwell and WDC
  instructions (`RMB`, `SMB`, `BBR`, `BBS`, `WAI`, `STP`) are assembled, but
  have no F1 page.
- **BASIC.** A `.bas` file of an X16 project is X16 BASIC without a
  `#dialect` line: BASIC V2 plus the X16's words (`SCREEN`, `COLOR`,
  `LOCATE`, `CLS`, `VPOKE`, `VPEEK`, `FMNOTE`, `PSGNOTE`, `BLOAD`, `SLEEP`,
  `SPRITE`, `MOVSPR`, `TILE`, `HEX$`, `MOD` and the rest), tokenized as the
  X16 ROM does: `$CE` and a second byte. The editor colours them, completion
  offers them and F1 has a page for each, in English and Polish. The program
  loads at `$0801`.
- **C.** C builds with cc65's `cx16` target (`#include <cx16.h>`); oscar64
  and llvm-mos were not checked against the X16, so a target that names
  them is refused.
- **Run.** PageZero starts `x16emu -prg <file> -run -scale 2`, in the
  project folder (`-fsroot`), with `-sound none` when the sound is off.
  Shift+F5 stops it and a second run replaces it. Restart Program builds and
  starts it again. x16emu takes a PRG only: a disk or cartridge
  target is refused. x16emu reads text after a comma in the path as a load
  address, so PageZero passes the path relative to the project folder, and when
  a comma is still in it, the run is refused and the status says to move the
  project or rename the output file.
- **Debug.** x16emu has no remote interface: no monitor socket and no GDB
  stub (its `-testbench` mode has no breakpoints or stepping). PageZero's
  debugger therefore does not work with the X16. `Debug` starts x16emu with
  its own debugger on (`-debug`), stopped at the address of the first
  enabled breakpoint of the build when there is one; step, look at memory
  and set more breakpoints there (F12 opens it, the `STP` instruction
  breaks into it). PageZero's debugger panels stay empty, and the status
  bar says so. Debugging BASIC line by line is refused as on the other
  machines.
- **Memory documentation.** F1 and the hover describe the X16's cells in
  English and Polish: the zero page (RAM and ROM bank registers at `$00`
  and `$01`, the KERNAL's virtual registers `r0`-`r15` at `$02`-`$21`, the
  user area `$22`-`$7F`), the memory map (BASIC `$0801`-`$9EFF`, the I/O
  area, banked RAM at `$A000`-`$BFFF`, banked ROM at `$C000`-`$FFFF`), the
  KERNAL jump table (also the X16's own calls at `$FEA8` and up), the two
  VIAs, VERA (every register, with the `DCSEL` pages), the YM2151 and the
  emulator's registers at `$9FB0`.
- **Memory map, I/O panel, completion.** The memory map shows the I/O
  area, the banked RAM window and the banked ROM; the I/O panel and the
  completion of register names (`VERA_ADDR_L`, `VIA1_PRA`, `YM_DATA`) use
  the X16's chips. The timing is VGA at 8 MHz (254 cycles, 525 lines).
- **Templates.** `Commander X16 BASIC (bouncing ball)` and `Commander X16
  machine code (VERA hello)`, which writes its text straight into VERA's
  text screen ([section 8.3](#83-templates)).

What is for the C64 only is off in an X16 project as on the VIC-20
([section 8.8](#88-vic-20-projects)), except C (with cc65) and ca65: Prog8,
MOSpeed, packing, cartridges, Simons' BASIC and TSB, tunes, SID chips and
tile exports, the SID panel and SID tools, the graphics editors, the
Ultimate and everything of PageZero's debugger (see Debug above).

### 8.11 MEGA65 projects

A project with `machine = "mega65"` builds for the MEGA65 and runs in
`xmega65`, the MEGA65 emulator of the Xemu project (not VICE; GPL-2.0,
github.com/lgblgblgb/xemu). Set the program in `File > Settings`
(`xmega65 (MEGA65)`) or in `settings.toml` as `[vice] mega65 = "..."`;
without it PageZero looks for `xmega65` in `PATH` and the usual folders.
The Tools window installs the Xemu build 20261205130457 for Windows (x64
zip) and macOS (universal zip), each checked against its pinned SHA-256;
on Linux Xemu publishes an amd64 `.deb` only, so locate the program there.

- **ROM.** The MEGA65 ROM is never part of PageZero, and PageZero does not
  download it. `MEGA65.ROM` is copyrighted: copy it from your MEGA65's SD
  card or download it from files.mega65.org with your MEGA65 account, and
  set `[images] mega65_rom = "/path/MEGA65.ROM"` (or locate it in the
  Tools window, entry `MEGA65 ROM`; locate only). Without it, PageZero
  runs the ROM built into Xemu (`-useinitrom`): the free Open-ROMs
  ("Open-ROMs 210824", the screen says `RELEASE DEV.210824.FC.1`;
  LGPL-3.0-or-later, github.com/MEGA65/open-roms). Open-ROMs run C64-mode
  programs only (`$0801`). A BASIC 65 program, or anything loaded at
  `$2001`, is refused with a message: it needs the real MEGA65 ROM, which
  you must locate yourself. Assembly or C code that loads at `$0801` runs.
  If you locate the Open-ROMs `mega65.rom` as a file, it is recognised and
  refused the same way.
- **Open-ROMs profile.** With the built-in Open-ROMs, Run and Debug start
  Xemu in a settings folder of PageZero's own, not yours: its SD card is
  virtual (built in memory at every start, nothing written to disk) and the
  MEGA65's onboarding is skipped, so there is nothing to set up. Your own
  Xemu settings and SD card are not read or changed. With a ROM you set,
  Xemu uses your settings as before. The folder is:
  - macOS: `~/Library/Caches/pagezero/xemu-openroms`
  - Windows: `%LOCALAPPDATA%\pagezero\xemu-openroms`
  - Linux: `~/.cache/pagezero/xemu-openroms` (or under `$XDG_CACHE_HOME`)

  Xemu keeps its own files there (`mega65-default.cfg`, `i2c.bin`,
  `hdos/mega65.d81`). **Reset the Open-ROMs profile** by closing Xemu and
  deleting the folder; PageZero makes it again at the next start. The very
  first start with a new folder may show Xemu's one-time message "Cannot
  load I2C reg-space… no need to worry"; click OK.
- **CPU.** The MEGA65 has a 45GS02 (the 65CE02 of the C65 with 32-bit
  extensions). The built-in assembler takes all of it without a `!cpu`
  line: the Z and B registers (`LDZ`, `STZ` (which stores Z), `TAB`, `TAZ`
  ...), 16-bit branches (`LBNE`, `LBRA`, `BSR`), the word instructions
  (`INW`, `DEW`, `ASW`, `ROW`, `PHW #word`), `(zp),Z`, `(d,SP),Y`, `MAP` and
  `EOM`, the flat 32-bit pointers `[zp],Z` (written with the `$EA` prefix)
  and the quad instructions on Q = A, X, Y, Z (`LDQ`, `STQ`, `ADCQ`, `ASLQ`
  ..., written with the `$42 $42` prefix). In a C64 project they are errors
  that name the CPU line to use (`!cpu m65`). ACME gets `--cpu m65` and
  64tass `--m45gs02`; the built-in assembler's encoding of every opcode was
  checked against ACME 0.97. Kick Assembler and DASM build too, as plain
  6502 code. The 45GS02 is used for the gutter's sizes and cycle counts
  (the MEGA65 Book's table, at 40.5 MHz; the C64 and C65 speeds differ),
  the hover and cycle tip, completion, the listing preview and the
  disassembly of a binary file or PRG (the prefixes are decoded). F1 has a
  page for each 45GS02 instruction, with the prefixed opcodes in the table,
  in English and Polish.
- **BASIC.** A `.bas` file of a MEGA65 project is BASIC 65 without a
  `#dialect` line (also `#dialect basic65`, `mega65`, `basic10` or `c65`):
  BASIC V2, the C65's BASIC 10 words and the MEGA65's own, tokenized as
  the ROM does (single bytes from `$CC`, then `$CE nn` and `$FE nn`), and
  checked byte for byte against VICE's `petcat -w65`. The program loads at
  `$2001`. The editor colours the words and completion offers them; F1 has
  a page for the main ones (`BORDER`, `BACKGROUND`, `FOREGROUND`, `SLEEP`,
  `BANK`, `SPEED`, `DO`/`LOOP`, `BEGIN`/`BEND`, the disk, sound, sprite and
  drawing words, `WPOKE`, `DMA` and more), in English and Polish; the other
  words have no page yet.
- **Run.** PageZero starts `xmega65 -besure -fastboot -rom <ROM> -prg
  <file>` (`-useinitrom` instead of `-rom <ROM>` with no ROM set, plus
  the profile options above), in the project folder, with `-nosound` when
  the sound is off.
  Xemu picks the mode from the load address: `$2001` starts the program in
  MEGA65 mode, `$0801` in C64 mode. Its output is kept to the last 8 KB.
  Shift+F5 stops it, a second run replaces it and Restart Program builds and
  starts it again. xmega65 takes a PRG only here: a disk or
  cartridge target is refused.
- **Debug.** F5 debugs a MEGA65 program in xmega65 through Xemu's serial
  monitor (`uartmon`); see [Debugging on the MEGA65](#debugging-on-the-mega65)
  below.
- **Memory documentation.** F1 and the hover describe the MEGA65's cells
  in MEGA65 mode, in English and Polish: the processor port at `$00`/`$01`,
  the zero page, stack, system area and screen (`$0800`), the BASIC 65
  program area `$2001`-`$F6FF`, the I/O area in MEGA65 I/O mode (VIC-II and
  the VIC-III/VIC-IV registers up to `$D07F` with the screen, colour and
  character pointers and the CPU speed bits, the palette RAM, the four SIDs
  at `$D400`-`$D47F`, DMAgic at `$D700`, the hardware multiplier and
  divider at `$D768`, colour RAM and the CIAs) and the KERNAL window with
  the C64 jump table. The 28-bit address space and `MAP` banking are not
  modelled; the other I/O blocks are documented as areas that point to the
  MEGA65 Book.
- **Memory map and completion.** The memory map shows the I/O and KERNAL
  windows and the reserved areas; completion of register names (`KEY`,
  `VIC4_CTRLC`, `ADDRLSBTRIG`, `MULTINA0`) uses the MEGA65's chips.
- **Templates.** `MEGA65 BASIC 65 (hello)` and `MEGA65 machine code (45GS02
  hello)`, which writes its text into the screen through a 32-bit pointer
  (`LDQ`, `STQ`, `STA [zp],Z`) ([section 8.3](#83-templates)).

What is for the C64 only is off in a MEGA65 project as on the VIC-20
([section 8.8](#88-vic-20-projects)), and so are C, ca65 and TRSE: Prog8, MOSpeed, packing, cartridges,
Simons' BASIC and TSB, the guest languages, tunes, SID chips and tile
exports, the SID panel and SID tools, the graphics editors and the
Ultimate.

#### Debugging on the MEGA65

Debug (F5) starts xmega65 with its serial monitor (`-uartmon`) and drives
it as PageZero's debugger: the Registers panel shows PC, A, X, Y, Z, B,
the 16-bit SP and the flags (with E), the disassembly is 45GS02, and
memory, source lines, breakpoints in the gutter, Step Into (F11), Step
Over (F10), Continue, Pause and Run to Cursor work as for the C64. The
details and the protocol: [`docs/mega65-debug.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/mega65-debug.md).

- **One breakpoint.** Xemu's monitor has one breakpoint register, so one
  breakpoint (or one line with code at one address) is active at a time.
  Adding a second one is refused with a message in the Breakpoints tab;
  conditions and logpoints are refused too. An ignore count works.
- **Exact stops.** Xemu itself stops one instruction after a breakpoint.
  PageZero stops before it by putting a `BRA` on the breakpoint's first
  byte while the program runs, only after checking that the byte there
  is the program's, and puts the byte back at every stop and when
  debugging ends. Memory views show the program's byte. A breakpoint in
  code that is not part of the program (ROM, code copied elsewhere) stops
  one instruction late, at the real PC.
- **Step Over** runs a `JSR` or `BSR` with its subroutine; your breakpoint
  does not stop meanwhile, because the one breakpoint guards the return.
- **Not available:** Step Out, stepping by source lines (steps are by
  instructions), reset, raster and frame steps, BASIC line debugging,
  stopping on interrupts or BASIC errors, C variables, setting registers
  other than PC, the screen view, rewind, VIC lines and drive debugging.
  Each says so when used.
- **Onboarding.** A fresh Xemu setup first shows the MEGA65's onboarding
  utility, and the program starts only after it. PageZero cannot press its
  keys, so the status bar asks you to finish it once in Xemu's window
  (RETURN, then accept Xemu's request); later starts skip it. This applies
  only to a ROM you set, in your own Xemu settings: the Open-ROMs profile
  skips onboarding by itself.
- **Breakpoints before the start.** A breakpoint set before Xemu has
  loaded the program waits for the program's start (its `SYS` address)
  and is put in then. A breakpoint on the start's first instruction stops
  one instruction late (after it ran); any later one, including the
  instruction right after it, stops exactly.
- **macOS and Linux.** The monitor is a UNIX socket in a private temporary
  folder (only your user can open it); nothing listens on the network.
- **Windows.** Xemu can only open its monitor as a TCP port on every
  network interface there. The first Debug start of each run of the IDE therefore asks: "the
  MEGA65 debugger port is reachable from your local network while
  debugging; Windows Firewall may ask", with Continue and Cancel (Cancel
  is the default); after Continue it does not ask again until the IDE is
  restarted. PageZero picks a random free port, connects only from
  this computer and closes Xemu when debugging ends. Build and Run opens
  no port.
- **Lost connection.** If Xemu's monitor drops the connection, PageZero
  closes Xemu (memory may still hold the breakpoint's `BRA`) and says so.

### 8.12 Moving from C64 Studio or CBM prg Studio

`File > Import > Import from C64 Studio / CBM prg Studio...` (command
`file.importProject`; the submenu also holds the project package and Open .prg
as Project) turns a project of one of these IDEs into a PageZero project.
Pick the project file; a question then offers a new folder next to the
original's folder, named `<project>-pagezero` (Import here is the default;
Choose folder... opens the system dialog). An empty or new folder is used as
it is; a folder with files gets a subfolder named after the project. The new
project is opened, and a notice with the result has an Open report button
that shows `IMPORT.md`, which says what happened. The original files are not
changed.

What is read:

- **C64 Studio** (`.s64` solution, `.c64` project; the solution names the
  projects, a project names the files). A solution with several projects
  becomes one folder with a subfolder and a target per project. The main file
  of the project becomes the target, its assembler type is mapped (ACME and
  the C64 Studio assembler to `acme`, DASM, Kick Assembler and 64tass to their
  IDs; others to `auto` with a warning), the configurations become the
  profiles `debug` and `release` with their pre-defines (numbers only), the
  machine type becomes `machine`. Build events, tools and breakpoints are
  never imported: a project file cannot make PageZero run anything.
- **CBM prg Studio** (`.cbmprj`). The build list becomes the source list in
  the same order, the executable name the output. The assembler of CBM prg
  Studio has its own syntax, so the sources need porting; this is stated in
  the report.
- **BASIC files**: the macros inside strings (`{CLR}`, `{HOME}`, `{RVS ON}`,
  `{RED}`, `{3 DOWN}`, `{DOWN*3}`, `{65}` ...) become the escapes of the
  BASIC tokenizer (`{clr}`, `{home}`, `{rvon}`, `{red}`, `{3 down}`), capital
  letters become the lower case letters PageZero uses for the C64's normal
  letters, and a line that starts with `#` becomes a `;` comment. Unknown
  macros stay as they are and are counted in the report.
- **Graphics**: a C64 Studio charset or sprite project (version 2 layout)
  becomes a `.bin` (8 bytes per character, 64 per sprite) that the built-in
  editors open; colours, names and layers are lost. Maps, screens and the CBM
  prg Studio `.cst`, `.spt` and `.scr` files are copied as they are and listed
  in the report, so you can export them from the old IDE.

Absolute and Windows paths (`C:\dev\x.asm`) are shortened when they lie in
the folder the project recorded for itself, and refused otherwise; so are
paths with `..`. Files over 16 MB and project files over 4 MB are refused.
A file that lies behind a folder link pointing outside the project is skipped,
and the report names it. File names that are Windows device names (`CON`,
`NUL`, `COM1` and so on) are refused. If the import fails, the files and
folders it made are removed again.

### 8.13 Variables: the zero page and memory allocator (`vars.toml`)

A project that keeps its variables in `vars.toml` (next to `pagezero.toml`)
lets PageZero choose the addresses. You declare each variable by name, size
and kind; PageZero gives it an address, writes an include file for your
assembler (and a C header), and warns about clashes. The file holds names,
numbers and paths only; it never names a program. `Create vars.toml`
(`project.newVarsFile`, File menu and palette) writes a commented example.

```toml
keep_kernal = true            # default: cells the KERNAL uses are not given out
keep_basic  = false           # default: cells BASIC uses are free to use
ram_start = 0xC000            # the range "ram" variables are placed in
ram_end   = 0xC7FF
out = "build/gen/vars"        # base name of the include files (this is the default)
dialects = ["acme", "c"]      # default: taken from the project's targets
exclusive = ["menu", "game"]  # groups that never run together may share addresses

[[vars]]
name = "src"
type = "ptr"                  # byte, word, ptr, "array 16"; or size = 2
kind = "zp"                   # zp or ram (required)
group = "game"                # optional
address = 0xFB                # optional: a fixed address
```

- **Types.** `byte` is 1 byte, `word` and `ptr` are 2, `array N` (or
  `size = N`) is N bytes. A `word` or `ptr` in the zero page never straddles
  `$FF` and `$00`. Numbers may be written as TOML integers or as strings
  (`"$C000"`, `"0xC000"`, `"%1010"`). Names use letters, digits and `_`, may
  not start with a digit and may not be an instruction (or `a`, `x`, `y`).
- **Allocation.** Variables with a fixed `address` are placed first, then the
  others in the order of the file, each at the lowest free address, so the
  result depends on the file only. `$00` and `$01` are never given out. On a
  C64 the KERNAL cells (`$90-$FA`) are kept by default and the BASIC cells
  (`$03-$8F` and `$FF`) are free to use, which leaves `$02-$8F` and
  `$FB-$FF`; set `keep_basic = true` when the program calls BASIC and
  `keep_kernal = false` when it never uses the KERNAL or its interrupt.
  `$02` and `$FB-$FE` are free for programs. `zp_start` and `zp_end` narrow the
  zero page range. The descriptions of the cells are those of the memory
  documentation (section 13). On other machines only `$00` and `$01` are
  kept and an Info says so. `ram` variables go into `ram_start`-`ram_end`.
- **Groups.** Variables of groups named in `exclusive` may share addresses
  with variables of another group of the list (two game modes that never run
  at once, like overlays); all others never overlap. Names are global: a name
  can be used once over all groups, also in groups that are exclusive, because
  the include file holds one equate per name and no scope separates two groups.
  A module that replaces another one needs new names (`kernel_nv`, `render_nv`)
  or a shared variable that both use.
- **Include files.** Before every build PageZero writes the files again, but
  only when their text changed, so the incremental build is not disturbed.
  One assembler dialect gives `build/gen/vars.inc`; several give
  `vars.<dialect>.inc`; C gives `vars.h`. The dialects (`acme`, `64tass`,
  `kickass`, `ca65`, `dasm`, `c`) come from the targets, or from `dialects`.
  Assemblers get equates (`name = $FB`; KickAssembler `.label`, DASM `equ`).
  For C there are two forms. For **cc65** targets the header has
  `extern unsigned char name;` (the right type for `word`, `ptr` and arrays) and,
  for zero page variables, `#pragma zpsym ("name");`, so cc65 uses zero page
  addressing (a store is a two-byte instruction); a generated ca65 file
  (`vars.s`, `.exportzp _name = $FB`, `.export _name = $C000` for RAM) defines
  the symbols and the build adds it to the cc65 link. For **oscar64** and
  **llvm-mos** the header has `#define name_ADDR 0xFBu` and `#define name
  (*(volatile unsigned char *)name_ADDR)`: these compilers do not document a
  way to declare a zero page symbol from a header, so they reach the variable
  through its address. When a project has both kinds of C target the cc65
  files are `vars.cc65.h` and `vars.cc65.s`. The dialect names for `dialects`
  are `acme`, `64tass`, `kickass`, `ca65`, `dasm`, `c` and `cc65`.
  The path must stay inside the project. A file without the line
  `Generated by PageZero from vars.toml` is yours and is never overwritten; the
  build then stops with a problem. Generated files of a dialect you stopped
  using are removed; files without the marker are never touched.
- **Problems.** Mistakes appear in the Problems panel with file and line:
  unknown keys, bad values, duplicate names, a full zero page (with the free
  cells and the longest run), overlapping fixed addresses, a fixed address
  that the KERNAL or BASIC uses while the file keeps it (a warning with the
  description of the cell), and `$00`/`$01`. A file with mistakes stops the
  build; warnings do not.
- **Variables Map.** `View > Panels > Variables Map` (`view.varsMap`, also in
  the palette) shows the 256 zero page cells as a grid coloured by owner (the
  groups of your variables, the KERNAL, BASIC, free; shared cells are split),
  with the hover text of the cell (name, size, group, and what the memory
  documentation says), and the list of all variables with their addresses. A
  click on a variable selects it; a double click or Enter on the selected row
  opens its declaration in `vars.toml`. `Allocate Variables` (`project.allocateVars`) writes the include
  files now. An empty panel explains the file and offers `Create vars.toml`.

Not done: the allocator does not look for sources that use an allocated zero
page address as a literal number.

The grid has a legend under it: free cells, `$00/$01` (the processor port),
KERNAL, BASIC (when kept) and your variables.

### 8.14 IRQ loaders and trackmo builds (Spindle)

A trackmo is a demo in several parts that load from the disk while the
previous part keeps running. Spindle (lft, MIT licence) links the parts into
a `.d64` with an IRQ loader: the boot program loads the first part, and the
demo loads each next part with `jsr $0200` (the loader's resident page). Set
up the tool first: `Tools > Tools and Emulators…`, "Spindle (spin)" (Install
on Windows; on Linux the 3.1 archive has `spin` for x86_64 and i386 in
`prebuilt-binaries`, on macOS build it with `make` in `src`, which needs the
`xa` assembler; then Locate). The path is `tools.spindle` in your settings.

```toml
[[targets]]
name = "demo"
language = "disk"
loader = "spindle"
tracks = 40                   # 35 (default) or 40
parts = [
  { target = "intro" },       # loaded by the boot program, started at its load address
  { file = "data/music.sid", load = 0x1000, offset = 0x7e, with_previous = true },
  { target = "part2" },       # the first loader call of the demo
]
# optional: entry = 0x0810, resident_page = 0x02, buffer_page = 0x03,
# zero_page = 0xf4, squeeze = true, disk_name, disk_id
```

- A part is a `target` (any target that writes a `.prg`; it is built first and
  loaded at its own load address) or a `file` of the project. A file is loaded
  at `load` (0 or left out: the first two bytes of the file, as in a PRG),
  taking `length` bytes from `offset` (0: to the end).
- Parts are loaded in order. The first part is loaded by the boot program;
  every later part is one loader call. `with_previous = true` loads a part in
  the same call as the part before it (the first part cannot have it). The
  boot program jumps to `entry`, or to the load address of the first part.
- `resident_page` and `buffer_page` are pages (2 to 255, not `$D0-$DF`, not the
  boot program's `$08-$09`, different from each other), `zero_page` the start
  of the five zero page bytes the loader uses (2 to 251). Your code must keep
  the resident page and, between loader calls only, may use the others.
- The build writes the script to `build/<target>.spin` and runs `spin -v -o
  <temporary file> ... <script>` in the project folder, with project-relative
  paths; the disk replaces the output only when `spin` succeeded. What `spin`
  prints goes to the Output panel (at most 64 KB); its `spin: message` lines
  become errors in the Problems panel, and a file it cannot open is a link to
  that file. **Stop** ends it.
- Run starts the disk in VICE with true drive emulation on (`-drive8truedrive`);
  Spindle runs code on the drive's CPU, so it does not work without it.
  Options in your settings come after and win.
- A loader disk lists parts, not `programs` or `files`; it is a `.d64` only.
  Seek labels, directory art, several disk sides and the `pefchain` effect
  framework of Spindle are not exposed; use `spin` by hand for those.
- The template "Trackmo (multi-part demo)" is two tiny parts and this target.

Other loaders were researched (`docs/loaders.md`). Sparkle 3.4 (BSD-3-Clause)
has a command line but is not integrated yet; Krill's loader is a source
library you link into your program, with no command that makes a disk from a
list of parts. Verified on macOS (2026-12-16) with `spin` 3.1 built from the
official source (with xa 2.4.1) and VICE 3.10: the template builds a disk, a
bad file name gives `spin: fopen: ...` as parsed, and the disk boots in VICE
with true drive emulation and part 2 runs (tests gated by `PAGEZERO_TEST_SPIN`
and `PAGEZERO_VICE_TESTS=1`). Not tried: the Windows download, the Linux
binaries, data file parts in a real run, `tracks = 40`.

## 9. The window and the editor

The window is drawn by PageZero, so it looks the same on all three systems.
The one exception is the menu bar on a Mac, which is the system's.

- **Menu bar:** File, Edit, Selection, View, Go, Build, Debug, Git, Tools,
  Music, Help. Menu items that cannot run now are greyed out. Every item is a
  command that is also in the command palette, and shows the key of the
  keymap in use.
  - On Windows and Linux the bar is at the top of the window. A tap of Alt
    focuses it, and so does Alt+F10 (F10 in the JetBrains keymap). Arrows, Enter
    and Esc work. Esc returns the keyboard to what had it before (the editor,
    the Problems panel, a list). While a menu is open, pointing at another title
    opens its menu; the row under the pointer and the row chosen with the arrow
    keys are one highlight. A menu taller than the window scrolls (mouse wheel,
    or the arrow keys; small arrows show there is more).
  - On a Mac the menus are in the macOS menu bar at the top of the screen,
    with the keys drawn as ⌘, ⌥, ⇧ and ⌃. The window has no menu bar of its
    own. The **PageZero** menu has About PageZero, Settings… (Cmd+,),
    Services, Hide PageZero (Cmd+H), Hide Others, Show All and Quit PageZero
    (Cmd+Q); these are not repeated in File and Help. A **Window** menu
    before Help has Minimize (Cmd+M), Zoom, Toggle Full Screen (Ctrl+Cmd+F)
    and Bring All to Front. Help has the macOS search field, which finds menu
    items. The keyboard reaches the menu bar with macOS's own Ctrl+F2 (System
    Settings > Keyboard > Keyboard navigation); Focus Menu Bar is not used
    there. While a dialog of the window is open, the IDE's items are greyed
    out.
  - Quitting (Quit PageZero, Cmd+Q, Quit in the Dock, logging out or
    restarting the Mac) asks about unsaved files first, as File > Exit does
    on the other systems, and stops VICE. Cancel keeps PageZero open (a
    logout or restart is then cancelled).
- **Command palette:** it scrolls when it holds more entries than fit (the
  wheel, Up and Down) and a line under it counts them ("1-8 of 62"). It finds
  commands by their words and by keywords ("quit" finds Exit, "preferences"
  finds Settings), and it ignores Polish diacritics ("przelacz" finds
  "przełącz"). English words and titles also work in the Polish interface; there
  an English word matches at the start of a word ("build" lists Zbuduj first);
  there the Polish title ranks above its English one. A whole word or the start
  of a word ranks above letters taken from several words, and letters scattered
  inside words alone list nothing. A command whose title is, or starts with,
  what you typed ranks first. `run` lists Build and Run first and `debug` lists
  Start Debugging first; `search` (Polish `szukaj`) finds the Find commands. A
  word that names another menu (`git`, `file`, `edit`), or its first three or
  more letters, lists the commands of that menu right after the titles that
  start with it, and a whole word of a File or Edit command ranks right behind
  the first title start (`rec` finds Open Recent, `next` finds Find Next). A
  query of under three letters lifts no File or Edit word (Polish `w` lists
  Wytnij first). `d64` finds the disk image commands and `crt` finds Build and
  Run on Ultimate and Send to TeensyROM. A keyword hit ranks below a title hit,
  and a loose match does not come before a much better match of a greyed
  command.
- **Toolbar:** one row under the menu bar (on a Mac, where the menus are in
  the system's menu bar, the top row of the window). `View > Show Toolbar`
  hides it; the session remembers that. It has:
  - **Run**, **Debug** and **Build**, and **Stop** while a build, a start or
    a run is under way (Run, Debug and Build are dimmed meanwhile and without
    a project);
  - during a debug session the debug group instead (see "The debug group of
    the toolbar" in chapter 11), so there is one row of debug buttons; the
    toolbar then shows even when it is hidden;
  - at the right the **machine selector**: a dot for the emulator (grey: not
    running, green: running, orange: debugging, red: it failed or is not
    set), the project's machine (C64, VIC-20 with its expansion, Plus/4,
    C128, X16, MEGA65) and its emulator (VICE, x16emu, Xemu). A click opens a
    menu when the project has something to choose: the build target of a
    project with several targets (Automatic builds the target of the open
    file, as before), the **Machine** (C64, VIC-20, Plus/4, C128, X16,
    MEGA65), for a VIC-20 its **RAM expansion**, for a VICE machine the
    **video standard** (PAL or NTSC, a user setting for all projects), and for
    a C64 project whether the Run button runs in VICE or sends to the Ultimate;
    the last item opens `Tools > Tools and Emulators`. Without a project the
    click opens that window directly. The build target and Ultimate choices
    last until another project is opened. The same choices are commands in
    `Build > Machine` and in the command palette (`Machine: C64`, `RAM
    Expansion: +8k`, `Video Standard: NTSC`); they are greyed out, with the
    reason, while a build or a debug session runs. The video standard applies
    at the next start of the emulator.

    Machine and expansion are the project's, not a target's: the selector
    writes them into `pagezero.toml` (the `machine` and `expansion` keys),
    changing only those lines; comments, order and line ends stay. The next
    Run builds again, as the build cache knows the machine. The change is
    refused, with a message pointing to the file, while a build or debug
    session runs, while `pagezero.toml` is open in a tab (close it first),
    when the project would no longer be valid on the other machine (a tune
    or a cartridge needs a C64), or when the file sets the key in a form a
    minimal edit cannot handle (a multi-line or dotted value); edit the file
    by hand then. The tooltip of the selector says the machine, the emulator,
    its state and the target Run builds. REU, drive and cartridge options
    are not project or user settings of PageZero, so the selector has none.

  Hover a button for its command and the key of your keymap (Cmd on a Mac).
  In a narrow window the buttons show only their icons, then the selector
  only the machine, then only its dot.
- **Status bar:** three parts.
  - At the left the state, with an icon: Ready (or No project), Building
    with a turning circle (it turns only while work runs), Starting VICE,
    Running in VICE, Built in 180 ms, Build failed, the debugger's state
    (Running, Paused at $0803, Paused in drive 8 at $0501; Pause and a
    breakpoint both say Paused, Stop ends the session), Recording game
    test. Next to it the counts of errors and warnings; a click opens the
    Problems panel (so does a click on Build failed).
  - In the middle the latest message (what was saved, why something was
    refused, why the debugger stopped: "Reason: breakpoint src/main.asm:2",
    with no address, which the left part has), unless the left part says the
    same.
  - At the right the cursor's line and column (a click opens Go to Line),
    the line endings, the language (and the Vim mode), the memory the last
    build fills (`$0801–$08A0 · 160 B`; a click shows the memory map) and the
    Git branch of the folder (a click opens the Git panel). The branch is
    read from `.git/HEAD` without running Git, when the folder opens and
    when the window gets the focus.

  During a debug session the bar is tinted in the theme's debug colour. Parts
  that do something light up under the pointer; their tooltips name them and
  their key. In a narrow window the least important parts at the right are
  left out first.
- **Notifications** (toasts) appear at the bottom right, above the status bar,
  newest on top; at most three show at a time and the others wait. Each has an
  icon by kind (information, success, warning, error), one line (wrapped when
  long), sometimes a detail, up to two buttons and a close button (x). What
  becomes a notification:
  - a build with errors but no Problems panel to show them (**Show Problems**;
    a failed build normally opens the panel and puts the cursor on the first
    error, and then no notification repeats it); it closes when a build
    succeeds. A build that took longer than two seconds says it is done;
  - the emulator stopping unexpectedly, and a build that could not run
    (**Install or Locate...** when a tool is missing);
  - files an action wrote: graphics and tile exports, files exported from a
    disk image, a project pack, a listing or disassembly, a recorded game test,
    the coverage file (**Open Folder**, and **Open File** for text files);
  - Git fetch, pull, push and clone: done, or the error (**Open Git Panel**);
  - tool installs from Tools and Emulators: done, or the error (**Show
    Log**);
  - the hints of the next step (**Don't show again**).

  Short messages (saved, refused, the cursor's help) stay in the status bar.
  Information and success notifications close after five seconds, warnings after
  eight; errors and hints stay until closed. While the pointer is over the
  notifications or they have the keyboard, none closes. `View > Focus >
  Focus Notifications` gives them the keyboard: Tab and the arrow keys move between
  their buttons, Enter presses one, Esc closes the notification. With a dialog
  open, Focus Notifications says to close the dialog first. Toasts keep clear of
  dialogs: they are drawn above an open dialog and never hide its buttons, and
  the keyboard focus of a dialog never starts on a destructive button. The one
  exception is Replace in Files, whose red `Replace` button is the default
  because the replacement can be undone and a second question for every search
  would only slow you down. The text of a toast wraps in full, however long.
  `View > Focus > Dismiss Notifications` closes them all. The status bar leaves out a
  message a notification already shows.
- **Progress.** A build and an emulator start show a turning circle at the
  left of the status bar; a Git fetch, pull, push or clone, a tool install
  and the HVSC index show one in a part of their own, with the percentage when
  the size is known (downloads). Work that runs longer than two seconds also
  gets a notification with a progress bar (filled to the percentage, or a
  moving piece when the amount is not known) and **Cancel**. The notification
  closes when the work ends; closing it does not stop the work. Nothing turns
  while nothing runs.
- **Confirmations** (unsaved changes, delete, discard, replace in files, delete
  a branch or tag, drop a stash, ...) all look the same: a title, a sentence and
  buttons at the right. The button that loses work or data (Don't Save, Delete,
  Discard) is red and is never the default: Enter takes the default button
  (blue, with the focus ring), Esc cancels, Tab and the arrow keys move the
  focus; Tab reaches every button of the other dialogs too (New Project: Create
  and Cancel; Routines; the REL form; the tool dialogs; the step buttons of the
  Encyclopedia). The exception is Replace in Files: its Replace button stays red
  but is the default, so Enter replaces and Esc cancels. When a question closes,
  the keyboard goes back to the exact field that had it (the editor, a text
  field, a list), so you can keep typing. A question taller than the window
  scrolls inside a box that stays in the window: the wheel, Up, Down, PageUp
  and PageDown scroll it, and a line at the bottom says when more text is
  below. With choice rows only the wheel, PageUp and PageDown scroll it (Up
  and Down move the choice). The buttons stay in view.
- **Closing the window** with its close button (the red button on a Mac, the
  X on Windows and Linux, Alt+F4) asks about unsaved files the same way:
  Save, Don't Save or Cancel. Cancel keeps the window open; otherwise the
  session is saved, VICE is stopped and PageZero ends (on a Mac too).
- **Dropping files** from Finder, Explorer or a Linux file manager onto the
  window:
  - a `.sid` is added to the project's music, like `Music > Add Tune to Project`;
  - a text or source file opens in a tab, as with `File > Open` (also from
    outside the project; a disk image, `.prg` or graphics file opens in its
    own view);
  - a folder opens as the project, as with `File > Open Folder`, after the
    question about unsaved files; files dropped with it open once it is
    loaded;
  - a PNG, JPEG or GIF opens `Tools > Import Picture` with that file;
  - anything else is named in the status bar.

  Several files open one after another. One drop opens one folder (the
  first) and imports one picture; the status bar names what was skipped.
- **Palette:** one box with modes, picked by the first character you type.
  Nothing: project files (Ctrl/Cmd+P, `name:40` also goes to a line). `>`:
  commands with their shortcuts (Ctrl/Cmd+Shift+P). Each command has its
  category in front, dimmed (`View: Split Right`, `Debug: Step Over`), so
  similar commands can be told apart; the category takes part in the search,
  so `view split` finds it. A greyed command says why it cannot run. `@`: symbols of the project
  (Ctrl/Cmd+T; empty lists the symbols of the shown file, `@@` before the text
  keeps to that file). `:`: go to a line of the shown file (Go to Line key).
  `$`: go to an address (Go to Address key; bare digits are hex, `0xC000`,
  `%...`, `&H...` and labels also work). Each of these keys opens the palette with its
  prefix typed; the same key again closes it, another one switches the mode,
  and Backspace on the bare prefix returns to files. A line under the list shows
  the prefixes. With an empty text the last 20 commands and files you ran come
  first. A command that cannot run now is listed greyed below the ones that can,
  with its own reason at the right ("needs a running program", "no folder
  open", "nothing unsaved", "only one editor group"...). Enter on it, or a click
  on a greyed menu item, puts the reason in the status line. A text that starts
  with a prefix character but finds nothing in that mode is searched among the
  file names too, so `$boot.asm` still finds the file. At most 60 results are
  shown.
- **Explorer** (left, Ctrl/Cmd+B toggles it; in a window narrower than 720
  px it collapses by itself and returns when the window is wider, and the
  toggle shows it for the moment): the project tree, folders first,
  loaded when a folder opens. Arrow keys, Enter, Left and Right. The header
  has four icon buttons with tooltips: New File, New Folder, Collapse All and
  Refresh. A new name and a rename are typed in the tree itself (Enter
  accepts, Esc cancels; a refused name keeps the field open and says why).
  Right-click: new file, new folder, rename, duplicate (`name copy.ext`, for a
  folder with its contents), delete, reveal in Finder or Explorer, copy path,
  refresh. Renaming or moving a file or folder keeps the project together:
  the paths in `pagezero.toml`, in `vars.toml` and in the game tests follow
  the new name, and so do bookmarks, breakpoints, the local history of the file
  and the debug information of a running session. The status line says what
  was updated ("Updated 2 paths in pagezero.toml: ..."). A file that could not
  be updated is named, with what to do: a tab with unsaved changes (save or
  close it, then fix the paths in it by hand), a file that could not be
  written (the message gives the reason), or `vars.toml` or the `tests/`
  folder renamed (PageZero reads them from their fixed place only, so rename
  them back to use them again). When the local history of a file could not
  follow, its older versions stay under the old name until you rename the file
  back. Delete works like this:

  - Trash: the item goes to the trash where possible, otherwise after a
    confirmation. `Move to Trash, Don't Ask Again` skips the question from
    then on; `Ask again` turns it back on, and the same switch is the
    Settings row `Ask before moving to Trash`. A toast with `Undo` brings
    the item back (on macOS and Linux an item on another drive goes to that
    drive's own trash, `.Trashes/<uid>` or `.Trash-<uid>`; "the trash is not
    available" is asked only when no trash can be made there, and a
    permission error is shown as such), never over a file that is there now
    (on Windows it finds the item in your Recycle Bin folder on its drive; a
    network share has no Undo, and an item that is no longer in the bin is
    reported).
  - System warning: If you answer No to the system's own "delete
    permanently?" warning, nothing happens and nothing more is asked.
  - Unsaved tabs: If the file has unsaved edits in an open tab, the question
    says so and is asked even after "don't ask again"; the delete closes the
    tab, and `Undo` (or `Edit > Undo Delete`) reopens it with the unsaved
    text, still unsaved. Unsaved changes in picture, disk image and hex tabs
    are warned about too, but `Undo` cannot restore them: the question says
    they are lost. When the delete says that changes are lost, `Cancel` is
    the default button, so Enter does not confirm the loss.
  - Changes outside: A file that changes or disappears behind PageZero's back
    (a `git pull`, another editor) is handled as
    [section 9.6](#96-changes-made-outside-the-editor) says.
  - No Undo: Without an Undo (a network share, an item the Recycle Bin did
    not list, or an item the system deleted for good after its own warning)
    text edits are lost as well, and the status says "Deleted X, no Undo";
    when PageZero itself deletes for good, it says "deleted permanently".
  - Several rows: A selection of several explorer rows (Shift or Ctrl/Cmd
    click) is deleted together by `Delete` or the context menu: one question
    names the count and the first names, unsaved tabs of every item are
    warned about, and one `Undo` brings all of them back. A selection of two
    or more rows is always asked about, even after "don't ask again"; the
    context menu then says "Delete N items". If some items could not be
    deleted, the toast says how many went, how many failed and why the first
    one failed, and `Undo` still brings back the ones that went (on Windows
    it also says how many of them have no Undo).
  - Undo Delete list: `Edit > Undo Delete of…` lists the last ten deletes,
    newest first, with the folder after the name when the item was not in
    the project root ("main.asm (src/lib)"; none for a delete that took items
    from several folders), and undoes the one you pick, so
    a second delete does not lose the Undo of the first (the list lives in memory: after a restart an item
    is only in the OS trash, and you restore it from there). If `Undo` fails
    because a file of that name exists again, the entry stays in `Edit >
    Undo Delete`: rename the new file and try again.
  - Windows: On Windows an item that is too big for the bin, or on a drive
    without one, is never deleted for good unasked: you get the "delete
    permanently?" question, and a file that another program holds open says
    it is in use. Undo also reopens the tabs the delete closed (code,
    picture, disk image and hex tabs).
  - Project load errors: A project that fails to load because of a mistake
    in `pagezero.toml` shows a toast with `Open pagezero.toml`, which opens
    the file at the mistake (the line of the syntax error, or of the key
    that a validation message names) (other load errors, such as an
    unreadable folder, have no such button).

  The
  context menu of the root folder also has `Close Folder` (the same as
  `File > Close Folder` and the command palette): it asks about unsaved files,
  closes the tabs and the project, and leaves the IDE as at a first start with
  no folder; the next start does not reopen the folder, which stays in
  `File > Open Recent`. Nothing is deleted on disk. The
  separator can be dragged. Paths never leave the project folder. Drag
  files and folders of the tree onto a folder (or onto a file in it) to move
  them there; several selected rows move together. A move stays inside the
  project, never replaces an entry of the same name (it says so and leaves
  both), and the toast has `Move back`. Open tabs follow the moved files;
  `pagezero.toml` and the sources are not edited, so fix paths there yourself.
- **Tabs:** one per document, with a change marker, a close button, middle
  click to close, Ctrl+Tab to switch to the previously shown tab (a small list of the recent tabs shows while Ctrl is held; every press of Tab walks one tab further back however slowly you press, Ctrl+Shift+Tab walks forward; letting go of Ctrl or Enter keeps the tab, Escape goes back to where you started; the commands are `Next Recent Tab` and `Previous Recent Tab`). Ctrl+PageDown and Ctrl+PageUp (Cmd+Alt+] and Cmd+Alt+[ on a Mac) go to the next and previous tab in the order of the strip, wrapping round (`Next Tab`, `Previous Tab`). Closing a changed
  tab asks to save. Graphics editors are tabs as well. When the tabs of a
  group do not fit, the strip scrolls: turn the mouse wheel or swipe
  sideways over it, or click the `<` and `>` arrows at its ends; the tab you
  switch to or open is always scrolled into view.
- **Tab menu** (right-click a tab): Close, Close Others, Close to the Right,
  Close Saved (tabs with nothing to save, no question asked), Split Right, Split
  Down, Copy Path and Reveal in File Manager.
- **Split view:** up to four groups in a 2 by 2 grid (`View > Split Right`,
  `Split Down`, `Close Editor Group` (Alt+Shift+X, Cmd+Alt+X on a Mac), `Focus Group 1..4`). The same document may
  be in two groups with its own cursor.
- **Resizing panes:** drag the bar between the Explorer and the editors, between
  editor groups, or above the SID panel. Each bar also takes the keyboard (Tab
  to it): the arrows along its axis move it, Shift for a bigger step. Escape
  during a drag puts the size back.
- **Session:** open tabs, the split, the sidebar and the panel sizes are
  restored when you start again (missing files are skipped). So are the size
  and the position of the IDE window and whether it was maximised or full
  screen (a maximised window keeps the size and the place it goes back to,
  and opens on the monitor it was on). They are kept with your other user
  files in `session.json`, never in a project. The window comes back to its
  place only if that place is still mostly on a screen; when the monitor is
  gone or its resolution changed, the system places the window. It is
  always moved so its title bar is on screen. On Wayland only the size and
  the mode come back: there the system alone places windows. A
  `session.json` that cannot be read is moved aside, not overwritten: it is
  kept as `session-damaged.json` (then `session-damaged-2.json` up to
  `-5`, and the oldest is replaced after that), and a message says so.
- **Recent files and folders:** `File > Open Recent`, or `File > Open Recent...`
  (also "Open Recent" in the command palette): a filterable list of the recent
  folders and files in the palette box.
- **Go to File** (Ctrl+P, Cmd+P on a Mac): Enter opens the file; Ctrl+Enter (Cmd+Enter on a Mac) opens it to the side in a new editor group. The footer of the box shows the key. The session also remembers the Encyclopedia window and its entry.
- The file dialogs are the native ones of your system.

**The editor.**

- Piece-table buffer, unlimited undo, large files, line endings (LF, CRLF) kept
  as the file has them.
- Multiple cursors (Mod+D adds the next occurrence, Mod+Shift+L all
  occurrences, Alt+Up/Down add a cursor above or below, Esc goes back to
  one; with more than one the status bar says "3 cursors" and a click on it
  goes back to one), column selection, code folding (Mod+Shift+[ and ], Mod+K Mod+0 and
  Mod+K Mod+J for all), a minimap (`View > Show Minimap`), auto-indent.
  In assembly files a fold is a routine (a global label at the start of a line,
  up to the line before the next one, so its local labels stay inside), a
  `.proc`, `.scope`, `.block`, macro, `!zone` or `.if` block, a `{ }` block, or
  a run of deeper-indented lines. A label with nothing after it does not fold.
- **Sticky scroll** (`View > Editor > Sticky Scroll`, Settings > Editor, on by
  default): when the top of the view is inside a scope, the header lines of
  the scopes around it stay pinned at the top of the editor, outermost first,
  at most three, on a faint background with a line under them. A click on a
  pinned line puts the cursor on it and shows it. The scopes are the ones
  folding knows: in assembly a global label (up to the next global label;
  local and cheap labels are not scopes), `.proc`, `.block`, `.scope`,
  `.struct`, macros and `!zone`; in structured BASIC `sub`, `proc` and
  `function`; COMAL `PROC` and `FUNC`; Pascal and Rascal procedures and
  functions; Forth words; Logo `TO`; and functions, structs and classes of C
  style `{ }` code. Plain BASIC with line numbers has no scopes. Nothing is
  pinned while word wrap is on or when the editor is under 10 lines tall.
  The scopes are found again after an edit, in one pass over the text (files
  over 40000 lines have none).
- **Breadcrumbs** (`View > Editor > Show Breadcrumbs`, Settings > Editor, on
  by default): a thin bar above the text shows the file path relative to the
  project, folder by folder, then the scopes that hold the cursor. Click a
  segment to list its neighbours: the files and folders of that folder, or the
  scopes at that level. The list is the palette's: type to filter, Up and Down
  to move, Enter to open or jump, Escape to close; choosing a folder lists its
  contents. `Go > Focus Breadcrumbs` (`go.breadcrumbs`, no default key; bind
  one in `keymap.toml`) puts the keyboard on the bar: Left and Right move
  between segments, Enter or Down opens the list, Escape goes back to the
  text. In a narrow window the middle segments collapse into one "…" segment
  that lists what it hides, and the last segment is cut with an ellipsis.
  Screen readers get the bar and each segment by name.
- **Word wrap** (`View > Word Wrap`, Alt+Z; Cmd+Alt+Z on a Mac): long lines
  are shown on as many rows as they need instead of scrolling sideways. A
  line breaks after a space or a tab; a word wider than the view breaks
  anywhere. The rows after the first keep the indentation of the line (in
  BASIC also the line number), up to half the width. Each tab has its own
  setting and the session remembers it; a split view starts like the view it
  came from. New tabs follow `[editor] word_wrap` in `settings.toml`:
  `"text"` (the default) wraps plain text and Markdown files and not code,
  `"on"` wraps every file, `"off"` none. While wrapping:
  - Up and Down move by screen row, and so do Page Up and Page Down, the
    wheel, and Add Cursor Above and Below.
  - Home goes to the start of the row, a second Home to the first non-blank
    of the line (then its start); End goes to the end of the row, a second
    End to the end of the line (as in VS Code).
  - The line number, breakpoints, the lightbulb, the assembler columns and
    the fold marker are on the first row of a line; the change bar and the
    heat map cover all its rows. The fold "…" marker and the inlay hint come
    after the last row.
  - In Vim mode `j` and `k` still move by line, as in Vim; `gj` and `gk`
    move by screen row.
  - The minimap keeps one row per line.
- Without word wrap, long lines scroll sideways: swipe sideways on a
  trackpad, or hold Shift and turn the wheel. The cursor is always kept in
  view, with a few columns of margin (typing, arrows, Home and End, search,
  go to line, jump to an error). The line numbers and the other gutter
  columns stay in place. Dragging a selection past the left or right edge
  scrolls on as long as the pointer is held there (so does a drag past the
  top or bottom edge). Every split view has its
  own position, and a tab keeps it while you look at another tab. You can
  scroll as far right as the widest line seen so far (the lines on screen and
  the cursor's line); scroll down to bring a wider line into range. The first
  line and column of each tab are saved with the session and restored (kept
  within the file if it has become shorter).
- Syntax colouring for BASIC V2 and dialects, structured BASIC, assembler and
  Prog8. C is coloured too, and its meaning comes from clangd.
- **Hover** (rest the pointer on a word): for assembler, an opcode with its
  addressing modes, cycles and flags, and the row of the mode the operand on
  that line uses is marked with `>`; a number in hex, decimal and binary with
  the C64 memory at that address; for BASIC the keyword with its token,
  control codes and variables. **Completion** for assembler, BASIC and
  structured BASIC, and clangd for C; assembler and structured BASIC
  completion also offers the symbols of the files the file includes and of the
  rest of its program; Prog8 completion (and C completion without clangd) comes
  from the project index, with `block.` giving the members of a Prog8 block. **Go to definition** (F12) and **find references**
  (Shift+F12) work in the whole project for assembler, structured BASIC, C and
  Prog8 (see "Navigation" below); **Go to line** (Ctrl+G; Cmd+L on a Mac).
- **Inlay hints:** a dimmed text after the line: the address of a label
  (`$C000`), the value of a constant, `#define` or Prog8 `const`
  (`= $D020 · 53280`), the size of a data line (`3 bytes`), the BASIC name of a
  long variable (`score → SC`; in BASIC V2 a name with a keyword inside,
  such as `score`, shows how the C64 reads it: `score is tokenized as SC OR E`,
  next to the warning of the live diagnostics), and the colour a
  `POKE 53280,5` sets. Data lines show their size from the assembly, or counted
  from the line when there is none. They are
  worked out for the visible lines only. `View > Inlay Hints` turns them off
  (`inlay_hints` in `[editor]`).
- **Gutter:** line numbers, breakpoints (a dot; click it or press F9), the
  address, 6502 cycles (`4`, `4+`) and bytes of assembler lines ([section 10](#10-the-6502-panel-memory-map-and-gutter)),
  a heat bar after profiling ([section 12](#12-profiler-and-raster-timeline)), and git change markers: added,
  modified and deleted lines compared with HEAD, using your `git` program
  (`View > Show Git Changes in Gutter`). `Git > Compare with HEAD` opens a
  read-only HEAD version in a split to the right.
- **Context menu** (right-click, Ctrl+click on a Mac, Shift+F10; Cmd+Alt+K on a Mac): documentation
  of memory cells ([section 13](#13-documentation-of-every-memory-cell)), go to definition and references, editing
  commands, compare with HEAD.
- **Navigation** (Go menu):
  - **Go to Symbol in Project** (Ctrl+T, Cmd+T on a Mac) opens the palette in
    its `@` mode: the labels,
    constants, macros, functions, BASIC line numbers, C functions, `#define`s and
    Prog8 blocks and subs of the project, filtered as you type. With nothing
    after the `@` it lists the symbols of the shown file; start the text
    with a second `@` to keep to that file. The list is built in the background the first time
    you ask for it (never at startup), covers up to 5000 source files of at most
    512 KB each, and one file is read again when you save it.
  - **Go to Definition** (F12) looks in the file first, then in the files the
    file includes (`.include`, `!source`, `#import`, C `#include "..."`, Prog8
    `%import`, structured BASIC `include`), then in the rest of its program, then
    anywhere in the project; several answers open a list. Names are resolved
    inside the project folder only: an include that leaves it is ignored.
  - **Find References** (Shift+F12) searches the file and every file connected
    to it by includes, comments and strings left out, with the text of unsaved
    buffers; it stops at 2000 uses. The uses show in a References panel under
    the editor, grouped by file. A click selects a use; a double click or Enter
    jumps to it and the list stays, so Down and Enter visit the next one; Esc or the close button
    closes it. `Go > Next Reference` and `Previous Reference` (Alt+Shift+0 and Alt+Shift+9,
    Cmd+Alt on a Mac; also in the palette) do the same from the editor, wrapping round at the ends, and keep the
    keyboard in the editor.
  - **Rename Symbol** (F2 in the editor; Shift+F6 in the JetBrains keymap; also
    in the editor's context menu, the Edit menu and the command palette) renames
    a label, constant, macro or function in all the files of the program, in
    assembly and C files. F2 in the file tree still renames the file. It uses
    the same search as Find References, so comments and strings stay as they are
    (and so does a C `#include <name.h>`). Put the cursor on the name, press F2,
    and edit the name in the strip below the editor. PageZero checks the new
    name (letters, digits and underscores; not a mnemonic, register or keyword)
    and refuses a name that is already used in the program. It then says how
    many uses in how many files change and asks to confirm, with a scrollable
    list of the uses (file, line, and the line with the name marked; the first
    200, then "and K more"). Files open in the editor change as one undo step
    each and stay unsaved; the other files are written to disk (`Undo Last
    Replace or Rename in Files`, in the Edit menu, the palette and the toast,
    puts them and the buffers back in one step; a file edited since is left as
    it is). A file that changed since the search is skipped and counted in the
    message. Local labels (`.local`, `@local`, `_local`) are renamed in their
    routine only: the lines from the global label above to the next global
    label. Labels defined inside braces, `.proc`, `.scope`, `.block` or a macro
    are renamed inside that block of the file; a use as `scope.name` refuses the
    rename. Still refused, with a reason (use Replace in Files): a name defined
    more than once, a name used in dotted form (`name.field`), and C variables.
    On a Mac Rename Symbol is also Cmd+Alt+R (Cmd+Alt+V in the JetBrains keymap,
    where Cmd+Alt+R is Resume Program), so no Fn is needed. **BASIC variables**
    are renamed too (BASIC V2, Simons' BASIC, TSB, BASIC 3.5 and 7.0, X16 BASIC
    and BASIC 65). Put the cursor on a variable and press F2. The rename follows
    the ROM: a variable is told apart by its first two letters, its type suffix
    (`A`, `A$` and `A%` are three variables) and whether it is an array (`A(` is
    another variable than `A`), and keywords are found inside unspaced text
    (`FORI=1TO10` holds `I`; `TOTAL` is `TO` and `TAL`, so it is no variable
    name). Every use in every BASIC file of the project with the same dialect
    changes, the type suffix stays, and comments, `DATA`, strings, line numbers
    and `GOTO` targets are left alone. The confirmation says when other
    spellings of the same variable change too (`SC` and `SCARE` are one
    variable). A new name must be letters and digits, start with a letter, hold
    no keyword (`SCORE` holds `OR`) and not be the variable of another name in
    the project (same first two letters, suffix and array); `TI`, `TI$` and
    `ST` are the system's and are refused (in BASIC 3.5 and 7.0 also `DS` and
    `DS$`; in BASIC 65 also `DS`, `DS$`, `EL`, `ER` and `DT$`). One undo step puts
    everything back. In the X16 and BASIC 65 dialects the words of that BASIC
    count as keywords (`MODE` holds `MOD` on the X16), `$FF` and `%1010` are
    numbers and not variables, and a name next to `&` or `@`, or running on from
    a `$hex` number, is never changed (a rename that could touch it is refused
    with a reason). The X16 follows BASIC V2 (two significant letters). For
    BASIC 65 it is not certain how many letters count, so a variable is
    identified by its whole name, and the rename is refused when two names agree
    on their first two letters but differ after them (`SC` and `SCARE`), or when
    the new name would do so; use Replace in Files then. Files of another
    dialect are left alone. Other languages are not supported.
  - **Go to Address** (Ctrl+Shift+Y; Cmd+Alt+G on a Mac; Ctrl+Shift+G in the JetBrains keymap,
    since the VS Code keymap has the Git panel there) asks for an address in
    any notation the memory documentation reads (`$c000`, `49152`, `0xC000`, `%1100000000000000`,
    `&HC000`, `$c000+3`, a label) and jumps to the source line that produced it,
    from the address map of the last build (every language and assembler that
    writes one) or from the live zpasm assembly. The same input is read by the
    address prompts of the debugger and the memory view.
  - **Go to BASIC Line** (Ctrl+Shift+J; Cmd+Alt+J on a Mac) jumps to a line number in the shown
    BASIC file, or in the BASIC files of the project.
- **Find and replace** (below).
- **Tools menu:** graphics editors ([section 14](#14-graphics-editors)) and the programmer's tools ([section 14b](#14b-programmers-tools)).
- **Git menu and panel:** [section 9.1](#91-the-git-panel).
- **C64 font, PETSCII and formatting** (below).

**C64 font, PETSCII and formatting.**

- `View > Use C64-Style Font` draws the editor with a built-in 8 x 8 pixel
  font in the C64 style. It is drawn by PageZero from glyphs of its own, not
  from the Commodore character ROM, and is only loaded when you switch it on.
  Setting: `[editor] pixel_font = true`.
- `View > Show PETSCII in Strings as Characters` (on by default,
  `[editor] petscii_glyphs`) shows what a string holds as a C64 would: in BASIC
  and structured BASIC an escape such as `{clr}`, `{red}`, `{cbm-a}` or `{$93}`
  becomes one character cell (graphics as themselves, control codes reversed,
  as in quote mode). The arrow keys and Delete treat an escape as one
  character; the file keeps the text. `[editor] petscii_charset = "upper"`
  shows letters of strings as the C64's power-on set (capitals and graphics,
  as petcat reads them); the default `"lower"` keeps them as typed. In
  assembler files the same escapes are shown for 64tass, where you define them
  with `.edef`; the other assemblers have no escape, so nothing is shown.
- `Edit > C64 Keyboard (PETSCII Keys)` types PETSCII like the C64 keyboard:
  Ctrl+1..8 colours, Ctrl+9 and Ctrl+0 reverse on
  and off, Alt+1..8 the second
  row of colours, Alt+letter the Commodore graphic and Alt+Shift+letter the
  shifted graphic. While the mode is on in such a file and the editor has the
  keyboard, these keys win over the shortcuts of the window (Ctrl+1..4, the
  editor groups, and Alt+Shift+F, Format Document); use the menu for those.
  `Edit > Insert PETSCII Character...` opens a palette of
  every code; click one to type it. In BASIC the code is written as `{name}`.
  In assembler, 64tass gets `{name}`; ACME, ca65 and DASM get the string split
  around the number (`"a",$93,"b"`); KickAssembler's `.text` takes no list of
  values, so there the editor says so and the code is typed only outside a
  string.
- **Automatic line numbers (BASIC):** in a BASIC file (BASIC V2 and the
  dialects), Enter at the end of a numbered line starts the next line with
  the next number and a space (`10 print 1` then Enter gives `20 `), like the
  `AUTO` command of the extended BASICs. The step is `auto_number_step` in
  `[editor]` (10 by default, 1 to 1000). When the next number would reach the
  following line, the middle of the gap is used (`10` and `15` give `12`);
  without a free number the new line has none. Numbers stop at 63999. Enter on
  a line that holds only its number (`40 `) takes the number away and ends
  the run. Enter inside a line splits it as before. The number belongs to the
  same undo step as the line break. In Vim mode it works for Enter in insert
  mode and for `o` and `O`. `Edit > Auto Line Numbers (BASIC)` (also in the
  command palette) turns it on or off and keeps the choice in `auto_number`;
  it is on by default. To renumber a whole program use `:renumber` in Vim mode.
- `Edit > Format Document` (Alt+Shift+F) formats the shown file in one undo
  step. **Assembler:** labels stay in column 0, instructions and directives
  move to the mnemonic column, operands and `;` comments to their columns
  (`[format] asm_mnemonic = 8`, `asm_operand = 16`, `asm_comment = 32`). Text
  of operands and comments is never changed; comment-only lines, assignments,
  `*=` lines, block comments and lines it cannot read safely stay as they
  are. **Structured BASIC:** blocks (`if`/`elseif`/`else`/`end if`, `do`/`while`/`repeat`/`select case`/`proc`/`function`/
  `loop`/`wend`, `for`/`next`, `sub`/`end sub`) are indented (`[format]
  basic_indent = 2`), runs of blanks between tokens become one space and
  keywords get a case (`basic_keyword_case = "lower"`, `"upper"` or `"keep"`);
  strings, comments, REM, DATA and `asm` blocks are untouched. **BASIC V2
  (.bas):** the line number is followed by one space and trailing blanks go;
  nothing else changes, because in petcat text spaces, case and quotes become
  part of the program. Running the command twice gives the same text.
  Formatting on save is not offered.

**Find and replace in the editor.** Mod+F opens the find bar under the editors.
It starts with the selection (one line) or the word at the cursor, selects the
first match as you type, and shows the match count ("3 of 17", "17+" when there
are more than 10000). All matches on screen are highlighted, and the minimap
(if shown) gets a tick for every line with a match.

- **Next, previous:** Enter and Shift+Enter in the bar, F3 and Shift+F3 (also
  with the bar closed; Cmd+G and Cmd+Shift+G on a Mac). The search wraps round
  the end of the file and says so.
- **Options:** `Aa` match case, `W` whole word, `.*` regular expression, and
  `In selection` (see below). They are also commands (`Find: Match Case` and so
  on) in the palette. `Aa`, `W`, `.*` and Preserve case are remembered in
  `session.json`, and so are the last 20 search texts: Up in the find field
  recalls an older one, Down a newer one and then what you had typed.
- **Regular expressions** are Go's RE2 syntax, which has no backreferences and
  runs in linear time, so no pattern can hang the editor. `^` and `$` match at
  every line. In regular expression mode the replacement may use `$1`, `${1}`
  and `${name}` for groups, `$$` for a dollar sign and `\n`, `\t` and `\\`.
  In plain mode the replacement is literal. Whole word mode checks the ends
  of every match by hand, for plain text and regular expressions alike, with
  Unicode letters and digits (so `żółć` is a word): where a match begins or ends
  with a letter, digit or `_`, the next character outside it must not be one.
  A match that begins or ends with a symbol (`$d020`) needs no boundary there.
  If the first alternative of `foo|foobar` is refused as part of a longer word,
  the longest match at that place is tried. A search that keeps refusing
  matches (`a+` over a very long run of letters) stops after reading the text
  16 times over. The pattern is limited to 1000 bytes.
- **Replace:** Mod+H (Cmd+Alt+F on a Mac) adds the replace row. Enter in the
  replace field, or `Replace`, replaces the selected match and selects the next
  one (the first press only selects). `Replace All` replaces every match as one
  undo step. `Preserve case` (`Edit > Replace: Preserve Case`) makes the
  replacement follow what it replaces: `Color` becomes `Colour`, `COLOR`
  becomes `COLOUR`, `color` becomes `colour`; a mixed form such as `cOLor`
  takes the replacement as typed.
- **In selection:** with several lines selected when you open the bar, the
  search stays inside that part (the part follows your edits). The `In
  selection` button turns it on or off.
- **Cursors:** `All` or Alt+Enter in the bar (`Selection > Select All Matches`)
  puts a cursor on every match, so you can type over all of them.
- Esc closes the bar and removes the highlight. The find keys (Mod+F, Mod+H,
  F3, Shift+F3, Mod+Shift+F) work wherever the keyboard is, also in the find
  fields and in the results list, and they first close a menu, the command
  palette, a completion list or a hover that is open.

**Find in files.** Mod+Shift+F (`Edit > Find in Files`) opens the bar in files
mode: type a pattern, press Enter, and the matches of the project folder are
listed by file below it. Click a match, or move with Up and Down (press Down in
the field) and Enter, to open the file at it. The same options apply. A second
field filters file names: patterns separated by commas or semicolons,
`*.asm, *.inc` to search only those, `!build/**` or `!**/old` to leave places
out. `*` is any characters except `/`, `**` any characters including `/`, `?`
one character. A pattern without a slash is matched against the name at any
depth (`*.asm`), one with a slash against the path from the project folder
(`src/**/*.asm`); `\` is accepted for `/`, so Windows spellings work. Names are
compared without regard to case where the file system does. The search
runs in the background and the list is cut at 5000 matches. It skips `.git`
and other version-control folders, `node_modules`, the build output folder,
symbolic links (so nothing outside the project is read), binary files, files
over 2 MB, and the hidden `.name.pagezero-*` files that a save leaves after a
crash (the explorer and the file tools of the other panels skip them too); it
reads CRLF files as lines. A file open in the editor with unsaved changes is
searched as it is on screen, not as it was saved: its matches, their lines and
the counts are those of the editor. With the replace row
(`Edit > Replace in Files`, Mod+Shift+F then Mod+H, or Mod+Shift+R in the
JetBrains keymap) each match shows the line as it will be after `->`. `Replace
All...` asks first. Files open in the editor are changed in the editor (one undo
step each, not saved); the other files are rewritten on disk with their own
line endings. Replace in Files and Rename Symbol write like Save, so a hard
link, the owner and a symbolic link are kept, and Replace in Files leaves
read-only files alone and counts them; a single Replace (Mod+Enter on one
match) and Rename Symbol also leave a read-only file unchanged and say so on
the status line. The toast after `Replace All...` has an
`Undo` button, and the
command `Undo Last Replace or Rename in Files` (Edit menu, palette, and an
`Undo` button next to `Preserve case` in the bar) puts back, in one step, the files
rewritten on disk and the open buffers of that replacement; a file that changed
after the replacement is left as it is and counted. PageZero keeps up to 16 MB
of the old text for this; larger files are rewritten without a way back and
the toast says so. Files that mix line endings, and binary or
large files, are left alone and counted. To replace one match, select it in the
results list: its row shows `Replace` and `Skip` buttons (`Mod+Enter` replaces
too, the Down arrow skips), and the selected file row shows `Replace file`.
The match is checked against the file as it is now; one that changed is not
replaced. After a replacement the selection moves to the next match, and the
replacements made one by one are undone together by the same command. The search runs again by itself a
moment (about a quarter of a second) after you stop changing the pattern, an
option, the file filter or the replacement, so `Replace All...` is always
ready; changing only the replacement text never needs a new search.

**Vim mode.** The editor can work like Vim. PageZero has its own Vim
implementation, so no Neovim or other program runs in the background. The mode
is off by default. Turn it on or off in one of these ways:

- `Edit > Vim Mode`, or "Vim Mode" in the command palette.
- `vim = true` in the `[editor]` section of `settings.toml`.
- `:set vim` and `:set novim` on Vim's command line.

The first time you turn the mode on from the menu or the palette, a notice
says which keys moved (on Windows and Linux Vim takes Ctrl+letter, so the
IDE's commands use Ctrl+Shift+letter or Alt+letter) and offers "Show
shortcuts". It comes once.

The menu, the palette and `:set` write the choice to `settings.toml`. When
the mode is off, nothing of it is loaded.

- **Modes:** normal, insert, replace, visual, visual line, visual block,
  command line and operator-pending.
  - The status bar shows the mode (`NORMAL`, `-- INSERT --` ...), the keys of
    the command being typed, and `recording @q` while a macro is recorded.
  - The cursor is a block in normal and visual mode, a bar in insert mode, and
    an underline in replace and operator-pending mode.
- **Motions and text objects:**
  - `h j k l w b e W B E ge 0 ^ $ f t F T ; , % gg G { } ( ) H M L * # n N`
    and counts. With word wrap on, `gj` and `gk` move by screen row.
  - The operators `d c y > < = g~ gu gU g?`, and `.` to repeat. In
    assembler files `=` aligns the lines in the columns of Format Document.
  - The filter `!`, the formatters `gq` and `gw`, and `zf`:
    - `!{motion}` (also `!!`, `3!!`, and `!` on a visual selection) opens the
      command line as `:.,.+N!`; type a shell command and Enter. The lines
      go to the command on its stdin and are replaced by what it writes, as
      one undo step. `.` repeats the filter with the same command. The
      command runs with `sh -c` (`cmd /c` on Windows) in the folder of the
      file, for at most 10 seconds. It comes only from what you type, never
      from a project file. If it fails, times out, writes more than 4 MB or
      writes something that is not text (a NUL byte or invalid UTF-8), the
      lines stay as they are and the status bar says why. CRLF and lone CR
      in the output become line breaks of the buffer. An unescaped `!` in the
      command is the previous command (`\!` is a literal `!`); `%` and `#`
      are not expanded.
      The command runs in the background: the window stays usable and the
      status bar says it is running. `Esc` or `Ctrl-C` stops it. The result
      is applied when it ends, but only if the text has not changed since
      the command started (otherwise it is dropped, with a message). While a
      command runs, another `!` is refused.
    - `:{range}!cmd` is the same without the motion; `:!cmd` (no range) runs
      the command and shows what it writes.
    - `gq{motion}` (also `gqq`, `gqgq`, and `gq` on a selection) formats the
      lines to `textwidth` (`:set tw=72`; 0 means 79). Paragraphs end at
      blank lines; every line gets the indent of the first one; a comment
      leader (`;`, `;;`, `//`) stays in front of every line of its
      paragraph, and a change of leader starts a new paragraph. `joinspaces`
      is honoured. The cursor goes to the last formatted line. `gw` is the
      same and keeps the cursor on the same text.
    - `zf{motion}` (also on a selection) makes a fold of the lines and closes
      it; `zF` does it for `[count]` lines and `:{range}fold` for a range. It
      needs at least two lines. `zo zc za zR zM` work on it as on the other
      folds, `zd` deletes the fold at the cursor and `zE` deletes all folds
      made by hand. The folds made by hand live as long as the tab is open
      (they are not in the saved session).
  - The text objects `iw aw iW aW is as ip ap i" a" i' a' i` a` i( a( ib
    ab i[ a[ i{ a{ iB aB i< a< it at` (see below for `ib`).
- **Registers, macros, marks:**
  - Named, numbered, small-delete, last-inserted, last-command, black-hole and
    search registers.
  - `"+` and `"*` are the system clipboard; `set clipboard=unnamed` (or
    `unnamedplus`) makes every yank use it.
  - Macros `q` and `@`, marks `m`, `'` and `` ` `` (capital letters across
    files), the jump list (`Ctrl-O`, `Ctrl-I`), the change list (`g;`, `g,`).
  - `u`, `Ctrl-R` and `U` use the editor's undo, so a change made in Vim mode
    and one made with the mouse are in the same history. Undo also brings
    back the bookmarks, breakpoints and folds of the lines it restores.
  - `:m` moves the lines as one undo step, and their bookmarks, breakpoints
    and folds go with them. A fold that the move splits opens; Undo brings
    it back.
- **Search and substitute:**
  - `/`, `?`, `n`, `N`, `*` and `#` with search offsets, history,
    incremental search and highlighting.
  - `:s` and `:%s` with the flags `g c i I n e &`, and `:g` and `:v`.
  - The patterns are Vim's, translated to the editor's regular expressions
    (Go RE2, linear time). What RE2 cannot do (back references such as `\1` in
    a pattern, look-ahead and look-behind) gives a message that says so.
- **Command line:** ranges (`.`, `$`, `%`, `'<,'>`, marks, `/pattern/`,
  `+n`), history (Up, Down), Tab completion of commands and options, and
  `Ctrl-R` to insert a register. These commands work:
  - Editing: `:d :y :pu :m :t :co :j :> :< :norm :sort :retab :undo :redo
    :!`.
  - Folding: `:fold`.
  - Information: `:reg :marks :jumps :changes :set :let mapleader`. `:noh`
    clears the search highlight. `:print` (`:p`), `:number` (`:nu`) and `:#`
    show lines, with their numbers for the last two, and `:=` shows the
    number of lines (or of the line in the range). `:mark a` (also `:k a`)
    sets a mark and `:delm a` deletes one.
  - Registers and repeats: `:@ r` and `:* r` run register `r` as keys (`:@`
    alone uses the last one) and `:&` and `:&&` repeat the last `:s`.
  - Mappings: `:map`, `:noremap` and the `n v x o i c` variants, `:unmap`
    and `:mapclear`.
- **Ex commands of the IDE:**
  - Saving and closing:
    - `:w` saves.
    - `:w name` writes a copy and the tab keeps its own file; a file that
      exists needs `:w! name`. When `name` is the tab's own file (through a
      link or another spelling of the path), it is a plain save.
    - `:sav name` is Save As. `:up` saves when there are changes.
    - `:wq` and `:x` save and close the tab; `:wq!` and `:x!` skip the
      read-only question, as `:w!` does.
    - `:q` closes the tab, and refuses when there are unsaved changes (E37).
      `:q!` closes it and the changes are lost.
    - `:wa`, `:qa` and `:qa!` work on all tabs; `:qa!` keeps the dropped
      text of files in the local history. `:wqa` saves all, then
      closes all tabs.
  - Files and tabs:
    - `:e name` opens a file and `:e!` reloads the file from disk; edits it
      discards are kept in the local history.
    - `:enew` opens a new file.
    - `:bn`, `:bp`, `:bfirst` and `:blast` move between the tabs of the
      group. `:b N` and `:b name` pick one; `:ls` lists them; `:bd` closes
      one.
  - Split groups: `:sp`, `:vs`, `:new`, `:vnew`, `:only`, `:close`, and
    `Ctrl-W` with `w W h j k l s v c q o n`.
  - The IDE's actions:
    - `:build` (also `:make`), `:run` and `:debug`.
    - `:renumber [start [step]]` renumbers a BASIC file; the default is 10
      10.
    - `:dis $c000` (or a label) shows the address in the memory view of a
      debug session.
    - `:help` (and `K`) is the help of the word at the cursor. `gd` goes to
      the definition and `gr` lists the references.
    - `:set vim`, `:set novim` and `:set invvim` switch the Vim mode.
  - Every palette command is also `:name`, with its identifier from section
    19 (for example `:view.minimap`, `:git.compare`).
  - A relative file name is looked up in the project folder, and without a
    project next to the current file.
- **C64 objects:**
  - `il` and `al` are a BASIC line without and with its line number.
  - `ib` and `ab` are a block of data lines (`!byte`, `.byte`, `!text`,
    `.word`, BASIC `DATA` ...) around the cursor; `ab` adds the empty lines
    after it. In Vim `ib` means `i(`; in PageZero it is the data block, so use
    `i(` or `i)` for parentheses.
  - `]l` and `[l` go to the next and previous label.
  - `Ctrl-A` and `Ctrl-X` count `$hex`, `%bin`, `0x`, `0b` and decimal
    numbers up and down, and keep the number of digits.
- **With the rest of the IDE:**
  - Multiple cursors, folding (`zo zc za zR zM zv zf zF zd zE`), the split groups, the
    find bar and the completion popup work. In insert mode `Ctrl-N` and
    `Ctrl-P` move in the popup.
  - Visual block `I` and `A` type at every line.
  - `:set rnu` shows relative line numbers next to the address and cycles
    columns.
  - With the option `gfxhjkl` (on by default), `h j k l` also move in the
    graphics editors and in the memory view of the debugger:
    - character sheet: by one character or one row;
    - sprite list: by one sprite;
    - bitmap: the view by one character cell;
    - memory view: by one byte or one row of 16. Click the memory view
      first, so that it has the keyboard.
- **Options** (`:set`, `vim.toml`):
  - `ignorecase smartcase wrapscan incsearch hlsearch expandtab shiftround
    autoindent number relativenumber joinspaces gdefault tildeop startofline
    timeout gfxhjkl`.
  - `shiftwidth tabstop softtabstop timeoutlen clipboard iskeyword`.
  - Other Vim options give a message.

**Keys Vim takes from the IDE.** On a Mac the IDE's shortcuts are on Cmd, so
Vim takes nothing from them. On Windows and Linux, while an editor in Vim mode
has the keyboard:

- Ctrl+letter and `Ctrl+[ ] \ ^ _ @` are Vim's. For example, Ctrl+C is Esc,
  Ctrl+V starts visual block mode and Ctrl+R is redo.
- These keys stay the IDE's:
  - `Ctrl+S` (save) and `Ctrl+Space` (completion);
  - Ctrl with Alt, because Ctrl+Alt is AltGr on Windows and types Polish
    letters (the Linux keys of the window-manager commands, Ctrl+Alt+U and
    so on, are the one exception: Linux has no AltGr on Ctrl+Alt);
  - Ctrl with a digit, and the function keys (`Ctrl+Tab`, `Ctrl+F5`, F5,
    F9 ...).
- **Ctrl+Shift+letter runs the IDE command of Ctrl+letter.** This works
  without any setup. In the VS Code keymap:

| Without Vim | In Vim mode | Command | What Ctrl+letter does in Vim |
| --- | --- | --- | --- |
| Ctrl+C, Ctrl+V, Ctrl+X | Ctrl+Shift+C, V, X | Copy, Paste, Cut | Esc, visual block, subtract |
| Ctrl+A | Ctrl+Shift+A | Select All | add |
| Ctrl+W | Ctrl+Shift+W | Close Tab | window commands |
| Ctrl+H | Ctrl+Shift+H | Replace | (nothing) |

In Vim mode the menus and the palette show the key that works: Ctrl+Shift+letter,
Alt+letter (below), or the plain Ctrl+letter for a key you hand to the IDE
(`ide_keys`, below).

A Ctrl+Shift+letter that the keymap already binds keeps its own command. The
command of Ctrl+letter then gets **Alt+letter** in Vim mode (Alt+F for Find,
Alt+B, Alt+P, Alt+G ...). Vim does not use Alt, so no Vim key is lost. A letter
that already has its own Alt binding keeps it, and `"Alt+F" = ""` in
`keymap.toml` frees it; the command then gets **Alt+Shift+letter** (Undo is
on Alt+Shift+Z, because Alt+Z is Word Wrap). These keys always work and need no setup; macOS is
unchanged (the IDE uses Cmd there). They also work with `:name` (the
command's identifier) and the palette. With the VS Code keymap:

| Ctrl+letter | Lost command | Ctrl+Shift+letter keeps | Key in Vim mode | Also |
| --- | --- | --- | --- | --- |
| Ctrl+B | Toggle Explorer | Build | Alt+B | `:view.explorer` |
| Ctrl+D | Add Next Occurrence | Duplicate Line Down | Alt+D | `:edit.addNextOccurrence` |
| Ctrl+F | Find | Find in Files | Alt+F | `/` (Vim search), `:edit.find` |
| Ctrl+G | Go to Line | Toggle Git Panel | Alt+G | `:N` or `NG` (Vim), `:go.line` |
| Ctrl+N | New File | New Project | Alt+N | `:enew`, `File > New File` |
| Ctrl+O | Open File | Open Folder | Alt+O | `:file.open`, `File > Open File` |
| Ctrl+P | Go to File | Command Palette | Alt+P | `:go.quickOpen` |
| Ctrl+T | Go to Symbol in Project | Run Tests | Alt+T | `:go.symbol` |
| Ctrl+Z | Undo | Redo | Alt+Shift+Z (Alt+Z is Word Wrap) | `u` (Vim undo), `Edit > Undo` |

Go to Line is on Alt+G in Vim mode; `:42` and `42G` also jump to a line
(`G` alone goes to the last line).

With the JetBrains keymap, Ctrl+Shift+letter likewise runs the command of
Ctrl+letter (Copy, Paste, Cut, Go to Definition on Ctrl+Shift+B ...). These keys keep their own commands:

| Ctrl+letter | Lost command | Ctrl+Shift+letter keeps | Key in Vim mode | Also |
| --- | --- | --- | --- | --- |
| Ctrl+A | Select All | Command Palette | Alt+A | `ggVG`, `:edit.selectAll` |
| Ctrl+F | Find | Find in Files | Alt+F | `/`, `:edit.find` |
| Ctrl+G | Go to Line | Go to Address | Alt+G | `:N` or `NG` (Vim), `:go.line` |
| Ctrl+N | New File | Go to File | Alt+N | `:enew`, `File > New File` |
| Ctrl+R | Replace | Replace in Files | Alt+R | `:s`, `:edit.replace` |
| Ctrl+T | Go to Symbol in Project | Run Tests | Alt+T | `:go.symbol` |
| Ctrl+Z | Undo | Redo | Alt+Shift+Z | `u`, `Edit > Undo` |

In both keymaps:

- Split Right (Ctrl+\\) is `:vs` or `Ctrl-W v`.
- Fold All Comments (View > Editor, Ctrl+K then Ctrl+8; Cmd+K then Cmd+8 on a Mac) folds every run of comment lines; a collapsed fold shows how many lines it hides. Fold All and Unfold All (Ctrl+K chords) are in the View menu, or `zM` and
  `zR`.
- A Ctrl+Shift+letter with no command in either form goes to Vim as
  Ctrl+letter.

**Your keymap.toml always wins** ([section 19](#19-keyboard-shortcuts)):

- A Ctrl+Shift+letter you bind runs your command, also in Vim mode.
- A Ctrl+Shift+letter you free (`"Ctrl+Shift+W" = ""`) does no IDE command;
  it goes to Vim as Ctrl+letter.
- A Ctrl+letter you rebind is what Ctrl+Shift+letter runs in Vim mode.

For example, with the VS Code keymap:

```toml
[keys]
"Ctrl+Shift+F" = "edit.find"   # Find on Ctrl+Shift+F, also in Vim mode
"F2" = "edit.findInFiles"      # and Find in Files on F2
"Shift+F2" = "go.quickOpen"
```

**Handing Ctrl keys to the IDE.** If you prefer the IDE's Ctrl+P to Vim's
Ctrl-P, list the keys in `vim.toml`:

```toml
ide_keys = ["ctrl+p", "ctrl+f"]
```

- Each listed key runs the IDE command of that key, as without Vim, in every
  mode (insert, the command line and visual too). Vim loses that key; the
  rest of the Ctrl keys stay Vim's. The menus show the plain key.
- The key is `ctrl+` and a letter, in any case (`Ctrl+P`, `ctrl-p`). Anything
  else is a problem in the status bar and is skipped; at most 64 entries are
  read.
- It applies to the keys the IDE binds as a global shortcut. Copy, Paste,
  Undo and the other editor keys (Local) stay Vim's.
- The list is read with the rest of `vim.toml`, the first time the mode is on.
- Ctrl+Shift+letter and Alt+letter keep working.

You can also map a Vim key to a command in `vim.toml`:

```toml
nnoremap = ["<C-p> :go.quickOpen<CR>", "<C-b> :view.explorer<CR>"]
```

**`vim.toml`.** The configuration of the Vim mode is read the first time the
mode is turned on. PageZero uses the first file that exists:

1. `vim.toml` in the folder of `settings.toml` ([section 21](#21-where-files-live));
2. `~/.config/pagezero/vim.toml`, on every system.

```toml
leader = ","                      # what <Leader> stands for (default \)
set = ["ignorecase", "smartcase", "shiftwidth=4", "relativenumber"]
nnoremap = ["<Leader>b :build<CR>", "Y y$"]
inoremap = ["jk <Esc>"]
vimrc = "~/.vimrc"                # optional, read first; vim.toml wins
ide_keys = ["ctrl+p"]             # Ctrl keys Vim hands to the IDE (Windows, Linux)
```

- The mapping keys are `map`, `noremap`, `nmap`, `nnoremap`, `vmap`,
  `vnoremap`, `xmap`, `xnoremap`, `omap`, `onoremap`, `imap`, `inoremap`,
  `cmap` and `cnoremap`. Each is a list of `"lhs rhs"` in Vim's key notation
  (`<C-x>`, `<Leader>`, `<CR>`, `<Esc>`, `<Space>`, `<lt>`, `<Bar>`,
  `<Nop>`).
- From the `.vimrc`, only `set`, the map commands, `let mapleader` and
  `let maplocalleader` are read. Functions, `if`, autocommands, plugins and
  other Vimscript are skipped.
- Problems (an unknown option, a key PageZero does not know, a bad mapping)
  are shown in the status bar with the line or key where they are. The rest
  of the file still applies.

**Differences from Vim.**

- `ib` is the data block (see above).
- `\n` in a `:s` replacement breaks the line, as `\r` does.
- `:g` inside `:g`, and `:s///c` inside `:g`, are refused.
- `<buffer>` mappings apply to all files.
- `Ctrl+S` saves and `Ctrl+Space` completes even in Vim mode.
- `!` filters, `:r`, `:terminal`, folds by marker, spelling, Vimscript
  expressions (`\=`) and plugins are not supported.

### 9.1 The Git panel

![The Git panel showing the history](https://raw.githubusercontent.com/pstankiewicz/pagezero/main/docs/images/git.png)

`Git > Toggle Git Panel` (Ctrl+Shift+G; Cmd+9 on a Mac, where
Cmd+Shift+G is Find Previous) opens a panel under the editor with six tabs: **Changes**, **Branches**,
**Tags**, **Stash**, **Submodules** and **History**. It uses the `git`
program of `tools.git` (or `git` in PATH) and nothing else: there is no git
library in PageZero.

**Trusted folders only.** A repository can name programs in its own
configuration, so the panel runs git only in a folder you trust ([section 18](#18-trusted-folders)).
In another folder it says so and offers `Trust folder...`. Initialising and
cloning need no trust, since git reads no configuration of the folder for
them. Git never runs from a path named in a project file.

**Filters.** The views the panel and the editor gutter refresh by themselves
(status, diffs, history) switch off the filter drivers of the repository
(`filter.<name>.clean` and the like), because a configuration that came in an
archive could name a program there. Filters such as git-lfs are therefore not
applied in the status view: a file may show as changed that git itself would
call clean. Commands you start (stage, commit, pull, checkout, stash) keep the
filters.

In every list of the panel a click selects a row and a double click does what
Enter does (a branch is switched to at once, without a question, a commit is
shown, a stash shows its patch, a tag shows the tagged commit). A double click
on the header of a group of changed files does nothing; stage the group with
its button or Enter.

A right click on a row of Changes, Branches, Tags or Stash selects it and opens
a menu of what the row can do, with the same actions as the buttons and keys of
the tab; Shift+F10 (Cmd+Shift+F10 on a Mac) opens it under the selected row of
the focused list. Branches: Switch, New Branch from Here, Rename, Merge, Rebase,
History, Delete and Copy Name. Tags: Show Commit, Check Out, New Branch from
Here, Delete Tag and Copy Name. Stash: Show Patch, Apply,
Pop and Drop. Delete and Drop ask first, as the buttons do. Rename works on
a local branch, the current one too. New Branch from Here starts a branch at the
selected branch or tag: Enter creates it and switches to it, the Create only
button leaves you where you are. Check Out on a tag asks first: it leaves no
branch checked out (a detached HEAD), so new commits belong to no branch; to
get back, Switch to a branch. Git refuses when local changes would be lost. An item that cannot
run now is greyed, and a click on it says why in the status line (for example,
you cannot switch to the branch you are on). Escape closes the menu and the
keyboard returns to the list.

**Changes.** The files are grouped as Conflicts, Staged, Changes and Untracked.
Click the box at the left of a file, or press Space, to stage or unstage it; the
group button stages or unstages the group, `Git > Stage All Changes` everything.
Enter or a double click shows the diff of the file in a read-only tab, `O` opens the file and
compares it with HEAD, Delete discards the change of a file after a confirmation
(an untracked file is deleted; this cannot be undone, but a copy goes to the
local history when the file is 2 MB or smaller, and the question says when it
is not). Type a message at the
right and press `Commit`; `Amend` replaces the last commit (with an empty
message it keeps the old one). Tab goes from the list to the message box and on
to `Amend` (Space or Enter toggles it, or use `Git > Toggle Amend Last Commit`);
Shift+Tab goes back, and Escape in the box returns to the list and keeps the
text. On the other tabs Tab and Shift+Tab leave the list for the editor. When
nothing is staged but tracked files are changed, the button reads `Commit All`:
it stages the changes of the tracked files (not the untracked ones) and commits
them. Open files of the repository with unsaved changes are saved first, after
one question (`Save and Commit` is the default; `Commit Without Saving` commits
what is on disk). The header shows the branch, the upstream and how far ahead or
behind you are.

**Fetch, Pull, Push.** Pull is `git pull --ff-only` by default: it only moves
the branch forward and refuses when the histories diverged. Set `[git] pull =
"rebase"` or `"merge"` in `settings.toml` to join them. When a pull is refused
for that reason, or when the header says the branch is both ahead and behind,
the Changes tab shows `Merge` and `Rebase` buttons (the
failure toast has them too); they run `git pull --no-rebase` and `git pull
--rebase` once. If that stops on conflicts, the status says how many files
conflict, the Conflicts group lists them, and `Continue` or `Abort` finish
the merge or rebase after you resolved the files and staged them. Push sends the
current branch; a branch without an upstream is pushed to `origin` (or the
only remote) and set to track it. When the remote refuses a push because it has
commits your branch lacks, the message says so and the same `Merge` and
`Rebase` buttons (and toast actions) appear; join the branches, then push
again. PageZero never forces a push. A running network operation shows a
`Cancel` button and stops by itself after two minutes.

**Branches.** The list shows local branches, then remote ones. Enter or
`Switch` (or a double click) checks one out without a question, and git
refuses by itself when local changes would be overwritten (a remote branch
gets a tracking local branch);
`New branch...` asks for a name; `Delete...` asks, and asks again when the
branch is not merged. Names starting with `-` are refused. `Delete...` is
greyed out for the current branch and for remote branches.

**History** is a split view. The commits of the current branch are at the
left (100 at a time, `More` for the next ones). The middle column lists the
files of the selected commit, with `Description and files` first (the message
and the stat); the right column shows the diff of the selected file, coloured
by added and removed lines. Click a file, or press Tab to step through the
entries; the mouse wheel scrolls the column under the pointer, and Shift with
the wheel (or a sideways wheel) scrolls the diff column to the side. `Open file diff`
(or `O`) opens what the right column shows in a tab, and Enter or `Show
commit` opens the whole commit (message and diff) in a tab. The files of a
commit are cut at 300 files and 4000 lines per file. On the Branches tab, `History` shows the commits of the chosen branch
instead (`Current branch` goes back).

**Cherry-pick and revert.** On the History tab, pick a commit and press
`Cherry-pick...` to apply its change to the current branch as a new commit.
This works while the history shows another branch (a commit already on the
current branch has nothing to pick). `Revert...` makes a new commit that
undoes the picked commit of the current branch; for a merge commit it undoes
the merge relative to its first parent. Both ask first and rewrite nothing:
the history only grows. A conflict leaves the cherry-pick or revert in
progress (see below).

**Commit with the keyboard.** Ctrl/Cmd+Enter in the commit message box
commits; Ctrl/Cmd+Shift+Enter (or the `Commit and Push` button) commits and
pushes in one step. `Git > Commit...` (Alt+Shift+C; Cmd+Alt+C on a Mac) goes to the
message box, or commits when a message is typed; `Stage All Changes` is
Alt+Shift+A (Cmd+Alt+A) `Push` Alt+Shift+P (Cmd+Alt+P), `Fetch` Alt+Shift+, (Cmd+Alt+,) and `Pull` Alt+Shift+; (Cmd+Alt+;). When files of the repository have unsaved changes the
commit asks first (`Save and Commit` is the default), also when they are the
only change. After a commit that leaves the branch ahead of its upstream a toast
offers `Push`, and the branch line of the panel shows the new ahead and behind
counts.

**Hunks and lines.** A diff opened from the Changes tab is a normal tab with
red and green marks in the gutter. With the cursor in a hunk, `Git > Stage
Hunk or Selected Lines`, `Unstage Hunk or Selected Lines` or `Discard Hunk or
Selected Lines` (commands `git.stageHunk`, `git.unstageHunk`,
`git.discardHunk`) act on that hunk. With a selection they act only on the
selected changed lines. Discard asks first.

**Merge and rebase a branch.** On the Branches tab, `Merge...` merges the
chosen branch into the current one, and `Rebase...` replays the commits of the
current branch on top of the chosen one. Both ask first. Rebasing a branch that
was pushed already means the next push needs a force, which PageZero never
does. A conflict leaves the merge or rebase in progress (see below).

**Tags.** The Tags tab lists tags. Create a lightweight tag or an annotated one
(with a message), delete a tag (after a confirmation), or push all tags to the
remote.

**Stash.** The Stash tab lists stashes. `Stash...` puts the changes away with a
message (untracked files too, if you choose), then apply, pop or drop one
(drop asks first; apply and pop read the state of the working tree again and
ask first when it has changes, and the default answer is Cancel; the question
says when the stash holds untracked files). Pop deletes the stash after it
applied it. When an untracked file of the stash exists in the tree already,
nothing is started: the panel names the files, and you move or delete them
first; a file where the stash needs a folder counts too. When the stash holds
more untracked files than can be checked (5000 names, or names that do not fit
the 256 KB read), the panel says so and asks before it applies; the default
is Cancel. If git still refuses, the panel names the files in the way and says
that the tracked part of the stash may be applied already; the stash is kept.
When the stash merges with conflicts, the panel says it was applied with
conflicts and names the files; resolve them in the Conflicts group, the stash
is kept (also after Pop), and you drop it when you are done.
The patch of a stash shows its untracked files too. `Stash now` puts the
changes of the tracked files away at once under the message `WIP`.

**Submodules.** The Submodules tab lists the submodules of the repository, with
nested ones, each as `ok`, `not checked out`, `other commit` or `conflict`.
`Update` runs `git submodule update --init` and `Update all levels` adds
`--recursive`; `Git > Update Submodules (All Levels)` is the same. The
addresses come from `.gitmodules` and git's own protocol rules apply:
`ext::` addresses are always refused, and `file://` follows git's default
(`protocol.file.allow`), so PageZero never loosens it. After a fresh clone of
a project with submodules, run the update once. Enter or a double click on a
row asks first, naming how many submodules it will update, because the
update can clone over the network; the default answer is Cancel. Git
refuses a submodule with uncommitted changes, and a local commit on a detached
HEAD of a submodule stays only in its reflog after the update.

`Add...` asks for an address and a folder inside the project, then asks to
confirm. Allowed addresses are `https://`, `ssh://`, `git@host:path` and
`file:///local/path`; plain `http://`, `git://`, local paths without
`file://`, addresses with a password and `transport::` addresses are refused,
and so is a folder that goes out of the repository or through a link. For a
`file://` address you typed, PageZero allows git's file transport for that one
command only. The new submodule and `.gitmodules` are staged, ready to
commit. `Remove...` (after a confirmation) runs `git submodule deinit`,
`git rm` and deletes the copy of the submodule's repository under
`.git/modules`; unpushed work inside it is lost. Only submodules of this
repository can be removed, not nested ones.

**Merge and rebase in progress.** After a pull with conflicts the panel lists
the files under Conflicts and shows `merge in progress` or `rebase in
progress` (likewise `cherry-pick in progress` and `revert in progress`). Edit
the files, stage them (Space), then `Git > Continue Git Operation`, or
`Git > Abort Git Operation` (after a confirmation) to go back. The question
names how many files with resolved or staged changes the abort resets, and,
for a rebase, how many commits already replayed it drops (their conflict
resolutions stay only in the reflog); a copy of each file that differs from
HEAD is kept first in the local history (binary files too; the first 500
files; a file over 2 MB is not copied, and nothing is copied when the history
is off, which the question says). Both commands are found in the palette by
merge, rebase, cherry-pick or revert.

**Conflict markers in the editor.** In a file with `<<<<<<<`, `=======` and
`>>>>>>>` markers (a `|||||||` base part of the diff3 style is dropped) the
`<<<<<<<` line shows the chips `Accept Current`, `Accept Incoming` and `Accept
Both`; a click replaces the block with that side (one undo step). The status bar
counts the conflicts (a click goes to the next one). `Git > Next Merge Conflict`
and `Previous Merge Conflict` (Alt+Shift+8 and Alt+Shift+7, Cmd+Alt on a Mac)
move the cursor from block to block and wrap around; `Accept Current Change`,
`Accept Incoming Change` and `Accept Both Changes` work on the block at the
cursor. They are also in the command palette.

**No repository.** In a folder that is not a repository the panel offers
`Initialize repository` (it also writes a default `.gitignore` when there is
none) and `Clone...`: type an address (`https://`, `ssh://`, `git@host:path`,
`file://` or a local path), choose the folder to clone into, and the clone
opens as the project. Every new project already has a `.gitignore` with the
`build/` folder, OS junk and editor temporary files, and the line
`.*.pagezero-*` for the hidden files a crashed save can leave. A project made
before that can add the line to its own `.gitignore`; PageZero does not edit
your files.

**Passwords.** PageZero never asks for or stores a password. Git runs without
a terminal and with `GIT_TERMINAL_PROMPT=0`, so when it needs a login it
fails at once with its own message and the panel adds a hint. To make it work:

- HTTPS: install a credential helper, for example Git Credential Manager
  (included with Git for Windows), `git config --global credential.helper
  osxkeychain` on a Mac, or `libsecret` / `cache` on Linux; or sign in with
  the GitHub CLI (`gh auth login`, `gh auth setup-git`). Do one `git fetch`
  in a terminal once so that the helper stores the login.
- SSH: use a key without a passphrase, or load it into `ssh-agent` (or the
  macOS keychain with `ssh-add --apple-use-keychain`) first. Add the host
  once in a terminal (`ssh -T git@github.com`) so that its host key is known.
  Without it git fails with `Host key verification failed` and the panel says
  how to add the host: connect once from a terminal and accept the key, or run
  `ssh-keyscan -H host >> ~/.ssh/known_hosts` (on Windows the file is
  `%USERPROFILE%\.ssh\known_hosts`). Check the fingerprint with the owner of
  the host first.

**Visual diff of graphics and music files.** When the file of a diff is a
graphics or music file PageZero can read (sprites `.spd` and raw sprite
`.bin`, charsets `.64c` and raw `.bin`, bitmaps `.koa` `.kla` `.art` `.hpi`
`.ocp` and raw `.bin`, FLI and NUFLI files, CharPad `.ctm`, Petmate
`.petmate` and `.sid`), the diff tab shows the two versions as pictures
instead of the text. It works wherever the panel shows a diff: a file of
Changes (the work tree against the index, or the index against HEAD), a file
of a commit in History (against its first parent), and `Git > Compare with
HEAD` of an open asset (the work tree against HEAD). The old and the new
version are read from git in the background, so the text diff shows for a
moment and the pictures replace it.

- Wide window: `Old`, `New` and `Changes` side by side, each scaled to fit
  (a whole number of times when it is 1 or more). Narrow window (under about
  560 dp): one picture at a time with a switch above it.
- `Changes` shows the new version with the changes marked in the theme's
  "changed" colour: for sprites the changed pixels and a frame round each
  changed sprite, for charsets a frame round each changed character, for
  bitmaps and FLI the changed 8x8 cells, for maps the changed map cells. A
  bitmap cell whose pixels are the same but whose colour RAM or screen RAM
  changed has a frame in the "info" colour. For a file that was added or
  deleted the picture is shown alone.
- The line above the pictures sums up what changed, for example `12
  characters changed, 3 sprites changed, map: 41 cells`, and says if the
  colours or the mode changed.
- A `.sid` file shows the header fields of both versions side by side (name,
  author, released, format, load, init and play addresses, songs, speed bits,
  SID model), the size of the program and how many of its bytes differ.
- `Git > Toggle Visual Diff of Asset` (`git.toggleVisualDiff`, also the
  `Text diff` button) switches between the pictures and the text diff.
  `Next Change in Asset Diff` and `Previous Change in Asset Diff`
  (`git.nextAssetChange`, `git.prevAssetChange`, also the buttons and the
  arrow keys when the pictures have the keyboard) select the next or the
  previous change; it is framed in the `Changes` picture and named in the
  status line. They have no default keys; bind them in the keymap if you use
  them often.

When a version cannot be shown (the file type has no reader, a raw `.bin`
file could be several kinds, a reader refuses the bytes, the two versions are
not the same kind, a file is over 512 KB, or git cannot give the file), the
text diff stays and the status line says which version and why. Text screens
of a Petmate project are shown as colour blocks, because the character font
comes from the user's VICE; only the first screen of a project is compared.
A map of more than 1024 pixels in a direction shows its top left part, with
a note, but the counts cover the whole map. Only the pair of pictures of the
shown diff is kept; closing the tab releases it. Tried with synthetic files
only; not tried with large real assets.

Other limits: file names with a backslash, a control character or `.`/`..`
elements cannot be staged from the panel (on Windows also a colon); the list
of changes is cut at 5000 files; a diff is cut at 2 MB.

### 9.2 Snippets

A snippet is a piece of text with a prefix. Type the prefix in the editor
and take the snippet from the completion list (Tab or Enter), or run
`Edit > Insert Snippet…` and choose one. The completion list marks snippets
with `snippet:`, the name and a one-line preview of the body. The snippets of
the file's language are offered; the list ends with the way to add your own.
The list scrolls (the wheel, Up and Down) when it holds more entries than fit,
and a line under it counts them, for example "1-8 of 62".

**Filling it in.** The first tab stop is selected. `Tab` goes to the next stop
and `Shift+Tab` to the previous one. A number that occurs more than once
(a mirror) is edited together: typing in one place types in all of them. The
last stop (`$0`, or the end of the snippet) ends the mode, so does `Esc`, a
click or a move outside the snippet text, and undo. Insertion is one undo step.
The lines after the first get the indentation of the line where you inserted
the snippet, and a file with CRLF line ends stays CRLF. In Vim mode a snippet
is inserted in insert mode, and `Tab` moves between the stops. On a stop with
choices, `Up` and `Down` change the choice.

**Your snippets.** `Edit > Edit Snippets…` opens your file for the language of
the shown file (and makes it, with a commented example, when it does not
exist). The files are TOML:

```toml
[[snippet]]
prefix = "loop"                  # one word
name = "Counted loop"            # optional
description = "Runs N times"     # optional
body = """
ldx #${1:0}
${2:loop}
    $0
    inx
    cpx #${3:8}
    bne ${2:loop}"""
```

- Where: `snippets/<language>.toml` in PageZero's folder (section 21) and in the
  project's `.pagezero/snippets/` folder. `<language>` is the language id of the
  file, such as `asm`, `basic`, `c`, `prog8`; `all.toml` is for every language.
  Saving a snippet file loads it again. Project snippets are only text, so
  they need no trust.
- Order: built-in snippets, then yours, then the project's; the same prefix in
  a later one replaces the earlier. PageZero has a few built in for assembly
  (`loop`, `irq`) and BASIC (`for`).
- Body: `$1` or `${1}` a tab stop, `${1:text}` with a default text, `${1|a,b,c|}`
  with choices (the first is inserted), `$0` the final cursor. A bare `$n` is a
  tab stop only when exactly one digit follows the dollar sign and no hex digit
  comes after it: `$1`, `$0`, `$1,x` are stops, while `$0400`, `$20`, `$1A` and
  `$D020` are plain text, so C64 hex needs no escape. The braced forms work for
  every number, so use them for stops 10 and above (`${12}`). `$$` is a literal
  dollar sign, and `\$`, `\\` and `\}` also work, as in VS Code. `body` may also be
  a list of lines.
- Limits: a file up to 256 KB and 500 snippets, a body up to 16 KB, 64 files
  per folder. A mistake in a file (bad TOML, a bad body) is listed in the
  Problems panel with the file and the line, the other snippets still load.
- Not supported: variables such as `$TM_FILENAME`, tab stops inside a default text.

### 9.3 Bookmarks

A bookmark marks a line you want to come back to. It can have a name.

**Commands.** `Edit > Toggle Bookmark` (Alt+Shift+H, Cmd+Alt+Shift+H on a Mac)
marks the cursor's line or takes the mark away. `Edit > Name Bookmark…` asks for
a name in the strip above the editor and makes the bookmark, or renames the one
on the line. `Go > Next Bookmark` and `Previous Bookmark` (Alt+Shift+] and
Alt+Shift+[, Cmd+Alt+Shift+] and [ on a Mac) jump through the bookmarks of all
files, in the order of file path and line, and go round at the ends.
`View > Panels > Bookmarks` shows the list. `Edit > Clear Bookmarks` removes all
of them; a toast offers Undo. Name, Clear and the list have no key. The keys are
the same in the Default, VS Code and JetBrains keymaps, and the Vim mode leaves
them alone (Vim marks stay Vim's). All six commands are in the command palette,
and a right click in the gutter has Toggle Bookmark and Name Bookmark.

**In the editor.** A bookmarked line shows a bookmark icon in a gutter column
between the breakpoint and lightbulb columns and the line numbers; a click on
the column toggles the bookmark. The minimap shows a bar in the colour of the
theme's bookmark token.

**The list.** It shows the file and line, the name and the text of the line.
A click selects a row, Enter or a double click goes there and keeps the list
open, Delete removes the bookmark (a toast offers Undo), F2 or the pencil
button renames it, Esc closes the list. In a narrow window the list shows the
name, or the line text when there is no name. With no bookmarks the list says
how to add one and names the key.

**Moving with the text.** A bookmark follows its line when lines are inserted
or deleted above it, as breakpoints do. When an edit deletes the line, the
bookmark goes and the status line says so. Undo of that edit (also of a
multi-place edit, a reload from disk and Vim `dd`) puts it back on its line
with its name, and Redo takes it away again; breakpoints (with their
condition, counts, log message and enabled state) and folds come back the
same way. Lines moved with Vim's `:m` take their bookmarks, breakpoints and
folds along, and Undo moves them back. When
the file is renamed or moved in the explorer, its bookmarks go with it.

**Kept per project.** The bookmarks of a project are saved in PageZero's
session file (in your PageZero folder, not in the project and never in
`pagezero.toml`), with the other state of the project, and come back when you
open it. At most 500 are kept; a damaged entry, a path that leaves the project
folder and an absolute path are dropped when the file is read. A file outside
the project, or any file when no folder is open, can be bookmarked too, for the
session only.

**Result panels share one area.** Find in Files, References, Bookmarks and
Local History open in one area below the editor instead of stacking. With two
or more of them open, a row of tabs sits on top: one tab per panel, each with
its own close button (X, tooltip "Close"); the active tab fills the area.
Opening another result panel, by its menu entry, key or palette command, adds
its tab and shows it; running the command of a panel that is already open
brings its tab to the front, and so does stepping to the next or previous
reference or match. Click a tab to show it. With the keyboard in the
area, the keys of `Next Tab` and `Previous Tab` (Ctrl+PageDown and Ctrl+PageUp,
Cmd+Alt+] and Cmd+Alt+[ on a Mac), which step through the editor tabs elsewhere,
move to the next and previous result tab. Escape closes the
shown panel and gives the keyboard back to the editor, as before. With only one
result panel open there is no tab row and the panel keeps its own close button.
The editors keep their minimum height. The Problems panel keeps its own place
at the bottom: a build opens and closes it on its own, which would otherwise
switch away from search results. Which panels were open is not kept across
restarts.

### 9.4 Local history

`File > Local History…` (command `file.localHistory`, also in the right-click
menu of a tab and in the command palette) opens a panel under the editor with
the older versions of the shown file. It works without Git and without a
project.

**When a version is kept.** PageZero keeps the text a file had before it changes
it: on every save (and Save As over an existing file), and before Replace in
Files, Rename Symbol, a Git discard (`Discard` in the Changes tab), the Abort of
a merge, rebase, cherry-pick or revert, and a Restore from the history itself. A
save of text that equals the newest version adds nothing. A text version is not
kept for a file with a zero byte in the first 8 KB (a binary file gets a safety
copy, see below) or a file over 2 MB. This is not the same test as the read-only
one in section 9.6: a file with a zero byte only later than 8 KB is read-only,
but its versions are kept. The copies are written in the background, so saving
never waits for them. A save keeps the text that was on disk, so the version you
are editing now is not in the list until the next change.

**Binary safety copies.** A file that is not text (a zero byte in the first
8 KB) is still copied, as a version marked binary, in these cases: right
before a text save replaces a file that turned binary (`Overwrite` in
[section 9.6](#96-changes-made-outside-the-editor)), before Save As, `:w! name`,
`:saveas!` and Replace in Files write over a binary file, before the first
write of a `!binary` range tab, before a Git discard (`Discard` in the Changes
tab, also of an untracked file, which is deleted), before the Abort of a merge,
rebase, cherry-pick or revert, and when another program changes a file to binary
content. The same size cap applies (2 MB) and nothing is kept when local
history is off. The binary copies together use at most a fifth of the
history store, and the oldest go first. The newest binary copy of each file is
the exception: it is kept even when it is bigger than that share or than
`max_mb`, until a newer binary copy of the same file replaces it, so the limit
is soft for those copies. Such a version is listed, but it is not shown as text: the
diff area says that the version is a copy of a file that was not text and
cannot be shown, compared or copied, and `Compare with Current` and `Copy` are
off for it, with the reason shown. Two buttons work on the exact bytes of such
a version. `Save As…` (command `file.localHistorySaveAs`, for any version)
writes them to a file you pick, never over the file of the panel. `Restore`
asks first, keeps the file as it is now as a binary safety copy, and then
replaces the file's bytes with the version; an open tab of the file reloads.

**The panel.** Versions are listed newest first with their age, the date, the
action that made them (Save, Replace in Files, Rename, Git discard, Restore,
Changed outside) and their size. Select one to see a diff against the text in
the editor at the right (red lines are in that version only, green lines are in
the editor now); Up and Down move, PageUp and PageDown scroll the diff, Left and
Right scroll it sideways. `Restore` (Enter or a double click) puts that version
into the editor as one edit: Undo takes it back, and a toast offers `Undo`. The
file on disk is not written until you save, and the text you replaced is kept as
a new version first. `Compare with Current` opens the diff in a read-only tab,
`Copy` puts the version on the clipboard. These are also the commands
`file.localHistoryRestore`, `file.localHistoryCompare` and
`file.localHistoryCopy`. A file that has no name yet has no history. Deleted
files come back with `Edit > Undo Delete` ([section
9](#9-the-window-and-the-editor)), not from here.

**Renames and moves.** When a file is renamed or moved in the explorer, its
local history moves with it, in the background, so the old versions are still
listed under the new name. If the history cannot be moved, a message says so
and the versions stay under the old name.

**Settings and limits.** `File > Settings`, row `Keep local history`, turns it
on or off; `[history]` in `settings.toml` ([section 6](#6-settings)) sets
`max_versions` (per file, 50), `max_days` (30) and `max_mb` (all files together,
200); the oldest versions go first (the newest binary copy of each file is still
kept when it is larger than its share or than `max_mb`, until a newer one of
that file replaces it). `File > Local History Actions > Clear Local History…`
deletes everything after a question that names the size.

**Where it is kept.** In the cache folder of PageZero ([section
21](#21-where-files-live)), under `history`, one folder per file named by a hash
of the project path and the relative path (a file outside a project: its full
path). Windows paths and CRLF text are kept as they are. A damaged copy is
ignored, never shown. A missing index is rebuilt from the saved versions
without a word. A damaged index is rebuilt the same way, the damaged one is
kept next to it as `index.json.bad`, and a toast says so once. The operating system may empty a cache folder; the
history then starts again.

**Panels under the editor.** Scratchpad, Git and the result tabs (Find in
Files, References, Bookmarks, Local history) can be open together. The editor
always keeps about eight lines. When the window is too short for all of them,
the lower panel collapses to a strip with its name, a chevron and a close
button; nothing is closed for you. Click the strip (tooltip "Expand"), or
reach it with Tab and press Enter or Space, to expand it: the other panel
collapses if there is not room for both. Opening a panel, or one of the result
tabs, from its menu command or key expands it the same way. Only when a window
is so short that not even the strips fit does PageZero close the oldest panel,
and it says so in the status bar.

### 9.5 Keyboard macros

Outside the Vim mode (which keeps its own `q` registers) PageZero records a
sequence of editor actions and plays it back. Everything is under
**Edit > Macros** and in the command palette:

- **Record Macro** (`edit.macroRecord`) starts the recording; the status bar
  shows a red dot and "Recording macro". The same command (now **Stop
  Recording Macro**) or a click on that mark stops it. Escape does not stop
  it, because Escape is an editor key.
- **Play Macro** (`edit.macroPlay`) plays the last recorded macro.
- **Play Macro Several Times…** (`edit.macroPlayN`) asks for N (1 to 100000), or
  you press **Until end of file**: the macro repeats until a play changes
  nothing or the cursor does not move down to a later line (so a macro that
  ends with Down walks the file). Playing runs in the background with a
  "Playing macro" mark in the status bar; click it or press Escape to stop.
- **Save Macro…** (`edit.macroSave`) keeps the last macro under a name,
  **Play Saved Macro…** (`edit.macroRun`) picks one from a list and
  **Manage Macros…** (`edit.macroManage`) renames or deletes them. The list of
  saved macros scrolls (the wheel, Up and Down) and a line under it counts the
  entries, for example "1-8 of 62".

Recorded: keys the editor handles (cursor moves, selections, Enter, Tab,
Backspace, Delete, Ctrl or Cmd+D and the other multiple-cursor keys), typed text
and IME commits (typed characters become one step), pasted text (the text is
kept, not the clipboard), an accepted completion or snippet (with the typing
into its tab stops), and the editor commands of the menus: Cut, Copy, Select
All, the multiple-cursor commands, Find Next, Find Previous and Select All
Matches (with the search text and the options Case, Word and Regex, so the
macro finds its own text), folding and Toggle Bookmark. Not recorded: other
window, panel and menu commands, mouse clicks and selections, undo and redo,
save, and the completion key. The status line says "Not recorded in the
macro: …" the first time one is skipped. Every play (and every repeat of "N
times") is one undo step.

The commands are off, with the reason shown in the menu and the palette, when
no text is open, the text is read only, nothing is recorded or saved yet, or
the Vim mode is on.

Saved macros are in `macros.toml` in the settings folder, a readable list of
steps:

```toml
[[macro]]
name = "Comment the line"

[[macro.step]]
kind = "key"
key = "Home"

[[macro.step]]
kind = "text"
text = "; "
```

Step kinds are `key` (`Mod` is Cmd on a Mac and Ctrl elsewhere, so a macro
works on every system), `text`, `paste`, `insert` and `snippet` (`back` bytes
before the cursor are replaced) and `cmd` (an editor command id from the list
above, for find with `text` and `opts = "case,word,regex"`). A macro never runs
a program or a script: a `cmd` step that names anything else is refused. The
file is capped (1 MB, 200 macros, 5000 steps each); a macro with a mistake is
left out and listed in the Problems panel (a double click or Enter opens the
file), and the
file is kept as `macros.toml.bak` before PageZero writes it again.

There are no default keys for these commands: the usual keys are taken in at
least one of the Default, VS Code and JetBrains presets or by the system. Bind
the commands in `keymap.toml` if you use them often, for example
`"Mod+Alt+R" = "edit.macroRecord"`.

Not verified by hand on a real window: mouse-driven selections are not
recorded, and Cut and Copy in a macro use the real clipboard.

### 9.6 Changes made outside the editor

PageZero does not watch the disk all the time. It looks at every open file
when its window gets the focus again (for example after a `git pull` or a
change in another editor), and a save looks at its own file first. Text,
picture, hex and disk image tabs opened from disk are looked at, not diffs.

- **Tab without unsaved edits.** The tab follows the disk: the text is
  reloaded, the cursor (with any extra cursors and selections) and the scroll
  position stay, and the status line says
  that the file changed outside the editor and was reloaded.
- **Tab with unsaved edits.** A toast says the file changed outside and the tab
  has unsaved edits. `Keep mine` keeps your text, and your next save overwrites
  the disk version without a question (the version found on disk stays in the
  local history when it is on; with local history off, or for a file that is too
  big or binary, it is not kept). If the file changes on disk again, the next
  save asks the question below. `Reload (lose my edits)` takes the disk version,
  and your edits go to the local history first when it is on and the file is not
  too big or binary; otherwise they are lost, and the status line says they were
  not kept. The toast comes once per change and stays until you choose.
- **The file turned binary.** When the disk file is now binary (not text) and
  the tab has unsaved edits, the toast says so, and `Keep mine` does not make
  the disk version count as seen. Your next save asks `File on disk is now
  binary`, with `Reload (lose my edits)`, `Overwrite`, `Save As` and `Cancel`
  (the default). Before `Overwrite` the binary bytes go to the local history as
  a safety copy (when it is on and the file is under 2 MB); that version is only
  listed, never shown as text, compared or restored. Every other write over a
  binary file (Save As, `:w! name`, `:saveas!`, Replace in Files) keeps such a
  copy too. Binary copies use at most a fifth of the history store and are
  dropped oldest first (the newest of each file is kept, see section 9.4); when
  the write queue is full the copy is written at once.
- **File deleted or renamed.** The tab keeps your text and its title gets
  `(deleted)`. Save asks `Save as new file here?`; `Save as new file` writes
  the file again (and the folder, if that is gone too), `Cancel` leaves
  everything as it is. The toast also offers `Follow the file to <name>`
  (and the tab then follows the new file) only when the file was renamed
  inside the same folder, the earlier content of the file is known and the new
  name holds the same content. The content is known when the file is at most
  1 MB and the tab has the text the file had on disk when it was opened or last
  saved (this does not need local history), or, on a file system with 2-second
  timestamps, when PageZero has read the hash of the file. After a move to
  another folder, or for a file over 1 MB, you get only the plain "deleted or
  renamed" notice.
- **Save over a newer file.** If the file changed outside since you opened or
  saved it, Save asks `File changed on disk` with `Reload (lose my edits)`,
  `Overwrite` and `Cancel` (the default). `Overwrite` replaces the disk version
  with yours. The question says the replaced version stays in the local history
  only when it will: with local history off, or for a file that is too big or
  binary, it says plainly that the version will not be kept. When you answer
  `File changed on disk` or `File is gone` with `Overwrite`, `Save as new file`
  or `Reload`, whatever started the save carries on: a quit, a tab close, Build,
  Run, Apply Changes, Save All and `:wq`.
- **Line endings and unsaved edits.** A reload keeps the line endings (LF or
  CRLF) of the file. A write made by the IDE itself (a rename, a refactoring,
  a tool that writes a file) over an open tab with unsaved edits is refused
  with a message, so your edits are never lost.

**Saving.** Save asks before it does something that is hard to undo, and
says what went wrong when it cannot save:

- A file that is a symbolic link is saved through the link: the linked file is
  written and the link stays a link. When the link points outside the project,
  Save asks first.
- A file with a second hard link, or an owner PageZero cannot set on a new
  file, is written in place instead of being replaced: the old text stays on
  disk until the write succeeds, and the other name shows the new text. If
  PageZero stops in the middle of that write, a hidden `.name.pagezero-bak-*`
  file next to it keeps the old text. Opening the file, or a project with
  such a file in its folder, shows a toast that names the first backup and
  counts the further ones; it offers to open or delete it, and Delete asks
  first.
- A read-only file asks once before it is written; the answer holds for the
  rest of that tab's life.
- The undo history of a document holds at most 64 MiB of text; beyond that
  the oldest steps are forgotten and the status line says so once.
- Only regular files are opened. A FIFO (named pipe), a device or another
  special file is refused with a message instead of being opened, so it cannot
  hang the editor, the Explorer, a build, the MCP server or the language
  server.
- If you undo past a reload caused by an outside change and then save, Save
  asks before it overwrites the version that came from outside. That version
  is kept in the local history ([section 9.4](#94-local-history)) when local
  history is on and the file is not too big or binary; the question says so,
  or says the version will not be kept.
- A save that fails names the folder or the file that is the problem and
  offers `Save As` to write the text somewhere else.
- A file with mixed line endings (LF and CRLF) gives one notice per tab, the
  first time you save it, and every such save says in the status that the line
  endings were unified.
- Every way of saving asks the same questions: Save, Save All, Build, Run,
  Apply Changes, `:wqall` and `Save all` in the quit dialog. When more than one
  reason applies to a file (a link that leaves the project, a read-only file, an
  undo past an outside reload), one question lists them all and one answer
  covers them. A question stops the flow it belongs to, and the answer carries
  it on.
- `Save all` in the quit dialog also asks for a name for each new file that
  was never saved (Untitled), one `Save As` after the other; when all are
  saved, the quit goes on. Cancel in a `Save As` stops the quit.
- `File > Save All` does the same: it asks `Save As` for each new Untitled
  tab in turn, Cancel stops, and after the walk the status line lists the
  saved names (the first four, then `…`); a new tab shows the name you gave
  it. Two files with the same name are told apart by the shortest folder that
  differs, as `main.asm (src)` and `main.asm (lib)`; the unsaved question does
  the same.
- Closing a tab with `Save`, and `:wq`, on a new Untitled tab ask `Save As`
  and then close the tab. Cancel in the `Save As` keeps the tab.
- `Don't Save` on a text file keeps the discarded text in the local history,
  as `Reload (lose my edits)` does. The question says so
  only when it will be kept: not with local history off, for a file that is
  too big or binary, or for a new Untitled tab, which has no file.
- If `Save all` in the quit dialog cannot save the sound effects (the folder
  is not writable, for example), the status line and a toast say why, and the
  quit stops.
- A file that is not text (it has a zero (NUL) byte anywhere, or starts with
  a UTF-16 or UTF-32 byte order mark; an empty file is text and stays
  editable) opens read-only, with a notice and an `Open as hex`
  button. Save, Save As and `:w` never write it as text, so its bytes stay as
  they are. A text file in Latin-1 or another 8-bit set is still text.
- The question about unsaved work (on quit, close project, switch project and
  Close All) lists documents, picture and disk tabs, hex or binary tabs and the
  sound effects of the Effects tab; `Save all` saves every one of them.
- Picture, hex and disk image tabs are saved with the same care. A link is
  kept and its target written (a link out of the project asks first), a
  read-only file asks once, and a save over a file that changed outside asks
  `File changed on disk`. An unchanged tab follows an outside change by itself
  when the window gets the focus; a tab with unsaved edits asks `Reload (lose
  my edits)` or `Keep mine`. These files are binary, so the replaced version
  is not kept in the local history, and the question says so. A picture tab
  whose changed file cannot be read as its format keeps showing the previous
  picture and says so, with `Open as hex`. `File > Save
  As` works in these tabs too: the tab follows the new file (a picture that
  is part of code is saved with the code).
- Build and Run save every changed tab that has a file: text, picture, hex,
  disk image and sound effects. A save that fails or needs an answer stops
  the build and says why. New Untitled tabs are skipped.
- Save and Save As are off on a not-text tab, with the reason in the menu and
  the palette. `:w name` and `:saveas name` refuse it with the same notice, and
  `:wq` and `:x` on an unchanged one just quit. When such a file changes
  outside (or `:e!`), the tab shows the new bytes; if they are text the tab is
  editable again, and a text file that turns binary is reloaded read-only.
- The Effects tab asks before it replaces a `music/effects.sfx` that has an
  error (the old file goes to the local history), asks about a read-only file
  or a file changed outside like any save, follows an outside change while it
  has no edits, and writes the line ending the file already has.
- A picture edited in a `!binary` range writes at every change; a read-only
  file asks once, and the file is copied to the local history before the first
  write.
- `File > Reload from Disk` takes the file of the shown tab from disk
  (text, hex, picture and disk image tabs). A tab with unsaved changes asks
  first; discarded text goes to the local history when it is on. The status
  says the file was reloaded from disk; for a picture, hex or disk tab it also
  says the unsaved edits were dropped.
- `:w!` saves a read-only file without asking. It still asks about a link that
  leaves the project and about a newer version of the file on disk.
- `Edit > Undo` and `Edit > Redo` follow the shown tab: a text tab with
  nothing to undo has them off, and hex, picture and disk tabs have them on
  when they have a step to take back or repeat. They work on what has the
  keyboard: the code editor, the Effects editor or the memory cursor of the
  debugger (its own edits); with the Effects panel up and the code editor
  focused they undo the code.

A file that is touched or rewritten with the same content gives no notice. For
a tab without unsaved edits the file is compared with the text of the tab. For
a tab with unsaved edits it is compared with the text the file had on disk when
it was opened or last saved (kept for files up to 1 MB, also with local history
off), or with its hash on file systems with 2-second timestamps; for a larger
file with unsaved edits a touch is reported as a change. On file systems with
2-second timestamps, a rewrite of the same size is still found when the window
gets the focus.

When local history is on (and the file is not too big or binary), the version found on
disk is kept in the local history ([section 9.4](#94-local-history)) with the
action `Changed outside`, so it can be brought back with `Restore`.

## 10. The 6502 panel, memory map and gutter

**Assembler gutter.** In assembler files the gutter shows each line's address,
6502 cycles and byte count, updated about 150 ms after you stop typing, with no
build. It works for targets built with zpasm, ACME and 64tass sources. For
KickAssembler, ca65 and DASM targets the cycles and bytes come from the text
and the address from the last build (KickAssembler debug dump, ld65 debug file,
DASM listing), shown while the file is unchanged since the build (the build
records the size and time of every source file; an edited buffer or a file
changed on disk shows no address). C and Prog8 files show
the address and size of each line that has code, from the debug information of
the last build (cc65, oscar64, llvm-mos, prog8c via the 64tass listing); they
have no cycle column. Above 256 KB of source the live assembly stays empty.
`View > Show Assembler Info in Gutter` turns it off.

**BASIC gutter.** In BASIC, dialect and structured BASIC files the gutter
shows the cost of each line instead, updated about 150 ms after you stop
typing, with no build: the address of its BASIC line, the characters LIST
shows for it (in the warning colour when it is longer than the 80 characters
of the C64 screen editor, so it cannot be typed in) and its bytes in memory.
A structured BASIC line that continues a numbered line another source line
started shows only the bytes it adds (`+7`); an included `.sbas` file is
measured inside the program that includes it, at that program's addresses.
The tooltip of the columns gives the BASIC line number, the token count, what
the source line adds, the program's total (lines, bytes, start and end) and,
after a BASIC line profile, the measured time. `View > Editor > Show BASIC
Line Cost in Gutter` (or the setting in `File > Settings > Editor`) turns it
off; like the assembler columns it is hidden when the window is narrow.

**Variables Map.** The zero page and RAM variables of a project that has a
`vars.toml` are shown cell by cell in `View > Panels > Variables Map`, next to
the KERNAL and BASIC cells (see section 8.13).

**6502 panel** (`View > Toggle 6502 Preview`): a panel next to the editor with
the machine code of the file, its bytes and cycles, and two-way highlighting
between a row and the source line. It exists for:

- assembler (zpasm, live): after macros, loops and conditions;
- BASIC V2 and structured BASIC: line token bytes and link pointers, or the
  generated BASIC;
- C (cc65, llvm-mos, oscar64) and Prog8: the compiler's assembly for your
  functions, mapped to source lines;
- BASIC compiled with MOSpeed: the generated assembly.

Common features: sums of cycles and bytes of the selection, the raster budget
(a loop's iteration count against the raster lines of a PAL or NTSC frame,
with a badline toggle), a click on the address of a row sets a breakpoint on that
instruction address (not on the source line; it is listed as `$C002` in the
Breakpoints tab and saved with the others). After a rebuild it follows its
source line to the new address; when that line has no code any more the
breakpoint stays where it was and is dimmed, a click on a row
moves the cursor, hover on a row shows its cycles and, for the cc65 runtime,
the routine's description, a Compare button for the same function built by
different C compilers, and for C a per-tab optimisation level (`View > 6502
Preview Optimisation`). Built-in providers (assembler, BASIC) compile live.
The C and Prog8 panels start a compiler, so they update on edits and saves only
in a trusted folder; elsewhere press Refresh ([section 18](#18-trusted-folders)).

**Memory map** (`View > Toggle Memory Map`): 64 KB as a bar with the segments
of your build (code, data, graphics, music), the VIC banks and the `$01`
ROM configuration, collisions in red, zoom, a click to jump to the source and a
drag to move a segment. Tunes of the project and cartridge banks appear in it.

**Help panel** (`View > Toggle Help Panel`, F1): [section 13](#13-documentation-of-every-memory-cell).

### 10.1 6502 unit tests

`Build > Run Tests` (Ctrl+Shift+T, Cmd+U on a Mac) tests routines of your
assembler program without VICE. A test is one comment line in the source. The
IDE runs the routine on its own 6502 core and compares what it leaves behind.
(The key is not Ctrl+Shift+U on Windows and Linux because IBus and GTK take
that key for typing Unicode characters on many Linux desktops.)

A worked example. `add16` adds the 16-bit numbers at `$FB` and `$FD` and
stores the sum at `$FB`:

```asm
* = $c000
; @test "adds two words" call add16 mem[$fb]=$ff,$01 mem[$fd]=$01,$02 expect mem[$fb]=$00,$04 c=0 cycles<=30
; @test "carry out" call add16 mem[$fb]=$ff,$ff mem[$fd]=$01,$00 expect mem[$fb]=$00,$00 c=1
add16   clc
        lda $fb
        adc $fd
        sta $fb
        lda $fc
        adc $fe
        sta $fc
        rts
```

Press Ctrl+Shift+T. The Problems panel lists one row per test:

- `Test "adds two words" passed (26 cycles).` (info)
- `Test "carry out" passed (26 cycles).` (info)

Change `cycles<=30` to `cycles<=20` and run again. The row turns into an error:
`Test "adds two words" failed (26 cycles): cycles = 26, expected <= 20`. A click
on a row (or F8) puts the cursor on the test's line. `Build > Clear Test
Results` removes the rows.

Every `@test` line has a small triangle in the breakpoint column of the gutter.
A click on it runs that one test (the others keep their rows). The triangle
becomes a filled green one after a pass and a red one with a bar at its tip
after a failure or when the test needs the ROMs. A line that has a breakpoint
shows the breakpoint instead, and a click there toggles the breakpoint. The
icons go away with `Clear Test Results`, and when you edit the file (a result
belongs to the text that ran, so the run triangle comes back). `Run Tests` works
from any file of the project: when no assembler file is shown it uses an open
one, or opens the first assembler source of the build target.

**The format.** A comment that starts with `;` (ACME, 64tass, ca65, DASM) or
`//` (KickAssembler), then `@test`, the name in quotes, `call` and the routine,
the start values, `expect` and the checks:

```
; @test "name" call <routine> [start values] [expect <checks>]
```

- The routine is a label of the program or an address (`call $c000`,
  `call add16`, `call table+2`).
- Registers: `a=`, `x=`, `y=`, `sp=`, `p=`, each one byte. Flags: `c=`, `z=`,
  `i=`, `d=`, `v=`, `n=`, each 0 or 1.
- Memory: `mem[address]=byte,byte,...`, at most 256 bytes per item. The address
  can be a label: `mem[ptr]=<buffer,>buffer` stores the low and the high byte of
  `buffer`. `mem[...]` reads and writes memory as the CPU sees it, through
  the banking of `$01`: under a visible ROM (BASIC `$A000-$BFFF`, KERNAL
  `$E000-$FFFF`, the character ROM or I/O `$D000-$DFFF`) a check reads the ROM
  or the I/O byte, not the RAM under it, unless the test also sets `mem[$01]`
  (for example `$35` or `$34`).
- RAM underneath: `ram[address]=byte,byte,...` has the same forms as `mem`
  (a label as address, up to 256 bytes) but always reads or writes the RAM,
  whatever `$01` banks in. `expect ram[$b800]=$12` checks the RAM under the
  BASIC ROM without switching it off, and `ram[$e000]=$60` as a start value
  fills RAM under the KERNAL. When a `mem[...]` check fails at an address under
  a ROM or the I/O area and the RAM underneath held the wanted byte, the message
  adds "reads the ROM; use ram[...] for the RAM underneath".
- Numbers: `$ff`, `0xff`, `%1010`, `255`, a label, `label+1`, `<label`,
  `>label`.
- Checks after `expect`: the same register, flag and memory items, and
  `cycles=N`, `cycles<=N`, `cycles>=N`, `cycles<N`, `cycles>N`.
- `limit=N` (before `expect`) changes the cycle limit, 1,000,000 by default
  (at most 100,000,000).
- Keywords may be in any case; blanks around `=`, `,`, `<=` are allowed; a `;`
  after the items starts a comment.
- A test without `expect` only checks that the routine returns.
- A routine at `$A000` or above lies under a ROM that is switched on at the
  start (`$01` is `$37`): BASIC `$A000-$BFFF`, I/O or the character ROM
  `$D000-$DFFF`, KERNAL `$E000-$FFFF`. The test fails at once and names the ROM;
  switch it off with a start value for `$01`:
  `; @test "draws" call draw mem[$01]=$35 expect a=$07`
  (`$35`: RAM under BASIC and KERNAL, I/O visible; `$34`: all RAM).

**How a test runs.** The program is assembled with the built-in assembler,
with your unsaved changes, and loaded into a fresh 64 KB memory for every test.
A, X and Y start at 0, SP at `$FF`, the flags with only I set. The runner pushes
a return address, sets the start values and runs the routine until its RTS.
The cycles are counted from the routine's first instruction to its RTS,
included; the JSR that would call it (6 cycles) is not. A project of
KickAssembler, ca65 or DASM, which the built-in assembler does not read, is
tested on its last build: build a PRG target first, and the labels come from
the label, listing or debug file of that build.

**What stops a test.** A routine that does not return within the limit (an
endless loop), a BRK, a JAM opcode (the other undocumented opcodes run as on a
real 6510), and a jump into memory the program does not fill are errors with
the address where it stopped.

**The ROMs.** When VICE is set up ([section 5](#5-vice-and-the-roms)), the
BASIC and KERNAL ROMs are read from it and set up as after a reset (screen,
vectors), so a routine may call `CHROUT` and the test can check the screen at
`$0400`. The `$01` port banks them in and out as on a C64. Without VICE, a test
that calls into the BASIC or KERNAL area is listed as a warning, "needs the
ROMs", and does not fail. PageZero never ships ROMs.

**Not emulated.** There is no VIC, CIA or SID: the I/O area is plain memory
(what a test writes there, it reads back), only the raster line `$D012` counts,
and no interrupt comes.

### 10.1a Game tests (recorded input)

`Build > Record Game Test` builds the project (as Run does), starts the program
in VICE and records your joystick and typed keys frame by frame; play with the
joystick keys set up in VICE. The emulator runs without sound while it records
(and while tests replay), and a VICE the IDE was running is stopped first. While
it records, the toolbar shows a red `Stop Recording` button (also when the
toolbar is hidden) and an `Add assertion` button, the same as the two Build menu
commands. `Stop Recording` writes `tests/play.gametest.toml` (the status bar
says where) and opens it. Add assertions (`Build > Add Screen Assertion to
Recording`, or by hand: memory, screen text, registers, PC range at a frame) and
run them with Ctrl+Shift+T together with the 6502 unit tests (a pure BASIC program is loaded as LOAD does and started with RUN; see game-tests.md): each file is
replayed in VICE and the Problems panel shows the frame and the difference of a
failed assertion. The format, the method and the limits are in
[game-tests.md](https://github.com/pstankiewicz/pagezero/blob/main/docs/game-tests.md).
Caps are in `[gametest]` of the settings.

In a test file, `mem` is an address or a label of the build (`mem =
"rendered_frames"`; the labels of the last build in the IDE, of the file's
target in MCP). Besides `eq`, a `mem` or `reg` assertion may use exactly one of
`ne`, `ge`, `le` or `between = [low, high]` (numbers; `$` and `0x` forms work
in `eq`), and `size = 1`, `2` or `4` reads memory as a little-endian number of
that many bytes (default 1); `eq` with `size` is one number, without it the
bytes as before. A `[[poke]]` step with `frame`, `mem` and `bytes = [0..255,
...]` writes memory at that frame, before the frame's assertions. A `[[read]]`
step with `frame`, `mem` and `length` (default 1) compares nothing and returns
the bytes: MCP `game_test` gives per file `reads` in order, each with `frame`,
`mem`, `address`, `hex` and, for `length = 2`, `word` (little-endian). A
`[[screenshot]]` step with `frame` and an optional `path` (below `build/`, ends
in `.png`; default `build/gametest/NAME-fFRAME.png`) saves a PNG of the display
(the 320x200 window, no border) at that frame; MCP `game_test` lists them per file as `screenshots` (`frame`,
`path`) and the IDE puts an information row in Problems. A test stops at 60000
frames unless its file sets `max_frames = N` at the top (at most 216000, one
hour of NTSC; a 30 minute soak is 90225 frames on PAL and 107687 on NTSC), which
the settings do not change; without the key the limit is the settings value
(`[gametest] max_frames`, default 60000, at most 216000). The error of a test
that goes past the limit names the key. Use `ge`
and `le` for minimum and maximum (there are no `min` and `max`). `target`
names the target the test is for: MCP `game_test` builds and uses it; the IDE
refuses a test whose target is not the one last built. A `type` input reads text as the MCP `type` tool does: a letter of either
case is the plain letter key (`type = "s"` and `"S"` both put PETSCII `$53` in
the keyboard buffer), a new line is Return. The `screen` assertion reads
`$DD00` and `$D018` from the I/O side and the screen from RAM, so it also
works when the program has I/O switched off. Errors name the file,
line and key. The `screen` assertion reads the text screen where the program
put it ($DD00 bank bits, $D018 screen bits), not always at $0400.

### 10.2 The 6502 scratchpad

The scratchpad is a bottom panel for trying 6502 code without building a
project and without VICE. Open it with `View > Panels > Toggle Scratchpad`
(command `view.scratchpad`, also in the palette). It has no default key.

Type instructions in the field, for example `lda #$01` and then `sta $d020`,
and press Enter. The entry is assembled with the built-in assembler (64tass
syntax, so labels, `*=` and `.byte` work) and runs on the built-in 6502 core,
the machine the 6502 unit tests use (section 10.1): 64 KB of RAM, and the
BASIC and KERNAL ROMs of your VICE install when it has them; the I/O area is
plain memory. Shift+Enter adds a line to the entry; Mod+Enter also runs it.
An entry without `*=` is assembled at `$C000`. Numbers can be written `$1F`,
`%101`, `0x1F` or in decimal.

An entry runs until it returns with RTS, runs off its end, meets a BRK (which
is not executed) or a JAM, or uses 1,000,000 cycles; it runs in the
background, so the window never waits for it. After each run the panel shows
A, X, Y, SP and PC, the flags N V B D I Z C (lit when set), the cycles used,
why it stopped, and the memory bytes the run changed as `address old -> new`
(at most 64 are listed, then "and N more"). The entry's own instruction bytes
are not listed. Assembler errors show in the panel with line and column. When
the panel is narrow the buttons and register cells wrap, and long rows end
with an ellipsis.

The machine is kept from one entry to the next, like a REPL: registers, flags
and memory carry on. Reset (`scratchpad.reset`) puts it back in its starting
state. Up and Down in the field walk the history of what you typed (inside a
multi-line entry they first move the cursor). Copy as source
(`scratchpad.copy`) puts the entries that ran, and what is typed but not run,
on the clipboard as source text. Project labels (`scratchpad.symbols`) lets
entries use the labels of the last successful build as constants. Run, Reset,
Copy and Project labels say why they are unavailable (for example "Type an
instruction first") in the menu and the palette. Escape closes the panel.

The core does not emulate the VIC, CIA or SID: a write to `$D020` is stored
but changes nothing on screen, and code that waits for hardware may run to
the cycle limit.

### 10.3 Problems: Tests Only

View > Panels > Problems: Tests Only (also in the palette and the checkbox in the
Problems header) lists only test results. With no results the panel says "No
test results". A build that fails turns the filter off so its errors show.

## 11. Debugger

![The debugger stopped at a breakpoint, with the registers and the I/O chips](https://raw.githubusercontent.com/pstankiewicz/pagezero/main/docs/images/debugger.png)

The debugger works on source lines of every language (where the toolchain gives
a line map) over VICE's binary monitor.

**Starting.** F5 (`Debug > Start Debugging / Continue`) builds, starts VICE and
stops at your breakpoints; F5 continues a stopped program. Ctrl+F5 runs without
the debugger. Shift+F5 stops. On a Mac: Cmd+Shift+R (or F5) debugs, Cmd+R runs,
Cmd+Alt+. (or Shift+F5) stops. F6 pauses a running program. A debugged
cartridge is started by a reset once the breakpoints are set. A BASIC session
opens on the Variables panel and hides the registers column (the PC is in the
ROM interpreter); the strip at the dock's edge brings the column back, and the
Registers panel stays in the CPU group.

**Apply Changes to Running Program.** `Build > Apply Changes to Running
Program` (Alt+F5, also in the palette) saves the open files, builds
(incrementally) and writes only the bytes that differ from the program that
was loaded into the running VICE: no reset, the program keeps its state. It
works in a plain run (Ctrl+F5, Cmd+R) and while debugging, stopped or running.
A failed build leaves the program as it was. `Build > Apply Changes and Jump
to...` asks for an address or a label and makes the program continue there;
`emulator.hot_reload_jump` in `settings.toml` does the same for every Alt+F5.
It replaced the older Hot Reload command, which restarted the program by
itself when a change was unsafe; a keymap or Vim configuration that names
`debug.hotReload` or `debug.hotReloadJump` gets the new commands. How it
writes:

- PageZero keeps the image it loaded (or last patched) for each run and
  compares the new build with it byte by byte. Code under the BASIC ROM, the
  I/O area and the KERNAL is written to the RAM bank. Changed ranges at most 8 bytes
  apart are written in one monitor command; the bytes between them are
  written back as memory holds them, so nothing the program stored there is
  lost.
- Everything is worked out before the CPU is touched. Then the CPU is held
  once: PageZero reads the PC, the interrupt vectors and the memory under the
  changes, checks the rules below, writes, and lets the CPU go. A program that
  was stopped in the debugger stays stopped.
- Breakpoints stay on their source lines: after the write they are set again
  on the addresses the new build gives those lines.
- The status bar says how much was written ("5 bytes in 2 ranges"), and the
  Problems panel keeps an entry until the next build.

It refuses, writes nothing and says why, when:

- the build is not a plain PRG of machine code: BASIC (its lines are linked
  by pointers in memory), a disk or tape image, a cartridge, a program behind
  a BASIC extension, or a packed PRG (memory holds what the unpacker made of
  it);
- the layout moved: another load address, another size, segments that moved
  or changed size, or a label inside the program at another address (code was
  inserted or removed, so a return address on the stack or a vector the
  program set could point into the middle of an instruction). A constant whose
  value changed is not a label inside the program and does not count;
- at the moment of the write the PC is inside a changed range;
- the CPU is inside an interrupt handler that changed (this rule and the one
  before are skipped by Apply Changes and Jump, which leaves that code): the handlers are the
  targets of the IRQ, BRK and NMI vectors at `$0314`-`$0319` and of the CPU's
  vectors at `$FFFA`/`$FFFE` (as the CPU sees them), each up to the next label
  (a C function up to its end);
- a change is in data the program writes to: a segment the tool marks as
  written (ld65's `rw`, `bss` and `zp` segments), or bytes the program has
  changed since they were loaded (self-modifying code and variables).

A refusal shows a strip above the status bar with Restart Program and Cancel;
for the data rules it also offers Apply anyway, which writes the new values
over what the program stored. The program is never restarted without asking;
Restart Program saves the open files and builds your current sources first, so the edit that was
refused is what starts. The status line also says what to change: after a
layout change (a BASIC program, a moved label, a new size) Restart Program runs the
new build; when the CPU is inside the changed code or the interrupt handler,
continue until it leaves, then apply again; for data the program writes to, keep
the changed code out of it. While a game test records, Run, Debug, Build and
Restart are off (with the reason in the tooltip), because the recorder owns its
own VICE. Debug to Here on a line that has no code says so in the status line.
With `[run] hot_reload_on_save = true` in `settings.toml` every save of a
project file while a program runs applies the change the same way; a refusal
then only shows in the status bar and the Problems panel. `Debug > Options >
Apply Changes on Save` (also in the command palette) turns the setting on and
off without editing the file, and while it is on the status bar shows an
`Auto-apply` chip (a click turns it off).

What works: zpasm, ACME, 64tass, KickAssembler and ca65/ld65 (their label
files or debug files give the labels; ca65 also gives the segment types), and
the C compilers' PRGs as long as the layout stays. Edits that keep the size
(a constant, an operand, a table value, swapping instructions of the same
total length) apply; inserting or removing code changes the layout and needs
Restart Program. A label that two scopes share is not compared. On a plain
run another monitor user (the window position tracker) can let the CPU run
between its own commands, but never inside the patch.

**Snapshots.** Alt+F6 (`Debug > Save VICE Snapshot`) saves the whole state of
the machine; Alt+F7 restores the newest one: "go back to the moment before the
bug". Snapshots live in `.pagezero/snapshots/` of the project, which keeps
itself out of Git with a `.gitignore` of its own. `Debug > VICE Snapshots` opens
the Snapshots tab of the debug dock: click a name or a note to change it,
`restore` or `delete` act on a row, and the panel's `Save snapshot` saves one.
Saving asks for a name first, in a field above the status bar that is filled in
for you ("Snapshot 3 - main.asm:42": the number, and the source line when the
program is stopped on one); Enter saves, Escape cancels. In the list a name or
a note that does not fit ends in an ellipsis and the tooltip of the cell shows
the whole text; the tooltip of `restore` on the newest row names its key. `delete` asks before it
removes a snapshot, and `restore` of a snapshot taken with an older build (the
program was rebuilt since) says the memory may not match the code and offers
`Restore anyway`. The build a snapshot is stamped with is the one the emulator
runs (taken when it started or last took Apply Changes), not the file on disk,
so a Build during the session does not change it; snapshots saved by older versions carry no build and restore at once. Up to 100
snapshots are kept; each is a file of a few hundred KB. The program runs on after a
restore and the debugger keeps its breakpoints.

**VIC lines tab.** In a narrow dock its five buttons (Capture frame, Cancel,
Clear, the Only writes filter, Copy) become icon buttons with tooltips, and the
hint wraps over several rows.

**Keys that had none.** Toggle Debug Dock is Alt+Shift+J (Cmd+Alt+Shift+J on a Mac;
Ctrl+J and Cmd+J are the editor's), Run on Ultimate Alt+Shift+Q (Cmd+Alt+Q), Record
Game Test Alt+Shift+W (Cmd+Alt+Shift+C; Cmd+Alt+W is the system's Close All), Live Preview Alt+Shift+V (Cmd+Alt+Shift+V)
and Run to Raster Alt+Shift+K (Cmd+Alt+Shift+K). Sound on or off
is Alt+Shift+E (Cmd+Alt+Shift+M). Pause and Step Frame also have Alt+Shift+D and
Alt+Shift+L, which gives them a key in the JetBrains preset on Windows and Linux.

**Apply Changes refused.** The status line, and the question strip that follows,
say why and what to do, per reason: a BASIC program, a packed program or a
disk or cartridge image need Restart Program (or Run again); a moved label, a
changed load address, size or segments are a layout change, which Restart
Program picks up; a CPU inside the changed code means Continue until it leaves
and apply again. Enter on the strip takes Restart Program.

When several questions come at once (for example Apply Changes pressed twice),
the strip shows the first and "(+N waiting)"; a question that is already
shown or waiting is not asked again, and Enter is ignored for a moment after
the next question appears so a double tap does not answer it.

**Live preview.** With `live_preview = true` under `[debug]` in `settings.toml`
the Memory, Screen and Watch tabs stay current while the program runs, at
`live_preview_hz` reads per second (default 5, at most 25). Each read stops
VICE for about a frame; measured, 64 KB at 25 reads a second costs under 5 % of
the emulation speed. Nothing is read while the program is stopped, the dock is
hidden or another tab is shown, and the other panels (Variables,
chips) never read while the program runs. `Debug > Options > Live Preview of
Memory and Screen` (also in the command palette) turns it on and off without
editing the file; it takes effect at once. While the program runs with the
preview off, the Memory, Screen and Watch tabs (and the Heat tab with the
Changes layer, which reads RAM while the program runs) say so and show an eye button
that turns it on.

**Inline values.** When the program is stopped, the lines within 20 lines of
the stop line show at their end the values they use, dimmed, in assembly and
BASIC files: the registers an instruction names (`A=$05`), the byte at the
address of its operand (`border=$06`), an indexed byte (`tab,X=$55`), a pointer
and the byte it points to (`(ptr)=$2000→$77` for `lda (ptr),y`, the word for
`jmp (vec)`), and the simple variables of a BASIC line (`HE%=7`). A value that
differs from the previous stop is drawn in the theme's "changed" colour. The
values come with the one snapshot read at each stop (the addresses of all the
lines are read together, in two rounds at most); nothing is read while the
program runs, and the values disappear when it runs again and when the session
ends. They are hidden where the line has no room left, and they need the debug
dock to be shown, like the registers after the stop line. `Debug > Options >
Inline Values at Stop` (also in the command palette and under Settings >
Debugger; `inline_values` under `[debug]`, on by default) turns them on and
off; it can also be used without a debug session. The command has no default key.
Only assembly and BASIC are covered; values of a C or Prog8 line are in the
Variables tab (the Locals scope). Drive code shows no values. A debugger of another machine shows
them when it reads registers and memory the same way; this was only tried with
the fake debugger in tests, not with a real VICE.

**Frames, raster lines and interrupts.** `Debug > Step One Frame` (F7) runs
until the raster comes round to its line again and stops there.
`Debug > Run to Raster Line...` asks for a line (0 to 511, `$` for hex) and
runs until the beam reaches it. `Debug > Stop on BRK`, `Stop on IRQ` and
`Stop on NMI` (checked while on) stop the program when it enters that
interrupt; stopping on IRQ stops 50 or 60 times a second when the raster
interrupt is on. They work while a debug session runs, and the interrupt
settings are forgotten when it ends.

**Breakpoints** (F9 or a click in the gutter). They are saved with the
project in the session (conditions, ignore counts and log messages too) and
come back when you open the project again. The Breakpoints tab of the debug dock
lists them and lets you give each:

- a condition in VICE monitor syntax (`A == 5`, registers `A X Y PC SP`),
- an ignore count,
- a log message (a logpoint: it prints and the program goes on);

and add watchpoints (read, write or execute on an address, a range, address
plus length or a label), each with a condition and an ignore count and a hit
counter.

**Debugging from the editor.** The context menu of the editor (right-click)
and the one of the breakpoint column (right-click on the dot or the empty
column) have debug items:

- *Run to Here* runs the stopped program to that line (the line of the
  cursor, or of the clicked row in the column);
- *Debug to Here* (when no session runs; also `Debug > Debug to Cursor`, Ctrl+Shift+F9 or
  Cmd+Alt+T on a Mac, and the palette) builds, starts a debug session and stops at that line. It sets
  a one-shot breakpoint that is removed when the program stops on it (or the
  session ends); a breakpoint you had on that line stays;
- *Edit Condition...* asks for the condition of the breakpoint on that line
  and creates the breakpoint when there is none. The prompt shows the syntax
  (`A == $05`, `(X == 1) && (Y < $10)`) and a condition VICE could not take
  is refused with the reason before it is set;
- *Ignore Count...* asks how many hits to skip before stopping (0 to 65535);
- *Log Message...* makes the breakpoint a logpoint: the message is printed
  (fields in braces, `x={X:d} border={$d020}`) and the program goes on. A
  logpoint has its own mark in the gutter, a triangle (hollow when disabled);
  an empty text clears the message;
- *Add to Watch* (editor menu) adds the selection, or the symbol, number or
  word at the cursor, as a watch expression of the project; the status line
  says so and the Watch panel is shown;
- *Break When Changed* (editor menu, with a session) sets a write watchpoint
  on the address of the symbol or number at the cursor; the status line says
  so and the Breakpoints panel is shown.

In the Memory tab a right-click on a byte (hex or character) opens a menu
with *Add to Watch* (`b($D020)`) and *Break When Changed* for that address.
The Watch tab follows the program while it runs only when the live preview is
on (`live_preview`, see above): it then reads the watches at the
`live_preview_hz` rate, only while the tab is shown and a session runs. Each
read stops VICE for about a frame. Registers have no value then, and a value
that changed since the last read is coloured. With the live preview off
nothing is read while the program runs: the tab says that live values are off
and has a button that turns the live preview on; the values fill in at the
next stop.

While the program is stopped, resting the pointer on a symbol, label or
address shows its value in the hover, above the documentation: the byte and
the word at that address. The bytes are read from the stopped program once per
stop and address; they are not read again while the program stays stopped. The
registers of the stop (`A=$05 X=$00 Y=$FF SP=$F6 nv-bdizc`, the flag letter
in lower case when clear) are shown dimmed after the end of the stopped line.

**The Debug menu** keeps the commands of every day at the top (Start
Debugging, Continue, Pause, the steps, Run to Cursor and Toggle Breakpoint)
and groups the rest in submenus: More Stepping, Reverse, Stop
On, Snapshots, Stopwatch and Measure, Profiler, Raster Timeline, VIC-II Frame,
Code Coverage and Panels. Every command keeps its shortcut and its palette
entry. Panels and Options stay available without a debug session: a panel
you open then says that it needs a debug session and has a button that starts
one. That dock closes by itself when the keyboard leaves it (a click or
Tab into the editor or another area) and on Escape; it stays while you use
it, and a debug session replaces it with the normal dock. The Toggle Debug
Panels command hides it as well. The other rows are
greyed while no session runs, and their tooltips say why.

**The debug group of the toolbar.** While a debug session is active, the
toolbar at the top of the window (see chapter 9) shows the debug buttons in
place of Run, Debug and Build (also when the toolbar is hidden and when you
hide the debug panels):

- Continue (Pause while the program runs), Stop and Restart (Restart Program:
  it builds, then starts the program again in the same session);
- Step Over, Step Into, Step Out and Run to Cursor;
- Apply Changes (a lightning bolt, the same as Alt+F5; on while the program runs);
- Step Back, Step Back Over and Run Back, when the session records a timeline
  for reverse debugging (Step Back is Ctrl+Alt+I on Linux; the other two keep
  their Alt+Shift keys);
- Computer / Drive 8, when the program can be debugged in the drive (see
  "Debugging drive code");
- at the right end a button that shows or hides the debug panels (its tooltip
  gives the key).

The state (running, or where it stopped) is at the left of the status bar,
which is tinted while the session lasts. Hover a button for its command and
its key in your keymap; the status bar no longer spells out the keys. A
button that cannot act now (a step while the program runs) is dimmed. In a
narrow window the buttons show only their icons. The buttons run the same
commands as the menu and the keys below.

**Stepping:** Step Over F10, Step Into F11, Step Out Shift+F11, Run to Cursor
Ctrl+F10. On a Mac: Cmd+Alt+O, Cmd+Alt+I, Cmd+Alt+U and Cmd+F10 (the F-keys
work too where macOS leaves them; F11 is Show Desktop there). In C and Prog8 files the steps work by source line when the debug
information has a line map, otherwise by instruction. BASIC programs step line
by line and stop at BASIC errors (`?SYNTAX ERROR` shows the error and line).
The status bar says why the program stopped (breakpoint, watchpoint, step,
BRK, IRQ, NMI, illegal opcode, raster line, BASIC line, BASIC error).

**The debug dock** (`View > Toggle Debug Panels`, shown while a session runs)
has its panels in five groups. The first row of the dock has the groups, each
with an icon and, where there is something to count, a badge; the second row
has the panels of the selected group and, at its right end, the actions of the
panel shown (Go to address, Add watchpoint, Save snapshot, Reset counts and so
on). When the row does not fit the width, the panels and actions that do not
fit go into the `...` menu at the end of the panel tabs; in a very narrow dock
the groups show only their icons. A group remembers the panel it showed last,
also in the next session and after a restart.

| Group | Panels |
| --- | --- |
| CPU | Call stack, Disassembly, Variables, Watch, Breakpoints (with watchpoints and log lines) |
| Memory | Memory, Screen, Graphics, Heat map |
| Chips | I/O, SID, VIC lines |
| Profiling | Profiler, Raster timeline, Coverage |
| Time travel | History, Rewind, Snapshots |

| Panel | What it shows |
| --- | --- |
| Registers | the register cards; this tab appears only in a dock too narrow for the registers column, which the other panels show at their left (below) |
| Call stack | JSR return addresses mapped to labels and C functions; a double click or Enter on a row shows its source or bytes, `Measure` measures the routine of a row |
| History, Profiler, Coverage (lists) | a click selects a row; a double click or Enter goes to its source or bytes. A new stop clears the selection of these lists and of the Call stack, and Enter scrolls a selected row that is out of view into view before it acts |
| Disassembly | from PC, with source lines and labels. The row of the program counter has an orange tint, a bar on its left and the `>` mark; the row the keyboard is on has the usual selection fill, so the two can be told apart (a screen reader says "Program counter" on the PC row) |
| Memory | hex and PETSCII/screen code, editing bytes in place, changes since the last stop |
| I/O | registers of VIC-II, SID, CIA 1 and 2 and `$01`, broken down into bits |
| Screen | the C64 screen rendered from memory at the stop, with sprites and border |
| Variables | one tab with a switch, Locals, Globals or All (Left and Right arrow keys move it; the tab remembers the last choice). Locals: locals and parameters of the C function the program is in (also shown when the pointer rests on the name in the source). Globals: C globals and static locals, BASIC variables; in machine code the symbols around PC, where one click on a symbol shows its address in the Disassembly tab. All: Locals and Globals in one scrolling list with a heading for each |
| Breakpoints | breakpoints and watchpoints, as above |
| History | the last N instructions before the stop (`debug.history_length`), with source |
| Profiler, Raster timeline, Coverage | [section 12](#12-profiler-and-raster-timeline) |
| SID | decoded registers of the project's SID chips ([section 15](#15-music-and-sid)) |
| Watch | watch expressions evaluated at every stop (below) |
| Heat map | reads, writes and executes per address (below) |
| Graphics | memory drawn as characters, sprites or bitmaps (below) |

The Variables scopes have commands too (`Debug Panel: Variables (Locals)` and `(Globals)`) that open the tab with that scope; `Debug Panel: Variables` opens it with the last scope. `Debug Panel: Registers` shows the registers column, or the Registers tab in a narrow dock.

Every panel has a command, `Debug Panel: <name>` in the command palette (in `Debug > Panels` the rows carry the tab names without the prefix, no default key), that shows the dock, selects the panel's
group and the panel. The five groups have keys: Alt+Shift+1 to 5 (Cmd+Alt+1 to
5 on a Mac) show CPU, Memory, Chips, Profiling and Time travel with the panel
each showed last, in both keymap presets (Alt+1 alone is the explorer in the
JetBrains preset). A panel with nothing to show says so with an icon, one
sentence and, where there is something to do, a button: the Breakpoints panel
names the key of Toggle Breakpoint in the keymap in use, Snapshots the keys of
Save and Restore Snapshot, Watch offers Add expression; while the program runs
the panels that wait for a stop offer Pause. A dock kept after its session
(with the profiler's results) shows the other panels with a Debug button.

**Registers** are cards at the left of the dock: a header naming the CPU
(`Registers`, or with drive debugging `Computer — 6510 CPU` and
`Drive 8 — 1541 CPU`), the registers in hex and decimal, the flags
`N V - B D I Z C` as cells that are filled when set, and the raster line and
cycle. A value that changed since the last stop is drawn in the theme's
Changed colour on a tint of it; a changed flag has a ring. Click a register to
edit it, a flag to flip it (the drive's registers are read only). In a wide
dock the cards stand side by side; in a dock narrower than about 90 columns
the registers column gives way and a Registers tab appears in the CPU group
and shows the cards. The chevron at the right end of the header collapses the column to a
thin strip (a click on the strip brings it back); PageZero remembers the
choice per panel with the session, so the stack can have the column and the
pictures not.

**The height of the dock.** Drag the thin bar between the editors and the dock
to trade editor lines for dock rows; double-click it for the default height.
Focus the bar with Tab and use Up and Down (Shift for four
rows at a time). The dock keeps at least six rows and at most 60 % of the
window column. The height is remembered with the session.

**The dock from the keyboard.** A command that opens a panel puts the keyboard
in it; Escape, Tab or Shift+Tab give it back to the editor, and View > Focus >
Focus Debugger Dock brings it back. The lists (Call Stack, History, Profile,
Coverage, Rewind, Snapshots, Disassembly, I/O, Variables, Watch,
Breakpoints and the VIC lines table) work the same way: Up and Down select a
row, Page Up and Page Down move a page, Home and End go to the first and last
row, and Enter does what a double click does. The selected row has the
selection colour. Per tab:

- Breakpoints: Enter or Space switches the point on or off, Delete removes it.
- Watch: Enter edits the expression, Delete
  removes it.
- I/O: Enter or Space opens or closes a register's bit fields.
- Disassembly: Enter shows the source line, or the address in Memory when the
  row has no line; M marks the row as data, code or text. Down on the last row
  and Up on the first scroll the listing; Page Up and Page Down scroll a page;
  Home follows PC again.
- Variables, Locals and Vars: the rows can be selected; Enter jumps to the
  address of a symbol row. The values are read-only, so there is nothing else
  to act on.
- Registers: Up, Left, Down and Right move over the registers and then the
  eight flags; Enter edits the register or flips the flag.
- VIC lines: Enter jumps to the source line or the code of the write; the
  selected line shows in the information line, as under the pointer.
- SID and Gfx: Up and Down scroll a row, Page Up and Page Down a page; Home
  and End go to the ends (in Gfx: address $0000 and the last page).
- Screen and Heat map show a picture only; they have no keys. In the heat map
  the pointer picks the address.

**Memory address field and paging.** The first row of the Memory tab is its
header: type an address in the field and press Enter. It takes `$c000`,
`0xC000`, a decimal number or a label; a text that is no address is reported
and the view stays. The field follows the view while you scroll; the panel's
`Go to address` action and a click on the first address put the keyboard in it,
and Escape gives the keyboard back. Page Up and Page Down move the view by a
page (the rows shown), Home goes to $0000 and End to the last page. With the
editing cursor on a byte the same keys move the cursor: by a page, to the start
and to the end of its row.

**Editing memory in place.** In the Memory tab, click a byte (or a character in
the PETSCII column) while the program is stopped: the byte gets a cursor, and
hex digits typed now replace it, two digits per byte. The byte is written to the
emulator when the second digit is typed and the cursor moves to the next byte.
The arrow keys move the cursor by byte and row and scroll the view; Tab switches
between the hex and the PETSCII column, where a typed character is written as
the PETSCII code that the column shows for it (capitals; characters that have no
code do nothing). Backspace takes back a half typed byte or moves left. Escape
drops a half typed byte, a second Escape leaves the editing; Enter writes a half
typed byte as `$0n` and leaves. Keys that are not hex digits do nothing. `Cmd+Z`
(`Ctrl+Z` elsewhere) and `Edit > Undo` and `Redo` take back and redo the memory
edits (the last 64 of the session, of up to 4096 bytes each, also those of `Type
bytes`; the old bytes outside the view are read from the machine first, and a
write of more bytes asks first, since it cannot be undone) while the memory
cursor has the keyboard. A new write drops the Redo steps. The steps go when the
program runs, steps or is rewound, since the program may have changed those
bytes. The dock says which bytes were put back for a few seconds, and the source
text is not touched. In the I/O area ($D000 to $DFFF) Undo writes back the value
that was read, which may differ for a register; the message says so. The Memory
tab edits the CPU view: a write in a ROM area patches the ROM, and the RAM under
it is not shown. A memory edit at the newest Rewind point replaces that point
(Rewind to it later shows the state after the edit); memory Undo brings the old
bytes back. When Rewind stands at an older point, a write asks first, because it
discards the later Rewind points (writing the past drops the future, as running
does); Cancel is the default. A write that fails shows the reason in the dock's
status line and the byte keeps the value it was read with. While the program
runs, and for the drive's memory, the bytes are read only; a click says so. The
`Type bytes` action of the panel keeps the one-line prompt for typing several
bytes separated by spaces at the cursor (or at the first address of the view).

**Watch expressions.** The Watch tab keeps a list saved with the project. An
expression is underlined and lights up under the pointer: click it to edit it. Click
`Add expression` (the panel's action) and type an expression, optionally followed by a comma and
a format: `counter` (a C variable: its value), `&counter, hex` (its address),
`b($d020)`, `w(ptr)`, `sb(x)`, `sw(x)` (byte and word, signed), `p($fb)` and
`pw($fb)` (through the pointer stored at `$fb`), `b(w($fb)+Y)`, `label+3`,
`lo(x)`, `hi(x)`, the registers `A X Y SP PC P`, and `+ - * / % & | ^ ~ << >>`
with brackets. Numbers are `$hex`, `0x`, `%binary` or decimal. Formats: `hex`,
`dec`, `sdec`, `bin`, `bcd`, `flags`, `addr` (with the label), `petscii`,
`screen`, `byte`, `word`, `long`, and ones that read memory at the value:
`bytes8`, `words4`, `pet16`, `scr40`, `float` (a CBM floating point number).
A symbol that is a C variable of 1, 2 or 4 bytes is its value, any other symbol
its address. Values that changed since the previous stop are highlighted; a
bad expression shows its error in the row. At most 64 watches, 256 characters
each, 32 memory reads per evaluation.

**BASIC variable watchpoint.** In the Breakpoints tab, `[+ Watch]`, type a
variable (`A`, `N%`, `NAME$`, `A(3)`, `B%(1,2)`; only the first two letters
count, as in BASIC) or `var NAME` in any program. The variable need not exist
yet. PageZero finds its storage in the BASIC variable table when it is
created and follows it when BASIC moves the table. The program stops at the end
of the statement that changed the value (a float is stored byte by byte), the
status says "BASIC variable changed" and the stop is shown at the BASIC line.
Storing the same value is not a change. Works for simple, integer, string
(compared by its characters) and array elements. BASIC extensions (Simons'
BASIC and the like) add statements through the vector at `$0308`; the watch
hooks BASIC's statement loop before that vector and reads the standard
variable pointers (`$2D` to `$32`), so it works with them. This is checked with
a program that takes the vector over (`TestRealBasicVarWatchWedge`); a real
dialect was not run, because the cartridge images are the user's own and none
was at hand. A dialect that moves the variable table or replaces the BASIC loop
(TSB) is not covered.

**Data marking.** In the Disassembly tab click an address and type `data`,
`word`, `text` (PETSCII), `screen` (screen codes), `code` or `clear`, optionally
followed by an end address, `+length` or `start-end` (`text +16`,
`word $c010`). Marked ranges are shown as `.byte`, `.word`, `.text` or `.screen`
lines and are saved with the project. `code` overrides data that a listing
reports. `Go to address` (the panel's action) shows the disassembly from any address, `Follow PC` goes back; the
wheel moves it.

**Heat map.** The Heat map tab draws the 64 KB as 256 by 256 pixels (row = high
byte), brighter for more. A segmented control above the picture picks the
layer (All, Writes, Reads, Executes, Exact exec, Changes, Exact writes), and
the line under it names it in full. The tab has no registers column (the map
needs the width), and the `Help` button opens the explanation of how the
counts are made. The layers:

- *sampled accesses* (all, writes, reads, executes: writes red, reads green,
  executes blue). VICE has no access counters, so these come from the CPU
  history before each stop (the last 8192 instructions), replayed on the 6502
  core with the registers recorded for each instruction. It is a sample of what
  ran, not a complete count; operands and pointers are read from memory at the
  stop. Needs VICE 3.10 (the history command with registers).
- *executes, exact (profiler, whole run)*: VICE's own profiler (`prof`) counts
  every executed instruction, so the numbers are exact and cost the emulation
  nothing measurable (0.1% in a measurement on the development machine). It is
  started with the debug session, so the counts cover the whole run, until a
  reset (`Reset counts` here, `Reset` in the Profiler tab: one shared
  profiler run). If the profiler was stopped, this layer starts it again when
  shown. Reads and writes cannot be counted exactly:
  VICE's `memmapshow` only keeps "ever accessed" flags, and Homebrew's x64sc
  3.10 is built without memmap support (the commands answer nothing).
- *changes seen (RAM polled)*: the bytes that differ between snapshots of RAM,
  taken at every stop and, while the program runs and this layer is shown, four
  times a second (a 64 KB read halts the emulator for the read; measured loss
  about 4% of the emulation, with nothing polled when the layer is not shown).
  It is a lower bound of the writes: a byte written twice between two
  snapshots counts once, one written back to its old value not at all, and
  only RAM is seen (not I/O).
- *exact writes (watchpoints, chosen range)*: an opt-in layer that counts every
  store to a small range, none sampled. Click `[Exact range: ...]` and type the
  range (`$c000`, `$c000-$c01f`, `$0400+40`; a label works too; at most 64
  bytes), then click `[Exact writes (watchpoints): off]` to switch it on. PageZero
  sets one VICE watchpoint per byte that counts and does not stop the program,
  and reads the counts at every stop. Only the range is drawn (dark red for
  zero writes, brighter for more) and hovering a byte of it shows its count.
  Only stores are counted (what VICE reports to a store watchpoint), not
  reads.

  This slows the emulation down: VICE tests every memory access against every
  watchpoint, so the cost grows with the range and with how much the program
  writes (a loop that stores often to a 64 byte range can cost a noticeable
  part of the speed; keep the range small). The watchpoints exist only while
  the layer is on and the Heat map tab is shown; they are removed when you
  switch it off, change tab, stop the debug session or when the emulator
  ends. The counts of a range go on when you come back to the same range; a
  new range or `Reset counts` starts from zero. The setting is not saved
  with the workspace, so a session always starts with the sampling mode.

Hover shows all the counts of an address, a click opens it in the Memory tab,
`Fade old counts` (an action of the panel row) dims the sampled and changed counts at each stop, `Reset counts`
clears them (and restarts the profiler).

**Memory as graphics.** The Graphics tab draws memory at an address as
characters, sprites or a bitmap, hires or multicolour, in C64 colours; the
wheel moves by one row. Click the mode, address, size and colours to change them;
for bitmaps the colours can come from a screen matrix address and colour RAM.
It is read again at every stop, so stepping shows the picture change. The Heat
map's `Show` and `Fade old counts` and all the Graphics settings are saved with
the workspace. In a narrow window (under 110 columns) the registers give way on
the Heat map and Graphics panels so that the picture and its settings fit.

**Measuring.** `Debug > Reset Stopwatch` and the cycle stopwatch show cycles,
raster lines and frames between stops. `Debug > Measure Function` (cursor on a
function or label) runs it with a breakpoint at its entry and its RTS and
reports cycles, raster lines and frames (the average over
`debug.measure_calls` calls); F6 cancels.

**Going back (rewind).** In a VICE debug session of machine code or BASIC,
PageZero records a VICE snapshot at every stop and every second while the
program runs, and can go back:

- `Debug > Step Back` (Alt+F11; JetBrains keymap Alt+Shift+F7; Ctrl+Alt+I on
  Linux, where the window manager takes Alt+F11; macOS Cmd+Alt+Shift+I) undoes one instruction; in a BASIC program it goes back to
  the start of the previous line.
- `Debug > Reverse > Undo Last Step` (Alt+Shift+F11, Cmd+Alt+Shift+U on a Mac; the Undo Step button of
  the debug toolbar) goes back to the stop before the current one, however far
  the last command went: a Step Over of a long routine, a Continue to a
  breakpoint or a Step Back. Press it again to go further back. It says so when
  no earlier stop is recorded.
- Without rewind (the session is not a VICE session of machine code or BASIC,
  or `[debug] rewind` is off) the toolbar keeps a greyed Step Back whose tooltip
  says why and how to turn rewind on.
- `Debug > Step Back Over` (Alt+Shift+F10; JetBrains Alt+Shift+F8; macOS
  Cmd+Alt+Shift+O) goes back over a subroutine that has just returned (to its
  JSR) or an interrupt that has just ended; elsewhere it is Step Back.
- `Debug > Run Back to Cursor or Breakpoint` (Alt+Shift+F5; JetBrains
  Alt+Shift+F9; macOS Cmd+Alt+Shift+R) goes back to the last time the
  program was about to run the cursor's line or hit an enabled breakpoint or
  watchpoint. It searches at most about 20 seconds of C64 time back. With a
  load or store watchpoint, a condition or a BASIC line breakpoint enabled it
  has to stop at every hit on the way and is much slower in a busy loop.
- The **Rewind** tab of the dock (`Debug > Rewind List`) lists the recorded
  points, newest first, with the cycle, PC, why it was recorded and the
  source line; `>` marks where you are. A click selects a point; a double
  click or Enter goes there exactly.

After going back, the registers, memory, disassembly and source line show
the machine as it was; running or stepping from there continues from that
point (the recorded points after it are dropped). Going back to an
instruction between two recorded points replays the program from the
earlier point at full speed; this is exact unless something came from
outside the machine since then: keys typed or a joystick moved in the VICE
window, or a change made in VICE's own monitor or menus. PageZero checks
the registers and the cycle after every replay; if they differ it says the
replay diverged and stays where it was. The snapshots are files in a private
temporary folder (about 190 KB each for a C64 with the 1541 emulated),
deleted when the session ends; `[debug] rewind_memory_mb` (default 64)
bounds them and `[debug] rewind = false` turns rewinding off. The profiler
counts replayed instructions again, and Run Back ignores ignore counts.
Not available for the Commander X16, the MEGA65 and the guest languages.
Design and measurements: [`docs/reverse-debugging.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/reverse-debugging.md).

**Known limits.** cc65 stack locals are found by running the start of the
function on a copy of memory (both ways of each branch, see
[`docs/c-compilers.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/c-compilers.md)); the variables of a nested block are not in cc65's debug
file and have no row. oscar64 locals on its software stack (recursive
functions, large frames) and llvm-mos locals are shown from the first line of the
function until its epilogue.
Optimised builds cannot step into calls the compiler inlined. DASM has no debug
information. A debugger cannot see which cartridge bank is switched in.

**Renaming files while debugging.** Renaming or moving a file in the explorer
moves its breakpoints and updates the debug information of the session, so the
program keeps stopping on the same lines. Paths in `pagezero.toml`, `vars.toml`
and the game tests are updated too, and the status line says what could not be
(see the Explorer in section 9).

### 11.1 Debugging drive code

A fast loader or a disk copier runs part of its code inside the 1541: the C64
sends it to the drive's RAM with `M-W` and starts it with `M-E`. PageZero can
debug that code at source level.

**Mark the drive code.** Put the drive part in files of its own and assemble it
at the drive's address. Open the file and use `Debug > Drive 8 (1541) > Mark
File as Drive Code (1541)` (the same row is in the context menu of the file's
tab; it reads `Unmark...` for a marked file). PageZero writes the name into
`pagezero.toml` with a minimal edit (comments and line ends stay) and reloads
the project; a list it cannot edit safely (spread over several lines) is left
alone and the status bar says to edit it by hand. The mark counts from the next
debug session. `Debug > Drive 8 (1541) > Switch Debug Target (Computer or
Drive)` (and the Computer / Drive 8 buttons of the debug bar) pick the CPU the
debugger shows. The program itself uploads and starts the drive code (`M-W`,
`M-E`). By hand, the same is:

```toml
[debug]
drive_code = ["src/drive.asm"]
```

```asm
drvcode
!pseudopc $0500 {           ; ACME and zpasm; 64tass: .logical $0500 ... .here
!source "drive.asm"
}
```

The whole file is drive code: its lines map to drive 8's addresses and not to
the computer's. A breakpoint on such a line is a drive breakpoint: a square
in the gutter and `[8]` in the Breakpoints panel. Breakpoints are saved with
their drive.

**The debugger follows the program.** When a drive breakpoint stops the
program (or a step of the drive ends), the target becomes that drive by
itself: the editor opens the drive code on the drive's line, the Registers
panel is titled "Drive 8 — 1541 CPU", the toolbar's Drive 8 button is
selected, and the status bar says "Debugging drive 8 (1541 CPU)" with the
drive's PC. Both CPUs' positions are marked in the editor: the drive's line
has a teal band and a filled teal arrow, the computer's line (when its file
is open, for example in a split) a hollow yellow arrow. A stop of the
computer makes the computer the target again.

**Switch the target.** The Computer and Drive 8 buttons of the toolbar,
or `Switch Debug Target` (palette, Debug menu; it goes round Computer,
Drive 8 and Drive 9 when attached), show the other CPU while the program is
stopped; the editor jumps to that CPU's line at once. While a drive is the
target:

- the Registers panel shows the drive's CPU (read only);
- the disassembly starts at the drive's PC, with the drive code's lines;
- the memory view shows the drive's memory, and hover and F1 explain it with
  the 1541 documentation: VIA 1 ($1800, serial bus) and VIA 2 ($1C00, disk
  mechanism) with every bit, the job queue ($00-$05) and its job codes, the
  DOS zero page, the buffers $0300-$07FF and the DOS ROM;
- Step Into, Step Over, Step Out, Continue and Run to Cursor act on the
  drive. A step lets the whole machine (computer and drive) run until the
  drive has executed one instruction; VICE always runs both CPUs together.

The screen, I/O, SID, stack and variable panels keep showing the computer.

**Requirements.** Drive debugging needs VICE's true drive emulation for the
drive. When it is off, PageZero offers to turn it on for this session (your
settings stay as they are). It works for machine-code programs on the C64; it
is not available for BASIC, guest languages, the X16 or the MEGA65.

**Limits.** VICE's binary monitor lets the drive catch up with the computer
before every command it receives, so PageZero reads and steps the drive
through the text monitor. Some actions taken while stopped in drive code
(changing breakpoints, reading the computer's memory, switching to the
computer) still go through the binary monitor and let the drive run on a few
cycles to a frame; the registers shown are those of the stop until the next
one. While stopped in drive code PageZero disables the drive's breakpoints and
enables them again when the program resumes, so a breakpoint on a tight loop
(`JMP *`) cannot block the monitor. Drive memory cannot be edited. The C64 side and the drive code may not
use the same addresses for their own lines in one build: an address belongs
to one line.

### 11.2 Record Animation

`Debug > Record Animation…` (`debug.recordCapture`, also in the command
palette) records the screen of the running program as an **animated GIF** or a
**sequence of PNG files**. A question asks for the length (1 to 30 seconds;
the box remembers your last choice and starts at 3 s), the frames per second
(50, 25 or 10 on a PAL machine; 60, 30 or 10 on NTSC), the format and whether
to keep or crop the border. The recording runs in the background: the status
bar shows the frames and the time. Cancel there asks first, because a
recording cannot be repeated exactly: **Keep recording**, **Stop and save**
or **Throw away**. `Debug > Stop Recording Animation`
(`debug.stopCapture`) ends it early and keeps what was captured. When it is
done a toast says how many frames, how long, the real rate and the file size,
with **Show** to reveal the file or folder. Neither command has a default key.

Files go to `build/captures/` of the project (`capture-<date>-<time>.gif`, or a
folder `capture-<date>-<time>/` with `frame-0001.png`, `frame-0002.png`, ...).
Without a project a save dialog asks where; a PNG sequence then goes to a
folder named `<name>-frames`.

The command needs a VICE session of a C64 or C128 with the program running (not
stopped at a breakpoint). It reads the screen through the emulator's monitor,
which stops the machine for a moment at every frame, so the rate you pick is a
wish: the real rate is lower and the toast tells it. Measured on a Mac with VICE
3.x (x64sc, PAL, border kept): asking for 50 fps gave about 46 fps (a frame
every 22 ms). Every frame is stamped with the real time it was grabbed at, so
the GIF plays at the speed of the program, but the program itself runs a little
uneven while it is recorded. A GIF delay is at least 2 centiseconds. Frames are
streamed to the file, so memory use stays low; a GIF stores only the part of the
picture that changed. A recording ends and is kept at 64 MB of output, at 250
million pixels in all frames (use a lower rate or crop the border) or at 3600
frames. The colours are the Pepto palette.

### 11.3 VIC lines

The dock tab **VIC lines** shows what the VIC-II is told on every raster line of
one frame, and which code told it. It works in a VICE C64 or C128 session only;
on the VIC-20, Plus/4, X16 and MEGA65 the tab is absent and the command says so.
`Capture frame` (`debug.captureFrame`; the button of this tab and of Raster
timeline, `Debug > Frame Capture (Raster and VIC-II)`, the command palette)
records the raster timeline and then this table in one go, on a machine without
a VIC-II only the timeline; the status bar says it is capturing. `Debug > Frame
Capture (Raster and VIC-II) > Capture VIC-II Frame` (`debug.captureVICFrame`)
alone runs the program for one frame with a watchpoint on every store to
$D000-$D3FF: each write stops the program for a moment, so the frame is exact
but not real time. Your own breakpoints are off meanwhile and the program runs
on afterwards. The capture stops at 2000 writes or 20 seconds and then says it
was cut short.

The strip at the top has one column per raster line: border colour, background
colour, and below them a white mark for a line with a register write and a red
one for a line where the program set the raster interrupt ($D012). Hover shows
the registers of a line ($D011, $D016, $D018, the colours, bad line, sprites on
the line); a click opens the source line of the first write on it. The table
lists every line (or, with **Only writes**, every write) with the registers at
the end of the line, the flags (bad line, interrupt line, sprites on the line)
and the write: cycle, register, value, routine and source line. Click a row to
open that code (the disassembly when the code has no source line). **Copy**
puts the table on the clipboard as text. In a narrow dock the buttons and the
capture summary wrap onto a second row and the table moves down.

Limits: the interrupt line is known only where the program writes $D012 during
the frame; a write by a read-modify-write instruction is read back from the
register.

## 12. Profiler and raster timeline

![The raster timeline](https://raw.githubusercontent.com/pstankiewicz/pagezero/main/docs/images/timeline.png)

Both work on a running debug session (F5) and do nothing until you start them.
They are in the `Debug` menu and the dock tabs Profiler and Raster timeline.

- **Profiler:** VICE's profiler is started with the debug session (it costs
  the emulation nothing measurable), so let the program run, then `Stop Profiling
  and Show Result` (or `Show Profile So Far`). The tab says "Counting every
  cycle since the session started" while it counts. Its `Profile` button is
  one toggle: lit while the profiler counts, a click stops it and shows the
  result, the next click counts again. `Profile (Resets the Counts)`
  (the `Reset` button of the tab) while it counts is a reset: it clears the counts, and the Heat map's exact layer with them
  (one profiler run per session, read by both; the Heat map's `Reset counts`
  is the same action). VICE's own profiler counts every CPU
  cycle, so the result is exact (VICE 3.8 and later). The editor gutter gets a
  heat map, and the tab lists the hottest routines (click a heading to sort; a
  row selects it, a double click or Enter opens the source). A colour scale (cold to hot) at the right of the
  table's header shows what the editor's heat colours mean. `Copy Profile as CSV` copies the table. On a VICE
  without `prof` the profile is sampled from the CPU history and says
  "Sampled". Cycles that the VIC steals are not in the counts.
- **Raster timeline:** `Capture frame` (it also records the VIC lines, see
  [section 11.3](#113-vic-lines)); `Capture Raster Timeline` alone stops the
  program briefly several times (`profiler.timeline_captures`, default 4) and
  draws, for one frame, which routine occupies which raster lines (312 PAL, 263
  NTSC), cycle exact (needs VICE 3.10). Hover shows the routine and its lines; a
  click on a stage (a routine's block of lines) opens its source, or its bytes
  when it has none. With the keyboard in the dock, Up and Down select a routine
  row, Enter opens it, and Left and Right step the frame. A routine called
  `play`, or named after music or a player (or lying in a tune's memory), is
  shown as the music player with its lines per frame.
- The results stay after the session ends and are cleared with `Clear Profile`
  and `Clear Raster Timeline`, or when the code moves after a rebuild.
- Tunes of the project are known to the profiler: time in a tune's memory is

### 12.0 Small debug comforts

- **Window to the front:** when the program stops at a breakpoint, a
  watchpoint, a BRK or JAM, or a BASIC error, PageZero brings its window to the
  front, so you land in the editor and not in the emulator. Steps, pauses and
  the start stop do not. Switch it off with the row "Bring PageZero to the
  front at a breakpoint" in `File > Settings` (`raise_on_stop` in `[debug]`).
  It is best effort: macOS, Windows and X11 raise the window; a window system
  that refuses (some Wayland compositors, focus-stealing prevention) leaves it
  where it is, and nothing else happens.
- **Build while debugging:** the debug toolbar has a Build button (after Apply
  Changes). It builds and keeps the session running.
- **Problems panel:** a failed build opens it; the next clean build closes it
  again unless you used it in between (clicked, toggled or opened it yourself).
- **Memory editing** ends when the byte cursor loses the keyboard focus (a click
  in the editor or elsewhere); a half typed byte is dropped.
- **Hover in drive code:** with the Computer as the debug target, an address in
  a drive code file says it is in the drive's memory instead of showing a value
  read from the computer. Choose Drive 8 as the target to read it.
- **Break When Changed** also works while the program runs: the monitor halts
  the program for the moment it installs the point and lets it go on; the
  status line says the program keeps running and stops at the next write.
- Toasts float over the editors and stay above the debug dock, so they never
  cover the dock's buttons.

### 12.1 Code coverage

Which source lines ran during a debug session. the `Record` button of the Coverage tab (one toggle: a click
starts, the next click stops and reads the result; `Debug > Record Code
Coverage` and `Stop Recording Code Coverage` do the same) restarts VICE's profiler (so the Profiler tab's counts and the Heat map's exact
layer start again with it; the Coverage tab says so before you start, and with a result on screen it
says that Record discards the result, in a note and in the button's
tooltip), let the program run through what you want to test,
then click Record again (or `Stop Recording Code Coverage`) to read every instruction
that ran. The commands are also in the palette; they have no default key.

- **Gutter:** a thin green bar next to the line number for a line that ran, a
  red bar for code that never ran, nothing for lines without code.
  `View > Show Code Coverage` hides and shows the bars. They go off when a
  rebuild moved the code.
- **Summary:** the Coverage tab lists every file with its percentage of code
  lines that ran and the total; a double click or Enter opens the file at its
  first line that never ran. A stop also writes `build/coverage.info` in LCOV format
  (project-relative paths, one `DA:line,count` per code line, where the count
  is the highest execution count of an instruction of the line), which genhtml,
  Codecov and similar tools read.
- **Data source and its limits:** the exact execution counts of VICE's
  profiler (`prof flat` and `prof disass` for every function that ran, up to
  2048). Nothing that ran is missed (no sampling), but it needs VICE 3.8 or
  later: on an older VICE coverage says so and does nothing. Cycles of
  interrupts are counted too. The profiler counts what runs from the CPU's
  point of view, so code that is copied and run elsewhere (self-modifying or
  relocated code) is attributed to the addresses it ran at; a line of the
  build whose bytes moved will show as never run.
- **What is a code line:** a line the debug information gives addresses to,
  except lines marked as data (64tass), lines whose text is a data directive
  (`!byte`, `.word`, `.text`, `dc.b` and the like) and BASIC lines: the BASIC
  interpreter runs, not the program's bytes, so BASIC programs have no
  coverage. A line with several pieces (a C statement, a macro) ran when any
  piece ran. It works with every toolchain that gives line information (zpasm,
  ACME, 64tass, KickAssembler, ca65, DASM, C through cc65, oscar64 and
  llvm-mos, Prog8) and on the C64, VIC-20, Plus/4 and C128.
- **Cost:** nothing while it is off (the profiler runs from the start of the
  session anyway, with no measurable cost). The read at Stop halts the
  emulator for one monitor command per function that ran, typically well under
  a second; the program goes on afterwards.
  attributed to the tune.

### 12.2 The Flow view

`View > Panels > Flow` (`view.flow`, also in the command palette) opens a
bottom panel with the call graph of an assembly program and the chain of its
raster interrupts. `flow.refresh` ("Refresh Flow") builds the graph again.
The command is disabled with a reason when no project is open, or when the
project has no assembly file or assembly build to read ("Flow needs an
assembly program ...").

**What is read.** The graph comes from the built-in assembler's result for the
shown assembly file (or the source of the first assembly target), including
unsaved edits, the way the gutter columns are made. When the built-in
assembler cannot read the program (an external assembler such as KickAssembler
or ca65, or errors in the source), the program file and the debug information
of the last successful build are used instead; the line above the graph says
which source was used ("Source: built-in assembler, main.asm" or "Source: last
build with ..."). From the build, bytes that the address map marks as data are
skipped; ACME and some others do not mark data, so data inside code can show
up as odd instructions. The graph is built on a goroutine when the view opens,
after a build and after a save of an assembly file while the view is open; a
hidden view does no work.

**Routines.** A routine is a global label that is the target of a `JSR`, the
program start (the `SYS` target of a BASIC stub at `$0801`, else the first
instruction), the target of an interrupt vector store, or the target of a
`JMP` that no code falls into (it follows an `RTS`, `RTI` or `JMP`, or a gap).
A routine runs from its label to the next one. Bytes and cycles are the sums
over its instructions; cycles are the base counts, every instruction counted
once, so a loop is not multiplied.

**Edges.**
- A solid line is a `JSR`.
- A dashed line is a `JMP` to another routine (a tail call).
- A thick orange line is "sets the vector": the routine stores the address of
  a handler in `$0314/$0315` (KERNAL IRQ), `$0316/$0317` (BRK), `$0318/$0319`
  (KERNAL NMI), `$FFFE/$FFFF` (hardware IRQ) or `$FFFA/$FFFB` (hardware NMI).
  The address is found from immediate loads (`lda #<irq`, `ldx #>irq`, also
  through `tax`, `tay`, `txa`, `tya`) followed by the stores. A store of only
  the low byte (handlers in one page) takes the high byte from the latest
  earlier store to the same vector. A vector set to an address outside the
  program (for example `$EA31`) is shown as a routine outside the program.
  Calls through a pointer, `JMP (addr)`, indexed stores and values computed at
  run time are not followed.

**Layout.** Routines are in columns from the entry points on the left, by the
longest path with the edges that close a cycle left out, ordered in each
column by the average row of the neighbours. The layout is the same every
time. At most 400 routines are shown; a box "More routines: N" at the bottom
shows 400 more (click it, or press Enter with nothing selected). Finding a
routine that is hidden shows it.

**Interrupt chain.** The strip on the right is one video frame (PAL 312 lines,
NTSC 263; the PAL/NTSC button switches). Each handler is a mark at the raster
line the installing code stored in `$D012` (the store nearest to the vector
store in the same routine; bit 8 from the nearest `$D011` store, else the
latest earlier one), in the order the handlers chain, for example
"1. irq1 50", "2. irq2 200". When a raster timeline of the current build exists
(Profile), the measured first and last line of each handler is drawn as a bar
on the strip and written next to its mark. A timeline of an older build is not
shown, and the side list says so.

**Using it.**
- Click selects a routine; double click, or Enter, opens its source at the
  label. The side list shows the selected routine's role, file and line, bytes
  and cycles, measured lines, and every edge into and out of it; clicking a
  row selects that routine, so every routine and every edge can be reached
  without the graph. With nothing selected the list shows the interrupt chains.
- Arrow keys: Up and Down go to the previous and next routine in reading
  order (so all of them can be reached), Right goes to the nearest routine the
  selection leads to, Left to the nearest one that leads to it.
- Drag to pan, the wheel pans, Ctrl or Cmd with the wheel zooms, `+` and `-`
  zoom. `0`, `F` or the Fit button shows the whole graph, however small the
  text becomes. The buttons in the header do the same. Escape closes the panel.
- **On open.** If the whole graph fits with the text of a routine at 9 sp or
  larger (zoom 0.82 or more; 9 sp is still easy to read, and a smaller size
  makes the lines of a routine hard to tell apart), it opens fitted. A larger
  graph opens at zoom 1.0 (text 11 sp) at its entry points, and a line under
  the header says how many routines are outside the view. That line is a
  button: click it, or Tab to it and press Enter or Space, and the graph is fitted.
- The filter field highlights routines by name or file and selects the first;
  Enter in it goes to the next match.

*What was and was not verified.* Tested with synthetic sources (calls, tail
calls, KERNAL and hardware vectors, chained raster handlers with `$D012` and
`$D011`), a synthetic raster timeline, and both locales at narrow and wide
sizes. Not tried with the real ACME, 64tass, KickAssembler, ca65 or DASM
output, nor with a program run in VICE; the vector and raster line detection
is static and misses values computed at run time.

### 12.3 The Frame X-ray

`Debug > Frame Capture (Raster and VIC-II) > Frame X-ray` (`debug.frameXray`,
also in the command palette) opens a bottom panel that draws one frame of your
assembly program cycle by cycle: one row per raster line and one column per
cycle (63 by 312 on PAL, 65 by 263 on NTSC), coloured by who has the bus.
`xray.refresh` ("Refresh Frame X-ray") runs the program again. The commands are
disabled with a reason when no project is open or the project has no assembly
program to read.

**It is a model, not VICE.** VICE's monitor can stop the machine and read memory
but cannot say what the chip did in a given cycle, so PageZero runs the program
on its own model: the built-in 6502 core and a model of the VIC-II bus timing
(PAL 6569 and NTSC 6567R8). The panel says so in its first line and in the empty
state. It shows who has the bus; it draws no pixels, sprites or screen. What the
model contains and leaves out, its sources and how it was checked against VICE
are in
[`docs/vicxray.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/vicxray.md).

**What is run.** The program comes from the built-in assembler's result for the
shown assembly file (or the first assembly target), the way the Flow view reads
it; with an external assembler the program file and debug information of the
last successful build are used, and the first line says which. The program
starts at its BASIC `SYS` address, or at its first instruction. The model has
no KERNAL or BASIC ROM: a program that calls ROM routines does not do on the
model what it does on a machine. The system interrupt comes from a CIA 1 timer
as on the machine, but its handler is a short stub. The run is on a goroutine
with a progress bar; Escape or the button cancels it. It runs again after a
build, after a save of an assembly file and when you change the frame or the
chip; a hidden view does no work.

**Colours** (the legend with the cycle counts is in the side list; the same
words are in the hover text and the status line, so colour is never the only
sign):

- green: the CPU reads;
- cyan: the CPU writes (a write is not held while the VIC has the bus; at most
  three in a row);
- orange: the CPU is held for a bad line (the three cycles of lead and the 40
  c-accesses, cycles 12 to 54 on PAL);
- purple: the CPU is held for sprite DMA;
- grey: the CPU did not run (it halted on a jam opcode).

**Layers** (buttons and keys 1 to 5): bad lines (a mark at the line number),
sprites (a stripe on the cycles with sprite pointer and data accesses), border
(blue for the side border, yellow for the top and bottom border), Raster IRQ
(a red frame where the raster compare sets its flag and a red bar where an
interrupt entry starts) and Writes (a dot in the cycle where the CPU writes a
VIC register).

**Reading a cycle.** Hover a cell for a tooltip, click it (or move with the
arrow keys) to select it: the side list then shows the line and cycle, the bus
owner, the VIC's accesses in both halves of the cycle, BA and AEC, the
instruction and its source line, and the flags and register writes of the
cycle. Enter, or a double click, opens the source of the instruction at the
cycle (a cycle with no source line says so).

In a narrow window (under 700 dp) the side list sits below the grid and
starts with the selected cycle. Besides its colour each owner has a pattern in
the cell when the cell is big enough: a dot for a CPU read, a bar for a write,
an upright bar for a bad line and a cross for sprite data.

**Keys** (with the panel focused): arrows move the selected cycle (Shift: ten
at a time), Home and End go to the first and last cycle of the line, Page Up
and Page Down show the previous and the next frame (frames count from the
start of the program; the first is frame 2, after the start-up), T switches
PAL and NTSC, 1 to 5 switch the layers, + and - zoom, 0 fits the width, Escape
cancels a run or closes the panel. The wheel pans, Cmd or Ctrl and the wheel
zoom, and dragging pans.

### 12.4 BASIC line profile

`Debug > Profiler > Profile BASIC Lines` measures where a BASIC program spends
its time, line by line. It works on the program that runs now:

- On the built-in emulator (the emulator panel, or a debug session on it) it
  is exact: every CPU cycle is counted for the BASIC line in CURLIN
  (`$39`/`$3A`), including the time in the ROM routines it calls and the
  interrupts, and each line counts how often it started (a NEXT or RETURN that
  goes on in the middle of a line does not start it). Time at READY and in
  direct mode goes to no line.
- Under the VICE debugger it is approximate: PageZero reads CURLIN every 20 ms
  and counts samples, so only the share of each line is known, not its
  cycles. A program waiting at READY keeps its last line in CURLIN, so stop
  the profile before the program ends. The panel, the tooltip and MCP say
  "approximate".

`Stop BASIC Line Profile` ends it. The gutter of the BASIC files then shows
the heat of each line (from the colour of a cold line to that of the hottest),
the tooltip of the cost columns gives its cycles, starts and percent, and the
`BASIC Profile` panel (a tab of the result area, `View > Show BASIC Profile
Panel`) lists the lines hottest first, with the source line of each (the
`.sbas` line for structured BASIC). A click on a heading sorts by that column
(again: the other way round), and `S` steps through the columns with the
keyboard; a click selects a line, a double click or Enter opens its source
line, Escape closes the panel. In structured BASIC the time is that of the
whole numbered line, which several source lines may share; the tooltip says
so. `By SUB` in the panel's header (or `P`) lists the time per `sub`,
`proc` and `function` of a structured BASIC program instead: the time of
the lines of its own block, so the SUBs it calls are not included, and its
entries (the starts of its first line); Enter opens its definition. `Clear
BASIC Line Profile` drops the result. The commands are off, with
the reason, when no program runs, when no profile runs, or when there is no
result. MCP agents use the same counts through `basic_cost` and `profile`
([section 3.5](#35-ai-agents-mcp)), which can also time the way between two
lines (`from` and `to`) on the built-in emulator; the editor has no span
marks.

## 13. Documentation of every memory cell

PageZero has built-in, offline documentation of all 65536 addresses of the
C64 (RAM, zero page, stack, vectors, screen, colour RAM, BASIC and KERNAL ROM,
I/O) with the meaning of every bit of a register and the role of a cell in each
`$01` configuration. The data is in English and Polish.

It is reached from any reference to an address, in every language:

- **F1** with the cursor on a number, a name, a label or a keyword opens the
  help panel with the full documentation (table of register bits, the eight
  `$01` settings with the power-on one in bold);
- **hover** shows a short form;
- the **context menu** has "Memory cell: $D020 EXTCOL" items for the
  references on the line.

A reference may be a number in any notation (`$D020`, `53280`, `0xD020`,
`%1101...`, `&HD020`), an expression (`$D000+32`), the cell's code name
(`EXTCOL`), or a constant, label, macro or `#define` that resolves to it,
including those of the C headers (`VIC.bordercolor`), Prog8 (`c64.EXTCOL`) and
the project's assemblers, and the arguments of BASIC `PEEK`, `POKE`, `SYS` and
`WAIT`. When a value cannot be known without running the program, the answer
says so and why, instead of guessing.

## 14. Graphics editors

![The sprite editor](https://raw.githubusercontent.com/pstankiewicz/pagezero/main/docs/images/sprites.png)

Graphics editors open as tabs. `Tools > Open Graphics File` (it has a `Browse...` button for the system file chooser; or File > Open,
or the explorer) opens a file by its extension: `.bin`, `.64c` (character
sets), `.koa`, `.kla`, `.koala` (Koala bitmaps), `.art`, `.hpi` (Art Studio
hires), `.ocp` (Advanced Art Studio), `.petmate` (PETSCII screens), `.spd`
(SpritePad sprites), `.ctm` (CharPad tile/map projects) and the FLI and NUFLI files of 14.1. A raw `.bin` that can be read in several ways asks what
it is, and PageZero remembers the answer for that file in the project's saved state (`Tools > Open Graphics File` asks again, to change it, and so does the `Change type` button of the hex tab of a file you answered "hex" for); a charset `.bin` may have any number of characters (N x 8 bytes, 1 to
256) and is saved with the same size (a size that is also a whole number of
sprites, such as 64 or 512 bytes, still opens as sprites). A raw sprite `.bin` is read as blocks of 64 bytes, or as blocks of 63 bytes when only that fits (315 bytes is 5 sprites) and is then saved the same way. A length that fits both, such as 4032 bytes (64 x 63 and 63 x 64), is always read as 64-byte blocks: nothing in the file or the project says which was meant.

Kinds of asset: charsets (hires and multicolour), text screens (standard,
multicolour and ECM), sprite sets (hires and multicolour, X and Y expansion,
animations with a frame timeline and ping-pong), and hires and multicolour
bitmaps. The editor enforces the real VIC-II colour limits per cell and
refuses what the C64 cannot show, saying which colours do not fit.

Tools: pencil, line, rectangle and ellipse (also filled), fill, select, copy,
paste, flip, rotate, colour swap, character and pixel grids, the raster
overlay, unlimited undo. Palettes: Pepto, Colodore and VICE.

**Layout of an editor.** Every graphics editor has the same parts:

- **The bar on top**: Undo and Redo, Copy, Paste, Clear and Swap colours, the
  character grid, the pixel grid and (bitmaps and text screens) the raster
  lines as toggles, the zoom (Zoom out, Fit with the zoom in use, Zoom in)
  and the display palette (click for the next one).
- **The tool palette** at the left of the canvas: the drawing tools as icons
  (pencil, line, rectangle, filled rectangle, ellipse, filled ellipse, fill,
  select), then Flip horizontally, Flip vertically and Rotate, then the four
  Shift arrows; a tile/map project adds the map tools (paint, rectangle,
  flood, select). Rest the pointer on a tool for its name and key.
- **Keys of the canvas** work while the editor has the focus (click it) and
  no text field is active; they take no Ctrl, Cmd or Alt, so the window's
  shortcuts keep their meaning:
  - Tools: `B` pencil, `L` line, `R` rectangle, `Shift+R` filled rectangle,
    `O` ellipse, `Shift+O` filled ellipse, `F` fill, `S` or `M` select.
  - `H` flip horizontally, `V` flip vertically, `X` swap the colours.
  - `1` to `8` select the colour slot in the order of the Colours list.
  - `G` the character grid, `Shift+G` the pixel grid.
  - `+` (or `=`) zoom in, `-` zoom out, `0` fit.
  - `[` and `]` the previous and next sprite or character (a text screen's
    pen character too); the tile editor keeps `[ ] , .` for its map.
  - With the Vim option (`gfxhjkl`) `h` and `l` move instead of flipping and
    drawing lines; `Y` flips horizontally and `N` picks the Line tool then
    (the tooltips show the keys). The keys do nothing in the middle of a stroke.
- **The properties panel** at the right: **Colours** lists the colour slots
  of the asset (for example Background, Multicolour 1, Multicolour 2 and
  Sprite colour or Char colour), each with its swatch, its colour's name and
  number. Click a slot, then one of the 16 C64 colours below it; a drawing
  slot also becomes the pen the left button draws with. In a bitmap the right
  button on a colour sets the paper. Under the colours are the options of
  the kind (a sprite's Multicolour, X2, Y2, Overlay, Multiplexer, Add sprite
  and Remove sprite; a charset's Multicolour; a text screen's mode and font;
  an FLI picture's view), the character sheet or the sprite list and the
  preview, and **Live in VICE** with its address. The panel scrolls with the
  wheel when the window is low.
- **The animation bar** under a sprite set: the animation (previous, next,
  new, delete), the frames (previous frame, play and pause, next frame), the
  speed in PAL frames as a stepper (minus, the value, plus; the wheel over
  the value steps it too), Ping-pong, and adding and removing frames, above
  the strip of the frames.

The C64 colours in the canvas, the swatches and the thumbnails are always the
palette's own; only the chrome around them follows the theme. Nothing is
drawn while you do not use the editor.

- **Edit data in source** (`Tools > Edit Data at Cursor in Graphics Editor`, F4):
  put the cursor in a `!byte` block, a C array or BASIC `DATA`, edit it
  graphically, and the change is written back to the same text with the
  directive, number format and comments kept (one undo step of the text). A
  `!binary` or `.incbin` reference edits the binary file itself.
- **Import a picture** (`Tools > Import Picture...`, Shift+F4): PNG, GIF or
  JPEG converted to hires or multicolour bitmaps, sprites or text modes, with
  palette matching (Lab colours), dithering (Floyd-Steinberg, Bayer 2, 4, 8,
  none), fit modes (inside, fill and crop, stretch), and an error figure
  before you apply. The dialog has one labelled row for each choice (Convert
  to, Palette, Dither, Fit, Background); a row that does not fit goes on in a
  second line. Text import needs the character ROM from your VICE.
  - The dialog remembers its choices (target, palette, dither, fit,
    background, sheet cutting) until you quit, so the next import starts with
    them.
  - `Sprite sheet` and `Sprite sheet MC` cut a picture into cells of 24x21
    pixels, row by row, and make one set of sprites from them. The `Sheet` row
    sets the offset of the first cell and the gap between cells (0 to 255
    pixels, in steps of 1 and 8, the same in both directions); the result line
    says how many cells the picture gives. Frames at the end that have no
    pixel are dropped. The multicolour and background colours of a set are
    shared, so those of the first frame are used.
  - `Apply` of a new sprite set or bitmap opens the Save strip with
    `assets/<picture name>.spd` (`.koa` for a multicolour bitmap, `.art` for a
    hires one). After the save the toast offers `Insert !binary at cursor`; for
    a bitmap in a C64 project it also offers `Show in VICE`, which writes the
    program that displays the picture to `build/<name>.prg` and starts it. An
    import into an editor that is already open changes that editor and does
    not ask.
- **Live edit in VICE:** with a running program, enable `Live in VICE`, give
  an address (or a label of the last build), and each change is written to the
  emulator's memory.
- **Keyboard and palette**: everything the mouse does in a graphics editor has
  a key, and the palette has `Graphics: Shift Left/Right/Up/Down`, `Graphics:
  Next Colour`, `Graphics: Previous Colour` (the chosen colour slot) and
  `Graphics: Toggle Multicolour` (a character set, or the shown sprite). See
  section 14.7.
- **Export as PNG** (`Tools > Export Graphics as PNG...`).
- **Sprite pointers** (`Tools > Export Sprite Pointers...`, for a sprite set): a tool
  dialog with its own fields: the address of the sprite blocks (a multiple of
  64, all in one 16 KB VIC bank; a label works), what to write (the pointer
  table, one `lda #`/`sta` pair per sprite, or the table with a copy loop),
  the screen memory address (the pointers are at `screen + $03F8`), the first
  hardware sprite, a name and the syntax (the current file's by default; the
  assemblers, C and BASIC). The pointer of a sprite is its address inside the
  bank divided by 64. `Insert` puts the text at the cursor of the code file you
  last edited (also while the sprite tab is shown) and `Copy` copies it. A
  file name in the last field also writes the table there (`.bin` raw bytes,
  `.c` and `.h` a C array, anything else assembler lines). A block that is not
  aligned or crosses a bank is refused in the dialog, with the reason. The
  code sets at most 8 sprites.
- **Sprite animation table** (`Tools > Sprite Animation Table...`): the frame
  table of one animation of the shown sprite set: the pointers in playing order
  (a ping-pong animation is unrolled), a delay for every frame in 50 Hz frames
  (0 takes the animation's speed), the number of frames, and a loop byte: the
  index the player continues at after the last frame (`0`), or `$FF` to stop on
  the last one. Insert and Copy work as above. The player is yours: advance the
  index when the delay has counted down, and write the pointer at
  `screen + $03F8`.
- **Sprite multiplexer skeleton** (`Tools > Sprite Multiplexer Skeleton...`):
  writes a template for 9 to 64 virtual sprites in an assembler dialect (not C
  or BASIC): arrays for X, Y and pointer, an insertion sort by Y, and a raster
  interrupt that gives the sprites to the 8 hardware sprites in Y order. It is
  a **starting point, not a finished engine**: the first lines of the text list
  its limits (the sort and the interrupt share the order table, sprites must be
  21 lines apart per slot). It sets the X high bit of each sprite (`spr_xh`,
  written to `$D010`) and hands out the next sprite at once when the interrupt
  runs on a raster line of 256 or more. Fill in
  the field `New file` to write it to a new project file (never over an
  existing one) and open it, else it is inserted at the cursor.

### 14.1 FLI pictures

FLI pictures change the colours on every raster line. PageZero reads and
writes the files of the original editors:

| Mode | Files |
| --- | --- |
| AFLI (hires, 2 colours per 8x1 pixels) | AFLI-editor `.afl`; Crest's Hires FLI Designer `.hfc`, `.hfd` |
| FLI (multicolour) | FLI Designer `.fli`, `.fd2` (`.fli` files load at $3C00 or, from FLI Designer 2, at $3FF0); FLI Graph `.bml` (and `.fli`, also packed), with a background colour per line |
| IFLI (two multicolour frames shown alternately) | Gunpaint `.gun`, `.ifl` (background per line); Funpaint 2 `.fun`, `.fp2` (also packed) |
| NUFLI (hires with sprites under and over the picture) | NUFLI Editor `.nuf`, `.nup` |

Hires FLI Designer pictures are 112 lines high (as RECOIL shows them), and
the files point a sprite over the FLI bug; PageZero reads and writes all
200 lines the file holds and shows the bug as the C64 does without it.

A file that was not changed is saved exactly as it was read; spare bytes in
the files are kept. FLI Designer, AFLI-editor and Funpaint files have a black
background, so a picture with another background cannot be saved in them.

Rules the editor enforces, because the C64 works so:

- The first three character columns of every line are the **FLI bug**: the
  VIC-II cannot read the colours there. They show light grey (AFLI) or the
  background (multicolour), and you cannot draw in them. NUFLI covers them
  with sprites.
- **Lines 197-199 share the colours of line 196.** The VIC-II reads new
  colours only on raster lines up to 247 (picture line 196), so the last
  three lines keep line 196's colour pair in each cell; their pixels are still
  their own. The editor treats lines 196-199 of a cell as one colour group.
- The second frame of an IFLI picture is shown one pixel to the right, so the
  mixed picture is finer than 160 pixels; the preview averages the two
  frames.
- NUFLI: painting a pixel changes the fewest bitmap and sprite bits, and if
  that is not enough one colour of the pixel's 8x2 cell, so that the pixel
  gets the colour and every other pixel keeps its own. The sprite colour
  tables stay as they are. A sprite bit covers two pixels side by side (the
  underlay sprites are two pixels wide per bit, the sprite over the FLI bug
  cells has two-pixel multicolour pixels), so the pixel beside the one you
  paint keeps its colour only through its own bitmap bit, or a cell colour
  that no other pixel uses. When nothing works the editor refuses and names
  the reason: the colour is not one the cell or its sprites have, the pixel
  beside would change, another line would change, or both cell colours are
  in use. Filling or pasting an area paints such pixel pairs together, so
  an area can take the underlay colour where a single pixel cannot. A new
  NUFLI picture starts with three colours you choose: ink and paper for the
  bitmap, and the underlay colour.
- NUFLI uses all 200 lines, including the last three: its picture starts
  three raster lines higher than other pictures, so every line pair gets its
  own colours, and its displayer opens the top and bottom borders for that.

**Machine view and editor view.** The original editors save colours for
lines 197-199 in screens 5-7 and show them in their own previews, but no C64
can display them. The preview offers both: the *machine view* (the default)
shows what the C64 and the exported displayer show, the *editor view* shows
the picture as its author saw it in the editor. Files are never changed by
the choice of view.

**Export with a displayer** makes a `.prg` that shows the picture on a PAL
C64 (`RUN`): FLI, AFLI, IFLI and NUFLI get PageZero's own cycle-exact
display code; it shows exactly the machine view. A NUFLI file keeps the
NUFLI Editor's display code, but PageZero never runs it: the export writes
its own, made for the picture, which updates only the sprite colours that
change. A picture whose colour changes need more processor time in a line
pair than the C64 has is refused, and the message names the line. Even a
picture that changes all six sprite colour tables in every line pair fits,
as long as it leaves the NUFLI Editor's eight sprite-moving table entries
free, as the editor's own files do.

### 14.2 FLI and NUFLI in the editor

Open an FLI file by its extension (the table in 14.1) or make a new picture
with `Tools > New FLI or NUFLI Picture...` (choose AFLI, FLI, IFLI or NUFLI).
The picture is drawn with the same tools as a bitmap; a colour the cell cannot
hold is refused and the cell is marked red. Buttons under the colours:

- **Frame A / Frame B** (IFLI): which of the two frames you draw on.
- **Blend**: both frames averaged, as the eye sees them. **Flicker**: the two
  frames shown alternately (slowed to about 8 changes a second so that it can
  be seen); the editor asks for frames only while it is on, so an idle window
  uses no processor. Blend and flicker only show the picture; drawing in them
  says so and does nothing.
- **Bug columns**: marks the three columns the FLI bug spoils (not drawable).
- **Editor view 197-199**: lines 197-199 as the FLI editors show them (see
  "Machine view and editor view" above); off is the machine view.

`File` saves in the format of the file; Save As chooses the format by the
extension (`.fli` is FLI Graph when the picture has a background per line),
and a format that cannot hold the picture is refused with the reason.
`Tools > Export Graphics as Program (.prg)` writes the displayer.

The pencil draws through the model: it changes the fewest bits and colour
slots that give the pixel its colour while every other pixel keeps its own,
as one undo step. With the pencil over the picture the pixel it would change
is lit; when no change exists the status bar says which rule forbids it.
FLI Designer 2 (`.fli`, load address `$3FF0`) and Hires FLI (`.hfc`, `.hfd`)
files open and save too.

`Tools > Convert FLI/NUFLI Mode...` opens the picture in another mode (AFLI,
FLI, IFLI or NUFLI) in a new tab; the original is not changed. What the new
mode cannot hold is left empty and marked red until the first edit (a hires
to multicolour conversion keeps the left pixel of each pair; IFLI is
converted from its first frame; NUFLI keeps the three most used colours).
While cells are marked, `F8` (and `Shift+F8` backwards) and the `Next conflict`
and `Previous conflict` buttons in the properties panel jump to the next
marked cell, scroll it into view and outline it; the status line says which
one it is. The F8 keys belong to the picture while it has the focus: in code
the same keys are Next and Previous Problem (Step Over and Step Out in the
JetBrains keymap), and they run there only when the code has the focus.
In an FLI picture the `Preview` buttons (Frame A, Frame B, Blend, Flicker) and
the `Show` buttons (Editor view 197-199, Bug columns) are two framed groups; a
button that is on is filled.
Importing a picture as AFLI, FLI or IFLI chooses the colours of every line
within the limits of the mode: the two screen colours of each line, the colour
RAM colour of each cell and (FLI, IFLI) the background, by least error on the
palette you picked; dithering works inside those colours. IFLI chooses both
frames so that their blend matches the picture. Importing as NUFLI chooses the
layers of the mode: the ink and paper of each 8x2 cell, the colour of each of
the six underlay sprites for every pair of lines, and the colours of the two
sprites over the FLI bug cells at the left edge; every pixel then takes the
nearest of the colours it can show (dithering works among those). The preview
and the error are those of the picture as the C64 shows it. A few pixels over
the bug cells can miss the colour chosen, because the sprites there share
their bits more widely; the status bar gives their number.

### 14.3 Tile/map projects (CharPad)

![The tile and map editor](https://raw.githubusercontent.com/pstankiewicz/pagezero/main/docs/images/tilemap.png)

`.ctm` files of CharPad versions 1 to 7 open as a tile/map editor (`Tools > New
Tile/Map Project...` makes a new one: type tile size and map size such as `4x4
40x25`, or press a preset button `1x1`, `2x1`, `1x2`, `2x2`, `4x2`, `2x4` or
`4x4` (the map size is taken from the text, 40x25 without one); `Custom size`
sends the typed sizes, any N x M is allowed). Four areas:

- **Character** (left): the pixels of the selected character, drawn with the
  usual tools. Pick the character on the **sheet** (middle, top; the wheel
  scrolls when there are many).
- **Tile** (middle, below): the cells of the selected tile. A click puts the
  selected character in a cell, a right click picks the cell's character.
- **Map** (right): a click or a drag puts the selected tile (or, without tiles,
  the selected character); a right click picks the tile; the wheel scrolls
  (Shift for sideways); `Map zoom` and `Char grid` help to see it.
- **Tile sheet** (right, below the map): all tiles as they look with their
  characters and colours; the wheel scrolls. A click selects a tile, Shift+click
  selects the range from the previous tile.

**A charset with colours.** The `Charset with colours` button of the new project
question makes a project with no tiles (`0x0`), multicolour mode and a colour
per character. This is the way to edit a character set with hires or
multicolour per character and a colour for each: a character colour of 8 to 15
is multicolour, 0 to 7 hires. The map then holds characters (a screen layout
to try them on).

Tile operations (row under the map tools; each is one undo step, and they work
on every tile of the selected range): `Copy tile` and `Paste tile`,
`Duplicate tile` (appends copies and selects them), `Flip tile H`, `Flip tile V`,
`Rotate tile` and `Rotate back`. Rotating needs square tiles; 2x1 and 1x2 are
refused with a message. These move the cells only. With the checkbox
`Turn chars too` (off by default) the characters themselves are mirrored or
turned as well: an identical character that exists is reused, otherwise a new
one is added (the status bar says how many); when there is no room for it the
operation is refused. Multicolour characters can be mirrored but not rotated.

**Use and Optimise.** Characters that no tile on the map shows, and tiles
that are not on the map, are dimmed on the sheets, and the info lines say
"used Nx" (cells) or "unused". A line under the character sheet gives the
characters and tiles in use and the size of the `.bin` exports. `Optimise`
cleans the project: it removes unused characters and tiles, merges characters
that are the same (the same image and material, and with the colour per
character the same colour, so a hires and a multicolour character stay apart),
merges tiles that are the same (the same characters, the same colour with the
colour per tile, the same cell colours with the colour per cell, the same tag;
the name of the first stays), and renumbers the tiles and the map; the map
looks as before. The first press only says what would change, the second does
it, as one undo step, and the status bar tells "N chars, M tiles removed, X
bytes saved". Any other change cancels the question. In a project without
tiles the map holds the characters, so the characters that are not on the map
count as unused. A C64 screen addresses 256 characters (64 in ECM), so a
warning follows when more remain. The undo history of every graphics editor
(every picture kind) holds at most 32 MB; beyond
that the oldest steps are forgotten and the status line says so once (a huge
map cannot make memory grow without bound).

Map keys, when the map was clicked last: the arrows scroll by a cell (`h`, `j`,
`k`, `l` with the Vim-style option), Shift a screen at a time, Home goes to the
top left and End to the far corner. `[` and `]` select the previous and next
tile, `,` and `.` the previous and next character. `Frame 40x25` and
`Frame 38x24` draw a screen frame from the top left of the view (38x24 is the
visible part with scroll borders). The `Map size` field takes a size such as
`40x25` (Enter).

Buttons: Hires, Multicolour or ECM mode; the colouring method (one colour,
per tile, per character; in versions 1-4 per tile cell), and the colours in
the palette row for it; `+ Char`, `- Char`, `+ Tile`, `- Tile`; map width and
height (`Map width`, `Map height`); `Fill map` (with the selected tile); and
`CTM version N`, which tries the
next file version that can hold the project (a version that cannot says why,
for example "versions 1-4 have 8-bit map cells"). The map has tools: Paint,
Rect (drag a rectangle to fill), Flood, and Select (drag to select cells;
`Copy` and `Paste` take the selection, or the whole map, and paste at the
selection or the top left of the view). Under the tile are its name, its tag
(a byte for your game code) and the material of the selected character.
The `Zoom` steppers (Sheet, Tile, Map) set the zoom of the sheet, the tile editor and the map.
Every control of the bar has a tooltip that says what it does (hover over a stepper's + or -). Every edit, including adding
and removing characters and tiles and resizing the map, is one undo step.

`Tools > Export Tiles as .bin Files...` writes raw data for your own code:
`name_chars.bin`, `name_attribs.bin`, `name_tiles.bin`, `name_map.bin`,
`name_tilecolours.bin` (colouring method per tile) and `name_tiletags.bin`
(file versions 6 and 7); values are bytes while there are at most 256
characters, tiles or cells, else 16 bit little endian. For a `.ctm` inside the
project folder the command opens a strip with the base name (a path in the
project, `gfx/level` by default) and buttons that cycle through the choices:

- `Map: rows` or `columns` - the map cell after cell along a row, or down a
  column (handy for column-wise scrolling).
- `Tiles: interleaved` or `planar` - interleaved is tile after tile, each with
  its cells left to right and top to bottom; planar is all first cells, then
  all second cells and so on, so that tile *n* is at index *n* of each plane
  (`lda tiles_1,x`).
- `Include: acme`, `64tass`, `kickass`, `ca65`, `dasm`, `c` or none - also
  writes `name.inc` (`name.h` for C), which names every part with a label and
  defines the sizes.

`Export` (or Enter) writes the files and saves a `[[tiles]]` entry in
`pagezero.toml`:

```toml
[[tiles]]
file = "gfx/level.ctm"      # the CharPad project
out = "gfx/level"           # base name of the generated files
map = "rows"                # rows or columns
tiles = "interleaved"       # interleaved or planar
include = "acme"            # acme, 64tass, kickass, ca65, dasm, c or ""
```

From then on every build writes the files again, inside PageZero and before
the assembler or compiler runs, when the `.ctm` (or the project file) is newer
than them; a problem shows in the Problems panel with the `.ctm` as its file.
The paths follow the rules of all project paths (relative, no `..`, no drive
letters), and the entry names no program. F4 on a `!binary "level_map.bin"`
line (or `.incbin`, `incbin`, `.import binary`, `.binary`) opens the `.ctm` it
comes from, with the view on the area of that part; without an entry, the
name `level_map.bin` finds `level.ctm` next to it.

*A worked example.* Export `gfx/level.ctm` with `Include: acme`, then:

```
* = $2000
!source "gfx/level.inc"       ; level_chars, level_attribs, level_tiles, level_map ...
* = $0801
    ...
    lda level_map,x           ; LEVEL_MAP_W, LEVEL_TILE_W, LEVEL_NUM_TILES ... are defined too
```

The include file holds `LEVEL_TILE_W`, `LEVEL_TILE_H`, `LEVEL_MAP_W`,
`LEVEL_MAP_H`, `LEVEL_NUM_CHARS`, `LEVEL_NUM_TILES`, `LEVEL_COLOUR_METHOD`
(0 global, 1 per tile, 2 per character), `LEVEL_TILE_VALUE_SIZE` and
`LEVEL_MAP_VALUE_SIZE` (1 or 2 bytes), `LEVEL_MAP_COLUMNS` and
`LEVEL_TILES_PLANAR` (0 or 1), and a label with the data after it for each
part. The files carry the line "Generated by PageZero, do not edit". The file
names in the include are plain names next to it: 64tass, KickAssembler, ca65
and zpasm look them up next to the including file; ACME and DASM look in the
folder they run in (the folder of the target's first source), so keep `out` in
that folder for them.

For C (cc65, oscar64) the header has the same numbers as `#define`s and the
parts as arrays written out as data (neither compiler has `#embed`). Define
`LEVEL_DATA` in one source file before the `#include` to put the arrays there;
the other files only see `extern` declarations.

**Live in VICE.** The row under the tile name has `Live in VICE` and an
address. With a running program the character images are written to that
address and every change sends only the bytes that changed (undo, adding and
removing characters and Optimise too). The address is the label
`<out>_chars` of the project's `[[tiles]]` entry in the last build when
there is one, else `$2000`; type another number or label and press Enter.
The map and the tiles are not sent, because where a game keeps its screen is
its own layout. The button `Colours` (off by default) also writes the colour
of every character to colour RAM, to the `Colour RAM` address (`$D800`)
plus the character number, because the screen that shows the characters is
not known; the row says so. Tests of this use VICE with
`-sounddev dummy`.

**Picture import.** `Tools > Import Picture...` (or dropping a PNG, JPEG or
GIF) has the targets `Tiles` (hires) and `Tiles MC` (multicolour) next to the
bitmap ones; with a tile project open they are chosen for you. The picture is
converted as a 320x200 bitmap with the palette, dithering, fit and background
you pick, cut into 8x8 characters, and the project is built from it: the
colours follow the colouring method (one colour; per tile; per character, where
a multicolour project may also make a character hires), characters that are
the same are kept once (with the colour per character, only with the same
colour), the characters are grouped into tiles of the project's tile size
(tiles that are the same are kept once) and the map names the tiles. The
dialog shows the picture as the project will draw it, with the number of
characters, tiles and the map size; over 256 characters (64 in ECM) it warns.
`Apply` replaces the characters, tiles and map of the open project in one undo
step (the tile size, colouring method and file version stay, the mode becomes
hires or multicolour); with no tile project open it makes a new one with 2x2
tiles and a colour per character. Pictures with more detail than the C64 has
characters for need fewer colours or a coarser fit.

**Tile size.** The `Tile size` field next to `Map size` takes a size such as
`1x1`. Enter asks first (the status bar says the new map size and tile count
and that tiles the map does not show are dropped); Enter again does it as one
undo step. The map is laid out as the grid of characters it shows and cut into
tiles of the new size, so 2x2 to 1x1 splits and 1x1 to 2x2 groups, and tiles
that come out the same are kept once. It is refused when the grid does not
divide by the new size, and, with the colour per tile, when tiles of different
colours would become one tile. A new tile takes the tag and name of the tile
under its top left cell.

`Export Graphics as Program` shows the map from the
cell at the top left of the view as a 40x25 text screen in the project's mode
(it needs at most 256 characters).

### 14.4 Sprite multiplexer

The **Multiplexer** button of the sprite editor opens a panel in place of the
animation timeline. `Add` puts the selected sprite at a Y position (each entry
is a virtual sprite: add as many as your multiplexer shows); `-10`, `-1`, `+1`,
`+10` move the selected one. The graph has one column for every raster line:
the green bar is the number of sprites on the line (red above 8, with a line
at 8), the blue bar below is the CPU cycles left after the bad line and the
sprite DMA (amber under 20), a mark shows bad lines. The numbers were measured
in VICE and are given for PAL
(63 cycles a line, 312 lines) or NTSC (65, 263). `YSCROLL` moves the bad
lines. Click a line to see its numbers and to highlight the sprites that are
shown on it in the list; the wheel scrolls the graph and the list.

### 14.5 Exports as a program, as C and as bytes

- `Tools > New Graphics...` makes an empty sprite set (8 sprites), a sprite,
  a character set (hires or multicolour), a bitmap (hires or multicolour) or a
  text screen as a file and opens it in its editor. Type the path without an
  extension (it starts as `assets/new`) and press a kind button; the extension
  follows the kind (`.spd`, `.64c`, `.art`, `.koa`, `.bin`). A name that is
  taken gets a number; nothing is overwritten. It needs an open project (the
  command is greyed out without one).
- With a project open, a typed absolute path outside the project folder is
  refused when a file is written (the status names the reason); type a path
  inside the project.
- Every export and Save below (and the `.spd`, `.koa` Save and Save As) starts
  its file strip with `assets/` or `build/` and the name of the asset, makes the
  folder when it is missing, and remembers the file for `Insert !binary`.
  Binary, SFX and routine exports keep symbolic links (the link is written
  through) and refuse a link that leaves the project. A file that exists already
  is never replaced silently: a question offers `Replace` (never the default),
  `Use <name>-2` (the first free numbered name) and `Cancel`, which Enter and
  Escape choose. Save As onto the asset's own file does not ask. A tile or
  charset export writes a set of files (`_chars.bin`, `_attribs.bin`,
  `_tiles.bin`, `_map.bin`, `_tilecolours.bin`, `_tiletags.bin` and the `.inc`
  or `.h` file): the question appears when any one of them exists, names the
  first one it found and covers the whole set. `Use <name>-2` numbers the stem
  (`hero-2_chars.bin`, `hero-2_map.bin`, ...) and the `out` of the `[[tiles]]`
  entry in `pagezero.toml` becomes `.../hero-2`. Free names are numbered the
  same way everywhere (`name-2`, `name-3`), also for disk exports and new
  graphics files. A file that is open in a tab is refused while the tab has
  unsaved changes, and a clean tab shows the new text after the write (a file
  open in a graphics tab must be closed first). The sprite pointers tool inserts
  its code first and, when a file is named, writes it to a free numbered name if
  the name is taken; the multiplexer skeleton still refuses an existing file.
  `Show in VICE` writes `build/<name>-view.prg`, so a program of the project
  with the same name is not touched. After an insert, and after `View > SID >
  SID: Add Tune to Project and Insert Player`, the source that received the text
  is shown.
- After `Export Graphics as Program (.prg)` the toast has `Run in VICE`
  (C64 projects): it starts the exported program without building. After
  `Export Tiles as .bin Files` (and the plain base-name export) it has
  `Insert !binary at cursor`; `Tools > Insert !binary Line of the Last Export
  at Cursor` does the same from the menu. The line is for the assembler that
  builds the shown source (ACME `!binary`, 64tass `.binary`, KickAssembler
  `.import binary`, ca65 `.incbin`, Prog8 `%asmbinary`) with the path seen
  from that source; a file outside the project is refused. After
  `Export Text Screen as Assembly` the toast has `Insert include line at
  cursor`: `!source` (ACME), `.include` (64tass, ca65), `#import` (KickAssembler)
  or `include` (DASM) with the path seen from the shown source.
- `Tools > Export Graphics as Program (.prg)` works for every kind: bitmaps,
  charsets (shown as a 16x16 screen), text screens (the selected font becomes
  part of the program), sprites (at most 8 hardware sprites: the placements
  of the multiplexer panel, or the first sprites of the set spread out), tile
  maps, FLI and NUFLI. Start it with `RUN`.
- `Tools > Export Text Screen as C Source` writes the screen codes and colours
  (and the character set when it is your own, never one read from the ROM) as
  `const unsigned char` arrays and `#define`s for cc65, oscar64 and others.
  The array names come from the file name; lines end with CR LF on Windows.
- `Tools > Export Text Screen as Assembly Include` (also in the palette)
  writes the screen as an include for the assembler of the build target (ACME,
  64tass, KickAssembler, ca65 or DASM; with `auto` the dialect of the shown
  source, else ACME). The strip offers `assets/<name>.inc`. The file has the
  constants `<name>_mode`, `<name>_border` and `<name>_background0` to
  `<name>_background3`, then the labels `<name>_screen` (1000 screen codes) and
  `<name>_colour` (1000 colour RAM values, 0 to 15) with 16 bytes in a row.
  The toast opens the file. The label prefix comes from the file name; lines
  end with CR LF on Windows. Include it with `!source`, `.include` or
  `#import` as your assembler does, and copy the two tables to the screen and
  colour RAM.
- A text screen drawn with a font read from the C64 character ROM exports a
  program that contains that ROM font; the result line says so. It is your own
  file; do not distribute it.

### 14.6 The same asset in two groups

With the editor area split, drag the tab of a graphics editor (or of a text
file) onto the other group: the asset opens there too. Both tabs edit the same
data and the same undo history, and each has its own tool, zoom, selection,
scroll, FLI view and multiplexer panel, and its own keyboard and mouse input.
Menu commands act on the group that has the focus. Closing one tab keeps the
asset while another tab shows it.

### 14.7 Keyboard

Every graphics editor (sprites, character sets, bitmaps, FLI and NUFLI
pictures, text screens and the character canvas of a tile/map project) can be
used without the mouse. When the canvas has the keyboard it has a focus ring
and a pixel cursor: two thin rings outside the pixel, so the colour under it
stays visible in every theme. The status bar shows the cursor, for example
`Pixel 12,5  cell 1,0`. In a text screen the canvas is made of characters, so
the cursor is a character and the status bar says `Character 12,5`.

- **Move the cursor**: the arrows move it by one pixel (a multicolour pixel is
  one step), `Shift` with an arrow by one 8x8 cell (in a text screen: by 8
  characters), `Home` and `End` to the first and last pixel of the row,
  `PageUp` and `PageDown` to the first and last pixel of the column. The view
  scrolls to follow the cursor. A click puts the cursor where you clicked. In
  the character canvas of a tile project the keys work as in a character set;
  when the map has the keys the arrows move the map cursor instead (see
  below).
- **Draw**: `Space` is the press of the left mouse button at the cursor, with
  the current tool. The pencil puts the colour of the chosen slot; if the
  pixel has that colour already, `Space` clears it to the background instead.
  Hold `Space` and use the arrows to draw a line as you move (the shape tools
  stretch their shape the same way); let go of `Space` to end it. One
  `Space` stroke is one undo step, as one mouse stroke is. `Escape` in the
  middle of a stroke (made with the mouse or with `Space`) ends it: a line,
  rectangle or ellipse is dropped and draws nothing, a pencil stroke is kept
  up to where it is, as one undo step.
- **Clear**: `Delete` or `Backspace` clears the pixel under the cursor to the
  background (one undo step). With a selection they clear the selection.
- **Colour slots**: `1` to `4` (and `5` to `8` where a kind has more slots)
  choose the slot. In a multicolour character set they are the background,
  multicolour 1, multicolour 2 and the foreground; in a hires one `1` is the
  background and `2` the foreground. The tool keys (`B L R O F S`) and the
  other single keys of the editor are as before.
- **The buttons**: the controls around the canvas are in groups: the top bar
  (history, clipboard, grids, zoom), the tools, the colour slots, the 16
  swatches, the options of the kind, live editing, and a stepper is a group of
  its own. `Tab` goes from the canvas to the first group and on from group to
  group, `Shift+Tab` goes back, and the arrows (and `Home`, `End`) move inside
  a group. A group remembers the control it was left on. `Tab` on the last
  group, or `Shift+Tab` on the canvas, leaves the editor for the next or the
  previous part of the window, so the keyboard is never trapped. `Enter` or
  `Space` presses the control that has the ring (`Shift+Enter` on a swatch sets
  the paper of a bitmap); on a stepper (animation speed, scroll values) the
  arrows change the value. `Escape` goes back to the canvas. A panel that has
  to scroll (the properties at the right, the tools in a low window) scrolls to
  the control that has the ring, and the ring stays on its control when the
  list of controls changes, for example after the Multicolour switch.
- **The map of a tile/map project**: the map is a stop of the ring (after the
  tools), and a click on it gives it the keys too. A cursor shows the cell:
  the arrows move it by one cell (the view follows), `Shift` with an arrow by
  a screen, `Home` and `End` to the first and the last cell of the map (the
  top left and the bottom right). In the Vim mode `H J K L` move it as the
  arrows do. `Space` presses with
  the map tool (Paint, Rectangle, Flood, Select) at the cursor; with Paint, hold
  `Space` and move to paint a stroke, which is one undo step. `Delete` or `Backspace`
  puts 0 in the cell, or in the selected cells. `[` and `]` choose the previous and next
  tile, `,` and `.` the previous and next character. `Escape` during a stroke
  ends it (a paint stroke is kept up to where it is, a rectangle or selection
  being dragged is dropped). The status bar shows `Map cell 12,5`.
- **Steppers in a group**: a stepper that is the only one in its group
  (animation speed, the scroll values, `YSCROLL` of the multiplexer) is
  changed by all four arrows. In a tile/map project the steppers (character,
  tile, map width and height, the three zooms, the tag and the material) are in
  the same group as the buttons next to them: `Up` and `Down` (and `Home`,
  `End`) move between the controls, `Left` and `Right` change the value of
  a stepper. Leaving a tile/map editor with `Tab` takes at most 16 presses.
  So there are two schemes: a standalone stepper takes `Up` and `Right` to add
  and `Down` and `Left` to subtract, a stepper in a group takes `Left` and
  `Right` only and `Up` and `Down` leave it. The tooltip of the minus and plus
  buttons says which scheme the stepper uses.
- **Small windows**: in a tile/map project the bars above the map scroll
  (wheel, or `Tab` to a control, which scrolls to it) when the window is low,
  so the map keeps at least 160 dp of height, or 40 % of the editor if that is less.
- **Multiplexer panel**: the list of placements and the graph are two stops of
  the ring. In the list, `Up`, `Down`, `Home` and `End` choose a placement and
  `Enter` selects the raster line it starts on; in the graph, `Left`, `Right`,
  `Home` and `End` choose a raster line. Both scroll to the choice.
- **Import Picture**: the picture list takes the keyboard with `Down` in the
  path field; `Up`, `Down`, `Home` and `End` choose a picture and `Enter`
  opens it. After a picture is chosen, the page has a group for each row
  (target, palette, dither, fit, background and the buttons Apply and
  Cancel): `Tab` and `Shift+Tab` move between the groups, the arrows inside
  one. `Enter` applies the import, or presses the button that has the ring;
  `Space` presses it too, and `Escape` closes the page.
- **Vim mode and Mac**: in the Vim mode `H J K L` still move the character,
  sprite or view, the arrows move the cursor. A key with `Cmd` (`Ctrl`) or
  `Alt` is never taken by the editor, so the window's shortcuts stay.
- **Mode switch**: `Graphics: Toggle Multicolour` in the command palette
  switches a character set, or the shown sprite, between hires and
  multicolour. A bitmap's mode is set when it is made (New Graphics or
  Convert), so it has no switch.

## 14b. Programmer's tools

The `Tools` menu has eight small tools. They are built in and need nothing
installed. The first five open a dialog: move between the fields with Tab or
the arrow keys, press Space or the left and right arrows (or click) on a
choice, and watch the preview change as you type. Enter or `Insert at cursor`
puts the result into the code at the cursor, as one undo step, in the syntax
of the file you are editing (ACME, 64tass, KickAssembler, ca65, DASM, C or
BASIC `DATA` lines; the `Syntax` field can pick another one). `Copy` puts it on
the clipboard and Esc closes the dialog. Numbers in the fields can be
expressions: `$d018`, `40*25`, `0x10 << 2`.

- **Table Generator** (`Tools > Table Generator...`): sine, cosine, an
  expression of `x` (the index), `n` (the size) and `t` (`x/n`) such as
  `sin(t*tau)*40+50`, or a linear table (offset plus amplitude times `x`,
  which gives multiplication tables and the addresses of the screen lines:
  offset `$0400`, step 40, 16-bit words). Choose the size (1 to 8192),
  amplitude, offset, periods, and unsigned or signed bytes or words. 16-bit
  tables can be split into `name_lo` and `name_hi`. A text chart shows the
  curve; values outside the range are limited and counted.
- **Raster Bars / Colour Gradient** (`Tools > Raster Bars / Colour Gradient...`):
  list colours by number, `$hex` or name, a ramp as `black-white` (walks the
  colours by brightness) or a preset (`grey`, `blue`, `red`, `green`,
  `purple`). Set how many lines each colour lasts, mirror the run and cut or
  fill it to a length. The bars are shown in the C64 palette and the result is
  a table of colour numbers.
- **Text to PETSCII / Screen Codes** (`Tools > Text to PETSCII / Screen Codes...`):
  converts text to PETSCII or to screen codes for the upper case or the lower
  case character set. With `{name} codes` on, `{clr}`, `{red}`, `{rvs on}` or
  `{$0d}` give control codes and `{{` a literal brace. When text is selected
  in the code (a quoted string loses its quotes, one line, up to 256
  characters) the dialog starts with it, and text with lower case letters picks
  the lower / upper case set; the other fields are remembered from the last
  time. For a scroller add
  spaces before and after and an end byte (`$00`, `$FF`) or set bit 7 of the
  last byte. `text from PETSCII bytes` goes the other way.
- **Scroller Text and Font** (`Tools > Scroller Text and Font...`): the text of a
  scroller as screen codes (spaces before and after, end byte or bit 7), with
  a live preview that scrolls it, speed 1 to 8 pixels per frame, in a font you
  choose: a character set of your VICE ROM or any charset open in a graphics
  editor tab. Edit the font in its charset tab and watch the scroller change.
  The preview needs a font; PageZero never ships the ROM, so without VICE and
  without an open charset it only gives the data.
- **Programmer's Calculator** (`Tools > Programmer's Calculator...`): hex,
  decimal, signed decimal and binary of an expression in 8 or 16 bits, with
  the VIC bank and offset of the value as an address, the sprite pointer, and
  what it means as a `$D018` value. The expression language has `+ - * / %`,
  `**`, shifts, `& | ^ ~`, `<` and `>` for the low and high byte, `sin`, `sqrt`
  and friends. `cia(50)` is the CIA timer latch for 50 Hz, `sid(a4)` the SID
  frequency register of a note (note names like `c#3` and `eb2` are pitches in
  Hz; PAL or NTSC clock is a choice). It starts with the number selected in the
  editor, or the one under the cursor. Enter copies the hex value to the
  clipboard and never changes your code; `Copy hex`, `Copy dec` and `Copy bin`
  copy one base, and `Insert at cursor` puts the value into the code in the
  base chosen with `Insert as` (hex or dec). It has the key `Alt+Shift+Y`
  (`Cmd+Alt+Y` on a Mac). The fields of the table, gradient, text and
  scroller tools are kept until you quit.
- **Hex editor** (`Tools > Open in Hex Editor...`): opens any file. (A `.prg` opened from the explorer or `File > Open` shows the
  `.prg` inspector; open it here for the bytes.) In a `.prg` the first two
  bytes are the load address, shown in the header, and the address column
  shows C64 addresses. Type hex digits to overwrite bytes; arrows, Page Up
  and Down, Home and End move; Ctrl+Z and Ctrl+Y undo and redo; Ctrl+G goes to
  an address (or an offset); Ctrl+F finds bytes (`A9 00`), F3 finds the next;
  Ctrl+S saves. F2 shows the bytes from the first visible row as a picture
  beside the hex rows and cycles through characters, multicolour characters,
  sprites, multicolour sprites, a bitmap and a multicolour bitmap, so a binary
  can be searched for graphics. Files over 8 MB are shown read-only, first 8 MB
  only. Opening a `.bin` file asks what the data is; `Hex editor` is one of
  the answers.
- **`.prg` disassembler** (`Tools > Open .prg as Disassembly...`, or Tab in the
  hex view of a `.prg`): 6502 instructions with labels at jump and branch
  targets. A BASIC stub at `$0801` is shown as data. Select lines (Shift+arrows)
  and press `D` to mark them as data or `C` as code. Ctrl+E exports the
  source for ACME, 64tass, KickAssembler, ca65 or DASM. The export assembles
  to the same bytes (this is tested with the built-in assembler for ACME and
  64tass): undocumented opcodes become `!byte`/`.byte` lines with the
  instruction in a comment, and an absolute operand below `$100` is written so
  that the assembler keeps the absolute form.
  The same export was also checked with the real ACME, 64tass and ca65
  (`PAGEZERO_REAL_TOOLS=1 go test ./internal/tools -run Real`); the KickAssembler
  and DASM syntax is written for their documentation and was not run against
  the real tools (set `PAGEZERO_KICKASS_JAR` or `PAGEZERO_DASM` to run it).
- **6502 performance lint** (`Tools > Check 6502 Performance`): assembles the
  file (the built-in assembler, ACME and 64tass syntax) and lists hints in
  the Problems panel: inside loops and raster interrupt code (from the label
  before the `$D019` acknowledge up to `RTI`) a branch across a page (4 cycles
  instead of 3), an indexed load from a table that is not page aligned (one
  more cycle when the index crosses), `(zp,X)` and `(zp),Y` and indexed
  read-modify-write instructions, and `JSR` to a routine so short that
  inlining pays; anywhere, `JSR` followed by `RTS`, which `JMP` replaces, and
  labels that nothing refers to. The hints are warnings and infos with the
  cycle counts. A project of KickAssembler, ca65 or DASM (or one the built-in
  assembler cannot read) is checked from its last build: build it first, and
  the check reads the program and the address map the real assembler wrote.
  Unused labels are found in the sources whatever the assembler is. `Clear Performance
  Hints` removes them.

## 14c. User scripts (Lua)

You can add your own commands to PageZero with small Lua scripts: change the
selected text, insert generated tables, collect labels, read a project file.
Scripts run in a sandbox: they cannot start a program, cannot write files,
and can read only files of the open project.

**Where scripts live.** PageZero reads every `.lua` file (at most 64 per
folder) directly in two folders:

- your own scripts: the `scripts` folder of your config folder
  (`~/Library/Application Support/pagezero/scripts` on a Mac,
  `%AppData%\pagezero\scripts` on Windows, `~/.config/pagezero/scripts` on
  Linux, see [section 21](#21-where-files-live));
- the project's scripts: the `scripts` folder of the project. They are loaded
  only when you trust the project folder
  ([section 18](#18-trusted-folders)): a script you have not read could
  change your files when you run its command. Until then the status bar says
  how many were not loaded.

Scripts are read when a project opens, when you trust or stop trusting its
folder, when you save a `.lua` file in one of the two folders, and with
`Tools > Scripts > Reload Scripts`. `Tools > Scripts > New Script...` writes the example below into your scripts
folder and opens it. `Tools > Scripts > Show Loaded Scripts`
lists every script found with its state (its number of commands, an error,
or "not trusted"); choose one to open it. Nothing is read or started when
neither folder exists.

**Commands.** A script registers commands; they appear in the command palette
(`Mod+Shift+P`) as `Script: <title>` and in `Tools > Scripts`:

```lua
-- scripts/case.lua
pz.command("upper", "Upper Case Selection", function()
  local text = pz.selection()
  if text == "" then
    pz.status("Select some text first")
    return
  end
  pz.replace_selection(text:upper())
end)
```

A command works on a copy of the text of the shown file. When it finishes,
its changes are put into the file as one undo step (Undo takes them back),
but only if you did not edit the file while it ran; otherwise nothing is
changed and the status bar says so. The window keeps working while a script
runs; one script command runs at a time.

**Limits.** A command may run for 3 seconds and the top level of a script
(what runs when it is loaded) for 1 second; a script that uses about 128 MB
more memory, calls itself more than about 200 levels deep or makes a string
over 16 MB is stopped. The error goes to the Problems panel.

**Errors and output.** Errors (a syntax error, `error(...)`, a call of
something that is `nil`, a stopped script) and the lines `print` writes go to
the Problems panel with the script's file and line; a double click or Enter
opens the script there. `print` keeps at most 200 lines of one run.

**The language.** Scripts are Lua 5.1 (gopher-lua). They have the basic
functions (`assert`, `error`, `pcall`, `xpcall`, `ipairs`, `pairs`, `next`,
`select`, `type`, `tostring`, `tonumber`, `unpack`, `rawget`, `rawset`,
`rawequal`, `getmetatable`, `setmetatable`, `print`, and `load` and
`loadstring` for Lua source text) and the `string`, `table` and `math`
libraries. There is no `os`, `io`, `debug`, `package`, `require`, `dofile`,
`loadfile`, `coroutine`, `string.dump` or `collectgarbage`, and no `utf8`
library (Lua 5.1 has none). Lua patterns work as in Lua 5.1; a pattern that
backtracks for too long is stopped like any other slow script. Each run
starts from a fresh state: global variables are not kept between runs.

**The `pz` table.** Positions are byte positions starting at 1, as
`string.sub` uses them.

| Function | What it does |
| --- | --- |
| `pz.command(id, title, fn)` | registers a command: `id` is 1 to 40 letters, digits, `_`, `-` or `.`, unique in the script; `title` is what the palette shows; `fn` runs when the command is chosen. At most 32 per script. |
| `pz.text()` | the whole text of the shown file |
| `pz.set_text(s)` | replaces the whole text |
| `pz.selection()` | the selected text, its first and its last position; with nothing selected, `""`, the cursor position and one less |
| `pz.replace_selection(s)` | replaces the selection (or inserts at the cursor) and selects the new text |
| `pz.insert(s)` | inserts at the cursor (replacing the selection) and puts the cursor after it |
| `pz.caret()` | the cursor's line and column, both from 1 (the column counts bytes) |
| `pz.file()` | the shown file's path in the project (`src/main.asm`), its name when it is outside the project, or `nil` |
| `pz.status(msg)` | shows a message in the status bar when the command ends |
| `pz.read_file(path)` | the text of a project file (at most 4 MB), or `nil` and a message |
| `pz.list_files([folder])` | the names in a project folder (the project folder itself by default), sorted, folders with a `/` at the end, at most 1000; or `nil` and a message |
| `pz.symbols([path])` | the labels, constants, macros and functions of the shown file, or of a project file: a list of tables with `name`, `kind` (`label`, `const`, `macro`, `func`, `line`, `block`, `var`, `type`), `line` and `col` |

The editor functions (`text`, `set_text`, `selection`, `replace_selection`,
`insert`, `caret`) work only inside a command and when a text file is shown;
otherwise they raise an error. Text uses `\n` line ends whatever the file has
on disk; PageZero writes the file's own line ends when you save it.

**Paths** for `read_file`, `list_files` and `symbols` follow the rules of
project paths ([section 8](#8-projects-pagezerotoml)): relative, with `/`
between folders, no `..`, no drive letter, colon or backslash. A path that
leads outside the project folder, also through a symbolic link, is refused;
so are devices and other files that are not plain files. Without a project
nothing can be read.

**More examples.**

```lua
-- Insert a table of the labels of the shown file as comments.
pz.command("labels", "List Labels as Comments", function()
  local out = {}
  for _, s in ipairs(pz.symbols()) do
    if s.kind == "label" then
      out[#out + 1] = string.format("; %-16s line %d", s.name, s.line)
    end
  end
  pz.insert(table.concat(out, "\n") .. "\n")
end)

-- Count the lines of every source in src/.
pz.command("count", "Count Source Lines", function()
  local total = 0
  for _, name in ipairs(pz.list_files("src") or {}) do
    local text = pz.read_file("src/" .. name)
    if text then
      local _, n = text:gsub("\n", "")
      print(name, n)
      total = total + n
    end
  end
  pz.status("Lines in src: " .. total)
end)

-- Turn the selected decimal numbers into $hex.
pz.command("tohex", "Decimal to Hex", function()
  local s = pz.selection()
  pz.replace_selection((s:gsub("%d+", function(d)
    return string.format("$%02x", tonumber(d))
  end)))
end)
```

A project file never names a program to run, and neither does a script:
there is no way for a script to start one.

## 15. Music and SID

![The SID player](https://raw.githubusercontent.com/pstankiewicz/pagezero/main/docs/images/sid-player.png)

PageZero contains a SID emulation (reSIDfp, 6581 and 8580) and plays `.sid`
files itself. Sound goes to the system's audio output.

### 15.1 The SID panel (`View > SID`)

A panel under the editor with three tabs: Player, HVSC, Keyboard. Nothing
runs, and no audio device is open, until you open a tune or press a key.

**Mini player.** While a tune is loaded, the strip with the tabs also holds
play or pause, stop, previous and next song with the song counter, and the
time (`1:23 / 3:45`), on the HVSC and Keyboard tabs, so you can search in HVSC
or play the keyboard and still control the tune. The Player tab has the same
controls once, in its Playback card. The mini player is left out when the
panel is too narrow for it.

**Player.** `File > Open`, the explorer and the recent list open a `.sid` or
`.mus` file here and start it. The player has four cards:

- **Tune info**: title, author and released, format, SID model per chip,
  clock, number of chips and their addresses, songs, speed, the load, init
  and play addresses and the file.
- **Playback**: play and pause (Alt+Shift+M; Cmd+Alt+M on a Mac), stop (Alt+Shift+S; Cmd+Alt+S), previous and next song as icon buttons
  with the song counter between them (their tooltips show the keys of
  `sid.playPause` and `sid.stop`), Auto-next, the seek bar (click, drag, or
  Left and Right: 5 s, with Shift 30 s), the length and where it comes from
  ("Length unknown: no Songlengths database" when neither the tune nor your
  HVSC folder knows it), the loop of a fragment (set A and B, then the loop
  toggle), and the clock (Auto, PAL, NTSC) and SID model (Auto, 6581, 8580)
  as segmented controls for every chip.
- **Voices**: the chip shown (with several chips), the voice toggles V1 to V3
  (on: the voice plays), panning (L, C, R or Auto, the tune's own) as a
  segmented control, and Mono.
- **Registers**: the decoded registers of the shown chip (frequency with the
  note name, pulse width, waveform, ADSR with times, filter) and the
  per-voice oscilloscope. A register line is one row; a card narrower than
  the line ends it with an ellipsis, it never breaks it.

The cards sit side by side when the panel is wide enough for the registers in
full (about 100 characters), otherwise they stack in one column, with the
oscilloscope in a card of its own under the registers. When the cards are
taller than the panel the Player tab scrolls: mouse wheel, Page Up and Page
Down, Home and End, and Tab moves the view to the control that has the focus.
A thin bar at the right edge shows the place.

The song length comes from the tune, or from `Songlengths.md5` of your HVSC
folder. A tune that needs an FM OPL chip gets a warning (not emulated).

### 15.2 HVSC browser

Set `[sid] hvsc_path` to your local copy of the High Voltage SID Collection
(the folder that has `DOCUMENTS` and `MUSICIANS`, or its parent `C64Music`),
or use the "Choose folder" button of the tab. Nothing is downloaded. The first
time, the collection is indexed in the background (about 6 seconds for the
full collection) and the index is cached in the user cache folder. Search finds
every word of your query in the path, title, author or released text, ignoring
case and accents. Enter or a double click plays; the detail shows song lengths
and the STIL comments. `A` adds the selected tune to the project and `C` (or
the `Copy path` button) copies its file path.

### 15.3 SID keyboard

The Keyboard tab turns the computer keyboard into a piano: `Z S X D C V G B H
N J M , L . ; /` is the lower octave with its sharps on the row above, and `Q
2 W 3 E R 5 T 6 Y 7 U I 9 O 0 P` the next octave up; Up and Down change the
octave. Three voices play. On screen you set the waveform, ring and sync, pulse
width, the envelope, the filter and the volume, and PAL or NTSC and the chip
model. The audio stops three seconds after the last key.

`Rec` keeps the notes you play (up to 8) and `To SFX` turns the sound on the
screen (waveform, envelope, pulse width, filter, volume) and those notes into a
new effect in `music/effects.sfx`: the first note is the effect's note and the
others become its arpeggio steps. Without `Rec` the last note played is used.
A toast opens the sound effects editor, where the effect plays and exports as a
player (15.8) like any other.

### 15.4 Music tools and menu

A tune whose tracker (or `sidreloc`) is not set up shows an `Open Tools` button
in the message; the tune's song line has a `Locate tracker...` button that
opens the Tools window at that tracker.

`Add to project` (a button on the Player tab's tune card and in the HVSC tab,
`A` in the HVSC list,
and `View > SID > SID: Add Tune to Project and Insert Player`) takes the tune
you are listening to or have selected, copies it to `music/` (a name that is
free; the same tune twice is one entry), lists it in the project file and
writes the include lines and the player code at the cursor of the shown source,
for its assembler, with the load address of the tune. Then build.

`Music` menu: `Toggle Music Panel`, `Toggle Sound Effects Editor`, `Add Tune to
Project`, `Insert Tune Include at Cursor`, `Insert Player Code at Cursor`,
`Relocate Tune with sidreloc`, `Open Song in Tracker`, `Export Tracker Song and
Rebuild`, `Set SID Chips for VICE`, `Export Sound Effects Player`. The Music
panel has the tabs Tunes and Effects. The Tunes tab has buttons with icons (Add,
Include, Player, Relocate, Tracker, Export, SID chips), wrapping to a second
row in a narrow panel; the tooltip of each names the key: `A` add, `I`
include, `P` player, `R` relocate, `T` tracker, `E` export, `V` SID chips. A
tune row lights up under the pointer, a click selects it, Up and Down move.

### 15.5 Music in the project

List tunes in `pagezero.toml`:

```toml
[[music]]
name = "title"                # default: the file name without its extension
file = "music/title.sid"      # the tune
song = "music/title.sng"      # optional: the tracker's own song
tracker = "goattracker"       # goattracker, sidwizard or cheesecutter
```

`Add Tune to Project` takes the `.sid` selected in the explorer (or a path),
copies it into `music/` when it lies outside the project, and appends the
entry. The tune shows in the memory map, and the Music panel checks it against
code, other tunes and ROM areas. `Insert Tune Include at Cursor` writes the
lines that put the tune at its load address and skip its header, and `Insert
Player Code at Cursor` writes code that calls init and play from a raster
interrupt. The language follows the target: zpasm and ACME, 64tass,
KickAssembler, ca65, cc65 C or Prog8.

`Relocate Tune with sidreloc` runs `sidreloc` (set `tools.sidreloc`, or put it
in `PATH`) to move the tune to the first free page, writes a new file and asks
whether the project should use it. The old file is kept.

### 15.6 Trackers

PageZero starts external trackers; it does not contain one. Set them up in the
settings (the program, and its command-line exporter that turns a song into a
`.sid`):

```toml
[trackers.goattracker]
program = "/opt/goattracker2/goattrk2"
exporter = "/opt/goattracker2/gt2reloc"
export_args = ["{song}", "{out}"]
```

`Open Song in Tracker` starts the tracker with the song. When you come back
to PageZero (the window is activated, or the tracker ends) it notices a saved
tune or song and rebuilds. In a trusted folder it runs the exporter by itself;
elsewhere use `Export Tracker Song and Rebuild`. SID-Wizard has no command
line exporter: set `program` to your own script and export to the tune file
from inside the tracker. When a tracker has no program yet, the Music panel
shows a `Locate tracker...` button after the song line and the failed start offers
`Locate tracker...`: pick the program in the file dialog, PageZero saves it in
the settings and starts the tracker with the song. See [`docs/music.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/music.md) for the defaults of each tracker.

### 15.7 SID chips in a run

VICE has one SID. A project that uses more lists the extra chips' base
addresses (`sid_chips` at the top of `pagezero.toml`, or `Music > Set SID Chips
for VICE`), and tunes with a second or third chip in their headers add theirs.
PageZero starts VICE with `-sidextra` and `-sid2address`... by itself. There
are at most three extra chips, each a multiple of `$20` from `$D420` to `$D7E0`
or from `$DE00` to `$DFE0`; anything else is refused with a message and nothing
starts.

### 15.8 Sound effects editor

The Effects tab (`Toggle Sound Effects Editor`) edits `music/effects.sfx`: per
effect the voice, note, length, gate, waveform steps, ADSR, a moving pulse
width, a filter, an arpeggio and a slide. Keys: Up and Down choose a field,
Left and Right change it (Shift: ten times), Enter acts, Space plays, `S`
saves, `G` writes the export, `N` new, `D` copy, `X` delete, `[` and `]`
choose the effect. Every field also has `-` and `+` buttons (Shift: ten
times), a step row has a delete button, and the toolbar over the graphs has
icon buttons for Play, Save, Export, previous and next effect, New, Copy,
Delete and Undo, each with a tooltip that names its key; rows and effect names
light up under the pointer. Mod+Z undoes and Mod+Shift+Z redoes (Cmd on a Mac, Ctrl
elsewhere): `N`, `D`, `X`, a changed value, a rename and a click on a field
are each one step, and the last 200 steps are kept. Edit > Undo and Redo
do the same while the Effects tab has the keyboard. Quit, close project,
switch project and Close All ask about unsaved effects, and `Save all` in that
question saves them. `Export Sound Effects Player` writes
`music/sfx_player.asm` (ACME, 64tass or KickAssembler syntax), `.s` (ca65),
`.c` (cc65) or `.bas` (BASIC with `POKE`). Space plays the effect through the
SID emulation.

### 15.9 SID registers while debugging

The SID tab of the debug dock shows the decoded registers of the project's SID
chips at each stop. "Player: play $xxxx" measures the first tune's play
routine in raster lines.

## 16. Disk images and cartridges

### 16.1 Disk images (`.d64`, `.d71`, `.d81`) and tapes (`.t64`, `.tap`)

The disk toolbar starts with `Run` and `Run disk`; the buttons that do not fit
in a row of a narrow pane go on the next row, none is dropped. A button that
is off says why in its tooltip (for example "select a PRG file first" or "the
image is read-only"); one that is on shows its key. In the list: Enter runs the
selected PRG (or opens a partition), `R` runs the disk, `I` imports, `E`
exports the selected file, `F2` renames, `Del` deletes, Mod+Z / Mod+Y undo and
redo. `Run` and `Run disk` also work for an image opened with no project.
`Import` asks for the path of a file of the project (relative to the project
folder) and has a `Browse...` button for the system chooser; the chooser itself
cannot be told where to start. The explorer's `Import` on a disk image asks the same way.

PageZero writes and reads disk images itself (no `c1541`). A disk target; the
extension of `output` chooses the format:

```toml
[[targets]]
name = "game"
output = "build/game.d64"       # .d64, .d71 or .d81; or language = "disk"
disk_name = "my game"           # up to 16 characters; default: the target name
disk_id = "01"                  # two characters
tracks = 35                     # .d64: 35 (default) or 40; .d71: 70; .d81: 80
error_info = false              # true appends the error bytes (all "no error")
interleave = 10                 # sector interleave of all files; default: the DOS one
programs = [{ target = "main", name = "game" }]          # PRGs of other targets
files = [{ path = "data/level1.bin", name = "level1", type = "seq", interleave = 15 }]  # type: prg, seq, usr, del
```

**Sector interleave.** A game that reads its files with its own loader often
needs another spacing of the sectors of a file than the DOS default (10 on a
`.d64` and `.d71`, 1 on a `.d81`). `interleave` on a disk target sets the
step for all files of the target; `interleave` on a `programs` or `files`
entry overrides it for that entry. Leaving it out, or `0`, keeps the default.
The value is 1 to 16 on a `.d64` and `.d71` and 1 to 39 on a `.d81`: one less
than the sectors of the shortest track, so the step never lands on the sector
it started from. The step wraps at the end of a track the way the DOS does
(one sector is skipped after the wrap). The directory keeps its own
interleave. The key is refused on a target that is not a disk, and on a tape.

| Format | Tracks | Blocks free when empty | Notes |
|---|---|---|---|
| `.d64` | 35 or 40 | 664 (749 with 40 tracks) | BAM and directory on track 18 |
| `.d71` | 70 | 1328 | two sides; BAM on 18/0 and track 53 |
| `.d81` | 80 of 40 sectors | 3160 | header 40/0, BAM 40/1-2, directory from 40/3, up to 296 entries |

**Disk targets in templates and in the disk tab.** The Raster IRQ template
(`asm-irq`) has a second target, `disk`, that writes `build/disk.d64` with the
program on it; choose it in the target selector to build the image (Build and
Run still use the first target, `main`). When a target of the open project
writes the image shown in a disk tab, a line under the header says `Built by
target "disk"` and warns that the next build replaces the image, so edits made
in the tab are lost. To keep a file on such a disk, add it to the target:
right-click a file of the project in the explorer and choose `Add to build
target "disk"` (one entry per disk target). PageZero adds
`{ path = "..." }` to the `files` of that target in `pagezero.toml` and changes
nothing else in the file (comments and line ends stay); it refuses a file that
is not in the project or is on the target already.

**Tape targets.** A target whose `output` ends in `.t64` or `.tap` (or
`language = "disk"` with such an output) writes a tape with the same
`programs` and `files` lists. Only PRG files go on a tape (`files` entries
have type `prg`); a program may be up to $10000 minus its load address long.
Run attaches the tape and autostarts it (VICE types `LOAD` and `RUN`).

```toml
[[targets]]
name = "tape"
output = "build/game.t64"       # or build/game.tap
disk_name = "my tape"           # .t64 only: the tape name, up to 24 characters
tape_ntsc = false               # .tap only: NTSC pulse lengths (default PAL)
programs = [{ target = "main", name = "game" }]
files = [{ path = "data/level1.prg", name = "level1" }]
```

- `.t64` (the C64S format): a 64 byte header with the tape name, a table of
  32 byte entries (type, start and end address, offset, name) and the data.
  PRG entries are written as closed PRGs (`$82`). Entries that are not tape
  files (memory snapshots) in a tape you edit are kept.
- `.tap` (version 1, `C64-TAPE-RAW`): the standard CBM KERNAL tape format,
  not a turbo loader. Each file is a header block (type `$01` for a program
  that starts at `$0801`, else `$03`; start and end address; the name padded
  with spaces to 192 bytes) and a data block, and every block is recorded
  twice, with the countdown `$89` to `$81` (first copy) and `$09` to `$01`
  (repeat), a parity bit per byte and an XOR checksum. The leader of short
  pulses lasts 10 seconds before the first block and 2 seconds before the
  others. The pulse bytes are short `$30`, medium `$42` and long `$56` for a
  PAL machine; `tape_ntsc` scales them for the NTSC clock. A program loaded
  from a `.tap` is therefore slow: real tape speed.
- The format sources are the C64-Wiki page "Datassette Encoding" and the
  chapter "The emulator file formats" of the VICE manual; the details are in
  the comments of `internal/disk/tapwrite.go` and `t64write.go`.

Every image is checked when it is read: links out of range, loops and
cross-linked chains are reported as errors and never hang the program.

**New disk image.** `File > New Disk Image...` (also in the command palette)
makes an empty formatted image in the project and opens it in the disk tab.
Type the path without an extension (`disks/game`; a taken name gets a number,
the path stays inside the project) and press Enter for a `.d64`, or click
`D64`, `D71` or `D81`. Then type the disk name (up to 16 characters) and the
two-character disk ID. Click `T64` to make an empty tape instead (it asks for
the tape name only). The type column marks a locked file with `<`; a
separator shows as `del` (the legend is in the disk view's header).

**Disk tab.** Opening a `.d64`, `.d71`, `.d81`, `.t64` or `.tap` (explorer,
File > Open, quick open) shows it in a disk tab: the directory on the left,
the BAM on the right (every sector coloured by the file that owns it; red is a
block used by no file; click a sector to select its file), and a toolbar.

- Import adds one or more host files in one step (name and type come from the
  file name: `.prg`, `.seq`, `.usr`, `.del`; one Undo takes them all back), Export writes the selected file into a folder
  (`name.prg`; an existing file is never overwritten, a number is added).
- Rename takes PETSCII names typed as ASCII; write `{$xx}` for any other byte
  (graphic characters, a shifted space). Type cycles prg, seq, usr, del; Lock
  sets the lock flag; Move up and Move down (Alt+Up, Alt+Down) reorder the
  directory; Separator adds a line made of a closed `DEL` entry without blocks
  (dashes, a graphic line or a name of your own); Delete frees the blocks.
- Disk name and ID change the header.
- The buttons are in groups with a line between them: Run (Run, Run disk),
  the selected entry (Open, Records, Back), files (Import, Export, Rename,
  Delete, Undo, Redo, Save), order (Move up and down, Separator) and disk
  (New, Disk name, Disk ID, File type, Lock file). Each has an icon, and its
  tooltip says what it does, with its key, or why it is off. When the row is
  too narrow the labels go and only the icons stay (Run and Run disk keep
  theirs), then the row wraps. A tape image shows only the buttons that apply
  to it. Over the block map a key names the colours: free, files, the
  selected file (white) and the directory with the BAM; the header says that
  `<` after a type marks a locked file and `del` a separator.
- Run starts the selected closed PRG in VICE: the whole image is autostarted
  with that file chosen, so the program can load the other files of the disk.
  Run disk (also in the context menu) autostarts the image, which loads its
  first program. Unsaved changes are saved first. Both need an open C64
  project. Only where VICE cannot choose a file (a 1581 partition, a tape
  image) is the PRG taken off the image into a temporary folder and run
  alone, without the other files.
- Every change is made in memory, can be undone and redone (Ctrl+Z,
  Ctrl+Shift+Z or the buttons), and is written by Save (Ctrl+S, Save All)
  through a temporary file and a rename. Closing a changed image asks first.
- Keys in the list: Up, Down, Home, End, Page Up, Page Down, F2 rename,
  Delete delete, Enter or a double click enters a 1581 partition, Backspace
  goes back.
- A `.t64` tape is edited like a disk: Import (PRG files only), Export,
  Rename, Move up, Move down, Delete, Name (the tape name), Undo, Redo and
  Save work; New, Type, Lock, Separator and ID do not apply. A `.tap` is read
  only: you can look at it and export files, not change it (write one with a
  tape target). A partition of a writable `.d81` is a disk of its
  own: Enter opens it, and everything below (import, rename, delete, REL
  files) works inside it and is undone with the same undo list.
- New... creates a partition (on the root of a `.d81`: name, then the number of
  tracks, at least 3) or a relative file. A relative file is made in one
  form with three fields: the name, the record length (1 to 254) and the number
  of records. Tab moves between the fields, Enter creates, Esc cancels, and a
  wrong value is shown in the form, which stays open. The record editor opens
  on the new file. Delete on a partition entry removes it and frees its tracks.
- Records... (button and context menu, on a REL entry) opens the record
  editor: Up and Down (or Previous and Next) step through the records, the
  field holds the record as hex bytes (`48 45 4C`, `$48,$45`) or as text after
  a double quote (`"HELLO`), Enter or Write stores it (zero padded to the
  record length; one undo step), Esc closes. The number after the last record
  adds a record. A `.tap` lists the files of the standard
  KERNAL loader and shows anything else as an "unknown block"; a damaged
  file (bad checksum in both copies) is marked. Exporting a sequential file
  from a tape gives the whole last block: the tape does not say where the data
  ends, so its zero padding stays.

**In the explorer** an image has a chevron like a folder. Its entries are
listed under it (a 1581 partition is a folder), with the type as the file
extension. Right click an image or an entry for Open in disk editor, Import,
Export (into a folder you choose, or next to the image), Rename and Delete.
Select several rows with Shift or Ctrl/Cmd click. Drag entries onto a folder
of the project to export them there, drag project files onto an image to
import them, and drag entries onto an image to copy them; one drop is one
undo step. A split shows the same image in both groups.
Changes made this way go to the disk tab of the image (opened if needed), so
they are undoable and are written when you save.

The library (package `internal/disk`) does the same without the window
(`NewT64`, `Tape.AddFile`, `Delete`, `Rename`, `Move`, `SetName` for tapes;
`NewTapWriter` for `.tap`):
images are created, edited in place, and their BAM is read per sector with the
owner of every used block. A `.d81` partition (a CBM entry) can be created
(`CreatePartition`: whole tracks, at least 3, taken from a free run), written
to like a disk of its own (`PartitionRW`: files, directory, REL files) and
deleted with its tracks (`DeletePartition`). Relative files (REL) are created
with a record length and a number of records (`CreateREL`), and records are
read and written by number (`ReadRecord`, `WriteRecord`; a record beyond the
end makes the file grow). The side sectors are written the way the drives'
DOS does: up to 700 data blocks on a `.d64` and `.d71`, up to 3000 on a
`.d81`, which also gets the super side sector. The disk tab offers all of
this (New..., Records..., Delete on a partition). With VICE installed, running
`PAGEZERO_VICE_TESTS=1 go test ./internal/disk` makes c1541 `validate` images
with REL files, which would rewrite the BAM if the side sectors were wrong. The `.t64` reader copes with the common broken headers
(entry count 0, wrong end address, cut-off data) as VICE does; the `.tap`
reader takes versions 0, 1 and 2 and decodes KERNAL (ROM loader) files.

### 16.2 Cartridges (`.crt`)

PageZero writes and reads `.crt` itself (the VICE CRT format, no `cartconv`).
A cartridge target:

```toml
[[targets]]
name = "cart"
output = "build/game.crt"       # or language = "cart"
cart_type = "easyflash"         # 8k (default), 16k, ultimax, magic-desk, easyflash, ocean, dinamic, funplay, gmod2
cart_name = "my game"           # up to 32 ASCII characters
chips = [
  { target = "rom" },                                  # bank 0, at the PRG's load address
  { bank = 1, chip = "romh", path = "data/x.bin" },    # a file
  { bank = 1, path = "data/y.bin", address = 0x8100 },
  { bank = 2, path = "build/game.prg", spread = true },  # 8K per bank from bank 2 on
  { bank = 9, path = "data/z.bin", offset = 256, length = 4096 },
]
eapi = "lib/eapi.bin"           # easyflash only, optional
```

An entry may take a piece of its data: `offset` (bytes to skip, default 0) and
`length` (bytes to take, default: to the end). For a PRG the 2-byte load
address is not counted: offset 0 is the first byte after it. The piece must lie
in the data (the build says so when it does not) and, without `spread`, fit
one chip (8K, or 16K where ROML runs on into ROMH). `spread = true` cuts the
data into 8K pieces and fills the chip (ROML, or the `chip` named) of
consecutive banks from `bank` on, one after the other, each piece at the start
of the chip; the last piece may be shorter. A load address is not used for a
spread and `address` is not allowed with it. It is an error when the pieces
run past the last bank of the cartridge type or onto another entry. A piece
(`offset`, `length` or `spread`) brings no debug information of its program.
A `path` that is the `output` of another target builds that target first, so
the cartridge never takes an old copy (like `needs`, each target once).

Build and Run on a program that is an input of a cartridge target builds and
runs the cartridge (`-cartcrt`) from a private temporary copy, so what VICE
writes back when it ends (an EasyFlash image, flash writes) never changes the
built `.crt`. Debug starts it under the debugger. The
EasyFlash API (EAPI) is not shipped; give your own image with `eapi = "path"`
and it is checked (768 bytes, signature `eapi`) and placed at `$B800` of bank 0.
`dinamic`, `funplay` and `gmod2` are fixed-size (128K, 128K, 512K) and always
write every bank. Templates "8K cartridge" and "EasyFlash cartridge with two banks" show
a working setup. [`docs/cartridges.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/cartridges.md) has the details.

### 16.3 The `.prg` inspector

Opening a `.prg` file (explorer, `File > Open File`, quick open) shows a
read-only tab instead of its bytes as text. It lists:

- the load address, the end address and the size;
- the type: a BASIC program (a BASIC start address and a well-formed first
  line) with the target of its `SYS`, a BASIC program without one, or machine
  code;
- the BASIC listing, in BASIC V2 and in every dialect (Simons' BASIC, TSB,
  TSBneo) that reads the file differently;
- the disassembly from the entry point (the `SYS` target, or the load address
  of machine code) to the end of the file, at most 4096 lines. A `SYS` that
  points outside the file is reported and nothing is disassembled;
- a hex dump of the data.

`Build > Export PRG BASIC Listing as Source` writes the listings as `.bas`
files next to the program (the V2 listing as `name.bas`, another dialect as
`name.<dialect>.bas`), and `Build > Export PRG Disassembly as Source` writes
`name.asm` (`* = $addr` and one instruction per line, 64tass-style `.byte` for
data). An existing file is never overwritten; a number is added to the name.
The new file opens in a tab. A file larger than 64 KB and a load address, or
shorter than two bytes, is refused.

### 16.4 Open .prg as Project

`File > Import > Open .prg as Project…` turns an existing program file into
an editable project that builds back to the same bytes. It asks for:

1. the `.prg` file (system dialog);
2. the folder for the project (system dialog). An empty or new folder is used
   as it is; a folder with files gets a new subfolder named after the
   program (`name`, `name-2`, ...). Nothing that exists is changed;
3. one dialog with the other choices, which start as you chose last time:
   - the assembler: Built-in (zpasm, ACME syntax), ACME or 64tass (the two
     must be installed). KickAssembler is not offered;
   - the machine: Auto, C64, VIC-20, Plus/4, C128 or X16;
   - when VICE is set up, whether to run the program in VICE first (No, 10 s
     or 30 s; 10 s the first time). Up and Down move between the rows, Left
     and Right change a choice, Enter imports.

What is made:

- `pagezero.toml` (the machine, and for a VIC-20 its RAM expansion; the
  target `main`), `.gitignore` and a `README.md` that says what was imported,
  its size and CRC-32, the limits and every note below. The program file
  itself is not copied into the project.
- A program that is only BASIC lines becomes `src/main.bas`, listed with the
  detokenizer (the machine's own BASIC, or Simons' BASIC, TSB or TSBneo when
  one of them reads the file without unknown tokens and tokenizes back to the
  same bytes).
- Anything else becomes `src/main.asm` (plus `src/equates.asm`). The BASIC
  stub stays as `!byte` rows with its listing in a comment. The code is found
  from the entry points: the `SYS` targets, the load address of a program
  with no stub, the addresses a program stores into the IRQ, BRK and NMI
  vectors (`lda #<irq / sta $0314 / lda #>irq / sta $0315`; those two loads
  are written as `#<irq` and `#>irq`) and, with a trace, every instruction
  that ran. From there the walk follows `JSR`, `JMP` and branches and stops
  at `RTS`, `RTI`, `BRK` and `JMP`. An indirect jump is reported and not
  followed. Everything not reached is data: `!byte` rows of eight bytes,
  `!text` for runs of four or more printable characters (not for 64tass),
  and `!fill` for runs of eight or more equal bytes. Labels: `start`,
  `sub_xxxx` (a `JSR` target), `loc_xxxx` (a jump or branch target) and
  `data_xxxx` (read or written by absolute addressing, or half of an address
  pair). Addresses outside the program get the names of the memory
  documentation (`CHROUT`, `EXTCOL`, `CINV+1`) from `equates.asm`.
- Undocumented opcodes are never taken as code. An instruction that reads a
  zero page address through the absolute form (`ad 20 00`) is written as bytes
  with the instruction in a comment, because an assembler would encode it
  shorter.

After writing, the project is built and the result compared with the
original. The status line says it builds to the same bytes, or names the
first note (a different byte, a failed build, or that the assembler is not
installed). The new project opens with `src/main.asm` or `src/main.bas`.

The trace starts the program in VICE with the profiler on (no sound), lets it
run for the chosen time and takes every instruction that ran as code. It
sees only what the program does in that time: code behind a key, the joystick
or a later moment is not found and stays data, and the first moments of the
start-up can be missed. The machine is the guessed or chosen one; a machine
without VICE (X16) is not traced.

The machine is guessed from the load address and the chips the code
touches: `$1C01` and `$4001` are a C128, `$1201` and `$0401` a VIC-20, `$1001`
a Plus/4 or a VIC-20 (BASIC 3.5 tokens, then the TED against the VIC and the
VIAs decide), `$0801` a C64, or an X16 when the code touches VERA (`$9F00`)
and no C64 chip. Choose the machine when the guess is wrong.

Limits: code reached only through jump tables, indirect jumps or return
addresses pushed by hand is data unless a trace saw it; data inside code (a
string after a `JSR`) can make the code behind it look wrong; a BASIC listing
that does not tokenize back to the original bytes is a close reading, and the
README says so.

## 17. Ultimate 64 and 1541 Ultimate II+

A second run target: send the built program to a real machine over the local
network (firmware 3.x REST API). There is no debugging on the device.

```toml
[ultimate]
host = "192.168.1.64"      # host or host:port, default port 80
password = ""              # optional, sent as X-Password; moved to the keychain on use (where there is one)
timeout_seconds = 10
```

You do not have to edit the file: `Settings > Real hardware` has the rows
`Ultimate address`, `Ultimate password`, `Ultimate timeout`, `Test Ultimate
connection` and `Clear Ultimate password`. Click a row, type the value, press
Enter to save or Escape to cancel. The password is hidden while you type and is
saved in the system keychain, never in the settings file, where the system has
one; `Clear Ultimate password` asks first (`Keep` is the default) and then
removes it. The timeout is in seconds (empty means 10, at most 120), and `Test
Ultimate connection` tries the address and password at once. Editing
`settings.toml` by hand is only a fallback.

The three Ultimate commands are in the submenu `Build > Ultimate`. While Ultimate
is the selected target, the Run button of the toolbar reads "Run on Ultimate"
and sends there. A failed send shows a toast with a "Test connection" button.
`Build > Ultimate > Build and Run on Ultimate` builds the target and sends the output
(`.prg` is run, `.crt` is started, a disk image is mounted in drive A and
loaded and run). `Build > Ultimate > Test Ultimate Connection` checks the connection.
`Build > Ultimate > Check Ultimate (Reset and Run)` resets the machine, runs a tiny
test program and confirms through the API that it ran. None has a default
key; bind one in `keymap.toml` (commands `run.ultimate`, `ultimate.test` and
`ultimate.check`). Shift+F5 cancels a send; it cannot stop a program that
already runs on the device.

On macOS the password is kept in the Keychain and on Windows in the Credential
Manager. Write it in `password` once; the next time an Ultimate command runs,
PageZero moves it into the store and removes it from the settings file (write a
new one in the file to change it). On Linux there is no keychain support yet (it
would need a Secret Service keyring such as GNOME Keyring or KWallet), so the
password can only live in the settings file. Enter on the row then asks first:
`The password will be saved in the settings file as plain text (not encrypted),
readable by your user account. Save it?` with `Save in settings file` and `Don't
save`. After a yes the password is written to `settings.toml` as plain text,
with file mode 0600 (only your account can read it), so use one that you use
nowhere else. The row then shows `in the settings file`, and `Clear Ultimate
password` asks first (`Keep` is the default) and then removes the line again (if
that fails, the message says to delete the password line by hand). When the
device answers 401 (wrong password), the toast has `Open Settings`, which opens
Settings on the password row. Only addresses on the local network are accepted,
over plain HTTP. This was tested only against a fake server ([section
25](#25-what-was-and-was-not-verified)).

### 17.1 TeensyROM, SD cards and a real 1541

Three more ways to put a build on real hardware, all in `Build > Real Hardware`
and in the command palette. They are set in `Settings > Real hardware` (the keys
are in `settings.toml`, table `[hardware]`; a project file never names a port, a
folder or a program). The sources of every protocol and command line are in
[`docs/hardware.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/hardware.md).
None of this was tried on the real hardware ([section
25](#25-what-was-and-was-not-verified)).

- **Send to TeensyROM** (`hardware.teensyrom`) builds the target and sends
  the `.prg` over the USB serial port of a TeensyROM cartridge, then starts
  it. In Settings choose the **TeensyROM port** (Enter or Right steps through
  the ports found now, Left steps back; the usbmodem or ttyACM or COM ports)
  and, when needed, **TeensyROM stores files on** (SD card, the default, or
  USB drive). PageZero puts the file in `/PageZero/` on that storage (a file
  of an earlier send is replaced) and launches it. **Test TeensyROM
  Connection** (`hardware.teensyromTest`) asks the cartridge for its firmware
  and version. The cartridge must show its menu (not the minimal firmware, not
  a running program that blocks commands); the messages say so. Only a
  `.prg` is sent; a cartridge or disk image is not.
- **Copy to SD Card…** (`hardware.sdcard`) writes the build output (`.prg`,
  `.crt`, `.d64`, `.d71`, `.d81`, `.g64`, `.t64`, `.tap`) to a folder you
  choose, normally the root of the mounted card of a Kung Fu Flash, an SD2IEC
  or a Pi1541. The name is made safe (letters, digits, `-` and `_`, at most 16
  characters, no spaces). Polish and other Latin letters become plain ASCII
  (`zolw.prg`). A name that was cut or lost letters gets a short `~` and three
  hex digits (a hash of the whole name) inside the 16 characters, so two
  programs never share one file. The question before a replace names the
  source file. A file of that name already on the card is replaced
  only after you say yes. The write goes through a temporary file, so a pulled
  card never holds half a program. When it is done, eject the card in your
  system before you pull it out. With **SD card folder** set in Settings the
  dialog is skipped. Kung Fu Flash also has a USB port with the EasyFlash 3
  protocol; PageZero does not use it (its only host program is
  `ef3usb` from the Kung Fu Flash repository, see `docs/hardware.md`).
- **Write Disk to 1541…** (`hardware.disk1541`) writes the `.d64` of a disk
  target to a real 1541 through a ZoomFloppy or another OpenCBM adapter, with
  `d64copy` of your OpenCBM installation (and `cbmctrl detect` to look for
  the drive first). `d64copy` and `cbmctrl` are in the Tools window (install
  with Homebrew `opencbm` on macOS, apt `opencbm` on Debian and Ubuntu; on
  Windows install OpenCBM from its web page and use Locate). The drive number
  (8 to 11) is in Settings. Before it writes, a question names the drive and
  says the disk in it will be overwritten (the default button is Cancel).
  The progress shows in the status bar; Stop cancels (d64copy then resets
  the bus). **Test 1541 Drive** (`hardware.driveTest`) runs `cbmctrl detect`.
  The exit status of `d64copy` is not trusted (it is 0 after a failed
  copy); the copy counts as done only when `d64copy` reports the blocks it
  copied and no fatal message.

A command that cannot run says why in the menu, the palette and the status
line: no port chosen, OpenCBM not set up, or a target that builds another kind
of file. TeensyROM and the 1541 are C64 hardware, so they are off in projects
of other machines; the card copy works for every machine.

## 18. Trusted folders

Some features run a program on files of the folder you opened: a
KickAssembler build (it runs Java plugins a source may name), the C and Prog8
6502 panel updating as you type, the cc65 check on save, clangd reading a
project's `.clangd`, and the automatic tracker export. They work freely only in
a folder you have trusted. When you open a folder whose project uses one of
them (KickAssembler, TRSE, C or Prog8 targets), a notification asks "Trust this
folder?" with **Trust folder** and **Not now**; the folder opens either way. Others, such as ACME, 64tass, cc65 builds and
zpasm, run no project code and need no trust.

The Git panel ([section 9.1](#91-the-git-panel)) also needs a trusted folder: a repository can name
programs in its own configuration.

The Lua scripts in the project's `scripts` folder are loaded only from a
trusted folder ([section 14c](#14c-user-scripts-lua)); your own scripts in the
config folder are always loaded.

`File > Trust Project Folder...` (after a confirmation) adds the folder to
`[trust] folders` in your settings; a folder is trusted with everything below
it. `Stop Trusting Project Folder` removes it. A project file can never trust
itself.

## 19. Keyboard shortcuts

The default keymap is VS Code style. In the tables, **Mod** is Cmd on a Mac and
Ctrl on Windows and Linux. A key written with Ctrl is the real Ctrl key on
Windows and Linux; on a Mac see the table after this one. Ctrl+Alt is avoided
for new bindings because Windows treats it as AltGr (Polish letters); only the
Linux keys listed in the Linux section below use it.

Many keys are Alt+Shift+letter or digit on Windows and Linux. When two keyboard
layouts are installed, Windows switches the input language on Alt+Shift pressed
and released on its own; a chord with a third key does not do that, and every
Alt+Shift binding here has one (a test checks it). If the language still
switches on your machine, turn off the hotkey in the Windows language settings
(Advanced keyboard settings, Input language hot keys) or move the command in
`keymap.toml`.

A problem in `keymap.toml` (for example an unknown top-level key or table, such
as a mistyped `[key]`) is a warning, and the rest of the file still
applies. The list of warnings stops at 50 entries and ends with "and N more".
The graphics editors take Undo, Redo, Save, Copy and Paste from this file too.

| Key | Command |
| --- | --- |
| Mod+Shift+B | Build |
| Ctrl+F5 | Build and Run |
| Alt+F5 | Apply Changes to Running Program |
| Alt+F6 | Save VICE Snapshot |
| Alt+F7 | Restore Last VICE Snapshot |
| Shift+F5 | Stop |
| F5 | Start Debugging / Continue |
| F6 | Pause |
| F7 | Step One Frame |
| F9 | Toggle Breakpoint |
| F10, F11, Shift+F11, Ctrl+F10 | Step Over, Step Into, Step Out, Run to Cursor |
| Mod+Shift+M | Toggle Problems |
| Ctrl+Shift+T (Cmd+U on a Mac) | Run Tests |
| Ctrl+Shift+G | Toggle Git Panel |
| Alt+Shift+C, Alt+Shift+A, Alt+Shift+P | Git Commit, Stage All Changes, Push |
| Alt+Shift+, and Alt+Shift+; | Git Fetch, Git Pull |
| Alt+Shift+M, Alt+Shift+S | SID Play or Pause, SID Stop |
| Alt+Shift+X (Cmd+Alt+X) | Close Editor Group |
| F8, Shift+F8 | Next, Previous Problem |
| Alt+Shift+H (Cmd+Alt+Shift+H on a Mac) | Toggle Bookmark |
| Alt+Shift+], Alt+Shift+[ (Cmd+Alt+Shift+] and [ on a Mac) | Next, Previous Bookmark |
| F4, Shift+F4 | Edit Data at Cursor in Graphics Editor, Import Picture |
| Mod+N, Mod+O | New File, Open File |
| Mod+S, Mod+Shift+S | Save, Save As |
| Mod+W | Close Tab |
| Ctrl+Tab, Ctrl+Shift+Tab | Next, Previous Recent Tab |
| Ctrl+PageDown, Ctrl+PageUp (Mac: Cmd+Alt+], Cmd+Alt+[) | Next, Previous Tab (strip order) |
| Mod+Z, Mod+Shift+Z | Undo, Redo |
| Mod+X, Mod+C, Mod+V, Mod+A | Cut, Copy, Paste, Select All |
| Mod+D, Mod+Shift+L | Add Next Occurrence, Select All Occurrences |
| Mod+F | Find |
| Mod+H (Cmd+Alt+F on a Mac) | Replace |
| Enter, Shift+Enter in the find bar | Next, Previous Match |
| F3, Shift+F3 (Cmd+G, Cmd+Shift+G on a Mac) | Find Next, Find Previous |
| Alt+Enter in the find bar | Select All Matches |
| Mod+Shift+F | Find in Files |
| Esc | Close the find bar |
| Alt+Up, Alt+Down, Esc | Add Cursor Above, Below, Single Cursor |
| Ctrl+Shift+Up, Ctrl+Shift+Down (Option+Up, Option+Down on a Mac) | Move Line Up, Move Line Down |
| Ctrl+Shift+D, Ctrl+Shift+K (Option+Shift+Down, Option+Shift+Up on a Mac) | Duplicate Line Down, Duplicate Line Up |
| Mod+Shift+[, Mod+Shift+] | Fold, Unfold |
| Mod+K then Mod+0, Mod+K then Mod+J | Fold All, Unfold All |
| Mod+K then Mod+8 | Fold All Comments |
| Alt+Z (Cmd+Alt+Z on a Mac) | Word Wrap |
| Mod+B | Toggle Explorer |
| Mod+Shift+P | Command Palette |
| Mod+P | Go to File |
| Mod+T | Go to Symbol in Project |
| Ctrl+G | Go to Line |
| Ctrl+Shift+Y, Ctrl+Shift+J | Go to Address, Go to BASIC Line |
| F12, Shift+F12 | Go to Definition, Find References |
| F2 | Rename Symbol (in the editor; F2 in the tree renames the file) |
| Mod+\, Mod+Shift+\ | Split Right, Split Down |
| Mod+1 to Mod+4 | Focus Group 1 to 4 |
| F1 | Help on the word at the cursor |
| Mod+. | Quick Fix (BASIC assistant) |
| Shift+F10 | Show Context Menu |
| Alt+F10 (also a tap of Alt on Windows and Linux) | Focus Menu Bar (Windows and Linux) |

The commands without a key (SID, music, profiler, Ultimate, trust, 6502
panel, memory map, help panel, the other Git commands) are in the menus and the palette.

**On a Mac** the IDE uses no Control key except Ctrl+Tab and Ctrl+Shift+Tab
(between tabs). macOS keeps Ctrl+F1 to Ctrl+F8 for its keyboard navigation
(Ctrl+F5 is "Move focus to the window toolbar"), Ctrl+arrows for Mission
Control and Spaces, and the Vim mode takes Ctrl+letter. A Mac laptop needs Fn
for F-keys, so running and debugging also have Cmd keys, and the menus show
those. The menus always show the key of the keymap in use. These keys differ
from the table above:

| Key on a Mac | Windows and Linux | Command |
| --- | --- | --- |
| Cmd+R | Ctrl+F5 | Build and Run |
| Cmd+Shift+R (and F5) | F5 | Start Debugging / Continue |
| Cmd+Alt+. (and Shift+F5) | Shift+F5 | Stop |
| Cmd+Alt+Shift+. | Ctrl+Shift+F5 (JetBrains: Ctrl+F5) | Restart Program |
| Cmd+Alt+Shift+P (and F6) | F6 | Pause |
| Cmd+Alt+Shift+A (and Alt+F5) | Alt+F5 | Apply Changes |
| Cmd+Alt+Shift+S, Cmd+Alt+Shift+L (and Alt+F6, Alt+F7) | Alt+F6, Alt+F7 | Save and restore a VICE snapshot |
| Cmd+Alt+Shift+G (and F7) | F7 | Step Frame |
| Cmd+Alt+Shift+T (and Cmd+F10) | Ctrl+F10 | Run to Cursor |
| Cmd+Alt+Shift+B (and F9) | F9 | Toggle Breakpoint |
| Cmd+Alt+O (and F10) | F10 | Step Over |
| Cmd+Alt+I (and F11) | F11 | Step Into |
| Cmd+Alt+U (and Shift+F11) | Shift+F11 | Step Out |
| Cmd+Alt+B (and F12) | F12 | Go to Definition |
| Cmd+Alt+E (and Shift+F12) | Shift+F12 | Find References |
| Cmd+Alt+K (and Shift+F10) | Shift+F10 | Show Context Menu |
| Ctrl+F2 (macOS's own key) | Alt+F10, a tap of Alt | Focus Menu Bar |
| Cmd+Q | (File > Exit) | Quit, asking about unsaved files |
| Cmd+, | (File > Settings) | Settings |
| Cmd+L | Ctrl+G | Go to Line |
| Cmd+Alt+G | Ctrl+Shift+Y | Go to Address |
| Cmd+Alt+J | Ctrl+Shift+J | Go to BASIC Line |
| Cmd+9 | Ctrl+Shift+G | Toggle Git Panel |
| Cmd+Alt+C, Cmd+Alt+A, Cmd+Alt+P | Alt+Shift+C, Alt+Shift+A, Alt+Shift+P | Git Commit, Stage All Changes, Push |
| Cmd+Alt+, and Cmd+Alt+; | Alt+Shift+, and Alt+Shift+; | Git Fetch, Git Pull |
| Cmd+Alt+M, Cmd+Alt+S | Alt+Shift+M, Alt+Shift+S | SID Play or Pause, SID Stop |
| Cmd+Alt+X | Alt+Shift+X | Close Editor Group |
| Cmd+G, Cmd+Shift+G (and F3, Shift+F3) | F3, Shift+F3 | Find Next, Find Previous |
| Cmd+Alt+F | Ctrl+H | Replace |
| Cmd+U | Ctrl+Shift+T | Run Tests |
| Cmd+Alt+Up, Cmd+Alt+Down | Alt+Up, Alt+Down | Add Cursor Above, Below |
| Option+Up, Option+Down | Ctrl+Shift+Up, Ctrl+Shift+Down | Move Line Up, Move Line Down |
| Option+Shift+Down, Option+Shift+Up | Ctrl+Shift+D, Ctrl+Shift+K | Duplicate Line Down, Duplicate Line Up |
| Cmd+Alt+Z | Alt+Z | Word Wrap |

**Move and duplicate lines.** The keys are the same in both keymaps and work
on every line a cursor touches (a selection touches all its lines, but not
the last one when it ends at the very start of it). Move Line Up and Down
move the lines by one, the selections go with the text, and at the first or
last line nothing happens. Their bookmarks, breakpoints and folds go along,
and Undo puts everything back as one step. Duplicate Line Down copies the
lines below themselves and the selections move onto the copy; Duplicate Line
Up puts the copy above and the selections stay on it. Whole lines are copied,
also when a selection covers only part of a line. The copy gets no bookmarks,
breakpoints or folds. Ctrl+D stays Add Next Occurrence (and Ctrl+Alt is AltGr
on Windows), so duplicating is on Ctrl+Shift+D and Ctrl+Shift+K. In Vim mode
the move and duplicate keys of a Mac and Ctrl+Shift+Up and Down are Vim's;
use `:m`, `:t` or the menu (Selection). Add Next Occurrence is on Alt+D in Vim
mode, because Ctrl+Shift+D duplicates.

In the JetBrains keymap on a Mac, Cmd takes the place of Ctrl as in IntelliJ's
macOS keymap: Cmd+F9 builds, Cmd+F2 stops, Cmd+F8 toggles a breakpoint, Cmd+W
closes a tab, Cmd+D adds the next occurrence, Cmd+Alt+G goes to an address and
Cmd+Alt+J to a BASIC line. Running, stepping and the context menu use the same
Mac keys as the VS Code keymap (Cmd+R, Cmd+Shift+R, Cmd+Alt+., Cmd+Alt+O, I, U,
E, K; Go to Definition stays Cmd+B), Cmd+Alt+R resumes as in IntelliJ, and Replace
moves from Cmd+R to Cmd+Alt+F (Replace in Files Cmd+Alt+Shift+F). The menu bar
is the macOS one (Ctrl+F2 reaches it from the keyboard).

In the Vim mode on Windows and Linux, Vim takes Ctrl+letter while an editor
has the keyboard, and Ctrl+Shift+letter (Alt+letter for Find, Explorer, Go to
File and Go to Line, whose Ctrl+Shift key is taken) runs the IDE command of
Ctrl+letter, or `ide_keys` in `vim.toml` hands chosen Ctrl keys to the IDE;
see "Keys Vim takes from the IDE" in [section 9](#9-the-window-and-the-editor).

**Other keymaps.** `Help > Customize Keyboard Shortcuts` creates and opens
`keymap.toml` (next to `settings.toml`). Choose the JetBrains preset and/or
change single keys:

```toml
preset = "jetbrains"           # or "vscode" (default)

[keys]
"Mod+Shift+K" = "build"        # bind a key to a command identifier
"F5" = ""                      # free a key
```

A key is written like `Ctrl+Shift+P`; `Mod` is the platform's shortcut key.
Command identifiers (`build`, `run`, `stop`, `debug`, `stepOver`,
`breakpoint.toggle`, `sid.toggle`, ...) are never translated, so the file works
in every language; the file's template lists them.

On Linux, where the window managers take Alt+F5 to Alt+F11, Apply Changes also
has Ctrl+Alt+U, Snapshot Save and Restore Ctrl+Alt+H and Ctrl+Alt+R, Step Back
Ctrl+Alt+I and Focus Menu Bar Ctrl+Alt+M (JetBrains keymap: Run to Cursor
Ctrl+Alt+C, Go to References Ctrl+Alt+F; its menu key stays F10). They are not
Alt+Shift letters, because many Linux setups switch the keyboard layout on
Alt+Shift; a key your desktop still takes can be rebound in `keymap.toml`.

## 20. Language of the interface (English and Polish)

The interface, messages and the built-in help exist in English and Polish.
Names of commands and settings stay English so that shortcuts and files work
in both.

- The language is chosen in this order: the `-lang` option, then `language`
  in the `[ui]` section of `settings.toml`, then the system language.
- The system language is `LC_ALL`, `LC_MESSAGES` or `LANG` on Linux, the
  user's locale on Windows, and the first preferred language of System
  Settings on macOS (this works for an app started from Finder or the Dock).
- To choose it in the settings, edit `settings.toml` ([section 6](#6-settings)):

      [ui]
      language = "pl"

  An edit made while PageZero runs applies as soon as you come back to the
  window (it gets the focus). Unless you started with `-lang`, which then
  keeps its language for the whole run.
- To switch at once, use `View > Language > English` or
  `Language > Polski` (in the command palette they are `Language: English` and
  `Language: Polski`). The menus and texts change
  immediately and the choice is written to `[ui] language`.
- To choose it for one run, start the program with `-lang`:

      pagezero -lang pl
      pagezero -lang en

  Windows: add ` -lang pl` after `pagezero.exe` in the target of a shortcut
  (right-click the shortcut > Properties). macOS:
  `/Applications/PageZero.app/Contents/MacOS/pagezero -lang pl`.
- An unknown language falls back to English.

**Stopping a disk write.** Cancel interrupts `d64copy` in the middle of the
write, so the disk in the drive may be half written. The status line and a
warning toast say so and name the next step: write the disk again (the toast
button asks first, as always) or format it.

### 20.1 Accessibility (screen readers)

PageZero describes its widgets to assistive technology: every menu, menu
item, tab, project tree row, button, check box, text field, dialog, panel
and the status bar, and every row of the Bookmarks, Local History and
References lists, has a role and a name, and the names follow the language
of the interface (section 20). The three lists also show where the keyboard
is: a coloured edge on the panel and the full selection colour while the list
has the keys, a dimmer selection when it has not.

What reaches your screen reader depends on the system, because PageZero is
drawn with Gio, which hands these descriptions to the operating system only
on some platforms:

- **macOS**: the menu bar is the system's own menu bar and VoiceOver reads
  it. The window itself (editor, tabs, tree, dialogs) is not exposed:
  Gio has no macOS accessibility backend, so VoiceOver sees one unnamed
  view.
- **Windows**: not exposed. Gio has no UI Automation backend, so NVDA,
  Narrator and JAWS cannot read the window.
- **Linux**: not exposed. Gio has no AT-SPI backend, so Orca cannot read the
  window.
- **Android**: Gio does pass the descriptions to TalkBack, but PageZero
  does not run on Android.

So on the desktop the descriptions are in place but nothing reads them yet;
they will work when Gio gets a backend for your system. The text of the
editor is not described even then (Gio has no text interface for assistive
technology); the editor only has a name and the role "editor". The
debugger panels and other panels that draw their own lists and tables have a
name and the role "panel" as a whole, not per row; the project tree, the
tabs, the menus, the dialogs and the find bar have a node per row or
button. Check boxes in menus say that they are on, but a menu item that is
off is described as a button.

Every command can be run from the keyboard, with the command palette or a
key (section 19).

## 21. Where files live

| What | macOS | Windows | Linux |
| --- | --- | --- | --- |
| Settings, `keymap.toml`, `vim.toml`, `session.json`, your `scripts` and `snippets` folders | `~/Library/Application Support/pagezero/` | `%AppData%\pagezero\` | `~/.config/pagezero/` (`$XDG_CONFIG_HOME`) |
| Cache (HVSC index, clangd flags, local history in `history/`) | `~/Library/Caches/pagezero/` | `%LocalAppData%\pagezero\` | `~/.cache/pagezero/` (`$XDG_CACHE_HOME`) |
| Tools installed by the Tools window ([7.9](#79-tools-and-emulators)) | `~/Library/Application Support/pagezero/tools/` | `%LocalAppData%\pagezero\tools\` | `~/.local/share/pagezero/tools/` (`$XDG_DATA_HOME`) |
| The program | `/Applications/PageZero.app` | where you unzipped it, or `%LOCALAPPDATA%\Programs\PageZero` | `/usr/bin/pagezero` (deb) or where you put it |

Your projects are wherever you made them; build output is in the project's
`build/` folder. PageZero uses your system's temporary folder for short-lived files of the C
check, the 6502 panel and clangd.

**Logs.** PageZero writes no log file. Messages are shown in the status bar,
the Problems panel and the panels. A start from a terminal also prints
start-up errors there (on Windows there is no console window).

## 22. Troubleshooting

- **macOS: "cannot be opened because Apple cannot check it", or "damaged".**
  [Section 3.1](#31-macos).
- **Windows: "Windows protected your PC".** `More info`, `Run anyway`
  ([section 3.2](#32-windows)).
- **"The VICE emulator is not set."** [Section 5](#5-vice-and-the-roms): set `vice.c64`. On a Mac,
  VICE is not in `PATH` or the usual folders listed there; install it or give
  its full path. The **Install or Locate…** button of the message opens
  `Tools > Tools and Emulators…` on VICE ([section 7.9](#79-tools-and-emulators)).
- **A tool is "not found" (assembler, cc65, Java ...).** A message names the
  missing piece in the Problems panel, the build or the 6502 panel; the
  status bar has an **Install or Locate…** button for it
  ([section 7.9](#79-tools-and-emulators)). Or set its
  path in `[tools]` (absolute path, or a plain name that is in `PATH`). For
  cc65 also check `ca65`, `ld65` and `cc65_home`; for Prog8, Java and
  `64tass`.
- **Nothing happens on Run or Debug.** Build first and read the Problems panel.
  A project needs a `pagezero.toml` (or open one source file). Check that VICE
  is the real `x64sc`.
- **No sound.** The SID player needs an audio output. On Linux install
  `libasound2` or `libpulse0`. VICE's own sound is VICE's setting.
- **Debugger shows nothing or "too old".** Use VICE 3.10. The profiler works
  with 3.8 or later, the timeline and history need 3.10.
- **The window does not open on Linux.** Check your graphics drivers: PageZero
  needs X11 or Wayland and EGL or Vulkan.
- **The window is blank or the program waits on macOS.** With no active display
  (locked screen, SSH session) PageZero waits for one instead of exiting.
- **A settings error such as `settings: emulator.video ... must be "pal" or
  "ntsc"`.** The named key has a wrong value; fix the file. A project error
  names the key in `pagezero.toml`.
- **Keyboard: Alt+Gr letters.** Ctrl+Alt is not used for shortcuts that matter
  on Windows, so Polish letters can be typed (the Linux-only Ctrl+Alt keys are
  not active on Windows).
- **PageZero closed by itself (a crash).** The Go stack of the crash is
  appended to `crash.log` in the PageZero folder (macOS:
  `~/Library/Application Support/pagezero`, Windows: `%AppData%\pagezero`,
  Linux: `~/.config/pagezero`). The file holds only the stack, not your
  files. Each running copy writes its own `crash-<number>.log`, removed at a
  normal exit; after a crash it is added to `crash.log` at the next start,
  and the window then says that PageZero closed unexpectedly, with **Open
  crash.log**. An internal error in a background task is added there too,
  and its message names the task. `crash.log` is started afresh when it
  grows over 256 KB. Attach it when you report the crash.
- **A feature is missing.** See [section 24](#24-not-in-this-version).

When asking for help, give the PageZero version (`pagezero -version`, or
`Help > About PageZero`; on a Mac `PageZero > About PageZero`), your system,
and the text of the message.

## 23. Uninstalling

- **macOS:** drag `PageZero.app` to the Bin. Optionally delete
  `~/Library/Application Support/pagezero` and `~/Library/Caches/pagezero`.
- **Windows zip:** delete the folder. **Installer:** `Settings > Apps`, choose
  PageZero, Uninstall (or run `Uninstall.exe` in the install folder). It
  removes the program, the Start menu entry and its registry keys. Optionally
  delete `%AppData%\pagezero` and `%LocalAppData%\pagezero`.
- **Linux deb:** `sudo apt remove pagezero`. **tar.gz:** delete what you
  copied. **AppImage:** delete the file. Optionally delete `~/.config/pagezero`
  and `~/.cache/pagezero`.

Your projects are never touched.

## 24. Not in this version

These items of the design are not implemented in this version:

- A settings dialog for every setting (the common ones are in `File >
  Settings`; the rest is edited in `settings.toml`; the language is also
  chosen in `View > Language`, see [section 20](#20-language-of-the-interface-english-and-polish)).
- Disk images: decoding turbo tape formats (they show as unknown blocks) and
  writing them; a `.tap` is written, not edited (a `.t64` is edited in the
  disk tab).
- Other machines than the C64, the VIC-20, the Plus/4, the C128 (C128
  mode), the Commander X16 and the MEGA65; the C128's VDC screen and its Z80 are not
  shown by the debugger.
- Debugging Commander X16 programs in PageZero: x16emu has no remote
  interface, so `Debug` starts x16emu's own debugger
  ([section 8.10](#810-commander-x16-projects)). oscar64 and llvm-mos for
  the X16, and 65C02 cycle counts in the gutter.
- More than one breakpoint, Step Out and line steps when debugging MEGA65
  programs: Xemu's monitor has one breakpoint and no step out
  ([Debugging on the MEGA65](#debugging-on-the-mega65)). C and ca65 for the MEGA65, its 28-bit address space and `MAP` banking in
  the memory documentation, and F1 pages for every BASIC 65 word.
- In the Git panel: moving submodules and interactive rebase (listing,
  updating, adding and removing submodules, cherry-pick and revert are done).
- Apple notarization and Windows code signing.

## 25. What was and was not verified

Honest status of the build, taken from [`docs/HANDOVER.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/HANDOVER.md) and
[`docs/release.md`](https://github.com/pstankiewicz/pagezero/blob/main/docs/release.md):

- Run and tested on **macOS**: the editor, builds, VICE launch and debugging,
  profiler, SID engine, graphics. The packages for all systems were built and
  their contents and checksums checked.
- **Windows and Linux**: built and cross-checked, the tests pass on Linux in a
  container, but the program, the installer and the audio output were not run
  on a real Windows or Linux desktop by the developers. The AppImages
  (x86_64 and aarch64) were built and ran in the container smoke test, not on
  a desktop.
- **Shortcuts with Shift on a digit or punctuation key** (for example
  Cmd+Shift+[ on macOS, Ctrl+Shift+[ and Alt+Shift+1 on Linux) are matched by
  the key, not by the Shift character. The Linux part was written and tested
  as a pure function only, without a Linux desktop. On a layout whose key at
  that place is a dead key (the German key left of Backspace, the French
  `^`) the shortcut is named by whatever the layout gives, so the macOS
  table names it as the US key (Cmd+dead acute fires Cmd+=) and Linux leaves
  the name alone.
- **The cost of BASIC lines**: the static cost (bytes, LIST length, tokens,
  addresses, the structured BASIC parts) is tested against known lines and
  the built-in tokeniser. The exact line profile was tested on the built-in
  emulator with real C64 ROMs (the line starts and cycles of a known program
  add up to the run); the VICE sampling was tested with a fake debugger only,
  not against a running VICE. The editor columns, the heat and the BASIC
  Profile panel were tested in the window's test harness, not by hand.
- Tested against **real tools**: VICE 3.10, KickAssembler 5.25, prog8c 12.3.5,
  64tass 1.60, cc65 2.19, oscar64 1.32.273, llvm-mos SDK 23.4.0, clangd 21,
  MOSpeed 1.0.7.3, sidreloc 1.0, gt2reloc 2.77, ct2util 2.10, the full HVSC
  collection. The tools' Windows and Linux builds, C++ sources and locals the
  compilers keep in registers were not tested.
- The **Git panel** was tested with git 2.55 on macOS against temporary
  repositories and a local bare repository (`file://`), including a server that
  asks for a login. Real GitHub or ssh logins, credential helpers and Git for
  Windows were not tried.
- **Plus/4 and C128** projects were run against VICE 3.10's `xplus4` and
  `x128` on macOS (the templates under the debugger, a BASIC program of each
  machine, documented cells read back from the running machine). Real
  machines were not tried.
- **Commander X16** projects were built with the built-in assembler, ACME
  0.97, 64tass 1.60, ca65 and cc65 2.18 (`cx16` target); the X16 BASIC
  tokens were checked against the token tables of the x16-rom source. x16emu
  r49 (macOS arm64) was run for real (`PAGEZERO_X16_TESTS=1`): both
  templates build, load from `-prg`, run (the BASIC one loops, the machine
  code one returns to `READY.`), and `-debug <addr>` is accepted and stops at
  the breakpoint. Screen contents were not compared.
- **MEGA65** projects were built with the built-in assembler (every
  45GS02 opcode, also the prefixed ones, compared with ACME 0.97 `--cpu
  m65`); the BASIC 65 tokens were compared with VICE 3.10's `petcat -w65`.
  xmega65 of the Xemu build 20261205130457 (macOS, arm64) was started for
  real with PageZero's options (`PAGEZERO_MEGA65_TESTS=1`, with the free
  Open-ROMs and a C64-mode program) and stopped again; Run and Debug with
  the built-in Open-ROMs in a fresh profile were tested end to end with
  Xemu master e2a668f built from source. The MEGA65 ROM
  itself (`MEGA65.ROM`) was not available, so BASIC 65 programs and the
  templates were not run in the emulator, and no real MEGA65 was tried.
- **Not tested with the real hardware:** TeensyROM (the protocol framing was
  tested against a fake cartridge written from the documented protocol; the
  serial port code for macOS, Linux and Windows was only compiled), the SD
  card copy (tested on temporary folders, not on a real card or a Windows
  drive letter), and writing a disk to a real 1541 with OpenCBM (tested with
  fake `d64copy` and `cbmctrl` scripts that print what the OpenCBM sources
  print). See [section 17](#17-ultimate-64-and-1541-ultimate-ii).
- **Not tested with the real thing:** Ultimate 64 and U2+ (only a fake
  server; this includes the reset-and-run check), the Windows Credential
  Manager backend (cross-built only), Simons' BASIC and TSB images, the editors of GoatTracker and
  CheeseCutter, SID-Wizard.
- The **built-in emulator's NTSC machine** (section 5.1) was checked with the
  real KERNAL and BASIC of a local VICE installation (boot to READY, `$02A6`
  is 0 and the KERNAL's 60 Hz timer is $4295) and with synthetic programs
  (frame length, raster interrupt on line 262, TOD at 60 Hz, a raster split).
  Its picture was not compared with screenshots of VICE's NTSC machine, and
  no real NTSC C64 was tried.
- The **Frame X-ray** (section 12.3) runs on a model of the VIC-II bus timing,
  not on VICE. The model was compared with real VICE 3.x `x64sc` on macOS (PAL
  and NTSC, with `-sounddev dummy`) for the bad line stall, sprite DMA with
  seven sprite masks, the change time of `$D012`, the raster flag, the DMA
  delay of a mid-line YSCROLL write, the double-IRQ stable raster and the side
  border opening (screenshots), all agreeing cycle for cycle; see
  `docs/vicxray.md` for the gated test and for what the model does not cover
  (pixels, collisions, the late-BA data values, NMI, CIA 2, the real KERNAL,
  the NTSC vertical border cycle). The panel itself was driven by headless
  tests only; no one looked at it by hand on a real desktop. The colours are
  theme tokens that were not contrast-checked as fills in every theme.
- Real keyboard and mouse input in the window was driven only by headless
  tests that send synthetic events. No one has tried it by hand on a real
  desktop, so expect input details (shortcuts the system keeps for itself,
  input methods, touchpad gestures) to differ.

**Version 1.5 additions.** These were tested by the developers on macOS with
headless tests and fakes; the points below were not tried on a real system.

- **Command line** (`pagezero build`, `test`, `run`): run on macOS. The Windows
  behaviour (the window program that `cmd` and PowerShell do not wait for,
  `start /wait`) was not run on Windows.
- **MCP server** ([section 3.5](#35-ai-agents-mcp)): tested with scripted
  clients and a fake emulator and debugger. No real AI agent was connected
  and the emulator side was not run against a real VICE.
- **Language server** ([section 3.6](#36-other-editors-language-server)): the
  Neovim snippet is run by a headless Neovim test. VS Code, Zed and Helix
  were never run; their snippets were only checked against the editors'
  documentation.
- **Debug adapter** ([section 3.7](#37-debugging-from-other-editors-dap)):
  tested with a fake debugger and one session against a real VICE. No editor
  was tried (VS Code, nvim-dap, Zed, Helix).
- **Packers** ([section 8.5](#85-packing-a-program-exomizer-and-others)):
  TSCrunch, dali and ZX0 were never run for real; the command lines come from
  their usage texts and sources. The Compare Packers times are measured on the
  built-in 6502 core, a model without ROM, interrupts or I/O, so a packer that
  depends on them is timed approximately.
- **Spindle and trackmo builds** ([section
  8.14](#814-irq-loaders-and-trackmo-builds-spindle)): `spin` 3.1 was run for
  real on macOS only (built from source, with VICE 3.10). The Windows download,
  the Linux binaries, data file parts in a real run and `tracks = 40` were not
  tried. Sparkle and Krill's loader are not integrated.
- **Game routines** ([section 7.8c](#78c-game-routines-help--game-routines)):
  nine of the ten were run in VICE; the 1351 mouse routine was not (VICE
  takes the mouse from the host). The wiring of real keys and a real mouse is
  unverified, as is anything on a real C64.
- **Real hardware** ([section 17.1](#171-teensyrom-sd-cards-and-a-real-1541)):
  no real TeensyROM, SD card or 1541 was tried (see the list above). The
  serial port code for Windows and Linux was compiled but not run; Kung Fu
  Flash's USB transfer is not implemented.
- **Frame X-ray and the Flow view** ([section 12.2](#122-the-flow-view),
  [12.3](#123-the-frame-x-ray)): the X-ray is a model, checked against VICE as
  described above. The Flow view was tested with synthetic sources only, not
  with the real external assemblers or a program in VICE.
- **Visual Git diff** ([section 9.1](#91-the-git-panel)): tried with
  synthetic files only, not with large real assets.
- **Zero page allocator** ([section
  8.13](#813-variables-the-zero-page-and-memory-allocator-varstoml)): checked
  with the built-in assembler and, when asked, with the real ACME, 64tass, ca65
  and cc65. KickAssembler, DASM and oscar64 were not tried, and sources that use
  an allocated address as a literal are not checked.
- **Record Animation** ([section 11.2](#112-record-animation)): measured only
  against VICE 3.x on macOS (about 46 frames per second when asking for 50).
- **Emulator process groups**: the process groups that end a MEGA65 or X16
  emulator on Linux and Windows were compiled only.
- **Bookmarks, Local History and macros** (sections [9.3](#93-bookmarks),
  [9.4](#94-local-history), [9.5](#95-keyboard-macros)): the bookmark keys
  with Cmd+Alt+Shift on a Mac were not tried on a real keyboard; Local History
  after a Git discard was not tested against a real repository; mouse-driven
  selections in macros were not tried by hand.
- **Saving and outside changes** (sections [9.4](#94-local-history) and
  [9.6](#96-changes-made-outside-the-editor)): tested on macOS with headless
  tests only. Not run on Windows: saving through a symbolic link (creating a
  link needs a privilege there). Not run on a FAT or exFAT volume: the check of
  file times that are only 2 seconds exact. Not run on Linux outside a
  container. The detection of UTF-16 and UTF-32 files (they open read-only) was
  tested with generated files only, not with files from real editors. No real
  `git pull` or other program changed a file while the window was out of focus;
  the tests change files from the test itself.
- **Snippets, inline values, sticky scroll, breadcrumbs, the 6502 scratchpad
  and the Compare Packers, Flow, Variables Map and Local History panels** were
  driven by headless tests with synthetic events; no one looked at them by
  hand on a real desktop (see the item on real keyboard and mouse input above).

Report problems with the version, the system and the message text.
