# Audit 44, area B: UI and interaction (1.5.0)

Branch f62-audit-b from f28-int (4cbd3776). Read-only audit. Probes were temporary headless-rig tests (zz_probe44_*_test.go in internal/ui and internal/ui/kit), deleted before this commit.

## Scope and method

- Release lesson 1: compiled `ui.test` run whole with `PATH=/usr/bin:/bin` and a temp HOME.
- Release lesson 2: grep of `setTab`/`refresh` patterns in `internal/ui/*_test.go`, probes that count the rows the test sees.
- Icon-only buttons (tooltip, accessible name): grep of `btnSpec{icon:` and `paintBtn`/`closeMark` callers.
- Contrast of every kit button variant and state in all 7 themes, plus Text/TextSecondary on Pressed and Hover.
- 16 dialogs and views not in `TestDialogsFitTheMinimumWindow` opened at 640x480, en and pl (about, encyclopedia, snippets, tutorials, local history, recent, bookmarks, help, snapshots, problems, find, replace, palette, music tabs): box inside the window, `textClipSpy`.

## Totals

BUG 0, PROBLEM 5 (2 product, 3 test), PROPOSAL 2.

## Lesson 1: layouts without VICE

Whole `ui.test` with VICE hidden from PATH: one failure, `TestStashApplyPopRefuseBeforeGitOnUntrackedClash` (audit36fix_test.go:142, "timed out waiting for the note", 19.6 s). It passes alone, with and without the hidden PATH, so it is a load flake (the run overlapped with a Go build), not a layout failure. No narrow-layout test failed.

Caveat, important: this is not proof that the bar case passes. A probe waited up to 2 s on `ringHarness` and `narrowGitPanel` with the hidden PATH and `s.vb.missing` stayed false and the bar was never shown (the VICE check still finds VICE on this Mac through a route other than PATH, probably the ROM probe or the Homebrew prefix). So on this machine the hidden-PATH run does not reproduce the Linux container. Only a test that stubs `s.xt.check` to return a not-found state shows the bar; none of the narrow/fit tests does it.

## Findings

### B44-P1 PROBLEM (S, test) TestGitTabsLetTabLeave asserts on empty lists
internal/ui/f49b_test.go:197-215. It calls `gp.setTab(tab)`, sets `listFocus`, draws 2 frames and checks focus and Tab leaving. It never waits for the tab data. Probe (3 runs, identical): after 2 frames on every tab commits=0 branches=0 tags=0 stashes=0, dirty=true. So the History "walks its entries first" branch (the reason for the 6 presses) is never exercised, here or on a Linux box. Fix: wait with `h.refresh()` after `setTab` and assert the list is not empty for History, Branches.

### B44-P2 PROBLEM (S, test) Narrow Git test has no rows on Tags, Stash, Modules
gitpanel_narrow_test.go:60-64 (`narrowGitPanel`). It does wait (`h.refresh()`), but the repository has no tag, no stash and no submodule. Probe at 600 px after `setTab`+`refresh`+frame: Changes rows=2; Branches 2; History commits=1; Tags 0; Stash 0; Modules 0. The no-overlap and no-cut checks on those three tabs see only the empty state, not rows with long names. Fix: create a tag and a stash in `narrowGitPanel`, assert `len(gp.tags)`, `len(gp.stashes)` > 0 for those tabs (as History already does at line 64).

### B44-P3 PROBLEM (S, test) Tools window details checked before any tool state exists
views15_text_test.go:51-57 (`TestViews15NoCutText`, "tools <id>"): `openTools(id)`, 2 frames, `check`. Probe: after 2 frames `x.pending`=46 of 46, `len(x.states)`=0 for all five tools (spindle, tscrunch, d64copy, dali, zx0), on macOS. The state text ("Found 1.2", "Old", path rows, buttons for a missing tool) is drawn only after the background recheck; the test checks the "checking" screen five times. The same shape was fixed for Git (release lesson) but not here. Fix: `waitFor` `x.pending == 0` (or stub `xt.check`) before the frames.

