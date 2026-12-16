# Audit 14, area B: tools and views new in 1.5 (f27-int)

Status: re-check complete; new scope partly done (see Not checked).

Method: read code on f27-int (5bd73127) on branch f30-audit-b; regenerated TestViews15Shots (PZ_SHOTS, temp dir outside the repo) and looked at xray (light-en-1280, dark-pl-600, dark-en-600), flow (light-en-1280, light-en-600, dark-pl-600), vars (light-en-1280, dark-pl-600), routines (dark-pl-600, light-en-1280), packcmp (dark-pl-600, light-en-1280), recordanim dark-pl-600, assetdiff light-en-1280, settings-hardware dark-pl-600, newproject-trackmo light-en-600. A temporary Tab-walk test was written and removed. No code changed.

## Key findings (read first)

Totals: BUG 0, PROBLEM 2, PROPOSAL 3.

1. All 16 audit-13 items are fixed; none regressed.
2. A14-P1: the Music view reads settings.toml and resolves the tracker program on the UI thread while drawing (once per second).
3. A14-P2: manual 12.2 says Fit never goes below the readable zoom; the code (and the hint text) say Fit shows the whole graph.
4. A14-S1: Flow opens with the graph cut at 600 and 1280 dp (one routine outside); the hint that explains it is accent-coloured text that is not clickable.

## Re-check of audit 13

- A13-P1 cmdState and menu check marks read settings.toml: FIXED. `uiFlags` cache (hardware.go hwUI, debugtoggles.go:35,57, machine_sel.go:178); `TestUIThreadReadsNoSettings` (uithread_settings_test.go) counts `settingsReads` over every command, check mark, the machine selector and 5 frames: 0 reads. Other call sites: see new items.
- A13-P2 Polish "cykli": FIXED. `cycles_one/_few/_many` (pl.toml:4796-4798), `s.plural("cycles", n)` at routineswin.go:301; plural_test.go:88 runs every cycle count of the library.
- A13-P3 Cancel of Record Animation: FIXED. progress.go:82 calls `askAnimCancel` (animcapture.go:73): "Keep recording", "Stop and save", "Throw away" (danger).
- A13-P4 option rows do not wrap: FIXED. `layoutModalOpts` uses `modalOptLines`; v15-dark-pl-recordanim-600 wraps Length to two rows.
- A13-P5 hardware error texts: FIXED. en.toml:5072-5073 quote the tool text only when present.
- A13-P6 legend swatch: FIXED. vars_panel.go:97-124 draws one swatch per group in use ("game" green in the shot).
- A13-P7 X-ray side text and caption cut: FIXED. Both shots wrap (selected row over two lines, caption over two lines at 600).
- A13-P8 Tools window cut text: FIXED. xtools.go:744 wraps up to 4 lines; views15_text_test.go checks clipped text for spindle, tscrunch, d64copy, dali, zx0 in both languages.
- A13-S1 "needs Spindle" twice: FIXED (en/pl.toml:1035).
- A13-S2 capital in `hw_err_notdir`: FIXED.
- A13-S3 Flow edge label "IRQ...": FIXED ("IRQ 50" in the shot).
- A13-S4 Flow node text size: FIXED by `flowFitMinZoom = 1.0` (flow_panel.go:44), with a side effect, see new items.
- A13-S5 packers decimals and cut note: FIXED (shot dark-pl-packcmp-600: "80,0 %", "klatki: 2,0", note on its own line).
- A13-S6 idle-wake test: FIXED (idlewake_test.go:127-138 covers Flow, X-ray, Vars).
- A13-S7 Flow layout cost: FIXED (layout.go:114-168, `setRows` per column).
- A13-S8 manual 11.z bracket: FIXED (manual.md:5136-5142).
- Follow-ups: explicit Fit exists (button, key 0/F, flow_panel.go:157,345); outside-view hint exists (flow_panel.go:370).

## New items

### A14-P1 PROBLEM (S) Music view reads settings.toml and probes the tracker program while drawing
music.go:1065 (`s.trackerUnset`) -> music.go:613-617: when the cache is older than 1 s it calls `s.userSettings()` (TOML read and decode) and `music.ProgramFor` -> `settings.Resolve` (stat or PATH search) on the UI thread, once per second while a song line with a tracker is visible. ux-principles 3.2 and 7.2 (the UI thread never waits on the disk; nothing polls while idle). The A13-P1 test does not cover it. Fix: compute `trkUnset` in a goroutine and post the result (as `hwRefresh` does), or refresh it only after the tracker settings change; add the Music tab to `TestUIThreadReadsNoSettings`.

### A14-P2 PROBLEM (S) Manual 12.2 contradicts the Fit behaviour
manual.md (12.2, "Using it"): "`0` or `F` fits the graph to the panel (never smaller than the zoom where a routine's text is 11 sp ...)". Code: flow_panel.go:470-473 uses `flowMinZoom` (0.15) when Fit was asked for (`fitAll`), and the hint (en.toml:4979) says "Fit (0) shows the whole graph". Only the automatic fit at open has the floor (flowFitMinZoom = 1.0). Fix: write that the automatic fit at open stops at the readable zoom and that Fit (0, F or the button) shows the whole graph. Size S.

