# Audit 4, area B: build, run, debug (worktree f15-int, HEAD 8d9a26c9)

Method: read code (internal/ui, internal/ide, keymap), ran `go test ./internal/ide ./internal/ui ./internal/i18n` (all green, ui 66 s), ran the existing screenshot tests into audit4/shots-b/ (dark, en) and looked at dbg-en-stopped, menu_debug (Mac glyphs), vic-en-640, snapshots-tab, profiler-after-session. Wrote a throwaway keymap collision test via `go test -overlay` (nothing written to the repo). No VICE was started. "unverified" = read only.

## Key findings (read first)

1. Totals audit 2 (33 tasks): Done 29, Partly 4 (8, 19, 27, 33), Not done 0, Regressed 0. Audit 3 area B: 1 confirmed BUG fixed (Restart after refused Apply), 1 probable BUG fixed (splitter overshoot), N1-N13: 10 Done, 2 Partly (N7, N13), 1 Not done (N9, cosmetic); P1-P13: 12 Done, 1 Partly (P9). Wave 4-9 track B: every item implemented; only leftovers are in the list below.
2. One confirmed BUG: snapshot list time column is cut ("2026-12-13 18:..."), the hour and minute are unreadable (ui/vice.go:332 wTime=16 for a 16-char text; seen in snapshots-tab.png).
3. Keymap: no collisions. A temporary test over vscodeBindings and jetbrainsBindings, Win/Linux and Mac, found 0 chords bound to two commands. Existing keymap tests pass.
4. Debug menu is 27 rows (23 commands/submenus + 4 separators), about 595 px tall: fits a 640 px window without scrolling (menu_debug.png). Audit 3 said 22; wave 4-9 added 5 rows (Drive, Options, Stopwatch, Frame Capture, Panels). The Panels submenu has about 32 rows and scrolls at 640 px.
5. Menu / toolbar / palette use one title source (cmdTitle), so names and keys match; toolbar labels are short ("Restart", "Apply Changes") but tooltips use the menu name. Exceptions: the Panels submenu rows all start with "Debug Panel:" inside the Debug menu, and menu says "Start/Stop Code Coverage" and "Start Profiler (Resets the Counts)" while the tabs say "Record" and "Profile".
6. The breakpoint syntax hint (dbg_hint_cond/log/ignore) is drawn after a 420 dp field, so in a window under about 1000 px wide it is cut to nothing (ui/gfx.go:646-668). The feature exists but is invisible exactly where the user needs it.
7. Mac still needs Fn for Pause (F6), Apply Changes (Alt+F5), Snapshot save/restore (Alt+F6/F7), Step Frame (F7); Restart Program has no key in any preset.
8. i18n: en and pl have 4080 keys each, none missing; no new identical-to-English values in track B except "Snapshot {{.N}}" (accepted loanword). Three raw OS error texts go into translated status lines: ui/machine_sel.go:114, ui/machine_sel.go:139, ui/drivecode.go:76 (`"Err": err`, not s.errText).
9. Idle CPU: no timers while idle. Live reads run only when a session is Running, the dock is visible and the Memory/Screen/Watch tab shows (ui/debug.go:363-369). The Watch tab reads at DefaultLiveHz even when live_preview is off (debug.go:354-360): VICE is paused briefly 5 times a second while a watch is shown. Design choice, check the effect on timing-sensitive programs.
10. Possible issue (unverified): Run, Debug and Build stay enabled in the toolbar while a game test is recording (toolbar.go:60-70, idle ignores s.gt.rec); the recorder owns a separate VICE, so a Run starts a second one.
11. Leftovers (small): snapshot restore after a rebuild is not warned about; snapshot delete has no confirm; refusal text of Apply Changes says why but not what to change; no cartridge defaults; stale test icon after edits above a `@test`; stale comment in ide/commands.go:110-112 ("without a build").
12. Top fixes: snapshot time column (S), hint visibility (S), Panels submenu prefix (S), Mac keys for Pause/Apply/Snapshots (S), disable Run/Debug/Build while recording (S).

## BUGs

- BUG-1 (confirmed by screenshot test run): Snapshots tab time column truncated. ui/vice.go:332 `wTime = 16`, text "2006-01-02 15:04" is 16 characters, `pp.text` ends it with an ellipsis (snapshots-tab.png shows `2026-12-13 18:…` on every row). Fix: wTime 17 and cName 18 (S). Test: assert the full time is drawn at 1280 px.

No other BUG confirmed. The audit-3 BUGs are fixed: Restart builds first (ide/vicecomfort.go:117-146, tests ide/vicecomfort_test.go:132,156,183,262; ui/vice_test.go:172); splitter uses `start` of the frame (ui/dock_split.go:55-69, test dock_split_test.go:170).

