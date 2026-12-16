# Audit 14, area A (re-check of audit 13 area A; settings dialog disk reads, semantic tree, 1.5 editor regression, 1.5 shots)

Tree: f27-int 5bd73127 (branch f30-audit-a), read-only. Paths repo-relative.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 0. The re-check found all 6 audit-13 items Fixed, none Regressed. Shots (scope d) were made only in part; see Checked and Not checked.
- PROBLEM 1 (S): the settings dialog reads and parses settings.toml on the UI thread. `settingsSelect` (`internal/ui/settings_dialog.go:238`) calls `settingsReload` (`:192`, `userSettings` at `internal/ui/music.go:247`) on every Up or Down key, so each arrow press opens, reads and parses the file. A probe with the test counter `settingsReads`: opening the dialog 1 read, 10 Down presses 10 reads, 10 idle frames 0, each toggle (video, warp, sound, history) 1 read after its write. Each toggle also runs `settings.Set*` (`internal/settings/edit.go:165`: read, temp file, rename) on the UI thread, then `st.set = s.userSettings()` (`settings_dialog.go:445`; also `:283` and `hardware.go:578`). Rule 3.2 (the UI thread never waits on the disk; the existing `TestUIThreadReadsNoSettings` comment says 3.3 and its counter covers toggles outside the dialog only). Fix: read once on open; on Up and Down do not reload; after a toggle patch `st.set` in memory (the same field the writer changed) or reload off the UI thread as `vars.go:131` does. Add the dialog to `TestUIThreadReadsNoSettings` (press Down ten times, expect 0 reads).
- PROBLEM 2 (S): the semantic tree has no root, so the tree is flat and children of non-first top-level nodes vanish. Cause in two places, found by reading and by experiment. (1) Our code: `dropFrame` (`internal/ui/filedrop.go:73`) calls `event.Op(gtx.Ops, &s.dropTag)` outside any clip, so the handler sits on Gio's implicit root area. (2) Gio v0.10.3 (`third_party/gioui.org/io/input/pointer.go:631`, `pointerQueue.Frame`): `area.semantic.valid = area.semantic.content.gestures != 0` for every handler's area; the root has no click or scroll filter, so the root loses `valid` (set in `ensureRoot`, `:436`) and is dropped from the tree. Then `AppendSemantics` (`pointer.go:451-471`) builds the tree from the first top-level node only (`appendSemanticArea(nodes, 0, 0)`), so no other top-level node gets `Children` or `ParentID`. Measured in the harness (project open): 70 nodes, 0 with a parent, node 0 is the "File" menu button with 0 children, node-0 debug print `root valid false`. With the `event.Op` line removed (temporary experiment, reverted): 71 nodes, 70 with a parent, root has 70 children. A control test in Gio's own package (two top-level nodes with children) works, so Gio is fine unless a handler sits on the root. Fix: wrap the drop handler in a window-sized clip (`clip.Rect{Max: win}.Push` around `event.Op`, as `menu.go:1198` does with a 1x1 clip); and optionally patch `pointer.go:631` to only set `valid` when gestures are non-zero (record in `third_party/gioui.org/PAGEZERO.md`). Test: `h.semNodes()` has exactly one node with ParentID 0. Also seen, not fixed: 34 of the 70 nodes have bounds outside the window (for example "File" at (14,4)-(1048590,65540)) and 35 have no role; they come from `widget.Label` semantic ops under an unbounded clip. The cause was not traced.
- PROBLEM 3 (S): English says "Replaced 1 matches". `find_replaced` (`internal/i18n/locales/en.toml:2326`, used at `internal/ui/find.go:354`) has no plural; Find in Files has the same in `findfiles_done` (`en.toml:2345-2346`, used `findfiles.go:502-504`) and `findfiles_file_done` (`en.toml:2353`, `findfiles.go:597`) ("1 matches in 1 files"). Polish `find_replaced = "Zamieniono: {{.N}}"` is fine; `findfiles_done` ("trafień w {{.Files}} plikach") is wrong for 1 and for 2 to 4. Rule 2.2. Reproduced: replace all with one match gives the status "Replaced 1 matches". Fix: use `s.plural(base, n)` (`internal/ui/plural.go:11`) with one and other keys in en and pl; test both locales with 1, 2 and 5.

## Re-check of audit 13