### B44-P4 PROBLEM (S) Two icon-only close buttons have no tooltip and no accessible name
- internal/ui/gitpanel_view.go:597-600: the Git panel close X is drawn with `paintBtn(btnSpec{icon: icons.X ...})` and a plain `zone`; no tooltip (`tip`) and no semantic node (`sem` is added only to the amend toggle and the tabs).
- internal/ui/helppanel.go:282-283 (+ 203-205, button.go:435 `closeMark`): the Help panel close X is drawn by `closeMark`, closed by a pointer press in `closeBox`; no tooltip, no semantic node, not a keyboard stop (Esc works only with the panel focused).
Violates ux-principles 5.5 and 6.4. Every other icon button found (xray, vars, refs, scratchpad, toast, vice bar, find, localhist, bookmarks, flow, explorer header, menu "more") passes `tip`. Fix: give `closeMark` and the Git close a tooltip name (`btn_close`) and a `sem{role: roleButton}` zone.

### B44-P5 PROBLEM (XS, test flake) TestStashApplyPopRefuseBeforeGitOnUntrackedClash under load
See lesson 1: audit36fix_test.go:142 timed out in the full run while a build ran; 0 failures alone (2 runs). Waits for `gp.note` containing "ut.asm" with `h.frame()` and `gitIdle()`; the status already carried the note. Not seen elsewhere in the full run.

### B44-R1 PROPOSAL (XS) Disabled labels are nearly invisible in kit buttons
Probe on `kit.Colors` in all 7 themes (rest, hover, pressed, on states pass 4.5:1). Disabled state contrast of the label: Secondary 2.05 to 2.70, Primary 1.33 to 1.99 (pagezero-light 1.33), Danger 1.15 to 1.59 (nord 1.15, pagezero-light 1.20), Ghost 2.42 to 2.90; plain TextDisabled on Base/Raised 2.05 to 3.03. WCAG exempts disabled controls, but ux-principles 1.5 says a disabled command says why, and a disabled Danger button whose label can barely be read cannot be identified. Suggest a floor of 3:1 for the label of disabled buttons (mix towards Text).

### B44-R2 PROPOSAL (XS) TestContrast has no button-state pairs
theme_test.go `TestContrast` covers surfaces, hues, OnAccent/AccentFill, selection; it does not cover `kit.Colors` (hover/pressed mixes, Danger `OnFill(Error)`). All pass today (probe, min 4.5 in 7 themes); a test would keep it so. TextSecondary on Pressed is close: 4.50 (pagezero-light, c64), 4.52 (nord, solarized-light).

## Checked, no finding

- 16 dialogs/views at 640x480, en and pl: dialog box (About) inside the window; the other views are panes, not boxes. `textClipSpy` reported only status-bar messages (snapshots "need a running program", snippets "Made asm.toml...") and recent-list paths; the status segment has `cutTip`/tooltip, the recent paths were not checked for a tooltip.
- Idle wakeups: not re-probed (idlewake tests exist and passed in the hidden-PATH full run).
- The whole `ui` package without -race passed except P5.

## Not checked

- Narrow layouts with the bar really shown (needs `s.xt.check` stub; see lesson 1). Highest priority follow-up: add the stub to `ringHarness`/`narrowGitPanel` variants and rerun `TestGitPanelNarrow*`, `TestDialogsFitTheMinimumWindow`, `TestFindBarNarrowNoCut`.
- Other tests of lesson 2 outside Git/Tools (X-ray and Flow wait through `waitFor`; Vars, Rewind, Memory map, SID, localhist tests were not read).
- Keyboard focus order and Esc/Enter of the 16 views (only layout was probed); focus return after closing; the recent-list tooltip.
- Contrast of syntax and panel colours beyond the existing tests; real pixels; -race run of the package.
