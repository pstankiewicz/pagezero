# Audit 3, area B: build, run, debug (PageZero after audit fixes, worktree f14-int)

Method: read code in internal/ui, internal/ide; CHANGELOG Unreleased; ran screenshot tests (PZ_SHOTS, dark/en) into audit3/shots-b/. No VICE run (no tests started VICE). Line numbers = current f14-int tree. "unverified" = read only, not run. Old counts are from audit2/area-b.md; "proposed" = count the old audit proposed.

## Key findings (read first)

1. BUG (confirmed by reading code, not run): the Apply-refused strip's "Restart Program" starts the OLD build. Restart builds nothing (ide/controller.go:723-731, ide/vicecomfort.go:129-149), and a refused apply never replaces `l.res` (ide/hotreload.go:621 sets it only on success). So the documented flow "layout changed -> Restart Program" (manual.md:3255, 3267; ui/vice.go:70-72) reruns the program without the user's edit. Same in debug since Restart now works there.
2. Restart under debugger works now (vicecomfort.go:140-143, restartDebug), but it is still only "Build > Restart Program": no key, not in the Debug menu, not on any toolbar. "Restart Debugging" as a visible command is not done.
3. Debug menu shrank to 22 rows (menu.go:403-418) and fits a 640 px window; menu scrolling still exists (menu.go:1124-1153). But the Debug menu has no Stop, no Restart, no Apply Changes (Stop/Restart/Apply live only in Build, menu.go:396). Every submenu command (profiler, coverage, snapshots, timeline, reverse) now costs 3 clicks from the menu instead of 2.
4. Apply Changes is a button of the DEBUG toolbar only (debugbar.go:100-ish). A plain Run session still shows Run/Debug/Build/Stop (toolbar.go:58-79): no Apply, no Restart. The most common edit loop is still hidden behind Alt+F5.
5. Debugging from the editor landed: Run to Here, Edit Condition (gutter + editor menu), Add to Watch, Break When Changed (debug_editor.go:35-52), hover values and a registers note at the stop line. Tasks 11, 14, 15, 32 are mostly closed. Gaps: no cold-start "Debug to Here", no ignore-count/log item, no syntax hint in the condition prompt, no logpoint marker.
6. Memory: in-place hex/PETSCII editing (dock_memedit.go), resizable dock (dock_split.go), collapsible registers column. Live-preview still has no Settings toggle; hot_reload_on_save still has no UI; dock panels still have no keys.
7. Failed build: caret jumps to the first error, toast dropped when Problems is open (commands.go:99-104, toast_route.go:34-39). Done. Panel never closes by itself after a clean build.
8. Untouched since the last audit (Not done): Ultimate menu grouping and failure toast, MEGA65 Windows modal on every Debug start (commands.go:236-247), step button order, snapshot naming/ellipsis, @test gutter run, game-test Stop Recording button, heat map layout, VIC/timeline merge, drive-code UI, BASIC defaults, "Debug: Switch Target" label (en.toml:2445), stopwatch noise line (dbg_stopwatch_none), F5-while-running silence (debug.go:84-92), no raise of PageZero on stop.
9. Possible BUG (unverified, probable): splitter drag double counts when 2+ Drag events arrive in one frame (dock_split.go:63-69, `cur = set(cur - dy)` reuses `cur` but `dy` is relative to the same press and the same frame origin). The test feeds one event per frame (dock_split_test.go:36-41).
10. i18n: all 149 new en keys have a pl twin, none identical to English. Hard-coded: `expansionLabel` returns "none" / "+8k" (machine_sel.go:72-77), shown English in PL.
11. Discoverability: splitter is a 5 dp bar with no grip until focused (dock_split.go:101-103); the registers collapse button is a small chevron; Memory edit has no hint that a click edits except an underline-less hover.
12. Counts: Done 5, Partly 13, Not done 15, Regressed 0 (of 33 tasks). 1 confirmed BUG, 2 unverified.

## Status per task (old count -> new count; proposed)

Notation: key = chord, click = mouse click.

