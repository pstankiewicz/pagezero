# Roadmap after 1.4: twenty features by value for effort

Written on 2026-12-16 after a comparison with C64 Dev Machine, C64 Studio,
CBM prg Studio, VS64, vscode-kcide, CSE, Retro Debugger, TRSE and general
editors (VS Code, JetBrains, Zed, Sublime Text). The features below were
checked against `docs/manual.md` and the code: none of them exists in
PageZero 1.4.

The order puts the best value for the effort first. Size: S is small (one
agent, one wave), M is medium (one agent, one or two waves), L is large.
Every feature follows `docs/ux-principles.md`.

## Order

1. **Command-line build, test and run (S/M).** `pagezero build|test|run
   [project]` without a window: exit codes, problems as text or JSON
   (`-json`), the same build and 6502 test code the IDE uses. For Makefiles,
   scripts and local CI. It is also the base of items 11, 15 and 16.
   Seen in: VS64 and KickAssembler workflows (every external build is
   scriptable); PageZero today has only bench flags.
2. **Inline values while debugging (S).** When the program stops, lines
   near the PC show the values of the registers, labels and addresses they
   use at the line end, like VS Code's inline values. Built on the inlay
   hints. Seen in: VS Code, JetBrains.
3. **User snippets with tab stops (S).** Snippets per language in
   `snippets/*.toml` (user and project), with placeholders, tab stops and
   choices, shown in completion and in a palette command. Seen in: VS Code,
   Sublime Text, JetBrains live templates.
4. **Bookmarks (S).** Toggle, name, next and previous, a Bookmarks list in
   the dock; kept per project and moved with edits. Seen in: JetBrains,
   VS Code extensions, C64 Studio.
5. **Sticky scroll and breadcrumbs (S).** The enclosing label, scope,
   procedure or macro stays at the top of the editor; a breadcrumb bar shows
   file, scope and symbol and lets you jump. Seen in: VS Code, Zed.
6. **6502 scratchpad / REPL (S).** A dock tab where you type instructions
   or a small listing and run it at once on the built-in 6502 core; it
   shows registers, flags, cycles and changed memory, without VICE. Seen in:
   CSE's immediate mode, 8bitworkshop.
7. **More packers with a comparison (S).** TSCrunch, ZX0 and dali next to
   exomizer, through the Tools window; a "Compare packers" command packs the
   target with every installed packer and shows size and decrunch cycles
   measured on the built-in core. Seen in: demoscene toolchains.
8. **Animated capture of a run (S).** Record N seconds of the running
   program as an animated GIF or a PNG sequence, extending Frame Capture.
   Seen in: C64 Studio's GIF export of sprite animations, sharing habits of
   the scene.
9. **Local history (S/M).** Every save keeps a version of the file in
   PageZero's own folder (capped by size and age); a Local History view
   shows the versions with a diff and restores one. Works without Git.
   Seen in: JetBrains.
10. **Keyboard macros (S).** Record, play and save a macro of editor
    commands and typed text outside Vim mode. Seen in: Sublime Text,
    JetBrains, Emacs.
11. **MCP server (M).** `pagezero mcp` over stdio (no network) lets an AI
    agent read the project, build, run the tests, run in VICE, read
    registers and memory and set breakpoints, with each write step behind
    the trusted-folder rules. Seen in: C64 Dev Machine PRO (Windows only).
12. **Library of game routines (M).** Ready routines (joystick, 1351
    mouse, keyboard scan, sprite move and collision, raster IRQ setup,
    smooth scroller, HUD print, random numbers, BCD score) in zpasm, ACME,
    64tass and KickAssembler syntax, each with a help page, cycle counts
    and a 6502 unit test; inserted from a browser like the examples. Seen
    in: C64 Dev Machine macros, TRSE units.
13. **Visual Git diff of assets (M).** Sprites, character sets, tiles,
    maps, bitmaps and SID files shown side by side between commits (or
    against the working copy) in the Git panel, with changed cells marked.
    Not seen in any compared tool.
14. **Zero page and memory allocator (M).** Declare variables by size and
    kind; PageZero assigns zero page and RAM addresses, writes an include
    file, and reports clashes between modules and with KERNAL and BASIC
    use (from the memory documentation). Not seen in any compared tool.
15. **Language server (M/L).** `pagezero lsp` serves zpasm, the other
    assemblers and BASIC to VS Code, Neovim and Zed: hover with the memory
    documentation, cycles, go to definition, references, rename and
    diagnostics. Seen in: VS64 and kcide as the reason people stay in
    VS Code.
16. **Debug adapter (M).** `pagezero dap` exposes the VICE debugger through
    the Debug Adapter Protocol. Seen in: VS64, kcide.
17. **Flow view (M).** A call graph of routines and the chain of raster
    interrupts as a diagram, from the sources and the debug info, with jump
    to code. Seen in: C64 Dev Machine's Flow overlay.
18. **IRQ loaders and trackmo builds (M).** Krill's loader, Sparkle and
    Spindle as disk build steps installed through the Tools window, with a
    template of a multi-part demo. Seen in: demoscene toolchains; no
    compared IDE has it.
19. **More real hardware (M).** Send a program to TeensyROM or Kung Fu
    Flash over USB, and write a `.d64` to a real 1541 through OpenCBM
    (ZoomFloppy). Low rank because it cannot be tested without the
    hardware. Seen in: C64 Dev Machine (C64 Ultimate only), community tools.
20. **Cycle-by-cycle VIC view (L).** A frame X-ray that shows CPU and VIC
    state for every cycle, like Retro Debugger. VICE's binary monitor cannot
    report per cycle, so this needs PageZero's own VIC timing model on the
    built-in core. Large and risky; last.

## Not planned

- A built-in emulator: VICE is more accurate and the budgets would suffer.
- Node-based programming (C64 Dev Machine, GameForge C64): a different
  audience.
- A browser version: a separate product.

## How the work runs

- Integration branch `f27-int`, cut from main.
- Waves of at most three agents, one feature per agent, each on its own
  worktree branch `f27-<feature>` cut from `f27-int`.
- Each agent finishes with `go run ./tools/verify -bench=false` green and a
  check of its change against `docs/ux-principles.md`.
- After each wave: merge with `--no-ff` into `f27-int`, full
  `go run ./tools/verify` with the bench, then the next wave.
- Waves: 1 = items 1-3, 2 = items 4-6, 3 = items 7-9, 4 = items 10-12,
  5 = items 13-15, 6 = items 16-18, 7 = items 19-20.
