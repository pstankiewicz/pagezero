# PageZero 1.0 requirements audit

Audited commit: `2fc9710` (head of `release-1.0`), 2026-12-07. The first draft
was written against `3aade6d`; every row that the 18 first-parent merges since
then touch was re-checked against the code and tests, and the budgets were
measured again (section 2.1).
Spec: `docs/spec-en.md` (final 1.0, dated 2026-12-03). Nothing in the code was
changed for this audit.

Note (2026-12-08): this is the record of 1.0. Later changes are marked in
place (sections 4 and 5); the no-project RAM budget is 75 MB since 2026-12-08
(native macOS menu bar), not the 70 MB named in the rows below.

## 0. How to read this

- **Status**: `Done` (code present and tested), `Partial` (works but with a
  stated gap, or a part of the sentence is missing), `Missing` (not in the
  code), `N/A` (the spec itself defers it, or it is a decision, not a feature).
- **Evidence**: package or `file:line` for the code, then the test that proves
  it. `real:` marks a test that runs a real tool and is skipped without it
  (`PAGEZERO_VICE_TESTS`, `PAGEZERO_REAL_TOOLS`, `PAGEZERO_ASM_TOOLS`,
  `PAGEZERO_C_TOOLS`, `PAGEZERO_CLANGD_TESTS`, `PAGEZERO_MOSPEED_TESTS`, ...).
  Gio-headless UI tests send synthetic events only.
- **unverified** = I could not confirm it from the code or a test and it rests
  on `HANDOVER.md`, `CHANGELOG.md` or the manual alone.
- How the audit was done: the spec was read in full; every row was checked by
  finding the implementing package and test files (symbol search, file
  listing); a sample of the code was read. `go build ./...` and
  `go test -p 2 ./...` (86 packages `ok`, 4 without test files, macOS arm64) pass on this checkout. Opt-in real-tool tests were run for a subset
  (see 0.1). Windows and Linux behaviour was not run.
- The code has no `TODO`, `FIXME` or `HACK` comment (grep over `internal`,
  `cmd`, `tools`; the only `XXX` hits are `$XXXX` format comments).

### 0.1 Real-tool runs made for this audit

Totals of the matrix in section 1 (222 rows): **Done 195, Partial 21,
Missing 4, N/A 2**; 12 rows carry an "unverified" remark. The draft at
`3aade6d` had 188 / 24 / 6 / 2 in 220 rows. Changes: W14, V12 and B9 moved to
Done, P4 and P5 to Done after the measurements, P3 went from Done to Partial
because the no-project RAM was at the 60 MB line and back to Done when the
owner raised that budget to 70 MB (decision (a) in 0.2), and E38 (sideways scroll)
and W15 (tabs follow renames) are new rows, both Done. The four rows that are `Missing` are decisions or
environment, not code: A15 (CI not running), A18 and A20 (no notarization or
Windows signing), C5 (name check).

Environment: macOS arm64, Go 1.27.4, with VICE (`x64sc`), ACME, 64tass, cc65,
Java and clangd installed; no KickAssembler jar, DASM, oscar64, llvm-mos,
prog8c or MOSpeed in the environment of this audit. The opt-in run was
`PAGEZERO_VICE_TESTS=1 PAGEZERO_REAL_TOOLS=1 PAGEZERO_ASM_TOOLS=1
PAGEZERO_C_TOOLS=1 go test -p 1 ./internal/vice/... ./internal/lang/basic
./internal/toolchain ./internal/helpref ./internal/tools ./internal/debugger`.
Result: see "Audit-time opt-in run" at the end of section 1.

### 0.2 Owner decisions

These are open and only the owner can settle them. Details are in the rows and
limits named in brackets.

- (a) **No-project RAM margin (P3, K15). Decided 2026-12-07.** The macOS
  lifetime peak is bimodal: about 49-53 MB with one Metal drawable and
  59-60.4 MB with two, against the old 60 MB budget. The owner decided that
  usability beats a tight number: the no-project budget is now 70 MB (the
  two-drawable mode plus the system frameworks), the 50-file project budget
  stays 120 MB and every other budget is unchanged. Memory leaks are not
  allowed; soak tests that cycle the UI, the editor and VICE sessions guard
  that (`internal/ui/soak_test.go`, `internal/ide/soak_vice_test.go`). The
  options that were on the table: a smaller default window, a look at the C
  heap of the system frameworks (about 13 MB "Malloc Small"), or accepting
  it.
- (b) **Key choices made during integration (E37, 4).** VS Code preset: Go to
  Address = Ctrl+Shift+Y. macOS: Git panel = Ctrl+Shift+G (Cmd+Shift+G stays
  Find Previous). Opening a `.prg` shows the inspector.
- (c) **VIC-20 profile (C7). Decided 2026-12-08.** The owner chose a VIC-20
  profile now and Plus/4 and C128 running later. Done on branch `f12-vic20`
  (X11, VIC-20 part): `machine = "vic20"` runs and debugs in `xvic`, the
  project key `expansion` (none, 3K, 8K, 16K, 24K, 32K) maps to
  `xvic -memory`, `internal/vic20` holds the memory layout per expansion and
  the VIC and VIA registers, a template asks for the expansion, and what only
  a C64 has is off in a VIC-20 project. Plus/4 and C128 stay syntax-only.
- (d) **The two Gio patches (A4).** Wayland drag offers and the macOS
  `Configure` scale. Report both upstream (then the vendored copy can go on a
  later Gio release) or keep them local.
- (e) **Tab list dropdown (W14).** The editor tab strip scrolls with the wheel
  and arrows at both ends; there is no dropdown that lists all tabs. Add one
  or leave it.

## 1. Requirements matrix

Row ids are `Section.Number`. Spec section names are in the headings.

### 1.1 Name and principles

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| P1 | "Hard lightness budgets (measured in CI on every commit)" | Partial | `tools/bench` (`main.go`, `project.go`, `packages.go`), `tools/bench/budgets.toml`; tests `tools/bench/*_test.go` | The harness exists and is run locally. CI workflow `.github/workflows/ci.yml` exists but Actions minutes are used up, so nothing is measured in CI now (project rule: local only). See section 2 |
| P2 | Cold start < 300 ms | Partial | bench `startup_ms = 300` | Median 269-278 ms in the runs of 2.1, but single runs reach about 300 ms and one full run on a loaded machine gave 301.7 ms. Margin is thin; re-measure on a quiet machine |
| P3 | RAM no project < 70 MB | Done | bench `ram_no_project_mb = 70`; `internal/ui/metallayer_darwin.go` (2 drawables); `docs/notes/macos-drawables-ram.md`; leak soak tests `internal/ui/soak_test.go` | 58.75-60.38 MB in 2.1 (bimodal: about 49-53 MB with one Metal drawable, 59-60.4 MB with two). The budget was 60 MB until the owner raised it to 70 MB on 2026-12-07 (decision (a) in 0.2); no leaks allowed. Measure is the macOS lifetime peak (owner decision). Linux runners get a 100 MB override (no GPU) |
| P4 | RAM with a 50-file project < 120 MB | Done | `tools/bench/project.go`, `-bench-project` | 92-106 MB in 2.1 (was 110.8-118.1 before the macOS scale patch, the bounded assistants and the BASIC token views) |
| P5 | Installer < 25 MB (without VICE/compilers) | Done | `tools/bench/packages.go` | All packages are under 25 MB (`f5-bench` run): dmg 18.7, zips 8.5-9.5, setup 5.9-6.9, tar.gz 8.1-9.0, deb 5.9-6.9, AppImage 8.3/9.15 MB. The stripped macOS binary is 23.81-23.95 MiB per architecture slice, so the binary budget (25 MiB, the bench measures in MiB) has about 1 MiB of margin (proposal X22) |
| P6 | Key to pixel < 8 ms | Done | bench `key_p99_ms = 8`; `TestKeyLatency1MB` (`internal/ui`) | p99 0.51-1.00 ms in 2.1. Measured without a window (own work only); frame drawing is reported, not budgeted (see budgets.toml). Timing test flaky under load |
| P7 | Open 1 MB file < 100 ms with full highlighting | Done | bench `open_1mb_ms = 100` | 4.25-4.58 ms in 2.1 |
| P8 | CPU idle 0 % (no render loop without events) | Done | bench `idle_cpu_percent = 0.5`, `idle_fps = 0.5`; native drop targets "sleep in poll" (CHANGELOG) | Idle CPU 0.02 % (0.44 % under load), idle fps 0 (one run 1.30 under load). Budget is 0.5 %, not 0 (Go runtime timers) |
| P9 | One native binary, no Electron/browser/Python at runtime | Done | `cmd/pagezero`; cgo only for SID and audio (`third_party/`) | Packages ship `MANUAL.md` next to it |
| P10 | Always offline: help, memory map, opcodes, KERNAL docs built in | Done | `internal/helpref`, `internal/memdoc`, `internal/c64`; `go:embed` data | Only network code: `internal/ultimate` (LAN HTTP, user-started) |
| P11 | Built-in BASIC tokenizer, 6502 assembler, converters, disk images | Done | `internal/lang/basic`, `internal/zpasm`, `internal/gfx/convert`, `internal/disk` | |
| P12 | External programs only from user settings, never from the project | Done | `internal/settings`, `internal/project/paths.go`; project parser rejects unknown keys (manual 5) | Tests in `internal/project`, `internal/settings` |
| P13 | Heavy work off the UI thread, debounce with stale-view check, size limits | Done | workers in `internal/ide`, `internal/ui` (symbol index, gitdiff, preview); caps such as `zpasm.MaxLiveSource` 256 KB | Not audited per call site; spot-checked |
| P14 | No telemetry, no accounts, no background updates | Done | `net/http` is imported only by `internal/ultimate` | HVSC never downloads |
| P15 | English base + Polish localization, go-i18n TOML in `embed`, language from system, manual choice | Done | `internal/i18n` (`detect_*.go`, `locales/`), View > Language | `i18n_test.go`: "IDs of the base language: none missing, none left over". Polish quality needs a native review (section 4) |
| P16 | Command/setting identifiers not translated | Done | `internal/ide/keymap.go` (ids such as `go.address`) | |
| P17 | CI detects missing/unused translation keys | Partial | `internal/i18n/i18n_test.go:68` | It is a `go test`, so it runs locally; CI is not active |