1. Build and run (C64, VICE). DONE. Old 1 key/click; proposed same + target visible; new 1 key/click. Tooltip says "Run builds: main" (toolbar.go:303-307, en.toml:3669). Focus still goes to VICE (not in proposal as a hard item).
2. Fix build error and rebuild. DONE. Old build + F8 + fix + build (3 keys); proposed 2; new 2 (Ctrl+F5, fix, Ctrl+F5). commands.go:98-100 jumps to first error; toast suppressed (toast_route.go:34-39). Left: panel stays open after a clean build; status has no "F8 next" hint.
3. Build only. NOT DONE (n/a proposal). Old 1; new 1 idle. Build button still absent while debugging (toolbar.go:58-60 uses debug items).
4. Pick target/machine/emulator. PARTLY. Old 2 clicks; proposed 2, no surprise window; new 2 clicks for target/Ultimate, 3 clicks (chip, Machine, item) for machine. Selector now always a menu when a project is open (toolbar.go:364-396); pin/Ultimate restored from session (commands.go:159). Not done: Run button label stays "Run" when Ultimate is on (toolbar.go:62-64 only swaps the command); implicit project (no toml) with a non-VICE machine and one target opens Tools directly (canEditMachine false, machine_sel.go:23).
5. Run on Ultimate. NOT DONE. Old 3; new 3. Three Ultimate items still flat in Build (menu.go:396); KindUltimateFailed has no toast (toast_route.go:30-52).
6. VIC-20/Plus4/C128. DONE. Old 1 key (switch = toml edit); new switch = 3 clicks (machine_sel.go:30-53, project.SetMachine). Writes pagezero.toml minimally; refuses with message when toml tab is open (machine_sel.go:86-90) or unsafe (en.toml:3674).
7. X16 / MEGA65. NOT DONE. Old 1 key (+1 click modal on Windows every Debug start); new same (commands.go:236-247, no per-session memory).
8. Apply Changes. PARTLY. Old 1 key (+1 click refused); proposed 1 click/key discoverable; new 1 key or 1 click, but only in debug. Done: toolbar button in debug bar, Restart under debugger. Not done: Apply/Restart in plain-run toolbar, refusal text still has no "what to change". BUG: see Key finding 1.
9. Auto-apply on save. NOT DONE. Old 0 steps after toml edit; new same; no Settings checkbox, no indicator (no hits for hot_reload_on_save in ui/).
10. Breakpoint and inspect A/X/Y. PARTLY. Old 1 click + F5 + 1 click back (3); proposed 2, 0 window switches; new still 3 but A/X/Y/SP/flags show dimmed after the stop line (debug_editor.go:299-313, shot pagezero-dark-en-debug.png) and hover shows byte/word values. Not done: raise PageZero on stop (no window raise anywhere), stopwatch line "no count at this stop" still printed (dbg_stopwatch_none, dock_regs.go:387).
11. Conditional breakpoint. PARTLY. Old 4-5 interactions; proposed 3; new 4 (right-click gutter, Edit Condition, type, Enter), 0 panel switches, works with no session (debug_editor.go:75-91). Missing: syntax hint, ignore count, log message, popup validation.
12. Logpoint. NOT DONE. Old 4-5; new 4-5 (Breakpoints panel). No gutter marker, no badge.
13. Step order. NOT DONE. Step Into still first (debugbar.go:100-105).
14. Run to cursor. PARTLY. Old 2; proposed 2 + cold start; new 2 (right-click, Run to Here; disabled when not stopped, debug_editor.go:46). "Debug to Here" from cold start missing.
15. Watch a location. PARTLY. Old 2 clicks + type + Enter; proposed 3 interactions, no typing; new 3 (select word, right-click, Add to Watch / Break When Changed). Not done: Memory tab right-click, live update while running. Add to Watch gives no feedback (debug_editor.go:99-106: no status, dock panel not shown). Watch cells editable with underline (changelog).
16. Memory edit. PARTLY. Old 6+ (2 clicks + address prompt + byte prompt); proposed ~5; new: open Memory 2 clicks, address (click, type, Enter) still a prompt, byte = click + 2 hex digits, cursor advances (dock_memedit.go:92-114). Dock resizable. Not done: live-preview toggle in Settings; no Page keys.
17. Registers. PARTLY. Old 1 click + typing; proposed slim strip; new unchanged edit path; column collapses to a strip (dock_regs.go:146-176, dock.go:533) and choice saved (shell.go:549). Registers still not in status bar; stopwatch/reason text noise stays (shot debug.png).
18. Reverse debugging. NOT DONE. No Undo Last Step; absent buttons still unexplained (debugbar.go:110-118).
19. Snapshots. NOT DONE. dock snapshot code untouched; shot snapshots-tab.png unchanged.
20. Profiler. PARTLY. Old ~4; proposed 3; new ~4. Done: "Reset" wording (profile.go prof_btn_reset), heat legend (profile.go profileLegend; "hot" touches the right edge in profiler-after-session.png). Not done: "counting since start" note, single Profile button, status "Ready  Stopped" duplicate, menu item text is "Start or Reset Profiler" (en.toml:1433) inside a submenu now.
21. Raster / VIC capture. NOT DONE (files untouched).
22. Rebuild/restart while debugging. PARTLY. Old 2 keys (Shift+F5, F5) or 1; proposed 1 key + button; new: Restart Program works (no key, Build menu only) or Alt+F5 / Apply button. F5 while running is still silent (debug.go:84-92). Restart does not rebuild (a changed source restarts the old PRG).
23. Drive code. NOT DONE. Still toml-only.
24. Heat map. NOT DONE.
25. Coverage. PARTLY. Old 4 clicks; proposed toggle; new 5 clicks from menu (Debug > Code Coverage > Start, Stop likewise) because of the submenu. Warning added (coverage.go: cov_resets, tooltip). No Record toggle.
26. Debug menu. DONE. Old 49 rows; proposed ~20; new 22 rows incl. separators (menu.go:403-418), no overflow at 640 px, scroll code kept. Left: "Debug: Switch Target (Computer / Drive)" prefix label (en.toml:2445); Stop/Restart/Apply absent.
27. 6502 tests. NOT DONE. 28. Game tests. NOT DONE (asmtests.go/gametests.go untouched).
29. Notifications/status. PARTLY. Done: stop message says reason once ("Stopped at $085E" left, "Reason: breakpoint src/main.asm:69." middle). Not done: "Ready  Stopped" after session (shot profiler-after-session.png), toasts still bottom-right over dock actions.
30. Dock navigation. NOT DONE. No panel/group keys.
31. Dock sizing. DONE. Old fixed 11 rows; new drag/double-click/Up-Down, saved with the session (dock_split.go, shell.go:549). Remaining: discoverability (see Visual), possible drag bug.
32. Locals/Variables/hover. PARTLY. Hover value for labels/addresses (debug_editor.go:182-216). C locals and variables in hover: not done (addrAt uses DebugInfo.Lookup of symbols and memory refs only).
33. BASIC/cartridge. NOT DONE.

