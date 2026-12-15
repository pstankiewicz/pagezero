# Audit 10, area B: build, run, debug (main e7364920)

Method: read the diff a5124977..e7364920 for area B (panel.go, profile.go, dockbtn.go, en/pl.toml, audit9b_test.go, manual.md) and checked every audit 9 item against the code. Ran `go test ./internal/ide ./internal/i18n ./internal/problems` and `go test ./internal/ui -run 'Ask|Problems|Snapshot|VIC|Vic|Toolbar|DebugBar|Watch|AsmTest|Apply|Reload|Live|Heat|Profile|Coverage|Debug|Tests|Key|GameTest|RawErr|Status|Audit8|Audit9|F20|Pause|Dock'`: all green. Screenshot tests ran with PZ_SHOTS=/tmp/a10b/shots (outside the repo, synthetic data). I viewed problems-badge-pl-420, profiler-after-session, pagezero-light-pl-narrow-420, pagezero-light-en-profiling, pagezero-light-pl-profiling, c64-pl-running, vic-en-1280 and c64-pl-narrow-watch-600. No code changed. No VICE started.

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 1, PROPOSAL 2.

1. All 4 audit 9 items (A9-1, A9-P1..P3) are Fixed, with tests (audit9b_test.go). The neighbouring behaviour is intact: the short Problems header, the paused status texts, the disabled button accessible names and the profiler status line reason all work.
2. PROBLEM A10-1 (S): the Coverage tab has the same "disabled button without a reason" gap that the profiler tab just lost. With no session or with the profiler sampling, Record is off, the status is empty, the hint does not mention a session, and the tooltip (and, since the A9-P3 fix, the accessible name) is the unrelated `cov_resets` text.
3. PROPOSAL A10-P1 (S): in the profiler counting state the status line and the hint line are cut off at 1280 px in EN and PL, so the instruction "Profile (on) stops and shows the result" is not readable.
4. PROPOSAL A10-P2 (S): the VIC lines and Time travel/Timeline disabled buttons (Capture frame, Cancel, Clear, Copy) still have no reason.

## Audit 9 re-check (diff a5124977..e7364920)

- A9-1 Polish "pause" hints say "zatrzymaj": Fixed. pl.toml:2639 `dbg_target_running` "Najpierw wstrzymaj program ...", pl.toml:3939 `status_rewind_running`, pl.toml:4022 `dbg_mem_ro_running` "Wstrzymaj go, aby edytować." The remaining "zatrzym" strings (pl.toml:116, 4027-4030, 3984 `tb_machine_busy` for build or program, 599 recording) describe the stopped state or a real stop and are right. Test TestPausePolishHints (audit9b_test.go:10-26) covers the four keys.
- A9-P1 Short Problems header: Fixed. en/pl.toml:4325-4326 are "Errors 2  Warn 0" / "Tests ok 1/2" and "Błędy 2  Ostrz. 0" / "Testy ok 1/2"; panel.go:421 passes `Total`. The long form is unchanged. The PL screenshot at 420 shows "Błędy 2  Ostrz. 0  Testy ok 1/2" with the "[ ] Tylko testy" toggle in view. No plural problem is left. Test TestProblemsShortFormReadable.
- A9-P2 "Debugging: stopped.": Fixed. en/pl.toml:90 "Debugging: paused." / "Debugowanie: wstrzymano.". Same test.
- A9-P3 Disabled-button reason: Fixed in two ways. dockbtn.go:73-90 `dockBtnA11yName` appends the tip to the accessible name of a disabled text button ("Reset: Needs a debug session."); profile.go:311-317 writes the reason into the status line when nothing else is there (a == nil and not live gives `prof_off_nosession`, otherwise `countingReason`). Checked that the status is never empty in a live, not-counting case (`profOffTip` returns `prof_off_notcounting`), and that a stored result keeps its own status. Tests TestDisabledDockButtonNamesReason. Side effect: see A10-1.
- Neighbouring behaviour: paused state texts (en.toml:2659-2661) unchanged and consistent with the dock text and status bar (c64-pl-running, pagezero-light-pl-narrow-420: "Wstrzymano pod $085E  Powód: ..."). Enabled buttons keep their plain name (test). The ellipsis sweep in en/pl.toml (`…` for `...`) touched `prof_busy`, `vic_busy`, `dbg_ctx_*`; the screenshots render them correctly.

