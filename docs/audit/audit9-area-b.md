# Audit 9, area B: build, run, debug (main a5124977)

Method: read the diff deae5e10..a5124977 for area B (panel.go, gfx.go, profile.go, dockbtn.go, debug_here.go, en/pl.toml, manual.md, audit8b_test.go) and checked every audit 8 item against the code. Ran `go test ./internal/ide ./internal/i18n ./internal/problems` and `go test ./internal/ui -run 'Ask|Problems|Snapshot|VIC|Vic|Toolbar|DebugBar|Watch|AsmTest|Apply|Reload|Live|Heat|Profile|Coverage|Debug|Tests|Key|GameTest|RawErr|Status|Audit8|F20'`: all green. Screenshot tests ran with PZ_SHOTS=/tmp/a9b/shots (outside the repo, synthetic data): problems-badge-en/pl-420/640, ask-queue-en/pl, vic-en/pl-640/900/1280, dbg-en/pl-stopped, profiler-after-session, watch, heat, snapshots, timeline. I viewed problems-badge-pl-420, problems-badge-en-640, ask-queue-pl, vic-pl-640, dbg-pl-stopped and profiler-after-session. No code changed. No VICE started.

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 1, PROPOSAL 3.

1. All 7 audit 8 items (A8-1..A8-4, A8-P1..P3) are Fixed, with tests (audit8b_test.go). The Problems header now keeps the test badge at 420 and 640 px by switching to a short form; ask overflow no longer wipes the queue; Escape has the same 300 ms guard as Enter; Debug to Here drops its one-shot at the first stop; disabled profiler buttons show a reason on hover; the PL state text is "Wstrzymano".
2. PROBLEM A9-1 (S): the Polish hints that mean "pause" still say "zatrzymaj" (the name of Stop, which ends the session): pl.toml:2633, 3929, 4012 (EN says Pause). The A8-4 fix reached only the state label and the dock action.
3. PROPOSAL A9-P1 (S): the short Problems header form is cryptic ("B: 2  O: 0", "T: 1 ok, 1 błędów") and the PL plural is wrong for 1.
4. PROPOSAL A9-P2 (S): EN/PL `status_debug_stopped_plain` still says "Debugging: stopped." for a paused program.
5. PROPOSAL A9-P3 (S): a disabled profiler/dock button explains itself only on hover; touch-less keyboard users get the reason only through the accessible label if at all.

## Audit 8 re-check (diff deae5e10..a5124977)

- A8-1 Problems header drops test badge in narrow panel: Fixed. panel.go:303-317 starts the counts after the title width, switches to `CountsShort` when the long text does not fit, and sets `Truncator = "…"` (panel.go:295). problemCounts(short) adds `problems_tests_badge_short`. Screenshots at 420 (PL) and 640 (EN) show "T: 1 ok, 1 błędów" / "T: 1 ok, 1 fail" in view. Test TestProblemsHeaderKeepsTestBadgeNarrow covers 1280/640/420 in EN and PL. Cosmetic leftover: A9-P1.
- A8-2 Ask queue overflow wipes queue: Fixed. gfx.go:590-598 refuses the new chooser with `ask_overflow_ignored` and keeps the shown and waiting ones. Test TestAskQueueOverflowKeepsQuestions. Also `askIsShownOrQueued` (gfx.go:611-622) now compares the button labels, so two questions with one label but different buttons are not merged (an extra fix).
- A8-3 Manual contradicts Linux Ctrl+Alt keys: Fixed. manual.md:2952-2954, 5449, 5711-5712 now carry the Linux exception; 3630 and 3858 name Ctrl+Alt+I for Step Back on Linux. spec-en.md has no Ctrl+Alt text, so nothing to sync.
- A8-4 Stopped vs paused wording: Partly. EN state strings are "Paused at $..." (en.toml:2653-2655); PL "Wstrzymano pod/w napędzie" (pl.toml:2653-2655); dock action `dbg_act_pause` = "Wstrzymaj" (pl.toml:4024); `status_already_running` uses "Wstrzymanie". Test TestPauseWording. Not fixed: PL hints that say "zatrzymaj" for pause, see A9-1.
- A8-P1 Escape on a queued strip: Fixed. gfx.go:710-713 ignores Escape for askEnterGuard after promotion; test TestAskEscapeGuardOnPromoted.
- A8-P2 Profiler buttons without a reason: Fixed (reason). profile.go:263-286 and profOffTip (profile.go:620-632) give "Needs a debug session." / "working..." / "Needs the profiler to be counting..." / "No profile result yet."; dockbtn.go:70-71 shows the tip of a disabled button on hover. Still text-only buttons without icons (accepted as cosmetic).
- A8-P3 One-shot stays after another stop: Fixed. debug_here.go:90-95 drops it at the first stop of any kind. Checked that no session path stops at program start before the target line: `StopAtStart` is never set by the UI (debugger/run.go:369 only defines it), so the one-shot is not dropped early. Test TestDebugToHereDropsOneShotOnOtherStop.

