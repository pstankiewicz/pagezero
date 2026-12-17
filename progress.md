# Progress: roadmap after 1.4

See task_plan.md. Older progress (audits 3-11, release 1.4.0) is in git
history of this file.

- 2026-12-16: docs/ux-principles.md and docs/roadmap-1-5.md written; f27-int cut from main b5b56816. Wave 1 started.
- f27-cli merged (CLI build/test/run; run waits for the emulator; Windows GUI exe loses exit code without start /wait).
- f27-inline merged (87dcf831). Open: KickAss lda.z not recognised; values need the debug dock visible; no real-VICE test; C/Prog8 not covered.
- Snippets: review asked for the $hex rule (bare $ + one digit not followed by hex = stop) and a merge of f27-int. Started early (independent of editor files): f27-repl (item 6), f27-packers (item 7).
- f27-snippets merged (verify green on c49f4eda). Open: no visual check of popup; unknown language file names give no warning; choices without popup. Wave 1 done; full bench pending (agents running).
- f27-repl merged (486c1c16): scratchpad is a bottom panel (debug dock exists only in a session). Open: panel not resizable, no Stop button, not persisted. Started f27-sticky (item 5).
- f27-packers merged (d3cf6efc): tscrunch, dali SFX; zx0 data only (compare only). Real tools never run; timing model has no ROM/IRQ. Possible load-flaky race test TestHeatChangesLayer. Started f27-capture (item 8). Verify -bench=false of f27-int running.
- Bookmarks review: icon was written from memory with a false lucide-static header (real file differs); UI-thread disk read of preview text. Sent back for fix + merge of f27-int. Agents also told: never write vendored files from memory.
- 2026-12-16: verify -bench=false of f27-int d3cf6efc (cli, inline, snippets, scratchpad, packers) green. Bench pending (agents running).
- Sticky review: Scopes() ~5 ms per keystroke on big files (key p99 budget 8 ms) -> debounce/off keystroke path; PL 'Przyklejone przewijanie' -> 'Sticky scroll'; merge f27-int. Sent back.
- f27-bookmarks merged (708fbce8): real Lucide icon, background preview reads. Open: Cmd+Alt+Shift keys on macOS untried; rename via ask strip. Started f27-history (item 9). Load-flaky seen: TestAsmLinearLocals.
- f27-capture merged (5a9bcc64): own streaming GIF writer, PNG sequence; Frame Capture was not a screen grab. Follow-up f27-capture-real: real-VICE test + measured fps.
- Sticky fixes ok (scopes debounced >2000 lines, 104 us/keystroke at 30k lines; PL 'Sticky scroll'). Merge into f27-int conflicted in code (input.go, menu.go) after bookmarks/capture: sent back to agent.
- f27-capture-real merged (dbda2fe8): TestRealRecordAnimation passes; ~46 fps for 50 requested (21.8 ms/frame). Started f27-macros (item 10).
- f27-sticky merged (3af6e604). Started f27-mcp (item 11).
- f27-history merged (8d0dd8f9): pre-save text kept in memory (stat only on UI thread), discardHunk keeps a version (untested). Started f27-routines (item 12).
- f27-mcp merged (5932f0db). Smoke test with the real binary: works, untrusted refused; bug: stdin EOF drops in-flight responses -> f27-mcp-eof. Macros: remerge + manual renumber (9.4 clash) sent back. Started f27-assetdiff (item 13).
- f27-mcp-eof merged (7be47cd4): real binary now answers all pending calls after EOF (checked by hand).
- f27-macros merged (c586984e), manual 9.1-9.5 in order. Started f27-zpalloc (item 14).
- f27-routines merged (edaf918e): 10 routines, ACME/64tass byte-identical to built-in; not run in VICE -> f27-routines-vice. Started f27-lsp (item 15).
- f27-assetdiff merged (678ca50b). Follow-up f27-assetdiff-fix: real UI paths, Compare with HEAD pair, renames, Petmate font, screen reader names.
- f27-assetdiff-fix merged (b0327a72).
- f27-routines-vice merged (77b7c298): 9 routines pass in real VICE; mouse and real key wiring unverified. OPEN OWNER QUESTION: SID noise test uses -sounddev wav into a temp file (dummy does not clock SID) vs CLAUDE.md rule 'VICE in tests runs with -sounddev dummy'. Started f27-dap (item 16).
- f27-zpalloc merged (0c78c03c). Follow-up f27-zpalloc-real (real acme/64tass/ca65/cc65). Started f27-flow (item 17).
- f27-lsp merged (f335aef0): checked by hand in headless nvim 0.12 (hover works). Follow-up f27-lsp-docs (nvim version, VS Code/Zed/Helix snippets checked against docs, nvim test). f27-zpalloc-real merged (fab8a019); follow-up f27-zpalloc-cc65 (zp mode for cc65 via zpsym).
- f27-zpalloc-cc65 merged: cc65 zp vars via zpsym + generated vars.s, proven 2-byte zp store with real cl65.
- f27-lsp-docs merged (0d48184d): VS Code snippet fixed to glspc settings from its package.json; nvim test of the manual snippet. Started f27-loaders (item 18).
- f27-dap merged (affab43d): real VICE DAP session test passes; editor configs untested. Removed stale duplicate allocator CHANGELOG entry.
- f27-flow merged (fb736207). Started f27-vicxray (item 20, go-architect on sonnet, phased).
- Owner 2026-12-16: allowed -sounddev wav into a temp folder for the SID noise test; CLAUDE.md updated.
- f27-loaders merged (62809767): Spindle 3.1 (MIT) integrated; Sparkle (format needs PDF manual) and Krill (library, no disk builder) not. Follow-up f27-loaders-real: build spin in temp dir, real tests + VICE.
- f27-loaders-real merged: real spin 3.1 (built in temp dir) + VICE boot test pass on macOS.
- f27-hardware merged: TeensyROM serial (pty test), SD card copy, OpenCBM d64copy; no real hardware tried.
- f27-vicxray merged (d4c08306): all 20 roadmap items in f27-int.
- Full verify (with bench) 2026-12-16: all tests pass; bench first run cold start 483 ms (load noise: reruns 272-316 ms, same as v1.4.0). Idle CPU regressed: 0.30-0.76 % vs v1.4.0 0.02-0.10 % (budget 0.5). Agent f27-idle investigating.
- f27-idle merged (778319e6): no app idle work found (quiet machine: f27-int and v1.4.0 both ~0.02 % idle CPU, 0 fps); spikes are OS window events under load. Added TestNoWakeWhileIdle.
- Full verify 778319e6: all PASS (test 6519, gioui 111, race 1529); bench SKIPPED (display asleep). Rerun bench with the screen awake.
- Bench 2026-12-16 (screen awake, 778319e6): all budgets ok except idle CPU, which is intermittent: 2 of 12 runs over (0.81 %, 1.36 % with 0.10 fps = one stray frame); other runs 0.03-0.12 %. v1.4.0 in the same interleaved runs: 0.03 % every time. Suspect: startup wakes (applyTheme, snippetsReload) landing in the idle window when startup is slow. Not fixed.
- f27-idle2 merged: no wake for unchanged theme before first frame or empty snippet load. Remaining idle spikes are OS window events (both builds).
- f27-idle3 merged (62dc876a): idle wake tests settle on gutter/gitdiff Busy(), 100/100 and 40/40 race passes.
- Full verify 62dc876a with bench: ALL PASS (test 6520, gioui 111, race 1529, bench ok).