## Not done or partly done (with fix and effort)

- Task 8 Partly: refusal strip tells why (ui/vice.go:249-275) but not what to change. Fix: add one short hint per reason ("insert code at the end, or Restart") to reload_why_* texts or to apply_ask_refused. S.
- Task 19 Partly: no warning when a snapshot is restored after the source changed (progress.md wave 7 note); delete is immediate (ui/vice.go:408-415, no confirm). Fix: store build hash in the entry, show a note on restore if different; confirm or "undo" toast on delete. M.
- Task 27 Partly: gutter run icon and summary line exist (ui/asmtests.go:85-100, t65_done), but no "run all tests of the project" (still needs an assembler file focused, asmtests.go:63-72), no Tests filter in Problems; icons go stale after edits above (marks keyed by line, asmtests.go:97-105). Fix: key marks by test name, or clear on edit. S-M.
- Task 33 Partly: BASIC opens on Variables and hides registers (ui/debug.go:261, dock_regs.go:177); cartridge defaults not done (wave 8 note). S.
- N7 Partly: condition prompt has the hint but it is cut at narrow widths (see key finding 6); Edit Condition with empty text still creates a breakpoint (debug_editor.go:247-249). Fix: put the hint on its own line under the field or in a tooltip; do not create a breakpoint for an empty value. S.
- N9 Not done (cosmetic): registers collapse state is global.
- N13 Partly: Profiler "Reset" choice is not remembered (nothing to remember now that the toggle is one button). Close.
- Mac keys without Fn: Pause, Apply Changes, Snapshot save/restore, Step Frame; Restart Program has no key anywhere. Fix: Cmd+Alt alternatives in macDebugKeys (check against Cmd+Alt+letters in use: O I U E K T 1-5, R in JB). S.
- Dock panel hint text on VIC lines at 640 px is still cut with an ellipsis and the buttons (Capture frame, Cancel, Clear, Only writes, Copy) are boxed text (vic-en-640.png). Done in function, unfinished in looks. S-M.

## New problems (introduced or left by waves 4-9)

Consistency
- Debug > Panels: all ~21 rows read "Debug Panel: Registers" etc. (en.toml:3966-3991) inside the Debug menu, and the Panels submenu is ~32 rows (5 groups, separators, 21 panels), so it scrolls at 640 px. Fix: a short title for the menu (cmdTitle variant for menu use, or "Registers"), keep the long one for the palette. S.
- Debug menu has "Start Debugging / Continue" and "Continue" as two rows; Continue has no key on the VS Code preset (F5 belongs to the first) and the toolbar quietly uses CmdDebug for its key (ui/debugbar.go:88-92). Fix: drop the second row when it has no key, or bind it. S.
- Menu says "Start Code Coverage"/"Stop Code Coverage"/"Start Profiler (Resets the Counts)"; tabs say "Record" and "Profile" (en.toml:1483, 1492, 1497, 1444). S.
- Plain-run toolbar and debug toolbar offer different sets (plain: Stop, Restart, Apply Changes; debug: Continue/Pause, Stop, Restart, steps, Apply, Build) - intended, now consistent with the menu (menu top group Debug, Continue, Pause, Stop, Restart, Apply).
- Context menu names differ from commands by design: "Run to Here" / "Debug to Here" (menus of the editor and gutter) vs "Run to Cursor" / "Debug to Cursor" (Debug menu, palette); same keys shown only on the Debug menu. Acceptable, mention in the manual.

i18n
- Raw OS error text in translated lines: machine_sel.go:114, machine_sel.go:139, drivecode.go:76 (rawerr_test only counts `.Error()` calls and misses `TF(... "Err": err)`). Fix: s.errText(err). S.
- Checker texts for conditions are English; common forms are mapped (debug_editor.go:150-215), the rest is shown as written (known, allowlisted).

Half-done or doubtful
- Run/Debug/Build enabled while a game test records (toolbar.go:60-70; startJobNet has no `s.gt.rec` check, commands.go:262-290). unverified at runtime. Fix: set `idle` false while `s.gt.rec != nil` or ask first. S.
- Debug to Here on a line without code: the one-shot breakpoint stays unresolved (hollow) and the program just runs; no message (debug_here.go:34-60). unverified. S.
- Live Watch at 5 Hz while running (debug.go:354-360): each read pauses VICE. Consider a Settings note or the Watch reading only when live_preview is on. S.
- Profiler total line reads "3940000 cycles counted. from the last debug session" (lowercase after a period, profiler-after-session.png; prof_total + prof_prior). Fix: join with a comma or capitalise. S.
- Heat legend: the word "hot" touches the right edge of the profiler tab (profiler-after-session.png). S.
- Debug toolbar Computer/Drive 8 toggles show for any session with drive debug on; fine.
- ide/commands.go:110-112 comment for CmdRestartProgram says "without a build": wrong since wave 4. S.
- Keys: no collisions among presets (tested). Windows note: Alt+Shift+1..5 are the dock group keys; Alt+Shift is also the default input-language switch, so a Polish+English setup may flip layout on release (only when no key is pressed between, so probably harmless; unverified).

