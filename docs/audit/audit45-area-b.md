# Audit 45, area B: UI and interaction (1.5.0)

Branch f67-audit-b from f28-int (734e12ed). Read-only audit. Probes were temporary headless-rig tests (zz_probe45_*_test.go in internal/ui), deleted before this commit. The run stopped at the turn limit, so the sweep is partial; see "Not checked".

## Scope and method

- Focus: 14 of the 16 views of the audit 44 list (about, encyclopedia, snippets, tutorials, local history, recent, bookmarks, help, snapshots, problems, find, replace, palette; keymap opens keymap.toml in the editor). Probe: open by command, type "Z" (the editor must not get it), press Escape, type "Q" (the editor must get it). Music tabs were probed separately.
- Lesson 2 (tests that assert on lists before data arrives): read of the X-ray, Flow, Vars, Rewind, Memory map, SID and local history tests.
- Git panel Changes and Branches at 600 px with a long path and a long branch name, `textClipSpy`, semantic nodes, `gp.tips`.
- Sweep at 640x480 and 1280x760, en and pl: the five graphics editors (hires and multicolour sprites, charset, bitmap, tiles), Settings (every row selected), Music (Tunes, SFX), all 19 dock tabs. Checked: cut text (`textClipSpy`) and clickable semantic nodes without a name.

## Totals

BUG 0, PROBLEM 6 (4 product, 2 test), PROPOSAL 2.

## Findings

### B45-P1 PROBLEM (M) The Tutorials panel has no keyboard access
internal/ui/tutorial.go:484 and 500 (list rows and "pick folder"), the buttons in `tutButtons` (dialogBtn, no ring stop), `closeBtn` at the panel head. All use pointer areas (`areaS`, `s.btn`); the file has no `key.` filter and no focus. Probe: after "Help > Tutorials" the keyboard stays in the editor (typing "Z" lands in the text); Tab does not reach the panel; Escape does nothing and the panel stays open (`tut.visible` true after Escape and after Tab+Escape). Scenario: a keyboard-only user opens the tutorials and cannot choose one, go Back or to the list, or close the panel. Only Next step (CmdHelpNextStep) has a command. Violates ux-principles 6.1, 6.2, 6.4. Fix: make the panel a dialog-ring owner like Help (`dlgRing` stops for rows, pick link, Back, Next, List, Close), take the focus when it opens from the menu, Escape closes and returns the focus to the editor (`s.focus = true`).

### B45-P2 PROBLEM (S) Git panel Changes and Branches rows cut with an ellipsis have no hover tooltip
internal/ui/gitpanel_view.go:894 (Changes path, `text(cx+gtx.Dp(18) ...)`), 864 (group header), 982 (branch name, width w/4) and 991 (upstream, hash and subject). `gitCutTip` (line 1149) is used only for History files (1116), Tags (1219, 1223), Stash (1251) and Modules (1287, 1291); the commit subject has its own copy at 1052-1075. Probe at 600 px: path `assets/music/a-really-long-directory-name-for-tunes/another-long-subdirectory/intro-tune-final-version-two.asm` and branch `feature/a-very-long-branch-name-for-the-audit-with-more-text` are both reported by `textClipSpy`; the code has no tip call for them. Scenario: in a narrow Git panel the user cannot read which file or branch a row is, except by widening the window. Fix: call `s.gitCutTip` after the `text` calls at those four places (keys `\x00cfile`, `\x00bname`, `\x00binfo`), widths as drawn.

### B45-P3 PROBLEM (S, test) The narrow Git test counts a screen reader label as a tooltip
internal/ui/gitpanel_narrow_test.go around the `labels[c]` check ("a cut cell ends with an ellipsis and has a tooltip and a screen reader label") and the `longbranch` skip. `labels[c]` is true for any drawn text because `drawText` names its text node, so a cut cell passes without any tooltip (probe: both cut cells of B45-P2 had `hasSemLabel=true`). The fixture also has only short Changes paths and short branch names, so the case never occurs. Fix: create a long path and a long branch in `narrowGitPanelBar`, and require a hover tip: move the pointer onto the cell (`gp.mouse`, `gp.mouseIn`), draw, and expect a `hoverTip`; drop the `feature/` skip.

