# Audit 26, area A (re-check of audit 25 area A; debugger and build core)

Tree: f27-int (branch f42-audit-a), read-only. Paths repo-relative. Probes were temporary tests in `internal/ui` (`zz_probe_test.go`), deleted afterwards; the alias probe in `commands.go` was reverted. Main code: `internal/ui/tabs.go` (`askUnsaved`, `saveAllNamed`), `internal/ui/commands.go` (`saveAll`), `internal/ui/shell.go` (`saveAllCmd`), `internal/ui/localhist.go` (`histKeepsFile`), `internal/ui/debug.go`, `internal/ui/renamefollow_test.go`.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 0, PROPOSAL 2. Re-check of audit 25 area A: 5 Fixed, 0 Not fixed, 0 Regressed.
- PROPOSAL 1 (S): File > Save All with a dirty Untitled tab skips it and still says "Saved". Probe: `src/irq`-style named file edited plus a new Untitled tab with text, `saveAllCmd()`: the named file is written, status "Saved", no modal, no toast about the tab, the Untitled tab stays modified. Nothing is lost and the tab keeps its modified mark, so this is not a PROBLEM; the status line claims more than happened. Fix: open Save As for the Untitled tab as the quit flow does (`saveAllNamed`), or word the status "Saved; Untitled needs a name".
- PROPOSAL 2 (XS): the question text for a binary file on disk says "local history is off, or the file is too big for it" (probe: outside version `a\x00b...`, `histKeepsFile` false, `save_undo_msg_off`). The promise is right (not kept); the reason list omits "binary". Cosmetic.

## Re-check of audit 25 area A

Commands: `go test ./internal/ui ./internal/debugger ./internal/build ./internal/problems ./internal/profiler ./internal/coverage -count=1`: all ok (ui 147 s).

- PROBLEM 1 (quit "Save all" with an Untitled tab did nothing): Fixed. `askUnsaved` now runs `saveAllNamed`: saves named files, then `saveAsDoc` for each Untitled tab in turn, then `then`. `TestQuitSaveAllAsksNameForUntitled` (named file `named one\n` written, new file written, quit runs) and `TestQuitSaveAllCancelledSaveAs` (Cancel in Save As: no quit, Untitled still modified and nameless, named file already saved) pass.
- Menu Save All with an Untitled tab: see PROPOSAL 1 above. Not the same flow as quit; it skips silently.
- PROPOSAL 1 (`:w!` asks about read-only): Fixed. `TestVimBangSkipsReadOnlyQuestionOnly` passes: 0444 file, `:w!` writes with no modal; after an outside change `:w!` still asks.
- PROPOSAL 2 (`TestNoSaveOutsideSavePipeline` and aliases): Fixed. The check is type-based now. Probe: `d := s.cur.doc; _ = d.Save()` added to `testUltimate` in `commands.go`: the test fails with "commands.go:testUltimate calls Document.Save directly". Reverted. `...CatchesStrayCall` covers aliases and an interface variable, and ignores a foreign `Save`.
- histKeepsFile promise by the file on disk: Fixed. Existing tests `TestKeptPromiseFileOverCap` and `TestKeptPromiseOutsideVersionLarge` pass; probe with a binary outside file gives `histKeepsFile` false and the "not kept" message (PROPOSAL 2 above on wording).

## Fresh sweep of the debugger and build core

Probes on the debug rig (fake VICE `idetest.Session`) and on a memory project.

- Build error to Problems to jump: a CRLF include file with `goto nowhere` on line 3: build fails with "Build failed, errors: 1 (see Problems)", F8 opens `lib.sbas` with the caret on line index 2, column 5 (right line). After inserting a CRLF line above and rebuilding, F8 lands on line index 3 (the error moved with the text). Existing `TestProblemInAnotherFileOpensIt` passes.
- Breakpoint with a condition on line 3, Enter above it: breakpoint moves to line 4, condition `A == 1` kept. File renamed on disk plus `renamePath`: breakpoint is `b.bas:4`, condition kept, gutter mark is the conditional diamond (mark 2) after `refreshMarks`. A second edit above moves it to line 5, still conditional. Undo/delete behaviour is covered by `TestBreakpointsMoveWithEdits`.
- Rename of the only source of a target while a breakpoint is set, then F5: no session, status "Cannot build: The source "a.bas" is not a file. If you renamed it, rename it back or correct the list of sources of the target (in pagezero.toml: `sources`)." This is clear and actionable; not an item.
- Debug session with the fake VICE: start, stop at a line, step (over, out), run to cursor, watch, condition edit, pause, interrupt, exit and rebind are covered by `internal/debugger` and `internal/ui` tests, all pass (`TestBreakpointRowEditsReachTheSession`, `TestDebugToHereFromColdStart`, `TestStepOverAJSRUsesItsOwnCheckpoint`, `TestMalformedAndHostileMonitor`).
- Profile and coverage views on a build: `TestProfileHeatMapAndHottestList`, `TestCoverageRunThroughTheSession`, `TestCoverageGutterSummaryAndLCOV`, `TestRenameDoesNotChangeSharedResults` pass.

## Checked, no issue

- Cancel in Save As during quit leaves the named file saved and the rest unchanged.
- Renamed breakpoint keeps its condition and its enabled state in the gutter.

## Not checked

- A real VICE; the binary monitor against a real emulator; step timing.
- Windows and Linux runs; Polish text on screen; screenshots.
- Monitor command text typed by hand in the dock (only the debugger package tests ran).
- Stop-at-line display after a rename of a non-main source in a running session (renaming the only source stops the build, so the probe could not reach it).
- Profile and coverage views on a real build output, only via the existing fake-session tests.
