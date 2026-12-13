# Audit 3, area A (onboarding, projects, settings, tools, explorer/tabs, editing, help, themes/language)

Worktree: the repository root (HEAD 4ae0c48f). Paths below are relative to it. Count notation as before: C clicks, K keys, T typing, D dialogs, S screen switches. Counts: old -> now (old audit proposed: ...).
Screenshots (own window, synthetic): .../audit3/shots-a/ (`pagezero-dark-en-*.png`, made with `PZ_SHOTS=... PZ_SHOTS_THEMES=pagezero-dark PZ_SHOTS_LANGS=en go test ./internal/ui -run 'TestUXRestShots|TestUXBarShots|TestUXAudit'`). Not covered by any shot: start screen with recents, VICE bar (tests only).

## Key findings (read first)

- Totals over the 33 old tasks: Done 5, Partly 11, Not done 16, Regressed 1. The big wins are real: start screen, VICE bar + Run resume, Create pagezero.toml offer, Rename Symbol, one palette with prefixes, Follow-system theme, default project folder, tutorial without folder dialog.
- BUG (confirmed by reading): the Settings dialog cannot be operated by keyboard. Enter on a row only acts for the "Tools" link (`internal/ui/settings_dialog.go:111-116, 285-291`); Up/Down only move the selection (262-278); Space types into the field. Language, theme, motion, video, warp, fast boot, error help change only by mouse click (346-347).
- Settings still draws the dead text field and a Save button (`settings_dialog.go:355-387`, confirmed in shots-a `...-1280-settings.png`): empty focused input, Save does nothing unless the selected row is the Tools link. Leftover of the removed tool rows. The field also steals focus (Space/typing goes into an invisible-purpose box).
- The start screen is good, but the status bar below it still says "No file open. Start PageZero with a file name: pagezero game.bas" (`ui.go:536`, `en.toml:4`; seen in `...-noproject.png`). Explorer still shows only "Open Folder".
- The hint toast ("Start here: New Project...") is still text only and is not suppressed while the start screen or a tutorial shows (`progress.go:167-185`, no start/tutorial check). It repeats what the start screen says.
- New Project and Open Folder still have no shortcut (`internal/ide/keymap.go`: no binding for `CmdFileNewProject`/`CmdFileOpenFolder`); the New Project dialog still uses Tab to open the native folder dialog (`newproject.go:351-352`).
- Language switch got longer: View > Appearance > Polski is C3 (was View > Language C2). Cost of the shorter View menu.
- Missing-VICE status line still leads with the config key (`commands.go:465`, `en.toml:32`); the bar button opens the Tools window, not a one-click install. Resume after install works only for VICE (`vicebar.go:64-71`), not for assemblers/compilers (task 14).
- 16 old items are untouched in code: explorer (header icons, duplicate), tabs menu, find option memory, `.prg` import dialogs, foreign import, Examples filters/temp copy, caret count, word-wrap setting, Vim notice, F1 panel, encyclopedia dock, hint buttons.
- Tutorial start now creates a fresh `pagezero-tutorial-<id>[-N]` folder inside `~/PageZero Projects` each time (`tutorial.go:105,126-132`): clutter, mixed with the user's own projects, never cleaned.
- Rename Symbol is Done but narrow: asm/C only; local/scoped names refused (`rename_err_local`, `rename_err_scope`), which covers many asm labels; F2 on a Mac laptop needs Fn and has no Mac alternative (`keymap.go:146`).
- Menu bar overflow: code has a More menu (`menu.go:905-1007`, test `TestMenuBarOverflow` passes) but the 420 px shot shows no ellipsis button; unverified whether this is a harness artefact.

## Status per old task