### A14-S1 PROPOSAL (S) Flow opens cut, and the hint is not a control
v15-light-en-flow-1280 and light-en-flow-600: with the five-routine sample, irq1 is cut at the canvas edge ("Line 50 Bytes 18, cyc") and irq2 is outside; the blue hint "1 routine is outside the view. Fit (0) shows the whole graph." (flow_panel.go:370-378) looks like a link but has no pointer area, so a click does nothing. The A13-S4 floor fixed the tiny text; the price is a cut first view. Fix: make the hint a click target that runs Fit (a few lines, same action as the button at flow_panel.go:345), or fit with a floor of 0.85 when only a few routines are outside.

### A14-S2 PROPOSAL (S) One-shot settings reads on the UI thread remain on click and event paths
`userSettings()` on the UI thread: music.go:499 (sidreloc), :645 (tracker start), :673 (export), :723 (song saved), music_sfx.go:149 (`sfxClock`, on every effect select or edit through `sfxRender`), debug.go:609 (`raiseForStop`, each stop), assistrun.go:154 (build error), vicebar.go:56 (once at start), xtools.go:636 (`xtHasPath`). Each reads a small file once per action, so it is not a frame cost, but ux-principles 3.2 says never. Fix: use the `uiFlags` cache for NTSC (sfxClock) and RaiseOnStop/ErrorHelp, and the existing goroutine pattern for the tool lookups. 1.5 views (Flow, X-ray, Vars, Routines, Compare Packers, asset diff, Record Animation, hardware) have no such call on a click path (vars.go:131 and packcmp.go:87 read in their goroutine).

### A14-S3 PROPOSAL (S) Manual 12.3 starts with the narrow-window paragraph
manual.md 12.3: the first paragraph ("In a narrow window (under 700 dp) ... a dot for a CPU read ...") comes before the sentence that says what the view is and how to open it. The values match the code (xrayWideDp = 700, Shift = 10 cells at xray_panel.go:281). Fix: move the paragraph to after "Reading a cycle".

## Keyboard and focus (read from code; the harness has no Tab traversal)

- Flow (flow_panel.go:79-165), X-ray (xray_panel.go:62-68, 285-345), Variables Map (vars_panel.go:221-259): the grid takes the key focus on open and on click; arrows, Home/End, Enter, Escape, +, -, 0 act; X-ray also 1-5, T, PageUp/PageDown. The Flow filter editor is a separate focus target; Escape and Enter in it return focus to the graph.
- The in-panel buttons (button.go:138-170, `pressArea`) are pointer-only, but every action behind them has a command id or a key (X-ray: xray.refresh, T, 1-5; Vars: project.allocateVars, project.newVarsFile; asset diff: git.prevAssetChange, git.nextAssetChange, git.toggleVisualDiff). So nothing is mouse-only.
- Routines (routineswin.go:337-385): Enter, Esc, Up/Down, PageUp/PageDown, Tab (search <-> zero page field), Ctrl+F/D/V for add as files, syntax, show code. Compare Packers and Record Animation are `showModalOpts` dialogs (modal.go:215-232): Up/Down pick the option row, Left/Right the choice, Tab the buttons, Enter the default, Escape cancels. The shots show two focus rings at once (the chosen option and the default button); this is the same for every options question and is not a defect of its own.
- New Project (newproject.go:220-260, 448-481) and Settings > Real hardware (Enter, Space, Left/Right in hardware.go) handle Tab and arrows themselves.

## Checked, no issue

- 1.5 views at 600 and 1280, light and dark, EN and PL (shots listed above): no cut text, no raw keys; X-ray side strip and caption wrap; Flow strip wraps; Routines and packers use plural forms and decimal comma; Record Animation rows wrap.
- Manual 8.13 against the code: menu places (File: Create vars.toml, Allocate; View > Panels > Variables Map), commands, legend text, Enter on a row. Manual 8.14: structure and tool path text match the tools table and the Tools window; the Spindle option ranges were not compared to the validator.
- Manual 17.1 against the code: commands and menu (Build > Real Hardware, menu.go:503), settings names (port, storage, SD folder, drive), allowed extensions (sdcopy.go:42), 16-character names (sdcopy.go:24), Cancel as default button of the disk question (hardware.go:448), Enter/Right/Left stepping of the port.
- Manual 12.2 and 12.3 otherwise match the code (menu path, 400-routine cap, arrow keys, 700 dp, keys); exceptions are A14-P2 and A14-S3.

## Real-tool runs

`PAGEZERO_VICE_TESTS=1 PAGEZERO_ASM_TOOLS=1 PAGEZERO_C_TOOLS=1 go test ./internal/routines ./internal/vicii ./internal/varalloc ./internal/flow -count=1 -v` with x64sc, acme, cl65 and 64tass installed: 59 PASS lines, no failure; one SKIP (TestRealKickAssembler, no KickAssembler). Routines assemble, the X-ray model matches VICE (vicii/vice_test.go), the allocator output builds (varalloc/real_test.go).

## Not checked

- Real-tool runs: only the capture test (internal/ide real_capture_test.go) and a real Spindle/packer run were not done; kickass and exomizer are not installed.
- Real Tab order (the test harness does not do Gio's Tab traversal), screen reader names, 4K and 200 % scale.
- Asset diff drawing (the synthetic sprites are almost empty), the Tools window rows for Windows and Linux, the Spindle option ranges in manual 8.14 against the validator, manual 8.13 allocator rules against varalloc, hardware (no devices), Windows run.
