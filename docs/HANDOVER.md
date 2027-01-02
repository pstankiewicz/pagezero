# Handover

State of PageZero as of 2026-12-20 (branch `f28-int`, which is `main`, 1.5.0), for whoever continues the work. Read this
file, [`CLAUDE.md`](../CLAUDE.md) (working rules) and
[`docs/spec-en.md`](spec-en.md) (or the original [`spec-pl.md`](spec-pl.md))
first. User-facing facts are in the [manual](manual.md) and the
[changelog](../CHANGELOG.md); how the 1.0 requirements were checked is in
[`audit-1.0.md`](audit-1.0.md).

## Contents

1. [Current state](#current-state)
2. [Working rules](#working-rules)
3. [How to verify, bench and release](#how-to-verify-bench-and-release)
4. [Code map](#code-map)
5. [Budgets and memory](#budgets-and-memory)
6. [Decisions that still matter](#decisions-that-still-matter)
7. [Known problems and open points](#known-problems-and-open-points)
8. [Reference documents](#reference-documents)
9. [History](#history)

## Current state

- **1.0.0 to 1.10.9 are released** (tags `v1.0.0` 2026-12-07,
  `v1.1.0` and `v1.2.0` 2026-12-08, `v1.3.0` 2026-12-12, `v1.4.0` 2026-12-15,
  `v1.5.0` 2026-12-19, `v1.6.0` and `v1.7.0` 2026-12-22,
  `v1.8.0` and `v1.9.0` 2026-12-24, `v1.10.0` and `v1.10.1` 2026-12-25, `v1.10.2` and `v1.10.3` 2026-12-26, `v1.10.4` and `v1.10.5` 2026-12-27, `v1.10.6` 2026-12-28, `v1.10.7` 2026-12-29, `v1.10.8` 2027-01-01, `v1.10.9` 2027-01-02,
  <https://github.com/pstankiewicz/pagezero/releases>). `main` is merged by the
  owner (the current work branch is `f28-int`); the repository is public.
- **1.10.9 is released 2027-01-02** from `f28-int` (patch: disk targets take
  `interleave` on the target and per `programs`/`files` entry, 1-16 on d64/d71
  and 1-39 on d81; game tests count all failed assertions and list the first
  256 (was 16), MCP `game_test` gives `failed_asserts` and `failures_truncated`,
  Problems shows "...and N more failures"). `baseVersion` is `1.10.9`.
- **1.10.8 is released 2027-01-01** from `f28-int` (patch: a cartridge run in
  VICE attaches a private copy with write-back off, so the built `.crt` never
  changes; MCP `drive` (`drive8` `"off"`/`"on"`) and the game test `[[input]]`
  step `drive8 = "off"`/`"on"`; a VICE with drive 8 switched off is not reused
  by `run`).
- **1.10.7 is released 2026-12-29** from `f28-int` (patch: cartridge chips
  `offset`, `length` and `spread` with producer targets built first, `disk8`
  and `drive8` for `run`, `game_test` and target keys, game tests for
  cartridges, MCP-started VICE ignores the host keyboard (`host_keys`), `run`
  reports BREAK at start, `read_memory` and `registers` on a running program
  say to pause first).
- **1.10.6 is released 2026-12-28** from `f28-int` (patch: MCP `screen`
  `border`, `vicii_model` for `run` and `game_test`, `[emulator] vicii_model`
  setting).
- **1.10.5 is released 2026-12-27** from `f28-int` (patch: MCP
  `export_listing`, slimmer `listing`, `defines` and `profile` for one-call
  release builds, `run` `boot` and `type_after_boot`, data-only preload
  items, implicit consts from defines in structured BASIC, `read_memory` to a
  file, `type_in_check`, game test joystick no longer changes the RAM under
  the CIA, include scope for undefined-name warnings).
- **1.10.4 is released 2026-12-27** from `f28-int` (patch: MCP `run`
  `preload` and the target `preload` key, target `needs`, loop back-jump info
  and `basic_cost` back-jumps, `ram[...]` in asm tests, BASIC variable lookup
  cost in profiles, constant AND/OR folding, game test `max_frames` and
  `[[screenshot]]`, MCP emulator end reasons, paused `screen` png from VICE,
  monitor connection kept on late calls).
- **1.10.3 is released 2026-12-26** from `f28-int` (patch: structured BASIC
  no long variable name next to a same-named SUB, BASIC memory estimate at
  build, LIST over 80 characters is a warning, MCP `vice_log`, sound device
  setting and `sound`, idle timeout).
- **1.10.2 is released 2026-12-26** from `f28-int` (patch: MCP
  `write_memory` and `basic_heap`, ROM routine and BASIC line in stops,
  BASIC-only calls pick the BASIC target, long VICE monitor lines in
  profiles, `answer_keys` waits for the last key). `baseVersion` is `1.10.2`.
- **1.10.1 is released 2026-12-25** from `f28-int` (patch: MCP `run` with
  `warp` and `ti` never leaves VICE stopped and keeps user breakpoints,
  stopped-emulator answers, file names and SUB spans in profiles).
  `baseVersion` is `1.10.1`.
- **1.10.0 is released 2026-12-25**, built from `f28-int`. `baseVersion` in
  `tools/release/util.go` is `1.10.0` and `CHANGELOG.md` has the
  `[1.10.0] - 2026-12-25` section. Headline: BASIC line cost in the gutter,
  the BASIC line profile (exact on the built-in emulator), MCP `basic_cost`,
  `profile` and `answer_keys`, `warp` and `ti`, game tests for pure BASIC
  programs, and structured BASIC constant folding, `var const` and shorter
  code.
- **1.9.0 is released 2026-12-24**, built from `f28-int`. `baseVersion` in
  `tools/release/util.go` is `1.9.0` and `CHANGELOG.md` has the
  `[1.9.0] - 2026-12-24` section. Headline: MCP tools `screen`, `type`,
  `listing`, `wait_for_screen` and `game_test`, the `#pack` directive, Move
  Line Up/Down and Duplicate Line, markers that follow moved lines and undo,
  the window remembering its size and position, new Git panel operations,
  the built-in debugger (next bullet) and debugger fixes.
- **1.8.0 is released 2026-12-24**, built from `f28-int`. `baseVersion` in
  `tools/release/util.go` is `1.8.0` and `CHANGELOG.md` has the
  `[1.8.0] - 2026-12-24` section. Headline: visual UX audits 60A/B/C, 61 and 62
  (`docs/audit/audit60*-visual.md`, `audit61-visual.md`, `audit62-visual.md`)
  and their fixes: one Variables tab with a Locals / Globals / All switch,
  bottom panels that collapse to a strip, result panels sharing one tabbed
  area, New Project filter, Settings split with a category row, View Language
  and Focus submenus, Debug Panels/Options without a session, Polish "karta"
  and "zakładka", Open Folder on Cmd+Shift+K on macOS, and the closed-document
  leak fix in the assistants. Owner decisions (2026-12-23): the Problems panel
  stays outside the result tabs; the debug dock keeps its 18 dp rows. The
  larger visual items 60B R2/R4-R7 and 60C P15-P18 were checked after 1.8.0:
  all are fixed on `f28-int` (f152-visrest). The 1.7.0 open items below
  still apply where not marked done.
- **Built-in debugger (released in 1.9.0).** The debug dock,
  breakpoints, stepping, registers and memory work on the built-in machine
  (`internal/emu/debug.go`, `internal/ide/builtinrun.go`, command
  `debug.builtin`; see `docs/emulator.md`). What works: breakpoints and
  watchpoints (conditions, ignore counts, logpoints), step into/over/out and
  by source line, run to cursor, registers, memory banks, call stack, Apply
  Changes, reset. VICE only (disabled with "Only VICE has this"): rewind,
  snapshots, the profiler and coverage, the timeline and VIC capture,
  function timing, write counts, drive code, BASIC debugging, BASIC
  extensions, guest languages and disk-image, cartridge and tape outputs.
  F5 behaviour change: with `run_target = "builtin"` and a C64 project, Debug
  (F5) debugs on the built-in machine; for what it refuses (BASIC, extension,
  non-PRG output) it falls back to VICE and the status line says why
  (`Status.BuiltinWhy`, keys `status_builtin_fb_*`). "Debug in Built-in
  Emulator" refuses instead of falling back. Tests: a real-ROM end-to-end test
  (`internal/emu/real_debug_test.go`; skips without a VICE install),
  `internal/ui/emu_debug_follow_test.go`, `internal/ide/builtinrefusal_test.go`.
- **1.7.0 is released 2026-12-22**, built from `f28-int`. `baseVersion` in
  `tools/release/util.go` is `1.7.0` and `CHANGELOG.md` has the
  `[1.7.0] - 2026-12-22` section. Headline: the built-in C64 emulator
  (`internal/c64emu`, `internal/emu`, `internal/vicii/render.go`, panel in
  `internal/ui/emu_panel.go`; design in `docs/emulator.md`). It went through
  the emulator audit 56, UX audits 57 and 58, and the regression gate audit 59
  (`docs/audit/audit56-*.md` to `audit59-*.md`). Open after 1.7.0: Mac
  Cmd+Shift+Alt punctuation chords: closed on `f144-macchords` (needs the
  owner's retest on a real Mac). The owner confirmed on 1.8.0 that
  Cmd+Alt+Shift+H worked and Cmd+Alt+Shift+] / [ / . did nothing: Gio named
  keys by `charactersIgnoringModifiers`, which keeps Shift, so they arrived as
  `}` `{` `>`. The patched Gio now names a punctuation key of a Command or Ctrl
  shortcut by its hardware key code as the unshifted US character
  (`third_party/gioui.org/app/shortcutkeys.go`, the table is in its comment;
  `pagezero-macos-shortcutkeys.patch`). This also fixes Cmd+Shift+[ / ]
  (Fold/Unfold) and Cmd+Shift+\ (Split Down). US and Polish Pro behave the
  same; a layout with another ASCII character on such a key (German `+`)
  keeps its old name. Stage 1 items left in `docs/emulator.md` (debugger on
  the built-in machine, autostart from a built disk image, symbolic keyboard
  mapping, NTSC, SID model choice); right-click menus on the Git branches, tags
  and stash tabs.
- **1.6.0 is released 2026-12-22**, built from `f28-int`. `baseVersion` in
  `tools/release/util.go` is `1.6.0` and `CHANGELOG.md` has the
  `[1.6.0] - 2026-12-22` section. It went through broad audits 44 to 54
  (`docs/audit/audit44-*.md` to `audit54-*.md`) and a regression-only gate
  audit (`docs/audit/audit55-regression.md`). Open after 1.6.0: R55-P1
  (partial staging of a new or deleted file fails with a misleading message),
  the R55 proposals. (MEGA65 `-prg` with a comma needs no work: Xemu does not
  split the value.)
- **1.5.0 is released 2026-12-19**, built from `f27-int` (prepared on
  `f61-release`). `baseVersion`
  in `tools/release/util.go` is `1.5.0` and `CHANGELOG.md` has the
  `[1.5.0] - 2026-12-19` section. It went through audits 37 to 43 and a
  regression-only gate audit (`docs/audit/audit43r-*.md`). Broad audits resume
  after 1.5.0. Plan: `docs/roadmap-1-5.md`.
- **Audits 44 and 45** (`docs/audit/audit44-*.md`, `audit45-*.md`) ran after
  1.5.0 and their fixes are on `f28-int`: links kept by `gfxed.WriteFileAtomic`,
  read-only files skipped by Rename Symbol and single Replace, a transactional
  `WriteSet`, a rebuilt local history index, the foreign import guards and the
  Portability Fix write guard. Still open: local history keys are
  case-sensitive; the foreign import report is English only.
- **Deferred to after 1.5.0**: a double click in the completion list moves the caret under the old popup;
  cancelling a first X-ray run restarts it; the completion and hover wheel
  shares `e.scrollAcc` with the editor; the 3e6-iteration script test sits
  near the 3 s run limit.
- **1.4.0 was released 2026-12-15** (tag `v1.4.0`); see `[1.4.0]` in
  `CHANGELOG.md`. Not tried on real systems: the Windows Recycle Bin undo
  and the `subst` drive fallback (checklist in
  `docs/windows-trash-checklist.md`), the volume trash on a second drive, the
  Linux Ctrl+Alt keys and the Ctrl+Tab switcher on Windows and Linux.
- **1.3** was integrated on `f13-int` from `f13-*` branches: the UX
  modernisation (theme tokens in `internal/theme`, seven themes, Lucide icons
  generated by `tools/lucide`, the shared button in `internal/ui/button.go`
  and painter in `internal/ui/kit`, toolbar, segmented status bar, five dock
  groups, toasts, `internal/ui/motion` with Reduce motion), new targets
  (Plus/4, C128, X16, MEGA65), reverse debugging, coverage, Apply Changes,
  tape writing, guest languages, the encyclopedia and the example library.
  See `[1.3.0]` in `CHANGELOG.md`.
- **1.2** (released 2026-12-08, built on `release-1.2`; history) held, each
  merged from a `f12-*` branch: tile/map projects (CharPad: `[[tiles]]` exports through
  `internal/tilegen`, import, optimise, tile size, charset projects), Vim
  keys on Windows and Linux and `ide_keys`, soft word wrap, the exact heat map
  write count (VICE watchpoints), NUFLI and the graphics sample harness
  (`PAGEZERO_GFX_SAMPLES`), the Ultimate password in the system keychain
  (`internal/secret`) and the Ultimate check, one shared assembly for the
  gutter and the 6502 panel (`internal/asmshare`), 6502 unit tests without
  VICE (`internal/asmtest`), the VIC-20 as a second runnable target
  (`internal/vic20`), cherry-pick, revert and submodule add and remove in the
  Git panel, the cartridge types Dinamic, Fun Play and GMod2 and the
  EasyFlash EAPI image, accessibility semantics (X19; Gio gives them to the
  OS only on Android), and Lua user scripts (X17: `internal/scripts`,
  `internal/ui/scripts.go`, manual section 14c).
- `tools/verify` runs all local checks in one command; `tools/smoke` is a
  Linux window smoke harness (with the `-smoke-report` flag, a Windows script
  and a checklist, see its README); `tools/zdata` regenerates the compressed
  embedded help and locale data (run `go run ./tools/zdata` after changing a
  locale, help or tutorial file).
- Open: the Windows build has never been run on a real Windows (only
  cross-built and vetted); Wayland input is untested; no notarization and no
  Windows code signing (no paid accounts).
- All phases of the spec roadmap (F0 to F5) are done; the spec's last section
  lists the open questions. The per-requirement status of 1.0 is in
  [`audit-1.0.md`](audit-1.0.md).
- UX modernisation (f13 steps 1-6) is done: themes and tokens, the kit
  painter and shared controls, Lucide icons, toolbar, status bar, dock
  groups, toasts and progress, prose, graphics editors and SID panel in
  cards, and (step 6, `f13-uxpolish`) motion with Reduce motion, the audit
  fixes, contrast over every used pair, HiDPI checks and new documentation
  images. In tests the system "asks" for reduced motion
  (`internal/ui/motion_ui_test.go`), so tests that step frames with the
  wall clock see no transitions; the tests of the transitions turn them on
  with `fullMotion`. Gio's router keeps an invalidation until
  `WakeupTime` is called, so idle tests must take it after each frame.
  Open from the audit: monospaced dock rows (I/O registers, memory) are
  clipped at the panel's edge without an ellipsis; the SID panel's tab
  chips (Player, HVSC, Keyboard, Zoom, Close) are its own painter, not the
  shared button.
- Plus/4 and C128 (C128 mode) are runnable targets since f13-machines
  (`internal/plus4`, `internal/c128`, profiles in
  `internal/machine/plus4c128.go`, memdoc data in
  `internal/memdoc/data/{plus4,c128}`). Not modelled: TED cycle stealing,
  the C128's 2 MHz mode, VDC screen and Z80; banking is shown as the
  power-on configuration plus a note.
- The Commander X16 is a runnable target since f13-x16 (`internal/x16`,
  profile in `internal/machine/x16.go`, memdoc data in
  `internal/memdoc/data/x16`, X16 BASIC in
  `internal/lang/basic/machine_x16.go`, the 65C02 in `internal/m6502/cmos.go`
  and zpasm, the launcher in `internal/x16emu`, the run path in
  `internal/ide/x16run.go`). It runs in x16emu, not VICE; x16emu has no
  remote interface, so Debug only starts x16emu's own debugger. The test
  with the real x16emu (`PAGEZERO_X16_TESTS=1`) has not been run: x16emu was
  not installed. Open: oscar64 and llvm-mos for the X16, 65C02 cycles in the
  gutter, the 6502 panel's disassembly of 65C02 code.
- The MEGA65 debugger (f13-m65debug) drives Xemu's `uartmon` monitor:
  client, parser and transport in `internal/xmega65` (`monitor.go`,
  `parse.go`, `transport.go`), the session in `session.go`, the IDE side in
  `internal/ide/mega65run.go`, the Windows warning in
  `internal/ui/commands.go`. One breakpoint (Xemu's limit), exact stops by a
  BRA patch checked against the PRG. Real tests
  (`PAGEZERO_MEGA65_TESTS=1`, `PAGEZERO_XMEGA65`, `PAGEZERO_MEGA65_ROM`) pass
  with Xemu master e2a668f and the Open-ROMs. With no ROM set, Run and
  Debug use Xemu's built-in Open-ROMs (`-useinitrom`; the Tools window no
  longer downloads them) in PageZero's own Xemu profile
  (`os.UserCacheDir()/pagezero/xemu-openroms`, `XEMU_PREF_DIR`,
  `-virtsd`, and `-extonboard` with PageZero's own replacement onboarding
  utility in `internal/xmega65/profile.go`), so `-prg` runs in a fresh
  setup; the real tests `TestRealOpenROMsRun` and `TestRealOpenROMsDebug`
  cover it end to end. A ROM the user sets keeps the user's Xemu profile.
  Design and measurements: [`mega65-debug.md`](mega65-debug.md).

## Working rules

The full text is in [`CLAUDE.md`](../CLAUDE.md). The ones that matter most:

- Talk to the owner in Polish, briefly. Everything persisted is English,
  except `docs/spec-pl.md`; keep `docs/spec-en.md` in sync with it.
- The main session does not write code: it hands each piece of work to
  agents (one git worktree each, `.claude/worktrees/agent-*`), reviews their
  diffs against the spec and the rules, and merges with `git merge --no-ff`.
  Never rebase, never force-push. Push only when the owner asks; never merge
  PRs.
- Commits are by `void <piotr.stankiewicz@gmail.com>` with no trailers.
- **No CI on push.** GitHub Actions minutes are used up. All checks run
  locally. `.github/workflows/ci.yml` is kept but starts only by hand
  (`workflow_dispatch`); do not add workflows that run on every push.
- Never commit ROM data. ROMs come from the user's VICE install at runtime.
- Code rules: no regexes that can go quadratic, validate everything read from
  external processes, Windows paths and CRLF from day one, project files never
  name programs to run, sockets on `127.0.0.1` only (one owner-approved
  exception, below), VICE in tests with
  `-sounddev dummy`, all UI strings through i18n (English and Polish).
- Screenshots show only the app's own window, are built from synthetic data
  and are checked for personal data (see
  [Screenshots](#screenshots)).
- **Security note, owner-approved exception (2026-12-10).** On Windows
  Xemu's MEGA65 monitor can only listen as `-uartmon :port` on every network
  interface. The owner allowed this for MEGA65 debugging on Windows only:
  every Debug start warns that the port is reachable from the local network
  (Continue or Cancel, Cancel default), the port is a random free one,
  PageZero connects only to `127.0.0.1` and closes Xemu when debugging ends;
  a plain run opens no port. On macOS and Linux the monitor is always a UNIX
  socket in a private 0700 folder. The bind site in
  `internal/xmega65/transport.go` carries the same note.

## How to verify, bench and release

All on the developer's Mac. One command runs all of it and prints a summary
(including how many opt-in real tests were skipped and why):
`go run ./tools/verify` (`-quick`, `-all`, `-bench=false`, `-race-pkgs`; see
[`release.md`](release.md)). The single commands:

```sh
gofmt -l .
go vet ./...
GOOS=windows go vet ./...
go test -count=1 -p 1 ./...
go test -race ./...   # tools/verify races the concurrency-heavy packages
go run ./tools/bench -bin <stripped build of ./cmd/pagezero>
```

- Timing-sensitive tests can fail on a loaded machine (`TestKeyLatency1MB`,
  `TestAssembleSpeed`, `TestManyLinesAreLinear`, `TestOscar64DebugPathological`,
  `TestAsmInfoKeyPath`); run them with `go test -p 1 ./...` or alone.
- Opt-in tests that use real programs: `PAGEZERO_VICE_TESTS=1` (VICE with
  `-sounddev dummy`), `PAGEZERO_REAL_TOOLS=1` and `PAGEZERO_ASM_TOOLS=1`
  (assemblers; tool paths in `PAGEZERO_DASM`, `PAGEZERO_JAVA`,
  `PAGEZERO_KICKASS_JAR`, `PAGEZERO_PROG8C`), `PAGEZERO_C_TOOLS=1`
  (`PAGEZERO_OSCAR64`, `PAGEZERO_LLVM_MOS`), `PAGEZERO_PREVIEW_TOOLS=1`,
  `PAGEZERO_CLANGD_TESTS=1`, `PAGEZERO_MOSPEED_TESTS=1`,
  `PAGEZERO_KEYCHAIN_TESTS=1`, `PAGEZERO_AUDIO_TESTS=1`. See the doc of the
  area for the exact commands.
- The soak tests (`internal/ui/soak_test.go`, opt-in
  `internal/ide/soak_vice_test.go`) guard against leaks with
  `internal/leakcheck`; `PAGEZERO_SOAK_CYCLES=n` runs them longer.
- **Bench**: `tools/bench` measures cold start, RAM (macOS lifetime peak),
  idle CPU and frame rate, a 1 MB file, key latency, the stripped binary and
  the release packages (`-packages`). Budgets are in
  `tools/bench/budgets.toml`. Do not change how it measures.
  `-runs`, `-project-runs`, `-out`, `-packages none` are the useful flags.
- **Release**: `go run ./tools/release [-os macos,windows,linux] [-version X]`
  builds into `dist/release/<version>/` with `SHA256SUMS`;
  `-publish` creates a draft GitHub release through `gh` and pushes only the
  tag after a y/N confirmation. Needs Docker (Windows and Linux builds),
  `makensis` and `osslsigncode`; the release tool downloads and checks
  `appimagetool` and the AppImage runtime itself (pinned, needs network). The changelog section of the version becomes the release
  notes. Details: [`release.md`](release.md). Builds are ad-hoc signed; the
  owner signs them himself.

### Screenshots

`PZ_SHOTS=<absolute dir> go test ./internal/ui -run TestShowcase` renders the
documentation images (`docs/images`): `editor`, `debugger`, `timeline`,
`sprites`, `tilemap`, `sid-player`, `git`, `tutorial-pl`. They come from a
made-up project ("starfighter": an assembler source, sprites, a tile map, a
tune and a Git history, all built in the test files
`internal/ui/showcase_*_shot_test.go`). Look at every image after a change
and make sure no path or user name is visible (the status bar and the
tutorial message have shown a temporary folder before). Other
`PZ_SHOTS` tests (`TestShellScreenshots`, `TestGraphicsScreenshots`,
`TestSIDScreenshots`, `TestGitPanelScreenshots`, `TestProfilerScreenshots`,
`TestDiskScreenshots`, `TestMusicScreenshots`, `TestTutorialScreenshot`, `TestUXBarShots` for the toolbar and status bar) write
test fixtures, not documentation images. `TestUXAudit` renders every view
of the shell for a consistency audit (`PZ_AUDIT_WIDTHS`, default 1280,900;
`PZ_AUDIT_SCALES`, 2 renders HiDPI pixels through the harness's `scale`;
`PZ_SHOTS_THEMES`, `PZ_SHOTS_LANGS`).

## Code map

| Area | Packages and files |
| --- | --- |
| Window and shell | `cmd/pagezero`, `internal/ui` (explorer, tabs, splits, palette, dialogs, docks, panels), `internal/ide` (commands, controller, session, settings glue) |
| Editor | `internal/editor` (buffer, view, multi-carets, folding, minimap, `vim`), `internal/syntax`, `internal/langedit`, `internal/format`, `internal/search` |
| Languages | `internal/lang` (BASIC V2, `sbasic`, dialects), `internal/zpasm`, `internal/asmshare`, `internal/asmtest` (6502 unit tests), `internal/m6502`, `internal/toolchain`, `internal/build`, `internal/preview`, `internal/gutter`, `internal/lsp`, `internal/cheaders`, `internal/problems` |
| Debugger and VICE | `internal/vice`, `internal/debugger`, `internal/debuginfo`, `internal/profiler`, `internal/heat`, `internal/snapshot`, `internal/watch`, `internal/c64` |
| Machines | `internal/machine` (profiles: C64, VIC-20, Plus/4, C128, Commander X16, all runnable), `internal/vic20` (VIC-20 layout per expansion, VIC and VIA registers, memory names), `internal/plus4` (TED, ACIA, 6529 latches, memory names), `internal/c128` (MMU, VDC ports, VIC-IIe extras, memory names), `internal/x16` (VIAs, VERA, YM2151, emulator registers, KERNAL calls, memory names), `internal/x16emu` (x16emu launcher) |
| Memory documentation | `internal/memdoc`, `internal/addrref`, `internal/memmap`, `internal/symidx`, `internal/helpref` |
| Graphics | `internal/gfx` (models and converters, tile maps), `internal/tilegen` (`[[tiles]]` exports), `internal/ui/gfxed` (editors; `chrome.go` draws the controls of the bar, tool palette, properties panel and animation bar as data with plain-function actions, `bars.go` builds them kind by kind and holds the colour slots) |
| Music and SID | `internal/sid` (engine, cgo), `internal/sidplay`, `internal/sidregs`, `internal/audio`, `internal/music`, `internal/sfx`, `internal/hvsc`, `internal/vicerom` |
| Media | `internal/disk`, `internal/cart`, `internal/prginfo`, `internal/ultimate` |
| Projects and Git | `internal/project`, `internal/templates`, `internal/pzpack`, `internal/portable`, `internal/walkguard` (folders a walker skips), `internal/gitrepo` (the user's `git`, no library), `internal/gitdiff` |
| Help | `internal/guide` (hint strip), `internal/tutorial`, `internal/encyclopedia` (entries, index, step projects; `internal/ui/encwin.go`, `tools/encshots`, `docs/encyclopedia.md`) |
| Scripts | `internal/scripts` (gopher-lua sandbox and the `pz` API, no UI), `internal/ui/scripts.go` |
| Look | `internal/theme` (design tokens: spacing, radii, the seven colour themes, WCAG contrast checks), `internal/ui/kit` (painter of buttons, check boxes, segmented controls, cards), `internal/ui/icons` (Lucide icons as Gio paths, generated by `tools/lucide` from `third_party/lucide`), `internal/ui/button.go` (the shell's button, tooltip, close button), `internal/ui/toolbar.go` (main toolbar, machine selector), `internal/ui/debugbar.go` (its debug group), `internal/ui/statusbar.go` (segmented status bar, Git branch from `.git/HEAD`), `internal/ui/dock_groups.go` (the debug dock's groups, panel row, "more" menu, badges, panel commands from `internal/ide/commands_dock.go`), `internal/ui/dock_regs.go` (register cards), `internal/ui/dock_empty.go` (empty states), `internal/ui/toast.go` (notifications: stack, deadlines, keyboard), `internal/ui/toast_route.go` (which messages become toasts), `internal/ui/progress.go` (running tasks, status bar part, progress toasts, the hint toast), `internal/ui/prose.go` (prose in the UI font with monospaced code), `internal/ui/modal.go` (confirmations, danger buttons), `internal/ui/sid_controls.go` (the SID panel's segmented controls, icon buttons with tooltips and cards), `internal/ui/motion` (transitions: `Value`, `Span`, Reduce motion and the system's preference per OS), `internal/theme/pairs.go` (`UsedPairs`: every text and icon pair the window draws, tested for contrast) |
| Support | `internal/i18n` (EN and PL TOML), `internal/settings` (including trusted folders), `internal/tools` (programmer's tools logic), `internal/extools` (the Tools and Emulators window's list of external programs: version probes, install recipes, the package manager runner and the checked downloader, which runs the system curl so the binary links no TLS (net/http cost 3.3 MB); `PAGEZERO_EXTOOLS_NET=1` downloads the small pinned releases again), `internal/secret` (system keychain), `internal/zdata` (compressed embedded data), `internal/testenv`, `internal/noregexp`, `internal/leakcheck`, `internal/procstat` |
| 1.5 features | `internal/cli` (`pagezero build`, `test`, `run`), `internal/mcp` (MCP server), `internal/lspserver` (language server), `internal/dapserver` (debug adapter), `internal/flow` (Flow view call graph), `internal/localhist` (local history), `internal/scratchpad` (6502 scratchpad), `internal/varalloc` (zero page and memory allocator), `internal/snippet` (snippet files), `internal/macro` (keyboard macros), `internal/routines` (Game Routines library), `internal/packcmp` (packer comparison), `internal/animcap` (Record Animation: GIF), `internal/vicii` (VIC-II bus timing model) and `internal/vicline` (VIC-II writes per raster line) for Frame X-ray, `internal/assetdiff` (graphics and music diffs), `internal/teensyrom` (TeensyROM over USB), `internal/sdcopy` (copy to an SD card), `internal/opencbm` (a `.d64` to a real 1541) |
| Other packages | `internal/conflict` (merge conflict blocks), `internal/coverage` (coverage from VICE's profiler), `internal/crashlog`, `internal/examples` (example library), `internal/foreignproj` (imports other IDEs' projects), `internal/fsutil` (file helpers of the atomic writers), `internal/gametest` (recorded play sessions), `internal/guest` (guest languages), `internal/mega65`, `internal/plural` (English plurals), `internal/prgimport` (a `.prg` to a project), `internal/prgtrace` (a short VICE trace of a program) |
| Tools | `tools/verify`, `tools/bench`, `tools/release`, `tools/smoke`, `tools/zdata`, `tools/icons` (app icon), `tools/lucide` (UI icons) |
| Vendored | `third_party/gioui.org` (Gio with patches), `third_party/libresidfp`, `third_party/miniaudio`; sha256 sums and licences in `third_party/README.md` and [`THIRD_PARTY_NOTICES.md`](../THIRD_PARTY_NOTICES.md) |

Some design points that are easy to miss:

- **Lua scripts** (`internal/scripts`): every load and run gets a fresh
  `LState` with only base (no `dofile`, `loadfile`, `require`, `module`,
  `getfenv`, `setfenv`, `collectgarbage`), `string`, `table` and `math`.
  gopher-lua's own pattern matcher recurses once per matched character (a
  fatal Go stack overflow on long strings) and cannot be interrupted, so
  `find`, `match`, `gmatch`, `gsub` are a port of Lua 5.1's matcher with a
  depth limit and a deadline check; `string.rep`, `string.format` (gopher-lua
  passes the format to `fmt.Sprintf` unchecked) and `table.concat` are
  bounded too. Time limit through `L.SetContext`; memory through a 5 ms watch
  of `runtime/metrics` heap bytes (coarse: one huge concatenation can overshoot
  before it fires). A run edits a copy of the text; the window applies the
  result as one undo step only if the buffer version is unchanged. Project
  scripts need a trusted folder; nothing is read or started without a
  `scripts` folder.

- **Trusted folders** (`internal/settings/trust.go`, `internal/ui/trust.go`):
  a list in the user's settings only; a project file never trusts itself.
  Only in a trusted folder do live C and Prog8 previews run, the cc65 check on
  save, KickAssembler builds and git; clangd starts with
  `--enable-config=false` in an untrusted one.
- **Git**: `internal/gitrepo` runs the user's `git` with an argument list,
  `GIT_TERMINAL_PROMPT=0`, `GIT_LITERAL_PATHSPECS=1`, no controlling terminal
  and a process-group kill on cancel. The panel refreshes on show, save,
  focus and after operations; no timers.
- **Hint strip and tutorials**: no timers; hidden hints are in `session.json`;
  `[guide] enabled` is the switch. A tutorial's memory goals read one byte of
  the running VICE and resume the CPU afterwards.
- **zpasm** is used when no ACME or 64tass is installed (an installed one
  wins when the project names no assembler; the owner decided to keep that).
  The gutter and the 6502 panel are capped at 256 KB of source and share
  one assembly through `internal/asmshare` when they ask for the same one:
  it records every source read and hands the result to the second user only
  when its options are the same and its own sources give the same answer to
  each read (so an included file, another dialect or another buffer version
  get their own assembly, as before). Both pass the default profile's
  defines, like the build. A finished result is kept only
  while both are on, until the other one took it or for 2 s at most
  (`asmshare.Linger`); with one of them on nothing is kept.

## Budgets and memory

| Measure | Budget |
| --- | --- |
| Cold start | 400 ms |
| RAM, no project (macOS lifetime peak footprint) | 75 MB |
| RAM, 50-file project open (same measure) | 120 MB |
| Idle CPU | 0.5 % |
| Idle frame rate | 0.5 fps |
| Open 1 MB file and colour it | 100 ms |
| Key p99 | 8 ms |
| Binary size, each release package | 40 MB |

- Binary: 1.2 (with the Lua scripts) was 22,834,642 bytes stripped
  (21.78 MiB; macOS arm64, Go 1.27.4,
  `go build -trimpath -ldflags='-s -w'`, 2026-12-08). Earlier notes gave
  23.97 MiB for 1.1.0 and +0.80 MiB for gopher-lua (about 0.65 MiB of it);
  those were measured with another toolchain, so compare sizes only from the
  same build. The budget is 40 MiB for each release package (raised from 25 by the
  owner on 2026-12-09 for the encyclopedia and examples); run
  `tools/bench -packages` on the real packages.
- The owner decided to keep measuring the lifetime peak. On 2026-12-07 he
  raised the no-project budget from 60 to 70 MB (usability beats a tight
  number), and on 2026-12-08 to 75 MB for the native macOS menu bar (about
  5 MB). Memory leaks are not allowed.
- Last measured before 1.1 (macOS, machine not quiet; the 1.2 to 1.5
  features were added since; measure again with `tools/bench`): no project 58 MB, 50-file project
  88 to 118 MB (the margin to 120 MB is thin), cold start median about 290 ms.
  The no-project run is bimodal (about 53 MB with one drawable, 62 MB with two).
- What was done about RAM, so it is not rediscovered:
  - `internal/ui/metallayer_darwin.go` caps the Metal layer at 2 drawables and
    the default window is 900x630 dp (`docs/notes/macos-drawables-ram.md`);
  - the second drawable (9 MB) came from a redraw Gio made on
    `windowDidChangeScreen:`, which macOS sends after the first frame of most
    launches (more often with the native menu bar). The vendored Gio now
    redraws on a screen change only when the scale changes
    (`pagezero-macos-screenchange.patch`); the usual no-project peak dropped
    from about 62.5 to about 53.5 MB. The native menu bar itself costs about
    4.2 MB (numbers in `docs/notes/macos-drawables-ram.md`);
  - the Gio macOS Configure scale bug (window grew to 1800x891 pt, 38 MB) is
    fixed in `third_party/gioui.org` (`pagezero-macos-scale.patch`,
    `docs/notes/gio-macos-configure-scale.md`);
  - the machine code assistant runs at most two checks sharing one copy of each
    text; the BASIC assistant's statements are views of the line's tokens;
  - go-i18n now reads only the language in use, with a linear scanner.
- Profiling needs a build with `-tags pprof` (`-cpuprofile`); a release build
  does not link `runtime/pprof`. `PZ_BENCH_HEAP` prints memory statistics in
  every build.

## Decisions that still matter

- Default assembler: see the code map note above.
- SID: reSIDfp (libresidfp 1.3.0) and miniaudio 0.11.26 through cgo; Windows
  is built with cgo in a Docker image with llvm-mingw
  ([`release.md`](release.md)).
- Gio is vendored in `third_party/gioui.org` with a small set of patches
  (`PAGEZERO.md` there lists the eight; re-apply them on a Gio upgrade, in
  its order): the macOS scale fix (`pagezero-macos-scale.patch`), the macOS
  key repeat (`-keyrepeat`), no redraw on a screen change at the same scale
  (`-screenchange`), no synchronous draw when entering or leaving full screen
  (`-fullscreen`), the editor accessibility label (`pagezero-editor-label`),
  the router clearing stale tags between frames (`pagezero-router-stale-tags`),
  `Source.FocusTag` (`pagezero-router-focus-tag`), and a one-file Wayland
  patch so wlroots does not cancel drags (`pagezero-wayland-dnd`); the
  `.patch` files are next to `PAGEZERO.md`. Gio 0.10.3 has no file drop; PageZero drops files through the native
  window handle (`internal/ui/nativedrop*.go`, `docs/notes/gio-drag-drop.md`).
- Vim mode is PageZero's own engine (`internal/editor/vim`); on Windows and
  Linux Vim takes the Ctrl+letter keys and Ctrl+Shift+letter runs the IDE
  command (`Keymap.VimShift`, `VimShadowed`); where that key is taken the
  command gets Alt+letter, or Alt+Shift+letter when Alt+letter is bound
  (Undo, since Word Wrap has Alt+Z) (`Keymap.VimAlt`), and `vim.toml` `ide_keys` hands
  Ctrl keys to the IDE (`Shared.PassesToIDE`, `state.vimPasses`).
- Project files never name programs; programs come from the user's settings.
- The macOS build is ad-hoc signed; the owner signs it himself.
- The Gio macOS "invalid cgo Handle" panic with no active display is worked
  around by waiting for a display (`internal/ui/displaycheck.go`,
  `docs/notes/gio-macos-handle-panic.md`). Not filed upstream; the owner
  decides.

## Known problems and open points

- **Verified only on macOS.** Windows and Linux are built and cross-vetted,
  tests run on Linux in a container, but the program, the installers and the
  audio output were not run on real Windows or Linux desktops. A native file
  drop was tried only on X11 (Xvfb) and Wayland (Sway, headless).
- **Real keyboard and mouse input** in the window was driven only by headless
  tests with synthetic events; real-window visual checks of the debugger and
  the graphics editors are not done.
- **Not tried with the real thing**: Ultimate 64 and U2+ (a fake server only,
  also for the reset-and-run check; the password is in the macOS Keychain or
  the Windows Credential Manager, in the settings file on Linux; the Windows
  backend was only cross-built), Simons' BASIC and TSB images, the
  GoatTracker and CheeseCutter editors (SID-Wizard has no command-line
  exporter), KickAssembler warnings and DASM and the Windows path shapes of
  the Java tools, oscar64 and llvm-mos on Windows and Linux, C++ sources and
  locals the C compilers keep in registers.
- **Graphics sample files.** NUFLI, FLI Designer 2 and CharPad are tested with
  synthetic files only; CharPad Pro versions 8 and 9 are refused because no
  layout of them is documented (the Subchrist Software site refused an
  automated download, and nothing was guessed). To check real files, put them
  in a folder outside the repository (never commit them) and run
  `PAGEZERO_GFX_SAMPLES=/path/to/folder go test ./internal/gfx/gfxfile
  ./internal/gfx/display -run Samples -v`. Every `.nuf`/`.nup`, FLI-family and
  `.ctm` (versions 1-7) file must read and be written back byte for byte;
  `.ctm` files of version 8 or 9 are only logged; the display test also
  shows the FLI and NUFLI files in VICE and compares the screen with Render
  (it needs the VICE settings of the other real tests).
- **Git panel**: tested with git 2.55 on macOS against local repositories only;
  not tried with real GitHub or ssh logins, credential helpers or Git for
  Windows. Not done: interactive rebase and moving submodules. Cherry-pick, revert
  and adding or removing submodules (X16) are in `internal/gitrepo/pick.go` and
  `submodule_edit.go`.
- **Not done**: further cartridge types (Dinamic, Fun Play, GMod2 and the
  EasyFlash EAPI image are done; PageZero does not ship an EAPI), turbo tape
  formats, trimming the padding of sequential files read from a tape, a
  settings dialog for every setting, scroll sync of the Compare with HEAD view,
  "all added" markers for files not in HEAD.
- **VIC-20 gaps**: debugging BASIC line by line and the run time watches use
  C64 ROM addresses, so they are off for a VIC-20 project (VIC-20 BASIC is
  the C64's shifted by `$2000`, so a port is possible). The machine code
  assistant's checks and the per-address memory documentation (`memdoc`,
  `addrref`) are still C64 only. No VIC-20 screen view in the debugger; VIA
  mirrors are not modelled. A SID panel or graphics editor that is already
  open stays usable after switching to a VIC-20 project (only its commands
  are off).
- The PETSCII glyph table is approximate. The minimap check mark in the View
  menu is not visible in screenshots.
- The tutorial scaffold of the assembler tutorial has an English comment in
  the Polish interface (seen while making the screenshots).
- The audit's file list names some paths that no longer exist
  (`tools/real_test.go`, `tools/real_lint_test.go`); it is a record of 1.0 and
  was left as it was. `tools/verify` exists now.

## Reference documents

| Document | Topic |
| --- | --- |
| [`zpasm.md`](zpasm.md) | the built-in assembler and the gutter |
| [`c-compilers.md`](c-compilers.md) | cc65, oscar64, llvm-mos, Prog8, clangd; what was verified with real tools |
| [`basic-dialects.md`](basic-dialects.md), [`mospeed.md`](mospeed.md) | Simons' BASIC, TSB, MOSpeed |
| [`sid.md`](sid.md), [`music.md`](music.md) | SID engine and panel, music in the project, trackers |
| [`profiler.md`](profiler.md), [`memdoc.md`](memdoc.md) | profiler and raster timeline; memory-cell documentation |
| [`cartridges.md`](cartridges.md), [`ultimate.md`](ultimate.md) | `.crt` targets, Ultimate 64 |
| [`parity.md`](parity.md) | every C64 Studio plugin test and where it stands (no row is `missing`) |
| [`release.md`](release.md) | packaging and publishing |
| [`mega65-debug.md`](mega65-debug.md) | the MEGA65 debugger on Xemu's uartmon: protocol, design, limits |
| [`notes/`](notes/gio-menu-key.md) | notes on Gio problems (drag and drop, macOS scale, panic, menu key, drawables) |

## History

Work was done in phases, each on parallel branches merged with `--no-ff`
into an integration branch. Most of these branches still exist locally; they
are merged into `main` through `release-1.0`.

| Phase | What it delivered |
| --- | --- |
| F0 (`m1-editor` to `m5-integration`) | editor core, BASIC tokenizer, structured BASIC, build core, VICE launch |
| F1 | debug info, debugger core and UI, C64 screen view, history, stopwatch |
| F2 | graphics core, converters, editors; then the RAM fixes (`perf-ram`); logo and icons (`f2-logo`); packaging (`release-pkg`) |
| F3 | zpasm, C and Prog8, multi-carets and folding, the IDE shell, templates, 6502 preview, gutter, memory map, clangd, git markers, `.d64`, parity with the C64 Studio plugin (`f3-gate`), trusted folders |
| F4 | Ultimate 64, `.crt`, Simons' BASIC and TSB, MOSpeed, real Java tools, SID engine and UI, profiler, music, memory-cell documentation (`f4-integration` to `f4-integration4`) |
| F5 | Git panel, programmer's tools, disk formats and REL, Vim mode, guidance and tutorials, projects (`.pzproj`), settings dialog, leak tests, RAM work |
| 1.0 | `release-1.0` integration, audit, user manual, packaging, publication |
| 1.1 | `release-1.1`: tutorial, native macOS menu bar, Polish menus, drop of files, smoke harness (`f11-*` branches) |
| 1.2 | `release-1.2`: `f12-*` branches merged (tiles, Vim keys, word wrap, heat map, gfx formats, Ultimate keychain, shared assembly, 6502 tests, VIC-20, Git, cartridges, accessibility, Lua scripts, verify, docs) |
| 1.3 | `f13-int` then `release-1.3`: `f13-*` branches (UX modernisation, Plus/4, C128, X16, MEGA65, reverse debugging, coverage, Apply Changes, tapes, guest languages, encyclopedia, examples) |
| 1.4 | `f20-int` ... `f23-int` then `f24-release`: `f20-*` to `f23-*` branches (usability audits 1 to 11, Rename Symbol, palette, References, Replace in Files undo, Undo Delete, Ctrl+Tab list) |
| 1.5 | `f27-int` (from `f27-*` branches; roadmap in `docs/roadmap-1-5.md`: command line, MCP, LSP and DAP servers, bookmarks, snippets, macros, local history, reload, scratchpad, Record Animation, Flow, Frame X-ray, allocator, packers, routines, hardware), released from `f61-release`; `f28-int` is the branch after it (audits from 44 on) |

The phase gates and what each branch held in detail are in the Git history
(`git log --merges`). Old `ci-fix-m*` and `worktree-agent-*` branches are
leftovers and can be deleted.