## New items

### A10-1 PROBLEM (S) Coverage Record: no reason when off, unrelated tip
coverage.go:168 builds Record with `tip: s.tr.T("cov_resets")` always. When there is no session (`live` false) or the profiler is sampling (`startOK` false), the button is disabled, the status (coverage.go:174-208) is empty because `rep == nil`, the hint (coverage.go:212-213) says only "Click Record, let the program run ...", and the tooltip says "Record resets the profiler ...". After the A9-P3 change the accessible name of the disabled button also becomes "Record: Record resets the profiler: its counts and ...", which is wrong as a reason. The profiler tab has `profOffTip` for exactly this. Fix: when Record is disabled, set the tip to the reason (`prof_off_nosession`, or a new `cov_off_sampling`: "The profiler is taking a sample: stop it with Profile first."), keep `cov_resets` for the enabled state (it is already printed in the hint line), and fill the status line with the reason when `status == ""`. Clear (coverage.go:185) is a plain `s.button` with no reason; give it the same `off()` helper as profile.go:268. Add a test beside TestDisabledDockButtonNamesReason.

### A10-P1 PROPOSAL (S) Profiler counting status and hint cut off
`prof_mode_counting` (en.toml:1511, pl.toml:1512) is about 170 characters and is drawn on one line next to the buttons (profile.go:301, 315). In pagezero-light-en-profiling.png (1280 px) it ends "... Reset..." and the line below (`prof_none`, en.toml:1515, drawn at profile.go:321 with `pp.text`) ends "... the Heat map's ..."; PL is cut the same way. The part that matters ("Profile (on) stops and shows the result") is the part that is lost. Fix: shorten the status to "Counting every cycle since the session started. Profile (on) stops and shows the result." and move the Heat map sentence to the hint line, and wrap the hint with `wrapCols` as vicline.go:198 does, so it is whole in a narrow dock.

### A10-P2 PROPOSAL (S) VIC lines and Timeline buttons off without a reason
vicline.go:188-192 and profile.go:475: Capture frame, Cancel, Clear, Copy are disabled without a session or a result and have no tip, so the audit 8/9 rule "a disabled button says why" holds only on the Profiler tab. The VIC hint (`vic_none`) does say to press the camera button but not that a session is needed. Fix: reuse the `off(...)` pattern of profile.go:268 for these buttons with `prof_off_nosession` (no session), `prof_busy` and `prof_off_nodata` (no result), so the tip and the accessible name carry the reason.

## Checked and fine
- Test fixture note, not an issue: problems-badge-pl-420.png shows `Test "" niezaliczony (cykle: ):` because `testProblems()` (audit8b_test.go:19) has no message arguments. The real `t65_fail` path (asmtests.go:391, 457-468) fills Name, Cycles and Details.
- Problems header PL at 420 and EN at 640: counts, badge and "Tests only" toggle all in view; the long form is used when it fits.
- Debug toolbar and dock PL while running and paused (c64-pl-running: Wstrzymaj, Zatrzymaj, "Działa"; narrow 420 and 600: icon buttons, "Wstrzymano pod $085E", tab bar with "..." overflow).
- VIC lines EN at 1280 with drive split: buttons, info, raster strip, rows and status bar fit.
- Profiler tab after a session (profiler-after-session.png): Profile/Reset/Show so far off, Clear and Copy CSV on, hint "No debug session. The last profiler results stay here until cleared."
- Ask queue, Escape and Enter guards, Debug to Here one-shot: unchanged by the audit 9 fixes and covered by green tests.
- UI area B files contain no hard-coded user-visible English strings (spot grep of profile.go, panel.go, gfx.go, dockbtn.go, debug_here.go, asmtests.go, coverage.go).

## Not checked
- VICE runs (live reload, snapshot restore, real Apply refusal, real stepping), real key delivery on Linux desktops, heat/coverage panels with real data, game tests and @test against a real run, reverse debugging on a live session, ask queue with real VICE events, full `go run ./tools/verify`, hover tooltip appearance of disabled buttons in a screenshot, screen reader output of the new accessible names.
