# Audit 46, area B: keyboard access and focus (1.5.0)

Branch f70-audit-b from f28-int (7f575a76). Read-only audit. Probes were temporary headless-rig tests (zz_probe46_*_test.go in internal/ui, built on `newDockRig`, `ringHarness`, `typeText`, `press`, `click`), deleted before this commit. Model: docs/audit/audit45-area-b.md. The run is partial; see "Not checked".

## Totals

BUG 1, PROBLEM 6, PROPOSAL 2.

## Findings

### B46-B1 BUG (S) Data race on the local history store between the Git worker and the UI
internal/ui/localhist.go:117 (`histStore` writes `h.tried` and `h.store` on first use) against internal/ui/commands.go:72 (`poll` reads `s.lh.store` on the UI goroutine). `histStore` is called from the Git worker goroutine through `gitDiscard` (gitpanel.go:618) and `gitAbort` (gitpanel.go:1031) via `histKeepFileMode` (localhist.go:209, 173). `go test -race ./internal/ui/ -count=1` reported 12 DATA RACE blocks and 6 failed tests: TestGitDiscardKeepsBinaryCopy, TestGitAbortKeepsCopiesAndNamesTheLoss (merge and cherry-pick), TestGitPanelDivergedPullConflictsSayWhatToDo, TestGitPanelDiffOfAFileAndDiscard, TestGitPanelConflictListedAndAborted, TestGitPanelStagesHunksAndLines. Scenario: the user discards a file in the Git panel while the store was never opened in this session. The worker creates the store while the UI reads the pointer and may see a half-set state, or the store is opened twice. `go run ./tools/verify` runs `-race` too, so it should have shown this; the verify run before the 1.5.0 merge may have used a build where the store was already open. Fix: open the store on the UI goroutine at start (or behind a `sync.Once`), and have the worker use only the returned pointer.

### B46-P1 PROBLEM (M) Debug > Panels commands do not move the keyboard into the dock
internal/ui/dock_groups.go:246 (`showPanel`) and 270 (`showGroup`) set `hidden = false` and call `selectTab`; they never set `d.focusReq`. Only `showSnapshots` (vice.go:273) does, and `handle` (dock.go:402-406) clears `focusReq` at once for every tab but Snapshots. Probe: with a stopped session, for all 5 CmdPanelGroup* and all 21 CmdPanel* commands (`runCommand`, then type "Z"), "Z" reached the editor every time (focus did not move). Even CmdPanelSnapshots (a panel command) does not take the focus, while CmdSnapshotList does. Violates ux-principles 6.2 ("opening a panel by a command moves focus into it"). Scenario: a keyboard user runs Debug > Panels > Stack, presses Down, and the editor caret moves instead. Fix: set `d.focusReq = true` in `showPanel` and `showGroup`, and let `handle` ask for the focus on every tab that has a key handler (see P3), not only Snapshots (dock.go:405).

### B46-P2 PROBLEM (M) Escape does not leave the dock, and no key reaches it or leaves it
internal/ui/dock.go:399-401 and 422 handle Escape only for `tabSnapshots`. Probe: after a click on Stack, History, Profile, Timeline, Coverage and Rewind the dock holds the focus; Escape leaves it focused and the next typed "Q" does not reach the editor (Memory has the address field and Escape works there). Tab does not leave either (the dock is no ring stop: after Tab on a list tab `Focused(&d.tag)` stays true). There is no command that focuses the dock or the editor. Violates 6.1 and 6.2. Scenario: a keyboard user in the Stack list can only get back to the editor with the mouse. Fix: add `key.NameEscape` to the filters for every focusable tab and call `s.focus = true`, as Snapshots does (dock.go:422). Add Tab and Shift+Tab to the pane ring so the dock is reachable from the editor. Both fit in `handle`.