### B45-P4 PROBLEM (L) The five graphics editors give screen readers no names
internal/ui/gfxed (no `semantic`, `sem` or label call in any non-test file). Probe, same in en and pl: clickable semantic nodes without a label per editor at 640x480: hires sprites 67, multicolour sprites 63, charset 49, bitmap 52, tiles 66; at 1280x760: 70, 70, 50, 52, 113. They are the tool buttons, palette swatches, grid and canvas. Each has a visible tooltip (gfxed/bars.go:297, chrome.go) but no accessible name or role. Violates ux-principles 5.5 and 6.4. The manual (20.1) says no desktop screen reader reads Gio semantics yet, so the user impact today is low; the rule is still broken and `TestSemanticsOfKeyScreens` has no graphics case. Fix: in `chrome.go` where a control registers its area, add `semOnly`-style name, role (button, toggle with selected state) from `c.tip`; give swatches "Colour N" and the canvas a panel name; add a test that runs `checkClickable` on each editor.

### B45-P5 PROBLEM (S) Recent list rows cut a long path with no tooltip
internal/ui/refspanel.go:331 (`label(2*pad+gutW, y, ..., it.title)`, `MaxLines = 1`, in `label` at about line 293); the recent list is opened by `openRecentList` (recent.go:14) through `openRefs`, so each row is a full path. A path longer than the panel is cut and the row has a screen reader label (refspanel.go:326) but no hover tip. Scenario: two projects in deep folders with the same tail look equal in the list. The same text is cut on the line numbers column for References. Fix: show the whole path in a tooltip for a row whose text does not fit (as `gitCutTip`), or cut from the left so the file name stays visible.

### B45-P6 PROBLEM (S, test) Local history panel test resizes without checking
internal/ui/localhist_test.go:175-178 (`TestLocalHistoryPanelBothLocalesAndSizes`): it sets 600x400, 1100x640 and 3000x1500 and draws one frame each, with no assertion on cut text or overlap. Passes for any layout. Fix: set `textClipSpy` and `checkClickable` in the loop.

### B45-R1 PROPOSAL (S) Tutorials, Help and Snapshots open without taking the keyboard
Help opened by a hover keeps the keyboard in the editor on purpose ("showHelp keeps the keyboard where it is"), and `toggleHelp` takes it. Probe: after CmdHelpTutorials, CmdHelpSymbol and CmdSnapshotList (no VICE here, so no panel) typing "Z" still goes to the editor. For Tutorials this is B45-P1. Decide whether an explicit command (menu or palette) should always move the focus to the panel it opens, and write it in ux-principles section 6.

### B45-R2 PROPOSAL (XS) The Memory dock tab has one clickable node without a name
Probe at 640x480, en and pl: dock tab 2 (Memory) has 1 unnamed clickable node; all other 18 tabs have none. Probably the hex grid area. Name it ("Memory bytes").

## Checked, no finding

- Escape and focus return: for about, encyclopedia, snippets, local history, recent, bookmarks, problems, find, replace and palette the view took the keyboard on opening ("Z" did not reach the editor), Escape closed it, and the next typed character reached the editor. Keymap opens a file tab.
- The remaining B44 items: Tools window test now waits for the tool states (views15_text_test.go); narrow Git fixture now has a tag, stash and submodule; `forceViceBar` is used by the narrow and fit tests.
- Lesson 2 outside Git and Tools: X-ray and Flow open helpers wait for the frame or graph; Vars harness waits for `vars.res`; Rewind tests use a fake and fail with "no row zone" if the rows are missing; Memory map tests inject a built map; the SID HVSC test waits for the index; local history tests wait for `loaded` and the diff. No test passes on an empty list.
- Cut text at 640x480 and 1280x760 in en and pl: none reported for the five graphics editors, Settings (every row selected), Music Tunes and SFX, and all 19 dock tabs.
- Music has two tabs (Tunes, SFX); there is no tracker view in this tree. Music tabs: 0 unnamed clickable nodes.

## Not checked

- Enter on the selected row in each of the 14 views, and focus order of Tab inside them (only Escape and focus return were probed).
- Snapshots and the debugger-only parts of Rewind with real data; Snapshots needs VICE.
- Undo of edits in the graphics editors, visible state of every tool, error messages of the graphics editors (import, export), the keymap file errors.
- The recent-list tooltip beyond reading the code; Settings value fields and descriptions beyond cut text; contrast.
- Shortcuts on macOS (Cmd) for the graphics editor keys.
- Real pixels, -race, the whole `ui` test package.