### 1.2 Architecture and technology stack

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| A1 | One process; VICE, compilers, clangd, Ultimate separate processes; a crash does not close the IDE | Done | `internal/vice`, `internal/toolchain`, `internal/lsp`, `internal/ultimate` | Crash isolation: fake-VICE tests (`PAGEZERO_FAKE_VICE`); not stress-tested on a real VICE kill (unverified). VICE start-up: the launch is repeated up to 3 times on fresh ports when a port is taken (`vice/portrace_test.go`); the monitor must answer with the launch nonce in `NetworkServerName` (`vice/session.go:330`, `foreign_test.go`), so a foreign VICE is never driven; VICE runs in the project folder or the user's home (`vice/config.go` `WorkDir`) |
| A2 | Core modules are separate Go packages tested without a GUI (`m6502`, `lang`, `gfx`, `vice`, `debuginfo`, `sid`) | Done | all present, 662 test files | |
| A3 | Go, version pinned in `go.mod`, one module, packages in `internal/` | Done | `go.mod`, 57 directories under `internal/` (`go list ./...` gives 90 packages with `cmd`, `tools` and `third_party`) | |
| A4 | Gio, draws only on events | Done | Gio 0.10.3 vendored in `third_party/gioui.org` with two patches (Wayland drag offers in `app/os_wayland.go`; macOS `Configure` scale in `app/os_macos.go`), see `third_party/gioui.org/PAGEZERO.md` | A vendored patched Gio needs both patches re-applied on upgrade; neither is reported upstream (decision (d)) |
| A5 | Own piece table + own editor widget | Done | `internal/editor/buffer/buffer.go:1` (piece table), `internal/editor/view` | |
| A6 | Hand-written incremental lexers per language, no tree-sitter | Done | `internal/lang/{asm,basic,clang,prog8,sbasic}/lexer.go`, `internal/syntax` | |
| A7 | LSP client for clangd (optional) | Done | `internal/lsp`; real: `PAGEZERO_CLANGD_TESTS` (`internal/lsp/clangd_*_test.go`) | clangd 21 only |
| A8 | Audio: miniaudio via cgo, ring buffer in C, system libs loaded at run time | Done | `third_party/miniaudio`, `internal/audio`; real: `PAGEZERO_AUDIO_TESTS` (`device_test.go`) | Real sound output on Windows/Linux never heard (3) |
| A9 | SID: reSIDfp via cgo behind a thin interface | Done | `third_party/libresidfp` 1.3.0, `internal/sid/chip_cgo.go`, `chip_nocgo.go` | Golden hashes equal on arm64 and amd64 (release.md) |
| A10 | VICE binary monitor over TCP 127.0.0.1 | Done | `internal/vice/binmon`; real: `internal/vice/real_*_test.go` | |
| A11 | TOML configuration, user + project, project cannot choose programs | Done | `internal/settings`, `internal/project` | |
| A12 | User scripts: gopher-lua, "later phase" | N/A | no Lua anywhere | Spec defers it; not in 1.0 scope |
| A13 | Tests: golden files, UI tests without a window, real-tool tests skipped when tools are missing | Done | 143 `TestReal*`/`TestVice*` functions across 85 files, all gated by env | Skipped tests are invisible in a normal run |
| A14 | Three platforms are a requirement (macOS/Windows/Linux, amd64+arm64) | Partial | `GOOS=windows go vet`; `tools/release` builds all; nativedrop per OS; `ide/trash_windows.go` | Only macOS arm64 was run by hand. Linux: tests in a container, X11 and Sway drop. Windows: cross-vet, installer built, never run (3) |
| A15 | CI builds and tests every commit on native runners of the three systems | Missing | `.github/workflows/ci.yml` exists | Not exercised: Actions minutes used up (owner rule). Contradicts the spec sentence until it is active again |
| A16 | Paths via `path/filepath`, CRLF, case-insensitive names, `x64sc.exe` on Windows | Done | `internal/project/paths.go:53`, `internal/vice/config.go` (program name from the machine profile `ViceBinary`) | Windows runtime unverified (not run) |
| A17 | Packages: `.zip` and installer on Windows | Done | `tools/release` (NSIS), `docs/release.md` | Built, never run on Windows |
| A18 | Signed and notarized `.dmg` on macOS | Missing | `docs/release.md:63`: ad-hoc signature, not notarized | Owner decision: no Apple ID, owner signs himself. Manual section 24 says so |
| A19 | AppImage, `.tar.gz`, `.deb` on Linux | Partial | `tools/release/linux/build.sh`, CHANGELOG (AppImage "smoke-tested in the container") | AppImage never run on a real desktop |
| A20 | Windows code signing | Missing | manual section 24 | Not in the spec text; listed in "not in this version" |

### 1.3 Text editor

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| E1 | Unlimited highlight decorations (no 8-slot limit) | Done | `internal/editor/view`, `internal/syntax` | |
| E2 | Multiple carets | Done | `internal/editor/view/cursor.go:126`; `multi_test.go` | |
| E3 | Column selection | Done | `internal/editor/view/cursor.go:564` | Test file not located by name; covered through `internal/editor` tests (unverified which) |
| E4 | Unlimited undo with grouping | Done | `internal/editor/buffer/undo.go` | |
| E5 | Find/replace with regex (RE2, linear), also across project files | Done | `internal/search`, `internal/ui/find.go`, `findfiles.go`; fuzz tests | `noregexp` package guards quadratic patterns |
| E6 | Block folding | Done | `internal/editor/fold/fold.go`, `view/fold.go`, session keeps folds (`ide/session.go:307`) | |
| E7 | Minimap | Done | `internal/editor/view/minimap.go`, View > Minimap | |
| E8 | 2x2 split view | Done | `internal/ide/layout.go`, `internal/ui/tabs.go` | Tabs can be dragged between groups since f5-gfx-ui |
| E9 | Tabs; session restored after restart | Done | `internal/ide/session.go:386` (`SaveSession`), `ui/shell_test.go`; `ide/shell_test.go` `TestSessionKeepsEveryTabField` | Every tab field survives validation (`Bin` used to be dropped); the first visible line and column of each text tab are saved (`maxSessionScroll`) |
| E10 | Gutter: line number | Done | `internal/gutter`, `internal/editor/view` | |
| E11 | Gutter: 6502 cycles (`4`, `4+`, `2+`) | Done | `internal/gutter` (3 files, 11 tests), `docs/zpasm.md` "Gutter" | zpasm sources only; KickAssembler, ca65 and DASM get address columns from the last build, no live cycles |
| E12 | Gutter: bytes, address from the listing | Done | same; `ide/linetable.go` for build maps | |
| E13 | Gutter: breakpoint dot, diamond when conditional | Done | `internal/ide/breakpoints.go:42` | Test: `internal/ui/debug_test.go` |
| E14 | Gutter: change marker relative to git | Done | `internal/gitdiff`, `ui/gitmarks.go` | Gap: a file not in HEAD shows no markers (not "all added") |
| E15 | Inlay: address under a label | Done | `internal/ide/inlay.go`, `ui/inlay.go`, `ui/inlay_test.go` | |
| E16 | Inlay: data block size, constant value | Done | same | |
| E17 | Inlay: colour name at `poke 53280,` | Done | `internal/langedit/hint.go:106` | |
| E18 | Inlay: BASIC short name (`score` to `SC`) | Done | `internal/lang/sbasic/names.go`, inlay | |
| E19 | Hover: opcode with modes and flags | Done | `internal/editor/view/hover.go`, `langedit/asm.go`, `m6502` | |
| E20 | Hover: number in hex/dec/bin with memory map | Done | `internal/addrref`, `internal/memdoc`, `ui/memdoc.go` | Tests: `ui/memdoc_test.go`, `memdoc_lang_test.go` |
| E21 | Hover: BASIC keyword with token | Done | `internal/lang/basic/describe.go`, `langedit/basic.go` | |
| E22 | Hover: PETSCII control code | Done | `internal/lang/basic/controlcodes.go` | |
| E23 | Go to definition (F12), references (Shift+F12) | Done | `ide/symrefs.go`, `ide/keymap.go:109` | Assembler, structured BASIC, C, Prog8 only (CHANGELOG) |
| E24 | File and project symbols (Ctrl+T) | Done | `internal/symidx`, `ide/symindex.go` | |
| E25 | Go to address (`$c000` to source line) | Done | `ide/gotoaddr.go`, `ui/gotoaddr.go`, `ide/addr.go:30` | |
| E26 | Go to BASIC line | Done | `go.basicLine` in `ide/keymap.go:546` | |
| E27 | Completion: instructions, directives, project labels | Done | `internal/langedit/asm.go` | |
| E28 | Completion: BASIC keywords and control codes (`{` in a string) | Done | `langedit/basic.go` | |
| E29 | Completion: I/O registers by name (`VIC_BORDER`) | Partial | `langedit/asm.go:314` `registerItems()` offers `VIC_EXTCOL`-style names in assembler | Not offered in BASIC, C or Prog8 (C goes through clangd/index). Spec example `VIC_BORDER` is not literally a generated name (`VIC_EXTCOL`) |
| E30 | Live diagnostics: squiggle, F8, Problems panel | Done | `internal/problems`, `ide/controller.go:1027`, `ui/assist*.go` | |
| E31 | Diagnostics: compiler errors + own checks (BASIC GOTO into void, name collisions, keyword in name) | Done | `internal/lang/basic/assist*.go`, `analyze.go` | See 1.5 |
| E32 | Built-in C64-style font as an option, own glyphs | Done | `internal/c64/pixfont`, View > Use C64-Style Font | Look needs the owner's eye (4) |
| E33 | Graphic PETSCII in strings shown as glyphs, entered via palette or CBM/Shift shortcuts | Done | `internal/ui/petscii.go`, `c64/petscii` | HANDOVER: "PETSCII glyph table is approximate". Real keyboard in C64 mode untested (4) |
| E34 | Formatting: auto-indent | Done | `internal/editor/view/view_test.go` (auto-indent) | |
| E35 | Assembler column alignment, structured BASIC formatter | Done | `internal/format`, Edit > Format Document | |
| E36 | Command palette (Ctrl+Shift+P), fully remappable shortcuts | Done | `ide/fuzzy.go`, `ui/palette.go`, `ide/keymap.go` | |
| E37 | VS Code / JetBrains presets | Done | `ide/keymap.go:33` | Preset key decisions pending (decision (b)) |
| E38 | (extra) Sideways scroll of long lines: swipe, Shift+wheel, drag past the edge, caret kept in view, gutter fixed, own offset per split view, offset kept in the session | Done | `internal/editor/view` (`widest`, `left`); `view/hscroll_test.go` (`TestHScrollSwipeAndShiftWheel`, `TestHScrollCaretFollows`, `TestHScrollDragPastEdge`, `TestHScrollIndependentViews`, `TestDragPastTopAndBottomScrolls`) | Soft wrap added after 1.1 (X23, `view/wrap.go`, `view/wrap_test.go`); the sideways scroll is off in a wrapped tab. The scroll range ends at the widest line seen so far (3.1) |