Visual section of old audit: stopwatch line text, registers noise, step order, Ready/Stopped duplicate, heat-map and VIC pseudo-buttons, snapshot cut notes: all unchanged. Fixed: legend for heat colours, status stop duplicate.

## New problems

Inconsistency / discoverability
- N1. Debug menu has no Stop, Restart Program or Apply Changes; the debug toolbar has Stop and Apply but no Restart. Three places, three different sets (menu.go:396 vs 403-418 vs debugbar.go).
- N2. Plain-run toolbar has no Apply/Restart, the debug toolbar has Apply. The same session type (running VICE) therefore offers different buttons depending on Run vs Debug.
- N3. Mac: the Debug-menu chord for Start Debugging shows "⇧R" in menu_debug.png while other chords show ⌥⌘O; unverified whether the Cmd glyph is missing or dim. Check keyglyph path.
- N4. Submenu parents in Debug (Reverse, Snapshots, Profiler, ...) are not greyed when every child is disabled (no session), so the user opens a submenu to find all items grey (menu_debug.png).
- N5. Selector "Video standard (all projects)" writes a user setting from a project menu; status "Video standard: NTSC" does not say it applies to the next start (en.toml:3677). A running VICE keeps the old standard.
- N6. `expansionLabel` English "none" in PL (machine_sel.go:72-77). Machine/expansion menu is absent without pagezero.toml with no explanation.
- N7. Edit Condition prompt: label only "Condition (empty for none):" (en.toml:124), no syntax; menu item "Edit Condition..." creates a breakpoint as a side effect on Enter even when the line has no instruction (uses ctl.ToggleBreakpoint, same as the gutter, so consistent).
- N8. Add to Watch: silent success (debug_editor.go:99-106). Break When Changed: silent (debug_editor.go:109-118), no gutter or panel focus; enabled while the program runs (d != nil only), unverified what the monitor does then.
- N9. Registers collapse state is global (dockRegsHide) for all panels incl. those where the column does not fit; the strip appears only where it would fit (dock.go:533).
- N10. Memory edit: no blur handling. Clicking back into the editor leaves `me.on` true and the cursor highlight stays (dock_memedit.go:195-200 handles FocusFilter but the switch ignores key.FocusEvent). Cosmetic, unverified. Tab toggles hex/PETSCII inside the edit, Escape leaves: fine but not advertised.
- N11. Hover value for a label of a drive-code file while the Computer is the target reads computer memory at the drive address (memread.go:65 only blocks when the drive is the target). Misleading, unverified.
- N12. Restart does not rebuild: after any source edit, Restart Program (menu, palette, refusal strip) reruns the previous PRG. Name suggests otherwise.
- N13. State not remembered: ignore-count/log items n/a; Ultimate/pin and dock height are remembered (commands.go:159, shell.go:549). The acknowledged MEGA65 warning and the Profiler "Reset" choice are not.

