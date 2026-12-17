# Audit 16, area B: tools and views new in 1.5 (f27-int)

Status: complete (see Not checked).

Method: read code on f27-int (e28ede00) on branch f32-audit-b. Regenerated the asset diff, Trackmo New Project and Settings > Real hardware shots (TestViews15Shots, scratch dir outside the repo) in light and dark, EN and PL, at 600 and 1280. For the asset diff the synthetic sprites were filled with a pattern in an uncommitted edit of the test helper, then reverted (git status clean). The hardware rows below the first (storage, SD folder, drive, test drive) were shot by selecting each row. Ran the real-tool tests. Only docs/audit/audit16-area-b.md is added.

## Key findings (read first)

Totals: BUG 0, PROBLEM 1, PROPOSAL 0.

1. B15-S1 is fixed; no regression. No tool lookup is left on the UI goroutine in the music and Tools paths.
2. B16-P1: at 600 px the Git panel (shown with the asset diff) overlaps its tab row and toolbar and clips "Amend: off".
3. Real-tool tests: no failure.

## Re-check of audit 15

- B15-S1 Tracker program lookup on the UI thread: FIXED. music.go:690 (`musicTracker`) now runs `music.ProgramFor` inside `s.bg` and starts the tracker in the result callback (with a `trkStarting` guard against a double start). music.go:776 (`musicSongSaved`) runs the exporter lookup in `s.bg`. `musicExport` calls `music.Export` in its own goroutine ("looks the exporter up itself, here and not on the UI thread"). `trackerUnset` (music.go:635) was already off-thread. The Tools "Use" button (`xtUsePath`, xtools.go:947) runs `xtCheckPath` (`exec.LookPath` and `os.Stat`) in `s.bg`.
- Guard test: `TestUIThreadReadsNoSettingsAnywhere` (uithread_guard_test.go:38) now also installs `music.SetLookupObserver` and fails when a tracker lookup runs on the UI goroutine. Passes (`go test ./internal/ui -run TestUIThreadReads`).
- Other lookups on the UI goroutine in click paths: none found that wait on a tool. `hardware.go` (settings.Resolve for d64copy and cbmctrl) and `gitProgram` (gitmarks.go:37, "runs in the worker") are on goroutines. Remaining single `os.Stat` calls on the UI thread (settingsOpenFile settings_dialog.go:527, animTargetAt animcapture.go:195, readBranch statusbar.go:572 for the status bar) touch one local file per action; not reported.

## New items

### B16-P1 PROBLEM (S) Git panel overlaps and clips at 600 px wide
Seen in the asset diff shots (v15-*-assetdiff-600, dark and light, EN and PL) with the Git panel open under the diff. The tab row "Changes, Branches, History, Tags, Stash, Submodules, <branch>" runs under the right toolbar: "Submodules" is cut to "Submodu" and the branch label "main" is drawn over "Fetch". In the commit row, "Amend: off" is cut to "Amend:" at the window edge. ux-principles 5.3 (button rows wrap instead of overflowing; no hard clip). Real impact: at the minimum window width the branch name and the amend state cannot be read. Audit 11 area C only checked this panel at 1280 ("do not clip"). Fix: wrap the toolbar below the tabs, or drop the branch label and shorten the tab names under a width limit; let the commit button row wrap. Seen in a shot; code not yet changed.

## Checked, no issue

- Asset diff (sprites with real pixels, light-en-1280, dark-pl-600): header buttons, summary "2 sprites changed", "Sprite 1 (1 of 2)", three panes (Old, New, Changes) agree: sprite 0 plain, sprite 1 selected (blue), sprite 3 orange; sprites render with visible pixels in both themes. Text and the pane titles fit at 600.
- New Project, Trackmo (light-en-1280, dark-pl-600): the template list scrolls, the selected row is highlighted, the description wraps ("Building needs Spindle (spin)." and the Polish text), name, folder and path preview fit, Cancel and Create visible. Polish "Trackmo (demo wieloczęściowe)" and "Kartridż 8K" read fine.
- Settings > Real hardware rows below the first (dark-pl-600 storage row, light-pl-600 SD folder row, light-en-1280 test-drive row, and the drive row): section header, all six rows ("TeensyROM zapisuje pliki na: karta SD", "Folder karty SD: pytaj za każdym razem", "Numer stacji 1541: 8", "Test ...: uruchom") align, the selected row is clear, nothing clips in either language or theme.
- `TestUIThreadReadsNoSettings` and `TestUIThreadReadsNoSettingsAnywhere`: pass.

## Real-tool runs

`PAGEZERO_VICE_TESTS=1 PAGEZERO_ASM_TOOLS=1 PAGEZERO_C_TOOLS=1 go test ./internal/routines ./internal/vicii ./internal/varalloc ./internal/flow ./internal/animcap ./internal/templates -count=1 -v` with x64sc (`-sounddev dummy`), acme, cl65 and 64tass installed: all ok, no failure (routines 76 s, vicii 224 s, templates 49 s). SKIP: TestRealKickAssembler, TestMouseInVICE, dasm, kickass, oscar64 subtests (not installed).

## Not checked

- Real KickAssembler, dasm, oscar64, exomizer and Spindle runs; hardware (no devices); Windows and Linux.
- Real Tab traversal in Gio, screen reader names, 4K and 200 % scale.
- The Git panel at 600 px beyond the asset diff tab (branches, history, stash views).
- The asset diff for palettes and charsets; only sprites were viewed.