### 1.4 IDE window

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| W1 | Project explorer (Ctrl+B), draggable separator, folders first, case-insensitive, lazy expansion | Done | `internal/ui/explorer.go`, `ui/shell.go:274` | `ui/shell_test.go` |
| W2 | Hidden/output folders greyed or skipped | Done | `ui/explorer.go` | unverified in detail |
| W3 | Context menu: new file/folder, rename, delete to system trash, reveal | Done | `ide/files.go:193`, `ide/trash_unix.go`, `trash_windows.go`, `ide/reveal.go` | Windows trash (`SHFileOperationW`) never run |
| W4 | Refresh on focus and after build, no polling | Done | `internal/watch` | |
| W5 | Paths never leave the project folder | Done | `internal/project/paths.go` | Tests `internal/project` |
| W6 | Menu bar drawn by Gio, all nine menus, commands from the registry, greyed when unavailable | Done | `ui/menu.go`, `ide/commands.go` | Alt/F10 keyboard operation: `ui/shell_test.go` (synthetic events) |
| W7 | Native file and folder pickers; recent files and folders | Partial | recent: `ide/session.go:180`; pickers: `docs/notes/gio-menu-key.md` area | Pickers use OS dialogs; never exercised on Windows/Linux by hand (4) |
| W8 | Tabs: change marker, close button, middle click, Ctrl+Tab, save prompt | Done | `ui/tabs.go`, `tabsview.go`; `ui/shell_test.go` | |
| W9 | Graphics editors are tabs like files | Done | `internal/ui/gfxed`, `tab.bt`, `tab.dt` | |
| W10 | Same document in two groups (shared buffer, separate view) | Done | `ide/layout.go`, CHANGELOG | |
| W11 | Ctrl+P opens a project file by name (lazy index off the UI thread) | Done | `ide/quickopen.go` | |
| W12 | Session: tabs, active, split, bar width, expanded folders; missing files skipped | Done | `ide/session.go` | Also the scroll position of text tabs and every tab field |
| W13 | Keymaps: VS Code default, JetBrains preset, `keymap.toml` | Done | `ide/keymap.go:254` | |
| W15 | (extra) Graphics, disk image and hex tabs follow a rename or move of their file or parent folder, and close on delete | Done | `ide` `renamePath`, `closePath`; `ui/tabrename_test.go` (`TestRenameFollowedByEveryTabKind`, `TestDeleteClosesEveryTabKind`) | They used to keep the old path |
| W14 | (extra, HANDOVER/manual) Tab strip scrolls | Done | `internal/ui/tabs.go`; `ui/tabscroll_test.go` (`TestTabStripScrollsAndKeepsActiveInView`, `TestTabStripWheelAndArrows`, `TestTabStripNoScrollWhenTabsFit`) | Wheel or sideways swipe, arrows at both ends, the shown tab kept in view. There is no tab list dropdown, only the arrows (decision (e)) |

### 1.5 Vim mode

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| V1 | Option: setting or `:set vim`, full-fledged | Done | `internal/editor/vim` (30 files), `ui/vim.go` | Tests: engine, scale test, fuzz for key/ex parsers |
| V2 | Modes normal/insert/replace/visual/V-line/V-block/cmdline/operator-pending, shown in status bar and cursor shape | Done | `vim/exec.go`, `insert.go`, `visual.go`, `cmdline.go` | |
| V3 | Motions and text objects (`w b e W B E f t F T ; , % gg G { } H M L * #`, `iw aw i" a( it`), counts, operators `d c y > < = g~ gu gU`, `.` | Done | `vim/motion.go`, `textobj.go:19` | `=` semantics not verified (unverified) |
| V4 | Registers, `"+` clipboard, macros, marks, jumps | Done | `vim/register.go`, `marks.go` | |
| V5 | `/ ? n N`, `:s`, `:%s` flags `g c i`, `:g`/`:v`, linear regex | Done | `vim/subst.go`, `vsearch.go`, `internal/search/vim.go`; `scale_test.go` | RE2: no back-references, look-around (message names them) |
| V6 | Ex commands mapped to the IDE (`:w :q :e :sp :vs :bn :build :run :debug :renumber :dis`), every palette command as `:name` | Done | `vim/ex.go`, `ui/vim.go:322` | |
| V7 | C64 objects: `il al ib ]l [l gd K Ctrl-A/Ctrl-X` | Done | `vim/c64.go` | |
| V8 | `vim.toml` with `map/noremap/set`, leader; optional `.vimrc` subset | Done | `vim/config.go`, `mapping.go` | |
| V9 | Multiple carets from visual block, relative line numbers, `hjkl` in graphics editors and memory view | Partial | `ui/vim.go:666` (gfxhjkl option) | hjkl in the memory view needs a click on the dock first (HANDOVER) |
| V10 | Own implementation, no Neovim; key to buffer state test suite | Done | `vim/*_test.go` ("hundreds of cases") | |
| V11 | (implied) Same Ctrl keys as the IDE | Partial | `ide/keymap.go` `VimShift`, `VimShadowed` | On Windows/Linux Vim takes Ctrl+letter; Ctrl+G (Go to Line, `ide/keymap.go:146`) has no key in Vim mode (3) |
| V12 | (extra) `!` filters, `gq`, `gw`, `zf` (were listed as unsupported) | Done | `internal/editor/vim`: `filter.go`, `filterop.go`, `filter_unix.go`, `filter_windows.go`, `format.go`, `options.go` (`textwidth`); tests `filter_test.go`, `filterasync_test.go`, `format_test.go`, `fold_test.go` | `!` and `:{range}!cmd` run in the background with a time limit, capped and checked output, one undo step; `Esc` or `Ctrl-C` stops it. `gq`/`gw` format to `textwidth`; `zf zF zd zE :fold` make folds by hand. Vimscript expressions stay unsupported |

### 1.6 Languages and compilers

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| L1 | Every language has highlighting, diagnostics, one-key build, source-level debugging, 6502 preview | Partial | rows below | Holds for BASIC, `.sbas`, assembler, C, Prog8; not proven for Simons'/TSB (no real image, L6) |
| L2 | BASIC V2 `.bas`: own tokenizer identical to `petcat -w2` except ROM-order abbreviations | Done | `internal/lang/basic/tokenize.go:56`, `abbrev.go`; `parity_test.go`, `fuzz_test.go`; real: `real_abbrev_test.go` (VICE) | The petcat comparison fuzz skips ROM-order sources (`PAGEZERO_PETCAT_CASES`) |
| L3 | Detokenizer, renumber | Done | `detokenize.go:29`, `renumber.go`; `renumber_test.go` | |
| L4 | BASIC debugging: lines, variables, errors | Done | `internal/debugger/basic.go`, `basicvar.go`, `basicwatch.go`; real: `real_basicvar_test.go`, `real_basicvar_wedge_test.go` | |
| L5 | Structured BASIC `.sbas` to numbered V2, source line to BASIC line map | Done | `internal/lang/sbasic/compile.go`, `names.go`, `asm.go`; `internal/build/builtin/sbasic.go` | Each construct (if/else, do/loop, while, sub, const, include, asm, data/restore label) was not re-run one by one in this audit |
| L6 | Simons' BASIC, TSB (`.sbs`, `.tsb`, `#dialect`) | Partial | `internal/lang/basic/dialect*.go`, `docs/basic-dialects.md`; real tests `internal/vice/real_dialect_test.go`, `internal/debugger/real_dialect_test.go` need `PAGEZERO_SIMONS_IMAGE` / `PAGEZERO_TSB_IMAGE` | Tokenizer and help exist; running needs the user's extension image; never run against a real image (manual 25) |
| L7 | BASIC 3.5/7.0 as syntax only, `#dialect basic35/basic7`, load `$1001`/`$1C01` | Done | `lang/basic/machine*.go`; `project/project.go:520`; real: `real_machine_test.go` (xplus4, x128); `internal/machine` (`Plus4`, `C128`) | Not run on a C64, by design. `machine = "plus4"` or `"c128"` in a project gives its own message (use a `dialect`); nothing is run for them. A BASIC 3.5/7.0 address such as `53280` is no longer described as a C64 register |
| L8 | Assembler `.asm .s .a .tas`, zpasm (ACME and 64tass syntax) | Done | `internal/zpasm`; `parity_test.go` (golden bytes from real ACME and 64tass in `testdata/parity`); `ui/explorer.go:621` | Live comparison: real `internal/toolchain/parity_real_test.go` |
| L9 | External: ACME, 64tass, KickAssembler, ca65/ld65, DASM | Done | `internal/toolchain` (13 files); real: `PAGEZERO_REAL_TOOLS`, `PAGEZERO_KICKASS_JAR`, `PAGEZERO_DASM` | ACME, 64tass, ca65, KickAssembler 5.25 run for real. DASM tests exist but were never run (HANDOVER); DASM has a listing/symbol loader (`debuginfo.DASMListing`, `DASMSymbols`) |
| L10 | C: cc65, llvm-mos, oscar64 with line debugging; locals where provided | Done | `internal/build/c.go`, `internal/debuginfo`; real: `build/real_c_test.go`, `ide/real_debug_c*_test.go`, `real_locals*_test.go`, `real_oscar_locals_test.go` | macOS arm64 only. Not verified: Windows/Linux compiler builds, C++, register locals. cc65 nested-block locals absent (3) |
| L11 | Prog8 via prog8c to 64tass | Done | `internal/build/prog8.go`; real: `preview/real_prog8_test.go`, `ide/real_java_debug_test.go` (prog8c 12.3.5) | |
| L12 | Data: `.bin .prg .koa .spd .ctm .sid` in built-in editors | Partial | gfx editors for `.koa .spd .ctm .bin`, hex editor, `.prg` inspector | `.sid` has a player panel, no editor |
| L13 | Compiler detected from contents (`!to`, `.cpu`, `BasicUpstart2`, ca65) | Done | `lang/asm/lexer.go:94`, `addrref/scan.go:471`, `internal/toolchain` | |
| L14 | KickAssembler only in a trusted folder; cc65 check on save only trusted; others anywhere | Done | `internal/settings/trust.go`, `ui/trust.go`, `build/c.go`; tests `ui/trust_test.go`, `ui/lsp_trust_test.go`; real: `lsp/trust_test.go` | A project file cannot trust itself |
| L15 | zpasm: incremental per keypress, address/line map, macro expansion, illegal opcodes, `.prg`/`.bin`, VICE labels, debug file | Done | `internal/zpasm`, `internal/gutter`, `docs/zpasm.md` | Live cap 256 KB; zpasm peaks 14-15 MB per MB of sparse source |
| L16 | `.sbas` output pastes onto a real C64 | Done | build tests in `internal/build/builtin` | Real hardware not tried |