Possible BUG (unverified, probable)
- BUG? Splitter drag overshoot with several Drag events per frame (dock_split.go:63-69): `cur` accumulates while `dy` is measured from the press in an unchanged frame origin; two events with dy=-10 and -15 give +25, not +15. Repro: drag the dock bar fast with a high-rate mouse; the dock jumps ahead of the pointer. Needs an interactive check.

Confirmed BUG
- BUG (confirmed by code reading): Restart Program after a refused Apply starts the old build. Repro: Run a program, insert an instruction in the source, Alt+F5 -> strip "Not applied: ..." -> click "Restart Program": VICE restarts and runs the pre-edit PRG, no build runs. Evidence: ui/vice.go:70-72 (strip button -> restartProgram), ide/controller.go:723-731 (Restart swaps buildFn for the last result), ide/hotreload.go:621 (l.res updated only after a successful apply), docs/manual.md:3267 (tells the user to use Restart Program for this case). Same under the debugger (ide/vicecomfort.go:152-168 uses l.res.Output).

## Proposals for still-open long paths

P1 (S). Make Restart build first when sources changed: in `Restart()`, if the strip came from a refusal (or always), run the normal build and then restart; at least update `l.res` from the refused apply's build result. Fixes the BUG. Also add Restart to the Debug menu and as a toolbar button next to Stop in both toolbars (S). New count for "change code, test again": 1 click.
P2 (S). Put Stop, Restart, Apply Changes in the Debug menu top group (keeps ~25 rows); grey submenu parents with no session.
P3 (S). Plain-run toolbar: add Apply (and a Restart chevron) when `SessionRunning()` (toolbar.go:toolbarItems). New count task 8: 1 click, discoverable.
P4 (S). F5 while running: status "Already running. Pause: F6"; raise PageZero on a breakpoint stop (setting, default on). Task 10 new count: 0 window switches.
P5 (S). Reorder step buttons Over, Into, Out; rename "Debug: Switch Target"; stop printing "stopwatch: no count" when empty; hide "Stopped" next to "Ready".
P6 (S). MEGA65 Windows warning: ask once per IDE run (commands.go:236). Ultimate failure toast with "Test connection"; group Ultimate items in a submenu.
P7 (M). Gutter/editor: ignore count and log message items in the gutter menu, syntax hint line in the condition prompt, logpoint marker. Task 11/12 new count: 3.
P8 (M). Debug to Here from cold start (one-shot breakpoint + start): task 14 from 4 steps to 2.
P9 (M). Snapshot save with inline pre-filled name, ellipsis and tooltip for notes (task 19, from 1 key + 2 clicks to 2 keys).
P10 (M). Settings checkboxes: Live preview and Auto-apply on save, plus a status chip when auto-apply is on (tasks 9, 16c).
P11 (M). Single "Capture frame" button for timeline + VIC (task 21); heat map segmented control and no registers column (task 24).
P12 (M-L). Panel keys (Alt+1..5 for groups) and a Variables umbrella panel (task 30); gutter run/pass/fail icons on `@test` lines and a Stop Recording toolbar button (tasks 27, 28).
P13 (S). Drag fix: compute the new height from the press height and the drag position in the same frame, not from the running `cur`; give the splitter a visible grip (three dots) on hover.

## Screenshots

audit3/shots-b/pagezero-dark-en-debug.png (stopped, 1280), pagezero-dark-en-debug-600.png (600 wide: labels drop, group row icons only), dbg-pl-stopped.png (PL), menu_debug.png (Mac glyphs, new 22-row Debug menu), profiler-after-session.png (legend, "Ready Stopped"). Not produced: Memory edit cursor, splitter, selector menu (no existing shot test covers them).