## New items

### A9-1 PROBLEM (S) Polish "pause" hints say "zatrzymaj" (the Stop name)
In PL the toolbar has Wstrzymaj (pause, pl.toml:2641) and Zatrzymaj (end session, pl.toml:2642). Three hints tell the user to "zatrzymaj" a running program where EN says Pause: pl.toml:2633 `dbg_target_running` "Najpierw zatrzymaj program: cel można przełączyć tylko po zatrzymaniu." (EN: "Pause the program first"), pl.toml:3929 `status_rewind_running` "Najpierw zatrzymaj program, żeby cofnąć.", pl.toml:4012 `dbg_mem_ro_running` "... Zatrzymaj go, aby edytować." A user who follows the hint presses Zatrzymaj and ends the session instead of pausing it (the memory edit and the target switch are then not possible either). Fix: "wstrzymaj" / "po wstrzymaniu" in those three (also pl.toml:116, 4017 "po zatrzymaniu" are fine as they describe the stopped state). Add the strings to the wording test.

### A9-P1 PROPOSAL (S) Short Problems header form
en.toml:4315-4316 and pl.toml:4315-4316: "E: 2  W: 0   T: 1 ok, 1 fail" and PL "B: 2  O: 0   T: 1 ok, 1 błędów". The letters are unexplained (PL "O" for ostrzeżenia, "T" for testy) and "1 błędów" is ungrammatical. Fix: use the status-bar style "2 errors, 0 warnings" / "2 błędy" avoiding plurals, e.g. PL "Błędy 2  Ostrz. 0  Testy 1/1" ("passed/total"), EN "Errors 2  Warn 0  Tests 1/2 passed". Keep the long form as is.

### A9-P2 PROPOSAL (S) "Debugging: stopped."
debug.go:541 uses `status_debug_stopped_plain` (en.toml:90 "Debugging: stopped.", pl.toml:90 "Debugowanie: zatrzymano.") when the stop info is missing, while the debug bar next to it now says "Paused". Fix: "Debugging: paused." / "Debugowanie: wstrzymano.".

### A9-P3 PROPOSAL (S) Disabled-button reason only on hover
The new reasons appear as a tooltip after the hover delay (dockbtn.go:70-71). They are not in the status bar and a keyboard user cannot focus a disabled button. Optional: also write the reason into the hint line at the bottom of the profiler tab (it already says "No debug session. The last profiler results stay here until cleared.") when the session is absent; for the counting/busy cases the tip is enough.

## Checked and fine
- Ask strip PL at 900 px (ask-queue-pl.png): "(+1 czeka)" shown, buttons on one row, strip height stable.
- VIC lines PL at 640 (vic-pl-640.png): Copy icon on the row, info and hint readable; status bar "Wstrzymano pod $0804  Powód: breakpoint src/main.asm:3." fits.
- Debug dock PL (dbg-pl-stopped.png): toolbar, sub-tabs, registers, status text show the new wording consistently; icon-only dock tabs at 640 keep tooltips.
- Profiler tab (profiler-after-session.png): Profile/Reset/Show so far disabled and visibly off; Clear and Copy CSV enabled when a result stays.
- Escape and Enter guards, dedupe by buttons, overflow status: covered by green tests.
- Debug to Here refusing a busy state, no-code line status, and one-shot cleanup when the build fails: unchanged and tested.

## Not checked
- VICE runs (live reload, snapshot restore, real Apply refusal, real stepping), real key delivery on Linux desktops (Ctrl+Alt keys), heat/coverage panels with real data, game tests and @test against a real run, reverse debugging on a live session, ask queue with real VICE events, full `go run ./tools/verify`, hover tooltip appearance of disabled buttons in a screenshot (the tests do not hover).