### 1.7 Assistants and runtime errors

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| M1 | BASIC assistant rules (collisions, keyword in name, FOR/NEXT, nesting, GOSUB/RETURN, flow, DIM, DEF FN, jumps, ranges, strings, overflow, READ vs DATA, type mismatch) with message, reason, quick fix | Done | `internal/lang/basic/assist.go`, `assist_check.go`, `assist_flow.go`, `lint.go`; `internal/ui/assist*.go`; quick fix Mod+. (`ide/keymap.go:114`) | Rule by rule coverage not counted in this audit (unverified per rule) |
| M2 | Works on dialects and on `.sbas` through its compiled listing | Done | `lang/sbasic/assist.go` | |
| M3 | BASIC run time errors via VICE checkpoint `$A437` (`$E38B` for dialects) and END/STOP, line from `$39/$3A`, variables | Done | `internal/debugger/points.go:117` (`basicErrorHook = 0xA437`), `debugger/basic.go:193`, `session.go:106`; real: `ide/real_basicrun_test.go` | |
| M4 | Error shown at its source line: red underline, translation, line variables, quick fix, "fix, then run again" | Done | `ui/assistrun.go:154`; `assistmsg.go`; `ui/errorhelp_test.go` | The help panel opens on a run time error unless `[debug] error_help = false` (default on; row "Help on run errors" in File > Settings) |
| M5 | `[debug] basic_error_stop`, `[debug] error_help` | Done | `settings/settings.go` | |
| M6 | Watch does not slow the program | Done | checkpoints only on error and END | Claim from docs: unverified by measurement |
| M7 | Machine code assistant: branch range, zp/absolute, 16-bit immediate, missing `#`, RO/ROM writes, `jsr` without `rts`, stack, labels, unreachable, IRQ handlers, self-modifying code, segments over BASIC/I/O/KERNAL, illegal opcodes; C: `volatile`, big locals, `int` counters | Done | `internal/lang/mcassist/asm_checks.go`, `asm_flow.go`, `asm_model.go`, `c.go`; real: `illegal_real_test.go` (`PAGEZERO_ASM_TOOLS`) | Rule by rule unverified |
| M8 | Run time errors of machine code: JAM, BRK, stack over/underflow, jump to unloaded memory, RTS/RTI, execution in I/O; `-jamaction 2`; once per place, max 16 | Done | `internal/debugger/machinewatch.go`, `vice/config.go:274`, `ide/machinerun.go`; real: `ide/real_machinerun_test.go`, `real_machinerun_c_test.go` | |

### 1.8 6502 preview

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| R1 | 6502 panel with cycles, bytes, two-way line sync | Done | `internal/preview` (85 tests), `ui/preview.go` | |
| R2 | Providers: C (cc65/llvm-mos/oscar64), Prog8, assembler, `.sbas`, BASIC token bytes, BASIC to 6502 (MOSpeed) | Done | `internal/preview`, `build/mospeed.go`; real: `preview/real_test.go` (`PAGEZERO_PREVIEW_TOOLS`), `real_prog8_test.go`, `mospeed_test.go` | C rows are the disassembly of the linked program limited to the file's functions, not the `-S` text the spec names |
| R3 | Selection sums | Done | `internal/preview` | |
| R4 | Raster budget (63/65 cycles, badlines) | Done | `internal/machine/machine.go` (`Timing`), `ui/preview.go` | Timing is part of the machine profile |
| R5 | Diff between versions or compilers | Done | `ui/preview_compare.go` | |
| R6 | Live compile with debounce, visible only, trusted folder or on demand | Done | `ui/preview.go:427`, `ui/trust.go` | Shares one assembly with the gutter when both ask for the same one (X14) |
| R7 | Click on an instruction sets a breakpoint at its address | Done | CHANGELOG; `ui/preview.go` | |
| R8 | Hover lights the source; row tooltip with cc65 runtime routine help | Done | `ui/preview_hover.go`, `ui/preview_runtime.go` | |
| R9 | C optimisation level per tab | Done | `ui/preview_opt.go` | |
| R10 | Own zpbc "later" | N/A | spec | MOSpeed chosen |

### 1.9 Graphics

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| G1 | One engine, real colour restrictions, conflicts in red | Done | `internal/gfx` (`paint.go`, `tools.go`), `ui/gfxed/rules.go` | |
| G2 | Standard text + `.petmate`, `.c`, `.bin`, asm/C/BASIC DATA | Done | `gfx/textscreen.go`, `gfxfile/petmate.go`, `csource.go` | |
| G3 | Multicolor text, ECM | Done | `ui/gfxed/render.go:187`; `gfxed/newkinds_test.go` | |
| G4 | Hires bitmap `.art/.hpi`, `.bin`, PNG | Done | `gfxfile/bitmaps.go:46`, `png.go` | |
| G5 | Multicolor bitmap: Koala, `.ocp`, PNG | Done | `gfxfile/bitmaps.go`; `ui/gfxed/files.go:60` | |
| G6 | FLI/AFLI `.fli .afl` + displayer | Done | `gfx/fli.go`, `gfxfile/fli.go`, `gfx/display/fli.go`; real: `gfx/display/real_test.go` | Real pictures: `PAGEZERO_GFX_SAMPLES` |
| G7 | IFLI/NUFLI `.ifl .nuf` + displayer, 50 Hz flicker preview | Partial | `gfx/nufli.go`, `gfxfile/nufli.go`, `gfx/display/nufli.go` | No real `.nuf` sample; NUFLI import is bitmap-then-place (3) |
| G8 | Charset 256 chars, `.bin`, `.64c`, source | Done | `gfx/charset.go`, `ui/gfxed/files.go:54` | |
| G9 | Tiles and maps: CharPad `.ctm`, `.bin` | Partial | `gfxfile/ctm.go`, `gfx/tilemap.go` | V1-7 only; V8/V9 rejected (`ctm.go:20`). Samples: `PAGEZERO_CTM_SAMPLES` |
| G10 | Sprites hires/MC, expansion, overlays, animations; `.spd`, `.bin`, source | Done | `gfx/sprite.go`, `gfxfile/spd.go`, `ui/gfxed/sprites.go` | |
| G11 | Tools: pencil, line, rect, ellipse, fill, select/copy/paste, shift with wrap, mirrors, rotations, swap, layers, undo | Done | `gfx/tools.go`, `canvas.go`; `gfx/tools_test.go` | A "raster" preview layer was not located (unverified) |
| G12 | PNG/GIF/JPG import: Pepto/Colodore/VICE, Floyd-Steinberg/Bayer/none, best background, before/after | Done | `gfx/convert`, `ui/gfx_import.go:64`, `gfxed/layout.go:151`, `convert/decode.go:19` | |
| G13 | In-source editing of `!byte`/C array/`DATA`, writes back preserving layout; `!binary`/`.incbin` | Done | `internal/gfx/source` | |
| G14 | Live editing into VICE memory | Done | `gfx/live`, `ui/gfxed/editor.go:364`; real: `ide/real_gfx_test.go` | |
| G15 | Sprite animations: timeline, ping-pong, speed, pointer table | Done | `gfxed/sprites.go:205`, `gfxed/pointers.go` | |
| G16 | Multiplexer preview, limit 8 | Done | `gfx/multiplex.go`, `gfxed/mux.go` | |
| G17 | Same asset in two groups | Done | `ui/gfx_views_test.go` | |
| G18 | Export with displayer as `.prg` | Done | `gfxed/export_prg.go`, `gfx/display`; real: `display/real_test.go` | |
| G19 | ROMs only from the user's VICE install | Done | `internal/vicerom`; CLAUDE.md rule | Repo not scanned for ROM bytes in this audit |
| G20 | (CHANGELOG) Hires FLI, FLI Designer 2 open/save; per-line AFLI/FLI/IFLI quantizer | Partial | `gfxfile/fli.go`, `gfx/convert/fli.go` | Hires FLI/FD2 import untested; FD2 checked only on a converted file (3) |