## Status list: audit 2 tasks 1-33 (old steps -> now)

1. Build and run. Done. 1 -> 1; tooltip "Run builds: main" (toolbar.go:330-340, en.toml:3864).
2. Fix build error loop. Done. 3 keys -> 2: caret jumps to the first error (ui/commands.go:110-112), toast dropped when Problems is open (toast_route.go:34-39), panel auto-closes after a clean build (commands.go:104-109).
3. Build only. Done. 1 (idle), menu only while debugging -> Build button in the debug bar (debugbar.go:107-108, test debugbar_test.go:283).
4. Target/machine/emulator. Done. 2 clicks -> 2 (target, Ultimate), machine 3 clicks instead of toml edit (machine_sel.go); Run button says "Run on Ultimate" (toolbar.go:62-64, en.toml:4148).
5. Run on Ultimate. Done. 3 -> 3, Ultimate items in a Build submenu (menu.go:428-430); failure toast with "Test connection" (toast_route.go:50-52).
6. VIC-20/Plus4/C128. Done. toml edit -> 3 clicks (machine_sel.go:30-70, project.SetMachine).
7. X16/MEGA65. Done. modal at every Debug start -> once per IDE run (commands.go:247-257, mega65Warned).
8. Apply Changes. Partly. 1 key, hidden -> 1 click/key in plain-run and debug toolbars (toolbar.go:77-81, debugbar.go:106); Restart works under the debugger; refusal text has no "what to change".
9. Auto-apply on save. Done. toml edit -> Debug > Options toggle + Settings row + status chip (debugtoggles.go:44-80, settings_dialog.go).
10. Breakpoint and inspect A/X/Y. Done. 1 click + F5 + 1 click back -> 1 click + F5, 0 window switches: raise on stop (debug.go:601-616, setting raise_on_stop default on), registers at the stop line (debug_editor.go:299-313, dbg-en-stopped.png), stopwatch noise line removed.
11. Conditional breakpoint. Done. 4-5 -> 4 (right-click gutter, Edit Condition, type, Enter), no panel switch; hint exists (visible only when wide, see key finding 6).
12. Logpoint. Done. 4-5 -> 4; own gutter marker MarkLog (debug.go:209-212), Log Message in gutter and editor menu (debug_editor.go:49-51, 128-145).
13. Step order. Done. Over, Into, Out (debugbar.go:98-101).
14. Run to cursor. Done. 2 -> 2 plus Debug to Here from cold start (debug_here.go, key Ctrl+Shift+F9 / Cmd+Alt+T, keymap.go:221-226).
15. Watch a location. Done. 2 clicks + typing -> 3 interactions, no typing (Add to Watch, Break When Changed, Memory tab right-click); Watch follows a running program (debug.go:354-360).
16. Memory edit. Done. 6+ -> about 3: address field, in-place hex/PETSCII edit, Page keys, resizable dock (dock_memaddr.go, dock_memedit.go:92-150, dock_split.go).
17. Registers. Done (alternative design). collapsible strip (dock_regs.go:146-190) instead of a status-bar strip; edit path unchanged.
18. Reverse debugging. Done. Undo Last Step command, toolbar button, keys Alt+Shift+F11 / Cmd+Alt+Shift+U; greyed Step Back with a reason when rewind is off (debugbar.go:118-135).
19. Snapshots. Partly. 1 key + 2 clicks to name -> save asks for a prefilled name, ellipsis plus tooltip for notes (vice.go:313-375); newest row tooltip shows the restore key. BUG-1 time cut; no stale-build warning; delete without confirm.
20. Profiler. Done. 4 -> 3: one Profile toggle, "counting since start" note (en.toml:1452, 1456), Reset wording, cold/hot legend, no "Ready Stopped" duplicate.
21. Raster / VIC capture. Done. 2-3 clicks -> 1 (Capture frame button on both tabs, Debug > Frame Capture, palette; profile.go:37, 71); status line says breakpoints are off (en.toml:1480). Looks still rough at 640 px.
22. Rebuild/restart while debugging. Done. 2 keys -> 1 click (Restart in both toolbars and the Debug menu, keeps the debug session, ide/vicecomfort.go:131-146); F5 while running says "Already running" (debug.go:84-96). Restart has no key.
23. Drive code. Done. toml edit -> 2 clicks ("Mark File as Drive Code (1541)" in tab menu and Debug > Drive 8, drivecode.go:35-80).
24. Heat map. Done. segmented control, Help button, no registers column (dock_heatgfx.go:214-250, heatseg_test.go).
25. Coverage. Done. 4-5 clicks -> 1 in the tab (Record toggle), 3 from the menu; warning that it resets the profiler (en.toml:1506-1507).
26. Debug menu. Done. 49 rows -> 27 rows, no scroll at 640 px (menu.go:439-457); submenu parents greyed when all children disabled (menu.go:577-591). Stop/Restart/Apply are in the top group. Label "Switch Debug Target (Computer or Drive)" without the old prefix.
27. 6502 tests. Partly. gutter run triangle, green/red result, one-test run, summary line; no run-all, no Problems filter, stale icons after edits.
28. Game tests. Done. toolbar Stop Recording and Add assertion while recording (toolbar.go:83-90); status says where the file went (gt_recorded). Open: Run/Debug/Build still enabled while recording.
29. Notifications/status. Done. stop reason said once ("Stopped at $0803" left, "Reason: breakpoint ..." middle, dbg-en-stopped.png), toasts stay above the dock (toast.go:~520 gridBottom), "Ready Stopped" gone (profiler-after-session.png shows "Ready").
30. Dock navigation. Done. Alt+Shift+1..5 / Cmd+Alt+1..5 for groups (keymap.go:208-227), "All variables" panel merges Locals, Variables, Watch (dock_groups.go:56). Panel keys still none (palette only).
31. Dock sizing. Done. drag, double-click reset, Up/Down keys, saved in session, grip on hover (dock_split.go).
32. Locals/Variables/hover. Done. hover shows byte/word value of labels and addresses and C locals (debug_editor.go:371-470); C locals in a real tool not exercised by this audit.
33. BASIC/cartridge. Partly. BASIC opens on Variables, registers hidden (debug.go:261, dock_regs.go:177); cartridge nothing.

