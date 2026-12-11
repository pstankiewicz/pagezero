> English translation of the specification. The original is [`spec-pl.md`](spec-pl.md) (Polski); keep both in sync.
> Other documents: [README](../README.md) · [user manual](manual.md) · [changelog](../CHANGELOG.md)

# PageZero — an IDE for the Commodore 64

Final version 1.0 · 2026-12-03 · source: https://claude.ai/artifact/J7DMJwhGFSnUG8QSkEPUJT

PageZero is a standalone IDE for the C64 (and, since 1.2, the VIC-20, the Plus/4, the C128, the Commander X16 and the MEGA65 as further targets): a single native executable, startup under 300 ms, and inside it everything from BASIC V2 to C, graphics, SID and a VICE-based debugger. The specification builds on what already works in the C64 Studio plugin (c64\_asm) for Untitled 3000, and describes the target product without a host editor. This is the final version 1.0: all decisions are closed except one point at the end of the document (the name check).

## Name and principles

**PageZero** — page zero (zero page) is the fastest memory of the 6502: 256 bytes, addressing one cycle shorter. The name says what the IDE is meant to do: little space, lots of speed, close to the hardware. Tagline: *"Everything for the C64. Nothing else."*

Alternatives in case of a name collision: **Breadbox** (nickname of the C64), **VICinity** (VIC-II + neighbourhood), **Jiffy** (1/60 s of the KERNAL clock; beware of the JiffyDOS trademark).

Hard lightness budgets (measured in CI on every commit, a regression = a red build):

| Measure | Budget |
| --- | --- |
| Cold start to an editable window | < 300 ms |
| RAM with no project / with a 50-file project | < 75 MB / < 120 MB |
| Installer size (without VICE and compilers) | < 40 MB |
| Key → pixel latency | < 8 ms (1 frame at 120 Hz) |
| Opening a 1 MB file (generated data) | < 100 ms, full highlighting |
| CPU when idle | 0 % (no render loop without events) |

Design principles:

- **One native binary**, no Electron, no browser, no Python at runtime. macOS, Windows, Linux.
- **Always offline**: help, memory map, opcodes, KERNAL documentation built in.
- **Everything built in that can be done well in-house**: BASIC tokenizer, 6502 assembler, graphics converters, disk images. External tools (VICE, cc65, KickAssembler, Prog8, oscar64) only where writing our own makes no sense.
- **External programs only from user settings**, never from the project file (a rule from C64 Studio: the project does not choose the program, its arguments or the output location).
- **Heavy work off the UI thread**, debounce with a stale-view check, size limits everywhere.
- **No telemetry.** No accounts. No background updates without consent.
- **English as the base language, with localization**: interface, messages, help, documentation, command and setting names in English. Translations in TOML files (go-i18n), compiled into the executable via `embed`. Polish localization shipped from the first release. Language taken from the system, with a manual choice in settings. Command and setting key identifiers are not translated, so shortcuts and configuration files work in every language. CI detects missing and unused translation keys.

## Architecture

Everything PageZero does itself runs in a single process; VICE, compilers and clangd are separate processes behind a narrow boundary (TCP, stdio), so when one of them hangs the result is a message, not the IDE closing.

_Architecture diagram: in the source document (link above). One PageZero process (UI: editor, graphics, debugger, SID; core: project and build, languages, zpasm and BASIC, debug info) ↔ separate processes: VICE (binary monitor over TCP 127.0.0.1), compilers, clangd (LSP), Ultimate 64 (HTTP on the LAN)._

Core modules are separate Go packages (`internal/m6502`, `internal/lang/…`, `internal/gfx`, `internal/vice`, `internal/debuginfo`, `internal/sid`), tested without a GUI; the UI only calls them.

## Technology stack

Go + Gio. Go is closer to the author, compiles in seconds and produces a single executable on Windows, Linux and macOS. Rust wins in only two places (more mature GUI, no GC for audio) and neither of those drawbacks is big, so we choose Go.

| Criterion | Go | Rust | Result |
| --- | --- | --- | --- |
| Familiarity with the language | closer to the author | weaker | Go (most important for a large one-person project) |
| GUI | Gio v0.10: immediate mode, GPU, Windows/macOS/Linux, IME, actively developed | egui: more ready-made widgets and users | Rust slightly; we write the code editor ourselves in both anyway |
| Live SID audio | GC with short pauses: 20–40 ms audio buffer instead of a few ms | no GC | Rust slightly; with a buffer, no difference for an IDE |
| C/C++ libraries (reSIDfp) | cgo | crate `cc` | tie: both need a C++ compiler on every platform |
| Compile time | seconds | minutes for a large project | Go |
| Concurrency (VICE, builds, LSP) | goroutines and channels | async or threads | Go slightly |
| Safe regex | `regexp` (RE2, linear) in the standard library | crate `regex` | tie |

| Layer | Choice | Notes |
| --- | --- | --- |
| Language | Go (current stable version, pinned in `go.mod`) | one module, packages in `internal/` |
| GUI | Gio (`gioui.org`): Direct3D 11 on Windows, Metal on macOS, Vulkan/OpenGL on Linux | draws only on events; Windows without cgo, macOS and Linux with cgo |
| Text buffer | own piece table + own editor widget | Gio's built-in `widget.Editor` is too weak for an IDE |
| Highlighting | hand-written incremental lexers per language (as in C64 Studio) | no tree-sitter, to avoid adding cgo; C semantics come from clangd |
| C: semantics | LSP client for clangd (optional) | completion and errors without our own C frontend |
| Audio | miniaudio (one C file, public domain / MIT-0) via cgo, ring buffer in C | decided 2026-12-04; same C++ toolchain need as reSIDfp, so Windows builds with cgo too (MinGW-w64 in Docker); the system audio libraries are loaded at run time |
| SID | reSIDfp via cgo, behind a thin C interface | most faithful 6581/8580 emulation |
| VICE | external process, binary monitor over TCP 127.0.0.1 | proven in C64 Studio |
| Configuration | TOML: user + project | project has no right to choose programs |
| Localization | go-i18n, TOML files per language in `embed.FS` | see the language principle |
| User scripts | gopher-lua (pure Go, Lua 5.1, sandbox) | no cgo; done in 1.2 (see Help and tools) |
| Tests | `go test`, golden files, Gio UI tests rendered without a window, tests with real tools skipped when the tools are missing | same discipline as in the plugin |

**Three platforms are a requirement, not a goal.** Everything compiles and runs on Windows, Linux and macOS (amd64 and arm64):

- CI builds and tests every commit on native runners of the three systems (no cgo cross-compilation); a red system blocks the merge.
- A feature that does not work on one of the systems does not enter the release.
- Paths only via `path/filepath`, CRLF, case-insensitive file names on Windows and macOS, `x64sc.exe` on Windows.
- Packages: `.zip` and an installer on Windows, a signed and notarized `.dmg` on macOS, AppImage, `.tar.gz` and `.deb` on Linux.

Processes: the IDE (UI + core, work in goroutines), VICE (a separate process), optionally clangd. A crash of VICE or clangd does not take down the IDE.

## Text editor

A single editor core handles every language; languages add only a lexer, analysis and actions. No limit of 8 highlight slots as in Untitled 3000: decorations are our own and unlimited.