### B46-P3 PROBLEM (L) Thirteen dock tabs have no keyboard actions
The dock registers a key filter only for `listTab` (dock_rows.go:18: Stack, History, Profile, Coverage, Rewind), Timeline, Memory, Snapshots (Escape only), and the Vim h/j/k/l mode (dock.go:395-398). Probe: click in the body of every tab, then press Down twice. The list tabs (Stack, History, Profile, Coverage, Rewind) took the focus and the selection moved; Timeline took the focus (its own arrows). These took no focus and no selection: Disasm, Memory (body; the address field and PageUp/Down work after a click on it), I/O, Screen, Variables, Locals, Vars, Watch, Points, SID, Snapshots, Heat, Gfx, VIC, Regs. What each tab has for a mouse and lacks for a key (acts from the code):
- Disasm: click on a mark column asks a mark (dock_panels.go:357), click on the source part jumps to source (:377), click on the address jumps in Memory (:398). Needs: row selection, Enter = show source, a key for marks.
- Variables, Locals, Vars: click on a row jumps (`gotoDisasm`, dock_panels2.go:146). Needs: selection and Enter. Rule 6.3 allows a click to act on these viewer tables; it does not excuse the missing keyboard path.
- Watch: click edits an expression (dock_watch.go:81), a second zone (:96) adds or deletes. Needs: selection, Enter = edit, Delete = remove.
- Points: row and buttons (dock_panels2.go:216) toggle and remove breakpoints. Needs: selection, Enter or Space = toggle, Delete = remove.
- I/O: click opens or closes a register group (dock_panels2.go:75). Needs: selection and Enter or Space.
- Regs: no row act found in the read; tab column read-only.
- Screen, Heat, Gfx, VIC, SID: viewers. Pointer zones exist (dock_heatgfx.go, vicline.go, music_dock.go:43); not enumerated.
Scenario: a keyboard-only user can never toggle a breakpoint from the Points tab, edit a watch or open an I/O group. Fix: widen `listTab` and register `listRow` for Disasm, Variables, Locals, Vars, Watch, Points and I/O (the helper already turns a row's click act into Enter). Add Delete for Watch and Points.

### B46-P4 PROBLEM (M) Snapshots tab is mouse-only for Restore, Delete, Name and Note
internal/ui/vice.go:390-449: the four acts are `pp.zone` cells (`askSnapshotName`, `askSnapshotNote`, `restoreSnapshot`, `deleteSnapshot`); the tab is not a `listTab`, its only key is Escape (dock.go:399), and the only key command acts on the newest snapshot (CmdSnapshotRestore). Scenario: a keyboard user can save a snapshot but cannot restore an older one, name it, or delete it. Smallest design that fits the other list tabs:
- Make Snapshots a `listTab` and draw each row with `pp.listRow(i, n, rect, restoreAct)`, so Up and Down select and Enter restores, as in Rewind (dock_rewind.go).
- Delete key on the selected row opens the existing question (`deleteSnapshot`, already asks, rule 4.1).
- F2 on the row opens the name prompt (`askSnapshotName`); Shift+F2 the note prompt. These are free in the dock (the list handler owns the keys only while the dock has the focus).
- Make the three acts commands (`snapshot.rename`, `snapshot.note`, `snapshot.delete`, acting on the selected row, disabled with a reason when no row is selected) so they show in the palette (rule 1.1).
- `showPanel(tabSnapshots)` takes the focus (P1).
Size: one list integration plus three small commands.

### B46-P5 PROBLEM (S) The whole ui package under -race does not finish inside the default test timeout
`go test -race ./internal/ui/ -count=1` was killed at 11 min ("Test killed with quit: ran too long (11m0s)"; the running test was TestPaletteTitleStartsNotBelowLooseRows, not a hang). It ran next to my probes, so the time is inflated, but it was in the foreground otherwise. The 12 race reports are B46-B1. Fix: confirm the solo time; if it is near 10 min, give `tools/verify` `-timeout` for the race run, and treat a kill as a failure, not a pass.

### B46-P6 PROBLEM (S) Graphics editor messages show a raw Go error or give no next step
- internal/ui/gfxed/editor.go:423 and 486, gfxed/tiles_live.go:35: "Live edit: {{.Err}}" with the raw `err` (not passed through `osErrText`). Violates 2.5 and 2.6 (no raw Go errors). Fix: map to a sentence ("The live write failed. Check that the emulator still runs, then try again") with the tool text quoted and capped.
- gfxed/editor.go:502 and layout.go:527: "Address: {{.Err}}" with the raw error of `ResolveAddr`; add what is accepted ("Use $D000, %1010 or a label").
- internal/ui/gfx_src.go:371 `gfx_no_data` = "No graphics data at the cursor." with no step. Fix: add "Put the cursor on a .byte line of the sprite or character data."
- `gfx_import_failed` = "Import failed: {{.Err}}" (gfx_import.go:595, 603, 1003; gfx_import_tiles.go:111-125). The error text is cleaned by `osErrText`, but the sentence says nothing to do. Fix: name the next step for the common causes (file missing, format; `gfx_import_err_format`, `_big`, `_empty` and `_no_rom` already do this and are the model).

### B46-R1 PROPOSAL (S) Graphics editor tooltips and keys are fixed, not read from the keymap
internal/ui/gfxed/layout.go:65-66 handles Cmd+Z, Cmd+Shift+Z and Cmd+Y itself, and bars.go:317-321 builds the tooltip from the literal key `Z` with `ModShortcut` (`KeyText` only formats that literal, gfx.go:201). On macOS this shows Cmd+Z and Cmd+Shift+Z, the same as the Edit menu in both presets (ide/keymap.go:183-184 and 550-551), so today the menu and the tooltip agree. Two gaps: Cmd+Y (Ctrl+Y on Windows and Linux) redoes in the editor but no menu or tooltip shows it (6.1 asks that a key that fires a command is shown); and a user who rebinds `edit.undo` or `edit.redo` in keymap.toml still sees and uses Cmd+Z. The Edit menu route works (shell.go:291-296 sends Undo and Redo to the graphics view, `canStep` gates them). Fix: take the tooltip key from `s.keymap` for `edit.undo` and `edit.redo`, and drop or document Cmd+Y.

### B46-R2 PROPOSAL (S) A command to focus the dock and one to focus the editor
Needed by P1, P2 and P3 for a keyboard-only user ("Focus debugger dock", "Focus editor", with palette entries and a key in the dock key group, ide/keymap.go:280). Decide the keys per ux-principles 1.3.

## Checked, no finding

- Views, probe: for CmdHelpTutorials, CmdHelpEncyclopedia, CmdEditInsertSnippet, CmdFileOpenRecent, CmdViewBookmarks, CmdHelpAbout, CmdFileLocalHistory, CmdViewPalette, CmdHelpExamples, CmdEditFind and CmdEditReplace the view took the keyboard ("Z" did not reach the editor), Tab x3 then Shift+Tab x3 stayed inside the view (typing "Y" did not reach the editor), and Down then Enter caused no stray text in the editor. Tutorials now takes the keyboard (B45-P1 of audit 45 is fixed: tutorial.go has the ring and Escape). CmdEditOpenSnippets, CmdHelpSymbol and CmdHelpKeymap open a file tab, so no panel there; that is by design.
- Local history: Down then Enter with no version selected says "no version is selected" in the status line.
- Graphics editors: undo and redo key paths read (gfxed/layout.go:65-66, shell.go:291-296); the import is one undo step (gfx_import_test.go:35, gfx_import_tiles_test.go:91, existing tests).
- Menus show the real keys for Undo and Redo: both presets, macOS uses Cmd (ide/keymap.go:183-184, 550-551).

## Not checked

- Enter on a selected row for the views that need data: Tutorials, Encyclopedia, Recent, Bookmarks, Snippets, Problems, Help and Palette with a real row. The probe pressed Down and Enter on near-empty fixtures; it proves no stray text, not that the right row acted.
- Tab order inside each of the 14 views, control by control (only a round trip of Tab and Shift+Tab was probed); the Music tabs and Problems were not probed this time; About, Find and Replace only for focus.
- A real run of the Snapshots tab with data (it needs VICE); the keyboard design in B46-P4 comes from reading the code.
- Regs, Screen, Heat, Gfx, VIC and SID tabs: what a click does was not enumerated beyond the zone calls.
- Keyboard use of the graphics editors beyond Undo and Redo (tool keys, Tab ring), the visible state of each tool, export errors, and Windows or Linux key names (macOS only was read).
- The solo time of the -race run (B46-P5) and a re-run after a fix of B46-B1; I did not edit product code.
