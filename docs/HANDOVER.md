# Handover

> **Note (2026-12-07):** version 1.0.0 is released and merged into `main`
> (tag `v1.0.0`). The branch names below describe how the work was done before
> that merge; for what shipped see [`CHANGELOG.md`](../CHANGELOG.md), and for
> how the 1.0 requirements were checked see [`audit-1.0.md`](audit-1.0.md).

State of PageZero as of 2026-12-05, for whoever continues the work. Read this
file, `CLAUDE.md` (working rules) and `docs/spec-en.md` (or the original
`docs/spec-pl.md`) before anything else.

## Where the code is

The newest work is on the local branch **`f4-integration3`**:
`f4-integration2` plus `f4-memdoc-fix` (memory-cell documentation, `addrref`,
the editor context menu, F1 and the help panel, stable UI tests; merged with
`--no-ff`). **`f4-integration2`** is `f4-integration`
plus `f4-sid-engine2`, `f4-profiler`, `f4-c-real` and `f4-music`, merged with
`--no-ff`, and the profiler link for tunes (see `docs/music.md`). Before it,
**`f4-integration`** was `f3-gate` plus the finished F4 branches
(`spec-memdoc`, `f4-ultimate`, `f4-crt`, `f4-java-real`, `f4-dialects`,
`f4-mospeed`, `f4-sid-core`). `f3-gate` closes
the F3 gate (`f3-wave3`, `f3-parity2`, `f3-cc65-msg`, `f3-trust`, `f3-cview`).
`f3-integration` has everything up to wave 1 and the owner pushed
`origin/f3-integration`. Branches `f3-parity` and `f3-zpasm-mem` are work in
progress or merged leftovers. `f4-sid-ui` is still being worked on and is not
in `f4-integration3`.

Otherwise nothing after F0 has been pushed. Only `main`, `m1-editor` and the F0 branches
are on GitHub (`pstankiewicz/pagezero`, private), with open PRs #1–#6 (`m1-editor`
→ `main`, then `m2-basic-tokenizer`, `m2-sbas`, `m3-build-core`, `m4-vice-launch`,
`m5-integration` → `m1-editor`). None is merged; merging is the owner's call.

Branch history, oldest first. Each phase branched from the end of the
previous one and merged its parallel branches with `git merge --no-ff`.

| Branch | What it holds |
| --- | --- |
| `m1-editor` … `m5-integration` | F0 foundation: editor core, BASIC tokenizer, `.sbas`, build core, VICE launch, integration |
| `f1-debuginfo`, `f1-debugger-core`, `f1-c64-view` → `f1-debugger-ui` → `f1-history` → `f1-stopwatch` | F1 debugger |
| `f2-gfx-core`, `f2-gfx-convert`, `f2-gfx-source` → `f2-gfx-ui` → `perf-ram` | F2 graphics, then the RAM fix (Gio macOS Configure scale bug, see `docs/notes/gio-macos-configure-scale.md`) |
| `f2-logo` | Logo and icons (`assets/logo`, `assets/icons`, `tools/icons`) |
| `release-pkg` | `perf-ram` + `f2-logo` + packaging (`tools/release`, `docs/release.md`) + `CHANGELOG.md` and `-publish` |
| `f3-zpasm`, `f3-lang-c`, `f3-prog8` | F3 wave 1: built-in assembler, C compilers, Prog8 |
| `editor-core2` | Multi-carets, column selection, folding, minimap |
| `ui-shell` | IDE window shell: explorer, menu bar, tabs, 2×2 split, palette, quick open, dialogs, session, keymaps |
| `f3-integration` | `release-pkg` + all five branches above, wired together |
| `f3-templates`, `f3-preview`, `f3-zpasm-gutter`, `f3-memmap`, `f3-clangd` | F3 wave 2 |
| `f3-wave2` | `f3-integration` + the five wave 2 branches + a fix-up |
| `f3-wave3` | `f3-wave2` + C preview, git markers, perf-ram2, line stepping, `.d64`, C support, language editor |
| `f3-parity2` | `f3-wave3` + the plugin's cgen, cview and real cc65 tests ported (parity audit closed) |
| `f3-cc65-msg` | Localized, specific "tool missing" messages for cc65, Prog8 and assemblers |
| `f3-trust` | Trusted folders (settings only) and what depends on them |
| `f3-cview` | 6502 panel: runtime routine help, hover band, optimisation menu |
| `f3-gate` | `f3-parity2` + `f3-cc65-msg` + `f3-trust` + `f3-cview` |
| `spec-memdoc` | Spec bullet: documentation of every memory cell (EN and PL) |
| `f4-ultimate` | Ultimate 64 / U2+ run target |
| `f4-crt` | `.crt` writer, reader and targets; localized project, path, disk and build problems |
| `f4-java-real` | KickAssembler and prog8c verified with the real tools |
| `f4-dialects` | Simons' BASIC, TSB, TSBneo |
| `f4-mospeed` | MOSpeed compiler adapter |
| `f4-sid-core` | SID foundation: reSIDfp, 6502 core, PSID player, audio output |
| **`f4-integration`** | `f3-gate` + the seven F4 branches above |
| `f4-sid-engine2`, `f4-profiler`, `f4-c-real`, `f4-music` | merged into `f4-integration2` |
| **`f4-integration2`** | `f4-integration` + the four branches above + the tunes-to-profiler link |
| `f4-memdoc`, `f4-memdoc-fix` | documentation of every memory cell, context menu, F1, help panel; merged into `f4-integration3` |
| **`f4-integration3`** | `f4-integration2` + `f4-memdoc-fix` |
| `f4-sid-ui` | F4 work in progress (player panel, HVSC browser, SID keyboard); not merged |