## Status list: audit 3 area B

Bugs: Restart after refused Apply runs old build: Fixed (vicecomfort.go:117-146). Splitter overshoot with several events per frame: Fixed (dock_split.go:55-69, test :170).
N1 Done (Debug menu top group menu.go:439). N2 Done (toolbar.go:77-81). N3 Done (menu_debug.png shows full glyphs). N4 Done (menu.go:577-591). N5 Done (en.toml:3872 "applies at the next start"). N6 Done (machine_sel.go:81-87, en.toml tb_machine_exp_*). N7 Partly (see above). N8 Done (status line plus panel shown, changelog 1.3.x, debug_editor.go:99-125). N9 Not done (cosmetic). N10 Done (dock_memedit.go:210 FocusEvent). N11 Done (hover says Computer is the target). N12 Done (Restart builds). N13 Partly (MEGA65 ack once per run done; Profiler Reset n/a).
P1 Done. P2 Done. P3 Done. P4 Done (already running status, raise on stop). P5 Done (order, label, stopwatch line, Ready/Stopped). P6 Done (mega65 once, Ultimate submenu, toast). P7 Done (Ignore, Log, hint, logpoint marker; hint cut when narrow). P8 Done (debug_here.go). P9 Partly (inline name, ellipsis done; stale warning not). P10 Done (Debug > Options, Settings rows, chip). P11 Done (Capture frame; heat segmented control). P12 Done (dock keys, All variables, @test icons, Stop Recording). P13 Done.

## Status list: task_plan.md track B, waves 4-9

Wave 4: restart builds first, also under debugger, manual fixed (manual.md:3427-3430): Done. Debug menu top group, both toolbars Restart, plain-run Apply, greyed submenus: Done. F5 already running, step order, plain switch-target wording, stopwatch line, Ready/Stopped: Done. MEGA65 once per run, Ultimate submenu, test-connection toast, Run label: Done. Splitter fix and grip, Add to Watch/Break When Changed feedback: Done.
Wave 5: Build while debugging, raise on stop, step order, profiler note and toggle, Record toggle, toasts above dock, Problems auto-close, memory editor blur, drive-code hover, MEGA65 ack: all Done.
Wave 6: gutter Ignore/Log, syntax hint, logpoint marker, Debug to Here, Memory tab right-click and live Watch: Done (hint visibility issue).
Wave 7: address field, Page keys, Live preview and Auto-apply toggles with chip, Undo Last Step plus explained missing buttons, snapshot inline name, ellipsis and tooltip: Done. Stale-build warning on restore: Not done.
Wave 8: Capture frame, heat map control without registers column, drive code UI, BASIC defaults: Done. Cartridge defaults: Not done (agent proposed nothing).
Wave 9: @test gutter run/pass/fail, Stop Recording toolbar button, dock group keys and All variables, C locals in hover: Done. "Debug to Cursor" key exists now (keymap.go:221-226).
