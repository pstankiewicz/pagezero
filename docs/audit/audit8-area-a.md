# Audit 8, area A (onboarding, projects, settings, Tools, explorer/tabs, editing, find/rename, help, encyclopedia, themes/language, palette, hints, folding)

Tree: main deae5e10, detached worktree audit8, read-only. Paths repo-relative.
Tests run: `go test ./internal/i18n ./internal/ide ./internal/tutorial` ok; `go test ./internal/ui -run 'Settings|Start|Trash|Recent|Rename|Palette|Explorer|Fold|Tab|Enc|MRU|RawErr'` one FAIL (flaky, PROBLEM 1), rerun 2 of 3 ok, 1 FAIL. With PZ_SHOTS (synthetic data): `TestTabSwitcher|TestUXRestShots|TestUXAudit|Shots` ok, 550 PNG in scratchpad/audit8/a/. Viewed: tabswitch-pl-600, pagezero-dark-pl-900-tools, -noproject (1280), -encyclopedia-800, -900-settings. Limited budget: most shots not viewed. No VICE.

## Key findings (read first)

- Audit 7 area A: all 4 PROBLEMs fixed or partly fixed (3 Fixed, 1 Partly), PROPOSALs mostly fixed. Regressed: 0.
- Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 3.
- PROBLEM 1 (S): flaky test `TestFolderWithoutProjectOffersToml` (`internal/ui/startscreen_test.go:203`): fails about 1 run in 3 with "TempDir RemoveAll cleanup: ... plain/build: directory not empty". The test waits only for `ctl.Status().Seq > 0` (build started), then returns while the build still writes `build/`. Fix: wait until the job is no longer running (status not busy) before the test ends.
- PROBLEM 2 (S): Tools window title still says "(sprawdzam…)" (`internal/ui/xtools.go:774`, `pl.toml:3755`) while the scan runs; shot `pagezero-dark-pl-900-tools.png`. The per-row wall is gone (rows show no state), so audit 7 PROBLEM 4 is Partly fixed. The title text jumps width when the scan ends and the rows show no state of their own while scanning. Fix: replace the title suffix with a small spinner glyph or keep it only after 400 ms.
- PROBLEM 3 (S): Encyclopedia result list at 800 px (`pagezero-dark-pl-encyclopedia-800.png`) cuts titles hard with no ellipsis ("Przerwania rastra: pod", "Odtwarzacz muzyki w p", "Otwieranie bocznych ra"). The user cannot tell a title is cut. Fix: draw "…" on cut list rows (the shared text helper used for the Tools rows does) and/or show the full title as a tooltip.

## Re-check of docs/audit/audit7-area-a.md

- PROBLEM 1 "sprajt": Fixed. 0 hits for "sprajt"/"duszek" in `internal/i18n/locales/pl.toml`.
- PROBLEM 2 no shot of the Ctrl+Tab overlay: Fixed. `internal/ui/tabswitch_shot_test.go` has `TestTabSwitcherShots` (en/pl, 600/1280, deep), `TestTabSwitcherLeavesEscapeAndEnter`, `TestTabSwitcherMoreHint`. Shot looked at (pl, 600): 8 rows, selected row highlighted, modified dot, long name fits, "jeszcze 2" line, centred. Good.
- PROBLEM 3 accusative "sprite'a": left as is (owner accepts, not reported). The plural-by-number question of `gfx_mux_line` was not rechecked.
- PROBLEM 4 Tools "sprawdzam…": Partly fixed (PROBLEM 2 above).
- PROPOSAL 1 "Ustawienie: vice.c64" (shot now: "Klucz ustawienia: vice.c64"): Fixed in wording. A user still has to know where the key lives; see PROPOSAL 1.
- PROPOSAL 2 Undo Delete after restart: Fixed (`docs/manual.md:2462` says the list lives in memory).
- PROPOSAL 3 "(tak)" in Settings: Fixed ("jak w systemie (włączony)" in shot).
- PROPOSAL 4 Next Recent Tab in menu: not rechecked.

## New items

PROBLEM 1, 2, 3: see Key findings.

PROPOSAL 1 (S). Tools detail pane "Klucz ustawienia: vice.c64" (`pagezero-dark-pl-900-tools.png`): add the file name ("w pagezero.toml / ustawieniach") or hide it behind the existing Settings file row; it is a developer string. Effort S.

PROPOSAL 2 (S). Start screen (pl, 1280): shortcut hints on the right ("⇧⌘N", "⌥⇧⌘D", "⌘O") are low contrast on the selected blue row (almost invisible on "Nowy projekt…"). Fix: use the on-accent text colour for hints in the selected row. Check contrast in light themes too.

PROPOSAL 3 (S). Encyclopedia at 800x600: the bottom panel leaves about 4 lines for the article and the code view above keeps most of the height. Let the panel take about 60% of the height below 700 px. Effort S.

## Checked, no issue

- i18n sync (en/pl), keymap collisions, tutorial menu names guard, `rawerr_test.go`: pass.
- Settings (pl) reads well; hint line, on/off wording now consistent.
- Start screen pl: wording fine ("Wypróbuj przykład", "Samouczek"), buttons in explorer consistent.
- Ctrl+Tab overlay: logic and look fine; Escape/Enter not swallowed when idle (test).
