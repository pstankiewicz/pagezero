# Audit 11, area B: build, run, debug (main 3ed9a2fb)

Method: read the diff e7364920..3ed9a2fb for area B (coverage.go, profile.go, vicline.go, dockbtn.go, en/pl.toml, audit10b_test.go, manual.md) and checked every audit 10 item against the code, plus the new helpers offBtn, offButton, captureOffReason and cancelOffReason. Ran `go test ./internal/ide ./internal/i18n ./internal/problems` and `go test ./internal/ui -run 'Ask|Problems|Snapshot|VIC|Vic|Toolbar|DebugBar|Watch|AsmTest|Apply|Reload|Live|Heat|Profile|Coverage|Debug|Tests|Key|GameTest|RawErr|Status|Audit8|Audit9|Audit10|F20|F22|Pause|Dock|Off|Timeline'`: all green. Screenshot tests ran with PZ_SHOTS=/tmp/a11b/shots (outside the repo, synthetic data). I viewed pagezero-light-en-profiling, pagezero-light-pl-profiling, vic-pl-640, timeline-tab and pagezero-light-pl-narrow-420. No code changed. No VICE started.

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 0, PROPOSAL 3.

1. A10-1 (Coverage Record reason) is Fixed. A10-P1 (profiler text cut off) and A10-P2 (VIC and Timeline buttons without a reason) are only Partly fixed: A10-P2 works on the Timeline tab and in a wide VIC tab, but the narrow VIC tab throws the reasons away (A11-P1); A10-P1 still cuts the text at 1280 px in EN and PL (see re-check).
2. The new helpers are sound: an enabled button never carries a reason (offBtn clears it), a reason is computed each frame so it cannot stick, and the status-line fallbacks only show when no other text is there. One wrong reason found: Cancel on the Timeline and VIC tabs when the other tab's capture is running (A11-P2).
3. PROPOSAL A11-P1 (S): in a narrow dock the VIC lines buttons become icon buttons and `vicNarrowButtons` overwrites the tip with the plain label, so Clear, Filter and Copy lose their "why off" reason (tooltip and accessible name).
4. PROPOSAL A11-P3 (S): the Coverage and Timeline hints are not wrapped (the profiler and VIC hints are), so they are cut off in a narrow dock.

## Audit 10 re-check (diff e7364920..3ed9a2fb)

- A10-1 Coverage Record without a reason: Fixed. coverage.go:169-181 computes `recReason` (no session, busy, or `cov_off_sampling`) and sets it as the tip only when Record is off; the enabled state keeps `cov_resets`. coverage.go:221-223 puts the reason in the status when nothing else is there. Clear uses `offButton` with `cov_off_nodata` (coverage.go:193). The reason cases match the `enabled` expression (running and not live gives "no session", running and busy gives "working", sampling gives the new text). en/pl.toml:4332-4333 have both keys. Test TestOffBtnReason, TestOffReasonsAllLanguages (audit10b_test.go).
- A10-P1 Profiler counting status and hint cut off: Partly fixed. The status text is shortened (en.toml:1514, pl.toml:1515, the Heat map sentence is gone, test TestProfilerCountingTextsFit caps it at 95 characters) and the hint wraps (profile.go:314-318). But in pagezero-light-en-profiling.png (1280 px) the status still ends "...shows the resul…" and the first hint line is cut at "The Heat map r…"; PL: "...pokazuje wy…" and "Mapa ciepła czyta te…". Cause 1: the wrap width is `r.Dx()/d.cw-1`, but the dock's monospaced glyphs are wider than `d.cw` (see the comment at the top of dockbtn.go), so a line of that many characters is wider than the dock. Cause 2: the status is still one unwrapped line after the buttons (profile.go:312). Fix: wrap with a width measured by `s.monoW` (for example `r.Dx()*9/10/d.cw` as a cheap safe value), and put the counting status on its own row (wrapped) when it does not fit after the buttons, as `buttonRow` does for info text. The test should render the wrap, not only count characters.
- A10-P2 VIC lines and Timeline buttons off without a reason: Partly fixed. Timeline (profile.go:472-476) and the wide VIC tab (vicline.go:187-196) now use `offBtn` and give tip, accessible name and, for Capture, a visible info line. In a narrow VIC dock this is lost: see A11-P1. The Timeline tab has no narrow icon mode, so it is complete.
- Helpers in dockbtn.go: offBtn (129-135) correct. offButton (138-142) correct, returns the next column as `button` does. captureOffReason (146-154) correct for its own states; Timeline passes `ts.Busy || VIC.Busy`, VIC the same, so Capture is off with "working…" while either capture runs, which is right. cancelOffReason (157-162): see A11-P2.