- **Basics**: multiple carets, column selection, unlimited undo with grouping, find/replace with regex (safe engine: Go's `regexp`, RE2, linear; also across the project files), block folding, minimap, soft word wrap (a toggle per tab, on for text files by default; long code lines scroll sideways), 2×2 split view, tabs, session restored after restart.
- **Gutter** with columns: line number, 6502 cycles (`4`, `4+`, `2+`), bytes, address from the listing, breakpoint (dot; diamond when conditional), change marker relative to git.
- **Inlay hints**: address under a label, size of a data block, colour name at `poke 53280,`, value of a constant, short name of a BASIC variable (`score` → `SC`).
- **Hover** as in C64 Studio: opcode with all addressing modes and flags, number in hex/dec/bin with the C64 memory map, BASIC keyword with its token, PETSCII control code.
- **Navigation**: go to definition (F12), references (Shift+F12), file and project symbols (Ctrl+T), go to address (`$c000` → source line), go to BASIC line.
- **Completion**: instructions, directives of the selected assembler, project labels, BASIC keywords and control codes (`{` in a string), I/O registers by name (`VIC_BORDER`).
- **Live diagnostics** (squiggle, F8, Problems panel): compiler errors + own checks (e.g. BASIC: GOTO into the void, variables colliding on 2 letters, keyword inside a name).
- **Font and characters**: built-in C64-style font (our own, not from ROM) as an option; graphic PETSCII in strings shown as glyphs, entered via the palette or CBM/Shift shortcuts.
- **Formatting**: auto-indent, assembler column alignment (label / instruction / operand / comment), structured BASIC formatter.
- **Automatic BASIC line numbers** (BASIC V2 and the dialects; `[editor] auto_number`, on by default; `auto_number_step`, 10 by default, 1 to 1000; `Edit > Auto Line Numbers (BASIC)`): Enter at the end of a numbered line starts the next line with the next number and a space; when that number would reach the next line, the middle of the gap is used, or no number if there is no room (63999 is the highest). Enter on a line that holds only its number removes the number. Enter inside a line splits it as usual. The number is part of the Enter's undo step; Vim insert mode, `o` and `O` do the same.
- **Command palette** (Ctrl+Shift+P) and fully remappable shortcuts; VS Code / JetBrains key presets.

### IDE window

The window shell is drawn by Gio, so it looks and works the same on all three systems.

- **Project explorer**: the project folder tree in the left bar (toggled with Ctrl+B), with a draggable separator. Folders first, case-insensitive names, folder contents loaded only on expansion (startup does not walk the whole tree). Hidden and output folders (`.git`, the `build` directory) greyed out or skipped. Arrows, Enter, Left/Right; context menu: new file, new folder, rename, delete (to the system trash, or after confirmation when that is not possible), reveal in Finder/Explorer. Refreshed on focus regain and after a build, with no polling in a loop. Paths never leave the project folder.
- **Menu bar** in the window, drawn by Gio on Windows and Linux: File, Edit, Selection, View, Go, Build, Debug, Tools, Help. Every item is a command from the command registry, with the shortcut from the active keymap; unavailable items are greyed out. Mouse and keyboard operation (Alt or F10, arrows, Enter, Esc). On macOS the same menus are in the system menu bar (NSMenu), with the standard application menu (About, Settings, Hide, Quit) and Window menu; their shortcuts are only shown there and are handled by the window's keymap, and quitting (including Quit in the Dock and logout) asks about unsaved files.
- **Closing the window** (the close button, the title bar menu, Alt+F4) asks about unsaved files like File > Exit and Cmd+Q: Save, Don't Save, Cancel; Cancel keeps the window open. After the answer the window closes the normal way (session saved, VICE stopped) and the program ends, on macOS too. Gio's close event can be refused on all four backends (macOS, Windows, X11, Wayland).
- **Dropping from the file manager** (Finder, Explorer, a Linux file manager) onto the window: a `.sid` goes to the music library of the project (as Music > Add Tune); a text or source file opens in a tab with the rules of File > Open (size limit, a disk image, `.prg` or graphics file in its own view, files outside the project allowed); a folder opens as the project, after the question about unsaved files, as File > Open Folder; a PNG, JPEG or GIF opens the picture import with that file; anything else is named in the status bar. Several files open one by one; only one folder opens per drop (the first; the status says the others were skipped) and only one picture is imported.
- **Native file and folder pickers** (Open file, Open folder, Save as); recently opened files and folders in the File submenu.
- **Close Folder** (`file.closeFolder`; File menu, command palette, and the context menu of the explorer root only; no default key; disabled with no folder open): closes the folder like opening another one replaces it (unsaved-files question first, Cancel aborts; tabs, project and per-project services stop) and leaves the no-folder state of a first start. The session no longer restores the folder on the next start; it stays in Open Recent. Nothing is deleted on disk.
- **Tabs**: one per document (with undo history preserved), with a change marker, a close button, closing with the middle mouse button, Ctrl+Tab and Ctrl+Shift+Tab, closing with a save prompt. Graphics editors are tabs like files.
- **2×2 split**: up to four groups, each with its own tabs; the same document can be in two groups (shared buffer, separate view and caret).
- **Command palette** (Ctrl+Shift+P): fuzzy search across all commands with shortcuts; Ctrl+P opens a project file by name (index built lazily, off the UI thread).
- **Session** (open tabs, active one, split, bar width and visibility, expanded folders) saved in the user's configuration directory and restored on startup; missing files are skipped.
- **Keymaps**: VS Code by default, JetBrains preset, custom changes in the `keymap.toml` file next to the settings.

### Vim mode

By default the editor works like a modern IDE (VS Code-style shortcuts). Vim mode is an option for those who prefer to work in Vim: enabled with a single setting or `:set vim`, full-fledged rather than a handful of shortcuts.

- **Modes**: normal, insert, replace, visual, visual line, visual block, command line, operator-pending. The mode is visible in the status bar and in the cursor shape.
- **Motions and text objects**: `w b e W B E`, `f t F T ; ,`, `%`, `gg G`, `{ }`, `H M L`, `*` `#`, `iw aw i" a( it`…, counts (`3dw`), operators `d c y > < = g~ gu gU`, repeat `.`.
- **Registers, macros, marks**: named and numbered registers, `"+` as the system clipboard, macros `q`/`@`, marks `m`/`'`, jumps `Ctrl-O` / `Ctrl-I`.
- **Search and replace**: `/` `?` `n N`, `:s` and `:%s` with flags `g c i`, `:g` / `:v`. A linear regex engine, as in ordinary search.
- **Ex commands mapped to the IDE**: `:w :q :e :sp :vs :bn`, as well as `:build`, `:run`, `:debug`, `:renumber`, `:dis $c000` etc. Every command from the palette is available as `:name`.
- **C64-specific objects**: `il` / `al` (BASIC line with its number), `ib` (`!byte` data block), `]l` / `[l` (next/previous label), `gd` (definition), `K` (help for the word under the cursor), `Ctrl-A` / `Ctrl-X` on `$hex` and `%bin` numbers.
- **Configuration**: `~/.config/pagezero/vim.toml` with `map` / `noremap` / `set` and a leader key. Optional import of a `.vimrc` subset (only mappings and options, no Vimscript).
- **Keys on Windows and Linux**: Vim takes Ctrl+letter; Ctrl+Shift+letter runs the IDE command of Ctrl+letter, and where that key is taken (Find, Explorer, Go to File, Go to Line ...) Alt+letter does, or Alt+Shift+letter when Alt+letter has a command of its own (Undo is on Alt+Shift+Z, because Alt+Z is Word Wrap). `ide_keys = ["ctrl+p"]` in `vim.toml` hands chosen Ctrl keys to the IDE. Menus show the key that works. macOS uses Cmd and is unchanged. Go to Line is also `:N` / `NG`.
- **Cooperation with the rest of the IDE**: multiple carets from visual block mode, relative line numbers next to the cycles column, `hjkl` in graphics editors and in the memory view (optional).
- **Own implementation**, without Neovim as a background process: it preserves the lightness budgets and responds without delay. Compatibility is checked with a key → buffer state test suite.

## Languages and compilers

Every language has the same level of support: highlighting, diagnostics, one-key build, source-level debugging and a 6502 preview. Built-in tools work without installing anything.

| Language | Files | Toolchain | Built in | Source-level debugging |
| --- | --- | --- | --- | --- |
| BASIC V2 | `.bas` (petcat text) | own tokenizer (identical to `petcat -w2` except where the C64 ROM differs: an abbreviation takes the first keyword of the ROM table, so `pO` is POKE, and `?` is PRINT; confirmed against VICE), detokenizer, renumber | yes | BASIC lines, variables, errors (`?SYNTAX ERROR`) |
| Structured BASIC | `.sbas` | own compiler → numbered BASIC V2 | yes | source line ↔ BASIC line, long names ↔ 2-letter names |
| Simons' BASIC, TSB (Tuned Simons' BASIC) | `.sbs`, `.tsb` or the `#dialect` directive | own tokenizer with the dialect's token table ($64 xx for Simons') | yes | like BASIC V2 + dialect words in help |
| BASIC 3.5 / 7.0 (words) | `#dialect` directive (`basic35`, `basic7`) | the default BASIC of a Plus/4 or C128 project; elsewhere syntax for porting C16/C128 code: own tokenizer with the machine's table (3.5: $80-$FD; 7.0 also the two byte $CE and $FE), load address $1001 / $1C01; runs in `xplus4` / `x128`, never on a C64 | yes | yes, in its own machine's project |
| 6502 assembler | `.asm`, `.s`, `.a`, `.tas` | built-in **zpasm** (ACME and 64tass syntax), external: ACME, 64tass, KickAssembler, ca65/ld65, DASM | zpasm | lines, labels, macros expanded in the preview |
| C | `.c`, `.h` | cc65 (C89+), llvm-mos (C99/C23, C++), oscar64 (C99, strong C64-specific optimizations) | no | lines, globals; locals where the compiler provides DWARF/dbg |
| Prog8 | `.p8` | prog8c (Java) → 64tass | no | Prog8 lines via the 64tass listing |
| Logo (Commodore 64 Logo) | `.lgo`, `.logo` | none: a guest language (`internal/guest`) whose interpreter is the Language Disk of `images.logo` (a user-supplied `.d64`, attached read only to unit 8; `-drive9type 1541 -9` for the build disk); the build writes a `.d64` with the sources as PRG files `NAME.LOGO` in the format of Logo's own SAVE (`$00 $20`, then PETSCII capitals, `$0D` per line); Run types `LOAD"LOGO",8` and `RUN`, waits for the banner `welcome to logo`, then `SETDISK 9` and `READ "NAME` and the start line; verified against a real Language Disk | yes (builds a disk) | no: errors appear on the C64 screen only |
| Forth (durexForth) | `.fs`, `.fth`, `.4th` | none: a language whose interpreter runs inside the emulator (pattern `internal/guest`); the build writes a `.d64` with the sources as PRG files in PETSCII (load address, then text, lines end in `$0D`), Run starts VICE with the durexForth `.crt` of `images.durexforth` and the disk on unit 8, waits for the banner on the screen and types `include <main>` (or a generated `pzstart` file with the start word) | yes (builds a disk) | no: errors appear on the C64 screen only |
| COMAL 80 | `.cml` | none: a language whose interpreter runs inside the emulator (pattern `internal/guest`); sources are written without line numbers and the build numbers them (10, 20, ...; a numbered source is kept), writes SEQ files of ASCII text to a `.d64`, Run starts VICE with the COMAL 80 cartridge of `images.comal80` (locate only, commercial) and the disk on unit 8, waits for the banner and types `enter "main"` and `run` | yes (builds a disk) | no: errors appear on the C64 screen only |
| Pascal (Oxford Pascal, Pascal 64) | `.pas` | none: Oxford Pascal is a guest language (`internal/guest`): a disk the user supplies (`images.oxford_pascal`, locate only, commercial) on unit 8, the build disk on unit 9; Run types `LOAD"*",8`, `RUN`, waits for the sign-on and types the source into its line editor (first line numbered, blank line, `r`); unverified against a real disk. Pascal 64 (`dialect = "pascal64"`) is editor only: its compiler is driven by questions and disk swaps, Build reports the checks and that there is nothing to run | Oxford: yes (builds a disk) | no |
| Turbo Rascal | `.ras`, `.tru` | TRSE command line (`trse -cli`), only called, in a trusted folder | no | labels only (TRSE writes a `.sym` file, no source lines); Run works |
| Data | `.bin`, `.prg`, `.koa`, `.spd`, `.ctm`, `.sid` | built-in editors | yes | preview in VICE memory |