Old `ci-fix-m*` and `worktree-agent-*` branches are leftovers and can be
deleted. Worktrees live under `.claude/worktrees/agent-*`.

## Phase status (spec section "Roadmap")

- **F0 Foundation**: done.
- **F1 Debugger**: done.
- **F2 Graphics**: done.
- **IDE shell**: done. It was missing from both the spec and the code until
  2026-12-04. The spec now has an "Okno IDE" / "IDE window" section.
- **F5 Git panel** (branch `f5-git`, from `f4-startup-fixes`): done.
  `internal/gitrepo` is the client: it runs the user's git (`tools.git`)
  with an argument list, `GIT_TERMINAL_PROMPT=0`, `GIT_LITERAL_PATHSPECS=1`,
  no controlling terminal on Unix (`Setsid`) and a process-group kill on
  cancel; validators for paths, refs, hashes and clone URLs; porcelain v2 `-z`
  status, log and branch parsers (fuzzed); stage, unstage, discard, commit,
  amend, fetch, pull (`[git] pull`), push with set-upstream, branches, diffs,
  merge/rebase abort and continue (`Status.Operation`), `Init` and `Clone`
  (run from the temp folder so no enclosing repo config is read); a serial
  `Worker` with coalescing keys and cancel. The UI is `internal/ui/gitpanel.go`
  (state, jobs), `gitpanel_view.go` (drawing, keys), `git_cmds.go` (commands
  and titles); commands in `internal/ide/commands_git.go`; Git menu; key
  Mod+Shift+G (VS Code preset). The panel runs git only in a trusted folder
  and refreshes on show, save, focus, trust change and after operations (no
  timers; nothing runs while it is hidden). Tests: `internal/gitrepo` (real
  git in temp repos, a bare `file://` remote, an HTTP 401 server for the
  no-prompt check) and `internal/ui/gitpanel_test.go`. Also done: Ctrl/Cmd+Enter
  commit, hunk and selected-line stage/unstage/discard from a diff tab
  (`gitrepo/patch.go`, `git apply --cached`), stash, tags, merge and rebase of
  a chosen branch, submodules (`gitrepo/submodule.go`: status list, `update
  --init [--recursive]` under git's protocol defaults, no `ext::`), `KindHostKey`
  for ssh host key failures with a translated hint, a screenshot test
  (`PZ_SHOTS`). No accessibility semantics: no panel exposes any, so the Git
  panel is keyboard-only like the rest. Not done: adding or removing
  submodules, cherry-pick, interactive rebase.
  Every template gets `templates.GitIgnore`; `Initialize repository` writes it
  when missing.
- **F3 Languages**: done, gate closed: parity with the C64 Studio plugin has
  0 `missing` rows (`docs/parity.md`, 387 tests). Wave 1 (zpasm, C, Prog8),
  wave 2 and wave 3 are all in `f3-gate` (merged with `--no-ff`):
  - trusted folders (`internal/settings/trust.go`, `internal/ui/trust.go`):
    a list in the user's own settings only (`[trust] folders`), set with File
    > Trust Project Folder after a confirmation; a project file never trusts
    itself. In a trusted folder the C and Prog8 previews are live (debounce)
    and compile on save, elsewhere only on Refresh and the panel says so. The
    cc65 check on save runs only there, KickAssembler builds are gated on it,
    and clangd starts with `--enable-config=false` and an empty
    compile-commands dir when the folder is untrusted. A trust change of the
    shown file's folder restarts clangd only after a one-shot debounce
    (`time.AfterFunc`, `lspTrustDebounce`);
  - localized tool problems: a missing or incomplete cc65, Prog8 or assembler
    says which piece is missing, in the panel, build and check on save;
  - 6502 panel for C: runtime routine help (row tooltip), hover band in every
    split view and click to the C line, per-tab optimisation level (header
    button and View > 6502 Preview Optimisation menu);
  - project templates (`internal/templates`, File > New Project): done. Only
    the BASIC, sbas, asm and intro templates build with the built-in tools;
    the C and Prog8 templates need the compilers and were not built here;
  - the 6502 panel (`internal/preview`, View > Toggle 6502 Preview): done for
    assembler (zpasm), BASIC V2 and `.sbas`, with selection sums, the raster
    budget and two-way line sync. Branch `f3-c-preview` adds the C
    (cc65, llvm-mos, oscar64) and Prog8 providers (`preview.C`, `preview.Prog8`,
    run in a temp dir from the settings' programs, on demand with the Refresh
    button, and live on edits and save in a trusted folder: `[trust] folders` of the user settings, `internal/settings/trust.go`, `internal/ui/trust.go`, File > Trust Project Folder), the compiler comparison
    table (Compare button, `preview.Differ`) and the badlines toggle. The rows
    are the disassembly of the linked program restricted to the file's
    functions, mapped to lines by the debug files (the `-S` text is not
    parsed). cc65, oscar64 1.32.273 and
    llvm-mos SDK 23.4.0 were run for real
    (`PAGEZERO_PREVIEW_TOOLS=1 go test ./internal/preview -run Real`), prog8c too;
    the rest is tested with fakes and synthetic fixtures
    (`internal/preview/testdata/README.md`). It shares the gutter's live cap
    (`zpasm.MaxLiveSource`, 256 KB of source) and shows "Too big for the live
    view" over it;
  - the zpasm gutter (`internal/gutter`, see `docs/zpasm.md`, "Gutter"): done.
    KickAssembler, ca65 and DASM targets get no columns;
  - git change markers in the gutter (`internal/gitdiff`, branch
    `f3-git-markers`): the text at HEAD comes from the user's `git`
    (`tools.git`, default `git` in PATH; `git show HEAD:./name` run in the
    file's directory, 5 s timeout, 8 MB cap) in a worker, never from a
    built-in client. A linear-space-bounded Myers diff (edit distance 1000,
    30M steps, 1M lines; past a cap the differing middle is one changed
    block) gives added, modified and deleted marks, compared without the line
    ending (CRLF in HEAD against an LF buffer is equal). The base is read when
    a file is first shown, after a save and on window focus when HEAD moved
    (stat of `HEAD`, the branch file and `packed-refs`); edits are diffed
    after a 200 ms debounce. View > Show Git Changes in Gutter
    (`view.gitMarkers`, `[editor] git_markers`, on by default) and View >
    Compare with HEAD (`git.compare`): a read-only HEAD view in a split to
    the right with the changed lines marked. Gaps: no scroll sync between the
    two views, the command is in the editor context menu, a
    file that is not in HEAD gets no markers (not "all added").
  - the visual memory map (`internal/memmap`, View > Toggle Memory Map):
    done, with ROM and VIC overlays, zoom, click and drag. Known gap: sources
    are read from the project and open buffers only up to its own caps
    (512 files, 4 MB each);
  - clangd/LSP for C (`internal/lsp`, see `docs/c-compilers.md`): done, with
    completion and wavy diagnostics. The cc65, oscar64 and llvm-mos flag
    sets were run against a real clangd 21 with those compilers' headers
    (`PAGEZERO_CLANGD_TESTS=1`, see `docs/c-compilers.md`). Branch `f3-csupport`
    adds the C header index (`internal/cheaders`), the editor hover popup
    (`view.HoverEvent`, `ShowHover`), hover through clangd and the index,
    completion that falls back to the index, and the cc65 check on save
    (`build.CheckC`, `[lsp] check_on_save`);
  - parity with C64 Studio: the ported plugin tests must pass. That is the
    F3 gate. `docs/parity.md` lists every plugin test with its status; none
    is `missing` any more (branch `f3-parity2` ported the C preview tests of
    `test_cgen.py`, `test_cview.py` and `test_real_ca65.py`). Open from that
    work: the help text for cc65 runtime routines, the hover band and the
    per-tab optimisation level were added by branch `f3-cview`. The
    plugin repo is https://github.com/mstaniszczak/untitled3000-plugins;
  - stepping by source line (`internal/debugger/linestep.go`, branch
    `f3-cstep`): over, into and out by line for C and Prog8 files, chosen by
    the step commands when PC is on a line of such a file; C globals and
    static locals in the Variables tab. cc65 stack locals were added in F5 (see
    `docs/c-compilers.md`, "cc65 stack locals");
  - built-in `.d64` writer and reader (`internal/disk`, branch `f3-d64`): `.d64`
    targets in `pagezero.toml` (`programs`, `files`, `disk_name`, `disk_id`,
    `tracks`) are built by `internal/build/disk.go`, no c1541. d71, d81, t64 and
    tap were added later (see the disk tab notes below, `internal/disk`), and
    the explorer opens an image as a folder (`explorer_disk.go`);
  - zpasm memory work: merged here from branch `f3-zpasm-mem`. The `Source`
    contract says a source must not reuse the returned slice; optional `zpasm.StringSource`
    with `ReadString`, which the gutter and preview overlays implement so open
    buffers are not copied). zpasm still peaks at about 14-15 MB per MB of
    sparse source and about 40 MB per MB of dense source; further cuts need
    tokens stored as source offsets. The live cap stays 256 KB.
- **Programmer's tools** (branch `f5-tools`, spec section "Narzędzia"):
  all eight are done. The logic is in `internal/tools` (expression
  evaluator, tables, gradients, text converter, calculator, hex document,
  picture tiles, disassembler and source export, lint); the dialogs, the hex
  and disassembly tab and the lint command are `internal/ui/tooldlg.go`,
  `toolscroll.go`, `binview.go`, `binpane.go` and `toollint.go`.
  - The disassembly export is tested to re-assemble byte-identically with
    zpasm (ACME and 64tass), and with the real ACME, 64tass and ca65 in
    `internal/tools/real_test.go` (`PAGEZERO_REAL_TOOLS=1`). KickAssembler
    (`PAGEZERO_KICKASS_JAR`) and DASM (`PAGEZERO_DASM`) are covered by the
    same tests but they were never run: neither tool was installed where
    the work was done.
  - The lint assembles with zpasm when it can. For any other assembler it
    reads the program file of the last build and the address-to-source map
    of `internal/debuginfo` (listing, labels or debug file of the tool), so
    it has no per-assembler listing parser. That path is tested with a map
    made from zpasm's output, not with the real KickAssembler or DASM files.
  - Unused labels are found by a text scan of the sources (any assembler).
  - The hex editor tab (`tab.bt`) is a third kind of tab next to code and
    graphics tabs; sessions remember it (`ide.TabState.Bin`).

- **F4 Completeness**: in progress. Everything below is merged in
  `f4-integration` (from `f3-gate`, each branch with `--no-ff`).
  - Done:
    - Ultimate 64 / U2+ as a second run target (`internal/ultimate`,
      `[ultimate]` in the user settings, Build > Build and Run on Ultimate
      and Test Ultimate Connection, `docs/ultimate.md`). The endpoints were
      checked only against a fake server, never on a device; the settings
      password is plain text;
    - built-in `.crt` writer and reader (`internal/cart`), `.crt` targets
      (`cart_type`, `cart_name`, `chips`), run in VICE with `-cartcrt`,
      memory map banks, 8K and EasyFlash templates, `docs/cartridges.md`.
      Not done: the EasyFlash API (EAPI) and other hardware types. A
      debugged cartridge is started by a reset after the points are set;
    - Simons' BASIC, TSB and TSBneo (`.sbs`, `.tsb`, `#dialect`, `dialect`
      in a target), `docs/basic-dialects.md`. Running needs the user's own
      extension image (`[dialects]` in the settings; the disk loader path
      goes through `Deps.WaitLoader` and `Deps.RunLoaded`); not run against
      a real image here;
    - MOSpeed adapter: `compiler = "mospeed"` and `mospeed_options` for
      BASIC targets, the jar in `tools.mospeed_jar`, the 6502 preview of its
      assembly. Checked against a real MOSpeed 1.0.7.3 and VICE by opt-in
      tests; see `docs/mospeed.md`;
    - real KickAssembler 5.25 and prog8c 12.3.5 (build, debug files,
      messages, preview, breakpoints in x64sc), see "Verified with the Java
      tools" in `docs/c-compilers.md`;
    - SID foundation (`third_party/` with libresidfp
      1.3.0 and miniaudio 0.11.26 built by cgo, `internal/m6502`,
      `internal/sid` with `Chip`, the PSID/RSID parser, `Engine` and
      `Player`, `internal/audio`); `f4-sid-engine2` adds per-voice scope
      data, CIA TOD, VIC badline and sprite DMA stalls, PlaySID I/O,
      BASIC-flag RSID tunes on the user's VICE ROMs, MUS files and stereo
      (`docs/sid.md`);
    - project file problems, paths, disks and builds are localized through
      message IDs (`prj_*`, `path_*`, `disk_*`, `bld_*`, `crt_*`, see
      `internal/ui/prjmsg.go`); the MOSpeed and dialect problems use the
      same mechanism.
  - SID engine gaps closed in `f4-sid-engine2` (merged): per-voice oscilloscope
    data (`SetScope`, `Scope`), CIA TOD clocks, VIC badline and sprite DMA
    stalls (checked against VICE), PlaySID special I/O, BASIC-flag RSID tunes
    on the user's VICE ROMs (`internal/vicerom`, `sid.LoadROMs`), MUS files
    with our own Go player, stereo with panning and fold-down; see
    `docs/sid.md`.
  - Profiler and raster timeline (`f4-profiler`, merged; see
    `docs/profiler.md`): VICE's `prof` through the text monitor (every cycle,
    per instruction), the binary monitor's CPU history (command 0x86, new in
    VICE 3.10) for the timeline and for a sampling fallback on a VICE without
    `prof`, heat map in the editor gutter, two debug dock tabs, CSV copy.
    Real-VICE tests: `PAGEZERO_VICE_TESTS=1 go test ./internal/debugger -run
    RealProfile`.
  - Branch `f4-music` (from `f4-integration` plus `f4-sid-engine2`), see
    `docs/music.md`: `[[music]]` entries in `pagezero.toml`, tunes in the
    memory map with collision check, include lines and raster player code for
    ACME, 64tass, KickAss, ca65, cc65 and Prog8, relocation by the user's
    sidreloc, the sound effects editor (`internal/sfx`: text file, frame
    renderer, audition, exports for asm, C and BASIC checked in the engine), trackers
    started from the project with a safe exporter, the Music panel and menu
    (`internal/ui/music*.go`), and the SID tab of the debug dock. Verified for real (see `docs/music.md`):
    the player code of every assembler, cc65 C and Prog8 in VICE, the SID tab
    on three chips in VICE, sidreloc 1.0, gt2reloc 2.77 and CheeseCutter's
    ct2util 2.10 (built from source in a scratch folder, ct2util with LDC
    1.43.0). Not run: GoatTracker's and CheeseCutter's editors, SID-Wizard has
    no command-line exporter, the profiler link is covered by `PAGEZERO_VICE_TESTS=1 go test ./internal/debugger -run RealProfileTune`. VICE gets `-sidextra` and `-sid2address`... by itself from
    the project's `sid_chips` and the tunes' headers (`docs/music.md`, "SID
    chips in a run").
  - Profiler link (`f4-integration2`): `music.PlayerTunes`, `Debug.SetTunes`,
    `profiler.Tune`; time in a tune's memory is attributed to the tune in the
    profile and the raster timeline (`docs/music.md`, "The profiler link").
    The dock tabs are Stack ... History, Profile, Timeline, SID.
  - Verified on `f4-integration2` (macOS, loaded machine): gofmt, `go vet`
    (host and `GOOS=windows`), `go test -p 1 ./...` and `go test -race -p 1
    ./...` pass. Under load 50 the timing tests `TestAsmInfoKeyPath` (p99 97 ms
    against 30 ms) and `TestLSPDiagnosticsSquigglesAndCompletion` failed once;
    alone they pass (p99 3.8 ms and 7.2 ms; LSP 0.02 s). Opt-in VICE tests
    pass: `internal/debugger` RealProfile* (tune test: 151 calls of play at
    1007 cycles each, 15.98 raster lines of player time), `internal/music`,
    `internal/ide`. The bench was not run on this branch (machine loaded by
    other agents); run `go run ./tools/bench -bin <stripped binary>` on a
    quiet machine. A profile followed by a timeline capture in one VICE session used to make
    VICE ignore the quit (killed after the timeout): the stop banner that VICE
    writes to the open text monitor connection stayed unread in the last
    hold. The real cause (found later): VICE 3.10 notices a text client that
    left only by reading; a failed write to it first (after a close that reset
    the connection, or a close during a stop) makes it leave the monitor at
    every frame without serving the binary monitor. `TextMonitor` now
    half-closes and drains the connection (`hangUp`), and the per-hold sync
    was removed; `TestRealProfileTune` and `TestRealTextMonitorCloseAfterStep`
    cover it.
  - `f4-c-real`: real oscar64 and llvm-mos runs (`docs/c-compilers.md`).
  - Memory-cell documentation (`f4-memdoc-fix`, merged into `f4-integration3`):
    `internal/memdoc` (C64 data in EN and PL), the resolver `internal/addrref`,
    the editor context menu (right click, Shift+F10), F1, hover and the help
    panel (a dock below the memory map and the music panel). See
    `docs/memdoc.md`. Symbols from music exports and C code resolve through
    the same path (tests in `internal/ui`).
  - SID user interface (branch `f4-sid-ui`, merged into `f4-integration4`): the SID panel with the player (header, subtunes, seek,
    A-B loop, PAL/NTSC and model override, per-chip panning and mutes, decoded
    registers, per-voice scope), the HVSC browser (lazy cached index, search,
    STIL, Songlengths; folder in `[sid] hvsc_path`) and the SID keyboard; see
    "User interface" in `docs/sid.md`;
  - Not started: the SFX editor, trackers,
    music in the project and music debugging, the raster timeline, and the
    memory-cell documentation of the spec (built-in documentation of all
    65536 addresses with the `$01` configurations and register bits, in an
    editor context menu "Memory cell: $D020 ..." and on F1 / hover for every
    reference to an address; the editor has no context menu yet).
  - SID engine (merged from `f4-sid-engine2`): `third_party/` vendors
    libresidfp 1.3.0 and miniaudio 0.11.26 (cgo, sha256 in
    `third_party/README.md`), `internal/m6502`, `internal/sid` (`Chip`,
    PSID/RSID parser, `Engine`, `Player`, scope tap, stereo, BASIC RSID on
    the user's VICE ROMs, MUS player), `internal/audio`. See `docs/sid.md`.

- **F5 disk images** (branch `f5-disk-images`, from `f4-startup-fixes`):
  - `internal/disk` handles `.d64`, `.d71` and `.d81` (`Image`: create, edit
    in place, BAM and block owners, `Check`; 1581 partitions are listed and
    read), and reads `.t64` (`Tape`) and `.tap` (`Tap`: KERNAL files, other
    blocks as unknown). Every chain walk uses a visited set; four fuzz targets
    (`FuzzImage`, `FuzzOpen`, `FuzzTap`, `FuzzT64`), a synthetic tape encoder
    and opt-in comparisons with `c1541` (`PAGEZERO_VICE_TESTS=1`) are in the
    tests. `Volume` and `Load` are the common interface. Names: `ParseName`
    and `FormatName` use `{$xx}` for any PETSCII byte.
  - Disk targets: the extension of `output` chooses d64, d71 or d81;
    `error_info = true` appends error bytes (`project.Target.DiskFormat`).
  - UI: a disk image or tape is a third tab kind (`tab.dt`, a `diskTab` view
    of a shared `diskModel`; `internal/ui/disktab.go`, `diskview.go`,
    `diskcmd.go`). Edits are sector deltas with undo and redo, Save writes
    through a temporary file; tapes and partitions are read only. A split shows
    the same image in the new group as a second view. The explorer shows an
    image as a folder (`explorer_disk.go`): virtual nodes, context menus,
    multi-selection (Shift, Ctrl/Cmd click) and in-app drag between images and
    folders; one drop is one undo step. `basicload.ReadLoader` reads all three
    formats.
  - Partitions of a `.d81` and REL files are written since F5
    (`disk_rel_ui.go`). Not done: turbo tape formats, trimming
    the padding of sequential files read from a tape (the tape does not say
    where the data ends). Since f5-gfx-ui, graphics tabs can be shown in
    two groups as well (manual section 14.6).
  - Screenshots: `PZ_SHOTS=<dir> go test ./internal/ui -run
    TestDiskScreenshots` (synthetic image).
- **F5 Vim mode** (branch `f5-vim`, from `f5-editor`): done. Engine in
  `internal/editor/vim`, view glue in `internal/editor/view/vim.go`, window
  glue in `internal/ui/vim.go` and `internal/ui/vimmsg.go`; user docs in the
  manual, section 9 "Vim mode".
  - The engine reads the text through a 4 KB window of the buffer
    (`text.go`). A command costs what it reads, and the input queue is
    reversed. `scale_test.go` checks that `:g`, `:s`, `:normal`, macros and
    dot repeat stay linear: time for 20k lines against 10k, ratio at most 3,
    skipped with `-short` and `-race`. A search still reads the whole text
    once (`Bytes()`).
  - Messages are ids with arguments (`vim.Msg`); the window translates them.
    Configuration problems are `vim.ConfigProblem`.
  - Open points:
    - On Windows and Linux, Vim takes Ctrl+letter keys from the IDE.
      Ctrl+Shift+letter runs the IDE command of Ctrl+letter
      (`Keymap.VimShift`, `internal/ui/vim.go` `vimShift`). Where the
      keymap binds Ctrl+Shift+letter itself, that binding wins and the
      Ctrl+letter command has no key (`Keymap.VimShadowed`; the manual
      lists them).
    - Vimscript expressions are not supported. `!` filters (`internal/editor/vim/filter*.go`,
      `Shared.Shell`), `gq` and `gw` (`format.go`) and `zf`, `zF`, `zd`,
      `zE`, `:fold` (folds made by hand in `internal/editor/view/fold.go`)
      are.
    - hjkl in the memory view needs a click on the dock first.

## Guidance (branch `f5-guide`)

- `internal/helpref`: reference pages behind F1 (data in `data/*.txt`, own
  words, EN and PL, parsed lazily; opcode tables come from `internal/m6502`);
  `internal/ui/helpref.go` finds the word, `helppanel.go` has Insert example.
- `internal/guide` + `internal/ui/guide.go`: the hint strip (state machine, no
  timers); hidden hints are in `session.json` (`guide_done`), the switch is
  `[guide] enabled`. `guideSlowLoop` and findings with a `perf-` code raise the
  slow loop hint; the performance lint itself lives on `f5-tools`, not here.
- `internal/tutorial` + `internal/ui/tutorial.go`: tutorials as TOML in
  `internal/tutorial/data`, the side panel, goals; `Controller.ReadMemory`
  reads a byte of the running VICE for memory goals (it resumes the CPU after
  the read: a monitor command stops it, and a stopped machine never starts the
  autostarted program; `internal/vice/real_boot_read_test.go` covers that).
- Helpref also has `simons.txt` and `tsb.txt` (`helpref.BASICDialect`), the
  `* =` page, and hover pages for directives (`langedit` asm provider).
- Opt-in real tests: `PAGEZERO_REAL_TOOLS=1` (`internal/helpref/real_test.go`,
  tool paths in `PAGEZERO_DASM`, `_JAVA`, `_KICK`, `_PROG8`, `_OSCAR`) and
  `PAGEZERO_VICE_TESTS=1` (abbreviations in `internal/lang/basic`, tutorials
  in `internal/ui/real_tutorial_test.go`). `PZ_SHOTS=<dir>` also writes the
  tutorial screenshot.
- The BASIC tokenizer follows the ROM (first keyword of the table wins);
  petcat differs there, so the petcat comparison fuzz skips such sources.

## Release and packaging

- `go run ./tools/release [-os darwin|windows|linux]` builds into
  `dist/release/<version>/` with `SHA256SUMS`. See `docs/release.md`.
- Last verified build (`release-pkg` at 49d413a), all with valid checksums:
  - macOS: universal dmg;
  - Windows: zip and NSIS installer, amd64 and arm64;
  - Linux: tar.gz, deb and AppImage, amd64 and arm64.
- Nothing was published yet. Publishing 0.3.0 is the owner's decision:
  1. set the date in `CHANGELOG.md`;
  2. commit;
  3. run `go run ./tools/release -version 0.3.0 -publish`.

  The last command creates a draft prerelease through `gh`, pushes only the
  tag and asks for y/N confirmation. No GitHub Actions are needed.
- No Apple Developer ID: builds are ad-hoc signed; the owner signs them
  himself.
- Tools needed on the Mac:
  - Docker Desktop (Linux builds);
  - `brew install makensis osslsigncode`;
  - appimagetool 1.9.1 in `tools/release/linux/` (gitignored; sha256s pinned
    in `build.sh`).

## Budgets

`go run ./tools/bench -bin <stripped build of ./cmd/pagezero>`:

| Measure | Budget |
| --- | --- |
| Cold start | 300 ms |
| RAM (macOS lifetime peak footprint) | 70 MB |
| RAM with a 50-file project open (same measure) | 120 MB |
| Idle CPU | 0.5 % |
| Idle frame rate | 0.5 fps |
| Open 1 MB file and colour it | 100 ms |
| Key p99 | 8 ms |
| Binary size | 25 MB |
| Size of each release package found | 25 MB |

The owner decided to keep measuring the lifetime peak. On 2026-12-07 the
owner raised the no-project budget from 60 MB to 70 MB: usability beats a
tight number, and the two-Metal-drawable mode plus the system frameworks
left no margin at 60 MB. Memory leaks are not allowed; soak tests guard
that: `internal/ui/soak_test.go` (50-file project, 1 MB file with splits,
Vim and find/replace, Git panel, settings, help, tutorials) and the opt-in
`internal/ide/soak_vice_test.go` (run and debug sessions with a real VICE).
They use `internal/leakcheck` (live heap after GC with a per-cycle trend,
goroutines, open files, child processes); `PAGEZERO_SOAK_CYCLES=n` runs
them longer. The packages that start goroutines also fail when their tests
leave one running (`leakcheck.VerifyTestMain`). First full bench with the
70 MB budget (`f5-leaks`, machine not quiet): no project 58.34 MB, 50-file
project 87.9-101.6 MB, cold start median 290.5 ms, all within budget.

The project RAM scenario (`tools/bench/project.go`, `-project-runs`, default
3, the highest counts): the bench writes a synthetic 50-file project into a
temp dir (assembly, BASIC and C sources and headers of 2 to 40 KB, notes, two
Koala bitmaps, two charsets, a sprite set) and starts the app with
`-bench-idle=2s -bench-project <dir>`. The app opens every file in a tab, text
fully coloured and graphics in their editors, draws, stays idle, and reports
the peak. It fails when not all 50 files open. Measured on macOS 3-8 runs:
110.8 to 118.1 MB, so the margin to 120 MB is thin.

On `release-1.0` (branch `f5-ram`) the project run measured 141-149 MB. The
causes and fixes:
- the Gio macOS Configure scale bug (title changes while the terminal's
  display was the main screen made the window 1800x891 pt, drawables
  3600x1782 px): about 38 MB. Fixed in `third_party/gioui.org`
  (`pagezero-macos-scale.patch`);
- the machine code assistant started a check for every assembler and C file
  at once, each with copies of all assembler texts: about 3 MB. Now at most
  two checks run, sharing one copy of each text;
- the BASIC assistant kept every token twice (capitals are a token per
  letter): about 4 MB. Statements are now views of the line's tokens.

What is left in the project run is mostly the Go heap of the assistants'
checks and the colouring of all files in one frame (the live heap after it
is about 12 MB, the peak heap about 45 MB). The no-project run is bimodal:
about 53 MB with one drawable and 62 MB when a second frame needs a second
drawable (see `docs/notes/macos-drawables-ram.md`).

On `f5-ram2` the no-project run lost about 4.5 MB (10 runs, two drawables:
63.2-64.8 MB before, 58.5-60.3 MB after; under load 58.8-61.5 against
63.8-67.4 interleaved). Most of it is i18n: go-i18n's loader parsed English
and the language in use (about 10 MB of allocations, 3 MB live); now only
the language in use is read, by a linear scanner, and go-i18n fills in the
placeholders of a message on first use. The hint strip and `textW` no
longer build glyph outlines to measure text. What is left at the peak:
two drawables (18 MB IOSurface), the C heap of the system frameworks
(about 13 MB "Malloc Small": Objective-C, CoreFoundation, ICU, Metal), the
Go runtime and heap (about 11 MB "Untagged"), and the Metal start-up
transient (about 5 MB). A `debug.FreeOSMemory` after the first frame was
measured and dropped (1.4 ms, no change in the peak beyond the noise).

Profiling (`-cpuprofile`, the heap profile of `PZ_BENCH_HEAP`) needs a build
with `-tags pprof`: a release build does not link `runtime/pprof`.
`PZ_BENCH_HEAP` prints the memory statistics in every build.

Package sizes: `-packages <dir>` (default: the newest directory in
`dist/release`; `-packages none` skips) checks every `.dmg`, `.zip`,
`-setup.exe`, `.AppImage`, `.tar.gz` and `.deb` there against 25 MB. Formats
that are not in the directory (the host could not build them) are listed as
skipped.

## Known problems and open decisions

- **RAM was bimodal on macOS (fixed on `perf-ram2`).**
  - Cause: Gio leaves `CAMetalLayer.maximumDrawableCount` at 3 and each
    drawable is an IOSurface of window size (11.8 MB at 1024x720 dp, Retina);
    a second frame always comes about 290 ms after the first and the
    start-up transient (about 6 MB) overlaps it.
  - Fix: `internal/ui/metallayer_darwin.go` caps the layer at 2 drawables and
    the default window is 900x630 dp. Bench RAM: 46-56 MB over 20 runs (was
    49-75 MB).
  - Details and the measurements: `docs/notes/macos-drawables-ram.md`.
- **Gio macOS invalid cgo Handle panic with no active display.**
  - Gio panics when the window is created while macOS has no active display
    (for example a locked screen or an SSH session).
  - Workaround: `WaitForDisplay` (`cmd/pagezero/main.go`,
    `internal/ui/displaycheck.go`) waits for an active display instead of
    exiting.
  - Remaining: a race is still possible if the display goes away between the
    check and the window creation.
  - Details: `docs/notes/gio-macos-handle-panic.md`. Not filed upstream yet;
    that is the owner's decision.
- **Timing-sensitive tests** fail on a heavily loaded machine. They pass with
  `go test -p 1 ./...` or on a quiet machine:
  - `TestKeyLatency1MB`;
  - `TestAssembleSpeed` (zpasm);
  - `TestManyLinesAreLinear`;
  - `TestOscar64DebugPathological`.

  `go test -race -p 1 ./...` passes on `f4-integration2`.
- **Not verified with real tools:**
  - oscar64 1.32.273 (built from source) and llvm-mos SDK 23.4.0 were run
    for real on macOS arm64 (build, messages, debug files, preview, clangd,
    breakpoints and line steps in x64sc), see "Verified with the real C
    compilers" in `docs/c-compilers.md`. Not verified: their Windows and
    Linux builds, C++ sources, and locals the compilers keep in registers (no
    location in the debug file). Optimized builds were run in x64sc; inlined
    calls cannot be stepped into (see the doc). Old note on the formats, kept:
    their formats came from their
    sources and docs, see `docs/c-compilers.md`. KickAssembler 5.25 and
    prog8c 12.3.5 were run for real (build, debug files, messages, preview,
    breakpoints in x64sc), see "Verified with the Java tools" there; only
    the Windows path shapes and KickAssembler warnings are unverified;
  - the Windows and Linux runtime behaviour: only cross-vetted, and the
    installers were never run;
  - real keyboard and mouse input in the window: tests drive Gio headless.
- **Default assembler.** When a project names none, an installed ACME or
  64tass wins, and zpasm is used only when none is installed. The owner
  decided to keep this behaviour.
- **Double assembly while editing.** With both the gutter and the 6502 panel
  on, an edit of an assembler file assembles it twice (two services, each with
  its own debounce, entry choice and defines). Sharing the result was judged
  not simple enough to be safe; both are capped at 256 KB of source.
- **Not done in the shell:**
  - the minimap check mark in the View menu is not visible in screenshots.
- **Other follow-ups:**
  - the PETSCII glyph table is approximate;
  - the Gio macOS scale bug note has not been filed upstream;
  - real-window visual checks of the debugger and the graphics editors have
    not been done.

Done, no longer open: tabs can be dragged between groups; the tab strip
scrolls (`layoutTabStrip` in `internal/ui/tabsview.go`: wheel, arrows, the
shown tab kept in view); breakpoints are saved with the session
(`TestSessionKeepsBreakpoints`); DASM has a debuginfo loader
(`internal/debuginfo/dasm.go`). The help panel on a run time error can be
turned off (`[debug] error_help`, the settings dialog); graphics, disk and hex
tabs follow a rename or move of their file or folder (`renamePath`) and close on delete (`closePath`).

## How to verify locally

GitHub Actions minutes are used up, so all checks run on the Mac:

```bash
gofmt -l .
go vet ./...
GOOS=windows go vet ./...
go test ./...
go test -race ./...
go run ./tools/bench -bin <binary>
```

VICE tests are opt-in (`PAGEZERO_VICE_TESTS=1`, VICE with `-sounddev dummy`;
ROMs come from the local VICE install, never from the repo). The headless
screenshots run with `PZ_SHOTS=<dir> go test ./internal/ui -run
TestShellScreenshots`.

## F5 project work (branch f5-project)

- `internal/pzpack` (`.pzproj` export and import with validation),
  `internal/portable` (portability check, quick fixes in the Problems panel),
  `internal/ui/settings_dialog.go` (settings dialog; `tools.exomizer` is the one
  key, shared with `internal/build/pack.go` after merging f5-build).
- Disk: `.d81` partitions and REL files in `internal/disk` and in the disk tab
  (`internal/ui/disk_rel_ui.go`: New..., Records... editor; partitions of a
  writable image are entered with `PartitionRW`, so edits are undoable).
- Native file drop: `internal/ui/nativedrop*.go` per OS (see
  `docs/notes/gio-drag-drop.md`). Verified: the Go glue by tests; X11 with an
  XDND source script on Xvfb in a Linux container; Windows and macOS only
  compile (vet), no real drop was made. Manual test for the owner: drag a
  `.sid` from Finder or Explorer onto the window with a project open; the tune
  appears under Music. Wayland: implemented (second queue) and tested on Sway headless with a C drag source and a virtual-pointer client (session scratch dir, not committed). Gio is vendored in `third_party/gioui.org` with a one-file patch so wlroots does not cancel drags; re-apply it on a Gio upgrade (`PAGEZERO.md` there).