## New items

### A11-P1 PROPOSAL (S) Narrow VIC tab drops the "why off" reasons
vicline.go:198 calls `vicNarrowButtons` below 90 columns; vicline.go:384 sets `btns[i].tip = btns[i].label` for every button, which overwrites the reason that `offBtn` set, and for an icon button the tip is also the accessible name (dockbtn.go:57-62; `dockBtnA11yName` adds the reason only to text buttons). So with no capture Clear, Filter and Copy are grey icons whose tooltip says only "Clear"/"Copy"; with a running capture Cancel off says only "Cancel". The info line shows only the Capture reason (vicline.go:210), so the "No VIC-II frame captured yet" reason never appears. Fix: in `vicNarrowButtons`, when the button is not enabled and has a tip, set `tip = label + ": " + tip` instead of `label`; add a case to TestOffBtnReason for the narrow form.

### A11-P2 PROPOSAL (S) Cancel says "Nothing is running" while the other tab's capture runs
cancelOffReason (dockbtn.go:157) returns `off_nothing_running` whenever the session is live. On the Timeline tab (profile.go:474) with a VIC capture running, Capture says "working…" but Cancel says "Nothing is running to cancel.", which is wrong: Cancel here only cancels a timeline, and a capture is running on the VIC tab. Same the other way round in vicline.go:194. Fix: take the other tab's busy flag into account: when the other capture is busy, return a text like "The other capture is running: cancel it on the VIC lines tab." (and its mirror), a new key in en/pl.toml.

### A11-P3 PROPOSAL (S) Coverage and Timeline hints are not wrapped
coverage.go:225-226 draw `cov_none` (about 170 characters) and `cov_resets` (about 85) with `pp.text` on one line each, and `tl_none` (profile.go, the `tl == nil` branch, about 105 characters) the same way. In a dock narrower than about 100 characters the text is cut off, and `cov_none` is the only explanation of how Coverage works. The profiler and VIC tabs already wrap their hints. Fix: wrap with `wrapCols` (using the corrected width from the A10-P1 fix) and place `cov_resets` after the last wrapped row.

## Checked and fine
- Problems panel, short header and paused status texts: unchanged by the audit 10 fixes, tests green.
- Debug toolbar and dock in PL narrow (pagezero-light-pl-narrow-420): icon buttons, "Wstrzymano pod $085E", tab bar with overflow, status bar truncated cleanly.
- Timeline tab with a result (timeline-tab.png): buttons, frame arrows, "all complete frames", chart and table fit at 1280 px.
- VIC lines PL at 640 (vic-pl-640): icon buttons, info line, strip and table fit; hint wrapped on two rows.
- Profiler with no session: Profile/Reset/Show so far are off with `prof_off_nosession` as tip and status; Clear and Copy CSV off with `prof_off_nodata`.
- Owner decisions not reported: "sprite", "snapshot", "breakpointy"; "Zatrzymaj" = Stop, "Wstrzymaj" = Pause (pl.toml:4332 "najpierw zatrzymaj go przyciskiem Profiluj" refers to the Profile toggle, which stops the sampling; fine).
- manual.md diff: area B text unchanged apart from the audit 10 area A rewrite.

## Not checked
- VICE runs (live reload, snapshot restore, real Apply refusal, real stepping), game tests and @test against a real run, reverse debugging on a live session, ask queue with real VICE events, coverage with real data and the gutter bars, full `go run ./tools/verify`, hover appearance of the new disabled tooltips, screen reader output, a screenshot of the narrow VIC or Coverage tab with no session (no shot test exists; A11-P1 and A11-P3 come from the code).
