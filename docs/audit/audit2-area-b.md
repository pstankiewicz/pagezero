# Audit B: build, run, debug (PageZero 1.3.0)

Method: read docs/manual.md ch. 8, 9, 10, 11, 12, 19 and the code under internal/ui and internal/ide. Counts are for a Windows/Linux keymap unless noted. "Click" = one mouse click. "Key" = one shortcut chord. "unverified" = not confirmed in code or by a run. Key facts found in code are cited as file:line (line numbers from the 1.3.0 tree on main).

Global facts used below:

- Toolbar when idle: Run, Debug, Build (+ Stop only while busy or a session runs). Source: internal/ui/toolbar.go:58-79. There is NO Apply Changes, Restart, Test, Snapshot or Breakpoint button on the toolbar.
- During a debug session the Run/Debug/Build trio is REPLACED by the debug group (toolbar.go:58-60, debugbar.go:85-137). So Build and Run vanish while debugging.
- Machine selector (toolbar.go:353-386) offers only: build target pin (when 2+ named targets) and VICE/Ultimate (C64 only), plus a link to Tools and Emulators. The machine itself (VIC-20, Plus/4, C128, X16, MEGA65) comes from `machine = ...` in pagezero.toml (manual 8.1); there is no UI to change it. The selector is read-only for those.
- A build starts with saveAll (commands.go:247): the editor tabs are written to disk on every Run/Debug/Build. There is no "unsaved changes" prompt, which is good.
- A failed build opens the Problems panel automatically (commands.go:99-102) AND raises an error toast "Show Problems" (toast_route.go:27-30) AND shows the status-bar text. Three signals for one fact, and none of them moves the caret to the first error.
- The debug dock is a fixed height: 11 rows + group row + panel row (dock.go:61, dock.go:423-426). The user cannot resize it.
- Gutter click only toggles a plain breakpoint (tabsview.go:171). Conditions, ignore counts and log messages are edited only in the dock's Breakpoints tab, via an inline one-line prompt (dock_panels2.go:268-283, 390-404, dock.go:188).
- The editor context menu has no debug items: providers are memory cell, Go to Definition/References, Git compare, Cut/Copy/Paste/Select All (memdoc.go:377-378, 425-431). No Toggle Breakpoint, Run to Cursor, Add Watch, Go to Disassembly.
- Menu item counts (from internal/ui/menu.go:326-430, commands only, plus separators): Edit 23, Selection 7, View 32 (with 3 submenus), Go 11, Build 19, Debug 38 commands + 1 submenu = 39 rows + 10 separators = 49 rows (Linux has one more, 50), Git 28, Tools 22, Music 10, Help 9.
- Menus DO scroll: menu.go:1029-1209 clamps to the window height, scrolls with the wheel and the arrow keys, keeps the keyboard row in view (reveal), and draws small up/down triangle strips (menu.go:833, 1205-1209). So a 50-row Debug menu does not overflow on a 640 px window; it scrolls. The issues are discoverability and length (see task 26 and Visual).

---

## 1. Build and run the current project (C64, VICE)