Tests run, all ok: `go test ./internal/ide`; `go test ./internal/ui -run 'ShowsFocus|ListRows|Dimmed|StarvedPanel|NoCommandUsesTheGenericReason|CommandTitlesAreUnique'`.

- PROBLEM 1 (two rows "Następna zakładka" / "Poprzednia zakładka"): Fixed. The bookmark commands are now "Następna zakładka w kodzie" and "Poprzednia zakładka w kodzie" (`internal/i18n/locales/pl.toml:4448-4449`); the tab commands keep `pl.toml:468-469`. `TestCommandTitlesAreUnique` (`internal/ui/whyall_test.go:46`) checks every command in en and pl.
- PROBLEM 2 (36 commands disabled with the generic text): Fixed. `TestNoCommandUsesTheGenericReason` (`whyall_test.go:12`) walks all commands in en and pl in three states (no project, a project, a debug session) and fails on an empty or generic reason.
- PROBLEM 3 (list focus invisible): Fixed. `internal/ui/listfocus.go` (`listChrome.begin`) reads `gtx.Focused`, paints a focus edge of `theme.FocusRing` along the panel top and dims the selection when unfocused; used by the bookmarks, history and references panels. `TestBookmarkListShowsFocus`, `TestHistoryListShowsFocus`, `TestReferencesListShowsFocus`, `TestDimmedSelectionDiffersFromBackground` pass.
- PROPOSAL 1 (row semantics): Fixed. `listRowSem` (`listfocus.go:54`) gives each visible row a button node with the row text and `selected`, set at `bookmarks.go:663`, `localhist.go:850`, `refspanel.go:318`. `TestListRowsHaveSemantics` passes. Still not read by a real screen reader (Gio desktop backends do not expose the tree).
- Starved panel (audit 13 New items): Fixed. `capPanels` (`shell.go:1029`) draws no panel with less than `minCappedDp` and `settle` closes the oldest drawn one; the status line `status_panel_squeezed` exists in en and pl (`en.toml:4457`, `pl.toml:4457`). `TestStarvedPanelNeverTakesFocusAndOneClosesWithAStatus` passes.
- Default preset keys: Fixed. `TestDefaultPresetHasNoDuplicateKeys` (`internal/ide/shell_test.go:501`).

Totals of the re-check: 6 Fixed, 0 Not fixed, 0 Regressed.

## New items

PROBLEM 1 to 3: see Key findings.

Scope (c), the editor with the 1.5 panels open, run through the harness (`memProject`, 1100x640, scratchpad, bookmarks and local history opened, sticky scroll and inline values on; a temporary test, not committed): typing, undo, redo, find bar with replace all, fold all and unfold all, opening a second file, split right, next tab, a full cycle through all themes, language Polish and back, Vim mode on (i, x, Escape) and off, macro record and stop all worked and gave the expected text and status ("Macro recorded: 1 step."). One thing to know, not a bug: opening the third panel at 640 px closes the scratchpad with the status "Not enough room for Local History: closed Scratchpad to make space." (the audit-13 fix working; the status is replaced by the next message within a step). The editor needs `refocus` after opening panels, because each new panel takes the keys, as designed.

## Checked, no issue

- Snippet picker and macro indicator, shots `en-light-1280` and `pl-dark-600`: the picker fits at 600 px (rows end with an ellipsis), keeps focus in its field, texts are translated; the status bar shows "Recording macro" / "Nagrywanie makra" with a red ring, and the status "Not recorded in the macro: Insert Snippet..." / "Nie nagrano w makrze:..." explains why the command was not recorded. Contrast in the light and dark theme looked fine by eye (not measured). The preview of a multi-line snippet joins lines with " / " and shows empty gaps for blank lines ("loop /   /  inx"); cosmetic, not counted.

- Settings dialog frames: 10 idle frames cause 0 reads.
- Gio semantic tree code with a normal root: correct (control test).
- 1.5 editor flow, see New items.

## Not checked

- Scope (d), only in part: four shots were rendered (en light 1280, en dark 1280 and 600, pl light 1280 and 600, pl dark 1280 and 600, project with 60 routines, caret on line 101) and two viewed (en-light-1280, pl-dark-600). Sticky scroll shows no pinned row there (labels do not nest, so it was not exercised), inline values need a debug session (not shown), and the macro-manage and macro-save dialogs were not rendered.
- The cause of the oversized label nodes in the semantic tree.
- Real screen readers; Windows and Linux.
- Whether the Vim mode keys, split panes and snippet insert work together beyond the steps above.