### 1.10 Music and SID

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| S1 | Native `.sid`: reSIDfp 6581/8580, PSID/RSID, subtunes, PAL/NTSC, model, mute, scope, registers, loop | Done | `internal/sid` (213 tests), `internal/sidplay`, `ui/sid_panel.go`, `sid_player.go`; real: `sid/vice_cross_test.go`, `vice_trace_test.go` | Real sound card on Windows/Linux never heard |
| S2 | File info; warning on overlap with code/graphics/VIC bank | Done | `internal/music/check.go`, `memmap` | |
| S3 | HVSC browser: local copy, search, STIL, Songlengths, no downloads | Done | `internal/hvsc`, `ui/sid_hvsc.go`; real: `hvsc/real_test.go` | |
| S4 | Music in project: memory map entry, include skipping header, raster template, sidreloc | Done | `internal/music` (`include.go`, `reloc.go`); real: `music/real_vice_test.go`, `real_tools_test.go` | Player code of 6 languages run in VICE |
| S5 | SFX editor with exports asm/C/BASIC | Done | `internal/sfx`, `ui/music_sfx.go`; `sfx/basic_test.go`, `engine_test.go` | |
| S6 | SID keyboard | Done | `ui/sid_kbd.go` | Real keyboards untested (4) |
| S7 | External trackers (GoatTracker 2, SID-Wizard, CheeseCutter), export after save, trusted folder only | Partial | `internal/music/tracker.go:36` | gt2reloc and ct2util run; the editors were never run; SID-Wizard has no command-line exporter |
| S8 | Music debugging: SID registers in stopped program, player time in raster lines | Done | `ide/sidregs.go`; real: `debugger/real_tune_test.go` | 15.98 raster lines measured |
| S9 | More than one SID: `sid_chips`, max 3 extra, address validation | Done | `ide/sidchips.go:9`, `vice/config.go:76`; real: `ide/real_sid_test.go`, `vice/sid_test.go` | |

### 1.11 VICE and debugger

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| D1 | F5/Ctrl+F5/Shift+F5; injection or `.d64` autostart; PAL/NTSC; warp | Done | `ide/controller.go:593`, `ide/debug.go`; real: `debugger/real_inject_test.go`, `ide/real_debug_test.go` | A `.prg` of a watched run or a debug session is injected into RAM (an 8 KB program took about 22 s to start from the emulated drive, now about 5 s); disk images and programs behind a BASIC extension loader still use the drive. The VICE program and `-model` come from the machine profile |
| D2 | Hot reload without reset, optional jump | Done | `ide/hotreload.go:186`; real: `ide/real_reload_test.go` | |
| D3 | Snapshots with a list in the project | Done | `internal/snapshot`, `ide/snapshot.go`; `ide/snapshot_test.go` | Real-VICE restore not located among the real tests (unverified) |
| D4 | Ultimate 64 / U2+ via REST, run only | Partial | `internal/ultimate` (21 tests) | Fake server only, never on a device; password in the macOS Keychain / Windows Credential Manager since X15 (plain text in the settings file on Linux) |
| D5 | Breakpoints on asm, C, Prog8, BASIC, `.sbas` lines | Done | `debugger/points.go`, `ide/breakpoints.go` | |
| D6 | Conditions, ignore count, logpoints | Done | `debugger/points.go`, `ide/session.go:25`; `debugger/misc_test.go` | |
| D7 | Watchpoints r/w/x on address, range, label, C global, BASIC variable | Done | `debugger/basicwatch.go`, `ide/watches.go`; real: `real_basicvar_test.go` | |
| D8 | Stop on BRK, IRQ/NMI, raster line, BASIC error, KIL/JAM | Done | `ide/cparams.go:90`, `debugger/run.go:302` | |
| D9 | Stepping: into/over/out/to cursor/BASIC line/source line/single frame | Done | `debugger/linestep.go`, `ide/keymap.go:67`; real: `ide/real_debug_c_test.go` | Inlined calls in optimized oscar64 cannot be stepped into |
| D10 | Registers and flags, editing | Done | `debugger/inspect.go`, `ui/dock*.go` | |
| D11 | Call stack from JSR return addresses | Done | `debugger/session_test.go`, dock | |
| D12 | Execution history with source | Done | `debugger/history.go`, `historymon.go`; real: `real_history_test.go` (`TestRealHistory`) | CPU history command needs VICE 3.10. The text monitor is half-closed and drained (`hangUp`), so VICE keeps serving the binary monitor; the per-hold text monitor sync (`syncText`) is gone |
| D13 | Disassembler from PC with data marking | Done | `ide/datamarks.go`, `m6502/disasm*.go` | |
| D14 | Memory: hex + PETSCII, edit, changes marked, write heat map, colour view | Partial | `ide/heatgfx.go`, `memread.go`, `memwrite.go`, `c64/memgfx` | Heat-map writes are sampled (3) |
| D15 | I/O registers by bit: VIC-II, SID, CIA 1/2, `$01` | Done | `internal/c64/io` | |
| D16 | Screen from memory at a stop | Done | `internal/c64/screen` | |
| D17 | Variables: C globals, BASIC variables, watch expressions | Done | `debugger/cvalue.go`, `c64/basicvars`, `ui/dock_watch.go` | |
| D18 | Cycle stopwatch; cycles per function in one click | Done | `ide/measure.go:13`, `debugger/measure.go` | |
| D19 | Profiler (VICE `prof`, sampling fallback) with heat map | Done | `internal/profiler`, `debugger/profile.go`; real: `real_profile_test.go` | |
| D20 | Raster timeline, 312/263 lines | Done | `ide/profile.go:106`; real: `real_profile_test.go` | |
| D21 | Live memory/screen preview (decided, off by default) | Done | `[debug] live_preview`; real: `vice/real_live_test.go` | |
| D22 | (extra) Breakpoints persist | Done | `ide/session.go:25` | HANDOVER still says "not saved": stale |

### 1.12 Project, build, media

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| B1 | `pagezero.toml`: targets, segments, link order, debug/release profiles | Done | `internal/project` (30 tests); manual 8.1-8.2 | |
| B2 | Project cannot name a program or an output outside the folder | Done | `project/paths.go`; `templates_test.go` `TestNoProgramsInTemplates` | |
| B3 | Visual memory map, banks, `$01`, collisions, drag changes the address in source | Done | `internal/memmap`, `ui/memmap*.go` | Reads at most 512 files of 4 MB |
| B4 | Incremental build with dependency graph; all errors in Problems | Done | `build/incr.go`, `deps.go`, `stamps.go` | |
| B5 | `.d64 .d71 .d81`: create, directory edit, import/export, BAM, 1581 partitions, REL | Done | `internal/disk`; fuzz; real: `disk/c1541_test.go` | |
| B6 | `.t64`, `.tap` read-only | Done | `internal/disk` | Turbo tape shows as unknown blocks |
| B7 | `.crt`: 8K, 16K, Ultimax, Magic Desk, EasyFlash banks, Ocean; templates | Done | `internal/cart/crt.go`; real: `templates/cart_vice_test.go`, `debugger/real_cart_test.go` | X12 done: `eapi` field, Dinamic, Fun Play, GMod2; other hardware types are still missing |
| B8 | Packers: exomizer sfx with start address, others from settings, sizes in status bar | Done | `build/pack.go`; real: `ide/real_exomizer_test.go` | |
| B9 | Templates: BASIC, sbas+asm, asm IRQ, C (3), Prog8, intro with music and logo | Done | `internal/templates`; `TestBuiltInTemplatesBuild`; real: `templates/real_test.go` (`TestRealTemplateCC65`, `Oscar64`, `LLVMMOS`, `Prog8`, `TestRealAllOtherTemplates`; `PAGEZERO_C_TOOLS`, `PAGEZERO_REAL_TOOLS`) | Built by real compilers in opt-in tests. Here `TestRealTemplateCC65` and `TestRealAllOtherTemplates` passed; the oscar64, llvm-mos and prog8c ones were skipped (not installed). `templates_test.go:150` keeps the structure check |
| B10 | File inspector: `.prg` info, detokenize/disassemble; `.d64` opens like a folder | Done | `internal/prginfo`, `ui/prginspect.go`, `ui/explorer_disk.go` | |
| B11 | Git gutter markers + Compare with HEAD | Done | `internal/gitdiff` | No scroll sync of the two views; a file not in HEAD has no markers |
| B12 | Git panel (status, stage, discard, diff, commit/amend, pull, push, branches, history, merge/rebase, tags, stash, submodules, hunks, clone), user's git and credentials only | Done | `internal/gitrepo` (35 tests, real git, bare remote, HTTP 401 server), `ui/gitpanel*.go` | Git for Windows, real GitHub, ssh, credential helpers not tried. Interactive rebase not done. Add/remove submodules, cherry-pick and revert done after 1.0 (X16, `f12-git`) |
| B13 | `.pzproj` zip, manifest with SHA-256, validated import | Done | `internal/pzpack` (13 tests, fuzz); `walk.go:19` | Ratio cap 500 above 8 MB |
| B14 | Portability check with quick fixes | Done | `internal/portable` | |
| B15 | Settings dialog: tool paths with Detect, VICE options, language | Partial | `ui/settings_dialog.go:123` | Common keys only; the rest edited in `settings.toml` (manual 24) |

### 1.13 Help and tools

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| H1 | F1 pages: BASIC keywords, opcodes (illegal too), directives of 5 assemblers, oscar64/Prog8 library, Simons/TSB, `* =` | Done | `internal/helpref` (`data/*.txt`); real: `helpref/real_test.go` assembles or compiles every example | Simons/TSB help unverified against real carts (3) |
| H2 | Insert example in the file's dialect | Done | `ui/helppanel.go` | |
| H3 | Every memory cell documented (per `$01`, register bits); context menu, F1, hover; notations, expressions, code names, symbols | Done | `internal/memdoc`, `internal/addrref`; `memdoc/data_test.go`, `ui/memdoc_test.go` | |
| H4 | KERNAL/BASIC routines, directives, libraries; own words, sources given | Done | `memdoc`, `helpref`; `THIRD_PARTY_NOTICES.md` | Licence wording of the texts not reviewed (unverified) |
| H5 | Hint strip, `[guide] enabled`, no timers | Done | `internal/guide`, `ui/guide.go` | |
| H6 | Interactive tutorials (BASIC and assembler), self-checked goals | Done | `internal/tutorial`, `ui/tutorial.go`; real: `ui/real_tutorial_test.go` | |
| H7 | Table generator | Done | `internal/tools`, `ui/tooldlg.go` | |
| H8 | Raster bar and colour designer | Done | `internal/tools` | |
| H9 | Scroll text and font editor, text to PETSCII/screen code | Done | `ui/toolscroll.go`, `internal/tools` | The font editor is the charset editor |
| H10 | Programmer's calculator | Done | `internal/tools` | |
| H11 | Hex editor with graphics preview | Done | `ui/binview.go`, `binpane.go` | Over 8 MB read-only |
| H12 | `.prg` disassembler with marking, export to source | Done | `internal/tools`; real: `tools/real_test.go` (ACME, 64tass, ca65 re-assemble) | KickAssembler and DASM variants never run |
| H13 | 6502 performance lint | Done | `tools/lint.go:61`, `ui/toollint.go`; real: `tools/real_lint_test.go` | Non-zpasm path tested with a zpasm-made map only |

