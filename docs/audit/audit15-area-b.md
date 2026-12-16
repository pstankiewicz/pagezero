# Audit 15, area B: tools and views new in 1.5 (f27-int)

Status: complete (see Not checked).

Method: read code on f27-int (98c98e3b) on branch f31-audit-b; regenerated TestViews15Shots (PZ_SHOTS, scratch dir outside the repo) and looked at flow (light-en-1280, dark-pl-600), xray (dark-en-600, light-pl-1280), vars (dark-pl-600, light-en-1280), routines (dark-pl-600, light-en-1280), packcmp (light-pl-600, dark-en-1280), recordanim (dark-pl-600, light-en-1280), settings-hardware (dark-pl-600, light-en-1280). Ran the real-tool tests. No code changed.

## Key findings (read first)

Totals: BUG 0, PROBLEM 0, PROPOSAL 1.

1. All 5 audit-14 items are fixed; none regressed.
2. B15-S1: two `music.ProgramFor` calls (stat or PATH search) still run on the UI thread, on a click and on a song-saved event.
3. Real-tool tests: no failure.


## Re-check of audit 14

- A14-P1 Music tracker check on the UI thread: FIXED. music.go:635 `trackerUnset` runs `music.ProgramFor` in `s.bg`; `userSettings()` (music.go:251) now reads an in-memory snapshot. `TestUIThreadReadsNoSettingsAnywhere` (uithread_guard_test.go:37) passes: no settings read or write on the UI goroutine over every command, a Music song line for 2 s, click paths and setters.
- A14-P2 manual 12.2 vs Fit: FIXED. manual.md 12.2 says Fit shows the whole graph "however small the text becomes" and describes the 9 sp open rule; matches flow_panel.go:506-513.
- A14-S1 Flow opens cut, hint not clickable: FIXED. Open fits at 9 sp or more (flowFitMinZoom = 9/11), else zoom 1.0; the hint is a button (flow_panel.go:390-420, `pressArea`, focusable, runs Fit).
- A14-S2 one-shot settings reads: FIXED. The remaining `userSettings()` call sites (music.go, music_sfx.go:149, debug.go:609, assistrun.go:154, xtools.go:636) read the snapshot only; the disk read is `loadSettingsFile` (music.go:271) and `settings.Load` in hardware.go:68, language.go:116, trust.go:86, run on goroutines. Leftover: music.go:681 and :759 call `music.ProgramFor` (a stat or PATH search) on the UI thread, once per click or save event; see B15-S1.
- A14-S3 manual 12.3 order: FIXED. The section opens with what the view is; the narrow-window paragraph follows "Reading a cycle".

## New items

### B15-S1 PROPOSAL (S) Tracker program lookup on the UI thread on click and on save
music.go:681 (`musicTracker`, the Tracker button or key) and music.go:759 (`musicSongSaved`, when the tracker saves a song) call `music.ProgramFor(s.userSettings(), ...)`. The settings come from the snapshot, but `ProgramFor` -> `settings.Resolve` does a file stat or a PATH search, so the UI thread touches the disk once per action. Cost is one stat for a path set in Settings; a PATH search over a long PATH or a slow network drive can stall a frame. ux-principles 3.2 (the UI thread never waits on the disk). `TestUIThreadReadsNoSettingsAnywhere` does not catch it because it only observes settings file reads. Fix: use the cached answer of `trackerUnset` (already off-thread, 1 s old at most) for the "is it set" question in `musicSongSaved`, and run the lookup for `musicTracker` and `musicExport` through `s.bg` like `trackerUnset`. Verified by reading; not measured.

## Checked, no issue

- Flow (light-en-1280, dark-pl-600): the strip, filter row and source line wrap; the hint ("Click here or press 0 to fit the whole graph.") is a button and the text now says so. The five-routine sample still opens with irq1 cut at the canvas edge (the graph needs more than 9 sp of room at these widths); this is the designed open rule (manual 12.2, hint under the header), not a defect.
- X-ray (dark-en-600, light-pl-1280): legend, side list, caption, mode buttons fit; Polish "Badline'y", "Sprite'y" follow the loanword rule.
- Variables Map (dark-pl-600, light-en-1280): one swatch per group in the legend, "Create vars.toml" disabled when the file exists, rows align.
- Routines (dark-pl-600, light-en-1280): list, description, entry points, "14 cykli: zawsze" plural, button row fits at 600.
- Compare Packers (light-pl-600, dark-en-1280): decimal comma in Polish, one row per packer, the note on its own line, the greyed packer reads "not installed (Open Tools)".
- Record Animation (dark-pl-600, light-en-1280): option rows wrap at 600, Cancel asks (code check, progress.go:82).
- Settings > Real hardware (dark-pl-600, light-en-1280): section header, row and help line fit in both languages.
- `TestUIThreadReadsNoSettings` and `TestUIThreadReadsNoSettingsAnywhere`: pass.

## Real-tool runs

`PAGEZERO_VICE_TESTS=1 PAGEZERO_ASM_TOOLS=1 PAGEZERO_C_TOOLS=1 go test ./internal/routines ./internal/vicii ./internal/varalloc ./internal/flow ./internal/animcap -count=1 -v` with x64sc (`-sounddev dummy`), acme, cl65 and 64tass installed: all ok, no failure. SKIP: TestRealKickAssembler (no KickAssembler), TestMouseInVICE. A run of every package with `-run 'Anim|Capture'` also showed no FAIL.

## Not checked

- Real KickAssembler, exomizer and Spindle runs; hardware (no devices); Windows and Linux.
- Real Tab traversal in Gio, screen reader names, 4K and 200 % scale.
- Asset diff and New Project (trackmo) shots were not viewed this round.
- Hardware settings rows below the first (storage, SD folder, drive) were not seen in a shot: the list is scrolled to the first row.
