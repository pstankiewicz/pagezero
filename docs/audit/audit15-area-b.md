# Audit 15, area B: tools and views new in 1.5 (f27-int)

Status: re-check complete; new scope in progress.

## Re-check of audit 14

- A14-P1 Music tracker check on the UI thread: FIXED. music.go:635 `trackerUnset` runs `music.ProgramFor` in `s.bg`; `userSettings()` (music.go:251) now reads an in-memory snapshot. `TestUIThreadReadsNoSettingsAnywhere` (uithread_guard_test.go:37) passes: no settings read or write on the UI goroutine over every command, a Music song line for 2 s, click paths and setters.
- A14-P2 manual 12.2 vs Fit: FIXED. manual.md 12.2 says Fit shows the whole graph "however small the text becomes" and describes the 9 sp open rule; matches flow_panel.go:506-513.
- A14-S1 Flow opens cut, hint not clickable: FIXED. Open fits at 9 sp or more (flowFitMinZoom = 9/11), else zoom 1.0; the hint is a button (flow_panel.go:390-420, `pressArea`, focusable, runs Fit).
- A14-S2 one-shot settings reads: FIXED. The remaining `userSettings()` call sites (music.go, music_sfx.go:149, debug.go:609, assistrun.go:154, xtools.go:636) read the snapshot only; the disk read is `loadSettingsFile` (music.go:271) and `settings.Load` in hardware.go:68, language.go:116, trust.go:86, run on goroutines. Leftover: music.go:681 and :759 call `music.ProgramFor` (a stat or PATH search) on the UI thread, once per click or save event; see B15-S1.
- A14-S3 manual 12.3 order: FIXED. The section opens with what the view is; the narrow-window paragraph follows "Reading a cycle".