### 1.14 Carry-over, roadmap, open questions

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| C1 | Plugin tests become a conformance corpus | Done | `docs/parity.md` (387 tests, 0 missing), `parity_test.go` files | Parity table not re-checked row by row |
| C2 | Lessons: no quadratic regex, validated external input, Windows paths and CRLF, no ROM in repo, `-sounddev dummy` | Done | `internal/noregexp`, fuzz tests, `vice/config.go` | |
| C3 | Roadmap F0-F4 done, gate: release 1.0 | Partial | CHANGELOG `[1.0.0] - unreleased` | Budget gate not in CI (A15); 1.0.0 not published |
| C4 | Licence GPL-3.0-or-later | Done | `LICENSE`, `third_party/README.md` | |
| C5 | Name check (GitHub module path, trademarks, domains) | Missing | spec `[ ]` | Owner (4) |
| C6 | Java optional only | Done | settings | |
| C7 | Machine profile for C128/VIC-20/Plus/4 later | Partial | `internal/machine/machine.go` (`C64`, `Plus4`, `C128`), imported by 17 packages (`vice`, `build`, `debugger`, `ide`, `project`, `settings`, `memdoc`, `memmap`, `lang/basic`, `ui`, ...); `machine_test.go` | Package 15 is in: the profile owns the VICE program and `-model`, BASIC facts, I/O registers, the hover memory map, graphics modes and timing. The C64 is the only runnable target; Plus/4 and C128 are syntax-only. VIC-20 has no profile although the spec names `xvic` (decision (c)). Since 2026-12-08 (`f12-vic20`) the VIC-20 is a second runnable target (`internal/machine/vic20.go`, `internal/vic20`) |

### 1.15 Audit-time opt-in run

Run on macOS arm64 with Homebrew VICE (`x64sc`, `xplus4`, `x128`, `xvic`),
ACME, 64tass, cc65, Java and clangd; no KickAssembler jar, DASM, oscar64,
llvm-mos, prog8c or MOSpeed configured, so those real tests were skipped.

| Command | Result |
| --- | --- |
| `PAGEZERO_VICE_TESTS=1 PAGEZERO_REAL_TOOLS=1 PAGEZERO_ASM_TOOLS=1 PAGEZERO_C_TOOLS=1 go test -p 1 ./internal/vice/ ./internal/toolchain ./internal/helpref ./internal/tools` | all `ok` (vice 49 s) |
| `PAGEZERO_VICE_TESTS=1 go test ./internal/debugger -run 'Real(Inject\|History\|Profile\|Basicvar)'` | `ok` (63 s) |
| `PAGEZERO_VICE_TESTS=1 go test ./internal/lang/basic -run Abbrev` | `ok` (52 s) |
| `PAGEZERO_C_TOOLS=1 PAGEZERO_REAL_TOOLS=1 go test ./internal/templates -run 'TestRealTemplate\|TestRealAll'` (second pass, `release-1.0` head) | `ok`: cc65 and all other templates built; oscar64, llvm-mos and prog8c skipped |
| `PAGEZERO_VICE_TESTS=1 go test ./internal/lang/basic` (whole package) | **did not finish**: `TestRealVICEMachineWords/plus4` was still running after 63 s and hit the 150 s timeout (VICE `xplus4` from Homebrew; it has a 60 s start timeout). Not investigated: may be this environment (no display, ROM path) and not the product. A real-VICE test that waits a full minute instead of failing fast is worth a look |

## 2. Budgets

Budgets are in `tools/bench/budgets.toml` (the bench fails when a measured
value is over its budget). Run:
`go run ./tools/bench -bin <stripped build of ./cmd/pagezero> [-packages <dir>]`.
Rule: the bench is measured on a quiet machine, locally; CI is not used.

### 2.1 Measured on `release-1.0`

macOS arm64, `2fc9710`, the machine was not fully quiet (load about 4-6).
Packages come from the `f5-bench` branch run.

| Measure | Budget | Measured | Pass | Note |
| --- | --- | --- | --- | --- |
| Binary (stripped, one architecture slice) | 25 MiB | 23.81-23.95 MiB | yes | The bench measures in MiB; the arm64 slice is 23.95 MiB stripped. The universal macOS binary holds two slices. Margin about 1 MiB |
| Cold start to first frame (median) | 300 ms | 269-278 ms | yes, thin | Single runs reach about 300 ms; one full run on a loaded machine gave 301.7 ms |
| RAM, no project (macOS lifetime peak) | 70 MB (60 MB until 2026-12-07) | 58.75-60.38 MB | yes | Bimodal: one Metal drawable about 49-53 MB, two drawables about 59-60.4 MB. The `f5-bench` branch alone gave 59.8. Budget raised by the owner, decision (a) |
| RAM, 50-file project | 120 MB | 92-106 MB | yes | |
| Idle CPU | 0.5 % | 0.02 % (0.44 % under load) | yes | |
| Idle frames per second | 0.5 fps | 0 (one run 1.30 under load) | yes, quiet | The 1.30 run was under load |
| Open 1 MB file and colour it | 100 ms | 4.25-4.58 ms | yes | |
| Key latency p99 (own work, no window) | 8 ms | 0.51-1.00 ms | yes | |
| Package: dmg | 25 MB | 18.7 MB | yes | |
| Package: zips | 25 MB | 8.5-9.5 MB | yes | |
| Package: setup.exe | 25 MB | 5.9-6.9 MB | yes | |
| Package: tar.gz | 25 MB | 8.1-9.0 MB | yes | |
| Package: deb | 25 MB | 5.9-6.9 MB | yes | |
| Package: AppImage | 25 MB | 8.3 and 9.15 MB | yes | Two architectures |

**Cold start has a thin margin.** The cold start median is 22-31 ms under
its budget. The no-project RAM peak touched the old 60 MB line in the
two-drawable mode; with the 70 MB budget (decision (a)) it has about 10 MB of
room. The runs above were made on a machine that was not quiet, so the cold
start must be measured again on a quiet machine, from the final packages,
before the release. The other measures have room.

Per-runner overrides in `budgets.toml`: `linux-amd64` and `linux-arm64`
`ram_no_project_mb = 100` (software GL, about 70 MB extra); `macos-amd64`
`startup_ms = 600`, `key_p99_ms = 20`, `idle_cpu_percent = 1.0`. These are
for CI runners that are not in use now.

## 3. Known limits and open points

Sources: HANDOVER "Known problems", manual sections 24 and 25, CHANGELOG,
code comments. The code has no TODO/FIXME comments. Items fixed since the
draft are gone (K1 the help panel on every error, K14 merged into K13, the
BASIC-profile refactor, K21 the stale i18n `T`/`TF` comments); ids keep
their old numbers.

### 3.1 Points given by the owner (all confirmed against the code or docs)