- Current path:
  1. With the project open and a file focused, press Ctrl+F5 (Cmd+R on Mac) or click Run in the toolbar (toolbar.go:65).
  2. startJobNet: saves all files (commands.go:247), picks the target (the pinned one, else the open file's: toolbar.go:405-415), starts the controller job (commands.go:253-264).
  3. Status bar: Building, then Starting VICE, then Running in VICE. VICE opens its own OS window and takes focus.
  4. To get back to PageZero the user must click its window.
- Count: 1 key or 1 click. 0 dialogs. 1 context switch (focus goes to the VICE window).
- Friction:
  - Run when the project has several targets uses the open file's target unless pinned. If the open file is a header or an include, the "wrong" target may build. The selector shows the machine, not which target Run will build (selectorText toolbar.go:243-259), so the user has no way to see it before pressing Run.
  - Ctrl+F5 vs F5 (debug) vs Alt+F5 (apply) vs Shift+F5 (stop): four close chords on one row. On a Mac laptop all of them need Fn (the manual admits this at ch. 19).
  - After a successful build the toast is only shown if the build took over 2 s (toast_route.go:34-36). OK, but the status says "Built in 180 ms" then immediately flips to Running; the user cannot read build size/address.
  - If the program is already running, Run starts again: it kills and relaunches VICE (controller.go:1000-1004 comment, reuse unverified). The window flickers and focus jumps. No "reuse running emulator" fast path except Apply Changes.
- Proposal: show the target that Run will build as a second line of the Run button's tooltip and in the selector tooltip ("Run builds: main"). Keep PageZero focused after Run when VICE is already open (or add a setting "Keep focus in the IDE after Run").
- New count: unchanged (1), but the target is visible before pressing. Effort: S.
- Evidence: toolbar.go:58-79, 243-259, 405-415; commands.go:238-266; shot dbg-en-stopped.png (selector says only "C64 · VICE").

## 2. Fix a build error and rebuild (edit-build-error-fix loop)

- Current path:
  1. Press Ctrl+Shift+B or Ctrl+F5.
  2. Build fails: Problems panel opens by itself at the bottom (commands.go:99-102), an error toast appears bottom right with a "Show Problems" button (toast_route.go:27-30), the status bar shows the first error text, the left status says "Build failed".
  3. The caret does NOT move to the first error and the panel does not take focus (unverified for focus; toggleProblems sets focusReq only when toggled by command, commands.go:585-591, not on auto-open).
  4. Press F8 (next problem, commands.go:595-607): selects the row and jumps to the file/line. (Or click the row: 1 click.)
  5. Fix, press Ctrl+F5 again. On success the panel stays open (nothing closes it; unverified) and the toast closes.
- Count: build 1 key + F8 1 key (or 1 click) + edit + 1 key. 1 panel appears automatically. Total overhead for reaching the error: 1.
- Friction:
  - Three separate notifications for one failure. The toast's only button duplicates a panel that is already open; the toast stays until closed (errors stay) and covers the bottom-right of the editor, where the dock's actions live.
  - The first error is not jumped to; F8 is an undiscovered step. The status message does not say "F8 goes to the first error".
  - The Problems panel stays open after the fix (unverified), consuming editor height on a 640 px window.
- Proposal: on a failed build with at least one error that has a file and line, jump the caret to the first error once (only when the focused editor has no unsaved typing in the last second), and show the status "Build failed: 2 errors. F8 next". Drop the toast when the Problems panel is already visible. Auto-close the panel after a clean build if the panel was opened by the build.
- New count: Build 1 key; caret already on the error; fix; 1 key = 2 keys per cycle (was 3). Effort: S.
- Evidence: commands.go:92-104, 585-607; toast_route.go:22-36.

## 3. Build only (no run)

- Current path: Ctrl+Shift+B (Cmd+Shift+B) or click Build (toolbar.go:67). Same notifications as task 2.
- Count: 1 key or 1 click.
- Friction: Build is a toolbar button, but while debugging it disappears (see task 22). No "Build and keep VICE" command separate from Apply.
- Proposal: none for the idle case. See task 22.
- New count: n/a. Effort: n/a.
- Evidence: toolbar.go:58-79.

## 4. Pick the build target / machine / emulator (selector)

- Current path:
  1. Click the machine selector at the right of the toolbar (toolbar.go:324-351, 395-403).
  2. If the project has 2+ named targets or is a C64 project, a menu opens: "Build target": Automatic + each target; "Run on": VICE / Ultimate; last item "Tools and Emulators". Otherwise the click opens the Tools and Emulators window directly (a different modal for the same control).
  3. Click one item. The choice lasts until another project opens (commands.go applyWorkspace sets pin back to "" and Ultimate off).
- Count: 2 clicks.
- Friction:
  - Same control opens a menu or a window depending on state. A user clicking the selector on a Plus/4 project gets Tools and Emulators with no explanation.
  - The pin and Ultimate choice are saved in the project session (setPin/setUltimate set sessDirty) but applyWorkspace first clears them (commands.go:124), so on reopening a project it reverts (code reading; unverified whether the session restores them afterwards).
  - Machine and emulator are not choosable: to run a C64 program on a C128 (C64 mode) or on another VICE version, the user edits pagezero.toml or Settings. The selector looks like a dropdown for them but is not.
  - Run on Ultimate changes what the Run button does silently (toolbar.go:66-68): the label stays "Run", only the tooltip and the selector text change to "Ultimate". A user who set Ultimate once and forgot will wonder why VICE does not open.
- Proposal: (a) make the selector always open a menu; put "Tools and Emulators..." as the last item in all cases. (b) Rename the Run button to "Run on Ultimate" (or add a small Ultimate icon) while that mode is on. (c) For non-C64 projects list the machine and emulator as read-only rows with "Edit pagezero.toml" to explain where it comes from.
- New count: 2 clicks (same), no surprise window. Effort: S.
- Evidence: toolbar.go:353-403; commands.go:124; shot dbg-en-stopped.png (selector chip "C64 · VICE" with an orange dot).

## 5. Run on Ultimate 64 / 1541 Ultimate II+

- Current path: Settings must hold the Ultimate address first (File > Settings). Then: selector > Run on > Ultimate (2 clicks), Run (1 key). Or Build > Run on Ultimate (menu.go:368, CmdRunUltimate) without the selector (2 clicks). Test the link with Build > Test Ultimate connection / Check Ultimate (also in Build menu).
- Count: 3 clicks/keys for the first Ultimate run after setup; the setup itself is a Settings dialog (not counted; unverified fields).
- Friction:
  - Three Ultimate commands (Run on, Test, Check) sit in the middle of the Build menu among VICE items (menu.go:368), with no separator before them.
  - If the Ultimate is unreachable the failure shows as an error kind (KindUltimateFailed) turning the selector dot red; the message text is in the status bar only (unverified for a toast).
- Proposal: group Ultimate commands under a submenu "Ultimate" in Build (3 items fewer in the main list) and give the failure a toast with "Test connection" button.
- New count: 3 (same). Effort: S.
- Evidence: menu.go:368; toolbar.go:81-84, 263-276.

## 6. Run a VIC-20 / Plus/4 / C128 project

- Current path: project has `machine = "vic20"|"plus4"|"c128"` (and `expansion` for the VIC-20). Run (1 key) starts xvic/xplus4/x128 (manual 8.8, 8.9). The selector chip shows the machine ("VIC-20 +8K" targetNames toolbar.go:226-240) and VICE.
- Count: 1 key.
- Friction: if xplus4/x128 are not found the toast offers "Install or Locate..." (toast_route.go:48-55), fine. But a user cannot switch the machine from the IDE after creating the project; the only way is editing the toml (no UI; unverified, no command found).
- Proposal: a "Machine" submenu in the selector that edits `machine=` and `expansion=` in pagezero.toml (with a confirmation that code is not translated). Effort: M.
- New count: 3 clicks instead of editing a file. Evidence: toolbar.go:226-240; manual 8.1.

## 7. Run on X16 or MEGA65

- Current path: same Run key; the emulator is x16emu or xemu (emulatorName, toolbar.go:213-222). Debug on MEGA65 on Windows first shows a modal "port reachable from your local network" with Continue/Cancel (commands.go:223-234) on EVERY debug start. X16 has no debugger (manual 11: "Not available for the Commander X16").
- Count: Run 1 key. MEGA65 Debug: 1 key + 1 click (modal) on Windows; plus the one-time Xemu onboarding in Xemu's window.
- Friction: the Windows modal appears every time with no "Don't ask again" (Cancel is default). The onboarding step asks the user to type in Xemu's window; the status bar is the only prompt.
- Proposal: remember the acknowledgment per session of the IDE (not persisted across restarts) so a debug loop does not nag on every F5. Effort: S.
- New count: 1 key after the first. Evidence: commands.go:223-234; manual 8.11.

## 8. Edit while the program runs: Apply Changes to Running Program

- Current path:
  1. Program runs (Ctrl+F5) or is debugged.
  2. Edit source. Press Alt+F5 (Build > Apply Changes, menu.go:368).
  3. applyChanges saves all (vice.go:30-48), builds incrementally and patches memory. Status bar says e.g. "5 bytes in 2 ranges".
  4. If refused: a strip above the status bar offers Restart Program / Apply anyway / Cancel (vice.go:69-80). Restart Program re-runs (vice.go:82-93).
- Count: 1 key. Refused path: +1 click.
- Friction:
  - No toolbar button and the Run button is not "Apply" when a session is running: the user who presses Run again gets a full restart, not a patch. The most useful command of the edit loop has the most hidden chord (Alt+F5, Fn on Mac).
  - Restart Program has no default key (keymap.go has no binding) and no toolbar button.
  - During a DEBUG session, restartProgram falls through to `startJob(jobRun)` when Restart returns ErrNoSession (controller Restart returns that for `l.dbg != nil`, vicecomfort.go:134; vice.go:88-92). So "Restart Program" from the refusal strip in a debug session starts a plain run and ends the debug session. Verify by running; if true, that is a trap (unverified at runtime).
  - Messages say why a change was refused, but not what to change ("layout moved: a label inside the program at another address"). The user must read the manual.
- Proposal: (a) when a session runs, the toolbar's Run button becomes "Apply" (split button: apply, and a chevron for Restart / Apply and Jump), labelled with its key. (b) In a debug session, Restart should restart under the debugger. (c) Refusal text gains a one-line fix: "Insert code at the end or keep sizes equal, or Restart".
- New count: 1 click or key, but discoverable. Effort: M.
- Evidence: menu.go:368; vice.go:30-93; vicecomfort.go:127-142; toolbar.go:58-79.

## 9. Auto-apply on save

- Current path: set `[run] hot_reload_on_save = true` in settings.toml (no UI found; unverified), then Ctrl+S while a program runs. Refusals only show in the status bar and Problems (manual ch. 11).
- Count: 0 steps per apply after setup; setup is a text file edit.
- Friction: no settings toggle, no indicator that auto-apply is on, so users do not know whether a save applied. A silent refusal is easy to miss.
- Proposal: add a checkbox in Settings and a status chip "Auto-apply" next to the Running state; show a brief "Applied 12 bytes" toast on each apply. Effort: S.
- New count: 0 (same), but visible. Evidence: manual ch. 11; vice.go:55-67.

## 10. Debug: set a breakpoint on a line and inspect A/X/Y when hit

- Current path:
  1. Click in the gutter of the line (tabsview.go:171) or press F9 with the caret there (debug.go:133-136). 1 click or 1 key. A red dot appears. Unsaved or fileless buffers refuse (status_bp_no_file, "A breakpoint needs a saved file inside a project.").
  2. Press F5 (debugOrContinue, debug.go:84-92): saves, builds, launches VICE, sets breakpoints, runs. VICE window opens.
  3. At the stop PageZero shows the green line and arrow in the editor, the toolbar swaps to the debug group, the dock appears at the bottom with the CPU group selected: the left Registers card shows PC, A, X, Y, SP, flags (dock_regs.go, regsColumnW).
  4. Registers are readable immediately; changed values are highlighted in the Changed colour.
  5. Window focus: VICE has the keyboard until the user clicks PageZero back (unverified for auto-raise).
- Count: 1 click + 1 key (F5) + 1 click to return to the IDE window. Panels switched: 0 (registers are in the left column of the CPU group). Dialogs: 0.
- Friction:
  - The registers column takes about 230 px of the width of the dock for every panel of CPU group; the panel to its right is cramped (dbg-en-stopped.png: Call stack empty state sits in 480 px).
  - Under the registers the column prints "breakpoint" and "stopwatch: no count at this stop" in plain monospace at all times (dbg-en-stopped.png, debugger.png, watch-tab.png, heat-tab.png). The second line is noise for most stops and wraps onto three lines.
  - The editor does not show register values next to the stopped line (no inline values/data tips), so the eyes go to the dock each time. A and X after `lda` are the first thing a 6502 user wants.
  - VICE grabs the foreground; the break occurs while the user's attention is on VICE's window. Unverified whether PageZero raises itself on a stop; the manual does not say.
- Proposal: (a) on every stop, bring PageZero to the front (setting, default on when the stop is a breakpoint) so the user lands in the editor. (b) Show a thin inline hint at the end of the stopped line: `A=$05 X=$00 Y=$FF  N Z` (same as the Registers card, changed values coloured). (c) Show the stopwatch line only when it has a number. 
- New count: 1 click/key + F5; 0 window switches. Effort: M (a, c: S; b: M).
- Evidence: shots dbg-en-stopped.png, debugger.png; dock_regs.go; debug.go:84-92, 133-143.

## 11. Conditional breakpoint (stop only when A == 5)

- Current path:
  1. Set a breakpoint (click gutter or F9).
  2. Open the Breakpoints panel: dock group CPU, then tab Breakpoints (no default key). The dock only exists during a session, so the user must start F5 first, OR use Debug > Panels > Breakpoints (palette). 2 clicks (group, then panel) if the CPU group is not selected, else 1 click.
  3. Click `Cond -` cell in the row (dock_panels2.go:267-271). A one-line prompt opens in the dock (dock.go:188) with the label "dbg_prompt_cond".
  4. Type `A == 5`, press Enter.
  5. The gutter dot turns into the conditional style (debug.go:262-266).
- Count: 1 click (gutter) + 1-2 clicks (panel) + 1 click (cond cell) + typing + Enter = 4-5 interactions, 1 panel switched, 1 inline prompt, 0 modals.
- Friction:
  - The condition syntax (VICE monitor: registers A X Y PC SP) is not shown in the prompt (only the manual). Watch expressions use a different syntax (`b($d020)`, `lo(x)`); two expression languages in one debugger. A wrong condition is only reported as an error text in the row (dock_panels2.go:258-261, 272-277), after resuming.
  - Cond/Ignore/Log live in a 75-column table that does not fit narrow docks (cDel=71): at 640 px the row is cut (not shown in shots; unverified).
  - The gutter has no right-click menu for "Edit condition", so the editor-to-dock round trip is required.
- Proposal: right-click on the gutter dot (and Shift+click) opens a small inline popup at the line: Condition, Ignore count, Log message, Disable, Delete. Prompt shows a hint line: "A X Y PC SP, ==, !=, <, >, &&". Validate on Enter via the monitor and show the error in the popup.
- New count: 1 right-click + type + Enter = 3 interactions, 0 panel switches. Effort: M.
- Evidence: dock_panels2.go:192-290, 384-404; dock.go:188; tabsview.go:171; debug.go:262-266.

## 12. Logpoint (print a message and continue)

- Current path: set breakpoint, open Breakpoints panel, click the `Log -` cell, type text, Enter (dock_panels2.go:279-285). Where does the output go? Logs are listed in the same Breakpoints panel (dock_panels2.go:200-206).
- Count: same as task 11 (4-5).
- Friction: output is in the dock panel the user is probably not looking at while the program runs. No gutter distinction between breakpoint and logpoint (unverified: gutter marks have only cond/plain/drive variants, debug.go:240-270).
- Proposal: logpoint marker (diamond) in the gutter and a count badge on the Breakpoints group tab when new lines arrive. Effort: S-M.
- Evidence: dock_panels2.go:200-206, 279-285; debug.go:240-270.

## 13. Step through code (over, into, out) and keep your place

- Current path: F10 / F11 / Shift+F11 (Cmd+Alt+O/I/U or the same F-keys on Mac), or the toolbar buttons Step Into, Step Over, Step Out (debugbar.go:94-109). Each step updates the green line, registers, disassembly, and changed highlights. 1 key per step.
- Count: 1 key per step. 0 dialogs.
- Friction:
  - Step Into is first in the toolbar (left of Step Over) though Step Over is the most used and has the more common key F10. Order differs from most IDEs (VS Code: Over, Into, Out).
  - macOS: F11 is Show Desktop, so the Mac keys are Cmd+Alt+O/I/U; the toolbar tooltips show them (manual ch. 11), good. But the Debug menu chords seen in menu_debug.png are rendered as `⌥⌘O`, which look dense and the real glyph order differs from the usual ⌃⌥⌘.
  - Stopped at a `jsr` in a library with no source: the stepper lands in the disassembly only (the editor jumps nowhere; unverified).
  - The step buttons are dimmed (not hidden) while the program runs (snapshots-tab.png); good.
- Proposal: reorder the group to Over, Into, Out (S), no other change.
- New count: same. Effort: S.
- Evidence: debugbar.go:94-109; shots snapshots-tab.png, dbg-en-stopped.png, menu_debug.png.

## 14. Run to cursor

- Current path: click in the editor to place the caret on the target line, press Ctrl+F10 (Cmd+F10), or the toolbar's Run to Cursor button (debugbar.go:98, debug.go:105-116).
- Count: 1 click (caret) + 1 key = 2.
- Friction:
  - Only available while stopped (enabled: stopped && file in project, debugbar.go:98) and with the caret in a file (relPath). If the user has focus in the dock, the caret is the editor's last one (not obvious).
  - Not in the editor context menu (no debug items there).
  - Starting a debug session directly at the cursor ("Debug to here") is not possible: the user must set a temp breakpoint.
- Proposal: context-menu items "Run to Here" and (when no session) "Debug to Here" (starts a session with a one-shot breakpoint). Effort: M.
- New count: 1 right-click + 1 click on item = 2 (same) but discoverable and works from a cold start (saves a breakpoint + F5 + remove: 4 steps). Evidence: debugbar.go:98; debug.go:105-116; memdoc.go:377-431.

## 15. Watch a memory location change

- Current path:
  1. Be in a session (stopped). Dock: CPU group > Watch tab (dock_watch.go:44). 1-2 clicks.
  2. Click `Add expression` (panel action at the right, watch-tab.png). Inline prompt opens (dock_watch.go:96-110, askWatch dock_panels2.go:406).
  3. Type `b($d020)` + Enter. Value shows and updates at every stop; a changed value is coloured (dock_watch.go:68-83).
  4. Step: the value updates, changed colour marks the new value.
- Count: 2 clicks + typing + Enter, then watch while stepping. 1 panel switched.
- Friction:
  - Watch is only evaluated at stops; while the program runs the panel is an empty "running" state (emptyRunning dock_empty.go:109-112), so "watch a variable change while running" requires Pause.
  - No "Add to watch" from the editor selection or from a Memory byte click (the editor context menu has none; unverified for the Memory tab). Typing `b($d020)` requires remembering syntax; the empty text shows examples (dbg_watch_empty).
  - Delete is a plain word "delete" at every row, equal weight to the value (watch-tab.png), no value history or "changed N times".
  - Edit-in-place requires clicking the expression text column (dock_watch.go:72); not visibly clickable.
  - To get a write watchpoint (stop when memory changes) the user goes to Breakpoints > [+ Watch] (another tab, another prompt grammar: read/write/exec, range).
- Proposal: (a) editor context menu items "Add to Watch" (selected expression/label) and "Break When This Changes" (write watchpoint). (b) Memory tab: right-click on a byte: "Watch", "Break on write". (c) With live_preview on, the Watch panel can update while running (it already does for Memory and Screen, manual ch. 11).
- New count: select word + right-click + 1 click = 3 interactions, 0 panel switches, 0 typing. Effort: M.
- Evidence: dock_watch.go:44-110; dock_panels2.go:406-418; dock_empty.go:109-112; shot watch-tab.png.

## 16. Look at memory and edit a byte

- Current path:
  1. Dock: Memory group > Memory (2 clicks if not already).
  2. Click the address field to go to an address (askMemAddr dock_panels.go:412-423): prompt, type `$0400` or a label, Enter.
  3. Click the byte to edit (askMemByte dock_panels.go:425-452): prompt shows hex of the byte (initial), type new bytes separated by spaces, Enter. Writes through WriteMemory.
- Count: 2 clicks + address prompt (click + typing + Enter) + byte prompt (click + typing + Enter) = 6+ interactions. Panels switched: 1.
- Friction:
  - The dock shows 11 rows (dock.go:61): 11 x 16 = 176 bytes. A normal hex editor screen shows several hundred. Wheel scrolls rows; no Page keys (unverified).
  - Edits are made through a separate one-line prompt rather than typing in place; a mistake gives only "dbg_err_value" text.
  - The Memory view shows changes since the last stop (good) but in running state it is empty unless live_preview is enabled in settings.toml (no UI toggle found).
  - Drive memory cannot be edited (manual 11.y).
- Proposal: (a) allow the user to resize the dock (drag the splitter) and make dockRows dynamic. (b) In-cell editing: click a byte, type two hex digits, auto-advance (like a hex editor). (c) Settings checkbox for live preview.
- New count: 1 click (address) + type + Enter, 1 click (byte) + type 2 digits = ~5 with no second prompt. Effort: L for (b), M for (a), S for (c).
- Evidence: dock_panels.go:364-452; dock.go:61, 423-426; manual ch. 11 (Live preview).

## 17. Inspect and set registers and flags

- Current path: the left column of the CPU group shows the cards. Click a register value to edit (editRegister dock_panels.go:229-249); click a flag cell to flip it (manual ch. 11). Drive registers are read only.
- Count: 1 click + typing + Enter for a register, 1 click for a flag.
- Friction: values in hex AND decimal side by side are good. But the column hides when the dock is under ~90 columns (manual) and then the user must pick the "Registers" panel in the CPU group; thus the same info is in two places and shifts layout. In the Chips and Memory groups the column stays (heat-tab.png, debugger.png), stealing width for the 256x256 heat map text.
- Proposal: keep registers as a slim always-on strip in the status bar or under the toolbar (PC A X Y SP NV-BDIZC in 1 line, 24 px) and free the 230 px column. Effort: M.
- Evidence: dock_regs.go; shots debugger.png, heat-tab.png, dbg-en-stopped.png.

## 18. Step back after overshooting (reverse debugging)

- Current path:
  1. The debug session records a VICE snapshot at every stop and each second while running (manual ch. 11, rewind). Toolbar shows Step Back, Step Back Over, Run Back only when `d.CanRewind()` (debugbar.go:110-118).
  2. After stepping past the wanted line press Alt+F11 (Mac Cmd+Alt+Shift+I) or click Step Back. Press again for more.
  3. To go several instructions or a whole routine: Alt+Shift+F10 (Step Back Over). To go to a line: caret there, Alt+Shift+F5 (Run Back to Cursor or Breakpoint).
  4. Or Time travel group > Rewind tab: pick the recorded point (1 click), dock row with cycle, PC, reason, source line.
- Count: 1 key per instruction. 0 dialogs. For "undo my last Step Over": 1 key (Step Back Over) if it was a JSR, else 1 key per instruction.
- Friction:
  - Back is only by instruction/BASIC line; "undo the last step" is not a single command. If the last action was Step Over of a 40-instruction routine the user needs Step Back Over, which only works when the routine "has just returned" (manual).
  - The four chords (Alt+F11, Alt+Shift+F10, Alt+Shift+F5, Alt+F6/F7) are all F-key chords with modifiers; on Mac Cmd+Alt+Shift+letter. Hard to remember.
  - Not available for X16, MEGA65, guest languages (buttons simply absent; the user does not learn why; no empty-state explanation, unverified).
  - A replay divergence says "diverged and stays where it was" with no hint on what to do.
- Proposal: add "Undo Last Step" (Alt+Backspace?) that reverses whatever the last step command did in one move (it can use the recorded point before the last stop). And when the buttons are absent, show a disabled Step Back with tooltip "Not available for X16". Effort: M for undo-last-step, S for the tooltip.
- New count: 1 key regardless of how big the last step was (was 1 to N). Evidence: debugbar.go:110-118; manual ch. 11 "Going back".

## 19. Save a snapshot and go back to it

- Current path: Alt+F6 (menu Debug > Save VICE Snapshot) saves; Alt+F7 restores newest; Debug > VICE Snapshots (or Time travel > Snapshots tab) lists. Click name or note to rename (inline), "restore"/"delete" links per row, `Save snapshot` action (snapshots-tab.png).
- Count: save 1 key; restore newest 1 key; restore older 2 clicks (group, then row link).
- Friction:
  - snapshots-tab.png: rows show full timestamp "2026-12-12 08:29:57" in the widest column; notes are cut hard mid-word with no ellipsis ("raster bar flickers af", "enemies spawn at the l"). Restore and delete are same-weight text links; delete has no visible confirm (unverified). The list is newest first but "restore" for the top row is also the Alt+F7 target without saying so.
  - Naming a snapshot requires a second click on the name afterwards; the save prompt could take the name at once.
  - The snapshot is not tied to the source version: restoring after a code change gives a program image that does not match the build (unverified; the manual says nothing).
- Proposal: Save Snapshot opens an inline name prompt (default: "Stopped at $0803 main.asm:2" or timestamp) pre-filled, Enter to accept. Truncate notes with an ellipsis and show a tooltip. Mark the restore link of the newest row with its key. Warn when the build changed since the snapshot. Effort: S-M.
- New count: Alt+F6 + Enter = 2 keys with a useful name (was 1 key + 2 clicks to name). Evidence: shot snapshots-tab.png; manual ch. 11 "Snapshots".

## 20. Find the hottest routine (profiler)

- Current path:
  1. Start a debug session (F5). The profiler is already counting (manual ch. 12) though the user does not know.
  2. Let the program run, then Debug > Stop Profiler and Show Result (menu, no key; 2 clicks) or the Profiling group > Profiler > Stop button (2 clicks: group, button). Or Show Profile So Far (Snapshot).
  3. Read the table: routine, cycles, percent, calls, defined-at (profiler-after-session.png). Click a column to sort; click a row to open the source. The editor gutter shows heat bands.
  4. Copy as CSV via a button.
  5. After Stop (end of the debug session) the results stay; Start/Stop/Snapshot buttons are greyed.
- Count: F5 + wait + 2 clicks to see the result + 1 click on the row to open source = ~4 interactions. 1 panel switched.
- Friction:
  - Profiler is invisible: nothing in the UI says the profiler is already running from the session start. The menu says "Start or Restart Profiler", and Stop and Show Result. A new user will press Start (which RESETS counts, manual ch. 12) and lose data.
  - The editor heat is painted as full-line brown/red backgrounds (profiler-after-session.png) with no legend or scale; the same brown tint competes with the current-line highlight and the selection. Unknown which colour is hot.
  - Profile is of whole run (includes boot, wait loops). No "profile this frame" or "since pause" option other than Start (restart).
  - Unresolved addresses print as `$FF48` rows with no name (profiler-after-session.png); acceptable but "KERNAL" label is available from the ROM symbol tables (unverified).
  - In session-ended state, the status bar says "Ready  Stopped" (two states, profiler-after-session.png).
- Proposal: (a) Profiler tab on session start shows "Counting since start. [Reset] [Show]" with a live total cycles counter. (b) A single "Profile" button: first click shows the result so far; keep it going. (c) Heat legend (gradient bar) at the top of the gutter or in the tab header. (d) Rename "Start or Restart Profiler" to "Reset Profiler Counts".
- New count: F5 + 1 click (Profile) + 1 click on row = 3. Effort: M.
- Evidence: shot profiler-after-session.png; menu_debug.png; manual ch. 12.

## 21. Where does a frame spend raster time (raster timeline, VIC lines)

- Current path:
  1. Session running. Debug > Capture Raster Timeline (menu, no key; 2 clicks) or the Profiling group > Raster timeline > Capture. It stops the program briefly 4 times (profiler.timeline_captures) and draws one frame.
  2. Hover the bars: routine and lines; click opens source.
  3. VIC lines: Debug > Capture VIC-II Frame (2 clicks) or Chips group > VIC lines > Capture (2 clicks). It sets a watchpoint on $D000-$D3FF and the program runs slowly for one frame (cut at 2000 writes or 20 s).
- Count: 2-3 clicks each. 1 panel switched.
- Friction:
  - vic-en-640.png: at 640 px the dock group row shows only icons (no names), the Capture/Cancel/Clear/Only writes/Copy buttons are boxed-text pseudo-buttons, the instruction line is cut ("Move the pointer over the strip or a row for the re..."), and the table below the strip shows only 3 lines before it runs off.
  - The capture "is exact but not real time", your own breakpoints are off meanwhile: a pause message is shown in the panel only, not in the status bar.
  - VIC lines and timeline are separate captures of the same frame; the user cannot tie them (no cross-link).
- Proposal: one "Capture frame" button that does both; truncate hint lines with an ellipsis and a tooltip; show "Capturing..." in the status bar. Effort: M.
- New count: 1 click. Evidence: shots vic-en-640.png, vic-en-900.png, timeline-tab.png, timeline-hover.png.

## 22. Rebuild and restart while debugging (the debug edit loop)

- Current path (change code, test again): 
  1. Edit. 
  2. Stop (Shift+F5) then F5: stop kills VICE and the dock is dropped (pollDebug, debug.go:196-214), F5 builds and relaunches (debug.go:84-92). Total 2 keys + waiting for VICE.
  3. OR Alt+F5 (apply changes) if the layout is unchanged.
  4. Breakpoints persist in the project session. The dock returns with CPU group selected.
- Count: 2 keys (stop, F5) or 1 key (apply).
- Friction:
  - While debugging, Run/Build buttons are gone from the toolbar (toolbar.go:58-60). The user who wants "build only" has the menu or Ctrl+Shift+B only.
  - Restart Program does not restart the debug session (see task 8). There is no "Restart Debugging" (Ctrl+Shift+F5 in VS Code).
  - When F5 is pressed while stopped it continues, while running it does nothing at all (debugOrContinue returns without feedback, debug.go:84-92), so a user who presses F5 hoping to restart gets silence.
- Proposal: add Debug > Restart Debugging (Ctrl+Shift+F5, Cmd+Shift+F5 conflicts? choose free key) and a toolbar button in the debug group (between Continue and Stop). F5 while running: show "Already running. Pause: F6" in the status bar. Effort: S-M.
- New count: 1 key. Evidence: debug.go:84-92; toolbar.go:58-60; vice.go:82-93.

## 23. Debug code on the 1541 (drive code)

- Current path:
  1. Put drive code in a separate file, assembled at the drive address; list it in `[debug] drive_code = [...]` in pagezero.toml (manual 11.y). Text file edit; no UI.
  2. Set a breakpoint in the drive file (gutter; square marker, debug.go:255-260). F5. If the drive's true drive emulation is off, a modal offers to turn it on for the session (drive_debug.go:82, 1 click).
  3. When the drive breakpoint hits, the debugger switches itself: the editor opens the drive file, Registers become "Drive 8 - 1541 CPU", the toolbar's Drive 8 button turns selected, the status bar says "Debugging drive 8" (manual 11.y; dbg-en-drive*.png).
  4. Step with the usual keys; click Computer / Drive 8 to switch the target when stopped (debugbar.go:120-141, 145-163).
- Count: setup (toml edit); runtime 1 click (modal) + F5 + normal stepping. Target switch: 1 click.
- Friction:
  - Drive code is declared by a toml path list, not by any UI action like "Mark file as drive code". New users will not find it unless they read the chapter.
  - Panels not following the target: screen, I/O, SID, stack and variables stay on the computer (manual), while Registers/Disassembly/Memory follow. The dock does not mark which panels are showing which CPU except in the Registers title.
  - Reverse debugging (Step Back, etc.) is disabled while a drive is the target (debugbar.go:112-114).
  - Drive memory cannot be edited; the status line says nothing at attempt time (unverified).
- Proposal: file context menu or editor tab menu "Debug as drive code (1541)" that writes drive_code and the `!pseudopc` skeleton hint; panel titles get a CPU chip (Computer / Drive 8) on every panel that follows the target.
- New count: 2 clicks instead of a toml edit. Effort: M.
- Evidence: shots dbg-en-drive.png, dbg-en-drive-split.png (not opened; manual and debugbar.go used), vic-en-640.png (shows Computer/Drive 8 buttons with split editors); debugbar.go:120-163.

## 24. Heat map: which memory does the code touch

- Current path: Memory group > Heat map (2 clicks). Controls are the "Show: sampled accesses (W red, R green, X blue)" pseudo-button (cycles layers), `Exact range: not set`, `Exact writes (watchpoints): off`; actions at the right: Fade old counts, Reset counts (heat-tab.png). Hover = counts; click = open in Memory.
- Count: 2 clicks to open; cycling layers 1 click each; exact writes: 2 prompts (range, then toggle).
- Friction:
  - heat-tab.png: the left 230 px is Registers (taken from the 256 px map); the map itself is 160 px wide and 190 px high (legible at 1:1 only), then a text block with ten lines of explanation truncated by an ellipsis ("it slows t...") that cannot be read.
  - Pseudo-buttons are bordered text in monospace that look like labels (inconsistent with the real buttons in the toolbar and the panel's action row, which have icons).
  - The explanation block is permanent and needs wheel/scroll to read, taking the space of the map.
  - Exact layers mix three modes (sampled, exact executes, changes seen, exact writes) behind one cycle button; the user cannot see the options at once.
- Proposal: drop the Registers column on the Heat map (it already does when the window is under 110 columns, manual), make "Show" a segmented control with 5 labelled options and move the help text into a "?" popover. Effort: M.
- Evidence: shots heat-tab.png, heat-exact.png, heat-changes.png.

## 25. Code coverage

- Current path: Start Code Coverage (Debug menu or Profiling > Coverage > Start, no key; 2 clicks), run the program through what to test, Stop Code Coverage (2 clicks). Gutter shows green/red bars; Coverage tab lists files; click a file to open its first uncovered line. `build/coverage.info` is written and a toast offers Open Folder.
- Count: 4 clicks + actions.
- Friction:
  - Start Coverage restarts the profiler, which clears the profiler counts and the heat-map exact layer without a warning (manual 12.1). A user who profiled first loses it.
  - Coverage works only in a live session; a unit-test-style "run all tests with coverage" does not exist.
  - Menu: Start / Stop / Clear for coverage sit at the very end of a 49-row Debug menu, below the visible area on a 640 px window (menu_debug.png shows "Start Code Coverage" at the bottom edge with a scroll triangle).
- Proposal: a single toggle button "Record coverage" in the Coverage tab (on/off, red dot while recording) and a warning line "Resets profiler counts". Effort: S.
- Evidence: menu_debug.png; manual 12.1.

## 26. Find a debug command in the Debug menu (menu length, scrolling)

- Current path: click Debug; scroll with the wheel or press the Down arrow; items are grouped by separators; disabled items are grey.
- Count: 1 click + scroll (up to ~25 rows hidden at 640 px height).
- Friction:
  - The Debug menu has 39 rows plus 10 separators (menu.go:373-385). With no session, 33 of the 38 commands are greyed (menu_debug.png); only Start Debugging, Pause (greyed), Toggle Breakpoint and a few are active. The user sees a wall of disabled rows.
  - Menus scroll (menu.go:1029-1209), so nothing is lost on a 640 px window, but the only cue is a small triangle strip at the bottom edge (menu_debug.png; 8 dp high) and there is no scrollbar; Home/End/PageUp/PageDown handling is unverified.
  - Inconsistent labels: "Debug: Switch Target (Computer / Drive)" keeps the palette prefix "Debug:" (menu_debug.png row 8), "VICE Snapshots" vs "Rewind List" vs "Debug Panels" (submenu), "Start or Restart Profiler".
  - The Build menu has 19 rows with VICE-only items among the generic ones (Toggle VICE sound, three Ultimate items, Apply Changes and Jump).
  - The Debug menu does not contain Apply Changes (it is in Build) though the manual describes it as part of debugging.
- Proposal: split by frequency. Top level (about 16 rows): Start/Continue/Pause/Stop/Restart, the 7 stepping/run commands, Step Back x3, Toggle Breakpoint, Panels submenu. Submenus: Rewind (3), Snapshots (3), Profile (5), Raster and VIC (6), Coverage (3), Measure (3), Stop on (3). Hide the submenus that have no session or mark them with the reason. That makes 20 rows with 7 submenus (menu fits 640 px without scrolling). Add the scroll indication (fade or thin scrollbar).
- New count: 1 click + 1 click (was 1 click + scrolling of unknown length). Effort: M.
- Evidence: menu.go:373-385, 1029-1209; shot menu_debug.png; count above.

## 27. Run 6502 unit tests

- Current path:
  1. Open an assembler file with `; @test` lines (manual 10.1). Press Ctrl+Shift+T (Cmd+U), or Build > Run 6502 Tests (menu.go:369).
  2. runAsmTests (asmtests.go:49-): builds in memory with the built-in assembler (unsaved text included), runs each test, then game tests too (asmtests.go:43-46).
  3. Problems panel shows one row per test (info for pass, error for fail with the difference). Click a row or F8 to jump to the test line.
- Count: 1 key (+ 1 key/click per failure).
- Friction:
  - Requires the focused editor to be an assembler file: from a README or the Problems panel it says "t65_not_asm" in the status bar (asmtests.go:55-58). There is no "run all tests of the project".
  - Results are Problems rows: they mix with compiler errors and warnings and the panel does not offer a summary ("12 passed, 1 failed").
  - There is no way to run a single test (the one under the caret); a gutter "run test" glyph next to each `@test` line is missing.
  - Game tests are run by the same command, silently (asmtests.go:43-46), potentially starting VICE.
  - ROM dependency: "needs the ROMs" warnings if VICE not configured (manual 10.1).
- Proposal: gutter run/pass/fail icons on `@test` lines (click to run that test); a one-line summary in the status bar and a "Tests" filter in the Problems panel. Effort: M.
- New count: 1 click on the gutter icon to run one test; no navigation to a failing test (the icon is already on the line). Evidence: asmtests.go:43-58; manual 10.1.

## 28. Recorded game tests

- Current path: Build > Record Game Test (menu, no key; 2 clicks): builds and starts VICE without sound, records joystick and keys. Play. Build > Stop Recording (2 clicks) writes tests/play.gametest.toml and opens it. Add assertions by hand or Build > Add Screen Assertion to Recording (2 clicks). Run with Ctrl+Shift+T.
- Count: 2 + play + 2 + 2 + 1 key.
- Friction:
  - Stop Recording only exists in the Build menu: while recording the toolbar has a generic Stop (which kills VICE, not "end recording and save" (unverified)). The status bar says "Recording game test".
  - Assertions are edited as TOML by hand; the screen assertion command only helps for the screen.
  - The record/stop/assert commands are in the same flat Build menu (menu.go:369), two rows after Run 6502 Tests.
- Proposal: during recording, the toolbar shows a red "Stop Recording" button and "Add assertion" button; after Stop, show a toast "Saved tests/play.gametest.toml. Run tests: Ctrl+Shift+T". Effort: S-M.
- Evidence: menu.go:369; gametests.go; manual 10.1a.

## 29. Notifications and status bar across the loop

- Current path: status messages at the left (state, error/warning counts), middle (latest message), right (position, EOL, language, memory range, git branch). During a session the bar is tinted. Toasts at bottom right, max 3, errors stay until closed.
- Friction:
  - Duplicate state text while stopped: left "Stopped at $0803" and the message "Debugging: stopped (breakpoint) at $0803 src/main.asm:2." (dbg-en-stopped.png). In vic-en-640.png the message is cut to "...src/main.as..." because both texts say the same. The bar's own rule ("unless the left part says the same", manual ch. 9) is not applied to this pair.
  - After the session ends: "Ready  Stopped" (profiler-after-session.png): two states side by side.
  - When a program runs, the middle message is empty; there is no cycle/frame/FPS or "Press Shift+F5 to stop". Fine, but the status bar never says what to do next after a refusal except the Apply strip.
  - An error toast with "Show Problems" while the Problems panel is already open (task 2).
  - Toasts bottom-right collide with the dock's action row (the dock's right end holds `Add expression`, `Save snapshot`, etc.), so an error toast covers the panel actions exactly when debugging.
- Proposal: build the stop message as "Breakpoint at src/main.asm:2" (no duplicate PC), hide the generic "Stopped" when "Ready" is shown, and move toasts above the dock (anchor to the top of the dock when it is visible). Effort: S.
- Evidence: shots dbg-en-stopped.png, vic-en-640.png, profiler-after-session.png, menu_debug.png (toast "Start here..." at bottom right).

## 30. Dock navigation: finding the right panel (5 groups)

- Current path: click a group icon+name (CPU, Memory, Chips, Profiling, Time travel) in the first row, then a panel in the second row (dock_groups.go). A group remembers its last panel. Panel commands (`Debug Panel: <name>`) have no default key. Badges show counts (CPU 4, Time travel 4).
- Count: 2 clicks per panel change (group + panel) when switching group; 1 click inside a group.
- Friction:
  - Seven panels in the CPU group, of which the user wants Locals or Variables or Watch for the same question "what is the value of X?", and these three are different tabs with different grammars (Locals = C locals, Variables = C globals and BASIC variables, Watch = typed expressions).
  - No keyboard switch between groups or panels (Panel commands have no key; the palette is the only way: Ctrl+Shift+P, type, Enter = 3 steps).
  - At 640 px the group row shows icons only (vic-en-640.png), hiding the names; the badge disappears too (badges seen at 1280, not at 640).
  - The Registers panel duplicates the left column; in the CPU group at wide width the Registers tab is a no-op duplicate (dbg-en-stopped.png).
- Proposal: add default keys (Ctrl+Alt? avoid AltGr; e.g. Alt+1..5 for groups) and a "Variables" umbrella panel that merges Locals, Variables, Watch sections. Effort: M-L.
- New count: 1 key per group. Evidence: dock_groups.go; shots dbg-en-stopped.png, vic-en-640.png, watch-tab.png, snapshots-tab.png.

## 31. Debug dock sizing (how much can I see)

- Current path: none; the dock is fixed at 11 rows + 2 header rows (dock.go:61, 423-426).
- Friction: Call stack, History, Disassembly, Memory and the profiler table all share the 11 rows; the editor keeps the rest. On a 640 px window the dock is 270 px so the editor shows only about 12 lines (vic-en-640.png: lines 1-12 and the dock at 410). The user cannot trade editor lines for dock rows, nor hide the registers column.
- Proposal: a draggable splitter between editor and dock (store the height per session); optionally a "maximize panel" button. Effort: M.
- Evidence: dock.go:61, 423-426; shots debugger.png, vic-en-640.png, dbg-en-stopped.png.

## 32. Locals, Variables and C-level debugging

- Current path: Locals tab (CPU group) shows the locals and parameters of the C function at the stop; Variables shows C globals and BASIC variables; both read at each stop (locals-tab.png; not opened here). Add a watch for deeper values.
- Count: 1-2 clicks to open, 0 to read. Evidence not opened visually; flagged unverified for layout.
- Friction: variable inspection by hovering over the source (data tip) is not available: hover shows docs for memory cells and symbols (langprov.go:118-125 memHover/langHover/csHover) not debug values; unverified for C.
- Proposal: show the debug value in the hover tooltip while stopped (variable, register-based expression, memory cell $D020 = $0E). Effort: M. This is the single most common debugger action in other IDEs and costs 0 clicks to read.
- New count: 0 clicks (hover). Evidence: langprov.go:118-125; locals-tab.png not inspected.

## 33. Starting a debug session on a program that needs a cartridge or BASIC

- Current path: F5 on a BASIC project steps line by line and stops on BASIC errors (manual ch. 11); a cartridge is started by a reset once the breakpoints are set (manual).
- Friction: the BASIC debugger shows the BASIC line as the green line (heat-tab.png, watch-tab.png show line 6 "60 gosub 200" highlighted), good, but register cards say PC $0812 (ROM interpreter) which a BASIC user will not understand; BASIC variables are in the Variables panel, which the user must find (CPU group has 7 tabs).
- Proposal: for BASIC sessions select the Variables panel by default and hide the Registers column. Effort: S.
- Evidence: shots watch-tab.png, heat-tab.png.

---

# Visual

- dbg-en-stopped.png, debugger.png, watch-tab.png, heat-tab.png: the registers column text under the flags ("breakpoint", "stopwatch: no count at this stop") is large monospace in 3 wrapped lines; low value, permanent, same weight as the registers. Hide the stopwatch line when empty; put the reason as a chip.
- dbg-en-stopped.png: empty state ("No subroutine calls on the stack.") is fine but centred in a 480 px area while the registers column on the left leaves a visible gap; the call stack tab is the selected panel by default state and empty on most stops.
- dbg-en-stopped.png: the toolbar has Computer and Drive 8 toggles with equal weight to Step buttons even when no drive code is used in the program (the demo defines drvcode); correct for that project but the toggles read as additional modes.
- dbg-en-stopped.png: editor shows decorative address/size/cycle columns (0801 2 2) left of code in the gutter, grey, 3 numeric columns without headers; their meaning (address, bytes, cycles) is not visible.
- debugger.png: the dock is 270 px of a 900 px window; the editor is 520 px. The 11-row fixed table is full (I/O panel ends mid-row "$D006 SP3X").
- debugger.png: the minimap at the right edge is a blur at this size; irrelevant to debugging but eats 90 px.
- menu_debug.png: 33 of 38 items are grey; the scroll cue is a faint triangle at the bottom edge; the toast "Start here: New Project..." stays above the status bar overlapping the lower menu area (menu is drawn above it, fine) but its close button is not reachable while a menu is open.
- menu_debug.png: shortcut glyphs (⇧R, ⌥⌘O, ⌘F10) are right aligned and dim; text and glyphs have unequal baselines in the 5th group (Run to Cursor ⌘F10 shifts left because of the glyph width); fine.
- vic-en-640.png: at 640 px the dock group row loses its names; the panel row shows 3 tabs; the buttons are bordered pseudo-buttons (Capture, Cancel, Clear, Only writes, Copy) with a disabled Cancel in the same style as enabled ones; the hint line is cut mid-word; the table's header row is crowded ("Line Bo Bg D011 D016 D018 D015 Flags Write").
- vic-en-640.png: two editor groups plus the explorer leave 2 x 190 px for source: the drive file's gutter columns (0500 2 1) consume 90 px.
- heat-tab.png: map 160x190 px with empty black area; the instructions block is cut ("it slows t..."), the pseudo-buttons look like labels.
- profiler-after-session.png: heat bands cover whole lines in brown and red and merge with the current-line colour; no legend; in the tab, the column header "Cycles v" has a sort glyph as a letter v; the status bar shows "Ready Stopped".
- profiler-after-session.png: the Start/Stop/Snapshot buttons are greyed and look like Clear/Copy CSV (active) only through border contrast.
- snapshots-tab.png: timestamps use 130 px, notes are hard-cut, `restore` is blue and `delete` grey: the destructive action is quiet and adjacent. The Step buttons are greyed while the program runs; fine. Toolbar shows Pause (not Continue) and a left label "Running" (the state is not in the toolbar, only in the status bar).
- watch-tab.png: "delete" word at the right edge of every row; Add expression is the only icon button; the error row text is red and wraps past the delete column ("nosuch is not a known symbol, register or function."): fine.
- Icons: toolbar icons use Lucide, colours green/red for play/stop (dbg-en-stopped.png); Step Over uses a Redo-dot icon that looks like "redo". Consistent otherwise.

---

# Top 10 by impact

1. Jump to the first error after a failed build and drop the redundant toast (tasks 2, 29). Saves a step on the most frequent loop. Effort S.
2. Surface Apply Changes: make the toolbar Run button "Apply" while a session runs, with Restart in a chevron menu; make Restart Program restart under the debugger (task 8, 22). Fixes the Restart-in-debug trap (restartProgram falls back to a plain run). Effort M.
3. Add debug items to the editor context menu and the gutter: Toggle Breakpoint, Edit Condition (inline popup), Run to Here, Add to Watch, Break When Changed (tasks 10, 11, 14, 15). Effort M.
4. Show values on hover and a registers hint at the stopped line (tasks 10, 32). 0 clicks to read a variable. Effort M.
5. Make the dock resizable and drop the permanent registers column on panels that need width (heat map, memory) (tasks 16, 17, 24, 31). Effort M.
6. Restructure the 49-row Debug menu into about 20 rows with submenus; keep Apply Changes with it; fix labels such as "Debug: Switch Target" (task 26). Effort M.
7. Bring PageZero to the front on a stop and show the stop reason once (no duplicate "Stopped at $0803 / Debugging: stopped..." text) (tasks 10, 29). Effort S-M.
8. Profiler clarity: say that profiling runs from the start, rename Start/Restart to Reset, add a heat legend, and warn that Start Coverage resets the profiler (tasks 20, 25). Effort S-M.
9. Selector and Run button honesty: always open a menu, show which target Run builds, relabel Run when Ultimate is on, and offer machine/expansion choices instead of a toml edit (tasks 1, 4, 5, 6). Effort S-M.
10. Snapshots and tests polish: named inline save, ellipsis for notes, gutter run/pass/fail icons for `@test`, stop-recording button on the toolbar (tasks 19, 27, 28). Effort S-M.