1. First launch to Hello World: PARTLY. Done: start screen with New Project / Open Folder / Try an Example / Tutorial / recents (`startscreen.go`), default parent `~/PageZero Projects` (`newproject.go:55-62,103-109`), last template+parent remembered in session (`newproject.go:90-108,158-160`, `session.go:219`), dialog no longer covers the menu bar. Not done: CLI-tip status line, actionable hint, shortcut, asm-demo default (still BASIC game first), "built-in" badges, full-path line. Count: old C2+T+K1+C1 (D1) -> now start screen C1 (or Enter, K1) + T + K1 + C1 (D1, no native dialog); proposed C1+T+K1+C1. Matches the proposal for the happy path.
2. VICE missing: PARTLY. Done: silent check at start + bar "Install or Locate..." with keyboard access (`vicebar.go`), Run replay after VICE is found (`vicebar.go:64-82`, `xtools.go:153,200`), cancelled with a status when Tools closes. Not done: status text still key-first, no one-click Install in the bar, Tools window still "checking..." on all 12+ rows (`...-1280-tools.png`). Count: old C5-6 D2 -> now bar button C1 + Install with Homebrew C2 + confirm C3, Run resumes itself (D2, S1); proposed C3. Reached.
3. Help > Examples > Run: PARTLY. Start screen "Try an Example" C1 + Run C2 (proposal reached; old C3). Filters still cycle buttons (`exwin.go:274,359`), temp copy still unexplained.
4. First tutorial: PARTLY. Done: no folder dialog; "Choose folder..." link (`tutorial.go:99-111,452`). Not done: hint duplication, "recommended" first item, panel width, duplicate folders (see new problems). Count: old C3 + native dialog -> now Help>Tutorials C2 + pick C3 (start screen: C1 + C2 = C2); D0.
5. Non-default template/location: PARTLY. Remembered template/folder; dialog no longer overlaps menu bar; Tab still opens the native dialog (`newproject.go:351`); expansion still a cycling button; no full path. Count: old C8-9 D2 -> C2+C1+T+K1 = 4 with default folder (proposal 4), D1.
6. Open existing folder: NOT DONE. No shortcut, recents only in File submenu and (new) the start screen (C1 there, only when nothing is open). Trust is still asked at build time only (`trust.go:186`, `commands.go:120`). Count unchanged C2+native dialog.
7. Folder without pagezero.toml: DONE. Run/Build opens a modal "Create pagezero.toml ..." with default button (`noproject.go:24-45`), then builds. Count: impossible -> Run C1 + Enter K1 (proposal 2). Gaps: no "build this file only"; several sources and no `main.*` gives only a status line (`noproj_ambiguous`).
8. Open a single file: NOT DONE (CLI-tip status; no Open File on the start screen). K1 + native dialog.
9. Open .prg as Project: NOT DONE. `prgproject.go:72,79,98` still three sequential `ask` modals after two native dialogs (C2 + 3 choices + 2 native, D5).
10. Import C64 Studio: NOT DONE. Still flat File menu (`menu.go:362`), no report toast, no suggested destination.
11. Close folder / switch: PARTLY. After Close Folder the start screen lists recents (C1 to reopen). Greyed "Close Folder" still without reason.
12. Simple setting: PARTLY. Wheel scroll added (`settings_dialog.go:239-247`) but moot: dialog is now 8 rows (`setVisible=12`). Tool rows gone. Click-on-select still toggles (346-347). Editor/emulator options, categories, "Open settings.toml" still missing. Dead field + Save + keyboard bug (see key findings). Count unchanged: C3 + Close (K1 Cmd+, on Mac native menu only).
13. Point at VICE by hand: PARTLY. Settings no longer has tool rows, only a "Tools and emulators" link row (`settings_dialog.go:30,213-214`): the trap is gone. Tools window still has no editable path field. Count: Tools > Locate C3 + native dialog (same as old path A); path B gone.
14. Missing assembler/compiler: PARTLY. cl65 added (`table.go`), but no filter box, no "required by this project" group, resume only for VICE. Count unchanged (~C6, D2).
15. Explorer create/rename/delete: NOT DONE (`explorer.go` untouched).
16. Tabs: NOT DONE (`tabs.go:974-995` menu: Close, Close Others, Split Right/Down).
17. Find in file: NOT DONE (options and history not remembered; no code found).
18. Find references: NOT DONE (still a palette list, `palRefs`, closes after pick).
19. Go to X: DONE for the unification: `>` commands, none files, `@` symbols, `:` line, `$` address in one box with a prefix line under the list (`palmodes.go:12-75`, shot palette). Old keys open the box with the prefix (`shell.go` `openPalette(palLine)` etc.). Keys 1-3 as before. Go to Address key confusion unchanged.
20. Rename symbol: DONE (F2 / Shift+F6 JetBrains, menu, context menu, palette; `rename.go`, `keymap.go:146,366`). Count old C3+K5+T2 D1 (~10) -> F2 K1 + T + Enter K1 + confirm K1 (K3+T, D1); proposal K3+T. Limits: see key findings; needs the symbol index to be ready ("indexing" status, `rename.go:55-58`).
21. Replace in files: PARTLY. Re-search is automatic (changelog; `findfiles.go`): count K2-3+T2+C1+K1 (~7, was ~8). No per-match replace, no undo for disk files.
22. Command palette: DONE. Category prefix "File: New File", recents first (last 20, in session), greyed rows show a reason (`palette.go:177,422`). Weak spot: reasons can be generic ("not available now" for Save All in `...-1280-palette.png`); disabled rows still interleave.
23. Multi-caret: NOT DONE (no caret count in status bar).
24. Folding: NOT DONE. 25. Split view: NOT DONE (Close Editor Group still no key, `menu.go:379`). 26. Word wrap: NOT DONE (no Settings entry). 27. Vim: NOT DONE (no first-use notice). 28. F1 help: NOT DONE. 29. Encyclopedia: NOT DONE (only run-dir cleanup, `encwin.go`).
30. Theme: DONE. "Follow system" is first and default (`theme.go:55-74`, `appearance/`), View > Appearance groups theme, language, fonts. Count C3 (unchanged), shorter View menu (`...-1280-menu.png`). No preview/thumbnails.
31. Language: REGRESSED in clicks. View > Language C2 -> View > Appearance > Polski C3 (`menu.go:378-380`, `theme.go:68-74`). Settings row or palette still C3/K.
32. Hints: NOT DONE. No action buttons, no suppression (start screen, tutorial) (`progress.go:167-185`, `guide.go:57-127`).
33. Narrow window: PARTLY / unverified. `menu.go:905-1007` has an overflow "More" menu with an Ellipsis button and `TestMenuBarOverflow` passes, but `...-menubar420.png` shows the bar ending at "Git" with no visible button. Explorer is still fixed width.