## Audit loop for 1.5 (owner 2026-12-16: audit until clean, then release 1.5.0 and push to GitHub)
- Audit 12 started: A editor features (f28-audit-a), B tools/views (f28-audit-b), C CLI/MCP/LSP/DAP + whole app + docs (f28-audit-c). Reports in docs/audit/audit12-area-*.md.
- Audit 12 results: A (47c4062c) BUG 2 PROBLEM 1 PROPOSAL 3; B partial (e17016f2) PROBLEM 5 PROPOSAL 4; C partial (44375654) PROBLEM 2 PROPOSAL 7. Fix agents f28-fix-a/-b/-c running. Not yet audited (carry to audit 13): menus/palette/Settings/Tools, README table, manual TOC, CHANGELOG, spec sync; keyboard/focus/screen reader of 1.5 dialogs; 4K; idle with Flow/X-ray open; Windows paths in sdcopy/teensyrom; Tools URLs.
- Audit 12 fixes merged: C 90608fb5, B 99ec2370, A f4dece3e. Full verify f4dece3e: PASS (test 6552, gioui 111, race 1529); bench SKIPPED (display asleep) — rerun before release.
- Audit 13 started (f29-audit-a/b/c from f27-int f4dece3e): re-check of audit 12 + its unchecked parts.
- Audit 13: A (a7bcbca1) P3 S1 +side; B (2b9c2df2) P8 S8; C partial (46a11928) P5 S3. All fixed: C 7569ed60, A e194b533, B 3e48996c. Full verify 3e48996c with bench: ALL PASS (test 6580, gioui 111, race 1530, bench ok).
- Audit 14 started (f30-audit-a/b/c from 3e48996c). Carry: settings dialog reads settings after each write on UI thread (pre-1.5); semantic tree loses non-first top-level nodes (Gio or ours?).
- Audit 14: A (d1f0b119) P3; B (16173c06) P2 S3; C (64bd38dc) P4 S7. BUG 0 everywhere. Fix agents f30-fix-a/-b/-c running.
- Audit 14 fixes merged: A 7e8f7f9a, C 834f24ae, B aee2acf5. Full verify aee2acf5: tests PASS (6587/111/1530) but bench idle CPU OVER (1.41 %); interleaved vs 3e48996c confirms regression (2 of 3 runs over, 1.1 fps). Sent back to the B agent (f30-fix-b2).
- f30-fix-b2 merged (9cbdbedb): settings reload wakes only on visible change; idle 0.02-0.04 % vs prev 0.02-0.03 %. Full verify 9cbdbedb with bench: ALL PASS (6588/111/1530).
- Audit 15 started (f31-audit-a/b/c). Carry: tracker ProgramFor stat on click (UI thread), startup settings read.
- Audit 15: A (f4fe7baa) P2 S2; B (6631e77b) P0 S1; C (bc17829e) P2 S3. BUG 0. Merged fixes: A 8815192e, B da5978ac. After merges: flaky TestSettingsClickOnlySelectsDoubleClickActs (writes after TempDir cleanup) and failing TestToolsTypedPathSaved (async save) -> f31-fix-a2 (harness waits for bg work). Fix C running. Then audit 16.
- Audit 15 fixes all merged (C ebb26b07, harness e62cde8f). Full verify e62cde8f with bench: ALL PASS (6593/111/1530, bench ok).
- Audit 16 started (f32-audit-a/b/c). Stop condition: no BUG and no PROBLEM in all three.
- Audit 16: A (303ea749) P2 S1; B (1429fa60) P1; C (038f2084) S1. BUG 0. Merged: fix A 5d765923 (bookmarks+breakpoints follow renames, harness flush in constructors, user names not reworded), fix C 7b917afa (refused DAP condition stays unverified, CLI follows system language), fix B fb0aa1e1 (Git panel wraps at 600 px). Follow-ups running: a2 local history follows renames; b2 branch tooltip + banners narrow; c2 DAP hit condition/logpoint + TestMessagesUsed flake. Then full verify, audit 17.
- Audit 16 follow-ups merged: c2 9705e4b8, b2 d47526a7, a2 9ef1b5b9 (local history follows renames), fix-t f3656fb1 (history flush on close + test cleanup; leak check median of last 3). First full verify: RAM no project 75.31 OVER; interleaved bench base e62cde8f 69.3-70.4 vs new 68.7-72.0 MB, so load noise. Rerun f3656fb1: ALL PASS with bench (6605/111/1531).
- Audit 17 started (f33-audit-a/b/c).
- Audit 17: A (5c234181) P2; B (eea358de) P3 S6; C (1f40311e) BUG1 P2 S5. Merged: fix C 6a7fc891 (repairable breakpoint settings, PL terms: zakładka w kodzie, strona zerowa, instrukcja, stacja; docs), fix A 68f1d000 (pagezero.toml follows renames, Git refresh), fix B 194cc216 (narrow layouts, plain status messages). Full verify 194cc216 with bench: ALL PASS (6628/111/1535).
- Audit 18 started (f34-audit-a/b/c).
- Audit 18: A (332a147a) P1 S2; B (15853ae9) P5 S4; C (de1c4750) P2 S5. BUG 0. Merged: fix A cfce6064 (debug info follows renames; vars.toml out, gametest snapshot), a2 9a592158 (status for skipped side files, warn on tests/ or vars.toml rename), fix B dfdb588a (tooltips wrap, Examples/editors at 600, Open Settings actions, one modal), fix C 084c869f (refused edits leave VICE, tabs "zakładka", real plurals incl. inline [[Key:one|other]]). Removed stray verify-c.txt 27445ed5. Full verify 084c869f with bench: ALL PASS (6648/111/1540).
- Audit 19 started (f35-audit-a/b/c).
- Audit 19: A (2b64ac69) P3; B (903f89a5) P3 S3; C (5c0d61c7) P3 S5. BUG 0. Merged: fix B 1525a973 (Ultimate rows, keychain password, toast gate, scrollable lists), fix A dde9488c (one rename event, all path holders, copies not shared mutation), fix C 0b937776 (no "(s)", karc stem, plural templates before substitution + cache, docs). Full verify 0b937776 with bench: ALL PASS (6666/111/1540). Known leftover: PL double period after "samodzielnie" in Tools.
- Audit 20 started (f36-audit-a/b/c).