Compiler choice: from user settings or detected from the file contents (as in C64 Studio: `!to` → ACME, `.cpu` → 64tass, `BasicUpstart2` → KickAssembler, `.s` with ca65 directives → ca65). KickAssembler can run Java plugins named by a source, so a KickAssembler build starts only in a trusted folder: elsewhere PageZero asks whether to trust the folder and build, or cancel. The other assemblers and compilers run no code of the project and build anywhere. The cc65 check on save also runs only in a trusted folder.

**zpasm** — our own assembler, because it gives what external ones do not: incremental assembly on every keypress (addresses and cycles in the gutter without a build), an exact address ↔ line map for the debugger, macro expansions visible in the editor, illegal opcodes, `.prg` and `.bin` output, VICE labels and a debug file. Compatibility is confirmed by tests: the same sources through ACME/64tass and zpasm give identical bytes.

**Structured BASIC** (an extension of the one in C64 Studio): labels instead of line numbers, indentation, `if … then … else … end if`, `do … loop until`, `while … wend`, `for` with a block, `repeat … until`, `select case`, `sub name(…)` → `GOSUB` with passing via variables, `proc` / `function` with their own parameters and `local` variables (functions usable in expressions, recursion through a software stack), `const`, long names mapped to unique 2-letter ones, `include`, `asm … end asm` (a machine-code insert with SYS), `data` with a label and `restore label` (emulated via a DATA pointer). The result is plain numbered BASIC V2 that can be pasted onto a real C64.

**BASIC assistant** (BASIC V2, the dialects, and structured BASIC through its compiled listing): while typing it checks the program, and every finding comes with a translated message, one sentence on why, and, where it can, a quick fix (Ctrl/Cmd+. "Quick Fix" or the lightbulb in the gutter; a fix is one undo step). Rules: variable-name collisions (the first 2 characters and the suffix count; fix: rename), a keyword inside a name, NEXT without FOR, NEXT that is not its loop's, more than 10 nested FORs, GOSUB recursion, RETURN without GOSUB, falling into a subroutine (fix: insert END), unreachable lines, an array index > 10 without DIM (fix: add DIM), DIM twice, DIM after use, FN without DEF FN, jumps to lines that do not exist (fixes: the nearest line, create the line), constants out of range (POKE/PEEK/SYS/WAIT/CHR$), strings > 255 characters, overflow, integer range, division by a constant zero, READ against DATA counts, type mismatch. The analysis is linear and bounded; where something cannot be decided statically the message says "may". The same findings go to the Problems panel after a build as warnings or info (they never block a build) and are not listed twice with the live layer. The panel groups them (names, values, arrays, functions, loops, DATA, program flow, run), and choosing one shows in the help panel the explanation, the fixes, the F1 help of the keyword and the documentation of the memory cell it is about.

**Run time errors from VICE**: every plain run of a BASIC program is watched through the VICE monitor (127.0.0.1 only): a checkpoint on the interpreter's error handler ($A437; $E38B for the dialects) and on END/STOP reads the error number, the current line ($39/$3A) and, within limits, the variables. The program goes on to READY without a pause or, when chosen (`[debug] basic_error_stop`), stays stopped. The error is shown at its source line: a red underline, a translated explanation (e.g. "?BAD SUBSCRIPT ERROR IN 120: array A has 11 elements (0 to 10), the index was 15"), the values of the line's variables, the proposed fix as a quick fix, and "…, then run again" in one click. BREAK and END are info. The watch does not slow the program: the checkpoints hit only on an error and at the end.

**Machine code assistant** (assembler: ACME, KickAssembler, ca65, DASM, 64tass and zpasm; C: oscar64, llvm-mos, cc65): the same guidance as for BASIC (messages, one sentence on why, quick fixes, Problems groups, help panel), for assembler and C. Assembler checks, linear and bounded: a branch out of range (fix: invert the branch and add `jmp`), zero page against absolute mistakes (pointer at $FF, `jmp ($xxFF)`, absolute operand for a zero page address), a 16-bit immediate (fix: `#<` or `#>`), a missing `#`, writes to read-only registers, to unused I/O addresses and to ROM, a subroutine that is `jsr`ed without an `rts` (fix: add `rts`), stack imbalance, duplicate and undefined labels (fix: the nearest name), unreachable code, interrupt handlers that do not save the registers, do not acknowledge $D019 or $DC0D (fix: `asl $d019`) or end with `rts` instead of `rti`, self-modifying code that targets a read-only or non-code address, segments over BASIC, I/O and the KERNAL, and undocumented opcodes where the assembler mode does not take them (fix: the CPU directive). C checks: a pointer to $D000-$DFFF without `volatile` (fix: add it), large local arrays (fix: `static`), and `int` loop counters that could be `unsigned char` (info). An assembler target is checked as a whole: the names its other files define (also the files it includes) and a CPU directive in any of them count for every file, so undefined labels and undocumented opcodes are reported in the file that uses them; a target with an include that cannot be found is checked on the file's own text only. A build lists the same findings as warnings or info (never blocking), once with the live ones.

**Run time errors of machine code programs**: every plain run of an assembler or C program (`.prg`, no loader, not a debug run) is watched through the VICE monitor (127.0.0.1 only; VICE is started with `-jamaction 2`). The watch reports a JAM/KIL opcode, an unexpected BRK, a stack overflow and underflow, a jump or JSR into memory the program did not load (RAM below $A000 and $C000-$CFFF), an RTS or RTI to such an address, and execution in I/O space. Each is shown at the source line the debug information gives for the program counter (for a jump into nowhere: the line of the instruction that jumped, from the CPU history of VICE, else the call) with the cause, the registers, the status flags and the top of the stack, a fix where one exists (for example the missing `rts`), and "fix, then run again". Events are reported once per place, at most 16 per run. A stack event is shown at the instruction that pushed or pulled.

## 6502 preview

Every source file has a **6502** panel next to it: the machine code that results from it, with cycles, bytes and synchronized line highlighting in both directions. This generalizes the 6502 Code panel from C64 Studio to all languages.

| Source | What the panel shows | From where |
| --- | --- | --- |
| C | assembly generated by the compiler, C line ↔ instruction block, local labels, long jumps | cc65 `-S` + dbg file; llvm-mos `-S` + DWARF; oscar64 `-g` listing |
| Prog8 | generated 64tass code with `.p8` lines | prog8c output |
| Turbo Rascal | none (TRSE writes `.asm` next to the source; no line map) | TRSE output |
| Assembler | after expansion of macros, `!for` loops and conditions; final addresses | zpasm (live) |
| Structured BASIC | generated numbered BASIC V2 (already in C64 Studio) | `.sbas` compiler |
| BASIC V2 / dialects | line token bytes (`$99` PRINT …), link pointers, program size | tokenizer |
| BASIC → 6502 (compilation preview) | readable assembly from the BASIC compiler, BASIC line ↔ block, ROM routine calls | MOSpeed (external, Java); our own zpbc later, if MOSpeed is not enough |

Common panel features:

- sum of cycles and bytes of the selection (`Σ 13–16 cycles · 9 B`), also for a selection in the high-level source;
- **raster budget**: select a loop, give the number of iterations, the panel shows raster lines (63 cycles PAL, 65 NTSC, minus badlines);
- diff between two versions or two compilers (cc65 vs oscar64 vs llvm-mos: function size and cycles side by side);
- live compilation with debounce, only when the panel is visible, only in a trusted folder or on demand. Built-in providers (zpasm, BASIC) always compile live; the ones that start a compiler (C, Prog8) do so on edits and on save only in a folder the user trusts, and elsewhere only when Refresh is pressed. Trusted folders are a list in the user's own settings (`[trust] folders`), set with File > Trust Project Folder after a confirmation; a folder is trusted with everything below it, and a project file can never trust itself;
- clicking an instruction sets a breakpoint at its address;
- pointing at a row lights its source line in the editor, and a click on the row moves the caret there; an instruction row has a tooltip with its cycles and bytes, and for a call into the cc65 runtime library (`jsr pushax`, `jmp incsp2` ...) the name and a description of the routine;
- for C, the optimisation level (default, none, size, speed) can be changed in the panel; it starts at the `optimize` of the target, each tab keeps its own, and it never changes the project.

**Recorded-input game tests** (Build > Record Game Test, Stop Recording, Add Screen Assertion; replayed by Run 6502 Tests): a play session (joystick states and typed keys by frame number) is recorded in VICE into `tests/NAME.gametest.toml` and replayed deterministically (power cycle, frames counted from the BASIC prompt, the program injected into RAM) with assertions on memory, screen text, registers and the PC at given frames; failures show frame and difference in the Problems panel. The joystick is written through CIA 1 (no monitor command exists). Recording builds the project first (as Run does) and plays at real speed; VICE runs without sound during recording and replay (each monitor stop restarts the sound device, too slow on macOS). C64 only. See `docs/game-tests.md`.

**6502 unit tests** (Build > Run 6502 Tests, Ctrl+Shift+T, Cmd+U on a Mac), without VICE:

- a test is one comment line next to the routine, for every assembler (`;` or `//`): `; @test "adds" call add16 a=$10 mem[$fb]=$01,$02 expect a=$30 c=0 mem[$fd]=$03 cycles<=40`. Start values: registers `a x y sp p`, flags `c z i d v n`, `mem[address]=bytes`; checks the same plus `cycles` (`= <= >= < >`); `limit=N` changes the cycle limit (1,000,000 by default). Addresses and values may be labels with `+`/`-` and `<`/`>`;
- the program comes from the built-in assembler (unsaved buffers included); for an assembler it cannot read (KickAssembler, ca65, DASM) from the last build: the PRG and the labels of its label, listing or debug file;
- every test runs on the 6502 core of the IDE (all 256 opcodes, cycle exact) in a fresh 64 KB memory: registers and memory are set, the routine is called with a return address on the stack and runs to its RTS; then registers, flags, memory and cycles are compared;
- an endless loop stops at the cycle limit, BRK, a JAM opcode and a jump into memory the program does not fill are errors with the address;
- BASIC and KERNAL only from the user's VICE, set up as after a reset and banked by `$01`; without them a test that calls into the ROM area is reported as "needs the ROMs" (a warning, not a failure). No VIC, CIA, SID or interrupts: I/O is plain memory, only the raster line counts;
- the results are rows of the Problems panel (passed: info; failed: error with expected and actual values and the cycles; needs the ROMs: warning); a click goes to the test's line. Directives are read by a linear scanner, with limits on the line length, the number of tests (1000), the bytes per item (256) and the cycle limit.

## Graphics

A single drawing engine handles every VIC-II mode with its real colour restrictions: the editor will not let you draw something the C64 cannot display, and shows colour conflicts in a cell in red.

| Mode / resource | Resolution and colours | Input/output formats |
| --- | --- | --- |
| Standard text (PETSCII) | 40×25 characters, colour per character, global background | `.petmate`, `.c`, `.bin`, asm/C/BASIC DATA source |
| Multicolor text | 4×8 double pixels, 3 global + 1 per character (character colour 8–15 enables MC, gives colour 0–7) | as above |
| ECM (extended background) | 64 characters, 4 background colours | as above |
| Hires bitmap | 320×200, 2 colours per 8×8 cell | Art Studio `.art`/`.hpi`, `.bin`, PNG |
| Multicolor bitmap | 160×200, 3 colours per cell + background | Koala `.koa` (10003 B), Advanced Art Studio `.ocp`, PNG |
| FLI / AFLI | screen colour changed every line | `.fli`, `.afl` + ready-made displayer |
| IFLI / NUFLI (interlace) | preview with 50 Hz flicker and averaged colour | `.ifl`, `.nuf` + displayer |
| Character set | 256 × 8×8, hires/multicolor; `.bin` of N × 8 bytes (N 1–256) keeps its size | `.bin`, `.64c`, source (as in C64 Studio) |
| Tiles and maps | N×M character tiles (presets 1×1 to 4×4, any size, or none: a charset with colours), tile sheet, copy/paste/duplicate/flip/rotate of tiles, use counts and an Optimise that removes unused and duplicate characters and tiles (one undo step, with a question first and a warning over 256 characters, 64 in ECM), picture import (a PNG, JPEG or GIF is converted with the import dialog's palette, dithering and fit, cut into characters and tiles of the project's size, the same ones kept once, one undo step, counts and a warning over 256 characters), change of the tile size (regrouping with dedupe, refused when the map does not divide, one undo step after a question), live edit of the characters in VICE (dirty bytes only; colours to colour RAM only on request), map of any size with keyboard scrolling and a screen frame, colour per tile or character; the undo history is capped at 32 MB | CharPad `.ctm`, `.bin` |
| Sprites | 24×21 hires, 12×21 MC, X/Y expansion, hires overlays on MC, animations | SpritePad `.spd`, `.bin`, source |

Drawing tools: pencil, line, rectangle, ellipse, fill, select/copy/paste, shift with wrap-around, mirrors, rotations, colour swap, preview layers (character grid, cell grid, raster), unlimited undo.

Key features:

- **PNG/GIF/JPG import with conversion**: matching to a palette (Pepto, Colodore, VICE), dithering (Floyd–Steinberg, Bayer, none), choice of target mode and background with the smallest error, before/after preview.
- **In-source editing** (from C64 Studio): you select a `!byte` block / C array / `DATA`, edit it, and the save goes back to the same place, preserving the directive, number format and comments. Plus `!binary` / `.incbin`: editing the binary file the source refers to.
- **Live editing in VICE**: with a running program, changing a pixel goes straight into the emulator's memory (binary monitor, memory write), with no rebuild.
- **Sprite animations**: frame timeline, ping-pong, preview with speed in PAL frames, export of the pointer table.
- **Multiplexer preview**: sprites on screen with a count of how many fall on a raster line (limit 8) and a warning.
- **The same asset in two groups**: dragging a graphics (or file) tab onto another group opens the same asset with a view of its own (tool, zoom, selection) and its own input over one shared model.
- **Export with a displayer**: the picture + ready-made display code as a `.prg` to run with one key.
- **ROMs only from the user's VICE installation**, never in the repo or in the package.

## Music and SID

PageZero plays `.sid` natively (reSIDfp, 6581 and 8580), inserts music into the program at the right place in memory and has its own sound effects editor. We do not write a full tracker in the early phases: we integrate existing ones.

- **Player**: PSID/RSID, subtune selection, PAL/NTSC, SID model, voice muting, per-voice oscilloscope, live view of registers `$D400`–`$D418`, loop of a fragment.
- **File info**: load address, init, play, occupied memory pages, speed (VBI/CIA), author and title. A warning when the music overlaps the project's code, graphics or VIC bank.
- **HVSC browser**: the user's local copy (path in settings), search by author/title, STIL and Songlengths. Nothing is downloaded without consent.
- **Music in the project**: drag a `.sid` into the project → an entry in the memory map, `!binary`/`.incbin` skipping the header, a template for calling init/play in a raster interrupt. Relocation via sidreloc (external) when the address collides.
- **Sound effects editor (SFX)**: waveform, ADSR, pulse with modulation, filter, arpeggio and slide on a frame axis; instant audition; export as data + a small player in asm/C/BASIC (POKE).
- **SID keyboard**: playing notes on the computer keyboard to test instruments and register values.
- **External trackers**: GoatTracker 2, SID-Wizard, CheeseCutter launched from the project file; after saving, automatic `.sid`/`.bin` export and rebuild. The tracker programs are in the user settings only and start on the user's command; the export after a save starts by itself only in a trusted folder (elsewhere it is a manual command). A save is noticed when the window is activated and when the tracker ends, with no polling.
- **Music debugging in VICE**: view of SID registers in a stopped program, player time in raster lines (profiler).
- **More than one SID chip**: when the project's tunes name extra chips in their headers, or the project file lists them (`sid_chips`, addresses only), PageZero starts VICE with `-sidextra` and `-sid2address`... by itself. At most 3 extra chips, each a multiple of `$20` from `$D420` to `$D7E0` or from `$DE00` to `$DFE0` (the addresses VICE takes); anything else is refused with a message and nothing is started. The list is edited in the Music panel and is never a program or an option.

## VICE and debugger