## New problems

1. BUG. Settings keyboard: no way to change a value without the mouse (`settings_dialog.go:262-291`). Repro: File > Settings, Down to "Theme", Enter: nothing happens (only the Tools link row reacts). Also Space inserts a blank into the hidden-purpose text field. Confirmed by code; no test covers Enter on a value row.
2. Settings dead UI: empty text field (`settings_dialog.go:355-370`), a Save button that only does something on the Tools link (`:111-116,384-386`), a note line reserved but mostly empty, label column truncates "Fast boot of Logo, COMAL, Forth and Pas..." (`:328`, shot). Dialog also leaves a blank band. Remove field + Save (Enter should toggle/open), widen label column.
3. Start screen/status mismatch: CLI tip in status bar, plain "Open Folder" in explorer, plus a "Start here" hint toast on top of the start screen (hint ladder has no start-screen check). Three places give three different instructions.
4. Start screen buttons show no key hints and offer no Open File, Open .prg, Import. Typing any character silently turns the start screen into the Untitled editor (`startscreen.go:96-101`). Missing/deleted recent folder behaviour not checked (unverified).
5. Shortcuts: New Project, Open Folder, Tutorials, Examples, Close Editor Group, Settings (Win/Linux) have no key; the palette lists them with none. Mac Cmd+, exists only in the native menu (`nativemenu.go:340`), so the in-window menu (Windows/Linux) shows none; fine on Windows, but no key at all there.
6. Tutorial folders pile up as `~/PageZero Projects/pagezero-tutorial-<id>[-N]` (`tutorial.go:105,126-132`); after 49 starts of one tutorial `tutorialSub` returns a non-free path (loop ends at 50, `:129`), so beginTutorial refuses (unverified). The New Project default is the same folder, so tutorial scratch mixes with real projects.
7. VICE bar: single button opens the Tools window, not an install. A Run resumed by `viceChecked` starts while the Tools window is still open, so the user sees nothing but a status line (unverified visually). Bar dismissal is session-only. Install of other tools never resumes a build.
8. Rename Symbol: F2 on Mac laptops needs Fn and has no Cmd alternative; shown glyph is F2 only. Refusals for scoped/local names are common in asm projects, with the fallback "Use Replace in Files" text only (`en.toml` `rename_err_local`). Open files are left unsaved while closed files are written to disk at once (`rename.go:206-238`): mixed state if the user then quits without saving the rest.
9. State not remembered between sessions: find options (Aa/W/.*), Examples filters and selection, Tools window selection, encyclopedia entry, F1 panel open/closed. Remembered now: palette recents, New Project template/folder, dock height, registers strip.
10. Palette: `>` with no recents lists commands in definition order (File first); typing a prefix char at the start of a real file name (`$boot.asm`, `@x`) switches mode. Minor, unverified for file names.
11. i18n: all keys added since cd56a049 exist in pl.toml and none is identical to English (script check of 146 new keys). No hard-coded strings found in `startscreen.go`, `vicebar.go`, `noproject.go`, `rename.go`, `settings_dialog.go`. "Fast boot of Logo, COMAL..." label is long in Polish too.
12. Menu vs keymap: rename shows F2 (Win/Linux/Mac native); JetBrains keymap uses Shift+F6; consistent. No mismatch found for palette, git keys (Alt+Shift+C/A/P, Cmd+Alt on Mac) in area A.