| # | Point | Where it shows | Impact / note |
| --- | --- | --- | --- |
| K2 | Vim mode takes Ctrl+letter on Windows and Linux; Ctrl+G (Go to Line) has no key in Vim mode there | `ide/keymap.go` `VimShift`, `VimShadowed`; manual lists the shadowed keys; HANDOVER "Open points" | DONE (f12-vimkeys): Alt+letter for the shadowed commands (`Keymap.VimAlt`) and `ide_keys` in `vim.toml`. Needs real Windows/Linux keyboards (4) |
| K3 | Power-on RAM pattern follows VICE (x64sc) | `internal/sid/c64.go:164` | The code comment is right: runs of 4 bytes of `$FF`/`$00` as VICE x64sc leaves them at power-on (the earlier draft said libsidplayfp; only the reset path is "as in libsidplayfp and vsid"). VICE's random bit flips are not modelled |
| K4 | PSID without user ROMs uses a stand-in KERNAL | `internal/sid/c64.go:9`, `sid/engine.go:53,195` | IRQ chain stub only; tunes that call real KERNAL routines may differ. No ROM data in the repo (rule) |
| K5 | `.pzproj` zip ratio cap is 500 | `internal/pzpack/walk.go:19-22` (`MaxRatio = 500`, applies from `RatioFloor` 8 MB) | A legitimate, very compressible file above 8 MB can be refused |
| K6 | CR/LF in names are rejected | `internal/project/paths.go:53` (control characters `< 0x20`), `pzpack/pack.go:79` | Matches the safety rule; a rare legal file name on Linux cannot be used |
| K7 | Simons'/TSB help unverified against real cartridges | `helpref/data/simons.txt`, `tsb.txt`; manual 7.4 | Pages written from documentation; no `PAGEZERO_SIMONS_IMAGE`/`PAGEZERO_TSB_IMAGE` ever set |
| K8 | CharPad Pro V8/V9 rejected (format undocumented) | `internal/gfx/gfxfile/ctm.go:20` | Only V1-7 load. X18 looked for an authoritative layout: none obtained (site returned 403), so V8/V9 stay rejected; `TestCTMSamples` logs such files in a sample folder |
| K9 | Heat-map writes are sampled (DONE for a chosen range by X8: the opt-in "Exact writes" count) | `internal/ide/heatgfx.go` (`heatSample`), `internal/ide/writecount.go`, `internal/debugger/writecount.go`, CHANGELOG "Heat map tab" | Reads and writes still come from sampled CPU history by default; exact executes from `prof`; RAM diffs between polls (about 4 % emulation cost). The exact write layer counts every store to one range of at most 64 bytes with non-stopping VICE watchpoints; reads stay sampled |
| K10 | cc65 nested-block locals absent from its debug info | `docs/c-compilers.md` "cc65 stack locals"; manual 1686 | Locals of nested blocks cannot be watched |
| K11 | NUFLI has no real `.nuf` samples | `gfx/gfxfile/nufli.go`; `PAGEZERO_GFX_SAMPLES` | Reader and writer tested with synthetic data only. X18 added the harness (`TestFLISamples`, `TestRealSamples`: read, write back, show in VICE); still needs real files |
| K12 | NUFLI import is bitmap-then-place (fixed in X18) | `gfx/convert/nufli.go`, `gfx/nufli_build.go` | Now a per-line quantizer (ink/paper per 8x2 cell, underlay sprite colour per line pair, bug-cell colours); tested against the old path with lower error. Over the bug cells a few pixels can miss their colour (reported) |
| K13 | Hires FLI / FLI Designer 2 import untested | `gfxfile/fli.go`, CHANGELOG | FLI Designer 2 was checked only on a converted file. X18: the sample harness covers these files too; still needs real files |
| K15 | No-project RAM is bimodal | `internal/ui/metallayer_darwin.go`; `docs/notes/macos-drawables-ram.md`; 2.1 | One drawable about 49-53 MB, two drawables about 59-60.4 MB (the `f5-bench` branch alone: 59.8). The budget is 70 MB since decision (a); the old 60 MB had no margin |
| K16 | Cold start has no margin on a loaded machine | bench; 2.1 | Median 269-278 ms, single runs about 300 ms, one full run 301.7 ms under load. Re-measure on a quiet machine |
| K20 | Second vendored Gio patch: macOS `Configure` scale | `third_party/gioui.org/app/os_macos.go`, `pagezero-macos-scale.patch`, `docs/notes/gio-macos-configure-scale.md` | The window was sized with `NSScreen.mainScreen` (the key window's screen), so a title change with another display as main doubled the window width (drawables 2 x 24.9 MB instead of 2 x 9 MB, about 38 MB). Re-apply on a Gio upgrade; not reported upstream (decision (d)) |
| K22 | A 1 MB single-line file lays out the whole line on every frame (about 7 ms) | `internal/editor/view`; `TestFrameOfOneLongLineIsBounded` | Only the visible columns are shaped (CHANGELOG), but the layout still walks the line. Inside the 8 ms key budget, not in the 100 ms open budget |
| K23 | Sideways scroll ends at the widest line seen so far | manual (editing section); `view/hscroll_test.go` | The lines on screen and the caret's line are measured; scroll down to bring a wider line into range |
| K17 | Wayland drop tested only on Sway | `ui/nativedrop_wayland.go`, `docs/notes/gio-drag-drop.md`; patched Gio in `third_party/gioui.org` (first patch) | GNOME (Mutter) and KDE (KWin) untested |
| K18 | AppImage not tried on a real desktop | `tools/release/linux/build.sh`; release.md | Smoke-tested in a container only |
| K19 | VIC-20 has no machine profile | `internal/machine` (`C64`, `Plus4`, `C128`) | The spec names `xvic`. Plus/4 and C128 are syntax-only: nothing is run for them. Decision (c). Closed 2026-12-08 for the VIC-20 (`f12-vic20`); Plus/4 and C128 later |

### 3.2 Other limits (from HANDOVER, manual 24 and 25, CHANGELOG)

| # | Limit | Source |
| --- | --- | --- |
| O1 | Windows and Linux: built and cross-checked only; program, installer, audio output never run on a real desktop. macOS arm64 is the only platform run by hand | manual 25, release.md |
| O2 | Real keyboard and mouse input never tried: all UI tests send synthetic Gio events (shortcuts the OS keeps, IME, touchpad gestures untested) | manual 25 |
| O3 | Not notarized (macOS), not code signed (Windows); builds are ad-hoc signed | release.md:63, manual 24 |
| O4 | Ultimate 64 / U2+ run target checked against a fake server only; the password is plain text in the settings file on Linux only (X15) | HANDOVER, `docs/ultimate.md` |
| O5 | Simons' BASIC / TSB programs never run from a real extension image | manual 25 |
| O6 | GoatTracker and CheeseCutter editors never run; SID-Wizard has no command-line exporter | HANDOVER, `docs/music.md` |
| O7 | KickAssembler/DASM disassembly export tests exist but never ran (tools were not installed). DASM has a debuginfo loader (`internal/debuginfo/dasm.go`, wired in `internal/build/debug.go`; a real-tool test is gated by `PAGEZERO_DASM`) | HANDOVER |
| O8 | oscar64 and llvm-mos tested on macOS arm64 only; not their Windows/Linux builds, C++ sources, register-kept locals; inlined calls cannot be stepped into | HANDOVER, manual 25 |
| O9 | KickAssembler warnings and Windows path shapes unverified | HANDOVER |
| O10 | Git panel: not tried with real GitHub/ssh, credential helpers, Git for Windows; no interactive rebase (add/remove submodule, cherry-pick, revert done: X16) | manual 24 and 25 |
| O12 | Debugger: live preview off by default; CPU history needs VICE 3.10 (older: sampling fallback) | CHANGELOG, `docs/profiler.md` |
| O13 | Disk: no turbo tape decoding; tapes and partitions are read only (partition writes only for 1581 in the disk library); padding of tape sequential files not trimmed | manual 24, HANDOVER |
| O14 | Cartridges: X12 done (EAPI by `eapi`, plus Dinamic, Fun Play, GMod2); other hardware types are still missing; a debugged cartridge starts by a reset after the points are set | HANDOVER, `docs/cartridges.md` |
| O15 | Editor shell: no tab list dropdown (arrows only); the minimap tick in the View menu is not visible in screenshots | HANDOVER, manual 24 |
| O16 | Double assembly while editing when both the gutter and the 6502 panel are on (each service has its own debounce); both capped at 256 KB. **Done (X14, branch `f12-sharedasm`):** they share one assembly through `internal/asmshare` when they ask for the same one | HANDOVER |
| O17 | zpasm memory: 14-15 MB per MB of sparse source, about 40 MB per MB of dense source | HANDOVER |
| O18 | Memory map reads sources only from the project and open buffers within 512 files of 4 MB | HANDOVER |
| O19 | Compare with HEAD: no scroll sync; a file not in HEAD shows no markers | HANDOVER |
| O20 | Vim: no Vimscript expressions; RE2 has no back-references or look-around; hjkl in the memory view needs a click on the dock first | HANDOVER, `search/vim.go` |
| O21 | Settings dialog covers the common keys only | manual 24 |
| O22 | Machines: the C64 and (since 2026-12-08, `release-1.2`) the VIC-20 run. Plus/4 and C128 have syntax profiles only (BASIC 3.5/7.0) | manual 24, spec, `internal/machine` |
| O23 | No accessibility semantics in any panel (keyboard only). Done in `release-1.2` (X19): roles and names exist; Gio hands them to the OS only on Android, so no desktop screen reader reads them | HANDOVER, manual 20.1 |
| O24 | Timing-sensitive tests fail on a loaded machine (`TestKeyLatency1MB`, `TestAssembleSpeed`, `TestManyLinesAreLinear`, `TestOscar64DebugPathological`, `TestAsmInfoKeyPath`) | HANDOVER |
| O25 | Gio macOS: invalid cgo Handle panic with no active display, worked around by `WaitForDisplay`; a race remains; not filed upstream | HANDOVER, `docs/notes/gio-macos-handle-panic.md` |
| O26 | Vendored Gio (`third_party/gioui.org`, v0.10.3) carries five patches (Wayland drag offers, macOS `Configure` scale, macOS key repeat, no redraw on a screen change, editor accessibility label) to re-apply on every Gio upgrade | `third_party/gioui.org/PAGEZERO.md` |
| O27 | Real-window visual checks of the debugger and graphics editors were never done by hand | HANDOVER |
| O28 | The PETSCII glyph table is approximate | HANDOVER |
| O29 | Docs are partly stale: the top of HANDOVER (dated 2026-12-05) still names `f4-integration3` as the newest branch. **Done (X21, branch `f12-docs`, 2026-12-08):** HANDOVER was regenerated for `release-1.2` and the README, manual and spec were swept | this audit |
| O30 | The spec says "CI builds and tests every commit on native runners"; `.github/workflows/ci.yml` still triggers on push but Actions minutes are used up, so there is no CI evidence | CLAUDE.md, `.github/workflows/ci.yml` |

## 4. Owner manual checks

Nothing below can be settled by tests; each needs a person at a real machine.

- [ ] Real keyboard in C64 keyboard mode (Ctrl+1..8 colours, Alt and Alt+Shift graphics, palette) on macOS, Windows and Linux.
- [ ] Pixel font look (`View > Use C64-Style Font`), PETSCII glyph table ("approximate").
- [ ] Real Windows run: start, installer, uninstall, `x64sc.exe` detection, file dialogs, trash, sound output, DPI.
- [ ] Real Linux run (X11 and Wayland: GNOME, KDE), AppImage, deb, sound output.
- [ ] Name and trademark check: GitHub module path, trademarks, domains (spec "Open questions").
- [ ] Native review of about 100 Polish messages (UI, BASIC/assembler assistants, help).
- [ ] Finder `.sid` drop on macOS; Explorer drop on Windows (with a project open the tune appears under Music).
- [ ] Vim Ctrl+Shift letters on real Windows and Linux (Ctrl+Shift+C/V/W and the shadowed keys in the manual); Ctrl+G has no key in Vim mode there.
- [ ] Editor tab strip: wheel, arrows and Ctrl+Tab with many tabs on a real mouse and trackpad; sideways scroll and drag past the edge in a real window.
- [ ] Key decisions (0.2 (b)): VS Code preset Go to Address = Ctrl+Shift+Y; macOS Git panel = Ctrl+Shift+G (Cmd+Shift+G stays Find Previous); opening a `.prg` shows the inspector.
- [ ] Fresh budget bench on a quiet machine, then `go run ./tools/bench -packages` on the final packages: cold start (269-278 ms of 300) has a thin margin; no-project RAM was 58.75-60.38 MB, now against 70 MB (2.1).
- [ ] macOS Gatekeeper steps for the unsigned build (right-click Open or `xattr`) and a note in the release text.
- [ ] A hand pass over the debugger and graphics editors in a real window.
- [ ] Optional if hardware is at hand: Ultimate 64 / U2+ run, a real Simons' BASIC or TSB image, GoatTracker and CheeseCutter editors.

## 5. Proposals after 1.0

Cost: S = days, M = 1-2 weeks, L = more. Value is for a C64 programmer using
the IDE every day. Every proposal keeps the project rules (no programs named
by projects, 127.0.0.1 only, linear scanners, budgets). Rows are in rank
order; the ids are kept from the draft, and X4 and X5 are gone because the
C and Prog8 templates are now built by real compilers and `[debug] error_help`
exists. X22 and X23 are new.

| Rank | # | Proposal | Value | Cost | Risk |
| --- | --- | --- | --- | --- | --- |
| 1 | X1 | **Done (`tools/verify`):** One local `tools/verify` command that runs gofmt, vet (host and windows), tests, race, bench and prints how many opt-in real tests were skipped and why | High: replaces the missing CI, makes the "run for real" gaps visible in one line | S | Low |
| 2 | X2 | Release-time CI only: a workflow dispatched by hand or by a tag that builds the three systems (no push trigger) | High: first evidence of Windows/Linux runtime; spec asks for native runners | S | Low-Medium: Actions minutes, secrets |
| 3 | X3 | Smoke harness for Windows and Linux (scripted: start the binary, open a project, build a template, quit; capture the window title and exit code) run in a VM or a runner | High: closes O1 and K18 | M | Medium: flaky display setup |
| 4 | X9 | Trim memory: lazy decode of graphics editors and syntax caches, and a smaller default window or less system-framework heap ; gives back room under the 70 MB no-project budget (K15, decision (a)) | Medium: the budget was raised to 70 MB, so this is margin, not a fix | M | Medium: touches many editors |
| 5 | X10 | Cold-start work: measure start phases, move non-essential setup after the first frame, report the numbers in the bench output (K16) | Medium-High: median 269-278 ms of 300 | M | Low |
| 6 | X22 | **Done (`f12-size`; `release-1.2` stripped arm64 binary is 21.78 MiB on 2026-12-08):** Binary size reduction: the arm64 slice is 23.95 MiB of 25; find what the size is made of (symbol sizes, embedded help and locale data, cgo SID and audio), drop or compress what is not needed | Medium: margin is about 1 MiB and every feature adds to it | M | Low-Medium |
| 7 | X20 | Notarization and Windows signing pipeline as a documented script once the owner has the certificates | High for adoption | S | Low (owner buys the certificates) |
| 8 | X7 | **Done (`internal/asmtest`, manual 10.1):** 6502 unit-test runner: run an asm routine in `internal/m6502` with inputs from the source, report registers, memory and cycles in the Problems/test panel (the spec's phase 4 idea) | High: unique for a C64 IDE, reuses the SID core and zpasm; no VICE needed | M | Medium: cycle accuracy outside the CPU core |
| 9 | X23 | **Done:** Word wrap (soft wrap) for the editor, a toggle with an own key, for prose, comments and BASIC REM; the sideways scroll stays for code (done after 1.1: `View > Word Wrap`) | Medium: long lines are common in BASIC and notes; today there is no wrapping | M | Medium: wrapped lines touch hit testing, folds, the gutter, the minimap and the sideways scroll (`widest`), and the 8 ms key budget |
| 10 | X6 | Vim: let the user choose which Ctrl keys Vim passes to the IDE (`vim.toml`), and give Go to Line a key (K2) | Medium | S | Low (DONE, f12-vimkeys) |
| 11 | X21 | **Done (`f12-docs`, 2026-12-08):** Docs hygiene: regenerate `HANDOVER.md` from the current branch state and remove stale statements (O29) | Medium: next maintainer | S | Low |
| 12 | X8 | DONE (branch `f12-heatmap`): Exact write heat map: count writes through VICE watchpoints for a chosen range instead of sampling | Medium: makes the heat map trustworthy (K9) | M | Medium: slows emulation |
| 13 | X18 | CharPad Pro V8/V9 and NUFLI Editor sample files, once their formats are documented or samples are supplied; a fixture set with real files; per-line NUFLI import instead of bitmap-then-place | Medium: closes K8, K11-K13 | S-M | Low. Done: per-line NUFLI import (K12), sample harness for NUFLI, FLI and `.ctm` (`PAGEZERO_GFX_SAMPLES`, HANDOVER). Open: V8/V9 (no documented layout found; the Subchrist site answered 403 to a plain request and nothing was guessed), real `.nuf`/`.fli` samples |
| 14 | X13 | Per-assembler debug loaders for DASM and live gutter for KickAssembler/ca65 from their listings | Medium: removes the "no columns" gap for three assemblers | M | Medium. Done: the DASM, KickAssembler and ld65 loaders exist and feed the gutter addresses of the last build (CRLF and Windows path tests added). Live columns for edited buffers declined by the owner on 2026-12-08: columns appear after a build |
| 15 | X14 | Share one assembly result between the gutter and the 6502 panel (O16). **Done (branch `f12-sharedasm`):** `internal/asmshare` records every source read of an assembly and gives the result to the other user only when its options match and its own sources give the same answer to each read, so another entry, defines, dialect or buffer version never gets it | Low-Medium: halves work while typing | S-M | Medium: the earlier attempt was judged unsafe |
| 16 | X15 | Ultimate: store the password in the OS keychain, test on a real device, add a "reset and run" check. **Done in `f12-ultimate` except the real device**: macOS Keychain and Windows Credential Manager (`internal/secret`, one-time migration out of the settings file; Linux keeps the file, no D-Bus client), `ultimate.check` command (fake server only). The hardware test is still open. | Medium for real-hardware users | S-M | Low |
| 17 | X11 | VIC-20 profile (`xvic`) and, later, running Plus/4 and C128: memory model, I/O registers and help on top of the existing syntax profiles | Medium: spec says "eventually yes" | L | High: memory data, VICE differences, budgets. VIC-20 part done 2026-12-08 (branch `f12-vic20`, decision (c)); Plus/4 and C128 later |
| 18 | X12 | **Done (f12-cart)**: EasyFlash EAPI (`eapi` field, checked, at `$B800` of bank 0) and the types Dinamic, Fun Play, GMod2 | Low-Medium for cart authors | M | Medium |
| 19 | X16 | Git panel: cherry-pick, revert, add/remove submodule (DONE in `f12-git`) | Low-Medium | S | Low |
| 20 | X19 | ~~Accessibility semantics (roles and labels) in the main panels~~ **Done in `f12-a11y`**: roles, names and state in menus, tabs, tree, find bar, dialogs, dock tabs, panels, status bar and editor (`internal/ui/semantics.go`, test `semantics_test.go`). Gio reaches the OS only on Android, so no desktop screen reader reads them yet (manual 20.1) | Medium: reach | L | Medium: Gio support |
| 21 | X17 | Lua user scripts (gopher-lua sandbox, spec "later phase"): commands and tools, no program execution. **Done** on branch `f12-lua` (2026-12-08): `internal/scripts`, `internal/ui/scripts.go`, manual 14c; +0.80 MiB stripped binary (24.77 MiB) | Medium: extensibility | L | Medium: sandbox surface |

## Podsumowanie (PL)

Stan 1.0 (commit `2fc9710`, gałąź `release-1.0`): z 222 wymagań 195 jest zrobionych, 21 częściowo, 4 brakuje, 2 nie dotyczą 1.0.
Kod się buduje, a `go test ./...` przechodzi we wszystkich 86 pakietach (macOS arm64). Od pierwszego szkicu doszły: przewijanie kart i
długich linii, Vim `!` `gq` `gw` `zf`, szablony C i Prog8 budowane prawdziwymi kompilatorami, profil maszyny, szybszy start VICE.

Czego brakuje: nie brakuje funkcji, tylko dowodów. Windows i Linux nigdy nie były uruchomione na prawdziwym pulpicie, prawdziwa klawiatura
i mysz nie były sprawdzone, CI nie działa (minuty Actions), nie ma notaryzacji macOS ani podpisu Windows, a nazwa nie ma sprawdzonych
znaków towarowych. Brak próbek: NUFLI, Hires FLI, Simons' BASIC/TSB, Ultimate 64, GoatTracker i CheeseCutter.

Budżety (macOS arm64, maszyna nie była cicha): binarka 23,8-23,95 MiB z 25, start 269-278 ms z 300, RAM bez projektu 58,75-60,38 MB
z 70 (do 2026-12-07 budżet wynosił 60), RAM z 50 plikami 92-106 MB z 120, idle CPU 0,02 %, pakiety 6-19 MB z 25. Start ma cienki
margines i trzeba go zmierzyć jeszcze raz na cichej maszynie przed wydaniem.

Decyzja (a) z sekcji 0.2 zapadła 2026-12-07: budżet RAM bez projektu to 70 MB, bez wycieków pamięci (testy soak).
Do Twojej decyzji (sekcja 0.2): (b) skróty z integracji: Go to Address = Ctrl+Shift+Y, Git na macOS = Ctrl+Shift+G, `.prg` otwiera
inspektor; (c) profil VIC-20 (zdecydowane 2026-12-08: VIC-20 teraz, gałąź `f12-vic20`; Plus/4 i C128 później); (d) zgłosić dwie łatki Gio do upstreamu czy nie; (e) lista kart (dropdown).

Do sprawdzenia ręcznie (sekcja 4): klawiatura w trybie C64, wygląd czcionki, uruchomienie na Windows i Linux, nazwa i znak towarowy,
przegląd polskich komunikatów, drop `.sid`, Ctrl+Shift w Vimie, Gatekeeper na macOS, świeży bench.

Propozycje po 1.0 (sekcja 5) zaczynają się od `tools/verify`, CI tylko na tag, smoke testów Windows/Linux i redukcji pamięci;
dodałem zawijanie linii (X23) i zmniejszenie binarki (X22).
