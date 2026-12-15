# Audit 8, area B: build, run, debug (main deae5e10)

Method: read the diff f459ce6f..deae5e10 in internal/ui (gfx.go, vice.go, debug.go, panel.go, commands.go, dockbtn.go), internal/ide/keymap.go and its tests, docs/manual.md. Ran `go test ./internal/ide ./internal/i18n ./internal/problems` and `go test ./internal/ui -run 'Ask|Problems|Snapshot|VIC|Vic|Toolbar|DebugBar|Watch|AsmTest|Apply|Reload|Live|Heat|Profile|Coverage|Debug|Tests|Key|GameTest|RawErr|Status'`: all green. Throwaway tests via `go test -overlay` (nothing written in the repo, git status clean): key listing for Linux/non-Linux x Windows/Mac x vscode/jetbrains with duplicate check (b/keys.txt), queue overflow test, Problems header screenshot at 420 and 640 px (b/prob-4.png, prob-6.png). Existing shot tests run into b/shots/ (PZ_SHOTS): ask-queue-en/pl, vic-en/pl-640/900/1280, dbg-*, c64-*-narrow-420/600 (watch, more), snapshots, profiler, nord/light/dark sets. No VICE started.

## Key findings (read first)

Totals new: BUG 0, PROBLEM 4, PROPOSAL 3.

1. All 10 audit 7 items are Fixed (table below). Linux keys moved from Alt+Shift to Ctrl+Alt (no XKB layout-switch clash), no key collisions in any preset/OS (keys.txt: no DUP lines for lin/win/mac x vscode/jetbrains); queue dedupe, "(+N waiting)", Enter guard in place; VIC Copy icon stays on the row in PL at 640.
2. PROBLEM A8-1 (M): the new Problems header test badge "Tests: N passed, M failed" is clipped in a narrow panel (panel.go:303); at 420 and 640 px it is not visible at all, only "Errors: 2 Warnings: 0". The badge exists only for the test workflow, and narrow docks are common.
3. PROBLEM A8-2 (S): ask queue overflow replaces the shown question and silently drops all waiting ones (gfx.go:590).
4. PROBLEM A8-3 (S): manual says Ctrl+Alt is avoided/not used (manual.md:5446, 5707, 2951), but Linux now uses it by default. Needs "except the Linux keys".
5. PROBLEM A8-4 (S): the debug status says "Stopped at $xxxx" / PL "Zatrzymano" for a paused program next to a Stop button ("Zatrzymaj"); PL also has two names for Pause ("Wstrzymaj" toolbar vs "Pauza" dock action).

## Audit 7 re-check (diff f459ce6f..deae5e10)

- N-1 Alt+F10 Focus Menu Bar on Linux: Fixed. Ctrl+Alt+M first key on Linux vscode (keymap.go linuxWMKeys); JetBrains keeps F10 alone (not an Alt key).
- N-2 JetBrains Alt+F7 Go to References: Fixed. Ctrl+Alt+F first key on Linux (JetBrains).
- N-3 queue dedupe: Fixed (gfx.go:603-627 `askIsShownOrQueued`; vice.go uses `askWithLabel` so Enter-default goes to the right strip). Remaining edge: overflow, see A8-2. The text-field ask still drops the queue (confirmed by test: after a text ask shown "path", queue 0); acceptable.
- N-4 empty segment name: Fixed (vice.go reloadWhy uses `reload_why_writable_anon`).
- N-5 VIC lines PL 640: Fixed. vic-pl-640.png: Copy icon on the row with the other icons, info "4 zapisów, 3 zatrzymań, 40 ms" on the same row, hint wraps below. Header columns "Flagi" and "Zapis" are spaced widely but readable.
- N-6 Alt+Shift vs XKB: Fixed by the move to Ctrl+Alt; the keymap template (keymap.go ~1023) and manual 5833-5842 explain. Ctrl+Alt is AltGr on Windows only; linuxDesktopKeys is runtime.GOOS=="linux" only, and X11/Wayland AltGr is Level3 not Ctrl+Alt. Unverified on a real desktop.
- N-7 Run to Cursor text: Fixed (`status_cursor_no_file`).
- N-8 queue count and Enter guard: Fixed (ask-queue-pl.png shows "(+1 czeka)"; `askEnterGuard` 300 ms). Escape still shows the next question at once (by design).
- N-9 Tests only tooltip: Fixed (panel.go toggleTip, command name + key).
- N-10 strip height at 640: unchanged, accepted.
- Audit 7 "not checked": Watch tab at 420: c64-pl-narrow-watch-420.png shows one "Dodaj wyrażenie" button plus the "..." menu: no duplicate. Fine. Profiler buttons (Profile/Reset/Show so far/Clear/Copy CSV) are still text-only, and when disabled give no reason (profiler-after-session.png; the hint line at the bottom says only "No debug session..."): see A8-P2.