## Proposals for what is still long

- First launch, status line: replace `status_no_file` with nothing (or "Ready") when the start screen shows, and hide the hint toast while `startScreenOn()` or a tutorial runs. Effort S.
- Settings: delete field and Save, make Enter/Space toggle or open the row, Left/Right cycle values, widen label column; then add categories/rows for editor options (word wrap, vim, inlay hints) and "Open settings.toml". Effort S (cleanup + keys), M (more rows).
- Shortcuts: Mod+Shift+N New Project, Mod+Shift+O Open Folder (both free), plus "Open Recent..." in the palette (`:`-style list). Effort S.
- Language: put Language back at View top level, or add a status-bar language toggle; keep Appearance for themes/fonts. Effort S.
- Open .prg as Project and C64 Studio import: one options dialog with remembered defaults; File > Import submenu; open IMPORT.md and toast. Effort M.
- Explorer header icons (New File, New Folder, Collapse All, Refresh) and tab menu (Close to the Right, Copy Path, Reveal). Effort S-M.
- Tools window: filter box, "required by this project" group, resume of the last failed Build after any tool install (generalise `vb.retry`). Effort M.
- Tutorial folders: use one reusable `~/PageZero Projects/Tutorials/<id>` (offer Reset), or a temp folder with "Save as project". Effort S.
- Find options and Examples filters into session.json; Examples filters as drop-downs. Effort S/M.
- Hint toasts with action buttons (Run, Build, New Project) and "Next step" palette command. Effort S.
- Verify and fix the 420 px menu bar: if the ellipsis really does not draw in the shot, add it to the harness check; auto-collapse explorer under ~600 px. Effort S-M.
