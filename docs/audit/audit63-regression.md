# Audit 63 regression check (before release 1.8.0)

Scope: everything on f28-int since v1.7.0 (`git diff v1.7.0..f28-int`, 154 files,
+8100/-1377, 165 commits). Regression-only: broken behaviour, crashes, races, leaks,
focus traps, commands that stopped working, i18n gaps, Windows issues, and CHANGELOG or
manual claims that do not match the code. Read-only: no product code changed; the probe
test (`zz_audit63_probe_test.go`) was removed. Branch f137-audit63 from f28-int
(4fa148c1).

## Totals

- BUG: 1
- PROBLEM: 5
- Data loss found: none
- Release blocker: R63-B1 (small fix)

## Tests run

- `go test ./internal/i18n/ ./internal/zdata/...`: ok (EN/PL keys complete, every key
  used, `.toml.z` match their `.toml`).
- `go test ./internal/ide/ ./internal/editor/... ./internal/settings/ ./internal/templates/`:
  all ok (key map conflicts included, so Cmd+Shift+K for Open Folder on a Mac collides
  with nothing; the editor's `K` filter needs exactly the shortcut key, so Shift+K is not
  taken by the Cmd+K chord).
- `go test -race ./internal/ui/ -run 'Collapsed|Starved|Stacked|Result|NewProject|VarScope|Variables|IdleDock|Problems|Toast'`:
  ok.
- `GOOS=windows go vet ./internal/ui/ ./internal/editor/view/ ./internal/ide/`: clean.
- Probes (removed): View Scratchpad and View Bookmarks run on a collapsed panel; the
  footer of a dock opened by a panel command without a session.

What was checked and found sound: the shared result tabs (`results.go`: sync,
close, step with Ctrl+PageUp/PageDown only while the keyboard is in the area), the
collapse strips (`capPanels` / `settle` terminate: each `changed` frame collapses one more
panel or clears `makeRoom`, and a reopened panel needs another `capWantDp` of growth, so
there is no invalidate loop), the Variables scopes (old Locals/Globals commands, Left and
Right on the switch, live Watch rows in All only when watches exist), the idle dock made
by `ensureIdleDock` (dropped by the next session start), the New Project filter (Tab ring,
Escape clears first, Enter to the name or create, `templates.All` returns a copy so the
reorder does not touch the package list), the menu moves (Language and Focus submenus,
Help titles; the palette keeps every command), Settings categories and PageUp/PageDown,
the toolbar run chip (`userSettings` is the cached snapshot, no disk read per frame), the
mnemonic hover and `wrapMono`/disk toolbar index bounds. No new goroutines, file reads or
regexes in the diff.

## Findings

### R63-B1 (BUG) - the command that opens a collapsed panel closes it or leaves it collapsed

CHANGELOG `[Unreleased]`, first Changed bullet: "a click, Enter or Space on the strip, or
the command that opens the panel, expands it". Only the click and keys do.

- `internal/ui/scratchpad.go:89` `toggleScratchpad` and `internal/ui/gitpanel.go:234`
  `toggleGit` flip `visible`: on a collapsed Scratchpad or Git panel, View Scratchpad /
  Git closes the panel the user wanted to see. Probe: Scratchpad then Bookmarks in a
  900x440 window, the Scratchpad collapses; `runCommand(CmdViewScratchpad)` gives
  `pad.visible == false`.
- `internal/ui/results.go:56` `showResult` only sets `res.want`. The collapse strip is
  raised when the result area's stamp changes (`shell.go:670`, stamp = active tab name),
  so running the command of the tab that is already active (View Bookmarks, Find in Files,
  Local History, Find References) leaves the area collapsed; its `focusReq` stays pending,
  the keyboard does not move. Probe: `capst.collapse("results")`, then
  `runCommand(CmdViewBookmarks)`: still `collapsed[results] == true`, Bookmarks not
  focused. `TestCollapsedStripExpandsFromKeyboardAndCollapsesTheOther`
  (`editorfloor_test.go:228`) hides this by calling `s.capst.raise("results")` by hand
  after `showResult`.
- `showGitTab` (`gitpanel.go:245`) on a visible, collapsed Git panel does not raise it
  either.

Fix: in `showResult` call `s.capst.raise("results")` when `s.capst.collapsed["results"]`;
in `toggleScratchpad` and `toggleGit`, when the panel is visible and
`s.capst.collapsed[key]` is set, `raise(key)` and ask for focus instead of closing; in
`showGitTab` raise when collapsed. Change the test to run the command instead of calling
`raise`, and add the Scratchpad and Git cases.

### R63-P1 (PROBLEM) - the idle dock says profiler results are kept

`internal/ui/dock_groups.go:261` makes the idle dock with `retained = true`, so
`dbgMessage` (`dock_panels.go:54`) shows `dbg_retained` in its footer: "No debug session.
The last profiler results stay here until cleared." with no results at all (probe:
`CmdPanelWatch` with no session). Fix: in `dbgMessage` return an idle text (or nothing)
when `s.dbg.idle`, for example the existing "needs a debug session" wording, in EN and PL.

### R63-P2 (PROBLEM) - build underlines keep closed documents alive

`internal/ui/buildsq.go:13` keys `docs` by `*openDoc`. A file closed after a failed build
stays in the map (buffer, view and all) until the next build sets the map again; with no
further build it stays for the session. The entry is only dropped on a version change
seen while drawing, which a closed file never is. Fix: delete `s.buildSq.docs[od]` where a
tab's document is closed (where the tab's openDoc is dropped), or key the map by the
relative path and look up `od` when drawing.

### R63-P3 (PROBLEM) - manual still says Inline Values is disabled without a session

`docs/manual.md:5268-5271`: "`Debug > Options > Inline Values at Stop` ... it is disabled
without a debug session." `internal/ui/menu.go:228` now enables `CmdInlineValues` always
(and the CHANGELOG says Options stay enabled). The same paragraph says C and Prog8 values
are "in the Locals tab", which is now the Locals scope of the Variables tab. Fix: drop the
"disabled" clause and say "the Variables tab (Locals)".

### R63-P4 (PROBLEM) - HANDOVER lists the New Project filter as open

`docs/HANDOVER.md:43-44` ("Open, larger: ... New Project filter field") was written before
f129-npfilter and f134-npenter merged; the filter ships (CHANGELOG "New Project: a filter
field ..."). Fix: remove it from the open list in the 1.8.0 handover entry.

### R63-P5 (PROBLEM) - stray sed backup in the source tree

`internal/ui/panel.go-E` (607 lines, commit 6b730b9a) is a BSD `sed -i -E` leftover: an
older copy of `panel.go`. Go ignores it, but it is shipped in the source and will confuse
grep and reviews. Fix: `git rm internal/ui/panel.go-E`.