## New items

### A8-1 PROBLEM (M) Problems header drops the test badge in a narrow panel
panel.go:275-308: counts label is placed at x=size.X/3 with width `filterX - size.X/3 - pad`, one line, no ellipsis. With "Errors: 2   Warnings: 0   Tests: 1 passed, 1 failed" it needs about 330 px at 1x; the label gets about 140-230 px in a 420 or 640 px window (prob-4.png, prob-6.png show "Errors: 2 Warnings: 0" then nothing, "[ ] Tests only" right). The audit 6 request (a test count in the header) is therefore invisible exactly when a test run is in a small dock. Fix: start the counts right after the title width (not size.X/3), and when the full text does not fit drop the "Errors/Warnings" long words to the status-bar style ("2 errors, 0 warn") or put the badge first when the Tests-only filter is on; at minimum cut with an ellipsis so the user sees something is hidden. Add a test at 420 px that the badge fits or that the label ends with an ellipsis.

### A8-2 PROBLEM (S) Ask queue overflow wipes the queue
gfx.go:590-597: the queue branch needs `len(askQueue) < maxAskQueue`; at 4 waiting, a 6th distinct question falls to `s.gfx.ask = a; s.gfx.askQueue = nil`, replacing the shown question and losing 4 others. Confirmed with a throwaway test: 7 asks a..g gave shown "qf", queue 1 (qa..qe lost). Unlikely but silent. Fix: when the queue is full and the new question is a chooser, ignore the new one (or drop the oldest waiting) and keep the shown one; keep the replace branch only for text asks. Add a test.

### A8-3 PROBLEM (S) Manual contradicts the Linux Ctrl+Alt keys
docs/manual.md:5446 "Ctrl+Alt is avoided for new bindings", :5707 "Ctrl+Alt is not used for shortcuts that matter on Windows", :2951 "Ctrl with Alt ... stay the IDE's". The Linux section (5833) now defines six Ctrl+Alt defaults. Fix: add "(Linux keys excepted: see ...)" to 5446 and 5707. Also manual 3856-3870 and 3521 list Step Back / Run Back / Undo Last Step keys without the Linux Ctrl+Alt+I; spec-en.md has no Linux key note. Check spec and spec-pl stay in sync.

### A8-4 PROBLEM (S) Stopped vs paused wording
en.toml:2651 `dbgbar_state_stopped = "Stopped at ${{.PC}}"` is shown for a pause and for breakpoints, while the toolbar has Pause and Stop (end the session). PL pl.toml:2651 "Zatrzymano pod" next to "Zatrzymaj" (= end session, pl.toml:2640) and "Wstrzymaj" (pause, :2639); the dock header action uses "Pauza" (pl.toml:4022, en "Pause") instead of "Wstrzymaj". Fix: PL state "Wstrzymano pod $..." (or "Zatrzymano na ..." only for breakpoints), dock action "Wstrzymaj". EN "Paused at" for pause is optional.

### A8-P1 PROPOSAL (S) Escape on a queued strip
Escape closes the shown question and shows the next one at once; a double Escape cancels two questions (the guard covers only Enter). Also apply `askEnterGuard` to Escape, or let Escape clear the whole queue.

### A8-P2 PROPOSAL (S) Profiler buttons
Profile/Reset/Show so far are disabled without a reason and have no icons (profiler-after-session.png). A tooltip on a disabled button ("Needs a debug session") would explain. Open since audit 6 P-12.

### A8-P3 PROPOSAL (S) Debug to Here one-shot stays after another stop
debug_here.go followOneShot removes the one-shot breakpoint only when the stop is on its own line or the session ends. If the program stops first on another breakpoint, the temporary breakpoint stays visible (and is saved into the session by `s.touch()`) until the session ends. Remove it on the first stop of any kind, or mark it with a different gutter icon.

## Checked and fine
- Key sets: no duplicates in any of Linux/other x Windows/Mac x vscode/jetbrains; the only Ctrl+Alt bindings are the six Linux ones (keys.txt). Vim Alt alternates not clashing (existing test TestLinuxKeysDoNotClashWithVimAlternates green). JetBrains Ctrl+Alt+H/R/F differ from IntelliJ's own meanings (Call Hierarchy etc.), acceptable since they are only alternates after Alt+F-keys.
- Run to Cursor and Debug to Here: no-file status texts are specific; Debug to Here refuses a busy state with its own text.
- Strip, VIC lines, watch tab at 420/600, snapshot tab, status bar truncation ("Powód: breakpoint src/m..." with ellipsis at 420) all render without overlap in EN and PL.

## Not checked
- VICE runs (live reload, snapshot restore, real Apply refusal), real key delivery on Linux desktops, Help > Keymap sheet, heat/coverage panels with data, Vim/JetBrains presets on macOS beyond the duplicate check, full `go run ./tools/verify`.