The debugger works on the source of every language and talks to VICE through the binary monitor on 127.0.0.1 (a free port, local only), just like C64 Studio. A real C64 via Ultimate 64 / 1541 Ultimate II+ is the second run target.

**Running**

- F5 debug, Ctrl+F5 run, Shift+F5 stop (on macOS, where the system takes Ctrl+F1 to Ctrl+F8 and F-keys need Fn: Cmd+Shift+R or F5 debug, Cmd+R run, Cmd+Alt+. or Shift+F5 stop; on macOS the IDE uses no Control key except Ctrl+Tab, and menus show the keys of the active keymap); autostart by injection into RAM or from a `.d64` (real loading from disk), PAL/NTSC, warp until the program starts.
- **VICE comfort**: closing the VICE window never asks for confirmation (`+confirmonexit`; `[emulator] confirm_on_exit = true` restores VICE's question); Run reuses the VICE it started when the options are the same (`reuse = false` turns it off); the window position and size are remembered between runs in PageZero's own `vice-window.json` (`remember_window = false` turns it off); Toggle VICE Sound mutes the running VICE through the monitor (`sound = true` is the start default); Restart Program resets the machine and starts the last built program again without a build.
- **Apply Changes to Running Program** (Alt+F5; replaced Hot Reload, whose command IDs stay as aliases): rebuild and write only the changed bytes (ranges up to 8 bytes apart merged) into the running program, in one hold of the CPU, without reset, in a plain run and while debugging; breakpoints follow their lines. It refuses (and offers Restart Program) when the build is not a plain unpacked machine-code PRG, the layout moved (load address, size, segments, a label inside the program), the PC is in a changed range or inside a changed interrupt handler (targets of the vectors at $0314-$0319 and $FFFA/$FFFE), or the change is in data the program writes to (ld65 rw/bss/zp segments, bytes changed since loading; only these can be forced). Apply Changes and Jump continues at an address or label (the PC and interrupt rules are skipped then). An unsafe change never restarts the program by itself. The status bar and the Problems panel say what was written; `[run] hot_reload_on_save` applies on save.
- **Snapshots**: save and restore VICE state with one key ("go back to the moment before the bug"), a list of snapshots in the project.
- **Reverse debugging (rewind)**: Step Back (one instruction; one line in BASIC), Step Back Over (over a subroutine or interrupt that just returned), Run Back to Cursor or Breakpoint (bounded search), a Rewind tab of the recorded stops (click to go there). A VICE snapshot at every stop and every second of running (files in a private temporary folder, bounded by `[debug] rewind_memory_mb`, default 64 MB; PageZero keeps only their list); points in between are reached by a deterministic replay from the nearest earlier snapshot, checked against the recorded registers and cycle (outside input such as keys typed in VICE makes it diverge, which is reported and undone). VICE debug sessions only (machine code and BASIC), not X16, MEGA65 or guest languages. Design: `docs/reverse-debugging.md`.
- **Real hardware**: sending a `.prg` to Ultimate 64 / U2+ via its REST API on the local network (address in user settings; the password goes to the macOS Keychain or the Windows Credential Manager, and stays in the settings file on Linux). A "reset and run" check confirms through the API that the machine runs a program. No debugging, run only.

**Stopping** (from C64 Studio + new)

- Breakpoints on asm, C, Prog8, BASIC and `.sbas` lines; conditions in the VICE monitor grammar (`A X Y PC SP`, `RL` raster line, `CY`, `@io:` memory), ignore-hit counter, logpoints (print an expression and keep going).
- Watchpoints r/w/x on an address, range, label, C global, BASIC variable; pointing out the instruction that made the access and its source line.
- Stop on: `BRK`, entering IRQ/NMI, a raster line, a BASIC error (`?SYNTAX ERROR`), an illegal opcode (KIL/JAM).
- Stepping: into, over (JSR as a whole), out (to RTS), to cursor, BASIC line by line, over/into/out by source line in C and Prog8 (where the debug information has the line map; elsewhere by instruction), single-frame step (to the next VBlank).

**Inspection after stopping**

- Registers and NV-BDIZC flags (changed ones highlighted), register editing.
- **Call stack** reconstructed from the JSR return addresses on the stack, mapped to labels and C functions.
- **Execution history**: the last N instructions before the stop (VICE monitor CPU history) with source.
- Disassembler from PC with source lines, labels and data marking.
- **Memory**: hex + PETSCII/screen code, byte editing, changes since the last stop highlighted, write heat map (sampled from the CPU history; optionally an exact count of the stores to a small chosen range through VICE watchpoints), view in C64 colours (memory as bitmap/characters/sprites — hunting for graphics in RAM).
- **I/O registers broken down into bits**: VIC-II (mode, bank, scroll, sprites), SID (voices, filter), CIA 1/2 (timers, ports, VIC bank), `$01` (ROM/RAM configuration).
- **Screen**: image from memory at the moment of stopping (all modes, sprites, border) — the renderer from C64 Studio ported to Go.
- **Variables**: C globals with types (when the compiler records them), BASIC variables (float, `%`, `$`, arrays), watch expressions.

**Measurement**

- Cycle stopwatch between stops; "how many cycles/raster lines does this function take" in one click (breakpoint at entry and RTS).
- **Profiler**: the VICE profiler (`prof` of the text monitor, VICE 3.8 and later: every cycle counted); on an older VICE, sampling of the CPU history. The result is a heat map on the source and a list of the hottest functions. See `docs/profiler.md`.
- **Code coverage**: which source lines ran, from the same VICE profiler (`prof flat` and `prof disass` of every function that ran, so the set is exact, not sampled; VICE 3.8 and later, no fallback). Addresses are mapped to lines with the debug information of every toolchain; a line is code unless the information marks it as data, it is BASIC, or its text is a data directive. Gutter: green bar for lines that ran, red for code that never ran; per-file and total percentage in the Coverage tab; `build/coverage.info` in LCOV format on stop. Commands `Start/Stop/Clear Code Coverage`, `View > Show Code Coverage`; no default key. Costs nothing while off; while on it is the profiler run that is on from the start of a debug session anyway, and the read at Stop takes one monitor command per function that ran.
- **Raster timeline**: for one frame, which routines (IRQ, music player, logic) occupy which lines — a chart of 312 PAL (263 NTSC) lines, built from the CPU history of the binary monitor, cycle exact; the time of the music player routine is shown in raster lines.
- **VIC lines** (VICE C64 and C128 sessions only; refused on the VIC-20, Plus/4, X16 and MEGA65): `debug.captureVICFrame` runs the program for one frame with a stopping store watchpoint on $D000-$D3FF and shows, per raster line, $D011/$D016/$D018/$D020/$D021, sprite enables, positions and Y expansion, bad lines, raster interrupt lines (from $D012) and every register write with its cycle, the source line and routine of the code that made it. A strip colours each line by border and background colour and marks lines with writes and interrupt lines; a click opens the code, hover shows the line, a filter lists only the writes, and the table can be copied as text. Bounded: at most 2000 writes (hard limit 20000) and 20 s, then the result is marked as cut short; the user's breakpoints are off meanwhile and the program runs on afterwards.

**Drive code**

- Debugging code that runs inside the 1541 (a fast loader's drive part, uploaded with M-W and started with M-E). The marker is the project setting `[debug] drive_code = ["src/drive.asm"]`: whole source files, assembled at the drive's addresses with `!pseudopc $0500 { ... }` (ACME, zpasm) or `.logical` (64tass). Their lines are split off the computer's line map; a breakpoint on such a line is a drive 8 breakpoint. A comment marker (`; pagezero: drive8`) was rejected: a file is either drive code or not, and a setting is visible in one place.
- Target selector `debug.switchTarget` (palette, Debug menu, `[Computer]` / `[Drive 8]` in the Registers panel): Computer, Drive 8, Drive 9 when attached. With a drive as the target the Registers panel (read only), the disassembly at the drive PC with the drive code's lines, the memory view, Step / Step Over / Step Out / Continue / Run to cursor act on the drive's CPU; hover and F1 use the 1541 memory documentation (VIA 1 and VIA 2 with every bit, job queue and job codes, DOS zero page, buffers, DOS ROM). A drive checkpoint that stops makes its drive the target.
- Breakpoints carry the unit (saved in the session); drive breakpoints are squares in the gutter and `[8]` in the Breakpoints panel. Address breakpoints keep the target they were set for.
- VICE: checkpoints with memory space 8-11 (binary monitor), the drive's registers, memory and steps through the text monitor (`r`, `m 8:...`, `z`, `n`, `ret`, `x` after `device 8:`): the binary monitor lets the drive catch up with the computer before every command, which would move it on from its stop. A drive step lets the whole machine run until the drive has executed one instruction. Needs true drive emulation; when it is off, the user is offered to turn it on for the session. Refused for BASIC, guest languages, the X16 and the MEGA65.

## Project, build, media

A project is a folder with a `pagezero.toml` file; one build assembles code in all languages, graphics and music into a `.prg`, a disk or a cartridge, and the **memory map** makes sure nothing overlaps.

- **Project file**: targets (`main.prg`, `game.d64`, `game.crt`), segments, link order, debug/release profiles. A project cannot point to a program, its arguments or an output location outside the folder — those are user settings only.
- **Tile exports (`[[tiles]]`)**: a CharPad `.ctm` of the project is exported to raw parts (`_chars`, `_attribs`, `_tiles`, `_map`, `_tilecolours`, `_tiletags`, `.bin`) in the layout the entry names (`map` = `rows` or `columns`, `tiles` = `interleaved` or `planar`; 8-bit values, 16-bit when there are more than 256 things) and, with `include` set, to a generated include file for ACME/zpasm, 64tass, KickAssembler, ca65 or DASM (labels and `!binary`/`.binary`/`.import binary`/`.incbin`/`incbin` lines, constants for the sizes, the colour method and the value sizes) or a C header for cc65 and oscar64 (`#define`s and arrays as data, defined where `PREFIX_DATA` is defined). Fields: `file`, `out` (base name), `map`, `tiles`, `include`; all paths go through the project path checks (relative, no `..`, no drive letters, no links out), no program is named. The build writes the files again in-process (atomically, no external program) when the `.ctm` or the project file is newer than them; problems name the `.ctm`. F4 on a `!binary` of a generated part opens its `.ctm` (by the entry, else by the file name). The tile editor's export dialog sets the options and writes the entry.
- **Memory map (visual)**: 64 KB as a bar with segments of code, data, graphics, music, screen, character sets; VIC banks and the `$01` configuration (where ROM is visible, where RAM underneath); collisions in red; dragging a segment changes its address in the source.
- **Incremental build**: a file dependency graph (`include`, `!binary`, `#include`), rebuilding only what changed; errors from all tools in one Problems panel.
- **Built-in disk images** (no c1541): `.d64`, `.d71`, `.d81` — creation, directory editing (PETSCII names, separators, order), file import/export, BAM view, 1581 partitions and REL files; `.t64` tapes editable (add, remove, rename, reorder PRG files) and written by build targets; `.tap` (standard KERNAL format, PAL or NTSC) written by build targets and read-only in the browser.
- **Cartridge**: `.crt` for 8K, 16K, Ultimax, Magic Desk, EasyFlash (with banks, optional EAPI), Ocean, Dinamic, Fun Play, GMod2; starter templates.
- **Packers and crunchers**: exomizer (sfx with a start address), optionally others from settings; size before/after in the status bar.
- **Project templates**: BASIC game, structured BASIC + asm inserts, asm demo with a raster IRQ, C (cc65 / oscar64 / llvm-mos), Prog8, durexForth hello, COMAL hello, Pascal hello (needs your own Oxford Pascal disk), Logo square and spiral (needs your own Language Disk), Turbo Rascal hello (needs TRSE), intro with music and a logo.
- **File inspector**: opening any `.prg` shows the load address, the BASIC SYS, detokenization or a disassembler; a `.d64` opens like a folder.
- **Open .prg as Project** (File menu, `file.prgToProject`): a program file becomes an editable project that builds back to the same bytes (`internal/prgimport`). The user picks the file, a folder (new subfolder when it is not empty, as for tutorials), the assembler (built-in, ACME, 64tass) and the machine (auto, C64, VIC-20, Plus/4, C128, X16), and optionally a 10 or 30 second trace in VICE (`internal/prgtrace`: the profiler's execution data of the running program marks instructions as code). A pure BASIC program becomes a `.bas` project (dialect found by detokenizing and tokenizing again); anything else becomes `src/main.asm` plus `src/equates.asm`: recursive descent from the SYS targets, the load address and the IRQ/BRK/NMI vectors the code installs, stopping at RTS, RTI, BRK and JMP, indirect jumps reported; the rest as data (`!byte`, `!text`, `!fill`); labels for jump, branch and data targets; names of the memory documentation for addresses outside the program; undocumented opcodes stay data. The project is built and compared with the original; a difference is a note in the status line and in the project's README. The program file is never copied into the project.
- **Git**: change markers in the gutter and a diff alongside (Compare with HEAD), and the **Git panel** (a panel under the editor, a Git menu, Ctrl+Shift+G, Cmd+9 on a Mac, where Cmd+Shift+G is Find Previous). The panel uses only the user's installed git (`tools.git`) and its own credentials (credential helpers, gh, SSH, keychain): PageZero never stores or asks for a password, and when git needs interactive authentication the panel shows git's message with a hint on setting up a credential helper or SSH (`GIT_TERMINAL_PROMPT=0`, no controlling terminal). Scope: repository status (branch, ahead/behind the upstream, a merge or rebase under way), changed files grouped as staged / unstaged / untracked / conflicted, stage and unstage per file and all, discard with a confirmation, a diff of a file, commit and amend, pull (fast-forward only by default; `[git] pull` selects rebase or merge), push (with set-upstream for a new branch), fetch, a branch list (create, switch, delete with a confirmation), the history of the current branch with the diff of a commit, merge and rebase of a chosen branch, tags (list, create lightweight or annotated, delete with a confirmation, push), stash (push with a message, list, apply, pop, drop with a confirmation), cherry-pick and revert of a commit chosen in the history (of the current or another branch), submodules (status list, init and update, recursive; add by https, ssh, `git@host:path` or `file:///` address into a folder inside the project, and remove with deinit, `git rm` and the `.git/modules` entry, both after a confirmation; git's protocol rules stay: `ext::` refused, `file://` as git's default has it except for an address the user typed when adding), staging, unstaging and discarding of single hunks and selected lines from a diff, Ctrl/Cmd+Enter to commit, a hint for ssh host key failures (connect once from a terminal or `ssh-keyscan`), continue and abort of a merge, rebase, cherry-pick or revert, initialising a repository in the project folder, and cloning an address into a folder and opening it as a project. Security: git runs with an argument list (no shell), with `--` before paths and `GIT_LITERAL_PATHSPECS`; paths are validated against the repository root, branch names starting with `-` are refused, `ext::` addresses and options in place of an address are refused; the panel runs only in a trusted folder (like the compilers, see "Trusted folders") and never from a path named in the project files; network operations have a time limit and can be cancelled; output is capped and validated (porcelain v2 `-z`); git runs off the UI thread and the state refreshes on save, focus and after operations, with no polling. Every project template carries a default `.gitignore` (the `build/` folder, OS junk, editor temporary files; project assets are never ignored).
- **A project on several computers**: a project unites code, music, graphics, character sets and disk images; it lives in a GitHub repository or in one `.pzproj` file (a zip with a manifest: format version, name, file list with sizes and SHA-256; no absolute paths, honouring `.gitignore` and the `build/` folder). Import unpacks into an empty folder and validates every entry (paths, links, limits, hashes). The **portability check** (before an export and on demand) reports in the Problems panel absolute paths, drive letters, home folders, tool paths, paths that leave the project, case collisions, names that are invalid on Windows and line-ending traps, with a quick fix where it is obvious.
- **Import from other IDEs**: `file.importProject` reads a C64 Studio solution or project (`.s64`, `.c64`, a chunk file) or a CBM prg Studio project (`.cbmprj`, XML) with capped, linear parsers (project files 4 MB, copied files 16 MB, at most 5000 files and 64 projects) and writes a PageZero project into a new folder: `pagezero.toml` (target from the main file, assembler ID, sources in build order, configurations as the profiles `debug` and `release` with numeric defines), the sources, BASIC macros converted to the tokenizer's escapes, charset and sprite projects as raw `.bin`, other editor files copied, and `IMPORT.md` (mapped, converted, copied, skipped, warnings). The originals are never changed; paths are made relative or refused (absolute, drive letters, `..`); the foreign file can name no program or command. Code ported from C64 Studio (MIT) is credited in `THIRD_PARTY_NOTICES.md`.
- **Settings (dialog)**: tool paths (VICE, Java/KickAss, ca65, DASM, oscar64, llvm-mos, Prog8, TRSE, exomizer, sidreloc…) with a "Detect" button, the VICE options and the language; written to the user's settings file, never to the project.
- **Tools and emulators (window)**: `Tools > Tools and Emulators…` (also in the palette) lists every external program and data file PageZero supports (VICE for each machine and its ROMs, assemblers, C compilers, Prog8, MOSpeed, Java, packers, clangd, git, sidreloc, trackers, HVSC, BASIC extension images and the images of languages planned later: COMAL 80, C64 Logo, Oxford Pascal, Pascal 64, durexForth) with its state (found with version and path, missing, too old, not working), licence and homepage. Install for free tools: Homebrew (macOS) and winget (Windows) run after a confirmation that shows the exact command, with the output streamed into a capped log in the window; apt, dnf and Scoop commands are only shown and copied (no sudo, no password, no shell); a direct download exists only for freely redistributable releases with an official https address, a pinned version and a pinned SHA-256, downloaded with the system curl (https only, also for redirects; no TLS code in PageZero) and checked before unpacking into PageZero's own tools folder (no administrator rights, no paths outside the folder, no links). Commercial software is locate only (your own copy). The MEGA65 ROM is locate only too; without it a MEGA65 run uses the free Open-ROMs built into Xemu (`-useinitrom`, "Open-ROMs 210824"), which run C64-mode programs only, so a MEGA65 run of a program loaded at `$2001` (BASIC 65) with them, or with the same image located as a file (recognised by its SHA-256), is refused with a message that the real MEGA65 ROM, located by the user, is needed. Locate writes the path to the user's settings file. On macOS downloads get the quarantine mark and PageZero asks before removing it. A missing tool message (VICE, assembler, compiler, Java…) gets an "Install or Locate…" button that opens the window on that tool. No telemetry and no background checks: the network is used only for an install the user confirmed.

## Help and tools

All documentation is built in and works offline: F1 on any word opens its description in the adjacent panel, with a paste-ready example.

**Help (F1 / hover)**

- BASIC V2 keywords and dialects: syntax, abbreviation (`pO`), token, example, common errors.
- 6502 opcodes (including illegal ones): modes, bytes, cycles, flags, pitfalls (e.g. `JMP ($xxFF)`).
- C64 memory map: every VIC-II/SID/CIA register with its bits, vectors, zero page used by BASIC and KERNAL.
- **Every memory cell, everywhere**: built-in documentation for each of the 65536 addresses (RAM, zero page, stack, vectors, screen and colour RAM, BASIC and KERNAL ROM, I/O), with the cell's role in each `$01` configuration and, for registers, the meaning of every bit. It is available from the context menu ("Memory cell: $D020 …") and on F1 / hover on every reference to an address, whatever the language and context: a number in any notation (`$D020`, `53280`, `0xD020`, `%1101…`, `&HD020`), an address expression (`$D000+32`, `VIC+$20`), the cell's code name (`EXTCOL`, `BORDER`), a constant, label, macro or `#define` that resolves to it (the project's own and those of headers and libraries: cc65 `VIC.bordercolor`, Prog8 `c64.EXTCOL`, KickAssembler/ACME/64tass symbols), and BASIC `PEEK`/`POKE`/`SYS`/`WAIT` arguments. The resolution uses the same symbol information as completion and the 6502 preview; when a symbol's value is not known statically, the menu says so instead of guessing.
- KERNAL and BASIC ROM: routines (`CHROUT` `$FFD2` …), input/output in registers.
- Directives of every assembler, cc65/oscar64 libraries, Prog8.
- Content written in our own words or under a licence that permits inclusion; sources given.
- **Help page with an example**: F1 on a BASIC keyword, a 6502 opcode (also an undocumented one), a directive (ACME, 64tass, KickAssembler, ca65, DASM) or a word of the oscar64 or Prog8 library opens a page with the description, syntax, common errors and an example; the "Insert example" button pastes it at the caret in the dialect of the file. The words of Simons' BASIC and TSB have pages too (and `$`, `%` and `@`), `* =` opens the origin page, and hovering a directive shows its page. Texts in English and Polish; the data is loaded lazily.
- **Encyclopedia** (Help > Encyclopedia, palette, F1): a built-in C64 encyclopedia of code, tricks and mechanisms, in English and Polish, written for PageZero from official documentation and from studying code available online (nothing copied verbatim). Each entry has the idea, a step-by-step walkthrough whose every code block is a runnable step project (built-in assembler; Insert at cursor, Open step as project, Run step from a temporary folder in VICE), screenshots rendered from the steps in VICE (`tools/encshots`), an evolution table of the algorithm with cycle counts checked by the tests against the 6502 core and the gutter, pitfalls, references and links. Search with its own linear inverted index (words, tags, addresses, mnemonics, Polish diacritics folded) and a tag filter; F1 on a memory cell or mnemonic lists related entries. One text file per entry, embedded compressed, loaded on the first open. Format: `docs/encyclopedia.md`.

**Guiding the programmer**

- **Hint strip**: one quiet row under the editor with the next step (new project, code, build, run, debugger) and hints after events: the first build error, a run time error, a raster interrupt that is not acknowledged, a slow loop flagged by the performance lint. Every hint has "Don't show again" and a close button; the setting `[guide] enabled` (Help > Show Hints) turns it all off. No windows that take the focus and no timers while idle.
- **Interactive tutorials** (first project: a sprite drawn in the graphics editor, a tune played from a raster interrupt, the debugger, a live pixel change and a `.pzproj` package; BASIC: hello, border colours, loops, a sprite; assembler: border flash, raster bar, sprite move, the debugger; and seven that teach the IDE: every memory cell explained, cycles and the raster budget, characters and a screen, 6502 unit tests, ship it with a disk image and the `.prg` inspector, debugger detective, profiler and raster timeline): data (TOML) in a side panel; every step has a goal that is checked by itself (text in the buffer or in a named project file; code the user is asked to type must be there in full and its last line ended with Enter, a file with pixels drawn in it, a successful build, a run, a debug start, a breakpoint set and hit, a step, a dock panel shown, a package export, a memory value read from the running VICE and its change, a view shown, the help panel on a given memory cell, a run of the 6502 tests that passes or fails, a profiler result, a raster timeline). The text a tutorial writes into the project is in the language of the interface. A tutorial makes its project in a new or empty folder (chosen in the native folder dialog; an empty folder is used as it is, a folder with files gets the subfolder `pagezero-tutorial-<id>`; without a dialog a text prompt with a temporary folder as the default) and never touches existing projects.
- **Example library** (`Help > Examples...`): 27 small, commented, runnable projects, each teaching one technique, embedded deflated (about 38 KB): C64 assembly (raster bar, stable raster, sprite and joystick, sprite multiplexer, smooth scroller, custom character set, bitmap plotting, SID effects, music player, keyboard through the KERNAL and the CIA, disk load, SID random numbers, multiply and divide, 16 bit macros in 64tass syntax), BASIC V2 (PETSCII art, sprite, sound), structured BASIC, C with cc65, and one each for the X16, Plus/4, VIC-20, Turbo Rascal, durexForth, COMAL and Logo (these four are marked as needing their tool or image). The window has a search box, filters by machine, language and topic, a preview of the README or the main source, "Open as Project" (a folder chosen in the native dialog; a folder with files gets the subfolder `pagezero-example-<id>`; nothing is overwritten and no path leaves the folder) and "Run" (from a temporary folder). Titles and descriptions are in English and Polish. Tests build every example, compare the assembly ones with real ACME and 64tass, and run a few in a real VICE (opt in).

**Tools**

- Table generator: sine/cosine, curves, multiplication tables, screen line addresses; chart preview, export in the syntax of the file's language.
- Raster bar and colour designer: gradients in the C64 palette, export as a colour table.
- Scroll text and font editor (scroller), text ↔ PETSCII / screen code converter.
- Programmer's calculator: hex/dec/bin, VIC bank addresses, `$D018` values, CIA timers for a given frequency, notes → SID registers.
- Hex editor for arbitrary files with a preview as graphics.
- `.prg` disassembler with interactive code/data marking, export to source.
- 6502 performance lint: page boundary crossing in a tight loop, `JSR`+`RTS` instead of `JMP`, unused labels.
- **User scripts (Lua)**: `.lua` files in the `scripts` folder of the user's config folder and of the project register commands (`pz.command`) that appear in the command palette and in Tools > Scripts. Project scripts load only from a trusted folder; a project never names a program and a script cannot start one. Sandbox: Lua 5.1 with only the basic functions (no file or module loading), `string`, `table` and `math`; no `os`, `io`, `debug`, `package` or `coroutine`. Each run has a fresh state, a time limit (3 s for a command, 1 s for loading), a memory limit, a bounded call stack and capped strings and output. The `pz` API reads and replaces the text and the selection of the shown file (applied on the window's goroutine as one undo step, only when the file did not change during the run), shows a status message, reads files and lists folders of the project (read-only, paths never leave the project folder) and lists the symbols of a file. Errors and printed lines go to the Problems panel with file and line.

## What we carry over from C64 Studio

The plugin's logic (about 9 thousand lines of Python + JS) and its more than 2000 tests are a ready-made behaviour specification: we rewrite it in Go module by module, and the tests become a conformance corpus (same inputs, same bytes).

| Plugin module | What it does today | In PageZero |
| --- | --- | --- |
| `opcodes.py`, `parse.py` | 6502 table, addressing modes, cycles, line parsing | `m6502` package (+ illegal opcodes) |
| `assemblers.py` | detecting ACME/64tass/KickAss/ca65, running, errors | `toolchain` (external adapters) + `zpasm` |
| `listing.py`, `dbgfile.py` | address ↔ line map from listings and the ld65 dbg file | `debuginfo` (shared format for all languages) |
| `c64map.py` | description of C64 addresses for hover | `docs` (extended with register bits) |
| `disasm.py` | disassembler | `m6502` |
| `debugger.py`, `dbg_backend/` | VICE binary monitor, breakpoints, conditions, watchpoints, screen rendering | `vice` + `debugger` |
| `cc65.py`, `cgen.py`, `cview.py`, `cheaders.py`, `csupport.py` | C build, 6502 Code panel, headers, clangd | `lang/c` + 6502 panel |
| tokenizer/renumber/`.sbas` (`basicsupport.py` and others) | BASIC V2 byte for byte identical to petcat, structured BASIC, BASIC debugging via `$A7D8` | `lang/basic` (+ dialect tables) |
| `gfx.py`, `gfxpanes.py`, `web/gfx_logic.js`, `sprite.py` | charset/screen/sprite editors, saving that preserves the source layout | `gfx` (native Gio widgets) |
| `main.py` | glue to Untitled 3000 | goes away — replaced by the IDE core |

Lessons that stay as rules: no regexes that could be quadratic (tested on pathological inputs), validation of every message from external processes, Windows paths and CRLF from day one, no ROM in the repo or in screenshots, `-sounddev dummy` for VICE in tests (hangs on audio init).

## Roadmap

Five phases in dependency order, no dates. The key gate is parity with the plugin after phase 3: from then on Untitled 3000 is no longer needed for C64 work.

_Roadmap (diagram in the source document):_

1. **F0 Foundation**: editor core, project and build, BASIC V2 and `.sbas`, external assemblers, running in VICE. Gate: lightness budgets in CI.
2. **F1 Debugger**: binary monitor, breakpoints and watchpoints, memory, I/O, screen, BASIC debugging, stack and history.
3. **F2 Graphics**: charset and PETSCII, sprites and animations, hires/MC bitmaps, PNG import, live editing.
4. **F3 Languages**: built-in zpasm, C (cc65, oscar64, llvm-mos), Prog8, 6502 panel, memory map. Gate: parity with C64 Studio.
5. **F4 Completeness**: SID, SFX and HVSC, Simons' BASIC and TSB, profiler and raster timeline, MOSpeed (BASIC → 6502), Ultimate 64, `.crt`. Gate: release 1.0.

The "lightness budgets in CI" gate comes first on purpose: it is easier to guard 300 ms and 75 MB from the start than to slim down a finished IDE. Parity = the ported C64 Studio tests pass.

## Open questions

- [x] **Licence**: decided — GPL-3.0-or-later (reSIDfp/libsidplayfp enforces it anyway).
- [ ] **Name**: decided — PageZero ("ZeroPage" is taken by a markdown app for iOS). Before publication, what remains is checking GitHub (the Go module path), trademarks and domains.
- [x] **Own emulator?** Decided: no, VICE remains the only emulator (good, stable, works). A small 6502 core for unit-testing asm routines (input → output → cycles) is not an emulator; it is in, see "6502 unit tests" under the 6502 preview.
- [x] **BASIC → 6502 compiler (zpbc)**: decided — MOSpeed first, because it is faster that way. It is a ready-made compiler, so we only write an adapter: running, errors, a preview of the generated assembly and line mapping (as far as it can be read from its output). Our own zpbc only if MOSpeed is not enough.
- [x] **Java as a dependency** (KickAssembler, Prog8, MOSpeed): decided — optional only, detected from user settings.
- [x] **Live while the program runs**: measured (VICE 3.x, x64sc, PAL, a program counting loops; `PAGEZERO_VICE_TESTS=1 go test ./internal/vice -run RealLiveReadCost -v`). One read, with the resume that follows it, takes 11-13 ms whatever its size (mean; 95th percentile 20-26 ms, worst 37 ms): the cost is the stop-and-go handshake of the monitor, not the copy. Emulation lost: 1 KB at 10 reads/s about 0-1.4 %, 1 KB at 25/s 2.4 %, 64 KB at 10/s 1.9 %, 64 KB at 25/s 4.7 % (noise about 1.5 %). So it is cheap: decided, the live preview of the Memory and Screen tabs is in, off by default (`[debug] live_preview`, `live_preview_hz` 1-25, default 5; the Screen tab makes four reads per refresh). It reads only while the program runs, the dock is shown and one of those tabs is selected.
- [x] **C128 / VIC-20 / Plus/4**: decided — outside the MVP scope, but eventually yes. That is why everything that depends on the machine (memory map and help, graphics modes, BASIC 3.5/7.0 tokens, VICE emulator: x64sc / x128 / xvic / xplus4) lives in a machine profile and is not hard-coded into the core. Update 2026-12-08: the VIC-20 is the second runnable target (`machine = "vic20"`, VICE `xvic`, RAM expansion in the project key `expansion`: none, 3K, 8K, 16K, 24K, 32K, passed to `xvic -memory`; memory map per expansion, VIC and VIA registers, a template). What only a C64 has (SID, graphics editors and tile exports, Ultimate, C, Prog8, BASIC extensions, BASIC debugging, the C64 ROMs of the 6502 tests) is off in a VIC-20 project. Update 2026-12-09: the Plus/4 (`machine = "plus4"`, VICE `xplus4`, BASIC 3.5 at $1001) and the C128 in C128 mode (`machine = "c128"`, VICE `x128 +go64`, BASIC 7.0 at $1C01) are runnable targets too: BASIC and machine code templates, BASIC of the project's machine by default, debugging of machine code, memory documentation in English and Polish (zero page, memory map, ROM jump tables, TED; VIC-IIe extras, MMU at $D500 and $FF00, VDC ports, SID, CIAs), I/O panel and register completion. Their banking (TED ROM/RAM switch, C128 MMU) is not a processor port: the memory map and the documentation show the power-on configuration and a note on how it switches. What only a C64 has is off as in a VIC-20 project. The C128's VDC screen, its Z80 and 2 MHz mode are not modelled. Update 2026-12-09: the Commander X16 (`machine = "x16"`) is a runnable target too, in its own emulator x16emu (`[vice] x16` in the settings, `-prg -run -scale 2`), not VICE: X16 BASIC (V2 plus the `$CE` words of the X16 ROM) by default, the 65C02 in the built-in assembler and the CPU options of ACME, 64tass and ca65 (`cx16` target), C with cc65's `cx16` target, BASIC and machine code templates, memory documentation in English and Polish (zero page with the bank registers and r0-r15, memory map with banked RAM and ROM, KERNAL jump table, VIAs, VERA, YM2151), I/O panel and register completion. x16emu has no remote interface, so PageZero's debugger does not drive it: Debug starts x16emu's own debugger at the first breakpoint. What only a C64 has is off as in a VIC-20 project, except C (cc65) and ca65. Update 2026-12-09: the MEGA65 (`machine = "mega65"`) is a runnable target too, in Xemu's xmega65 (`[vice] mega65`, `-besure -fastboot -rom <ROM> -prg <file>`), not VICE. The MEGA65 ROM is copyrighted and never part of PageZero: the user sets `images.mega65_rom`; without it PageZero runs the free Open-ROMs built into Xemu (`-useinitrom`), which run C64-mode programs only. BASIC 65 (V2, BASIC 10 and the MEGA65's words, tokens from $CC and $CE/$FE prefixes, checked against petcat -w65) is the default BASIC, loading at $2001; the 45GS02 (Z and B registers, 16-bit branches, word instructions, [zp],Z flat pointers and the 32-bit quad instructions behind their prefixes) is in the built-in assembler, ACME (`--cpu m65`) and 64tass (`--m45gs02`), with cycles from the MEGA65 Book in the gutter, hover, disassembly and F1 pages. Templates (BASIC 65 and 45GS02 hello), memory documentation in English and Polish (RAM of bank 0, VIC-IV, four SIDs, DMAgic, math unit, CIAs, KERNAL jump table), memory map and register completion. Update 2026-12-10: MEGA65 programs are debugged through Xemu's only remote interface, its serial monitor (`-uartmon`): registers with Z, B and the 16-bit SP, CPU-view and 28-bit memory, one breakpoint (Xemu has one; more are refused with a message, as are conditions and logpoints), exact stops (a BRA on the breakpoint's first byte while running, only where memory holds the program's byte, taken out at every stop and at the end), Step Into, Step Over, Continue, Pause, Run to Cursor, source lines and 45GS02 disassembly; Step Out, line steps, reset, BASIC line debugging and the C64-only debugger views are refused. On macOS and Linux the monitor is a UNIX socket in a private 0700 folder, never TCP. Owner-approved security exception (2026-12-10), Windows only: Xemu there opens the monitor only as `:port` on every network interface, so every Debug start warns that the port is reachable from the local network (Continue or Cancel); PageZero picks a random free port, connects only to 127.0.0.1 and closes Xemu when debugging ends. A fresh Xemu stuck in the MEGA65's onboarding utility gets a hint to finish it once. With the built-in Open-ROMs, Run and Debug use a Xemu profile of PageZero's own (`XEMU_PREF_DIR` in the user's cache folder, `pagezero/xemu-openroms`), with a virtual SD card (`-virtsd`) and the onboarding utility replaced by PageZero's own code (`-extonboard`: it marks onboarding done in the configuration sector and restarts Hyppo), so `-prg` works with nothing to set up; the user's settings and SD card are never read or changed, and deleting the folder resets the profile. A ROM the user sets keeps the user's Xemu profile. Design: `docs/mega65-debug.md`. What only a C64 has is off as in a VIC-20 project, and so are C and ca65.
